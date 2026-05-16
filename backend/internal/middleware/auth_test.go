package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"firebase.google.com/go/v4/auth"
	fbclient "github.com/jassg-to/e-vinha/backend/internal/firebase"
	"github.com/jassg-to/e-vinha/backend/internal/middleware"
)

// mockVerifier implements firebase.TokenVerifier for testing.
type mockVerifier struct {
	token *auth.Token
	err   error
}

func (m *mockVerifier) VerifyIDToken(_ context.Context, _ string) (*auth.Token, error) {
	return m.token, m.err
}

var _ fbclient.TokenVerifier = (*mockVerifier)(nil)

func okHandler(w http.ResponseWriter, r *http.Request) {
	uid := middleware.UIDFromContext(r.Context())
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(uid))
}

func TestAuthenticator_MissingHeader(t *testing.T) {
	mw := middleware.Authenticator(&mockVerifier{})
	handler := mw(http.HandlerFunc(okHandler))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestAuthenticator_MalformedToken(t *testing.T) {
	mw := middleware.Authenticator(&mockVerifier{err: errors.New("invalid token")})
	handler := mw(http.HandlerFunc(okHandler))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer bad-token")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestAuthenticator_ValidToken_InjectsUID(t *testing.T) {
	const wantUID = "user-abc-123"
	mw := middleware.Authenticator(&mockVerifier{token: &auth.Token{UID: wantUID}})
	handler := mw(http.HandlerFunc(okHandler))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
	if got := rec.Body.String(); got != wantUID {
		t.Errorf("expected UID %q in body, got %q", wantUID, got)
	}
}
