package atendimento_test

import (
	"context"
	"testing"
	"time"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Unit tests sem emulador (nil client): gates de papel dos quatro métodos de
// servico_service.go, validação de tipo/período/capacidade e os puros de
// janela/id determinístico. Casos que exigem I/O (transações, herança de
// capacidade, concorrência) vivem em servicos_integration_test.go (Passo 10).

// --- gates de papel: leitura exige só roles.atendimento presente ---

func TestListarJanela_SemAtendimentoForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.ListarJanela(context.Background(), map[string]string{})
	expectHTTPError(t, err, 403)
}

func TestListarInscritosDoServico_SemAtendimentoForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.ListarInscritosDoServico(context.Background(), map[string]string{}, "irradiacao_2026-09")
	expectHTTPError(t, err, 403)
}

// --- gates de papel: escrita exige roles.atendimento == "atendente" ---

func TestCriarServicoMensal_SemAtendenteForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CriarServicoMensal(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreateServicoMensalPayload{Tipo: atendimento.TipoIrradiacao, Periodo: "2099-01", Capacidade: 3})
	expectHTTPError(t, err, 403)
}

func TestCriarServicoMensal_ApenasVoluntarioTambemForbidden(t *testing.T) {
	// roles.atendimento presente mas != "atendente" — o gate mais restrito,
	// não o de leitura (Analyst.md §Regras: "dois níveis de gate, nunca
	// colapsados").
	svc := atendimento.NewService(nil)
	_, err := svc.CriarServicoMensal(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}},
		atendimento.CreateServicoMensalPayload{Tipo: atendimento.TipoIrradiacao, Periodo: "2099-01", Capacidade: 3})
	expectHTTPError(t, err, 403)
}

func TestAjustarCapacidade_SemAtendenteForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.AjustarCapacidade(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()}, "irradiacao_2026-09",
		atendimento.PatchServicoMensalPayload{Capacidade: 5})
	expectHTTPError(t, err, 403)
}

// --- CriarServicoMensal: validações pré-I/O (client nil prova a ordem) ---

func TestCriarServicoMensal_TipoInvalido_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CriarServicoMensal(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendenteRoles()},
		atendimento.CreateServicoMensalPayload{Tipo: "yoga", Periodo: "2099-01", Capacidade: 3})
	expectHTTPError(t, err, 400)
}

func TestCriarServicoMensal_PeriodoFormatoInvalido_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CriarServicoMensal(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendenteRoles()},
		atendimento.CreateServicoMensalPayload{Tipo: atendimento.TipoIrradiacao, Periodo: "setembro-2026", Capacidade: 3})
	expectHTTPError(t, err, 400)
}

// Q8: criação manual não aceita período passado — "2000-01" é passado
// independente de quando o teste roda.
func TestCriarServicoMensal_PeriodoPassado_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CriarServicoMensal(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendenteRoles()},
		atendimento.CreateServicoMensalPayload{Tipo: atendimento.TipoIrradiacao, Periodo: "2000-01", Capacidade: 3})
	expectHTTPError(t, err, 400)
}

func TestCriarServicoMensal_CapacidadeZero_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CriarServicoMensal(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendenteRoles()},
		atendimento.CreateServicoMensalPayload{Tipo: atendimento.TipoIrradiacao, Periodo: "2099-01", Capacidade: 0})
	expectHTTPError(t, err, 400)
}

func TestCriarServicoMensal_CapacidadeNegativa_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CriarServicoMensal(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendenteRoles()},
		atendimento.CreateServicoMensalPayload{Tipo: atendimento.TipoIrradiacao, Periodo: "2099-01", Capacidade: -1})
	expectHTTPError(t, err, 400)
}

// --- AjustarCapacidade: validação pré-I/O ---

func TestAjustarCapacidade_CapacidadeZero_Returns400_SemTocarFirestore(t *testing.T) {
	svc := atendimento.NewService(nil) // client nil: I/O panicaria se o guard não rodasse antes
	_, err := svc.AjustarCapacidade(context.Background(),
		pessoas.Principal{PessoaID: "actor", Roles: atendenteRoles()}, "irradiacao_2026-09",
		atendimento.PatchServicoMensalPayload{Capacidade: 0})
	expectHTTPError(t, err, 400)
}

// --- puros: ValidarTipo / ValidarPeriodo ---

func TestValidarTipo(t *testing.T) {
	if err := atendimento.ValidarTipo(atendimento.TipoIrradiacao); err != nil {
		t.Errorf("irradiacao deveria ser válido, veio %v", err)
	}
	if err := atendimento.ValidarTipo(atendimento.TipoAED); err != nil {
		t.Errorf("aed deveria ser válido, veio %v", err)
	}
	if err := atendimento.ValidarTipo("AED"); err == nil {
		t.Error("maiúsculo deveria ser recusado — o valor entra no id do documento (A3)")
	}
	if err := atendimento.ValidarTipo("outro"); err == nil {
		t.Error("tipo fora do conjunto fechado deveria ser recusado")
	}
}

func TestValidarPeriodo(t *testing.T) {
	if err := atendimento.ValidarPeriodo("2026-09", "2026-08"); err != nil {
		t.Errorf("período futuro deveria ser aceito, veio %v", err)
	}
	if err := atendimento.ValidarPeriodo("2026-08", "2026-08"); err != nil {
		t.Errorf("período == atual deveria ser aceito, veio %v", err)
	}
	if err := atendimento.ValidarPeriodo("2026-07", "2026-08"); err == nil {
		t.Error("período passado deveria ser recusado (Q8)")
	}
	if err := atendimento.ValidarPeriodo("2026-13", "2026-08"); err == nil {
		t.Error("mês inválido (13) deveria ser recusado")
	}
	if err := atendimento.ValidarPeriodo("setembro", "2026-08"); err == nil {
		t.Error("formato fora de YYYY-MM deveria ser recusado")
	}
}

// --- puro: DocIDServico ---

func TestDocIDServico(t *testing.T) {
	got := atendimento.DocIDServico(atendimento.TipoIrradiacao, "2026-09")
	if got != "irradiacao_2026-09" {
		t.Errorf("DocIDServico = %q, esperava %q", got, "irradiacao_2026-09")
	}
	got = atendimento.DocIDServico(atendimento.TipoAED, "2026-01")
	if got != "aed_2026-01" {
		t.Errorf("DocIDServico = %q, esperava %q", got, "aed_2026-01")
	}
}

// --- puro: PeriodoAtual ---

func TestPeriodoAtual(t *testing.T) {
	loc := toronto(t)
	got := atendimento.PeriodoAtual(time.Date(2026, 9, 15, 10, 0, 0, 0, loc), loc)
	if got != "2026-09" {
		t.Errorf("PeriodoAtual = %q, esperava %q", got, "2026-09")
	}
}

// --- puro: JanelaPeriodos (SVC-007) ---

func TestJanelaPeriodos_TresFixosSemExtra(t *testing.T) {
	got := atendimento.JanelaPeriodos("2026-09", false)
	want := []string{"2026-09", "2026-10", "2026-11"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, esperava %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("periodos[%d] = %q, esperava %q", i, got[i], want[i])
		}
	}
}

func TestJanelaPeriodos_QuartoQuandoUltimoTemInscricao(t *testing.T) {
	got := atendimento.JanelaPeriodos("2026-09", true)
	want := []string{"2026-09", "2026-10", "2026-11", "2026-12"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, esperava %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("periodos[%d] = %q, esperava %q", i, got[i], want[i])
		}
	}
}

// Vira o ano — aritmética de calendário, não string concatenation.
func TestJanelaPeriodos_Vir2AAno(t *testing.T) {
	got := atendimento.JanelaPeriodos("2026-11", true)
	want := []string{"2026-11", "2026-12", "2027-01", "2027-02"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("periodos[%d] = %q, esperava %q", i, got[i], want[i])
		}
	}
}

// --- puro: MontarJanela ---

func TestMontarJanela_CelulaVirtualUsaCapacidadeHerdada(t *testing.T) {
	periodos := []string{"2026-09"}
	herdada := map[string]int{atendimento.TipoIrradiacao: 5, atendimento.TipoAED: 2}
	janela := atendimento.MontarJanela(periodos, nil, herdada)
	if len(janela) != 1 || len(janela[0].Celulas) != 2 {
		t.Fatalf("esperava 1 período com 2 células, veio %+v", janela)
	}
	for _, c := range janela[0].Celulas {
		if c.ID != "" {
			t.Errorf("célula virtual deveria ter ID vazio (R1-W3), veio %q", c.ID)
		}
		if !c.Virtual {
			t.Error("célula sem documento correspondente deveria ser Virtual")
		}
		if c.Inscritos != 0 {
			t.Errorf("célula virtual nasce com 0 inscritos, veio %d", c.Inscritos)
		}
		if c.Lotado || c.Excedido {
			t.Error("célula virtual nunca é lotada nem excedida (zero inscritos)")
		}
		wantCap := herdada[c.Tipo]
		if c.Capacidade != wantCap || c.VagasRestantes != wantCap {
			t.Errorf("tipo %s: capacidade/vagasRestantes = %d/%d, esperava %d/%d", c.Tipo, c.Capacidade, c.VagasRestantes, wantCap, wantCap)
		}
	}
}

func TestMontarJanela_CelulaRealNaoEhVirtualEUsaOsProprios(t *testing.T) {
	sm := &atendimento.ServicoMensal{
		ID: "irradiacao_2026-09", Tipo: atendimento.TipoIrradiacao, Periodo: "2026-09",
		Capacidade: 3, VagasRestantes: -1, // excedido
	}
	periodos := []string{"2026-09"}
	herdada := map[string]int{atendimento.TipoIrradiacao: 3, atendimento.TipoAED: 2}
	janela := atendimento.MontarJanela(periodos, []*atendimento.ServicoMensal{sm}, herdada)
	var irradiacaoCel *atendimento.ServicoMensalCelula
	for i := range janela[0].Celulas {
		if janela[0].Celulas[i].Tipo == atendimento.TipoIrradiacao {
			irradiacaoCel = &janela[0].Celulas[i]
		}
	}
	if irradiacaoCel == nil {
		t.Fatal("célula de irradiacao não encontrada")
	}
	if irradiacaoCel.Virtual {
		t.Error("célula com documento correspondente não deveria ser virtual")
	}
	if irradiacaoCel.ID != sm.ID {
		t.Errorf("ID = %q, esperava %q", irradiacaoCel.ID, sm.ID)
	}
	if irradiacaoCel.Inscritos != 4 { // capacidade(3) - vagasRestantes(-1)
		t.Errorf("Inscritos = %d, esperava 4", irradiacaoCel.Inscritos)
	}
	if !irradiacaoCel.Excedido {
		t.Error("vagasRestantes negativo em Irradiação deveria acender Excedido")
	}
	if irradiacaoCel.Lotado {
		t.Error("Lotado é exclusivo de AED — Irradiação nunca fica \"lotada\"")
	}
}

func TestMontarJanela_AEDLotadoNuncaExcedido(t *testing.T) {
	sm := &atendimento.ServicoMensal{
		ID: "aed_2026-09", Tipo: atendimento.TipoAED, Periodo: "2026-09",
		Capacidade: 2, VagasRestantes: 0,
	}
	janela := atendimento.MontarJanela([]string{"2026-09"}, []*atendimento.ServicoMensal{sm}, map[string]int{atendimento.TipoAED: 2, atendimento.TipoIrradiacao: 3})
	var aedCel *atendimento.ServicoMensalCelula
	for i := range janela[0].Celulas {
		if janela[0].Celulas[i].Tipo == atendimento.TipoAED {
			aedCel = &janela[0].Celulas[i]
		}
	}
	if aedCel == nil {
		t.Fatal("célula de aed não encontrada")
	}
	if !aedCel.Lotado {
		t.Error("AED com vagasRestantes == 0 deveria estar Lotado")
	}
	if aedCel.Excedido {
		t.Error("AED nunca fica Excedido — é hard cap, sem soft overflow")
	}
}
