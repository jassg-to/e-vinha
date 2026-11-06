package pessoasmerge

import (
	"context"
	"net/http"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Testes de permissão/validação pré-I/O com cliente nil (testing.md §1): o
// service retorna antes de qualquer leitura Firestore, então fs=nil é seguro.
// O 403 de consolidação (que exige ler membros para saber SE consolida) NÃO
// é testável aqui — coberto em merge_test.go (podeConcluir, função pura) e
// end-to-end no integration test (Step 20, D15/R1-B3).

func gestaoRoles() map[string]string     { return map[string]string{"gestao": "admin"} }
func gestaoDelegador() map[string]string { return map[string]string{"gestao": "delegador"} }
func semGestaoRoles() map[string]string  { return map[string]string{"almoco": "voluntario"} }
func validPayload() MergePessoasPayload {
	return MergePessoasPayload{TargetID: "t1", DuplicateID: "d1", Name: OrigemTarget, Contact: OrigemTarget}
}

func TestPreview_SemGestao_Returns403(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.Preview(context.Background(), pessoas.Principal{Roles: semGestaoRoles()}, "t1", "d1")
	expectHTTPError(t, err, http.StatusForbidden)
}

func TestPreview_TargetIgualDuplicate_Returns400(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.Preview(context.Background(), pessoas.Principal{Roles: gestaoRoles()}, "mesmo-id", "mesmo-id")
	expectHTTPError(t, err, http.StatusBadRequest)
}

func TestMerge_SemGestao_Returns403(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.Merge(context.Background(), pessoas.Principal{PessoaID: "uid-1", Roles: semGestaoRoles()}, validPayload())
	expectHTTPError(t, err, http.StatusForbidden)
}

func TestMerge_SemGestao_ComDelegador_NaoBasta(t *testing.T) {
	// roles.gestao aceita QUALQUER valor (admin OU delegador) — este teste
	// prova que delegador passa do gate 403 e chega no próximo gate (400 de
	// IDs iguais), não que delegador seja insuficiente.
	svc := NewService(nil)
	p := validPayload()
	p.DuplicateID = p.TargetID
	_, err := svc.Merge(context.Background(), pessoas.Principal{PessoaID: "uid-1", Roles: gestaoDelegador()}, p)
	expectHTTPError(t, err, http.StatusBadRequest)
}

func TestMerge_TargetIgualDuplicate_Returns400(t *testing.T) {
	svc := NewService(nil)
	p := validPayload()
	p.DuplicateID = p.TargetID
	_, err := svc.Merge(context.Background(), pessoas.Principal{PessoaID: "uid-1", Roles: gestaoRoles()}, p)
	expectHTTPError(t, err, http.StatusBadRequest)
}

// ID ausente é rejeitado antes de qualquer I/O, nos DOIS endpoints e com a
// mesma mensagem. Sem este gate, Doc("") chega no Firestore, volta
// InvalidArgument (não *HTTPError) e o handler responde 500 — e os dois
// vazios ainda escapavam da checagem de IDs iguais (eval 2026-08-01,
// Finding 1 da 2ª rodada).
func TestPreview_IDsVazios_Returns400(t *testing.T) {
	svc := NewService(nil)
	casos := []struct{ nome, target, duplicate string }{
		{"os dois vazios", "", ""},
		{"target vazio", "", "d1"},
		{"duplicate vazio", "t1", ""},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			_, err := svc.Preview(context.Background(), pessoas.Principal{Roles: gestaoRoles()}, caso.target, caso.duplicate)
			expectHTTPError(t, err, http.StatusBadRequest)
		})
	}
}

func TestMerge_IDsVazios_Returns400(t *testing.T) {
	svc := NewService(nil)
	casos := []struct{ nome, target, duplicate string }{
		{"os dois vazios", "", ""},
		{"target vazio", "", "d1"},
		{"duplicate vazio", "t1", ""},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			p := validPayload()
			p.TargetID, p.DuplicateID = caso.target, caso.duplicate
			_, err := svc.Merge(context.Background(), pessoas.Principal{PessoaID: "uid-1", Roles: gestaoRoles()}, p)
			expectHTTPError(t, err, http.StatusBadRequest)
			he := err.(*HTTPError)
			if he.Message != "informe targetId e duplicateId" {
				t.Errorf("mensagem = %q, esperava a mesma do GET", he.Message)
			}
		})
	}
}

func TestMerge_SeletorNameInvalido_Returns400(t *testing.T) {
	svc := NewService(nil)
	p := validPayload()
	p.Name = Origem("literal-digitado")
	_, err := svc.Merge(context.Background(), pessoas.Principal{PessoaID: "uid-1", Roles: gestaoRoles()}, p)
	expectHTTPError(t, err, http.StatusBadRequest)
}

func TestMerge_SeletorPhoneInvalido_Returns400(t *testing.T) {
	svc := NewService(nil)
	p := validPayload()
	p.Contact = Origem("")
	_, err := svc.Merge(context.Background(), pessoas.Principal{PessoaID: "uid-1", Roles: gestaoRoles()}, p)
	expectHTTPError(t, err, http.StatusBadRequest)
}

// R1-W5: seletores de Endereco/AutorizaImagem chegam "" nas chamadas sem
// consolidação e NÃO fazem parte da validação pré-I/O — só são exigidos
// quando a operação consolida, o que só se sabe depois de ler os dois
// Membros dentro da transaction. Por isso este service_test.go não afirma
// 400 para eles vazios (faria o teste mentir sobre onde a validação
// realmente mora); a prova de que não bloqueiam o caminho sem Membro é o
// integration test do Step 19.
