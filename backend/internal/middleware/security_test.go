package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRequireCSRFHeader(t *testing.T) {
	okHandler := RequireCSRFHeader(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// GET should pass without header
	req := httptest.NewRequest(http.MethodGet, "/api/documents", nil)
	rec := httptest.NewRecorder()
	okHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET, got %d", rec.Code)
	}

	// POST without header should be forbidden
	req = httptest.NewRequest(http.MethodPost, "/api/documents", nil)
	rec = httptest.NewRecorder()
	okHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on POST without CSRF header, got %d", rec.Code)
	}

	// POST with header should pass
	req = httptest.NewRequest(http.MethodPost, "/api/documents", nil)
	req.Header.Set("X-Requested-With", "OpenLaTeX")
	rec = httptest.NewRecorder()
	okHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on POST with CSRF header, got %d", rec.Code)
	}
}

func TestRateLimiter(t *testing.T) {
	rl := NewRateLimiter(2, time.Minute)
	if !rl.Allow("1.2.3.4") || !rl.Allow("1.2.3.4") {
		t.Fatal("expected first two requests to be allowed")
	}
	if rl.Allow("1.2.3.4") {
		t.Fatal("expected third request to be rate-limited")
	}
	if !rl.Allow("5.6.7.8") {
		t.Fatal("expected different IP to be allowed")
	}
}
