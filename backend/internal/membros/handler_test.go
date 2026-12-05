package membros

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	firebaseauth "firebase.google.com/go/v4/auth"
	"github.com/go-chi/chi/v5"

	fbclient "github.com/jassg-to/e-vinha/backend/internal/firebase"
	authmw "github.com/jassg-to/e-vinha/backend/internal/middleware"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Testes HTTP (httptest) da camada handler. Os que não precisam de papel real
// rodam sem emulator: o router é montado sem o auth middleware nem o
// InjectPrincipal, então o context não tem Principal — svc.fs nil é seguro.
// Os que verificam rejeição por papel (voluntario em PATCH/DELETE) e o
// caminho feliz completo passam pelo auth middleware + InjectPrincipal reais
// com um verifier stub + emulator (skip se offline — AD-008).

// stubVerifier sempre autentica com o UID dado. Cópia local do padrão de
// admin/handler_test.go.
type stubVerifier struct{ uid string }

func (s *stubVerifier) VerifyIDTokenAndCheckRevoked(_ context.Context, _ string) (*firebaseauth.Token, error) {
	return &firebaseauth.Token{UID: s.uid}, nil
}

var _ fbclient.TokenVerifier = (*stubVerifier)(nil)

var testPrincipal = pessoas.Principal{PessoaID: "pessoa-teste", Nome: "Pessoa Teste", Roles: map[string]string{"membros": "secretario"}}

func reqWithPrincipal(req *http.Request, pr pessoas.Principal) *http.Request {
	return req.WithContext(pessoas.WithPrincipal(req.Context(), pr))
}

func buildAuthedRouter(client *firestore.Client, svc *Service, verifier fbclient.TokenVerifier) http.Handler {
	r := chi.NewRouter()
	r.Use(authmw.Authenticator(verifier))
	r.Use(pessoas.InjectPrincipal(pessoas.NewService(client)))
	r.Mount("/", NewHandler(svc).Router())
	return r
}

// seedLoginWithRoles cria uma Pessoa com os roles dados e um users/{uid}
// apontando pra ela — shape novo da P5 (pessoas/{id}.roles + users/{uid}.pessoaId,
// não mais um único doc users/{uid}.roles).
func seedLoginWithRoles(t *testing.T, client *firestore.Client, uid string, roles map[string]string) string {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	pessoaRef := client.Collection(pessoas.Collection).NewDoc()
	if _, err := pessoaRef.Set(ctx, map[string]interface{}{
		"name": uid, "nameFold": uid, "nicknames": []string{}, "uids": []string{uid},
		"roles": roles, "createdAt": now, "createdBy": pessoaRef.ID, "updatedAt": now,
		"mergedInto": "", "contact": "", "phoneKey": "",
	}); err != nil {
		t.Fatalf("seed pessoa(%s): %v", uid, err)
	}
	if _, err := client.Collection("users").Doc(uid).Set(ctx, map[string]interface{}{
		"uid": uid, "displayName": uid, "pessoaId": pessoaRef.ID, "createdAt": now, "lastLoginAt": now,
	}); err != nil {
		t.Fatalf("seed user(%s): %v", uid, err)
	}
	return pessoaRef.ID
}

// seedSecretarioRouter semeia um login com roles.membros=secretario e devolve
// o router autenticado com esse uid — base dos happy-paths HTTP abaixo.
func seedSecretarioRouter(t *testing.T, client *firestore.Client, svc *Service, uid string) http.Handler {
	t.Helper()
	seedLoginWithRoles(t, client, uid, map[string]string{"membros": "secretario"})
	return buildAuthedRouter(client, svc, &stubVerifier{uid: uid})
}

// --- sem emulator: gate/decode antes de qualquer I/O (client nil seguro) ---

func TestHandler_CreateMembro_MalformedBody_Returns400(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_RegistrarRenovacao_MalformedBody_Returns400(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	req := httptest.NewRequest(http.MethodPost, "/m1/renovacoes", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_UpdateMembro_MalformedBody_Returns400(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	req := httptest.NewRequest(http.MethodPatch, "/m1", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_UnknownRoute_Returns404(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	req := httptest.NewRequest(http.MethodGet, "/rota-que-nao-existe/sub", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("esperava 404, veio %d", rec.Code)
	}
}

func TestHandler_ListMembros_NoUID_Returns403(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_GetMembro_NoUID_Returns403(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	req := httptest.NewRequest(http.MethodGet, "/m1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_CreateMembro_NoUID_Returns403(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	body, _ := json.Marshal(map[string]string{"pessoaId": "p1"})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_RegistrarRenovacao_NoUID_Returns403(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	body, _ := json.Marshal(map[string]int{"ano": 2026})
	req := httptest.NewRequest(http.MethodPost, "/m1/renovacoes", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_UpdateMembro_NoUID_Returns403(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	body, _ := json.Marshal(map[string]interface{}{"autorizaImagem": true})
	req := httptest.NewRequest(http.MethodPatch, "/m1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_DeleteMembro_NoUID_Returns403(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	req := httptest.NewRequest(http.MethodDelete, "/m1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// --- com emulator + auth middleware real: rejeição por papel e caminho feliz ---

func TestHandler_UpdateMembro_VoluntarioRole_Returns403(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Handler Voluntario", nil)
	m, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-secretaria", Roles: secretarioRoles()}, CreateMembroPayload{PessoaID: pid})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	seedLoginWithRoles(t, client, "uid-voluntario-h", map[string]string{"membros": "voluntario"})

	router := buildAuthedRouter(client, svc, &stubVerifier{uid: "uid-voluntario-h"})
	body, _ := json.Marshal(map[string]interface{}{"autorizaImagem": true})
	req := httptest.NewRequest(http.MethodPatch, "/"+m.ID, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_DeleteMembro_VoluntarioRole_Returns403(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Handler Voluntario Delete", nil)
	m, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-secretaria", Roles: secretarioRoles()}, CreateMembroPayload{PessoaID: pid})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	seedLoginWithRoles(t, client, "uid-voluntario-h2", map[string]string{"membros": "voluntario"})

	router := buildAuthedRouter(client, svc, &stubVerifier{uid: "uid-voluntario-h2"})
	req := httptest.NewRequest(http.MethodDelete, "/"+m.ID, nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_CreateMembro_SecretarioRole_Returns201(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()

	pid := createTestPessoa(t, client, "Handler Secretario Create", nil)
	seedLoginWithRoles(t, client, "uid-secretario-h", map[string]string{"membros": "secretario"})

	router := buildAuthedRouter(client, svc, &stubVerifier{uid: "uid-secretario-h"})
	body, _ := json.Marshal(map[string]string{"pessoaId": pid})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("esperava 201, veio %d: %s", rec.Code, rec.Body.String())
	}
	var view MembroView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if view.Name != "Handler Secretario Create" {
		t.Errorf("Name = %q, esperava Handler Secretario Create", view.Name)
	}
}

// --- Finding 5 (EvalReport): happy-path HTTP dos verbos além do 201 do create ---

func TestHandler_ListMembros_SecretarioRole_Returns200(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Lista Secretario", nil)
	if _, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-seed", Roles: secretarioRoles()}, CreateMembroPayload{PessoaID: pid}); err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	router := seedSecretarioRouter(t, client, svc, "uid-list-h")

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var views []MembroView
	if err := json.Unmarshal(rec.Body.Bytes(), &views); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(views) != 1 || views[0].Name != "Lista Secretario" {
		t.Errorf("esperava 1 membro 'Lista Secretario', veio %+v", views)
	}
}

func TestHandler_GetMembro_SecretarioRole_Returns200(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Get Secretario", nil)
	m, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-seed", Roles: secretarioRoles()}, CreateMembroPayload{PessoaID: pid})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	router := seedSecretarioRouter(t, client, svc, "uid-get-h")

	req := httptest.NewRequest(http.MethodGet, "/"+m.ID, nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var view MembroView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if view.ID != m.ID || view.Name != "Get Secretario" {
		t.Errorf("esperava membro %s 'Get Secretario', veio %+v", m.ID, view)
	}
}

func TestHandler_RegistrarRenovacao_SecretarioRole_Returns200(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Renova Secretario", nil)
	m, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-seed", Roles: secretarioRoles()},
		CreateMembroPayload{PessoaID: pid, DataRegistro: strPtr("2020-06-01")})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	router := seedSecretarioRouter(t, client, svc, "uid-renova-h")

	body, _ := json.Marshal(map[string]int{"ano": 2026})
	req := httptest.NewRequest(http.MethodPost, "/"+m.ID+"/renovacoes", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var view MembroView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !view.EmDia || len(view.Renovacoes) != 1 || view.Renovacoes[0].Ano != 2026 {
		t.Errorf("esperava emDia + renovação 2026, veio %+v", view)
	}
}

func TestHandler_UpdateMembro_SecretarioRole_Returns200(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Patch Secretario", nil)
	m, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-seed", Roles: secretarioRoles()}, CreateMembroPayload{PessoaID: pid})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	router := seedSecretarioRouter(t, client, svc, "uid-patch-h")

	body, _ := json.Marshal(map[string]interface{}{"endereco": "Rua Nova, 10", "autorizaImagem": true})
	req := httptest.NewRequest(http.MethodPatch, "/"+m.ID, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var view MembroView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if view.Endereco == nil || *view.Endereco != "Rua Nova, 10" || !view.AutorizaImagem {
		t.Errorf("esperava endereco atualizado + autorizaImagem, veio %+v", view)
	}
}

func TestHandler_DeleteMembro_SecretarioRole_Returns204(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()
	ctx := context.Background()

	pid := createTestPessoa(t, client, "Delete Secretario", nil)
	m, err := svc.CreateMembro(ctx, pessoas.Principal{PessoaID: "uid-seed", Roles: secretarioRoles()}, CreateMembroPayload{PessoaID: pid})
	if err != nil {
		t.Fatalf("CreateMembro: %v", err)
	}
	router := seedSecretarioRouter(t, client, svc, "uid-delete-h")

	req := httptest.NewRequest(http.MethodDelete, "/"+m.ID, nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("esperava 204, veio %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Errorf("esperava corpo vazio no 204, veio %q", rec.Body.String())
	}
	if _, err := client.Collection(Collection).Doc(m.ID).Get(ctx); err == nil {
		t.Errorf("esperava membro removido após DELETE")
	}
}

// telefone-padrao-busca-final passo 6: o contrato HTTP devolve `telefone` em
// E.164 para o secretário, tanto no create quanto no PATCH.
func TestHandler_Telefone_VoltaE164ParaSecretario(t *testing.T) {
	client, svc := setup(t)
	defer client.Close()

	pid := createTestPessoa(t, client, "Handler Telefone E164", nil)
	router := seedSecretarioRouter(t, client, svc, "uid-secretario-tel")

	do := func(method, path string, payload map[string]interface{}) MembroView {
		t.Helper()
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer valid-token")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
			t.Fatalf("%s %s: status %d: %s", method, path, rec.Code, rec.Body.String())
		}
		var v MembroView
		if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return v
	}

	created := do(http.MethodPost, "/", map[string]interface{}{"pessoaId": pid, "telefone": "(416) 555-7392"})
	if created.Telefone == nil || *created.Telefone != "+14165557392" {
		t.Errorf("create: telefone = %q, esperava +14165557392", deref(created.Telefone))
	}
	updated := do(http.MethodPatch, "/"+created.ID, map[string]interface{}{"telefone": "416 555 1234"})
	if updated.Telefone == nil || *updated.Telefone != "+14165551234" {
		t.Errorf("patch: telefone = %q, esperava +14165551234", deref(updated.Telefone))
	}
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}
