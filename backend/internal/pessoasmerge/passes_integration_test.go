package pessoasmerge

// Integration tests de af-passes-prescricoes (Passo 20) — `passes` como
// entrada uniforme (classesUniformes) e o ramo de CONSOLIDAÇÃO de
// `prescricoes` (Passo 18b/A9). Mesmo padrão white-box de
// voluntarios_integration_test.go: package pessoasmerge (não
// pessoasmerge_test), porque o caso de retardatário exige svc.reconcileSweep
// direto — não exportado. Helpers reusados do mesmo pacote: newTestClient,
// clearCollection, gestaoRoles (service_test.go/reconcile_integration_test.go).
//
// prescricoes/passes são plantados DIRETO no Firestore (bypass do
// atendimento.Service — CriarPrescricao/RegistrarPasse exigem um agendamento
// realizado de verdade; o que este arquivo exercita é a tabela/ramo da
// mesclagem, não as regras de negócio de PSS-004/PSS-011).

import (
	"context"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

func clearPassesMergeCollections(t *testing.T, client *firestore.Client) {
	t.Helper()
	clearCollection(t, client, atendimento.CollectionPrescricoes)
	clearCollection(t, client, atendimento.CollectionPasses)
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
}

// seedPrescricaoMerge planta uma prescricoes/{autoId} direto no Firestore.
func seedPrescricaoMerge(t *testing.T, client *firestore.Client, pessoaID, status string, total, recebidos int, ultimoPasseEm string, createdAt time.Time) string {
	t.Helper()
	ctx := context.Background()
	ref := client.Collection(atendimento.CollectionPrescricoes).NewDoc()
	if _, err := ref.Create(ctx, map[string]interface{}{
		"appointmentId":   "ag-seed",
		"pessoaId":        pessoaID,
		"totalPrescrito":  total,
		"passesRecebidos": recebidos,
		"ultimoPasseEm":   ultimoPasseEm,
		"status":          status,
		"mergedInto":      "",
		"mergedAt":        nil,
		"createdAt":       createdAt,
		"createdBy":       "seed",
		"updatedAt":       createdAt,
	}); err != nil {
		t.Fatalf("seedPrescricaoMerge: %v", err)
	}
	return ref.ID
}

// seedPasseMerge planta um passes/{autoId} direto no Firestore.
func seedPasseMerge(t *testing.T, client *firestore.Client, pessoaID, prescricaoID, sessionDate string, createdAt time.Time) string {
	t.Helper()
	ctx := context.Background()
	ref := client.Collection(atendimento.CollectionPasses).NewDoc()
	if _, err := ref.Create(ctx, map[string]interface{}{
		"pessoaId":      pessoaID,
		"sessionDate":   sessionDate,
		"prescricaoId":  prescricaoID,
		"appointmentId": "",
		"createdAt":     createdAt,
		"createdBy":     "seed",
		"updatedAt":     createdAt,
	}); err != nil {
		t.Fatalf("seedPasseMerge: %v", err)
	}
	return ref.ID
}

func seedPessoaMerge(t *testing.T, client *firestore.Client, name string) string {
	t.Helper()
	psvc := pessoas.NewService(client)
	p, err := psvc.CreatePessoa(context.Background(),
		pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: name})
	if err != nil {
		t.Fatalf("seedPessoaMerge(%s): %v", name, err)
	}
	return p.ID
}

// (1) prescrições concluida/cancelado e passes avulsos re-apontam SEMPRE, na
// transação principal — sem colisão de ativas (só a duplicata tem alguma
// coisa), sem ramo de consolidação disparado.
func TestIntegration_Merge_PrescricoesEPassesReapontadosNaTransacaoPrincipal(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesMergeCollections(t, client)
	ctx := context.Background()
	now := time.Now().UTC()

	targetID := seedPessoaMerge(t, client, "Merge Passes Target")
	duplicateID := seedPessoaMerge(t, client, "Merge Passes Duplicate")

	prescConcluida := seedPrescricaoMerge(t, client, duplicateID, "concluida", 2, 2, "2026-08-01", now.Add(-48*time.Hour))
	prescCancelada := seedPrescricaoMerge(t, client, duplicateID, "cancelado", 3, 0, "", now.Add(-72*time.Hour))
	passeAvulso := seedPasseMerge(t, client, duplicateID, "", "2026-08-01", now.Add(-24*time.Hour))

	svc := NewService(client)
	result, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID, Name: OrigemTarget, Contact: OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if result.Reapontadas.Prescricoes != 2 {
		t.Errorf("Reapontadas.Prescricoes = %d, esperava 2 (concluida + cancelado)", result.Reapontadas.Prescricoes)
	}
	if result.Reapontadas.Passes != 1 {
		t.Errorf("Reapontadas.Passes = %d, esperava 1 (avulso)", result.Reapontadas.Passes)
	}
	if result.Residuo != (Referencias{}) {
		t.Errorf("Residuo = %+v, esperava zero-value (tudo convergiu na transação principal)", result.Residuo)
	}

	for _, id := range []string{prescConcluida, prescCancelada} {
		snap, err := client.Collection(atendimento.CollectionPrescricoes).Doc(id).Get(ctx)
		if err != nil {
			t.Fatalf("get %s: %v", id, err)
		}
		if snap.Data()["pessoaId"] != targetID {
			t.Errorf("prescricao %s pessoaId = %v, esperava %s", id, snap.Data()["pessoaId"], targetID)
		}
	}
	passeSnap, err := client.Collection(atendimento.CollectionPasses).Doc(passeAvulso).Get(ctx)
	if err != nil {
		t.Fatalf("get passe: %v", err)
	}
	if passeSnap.Data()["pessoaId"] != targetID {
		t.Errorf("passe.pessoaId = %v, esperava %s", passeSnap.Data()["pessoaId"], targetID)
	}
}

// (2) Preview conta prescrições/passes da duplicata ANTES de mesclar.
func TestIntegration_Preview_ContaPrescricoesEPasses(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesMergeCollections(t, client)
	ctx := context.Background()
	now := time.Now().UTC()

	targetID := seedPessoaMerge(t, client, "Preview Passes Target")
	duplicateID := seedPessoaMerge(t, client, "Preview Passes Duplicate")
	seedPrescricaoMerge(t, client, duplicateID, "concluida", 1, 1, "2026-08-01", now)
	seedPasseMerge(t, client, duplicateID, "", "2026-08-01", now)
	seedPasseMerge(t, client, duplicateID, "", "2026-08-02", now)

	svc := NewService(client)
	preview, err := svc.Preview(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, targetID, duplicateID)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if preview.Referencias.Prescricoes != 1 {
		t.Errorf("Preview.Referencias.Prescricoes = %d, esperava 1", preview.Referencias.Prescricoes)
	}
	if preview.Referencias.Passes != 2 {
		t.Errorf("Preview.Referencias.Passes = %d, esperava 2", preview.Referencias.Passes)
	}
}

// (3) CONSOLIDAÇÃO — duas séries ativas colidem: sobrevive a mais recente,
// total/recebidos somam, ultimoPasseEm é o maior, os passes das duas
// apontam para a sobrevivente (PSS-008), a absorvida ganha mergedInto/mergedAt.
// Este teste também é a prova de que passeAntigo (que precisa de pessoaId E
// prescricaoId no MESMO tx.Update — Passo 18c) foi deduplicado corretamente:
// se mesclarPlano tivesse um bug e produzisse DOIS tx.Update para o mesmo
// documento na mesma transação, o cliente Go do Firestore rejeitaria a
// transação inteira (não permite duas escritas no mesmo doc na mesma tx) —
// o teste falharia com erro, não com dado errado.
func TestIntegration_Merge_ConsolidacaoDuasSeriesAtivas(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesMergeCollections(t, client)
	ctx := context.Background()

	targetID := seedPessoaMerge(t, client, "Consolidacao Target")
	duplicateID := seedPessoaMerge(t, client, "Consolidacao Duplicate")

	// Série do TARGET: criada ANTES (mais antiga) — vira a ABSORVIDA.
	antiga := time.Now().UTC().Add(-72 * time.Hour)
	prescTarget := seedPrescricaoMerge(t, client, targetID, atendimento.PrescricaoStatusAtivo, 3, 1, "2026-08-01", antiga)
	passeTarget := seedPasseMerge(t, client, targetID, prescTarget, "2026-08-01", antiga)

	// Série da DUPLICATE: criada DEPOIS (mais recente) — vira a SOBREVIVENTE.
	recente := time.Now().UTC().Add(-1 * time.Hour)
	prescDuplicate := seedPrescricaoMerge(t, client, duplicateID, atendimento.PrescricaoStatusAtivo, 2, 1, "2026-08-10", recente)
	passeDuplicate := seedPasseMerge(t, client, duplicateID, prescDuplicate, "2026-08-10", recente)

	svc := NewService(client)
	result, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID, Name: OrigemTarget, Contact: OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if result.Reapontadas.Prescricoes != 1 {
		t.Errorf("Reapontadas.Prescricoes = %d, esperava 1 (a duplicata só tinha uma)", result.Reapontadas.Prescricoes)
	}

	// prescDuplicate é a sobrevivente (mais recente).
	sobreviventeSnap, err := client.Collection(atendimento.CollectionPrescricoes).Doc(prescDuplicate).Get(ctx)
	if err != nil {
		t.Fatalf("get sobrevivente: %v", err)
	}
	sd := sobreviventeSnap.Data()
	if sd["pessoaId"] != targetID {
		t.Errorf("sobrevivente.pessoaId = %v, esperava %s (re-apontada)", sd["pessoaId"], targetID)
	}
	if sd["totalPrescrito"] != int64(5) {
		t.Errorf("sobrevivente.totalPrescrito = %v, esperava 5 (3+2)", sd["totalPrescrito"])
	}
	if sd["passesRecebidos"] != int64(2) {
		t.Errorf("sobrevivente.passesRecebidos = %v, esperava 2 (1+1)", sd["passesRecebidos"])
	}
	if sd["ultimoPasseEm"] != "2026-08-10" {
		t.Errorf("sobrevivente.ultimoPasseEm = %v, esperava 2026-08-10 (a maior)", sd["ultimoPasseEm"])
	}
	if sd["status"] != atendimento.PrescricaoStatusAtivo {
		t.Errorf("sobrevivente.status = %v, esperava ativo (2 de 5)", sd["status"])
	}
	if sd["mergedInto"] != "" {
		t.Errorf("sobrevivente.mergedInto = %v, esperava vazia (é a viva)", sd["mergedInto"])
	}

	// prescTarget é a absorvida.
	absorvidaSnap, err := client.Collection(atendimento.CollectionPrescricoes).Doc(prescTarget).Get(ctx)
	if err != nil {
		t.Fatalf("get absorvida: %v", err)
	}
	ad := absorvidaSnap.Data()
	if ad["mergedInto"] != prescDuplicate {
		t.Errorf("absorvida.mergedInto = %v, esperava %s (id da sobrevivente)", ad["mergedInto"], prescDuplicate)
	}
	if ad["mergedAt"] == nil {
		t.Error("absorvida.mergedAt não deveria ser nil")
	}

	// Os DOIS passes apontam para a sobrevivente (PSS-008).
	passeTargetSnap, err := client.Collection(atendimento.CollectionPasses).Doc(passeTarget).Get(ctx)
	if err != nil {
		t.Fatalf("get passeTarget: %v", err)
	}
	if passeTargetSnap.Data()["prescricaoId"] != prescDuplicate {
		t.Errorf("passeTarget.prescricaoId = %v, esperava %s (re-apontado para a sobrevivente)", passeTargetSnap.Data()["prescricaoId"], prescDuplicate)
	}
	if passeTargetSnap.Data()["pessoaId"] != targetID {
		t.Errorf("passeTarget.pessoaId = %v, esperava %s (já era o do target)", passeTargetSnap.Data()["pessoaId"], targetID)
	}
	passeDuplicateSnap, err := client.Collection(atendimento.CollectionPasses).Doc(passeDuplicate).Get(ctx)
	if err != nil {
		t.Fatalf("get passeDuplicate: %v", err)
	}
	if passeDuplicateSnap.Data()["prescricaoId"] != prescDuplicate {
		t.Errorf("passeDuplicate.prescricaoId = %v, esperava %s (já apontava para a sobrevivente)", passeDuplicateSnap.Data()["prescricaoId"], prescDuplicate)
	}
	if passeDuplicateSnap.Data()["pessoaId"] != targetID {
		t.Errorf("passeDuplicate.pessoaId = %v, esperava %s (re-apontado pela entrada uniforme `passes`)", passeDuplicateSnap.Data()["pessoaId"], targetID)
	}

	// PSS-008: passesRecebidos é EXCLUSIVAMENTE a contagem dos passes
	// vinculados — asserção que fecha o invariante.
	todosPasses, err := client.Collection(atendimento.CollectionPasses).
		Where("prescricaoId", "==", prescDuplicate).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("query passes da sobrevivente: %v", err)
	}
	if len(todosPasses) != 2 {
		t.Fatalf("esperava 2 passes vinculados à sobrevivente, veio %d", len(todosPasses))
	}
	if sd["passesRecebidos"] != int64(len(todosPasses)) {
		t.Errorf("passesRecebidos (%v) != count(passes vinculados) (%d) — PSS-008 quebrado", sd["passesRecebidos"], len(todosPasses))
	}
}

// (4) A soma completando o total conclui a série na MESMA transação (PSS-009,
// sem exceção para esta porta de entrada).
func TestIntegration_Merge_ConsolidacaoQueCompletaSerieConclui(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesMergeCollections(t, client)
	ctx := context.Background()

	targetID := seedPessoaMerge(t, client, "Consolidacao Conclui Target")
	duplicateID := seedPessoaMerge(t, client, "Consolidacao Conclui Duplicate")

	antiga := time.Now().UTC().Add(-48 * time.Hour)
	recente := time.Now().UTC().Add(-1 * time.Hour)
	prescTarget := seedPrescricaoMerge(t, client, targetID, atendimento.PrescricaoStatusAtivo, 1, 1, "2026-08-01", antiga)
	prescDuplicate := seedPrescricaoMerge(t, client, duplicateID, atendimento.PrescricaoStatusAtivo, 1, 1, "2026-08-10", recente)

	svc := NewService(client)
	if _, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID, Name: OrigemTarget, Contact: OrigemTarget,
	}); err != nil {
		t.Fatalf("Merge: %v", err)
	}

	sobreviventeSnap, err := client.Collection(atendimento.CollectionPrescricoes).Doc(prescDuplicate).Get(ctx)
	if err != nil {
		t.Fatalf("get sobrevivente: %v", err)
	}
	if sobreviventeSnap.Data()["status"] != atendimento.PrescricaoStatusConcluida {
		t.Errorf("status = %v, esperava concluida (1+1 recebidos == 1+1 total)", sobreviventeSnap.Data()["status"])
	}
	_ = prescTarget
}

// (5) Só um lado tem série ativa: re-aponta SEM consolidar — a série da
// duplicata vira, sozinha, a série ativa da canônica.
func TestIntegration_Merge_SoUmLadoTemSerieAtiva_ReapontaSemConsolidar(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesMergeCollections(t, client)
	ctx := context.Background()
	now := time.Now().UTC()

	targetID := seedPessoaMerge(t, client, "SoUmLado Target")
	duplicateID := seedPessoaMerge(t, client, "SoUmLado Duplicate")
	prescDuplicate := seedPrescricaoMerge(t, client, duplicateID, atendimento.PrescricaoStatusAtivo, 3, 1, "2026-08-01", now)

	svc := NewService(client)
	result, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID, Name: OrigemTarget, Contact: OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if result.Reapontadas.Prescricoes != 1 {
		t.Errorf("Reapontadas.Prescricoes = %d, esperava 1", result.Reapontadas.Prescricoes)
	}

	snap, err := client.Collection(atendimento.CollectionPrescricoes).Doc(prescDuplicate).Get(ctx)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	d := snap.Data()
	if d["pessoaId"] != targetID {
		t.Errorf("pessoaId = %v, esperava %s", d["pessoaId"], targetID)
	}
	if d["status"] != atendimento.PrescricaoStatusAtivo {
		t.Errorf("status = %v, esperava ativo (sem colisão, nada a consolidar)", d["status"])
	}
	if d["mergedInto"] != "" {
		t.Errorf("mergedInto = %v, esperava vazia (reapontamento simples, não consolidação)", d["mergedInto"])
	}
	if d["totalPrescrito"] != int64(3) || d["passesRecebidos"] != int64(1) {
		t.Errorf("total/recebidos = %v/%v, esperava 3/1 (sem soma — nada do outro lado)", d["totalPrescrito"], d["passesRecebidos"])
	}
}

// (6) Retardatária (D13, phantom read): uma prescrição ativa criada para a
// duplicata DEPOIS do commit da transação principal — a sweep (reconcileRound
// via reconcileSweep) precisa pegá-la e re-apontar/consolidar, do jeito que
// login/membro/voluntário já são cobertos em reconcile_integration_test.go /
// voluntarios_integration_test.go.
func TestIntegration_ReconcileSweep_PrescricaoRetardataria_ConvergeEReaponta(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearPassesMergeCollections(t, client)
	ctx := context.Background()
	now := time.Now().UTC()

	targetID := seedPessoaMerge(t, client, "Retardataria Target")
	duplicateID := seedPessoaMerge(t, client, "Retardataria Duplicate")

	svc := NewService(client)
	// Merge SEM nenhuma prescrição em nenhum dos lados — converge limpo.
	if _, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID, Name: OrigemTarget, Contact: OrigemTarget,
	}); err != nil {
		t.Fatalf("Merge: %v", err)
	}

	// Retardatária: plantada DEPOIS do commit, simulando o doc que existia na
	// janela entre a leitura e o commit da transação principal (D13).
	prescRetardataria := seedPrescricaoMerge(t, client, duplicateID, atendimento.PrescricaoStatusAtivo, 2, 0, "", now)
	passeRetardatario := seedPasseMerge(t, client, duplicateID, prescRetardataria, "2026-08-15", now)
	clearCollection(t, client, "audit") // isola: só interessa o audit da sweep

	reapontadas, residuo := svc.reconcileSweep(ctx, pessoas.Principal{PessoaID: "uid-gestao"}, targetID, duplicateID)
	if reapontadas.Prescricoes != 1 {
		t.Errorf("reapontadas.Prescricoes = %d, esperava 1 (retardatária pega pela varredura)", reapontadas.Prescricoes)
	}
	if residuo != (Referencias{}) {
		t.Errorf("residuo = %+v, esperava zero-value (convergiu na primeira rodada)", residuo)
	}

	prescSnap, err := client.Collection(atendimento.CollectionPrescricoes).Doc(prescRetardataria).Get(ctx)
	if err != nil {
		t.Fatalf("get prescricao: %v", err)
	}
	if prescSnap.Data()["pessoaId"] != targetID {
		t.Errorf("prescricao.pessoaId = %v, esperava %s (re-apontada pela sweep)", prescSnap.Data()["pessoaId"], targetID)
	}
	// Nenhuma outra ativa do lado do target — só reaponta, não consolida.
	if prescSnap.Data()["status"] != atendimento.PrescricaoStatusAtivo {
		t.Errorf("status = %v, esperava ativo (target não tinha série própria)", prescSnap.Data()["status"])
	}

	passeSnap, err := client.Collection(atendimento.CollectionPasses).Doc(passeRetardatario).Get(ctx)
	if err != nil {
		t.Fatalf("get passe: %v", err)
	}
	if passeSnap.Data()["pessoaId"] != targetID {
		t.Errorf("passe.pessoaId = %v, esperava %s", passeSnap.Data()["pessoaId"], targetID)
	}

	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	achouPrescricaoAudit := false
	for _, a := range audits {
		if a.Data()["entityType"] == "prescricao" {
			achouPrescricaoAudit = true
		}
	}
	if !achouPrescricaoAudit {
		t.Error("esperava um audit entityType=prescricao da rodada de reconciliação")
	}
}
