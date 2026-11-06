package pessoasmerge

// Integration tests da extensão F2 da mesclagem (catalogo-pessoas-consistencia
// — P12, Passo 20): os dois campos de voluntário (plannedVolunteerPessoaId,
// actualVolunteerPessoaId) entram na tabela classesUniformes (A5) ao lado de
// reservas/agendamentos. Cobertura: re-apontamento na transação principal;
// contagem nas três exibições (Preview.Referencias, MergeResult.Reapontadas,
// MergeResult.Residuo); R4 — um documento em duas classes conta 1 em CADA
// classe de Referencias mas consome 1 ÚNICA escrita (prova diferencial contra
// o teto de operações, não inspeção de estado interno); e R2-W1 — a varredura
// (reconcileSweep/reconcileRound) soma as classes novas em vez de reportar a
// menos, o defeito que "Merge/reconcileSweep compilam mudos com campo novo"
// produziria em silêncio.
//
// Arquivo próprio de package pessoasmerge (white-box, não pessoasmerge_test):
// o caso de retardatário exige chamar svc.reconcileSweep diretamente — não
// exportado, e não reproduzível de fora via a API pública (mesma razão
// documentada no cabeçalho de reconcile_integration_test.go, mesmo padrão
// reusado aqui). Helpers reusados do mesmo pacote: newTestClient,
// clearCollection, gestaoRoles (service_test.go).
//
// Tombstone é simulado com Update direto em pessoas/{id}.mergedInto quando o
// teste precisa do estado PÓS-commit (retardatário) — nunca via Merge de
// verdade duas vezes: a segunda chamada contra o mesmo duplicate já
// tombstoned seria rejeitada antes de qualquer leitura (D11).

import (
	"context"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// seedAgendamentoVoluntarios planta um agendamento DIRETO no Firestore (bypass
// do service de atendimento — as validações de negócio (proximidade, slot)
// são irrelevantes aqui, o que este arquivo exercita é a tabela de classes da
// mesclagem, não o CreateAgendamento). pessoaId/planned/actual vazios não
// casam com nenhuma consulta — só os campos que o chamador passa != "" caem
// numa classe.
func seedAgendamentoVoluntarios(t *testing.T, client *firestore.Client, pessoaID, plannedID, actualID string) string {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	ref := client.Collection(atendimento.Collection).NewDoc()
	if _, err := ref.Create(ctx, map[string]interface{}{
		"name": "Voluntarios Teste", "date": now.Format("2006-01-02"), "slot": "",
		"status": "agendado", "pessoaId": pessoaID, "createdAt": now, "createdBy": "seed",
		"updatedAt": now, "isEmergency": false,
		"plannedVolunteerPessoaId": plannedID,
		"actualVolunteerPessoaId":  actualID,
	}); err != nil {
		t.Fatalf("seedAgendamentoVoluntarios: %v", err)
	}
	return ref.ID
}

// seedPessoaVoluntarios cria uma Pessoa via pessoas.Service — nunca por REST
// cru, precisa da canonização de nameFold que o service já faz por conta
// própria mesmo sem telefone.
func seedPessoaVoluntarios(t *testing.T, client *firestore.Client, name string) string {
	t.Helper()
	psvc := pessoas.NewService(client)
	p, err := psvc.CreatePessoa(context.Background(),
		pessoas.Principal{PessoaID: "uid-catalogo", Roles: map[string]string{"almoco": "voluntario"}},
		pessoas.CreatePessoaPayload{Name: name})
	if err != nil {
		t.Fatalf("seedPessoaVoluntarios(%s): %v", name, err)
	}
	return p.ID
}

// (1) Os dois campos de voluntário — plantados em documentos SEPARADOS — são
// re-apontados pela transação principal do Merge, cada um na sua própria
// classe.
func TestIntegration_Merge_VoluntariosReapontadosNaTransacaoPrincipal(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, atendimento.Collection)
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	targetID := seedPessoaVoluntarios(t, client, "Voluntarios Alvo")
	duplicateID := seedPessoaVoluntarios(t, client, "Voluntarios Duplicada")

	agPlanned := seedAgendamentoVoluntarios(t, client, "", duplicateID, "")
	agActual := seedAgendamentoVoluntarios(t, client, "", "", duplicateID)

	svc := NewService(client)
	result, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID, Name: OrigemTarget, Contact: OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if result.Reapontadas.VoluntariosPrevistos != 1 {
		t.Errorf("Reapontadas.VoluntariosPrevistos = %d, esperava 1", result.Reapontadas.VoluntariosPrevistos)
	}
	if result.Reapontadas.VoluntariosEfetivos != 1 {
		t.Errorf("Reapontadas.VoluntariosEfetivos = %d, esperava 1", result.Reapontadas.VoluntariosEfetivos)
	}

	plannedSnap, err := client.Collection(atendimento.Collection).Doc(agPlanned).Get(ctx)
	if err != nil {
		t.Fatalf("get ag planned: %v", err)
	}
	if plannedSnap.Data()["plannedVolunteerPessoaId"] != targetID {
		t.Errorf("plannedVolunteerPessoaId = %v, esperava %q", plannedSnap.Data()["plannedVolunteerPessoaId"], targetID)
	}

	actualSnap, err := client.Collection(atendimento.Collection).Doc(agActual).Get(ctx)
	if err != nil {
		t.Fatalf("get ag actual: %v", err)
	}
	if actualSnap.Data()["actualVolunteerPessoaId"] != targetID {
		t.Errorf("actualVolunteerPessoaId = %v, esperava %q", actualSnap.Data()["actualVolunteerPessoaId"], targetID)
	}
}

// (2) Contagem nas três exibições — MergePreview.Referencias (antes de
// escrever), MergeResult.Reapontadas (efetivamente movido) e
// MergeResult.Residuo (o que sobrou, zero aqui porque tudo convergiu na
// própria transação principal). O mesmo documento cai nas DUAS classes de
// voluntário (planejado E efetivo) — R4: conta 1 em CADA classe de
// Referencias, mas é o MESMO tx.Update multi-campo (verificado relendo os
// dois campos do mesmo documento).
func TestIntegration_Merge_VoluntariosContagemNasTresExibicoes(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, atendimento.Collection)
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	targetID := seedPessoaVoluntarios(t, client, "Exibicoes Alvo")
	duplicateID := seedPessoaVoluntarios(t, client, "Exibicoes Duplicada")
	agID := seedAgendamentoVoluntarios(t, client, "", duplicateID, duplicateID)

	svc := NewService(client)
	preview, err := svc.Preview(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, targetID, duplicateID)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if preview.Referencias.VoluntariosPrevistos != 1 || preview.Referencias.VoluntariosEfetivos != 1 {
		t.Errorf("Preview.Referencias = %+v, esperava VoluntariosPrevistos=1 VoluntariosEfetivos=1", preview.Referencias)
	}

	result, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID, Name: OrigemTarget, Contact: OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if result.Reapontadas.VoluntariosPrevistos != 1 || result.Reapontadas.VoluntariosEfetivos != 1 {
		t.Errorf("Reapontadas = %+v, esperava VoluntariosPrevistos=1 VoluntariosEfetivos=1", result.Reapontadas)
	}
	// Passo 19 (auditoria af-passes-prescricoes, 2026-08-20): cenário só
	// semeia agendamento/voluntários — Prescricoes/Passes ficam genuinamente
	// 0, comparação de 9 campos continua correta.
	if result.Residuo != (Referencias{}) {
		t.Errorf("Residuo = %+v, esperava zero-value (convergiu na transação principal)", result.Residuo)
	}

	agSnap, err := client.Collection(atendimento.Collection).Doc(agID).Get(ctx)
	if err != nil {
		t.Fatalf("get agendamento: %v", err)
	}
	if agSnap.Data()["plannedVolunteerPessoaId"] != targetID {
		t.Errorf("plannedVolunteerPessoaId = %v, esperava %q", agSnap.Data()["plannedVolunteerPessoaId"], targetID)
	}
	if agSnap.Data()["actualVolunteerPessoaId"] != targetID {
		t.Errorf("actualVolunteerPessoaId = %v, esperava %q", agSnap.Data()["actualVolunteerPessoaId"], targetID)
	}
}

// (3) R4, prova DIFERENCIAL contra o teto de operações — não inspeção de
// estado interno (planejarReapontamento é não-exportado e opera sobre
// *firestore.DocumentSnapshot reais, difícil de simular fora de um teste de
// integração). 260 agendamentos, CADA UM caindo nas classes "agendamento(s)"
// (pessoaId==duplicate) E "voluntário(s) planejado(s)"
// (plannedVolunteerPessoaId==duplicate) simultaneamente:
//   - DEDUPLICADO por documento (correto): 2 (pessoas) + 260 (docs distintos)
//   - 1 (audit) = 263 operações — bem abaixo do teto de 500 → Merge sucede.
//   - SEM dedup (bug): 2 + 520 (260 × 2 classes) + 1 = 523 — ACIMA do teto →
//     Merge devolveria 409.
//
// O teste passa exigindo SUCESSO: se a dedup por referência de documento
// (planejarReapontamento) regredisse para contar por classe em vez de por
// documento, este teste ficaria vermelho com 409 em vez de verde — é a
// diferença observável que substitui a inspeção do plano interno.
func TestIntegration_Merge_DocumentoEmDuasClassesContaUmaEscritaNoTeto(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, atendimento.Collection)
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	targetID := seedPessoaVoluntarios(t, client, "Dedup Alvo")
	duplicateID := seedPessoaVoluntarios(t, client, "Dedup Duplicada")

	const n = 260
	batch := client.Batch()
	now := time.Now().UTC()
	for i := 0; i < n; i++ {
		ref := client.Collection(atendimento.Collection).NewDoc()
		batch.Create(ref, map[string]interface{}{
			"name": "Dedup Bulk", "date": now.Format("2006-01-02"), "slot": "",
			"status": "agendado", "pessoaId": duplicateID, "createdAt": now, "createdBy": "seed",
			"updatedAt": now, "isEmergency": false,
			"plannedVolunteerPessoaId": duplicateID,
			"actualVolunteerPessoaId":  "",
		})
	}
	if _, err := batch.Commit(ctx); err != nil {
		t.Fatalf("seed bulk: %v", err)
	}

	svc := NewService(client)
	result, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID, Name: OrigemTarget, Contact: OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge deveria suceder (dedup por documento mantém o total em 263, abaixo do teto de 500): %v", err)
	}
	if result.Reapontadas.Agendamentos != n {
		t.Errorf("Reapontadas.Agendamentos = %d, esperava %d", result.Reapontadas.Agendamentos, n)
	}
	if result.Reapontadas.VoluntariosPrevistos != n {
		t.Errorf("Reapontadas.VoluntariosPrevistos = %d, esperava %d", result.Reapontadas.VoluntariosPrevistos, n)
	}
}

// (4) R2-W1 — a varredura (reconcileSweep/reconcileRound) soma as classes
// NOVAS de F2, não só as quatro originais. `Referencias.somar` e
// `reconcileRound` são dirigidos pela mesma tabela (classesUniformes) desde o
// Passo 15/16 — mas essa é EXATAMENTE a costura que "Merge/reconcileSweep
// compilam mudos com campo novo" (R2-W1, Architect.md §A5) descreve: se
// `somar` não somasse VoluntariosEfetivos, este teste voltaria 0 em vez de 1,
// silenciosamente. O retardatário é plantado DEPOIS do tombstone manual —
// mesmo padrão de TestIntegration_ReconcileSweep_LoginRetardatario_ReapontaEUneUid
// (reconcile_integration_test.go), branco-caixa por chamar reconcileSweep
// direto (não reproduzível de fora via Merge, D13: a sweep roda síncrona
// dentro da própria chamada).
func TestIntegration_ReconcileSweep_VoluntarioRetardatario_SomaCorretamente(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, atendimento.Collection)
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	targetID := seedPessoaVoluntarios(t, client, "Sweep Voluntario Alvo")
	duplicateID := seedPessoaVoluntarios(t, client, "Sweep Voluntario Duplicada")

	now := time.Now().UTC()
	if _, err := client.Collection(pessoas.Collection).Doc(duplicateID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: targetID},
		{Path: "mergedAt", Value: now},
	}); err != nil {
		t.Fatalf("tombstoning duplicate: %v", err)
	}

	// Retardatário: plantado DEPOIS do tombstone, simulando o doc que existia
	// na janela entre a leitura e o commit da transação principal (D13) — só
	// o campo actualVolunteerPessoaId casa com a duplicata.
	agID := seedAgendamentoVoluntarios(t, client, "", "", duplicateID)
	clearCollection(t, client, "audit") // isola: só interessa o audit da sweep

	svc := NewService(client)
	reapontadas, residuo := svc.reconcileSweep(ctx, pessoas.Principal{PessoaID: "uid-gestao"}, targetID, duplicateID)

	if reapontadas.VoluntariosEfetivos != 1 {
		t.Errorf("reapontadas.VoluntariosEfetivos = %d, esperava 1 (a soma dirigida pela tabela não pode reportar a menos — R2-W1)", reapontadas.VoluntariosEfetivos)
	}
	// Passo 19 (auditoria af-passes-prescricoes, 2026-08-20): idem — nenhuma
	// prescrição/passe no cenário.
	if residuo != (Referencias{}) {
		t.Errorf("residuo = %+v, esperava zero-value (convergiu na primeira rodada)", residuo)
	}

	agSnap, err := client.Collection(atendimento.Collection).Doc(agID).Get(ctx)
	if err != nil {
		t.Fatalf("get agendamento: %v", err)
	}
	if agSnap.Data()["actualVolunteerPessoaId"] != targetID {
		t.Errorf("actualVolunteerPessoaId = %v, esperava %q (re-apontado pela varredura)", agSnap.Data()["actualVolunteerPessoaId"], targetID)
	}
}
