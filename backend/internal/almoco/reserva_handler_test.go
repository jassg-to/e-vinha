package almoco_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// httptest para os 4 handlers de reserva. Espelha produto_handler_test.go.

func TestHandler_ListReservas_NoToken_Returns401(t *testing.T) {
	svc := almoco.NewService(nil)
	router := buildHandlerRouter(nil, svc, &failVerifier{})

	req := httptest.NewRequest(http.MethodGet, "/eventos/ev-1/reservas", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("esperava 401, veio %d", rec.Code)
	}
}

func TestHandler_CreateReserva_NoAlmocoRole_Returns403(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-rsv-noperm", map[string]string{"gestao": "admin"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-rsv-noperm"})

	body, _ := json.Marshal(almoco.ReservaPayload{
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	req := httptest.NewRequest(http.MethodPost, "/eventos/ev-1/reservas", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_CreateReserva_MalformedBody_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-rsv-bad", map[string]string{"almoco": "voluntario"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-rsv-bad"})

	req := httptest.NewRequest(http.MethodPost, "/eventos/ev-1/reservas", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_UpdateReserva_MalformedBody_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-rsv-updbad", map[string]string{"almoco": "voluntario"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-rsv-updbad"})

	req := httptest.NewRequest(http.MethodPatch, "/eventos/ev-1/reservas/rsv-1", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

// --- Rotas das 3 novas operações ---

func TestHandler_RegisterPayment_NoToken_Returns401(t *testing.T) {
	svc := almoco.NewService(nil)
	router := buildHandlerRouter(nil, svc, &failVerifier{})

	body, _ := json.Marshal(almoco.RegisterPaymentPayload{
		Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}},
	})
	req := httptest.NewRequest(http.MethodPost, "/eventos/ev-1/reservas/rsv-1/pagamentos", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("esperava 401, veio %d", rec.Code)
	}
}

func TestHandler_RegisterPayment_MalformedBody_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-pay-bad", map[string]string{"almoco": "voluntario"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-pay-bad"})

	req := httptest.NewRequest(http.MethodPost, "/eventos/ev-1/reservas/rsv-1/pagamentos", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_CheckIn_NoToken_Returns401(t *testing.T) {
	svc := almoco.NewService(nil)
	router := buildHandlerRouter(nil, svc, &failVerifier{})

	req := httptest.NewRequest(http.MethodPost, "/eventos/ev-1/reservas/rsv-1/checkin", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("esperava 401, veio %d", rec.Code)
	}
}

func TestHandler_UndoCheckIn_NoToken_Returns401(t *testing.T) {
	svc := almoco.NewService(nil)
	router := buildHandlerRouter(nil, svc, &failVerifier{})

	req := httptest.NewRequest(http.MethodDelete, "/eventos/ev-1/reservas/rsv-1/checkin", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("esperava 401, veio %d", rec.Code)
	}
}

func TestHandler_RegisterPayment_NoAlmocoRole_Returns403(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-pay-noperm", map[string]string{"gestao": "admin"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-pay-noperm"})

	body, _ := json.Marshal(almoco.RegisterPaymentPayload{
		Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}},
	})
	req := httptest.NewRequest(http.MethodPost, "/eventos/ev-1/reservas/rsv-1/pagamentos", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_CheckIn_NoAlmocoRole_Returns403(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-ci-noperm", map[string]string{"gestao": "admin"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-ci-noperm"})

	req := httptest.NewRequest(http.MethodPost, "/eventos/ev-1/reservas/rsv-1/checkin", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_UndoCheckIn_NoAlmocoRole_Returns403(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-uci-noperm", map[string]string{"gestao": "admin"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-uci-noperm"})

	req := httptest.NewRequest(http.MethodDelete, "/eventos/ev-1/reservas/rsv-1/checkin", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_Reserva_Lifecycle_HappyPath(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-rsv-happy"})

	ensureUser := func() {
		seedUserDoc(t, client, "uid-rsv-happy", map[string]string{"almoco": "voluntario"})
	}

	// Cria o evento base via handler.
	ensureUser()
	eventoBody, _ := json.Marshal(fullCreate(dateOffset(t, 30)))
	req := httptest.NewRequest(http.MethodPost, "/eventos", bytes.NewReader(eventoBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST evento: esperava 201, veio %d: %s", rec.Code, rec.Body.String())
	}
	var evento almoco.Evento
	if err := json.Unmarshal(rec.Body.Bytes(), &evento); err != nil {
		t.Fatalf("decode evento: %v", err)
	}
	eventoID := evento.ID

	// POST /eventos/{id}/reservas → 201
	ensureUser()
	pessoaID := seedPessoa(t, client, "Maria Silva")
	rsvBody, _ := json.Marshal(almoco.ReservaPayload{
		PessoaID: rawID(pessoaID),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	req = httptest.NewRequest(http.MethodPost, "/eventos/"+eventoID+"/reservas", bytes.NewReader(rsvBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST reserva: esperava 201, veio %d: %s", rec.Code, rec.Body.String())
	}
	var reserva almoco.Reserva
	if err := json.Unmarshal(rec.Body.Bytes(), &reserva); err != nil {
		t.Fatalf("decode reserva: %v", err)
	}
	if reserva.ID == "" {
		t.Fatal("reserva criada sem id")
	}

	// GET /eventos/{id}/reservas → 200, 1 item
	ensureUser()
	req = httptest.NewRequest(http.MethodGet, "/eventos/"+eventoID+"/reservas", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET reservas: esperava 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var lista []almoco.Reserva
	if err := json.Unmarshal(rec.Body.Bytes(), &lista); err != nil {
		t.Fatalf("decode lista: %v", err)
	}
	if len(lista) != 1 {
		t.Fatalf("esperava 1 reserva, veio %d", len(lista))
	}

	// PATCH /eventos/{id}/reservas/{reservaId} → 200. PessoaID explícito (mesma
	// Pessoa) em vez de ausente: json.RawMessage nil serializa como "null"
	// literal via json.Marshal (RawMessage.MarshalJSON não distingue nil de
	// null explícito sem omitempty), então "ausente de verdade" só é
	// alcançável nesta suíte chamando o service direto — coberto em
	// reserva_vinculo_integration_test.go e reserva_pessoa_obrigatoria_integration_test.go.
	ensureUser()
	patchBody, _ := json.Marshal(almoco.ReservaPayload{
		PessoaID: rawID(pessoaID),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 3}},
	})
	req = httptest.NewRequest(http.MethodPatch, "/eventos/"+eventoID+"/reservas/"+reserva.ID, bytes.NewReader(patchBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH reserva: esperava 200, veio %d: %s", rec.Code, rec.Body.String())
	}

	// DELETE /eventos/{id}/reservas/{reservaId} → 200
	ensureUser()
	req = httptest.NewRequest(http.MethodDelete, "/eventos/"+eventoID+"/reservas/"+reserva.ID, nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE reserva: esperava 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var delRes almoco.DeleteReservaResult
	if err := json.Unmarshal(rec.Body.Bytes(), &delRes); err != nil {
		t.Fatalf("decode delete result: %v", err)
	}
	if delRes.ReservaID != reserva.ID {
		t.Errorf("reservaId = %q, esperava %q", delRes.ReservaID, reserva.ID)
	}
}

// Anotação com 501 caracteres → 400 com a mensagem pt-BR no corpo (D2). Precisam
// do emulador: com papel almoco, o InjectPrincipal lê users/pessoas no Firestore.

func TestHandler_CreateReserva_AnotacaoLonga_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-rsv-anotlonga", map[string]string{"almoco": "voluntario"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-rsv-anotlonga"})

	body, _ := json.Marshal(almoco.ReservaPayload{
		PessoaID: json.RawMessage(`"pessoa-1"`),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		Anotacao: strings.Repeat("a", 501),
	})
	req := httptest.NewRequest(http.MethodPost, "/eventos/ev-1/reservas", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), almoco.MsgAnotacaoLonga) {
		t.Errorf("corpo sem a mensagem pt-BR: %s", rec.Body.String())
	}
}

func TestHandler_UpdateReserva_AnotacaoLonga_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-rsv-anotlonga-upd", map[string]string{"almoco": "voluntario"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-rsv-anotlonga-upd"})

	body, _ := json.Marshal(almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		Anotacao: strings.Repeat("a", 501),
	})
	req := httptest.NewRequest(http.MethodPatch, "/eventos/ev-1/reservas/rsv-1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), almoco.MsgAnotacaoLonga) {
		t.Errorf("corpo sem a mensagem pt-BR: %s", rec.Body.String())
	}
}
