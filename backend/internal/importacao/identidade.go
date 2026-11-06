package importacao

import (
	"sort"
	"strings"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// OcorrenciaIdentidade é UMA aparição de uma pessoa em um dos três arquivos —
// nome cru, telefone cru, origem e coordenada (Architect.md §D6).
type OcorrenciaIdentidade struct {
	Coord       Coordenada
	Origem      string // "membros" | "atendimento" | "almoco"
	NomeCru     string
	TelefoneCru string
	// Papel serve só para diagnóstico e para a coordenada (Architect.md §D1)
	// — nunca entra na escada de correspondência. Conjunto fechado:
	// "atendido" | "atendente" | "reservante" | "membro" | "passe". Cada
	// linha do AF com Atendente != "" produz DUAS ocorrências (atendido e
	// atendente) com Papel e Coordenada distintos — é o que permite ao
	// executor distinguir as duas ao montar o map[idxOcorrencia]pessoaId.
	Papel string
}

// PessoaResolvida é o resultado da escada de correspondência: um grupo de
// ocorrências que a escada decidiu ser a MESMA pessoa. Nome vem da ocorrência
// de maior precedência de origem (membros > atendimento > almoco). Telefone
// (D6, contato-whatsapp-pessoa) escolhe só entre almoco/atendimento — uma
// ocorrência de origem "membros" nunca alimenta este campo, que vira o
// CONTATO ABERTO da Pessoa; o telefone real de filiação (ONCA) vai para
// Membro.Telefone, separado, direto da linha da planilha de Membros.
type PessoaResolvida struct {
	Nome        string
	Telefone    string // "" se nenhuma ocorrência almoco/atendimento do grupo tinha telefone
	FoldName    string
	PhoneKey    string // "" se Telefone não canoniza
	Ocorrencias []OcorrenciaIdentidade
	// FoneEvidencia é a phoneKey de QUALQUER ocorrência do grupo, inclusive
	// as de origem "membros" (Architect.md §D5) — diferente de PhoneKey, que
	// exclui "membros" (D6/AD-062, contato da Pessoa). Serve só para
	// COMPARAR contra o catálogo na Etapa B da correspondência (Regra 1
	// entre grupo e pessoa existente); nunca alimenta um campo exibível ou
	// gravável. Por construção da escada, um grupo tem no máximo uma
	// phoneKey distinta (Regra 1 une por telefone; Regras 2/3 nunca juntam
	// telefones diferentes) — daí ser um valor só, não um conjunto.
	FoneEvidencia string
	// PessoaID é preenchido pelo orquestrador DEPOIS de pessoas.CreatePessoa
	// ou da ligação a uma existente — vazio até lá (inclusive sempre vazio
	// em --simular, que nunca escreve).
	PessoaID string
}

// CandidatoMesclagem é um grupo de PessoaResolvida (índices em []PessoaResolvida)
// que a escada NÃO fundiu, mas que parece a mesma pessoa — reportado, nunca
// fundido (Analyst.md §Excluídos: o importador sinaliza, não decide).
type CandidatoMesclagem struct {
	Motivo string
	Grupo  []int
}

// precedenciaOrigem: quanto MENOR, maior precedência (Architect.md §D6) —
// membros é o registro oficial da associação, atendimento é digitado durante
// a sessão, almoco é o mais improvisado dos três.
var precedenciaOrigem = map[string]int{"membros": 0, "atendimento": 1, "almoco": 2}

type ocorrenciaIndexada struct {
	idx      int
	foldName string
	phoneKey string
}

// ResolverIdentidade roda a escada de 4 regras (Architect.md §D6) sobre TODAS
// as ocorrências dos três arquivos, inteira em memória. Determinístico: duas
// execuções sobre o mesmo conjunto de ocorrências produzem a MESMA ordem de
// PessoaResolvida — alcançado pela ordem de construção (foldNames em ordem
// alfabética, ocorrências na ordem em que os arquivos foram lidos), não por
// um sort final sobre o resultado, porque um sort final invalidaria os
// índices que CandidatoMesclagem.Grupo referencia (divergência documentada
// aqui em vez de reindexar depois de ordenar).
// O terceiro valor devolvido, indicePessoaPorOcorrencia, mapeia o índice
// ORIGINAL de cada ocorrência (a posição em `ocorrencias`, a mesma ordem que
// o chamador usou para construir a lista a partir das três planilhas) para o
// índice em []PessoaResolvida a que ela foi atribuída — é o que permite ao
// orquestrador (Passo 30) ligar de volta cada linha de reserva/agendamento/
// membro à Pessoa (e ao pessoaId real, depois de CreatePessoa) que a escada
// decidiu que ela é.
func ResolverIdentidade(ocorrencias []OcorrenciaIdentidade) (resolvidasOut []PessoaResolvida, candidatosOut []CandidatoMesclagem, indicePessoaPorOcorrencia []int) {
	n := len(ocorrencias)
	idxs := make([]ocorrenciaIndexada, n)
	for i, o := range ocorrencias {
		key, _ := pessoas.CanonPhone(o.TelefoneCru)
		idxs[i] = ocorrenciaIndexada{idx: i, foldName: pessoas.FoldName(o.NomeCru), phoneKey: key}
	}

	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		if parent[x] != x {
			parent[x] = find(parent[x])
		}
		return parent[x]
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[rb] = ra
		}
	}

	// Regra 1 — CanonPhone iguais e não-vazias: mesma Pessoa, incondicional.
	porPhone := map[string][]int{}
	for _, oi := range idxs {
		if oi.phoneKey != "" {
			porPhone[oi.phoneKey] = append(porPhone[oi.phoneKey], oi.idx)
		}
	}
	for _, grupo := range porPhone {
		for i := 1; i < len(grupo); i++ {
			union(grupo[0], grupo[i])
		}
	}

	componentes := map[int][]int{} // raiz → índices de ocorrência
	for i := 0; i < n; i++ {
		r := find(i)
		componentes[r] = append(componentes[r], i)
	}

	// Agrupa RAÍZES (pós-regra-1) por FoldName — usa o FoldName da primeira
	// ocorrência do componente, na ordem de entrada.
	porFoldName := map[string][]int{}
	raizesVistas := map[int]bool{}
	var ordemRaizes []int
	for i := 0; i < n; i++ {
		r := find(i)
		if raizesVistas[r] {
			continue
		}
		raizesVistas[r] = true
		ordemRaizes = append(ordemRaizes, r)
	}
	for _, r := range ordemRaizes {
		fn := idxs[componentes[r][0]].foldName
		porFoldName[fn] = append(porFoldName[fn], r)
	}

	foldNames := make([]string, 0, len(porFoldName))
	for fn := range porFoldName {
		foldNames = append(foldNames, fn)
	}
	sort.Strings(foldNames)

	var resolvidas []PessoaResolvida
	var candidatos []CandidatoMesclagem
	indicePessoaPorOcorrencia = make([]int, n)

	// registrar marca, para cada índice ORIGINAL de ocorrência contido nas
	// raízes dadas, qual é o índice da PessoaResolvida recém-criada.
	registrar := func(raizes []int, pessoaIdx int) {
		for _, r := range raizes {
			for _, i := range componentes[r] {
				indicePessoaPorOcorrencia[i] = pessoaIdx
			}
		}
	}

	for _, fn := range foldNames {
		raizes := porFoldName[fn]

		phoneDaRaiz := func(r int) string {
			for _, i := range componentes[r] {
				if idxs[i].phoneKey != "" {
					return idxs[i].phoneKey
				}
			}
			return ""
		}

		distintos := map[string]bool{}
		var raizesComPhone, raizesSemPhone []int
		for _, r := range raizes {
			if p := phoneDaRaiz(r); p != "" {
				distintos[p] = true
				raizesComPhone = append(raizesComPhone, r)
			} else {
				raizesSemPhone = append(raizesSemPhone, r)
			}
		}

		if len(distintos) <= 1 {
			// Regra 2 (ou trivial, se só uma raiz): funde tudo numa Pessoa.
			todas := append(append([]int{}, raizesComPhone...), raizesSemPhone...)
			resolvidas = append(resolvidas, montarPessoa(ocorrencias, componentes, todas))
			registrar(todas, len(resolvidas)-1)
			continue
		}

		// Regra 3 — duas ou mais phoneKey distintas: Pessoas separadas, uma
		// por phoneKey, mais uma Pessoa adicional para as ocorrências sem
		// telefone. Todo o grupo vira candidato a mesclagem.
		var grupoIndices []int
		sort.Slice(raizesComPhone, func(i, j int) bool { return phoneDaRaiz(raizesComPhone[i]) < phoneDaRaiz(raizesComPhone[j]) })
		for _, r := range raizesComPhone {
			resolvidas = append(resolvidas, montarPessoa(ocorrencias, componentes, []int{r}))
			registrar([]int{r}, len(resolvidas)-1)
			grupoIndices = append(grupoIndices, len(resolvidas)-1)
		}
		if len(raizesSemPhone) > 0 {
			resolvidas = append(resolvidas, montarPessoa(ocorrencias, componentes, raizesSemPhone))
			registrar(raizesSemPhone, len(resolvidas)-1)
			grupoIndices = append(grupoIndices, len(resolvidas)-1)
		}
		candidatos = append(candidatos, CandidatoMesclagem{
			Motivo: "mesmo nome (" + fn + "), telefones distintos",
			Grupo:  grupoIndices,
		})
	}

	candidatos = append(candidatos, candidatosPorHeuristica(resolvidas)...)

	return resolvidas, candidatos, indicePessoaPorOcorrencia
}

func montarPessoa(ocorrencias []OcorrenciaIdentidade, componentes map[int][]int, raizes []int) PessoaResolvida {
	var todas []OcorrenciaIdentidade
	for _, r := range raizes {
		for _, i := range componentes[r] {
			todas = append(todas, ocorrencias[i])
		}
	}

	// D6 (harden R2-B2, decisão da Liz 2026-09-23): o CONTATO da Pessoa
	// (campo aberto, GET /pessoas entrega a qualquer chamador do catálogo)
	// escolhe só entre ocorrências de origem "almoco"/"atendimento" — a
	// precedência relativa entre elas continua a de hoje (atendimento >
	// almoco). Ocorrência "membros" NUNCA alimenta o contato: o telefone da
	// planilha de Membros é ONCA/filiação e vai só para Membro.Telefone
	// (escreverMembros, Passo 13b), separado. Sem isso, o mesmo valor sairia
	// nos dois campos e a restrição de BR-MBR-009 viraria teatro
	// (Analyst.md:136) — é exatamente o furo que o harden achou.
	//
	// A precedência de NOME não muda: membros continua vencendo (o cadastro
	// oficial da associação é a melhor fonte de nome, mesmo quando não pode
	// ser fonte de contato operacional).
	melhorNome, melhorNomePrec := "", len(precedenciaOrigem)+1
	melhorTelefone, melhorTelefonePrec := "", len(precedenciaOrigem)+1
	for _, o := range todas {
		p := precedenciaOrigem[o.Origem]
		if o.NomeCru != "" && p < melhorNomePrec {
			melhorNome, melhorNomePrec = o.NomeCru, p
		}
		if o.Origem != "membros" && o.TelefoneCru != "" && p < melhorTelefonePrec {
			melhorTelefone, melhorTelefonePrec = o.TelefoneCru, p
		}
	}

	phoneKey := ""
	if key, ok := pessoas.CanonPhone(melhorTelefone); ok {
		phoneKey = key
	}

	// FoneEvidencia (Architect.md §D5): a phoneKey de QUALQUER ocorrência do
	// grupo, inclusive "membros" — diferente de PhoneKey acima, que só olha
	// almoco/atendimento. "No máximo uma distinta" é garantido pela própria
	// escada (Regra 1 já uniu por CanonPhone antes de chegar aqui), então o
	// primeiro valor não-vazio encontrado é o único que poderia existir.
	foneEvidencia := ""
	for _, o := range todas {
		if key, ok := pessoas.CanonPhone(o.TelefoneCru); ok {
			foneEvidencia = key
			break
		}
	}

	return PessoaResolvida{
		Nome:          melhorNome,
		Telefone:      melhorTelefone,
		FoldName:      pessoas.FoldName(melhorNome),
		PhoneKey:      phoneKey,
		Ocorrencias:   todas,
		FoneEvidencia: foneEvidencia,
	}
}

// candidatosPorHeuristica cobre os dois padrões adicionais do Architect.md
// §D6: nameFold prefixo do outro ("maria s" / "maria silva"), e primeiro+
// último token iguais no nameFold (nome do meio presente de um lado só).
// Heurística deliberadamente burra: sinaliza, nunca funde.
func candidatosPorHeuristica(resolvidas []PessoaResolvida) []CandidatoMesclagem {
	var candidatos []CandidatoMesclagem
	for i := 0; i < len(resolvidas); i++ {
		for j := i + 1; j < len(resolvidas); j++ {
			a, b := resolvidas[i].FoldName, resolvidas[j].FoldName
			if a == "" || b == "" || a == b {
				continue
			}
			if strings.HasPrefix(b, a) || strings.HasPrefix(a, b) {
				candidatos = append(candidatos, CandidatoMesclagem{Motivo: "nome prefixo do outro", Grupo: []int{i, j}})
				continue
			}
			ta, tb := strings.Fields(a), strings.Fields(b)
			if len(ta) >= 2 && len(tb) >= 2 && ta[0] == tb[0] && ta[len(ta)-1] == tb[len(tb)-1] {
				candidatos = append(candidatos, CandidatoMesclagem{Motivo: "primeiro e último token iguais", Grupo: []int{i, j}})
			}
		}
	}
	return candidatos
}
