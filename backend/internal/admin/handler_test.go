package admin_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	firebaseauth "firebase.google.com/go/v4/auth"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/jassg-to/e-vinha/backend/internal/admin"
	fbclient "github.com/jassg-to/e-vinha/backend/internal/firebase"
	authmw "github.com/jassg-to/e-vinha/backend/internal/middleware"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// stubVerifier always succeeds and returns the given UID (e expiração, usada
// pelos testes de stream — Passo 11).
type stubVerifier struct {
	uid     string
	expires int64
	claims  map[string]interface{}
}

func (s *stubVerifier) VerifyIDTokenAndCheckRevoked(_ context.Context, _ string) (*firebaseauth.Token, error) {
	return &firebaseauth.Token{UID: s.uid, Expires: s.expires, Claims: s.claims}, nil
}

// failVerifier always returns an error.
type failVerifier struct{}

func (f *failVerifier) VerifyIDTokenAndCheckRevoked(_ context.Context, _ string) (*firebaseauth.Token, error) {
	return nil, errors.New("invalid token")
}

var _ fbclient.TokenVerifier = (*stubVerifier)(nil)
var _ fbclient.TokenVerifier = (*failVerifier)(nil)

// buildTestRouter monta o mesmo encadeamento de main.go: auth middleware →
// pessoas.InjectPrincipal (D2, só injeta) → admin.Router() (RequirePrincipal
// no lugar de InjectCallerInfo). O PATCH de papéis não vive mais em
// admin.Router() (Step 14): é montado aqui como pessoas.Router faria de
// verdade, via RolesHandler() exportado.
func buildTestRouter(svc *admin.Service, pessoasSvc *pessoas.Service, verifier fbclient.TokenVerifier) http.Handler {
	r := chi.NewRouter()
	r.Use(authmw.Authenticator(verifier))
	r.Use(pessoas.InjectPrincipal(pessoasSvc))
	r.Mount("/", admin.NewHandler(svc).Router())
	r.Group(func(r chi.Router) {
		r.Use(pessoas.RequirePrincipal())
		r.Patch("/pessoas/{pessoaId}/roles", admin.NewHandler(svc).RolesHandler())
	})
	return r
}

func TestHandler_SyncUser_NoToken_Returns401(t *testing.T) {
	// No Firestore needed: auth middleware rejects before the handler/service run.
	svc := admin.NewService(nil)
	router := buildTestRouter(svc, pessoas.NewService(nil), &failVerifier{})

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
	clearAllP5(t, client)

	svc := admin.NewService(client)
	router := buildTestRouter(svc, pessoas.NewService(client), &stubVerifier{uid: "uid-handler-sync"})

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

// Corpo forjado não vira identidade: nome/e-mail/foto gravados em users/{uid}
// e na Pessoa nova vêm dos claims do token verificado (auditoria 2026-10-29).
func TestHandler_SyncUser_IgnoresForgedBody(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	verifier := &stubVerifier{uid: "uid-forjado", claims: map[string]interface{}{
		"name": "Estranho", "email": "estranho@exemplo.test", "email_verified": true, "picture": "https://foto",
	}}
	router := buildTestRouter(svc, pessoas.NewService(client), verifier)

	body := bytes.NewBufferString(`{"displayName":"Elise (Gestão)","email":"gestao@example.com","photoURL":""}`)
	req := httptest.NewRequest(http.MethodPost, "/auth/sync", body)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var sessao admin.SessaoDoc
	if err := json.NewDecoder(rec.Body).Decode(&sessao); err != nil {
		t.Fatal(err)
	}
	if sessao.Nome != "Estranho" {
		t.Errorf("nome da Pessoa = %q, want %q (do token)", sessao.Nome, "Estranho")
	}
	snap, err := client.Collection("users").Doc("uid-forjado").Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for campo, want := range map[string]string{"displayName": "Estranho", "email": "estranho@exemplo.test", "photoURL": "https://foto"} {
		if got, _ := snap.Data()[campo].(string); got != want {
			t.Errorf("users/{uid}.%s = %q, want %q (do token)", campo, got, want)
		}
	}
}

// Sem corpo nenhum (o SPA não manda mais perfil) o sync segue 200.
func TestHandler_SyncUser_NoBody_Returns200(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	router := buildTestRouter(svc, pessoas.NewService(client), &stubVerifier{uid: "uid-sem-corpo"})

	req := httptest.NewRequest(http.MethodPost, "/auth/sync", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_ReresolveSessao_NoToken_Returns401(t *testing.T) {
	svc := admin.NewService(nil)
	router := buildTestRouter(svc, pessoas.NewService(nil), &failVerifier{})

	req := httptest.NewRequest(http.MethodPost, "/auth/reresolve", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

// TestHandler_ReresolveSessao_SemPrincipalResolvel_NaoBarradoPor403 prova que
// /auth/reresolve está FORA do Group de RequirePrincipal (D6): um uid cujo
// ResolvePrincipal devolveria Principal{} (sem pessoaId, aqui simulado por
// users/{uid} sem pessoaId) chegaria com 403 se a rota estivesse dentro do
// Group. Em vez disso o handler roda e a resposta vem do SERVICE (409 —
// "não foi possível resolver a identidade" — não do middleware).
func TestHandler_ReresolveSessao_SemPrincipalResolvel_NaoBarradoPor403(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)
	ctx := context.Background()

	if _, err := client.Collection("users").Doc("uid-handler-reresolve-sem-pessoa").Set(ctx, map[string]interface{}{
		"uid": "uid-handler-reresolve-sem-pessoa", "displayName": "Sem Pessoa Handler", "email": "semp@test.com",
	}); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	svc := admin.NewService(client)
	router := buildTestRouter(svc, pessoas.NewService(client), &stubVerifier{uid: "uid-handler-reresolve-sem-pessoa"})

	req := httptest.NewRequest(http.MethodPost, "/auth/reresolve", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code == http.StatusForbidden {
		t.Fatalf("recebeu 403 — a rota está dentro do Group de RequirePrincipal, deveria estar fora (D6)")
	}
	if rec.Code != http.StatusConflict {
		t.Errorf("expected 409 (do service, não do middleware), got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_PatchRoles_MalformedBody_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearAllP5(t, client)

	svc := admin.NewService(client)
	pessoasSvc := pessoas.NewService(client)
	ctx := context.Background()
	// Seed admin so RequirePrincipal resolve um Principal não-vazio (gate
	// passa) e o corpo malformado é o que barra a requisição, não o 403.
	admDoc, err := svc.SyncUser(ctx, "uid-admin-h", "Admin", "admin@handler.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}

	router := buildTestRouter(svc, pessoasSvc, &stubVerifier{uid: "uid-admin-h"})

	req := httptest.NewRequest(http.MethodPatch, "/pessoas/"+admDoc.PessoaID+"/roles",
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
	clearAllP5(t, client)

	svc := admin.NewService(client)
	pessoasSvc := pessoas.NewService(client)
	ctx := context.Background()
	// First user → admin; second has empty roles (no gestao).
	if _, err := svc.SyncUser(ctx, "uid-admin-h2", "Admin", "admin2@handler.com", ""); err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	if _, err := svc.SyncUser(ctx, "uid-worker-h", "Worker", "worker@handler.com", ""); err != nil {
		t.Fatalf("seed worker: %v", err)
	}

	router := buildTestRouter(svc, pessoasSvc, &stubVerifier{uid: "uid-worker-h"})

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
	clearAllP5(t, client)

	svc := admin.NewService(client)
	pessoasSvc := pessoas.NewService(client)
	ctx := context.Background()
	// Seed admin, then promote a second user to delegador via PatchRoles.
	admDoc, err := svc.SyncUser(ctx, "uid-admin-h3", "Admin", "admin3@handler.com", "")
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	delegDoc, err := svc.SyncUser(ctx, "uid-delegador-h", "Delegador", "delegador@handler.com", "")
	if err != nil {
		t.Fatalf("seed delegador: %v", err)
	}
	if _, err := svc.PatchRoles(ctx, pr(admDoc.PessoaID, admDoc.Nome, map[string]string{"gestao": "admin"}), delegDoc.PessoaID,
		admin.RolesPayload{Gestao: json.RawMessage(`"delegador"`)}); err != nil {
		t.Fatalf("promote to delegador: %v", err)
	}

	router := buildTestRouter(svc, pessoasSvc, &stubVerifier{uid: "uid-delegador-h"})

	req := httptest.NewRequest(http.MethodGet, "/audit", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", rec.Code)
	}
}

// --- Passo 11: TestHandler_Stream* (sem emulador, R2-B2) ---
//
// Router próprio destes testes: buildTestRouter usa pessoas.InjectPrincipal,
// que chama ResolvePrincipal (leitura do Firestore) — inaceitável para um
// teste "sem emulador". Aqui o Principal é injetado fixo via
// pessoas.WithPrincipal, e o router monta chimw.Logger de propósito (prova
// que o Flush do sseSink atravessa o wrapper do Logger, D5/§Contrato).

// comPrincipalFixo injeta um Principal já resolvido no context — substitui
// pessoas.InjectPrincipal (que exigiria Firestore) nestes testes.
func comPrincipalFixo(pr pessoas.Principal) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(pessoas.WithPrincipal(r.Context(), pr)))
		})
	}
}

// buildStreamTestRouter monta o encadeamento do Passo 11: chimw.Logger →
// Authenticator → Principal fixo → RequirePrincipal → admin.Router(). Um
// streamer nil resulta em NewHandler sem ComStream (503 esperado).
func buildStreamTestRouter(pr pessoas.Principal, verifier fbclient.TokenVerifier, streamer admin.UsuariosStreamer) http.Handler {
	r := chi.NewRouter()
	r.Use(chimw.Logger)
	r.Use(authmw.Authenticator(verifier))
	r.Use(comPrincipalFixo(pr))
	r.Use(pessoas.RequirePrincipal())

	h := admin.NewHandler(admin.NewService(nil))
	if streamer != nil {
		h = h.ComStream(streamer)
	}
	r.Mount("/", h.Router())
	return r
}

// fakeStreamer implementa admin.UsuariosStreamer sem tocar o Firestore:
// Abrir sempre passa; Sessao manda um evento "lista" e bloqueia até o ctx
// cancelar — o suficiente para provar que o flush do handler chega ao
// cliente antes do fim da resposta (R2-B2, "prova o flush").
type fakeStreamer struct{}

func (f *fakeStreamer) Abrir(ctx context.Context, pr pessoas.Principal) error {
	return nil
}

func (f *fakeStreamer) Sessao(ctx context.Context, pr pessoas.Principal, tokenExp time.Time, sink admin.EventoSink) error {
	if err := sink.Evento("lista", []int{}); err != nil {
		return err
	}
	<-ctx.Done()
	return nil
}

func TestHandler_Stream_SemGestao_Retorna403(t *testing.T) {
	pr := pessoas.Principal{UID: "u-sem-gestao", PessoaID: "p-sem-gestao", Nome: "Sem Gestao", Roles: map[string]string{}}
	// admin.NewStreamService(nil, nil, nil): sem ComStream a rota daria 503
	// antes do gate, então o 403 precisa vir de um streamer de verdade (o
	// construtor de produção aceita nil porque não faz I/O na construção).
	router := buildStreamTestRouter(pr, &stubVerifier{uid: "u-sem-gestao"}, admin.NewStreamService(nil, nil, nil))

	req := httptest.NewRequest(http.MethodGet, "/users/stream", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_Stream_SemComStream_Retorna503(t *testing.T) {
	pr := pessoas.Principal{UID: "u-sem-stream", PessoaID: "p-sem-stream", Nome: "Com Gestao", Roles: map[string]string{"gestao": "admin"}}
	router := buildStreamTestRouter(pr, &stubVerifier{uid: "u-sem-stream"}, nil)

	req := httptest.NewRequest(http.MethodGet, "/users/stream", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_Stream_ComStreamerFake_HeadersEEventoAtravessamOFlush(t *testing.T) {
	pr := pessoas.Principal{UID: "u-gestao", PessoaID: "p-gestao", Nome: "Gestao", Roles: map[string]string{"gestao": "admin"}}
	router := buildStreamTestRouter(pr, &stubVerifier{uid: "u-gestao"}, &fakeStreamer{})

	server := httptest.NewServer(router)
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/users/stream", nil)
	if err != nil {
		t.Fatalf("montar request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer valid-token")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /users/stream: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q", ct)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control = %q", cc)
	}
	if xb := resp.Header.Get("X-Accel-Buffering"); xb != "no" {
		t.Errorf("X-Accel-Buffering = %q", xb)
	}

	reader := bufio.NewReader(resp.Body)
	achouLista := false
	deadlineCh := time.After(5 * time.Second)
	linhas := make(chan string, 1)
	erros := make(chan error, 1)
	go func() {
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				erros <- err
				return
			}
			linhas <- line
		}
	}()
	for !achouLista {
		select {
		case line := <-linhas:
			if strings.HasPrefix(line, "event: lista") {
				achouLista = true
			}
		case err := <-erros:
			t.Fatalf("lendo o corpo antes do evento lista: %v", err)
		case <-deadlineCh:
			t.Fatal("timeout esperando o evento \"lista\" — flush não atravessou o wrapper do chi?")
		}
	}
}
