package pessoas

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Testes HTTP (httptest) da camada handler — sem emulator: svc.fs fica nil
// seguro para os casos de validação/gate. O router aplica RequirePrincipal
// (D11) no lugar de onde estava InjectCallerRoles — para exercitar a
// validação DENTRO do handler (corpo malformado, params ausentes) é preciso
// um Principal não-vazio já no context, porque o gate roda antes do handler.
// WithPrincipal injeta isso diretamente — evita depender do emulator só para
// popular o context. O 201 real (com role, via HTTP+Firestore de verdade) é
// exercitado pelo smoke e2e e pelos integration tests do service.

var testPrincipal = Principal{PessoaID: "pessoa-teste", Nome: "Pessoa Teste", Roles: map[string]string{"atendimento": "voluntario"}}

func TestHandler_CreatePessoa_MalformedBody_Returns400(t *testing.T) {
	router := NewHandler(NewService(nil)).Router(http.NotFoundHandler(), http.NotFound)
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(WithPrincipal(req.Context(), testPrincipal))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// GET sem q → 400 (validação no handler, antes do service/gate).
func TestHandler_SearchPessoas_NoParams_Returns400(t *testing.T) {
	router := NewHandler(NewService(nil)).Router(http.NotFoundHandler(), http.NotFound)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(WithPrincipal(req.Context(), testPrincipal))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "informe um texto para buscar") {
		t.Errorf("mensagem pt-BR esperada, veio: %s", rec.Body.String())
	}
}

// Os parâmetros ANTIGOS ?nome= e ?contato= não existem mais (telefone-padrao-
// busca-final): mesmo juntos, sem q cai no 400 de "sem q".
func TestHandler_SearchPessoas_OldParams_Returns400(t *testing.T) {
	router := NewHandler(NewService(nil)).Router(http.NotFoundHandler(), http.NotFound)
	req := httptest.NewRequest(http.MethodGet, "/?nome=maria&contato=%2B14165551234", nil)
	req = req.WithContext(WithPrincipal(req.Context(), testPrincipal))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// GET com o parâmetro ANTIGO `?telefone=` (pré-D1) é tratado como ausente —
// sem alias, o rename é breaking de propósito (Architect §Mudanças de
// contrato 1: SPA é o único consumidor, deploy junto). Sozinho, sem `q`, cai
// no mesmo 400 de "nenhum parâmetro".
func TestHandler_SearchPessoas_OldTelefoneParam_TreatedAsAbsent_Returns400(t *testing.T) {
	router := NewHandler(NewService(nil)).Router(http.NotFoundHandler(), http.NotFound)
	req := httptest.NewRequest(http.MethodGet, "/?telefone=%2B14165551234", nil)
	req = req.WithContext(WithPrincipal(req.Context(), testPrincipal))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (telefone= não é mais reconhecido), veio %d: %s", rec.Code, rec.Body.String())
	}
}

// GET só com q, sem Principal → 403 (RequirePrincipal barra antes de
// qualquer validação de handler — D11).
func TestHandler_SearchPessoas_NoPrincipal_Returns403(t *testing.T) {
	router := NewHandler(NewService(nil)).Router(http.NotFoundHandler(), http.NotFound)
	req := httptest.NewRequest(http.MethodGet, "/?q=maria", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// POST válido sem Principal → 403 (gate antes de qualquer escrita).
func TestHandler_CreatePessoa_NoPrincipal_Returns403(t *testing.T) {
	router := NewHandler(NewService(nil)).Router(http.NotFoundHandler(), http.NotFound)
	body, _ := json.Marshal(map[string]string{"name": "Maria"})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// GET /{pessoaId} sem Principal → 403. Fecha o EvalReport Finding 2 (Fase 5,
// P9, 2026-08-15): as rotas de leitura/edição por id (Step 5/D1) têm de ficar
// DENTRO do r.Group(RequirePrincipal()) — ver comentário em handler.go:41-48.
// Sem este teste, tirar a rota do Group por engano só quebraria em produção,
// porque nenhum teste de service exercita a rota MONTADA.
func TestHandler_GetPessoa_NoPrincipal_Returns403(t *testing.T) {
	router := NewHandler(NewService(nil)).Router(http.NotFoundHandler(), http.NotFound)
	req := httptest.NewRequest(http.MethodGet, "/pessoa-qualquer", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// PATCH /{pessoaId} sem Principal → 403. Mesmo D1 do teste acima, para a
// rota de edição (Step 5).
func TestHandler_UpdatePessoa_NoPrincipal_Returns403(t *testing.T) {
	router := NewHandler(NewService(nil)).Router(http.NotFoundHandler(), http.NotFound)
	body, _ := json.Marshal(map[string]string{"name": "Maria"})
	req := httptest.NewRequest(http.MethodPatch, "/pessoa-qualquer", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// POST com Principal válido mas sem nenhum dos papéis do gate → 403 vindo do
// requireCatalogo (dentro do service), não do RequirePrincipal (middleware) —
// prova que o Principal presente-mas-sem-papel ainda é barrado corretamente
// na camada certa.
func TestHandler_CreatePessoa_PrincipalSemPapel_Returns403(t *testing.T) {
	router := NewHandler(NewService(nil)).Router(http.NotFoundHandler(), http.NotFound)
	body, _ := json.Marshal(map[string]string{"name": "Maria"})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(WithPrincipal(req.Context(), Principal{PessoaID: "pessoa-sem-papel", Roles: map[string]string{}}))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// q presente mas só espaços → 400 (mesma mensagem de q ausente).
func TestHandler_SearchPessoas_QVazio_Returns400(t *testing.T) {
	router := NewHandler(NewService(nil)).Router(http.NotFoundHandler(), http.NotFound)
	req := httptest.NewRequest(http.MethodGet, "/?q=%20%20", nil)
	req = req.WithContext(WithPrincipal(req.Context(), testPrincipal))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "informe um texto para buscar") {
		t.Errorf("mensagem pt-BR esperada, veio: %s", rec.Body.String())
	}
}

// Principal sem papel de catálogo → 403 vindo do service, antes de qualquer I/O.
func TestHandler_SearchPessoas_SemPapel_Returns403(t *testing.T) {
	router := NewHandler(NewService(nil)).Router(http.NotFoundHandler(), http.NotFound)
	req := httptest.NewRequest(http.MethodGet, "/?q=maria", nil)
	req = req.WithContext(WithPrincipal(req.Context(), Principal{PessoaID: "x", Roles: map[string]string{}}))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// Entrada que a estratégia não casa (curto-circuito, sem I/O) → 200 com [].
// O corpo precisa ser `[]`, nunca `null` (o SPA itera a lista).
func TestHandler_SearchPessoas_SemResultado_Returns200Vazio(t *testing.T) {
	router := NewHandler(NewService(nil)).Router(http.NotFoundHandler(), http.NotFound)
	for _, q := range []string{"123", "%2B1%20416", "a"} {
		req := httptest.NewRequest(http.MethodGet, "/?q="+q, nil)
		req = req.WithContext(WithPrincipal(req.Context(), testPrincipal))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("q=%s: esperava 200, veio %d: %s", q, rec.Code, rec.Body.String())
		}
		if strings.TrimSpace(rec.Body.String()) != "[]" {
			t.Errorf("q=%s: esperava corpo [], veio %s", q, rec.Body.String())
		}
	}
}
