package almoco_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// httptest para os handlers de compra. Padrão de produto_handler_test.go.

func TestHandler_Compras_NoToken_Returns401(t *testing.T) {
	svc := almoco.NewService(nil)
	router := buildHandlerRouter(nil, svc, &failVerifier{})
	req := httptest.NewRequest(http.MethodGet, "/eventos/ev-1/compras", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("esperava 401, veio %d", rec.Code)
	}
}

func TestHandler_CreateCompra_NoAlmocoRole_Returns403(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-compra-noperm", map[string]string{"gestao": "admin"})
	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-compra-noperm"})

	req := httptest.NewRequest(http.MethodPost, "/eventos/ev-1/compras", bytes.NewBufferString(`{"descricao":"Farinha","valor":1200}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("esperava 403, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_Compra_MalformedBody_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "users")
	clearCollection(t, client, pessoas.Collection)
	seedUserDoc(t, client, "uid-compra-bad", map[string]string{"almoco": "voluntario"})
	svc := almoco.NewService(client)
	router := buildHandlerRouter(client, svc, &stubVerifier{uid: "uid-compra-bad"})

	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/eventos/ev-1/compras"},
		{http.MethodPatch, "/eventos/ev-1/compras/c-1"},
	} {
		req := httptest.NewRequest(c.method, c.path, bytes.NewBufferString(`{bad json`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer valid-token")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: esperava 400, veio %d: %s", c.method, rec.Code, rec.Body.String())
		}
		if !bytes.Contains(rec.Body.Bytes(), []byte("corpo inválido")) {
			t.Errorf("%s: corpo = %s", c.method, rec.Body.String())
		}
	}
}
