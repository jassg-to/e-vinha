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

// Testes HTTP (httptest) das sete rotas novas de af-passes-prescricoes — sem
// emulator, mesmo padrão de handler_test.go (svc.fs fica nil seguro só para
// os ramos PRÉ-I/O). Os quatro handlers de escrita (criarPrescricao,
// cancelarPrescricao, registrarPasse, excluirPasse) fazem TODA a leitura
// dentro de RunTransaction — então só requireAtendimento (antes de qualquer
// I/O) e as validações de payload que rodam ANTES da transação (total < 1,
// appointmentId ausente, sessionDate fora da janela/formato, discriminador
// ausente, status do PATCH) são seguras de exercitar aqui. O 200 com corpo
// de DELETE /passes/{id} (ResultadoExclusaoPasse) e o 200/201 dos caminhos
// de sucesso, que precisam do Firestore de verdade, vivem em
// passes_integration_test.go (Passo 15) — mesma divisão que o arquivo
// original já documenta para agendamentos.

// --- GET /checkin ---

func TestHandler_ListCheckin_NoUID_Returns403(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodGet, "/checkin", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_ListCheckin_WithPrincipal_InvalidDate_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodGet, "/checkin?date=not-a-date", nil)
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (data inválida), veio %d: %s", rec.Code, rec.Body.String())
	}
}

// --- POST /prescricoes ---

func TestHandler_CriarPrescricao_MalformedBody_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodPost, "/prescricoes", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (corpo inválido), veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_CriarPrescricao_NoUID_Returns403(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body, _ := json.Marshal(map[string]interface{}{"appointmentId": "ag-1", "totalPrescrito": 2})
	req := httptest.NewRequest(http.MethodPost, "/prescricoes", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// validateTotalPrescrito roda ANTES do RunTransaction (Passo 3) — seguro com
// client nil.
func TestHandler_CriarPrescricao_TotalMenorQue1_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body, _ := json.Marshal(map[string]interface{}{"appointmentId": "ag-1", "totalPrescrito": 0})
	req := httptest.NewRequest(http.MethodPost, "/prescricoes", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 (total < 1), veio %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal do erro: %v", err)
	}
	if resp["error"] == "" {
		t.Error("esperava mensagem de erro em pt-BR no corpo")
	}
}

// appointmentId ausente também é validado antes da transação.
func TestHandler_CriarPrescricao_SemAppointmentId_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body, _ := json.Marshal(map[string]interface{}{"totalPrescrito": 2})
	req := httptest.NewRequest(http.MethodPost, "/prescricoes", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (agendamento obrigatório), veio %d: %s", rec.Code, rec.Body.String())
	}
}

// --- GET /prescricoes/contexto ---

func TestHandler_ContextoPrescricao_NoUID_Returns403(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodGet, "/prescricoes/contexto?appointmentId=ag-1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// --- PATCH /prescricoes/{id} ---

func TestHandler_CancelarPrescricao_MalformedBody_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodPatch, "/prescricoes/presc-1", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (corpo inválido), veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_CancelarPrescricao_NoUID_Returns403(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body, _ := json.Marshal(map[string]string{"status": "cancelado"})
	req := httptest.NewRequest(http.MethodPatch, "/prescricoes/presc-1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// Payload aceita SOMENTE {"status":"cancelado"} (R1-N3) — validado antes da
// transação, seguro com client nil. status ausente e status com outro valor
// são os dois igualmente 400.
func TestHandler_CancelarPrescricao_StatusAusente_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body, _ := json.Marshal(map[string]string{})
	req := httptest.NewRequest(http.MethodPatch, "/prescricoes/presc-1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (status ausente), veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_CancelarPrescricao_StatusOutroValor_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body, _ := json.Marshal(map[string]string{"status": "ativo"})
	req := httptest.NewRequest(http.MethodPatch, "/prescricoes/presc-1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (valor diferente de cancelado), veio %d: %s", rec.Code, rec.Body.String())
	}
}

// --- POST /passes ---

func TestHandler_RegistrarPasse_MalformedBody_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodPost, "/passes", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (corpo inválido), veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_RegistrarPasse_NoUID_Returns403(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body, _ := json.Marshal(map[string]string{"pessoaId": "p1", "sessionDate": "2026-08-19"})
	req := httptest.NewRequest(http.MethodPost, "/passes", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// validateSessionDate roda antes da transação — seguro com client nil.
func TestHandler_RegistrarPasse_SessionDateForaDaJanela_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body, _ := json.Marshal(map[string]string{"pessoaId": "p1", "sessionDate": "2020-01-01"})
	req := httptest.NewRequest(http.MethodPost, "/passes", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (fora da janela de 15 dias), veio %d: %s", rec.Code, rec.Body.String())
	}
}

// Corpo sem nenhum dos três discriminadores → 400, também pré-transação.
func TestHandler_RegistrarPasse_SemDiscriminador_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	body, _ := json.Marshal(map[string]string{"sessionDate": "2026-08-19"})
	req := httptest.NewRequest(http.MethodPost, "/passes", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = reqWithPrincipal(req, testPrincipal)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400 (nenhum discriminador), veio %d: %s", rec.Code, rec.Body.String())
	}
}

// --- DELETE /passes/{id} ---
//
// O 200 com ResultadoExclusaoPasse no corpo (R1-B4) não tem ramo pré-I/O
// seguro com client nil — ExcluirPasse lê o passe dentro da própria
// RunTransaction antes de qualquer validação. Coberto contra o emulador em
// passes_integration_test.go (Passo 15). Aqui só o gate.

func TestHandler_ExcluirPasse_NoUID_Returns403(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodDelete, "/passes/passe-1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_ExcluirPasse_PrincipalSemPapel_Returns403(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodDelete, "/passes/passe-1", nil)
	req = reqWithPrincipal(req, pessoas.Principal{PessoaID: "pessoa-teste", Nome: "Sem Papel", Roles: map[string]string{}})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403 (sem roles.atendimento), veio %d: %s", rec.Code, rec.Body.String())
	}
}

// --- GET /historico/{pessoaId} ---

func TestHandler_Historico_NoUID_Returns403(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodGet, "/historico/pessoa-1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_Historico_PrincipalSemPapel_Returns403(t *testing.T) {
	svc := atendimento.NewService(nil)
	router := atendimento.NewHandler(svc).Router()

	req := httptest.NewRequest(http.MethodGet, "/historico/pessoa-1", nil)
	req = reqWithPrincipal(req, pessoas.Principal{PessoaID: "pessoa-teste", Nome: "Sem Papel", Roles: map[string]string{}})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403 (sem roles.atendimento), veio %d: %s", rec.Code, rec.Body.String())
	}
}
