package almoco_test

import (
	"context"
	"testing"
	"time"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Pure-logic tests: permissão e validação que retornam ANTES de qualquer I/O
// Firestore. Rodam com client nil e NÃO dependem do emulator. Casos que
// dependem de dados existentes (proximidade, janela 90d, primeiro-evento,
// delete não-futuro) vivem em service_integration_test.go.

const (
	pastDate   = "2000-01-01"
	futureDate = "2099-01-01"
)

func intPtr(n int) *int           { return &n }
func floatPtr(n float64) *float64 { return &n }
func strPtr(s string) *string     { return &s }

func almocoRoles() map[string]string { return map[string]string{"almoco": "voluntario"} }

func expectHTTPError(t *testing.T, err error, code int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected HTTP %d error, got nil", code)
	}
	he, ok := err.(*almoco.HTTPError)
	if !ok {
		t.Fatalf("expected *almoco.HTTPError, got %T (%v)", err, err)
	}
	if he.Code != code {
		t.Fatalf("expected status %d, got %d (%s)", code, he.Code, he.Message)
	}
}

// --- permissão: roles.almoco ausente → 403 antes de qualquer I/O ---

func TestCreateEvento_NoAlmocoForbidden(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.CreateEvento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}},
		almoco.CreateEventoPayload{Date: futureDate})
	expectHTTPError(t, err, 403)
}

func TestListEventos_NoAlmocoForbidden(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.ListEventos(context.Background(), map[string]string{})
	expectHTTPError(t, err, 403)
}

func TestUpdateEvento_NoAlmocoForbidden(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdateEvento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "id",
		almoco.UpdateEventoPayload{})
	expectHTTPError(t, err, 403)
}

func TestDeleteEvento_NoAlmocoForbidden(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.DeleteEvento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "id")
	expectHTTPError(t, err, 403)
}

// --- create: validações pré-I/O ---

func TestCreateEvento_InvalidDateFormat(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.CreateEvento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()},
		almoco.CreateEventoPayload{Date: "not-a-date"})
	expectHTTPError(t, err, 400)
}

func TestCreateEvento_PastDate(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.CreateEvento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()},
		almoco.CreateEventoPayload{Date: pastDate})
	expectHTTPError(t, err, 400)
}

func TestCreateEvento_NonPositivePrecoAdulto(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.CreateEvento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()},
		almoco.CreateEventoPayload{Date: futureDate, PrecoAdulto: intPtr(0)})
	expectHTTPError(t, err, 400)
}

func TestCreateEvento_NonPositivePrecoInfantil(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.CreateEvento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()},
		almoco.CreateEventoPayload{Date: futureDate, PrecoInfantil: intPtr(-1)})
	expectHTTPError(t, err, 400)
}

func TestCreateEvento_NonPositivePrecoPote(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.CreateEvento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()},
		almoco.CreateEventoPayload{Date: futureDate, PrecoPote: intPtr(0)})
	expectHTTPError(t, err, 400)
}

func TestCreateEvento_NonPositivePrecoTakeoutCompleto(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.CreateEvento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()},
		almoco.CreateEventoPayload{Date: futureDate, PrecoTakeoutCompleto: intPtr(-10)})
	expectHTTPError(t, err, 400)
}

// --- update: validações pré-I/O dos campos fornecidos ---

func TestUpdateEvento_NonPositivePrecoAdulto(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdateEvento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "id",
		almoco.UpdateEventoPayload{PrecoAdulto: intPtr(-5)})
	expectHTTPError(t, err, 400)
}

func TestUpdateEvento_NonPositivePrecoInfantil(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdateEvento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "id",
		almoco.UpdateEventoPayload{PrecoInfantil: intPtr(0)})
	expectHTTPError(t, err, 400)
}

func TestUpdateEvento_PastDateProvided(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdateEvento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "id",
		almoco.UpdateEventoPayload{Date: strPtr(pastDate)})
	expectHTTPError(t, err, 400)
}

// TestSetCheckinEm_ForaDoCaminhoDeCarga_Recusa409SemIO prova a metade
// negativa do Passo 9 (Architect.md §D4, R2-F8): sem DefinirPoliticaDeData
// ter sido chamada (s.cargaAutorizada == false, o estado de todo Service
// construído por NewService — inclusive o do binário do servidor), SetCheckinEm
// devolve 409 ANTES de qualquer I/O. client nil prova isso: se tocasse
// Firestore, o teste travaria/paniciaria.
func TestSetCheckinEm_ForaDoCaminhoDeCarga_Recusa409SemIO(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.SetCheckinEm(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()},
		"evento-id", "reserva-id", time.Now())
	expectHTTPError(t, err, 409)
}
