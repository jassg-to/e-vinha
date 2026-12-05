package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

// /healthz é pública e sem I/O: o router de teste não tem auth nem cliente
// Firebase, então qualquer dependência nelas derrubaria o teste.
func TestHealthz(t *testing.T) {
	r := chi.NewRouter()
	r.Get("/healthz", healthz)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, quer 200", rec.Code)
	}
	if got := rec.Body.String(); got != "ok" {
		t.Fatalf("corpo = %q, quer %q", got, "ok")
	}
}
