package importacao

import (
	"context"
	"reflect"
	"testing"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// semprePermiteReset é um VerificarPosseNaTransacao que nunca recusa — para
// os testes que não exercitam a perda de posse (Architect.md §D3, "os
// testes sem trava passam um verificador injetado").
func semprePermiteReset(tx *firestore.Transaction) error { return nil }

// todasAsColecoesDoReset lista, para limpeza de teste, todas as coleções de
// topo que resetarModulo pode tocar (todos os descritores) mais
// pessoas/users/audit — não usa Delete recursivo do CLI do firebase porque
// os testes rodam contra o emulador compartilhado (testing.md §3).
func todasAsColecoesDoReset() []string {
	nomes := map[string]bool{pessoas.Collection: true, "users": true, "audit": true}
	for _, descs := range DescritoresPorFonte {
		for _, d := range descs {
			if !d.CollectionGroup {
				nomes[d.Colecao] = true
			}
		}
	}
	out := make([]string, 0, len(nomes))
	for n := range nomes {
		out = append(out, n)
	}
	return out
}

func limparParaReset(t *testing.T, client *firestore.Client) {
	t.Helper()
	ctx := context.Background()
	for _, col := range todasAsColecoesDoReset() {
		clearImportacaoCollections1(t, client, col)
	}
	// subcoleções (reservas/produtos/compras) via collection group, porque a
	// travessia por pai não pegaria órfãs deixadas por um teste anterior.
	for _, nome := range []string{almoco.ReservasSubcollection, almoco.ProdutosSubcollection, almoco.ComprasSubcollection} {
		snaps, err := client.CollectionGroup(nome).Documents(ctx).GetAll()
		if err != nil {
			t.Fatalf("limpando collection group %s: %v", nome, err)
		}
		for _, s := range snaps {
			s.Ref.Delete(ctx)
		}
	}
}

func clearImportacaoCollections1(t *testing.T, client *firestore.Client, col string) {
	t.Helper()
	ctx := context.Background()
	snaps, err := client.Collection(col).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("limpando %s: %v", col, err)
	}
	for _, s := range snaps {
		s.Ref.Delete(ctx)
	}
}

func contarColecao(t *testing.T, client *firestore.Client, col string) int {
	t.Helper()
	snaps, err := client.Collection(col).Documents(context.Background()).GetAll()
	if err != nil {
		t.Fatalf("contando %s: %v", col, err)
	}
	return len(snaps)
}

func contarDescritor(t *testing.T, client *firestore.Client, d DescritorColecao) int {
	t.Helper()
	ctx := context.Background()
	var snaps []*firestore.DocumentSnapshot
	var err error
	if d.CollectionGroup {
		snaps, err = client.CollectionGroup(d.Colecao).Documents(ctx).GetAll()
	} else {
		snaps, err = client.Collection(d.Colecao).Documents(ctx).GetAll()
	}
	if err != nil {
		t.Fatalf("contando %s: %v", d.Colecao, err)
	}
	return len(snaps)
}

// contagemDeTodosOsModulos devolve, para cada fonte, a contagem de cada
// descritor — usado para provar "PorFonte_NaoTocaOutroModulo" (comparação
// antes/depois de resetar só uma fonte).
func contagemDeTodosOsModulos(t *testing.T, client *firestore.Client) map[Fonte]map[string]int {
	t.Helper()
	out := map[Fonte]map[string]int{}
	for fonte, descs := range DescritoresPorFonte {
		out[fonte] = map[string]int{}
		for _, d := range descs {
			out[fonte][d.Colecao] = contarDescritor(t, client, d)
		}
	}
	return out
}

// seedModuloAlmoco semeia N eventos com 1 reserva + 1 produto cada, sob
// eventos/{id} reais.
func seedModuloAlmoco(t *testing.T, client *firestore.Client, nEventos int) {
	t.Helper()
	ctx := context.Background()
	for i := 0; i < nEventos; i++ {
		evRef := client.Collection("eventos").NewDoc()
		if _, err := evRef.Set(ctx, map[string]interface{}{"date": "2026-01-01"}); err != nil {
			t.Fatalf("seed evento: %v", err)
		}
		if _, err := evRef.Collection("reservas").NewDoc().Set(ctx, map[string]interface{}{"pessoaId": "x"}); err != nil {
			t.Fatalf("seed reserva: %v", err)
		}
		if _, err := evRef.Collection("produtos").NewDoc().Set(ctx, map[string]interface{}{"name": "Doce"}); err != nil {
			t.Fatalf("seed produto: %v", err)
		}
		if _, err := evRef.Collection("compras").NewDoc().Set(ctx, map[string]interface{}{"descricao": "Farinha", "valor": 1200}); err != nil {
			t.Fatalf("seed compra: %v", err)
		}
	}
}

func seedModuloAtendimento(t *testing.T, client *firestore.Client, n int) {
	t.Helper()
	ctx := context.Background()
	for i := 0; i < n; i++ {
		for _, col := range []string{"agendamentos", "passes", "prescricoes", "inscricoesServicoMensal", "servicosMensais"} {
			if _, err := client.Collection(col).NewDoc().Set(ctx, map[string]interface{}{"seed": true}); err != nil {
				t.Fatalf("seed %s: %v", col, err)
			}
		}
	}
}

func seedModuloMembros(t *testing.T, client *firestore.Client, n int) {
	t.Helper()
	ctx := context.Background()
	for i := 0; i < n; i++ {
		if _, err := client.Collection("membros").NewDoc().Set(ctx, map[string]interface{}{"pessoaId": "x"}); err != nil {
			t.Fatalf("seed membro: %v", err)
		}
	}
}

func seedTodosOsModulos(t *testing.T, client *firestore.Client) {
	t.Helper()
	seedModuloAlmoco(t, client, 2)
	seedModuloAtendimento(t, client, 2)
	seedModuloMembros(t, client, 2)
	ctx := context.Background()
	if _, err := client.Collection(pessoas.Collection).NewDoc().Set(ctx, map[string]interface{}{"name": "Seed"}); err != nil {
		t.Fatalf("seed pessoa: %v", err)
	}
	if _, err := client.Collection("users").NewDoc().Set(ctx, map[string]interface{}{"uid": "seed"}); err != nil {
		t.Fatalf("seed user: %v", err)
	}
}

func atorDeTeste() pessoas.Principal {
	return pessoas.Principal{PessoaID: "ator-teste", Nome: "Ator de Teste", Roles: map[string]string{"gestao": "admin"}}
}

// TestIntegration_Reset_ApagaSoOModuloComAuditPorDocumento é o Passo 11
// (Architect.md §D3): resetar UMA fonte apaga só o módulo dela — nº de
// audits novos == nº de documentos apagados; pessoas/users/audit e os
// OUTROS módulos ficam intactos (comparação de contagem).
func TestIntegration_Reset_ApagaSoOModuloComAuditPorDocumento(t *testing.T) {
	for _, fonte := range FontesValidas {
		fonte := fonte
		t.Run(string(fonte), func(t *testing.T) {
			client := newImportacaoTestClient(t)
			defer client.Close()
			ctx := context.Background()
			limparParaReset(t, client)
			seedTodosOsModulos(t, client)

			antes := contagemDeTodosOsModulos(t, client)
			auditAntes := contarColecao(t, client, "audit")
			pessoasAntes := contarColecao(t, client, pessoas.Collection)
			usersAntes := contarColecao(t, client, "users")

			contagem, err := resetarModulo(ctx, client, atorDeTeste(), "exec-teste", fonte, semprePermiteReset)
			if err != nil {
				t.Fatalf("resetarModulo: %v", err)
			}

			for _, d := range DescritoresPorFonte[fonte] {
				if n := contarDescritor(t, client, d); n != 0 {
					t.Errorf("%s: coleção %q ainda tem %d documentos após reset", fonte, d.Colecao, n)
				}
			}

			totalApagado := 0
			for _, n := range contagem {
				totalApagado += n
			}
			auditDepois := contarColecao(t, client, "audit")
			if auditDepois-auditAntes != totalApagado {
				t.Errorf("audits novos = %d, esperava %d (1 por documento apagado)", auditDepois-auditAntes, totalApagado)
			}

			if contarColecao(t, client, pessoas.Collection) != pessoasAntes {
				t.Error("pessoas foi tocado pelo reset")
			}
			if contarColecao(t, client, "users") != usersAntes {
				t.Error("users foi tocado pelo reset")
			}

			depois := contagemDeTodosOsModulos(t, client)
			for outraFonte, contagensAntes := range antes {
				if outraFonte == fonte {
					continue
				}
				if !reflect.DeepEqual(contagensAntes, depois[outraFonte]) {
					t.Errorf("fonte %s foi tocada ao resetar %s: antes %+v, depois %+v", outraFonte, fonte, contagensAntes, depois[outraFonte])
				}
			}
		})
	}
}

// TestIntegration_Reset_PerdaDePosseAbortaSemApagarOLote prova o harden
// R1-W4: a posse é verificada DENTRO de cada lote — trocar o dono antes do
// 2º lote faz a transação daquele lote abortar SEM apagar nenhum documento
// dele (o 1º lote já commitado permanece apagado).
func TestIntegration_Reset_PerdaDePosseAbortaSemApagarOLote(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	ctx := context.Background()
	limparParaReset(t, client)

	// > 1 lote: 250 membros (tamanhoLoteReset=200) força 2 transações.
	seedModuloMembros(t, client, 250)

	chamadas := 0
	verificar := func(tx *firestore.Transaction) error {
		chamadas++
		if chamadas >= 2 {
			return errFimDePosseParaTeste
		}
		return nil
	}

	_, err := resetarModulo(ctx, client, atorDeTeste(), "exec-teste", FonteMembros, verificar)
	if err == nil {
		t.Fatal("esperava erro no 2º lote (posse perdida)")
	}

	restantes := contarColecao(t, client, "membros")
	if restantes != 50 {
		t.Fatalf("esperava exatamente 50 membros restantes (250 - 200 do 1º lote), veio %d", restantes)
	}
}

var errFimDePosseParaTeste = &erroPosseFake{}

type erroPosseFake struct{}

func (e *erroPosseFake) Error() string { return "posse perdida (fake de teste)" }

// TestIntegration_Reset_PegaSubdocumentoOrfao prova que o collection group
// (Architect.md §D3, harden R1-W5) apaga uma reserva semeada sob um
// eventos/{id} que NUNCA existiu (órfã por construção) — a travessia por
// pai jamais a encontraria.
func TestIntegration_Reset_PegaSubdocumentoOrfao(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	ctx := context.Background()
	limparParaReset(t, client)

	eventoFantasma := client.Collection("eventos").Doc("nunca-existiu-de-verdade")
	if _, err := eventoFantasma.Collection("reservas").NewDoc().Set(ctx, map[string]interface{}{"pessoaId": "orfao"}); err != nil {
		t.Fatalf("seed reserva órfã: %v", err)
	}
	// Confirma a premissa: o documento PAI de fato não existe.
	if snap, _ := eventoFantasma.Get(ctx); snap != nil && snap.Exists() {
		t.Fatal("sanity check falhou: o evento fantasma não deveria existir")
	}

	contagem, err := resetarModulo(ctx, client, atorDeTeste(), "exec-teste", FonteAlmoco, semprePermiteReset)
	if err != nil {
		t.Fatalf("resetarModulo: %v", err)
	}
	if contagem["reservas"] != 1 {
		t.Fatalf("contagem['reservas'] = %d, esperava 1 (a reserva órfã)", contagem["reservas"])
	}

	restantes, err := client.CollectionGroup("reservas").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("verificando reservas restantes: %v", err)
	}
	if len(restantes) != 0 {
		t.Fatalf("esperava 0 reservas restantes (inclusive a órfã), veio %d", len(restantes))
	}
}
