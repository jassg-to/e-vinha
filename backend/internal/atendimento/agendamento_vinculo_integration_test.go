package atendimento_test

// Integration tests do vínculo editável (P10) no agendamento — exigem emulator
// Firestore em localhost:8080. Skip quando inalcançável (via newTestClient).
// Arquivo próprio (Architect.md §Arquivos a criar).
//
// Helpers reusados de agendamento_integration_test.go / service_test.go, mesmo
// pacote atendimento_test: newTestClient, clearCollection, wednesdayDate,
// seedPessoa, seedPessoaComRoles, atendenteRoles, atendimentoRoles, strPtr,
// rawID, expectHTTPError.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// --- troca válida: name/contact da resposta vêm da Pessoa NOVA ---

func TestIntegration_AgendamentoVinculo_TrocaValida_NomeTelefoneDaPessoaNova(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	pessoaA := seedPessoa(t, client, "Pessoa A", "+15145550001")
	pessoaB := seedPessoa(t, client, "Pessoa B", "+15145550002")

	ag, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:10"), PessoaID: pessoaA})
	if err != nil {
		t.Fatalf("CreateAgendamento: %v", err)
	}

	updated, err := svc.UpdateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()}, ag.ID,
		atendimento.UpdateAgendamentoPayload{PessoaID: rawID(pessoaB)})
	if err != nil {
		t.Fatalf("UpdateAgendamento (troca): %v", err)
	}
	if updated.PessoaID != pessoaB {
		t.Errorf("PessoaID = %q, esperava %q", updated.PessoaID, pessoaB)
	}
	if updated.Name != "Pessoa B" {
		t.Errorf("Name = %q, esperava %q (join com a Pessoa NOVA)", updated.Name, "Pessoa B")
	}
	if updated.Contact != "+15145550002" {
		t.Errorf("Contact = %q, esperava %q (join com a Pessoa NOVA)", updated.Contact, "+15145550002")
	}
	snap, err := client.Collection("agendamentos").Doc(ag.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get agendamento: %v", err)
	}
	if snap.Data()["pessoaId"] != pessoaB {
		t.Errorf("persisted pessoaId = %v, esperava %s", snap.Data()["pessoaId"], pessoaB)
	}
}

// --- remoção rejeitada, nada gravado ---

func TestIntegration_AgendamentoVinculo_RemocaoRejeitada_SemGravar(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	pessoaA := seedPessoa(t, client, "Pessoa A", "")

	ag, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:35"), PessoaID: pessoaA})
	if err != nil {
		t.Fatalf("CreateAgendamento: %v", err)
	}

	_, err = svc.UpdateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()}, ag.ID,
		atendimento.UpdateAgendamentoPayload{PessoaID: json.RawMessage(`null`)})
	expectHTTPError(t, err, 400)
	if he, ok := err.(*atendimento.HTTPError); ok && he.Message != "pessoa é obrigatória" {
		t.Errorf("mensagem = %q, esperava %q", he.Message, "pessoa é obrigatória")
	}

	snap, err := client.Collection("agendamentos").Doc(ag.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get agendamento: %v", err)
	}
	if snap.Data()["pessoaId"] != pessoaA {
		t.Errorf("agendamento deveria ficar intacto (pessoaId=%s), veio %v", pessoaA, snap.Data()["pessoaId"])
	}
}

// --- inexistente → 400 sem gravar (agendamento NÃO travado) ---

func TestIntegration_AgendamentoVinculo_Inexistente400_SemGravar(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	pessoaA := seedPessoa(t, client, "Pessoa A", "")

	ag, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("19:00"), PessoaID: pessoaA})
	if err != nil {
		t.Fatalf("CreateAgendamento: %v", err)
	}

	_, err = svc.UpdateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()}, ag.ID,
		atendimento.UpdateAgendamentoPayload{PessoaID: rawID("nao-existe")})
	expectHTTPError(t, err, 400)
	if he, ok := err.(*atendimento.HTTPError); ok && he.Message != "pessoa não encontrada" {
		t.Errorf("mensagem = %q, esperava %q", he.Message, "pessoa não encontrada")
	}

	snap, err := client.Collection("agendamentos").Doc(ag.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get agendamento: %v", err)
	}
	if snap.Data()["pessoaId"] != pessoaA {
		t.Errorf("agendamento deveria ficar intacto (pessoaId=%s), veio %v", pessoaA, snap.Data()["pessoaId"])
	}
}

// --- tombstone → grava a canônica ---

func TestIntegration_AgendamentoVinculo_Tombstone_GravaCanonica(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	pessoaA := seedPessoa(t, client, "Pessoa A", "")
	canonica := seedPessoa(t, client, "Canônica", "+15145559999")
	fantasma := seedPessoa(t, client, "Fantasma", "")
	if _, err := client.Collection(pessoas.Collection).Doc(fantasma).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: canonica},
	}); err != nil {
		t.Fatalf("tombstoning pessoa: %v", err)
	}

	ag, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("19:30"), PessoaID: pessoaA})
	if err != nil {
		t.Fatalf("CreateAgendamento: %v", err)
	}

	updated, err := svc.UpdateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()}, ag.ID,
		atendimento.UpdateAgendamentoPayload{PessoaID: rawID(fantasma)})
	if err != nil {
		t.Fatalf("UpdateAgendamento com pessoaId tombstoned deveria RESOLVER, não rejeitar: %v", err)
	}
	if updated.PessoaID != canonica {
		t.Errorf("PessoaID = %q, esperava a canônica %q (nunca o tombstone)", updated.PessoaID, canonica)
	}
	if updated.Name != "Canônica" {
		t.Errorf("Name = %q, esperava o nome da canônica", updated.Name)
	}
}

// --- troca para a mesma Pessoa: no-op, sem menção no audit ---

func TestIntegration_AgendamentoVinculo_TrocaParaMesmaPessoa_SemMencaoNoAudit(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	pessoaA := seedPessoa(t, client, "Pessoa A", "")

	ag, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:10"), PessoaID: pessoaA})
	if err != nil {
		t.Fatalf("CreateAgendamento: %v", err)
	}
	clearCollection(t, client, "audit") // só interessa o audit da edição

	updated, err := svc.UpdateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()}, ag.ID,
		atendimento.UpdateAgendamentoPayload{PessoaID: rawID(pessoaA)})
	if err != nil {
		t.Fatalf("UpdateAgendamento (troca para a mesma pessoa): %v", err)
	}
	if updated.PessoaID != pessoaA {
		t.Errorf("PessoaID = %q, esperava preservado %q", updated.PessoaID, pessoaA)
	}

	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(audits) != 1 {
		t.Fatalf("esperava 1 audit de edição, veio %d", len(audits))
	}
	action, _ := audits[0].Data()["action"].(string)
	if strings.Contains(action, "pessoa trocada") {
		t.Errorf("audit action = %q, NÃO deveria mencionar troca de pessoa (no-op)", action)
	}
}

// --- precedência: trava barra ANTES de qualquer validação de pessoa ---

// TestIntegration_AgendamentoVinculo_Travado_PessoaIdInexistente_Retorna403NaoQuatrocentos
// pina CriticReview R1-A2/S2: a resolução do vínculo (validação de existência
// de Pessoa) vive ABAIXO do gate de trava. Um terceiro que não é o voluntário
// efetivo, mandando um pessoaId que nem existe, tem de receber 403 (trava) —
// nunca 400 (validação de pessoa), que vazaria a existência do id checado.
func TestIntegration_AgendamentoVinculo_Travado_PessoaIdInexistente_Retorna403NaoQuatrocentos(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Emergencial", "")
	atendenteID := seedPessoaComRoles(t, client, "Ana Atendente", atendenteRoles())
	criadora := pessoas.Principal{UID: "uid-vol", PessoaID: "voluntaria-1", Nome: "Voluntária", Roles: atendimentoRoles()}

	ag, err := svc.CreateAgendamento(ctx, criadora, atendimento.CreateAgendamentoPayload{
		Date: todayTorontoDate(t), Emergency: true, PessoaID: atendida,
		ActualVolunteerPessoaID: &atendenteID,
	})
	if err != nil {
		t.Fatalf("CreateAgendamento emergencial: %v", err)
	}
	if !ag.Locked {
		t.Fatal("emergencial com voluntário efetivo deve nascer travado")
	}

	// Terceiro (a própria criadora, que não é a dona da trava) manda um
	// pessoaId que NEM EXISTE — se a ordem estivesse invertida, isto voltaria
	// 400 "pessoa não encontrada" em vez de 403.
	_, err = svc.UpdateAgendamento(ctx, criadora, ag.ID,
		atendimento.UpdateAgendamentoPayload{PessoaID: rawID("nao-existe-de-verdade")})
	expectHTTPError(t, err, 403)
}

// TestIntegration_AgendamentoVinculo_NaoTravado_PessoaIdInexistente_Retorna400
// é o par da precedência acima: SEM trava, o mesmo pessoaId inexistente volta
// 400 normalmente — prova que a ordem só se inverte por causa do gate, não que
// a validação de pessoa sumiu.
func TestIntegration_AgendamentoVinculo_NaoTravado_PessoaIdInexistente_Retorna400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	pessoaA := seedPessoa(t, client, "Pessoa A", "")

	ag, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:35"), PessoaID: pessoaA})
	if err != nil {
		t.Fatalf("CreateAgendamento: %v", err)
	}

	_, err = svc.UpdateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()}, ag.ID,
		atendimento.UpdateAgendamentoPayload{PessoaID: rawID("nao-existe-de-verdade")})
	expectHTTPError(t, err, 400)
}
