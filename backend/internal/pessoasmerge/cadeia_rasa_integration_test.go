package pessoasmerge

// Integration tests do F10 (catalogo-pessoas-consistencia — P12, Passo 20b,
// Architect.md §A5c): a mesclagem mantém a cadeia rasa re-apontando os
// tombstones de ENTRADA — a sétima classe de referência, `mergedInto` da
// coleção `pessoas`. Arquivo próprio (não dentro de voluntarios_integration_
// test.go): a classe é de outra coleção, e os cenários de semeadura são de
// mesclagem ENCADEADA — misturar as duas famílias num arquivo torna a falha
// mais difícil de ler (Architect.md §Arquivos a criar).
//
// package pessoasmerge (white-box, não pessoasmerge_test): o caso do
// retardatário isolado exige chamar svc.reconcileSweep diretamente — mesma
// razão de reconcile_integration_test.go e de voluntarios_integration_test.go
// (a sweep roda síncrona dentro da própria chamada pública a Merge, sem
// gancho de interrupção; plantar o retardatário DEPOIS do commit principal
// não é reproduzível de fora). Helpers reusados do MESMO pacote (arquivo
// irmão voluntarios_integration_test.go): seedPessoaVoluntarios. Helpers de
// reconcile_integration_test.go: newTestClient, clearCollection, ptrInt.
//
// 🔴 Todas as asserções de re-apontamento releem o campo `mergedInto` do
// documento — NUNCA chamam pessoas.ResolveChain. Deliberado (Architect.md
// Passo 20b): pela resolução, um bug no re-apontamento e um bug no
// resolvedor produziriam a mesma falha, e é o re-apontamento que este arquivo
// audita. Mantém a trilha D independente do Passo 1.

import (
	"context"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// (1) O caso central (A5c): A → B, depois B → C. A tombstone de entrada
// aponta pelo resultado da mesclagem SEGUINTE, não só a primeira. mergedAt de
// A é histórico da PRIMEIRA absorção — não muda na segunda; updatedAt muda,
// porque o documento foi de fato regravado (o campo do descritor uniforme
// inclui updatedAt, igual às outras classes).
//
// (R11, não-colisão) verificado PELO EFEITO, não por inspeção do plano
// interno: o merge B→C sucede sem erro (uma colisão real entre o tx.Set do
// duplicate=B e um tx.Update sobre o MESMO documento faria a transaction
// falhar ou produzir estado dependente de ordem — Architect.md §A5c) E os
// dois documentos saem com o shape correto — B como tombstone padrão
// (roles:{}, uids:[], mergedInto==C, mergedAt da SEGUNDA mesclagem) e C com
// os campos consolidados intactos (sem sinal de sobra de um update parcial).
func TestIntegration_Merge_TombstoneEncadeado_ReapontaAoAlvoFinalENaoColide(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	aID := seedPessoaVoluntarios(t, client, "Cadeia A")
	bID := seedPessoaVoluntarios(t, client, "Cadeia B")
	cID := seedPessoaVoluntarios(t, client, "Cadeia C")

	svc := NewService(client)
	pr := pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}

	// Mesclagem 1: A absorvida por B.
	if _, err := svc.Merge(ctx, pr, MergePessoasPayload{
		TargetID: bID, DuplicateID: aID, Name: OrigemTarget, Contact: OrigemTarget,
	}); err != nil {
		t.Fatalf("Merge A→B: %v", err)
	}

	aAposPrimeira, err := client.Collection(pessoas.Collection).Doc(aID).Get(ctx)
	if err != nil {
		t.Fatalf("get A pós-primeira mesclagem: %v", err)
	}
	if aAposPrimeira.Data()["mergedInto"] != bID {
		t.Fatalf("A.mergedInto pós-primeira = %v, esperava %q", aAposPrimeira.Data()["mergedInto"], bID)
	}
	mergedAtOriginal := aAposPrimeira.Data()["mergedAt"]
	updatedAtOriginal := aAposPrimeira.Data()["updatedAt"]

	// Mesclagem 2: B (que já absorveu A) é absorvida por C — A é o tombstone
	// de ENTRADA que o F10 precisa re-apontar de B para C.
	result, err := svc.Merge(ctx, pr, MergePessoasPayload{
		TargetID: cID, DuplicateID: bID, Name: OrigemTarget, Contact: OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge B→C: %v", err)
	}
	if result.Reapontadas.MesclagensAnteriores != 1 {
		t.Errorf("Reapontadas.MesclagensAnteriores = %d, esperava 1", result.Reapontadas.MesclagensAnteriores)
	}

	aAposSegunda, err := client.Collection(pessoas.Collection).Doc(aID).Get(ctx)
	if err != nil {
		t.Fatalf("get A pós-segunda mesclagem: %v", err)
	}
	if aAposSegunda.Data()["mergedInto"] != cID {
		t.Errorf("A.mergedInto pós-segunda = %v, esperava %q (re-apontado para o alvo final)", aAposSegunda.Data()["mergedInto"], cID)
	}
	if aAposSegunda.Data()["mergedAt"] != mergedAtOriginal {
		t.Errorf("A.mergedAt mudou (%v → %v) — deveria ser IMUTÁVEL (histórico da 1ª absorção, não da 2ª)", mergedAtOriginal, aAposSegunda.Data()["mergedAt"])
	}
	if aAposSegunda.Data()["updatedAt"] == updatedAtOriginal {
		t.Errorf("A.updatedAt não mudou — o documento foi regravado, updatedAt deveria refletir isso")
	}

	// R11 — efeito, não inspeção interna: B sai como tombstone padrão,
	// C preserva os campos consolidados. Se o tx.Update do F10 tivesse
	// colidido com o tx.Set de B ou C da mesma transação, ou o merge teria
	// falhado, ou um dos dois documentos sairia com campos parciais.
	bSnap, err := client.Collection(pessoas.Collection).Doc(bID).Get(ctx)
	if err != nil {
		t.Fatalf("get B pós-segunda mesclagem: %v", err)
	}
	if bSnap.Data()["mergedInto"] != cID {
		t.Errorf("B.mergedInto = %v, esperava %q", bSnap.Data()["mergedInto"], cID)
	}
	bRoles, _ := bSnap.Data()["roles"].(map[string]interface{})
	if len(bRoles) != 0 {
		t.Errorf("B (novo tombstone) deveria ter roles:{}, veio %v", bRoles)
	}
	bUIDs, _ := bSnap.Data()["uids"].([]interface{})
	if len(bUIDs) != 0 {
		t.Errorf("B (novo tombstone) deveria ter uids:[], veio %v", bUIDs)
	}
	if bSnap.Data()["mergedAt"] == nil {
		t.Errorf("B.mergedAt não deveria ser nil (é a absorção desta 2ª mesclagem)")
	}

	cSnap, err := client.Collection(pessoas.Collection).Doc(cID).Get(ctx)
	if err != nil {
		t.Fatalf("get C pós-segunda mesclagem: %v", err)
	}
	if cSnap.Data()["name"] != "Cadeia C" {
		t.Errorf("C.name = %v, esperava %q (Name: OrigemTarget preservado, sem sobra de update parcial)", cSnap.Data()["name"], "Cadeia C")
	}
	if cSnap.Data()["mergedInto"] != "" && cSnap.Data()["mergedInto"] != nil {
		t.Errorf("C (alvo final, vivo) não deveria ter mergedInto, veio %v", cSnap.Data()["mergedInto"])
	}
}

// (2) Fan-in > 1: A e D, ambas absorvidas por B (duas mesclagens
// independentes), depois B → C. As DUAS re-apontam, e mesclagensAnteriores
// conta 2 — não é uma classe "no máximo um documento", ao contrário de
// membro (D5).
func TestIntegration_Merge_TombstoneEncadeado_FanInMaiorQueUm(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	aID := seedPessoaVoluntarios(t, client, "FanIn A")
	dID := seedPessoaVoluntarios(t, client, "FanIn D")
	bID := seedPessoaVoluntarios(t, client, "FanIn B")
	cID := seedPessoaVoluntarios(t, client, "FanIn C")

	svc := NewService(client)
	pr := pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}

	if _, err := svc.Merge(ctx, pr, MergePessoasPayload{
		TargetID: bID, DuplicateID: aID, Name: OrigemTarget, Contact: OrigemTarget,
	}); err != nil {
		t.Fatalf("Merge A→B: %v", err)
	}
	if _, err := svc.Merge(ctx, pr, MergePessoasPayload{
		TargetID: bID, DuplicateID: dID, Name: OrigemTarget, Contact: OrigemTarget,
	}); err != nil {
		t.Fatalf("Merge D→B: %v", err)
	}

	result, err := svc.Merge(ctx, pr, MergePessoasPayload{
		TargetID: cID, DuplicateID: bID, Name: OrigemTarget, Contact: OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge B→C: %v", err)
	}
	if result.Reapontadas.MesclagensAnteriores != 2 {
		t.Errorf("Reapontadas.MesclagensAnteriores = %d, esperava 2 (fan-in de A e D)", result.Reapontadas.MesclagensAnteriores)
	}

	for _, id := range []string{aID, dID} {
		snap, err := client.Collection(pessoas.Collection).Doc(id).Get(ctx)
		if err != nil {
			t.Fatalf("get %s: %v", id, err)
		}
		if snap.Data()["mergedInto"] != cID {
			t.Errorf("%s.mergedInto = %v, esperava %q", id, snap.Data()["mergedInto"], cID)
		}
	}
}

// (3) Contagem nas três exibições: MergePreview.Referencias conta ANTES de
// escrever, MergeResult.Reapontadas depois, MergeResult.Residuo (zero — tudo
// convergiu na transação principal, sem retardatário).
func TestIntegration_Merge_TombstoneEncadeado_ContagemNasTresExibicoes(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	aID := seedPessoaVoluntarios(t, client, "Exibicoes Cadeia A")
	bID := seedPessoaVoluntarios(t, client, "Exibicoes Cadeia B")
	cID := seedPessoaVoluntarios(t, client, "Exibicoes Cadeia C")

	svc := NewService(client)
	pr := pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}

	if _, err := svc.Merge(ctx, pr, MergePessoasPayload{
		TargetID: bID, DuplicateID: aID, Name: OrigemTarget, Contact: OrigemTarget,
	}); err != nil {
		t.Fatalf("Merge A→B: %v", err)
	}

	preview, err := svc.Preview(ctx, pr, cID, bID)
	if err != nil {
		t.Fatalf("Preview B→C: %v", err)
	}
	if preview.Referencias.MesclagensAnteriores != 1 {
		t.Errorf("Preview.Referencias.MesclagensAnteriores = %d, esperava 1 (contado ANTES de escrever)", preview.Referencias.MesclagensAnteriores)
	}

	result, err := svc.Merge(ctx, pr, MergePessoasPayload{
		TargetID: cID, DuplicateID: bID, Name: OrigemTarget, Contact: OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge B→C: %v", err)
	}
	if result.Reapontadas.MesclagensAnteriores != 1 {
		t.Errorf("Reapontadas.MesclagensAnteriores = %d, esperava 1", result.Reapontadas.MesclagensAnteriores)
	}
	// Passo 19 (auditoria af-passes-prescricoes, 2026-08-20): cenário só
	// semeia a cadeia de mesclagem (F10) — Prescricoes/Passes ficam
	// genuinamente 0.
	if result.Residuo != (Referencias{}) {
		t.Errorf("Residuo = %+v, esperava zero-value (convergiu na transação principal, sem retardatário)", result.Residuo)
	}
}

// (4) O caso normal continua zero: mesclar duas Pessoas que NUNCA absorveram
// ninguém deixa MesclagensAnteriores == 0 nas três exibições — a classe do
// F10 não gera ruído no caso comum, e não consome escrita (documentosDistintos
// não cresce por causa dela).
func TestIntegration_Merge_SemMesclagensAnteriores_PermaneceZero(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	targetID := seedPessoaVoluntarios(t, client, "Zero Alvo")
	duplicateID := seedPessoaVoluntarios(t, client, "Zero Duplicada")

	svc := NewService(client)
	pr := pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}

	preview, err := svc.Preview(ctx, pr, targetID, duplicateID)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if preview.Referencias.MesclagensAnteriores != 0 {
		t.Errorf("Preview.Referencias.MesclagensAnteriores = %d, esperava 0", preview.Referencias.MesclagensAnteriores)
	}

	result, err := svc.Merge(ctx, pr, MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID, Name: OrigemTarget, Contact: OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if result.Reapontadas.MesclagensAnteriores != 0 {
		t.Errorf("Reapontadas.MesclagensAnteriores = %d, esperava 0", result.Reapontadas.MesclagensAnteriores)
	}
	if result.Residuo.MesclagensAnteriores != 0 {
		t.Errorf("Residuo.MesclagensAnteriores = %d, esperava 0", result.Residuo.MesclagensAnteriores)
	}
}

// (5) R3-B1 (lugar 7) — o sensor mais exigente do F10: um tombstone
// retardatário (mergedInto apontando para a duplicata, plantado DEPOIS do
// commit principal) tem de ser o ÚNICO retardatário desta rodada. A
// semeadura NÃO pode incluir NENHUMA reserva, agendamento ou login pendente:
// com qualquer um deles junto, o curto-circuito de reconcileRound (linha do
// guard) já seria acionado por OUTRA classe, o teste ficaria verde por
// acidente, e o blocker R3-B1 (guard não dirigido pela tabela) passaria
// despercebido. Isolar é o que faz este teste falhar pelo motivo certo se o
// guard voltar a enumerar reservaSnaps/agendamentoSnaps/userSnaps na mão em
// vez de percorrer porClasse.
func TestIntegration_ReconcileSweep_TombstoneRetardatarioIsolado_PegoPelaVarredura(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	targetID := seedPessoaVoluntarios(t, client, "Retardatario Alvo")
	duplicateID := seedPessoaVoluntarios(t, client, "Retardatario Duplicada")
	retardatarioID := seedPessoaVoluntarios(t, client, "Retardatario Tombstone")

	now := time.Now().UTC()
	// Simula o estado PÓS-commit da transação principal: duplicate já
	// tombstoned para target.
	if _, err := client.Collection(pessoas.Collection).Doc(duplicateID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: targetID},
		{Path: "mergedAt", Value: now},
	}); err != nil {
		t.Fatalf("tombstoning duplicate: %v", err)
	}
	// O retardatário: um tombstone que passou a apontar para a duplicata NA
	// JANELA entre a leitura e o commit do merge principal — simula uma
	// mesclagem concorrente (retardatario → duplicate) que a tx principal não
	// viu. NENHUMA outra classe (reserva/agendamento/login/membro) entra
	// nesta semeadura — isolamento deliberado (ver doc-comment acima).
	if _, err := client.Collection(pessoas.Collection).Doc(retardatarioID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: duplicateID},
		{Path: "mergedAt", Value: now},
	}); err != nil {
		t.Fatalf("plantar tombstone retardatário: %v", err)
	}
	clearCollection(t, client, "audit") // isola: só interessa o audit da sweep

	svc := NewService(client)
	reapontadas, residuo := svc.reconcileSweep(ctx, pessoas.Principal{PessoaID: "uid-gestao"}, targetID, duplicateID)

	if reapontadas.MesclagensAnteriores != 1 {
		t.Errorf("reapontadas.MesclagensAnteriores = %d, esperava 1 (retardatário pego pela varredura)", reapontadas.MesclagensAnteriores)
	}
	// Passo 19 (auditoria af-passes-prescricoes, 2026-08-20): o mesmo guard
	// (agora também com `prescTocadas == 0`, ver reconcileRound) continua
	// correto aqui — este cenário não semeia prescrição/passe nenhum, então
	// o retardatário que importa é só o de MesclagensAnteriores (F10).
	if residuo != (Referencias{}) {
		t.Errorf("residuo = %+v, esperava zero-value — se o guard não fosse tabela-dirigido, o retardatário isolado faria a rodada devolver Referencias{} → reconcileSweep leria como CONVERGÊNCIA e o tombstone viraria resíduo PERMANENTE", residuo)
	}

	retardatarioSnap, err := client.Collection(pessoas.Collection).Doc(retardatarioID).Get(ctx)
	if err != nil {
		t.Fatalf("get retardatário: %v", err)
	}
	if retardatarioSnap.Data()["mergedInto"] != targetID {
		t.Errorf("retardatário.mergedInto = %v, esperava %q (re-apontado pela varredura, não deixado em residuo)", retardatarioSnap.Data()["mergedInto"], targetID)
	}
}

// (6) R3-W3 — a consulta pode legitimamente devolver o id de ENTRADA que a
// operadora digitou: duplicateId=A onde A→B resolve para B (resolvedDuplicateID
// = B), e a consulta mergedInto==B devolve A — o próprio id digitado.
// Read-then-Update é legal (RunTransaction zera os writes bufferizados antes
// de cada retry); o que importa aqui é que A seja re-apontado corretamente
// para o alvo final e contado UMA vez, não duas, mesmo tendo sido lido duas
// vezes na mesma transação (uma por resolveTombstoneChain ao resolver a
// cadeia de entrada, outra pela consulta da classe F10).
func TestIntegration_Merge_IdDeEntradaDaOperadora_ResolvidoEContadoUmaVez(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
	ctx := context.Background()

	aID := seedPessoaVoluntarios(t, client, "Entrada A")
	bID := seedPessoaVoluntarios(t, client, "Entrada B")
	cID := seedPessoaVoluntarios(t, client, "Entrada C")

	// A já é tombstone de B ANTES desta mesclagem — não é o duplicate que a
	// operadora resolveu buscar (ela digitou A), mas resolveTombstoneChain
	// resolve A→B por baixo.
	now := time.Now().UTC()
	if _, err := client.Collection(pessoas.Collection).Doc(aID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: bID},
		{Path: "mergedAt", Value: now},
	}); err != nil {
		t.Fatalf("plantar A→B: %v", err)
	}

	svc := NewService(client)
	pr := pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}

	// A operadora digita duplicateId=A (não B) — o id de ENTRADA.
	result, err := svc.Merge(ctx, pr, MergePessoasPayload{
		TargetID: cID, DuplicateID: aID, Name: OrigemTarget, Contact: OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge com duplicateId de entrada (A, que resolve para B): %v", err)
	}
	if result.ResolvedDuplicateID != bID {
		t.Fatalf("ResolvedDuplicateID = %q, esperava %q (A resolve para B por baixo)", result.ResolvedDuplicateID, bID)
	}
	if result.Reapontadas.MesclagensAnteriores != 1 {
		t.Errorf("Reapontadas.MesclagensAnteriores = %d, esperava 1 (só A — o id de entrada — casa com mergedInto==B)", result.Reapontadas.MesclagensAnteriores)
	}

	aSnap, err := client.Collection(pessoas.Collection).Doc(aID).Get(ctx)
	if err != nil {
		t.Fatalf("get A: %v", err)
	}
	if aSnap.Data()["mergedInto"] != cID {
		t.Errorf("A.mergedInto = %v, esperava %q (re-apontado direto para o alvo final, não preso em B)", aSnap.Data()["mergedInto"], cID)
	}

	bSnap, err := client.Collection(pessoas.Collection).Doc(bID).Get(ctx)
	if err != nil {
		t.Fatalf("get B: %v", err)
	}
	if bSnap.Data()["mergedInto"] != cID {
		t.Errorf("B.mergedInto = %v, esperava %q (B era o duplicate resolvido, virou tombstone de C)", bSnap.Data()["mergedInto"], cID)
	}
}
