package importacao

import (
	"strings"
	"testing"
)

// TestRenderizar_SecoesNovasDoPasso18 prova que as seções novas de §D12
// (Architect.md) aparecem no Markdown — Fonte, Apagados, Pessoas
// (criadas/ligadas), Contatos, Decisões da conferência — e que os valores
// preenchidos aparecem no texto (não só o título da seção).
func TestRenderizar_SecoesNovasDoPasso18(t *testing.T) {
	rel := NovoRelatorio("producao", false)
	rel.Fonte = "almoco"
	rel.Status = "concluida"
	rel.Apagados = map[string]int{"eventos": 5, "reservas": 431}
	rel.PessoasStats = EstatisticasPessoas{
		Criadas: 41, Ligadas: 212, ContatosPreenchidos: 30, ContatosNaoPreenchidos: 12, ContatosDivergentes: 2,
	}
	rel.CandidatosDecisao = EstatisticasCandidatos{
		Aprovados: 3, Recusados: 1, Pendentes: 2,
		Registrados: []CandidatoRegistrado{{A: "pessoa-a", B: "pessoa-b", Motivo: "mesmo nome, telefones distintos"}},
	}

	md := rel.Renderizar()

	secoes := []string{
		"## Apagados (reset do módulo)",
		"## Pessoas (criadas/ligadas)",
		"## Contatos",
		"## Decisões da conferência",
	}
	for _, s := range secoes {
		if !strings.Contains(md, s) {
			t.Errorf("Renderizar() deveria conter a seção %q", s)
		}
	}

	valores := []string{
		"Fonte: `almoco`", "Status: `concluida`",
		"eventos`: 5", "reservas`: 431",
		"Criadas: 41", "Ligadas a existentes: 212",
		"Preenchidos: 30", "Não preenchidos (já tinham contato): 12", "Divergentes (contato existente diferente do da planilha, mantido): 2",
		"Aprovadas: 3", "Recusadas: 1", "Pendentes: 2",
		"pessoaId=pessoa-a ↔ pessoaId=pessoa-b — mesmo nome, telefones distintos",
	}
	for _, v := range valores {
		if !strings.Contains(md, v) {
			t.Errorf("Renderizar() deveria conter %q, veio:\n%s", v, md)
		}
	}
}

// TestRenderizar_SemDadosNovos_SecoesVaziasNaoQuebram prova que um
// Relatorio sem os campos novos preenchidos (o caso de hoje, testes dos
// executores Passos 15-17) ainda renderiza sem pânico, com as seções
// vazias mostrando "(nenhum...)" em vez de lista quebrada.
func TestRenderizar_SemDadosNovos_SecoesVaziasNaoQuebram(t *testing.T) {
	rel := NovoRelatorio("emulador", true)
	md := rel.Renderizar()
	if !strings.Contains(md, "## Apagados (reset do módulo)") {
		t.Error("seção Apagados ausente")
	}
	if !strings.Contains(md, "(nenhum — simulação ou primeira carga da fonte)") {
		t.Error("Apagados vazio deveria mostrar a mensagem de vazio")
	}
	if !strings.Contains(md, "Candidatos a mesclagem registrados: (nenhum)") {
		t.Error("Decisões da conferência sem registrados deveria mostrar (nenhum)")
	}
	if strings.Contains(md, "Fonte:") {
		t.Error("Fonte vazia não deveria renderizar a linha")
	}
}
