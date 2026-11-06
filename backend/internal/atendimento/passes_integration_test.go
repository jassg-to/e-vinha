package atendimento_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/carga"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Integration tests das QUATRO transações de af-passes-prescricoes (Passo
// 15) — exigem o emulador Firestore (mesmo idioma de
// agendamento_integration_test.go: newTestClient/clearCollection/seedPessoa/
// seedPessoaComRoles/atendenteRoles/atendimentoRoles/todayTorontoDate já
// existem lá, mesmo pacote).

func clearPassesCollections(t *testing.T, client *firestore.Client) {
	t.Helper()
	clearCollection(t, client, atendimento.CollectionPrescricoes)
	clearCollection(t, client, atendimento.CollectionPasses)
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
}

// seedAgendamentoRealizado cria um agendamento EMERGENCIAL (nasce realizado,
// sem slot) com o voluntário efetivo dado — atalho de setup mais curto que
// regular→PATCH para os testes desta mordida, mesmo idioma de
// TestIntegration_Emergencial_TravaImediataParaTerceiro.
func seedAgendamentoRealizado(t *testing.T, svc *atendimento.Service, ctx context.Context, pessoaID, atendenteID string) *atendimento.Agendamento {
	t.Helper()
	criadora := pessoas.Principal{UID: "uid-criadora", PessoaID: "criadora-1", Nome: "Criadora", Roles: atendimentoRoles()}
	ag, err := svc.CreateAgendamento(ctx, criadora, atendimento.CreateAgendamentoPayload{
		Date: todayTorontoDate(t), Emergency: true, PessoaID: pessoaID,
		ActualVolunteerPessoaID: &atendenteID,
	})
	if err != nil {
		t.Fatalf("seedAgendamentoRealizado: %v", err)
	}
	return ag
}

func readPrescricaoDoc(t *testing.T, client *firestore.Client, id string) map[string]interface{} {
	t.Helper()
	snap, err := client.Collection(atendimento.CollectionPrescricoes).Doc(id).Get(context.Background())
	if err != nil {
		t.Fatalf("readPrescricaoDoc(%s): %v", id, err)
	}
	return snap.Data()
}

func readPasseDoc(t *testing.T, client *firestore.Client, id string) map[string]interface{} {
	t.Helper()
	snap, err := client.Collection(atendimento.CollectionPasses).Doc(id).Get(context.Background())
	if err != nil {
		t.Fatalf("readPasseDoc(%s): %v", id, err)
	}
	return snap.Data()
}

func countAuditEntries(t *testing.T, client *firestore.Client, entityType, targetID string) int {
	t.Helper()
	snaps, err := client.Collection("audit").
		Where("entityType", "==", entityType).
		Where("targetId", "==", targetID).
		Documents(context.Background()).GetAll()
	if err != nil {
		t.Fatalf("countAuditEntries: %v", err)
	}
	return len(snaps)
}

// --- CriarPrescricao: PSS-004/006/007 ---

func TestIntegration_CriarPrescricao_ConcluiAnteriorAtivaMesmaTransacao(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Prescricao", "555-0100")
	atendenteID := seedPessoaComRoles(t, client, "Atendente Passes", atendenteRoles())
	atendente := pessoas.Principal{UID: "uid-at", PessoaID: atendenteID, Nome: "Atendente Passes", Roles: atendenteRoles()}

	ag1 := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	presc1, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{AppointmentID: ag1.ID, TotalPrescrito: 5})
	if err != nil {
		t.Fatalf("CriarPrescricao #1: %v", err)
	}
	if presc1.Status != atendimento.PrescricaoStatusAtivo {
		t.Fatalf("presc1.Status = %q, esperava ativo", presc1.Status)
	}

	ag2 := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	presc2, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{AppointmentID: ag2.ID, TotalPrescrito: 3})
	if err != nil {
		t.Fatalf("CriarPrescricao #2: %v", err)
	}
	if presc2.Status != atendimento.PrescricaoStatusAtivo {
		t.Fatalf("presc2.Status = %q, esperava ativo", presc2.Status)
	}

	presc1Doc := readPrescricaoDoc(t, client, presc1.ID)
	if presc1Doc["status"] != atendimento.PrescricaoStatusConcluida {
		t.Errorf("presc1 deveria estar concluida na MESMA transação da #2, veio %v", presc1Doc["status"])
	}

	if countAuditEntries(t, client, "prescricao", presc1.ID) != 1 {
		t.Error("esperava 1 entrada de audit para presc1 (criação)")
	}
	if countAuditEntries(t, client, "prescricao", presc2.ID) != 1 {
		t.Error("esperava 1 entrada de audit para presc2 (criação)")
	}
}

func TestIntegration_CriarPrescricao_QuemNaoEAtualVolunteer_Returns403(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Outro Ator", "555-0101")
	atendenteID := seedPessoaComRoles(t, client, "Dona da Trava", atendenteRoles())
	outroID := seedPessoaComRoles(t, client, "Outro Atendente", atendenteRoles())
	outro := pessoas.Principal{UID: "uid-outro", PessoaID: outroID, Nome: "Outro Atendente", Roles: atendenteRoles()}

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	_, err := svc.CriarPrescricao(ctx, outro, atendimento.CreatePrescricaoPayload{AppointmentID: ag.ID, TotalPrescrito: 2})
	expectHTTPError(t, err, 403)
}

// Achado F2 da Fase 5 do sdd-avaliador sobre a #10 (af-servicos-mensais)
// apontou que GatePodePrescrever (irmão do gate de procedência de SVC-009)
// comparava o ator contra ag.ActualVolunteerPessoaID CRU. Decisão da dona,
// 2026-08-25: canonicalizado sempre, alinhado com o gate de trava
// (TestIntegration_VoluntarioCadeia_AtendenteMescladaContinuaTitularDaTrava em
// voluntario_cadeia_integration_test.go) e com o gate irmão de SVC-009
// (TestIntegration_CriarInscricao_AtendenteMescladaContinuaProcedencia em
// servicos_integration_test.go, mesmo padrão espelhado aqui) — uma atendente
// absorvida numa mesclagem continua sendo a mesma pessoa e continua podendo
// prescrever passes para o próprio atendimento, resolvida pelo id CANÔNICO.
func TestIntegration_CriarPrescricao_AtendenteMescladaContinuaProcedencia(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida F2 Passes", "555-0102")
	atendenteAntiga := seedPessoaComRoles(t, client, "Ana Antiga Passes", atendenteRoles())

	// Os DOIS agendamentos nascem ANTES da mesclagem — CreateAgendamento
	// REJEITA (400) um voluntário efetivo já tombstoned na criação (assimetria
	// deliberada com a edição, que RESOLVE — comentário em service.go
	// ~L870); o ponto testado aqui é a edição/leitura pós-mesclagem, não a
	// criação.
	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteAntiga)
	ag2 := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteAntiga)

	// Ana é absorvida numa mesclagem — o campo persistido (ActualVolunteerPessoaID)
	// continua apontando para o registro morto até a cura ou o re-apontamento
	// da mesclagem alcançarem este documento.
	canonicaID := seedPessoaComRoles(t, client, "Ana Canonica Passes", atendenteRoles())
	tombstonearAtendimento(t, client, atendenteAntiga, canonicaID)

	// A MESMA pessoa, resolvida ao id canônico.
	donaCanonica := pessoas.Principal{UID: "uid-ana-canonica-passes", PessoaID: canonicaID, Nome: "Ana Canonica Passes", Roles: atendenteRoles()}

	// ContextoParaPrescrever também canonicaliza — PodePrescrever deve vir
	// true para a dona canônica.
	ctxResp, err := svc.ContextoParaPrescrever(ctx, donaCanonica, ag.ID)
	if err != nil {
		t.Fatalf("ContextoParaPrescrever: %v", err)
	}
	if !ctxResp.PodePrescrever {
		t.Errorf("PodePrescrever = false para a atendente mesclada, esperava true (motivo: %q)", ctxResp.Motivo)
	}

	presc, err := svc.CriarPrescricao(ctx, donaCanonica, atendimento.CreatePrescricaoPayload{AppointmentID: ag.ID, TotalPrescrito: 2})
	if err != nil {
		t.Fatalf("atendente mesclada deveria continuar podendo prescrever (200, não 403): %v", err)
	}
	if presc.PessoaID != atendida {
		t.Errorf("PessoaID = %q, esperava %q", presc.PessoaID, atendida)
	}

	// Um terceiro qualquer ainda leva 403 — a canonicalização não afrouxou a
	// procedência para todo mundo (ag2, seedado ANTES da mesclagem acima).
	terceiroID := seedPessoaComRoles(t, client, "Terceiro Passes", atendenteRoles())
	terceiro := pessoas.Principal{UID: "uid-terceiro-passes", PessoaID: terceiroID, Nome: "Terceiro Passes", Roles: atendenteRoles()}
	_, err = svc.CriarPrescricao(ctx, terceiro, atendimento.CreatePrescricaoPayload{AppointmentID: ag2.ID, TotalPrescrito: 1})
	expectHTTPError(t, err, 403)
}

// --- RegistrarPasse: PSS-008/009/012 ---

func TestIntegration_RegistrarPasse_IncrementaEAtualizaUltimoPasseEm(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Progresso", "555-0102")
	atendenteID := seedPessoaComRoles(t, client, "Atendente Progresso", atendenteRoles())
	atendente := pessoas.Principal{UID: "uid-at", PessoaID: atendenteID, Nome: "Atendente Progresso", Roles: atendenteRoles()}

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	presc, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{AppointmentID: ag.ID, TotalPrescrito: 3})
	if err != nil {
		t.Fatalf("CriarPrescricao: %v", err)
	}

	hoje := todayTorontoDate(t)
	voluntariaPorta := pessoas.Principal{UID: "uid-porta", PessoaID: "porta-1", Nome: "Porta", Roles: atendimentoRoles()}
	passe, err := svc.RegistrarPasse(ctx, voluntariaPorta, atendimento.CreatePassePayload{PrescricaoID: presc.ID, SessionDate: hoje})
	if err != nil {
		t.Fatalf("RegistrarPasse: %v", err)
	}
	if passe.PrescricaoID != presc.ID {
		t.Errorf("passe.PrescricaoID = %q, esperava %q", passe.PrescricaoID, presc.ID)
	}

	doc := readPrescricaoDoc(t, client, presc.ID)
	if doc["passesRecebidos"] != int64(1) {
		t.Errorf("passesRecebidos = %v, esperava 1", doc["passesRecebidos"])
	}
	if doc["ultimoPasseEm"] != hoje {
		t.Errorf("ultimoPasseEm = %v, esperava %q", doc["ultimoPasseEm"], hoje)
	}
	if doc["status"] != atendimento.PrescricaoStatusAtivo {
		t.Errorf("status = %v, esperava ativo (1 de 3)", doc["status"])
	}
	if countAuditEntries(t, client, "passe", passe.ID) != 1 {
		t.Error("esperava 1 entrada de audit para o passe")
	}
}

func TestIntegration_RegistrarPasse_ConcluiAoAtingirTotal(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Conclusao", "555-0103")
	atendenteID := seedPessoaComRoles(t, client, "Atendente Conclusao", atendenteRoles())
	atendente := pessoas.Principal{UID: "uid-at", PessoaID: atendenteID, Nome: "Atendente Conclusao", Roles: atendenteRoles()}

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	presc, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{AppointmentID: ag.ID, TotalPrescrito: 2})
	if err != nil {
		t.Fatalf("CriarPrescricao: %v", err)
	}

	hoje := todayTorontoDate(t)
	voluntariaPorta := pessoas.Principal{UID: "uid-porta", PessoaID: "porta-1", Nome: "Porta", Roles: atendimentoRoles()}
	if _, err := svc.RegistrarPasse(ctx, voluntariaPorta, atendimento.CreatePassePayload{PrescricaoID: presc.ID, SessionDate: hoje}); err != nil {
		t.Fatalf("RegistrarPasse #1: %v", err)
	}
	doc := readPrescricaoDoc(t, client, presc.ID)
	if doc["status"] != atendimento.PrescricaoStatusAtivo {
		t.Fatalf("após 1 de 2, status = %v, esperava ativo", doc["status"])
	}

	if _, err := svc.RegistrarPasse(ctx, voluntariaPorta, atendimento.CreatePassePayload{PrescricaoID: presc.ID, SessionDate: hoje}); err != nil {
		t.Fatalf("RegistrarPasse #2: %v", err)
	}
	doc = readPrescricaoDoc(t, client, presc.ID)
	if doc["status"] != atendimento.PrescricaoStatusConcluida {
		t.Errorf("após 2 de 2, status = %v, esperava concluida (PSS-009)", doc["status"])
	}
}

// Vinculação uniforme por pessoa (R1-B5): via pessoaId, sem nomear série,
// vincula à ativa existente em vez de nascer avulso.
func TestIntegration_RegistrarPasse_ViaPessoaId_VinculaSerieAtivaAutomaticamente(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Vinculacao Auto", "555-0104")
	atendenteID := seedPessoaComRoles(t, client, "Atendente Vinculacao", atendenteRoles())
	atendente := pessoas.Principal{UID: "uid-at", PessoaID: atendenteID, Nome: "Atendente Vinculacao", Roles: atendenteRoles()}

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	presc, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{AppointmentID: ag.ID, TotalPrescrito: 2})
	if err != nil {
		t.Fatalf("CriarPrescricao: %v", err)
	}

	hoje := todayTorontoDate(t)
	voluntariaPorta := pessoas.Principal{UID: "uid-porta", PessoaID: "porta-1", Nome: "Porta", Roles: atendimentoRoles()}
	passe, err := svc.RegistrarPasse(ctx, voluntariaPorta, atendimento.CreatePassePayload{PessoaID: atendida, SessionDate: hoje})
	if err != nil {
		t.Fatalf("RegistrarPasse via pessoaId: %v", err)
	}
	if passe.PrescricaoID != presc.ID {
		t.Errorf("esperava vinculação automática à série ativa (%q), veio PrescricaoID=%q", presc.ID, passe.PrescricaoID)
	}
}

// --- ExcluirPasse: PSS-013/014, A8 ---

func TestIntegration_ExcluirPasse_ReverteConcluidaParaAtiva(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Reversao", "555-0105")
	atendenteID := seedPessoaComRoles(t, client, "Atendente Reversao", atendenteRoles())
	atendente := pessoas.Principal{UID: "uid-at", PessoaID: atendenteID, Nome: "Atendente Reversao", Roles: atendenteRoles()}

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	presc, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{AppointmentID: ag.ID, TotalPrescrito: 1})
	if err != nil {
		t.Fatalf("CriarPrescricao: %v", err)
	}

	hoje := todayTorontoDate(t)
	voluntariaPorta := pessoas.Principal{UID: "uid-porta", PessoaID: "porta-1", Nome: "Porta", Roles: atendimentoRoles()}
	passe, err := svc.RegistrarPasse(ctx, voluntariaPorta, atendimento.CreatePassePayload{PrescricaoID: presc.ID, SessionDate: hoje})
	if err != nil {
		t.Fatalf("RegistrarPasse: %v", err)
	}
	doc := readPrescricaoDoc(t, client, presc.ID)
	if doc["status"] != atendimento.PrescricaoStatusConcluida {
		t.Fatalf("pré-condição: esperava concluida após o único passe, veio %v", doc["status"])
	}

	resultado, err := svc.ExcluirPasse(ctx, voluntariaPorta, passe.ID)
	if err != nil {
		t.Fatalf("ExcluirPasse: %v", err)
	}
	if !resultado.RevertidaParaAtiva {
		t.Error("esperava RevertidaParaAtiva == true (sem outra série ativa)")
	}
	if resultado.Motivo != "" {
		t.Errorf("esperava Motivo vazio, veio %q", resultado.Motivo)
	}
	if resultado.PrescricaoID != presc.ID {
		t.Errorf("resultado.PrescricaoID = %q, esperava %q", resultado.PrescricaoID, presc.ID)
	}

	doc = readPrescricaoDoc(t, client, presc.ID)
	if doc["status"] != atendimento.PrescricaoStatusAtivo {
		t.Errorf("status pós-exclusão = %v, esperava ativo (revertida)", doc["status"])
	}
	if doc["passesRecebidos"] != int64(0) {
		t.Errorf("passesRecebidos pós-exclusão = %v, esperava 0", doc["passesRecebidos"])
	}
	if doc["ultimoPasseEm"] != "" {
		t.Errorf("ultimoPasseEm pós-exclusão = %v, esperava \"\"", doc["ultimoPasseEm"])
	}
}

// A8: PSS-007 vence a reversão literal de PSS-014 — com outra série ativa
// para a mesma pessoa, a reversão é SUPRIMIDA e o motivo explica por quê.
func TestIntegration_ExcluirPasse_ReversaoSuprimidaComOutraSerieAtiva(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida A8", "555-0106")
	atendenteID := seedPessoaComRoles(t, client, "Atendente A8", atendenteRoles())
	atendente := pessoas.Principal{UID: "uid-at", PessoaID: atendenteID, Nome: "Atendente A8", Roles: atendenteRoles()}

	// Série A: total 1, conclui sozinha com o único passe.
	agA := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	prescA, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{AppointmentID: agA.ID, TotalPrescrito: 1})
	if err != nil {
		t.Fatalf("CriarPrescricao A: %v", err)
	}
	hoje := todayTorontoDate(t)
	voluntariaPorta := pessoas.Principal{UID: "uid-porta", PessoaID: "porta-1", Nome: "Porta", Roles: atendimentoRoles()}
	passeA, err := svc.RegistrarPasse(ctx, voluntariaPorta, atendimento.CreatePassePayload{PrescricaoID: prescA.ID, SessionDate: hoje})
	if err != nil {
		t.Fatalf("RegistrarPasse A: %v", err)
	}
	doc := readPrescricaoDoc(t, client, prescA.ID)
	if doc["status"] != atendimento.PrescricaoStatusConcluida {
		t.Fatalf("pré-condição: A deveria estar concluida, veio %v", doc["status"])
	}

	// Série B: nova prescrição para a MESMA pessoa. A já não é ativo (é
	// concluida), então PSS-007 não a toca — B nasce ativa livremente.
	agB := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	prescB, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{AppointmentID: agB.ID, TotalPrescrito: 5})
	if err != nil {
		t.Fatalf("CriarPrescricao B: %v", err)
	}
	if prescB.Status != atendimento.PrescricaoStatusAtivo {
		t.Fatalf("prescB.Status = %q, esperava ativo", prescB.Status)
	}

	// Excluir o passe que concluiu A: a leitura literal de PSS-014 reverteria
	// A → ativo, mas B já é ativa para a mesma pessoa — A8 suprime.
	resultado, err := svc.ExcluirPasse(ctx, voluntariaPorta, passeA.ID)
	if err != nil {
		t.Fatalf("ExcluirPasse: %v", err)
	}
	if resultado.RevertidaParaAtiva {
		t.Error("esperava RevertidaParaAtiva == false (suprimida pela A8)")
	}
	if !strings.Contains(resultado.Motivo, "outra série ativa") {
		t.Errorf("esperava Motivo explicando a supressão, veio %q", resultado.Motivo)
	}

	docA := readPrescricaoDoc(t, client, prescA.ID)
	if docA["status"] != atendimento.PrescricaoStatusConcluida {
		t.Errorf("A pós-exclusão = %v, esperava permanecer concluida (A8)", docA["status"])
	}
	if docA["passesRecebidos"] != int64(0) {
		t.Errorf("A.passesRecebidos pós-exclusão = %v, esperava 0 (o passe realmente sumiu)", docA["passesRecebidos"])
	}

	docB := readPrescricaoDoc(t, client, prescB.ID)
	if docB["status"] != atendimento.PrescricaoStatusAtivo {
		t.Errorf("B não deveria ser afetada, veio %v", docB["status"])
	}
}

// F2 (Fase 5, achado residual, BR-AF-PSS-014): A8 (acima) só cobre o caso em
// que a série sucessora AINDA está ativa. Aqui a sucessora (B) é CANCELADA
// antes da exclusão — outraAtiva sozinho não pega mais nada, mas A nunca
// deixa de ter sido SOBREPOSTA por B (criada depois): A não foi concluida
// porque bateu o total, foi encerrada só porque B nasceu (PSS-007). A
// reversão tem de continuar suprimida mesmo com B já cancelada, porque A não
// é mais a prescrição vigente da pessoa — reabri-la reviveria uma série que
// a pessoa já deixou para trás.
//
// Sequência dos 4 passos da dona: A forçada a concluida por B via PSS-007
// (B nasce enquanto A ainda está ativa, sem ter batido o total) → B
// cancelada → exclui um passe antigo de A → A permanece concluida.
func TestIntegration_ExcluirPasse_ReversaoSuprimidaQuandoSobrepostaPorSerieCancelada(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida F2", "555-0108")
	atendenteID := seedPessoaComRoles(t, client, "Atendente F2", atendenteRoles())
	atendente := pessoas.Principal{UID: "uid-at", PessoaID: atendenteID, Nome: "Atendente F2", Roles: atendenteRoles()}
	voluntariaPorta := pessoas.Principal{UID: "uid-porta", PessoaID: "porta-1", Nome: "Porta", Roles: atendimentoRoles()}
	hoje := todayTorontoDate(t)

	// Passo 1: série A, total 3 — um único passe deixa A EM 1 de 3, ainda
	// ativa (não concluída pelo próprio total).
	agA := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	prescA, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{AppointmentID: agA.ID, TotalPrescrito: 3})
	if err != nil {
		t.Fatalf("CriarPrescricao A: %v", err)
	}
	passeA, err := svc.RegistrarPasse(ctx, voluntariaPorta, atendimento.CreatePassePayload{PrescricaoID: prescA.ID, SessionDate: hoje})
	if err != nil {
		t.Fatalf("RegistrarPasse A: %v", err)
	}
	doc := readPrescricaoDoc(t, client, prescA.ID)
	if doc["status"] != atendimento.PrescricaoStatusAtivo {
		t.Fatalf("pré-condição: A deveria seguir ativa (1 de 3), veio %v", doc["status"])
	}

	// Passo 2: série B para a MESMA pessoa — PSS-007 força A → concluida,
	// mesmo com A só em 1 de 3 (não foi o total que a fechou).
	agB := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	prescB, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{AppointmentID: agB.ID, TotalPrescrito: 5})
	if err != nil {
		t.Fatalf("CriarPrescricao B: %v", err)
	}
	doc = readPrescricaoDoc(t, client, prescA.ID)
	if doc["status"] != atendimento.PrescricaoStatusConcluida {
		t.Fatalf("pré-condição: A deveria ter sido encerrada por PSS-007 ao B nascer, veio %v", doc["status"])
	}

	// Passo 3: B é cancelada.
	cancelStatus := atendimento.PrescricaoStatusCancelado
	if _, err := svc.CancelarPrescricao(ctx, atendente, prescB.ID, atendimento.PatchPrescricaoPayload{Status: &cancelStatus}); err != nil {
		t.Fatalf("CancelarPrescricao B: %v", err)
	}
	doc = readPrescricaoDoc(t, client, prescB.ID)
	if doc["status"] != atendimento.PrescricaoStatusCancelado {
		t.Fatalf("pré-condição: B deveria estar cancelada, veio %v", doc["status"])
	}

	// Passo 4: exclui o passe antigo de A. outraAtiva == false (B está
	// cancelada, não ativa) — sem o check de F2 isto reabriria A
	// indevidamente. Com o check, A permanece concluida.
	resultado, err := svc.ExcluirPasse(ctx, voluntariaPorta, passeA.ID)
	if err != nil {
		t.Fatalf("ExcluirPasse: %v", err)
	}
	if resultado.RevertidaParaAtiva {
		t.Error("esperava RevertidaParaAtiva == false (A foi sobreposta por B, mesmo cancelada)")
	}
	if !strings.Contains(resultado.Motivo, "prescrição mais recente") {
		t.Errorf("esperava Motivo explicando a supressão por sobreposição, veio %q", resultado.Motivo)
	}

	docA := readPrescricaoDoc(t, client, prescA.ID)
	if docA["status"] != atendimento.PrescricaoStatusConcluida {
		t.Errorf("A pós-exclusão = %v, esperava permanecer concluida (F2)", docA["status"])
	}
}

// --- PSS-015/016/017: conversão do passe avulso do dia ---

func TestIntegration_CriarPrescricao_VinculaPasseAvulsoDoDia(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida PSS017", "555-0107")
	atendenteID := seedPessoaComRoles(t, client, "Atendente PSS017", atendenteRoles())
	atendente := pessoas.Principal{UID: "uid-at", PessoaID: atendenteID, Nome: "Atendente PSS017", Roles: atendenteRoles()}

	hoje := todayTorontoDate(t)
	voluntariaPorta := pessoas.Principal{UID: "uid-porta", PessoaID: "porta-1", Nome: "Porta", Roles: atendimentoRoles()}
	avulso, err := svc.RegistrarPasse(ctx, voluntariaPorta, atendimento.CreatePassePayload{PessoaID: atendida, SessionDate: hoje})
	if err != nil {
		t.Fatalf("RegistrarPasse avulso: %v", err)
	}
	if avulso.PrescricaoID != "" {
		t.Fatalf("pré-condição: passe deveria nascer avulso, veio PrescricaoID=%q", avulso.PrescricaoID)
	}

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	presc, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{
		AppointmentID: ag.ID, TotalPrescrito: 2, VincularPasseID: avulso.ID,
	})
	if err != nil {
		t.Fatalf("CriarPrescricao com vinculação: %v", err)
	}
	if presc.PassesRecebidos != 1 {
		t.Errorf("PassesRecebidos = %d, esperava 1 (PSS-017)", presc.PassesRecebidos)
	}
	if presc.UltimoPasseEm != hoje {
		t.Errorf("UltimoPasseEm = %q, esperava %q", presc.UltimoPasseEm, hoje)
	}

	passeDoc := readPasseDoc(t, client, avulso.ID)
	if passeDoc["prescricaoId"] != presc.ID {
		t.Errorf("passe.prescricaoId pós-vinculação = %v, esperava %q", passeDoc["prescricaoId"], presc.ID)
	}
}

// Vinculação que já completa a série (total == 1) conclui na mesma transação
// que a criou (PSS-009 sem exceção para esta porta de entrada).
func TestIntegration_CriarPrescricao_VinculacaoCompletaSerieConcluiNaCriacao(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida PSS017 Total1", "555-0108")
	atendenteID := seedPessoaComRoles(t, client, "Atendente PSS017 Total1", atendenteRoles())
	atendente := pessoas.Principal{UID: "uid-at", PessoaID: atendenteID, Nome: "Atendente PSS017 Total1", Roles: atendenteRoles()}

	hoje := todayTorontoDate(t)
	voluntariaPorta := pessoas.Principal{UID: "uid-porta", PessoaID: "porta-1", Nome: "Porta", Roles: atendimentoRoles()}
	avulso, err := svc.RegistrarPasse(ctx, voluntariaPorta, atendimento.CreatePassePayload{PessoaID: atendida, SessionDate: hoje})
	if err != nil {
		t.Fatalf("RegistrarPasse avulso: %v", err)
	}

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	presc, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{
		AppointmentID: ag.ID, TotalPrescrito: 1, VincularPasseID: avulso.ID,
	})
	if err != nil {
		t.Fatalf("CriarPrescricao: %v", err)
	}
	if presc.Status != atendimento.PrescricaoStatusConcluida {
		t.Errorf("Status = %q, esperava concluida (1 de 1 já na criação)", presc.Status)
	}
}

// --- R5: duas transações concorrentes para a mesma pessoa — PSS-007 nunca
// quebra, mesmo sob corrida (o cliente Go do Firestore serializa via retry
// otimista quando os read-sets colidem). ---

func TestIntegration_CriarPrescricao_ConcorrenciaNuncaProduzDuasAtivas(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Concorrencia", "555-0109")
	atendenteID := seedPessoaComRoles(t, client, "Atendente Concorrencia", atendenteRoles())
	atendente := pessoas.Principal{UID: "uid-at", PessoaID: atendenteID, Nome: "Atendente Concorrencia", Roles: atendenteRoles()}

	ag1 := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	ag2 := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{AppointmentID: ag1.ID, TotalPrescrito: 4})
		errs[0] = err
	}()
	go func() {
		defer wg.Done()
		_, err := svc.CriarPrescricao(ctx, atendente, atendimento.CreatePrescricaoPayload{AppointmentID: ag2.ID, TotalPrescrito: 6})
		errs[1] = err
	}()
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("CriarPrescricao concorrente #%d: %v", i, err)
		}
	}

	snaps, err := client.Collection(atendimento.CollectionPrescricoes).
		Where("pessoaId", "==", atendida).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("query pós-concorrência: %v", err)
	}
	if len(snaps) != 2 {
		t.Fatalf("esperava 2 prescrições (uma por agendamento), veio %d", len(snaps))
	}
	ativas := 0
	for _, snap := range snaps {
		if snap.Data()["status"] == atendimento.PrescricaoStatusAtivo {
			ativas++
		}
	}
	if ativas != 1 {
		t.Errorf("esperava EXATAMENTE 1 série ativa após a corrida (PSS-007), veio %d", ativas)
	}
}

// TestIntegration_RegistrarPasse_BRAFPSS011_GuardaSuspensa_ContaLinhasQueTeriaRecusado
// é o teste do Passo 12 (Architect.md §D4): com BR-AF-PSS-011 suspensa, um
// sessionDate de MAIS de 15 dias no passado (condição verdadeira) passa a ser
// aceito e conta 1; um sessionDate de ontem (condição falsa — dentro da
// janela) segue sendo aceito sem incrementar o contador; sessionDate
// malformado e sessionDate futuro continuam SEMPRE recusados mesmo com a
// guarda suspensa (formato e limite futuro nunca são suspensíveis — R2-F1/R2-F6).
func TestIntegration_RegistrarPasse_BRAFPSS011_GuardaSuspensa_ContaLinhasQueTeriaRecusado(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesCollections(t, client)

	obs := &observadorFakeAtendimento{}
	pol, err := carga.ConstruirPolitica(carga.Aplicar, map[string]carga.Regra{"BR-AF-PSS-011": carga.Suspender}, obs)
	if err != nil {
		t.Fatalf("carga.ConstruirPolitica: %v", err)
	}
	_, auth, err := carga.Abrir(context.Background(), carga.Opcoes{})
	if err != nil {
		t.Fatalf("carga.Abrir: %v", err)
	}

	svc := atendimento.NewService(client)
	svc.DefinirPoliticaDeData(auth, pol)
	ctx := context.Background()
	voluntariaPorta := pessoas.Principal{UID: "uid-porta-susp", PessoaID: "porta-susp", Nome: "Porta", Roles: atendimentoRoles()}

	// condição verdadeira (mais de 15 dias no passado) + suspensa → passa, conta 1.
	muitoNoPassado := torontoNow(t).AddDate(0, 0, -100).Format("2006-01-02")
	atendida1 := seedPessoa(t, client, "Passe Muito Passado", "555-0201")
	if _, err := svc.RegistrarPasse(ctx, voluntariaPorta, atendimento.CreatePassePayload{PessoaID: atendida1, SessionDate: muitoNoPassado}); err != nil {
		t.Fatalf("RegistrarPasse com guarda suspensa deveria passar: %v", err)
	}
	if len(obs.avisos) != 1 || obs.avisos[0] != "BR-AF-PSS-011" {
		t.Fatalf("esperava exatamente 1 aviso de BR-AF-PSS-011, obteve: %v", obs.avisos)
	}

	// condição falsa (ontem, dentro da janela) + suspensa → contador NÃO incrementa.
	ontem := torontoNow(t).AddDate(0, 0, -1).Format("2006-01-02")
	atendida2 := seedPessoa(t, client, "Passe Ontem Susp", "555-0202")
	if _, err := svc.RegistrarPasse(ctx, voluntariaPorta, atendimento.CreatePassePayload{PessoaID: atendida2, SessionDate: ontem}); err != nil {
		t.Fatalf("RegistrarPasse de ontem deveria passar: %v", err)
	}
	if len(obs.avisos) != 1 {
		t.Fatalf("condição falsa (dentro da janela) não deveria incrementar o contador, obteve: %v", obs.avisos)
	}

	// formato malformado continua recusado mesmo com a guarda suspensa.
	atendida3 := seedPessoa(t, client, "Passe Formato Invalido", "555-0203")
	_, err = svc.RegistrarPasse(ctx, voluntariaPorta, atendimento.CreatePassePayload{PessoaID: atendida3, SessionDate: "not-a-date"})
	expectHTTPError(t, err, 400)

	// data futura continua recusada mesmo com a guarda suspensa.
	amanha := torontoNow(t).AddDate(0, 0, 1).Format("2006-01-02")
	atendida4 := seedPessoa(t, client, "Passe Futuro Susp", "555-0204")
	_, err = svc.RegistrarPasse(ctx, voluntariaPorta, atendimento.CreatePassePayload{PessoaID: atendida4, SessionDate: amanha})
	expectHTTPError(t, err, 400)

	if len(obs.avisos) != 1 {
		t.Fatalf("recusas de formato/futuro não deveriam mexer no contador, obteve: %v", obs.avisos)
	}
}
