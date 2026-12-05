package almoco

// Teste interno (package almoco) porque writeServiceError não é exportada; handler_test.go
// é package almoco_test. Divergência do tasks.md (Passo 18), que citava handler_test.go.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteServiceError_ComEstouros_EscreveLista(t *testing.T) {
	rec := httptest.NewRecorder()
	writeServiceError(rec, &HTTPError{Code: http.StatusConflict, Message: "Sem vaga de walk-in: vegana.",
		Estouros: []Estouro{{Motivo: "vaga", Nome: "vegana"}}})
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if string(body["error"]) != `"Sem vaga de walk-in: vegana."` {
		t.Errorf("error = %s", body["error"])
	}
	if string(body["estouros"]) != `[{"motivo":"vaga","nome":"vegana"}]` {
		t.Errorf("estouros = %s", body["estouros"])
	}
}

func TestWriteServiceError_SemEstouros_CorpoSemAChave(t *testing.T) {
	rec := httptest.NewRecorder()
	writeServiceError(rec, &HTTPError{Code: http.StatusConflict, Message: "evento fora da janela de edição de 90 dias"})
	var body map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["estouros"]; ok {
		t.Error("corpo sem Estouros não deve ter a chave estouros")
	}
	if len(body) != 1 {
		t.Errorf("corpo = %s", rec.Body.String())
	}
}
