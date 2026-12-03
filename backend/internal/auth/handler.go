package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"openlatex/backend/internal/httputil"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const starterDocument = `\documentclass[11pt]{article}
\usepackage[utf8]{inputenc}
\usepackage{amsmath, amssymb}
\usepackage{geometry}
\geometry{margin=1in}

\title{Welcome to OpenLaTeX}
\author{Your Name}
\date{\today}

\begin{document}

\maketitle

\section{Introduction}
Start typing on the left to edit your LaTeX document, or use the 1-click toolbar above to insert sections, math, and environments.

\section{Math Example}
The quadratic formula is given by:
\[
  x = \frac{-b \pm \sqrt{b^2 - 4ac}}{2a}
\]

\begin{itemize}
  \item Live preview \& PDF export
  \item Automatic salted bcrypt authentication
  \item Sandboxed compilation
\end{itemize}

\end{document}
`

type Handler struct {
	pool         *pgxpool.Pool
	bcryptCost   int
	sessionTTL   time.Duration
	cookieSecure bool
}

func NewHandler(pool *pgxpool.Pool, bcryptCost int, sessionTTL time.Duration, cookieSecure bool) *Handler {
	return &Handler{
		pool:         pool,
		bcryptCost:   bcryptCost,
		sessionTTL:   sessionTTL,
		cookieSecure: cookieSecure,
	}
}

type registerRequest struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	ID       uuid.UUID `json:"id"`
	Email    string    `json:"email"`
	Username string    `json:"username"`
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	email := strings.TrimSpace(strings.ToLower(req.Email))
	username := strings.TrimSpace(req.Username)
	if _, err := mail.ParseAddress(email); err != nil || len(email) > 254 {
		httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "valid email is required"})
		return
	}
	if len(username) < 2 || len(username) > 50 {
		httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "username must be 2 to 50 characters"})
		return
	}

	hash, err := HashPassword(req.Password, h.bcryptCost)
	if err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to start transaction"})
		return
	}
	defer tx.Rollback(r.Context())

	userID := uuid.New()
	_, err = tx.Exec(r.Context(), `
		INSERT INTO users (id, email, username, password_hash)
		VALUES ($1, $2, $3, $4)
	`, userID, email, username, hash)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			httputil.WriteJSON(w, http.StatusConflict, map[string]string{"error": "an account with this email already exists"})
			return
		}
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create account"})
		return
	}

	_, err = tx.Exec(r.Context(), `
		INSERT INTO documents (id, user_id, title, content, version)
		VALUES ($1, $2, $3, $4, 1)
	`, uuid.New(), userID, "Welcome to OpenLaTeX", starterDocument)
	if err != nil {
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to initialize starter document"})
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to finalize registration"})
		return
	}

	token, _, expiresAt, err := createSession(r.Context(), h.pool, userID, r, h.sessionTTL)
	if err != nil {
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create session"})
		return
	}

	h.setSessionCookie(w, token, expiresAt)
	httputil.WriteJSON(w, http.StatusCreated, map[string]any{
		"user": userResponse{ID: userID, Email: email, Username: username},
	})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	email := strings.TrimSpace(strings.ToLower(req.Email))
	if email == "" || req.Password == "" {
		httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "email and password are required"})
		return
	}

	var userID uuid.UUID
	var username, passwordHash string
	err := h.pool.QueryRow(r.Context(), `
		SELECT id, username, password_hash FROM users WHERE email = $1
	`, email).Scan(&userID, &username, &passwordHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Perform a dummy bcrypt check to avoid timing side-channels.
			_ = VerifyPassword("$2a$12$000000000000000000000uG4sW6J8N9e5i6rQ1sT2uV3wX4yZ5a6b", req.Password)
			httputil.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid email or password"})
			return
		}
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "login failed"})
		return
	}

	if !VerifyPassword(passwordHash, req.Password) {
		httputil.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid email or password"})
		return
	}

	token, _, expiresAt, err := createSession(r.Context(), h.pool, userID, r, h.sessionTTL)
	if err != nil {
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create session"})
		return
	}

	h.setSessionCookie(w, token, expiresAt)
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"user": userResponse{ID: userID, Email: email, Username: username},
	})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(SessionCookieName); err == nil && cookie.Value != "" {
		_, _ = h.pool.Exec(r.Context(), `DELETE FROM sessions WHERE token_hash = $1`, hashToken(cookie.Value))
	}
	h.clearSessionCookie(w)
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "logged out"})
}

func (h *Handler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	sess, ok := SessionFromContext(r.Context())
	if !ok {
		httputil.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	_, err := h.pool.Exec(r.Context(), `DELETE FROM sessions WHERE user_id = $1`, sess.UserID)
	if err != nil {
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to revoke sessions"})
		return
	}
	h.clearSessionCookie(w)
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "all sessions revoked"})
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	sess, ok := SessionFromContext(r.Context())
	if !ok {
		httputil.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"user": userResponse{
			ID:       sess.UserID,
			Email:    sess.Email,
			Username: sess.Username,
		},
		"session_id": sess.SessionID,
	})
}

func (h *Handler) ListSessions(w http.ResponseWriter, r *http.Request) {
	sess, ok := SessionFromContext(r.Context())
	if !ok {
		httputil.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT id, user_agent, ip_address, created_at, last_seen_at, expires_at
		FROM sessions
		WHERE user_id = $1 AND expires_at > NOW()
		ORDER BY last_seen_at DESC
	`, sess.UserID)
	if err != nil {
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list sessions"})
		return
	}
	defer rows.Close()

	sessions := make([]SessionInfo, 0)
	for rows.Next() {
		var item SessionInfo
		if err := rows.Scan(&item.SessionID, &item.UserAgent, &item.IPAddress, &item.CreatedAt, &item.LastSeen, &item.ExpiresAt); err != nil {
			httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to scan session"})
			return
		}
		item.UserID = sess.UserID
		item.Current = item.SessionID == sess.SessionID
		sessions = append(sessions, item)
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
}

func (h *Handler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	sess, ok := SessionFromContext(r.Context())
	if !ok {
		httputil.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	targetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid session id"})
		return
	}

	tag, err := h.pool.Exec(r.Context(), `
		DELETE FROM sessions WHERE id = $1 AND user_id = $2
	`, targetID, sess.UserID)
	if err != nil {
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to revoke session"})
		return
	}
	if tag.RowsAffected() == 0 {
		httputil.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "session not found"})
		return
	}

	if targetID == sess.SessionID {
		h.clearSessionCookie(w)
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

