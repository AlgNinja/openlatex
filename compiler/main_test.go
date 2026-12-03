package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleHealth(t *testing.T) {
	srv := newCompilerServer()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	srv.handleHealth(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("unexpected health body: %s", rec.Body.String())
	}
}

func TestHandleCompileValidation(t *testing.T) {
	srv := newCompilerServer()
	srv.maxSourceBytes = 100

	// Empty source
	body, _ := json.Marshal(compileRequest{Source: ""})
	req := httptest.NewRequest(http.MethodPost, "/compile", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.handleCompile(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty source, got %d", rec.Code)
	}

	// Oversized source
	body, _ = json.Marshal(compileRequest{Source: strings.Repeat("a", 150)})
	req = httptest.NewRequest(http.MethodPost, "/compile", bytes.NewReader(body))
	rec = httptest.NewRecorder()
	srv.handleCompile(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized source, got %d", rec.Code)
	}
}
