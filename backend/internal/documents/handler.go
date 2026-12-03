package documents

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"openlatex/backend/internal/auth"
	"openlatex/backend/internal/httputil"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Document struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content,omitempty"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Handler struct {
	pool           *pgxpool.Pool
	maxSourceBytes int
}

func NewHandler(pool *pgxpool.Pool, maxSourceBytes int) *Handler {
	return &Handler{
		pool:           pool,
		maxSourceBytes: maxSourceBytes,
	}
}

type createRequest struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

type updateRequest struct {
	Title   *string `json:"title"`
	Content *string `json:"content"`
	Version *int    `json:"version"`
}

const defaultNewDoc = `\documentclass[11pt]{article}
\usepackage[utf8]{inputenc}
\usepackage{amsmath, amssymb}

\title{Untitled Document}
\date{\today}

\begin{document}

\maketitle

\section{Section 1}
Write your LaTeX here.

\end{document}
`

func sanitizeTitle(title string) string {
	t := strings.TrimSpace(title)
	if t == "" {
		return "Untitled Document"
	}
	if len(t) > 120 {
		return t[:120]
	}
	return t
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.SessionFromContext(r.Context())
	if !ok {
		httputil.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT id, title, version, created_at, updated_at
		FROM documents
		WHERE user_id = $1
		ORDER BY updated_at DESC
	`, sess.UserID)
	if err != nil {
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list documents"})
		return
	}
	defer rows.Close()

	docs := make([]Document, 0)
	for rows.Next() {
		var d Document
		if err := rows.Scan(&d.ID, &d.Title, &d.Version, &d.CreatedAt, &d.UpdatedAt); err != nil {
			httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to read document row"})
			return
		}
		docs = append(docs, d)
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{"documents": docs})
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.SessionFromContext(r.Context())
	if !ok {
		httputil.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, int64(h.maxSourceBytes+4096))
	var req createRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	content := req.Content
	if content == "" {
		content = defaultNewDoc
	}
	if len(content) > h.maxSourceBytes {
		httputil.WriteJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "document content exceeds maximum size"})
		return
	}

	doc := Document{
		ID:      uuid.New(),
		Title:   sanitizeTitle(req.Title),
		Content: content,
		Version: 1,
	}

	err := h.pool.QueryRow(r.Context(), `
		INSERT INTO documents (id, user_id, title, content, version)
		VALUES ($1, $2, $3, $4, 1)
		RETURNING created_at, updated_at
	`, doc.ID, sess.UserID, doc.Title, doc.Content).Scan(&doc.CreatedAt, &doc.UpdatedAt)
	if err != nil {
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create document"})
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, map[string]any{"document": doc})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.SessionFromContext(r.Context())
	if !ok {
		httputil.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}

	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid document id"})
		return
	}

	var doc Document
	err = h.pool.QueryRow(r.Context(), `
		SELECT id, title, content, version, created_at, updated_at
		FROM documents
		WHERE id = $1 AND user_id = $2
	`, docID, sess.UserID).Scan(&doc.ID, &doc.Title, &doc.Content, &doc.Version, &doc.CreatedAt, &doc.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httputil.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "document not found"})
			return
		}
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load document"})
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{"document": doc})
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.SessionFromContext(r.Context())
	if !ok {
		httputil.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}

	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid document id"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, int64(h.maxSourceBytes+4096))
	var req updateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	if req.Content != nil && len(*req.Content) > h.maxSourceBytes {
		httputil.WriteJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "document content exceeds maximum size"})
		return
	}

	var current Document
	err = h.pool.QueryRow(r.Context(), `
		SELECT id, title, content, version, created_at, updated_at
		FROM documents
		WHERE id = $1 AND user_id = $2
	`, docID, sess.UserID).Scan(&current.ID, &current.Title, &current.Content, &current.Version, &current.CreatedAt, &current.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httputil.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "document not found"})
			return
		}
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load document"})
		return
	}

	if req.Version != nil && *req.Version != current.Version {
		httputil.WriteJSON(w, http.StatusConflict, map[string]any{
			"error":    "document was updated in another session; reload or merge changes",
			"document": current,
		})
		return
	}

	newTitle := current.Title
	if req.Title != nil {
		newTitle = sanitizeTitle(*req.Title)
	}
	newContent := current.Content
	if req.Content != nil {
		newContent = *req.Content
	}

	var updated Document
	err = h.pool.QueryRow(r.Context(), `
		UPDATE documents
		SET title = $1, content = $2, version = version + 1, updated_at = NOW()
		WHERE id = $3 AND user_id = $4 AND version = $5
		RETURNING id, title, content, version, created_at, updated_at
	`, newTitle, newContent, docID, sess.UserID, current.Version).Scan(
		&updated.ID, &updated.Title, &updated.Content, &updated.Version, &updated.CreatedAt, &updated.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httputil.WriteJSON(w, http.StatusConflict, map[string]string{"error": "concurrent modification detected, please retry"})
			return
		}
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save document"})
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{"document": updated})
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	sess, ok := auth.SessionFromContext(r.Context())
	if !ok {
		httputil.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}

	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid document id"})
		return
	}

	tag, err := h.pool.Exec(r.Context(), `
		DELETE FROM documents WHERE id = $1 AND user_id = $2
	`, docID, sess.UserID)
	if err != nil {
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete document"})
		return
	}
	if tag.RowsAffected() == 0 {
		httputil.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "document not found"})
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

