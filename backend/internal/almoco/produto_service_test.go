package almoco_test

import (
	"context"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Unit tests: permissão (403) e validação (400) dos 4 métodos de produto.
// Client nil — rodam sem emulator (regras checadas antes de qualquer I/O).

// --- permissão: roles.almoco ausente → 403 antes de qualquer I/O ---

func TestListProdutos_NoAlmocoForbidden(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.ListProdutos(context.Background(), map[string]string{}, "ev-1")
	expectHTTPError(t, err, 403)
}

func TestCreateProduto_NoAlmocoForbidden(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.CreateProduto(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "ev-1",
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(250), Remaining: intPtr(-1)})
	expectHTTPError(t, err, 403)
}

func TestUpdateProduto_NoAlmocoForbidden(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdateProduto(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "ev-1", "prod-1",
		almoco.UpdateProdutoPayload{})
	expectHTTPError(t, err, 403)
}

func TestDeleteProduto_NoAlmocoForbidden(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.DeleteProduto(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "ev-1", "prod-1")
	expectHTTPError(t, err, 403)
}

// --- create: validações pré-I/O (category, name, price, remaining) ---

func TestCreateProduto_InvalidCategory(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.CreateProduto(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "ev-1",
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "sobremeso", Price: intPtr(250), Remaining: intPtr(-1)})
	expectHTTPError(t, err, 400)
}

func TestCreateProduto_EmptyName(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.CreateProduto(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "ev-1",
		almoco.CreateProdutoPayload{Name: "   ", Category: "bebida", Price: intPtr(250), Remaining: intPtr(-1)})
	expectHTTPError(t, err, 400)
}

func TestCreateProduto_ZeroPrice(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.CreateProduto(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "ev-1",
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(0), Remaining: intPtr(-1)})
	expectHTTPError(t, err, 400)
}

func TestCreateProduto_NegativePrice(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.CreateProduto(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "ev-1",
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(-1), Remaining: intPtr(-1)})
	expectHTTPError(t, err, 400)
}

func TestCreateProduto_AbsentPrice(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.CreateProduto(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "ev-1",
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Remaining: intPtr(-1)})
	expectHTTPError(t, err, 400)
}

func TestCreateProduto_InvalidRemaining(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.CreateProduto(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "ev-1",
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(250), Remaining: intPtr(-2)})
	expectHTTPError(t, err, 400)
}

func TestCreateProduto_AbsentRemaining(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.CreateProduto(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "ev-1",
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(250)})
	expectHTTPError(t, err, 400)
}

// --- update: validações pré-I/O dos campos presentes ---

func TestUpdateProduto_EmptyName(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdateProduto(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "ev-1", "prod-1",
		almoco.UpdateProdutoPayload{Name: strPtr("  ")})
	expectHTTPError(t, err, 400)
}

func TestUpdateProduto_ZeroPrice(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdateProduto(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "ev-1", "prod-1",
		almoco.UpdateProdutoPayload{Price: intPtr(0)})
	expectHTTPError(t, err, 400)
}

func TestUpdateProduto_InvalidRemaining(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdateProduto(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "ev-1", "prod-1",
		almoco.UpdateProdutoPayload{Remaining: intPtr(-2)})
	expectHTTPError(t, err, 400)
}
