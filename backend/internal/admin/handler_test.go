package admin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	firebaseauth "firebase.google.com/go/v4/auth"
	"github.com/go-chi/chi/v5"
	"github.com/jassg-to/e-vinha/backend/internal/admin"
	fbclient "github.com/jassg-to/e-vinha/backend/internal/firebase"
	authmw "github.com/jassg-to/e-vinha/backend/internal/middleware"
)

// stubVerifier always succeeds and returns the given UID.
type stubVerifier struct{ uid string }

func (s *stubVerifier) VerifyIDToken(_ context.Context, _ string) (*firebaseauth.Token, error) {
	return &firebaseauth.Token{UID: s.uid}, nil
}

// failVerifier always returns an error.
type failVerifier struct{}

func (f *failVerifier) VerifyIDToken(_ context.Context, _ string) (*firebaseauth.Token, error) {
	return nil, errors.New("invalid token")
}

var _ fbclient.TokenVerifier = (*stubVerifier)(nil)
var _ fbclient.TokenVerifier = (*failVerifier)(nil)

// buildTestRouter creates a Chi router with the auth middleware + admin handler.
func buildTestRouter(svc *admin.Service, verifier fbclient.TokenVerifier) http.Handler {
	r := chi.NewRouter()
	r.Use(authmw.Authenticator(verifier))
	r.Mount("/", admin.NewHandler(svc).Router())
	return r
}

func TestHandler_SyncUser_NoToken_Returns401(t *testing.T) {
	// No Firestore needed: auth middleware rejects before the handler/service run.
	svc := admin.NewService(nil)
	router := buildTestRouter(svc, &failVerifier{})

	req := httptest.NewRequest(http.MethodPost, "/auth/sync",
		bytes.NewBufferString(`{"displayName":"A","email":"a@b.com","photoURL":""}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestHandler_SyncUser_ValidToken_Returns200(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "users")
	clearCollection(t, client, "audit")

	svc := admin.NewService(client)
	router := buildTestRouter(svc, &stubVerifier{uid: "uid-handler-sync"})

	body := bytes.NewBufferString(`{"displayName":"Handler Test","email":"handler@test.com","photoURL":""}`)
	req := httptest.NewRequest(http.MethodPost, "/auth/sync", body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_PatchRoles_MalformedBody_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "users")
	clearCollection(t, client, "audit")

	svc := admin.NewService(client)
	ctx := context.Background()
	// Seed admin so InjectCallerInfo finds a valid doc.
	svc.SyncUser(ctx, "uid-admin-h", "Admin", "admin@handler.com", "")

	router := buildTestRouter(svc, &stubVerifier{uid: "uid-admin-h"})

	req := httptest.NewRequest(http.MethodPatch, "/users/uid-target/roles",
		bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_ListUsers_NoGestaoRole_Returns403(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "users")
	clearCollection(t, client, "audit")

	svc := admin.NewService(client)
	ctx := context.Background()
	// First user → admin; second has empty roles (no gestao).
	svc.SyncUser(ctx, "uid-admin-h2", "Admin", "admin2@handler.com", "")
	svc.SyncUser(ctx, "uid-worker-h", "Worker", "worker@handler.com", "")

	router := buildTestRouter(svc, &stubVerifier{uid: "uid-worker-h"})

	req := httptest.NewRequest(http.MethodGet, "/users", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", rec.Code)
	}
}

func TestHandler_GetAudit_DelegadorRole_Returns403(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "users")
	clearCollection(t, client, "audit")

	svc := admin.NewService(client)
	ctx := context.Background()
	// Seed admin, then promote a second user to delegador via PatchRoles.
	svc.SyncUser(ctx, "uid-admin-h3", "Admin", "admin3@handler.com", "")
	svc.SyncUser(ctx, "uid-delegador-h", "Delegador", "delegador@handler.com", "")
	if _, err := svc.PatchRoles(ctx, "uid-admin-h3",
		map[string]string{"gestao": "admin"}, "uid-delegador-h",
		admin.RolesPayload{Gestao: json.RawMessage(`"delegador"`)}); err != nil {
		t.Fatalf("promote to delegador: %v", err)
	}

	router := buildTestRouter(svc, &stubVerifier{uid: "uid-delegador-h"})

	req := httptest.NewRequest(http.MethodGet, "/audit", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", rec.Code)
	}
}
