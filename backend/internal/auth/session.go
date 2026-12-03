package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const SessionCookieName = "openlatex_session"

type contextKey string

const sessionContextKey contextKey = "auth_session"

type SessionInfo struct {
	SessionID uuid.UUID `json:"session_id"`
	UserID    uuid.UUID `json:"user_id"`
	Email     string    `json:"email"`
	Username  string    `json:"username"`
	UserAgent string    `json:"user_agent"`
	IPAddress string    `json:"ip_address"`
	CreatedAt time.Time `json:"created_at"`
	LastSeen  time.Time `json:"last_seen_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Current   bool      `json:"current"`
}

func SessionFromContext(ctx context.Context) (SessionInfo, bool) {
	s, ok := ctx.Value(sessionContextKey).(SessionInfo)
	return s, ok
}

func generateSessionToken() (rawToken string, tokenHash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	rawToken = base64.RawURLEncoding.EncodeToString(buf)
	tokenHash = hashToken(rawToken)
	return rawToken, tokenHash, nil
}

func hashToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := strings.TrimSpace(parts[0]); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func createSession(ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID, r *http.Request, ttl time.Duration) (string, uuid.UUID, time.Time, error) {
	rawToken, tokenHash, err := generateSessionToken()
	if err != nil {
		return "", uuid.Nil, time.Time{}, err
	}
	sessionID := uuid.New()
	expiresAt := time.Now().UTC().Add(ttl)
	ua := r.UserAgent()
	if len(ua) > 256 {
		ua = ua[:256]
	}
	ip := clientIP(r)

	_, err = pool.Exec(ctx, `
		INSERT INTO sessions (id, user_id, token_hash, user_agent, ip_address, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, sessionID, userID, tokenHash, ua, ip, expiresAt)
	if err != nil {
		return "", uuid.Nil, time.Time{}, err
	}
	return rawToken, sessionID, expiresAt, nil
}

// RequireAuth validates the session cookie against PostgreSQL, supporting
// multiple concurrent sessions per user.
func RequireAuth(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(SessionCookieName)
			if err != nil || cookie.Value == "" {
				http.Error(w, `{"error":"authentication required"}`, http.StatusUnauthorized)
				return
			}

			tokenHash := hashToken(cookie.Value)
			var info SessionInfo
			err = pool.QueryRow(r.Context(), `
				SELECT s.id, s.user_id, u.email, u.username, s.user_agent, s.ip_address, s.created_at, s.last_seen_at, s.expires_at
				FROM sessions s
				JOIN users u ON u.id = s.user_id
				WHERE s.token_hash = $1 AND s.expires_at > NOW()
			`, tokenHash).Scan(
				&info.SessionID,
				&info.UserID,
				&info.Email,
				&info.Username,
				&info.UserAgent,
				&info.IPAddress,
				&info.CreatedAt,
				&info.LastSeen,
				&info.ExpiresAt,
			)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					http.Error(w, `{"error":"invalid or expired session"}`, http.StatusUnauthorized)
					return
				}
				http.Error(w, `{"error":"session lookup failed"}`, http.StatusInternalServerError)
				return
			}

			// Refresh last_seen_at asynchronously-safely without blocking response.
			_, _ = pool.Exec(r.Context(), `UPDATE sessions SET last_seen_at = NOW() WHERE id = $1`, info.SessionID)

			ctx := context.WithValue(r.Context(), sessionContextKey, info)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
