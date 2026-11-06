package atendimento_test

import (
	"context"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Integration tests de GET /checkin (Passo 16) — as três fontes contra
// Firestore real. Mesmos helpers de passes_integration_test.go (mesmo
// pacote): clearPassesCollections/seedAgendamentoRealizado/seedPessoa/
// seedPessoaComRoles/atendenteRoles/atendimentoRoles/todayTorontoDate.

func TestIntegration_ListCheckin_TresFontesNumaResposta(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente Checkin", atendenteRoles())
	atendente := pessoas.Principal{UID: "uid-at", PessoaID: atendenteID, Nome: "Atendente Checkin", Roles: atendenteRoles()}
	voluntariaPorta := pessoas.Principal{UID: "uid-porta", PessoaID: "porta-1", Nome: "Porta", Roles: atendimentoRoles()}
	hoje := todayTorontoDate(t)

	// Fonte 1: agendamento de hoje.
	pAgendamento := seedPessoa(t, client, "Pessoa Agendamento Hoje", "555-0200")
	seedAgendamentoRealizado(t, svc, ctx, pAgendamento, atendenteID)

	// Fonte 2: prescrição ativa (sem passe registrado hoje ainda).
	pPrescricao := seedPessoa(t, client, "Pessoa Prescricao Ativa", "555-0201")
	agParaPrescricao := seedAgendamentoRealizado(t, svc, ctx, pPrescricao, atendenteID)
	presc, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{AppointmentID: agParaPrescricao.ID, TotalPrescrito: 3})
	if err != nil {
		t.Fatalf("CriarPrescricao: %v", err)
	}

	// Fonte 3: passe avulso do dia.
	pAvulso := seedPessoa(t, client, "Pessoa Passe Avulso", "555-0202")
	if _, err := svc.RegistrarPasse(ctx, voluntariaPorta, atendimento.CreatePassePayload{PessoaID: pAvulso, SessionDate: hoje}); err != nil {
		t.Fatalf("RegistrarPasse avulso: %v", err)
	}

	itens, err := svc.ListCheckin(ctx, atendimentoRoles(), hoje)
	if err != nil {
		t.Fatalf("ListCheckin: %v", err)
	}
	// pAgendamento: 1 entrada (fonte 1). pPrescricao: 2 entradas — o
	// agendamento que originou a prescrição TAMBÉM é fonte 1 (sem filtro de
	// status, R2-BA), então a mesma pessoa aparece em agendamento E
	// prescrição (literal de PSS-001; ver o teste de duas entradas abaixo).
	// pAvulso: 1 entrada (fonte 3). Total: 4.
	if len(itens) != 4 {
		t.Fatalf("esperava 4 itens, veio %d: %+v", len(itens), itens)
	}

	tiposPorPessoa := map[string]map[string]bool{}
	for _, item := range itens {
		if tiposPorPessoa[item.PessoaID] == nil {
			tiposPorPessoa[item.PessoaID] = map[string]bool{}
		}
		tiposPorPessoa[item.PessoaID][item.Tipo] = true
	}
	if !tiposPorPessoa[pAgendamento]["agendamento"] {
		t.Errorf("pAgendamento sem entrada tipo=agendamento: %+v", tiposPorPessoa[pAgendamento])
	}
	if !tiposPorPessoa[pPrescricao]["agendamento"] || !tiposPorPessoa[pPrescricao]["prescricao"] {
		t.Errorf("pPrescricao deveria ter agendamento E prescricao: %+v", tiposPorPessoa[pPrescricao])
	}
	if !tiposPorPessoa[pAvulso]["passeAvulso"] {
		t.Errorf("pAvulso sem entrada tipo=passeAvulso: %+v", tiposPorPessoa[pAvulso])
	}
	_ = presc
}

// Quem tem agendamento do dia E prescrição ativa aparece nas DUAS fontes, em
// DUAS entradas (literal de PSS-001, Analyst.md tabela de edge cases) — e,
// registrado o passe por uma delas, AMBAS mostram a mesma marca do dia.
func TestIntegration_ListCheckin_AgendamentoEPrescricaoMesmaPessoa_DuasEntradasMesmaMarca(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente Dupla", atendenteRoles())
	atendente := pessoas.Principal{UID: "uid-at", PessoaID: atendenteID, Nome: "Atendente Dupla", Roles: atendenteRoles()}
	voluntariaPorta := pessoas.Principal{UID: "uid-porta", PessoaID: "porta-1", Nome: "Porta", Roles: atendimentoRoles()}
	hoje := todayTorontoDate(t)

	pessoa := seedPessoa(t, client, "Pessoa Dupla Entrada", "555-0203")
	// UM agendamento de hoje, que é a MESMA origem da prescrição (PSS-019):
	// ele conta como fonte 1 (sem filtro de status, R2-BA) e a prescrição
	// que ele originou conta como fonte 2 — duas entradas, uma pessoa.
	ag := seedAgendamentoRealizado(t, svc, ctx, pessoa, atendenteID)
	presc, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{AppointmentID: ag.ID, TotalPrescrito: 3})
	if err != nil {
		t.Fatalf("CriarPrescricao: %v", err)
	}

	itensAntes, err := svc.ListCheckin(ctx, atendimentoRoles(), hoje)
	if err != nil {
		t.Fatalf("ListCheckin antes do passe: %v", err)
	}
	entradasDaPessoaAntes := 0
	for _, item := range itensAntes {
		if item.PessoaID == pessoa {
			entradasDaPessoaAntes++
			if item.RecebeuPasseHoje {
				t.Error("antes de qualquer passe, RecebeuPasseHoje deveria ser false")
			}
		}
	}
	if entradasDaPessoaAntes != 2 {
		t.Fatalf("esperava 2 entradas para a pessoa (agendamento + prescrição), veio %d", entradasDaPessoaAntes)
	}

	passe, err := svc.RegistrarPasse(ctx, voluntariaPorta, atendimento.CreatePassePayload{PrescricaoID: presc.ID, SessionDate: hoje})
	if err != nil {
		t.Fatalf("RegistrarPasse: %v", err)
	}

	itensDepois, err := svc.ListCheckin(ctx, atendimentoRoles(), hoje)
	if err != nil {
		t.Fatalf("ListCheckin depois do passe: %v", err)
	}
	entradasDaPessoaDepois := 0
	for _, item := range itensDepois {
		if item.PessoaID != pessoa {
			continue
		}
		entradasDaPessoaDepois++
		if !item.RecebeuPasseHoje {
			t.Errorf("entrada tipo=%s deveria mostrar RecebeuPasseHoje == true", item.Tipo)
		}
		if item.PasseHojeID != passe.ID {
			t.Errorf("entrada tipo=%s PasseHojeID = %q, esperava %q", item.Tipo, item.PasseHojeID, passe.ID)
		}
	}
	if entradasDaPessoaDepois != 2 {
		t.Fatalf("esperava continuar com 2 entradas após o passe, veio %d", entradasDaPessoaDepois)
	}
}

// ListCheckin junta ActualVolunteerName no agendamento da fonte 1 — mesmo
// join vivo que ListAgendamentos já fazia (join não persistido, service.go
// nomeVoluntario). Regressão: a primeira implementação deste passo copiou
// só Name/Contact do atendido e esqueceu os dois ids de voluntário, deixando
// "Realizado por"/"Voluntário previsto" e a trava (que lê ActualVolunteerName
// no front) vazios na Recepção reescrita (Passo 27), achado ao rodar o smoke
// e2e do #8b contra o /checkin real.
func TestIntegration_ListCheckin_JuntaNomeDoVoluntarioEfetivo(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente Join Voluntario", atendenteRoles())
	hoje := todayTorontoDate(t)

	pessoa := seedPessoa(t, client, "Pessoa Emergencial Join", "555-0205")
	seedAgendamentoRealizado(t, svc, ctx, pessoa, atendenteID)

	itens, err := svc.ListCheckin(ctx, atendimentoRoles(), hoje)
	if err != nil {
		t.Fatalf("ListCheckin: %v", err)
	}
	achou := false
	for _, item := range itens {
		if item.PessoaID != pessoa || item.Tipo != "agendamento" {
			continue
		}
		achou = true
		if item.Agendamento == nil {
			t.Fatal("item tipo=agendamento sem Agendamento embutido")
		}
		if item.Agendamento.ActualVolunteerName != "Atendente Join Voluntario" {
			t.Errorf("ActualVolunteerName = %q, esperava o nome joinado da atendente", item.Agendamento.ActualVolunteerName)
		}
	}
	if !achou {
		t.Fatal("esperava a entrada tipo=agendamento da pessoa seedada")
	}
}

// Pessoa vinculada apagada do catálogo (tombstone irrecuperável) cai no
// placeholder — não quebra a listagem inteira.
func TestIntegration_ListCheckin_PessoaApagada_CaiNoPlaceholderSemQuebrarLista(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente Placeholder", atendenteRoles())
	hoje := todayTorontoDate(t)

	pessoaOrfa := seedPessoa(t, client, "Pessoa Que Vai Sumir", "555-0204")
	seedAgendamentoRealizado(t, svc, ctx, pessoaOrfa, atendenteID)

	// Apaga a Pessoa DEPOIS do agendamento criado — tombstone irrecuperável
	// (não é mesclagem, é remoção crua; mesmo efeito de leitura).
	if _, err := client.Collection(pessoas.Collection).Doc(pessoaOrfa).Delete(ctx); err != nil {
		t.Fatalf("delete pessoa: %v", err)
	}

	itens, err := svc.ListCheckin(ctx, atendimentoRoles(), hoje)
	if err != nil {
		t.Fatalf("ListCheckin não deveria falhar com pessoa órfã: %v", err)
	}
	achou := false
	for _, item := range itens {
		if item.PessoaID == pessoaOrfa {
			achou = true
			if item.Name != "(pessoa não encontrada)" {
				t.Errorf("Name = %q, esperava o placeholder", item.Name)
			}
		}
	}
	if !achou {
		t.Fatal("esperava a entrada da pessoa órfã presente (só o nome degrada, não a listagem)")
	}
}
