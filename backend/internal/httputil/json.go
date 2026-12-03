// Package httputil provides shared JSON response and request helpers used across API handlers.
package httputil

import (
	"encoding/json"
	"net/http"
)

// WriteJSON sends a JSON response with the given HTTP status code.
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// WriteError sends a consistent JSON error object: {"error": "..."}.
func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, map[string]string{"error": message})
}
