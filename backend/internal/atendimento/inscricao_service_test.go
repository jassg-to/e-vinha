package atendimento_test

import (
	"context"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Unit tests sem emulador (nil client): gate de papel dos três métodos de
// inscricao_service.go — CriarInscricao exige o gate ANTES de qualquer I/O
// (R1-B5: a procedência de SVC-009, que precisa ler o agendamento, é uma
// SEGUNDA checagem, nunca a primeira — por isso vive em
// servicos_integration_test.go, não aqui). Predicados de lotação/excesso já
// cobertos em servico_service_test.go (TestMontarJanela_*), mesmos
// lotadoDe/excedidoDe que CriarInscricao consulta.

// --- gates de papel: escrita exige roles.atendimento == "atendente" ---

func TestCriarInscricao_SemAtendenteForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CriarInscricao(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreateInscricaoPayload{AppointmentID: "ag-1", Tipo: atendimento.TipoIrradiacao, Periodo: "2099-01"})
	expectHTTPError(t, err, 403)
}

func TestCriarInscricao_SemRoleNenhumaForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CriarInscricao(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}},
		atendimento.CreateInscricaoPayload{AppointmentID: "ag-1", Tipo: atendimento.TipoIrradiacao, Periodo: "2099-01"})
	expectHTTPError(t, err, 403)
}

func TestCancelarInscricao_SemAtendenteForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	err := svc.CancelarInscricao(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()}, "inscricao-1")
	expectHTTPError(t, err, 403)
}

// --- gate de papel: leitura exige só roles.atendimento presente ---

func TestListarInscricoesDoAgendamento_SemAtendimentoForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.ListarInscricoesDoAgendamento(context.Background(), map[string]string{}, "ag-1")
	expectHTTPError(t, err, 403)
}

// --- CriarInscricao: validações pré-I/O (client nil prova a ordem) ---

func TestCriarInscricao_AppointmentIDVazio_Returns400_SemTocarFirestore(t *testing.T) {
	svc := atendimento.NewService(nil) // client nil: I/O panicaria se o guard não rodasse antes
	_, err := svc.CriarInscricao(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendenteRoles()},
		atendimento.CreateInscricaoPayload{AppointmentID: "   ", Tipo: atendimento.TipoIrradiacao, Periodo: "2099-01"})
	expectHTTPError(t, err, 400)
}

func TestCriarInscricao_TipoInvalido_Returns400_SemTocarFirestore(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CriarInscricao(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendenteRoles()},
		atendimento.CreateInscricaoPayload{AppointmentID: "ag-1", Tipo: "yoga", Periodo: "2099-01"})
	expectHTTPError(t, err, 400)
}

func TestCriarInscricao_PeriodoPassado_Returns400_SemTocarFirestore(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CriarInscricao(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendenteRoles()},
		atendimento.CreateInscricaoPayload{AppointmentID: "ag-1", Tipo: atendimento.TipoIrradiacao, Periodo: "2000-01"})
	expectHTTPError(t, err, 400)
}
