package importacao

import (
	"context"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/audit"
	"github.com/jassg-to/e-vinha/backend/internal/carga"
	"github.com/jassg-to/e-vinha/backend/internal/googlesheets"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
	"github.com/jassg-to/e-vinha/backend/internal/testsupport"
)

// importacao_integration_test.go — os pontos do Architect.md §Plano de
// testes contra o emulador, reescrito para a orquestração POR FONTE (Passo
// 22): `Executar` recebe uma `FonteLida`, não mais `FontesLidas`. Arquivo
// separado dos unitários (testing.md §3).

func newImportacaoTestClient(t *testing.T) *firestore.Client {
	t.Helper()
	return testsupport.NewClient(t)
}

// limparTudoParaIntegracao reusa limparParaReset (reset_integration_test.go,
// Passo 11: pessoas/users/audit + todos os descritores, inclusive
// collection group de reservas/produtos) e some com importacoes/
// importacaoControle também — o resto do estado que Executar agora toca
// (trava, ator, ultimaCarga_<fonte>, registros de execução).
func limparTudoParaIntegracao(t *testing.T, client *firestore.Client) {
	t.Helper()
	limparParaReset(t, client)
	clearImportacaoCollections1(t, client, collectionImportacoes)
	clearImportacaoCollections1(t, client, CollectionImportacaoControle)
}

// abrirTokenDeTeste devolve um token de destino de teste (emulador) — a
// mesma convenção do resto da suíte: um *firestore.Client próprio de
// carga.Abrir só para produzir o Autorizacao, e o client de
// newImportacaoTestClient para as operações e asserções.
func abrirTokenDeTeste(t *testing.T) carga.Autorizacao {
	t.Helper()
	_, token, err := carga.Abrir(context.Background(), carga.Opcoes{})
	if err != nil {
		t.Fatalf("carga.Abrir: %v", err)
	}
	return token
}

func snapshotDeCelulas(t *testing.T, abas []string, celulasPorAba map[string]map[string]string) *googlesheets.Snapshot {
	t.Helper()
	matriz := make(map[string][][]string, len(abas))
	for _, aba := range abas {
		matriz[aba] = matrizDeCelulas(t, celulasPorAba[aba])
	}
	return googlesheets.DeMatriz(abas, matriz)
}

// fonteAlmocoSimples monta uma FonteLida de Almoço com UM evento (aba
// "Setembro", 2026-09-27) e UMA reserva — telefone/nome parametrizados para
// os testes poderem controlar a identidade resolvida.
func fonteAlmocoSimples(t *testing.T, telefone, nome string) FonteLida {
	t.Helper()
	aba := "Setembro"
	snap := snapshotDeCelulas(t, []string{aba}, map[string]map[string]string{
		aba: {
			"A1": "46292", "E2": "25.00", "F2": "25.00", "G2": "25.00", "H2": "18.00", "T4": marcadorNotas,
			"A4": telefone, "B4": nome, "D4": "here", "E4": "1",
		},
	})
	return FonteLida{Planilha: snap, PlanilhaID: "fixture-almoco", Hash: snap.Hash(), Abas: []string{aba}, LidoEm: time.Now().UTC()}
}

// fonteAtendimentoSimples monta uma FonteLida de Atendimento com UMA linha
// de AF (walk-in, sem atendente — mantém a identidade resolvida
// previsível) e nenhum passe.
func fonteAtendimentoSimples(t *testing.T, telefone, nome string) FonteLida {
	t.Helper()
	snap := snapshotDeCelulas(t, []string{"AF 2026", "Passe 2026"}, map[string]map[string]string{
		"AF 2026": mesclarCelulas(celulasAFMinimas, [][2]string{
			{"B3", nome}, {"C3", telefone}, {"D3", "2026-06-24"}, {"F3", "walk-in"},
		}),
		"Passe 2026": celulasPasseMinimas,
	})
	return FonteLida{Planilha: snap, PlanilhaID: "fixture-atendimento", Hash: snap.Hash(), LidoEm: time.Now().UTC()}
}

// fonteMembrosSimples monta uma FonteLida de Membros com UM membro.
func fonteMembrosSimples(t *testing.T, telefone, nome, email string) FonteLida {
	t.Helper()
	f := membrosFixture(t)
	must(t, f.SetCellStr(abaMasterMemberList, "A2", "1"))
	must(t, f.SetCellStr(abaMasterMemberList, "B2", nome))
	must(t, f.SetCellStr(abaMasterMemberList, "C2", email))
	must(t, f.SetCellStr(abaMasterMemberList, "D2", telefone))
	must(t, f.SetCellStr(abaMasterMemberList, "F2", "2020"))
	must(t, f.SetCellStr(abaMasterMemberList, "G2", "Active"))
	pln := f.planilha(t)
	snap := pln.(*googlesheets.Snapshot)
	return FonteLida{Planilha: pln, PlanilhaID: "fixture-membros", Hash: snap.Hash(), LidoEm: time.Now().UTC()}
}

func executarSimples(t *testing.T, client *firestore.Client, fonte Fonte, fonteLida FonteLida, extra func(*OpcoesExecucao)) (*Relatorio, error) {
	t.Helper()
	token := abrirTokenDeTeste(t)
	opts := OpcoesExecucao{Fonte: fonte, PoliticaColetiva: carga.Suspender}
	if extra != nil {
		extra(&opts)
	}
	return Executar(context.Background(), client, token, opts, fonteLida)
}

// TestIntegration_Executar_Pipeline10Pontos prova, POR FONTE (Passo 22: "3
// execuções, uma por fonte"), que o pipeline inteiro escreve o esperado:
// pessoa criada com roles={} e createdBy apontando pro ator, registro do
// módulo vinculado a ela, audit por escrita, e o doc `importacoes` com
// status "concluida" e o campo `fontes` (singular, uma chave).
func TestIntegration_Executar_Pipeline10Pontos(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()

	casos := []struct {
		fonte           Fonte
		montar          func(t *testing.T) FonteLida
		colecao         string // coleção do módulo a inspecionar por pessoaId
		collectionGroup bool
		telefone        string
		nome            string
	}{
		{FonteAlmoco, func(t *testing.T) FonteLida { return fonteAlmocoSimples(t, "+15145550001", "Fulana Almoco") }, almoco.ReservasSubcollection, true, "+15145550001", "Fulana Almoco"},
		{FonteAtendimento, func(t *testing.T) FonteLida { return fonteAtendimentoSimples(t, "+15145550002", "Fulana Atendimento") }, "agendamentos", false, "+15145550002", "Fulana Atendimento"},
		{FonteMembros, func(t *testing.T) FonteLida {
			return fonteMembrosSimples(t, "+15145550003", "Fulana Membros", "fulana.membros@example.test")
		}, "membros", false, "+15145550003", "Fulana Membros"},
	}

	for _, c := range casos {
		c := c
		t.Run(string(c.fonte), func(t *testing.T) {
			limparTudoParaIntegracao(t, client)
			fonteLida := c.montar(t)

			rel, err := executarSimples(t, client, c.fonte, fonteLida, nil)
			if err != nil {
				t.Fatalf("Executar: %v", err)
			}
			if rel.Status != "concluida" {
				t.Errorf("Status = %q, esperava concluida", rel.Status)
			}

			ctx := context.Background()

			pessoasSnaps, err := client.Collection(pessoas.Collection).Documents(ctx).GetAll()
			if err != nil {
				t.Fatalf("listando pessoas: %v", err)
			}
			var pessoaID, atorID string
			for _, snap := range pessoasSnaps {
				if snap.Data()["name"] == c.nome {
					pessoaID = snap.Ref.ID
				}
				if snap.Data()["name"] == nomeAtorSintetico {
					atorID = snap.Ref.ID
				}
			}
			if pessoaID == "" {
				t.Fatalf("não achei a pessoa %q", c.nome)
			}
			if atorID == "" {
				t.Fatal("não achei a pessoa do ator sintético")
			}
			pessoaSnap, _ := client.Collection(pessoas.Collection).Doc(pessoaID).Get(ctx)
			if roles, _ := pessoaSnap.Data()["roles"].(map[string]interface{}); len(roles) != 0 {
				t.Errorf("pessoa deveria ter roles={}, veio %+v", roles)
			}
			if cb, _ := pessoaSnap.Data()["createdBy"].(string); cb != atorID {
				t.Errorf("createdBy = %q, esperava o id do ator (%q)", cb, atorID)
			}

			var moduloSnaps []*firestore.DocumentSnapshot
			if c.collectionGroup {
				moduloSnaps, err = client.CollectionGroup(c.colecao).Documents(ctx).GetAll()
			} else {
				moduloSnaps, err = client.Collection(c.colecao).Documents(ctx).GetAll()
			}
			if err != nil || len(moduloSnaps) == 0 {
				t.Fatalf("esperava ao menos 1 doc em %q, veio %d (err=%v)", c.colecao, len(moduloSnaps), err)
			}
			achouVinculo := false
			for _, snap := range moduloSnaps {
				if snap.Data()["pessoaId"] == pessoaID {
					achouVinculo = true
				}
			}
			if !achouVinculo {
				t.Errorf("nenhum doc em %q referencia a pessoa %q", c.colecao, pessoaID)
			}

			auditSnaps, err := client.Collection(audit.Collection).Documents(ctx).GetAll()
			if err != nil || len(auditSnaps) == 0 {
				t.Fatalf("esperava audit, veio %d (err=%v)", len(auditSnaps), err)
			}

			importacoesSnaps, err := client.Collection(collectionImportacoes).Documents(ctx).GetAll()
			if err != nil || len(importacoesSnaps) != 1 {
				t.Fatalf("esperava 1 doc de importacoes, veio %d (err=%v)", len(importacoesSnaps), err)
			}
			if importacoesSnaps[0].Data()["status"] != "concluida" {
				t.Errorf("status do doc = %v, esperava concluida", importacoesSnaps[0].Data()["status"])
			}
			if importacoesSnaps[0].Data()["fonte"] != string(c.fonte) {
				t.Errorf("fonte do doc = %v, esperava %q", importacoesSnaps[0].Data()["fonte"], c.fonte)
			}
			fonteLidaDoc, _ := importacoesSnaps[0].Data()["fonteLida"].(map[string]interface{})
			if fonteLidaDoc["hash"] == "" || fonteLidaDoc["hash"] == nil {
				t.Error("fonteLida.hash não deveria estar vazio")
			}

			// A trava foi liberada ao final de uma execução bem-sucedida.
			if _, err := travaRef(client).Get(ctx); err == nil {
				t.Error("trava deveria ter sido liberada após execução concluída")
			}
		})
	}
}

// TestIntegration_Executar_PorFonte_NaoTocaOutroModulo prova que carregar
// UMA fonte não mexe nos outros dois módulos, mesmo com eles semeados
// (Architect.md §D1/§D10, estrutural: o executor só tem o service do seu
// próprio módulo).
func TestIntegration_Executar_PorFonte_NaoTocaOutroModulo(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparTudoParaIntegracao(t, client)
	ctx := context.Background()

	seedModuloAtendimento(t, client, 2)
	// seedModuloMembros (reset_integration_test.go) grava pessoaId="x" —
	// ótimo para testar reset (não lê o catálogo), mas CarregarCatalogo
	// (que ESTE teste exercita, via Executar de outra fonte) resolveria
	// "x" como elo quebrado e abortaria. pessoaId="" é ignorado pelo
	// catálogo (mesma regra de membro rascunho sem vínculo).
	for i := 0; i < 2; i++ {
		if _, err := client.Collection("membros").NewDoc().Set(ctx, map[string]interface{}{"pessoaId": ""}); err != nil {
			t.Fatalf("seed membro: %v", err)
		}
	}
	antesAt := contagemDeTodosOsModulos(t, client)[FonteAtendimento]
	antesMb := contagemDeTodosOsModulos(t, client)[FonteMembros]

	fonteLida := fonteAlmocoSimples(t, "+15145550011", "So Almoco")
	if _, err := executarSimples(t, client, FonteAlmoco, fonteLida, nil); err != nil {
		t.Fatalf("Executar: %v", err)
	}

	depois := contagemDeTodosOsModulos(t, client)
	if depois[FonteAtendimento]["agendamentos"] != antesAt["agendamentos"] {
		t.Errorf("atendimento foi tocado: antes %+v, depois %+v", antesAt, depois[FonteAtendimento])
	}
	if depois[FonteMembros]["membros"] != antesMb["membros"] {
		t.Errorf("membros foi tocado: antes %+v, depois %+v", antesMb, depois[FonteMembros])
	}
}

// TestIntegration_Executar_RecargaNaoDuplicaPessoas prova a idempotência de
// identidade fim a fim: Membros, depois Almoço (liga + preenche contato),
// depois Almoço de NOVO com a mesma linha → contagem de pessoas estável na
// segunda carga de Almoço.
func TestIntegration_Executar_RecargaNaoDuplicaPessoas(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparTudoParaIntegracao(t, client)

	telefone, nome := "+15145550021", "Fulana Recarga"

	if _, err := executarSimples(t, client, FonteMembros, fonteMembrosSimples(t, telefone, nome, "recarga@example.test"), nil); err != nil {
		t.Fatalf("Executar membros: %v", err)
	}
	ctx := context.Background()
	pessoasAntes, err := client.Collection(pessoas.Collection).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listando pessoas: %v", err)
	}

	if _, err := executarSimples(t, client, FonteAlmoco, fonteAlmocoSimples(t, telefone, nome), nil); err != nil {
		t.Fatalf("Executar almoco (1ª carga): %v", err)
	}
	pessoasApos1, err := client.Collection(pessoas.Collection).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listando pessoas: %v", err)
	}
	if len(pessoasApos1) != len(pessoasAntes) {
		t.Fatalf("1ª carga de almoco deveria LIGAR à pessoa de Membros, não criar nova: antes %d, depois %d", len(pessoasAntes), len(pessoasApos1))
	}

	if _, err := executarSimples(t, client, FonteAlmoco, fonteAlmocoSimples(t, telefone, nome), nil); err != nil {
		t.Fatalf("Executar almoco (2ª carga): %v", err)
	}
	pessoasApos2, err := client.Collection(pessoas.Collection).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listando pessoas: %v", err)
	}
	if len(pessoasApos2) != len(pessoasApos1) {
		t.Fatalf("recarga de almoco não deveria criar pessoa nova: %d antes, %d depois", len(pessoasApos1), len(pessoasApos2))
	}
}

// TestIntegration_Conferencia_CatalogoMudouRecusa prova a Barreira 3b
// (Architect.md §D7): ensaiar, mudar o catálogo por fora (CreatePessoa
// direto pelo service), e a execução real recusa nomeando "catálogo
// mudou".
func TestIntegration_Conferencia_CatalogoMudouRecusa(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparTudoParaIntegracao(t, client)

	fonteLida := fonteAlmocoSimples(t, "+15145550031", "Fulana Conferencia")
	token := abrirTokenDeTeste(t)

	relEnsaio, err := Executar(context.Background(), client, token, OpcoesExecucao{
		Fonte: FonteAlmoco, Simular: true, PoliticaColetiva: carga.Suspender,
	}, fonteLida)
	if err != nil {
		t.Fatalf("Executar (ensaio): %v", err)
	}
	if relEnsaio.Conferencia == nil {
		t.Fatal("ensaio deveria produzir uma Conferencia")
	}
	conf := *relEnsaio.Conferencia

	pessoasSvc := pessoas.NewService(client)
	pr := pessoas.Principal{PessoaID: "ator-teste", Nome: "Ator de Teste", Roles: map[string]string{"gestao": "admin"}}
	if _, err := pessoasSvc.CreatePessoa(context.Background(), pr, pessoas.CreatePessoaPayload{Name: "Mudou o catálogo"}); err != nil {
		t.Fatalf("CreatePessoa: %v", err)
	}

	_, err = executarSimples(t, client, FonteAlmoco, fonteLida, func(o *OpcoesExecucao) { o.Conferencia = &conf })
	if err == nil {
		t.Fatal("esperava recusa: catálogo mudou desde o ensaio")
	}
	if !strings.Contains(err.Error(), "catálogo") {
		t.Errorf("erro deveria nomear o catálogo, veio: %v", err)
	}
}

// TestIntegration_Decisoes_AprovacaoLigaERecusaSepara prova §D6/Q-B: um
// item de conferência aprovado LIGA (zero pessoa nova para ele), um
// recusado cria pessoa nova e nunca é re-registrado. A recarga da mesma
// fonte SEM --conferido religa ao mesmo alvo (Q-B: a procedência da carga
// anterior já contém a aprovada).
func TestIntegration_Decisoes_AprovacaoLigaERecusaSepara(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparTudoParaIntegracao(t, client)
	ctx := context.Background()

	// DUAS existentes prévias com o MESMO nome, criadas fora da carga —
	// "Maria Silva" (Etapa B, Architect.md §D5: "duas existentes com o
	// mesmo nome e linha sem telefone → ambíguo, 2 itens"; com UMA só
	// existente a Regra 2 LIGARIA direto, sem gerar item nenhum).
	pessoasSvc := pessoas.NewService(client)
	pr := pessoas.Principal{PessoaID: "ator-teste", Nome: "Ator de Teste", Roles: map[string]string{"gestao": "admin"}}
	c1, err := pessoasSvc.CreatePessoa(ctx, pr, pessoas.CreatePessoaPayload{Name: "Maria Silva"})
	if err != nil {
		t.Fatalf("CreatePessoa c1: %v", err)
	}
	if _, err := pessoasSvc.CreatePessoa(ctx, pr, pessoas.CreatePessoaPayload{Name: "Maria Silva"}); err != nil {
		t.Fatalf("CreatePessoa c2: %v", err)
	}

	// A carga traz "Maria Silva" sem telefone — ambígua contra as DUAS
	// existentes (Regra 2), gera 2 itens de conferência (g↔c1, g↔c2).
	fonteLida := fonteAlmocoSimples(t, "", "Maria Silva")
	token := abrirTokenDeTeste(t)

	relEnsaio, err := Executar(context.Background(), client, token, OpcoesExecucao{
		Fonte: FonteAlmoco, Simular: true, PoliticaColetiva: carga.Suspender,
	}, fonteLida)
	if err != nil {
		t.Fatalf("Executar (ensaio): %v", err)
	}
	conf := *relEnsaio.Conferencia
	if len(conf.Itens) != 2 {
		t.Fatalf("esperava 2 itens de conferência (Maria Silva ambígua contra 2 existentes), veio %d: %+v", len(conf.Itens), conf.Itens)
	}
	// Aprova só o item que liga a c1; o outro fica pendente (nunca é
	// registrado, porque o componente já terminou em c1 por transitividade
	// — Architect.md §D6 passo 3: "par cujos lados terminaram na mesma
	// pessoa some").
	idxAprovado := -1
	for i, it := range conf.Itens {
		if it.LadoB.PessoaID == c1.ID {
			idxAprovado = i
		}
	}
	if idxAprovado == -1 {
		t.Fatalf("nenhum item de conferência aponta para c1 (%q): %+v", c1.ID, conf.Itens)
	}
	conf.Itens[idxAprovado].Decisao = "aprovar"

	rel, err := executarSimples(t, client, FonteAlmoco, fonteLida, func(o *OpcoesExecucao) { o.Conferencia = &conf })
	if err != nil {
		t.Fatalf("Executar: %v", err)
	}
	if rel.PessoasStats.Criadas != 0 || rel.PessoasStats.Ligadas != 1 {
		t.Errorf("aprovação deveria ligar (0 criadas, 1 ligada), veio %+v", rel.PessoasStats)
	}
	if len(rel.Pessoas) != 1 || rel.Pessoas[0].PessoaID != c1.ID {
		t.Errorf("deveria ter ligado a c1 (%q), veio %+v", c1.ID, rel.Pessoas)
	}

	// Q-B: recarga da mesma fonte, sem --conferido (tudo pendente) — o
	// desempate por procedência liga de novo à MESMA existente (c1), sem
	// perguntar de novo e sem pessoa nova.
	rel2, err := executarSimples(t, client, FonteAlmoco, fonteAlmocoSimples(t, "", "Maria Silva"), nil)
	if err != nil {
		t.Fatalf("Executar (recarga sem --conferido): %v", err)
	}
	if rel2.PessoasStats.Criadas != 0 {
		t.Errorf("Q-B: recarga deveria ligar de novo (0 criadas), veio %d", rel2.PessoasStats.Criadas)
	}
	if len(rel2.Pessoas) != 1 || rel2.Pessoas[0].PessoaID != c1.ID {
		t.Errorf("recarga deveria ligar à MESMA existente c1 (%q), veio %+v", c1.ID, rel2.Pessoas)
	}
}

// TestIntegration_Procedencia_GravadaAntesDosRegistros prova o Passo 11b
// (Architect.md §D9/§D5, harden R1-W1): a procedência já está gravada e
// ultimaCarga_<fonte> já aponta para a execução ANTES dos registros do
// módulo — verificado diretamente via GravarProcedencia (mesma primitiva
// que Executar chama no passo 11b), sem precisar reproduzir uma queda no
// meio do passo 12 (que exigiria injeção de falha dentro de um executor de
// produção). A recarga seguinte (com --assumir-trava) desempata pela
// procedência gravada e não cria pessoa nova.
func TestIntegration_Procedencia_GravadaAntesDosRegistros(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparTudoParaIntegracao(t, client)
	ctx := context.Background()

	execucaoCaidaID, err := AdquirirTrava(ctx, client, FonteAlmoco, "emulador")
	if err != nil {
		t.Fatalf("AdquirirTrava: %v", err)
	}
	if err := MarcarEscritaIniciada(ctx, client, execucaoCaidaID); err != nil {
		t.Fatalf("MarcarEscritaIniciada: %v", err)
	}
	pessoasSvc := pessoas.NewService(client)
	pr := pessoas.Principal{PessoaID: "ator-teste", Nome: "Ator de Teste", Roles: map[string]string{"gestao": "admin"}}
	criada, err := pessoasSvc.CreatePessoa(ctx, pr, pessoas.CreatePessoaPayload{Name: "Sobrevivente Da Queda"})
	if err != nil {
		t.Fatalf("CreatePessoa: %v", err)
	}
	// Passo 11b: grava a procedência ANTES de qualquer registro do módulo
	// — a execução "cai" logo depois (nenhum registro é escrito), mas a
	// trava fica presa (escritaIniciada=true, ninguém liberou).
	if err := GravarProcedencia(ctx, client, execucaoCaidaID, FonteAlmoco, ProcedenciaCarga{SemTelefone: []string{criada.ID}}); err != nil {
		t.Fatalf("GravarProcedencia: %v", err)
	}

	ultimaCarga, err := carregarUltimaCarga(ctx, client, FonteAlmoco)
	if err != nil {
		t.Fatalf("carregarUltimaCarga: %v", err)
	}
	if ultimaCarga.ExecucaoID != execucaoCaidaID || len(ultimaCarga.SemTelefone) != 1 || ultimaCarga.SemTelefone[0] != criada.ID {
		t.Fatalf("procedência não ficou visível para a próxima carga: %+v", ultimaCarga)
	}

	// Recarga assume a trava presa e desempata pela procedência gravada —
	// mesmo nome, sem telefone, ambíguo contra a única existente
	// (regra 2) → o desempate liga direto, sem pessoa nova.
	rel, err := executarSimples(t, client, FonteAlmoco, fonteAlmocoSimples(t, "", "Sobrevivente Da Queda"),
		func(o *OpcoesExecucao) { o.AssumirTrava = execucaoCaidaID })
	if err != nil {
		t.Fatalf("Executar (assumindo a trava): %v", err)
	}
	if rel.PessoasStats.Criadas != 0 {
		t.Errorf("desempate por procedência deveria ligar (0 criadas), veio %d", rel.PessoasStats.Criadas)
	}
	if rel.AssumiuDe != execucaoCaidaID {
		t.Errorf("AssumiuDe = %q, esperava %q", rel.AssumiuDe, execucaoCaidaID)
	}

	execCaidaSnap, err := client.Collection(collectionImportacoes).Doc(execucaoCaidaID).Get(ctx)
	if err != nil {
		t.Fatalf("lendo execução caída: %v", err)
	}
	if execCaidaSnap.Data()["status"] != "interrompida" {
		t.Errorf("status da execução caída = %v, esperava interrompida (escritaIniciada era true)", execCaidaSnap.Data()["status"])
	}
}

// TestIntegration_Executar_AF_SlotComTresOuMais_SemRecusaNemAvisoDeOcupacao
// prova AD-072: BR-AF-AGD-003 deixou de ser barreira na importação — 4
// agendamentos no mesmo (date, slot) gravam todos, sem Recusa e sem Aviso de
// ocupação. O único Aviso é o do horário ausente (AD-055), sem o trecho do
// limite.
func TestIntegration_Executar_AF_SlotComTresOuMais_SemRecusaNemAvisoDeOcupacao(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	limparTudoParaIntegracao(t, client)

	snap := snapshotDeCelulas(t, []string{"AF 2026", "Passe 2026"}, map[string]map[string]string{
		"AF 2026": mesclarCelulas(celulasAFMinimas, [][2]string{
			{"B3", "Pessoa Slot Um"}, {"C3", "+15145550101"}, {"D3", "2026-06-24"}, {"E3", "6:10 PM - 6:35 PM"},
			{"B4", "Pessoa Slot Dois"}, {"C4", "+15145550102"}, {"D4", "2026-06-24"}, {"E4", "6:10 PM - 6:35 PM"},
			{"B5", "Pessoa Slot Tres"}, {"C5", "+15145550103"}, {"D5", "2026-06-24"}, {"E5", "6:10 PM - 6:35 PM"},
			{"B6", "Pessoa Slot Quatro"}, {"C6", "+15145550104"}, {"D6", "2026-06-24"},
		}),
		"Passe 2026": celulasPasseMinimas,
	})
	fonteLida := FonteLida{Planilha: snap, PlanilhaID: "fixture-atendimento", Hash: snap.Hash(), LidoEm: time.Now().UTC()}

	rel, err := executarSimples(t, client, FonteAtendimento, fonteLida, nil)
	if err != nil {
		t.Fatalf("Executar: %v", err)
	}
	if rel.Status != "concluida" {
		t.Fatalf("Status = %q, esperava concluida", rel.Status)
	}
	if rel.Contagens["agendamentos"] != 4 {
		t.Errorf("Contagens[agendamentos] = %d, esperava 4", rel.Contagens["agendamentos"])
	}
	for _, r := range rel.Recusas {
		if r.BR == "BR-AF-AGD-003" {
			t.Errorf("Recusa BR-AF-AGD-003 inesperada: %+v", r)
		}
	}
	semHorario := 0
	for _, a := range rel.Avisos {
		if strings.Contains(a, "limite") {
			t.Errorf("Aviso menciona limite: %q", a)
		}
		if strings.Contains(a, "sem horário reconhecível") {
			semHorario++
			if !strings.HasSuffix(a, "linha 6: sem horário reconhecível — slot 18:10 atribuído (AD-055)") {
				t.Errorf("Aviso de horário ausente com texto inesperado: %q", a)
			}
		}
	}
	if semHorario != 1 {
		t.Errorf("avisos de horário ausente = %d, esperava exatamente 1 (%v)", semHorario, rel.Avisos)
	}

	docs, err := client.Collection("agendamentos").Documents(context.Background()).GetAll()
	if err != nil {
		t.Fatalf("lendo agendamentos: %v", err)
	}
	if len(docs) != 4 {
		t.Fatalf("agendamentos gravados = %d, esperava 4", len(docs))
	}
	for _, d := range docs {
		if slot, _ := d.Data()["slot"].(string); slot != "18:10" {
			t.Errorf("doc %s slot = %q, esperava 18:10", d.Ref.ID, slot)
		}
	}
}
