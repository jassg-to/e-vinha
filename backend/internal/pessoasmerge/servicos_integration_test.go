package pessoasmerge

// Integration tests de af-servicos-mensais (Passo 15): `inscrição(ões) em
// serviço mensal` como entrada UNIFORME nova de classesUniformes (A10).
// Mesmo padrão white-box de passes_integration_test.go/
// voluntarios_integration_test.go: package pessoasmerge (não
// pessoasmerge_test), porque o caso de retardatário exige svc.reconcileSweep
// direto — não exportado. Helpers reusados do mesmo pacote: newTestClient,
// clearCollection, gestaoRoles (reconcile_integration_test.go/
// service_test.go).
//
// Inscrições/meses são plantados DIRETO no Firestore (bypass do
// atendimento.Service — CriarInscricao exige um agendamento realizado de
// verdade); o que este arquivo exercita é a tabela/entrada da mesclagem,
// não as regras de negócio de SVC-005/009.

import (
	"context"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

func clearServicosMergeCollections(t *testing.T, client *firestore.Client) {
	t.Helper()
	clearCollection(t, client, atendimento.CollectionServicos)
	clearCollection(t, client, atendimento.CollectionInscricoes)
	clearCollection(t, client, pessoas.Collection)
	clearCollection(t, client, "audit")
}

// seedServicoMensalMerge planta um servicosMensais/{id} direto no Firestore,
// com id determinístico próprio — para os testes desta mordida, o conteúdo
// do mês importa (vagasRestantes NÃO deve mudar com a mesclagem), o id em
// si não precisa seguir o formato {tipo}_{periodo} real.
func seedServicoMensalMerge(t *testing.T, client *firestore.Client, id, tipo, periodo string, capacidade, vagasRestantes int) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	if _, err := client.Collection(atendimento.CollectionServicos).Doc(id).Create(ctx, map[string]interface{}{
		"tipo":                  tipo,
		"periodo":               periodo,
		"capacidade":            capacidade,
		"vagasRestantes":        vagasRestantes,
		"createdAt":             now,
		"updatedAt":             now,
		"createdBy":             "seed",
		"criadoAutomaticamente": false,
	}); err != nil {
		t.Fatalf("seedServicoMensalMerge(%s): %v", id, err)
	}
}

// seedInscricaoMerge planta uma inscricoesServicoMensal/{autoId} direto no
// Firestore.
func seedInscricaoMerge(t *testing.T, client *firestore.Client, pessoaID, servicoMensalID, tipo, periodo string, createdAt time.Time) string {
	t.Helper()
	ctx := context.Background()
	ref := client.Collection(atendimento.CollectionInscricoes).NewDoc()
	if _, err := ref.Create(ctx, map[string]interface{}{
		"servicoMensalId": servicoMensalID,
		"tipo":            tipo,
		"periodo":         periodo,
		"pessoaId":        pessoaID,
		"appointmentId":   "ag-seed",
		"createdAt":       createdAt,
		"createdBy":       "seed",
		"updatedAt":       createdAt,
	}); err != nil {
		t.Fatalf("seedInscricaoMerge: %v", err)
	}
	return ref.ID
}

// (1) Preview conta inscrições da duplicata ANTES de mesclar.
func TestIntegration_Preview_ContaInscricoesServicoMensal(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosMergeCollections(t, client)
	ctx := context.Background()
	now := time.Now().UTC()

	targetID := seedPessoaMerge(t, client, "Preview Servicos Target")
	duplicateID := seedPessoaMerge(t, client, "Preview Servicos Duplicate")

	seedServicoMensalMerge(t, client, "irradiacao_2099-01", atendimento.TipoIrradiacao, "2099-01", 3, 2)
	seedServicoMensalMerge(t, client, "aed_2099-01", atendimento.TipoAED, "2099-01", 2, 1)
	seedInscricaoMerge(t, client, duplicateID, "irradiacao_2099-01", atendimento.TipoIrradiacao, "2099-01", now)
	seedInscricaoMerge(t, client, duplicateID, "aed_2099-01", atendimento.TipoAED, "2099-01", now)

	svc := NewService(client)
	preview, err := svc.Preview(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, targetID, duplicateID)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if preview.Referencias.InscricoesServicoMensal != 2 {
		t.Errorf("Preview.Referencias.InscricoesServicoMensal = %d, esperava 2", preview.Referencias.InscricoesServicoMensal)
	}
}

// (2) Transação principal re-aponta pessoaId — e NENHUMA vaga é recalculada
// pela mesclagem (Analyst.md, edge case): re-apontar não muda quantas
// inscrições existem nem em que mês.
func TestIntegration_Merge_InscricoesReapontadasSemRecalcularVaga(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosMergeCollections(t, client)
	ctx := context.Background()
	now := time.Now().UTC()

	targetID := seedPessoaMerge(t, client, "Merge Servicos Target")
	duplicateID := seedPessoaMerge(t, client, "Merge Servicos Duplicate")

	// Mês com 3 de capacidade e 2 já ocupadas (a do target e a da duplicate).
	seedServicoMensalMerge(t, client, "irradiacao_2099-02", atendimento.TipoIrradiacao, "2099-02", 3, 1)
	inscTarget := seedInscricaoMerge(t, client, targetID, "irradiacao_2099-02", atendimento.TipoIrradiacao, "2099-02", now)
	inscDuplicate := seedInscricaoMerge(t, client, duplicateID, "irradiacao_2099-02", atendimento.TipoIrradiacao, "2099-02", now)

	svc := NewService(client)
	result, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID, Name: OrigemTarget, Contact: OrigemTarget,
	})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if result.Reapontadas.InscricoesServicoMensal != 1 {
		t.Errorf("Reapontadas.InscricoesServicoMensal = %d, esperava 1 (só a da duplicata)", result.Reapontadas.InscricoesServicoMensal)
	}

	// A inscrição do target não muda (já era dela).
	targetSnap, err := client.Collection(atendimento.CollectionInscricoes).Doc(inscTarget).Get(ctx)
	if err != nil {
		t.Fatalf("get inscTarget: %v", err)
	}
	if targetSnap.Data()["pessoaId"] != targetID {
		t.Errorf("inscTarget.pessoaId = %v, esperava %s (inalterada)", targetSnap.Data()["pessoaId"], targetID)
	}

	// A inscrição da duplicata é re-apontada para o target.
	duplicateSnap, err := client.Collection(atendimento.CollectionInscricoes).Doc(inscDuplicate).Get(ctx)
	if err != nil {
		t.Fatalf("get inscDuplicate: %v", err)
	}
	if duplicateSnap.Data()["pessoaId"] != targetID {
		t.Errorf("inscDuplicate.pessoaId = %v, esperava %s (re-apontada)", duplicateSnap.Data()["pessoaId"], targetID)
	}
	if duplicateSnap.Data()["updatedAt"] == nil {
		t.Error("inscDuplicate.updatedAt deveria ter sido carimbado pela mesclagem")
	}

	// A mesma pessoa canônica agora tem DUAS inscrições no MESMO mês
	// (edge case do Analyst: "as duas inscrições sobrevivem, re-apontadas" —
	// Q6 governa a criação, não a mesclagem) — e a vaga NÃO é recalculada.
	mesSnap, err := client.Collection(atendimento.CollectionServicos).Doc("irradiacao_2099-02").Get(ctx)
	if err != nil {
		t.Fatalf("get mês: %v", err)
	}
	if vagas, _ := mesSnap.Data()["vagasRestantes"].(int64); vagas != 1 {
		t.Errorf("vagasRestantes = %d, esperava 1 (INALTERADO pela mesclagem)", vagas)
	}
}

// (3) Retardatária (D13, phantom read): uma inscrição criada para a
// duplicata DEPOIS do commit da transação principal — a sweep
// (reconcileSweep) precisa pegá-la e re-apontar, do jeito que
// login/membro/voluntário/passe já são cobertos nos arquivos irmãos.
func TestIntegration_ReconcileSweep_InscricaoRetardataria_Reaponta(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosMergeCollections(t, client)
	ctx := context.Background()
	now := time.Now().UTC()

	targetID := seedPessoaMerge(t, client, "Retardataria Servicos Target")
	duplicateID := seedPessoaMerge(t, client, "Retardataria Servicos Duplicate")

	svc := NewService(client)
	// Merge SEM nenhuma inscrição em nenhum dos lados — converge limpo.
	if _, err := svc.Merge(ctx, pessoas.Principal{PessoaID: "uid-gestao", Roles: gestaoRoles()}, MergePessoasPayload{
		TargetID: targetID, DuplicateID: duplicateID, Name: OrigemTarget, Contact: OrigemTarget,
	}); err != nil {
		t.Fatalf("Merge: %v", err)
	}

	seedServicoMensalMerge(t, client, "aed_2099-03", atendimento.TipoAED, "2099-03", 2, 1)
	inscRetardataria := seedInscricaoMerge(t, client, duplicateID, "aed_2099-03", atendimento.TipoAED, "2099-03", now)
	clearCollection(t, client, "audit") // isola: só interessa o audit da sweep

	reapontadas, residuo := svc.reconcileSweep(ctx, pessoas.Principal{PessoaID: "uid-gestao"}, targetID, duplicateID)
	if reapontadas.InscricoesServicoMensal != 1 {
		t.Errorf("reapontadas.InscricoesServicoMensal = %d, esperava 1 (retardatária pega pela varredura)", reapontadas.InscricoesServicoMensal)
	}
	if residuo != (Referencias{}) {
		t.Errorf("residuo = %+v, esperava zero-value (convergiu na primeira rodada)", residuo)
	}

	snap, err := client.Collection(atendimento.CollectionInscricoes).Doc(inscRetardataria).Get(ctx)
	if err != nil {
		t.Fatalf("get inscrição: %v", err)
	}
	if snap.Data()["pessoaId"] != targetID {
		t.Errorf("inscrição.pessoaId = %v, esperava %s (re-apontada pela sweep)", snap.Data()["pessoaId"], targetID)
	}

	mesSnap, err := client.Collection(atendimento.CollectionServicos).Doc("aed_2099-03").Get(ctx)
	if err != nil {
		t.Fatalf("get mês: %v", err)
	}
	if vagas, _ := mesSnap.Data()["vagasRestantes"].(int64); vagas != 1 {
		t.Errorf("vagasRestantes = %d, esperava 1 (INALTERADO pela sweep)", vagas)
	}

	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	achouEntrada := false
	for _, a := range audits {
		if a.Data()["entityType"] == "pessoa" {
			achouEntrada = true
		}
	}
	if !achouEntrada {
		t.Error("esperava ao menos um audit da rodada de reconciliação")
	}
}
