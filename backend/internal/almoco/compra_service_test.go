package almoco

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

func TestCompra_SemPapelAlmoco_403_NosQuatroMetodos(t *testing.T) {
	svc := NewService(nil)
	pr := pessoas.Principal{PessoaID: "actor", Roles: map[string]string{"gestao": "admin"}}
	ctx := context.Background()
	p := CompraPayload{Descricao: "Farinha", Valor: 1200}
	_, err := svc.ListCompras(ctx, pr.Roles, "ev-1")
	mustHTTPError(t, err, http.StatusForbidden)
	_, err = svc.CreateCompra(ctx, pr, "ev-1", p)
	mustHTTPError(t, err, http.StatusForbidden)
	_, err = svc.UpdateCompra(ctx, pr, "ev-1", "c-1", p)
	mustHTTPError(t, err, http.StatusForbidden)
	_, err = svc.DeleteCompra(ctx, pr, "ev-1", "c-1")
	mustHTTPError(t, err, http.StatusForbidden)
}

func TestValidateCompraPayload(t *testing.T) {
	cases := []struct {
		name string
		p    CompraPayload
		msg  string // "" = ok
	}{
		{"valor zero", CompraPayload{Descricao: "x", Valor: 0}, "o valor da compra deve ser maior que zero"},
		{"valor negativo", CompraPayload{Descricao: "x", Valor: -5}, "o valor da compra deve ser maior que zero"},
		{"descrição vazia", CompraPayload{Descricao: "", Valor: 100}, "informe o que foi comprado"},
		{"descrição só espaços", CompraPayload{Descricao: "   ", Valor: 100}, "informe o que foi comprado"},
		{"201 runas", CompraPayload{Descricao: strings.Repeat("a", 201), Valor: 100}, "a descrição da compra pode ter no máximo 200 caracteres"},
		{"200 runas multibyte ok", CompraPayload{Descricao: strings.Repeat("ç", 200), Valor: 100}, ""},
		{"ok com trim", CompraPayload{Descricao: "  Farinha  ", Valor: 100}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			desc, err := validateCompraPayload(c.p)
			if c.msg == "" {
				if err != nil {
					t.Fatalf("erro inesperado: %v", err)
				}
				if desc != strings.TrimSpace(c.p.Descricao) {
					t.Errorf("descrição normalizada = %q", desc)
				}
				return
			}
			mustHTTPError(t, err, http.StatusBadRequest)
			if he := err.(*HTTPError); he.Message != c.msg {
				t.Errorf("mensagem = %q, esperava %q", he.Message, c.msg)
			}
		})
	}
}
