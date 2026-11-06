package atendimento_test

// Integration tests do blocker F2 (catalogo-pessoas-consistencia — P12):
// atendente mesclada continua titular da trava; voluntário efetivo com
// cadeia irrecuperável não destrava para terceiros (R6); reenviar o
// voluntário já gravado deixa de ser 400; canônica sem papel de atendente
// ainda é 400 (R5); cura dos dois campos; e os dois casos de regressão do
// Round 2 (CreateAgendamento continua rejeitando voluntário mesclado —
// R2-B1 — e a edição persiste o id CANÔNICO no campo tocado, verificado
// relendo o documento — R2-B2).
//
// Tombstone é simulado com Update direto em pessoas/{id}.mergedInto — nunca
// via pessoasmerge.Merge: pessoasmerge IMPORTA atendimento (para as classes
// de voluntário planejado/efetivo), então o inverso criaria ciclo de import.
//
// Helpers reusados de agendamento_integration_test.go / service_test.go,
// mesmo pacote atendimento_test: newTestClient, clearCollection,
// wednesdayDate, todayTorontoDate, seedPessoa, seedPessoaComRoles,
// atendenteRoles, atendimentoRoles, strPtr, rawID, expectHTTPError.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// tombstonearAtendimento grava mergedInto direto no doc pessoas/{id} —
// atalho de seed para simular o efeito de uma mesclagem sem chamar
// pessoasmerge (ciclo de import, ver cabeçalho do arquivo).
func tombstonearAtendimento(t *testing.T, client *firestore.Client, id, mergedInto string) {
	t.Helper()
	if _, err := client.Collection(pessoas.Collection).Doc(id).Update(context.Background(), []firestore.Update{
		{Path: "mergedInto", Value: mergedInto},
	}); err != nil {
		t.Fatalf("tombstonearAtendimento(%s → %s): %v", id, mergedInto, err)
	}
}

// (1) O blocker F2: uma atendente cuja Pessoa é absorvida numa mesclagem
// continua sendo a titular da trava, resolvida pelo id CANÔNICO — não pelo
// id morto que o documento ainda carrega.
func TestIntegration_VoluntarioCadeia_AtendenteMescladaContinuaTitularDaTrava(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida F2", "")
	atendenteAntiga := seedPessoaComRoles(t, client, "Ana Antiga", atendenteRoles())
	criadora := pessoas.Principal{UID: "uid-vol", PessoaID: "voluntaria-1", Nome: "Voluntária", Roles: atendimentoRoles()}

	ag, err := svc.CreateAgendamento(ctx, criadora, atendimento.CreateAgendamentoPayload{
		Date: todayTorontoDate(t), Emergency: true, PessoaID: atendida,
		ActualVolunteerPessoaID: &atendenteAntiga,
	})
	if err != nil {
		t.Fatalf("CreateAgendamento emergencial: %v", err)
	}
	if !ag.Locked {
		t.Fatal("emergencial com voluntário efetivo deve nascer travado")
	}

	// Ana é absorvida numa mesclagem — o campo persistido continua apontando
	// para o registro morto até a cura ou o re-apontamento da mesclagem
	// alcançarem este documento.
	canonicaID := seedPessoaComRoles(t, client, "Ana Canônica", atendenteRoles())
	tombstonearAtendimento(t, client, atendenteAntiga, canonicaID)

	// A MESMA pessoa, resolvida ao id canônico — como o login dela resolveria
	// via pessoas.ResolvePrincipal, que sempre segue a cadeia (D2).
	donaCanonica := pessoas.Principal{UID: "uid-ana-canonica", PessoaID: canonicaID, Nome: "Ana Canônica", Roles: atendenteRoles()}
	upd, err := svc.UpdateAgendamento(ctx, donaCanonica, ag.ID,
		atendimento.UpdateAgendamentoPayload{Notes: json.RawMessage(`"editado pela dona apos mesclagem"`)})
	if err != nil {
		t.Fatalf("atendente mesclada deveria continuar titular da trava (200, não 403): %v", err)
	}
	if upd.Notes != "editado pela dona apos mesclagem" {
		t.Errorf("notes = %q, esperava a edição da dona", upd.Notes)
	}

	// Um terceiro qualquer ainda leva 403 — a trava não afrouxou para todo mundo.
	terceiro := pessoas.Principal{UID: "uid-terceiro", PessoaID: "outra-pessoa-qualquer", Nome: "Outra", Roles: atendenteRoles()}
	_, err = svc.UpdateAgendamento(ctx, terceiro, ag.ID,
		atendimento.UpdateAgendamentoPayload{Notes: json.RawMessage(`"nao devia passar"`)})
	expectHTTPError(t, err, 403)
}

// (2) R6 — voluntário efetivo com cadeia IRRECUPERÁVEL (elo apagado no meio)
// não destrava para NINGUÉM: ResolveChainSoft degrada para id canônico
// vazio, e o contrato exige que o gate nunca devolva o id PEDIDO de volta
// como se resolvesse — senão um actualVolunteerPessoaId órfão "bateria" com
// um pr.PessoaID igualmente órfão e destravaria o registro para quem não é dono.
func TestIntegration_VoluntarioCadeia_CadeiaIrrecuperavelNaoDestravaParaTerceiros(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida R6", "")
	atendenteID := seedPessoaComRoles(t, client, "Helena Atendente", atendenteRoles())
	criadora := pessoas.Principal{UID: "uid-vol", PessoaID: "voluntaria-1", Nome: "Voluntária", Roles: atendimentoRoles()}

	ag, err := svc.CreateAgendamento(ctx, criadora, atendimento.CreateAgendamentoPayload{
		Date: todayTorontoDate(t), Emergency: true, PessoaID: atendida,
		ActualVolunteerPessoaID: &atendenteID,
	})
	if err != nil {
		t.Fatalf("CreateAgendamento emergencial: %v", err)
	}

	// Elo apagado: mergedInto aponta para um id que nunca existiu.
	tombstonearAtendimento(t, client, atendenteID, "id-inexistente-nunca-criado")

	terceiro := pessoas.Principal{UID: "uid-terceiro", PessoaID: "alguem-qualquer", Nome: "Alguém", Roles: atendenteRoles()}
	_, err = svc.UpdateAgendamento(ctx, terceiro, ag.ID,
		atendimento.UpdateAgendamentoPayload{Notes: json.RawMessage(`"nao devia passar"`)})
	expectHTTPError(t, err, 403)
}

// (3) Reenviar o voluntário JÁ GRAVADO (agora mesclado) deixa de ser 400 —
// antes do F2, resolveVoluntario (não dividida) rejeitava tombstone tanto na
// criação quanto na edição; a divisão (Passo 9) faz a edição RESOLVER.
func TestIntegration_VoluntarioCadeia_ReenviarVoluntarioGravadoDeixaDeSer400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	atendida := seedPessoa(t, client, "Atendida Reenvio", "")
	atendenteAntiga := seedPessoaComRoles(t, client, "Isa Antiga", atendenteRoles())
	pr := pessoas.Principal{PessoaID: "voluntaria-1", Nome: "Voluntária", Roles: atendimentoRoles()}

	ag, err := svc.CreateAgendamento(ctx, pr, atendimento.CreateAgendamentoPayload{
		Date: date, Slot: strPtr("18:10"), PessoaID: atendida,
		PlannedVolunteerPessoaID: &atendenteAntiga,
	})
	if err != nil {
		t.Fatalf("CreateAgendamento: %v", err)
	}

	canonicaID := seedPessoaComRoles(t, client, "Isa Canônica", atendenteRoles())
	tombstonearAtendimento(t, client, atendenteAntiga, canonicaID)

	updated, err := svc.UpdateAgendamento(ctx, pr, ag.ID,
		atendimento.UpdateAgendamentoPayload{PlannedVolunteerPessoaID: rawID(atendenteAntiga)})
	if err != nil {
		t.Fatalf("reenviar voluntário já gravado (agora mesclado) não deveria mais ser 400: %v", err)
	}
	if updated.PlannedVolunteerPessoaID != canonicaID {
		t.Errorf("PlannedVolunteerPessoaID = %q, esperava a canônica %q", updated.PlannedVolunteerPessoaID, canonicaID)
	}
}

// (4) R5 — a canônica resolvida por um voluntário tombstoneado SEM papel de
// atendente ainda é 400. resolveVoluntarioEdicao resolve a cadeia mas
// continua validando o papel NA canônica.
func TestIntegration_VoluntarioCadeia_CanonicaSemPapelAindaE400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	atendida := seedPessoa(t, client, "Atendida Sem Papel", "")
	atendenteAntiga := seedPessoaComRoles(t, client, "Julia Antiga", atendenteRoles())
	pr := pessoas.Principal{PessoaID: "voluntaria-1", Nome: "Voluntária", Roles: atendimentoRoles()}

	ag, err := svc.CreateAgendamento(ctx, pr, atendimento.CreateAgendamentoPayload{
		Date: date, Slot: strPtr("18:35"), PessoaID: atendida,
		PlannedVolunteerPessoaID: &atendenteAntiga,
	})
	if err != nil {
		t.Fatalf("CreateAgendamento: %v", err)
	}

	// A canônica é só voluntária — não atendente.
	canonicaSemPapel := seedPessoaComRoles(t, client, "Julia Sem Papel", atendimentoRoles())
	tombstonearAtendimento(t, client, atendenteAntiga, canonicaSemPapel)

	_, err = svc.UpdateAgendamento(ctx, pr, ag.ID,
		atendimento.UpdateAgendamentoPayload{PlannedVolunteerPessoaID: rawID(atendenteAntiga)})
	expectHTTPError(t, err, 400)
}

// (5) Cura (A4) dos DOIS campos de voluntário — não tocados pelo patch:
// UpdateAgendamento já grava o documento por outro motivo (editar notes), e
// os campos planejado/efetivo, ambos tombstoneados, são regravados para o
// canônico na MESMA operação, com o sufixo de audit.
func TestIntegration_VoluntarioCadeia_CuraDosDoisCampos(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	atendida := seedPessoa(t, client, "Atendida Cura Dupla", "")
	plannedAntiga := seedPessoaComRoles(t, client, "Karin Planejada", atendenteRoles())
	actualAntiga := seedPessoaComRoles(t, client, "Laura Efetiva", atendenteRoles())
	pr := pessoas.Principal{PessoaID: "voluntaria-1", Nome: "Voluntária", Roles: atendimentoRoles()}

	ag, err := svc.CreateAgendamento(ctx, pr, atendimento.CreateAgendamentoPayload{
		Date: date, Slot: strPtr("19:00"), PessoaID: atendida,
		PlannedVolunteerPessoaID: &plannedAntiga,
	})
	if err != nil {
		t.Fatalf("CreateAgendamento: %v", err)
	}
	// actualVolunteerPessoaId só é setável em criação emergencial ou por
	// PATCH em status realizado — semear direto no documento é o atalho
	// (mesmo padrão de seedReservaOrfa no almoco): o que este teste exercita
	// é a CURA de um campo já persistido, não o caminho de escrita dele.
	if _, err := client.Collection(atendimento.Collection).Doc(ag.ID).Update(ctx, []firestore.Update{
		{Path: "actualVolunteerPessoaId", Value: actualAntiga},
		{Path: "status", Value: atendimento.StatusRealizado},
	}); err != nil {
		t.Fatalf("seed actualVolunteerPessoaId direto: %v", err)
	}

	plannedCanonica := seedPessoaComRoles(t, client, "Karin Canônica", atendenteRoles())
	actualCanonica := seedPessoaComRoles(t, client, "Laura Canônica", atendenteRoles())
	tombstonearAtendimento(t, client, plannedAntiga, plannedCanonica)
	tombstonearAtendimento(t, client, actualAntiga, actualCanonica)

	clearCollection(t, client, "audit") // só interessa o audit da edição de cura

	// PATCH que NÃO toca nenhum dos dois campos de voluntário — só as notes.
	updated, err := svc.UpdateAgendamento(ctx, pr, ag.ID,
		atendimento.UpdateAgendamentoPayload{Notes: json.RawMessage(`"so notas"`)})
	if err != nil {
		t.Fatalf("UpdateAgendamento (cura dos dois campos): %v", err)
	}
	if updated.PlannedVolunteerPessoaID != plannedCanonica {
		t.Errorf("PlannedVolunteerPessoaID = %q, esperava curado para %q", updated.PlannedVolunteerPessoaID, plannedCanonica)
	}
	if updated.ActualVolunteerPessoaID != actualCanonica {
		t.Errorf("ActualVolunteerPessoaID = %q, esperava curado para %q", updated.ActualVolunteerPessoaID, actualCanonica)
	}

	snap, err := client.Collection(atendimento.Collection).Doc(ag.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get agendamento pós-cura: %v", err)
	}
	if snap.Data()["plannedVolunteerPessoaId"] != plannedCanonica {
		t.Errorf("persisted planned = %v, esperava %q", snap.Data()["plannedVolunteerPessoaId"], plannedCanonica)
	}
	if snap.Data()["actualVolunteerPessoaId"] != actualCanonica {
		t.Errorf("persisted actual = %v, esperava %q", snap.Data()["actualVolunteerPessoaId"], actualCanonica)
	}

	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(audits) != 1 {
		t.Fatalf("esperava 1 audit da edição, veio %d", len(audits))
	}
	action, _ := audits[0].Data()["action"].(string)
	if !strings.Contains(action, "vínculo de pessoa atualizado para o registro canônico após mesclagem") {
		t.Errorf("audit action = %q, esperava o sufixo de cura", action)
	}
}

// (6) R2-B1 — regressão que a divisão de resolveVoluntario existe para
// impedir: CreateAgendamento continua REJEITANDO um voluntário mesclado
// (D16 intacto), mesmo que a edição já resolva. Sem o teste, "unificar" as
// duas funções de volta afrouxaria a CRIAÇÃO em silêncio.
func TestIntegration_VoluntarioCadeia_CreateComVoluntarioMescladoContinua400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	atendida := seedPessoa(t, client, "Atendida Criacao Rejeita", "")
	canonica := seedPessoaComRoles(t, client, "Mara Canônica", atendenteRoles())
	fantasma := seedPessoaComRoles(t, client, "Mara Fantasma", atendenteRoles())
	tombstonearAtendimento(t, client, fantasma, canonica)

	pr := pessoas.Principal{PessoaID: "voluntaria-1", Nome: "Voluntária", Roles: atendimentoRoles()}
	_, err := svc.CreateAgendamento(ctx, pr, atendimento.CreateAgendamentoPayload{
		Date: date, Slot: strPtr("18:10"), PessoaID: atendida,
		PlannedVolunteerPessoaID: &fantasma,
	})
	expectHTTPError(t, err, 400)

	snaps, err := client.Collection(atendimento.Collection).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar agendamentos: %v", err)
	}
	if len(snaps) != 0 {
		t.Errorf("esperava 0 agendamentos após 400 (criação rejeita voluntário mesclado, D16), veio %d", len(snaps))
	}
}

// (7) R2-B2 — a edição persiste o id CANÔNICO no campo TOCADO, verificado
// RELENDO O DOCUMENTO — nunca pela resposta. O defeito original passava
// despercebido porque a resposta já trazia o nome certo (join vivo) mesmo
// quando o id gravado continuava o do registro morto.
func TestIntegration_VoluntarioCadeia_EdicaoPersisteIdCanonicoNoCampoTocado(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	atendida := seedPessoa(t, client, "Atendida R2B2", "")
	pr := pessoas.Principal{PessoaID: "voluntaria-1", Nome: "Voluntária", Roles: atendimentoRoles()}

	ag, err := svc.CreateAgendamento(ctx, pr, atendimento.CreateAgendamentoPayload{
		Date: date, Slot: strPtr("18:35"), PessoaID: atendida,
	})
	if err != nil {
		t.Fatalf("CreateAgendamento: %v", err)
	}

	canonica := seedPessoaComRoles(t, client, "Nina Canônica", atendenteRoles())
	fantasma := seedPessoaComRoles(t, client, "Nina Fantasma", atendenteRoles())
	tombstonearAtendimento(t, client, fantasma, canonica)

	if _, err := svc.UpdateAgendamento(ctx, pr, ag.ID,
		atendimento.UpdateAgendamentoPayload{PlannedVolunteerPessoaID: rawID(fantasma)}); err != nil {
		t.Fatalf("UpdateAgendamento com voluntário tombstoned deveria resolver: %v", err)
	}

	snap, err := client.Collection(atendimento.Collection).Doc(ag.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get agendamento: %v", err)
	}
	if snap.Data()["plannedVolunteerPessoaId"] != canonica {
		t.Errorf("plannedVolunteerPessoaId persistido = %v, esperava a canônica %q (não o tombstone %q)",
			snap.Data()["plannedVolunteerPessoaId"], canonica, fantasma)
	}
}
