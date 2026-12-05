package almoco_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Integration tests das compras de emergência (lancamento-almoco D5) — emulator.

func TestIntegration_Compra_CRUD_UmAuditPorMutacao(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 7, meat: 50, vegan: 10})
	pr := pessoas.Principal{PessoaID: "uid-compra", Nome: "Caixa", Roles: roles()}

	auditN := func() int { return countAuditFor(t, client, evID) }

	c1, err := svc.CreateCompra(ctx, pr, evID, almoco.CompraPayload{Descricao: "  Farinha ", Valor: 1200})
	if err != nil {
		t.Fatal(err)
	}
	if c1.Descricao != "Farinha" || c1.Valor != 1200 || c1.CreatedBy != "uid-compra" {
		t.Errorf("c1 = %+v", c1)
	}
	if auditN() != 1 {
		t.Errorf("audit após criar = %d", auditN())
	}
	if a := auditDetalheParaAlvo(t, client, evID); !strings.Contains(a, "Farinha") || !strings.Contains(a, "1200") {
		t.Errorf("audit = %q", a)
	}
	c2, err := svc.CreateCompra(ctx, pr, evID, almoco.CompraPayload{Descricao: "Ovos", Valor: 800})
	if err != nil {
		t.Fatal(err)
	}
	lista, err := svc.ListCompras(ctx, roles(), evID)
	if err != nil {
		t.Fatal(err)
	}
	if len(lista) != 2 || lista[0].ID != c1.ID || lista[1].ID != c2.ID {
		t.Errorf("lista fora de ordem: %+v", lista)
	}
	up, err := svc.UpdateCompra(ctx, pr, evID, c1.ID, almoco.CompraPayload{Descricao: "Farinha de trigo", Valor: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if up.Valor != 1000 || up.Descricao != "Farinha de trigo" || !up.CreatedAt.Equal(c1.CreatedAt.Truncate(time.Microsecond)) {
		t.Errorf("up = %+v", up)
	}
	if a := auditDetalheParaAlvo(t, client, evID); !strings.Contains(a, "1200") || !strings.Contains(a, "1000") {
		t.Errorf("audit da edição deveria ter antes e depois: %q", a)
	}
	if _, err := svc.DeleteCompra(ctx, pr, evID, c1.ID); err != nil {
		t.Fatal(err)
	}
	if auditN() != 4 {
		t.Errorf("audit total = %d, esperava 4 (1 por mutação)", auditN())
	}
	lista, _ = svc.ListCompras(ctx, roles(), evID)
	if len(lista) != 1 {
		t.Errorf("lista após remover = %d", len(lista))
	}
}

func TestIntegration_Compra_404_E_Janela(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-compra", Roles: roles()}
	evID := lanSeedEvento(t, client, lanEv{days: 7, meat: 50, vegan: 10})

	_, err := svc.UpdateCompra(ctx, pr, evID, "nao-existe", almoco.CompraPayload{Descricao: "x", Valor: 100})
	expectHTTPError(t, err, 404)
	_, err = svc.DeleteCompra(ctx, pr, evID, "nao-existe")
	expectHTTPError(t, err, 404)
	_, err = svc.ListCompras(ctx, roles(), "evento-inexistente")
	expectHTTPError(t, err, 404)

	old := lanSeedEvento(t, client, lanEv{days: -100, meat: 50, vegan: 10})
	_, err = svc.CreateCompra(ctx, pr, old, almoco.CompraPayload{Descricao: "x", Valor: 100})
	expectHTTPError(t, err, 409)
}

func TestIntegration_Compra_DeleteEventoEmCascata(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-compra", Roles: roles()}
	evID := lanSeedEvento(t, client, lanEv{days: 7, meat: 50, vegan: 10})
	for _, d := range []string{"a", "b"} {
		if _, err := svc.CreateCompra(ctx, pr, evID, almoco.CompraPayload{Descricao: d, Valor: 100}); err != nil {
			t.Fatal(err)
		}
	}
	res, err := svc.DeleteEvento(ctx, pr, evID)
	if err != nil {
		t.Fatal(err)
	}
	if res.ComprasRemovidas != 2 {
		t.Errorf("ComprasRemovidas = %d", res.ComprasRemovidas)
	}
	snaps, err := client.Collection("eventos").Doc(evID).Collection("compras").Documents(ctx).GetAll()
	if err != nil || len(snaps) != 0 {
		t.Errorf("subcoleção deveria estar vazia: %d %v", len(snaps), err)
	}
}
