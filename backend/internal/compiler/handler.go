package compiler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"openlatex/backend/internal/auth"
	"openlatex/backend/internal/httputil"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	pool           *pgxpool.Pool
	httpClient     *http.Client
	compilerURL    string
	sem            chan struct{}
	compileTimeout time.Duration
	maxSourceBytes int
}

func NewHandler(pool *pgxpool.Pool, compilerURL string, maxConcurrent int, timeout time.Duration, maxSourceBytes int) *Handler {
	return &Handler{
		pool:        pool,
		compilerURL: strings.TrimRight(compilerURL, "/"),
		httpClient: &http.Client{
			Timeout: timeout + 10*time.Second,
		},
		sem:            make(chan struct{}, maxConcurrent),
		compileTimeout: timeout,
		maxSourceBytes: maxSourceBytes,
	}
}

type compileReq struct {
	Source string `json:"source"`
}

type workerReq struct {
	Source         string `json:"source"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

type workerResp struct {
	Success   bool   `json:"success"`
	PDFBase64 string `json:"pdf_base64,omitempty"`
	Log       string `json:"log"`
	Error     string `json:"error,omitempty"`
}

func (h *Handler) Compile(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.SessionFromContext(r.Context()); !ok {
		httputil.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, int64(h.maxSourceBytes+4096))
	var req compileReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid compile payload"})
		return
	}
	if len(req.Source) == 0 {
		httputil.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "source cannot be empty"})
		return
	}
	if len(req.Source) > h.maxSourceBytes {
		httputil.WriteJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "source exceeds maximum size"})
		return
	}

	resp, err := h.invokeCompiler(r.Context(), req.Source)
	if err != nil {
		httputil.WriteJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	httputil.WriteJSON(w, http.StatusOK, resp)
}

var filenameSanitizer = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func safePDFFilename(title string) string {
	clean := filenameSanitizer.ReplaceAllString(strings.TrimSpace(title), "_")
	clean = strings.Trim(clean, "._-")
	if clean == "" {
		clean = "document"
	}
	if len(clean) > 80 {
		clean = clean[:80]
	}
	return clean + ".pdf"
}

func (h *Handler) ExportPDF(w http.ResponseWriter, r *http.Request) {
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

	var title, content string
	err = h.pool.QueryRow(r.Context(), `
		SELECT title, content FROM documents WHERE id = $1 AND user_id = $2
	`, docID, sess.UserID).Scan(&title, &content)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httputil.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "document not found"})
			return
		}
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load document"})
		return
	}

	// Allow optional unsaved source override in body so Export works immediately.
	if r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, int64(h.maxSourceBytes+4096))
		var override compileReq
		if err := json.NewDecoder(r.Body).Decode(&override); err == nil && len(override.Source) > 0 {
			content = override.Source
		}
	}

	resp, err := h.invokeCompiler(r.Context(), content)
	if err != nil {
		httputil.WriteJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	if !resp.Success || resp.PDFBase64 == "" {
		httputil.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error": resp.Error,
			"log":   resp.Log,
		})
		return
	}

	pdfBytes, err := base64.StdEncoding.DecodeString(resp.PDFBase64)
	if err != nil {
		httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to decode generated PDF"})
		return
	}

	filename := safePDFFilename(title)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdfBytes)
}

func (h *Handler) invokeCompiler(ctx context.Context, source string) (*workerResp, error) {
	select {
	case h.sem <- struct{}{}:
		defer func() { <-h.sem }()
	case <-ctx.Done():
		return nil, fmt.Errorf("compile queue cancelled")
	}

	payload, _ := json.Marshal(workerReq{
		Source:         source,
		TimeoutSeconds: int(h.compileTimeout.Seconds()),
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.compilerURL+"/compile", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("build compiler request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := h.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("compiler service unavailable")
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, 25*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("failed reading compiler response")
	}

	var out workerResp
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("invalid compiler response")
	}
	return &out, nil
}

