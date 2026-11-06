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

// httptest para os 4 handlers de produto. Espelha handler_test.go.

func TestHandler_ListProdutos_NoToken_Returns401(t *testing.T) {
	svc := almoco.NewService(nil)
	router := buildHandlerRouter(nil, svc, &failVerifier{})

	req := httptest.NewRequest(http.MethodGet, "/eventos/ev-1/produtos", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("esperava 401, veio %d", rec.Code)
	}
}

func TestHandler_CreateProduto_NoAlmocoRole_Returns403(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-prod-noperm", map[string]string{"gestao": "admin"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-prod-noperm"})

	body, _ := json.Marshal(almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(250), Remaining: intPtr(-1)})
	req := httptest.NewRequest(http.MethodPost, "/eventos/ev-1/produtos", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_CreateProduto_MalformedBody_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-prod-bad", map[string]string{"almoco": "voluntario"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-prod-bad"})

	req := httptest.NewRequest(http.MethodPost, "/eventos/ev-1/produtos", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_UpdateProduto_MalformedBody_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-prod-updbad", map[string]string{"almoco": "voluntario"})

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-prod-updbad"})

	req := httptest.NewRequest(http.MethodPatch, "/eventos/ev-1/produtos/prod-1", bytes.NewBufferString(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("esperava 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_Produto_Lifecycle_HappyPath(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)

	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-prod-happy"})

	ensureUser := func() {
		seedUserDoc(t, client, "uid-prod-happy", map[string]string{"almoco": "voluntario"})
	}

	// Cria o evento base via service (bypass do handler de evento para simplificar).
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

	// POST /eventos/{id}/produtos → 201
	ensureUser()
	prodBody, _ := json.Marshal(almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(250), Remaining: intPtr(-1)})
	req = httptest.NewRequest(http.MethodPost, "/eventos/"+eventoID+"/produtos", bytes.NewReader(prodBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST produto: esperava 201, veio %d: %s", rec.Code, rec.Body.String())
	}
	var prod almoco.Produto
	if err := json.Unmarshal(rec.Body.Bytes(), &prod); err != nil {
		t.Fatalf("decode produto: %v", err)
	}
	if prod.ID == "" {
		t.Fatal("produto criado sem id")
	}

	// GET /eventos/{id}/produtos → 200, 1 item
	ensureUser()
	req = httptest.NewRequest(http.MethodGet, "/eventos/"+eventoID+"/produtos", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET produtos: esperava 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var lista []almoco.Produto
	if err := json.Unmarshal(rec.Body.Bytes(), &lista); err != nil {
		t.Fatalf("decode lista: %v", err)
	}
	if len(lista) != 1 {
		t.Fatalf("esperava 1 produto, veio %d", len(lista))
	}

	// PATCH /eventos/{id}/produtos/{produtoId} → 200
	ensureUser()
	patchBody, _ := json.Marshal(almoco.UpdateProdutoPayload{Price: intPtr(300)})
	req = httptest.NewRequest(http.MethodPatch, "/eventos/"+eventoID+"/produtos/"+prod.ID, bytes.NewReader(patchBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH produto: esperava 200, veio %d: %s", rec.Code, rec.Body.String())
	}

	// DELETE /eventos/{id}/produtos/{produtoId} → 200
	ensureUser()
	req = httptest.NewRequest(http.MethodDelete, "/eventos/"+eventoID+"/produtos/"+prod.ID, nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE produto: esperava 200, veio %d: %s", rec.Code, rec.Body.String())
	}
	var delRes almoco.DeleteProdutoResult
	if err := json.Unmarshal(rec.Body.Bytes(), &delRes); err != nil {
		t.Fatalf("decode delete result: %v", err)
	}
	if delRes.ProdutoID != prod.ID {
		t.Errorf("produtoId = %q, esperava %q", delRes.ProdutoID, prod.ID)
	}
}
