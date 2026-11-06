package importacao

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// versaoPlano é incrementada quando a escada ou o formato do Plano mudam —
// repõe a proteção que o hash do snapshot tinha contra "importador
// recompilado desde a conferência" (Architect.md §D6).
const versaoPlano = 1

// Lado de um ItemConferencia: OU um grupo desta carga (Grupo >= 0,
// PessoaID == ""), OU uma pessoa existente (PessoaID != "", Grupo
// ignorado).
type Lado struct {
	Grupo    int
	PessoaID string
}

func (l Lado) ehExistente() bool { return l.PessoaID != "" }

// ItemConferencia é UM par que precisa de decisão humana — grupo×grupo (de
// um CandidatoMesclagem da Etapa A) ou grupo×existente (de um Pendente da
// Etapa B). Architect.md §D6.
type ItemConferencia struct {
	Codigo string // "C-001", na ordem canônica (ordenado por ID)
	ID     string // sha256 truncado (16 hex) de Motivo|chave(LadoA)|chave(LadoB)
	Motivo string
	LadoA  Lado
	LadoB  Lado
}

// Plano é o valor puro que o ensaio grava e a execução recalcula sob a
// trava (Architect.md §D6/§D7).
type Plano struct {
	Destino, Fonte  string
	HashFonte       string
	DigitalCatalogo string
	ContagemModulo  ContagemModulo
	Politica        map[string]string
	UltimaCarga     ProcedenciaCarga
	Grupos          []PessoaResolvida
	// LigacaoAuto[i]: pessoaId existente que o grupo i liga automaticamente
	// (Etapa B), ou "".
	LigacaoAuto             []string
	Itens                   []ItemConferencia
	PreenchimentosPrevistos int
	ColisoesPrevistas       []Ocorrencia
	// contatoVazio: pessoaId → ContatoVazio no catálogo, só para as
	// pessoas existentes que aparecem em LigacaoAuto ou nos Itens
	// (Architect.md §D6 passo 4 precisa disto dentro de AplicarDecisoes,
	// que é pura e não recebe Catalogo — a assinatura de AplicarDecisoes é
	// fixa em (plano, decisoes), então o dado entra como CAMPO do Plano em
	// vez de parâmetro extra; spec divergence documentada aqui). Não
	// exportado: é detalhe de implementação de MontarPlano/AplicarDecisoes,
	// não parte do contrato do Plano que a conferência serializa.
	contatoVazio map[string]bool
	// fones: pessoaId → phoneKeys conhecidos da pessoa canônica (dela, dos
	// tombstones e da evidência de Membro.Telefone), só para as existentes
	// com contato NÃO vazio — insumo da detecção de contato divergente em
	// AplicarDecisoes (Architect.md §D11). Só chaves canônicas, nunca o
	// contato cru. Mesma razão do contatoVazio para ser campo, não parâmetro.
	fones map[string]map[string]bool
}

// chaveLado devolve a chave estável de um Lado para o cálculo do ID do
// item: "p:<pessoaId>" para existente, "g:<coordenadas ordenadas>" para
// grupo (Architect.md §D6).
func chaveLado(lado Lado, grupos []PessoaResolvida) string {
	if lado.ehExistente() {
		return "p:" + lado.PessoaID
	}
	g := grupos[lado.Grupo]
	coords := make([]string, len(g.Ocorrencias))
	for i, o := range g.Ocorrencias {
		coords[i] = fmt.Sprintf("%s|%s|%d|%s", o.Coord.Arquivo, o.Coord.Aba, o.Coord.Linha, o.Coord.Coluna)
	}
	sort.Strings(coords)
	return "g:" + strings.Join(coords, ",")
}

func idDoItem(motivo string, ladoA, ladoB Lado, grupos []PessoaResolvida) string {
	h := sha256.Sum256([]byte(motivo + "|" + chaveLado(ladoA, grupos) + "|" + chaveLado(ladoB, grupos)))
	return hex.EncodeToString(h[:])[:16]
}

// MontarPlano monta o Plano a partir do resultado da Etapa A (identidade.go)
// e da Etapa B (correspondencia.go) — determinístico (Architect.md §D6):
// mesma entrada, mesmo Plano, byte a byte.
func MontarPlano(
	destino string, fonte Fonte, hashFonte string,
	catalogo Catalogo, contagemModulo ContagemModulo, politica map[string]string,
	ultimaCarga ProcedenciaCarga,
	grupos []PessoaResolvida, candidatosInternos []CandidatoMesclagem, corresp Correspondencia,
) Plano {
	var itens []ItemConferencia

	// Candidatos internos (Etapa A): N grupos → N·(N-1)/2 pares grupo×grupo.
	for _, cand := range candidatosInternos {
		for i := 0; i < len(cand.Grupo); i++ {
			for j := i + 1; j < len(cand.Grupo); j++ {
				ladoA, ladoB := Lado{Grupo: cand.Grupo[i]}, Lado{Grupo: cand.Grupo[j]}
				itens = append(itens, ItemConferencia{
					ID: idDoItem(cand.Motivo, ladoA, ladoB, grupos), Motivo: cand.Motivo, LadoA: ladoA, LadoB: ladoB,
				})
			}
		}
	}

	// Pendentes da Etapa B: um par grupo×existente por entrada.
	for i, pendentes := range corresp.Pendentes {
		for _, p := range pendentes {
			ladoA, ladoB := Lado{Grupo: i}, Lado{PessoaID: p.PessoaID}
			itens = append(itens, ItemConferencia{
				ID: idDoItem(p.Motivo, ladoA, ladoB, grupos), Motivo: p.Motivo, LadoA: ladoA, LadoB: ladoB,
			})
		}
	}

	// Codigo na ordem canônica: ordenado por ID (estável entre execuções —
	// o ID já é determinístico).
	sort.Slice(itens, func(i, j int) bool { return itens[i].ID < itens[j].ID })
	for i := range itens {
		itens[i].Codigo = fmt.Sprintf("C-%03d", i+1)
	}

	contatoVazio := map[string]bool{}
	registrarContatoVazio := func(pessoaID string) {
		if pessoaID == "" {
			return
		}
		if _, ja := contatoVazio[pessoaID]; ja {
			return
		}
		contatoVazio[pessoaID] = catalogo.ContatoVazio(pessoaID)
	}
	for _, id := range corresp.LigacaoAuto {
		registrarContatoVazio(id)
	}
	for _, it := range itens {
		registrarContatoVazio(it.LadoA.PessoaID)
		registrarContatoVazio(it.LadoB.PessoaID)
	}

	fones := map[string]map[string]bool{}
	for id, vazio := range contatoVazio {
		if !vazio {
			fones[id] = catalogo.Fones(id)
		}
	}

	plano := Plano{
		Destino: destino, Fonte: string(fonte), HashFonte: hashFonte,
		DigitalCatalogo: catalogo.Digital(), ContagemModulo: contagemModulo, Politica: politica,
		UltimaCarga: ultimaCarga, Grupos: grupos, LigacaoAuto: corresp.LigacaoAuto, Itens: itens,
		contatoVazio: contatoVazio, fones: fones,
	}

	// PreenchimentosPrevistos e ColisoesPrevistas: com as decisões PADRÃO
	// (tudo pendente) — Architect.md §D7 ("o desafio do JSON é prévia").
	resolucaoPadrao, err := AplicarDecisoes(plano, nil)
	if err == nil { // nunca deveria falhar com decisões padrão (nenhuma aprovação = nenhuma união)
		plano.PreenchimentosPrevistos = len(resolucaoPadrao.Preenchimentos)
		plano.ColisoesPrevistas = colisoesPrevistas(plano, resolucaoPadrao)
	}

	return plano
}

// ConferenciaID é o sha256 hex da serialização canônica (JSON — o pacote
// encoding/json já ordena chaves de map) do Plano (Architect.md §D6).
// UltimaCarga entra explicitamente (harden R1-W3) para o diagnóstico da
// Barreira 3b poder nomear "a última carga desta fonte mudou" em vez de
// cair no genérico "o importador mudou".
func (p Plano) ConferenciaID() string {
	itensIDs := make([]string, len(p.Itens))
	for i, it := range p.Itens {
		itensIDs[i] = it.ID
	}
	payload := struct {
		Destino         string            `json:"destino"`
		Fonte           string            `json:"fonte"`
		HashFonte       string            `json:"hashFonte"`
		DigitalCatalogo string            `json:"digitalCatalogo"`
		ContagemModulo  ContagemModulo    `json:"contagemModulo"`
		Politica        map[string]string `json:"politica"`
		UltimaCarga     ProcedenciaCarga  `json:"ultimaCarga"`
		VersaoPlano     int               `json:"versaoPlano"`
		ItensIDs        []string          `json:"itensIds"`
		LigacaoAuto     []string          `json:"ligacaoAuto"`
		NumGrupos       int               `json:"numGrupos"`
	}{
		Destino: p.Destino, Fonte: p.Fonte, HashFonte: p.HashFonte,
		DigitalCatalogo: p.DigitalCatalogo, ContagemModulo: p.ContagemModulo, Politica: p.Politica,
		UltimaCarga: p.UltimaCarga, VersaoPlano: versaoPlano,
		ItensIDs: itensIDs, LigacaoAuto: p.LigacaoAuto, NumGrupos: len(p.Grupos),
	}
	b, err := json.Marshal(payload)
	if err != nil {
		// Nenhum campo do payload é não-serializável (só string/int/map/
		// slice) — nunca deveria acontecer. Um hash fixo e óbvio é melhor
		// que mascarar com um zero-value silencioso.
		return "erro-serializando-conferenciaid"
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// --- Decisões ---

// Decisao é o valor de decisão de UM ItemConferencia — conjunto fechado
// (Architect.md §D6/§D7).
type Decisao string

const (
	DecisaoPendente Decisao = "pendente"
	DecisaoAprovar  Decisao = "aprovar"
	DecisaoRecusar  Decisao = "recusar"
)

// ParRegistrado é um candidato a mesclagem registrado — os dois lados
// terminaram em pessoas finais DIFERENTES depois de aplicar as decisões
// (Architect.md §D6). A e B são a CHAVE final de cada lado: um pessoaId
// (existente) ou "novo:<índice em Resolucao.Novas>" (ainda não criada —
// Passo 19 substitui pelo pessoaId real depois de CreatePessoa).
type ParRegistrado struct {
	A, B   string
	Motivo string
}

// Resolucao é o resultado de aplicar as decisões da conferência a um Plano
// (Architect.md §D6).
type Resolucao struct {
	// ChaveFinalPorGrupo[i]: a chave final do grupo i (mesma convenção de
	// ParRegistrado.A/B).
	ChaveFinalPorGrupo []string
	// Novas: uma pessoa por componente sem existente — Nome/Telefone já
	// resolvidos por montarPessoa sobre a união do componente.
	Novas []PessoaResolvida
	// Registrados: pares PENDENTES cujos lados terminaram em pessoas finais
	// diferentes. Recusados nunca entram; aprovados desaparecem por
	// transitividade (mesma chave final).
	Registrados []ParRegistrado
	// Preenchimentos: pessoaId (só de EXISTENTE final) → telefone a gravar
	// via pessoas.PreencherContatoSeVazio — um por existente final, nunca
	// um por componente (harden R1-W2).
	Preenchimentos map[string]string
	// Divergentes: existentes finais com contato JÁ preenchido, para as quais
	// a planilha (almoco/atendimento) traz telefone que não bate com nenhum
	// phoneKey conhecido delas. Nada é alterado (Analyst: "não altera;
	// registra por coordenada"); só pessoaId + coordenadas, sem valor
	// (Architect.md §D11/§D12). Ordenado por pessoaId.
	Divergentes []ContatoDivergente
}

// ContatoDivergente registra, por pessoaId e coordenada, uma existente cujo
// contato difere do que a planilha traz. Sem valor de nenhum dos dois lados.
type ContatoDivergente struct {
	PessoaID    string
	Coordenadas []Coordenada
}

// existenteOrigem é uma existente ligada a um componente, com a origem da
// ligação — "automática" (escada/desempate) ou o Codigo do item aprovado
// (para a mensagem de erro de "duas existentes", R1-N5).
type existenteOrigem struct {
	pessoaID string
	origem   string // "automática" ou "C-NNN"
}

// AplicarDecisoes aplica as decisões da dona a um Plano — pura, testável
// sem emulador (Architect.md §D6).
func AplicarDecisoes(plano Plano, decisoes map[string]Decisao) (Resolucao, error) {
	n := len(plano.Grupos)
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

	decisaoDe := func(id string) Decisao {
		if d, ok := decisoes[id]; ok {
			return d
		}
		return DecisaoPendente
	}

	// 1. União grupo×grupo aprovada.
	for _, item := range plano.Itens {
		if decisaoDe(item.ID) != DecisaoAprovar {
			continue
		}
		if !item.LadoA.ehExistente() && !item.LadoB.ehExistente() {
			union(item.LadoA.Grupo, item.LadoB.Grupo)
		}
	}

	// 2. Existentes aprovadas por raiz (depois da união, para já valer a
	// raiz final) + de onde vem cada uma (para a mensagem de erro).
	aprovadasPorRaiz := map[int]map[string]string{} // raiz -> pessoaId -> codigo
	for _, item := range plano.Itens {
		if decisaoDe(item.ID) != DecisaoAprovar {
			continue
		}
		var grupoIdx int
		var pessoaID string
		switch {
		case item.LadoA.ehExistente() && !item.LadoB.ehExistente():
			pessoaID, grupoIdx = item.LadoA.PessoaID, item.LadoB.Grupo
		case item.LadoB.ehExistente() && !item.LadoA.ehExistente():
			pessoaID, grupoIdx = item.LadoB.PessoaID, item.LadoA.Grupo
		default:
			continue // grupo×grupo, já tratado acima
		}
		raiz := find(grupoIdx)
		if aprovadasPorRaiz[raiz] == nil {
			aprovadasPorRaiz[raiz] = map[string]string{}
		}
		aprovadasPorRaiz[raiz][pessoaID] = item.Codigo
	}

	componentes := map[int][]int{}
	var raizesOrdem []int
	for i := 0; i < n; i++ {
		r := find(i)
		if _, visto := componentes[r]; !visto {
			raizesOrdem = append(raizesOrdem, r)
		}
		componentes[r] = append(componentes[r], i)
	}
	sort.Ints(raizesOrdem)

	chaveFinalPorGrupo := make([]string, n)
	var novas []PessoaResolvida

	for _, raiz := range raizesOrdem {
		membros := componentes[raiz]

		existentesSet := map[string]bool{}
		var existentes []existenteOrigem
		for _, gi := range membros {
			if id := plano.LigacaoAuto[gi]; id != "" && !existentesSet[id] {
				existentesSet[id] = true
				existentes = append(existentes, existenteOrigem{pessoaID: id, origem: "automática"})
			}
		}
		aprovadas := aprovadasPorRaiz[raiz]
		var pessoaIDsAprovadas []string
		for pid := range aprovadas {
			pessoaIDsAprovadas = append(pessoaIDsAprovadas, pid)
		}
		sort.Strings(pessoaIDsAprovadas)
		for _, pid := range pessoaIDsAprovadas {
			if !existentesSet[pid] {
				existentesSet[pid] = true
				existentes = append(existentes, existenteOrigem{pessoaID: pid, origem: aprovadas[pid]})
			}
		}
		sort.Slice(existentes, func(i, j int) bool { return existentes[i].pessoaID < existentes[j].pessoaID })

		switch len(existentes) {
		case 0:
			var todasOcorrencias []OcorrenciaIdentidade
			for _, gi := range membros {
				todasOcorrencias = append(todasOcorrencias, plano.Grupos[gi].Ocorrencias...)
			}
			nova := montarPessoaDeOcorrencias(todasOcorrencias)
			idx := len(novas)
			novas = append(novas, nova)
			chave := fmt.Sprintf("novo:%d", idx)
			for _, gi := range membros {
				chaveFinalPorGrupo[gi] = chave
			}
		case 1:
			for _, gi := range membros {
				chaveFinalPorGrupo[gi] = existentes[0].pessoaID
			}
		default:
			return Resolucao{}, erroDuasExistentes(existentes)
		}
	}

	// 3. Preenchimentos: agrupar por pessoaId EXISTENTE final (vários
	// componentes podem terminar na mesma existente), unir TODAS as
	// ocorrências, um telefone determinístico por existente (harden R1-W2).
	preenchimentos := map[string]string{}
	if plano.Fonte == string(FonteAlmoco) || plano.Fonte == string(FonteAtendimento) {
		ocorrenciasPorExistente := map[string][]OcorrenciaIdentidade{}
		var ordemExistentes []string
		for gi, chave := range chaveFinalPorGrupo {
			if strings.HasPrefix(chave, "novo:") {
				continue
			}
			if _, visto := ocorrenciasPorExistente[chave]; !visto {
				ordemExistentes = append(ordemExistentes, chave)
			}
			ocorrenciasPorExistente[chave] = append(ocorrenciasPorExistente[chave], plano.Grupos[gi].Ocorrencias...)
		}
		sort.Strings(ordemExistentes)
		for _, pessoaID := range ordemExistentes {
			if !plano.contatoVazio[pessoaID] {
				continue
			}
			pessoa := montarPessoaDeOcorrencias(ocorrenciasPorExistente[pessoaID])
			if pessoa.Telefone != "" {
				preenchimentos[pessoaID] = pessoa.Telefone
			}
		}
	}

	// 3b. Divergentes: existente final com contato preenchido e telefone da
	// planilha (almoco/atendimento) fora dos phoneKeys conhecidos dela.
	var divergentes []ContatoDivergente
	if plano.Fonte == string(FonteAlmoco) || plano.Fonte == string(FonteAtendimento) {
		coordsPorExistente := map[string][]Coordenada{}
		for gi, chave := range chaveFinalPorGrupo {
			if strings.HasPrefix(chave, "novo:") || plano.contatoVazio[chave] {
				continue
			}
			conhecidos, temCatalogo := plano.fones[chave]
			if !temCatalogo {
				continue
			}
			for _, o := range plano.Grupos[gi].Ocorrencias {
				if o.Origem != string(FonteAlmoco) && o.Origem != string(FonteAtendimento) {
					continue
				}
				key, ok := pessoas.CanonPhone(o.TelefoneCru)
				if !ok || conhecidos[key] {
					continue
				}
				coordsPorExistente[chave] = append(coordsPorExistente[chave], o.Coord)
			}
		}
		ids := make([]string, 0, len(coordsPorExistente))
		for id := range coordsPorExistente {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			divergentes = append(divergentes, ContatoDivergente{PessoaID: id, Coordenadas: coordsPorExistente[id]})
		}
	}

	// 4. Registrados: pares PENDENTES cujos lados terminam em pessoas finais
	// diferentes.
	var registrados []ParRegistrado
	chaveDoLado := func(l Lado) string {
		if l.ehExistente() {
			return l.PessoaID
		}
		return chaveFinalPorGrupo[l.Grupo]
	}
	for _, item := range plano.Itens {
		if decisaoDe(item.ID) != DecisaoPendente {
			continue
		}
		a, b := chaveDoLado(item.LadoA), chaveDoLado(item.LadoB)
		if a == b {
			continue
		}
		registrados = append(registrados, ParRegistrado{A: a, B: b, Motivo: item.Motivo})
	}

	return Resolucao{
		ChaveFinalPorGrupo: chaveFinalPorGrupo,
		Novas:              novas,
		Registrados:        registrados,
		Preenchimentos:     preenchimentos,
		Divergentes:        divergentes,
	}, nil
}

// montarPessoaDeOcorrencias adapta montarPessoa (identidade.go) para uma
// lista JÁ ACHATADA de ocorrências de vários grupos — reaproveita a MESMA
// precedência de nome/contato (D6/AD-062) sem duplicá-la: monta um único
// componente fake cobrindo todos os índices.
func montarPessoaDeOcorrencias(ocorrencias []OcorrenciaIdentidade) PessoaResolvida {
	if len(ocorrencias) == 0 {
		return PessoaResolvida{}
	}
	todos := make([]int, len(ocorrencias))
	for i := range todos {
		todos[i] = i
	}
	return montarPessoa(ocorrencias, map[int][]int{0: todos}, []int{0})
}

// erroDuasExistentes monta a mensagem de "duas existentes num componente"
// (Architect.md §D6), com a variante do harden R1-N5 quando uma das duas
// vem de ligação automática (não de aprovação).
func erroDuasExistentes(existentes []existenteOrigem) error {
	var aprovadas, automaticas []existenteOrigem
	for _, e := range existentes {
		if e.origem == "automática" {
			automaticas = append(automaticas, e)
		} else {
			aprovadas = append(aprovadas, e)
		}
	}

	ids := make([]string, len(existentes))
	for i, e := range existentes {
		ids[i] = e.pessoaID
	}
	idsTexto := strings.Join(ids, ", ")

	if len(aprovadas) >= 2 {
		codigos := make([]string, len(aprovadas))
		for i, e := range aprovadas {
			codigos[i] = e.origem
		}
		return fmt.Errorf(
			"importacao: as aprovações %s ligariam duas pessoas que já existem (%s) — isso é mesclagem, "+
				"faça em /pessoas/merge e rode o ensaio de novo", strings.Join(codigos, " e "), idsTexto,
		)
	}
	if len(aprovadas) == 1 {
		return fmt.Errorf(
			"importacao: a aprovação %s ligaria a linha a uma segunda pessoa existente — ela já foi ligada "+
				"automaticamente a outra (%s) — isso é mesclagem, faça em /pessoas/merge e rode o ensaio de novo",
			aprovadas[0].origem, idsTexto,
		)
	}
	return fmt.Errorf(
		"importacao: ocorrências desta carga ligariam automaticamente a duas pessoas que já existem (%s) — "+
			"isso é mesclagem, faça em /pessoas/merge e rode o ensaio de novo", idsTexto,
	)
}

// --- Colisões previstas (§D13) ---

// colisoesPrevistas detecta, com as decisões PADRÃO (resolucaoPadrao),
// colisões de unicidade que a ligação a existentes provoca:
//   - Almoço: duas ocorrências desta carga que terminam na MESMA pessoa
//     final, na MESMA aba (= mesmo evento — cada aba do Almoço é um
//     evento);
//   - Membros: duas ocorrências desta carga que terminam na MESMA pessoa
//     final (Membros não tem noção de "evento").
//
// Implementação: agrupa as ocorrências de todos os grupos pela chave final
// (Resolucao.ChaveFinalPorGrupo) e, dentro de cada grupo de chave, aplica a
// regra por fonte. Reaproveita Ocorrencia (coordenada, nunca conteúdo).
func colisoesPrevistas(plano Plano, resolucao Resolucao) []Ocorrencia {
	porChave := map[string][]OcorrenciaIdentidade{}
	var ordem []string
	for gi, chave := range resolucao.ChaveFinalPorGrupo {
		if _, visto := porChave[chave]; !visto {
			ordem = append(ordem, chave)
		}
		porChave[chave] = append(porChave[chave], plano.Grupos[gi].Ocorrencias...)
	}
	sort.Strings(ordem)

	var colisoes []Ocorrencia
	for _, chave := range ordem {
		ocs := porChave[chave]
		switch plano.Fonte {
		case string(FonteAlmoco):
			porAba := map[string][]OcorrenciaIdentidade{}
			var ordemAba []string
			for _, o := range ocs {
				if _, visto := porAba[o.Coord.Aba]; !visto {
					ordemAba = append(ordemAba, o.Coord.Aba)
				}
				porAba[o.Coord.Aba] = append(porAba[o.Coord.Aba], o)
			}
			sort.Strings(ordemAba)
			for _, aba := range ordemAba {
				doAba := porAba[aba]
				if len(doAba) < 2 {
					continue
				}
				for _, o := range doAba[1:] { // a primeira "vence"; as demais colidem
					colisoes = append(colisoes, NovaOcorrencia(o.Coord, MotivoPessoaDuplicadaNoEvento, ""))
				}
			}
		case string(FonteMembros):
			if len(ocs) < 2 {
				continue
			}
			for _, o := range ocs[1:] {
				colisoes = append(colisoes, NovaOcorrencia(o.Coord, MotivoMembroDuplicado, ""))
			}
		}
	}
	return colisoes
}
