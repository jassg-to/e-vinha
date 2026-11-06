package atendimento_test

import (
	"context"
	"testing"
	"time"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Pure-logic tests de af-passes-prescricoes (Passo 12) — sem emulator, mesmo
// idioma de service_test.go: reusa strPtr/atendimentoRoles/expectHTTPError
// declarados lá (mesmo pacote atendimento_test).

// --- CriarPrescricao: gates PRÉ-transação (seguros com client nil) ---

func TestCriarPrescricao_NoAtendimentoForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CriarPrescricao(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}},
		atendimento.CreatePrescricaoPayload{AppointmentID: "ag-1", TotalPrescrito: 2})
	expectHTTPError(t, err, 403)
}

func TestCriarPrescricao_TotalMenorQue1_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CriarPrescricao(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreatePrescricaoPayload{AppointmentID: "ag-1", TotalPrescrito: 0})
	expectHTTPError(t, err, 400)
}

func TestCriarPrescricao_SemAppointmentId_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CriarPrescricao(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreatePrescricaoPayload{TotalPrescrito: 2})
	expectHTTPError(t, err, 400)
}

// --- CancelarPrescricao: gate de payload PRÉ-transação ---

func TestCancelarPrescricao_NoAtendimentoForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	status := "cancelado"
	_, err := svc.CancelarPrescricao(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "presc-1",
		atendimento.PatchPrescricaoPayload{Status: &status})
	expectHTTPError(t, err, 403)
}

func TestCancelarPrescricao_StatusAusente_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CancelarPrescricao(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()}, "presc-1",
		atendimento.PatchPrescricaoPayload{})
	expectHTTPError(t, err, 400)
}

func TestCancelarPrescricao_StatusOutroValor_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	ativo := "ativo"
	_, err := svc.CancelarPrescricao(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()}, "presc-1",
		atendimento.PatchPrescricaoPayload{Status: &ativo})
	expectHTTPError(t, err, 400)
}

// --- ContextoParaPrescrever: gate PRÉ-I/O ---

func TestContextoParaPrescrever_NoAtendimentoForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.ContextoParaPrescrever(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "ag-1")
	expectHTTPError(t, err, 403)
}

// --- GatePodePrescrever: pura (Passo 12: "403 para quem não é o
// actualVolunteer"; "400 para agendamento não realizado ou sem voluntário
// efetivo") ---

func TestGatePodePrescrever_NaoRealizado_Returns400(t *testing.T) {
	ag := &atendimento.Agendamento{Status: atendimento.StatusAgendado, ActualVolunteerPessoaID: "vol-1"}
	pode, motivo, err := atendimento.GatePodePrescrever(ag, "vol-1")
	if pode {
		t.Fatal("esperava podePrescrever == false")
	}
	if motivo == "" {
		t.Fatal("esperava motivo preenchido")
	}
	expectHTTPError(t, err, 400)
}

func TestGatePodePrescrever_SemVoluntarioEfetivo_Returns400(t *testing.T) {
	ag := &atendimento.Agendamento{Status: atendimento.StatusRealizado, ActualVolunteerPessoaID: ""}
	pode, motivo, err := atendimento.GatePodePrescrever(ag, "vol-1")
	if pode {
		t.Fatal("esperava podePrescrever == false")
	}
	if motivo == "" {
		t.Fatal("esperava motivo preenchido")
	}
	expectHTTPError(t, err, 400)
}

func TestGatePodePrescrever_AtorErrado_Returns403(t *testing.T) {
	ag := &atendimento.Agendamento{Status: atendimento.StatusRealizado, ActualVolunteerPessoaID: "vol-1"}
	pode, motivo, err := atendimento.GatePodePrescrever(ag, "outro-voluntario")
	if pode {
		t.Fatal("esperava podePrescrever == false")
	}
	if motivo == "" {
		t.Fatal("esperava motivo preenchido")
	}
	expectHTTPError(t, err, 403)
}

func TestGatePodePrescrever_AtorCorreto_PodePrescrever(t *testing.T) {
	ag := &atendimento.Agendamento{Status: atendimento.StatusRealizado, ActualVolunteerPessoaID: "vol-1"}
	pode, motivo, err := atendimento.GatePodePrescrever(ag, "vol-1")
	if !pode {
		t.Fatal("esperava podePrescrever == true")
	}
	if motivo != "" {
		t.Errorf("esperava motivo vazio, veio %q", motivo)
	}
	if err != nil {
		t.Errorf("esperava err nil, veio %v", err)
	}
}

// --- SerieAtivaDaPessoa: seleção da ativa (R2-BB — filtra status E
// mergedInto) ---

func TestSerieAtivaDaPessoa_NenhumaAtiva_RetornaNil(t *testing.T) {
	prescricoes := []*atendimento.Prescricao{
		{ID: "p1", Status: atendimento.PrescricaoStatusConcluida},
		{ID: "p2", Status: atendimento.PrescricaoStatusCancelado},
	}
	if got := atendimento.SerieAtivaDaPessoa(prescricoes); got != nil {
		t.Errorf("esperava nil, veio %+v", got)
	}
}

func TestSerieAtivaDaPessoa_AchaAAtiva(t *testing.T) {
	ativa := &atendimento.Prescricao{ID: "p2", Status: atendimento.PrescricaoStatusAtivo}
	prescricoes := []*atendimento.Prescricao{
		{ID: "p1", Status: atendimento.PrescricaoStatusConcluida},
		ativa,
	}
	got := atendimento.SerieAtivaDaPessoa(prescricoes)
	if got == nil || got.ID != "p2" {
		t.Fatalf("esperava p2, veio %+v", got)
	}
}

// R2-BB: status == ativo mas mergedInto != "" (série absorvida por
// consolidação) NÃO conta como ativa — é o filtro que a consolidação da
// mesclagem existe para exigir.
func TestSerieAtivaDaPessoa_AtivaComMergedInto_NaoConta(t *testing.T) {
	prescricoes := []*atendimento.Prescricao{
		{ID: "p1", Status: atendimento.PrescricaoStatusAtivo, MergedInto: "p-sobrevivente"},
	}
	if got := atendimento.SerieAtivaDaPessoa(prescricoes); got != nil {
		t.Errorf("esperava nil (absorvida não conta), veio %+v", got)
	}
}

// --- PrescricaoData: montagem do mapa persistido ---

func TestPrescricaoData_NaoIncluiCamposDerivados(t *testing.T) {
	p := &atendimento.Prescricao{
		ID: "p1", AppointmentID: "ag-1", PessoaID: "pessoa-1",
		Name: "Nome Derivado", Contact: "555-0000", PrescritoPorNome: "Quem Prescreveu",
		TotalPrescrito: 2, Status: atendimento.PrescricaoStatusAtivo,
		CreatedAt: time.Now(), CreatedBy: "vol-1", UpdatedAt: time.Now(),
	}
	data := atendimento.PrescricaoData(p)
	for _, campoDerivado := range []string{"name", "contact", "prescritoPorNome", "id"} {
		if _, ok := data[campoDerivado]; ok {
			t.Errorf("campo derivado %q não deveria estar no mapa persistido", campoDerivado)
		}
	}
	if data["pessoaId"] != "pessoa-1" {
		t.Errorf("esperava pessoaId persistido, veio %v", data["pessoaId"])
	}
}

func TestPrescricaoData_MergedAtNilViraNilNoMapa(t *testing.T) {
	p := &atendimento.Prescricao{ID: "p1", MergedAt: nil}
	data := atendimento.PrescricaoData(p)
	if data["mergedAt"] != nil {
		t.Errorf("esperava mergedAt nil, veio %v", data["mergedAt"])
	}
}

func TestPrescricaoData_MergedAtPreenchidoVaiParaOMapa(t *testing.T) {
	quando := time.Now()
	p := &atendimento.Prescricao{ID: "p1", MergedAt: &quando}
	data := atendimento.PrescricaoData(p)
	got, ok := data["mergedAt"].(time.Time)
	if !ok || !got.Equal(quando) {
		t.Errorf("esperava mergedAt == %v, veio %v", quando, data["mergedAt"])
	}
}
