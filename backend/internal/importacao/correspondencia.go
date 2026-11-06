package importacao

import (
	"sort"
	"strings"
)

// ProcedenciaCarga é a lista de pessoas finais da última carga de UMA fonte
// — criadas, ligadas pela escada, pelo desempate ou por aprovação da dona
// (Architect.md §D5, Q-B) — separada por estado de telefone do grupo.
// ExecucaoID é o id apontado por importacaoControle/ultimaCarga_<fonte>;
// "" quando não há carga anterior (bootstrap).
type ProcedenciaCarga struct {
	ExecucaoID  string
	ComTelefone []string // pessoaId, na ordem em que foram gravados
	SemTelefone []string
}

// ParCandidato é um par (grupo desta carga, pessoa existente) que ainda
// precisa de decisão humana — cada um vira um ItemConferencia no Plano
// (Passo 10).
type ParCandidato struct {
	PessoaID string
	Motivo   string
}

// Correspondencia é a saída da Etapa B (Architect.md §D5), por grupo (mesmo
// índice de `grupos`, a entrada de Corresponder).
type Correspondencia struct {
	// LigacaoAuto[i]: pessoaId existente que o grupo i liga automaticamente
	// — por regra 1, regra 2, ou pelo desempate de procedência (que TAMBÉM
	// é uma ligação automática, só que resolvida pelo histórico em vez da
	// escada pura). "" quando o grupo não ligou a ninguém (vira pessoa
	// nova no Plano).
	LigacaoAuto []string
	// Pendentes[i]: pares (existente, motivo) que ainda precisam de decisão
	// da dona — os membros de um ramo ambíguo que o desempate NÃO escolheu
	// (Architect.md §D5, "os demais pares continuam gerando itens
	// pendentes"), mais os achados por heurística contra o catálogo (que
	// nunca têm desempate — o grupo sempre vira pessoa nova).
	Pendentes [][]ParCandidato
}

// motivoTelefoneMaisDeUma e motivoMesmoNomeMaisDeUma/motivoTelefonesDistintos
// são os textos pt-BR de motivo — conjunto fechado da Etapa B (Architect.md
// §D5), consumidos pelo Plano (Passo 10) para nomear ItemConferencia.
const (
	MotivoCorrespTelefoneMaisDeUma  = "telefone de mais de uma pessoa existente"
	MotivoCorrespMesmoNomeMaisDeUma = "mesmo nome de mais de uma pessoa existente"
	MotivoCorrespTelefonesDistintos = "mesmo nome, telefones distintos"
	MotivoCorrespPrefixo            = "nome prefixo do outro"
	MotivoCorrespPrimeiroUltimoTok  = "primeiro e último token iguais"
)

// candidatoEhRegra3Interna reconhece um CandidatoMesclagem produzido pela
// REGRA 3 da Etapa A (identidade.go) — o único motivo que NÃO é um dos dois
// textos fixos de heurística. identidade.go não exporta uma constante para
// esse motivo (ele é montado inline, com o nome interpolado), e o Passo 9
// (tasks.md) está escopado só a correspondencia.go — então o reconhecimento
// é por exclusão dos dois motivos de heurística, que SÃO um conjunto
// fechado e estável (candidatosPorHeuristica, identidade.go).
func candidatoEhRegra3Interna(motivo string) bool {
	return motivo != "nome prefixo do outro" && motivo != "primeiro e último token iguais"
}

// heuristicaBate aplica os dois padrões de candidatosPorHeuristica
// (identidade.go) — duplicado deliberadamente (AD-017): ali compara UM
// FoldName de grupo contra outro; aqui compara FoldName(g) contra CADA
// elemento de Catalogo.Nomes(c), que é um CONJUNTO (a pessoa + tombstones
// da cadeia) — granularidade diferente, mesma regra.
func heuristicaBate(a, b string) (motivo string, bate bool) {
	if a == "" || b == "" || a == b {
		return "", false
	}
	if strings.HasPrefix(b, a) || strings.HasPrefix(a, b) {
		return MotivoCorrespPrefixo, true
	}
	ta, tb := strings.Fields(a), strings.Fields(b)
	if len(ta) >= 2 && len(tb) >= 2 && ta[0] == tb[0] && ta[len(ta)-1] == tb[len(tb)-1] {
		return MotivoCorrespPrimeiroUltimoTok, true
	}
	return "", false
}

// semElemento devolve `ids` sem `remover` — preserva ordem (ambos os
// chamadores passam listas já ordenadas via Catalogo.IDs()).
func semElemento(ids []string, remover string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != remover {
			out = append(out, id)
		}
	}
	return out
}

// Corresponder é a Etapa B da correspondência (Architect.md §D5): cada
// grupo desta carga contra o catálogo de pessoas existentes, na ORDEM dos
// grupos (determinismo). `candidatosInternos` vem da Etapa A
// (identidade.go) e serve só para reconhecer "g participa de um candidato
// interno de regra 3" (harden R1-B1). `ultimaCarga` é a procedência da
// carga anterior DESTA MESMA fonte (Architect.md §D5, AD-070) — vazia no
// bootstrap ou quando o ponteiro/registro não resolve (tratado pelo
// chamador antes de montar `ultimaCarga`, nunca aqui).
func Corresponder(grupos []PessoaResolvida, candidatosInternos []CandidatoMesclagem, catalogo Catalogo, ultimaCarga ProcedenciaCarga) Correspondencia {
	regra3Interno := map[int]bool{}
	for _, cand := range candidatosInternos {
		if !candidatoEhRegra3Interna(cand.Motivo) {
			continue
		}
		for _, idx := range cand.Grupo {
			regra3Interno[idx] = true
		}
	}

	resolverLista := func(ids []string) map[string]bool {
		resolvidos := map[string]bool{}
		for _, id := range ids {
			if canonID, ok := catalogo.ResolverID(id); ok {
				resolvidos[canonID] = true
			}
		}
		return resolvidos
	}
	procComTelefone := resolverLista(ultimaCarga.ComTelefone)
	procSemTelefone := resolverLista(ultimaCarga.SemTelefone)

	// desempatar aplica o desempate de procedência (Architect.md §D5,
	// AD-070) dentro do conjunto ambíguo C: usa a lista do MESMO estado de
	// telefone do grupo g. "Exatamente uma" pessoa de C está na lista →
	// vencedor. Senão (zero ou ≥2), não decide.
	desempatar := func(g PessoaResolvida, c []string) (vencedor string, ok bool) {
		lista := procComTelefone
		if g.FoneEvidencia == "" {
			lista = procSemTelefone
		}
		var achados []string
		for _, id := range c {
			if lista[id] {
				achados = append(achados, id)
			}
		}
		if len(achados) == 1 {
			return achados[0], true
		}
		return "", false
	}

	resultado := Correspondencia{
		LigacaoAuto: make([]string, len(grupos)),
		Pendentes:   make([][]ParCandidato, len(grupos)),
	}

	// resolveAmbiguo aplica o desempate a um conjunto ambíguo C, grava
	// LigacaoAuto[i] se resolver, e sempre grava Pendentes[i] para os
	// membros de C que NÃO viraram o vencedor (Architect.md §D5, "os demais
	// pares continuam gerando itens pendentes, como na carga 1").
	resolveAmbiguo := func(i int, g PessoaResolvida, c []string, motivo string) {
		vencedor, ok := desempatar(g, c)
		restantes := c
		if ok {
			resultado.LigacaoAuto[i] = vencedor
			restantes = semElemento(c, vencedor)
		}
		for _, pid := range restantes {
			resultado.Pendentes[i] = append(resultado.Pendentes[i], ParCandidato{PessoaID: pid, Motivo: motivo})
		}
	}

	for i, g := range grupos {
		// --- Regra 1 (telefone) ---
		var c1 []string
		if g.FoneEvidencia != "" {
			for _, c := range catalogo.IDs() {
				if catalogo.Fones(c)[g.FoneEvidencia] {
					c1 = append(c1, c)
				}
			}
		}
		if len(c1) == 1 {
			resultado.LigacaoAuto[i] = c1[0]
			continue
		}
		if len(c1) >= 2 {
			resolveAmbiguo(i, g, c1, MotivoCorrespTelefoneMaisDeUma)
			continue
		}

		// --- Regra 2/3 (nome) — só chega aqui com C1 vazio ---
		var c2 []string
		for _, c := range catalogo.IDs() {
			if catalogo.Nomes(c)[g.FoldName] {
				c2 = append(c2, c)
			}
		}

		if len(c2) == 0 {
			// --- Heurísticas (só C1=C2=∅) — nunca liga, sempre candidato ---
			for _, c := range catalogo.IDs() {
				folds := make([]string, 0, len(catalogo.Nomes(c)))
				for fold := range catalogo.Nomes(c) {
					folds = append(folds, fold)
				}
				sort.Strings(folds) // determinismo: iteração de map não é estável (R2)

				melhorMotivo := ""
				for _, fold := range folds {
					if motivo, bate := heuristicaBate(g.FoldName, fold); bate {
						melhorMotivo = motivo
						break
					}
				}
				if melhorMotivo != "" {
					resultado.Pendentes[i] = append(resultado.Pendentes[i], ParCandidato{PessoaID: c, Motivo: melhorMotivo})
				}
			}
			continue
		}

		if regra3Interno[i] {
			// g participa de um candidato interno de regra 3 — NÃO liga por
			// nome mesmo com |C2|==1 "elegível" (harden R1-B1): vira
			// ambíguo, com desempate.
			motivo := MotivoCorrespMesmoNomeMaisDeUma
			if len(c2) == 1 {
				motivo = MotivoCorrespTelefonesDistintos
			}
			resolveAmbiguo(i, g, c2, motivo)
			continue
		}

		if len(c2) == 1 {
			c := c2[0]
			elegivel := g.FoneEvidencia == "" || len(catalogo.Fones(c)) == 0
			if elegivel {
				resultado.LigacaoAuto[i] = c
			} else {
				// |C2|=1 não-elegível (regra 3): ambíguo SEM desempate — o
				// Architect.md é explícito que este ramo fica de fora.
				resultado.Pendentes[i] = append(resultado.Pendentes[i], ParCandidato{PessoaID: c, Motivo: MotivoCorrespTelefonesDistintos})
			}
			continue
		}

		// |C2| >= 2.
		resolveAmbiguo(i, g, c2, MotivoCorrespMesmoNomeMaisDeUma)
	}

	return resultado
}
