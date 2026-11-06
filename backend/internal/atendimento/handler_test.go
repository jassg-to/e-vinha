package atendimento_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Testes HTTP (httptest) da camada handler — sem emulator: svc.fs fica nil
// seguro para estes casos. O router aplica pessoas.RequirePrincipal (D11) no
// lugar de onde estava InjectCallerRoles — para exercitar a validação DENTRO
// do handler (corpo malformado) é preciso um Principal não-vazio já no
// context, via pessoas.WithPrincipal. Os que exigem dados reais (200 com
// usuário semeado) vivem em agendamento_integration_test.go.

var testPrincipal = pessoas.Principal{PessoaID: "pessoa-teste", Nome: "Pessoa Teste", Roles: map[string]string{"atendimento": "voluntario"}}

func reqWithPrincipal(req *http.Request, pr pessoas.Principal) *http.Request {
	return req.WithContext(pessoas.WithPrincipal(req.Context(), pr))
}

func TestHandler_CreateAgendamento_MalformedBody_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodPost, "/agendamentos", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_UpdateAgendamento_MalformedBody_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodPatch, "/agendamentos/some-id", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_UnknownRoute_Returns404(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodGet, "/rota-que-nao-existe", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("esperava 404, veio %d", rec.Code)
	}
}

// writeServiceError mapeia *HTTPError pro código HTTP correto. Sem UID no
// contexto, requireAtendimento devolve 403 antes de qualquer I/O — exercita o
// mapeamento sem precisar do emulador.
func TestHandler_ListAgendamentos_NoUID_Returns403(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodGet, "/agendamentos", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_CreateAgendamento_NoUID_Returns403(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body, _ := json.Marshal(map[string]string{"pessoaId": "abc123", "date": "2026-06-24"})
	req := httptest.NewRequest(http.MethodPost, "/agendamentos", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// Payload com pessoaId (catalogo-pessoas) decodifica sem erro e flui até o gate:
// sem UID → 403 (não um 400 de "corpo inválido"), provando que o campo pessoaId é
// aceito na forma do payload e passa pelo handler.
func TestHandler_CreateAgendamento_WithPessoaId_DecodesAndReaches403(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body, _ := json.Marshal(map[string]interface{}{"date": "2026-06-24", "slot": "18:10", "pessoaId": "abc123"})
	req := httptest.NewRequest(http.MethodPost, "/agendamentos", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403 (payload com pessoaId decodifica e chega ao gate), veio %d: %s", rec.Code, rec.Body.String())
	}
}

// --- com Principal válido: passa por RequirePrincipal e chega de fato ao
// corpo do handler + writeServiceError. Client continua nil — só os ramos
// pré-I/O (validação antes de qualquer tx.Get) são seguros de exercitar aqui;
// o caminho de sucesso (200/201, precisa do Firestore de verdade) vive em
// agendamento_integration_test.go.

func TestHandler_CreateAgendamento_WithPrincipal_MissingPessoaId_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body, _ := json.Marshal(map[string]interface{}{"date": "2026-06-24", "slot": "18:10"})
	req := httptest.NewRequest(http.MethodPost, "/agendamentos", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (pessoaId ausente), veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_UpdateAgendamento_WithPrincipal_InvalidStatus_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body, _ := json.Marshal(map[string]interface{}{"status": "bagunçado"})
	req := httptest.NewRequest(http.MethodPatch, "/agendamentos/some-id", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (status inválido), veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_ListAgendamentos_WithPrincipal_InvalidDate_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodGet, "/agendamentos?date=not-a-date", nil)
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (data inválida), veio %d: %s", rec.Code, rec.Body.String())
	}
}

// --- #8b: rota /atendentes e payloads novos ---

// A rota existe e está DENTRO do r.Group com RequirePrincipal: sem Principal
// no context, 403 do middleware — nunca 404.
func TestHandler_ListAtendentes_NoPrincipal_Returns403(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodGet, "/atendentes", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403 (rota existe, atrás de RequirePrincipal), veio %d: %s", rec.Code, rec.Body.String())
	}
}

// Principal sem roles.atendimento passa pelo RequirePrincipal mas leva 403 do
// requireAtendimento — antes de qualquer I/O, então o client nil é seguro.
func TestHandler_ListAtendentes_PrincipalSemPapel_Returns403(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodGet, "/atendentes", nil)
	req = reqWithPrincipal(req, pessoas.Principal{PessoaID: "pessoa-teste", Nome: "Sem Papel", Roles: map[string]string{}})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403 (sem roles.atendimento), veio %d: %s", rec.Code, rec.Body.String())
	}
}

// POST com os campos novos decodifica e o erro do service (400 de
// emergency+walkin) chega ao cliente — prova que o handler fino propaga.
func TestHandler_CreateAgendamento_EmergencyWalkin_Propaga400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body, _ := json.Marshal(map[string]interface{}{
		"date": "2026-06-24", "pessoaId": "abc123", "emergency": true, "walkin": true,
		"plannedVolunteerPessoaId": "atendente-1",
	})
	req := httptest.NewRequest(http.MethodPost, "/agendamentos", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 (emergencial + encaixe), veio %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal do erro: %v", err)
	}
	if resp["error"] == "" {
		t.Error("esperava mensagem de erro em pt-BR no corpo")
	}
}

// actualVolunteerPessoaId sem emergency → 400 do service, via handler.
func TestHandler_CreateAgendamento_ActualVolunteerSemEmergency_Propaga400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body, _ := json.Marshal(map[string]interface{}{
		"date": "2026-06-24", "slot": "18:10", "pessoaId": "abc123",
		"actualVolunteerPessoaId": "atendente-1",
	})
	req := httptest.NewRequest(http.MethodPost, "/agendamentos", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (efetivo fora de emergencial), veio %d: %s", rec.Code, rec.Body.String())
	}
}

// PATCH com os dois campos novos decodifica (RawMessage, AD-003) e o erro
// pré-I/O do service — aqui o status inválido — propaga.
func TestHandler_UpdateAgendamento_ComVoluntarios_DecodesEPropaga400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body := []byte(`{"status":"bagunçado","plannedVolunteerPessoaId":"a1","actualVolunteerPessoaId":null}`)
	req := httptest.NewRequest(http.MethodPatch, "/agendamentos/some-id", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (status inválido), veio %d: %s", rec.Code, rec.Body.String())
	}
}

// RawMessage malformada (número onde se espera string ou null) → 400 do
// parseNullableField, não 500.
func TestHandler_UpdateAgendamento_VoluntarioMalformado_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body := []byte(`{"actualVolunteerPessoaId":123}`)
	req := httptest.NewRequest(http.MethodPatch, "/agendamentos/some-id", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (valor inválido), veio %d: %s", rec.Code, rec.Body.String())
	}
}
