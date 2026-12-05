package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"firebase.google.com/go/v4/auth"
	fbclient "github.com/jassg-to/e-vinha/backend/internal/firebase"
	"github.com/jassg-to/e-vinha/backend/internal/middleware"
)

// mockVerifier implements firebase.TokenVerifier for testing.
type mockVerifier struct {
	token *auth.Token
	err   error
}

func (m *mockVerifier) VerifyIDTokenAndCheckRevoked(_ context.Context, _ string) (*auth.Token, error) {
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

// Token revogado (revokeRefreshTokens): o SDK devolve erro de ID token revogado
// e o middleware precisa responder 401.
func TestAuthenticator_RevokedToken(t *testing.T) {
	mw := middleware.Authenticator(&mockVerifier{err: errors.New("ID token has been revoked")})
	nextCalled := false
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		okHandler(w, r)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer revoked-token")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
	if nextCalled {
		t.Error("handler seguinte não deveria rodar com token revogado")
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

func TestAuthenticator_ValidToken_InjectsExpires(t *testing.T) {
	wantExp := time.Now().Add(30 * time.Minute).Truncate(time.Second)
	var gotExp time.Time
	handler := middleware.Authenticator(&mockVerifier{token: &auth.Token{UID: "user-abc-123", Expires: wantExp.Unix()}})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotExp = middleware.TokenExpiresFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !gotExp.Equal(wantExp) {
		t.Errorf("expected exp %v, got %v", wantExp, gotExp)
	}
}

func TestAuthenticator_Profile_FromVerifiedClaims(t *testing.T) {
	cases := []struct {
		name      string
		claims    map[string]interface{}
		wantEmail string
	}{
		{"email verificado", map[string]interface{}{"name": "Ana", "picture": "https://p", "email": "ana@x.ca", "email_verified": true}, "ana@x.ca"},
		{"email não verificado é descartado", map[string]interface{}{"name": "Ana", "picture": "https://p", "email": "ana@x.ca", "email_verified": false}, ""},
		{"sem email_verified é descartado", map[string]interface{}{"name": "Ana", "picture": "https://p", "email": "ana@x.ca"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got middleware.Profile
			handler := middleware.Authenticator(&mockVerifier{token: &auth.Token{UID: "u", Claims: tc.claims}})(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					got = middleware.ProfileFromContext(r.Context())
				}),
			)
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Authorization", "Bearer valid-token")
			handler.ServeHTTP(httptest.NewRecorder(), req)

			want := middleware.Profile{DisplayName: "Ana", Email: tc.wantEmail, PhotoURL: "https://p"}
			if got != want {
				t.Errorf("profile = %+v, want %+v", got, want)
			}
		})
	}
}
