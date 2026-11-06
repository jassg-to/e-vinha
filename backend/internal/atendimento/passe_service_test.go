package atendimento_test

import (
	"context"
	"testing"
	"time"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Pure-logic tests de af-passes-prescricoes (Passo 13) — sem emulator.

func torontoToday(t *testing.T) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("America/Toronto")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	return time.Now().In(loc)
}

func fmtDate(t time.Time) string { return t.Format("2006-01-02") }

// --- ValidateSessionDate: janela [hoje-15d, hoje] ---

func TestValidateSessionDate_Hoje_OK(t *testing.T) {
	hoje := torontoToday(t)
	if err := atendimento.ValidateSessionDate(fmtDate(hoje)); err != nil {
		t.Errorf("esperava nil, veio %v", err)
	}
}

func TestValidateSessionDate_15DiasAtras_OK(t *testing.T) {
	limite := torontoToday(t).AddDate(0, 0, -15)
	if err := atendimento.ValidateSessionDate(fmtDate(limite)); err != nil {
		t.Errorf("esperava nil (limite da janela), veio %v", err)
	}
}

func TestValidateSessionDate_16DiasAtras_Returns400(t *testing.T) {
	foraDaJanela := torontoToday(t).AddDate(0, 0, -16)
	err := atendimento.ValidateSessionDate(fmtDate(foraDaJanela))
	expectHTTPError(t, err, 400)
}

func TestValidateSessionDate_Futura_Returns400(t *testing.T) {
	amanha := torontoToday(t).AddDate(0, 0, 1)
	err := atendimento.ValidateSessionDate(fmtDate(amanha))
	expectHTTPError(t, err, 400)
}

func TestValidateSessionDate_FormatoInvalido_Returns400(t *testing.T) {
	err := atendimento.ValidateSessionDate("not-a-date")
	expectHTTPError(t, err, 400)
}

// --- DiscriminarFormaPasse: as três formas + corpo sem discriminador ---

func TestDiscriminarFormaPasse_Pessoa(t *testing.T) {
	forma := atendimento.DiscriminarFormaPasse(atendimento.CreatePassePayload{PessoaID: "p1", SessionDate: "2026-08-19"})
	if forma != atendimento.FormaPessoa {
		t.Errorf("esperava FormaPessoa, veio %v", forma)
	}
}

func TestDiscriminarFormaPasse_Prescricao(t *testing.T) {
	forma := atendimento.DiscriminarFormaPasse(atendimento.CreatePassePayload{PrescricaoID: "presc1", SessionDate: "2026-08-19"})
	if forma != atendimento.FormaPrescricao {
		t.Errorf("esperava FormaPrescricao, veio %v", forma)
	}
}

func TestDiscriminarFormaPasse_Agendamento(t *testing.T) {
	forma := atendimento.DiscriminarFormaPasse(atendimento.CreatePassePayload{AppointmentID: "ag1", SessionDate: "2026-08-19"})
	if forma != atendimento.FormaAgendamento {
		t.Errorf("esperava FormaAgendamento, veio %v", forma)
	}
}

func TestDiscriminarFormaPasse_SemDiscriminador_Invalida(t *testing.T) {
	forma := atendimento.DiscriminarFormaPasse(atendimento.CreatePassePayload{SessionDate: "2026-08-19"})
	if forma != atendimento.FormaInvalida {
		t.Errorf("esperava FormaInvalida, veio %v", forma)
	}
}

func TestDiscriminarFormaPasse_SoEspacosEmBranco_Invalida(t *testing.T) {
	forma := atendimento.DiscriminarFormaPasse(atendimento.CreatePassePayload{PessoaID: "   ", SessionDate: "2026-08-19"})
	if forma != atendimento.FormaInvalida {
		t.Errorf("esperava FormaInvalida (só espaços), veio %v", forma)
	}
}

// --- RecalcularUltimoPasseEm: tabela de casos ---

func TestRecalcularUltimoPasseEm_ListaVazia_RetornaVazio(t *testing.T) {
	if got := atendimento.RecalcularUltimoPasseEm(nil); got != "" {
		t.Errorf("esperava \"\", veio %q", got)
	}
}

func TestRecalcularUltimoPasseEm_UmPasse(t *testing.T) {
	passes := []*atendimento.Passe{{SessionDate: "2026-08-10"}}
	if got := atendimento.RecalcularUltimoPasseEm(passes); got != "2026-08-10" {
		t.Errorf("esperava 2026-08-10, veio %q", got)
	}
}

func TestRecalcularUltimoPasseEm_EscolheMaiorSessionDate(t *testing.T) {
	passes := []*atendimento.Passe{
		{SessionDate: "2026-08-01"},
		{SessionDate: "2026-08-15"},
		{SessionDate: "2026-08-08"},
	}
	if got := atendimento.RecalcularUltimoPasseEm(passes); got != "2026-08-15" {
		t.Errorf("esperava 2026-08-15, veio %q", got)
	}
}

// Empate de sessionDate: desempata por createdAt (o mais recente vence) — A4.
func TestRecalcularUltimoPasseEm_EmpateDesempataPorCreatedAt(t *testing.T) {
	antigo := time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)
	recente := time.Date(2026, 8, 1, 18, 0, 0, 0, time.UTC)
	passes := []*atendimento.Passe{
		{SessionDate: "2026-08-10", CreatedAt: antigo},
		{SessionDate: "2026-08-10", CreatedAt: recente},
	}
	got := atendimento.RecalcularUltimoPasseEm(passes)
	if got != "2026-08-10" {
		t.Errorf("esperava 2026-08-10, veio %q", got)
	}
}

// --- RegistrarPasse: gates PRÉ-transação (seguros com client nil) ---

func TestRegistrarPasse_NoAtendimentoForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.RegistrarPasse(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}},
		atendimento.CreatePassePayload{PessoaID: "p1", SessionDate: fmtDate(torontoToday(t))})
	expectHTTPError(t, err, 403)
}

func TestRegistrarPasse_SessionDateInvalida_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.RegistrarPasse(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreatePassePayload{PessoaID: "p1", SessionDate: "2020-01-01"})
	expectHTTPError(t, err, 400)
}

func TestRegistrarPasse_SemDiscriminador_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.RegistrarPasse(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreatePassePayload{SessionDate: fmtDate(torontoToday(t))})
	expectHTTPError(t, err, 400)
}

// --- ExcluirPasse: gate PRÉ-I/O ---

func TestExcluirPasse_NoAtendimentoForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.ExcluirPasse(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "passe-1")
	expectHTTPError(t, err, 403)
}
