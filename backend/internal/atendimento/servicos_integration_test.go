package atendimento_test

import (
	"context"
	"sync"
	"testing"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Integration tests das transações de af-servicos-mensais (Passo 10) — exigem
// o emulador Firestore (mesmo idioma de passes_integration_test.go:
// newTestClient/clearCollection/seedPessoa/seedPessoaComRoles/atendenteRoles/
// atendimentoRoles/seedAgendamentoRealizado/countAuditEntries já existem no
// pacote).

func clearServicosCollections(t *testing.T, client *firestore.Client) {
	t.Helper()
	clearCollection(t, client, atendimento.CollectionServicos)
	clearCollection(t, client, atendimento.CollectionInscricoes)
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
}

func readServicoDoc(t *testing.T, client *firestore.Client, id string) map[string]interface{} {
	t.Helper()
	snap, err := client.Collection(atendimento.CollectionServicos).Doc(id).Get(context.Background())
	if err != nil {
		t.Fatalf("readServicoDoc(%s): %v", id, err)
	}
	return snap.Data()
}

func countInscricoesDoServico(t *testing.T, client *firestore.Client, servicoMensalID string) int {
	t.Helper()
	snaps, err := client.Collection(atendimento.CollectionInscricoes).
		Where("servicoMensalId", "==", servicoMensalID).Documents(context.Background()).GetAll()
	if err != nil {
		t.Fatalf("countInscricoesDoServico(%s): %v", servicoMensalID, err)
	}
	return len(snaps)
}

func atendentePrincipal(id, nome string) pessoas.Principal {
	return pessoas.Principal{UID: "uid-" + id, PessoaID: id, Nome: nome, Roles: atendenteRoles()}
}

// --- CriarInscricao: auto-criação do mês (SVC-005), na MESMA transação ---

func TestIntegration_CriarInscricao_AutoCriaMesNaMesmaTransacao(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Auto Cria", "555-0200")
	atendenteID := seedPessoaComRoles(t, client, "Atendente Servicos", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Servicos")

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)

	view, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-01",
	})
	if err != nil {
		t.Fatalf("CriarInscricao: %v", err)
	}
	if view.PessoaID != atendida {
		t.Errorf("PessoaID = %q, esperava %q", view.PessoaID, atendida)
	}
	if view.AppointmentID != ag.ID {
		t.Errorf("AppointmentID = %q, esperava %q", view.AppointmentID, ag.ID)
	}

	servicoID := atendimento.DocIDServico(atendimento.TipoIrradiacao, "2099-01")
	doc := readServicoDoc(t, client, servicoID)
	if doc["criadoAutomaticamente"] != true {
		t.Error("mês deveria ter nascido com criadoAutomaticamente=true")
	}
	if cap, _ := doc["capacidade"].(int64); cap != 3 {
		t.Errorf("capacidade default de Irradiação = %d, esperava 3", cap)
	}
	if vagas, _ := doc["vagasRestantes"].(int64); vagas != 2 {
		t.Errorf("vagasRestantes = %d, esperava 2 (3 - 1 inscrição)", vagas)
	}

	if countAuditEntries(t, client, "inscricaoServicoMensal", view.ID) != 1 {
		t.Error("esperava 1 entrada de audit para a inscrição")
	}
}

// --- herança de capacidade (SVC-006, Q7: "mais recente" = maior período) ---

func TestIntegration_CriarInscricao_HerdaCapacidadeDoMesRealMaisRecente(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente Heranca", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Heranca")

	// Mês real de AED com período MAIOR que o que será auto-criado — Q7
	// exige herdar dele mesmo assim ("mais recente" é o de MAIOR período,
	// não o mais próximo cronologicamente).
	_, err := svc.CriarServicoMensal(ctx, atendente, atendimento.CreateServicoMensalPayload{
		Tipo: atendimento.TipoAED, Periodo: "2099-06", Capacidade: 9,
	})
	if err != nil {
		t.Fatalf("CriarServicoMensal (real, período maior): %v", err)
	}

	atendida := seedPessoa(t, client, "Atendida Heranca", "555-0201")
	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	view, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoAED, Periodo: "2099-02", // período MENOR
	})
	if err != nil {
		t.Fatalf("CriarInscricao: %v", err)
	}
	doc := readServicoDoc(t, client, view.ServicoMensalID)
	if cap, _ := doc["capacidade"].(int64); cap != 9 {
		t.Errorf("capacidade herdada = %d, esperava 9 (do mês real de MAIOR período)", cap)
	}
}

func TestIntegration_CriarInscricao_SemMesRealUsaCapacidadePadrao(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente Sem Heranca", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Sem Heranca")
	atendida := seedPessoa(t, client, "Atendida Sem Heranca", "555-0202")
	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)

	view, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoAED, Periodo: "2099-03",
	})
	if err != nil {
		t.Fatalf("CriarInscricao: %v", err)
	}
	doc := readServicoDoc(t, client, view.ServicoMensalID)
	if cap, _ := doc["capacidade"].(int64); cap != 2 {
		t.Errorf("capacidade default de AED = %d, esperava 2", cap)
	}
}

// --- hard cap do AED (SVC-003) ---

func TestIntegration_CriarInscricao_AEDLotado_Returns409(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente AED Lotado", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente AED Lotado")

	if _, err := svc.CriarServicoMensal(ctx, atendente, atendimento.CreateServicoMensalPayload{
		Tipo: atendimento.TipoAED, Periodo: "2099-04", Capacidade: 1,
	}); err != nil {
		t.Fatalf("CriarServicoMensal: %v", err)
	}

	atendida1 := seedPessoa(t, client, "Atendida AED 1", "555-0203")
	ag1 := seedAgendamentoRealizado(t, svc, ctx, atendida1, atendenteID)
	if _, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag1.ID, Tipo: atendimento.TipoAED, Periodo: "2099-04",
	}); err != nil {
		t.Fatalf("CriarInscricao #1: %v", err)
	}

	atendida2 := seedPessoa(t, client, "Atendida AED 2", "555-0204")
	ag2 := seedAgendamentoRealizado(t, svc, ctx, atendida2, atendenteID)
	_, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag2.ID, Tipo: atendimento.TipoAED, Periodo: "2099-04",
	})
	expectHTTPError(t, err, 409)

	doc := readServicoDoc(t, client, atendimento.DocIDServico(atendimento.TipoAED, "2099-04"))
	if vagas, _ := doc["vagasRestantes"].(int64); vagas != 0 {
		t.Errorf("vagasRestantes = %d, esperava 0 — AED NUNCA fica negativo", vagas)
	}
}

// --- soft cap da Irradiação (SVC-002) ---

func TestIntegration_CriarInscricao_IrradiacaoAceitaAlemDaCapacidade(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente Irrad Excesso", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Irrad Excesso")

	if _, err := svc.CriarServicoMensal(ctx, atendente, atendimento.CreateServicoMensalPayload{
		Tipo: atendimento.TipoIrradiacao, Periodo: "2099-05", Capacidade: 1,
	}); err != nil {
		t.Fatalf("CriarServicoMensal: %v", err)
	}

	atendida1 := seedPessoa(t, client, "Atendida Irrad 1", "555-0205")
	ag1 := seedAgendamentoRealizado(t, svc, ctx, atendida1, atendenteID)
	if _, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag1.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-05",
	}); err != nil {
		t.Fatalf("CriarInscricao #1: %v", err)
	}

	atendida2 := seedPessoa(t, client, "Atendida Irrad 2", "555-0206")
	ag2 := seedAgendamentoRealizado(t, svc, ctx, atendida2, atendenteID)
	if _, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag2.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-05",
	}); err != nil {
		t.Fatalf("CriarInscricao #2 (excesso): %v", err)
	}

	doc := readServicoDoc(t, client, atendimento.DocIDServico(atendimento.TipoIrradiacao, "2099-05"))
	if vagas, _ := doc["vagasRestantes"].(int64); vagas != -1 {
		t.Errorf("vagasRestantes = %d, esperava -1 (soft cap, SVC-002)", vagas)
	}
}

// --- Q6: recusa de duplicata ---

func TestIntegration_CriarInscricao_MesmaPessoaDuplicada_Returns409(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente Duplicata", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Duplicata")
	atendida := seedPessoa(t, client, "Atendida Duplicata", "555-0207")

	ag1 := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	if _, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag1.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-07",
	}); err != nil {
		t.Fatalf("CriarInscricao #1: %v", err)
	}

	// Segundo agendamento REALIZADO, mesma pessoa atendida, mesmo (tipo,
	// período) — Q6: recusado mesmo vindo de um agendamento diferente.
	ag2 := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
	_, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag2.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-07",
	})
	expectHTTPError(t, err, 409)
}

// --- procedência (SVC-009, BR-AF-AGD-015) ---

func TestIntegration_CriarInscricao_QuemNaoEAtualVolunteer_Returns403(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Procedencia", "555-0208")
	donaID := seedPessoaComRoles(t, client, "Dona do Atendimento", atendenteRoles())
	outroID := seedPessoaComRoles(t, client, "Outro Atendente Servicos", atendenteRoles())
	outro := atendentePrincipal(outroID, "Outro Atendente Servicos")

	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, donaID)
	_, err := svc.CriarInscricao(ctx, outro, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-08",
	})
	expectHTTPError(t, err, 403)
}

// F2 (Fase 5 do sdd-avaliador sobre a #10, achado residual, resolvido
// 2026-08-25): o gate de procedência de SVC-009 comparava
// pr.PessoaID contra ag.ActualVolunteerPessoaID CRU, divergindo do gate de
// trava irmão (TestIntegration_VoluntarioCadeia_AtendenteMescladaContinuaTitularDaTrava
// em voluntario_cadeia_integration_test.go, mesmo padrão espelhado aqui) e do
// gancho AGD-009, que sempre canonicalizam. Decisão da dona: canonicalizado
// sempre — uma atendente absorvida numa mesclagem continua sendo a mesma
// pessoa e continua podendo encaminhar o próprio atendimento para serviço
// mensal, resolvida pelo id CANÔNICO, não pelo id morto que o documento
// ainda carrega.
func TestIntegration_CriarInscricao_AtendenteMescladaContinuaProcedencia(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida F2 Servicos", "555-0299")
	atendenteAntiga := seedPessoaComRoles(t, client, "Ana Antiga Servicos", atendenteRoles())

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
	canonicaID := seedPessoaComRoles(t, client, "Ana Canonica Servicos", atendenteRoles())
	tombstonearAtendimento(t, client, atendenteAntiga, canonicaID)

	// A MESMA pessoa, resolvida ao id canônico — como o login dela resolveria
	// via pessoas.ResolvePrincipal, que sempre segue a cadeia (D2).
	donaCanonica := atendentePrincipal(canonicaID, "Ana Canonica Servicos")
	view, err := svc.CriarInscricao(ctx, donaCanonica, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-10",
	})
	if err != nil {
		t.Fatalf("atendente mesclada deveria continuar podendo encaminhar (200, não 403): %v", err)
	}
	if view.PessoaID != atendida {
		t.Errorf("PessoaID = %q, esperava %q", view.PessoaID, atendida)
	}

	// Um terceiro qualquer ainda leva 403 — a canonicalização não afrouxou a
	// procedência para todo mundo (ag2, seedado ANTES da mesclagem acima).
	terceiroID := seedPessoaComRoles(t, client, "Terceiro Servicos", atendenteRoles())
	terceiro := atendentePrincipal(terceiroID, "Terceiro Servicos")
	_, err = svc.CriarInscricao(ctx, terceiro, atendimento.CreateInscricaoPayload{
		AppointmentID: ag2.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-11",
	})
	expectHTTPError(t, err, 403)
}

func TestIntegration_CriarInscricao_AgendamentoNaoRealizado_Returns409(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente Nao Realizado", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Nao Realizado")
	atendida := seedPessoa(t, client, "Atendida Nao Realizado", "555-0209")

	ag, err := svc.CreateAgendamento(ctx, atendente, atendimento.CreateAgendamentoPayload{
		Date: wednesdayDate(t), Slot: strPtr(atendimento.Slot1810), PessoaID: atendida,
	})
	if err != nil {
		t.Fatalf("CreateAgendamento: %v", err)
	}
	_, err = svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-09",
	})
	expectHTTPError(t, err, 409)
}

// --- cancelamento (Q3): remove o registro e devolve a vaga na mesma tx ---

func TestIntegration_CancelarInscricao_DevolveVagaERemoveRegistro(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente Cancela", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Cancela")
	atendida := seedPessoa(t, client, "Atendida Cancela", "555-0210")
	ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)

	view, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
		AppointmentID: ag.ID, Tipo: atendimento.TipoIrradiacao, Periodo: "2099-10",
	})
	if err != nil {
		t.Fatalf("CriarInscricao: %v", err)
	}
	docAntes := readServicoDoc(t, client, view.ServicoMensalID)
	vagasAntes, _ := docAntes["vagasRestantes"].(int64)

	if err := svc.CancelarInscricao(ctx, atendente, view.ID); err != nil {
		t.Fatalf("CancelarInscricao: %v", err)
	}

	_, err = client.Collection(atendimento.CollectionInscricoes).Doc(view.ID).Get(ctx)
	if status.Code(err) != codes.NotFound {
		t.Errorf("esperava NotFound (Q3: cancelar REMOVE o registro), veio %v", err)
	}

	docDepois := readServicoDoc(t, client, view.ServicoMensalID)
	vagasDepois, _ := docDepois["vagasRestantes"].(int64)
	if vagasDepois != vagasAntes+1 {
		t.Errorf("vagasRestantes depois = %d, esperava %d (vaga devolvida)", vagasDepois, vagasAntes+1)
	}

	if countAuditEntries(t, client, "inscricaoServicoMensal", view.ID) != 2 {
		t.Error("esperava 2 entradas de audit (criação + cancelamento) — a auditoria é a ÚNICA memória do que foi removido (Q3)")
	}
}

// --- ajuste de capacidade (SVC-004/014), os dois sentidos ---

func TestIntegration_AjustarCapacidade_AumentaEReduz(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente Ajusta", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Ajusta")

	sm, err := svc.CriarServicoMensal(ctx, atendente, atendimento.CreateServicoMensalPayload{
		Tipo: atendimento.TipoIrradiacao, Periodo: "2099-11", Capacidade: 3,
	})
	if err != nil {
		t.Fatalf("CriarServicoMensal: %v", err)
	}

	aumentado, err := svc.AjustarCapacidade(ctx, atendente, sm.ID, atendimento.PatchServicoMensalPayload{Capacidade: 5})
	if err != nil {
		t.Fatalf("AjustarCapacidade (aumentar): %v", err)
	}
	if aumentado.Capacidade != 5 || aumentado.VagasRestantes != 5 {
		t.Errorf("após aumentar: capacidade=%d vagasRestantes=%d, esperava 5/5", aumentado.Capacidade, aumentado.VagasRestantes)
	}

	reduzido, err := svc.AjustarCapacidade(ctx, atendente, sm.ID, atendimento.PatchServicoMensalPayload{Capacidade: 1})
	if err != nil {
		t.Fatalf("AjustarCapacidade (reduzir): %v", err)
	}
	if reduzido.Capacidade != 1 || reduzido.VagasRestantes != 1 {
		t.Errorf("após reduzir: capacidade=%d vagasRestantes=%d, esperava 1/1", reduzido.Capacidade, reduzido.VagasRestantes)
	}
}

func TestIntegration_AjustarCapacidade_AbaixoDosInscritos_Returns409(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente Abaixo Inscritos", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Abaixo Inscritos")

	sm, err := svc.CriarServicoMensal(ctx, atendente, atendimento.CreateServicoMensalPayload{
		Tipo: atendimento.TipoAED, Periodo: "2099-12", Capacidade: 2,
	})
	if err != nil {
		t.Fatalf("CriarServicoMensal: %v", err)
	}
	for i := 0; i < 2; i++ {
		atendida := seedPessoa(t, client, "Atendida Inscritos", "555-021"+string(rune('1'+i)))
		ag := seedAgendamentoRealizado(t, svc, ctx, atendida, atendenteID)
		if _, err := svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
			AppointmentID: ag.ID, Tipo: atendimento.TipoAED, Periodo: "2099-12",
		}); err != nil {
			t.Fatalf("CriarInscricao #%d: %v", i, err)
		}
	}

	_, err = svc.AjustarCapacidade(ctx, atendente, sm.ID, atendimento.PatchServicoMensalPayload{Capacidade: 1})
	expectHTTPError(t, err, 409)

	// Reduzir exatamente para o número de inscritos é aceito (edge case do
	// Analyst: "capacidade reduzida exatamente para o número de inscritos").
	exato, err := svc.AjustarCapacidade(ctx, atendente, sm.ID, atendimento.PatchServicoMensalPayload{Capacidade: 2})
	if err != nil {
		t.Fatalf("AjustarCapacidade (exato aos inscritos): %v", err)
	}
	if exato.VagasRestantes != 0 {
		t.Errorf("vagasRestantes = %d, esperava 0", exato.VagasRestantes)
	}
}

// R2-N3: ajustar para o MESMO valor é no-op 200 SEM audit.
func TestIntegration_AjustarCapacidade_MesmoValor_NoOpSemAudit(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente NoOp", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente NoOp")

	sm, err := svc.CriarServicoMensal(ctx, atendente, atendimento.CreateServicoMensalPayload{
		Tipo: atendimento.TipoIrradiacao, Periodo: "2099-06", Capacidade: 4,
	})
	if err != nil {
		t.Fatalf("CriarServicoMensal: %v", err)
	}
	antes := countAuditEntries(t, client, "servicoMensal", sm.ID)

	repetido, err := svc.AjustarCapacidade(ctx, atendente, sm.ID, atendimento.PatchServicoMensalPayload{Capacidade: 4})
	if err != nil {
		t.Fatalf("AjustarCapacidade (mesmo valor): %v", err)
	}
	if repetido.Capacidade != 4 || repetido.VagasRestantes != 4 {
		t.Errorf("no-op deveria preservar capacidade/vagasRestantes, veio %d/%d", repetido.Capacidade, repetido.VagasRestantes)
	}
	depois := countAuditEntries(t, client, "servicoMensal", sm.ID)
	if depois != antes {
		t.Errorf("no-op NÃO deveria gravar audit — antes=%d depois=%d", antes, depois)
	}
}

// --- criação manual: unicidade (SVC-015/016) ---

func TestIntegration_CriarServicoMensal_Duplicado_Returns409(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente Mes Duplicado", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Mes Duplicado")

	if _, err := svc.CriarServicoMensal(ctx, atendente, atendimento.CreateServicoMensalPayload{
		Tipo: atendimento.TipoAED, Periodo: "2099-05", Capacidade: 2,
	}); err != nil {
		t.Fatalf("CriarServicoMensal #1: %v", err)
	}
	_, err := svc.CriarServicoMensal(ctx, atendente, atendimento.CreateServicoMensalPayload{
		Tipo: atendimento.TipoAED, Periodo: "2099-05", Capacidade: 5,
	})
	expectHTTPError(t, err, 409)
}

// --- R1: unicidade sob concorrência — a premissa que A3 exige provar por teste ---

// TestIntegration_CriarInscricao_ConcorrenciaMesmoPeriodoInexistente dispara
// DUAS CriarInscricao simultâneas para o MESMO (tipo, periodo) que ainda não
// existe, com DUAS pessoas diferentes (evita colidir com Q6). R1 exige UM
// mês e DUAS inscrições ao final — nunca dois meses de setembro, cada um com
// metade das inscrições. Duas goroutines, não vinte (R1-N3): MaxAttempts
// default do client é 5, e contenção alta esgotaria o retry por LIMITE, não
// por violação de unicidade — os dois diagnósticos ficariam indistinguíveis.
func TestIntegration_CriarInscricao_ConcorrenciaMesmoPeriodoInexistente(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearServicosCollections(t, client)
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendenteID := seedPessoaComRoles(t, client, "Atendente Concorrencia", atendenteRoles())
	atendente := atendentePrincipal(atendenteID, "Atendente Concorrencia")

	atendida1 := seedPessoa(t, client, "Atendida Concorrencia 1", "555-0220")
	atendida2 := seedPessoa(t, client, "Atendida Concorrencia 2", "555-0221")
	ag1 := seedAgendamentoRealizado(t, svc, ctx, atendida1, atendenteID)
	ag2 := seedAgendamentoRealizado(t, svc, ctx, atendida2, atendenteID)

	const periodo = "2099-09"
	var wg sync.WaitGroup
	errs := make([]error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, errs[0] = svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
			AppointmentID: ag1.ID, Tipo: atendimento.TipoIrradiacao, Periodo: periodo,
		})
	}()
	go func() {
		defer wg.Done()
		_, errs[1] = svc.CriarInscricao(ctx, atendente, atendimento.CreateInscricaoPayload{
			AppointmentID: ag2.ID, Tipo: atendimento.TipoIrradiacao, Periodo: periodo,
		})
	}()
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("CriarInscricao concorrente #%d: %v (R1: se este for erro de MaxAttempts, distinguir de violação de unicidade antes de concluir)", i, err)
		}
	}

	servicoID := atendimento.DocIDServico(atendimento.TipoIrradiacao, periodo)
	doc := readServicoDoc(t, client, servicoID)
	if vagas, _ := doc["vagasRestantes"].(int64); vagas != 1 {
		t.Errorf("vagasRestantes = %d, esperava 1 (capacidade padrão 3 - 2 inscrições)", vagas)
	}
	if n := countInscricoesDoServico(t, client, servicoID); n != 2 {
		t.Errorf("esperava exatamente 2 inscrições vinculadas ao mês, veio %d — nunca 2 meses com metade cada", n)
	}
}
