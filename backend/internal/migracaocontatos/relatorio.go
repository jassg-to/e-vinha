package migracaocontatos

import (
	"fmt"
	"sort"
	"strings"
)

// Relatorio acumula o resultado do plano (simulação) ou da execução. Guarda
// SÓ contagens e ids de documento — nunca o valor do contato/telefone: telefone
// é dado pessoal, o repositório é aberto e a saída pode ir parar em log ou
// chat (Architect D9, R1-N4). Não há campo de valor aqui de propósito: o tipo
// não tem onde guardar um telefone.
type Relatorio struct {
	Pessoas SecaoRelatorio
	Membros SecaoRelatorio
	// Ator descreve, em texto fixo, o estado da Pessoa-ator da migração lido
	// sem escrita (simulação) ou o id usado (execução).
	Ator string
}

// SecaoRelatorio é a contagem de uma coleção (pessoas ou membros).
type SecaoRelatorio struct {
	Total              int // documentos lidos
	Vazios             int
	Tombstones         int
	JaNormalizados     int // telefone canonizável já em E.164 e chaves em dia
	ANormalizar        int
	ExplicitosMais     int // a normalizar, texto já tinha "+"
	InferidosMais1     int
	InferidosMais55    int
	ChavesACorrigir    int // só chaves (sem audit)
	TelefoneNaoCanon   int
	NaoTelefone        int
	Falhas             int
	IDsInferidos       []string // a normalizar com país INFERIDO — conferir antes de aplicar
	IDsNaoCanonizaveis []string
	IDsFalha           []string
}

func (s *SecaoRelatorio) adicionar(id string, acao Acao, cat Categoria, origem Origem) {
	s.Total++
	switch cat {
	case CategoriaVazio:
		s.Vazios++
	case CategoriaTombstone:
		s.Tombstones++
	case CategoriaTelefoneNaoCanon:
		s.TelefoneNaoCanon++
		s.IDsNaoCanonizaveis = append(s.IDsNaoCanonizaveis, id)
	case CategoriaNaoTelefone:
		s.NaoTelefone++
	}
	switch acao {
	case AcaoNormalizarContato:
		s.ANormalizar++
		switch origem {
		case OrigemExplicito:
			s.ExplicitosMais++
		case OrigemInferidoMais1:
			s.InferidosMais1++
			s.IDsInferidos = append(s.IDsInferidos, id)
		case OrigemInferidoMais55:
			s.InferidosMais55++
			s.IDsInferidos = append(s.IDsInferidos, id)
		}
	case AcaoSoChaves:
		s.ChavesACorrigir++
	case AcaoNada:
		if cat == CategoriaTelefone {
			s.JaNormalizados++
		}
	}
}

// AdicionarPessoa registra o plano de uma Pessoa.
func (r *Relatorio) AdicionarPessoa(id string, p PlanoPessoa) {
	r.Pessoas.adicionar(id, p.Acao, p.Categoria, p.Origem)
}

// AdicionarMembro registra o plano de um Membro.
func (r *Relatorio) AdicionarMembro(id string, p PlanoMembro) {
	r.Membros.adicionar(id, p.Acao, p.Categoria, p.Origem)
}

// AdicionarFalha registra um documento cuja transação falhou.
func (r *Relatorio) AdicionarFalha(colecao, id string) {
	s := &r.Pessoas
	if colecao == "membros" {
		s = &r.Membros
	}
	s.Falhas++
	s.IDsFalha = append(s.IDsFalha, id)
}

func idsOrdenados(ids []string) string {
	c := append([]string(nil), ids...)
	sort.Strings(c)
	return strings.Join(c, ", ")
}

func (s SecaoRelatorio) texto(titulo string, aplicado bool) string {
	var b strings.Builder
	verbo := "a normalizar"
	if aplicado {
		verbo = "normalizados"
	}
	fmt.Fprintf(&b, "%s: %d documentos lidos\n", titulo, s.Total)
	fmt.Fprintf(&b, "  já normalizados:            %d\n", s.JaNormalizados)
	fmt.Fprintf(&b, "  %-27s %d\n", verbo+":", s.ANormalizar)
	fmt.Fprintf(&b, "    com + explícito:          %d\n", s.ExplicitosMais)
	fmt.Fprintf(&b, "    país inferido +1:         %d\n", s.InferidosMais1)
	fmt.Fprintf(&b, "    país inferido +55:        %d\n", s.InferidosMais55)
	fmt.Fprintf(&b, "  chaves a corrigir (sem audit): %d\n", s.ChavesACorrigir)
	fmt.Fprintf(&b, "  telefone não canonizável:   %d\n", s.TelefoneNaoCanon)
	fmt.Fprintf(&b, "  não é telefone:             %d\n", s.NaoTelefone)
	fmt.Fprintf(&b, "  vazios:                     %d\n", s.Vazios)
	fmt.Fprintf(&b, "  tombstones (ignoradas):     %d\n", s.Tombstones)
	if s.Falhas > 0 {
		fmt.Fprintf(&b, "  FALHAS:                     %d (ids: %s)\n", s.Falhas, idsOrdenados(s.IDsFalha))
	}
	if len(s.IDsInferidos) > 0 {
		fmt.Fprintf(&b, "  ids com país inferido (conferir): %s\n", idsOrdenados(s.IDsInferidos))
	}
	if len(s.IDsNaoCanonizaveis) > 0 {
		fmt.Fprintf(&b, "  ids de telefone não canonizável: %s\n", idsOrdenados(s.IDsNaoCanonizaveis))
	}
	return b.String()
}

// Texto monta o relatório em pt-BR. `aplicado` troca "a normalizar" por
// "normalizados" e o cabeçalho de simulação por o de execução.
func (r Relatorio) Texto(aplicado bool) string {
	var b strings.Builder
	if aplicado {
		b.WriteString("=== Migração de contatos — APLICADA ===\n")
	} else {
		b.WriteString("=== Migração de contatos — SIMULAÇÃO (nada foi gravado) ===\n")
	}
	if r.Ator != "" {
		fmt.Fprintf(&b, "Ator do audit: %s\n", r.Ator)
	}
	b.WriteString(r.Pessoas.texto("Pessoas", aplicado))
	b.WriteString(r.Membros.texto("Membros", aplicado))
	return b.String()
}
