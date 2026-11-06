package almoco_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// httptest para o handler PATCH /eventos/{id}/fundo-caixa.
// Espelha pools_handler_test.go.

func TestHandler_UpdateFundoCaixa_NoToken_Returns401(t *testing.T) {
	svc := almoco.NewService(nil)
	router := buildHandlerRouter(nil, svc, &failVerifier{})

	req := httptest.NewRequest(http.MethodPatch, "/eventos/ev-1/fundo-caixa", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("esperava 401, veio %d", rec.Code)
	}
}

func TestHandler_UpdateFundoCaixa_MalformedBody_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-fc-bad", map[string]string{"almoco": "voluntario"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-fc-bad"})

	req := httptest.NewRequest(http.MethodPatch, "/eventos/ev-1/fundo-caixa", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_UpdateFundoCaixa_NoFields_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-fc-nofields", map[string]string{"almoco": "voluntario"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-fc-nofields"})

	body, _ := json.Marshal(almoco.FundoCaixaPayload{})
	req := httptest.NewRequest(http.MethodPatch, "/eventos/ev-1/fundo-caixa", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_UpdateFundoCaixa_HappyPath_Returns200(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-fc-happy", map[string]string{"almoco": "voluntario"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-fc-happy"})

	// Cria evento base via handler.
	eventoBody, _ := json.Marshal(fullCreate(dateOffset(t, 30)))
	req := httptest.NewRequest(http.MethodPost, "/eventos", bytes.NewReader(eventoBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST evento: esperava 201, veio %d: %s", rec.Code, rec.Body.String())
	}
	var ev almoco.Evento
	if err := json.Unmarshal(rec.Body.Bytes(), &ev); err != nil {
		t.Fatalf("decode evento: %v", err)
	}

	// PATCH /eventos/{id}/fundo-caixa → 200, contagem gravada.
	seedUserDoc(t, client, "uid-fc-happy", map[string]string{"almoco": "voluntario"})
	fcBody, _ := json.Marshal(almoco.FundoCaixaPayload{
		FundoCaixaInicial: &almoco.ContaDenominacoes{C20: 5, C2: 10}, // 5×$20 + 10×$2 = $120
	})
	req = httptest.NewRequest(http.MethodPatch, "/eventos/"+ev.ID+"/fundo-caixa", bytes.NewReader(fcBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH fundo-caixa: esperava 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var updated almoco.Evento
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode updated evento: %v", err)
	}
	if updated.FundoCaixaInicial == nil {
		t.Fatal("fundoCaixaInicial deveria ter sido gravado, veio nil")
	}
	if updated.FundoCaixaInicial.C20 != 5 {
		t.Errorf("c20 = %d, esperava 5", updated.FundoCaixaInicial.C20)
	}
	if updated.FundoCaixaInicial.C2 != 10 {
		t.Errorf("c2 = %d, esperava 10", updated.FundoCaixaInicial.C2)
	}
	// Total esperado: 5×2000 + 10×200 = 12000 centavos = $120
	if got := updated.FundoCaixaInicial.Total(); got != 12000 {
		t.Errorf("Total() = %d, esperava 12000", got)
	}
}
