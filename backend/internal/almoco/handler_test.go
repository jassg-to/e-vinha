package almoco_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"cloud.google.com/go/firestore"
	firebaseauth "firebase.google.com/go/v4/auth"
	"github.com/go-chi/chi/v5"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	fbclient "github.com/jassg-to/e-vinha/backend/internal/firebase"
	authmw "github.com/jassg-to/e-vinha/backend/internal/middleware"
)

// Testes de nível HTTP (httptest) para a camada handler de almoco — espelham
// admin/handler_test.go. Exercitam Router, InjectCallerRoles, os 4 handlers,
// decode de body, e o mapeamento HTTPError→status (writeServiceError).
// Os que precisam de roles do chamador dão Skip sem emulador (via newTestClient);
// o caso 401 roda incondicionalmente porque o auth middleware barra antes do I/O.

// stubVerifier sempre valida e devolve o UID dado.
type stubVerifier struct{ uid string }

func (s *stubVerifier) VerifyIDToken(_ context.Context, _ string) (*firebaseauth.Token, error) {
	return &firebaseauth.Token{UID: s.uid}, nil
}

// failVerifier sempre falha — simula token inválido.
type failVerifier struct{}

func (f *failVerifier) VerifyIDToken(_ context.Context, _ string) (*firebaseauth.Token, error) {
	return nil, errors.New("invalid token")
}

var _ fbclient.TokenVerifier = (*stubVerifier)(nil)
var _ fbclient.TokenVerifier = (*failVerifier)(nil)

// buildHandlerRouter monta um Chi router com auth middleware + handler de almoco.
func buildHandlerRouter(svc *almoco.Service, verifier fbclient.TokenVerifier) http.Handler {
	r := chi.NewRouter()
	r.Use(authmw.Authenticator(verifier))
	r.Mount("/", almoco.NewHandler(svc).Router())
	return r
}

// seedUserDoc escreve users/{uid} com os roles dados, para InjectCallerRoles achar o doc.
func seedUserDoc(t *testing.T, client *firestore.Client, uid string, roles map[string]string) {
	t.Helper()
	rolesIface := make(map[string]interface{}, len(roles))
	for k, v := range roles {
		rolesIface[k] = v
	}
	if _, err := client.Collection("users").Doc(uid).Set(context.Background(), map[string]interface{}{
		"roles": rolesIface,
	}); err != nil {
		t.Fatalf("seedUserDoc(%s): %v", uid, err)
	}
}

func TestHandler_ListEventos_NoToken_Returns401(t *testing.T) {
	// Sem Firestore: o auth middleware rejeita antes de handler/service rodarem.
	svc := almoco.NewService(nil)
	router := buildHandlerRouter(svc, &failVerifier{})

	req := httptest.NewRequest(http.MethodGet, "/eventos", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("esperava 401, veio %d", rec.Code)
	}
}

func TestHandler_CreateEvento_MalformedBody_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	seedUserDoc(t, client, "uid-h-create", map[string]string{"almoco": "membro"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(svc, &stubVerifier{uid: "uid-h-create"})

	req := httptest.NewRequest(http.MethodPost, "/eventos", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_UpdateEvento_MalformedBody_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	seedUserDoc(t, client, "uid-h-update", map[string]string{"almoco": "membro"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(svc, &stubVerifier{uid: "uid-h-update"})

	req := httptest.NewRequest(http.MethodPatch, "/eventos/some-id", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_ListEventos_NoAlmocoRole_Returns403(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	// Usuário sem roles.almoco → InjectCallerRoles injeta roles vazio → 403.
	seedUserDoc(t, client, "uid-h-noperm", map[string]string{"gestao": "admin"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(svc, &stubVerifier{uid: "uid-h-noperm"})

	req := httptest.NewRequest(http.MethodGet, "/eventos", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_Lifecycle_HappyPath(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")

	svc := almoco.NewService(client)
	router := buildHandlerRouter(svc, &stubVerifier{uid: "uid-h-happy"})

	// ensureUser re-seeds antes de cada request: o pacote admin roda em paralelo
	// via `go test ./...` e também chama clearCollection("users"), o que pode
	// deletar o documento entre sub-requests do mesmo teste.
	ensureUser := func() {
		seedUserDoc(t, client, "uid-h-happy", map[string]string{"almoco": "membro"})
	}

	// POST /eventos → 201
	ensureUser()
	body, _ := json.Marshal(fullCreate(dateOffset(t, 30)))
	req := httptest.NewRequest(http.MethodPost, "/eventos", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST: esperava 201, veio %d: %s", rec.Code, rec.Body.String())
	}
	var created almoco.Evento
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.ID == "" {
		t.Fatal("evento criado sem id")
	}

	// GET /eventos → 200, 1 item
	ensureUser()
	req = httptest.NewRequest(http.MethodGet, "/eventos", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET: esperava 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var list []almoco.Evento
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("esperava 1 evento, veio %d", len(list))
	}

	// PATCH /eventos/{id} → 200
	ensureUser()
	patch, _ := json.Marshal(almoco.UpdateEventoPayload{PrecoAdulto: intPtr(3000)})
	req = httptest.NewRequest(http.MethodPatch, "/eventos/"+created.ID, bytes.NewReader(patch))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH: esperava 200, veio %d: %s", rec.Code, rec.Body.String())
	}

	// DELETE /eventos/{id} → 200
	ensureUser()
	req = httptest.NewRequest(http.MethodDelete, "/eventos/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE: esperava 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var delRes almoco.DeleteEventoResult
	if err := json.Unmarshal(rec.Body.Bytes(), &delRes); err != nil {
		t.Fatalf("decode delete: %v", err)
	}
	if delRes.EventoID != created.ID {
		t.Errorf("eventoId = %q, esperava %q", delRes.EventoID, created.ID)
	}
}

// TestHandler_RevokePayment_NonNumericIndex_Returns400 verifica que {index} não-numérico → 400.
// Emulator-gated: buildHandlerRouter aplica InjectCallerRoles → exige client Firestore real.
func TestHandler_RevokePayment_NonNumericIndex_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	seedUserDoc(t, client, "uid-h-revoke", map[string]string{"almoco": "membro"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(svc, &stubVerifier{uid: "uid-h-revoke"})

	body, _ := json.Marshal(almoco.RevokePaymentPayload{
		Expected:      almoco.Payment{Method: "dinheiro", Amount: 1000},
		ExpectedCount: 1,
	})
	req := httptest.NewRequest(http.MethodDelete,
		"/eventos/ev-1/reservas/rsv-1/pagamentos/abc", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// TestHandler_EditPayment_NonNumericIndex_Returns400 verifica que {index} não-numérico → 400.
// Emulator-gated: mesmo padrão do teste de revogar.
func TestHandler_EditPayment_NonNumericIndex_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	seedUserDoc(t, client, "uid-h-edit", map[string]string{"almoco": "membro"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(svc, &stubVerifier{uid: "uid-h-edit"})

	body, _ := json.Marshal(almoco.EditPaymentPayload{
		Expected:      almoco.Payment{Method: "dinheiro", Amount: 1000},
		ExpectedCount: 1,
		Method:        "square",
		Amount:        500,
	})
	req := httptest.NewRequest(http.MethodPatch,
		"/eventos/ev-1/reservas/rsv-1/pagamentos/xyz", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// TestHandler_RevokePayment_MalformedBody_Returns400 verifica body inválido → 400.
// Emulator-gated: mesmo padrão.
func TestHandler_RevokePayment_MalformedBody_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	seedUserDoc(t, client, "uid-h-revoke-body", map[string]string{"almoco": "membro"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(svc, &stubVerifier{uid: "uid-h-revoke-body"})

	req := httptest.NewRequest(http.MethodDelete,
		"/eventos/ev-1/reservas/rsv-1/pagamentos/0", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// TestHandler_EditPayment_MalformedBody_Returns400 verifica body inválido → 400.
// Emulator-gated: mesmo padrão.
func TestHandler_EditPayment_MalformedBody_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	seedUserDoc(t, client, "uid-h-edit-body", map[string]string{"almoco": "membro"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(svc, &stubVerifier{uid: "uid-h-edit-body"})

	req := httptest.NewRequest(http.MethodPatch,
		"/eventos/ev-1/reservas/rsv-1/pagamentos/0", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// TestCallerRoles_NonexistentUser_ReturnsError cobre o ramo err != nil de
// CallerRoles (doc users/{uid} ausente → erro propagado).
func TestCallerRoles_NonexistentUser_ReturnsError(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "users")

	svc := almoco.NewService(client)
	if _, err := svc.CallerRoles(context.Background(), "uid-inexistente"); err == nil {
		t.Error("esperava erro para usuário inexistente, veio nil")
	}
}
