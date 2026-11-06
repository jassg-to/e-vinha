package importacao

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/carga"
	"github.com/jassg-to/e-vinha/backend/internal/googlesheets"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// executar_conferencia_integration_test.go — lacunas de teste do EvalReport
// de import-modular-por-fonte (finding 4): perda de posse ponta a ponta por
// Executar, ordem 11b→12 dentro de Executar, verificarPosse a cada 100
// escritas, ConfirmarDesafio recalculado, recusado→pessoa nova, variante
// "contagem do módulo mudou" e contatos divergentes (finding 2).

// fonteMembrosN monta uma FonteLida de Membros com n membros distintos.
func fonteMembrosN(t *testing.T, n int) FonteLida {
	t.Helper()
	f := membrosFixture(t)
	for i := 0; i < n; i++ {
		linha := i + 2
		must(t, f.SetCellStr(abaMasterMemberList, fmt.Sprintf("A%d", linha), fmt.Sprintf("%d", i+1)))
		must(t, f.SetCellStr(abaMasterMemberList, fmt.Sprintf("B%d", linha), fmt.Sprintf("Membro Numero %03d", i)))
		must(t, f.SetCellStr(abaMasterMemberList, fmt.Sprintf("C%d", linha), fmt.Sprintf("membro%03d@example.test", i)))
		must(t, f.SetCellStr(abaMasterMemberList, fmt.Sprintf("D%d", linha), fmt.Sprintf("+1514555%04d", i)))
		must(t, f.SetCellStr(abaMasterMemberList, fmt.Sprintf("F%d", linha), "2020"))
		must(t, f.SetCellStr(abaMasterMemberList, fmt.Sprintf("G%d", linha), "Active"))
	}
	pln := f.planilha(t)
	snap := pln.(*googlesheets.Snapshot)
	return FonteLida{Planilha: pln, PlanilhaID: "fixture-membros", Hash: snap.Hash(), LidoEm: time.Now().UTC()}
}

// ladraoDeTrava observa o Firestore e, assim que cond() vira true, toma a
// trava para outro dono — simula "outra execução assumiu" no meio de uma
// execução real. Devolve um canal fechado quando roubou e um stop.
func ladraoDeTrava(t *testing.T, client *firestore.Client, cond func() bool) (roubou <-chan struct{}, stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	feito := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for ctx.Err() == nil {
			if cond() {
				_, _ = travaRef(client).Set(ctx, travaData("ladrao-de-teste", FonteMembros, "emulador", time.Now().UTC(), true))
				close(feito)
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()
	return feito, func() { cancel(); wg.Wait() }
}

func contarSilencioso(client *firestore.Client, col string) int {
	snaps, err := client.Collection(col).Documents(context.Background()).GetAll()
	if err != nil {
		return 0
	}
	return len(snaps)
}

// TestIntegration_Trava_PerdaDePosseAbortaEscrita: Executar REAL (não o
// verificador fake do reset) aborta quando outra execução toma a trava no
// meio da fase de pessoas — a verificação roda a cada 100 pessoas — e nenhum
// registro do módulo chega a ser escrito. A trava segue com o ladrão.
func TestIntegration_Trava_PerdaDePosseAbortaEscrita(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparTudoParaIntegracao(t, client)

	const total = 150
	// 20 pessoas já criadas (o ator conta 1) ≪ 100: a posse é perdida bem
	// antes da verificação do 100º CreatePessoa.
	roubou, stop := ladraoDeTrava(t, client, func() bool { return contarSilencioso(client, pessoas.Collection) >= 20 })
	defer stop()

	_, err := executarSimples(t, client, FonteMembros, fonteMembrosN(t, total), nil)
	if err == nil {
		t.Fatal("esperava aborto por perda de posse")
	}
	select {
	case <-roubou:
	default:
		t.Fatal("o ladrão de trava não chegou a agir — teste não provou nada")
	}
	if !strings.Contains(err.Error(), "perdi a posse") {
		t.Errorf("erro deveria dizer que a posse foi perdida, veio: %v", err)
	}
	var interrompida *ErroExecucaoInterrompida
	if !errors.As(err, &interrompida) {
		t.Errorf("escrita já tinha começado: esperava ErroExecucaoInterrompida (exit 2), veio %T", err)
	}
	if n := contarColecao(t, client, "membros"); n != 0 {
		t.Errorf("perdeu a posse na fase de pessoas: nenhum membro deveria ter sido escrito, veio %d", n)
	}
	trava, err := lerTravaAtual(context.Background(), client)
	if err != nil {
		t.Fatalf("lendo trava: %v", err)
	}
	if trava.ExecucaoID != "ladrao-de-teste" {
		t.Errorf("a trava deveria continuar com quem assumiu, veio %q", trava.ExecucaoID)
	}
}

// TestIntegration_Executar_ProcedenciaAntesDosRegistros_E_PosseACada100 prova,
// DENTRO de Executar, a ordem 11b→12 (procedência + ultimaCarga gravadas antes
// dos registros do módulo) e o verificarPosse a cada 100 escritas: o ladrão
// só age DEPOIS que a procedência está gravada; a execução aborta exatamente
// no 100º membro, e a procedência da execução abortada continua gravada.
func TestIntegration_Executar_ProcedenciaAntesDosRegistros_E_PosseACada100(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparTudoParaIntegracao(t, client)
	ctx := context.Background()

	roubou, stop := ladraoDeTrava(t, client, func() bool {
		uc, err := carregarUltimaCarga(ctx, client, FonteMembros)
		return err == nil && uc.ExecucaoID != ""
	})
	defer stop()

	_, err := executarSimples(t, client, FonteMembros, fonteMembrosN(t, 150), nil)
	if err == nil || !strings.Contains(err.Error(), "perdi a posse") {
		t.Fatalf("esperava aborto por perda de posse, veio %v", err)
	}
	select {
	case <-roubou:
	default:
		t.Fatal("o ladrão de trava não agiu")
	}

	// verificarPosse a cada 100 escritas: aborta no 100º membro, não antes
	// nem depois.
	if n := contarColecao(t, client, "membros"); n != 100 {
		t.Errorf("esperava exatamente 100 membros escritos antes do aborto (verificação a cada 100), veio %d", n)
	}
	// 11b veio antes do 12: a procedência desta execução está gravada
	// mesmo com a execução abortada no meio dos registros.
	uc, err := carregarUltimaCarga(ctx, client, FonteMembros)
	if err != nil {
		t.Fatalf("carregarUltimaCarga: %v", err)
	}
	if uc.ExecucaoID == "" || len(uc.ComTelefone) != 150 {
		t.Errorf("procedência deveria estar gravada (150 pessoas com telefone), veio %+v", uc)
	}
	snap, err := client.Collection(collectionImportacoes).Doc(uc.ExecucaoID).Get(ctx)
	if err != nil {
		t.Fatalf("lendo execução abortada: %v", err)
	}
	if _, ok := snap.Data()["procedencia"]; !ok {
		t.Error("importacoes/{id}.procedencia ausente na execução abortada")
	}
}

// existenteComContatoEPlanilhaDivergente prepara: uma existente "Joana
// Divergente" com contato A; uma carga de Almoço com o MESMO nome e
// telefone B. Devolve o id da existente, a fonte e o ensaio.
func prepararDivergente(t *testing.T, client *firestore.Client) (string, FonteLida, ConferenciaGravada) {
	t.Helper()
	ctx := context.Background()
	svc := pessoas.NewService(client)
	pr := pessoas.Principal{PessoaID: "ator-teste", Nome: "Ator de Teste", Roles: map[string]string{"gestao": "admin"}}
	contato := "+15145550100"
	existente, err := svc.CreatePessoa(ctx, pr, pessoas.CreatePessoaPayload{Name: "Joana Divergente", Contact: &contato})
	if err != nil {
		t.Fatalf("CreatePessoa: %v", err)
	}
	fonteLida := fonteAlmocoSimples(t, "+15145550200", "Joana Divergente")
	rel, err := Executar(ctx, client, abrirTokenDeTeste(t), OpcoesExecucao{
		Fonte: FonteAlmoco, Simular: true, PoliticaColetiva: carga.Suspender,
	}, fonteLida)
	if err != nil {
		t.Fatalf("Executar (ensaio): %v", err)
	}
	if len(rel.Conferencia.Itens) != 1 {
		t.Fatalf("esperava 1 item (mesmo nome, telefones distintos), veio %+v", rel.Conferencia.Itens)
	}
	return existente.ID, fonteLida, *rel.Conferencia
}

// TestIntegration_Decisoes_AprovarLigaEContatoDivergenteEhRegistrado: item
// aprovado liga à existente (desafio recalculado: 0 pessoas novas, diferente
// da prévia do ensaio), o contato existente NÃO é alterado e a divergência é
// contada e registrada por pessoaId + coordenada (finding 2).
func TestIntegration_Decisoes_AprovarLigaEContatoDivergenteEhRegistrado(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparTudoParaIntegracao(t, client)
	ctx := context.Background()

	existenteID, fonteLida, conf := prepararDivergente(t, client)
	if !strings.Contains(conf.Desafio, "1 pessoas novas") {
		t.Fatalf("a prévia (decisões padrão) deveria prever 1 pessoa nova, veio %q", conf.Desafio)
	}
	conf.Itens[0].Decisao = "aprovar"

	var desafioPedido string
	rel, err := executarSimples(t, client, FonteAlmoco, fonteLida, func(o *OpcoesExecucao) {
		o.Conferencia = &conf
		o.ConfirmarDesafio = func(d string) error { desafioPedido = d; return nil }
	})
	if err != nil {
		t.Fatalf("Executar: %v", err)
	}
	if !strings.Contains(desafioPedido, "0 pessoas novas") {
		t.Errorf("ConfirmarDesafio deveria receber o desafio RECALCULADO (0 pessoas novas), veio %q", desafioPedido)
	}
	if rel.PessoasStats.Criadas != 0 || rel.PessoasStats.Ligadas != 1 {
		t.Errorf("aprovar deveria ligar: %+v", rel.PessoasStats)
	}
	if rel.PessoasStats.ContatosDivergentes != 1 || rel.PessoasStats.ContatosPreenchidos != 0 || rel.PessoasStats.ContatosNaoPreenchidos != 0 {
		t.Errorf("esperava 1 divergente, 0 preenchidos, 0 não preenchidos; veio %+v", rel.PessoasStats)
	}
	if len(rel.ContatosDivergentes) != 1 || rel.ContatosDivergentes[0].PessoaID != existenteID ||
		len(rel.ContatosDivergentes[0].Coordenadas) != 1 {
		t.Errorf("divergência deveria vir por pessoaId + coordenada: %+v", rel.ContatosDivergentes)
	}
	md := rel.Renderizar()
	if !strings.Contains(md, "pessoaId="+existenteID) {
		t.Errorf("relatório deveria listar a divergência por pessoaId")
	}
	if strings.Contains(md, "5145550100") || strings.Contains(md, "5145550200") {
		t.Error("relatório não pode conter valor de contato")
	}

	snap, err := client.Collection(pessoas.Collection).Doc(existenteID).Get(ctx)
	if err != nil {
		t.Fatalf("lendo existente: %v", err)
	}
	if got := snap.Data()["contact"]; got != "+15145550100" {
		t.Errorf("contato existente não pode ser alterado, veio %v", got)
	}
	execs, err := client.Collection(collectionImportacoes).Where("status", "==", "concluida").Documents(ctx).GetAll()
	if err != nil || len(execs) != 1 {
		t.Fatalf("esperava 1 execução concluída em importacoes, veio %d (err %v)", len(execs), err)
	}
	exec := execs[0]
	ps, _ := exec.Data()["pessoas"].(map[string]interface{})
	if ps["contatosDivergentes"] != int64(1) {
		t.Errorf("importacoes/{id}.pessoas.contatosDivergentes deveria ser 1, veio %v", ps["contatosDivergentes"])
	}
}

// TestIntegration_Decisoes_RecusarCriaPessoaNovaComDesafioRecalculado: item
// recusado → pessoa nova; o desafio recalculado mantém "1 pessoas novas" e o
// contato da existente fica intocado e SEM divergência (a pessoa nova não é a
// existente).
func TestIntegration_Decisoes_RecusarCriaPessoaNovaComDesafioRecalculado(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparTudoParaIntegracao(t, client)

	_, fonteLida, conf := prepararDivergente(t, client)
	conf.Itens[0].Decisao = "recusar"

	var desafioPedido string
	rel, err := executarSimples(t, client, FonteAlmoco, fonteLida, func(o *OpcoesExecucao) {
		o.Conferencia = &conf
		o.ConfirmarDesafio = func(d string) error { desafioPedido = d; return nil }
	})
	if err != nil {
		t.Fatalf("Executar: %v", err)
	}
	if !strings.Contains(desafioPedido, "1 pessoas novas") {
		t.Errorf("desafio recalculado deveria prever 1 pessoa nova, veio %q", desafioPedido)
	}
	if rel.PessoasStats.Criadas != 1 || rel.PessoasStats.Ligadas != 0 {
		t.Errorf("recusar deveria criar pessoa nova: %+v", rel.PessoasStats)
	}
	if rel.PessoasStats.ContatosDivergentes != 0 {
		t.Errorf("recusado não liga, então não há divergência: %+v", rel.PessoasStats)
	}
	if rel.CandidatosDecisao.Recusados != 1 || len(rel.CandidatosDecisao.Registrados) != 0 {
		t.Errorf("recusado nunca é registrado como candidato: %+v", rel.CandidatosDecisao)
	}
}

// TestIntegration_Conferencia_ContagemDoModuloMudouRecusa: variante da
// Barreira 3b em que SÓ a contagem do módulo mudou (catálogo igual).
func TestIntegration_Conferencia_ContagemDoModuloMudouRecusa(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparTudoParaIntegracao(t, client)

	fonteLida := fonteAlmocoSimples(t, "+15145550031", "Fulana Modulo")
	rel, err := Executar(context.Background(), client, abrirTokenDeTeste(t), OpcoesExecucao{
		Fonte: FonteAlmoco, Simular: true, PoliticaColetiva: carga.Suspender,
	}, fonteLida)
	if err != nil {
		t.Fatalf("Executar (ensaio): %v", err)
	}
	conf := *rel.Conferencia

	seedModuloAlmoco(t, client, 1) // muda só o módulo; pessoas intactas

	_, err = executarSimples(t, client, FonteAlmoco, fonteLida, func(o *OpcoesExecucao) { o.Conferencia = &conf })
	if err == nil {
		t.Fatal("esperava recusa: contagem do módulo mudou desde o ensaio")
	}
	if !strings.Contains(err.Error(), "módulo") || strings.Contains(err.Error(), "catálogo") {
		t.Errorf("erro deveria nomear o módulo (e não o catálogo), veio: %v", err)
	}
}

// --- finding 7 (trava presa) ---

func TestRecusarProducaoSemConferencia(t *testing.T) {
	if err := recusarProducaoSemConferencia("producao", nil); err == nil || !strings.Contains(err.Error(), "exige a conferência") {
		t.Errorf("produção sem conferência deveria recusar, veio %v", err)
	}
	if err := recusarProducaoSemConferencia("producao", &ConferenciaGravada{}); err != nil {
		t.Errorf("produção com conferência não recusa aqui, veio %v", err)
	}
	for _, d := range []string{"emulador", "test-evinha"} {
		if err := recusarProducaoSemConferencia(d, nil); err != nil {
			t.Errorf("destino %s sem conferência é válido (tudo pendente), veio %v", d, err)
		}
	}
}

// exigeTravaLivre afirma que nenhuma trava ficou no Firestore.
func exigeTravaLivre(t *testing.T, client *firestore.Client) {
	t.Helper()
	trava, err := lerTravaAtual(context.Background(), client)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return // documento apagado = trava livre
		}
		t.Fatalf("lendo trava: %v", err)
	}
	if trava.ExecucaoID != "" {
		t.Errorf("a trava deveria ter sido liberada, ficou presa com %q", trava.ExecucaoID)
	}
}

// Falha pré-escrita (Barreira 3b: conferência obsoleta) → trava liberada e
// erro SEM ErroExecucaoInterrompida (exit 1, não 2).
func TestIntegration_Executar_FalhaPreEscrita_ConferenciaObsoletaLiberaTrava(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparTudoParaIntegracao(t, client)

	fonteLida := fonteAlmocoSimples(t, "+15145550041", "Fulana Trava")
	conf := ConferenciaGravada{ConferenciaID: "id-obsoleto"}
	_, err := executarSimples(t, client, FonteAlmoco, fonteLida, func(o *OpcoesExecucao) { o.Conferencia = &conf })
	if err == nil {
		t.Fatal("esperava recusa por conferência obsoleta")
	}
	var interrompida *ErroExecucaoInterrompida
	if errors.As(err, &interrompida) {
		t.Errorf("falha pré-escrita não deve ser ErroExecucaoInterrompida (exit 2): %v", err)
	}
	exigeTravaLivre(t, client)
	if n := contarSilencioso(client, pessoas.Collection); n != 0 {
		t.Errorf("nada deveria ter sido escrito (pessoas), veio %d", n)
	}
}

// Falha pré-escrita na Barreira 4 (desafio recusado) → trava liberada.
func TestIntegration_Executar_FalhaPreEscrita_DesafioRecusadoLiberaTrava(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparTudoParaIntegracao(t, client)

	fonteLida := fonteAlmocoSimples(t, "+15145550042", "Fulana Desafio")
	_, err := executarSimples(t, client, FonteAlmoco, fonteLida, func(o *OpcoesExecucao) {
		o.ConfirmarDesafio = func(string) error { return errors.New("desafio recusado") }
	})
	if err == nil || !strings.Contains(err.Error(), "desafio recusado") {
		t.Fatalf("esperava o erro do desafio, veio %v", err)
	}
	var interrompida *ErroExecucaoInterrompida
	if errors.As(err, &interrompida) {
		t.Errorf("falha pré-escrita não deve ser ErroExecucaoInterrompida: %v", err)
	}
	exigeTravaLivre(t, client)

	// E uma nova execução consegue tomar a trava (não ficou presa).
	if _, err := executarSimples(t, client, FonteAlmoco, fonteLida, nil); err != nil {
		t.Errorf("nova execução deveria adquirir a trava, veio %v", err)
	}
}
