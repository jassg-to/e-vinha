package atendimento_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
)

// Integration tests do gancho BR-AF-AGD-009 (Passo 11, Architect.md A9) —
// exigem o emulador. Reusa os helpers já existentes no pacote
// (newTestClient/clearCollection/seedPessoa/seedPessoaComRoles/
// atendenteRoles/seedAgendamentoRealizado/atendentePrincipal/
// tombstonearAtendimento/expectHTTPError, clearServicosCollections/
// countAuditEntries de servicos_integration_test.go/passes_integration_test.go).

// --- POSITIVOS: devem bloquear com 409 ---

func TestIntegration_Gancho_SaiDeRealizado_ComInscricaoVinculada_Returns409(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Gancho Status", "555-0300")
	atendenteID := seedPessoaComRoles(t, client, "Atendente Gancho Status", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Gancho Status")

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	if _, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-01",
	}); err != nil {
		t.Fatalf("CriarInscricao: %v", err)
	}
	// A criação do agendamento (seedAgendamentoRealizado) JÁ grava 1 entrada
	// de audit — a asserção correta é "não aumentou", não "é zero".
	auditAntes := countAuditEntries(t, client, "agendamento", ag.ID)

	_, err := svc.UpdateAgendamento(ctx, atendente, ag.ID,
		atendimento.UpdateAgendamentoPayload{Status: strPtr(atendimento.StatusCancelado)})
	expectHTTPError(t, err, 409)
	if he, ok := err.(*atendimento.HTTPError); ok && he.Message != atendimento.MsgInscricaoVinculada {
		t.Errorf("mensagem = %q, esperava %q", he.Message, atendimento.MsgInscricaoVinculada)
	}

	snap, gerr := client.Collection(atendimento.Collection).Doc(ag.ID).Get(ctx)
	if gerr != nil {
		t.Fatalf("Get agendamento: %v", gerr)
	}
	if snap.Data()["status"] != atendimento.StatusRealizado {
		t.Errorf("status deveria continuar 'realizado' — nada é gravado numa recusa, veio %v", snap.Data()["status"])
	}
	if depois := countAuditEntries(t, client, "agendamento", ag.ID); depois != auditAntes {
		t.Errorf("recusa do gancho não deveria gravar audit do agendamento — antes=%d depois=%d", auditAntes, depois)
	}
}

func TestIntegration_Gancho_TrocaVoluntarioEfetivo_ComInscricaoVinculada_Returns409(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Gancho Troca", "555-0301")
	atendenteID := seedPessoaComRoles(t, client, "Atendente Gancho Troca", atendenteRoles())
	outroID := seedPessoaComRoles(t, client, "Outro Atendente Gancho Troca", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Gancho Troca")

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	if _, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-02",
	}); err != nil {
		t.Fatalf("CriarInscricao: %v", err)
	}

	_, err := svc.UpdateAgendamento(ctx, atendente, ag.ID,
		atendimento.UpdateAgendamentoPayload{ActualVolunteerPessoaID: json.RawMessage(`"` + outroID + `"`)})
	expectHTTPError(t, err, 409)
	if he, ok := err.(*atendimento.HTTPError); ok && he.Message != atendimento.MsgInscricaoVinculada {
		t.Errorf("mensagem = %q, esperava %q", he.Message, atendimento.MsgInscricaoVinculada)
	}
}

// R2-F1: este é o caso que o predicado antigo (actualSetExplicito) deixava
// PASSAR — remoção via null com status continuando `realizado`.
func TestIntegration_Gancho_RemocaoViaNull_ComInscricaoVinculada_Returns409(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Gancho Remove Null", "555-0302")
	atendenteID := seedPessoaComRoles(t, client, "Atendente Gancho Remove Null", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Gancho Remove Null")

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	if _, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-03",
	}); err != nil {
		t.Fatalf("CriarInscricao: %v", err)
	}

	_, err := svc.UpdateAgendamento(ctx, atendente, ag.ID,
		atendimento.UpdateAgendamentoPayload{ActualVolunteerPessoaID: json.RawMessage(`null`)})
	expectHTTPError(t, err, 409)
	if he, ok := err.(*atendimento.HTTPError); ok && he.Message != atendimento.MsgInscricaoVinculada {
		t.Errorf("mensagem = %q, esperava %q", he.Message, atendimento.MsgInscricaoVinculada)
	}
}

// Idem, via string vazia explícita — mesmo efeito que null (limpar o campo).
func TestIntegration_Gancho_RemocaoViaStringVazia_ComInscricaoVinculada_Returns409(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Gancho Remove Vazio", "555-0303")
	atendenteID := seedPessoaComRoles(t, client, "Atendente Gancho Remove Vazio", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Gancho Remove Vazio")

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	if _, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-04",
	}); err != nil {
		t.Fatalf("CriarInscricao: %v", err)
	}

	_, err := svc.UpdateAgendamento(ctx, atendente, ag.ID,
		atendimento.UpdateAgendamentoPayload{ActualVolunteerPessoaID: json.RawMessage(`""`)})
	expectHTTPError(t, err, 409)
}

// --- NEGATIVOS: não devem bloquear ---

func TestIntegration_Gancho_PatchOutroCampo_ComInscricaoVinculada_Permitido(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Gancho Outro Campo", "555-0304")
	atendenteID := seedPessoaComRoles(t, client, "Atendente Gancho Outro Campo", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Gancho Outro Campo")

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	if _, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-05",
	}); err != nil {
		t.Fatalf("CriarInscricao: %v", err)
	}

	updated, err := svc.UpdateAgendamento(ctx, atendente, ag.ID,
		atendimento.UpdateAgendamentoPayload{Notes: json.RawMessage(`"apenas observação"`)})
	if err != nil {
		t.Fatalf("UpdateAgendamento (só notes, não deveria bloquear): %v", err)
	}
	if updated.Notes != "apenas observação" {
		t.Errorf("Notes = %q, esperava a nova observação", updated.Notes)
	}
	if updated.Status != atendimento.StatusRealizado {
		t.Errorf("status deveria continuar realizado, veio %q", updated.Status)
	}
}

func TestIntegration_Gancho_TrocaParaMesmaPessoa_ComInscricaoVinculada_Permitido(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Gancho Mesma Pessoa", "555-0305")
	atendenteID := seedPessoaComRoles(t, client, "Atendente Gancho Mesma Pessoa", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Gancho Mesma Pessoa")

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	if _, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-06",
	}); err != nil {
		t.Fatalf("CriarInscricao: %v", err)
	}

	// "Troca" para a MESMA Pessoa já registrada — no-op, mesmo predicado de
	// AD-045 — não deveria disparar o gancho.
	updated, err := svc.UpdateAgendamento(ctx, atendente, ag.ID,
		atendimento.UpdateAgendamentoPayload{ActualVolunteerPessoaID: json.RawMessage(`"` + atendenteID + `"`)})
	if err != nil {
		t.Fatalf("UpdateAgendamento (mesma pessoa, não deveria bloquear): %v", err)
	}
	if updated.ActualVolunteerPessoaID != atendenteID {
		t.Errorf("ActualVolunteerPessoaID = %q, esperava %q (inalterado)", updated.ActualVolunteerPessoaID, atendenteID)
	}
}

// Cura de carona pós-mesclagem (campo AUSENTE do patch, R3.2 preservado):
// o voluntário efetivo foi absorvido numa mesclagem DEPOIS da inscrição; um
// PATCH que não toca nem status nem o campo de voluntário regrava o id
// CANÔNICO de carona (F2/A4) — isso NÃO é a troca que o gancho bloqueia.
func TestIntegration_Gancho_CuraDeCaronaPosMesclagem_NaoDispara(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Gancho Cura", "555-0306")
	atendenteVelho := seedPessoaComRoles(t, client, "Atendente Velho Cura", atendenteRoles())
	atendente := atendentePrincipal(atendenteVelho, "Atendente Velho Cura")

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteVelho)
	if _, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-07",
	}); err != nil {
		t.Fatalf("CriarInscricao: %v", err)
	}

	atendenteCanonico := seedPessoaComRoles(t, client, "Atendente Canonico Cura", atendenteRoles())
	tombstonearAtendimento(t, client, atendenteVelho, atendenteCanonico)

	atendenteCanonicoPr := atendentePrincipal(atendenteCanonico, "Atendente Canonico Cura")
	updated, err := svc.UpdateAgendamento(ctx, atendenteCanonicoPr, ag.ID,
		atendimento.UpdateAgendamentoPayload{Notes: json.RawMessage(`"so notas"`)})
	if err != nil {
		t.Fatalf("UpdateAgendamento (cura de carona, não deveria bloquear): %v", err)
	}
	if updated.ActualVolunteerPessoaID != atendenteCanonico {
		t.Errorf("cura deveria regravar o id CANÔNICO, veio %q esperava %q", updated.ActualVolunteerPessoaID, atendenteCanonico)
	}

	// A inscrição sobrevive intacta — a cura não é a troca que o gancho bloqueia.
	inscricoes, err := svc.ListarInscricoesDoAgendamento(ctx, atendimentoRoles(), ag.ID)
	if err != nil {
		t.Fatalf("ListarInscricoesDoAgendamento: %v", err)
	}
	if len(inscricoes) != 1 {
		t.Errorf("esperava 1 inscrição sobrevivendo à cura, veio %d", len(inscricoes))
	}
}

// Liberação: cancelada a inscrição, sair de `realizado` volta a ser
// permitido — Q3, "existe inscrição vinculada" é pergunta de EXISTÊNCIA.
func TestIntegration_Gancho_LiberacaoAposCancelarInscricao(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Gancho Liberacao", "555-0307")
	atendenteID := seedPessoaComRoles(t, client, "Atendente Gancho Liberacao", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Gancho Liberacao")

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	view, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-08",
	})
	if err != nil {
		t.Fatalf("CriarInscricao: %v", err)
	}

	// Antes de cancelar: bloqueado.
	if _, err := svc.UpdateAgendamento(ctx, atendente, ag.ID,
		atendimento.UpdateAgendamentoPayload{Status: strPtr(atendimento.StatusCancelado)}); err == nil {
		t.Fatal("esperava 409 antes de cancelar a inscrição")
	}

	if err := svc.CancelarInscricao(ctx, atendente, view.ID); err != nil {
		t.Fatalf("CancelarInscricao: %v", err)
	}

	updated, err := svc.UpdateAgendamento(ctx, atendente, ag.ID,
		atendimento.UpdateAgendamentoPayload{Status: strPtr(atendimento.StatusCancelado)})
	if err != nil {
		t.Fatalf("UpdateAgendamento (depois de cancelar, deveria ser permitido): %v", err)
	}
	if updated.Status != atendimento.StatusCancelado {
		t.Errorf("status = %q, esperava %q", updated.Status, atendimento.StatusCancelado)
	}
}

// --- PRECEDÊNCIA (R2-N4): o 400 pré-existente vence o 409 do gancho ---

func TestIntegration_Gancho_TrocaVoluntarioESaiDeRealizado_Retorna400NaoQuatroCentoNove(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Gancho Precedencia", "555-0308")
	atendenteID := seedPessoaComRoles(t, client, "Atendente Gancho Precedencia", atendenteRoles())
	outroID := seedPessoaComRoles(t, client, "Outro Atendente Precedencia", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Gancho Precedencia")

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	if _, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-09",
	}); err != nil {
		t.Fatalf("CriarInscricao: %v", err)
	}

	_, err := svc.UpdateAgendamento(ctx, atendente, ag.ID, atendimento.UpdateAgendamentoPayload{
		ActualVolunteerPessoaID: json.RawMessage(`"` + outroID + `"`),
		Status:                  strPtr(atendimento.StatusCancelado),
	})
	expectHTTPError(t, err, 400)
	if he, ok := err.(*atendimento.HTTPError); ok && he.Message != "voluntário efetivo só pode ser registrado em atendimento realizado" {
		t.Errorf("mensagem = %q, esperava o 400 pré-existente de voluntário/status", he.Message)
	}
}
