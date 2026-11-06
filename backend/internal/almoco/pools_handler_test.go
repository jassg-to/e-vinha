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

// httptest para o handler PATCH /eventos/{id}/pools. Espelha produto_handler_test.go.

func TestHandler_UpdatePools_NoToken_Returns401(t *testing.T) {
	svc := almoco.NewService(nil)
	router := buildHandlerRouter(nil, svc, &failVerifier{})

	req := httptest.NewRequest(http.MethodPatch, "/eventos/ev-1/pools", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("esperava 401, veio %d", rec.Code)
	}
}

func TestHandler_UpdatePools_MalformedBody_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-pools-bad", map[string]string{"almoco": "voluntario"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-pools-bad"})

	req := httptest.NewRequest(http.MethodPatch, "/eventos/ev-1/pools", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_UpdatePools_NoFields_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-pools-nofields", map[string]string{"almoco": "voluntario"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-pools-nofields"})

	body, _ := json.Marshal(almoco.UpdatePoolsPayload{})
	req := httptest.NewRequest(http.MethodPatch, "/eventos/ev-1/pools", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_UpdatePools_HappyPath_Returns200(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-pools-happy", map[string]string{"almoco": "voluntario"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-pools-happy"})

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

	// PATCH /eventos/{id}/pools → 200, pools atualizadas.
	seedUserDoc(t, client, "uid-pools-happy", map[string]string{"almoco": "voluntario"})
	poolBody, _ := json.Marshal(almoco.UpdatePoolsPayload{TradicionalWalkinRemaining: floatPtr(20)})
	req = httptest.NewRequest(http.MethodPatch, "/eventos/"+ev.ID+"/pools", bytes.NewReader(poolBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH pools: esperava 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var updated almoco.Evento
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode updated evento: %v", err)
	}
	if updated.TradicionalWalkinRemaining == nil || *updated.TradicionalWalkinRemaining != 20 {
		t.Errorf("tradicionalWalkinRemaining = %v, esperava 20", updated.TradicionalWalkinRemaining)
	}
}
