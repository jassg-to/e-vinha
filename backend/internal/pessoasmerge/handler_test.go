package pessoasmerge

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Testes HTTP (httptest) da camada handler — sem emulator: svc.fs fica nil
// seguro para os casos de validação/gate. O router aplica pessoas.RequirePrincipal
// (D11) no lugar de onde estava InjectCallerRoles, montado no NÍVEL RAIZ do
// router (não num sub-Group) — inclusive rotas desconhecidas passam pelo
// middleware antes do 404 do chi. pessoas.WithPrincipal injeta um Principal
// já resolvido no context, sem depender do emulator.

var testPrincipal = pessoas.Principal{PessoaID: "pessoa-teste", Nome: "Pessoa Teste", Roles: map[string]string{"gestao": "admin"}}

func reqWithPrincipal(req *http.Request, pr pessoas.Principal) *http.Request {
	return req.WithContext(pessoas.WithPrincipal(req.Context(), pr))
}

func TestHandler_Preview_NoParams_Returns400(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	req := httptest.NewRequest(http.MethodGet, "/preview", nil)
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_Preview_OnlyTargetId_Returns400(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	req := httptest.NewRequest(http.MethodGet, "/preview?targetId=t1", nil)
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// GET com os dois params, sem Principal → 403 (RequirePrincipal barra antes
// de qualquer validação de handler — D11).
func TestHandler_Preview_NoPrincipal_Returns403(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	req := httptest.NewRequest(http.MethodGet, "/preview?targetId=t1&duplicateId=d1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_Merge_MalformedBody_Returns400(t *testing.T) {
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

// POST válido sem Principal → 403 (gate antes de qualquer I/O).
func TestHandler_Merge_NoPrincipal_Returns403(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	body, _ := json.Marshal(MergePessoasPayload{TargetID: "t1", DuplicateID: "d1", Name: OrigemTarget, Contact: OrigemTarget})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// Rota desconhecida sem Principal → 403, não 404: RequirePrincipal está no
// nível raiz do router (não num sub-Group), então roda antes do chi decidir
// que a rota não existe. Documenta o comportamento real em vez de assumir
// que "sem rota" significa "sem middleware" (armadilha do Go http padrão).
func TestHandler_UnknownRoute_NoPrincipal_Returns403(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	req := httptest.NewRequest(http.MethodGet, "/nao-existe", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403 (RequirePrincipal roda antes do 404), veio %d", rec.Code)
	}
}

// Rota desconhecida COM Principal válido → 404 de verdade — prova que o 403
// acima é sobre o Principal ausente, não sobre a rota em si.
func TestHandler_UnknownRoute_ComPrincipal_Returns404(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()
	req := httptest.NewRequest(http.MethodGet, "/nao-existe", nil)
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("esperava 404, veio %d", rec.Code)
	}
}
