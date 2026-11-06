package importacao

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// precoInfantilAlmoco2026 é o preço do infantil (meia-porção) cobrado em
// almoco.xlsx — NÃO está escrito em lugar nenhum da planilha como valor
// distinto: é inferido do único caso conhecido (uma quantidade 0.5 na coluna
// Simples, multiplicada por 25.00 pela fórmula de "A pagar" — Analyst.md
// §Esquema descoberto, R5). Desde AD-056 uma quantidade fracionária .5 em
// Tradicional/Vegana/Simples de uma linha "here" DECOMPÕE em 1 adulto (parte
// inteira) + 1 infantil, e este preço passa a ser efetivamente cobrado pelo
// importador — antes de AD-056 nenhuma linha sobrevivia com fração (R13
// recusava), então o valor nunca era cobrado; o campo continua obrigatório
// na criação do evento (BR-ALM-EVT-003/004) mesmo quando não há infantil.
const precoInfantilAlmoco2026 = 1250

// EventoAlmoco é o resultado do parse de UMA aba de almoco.xlsx.
type EventoAlmoco struct {
	Arquivo              string
	Aba                  string
	Data                 string // ISO YYYY-MM-DD
	PrecoAdulto          int    // centavos
	PrecoInfantil        int
	PrecoPote            int
	PrecoTakeoutCompleto int
	// PrecosProdutos: nome do produto → centavos, lido da linha 2 (colunas
	// I–M) só para os produtos que alguma reserva da aba realmente usa.
	PrecosProdutos map[string]int
	Reservas       []ReservaAlmoco
	Ocorrencias    []Ocorrencia // recusas desta aba (Canc, fracionária, nota desconhecida)
}

// ProdutoAlmoco é um item de produto (bebida/sobremesa) numa reserva —
// carrega NOME, não produtoId: o mapa nome→produtoId é montado por evento na
// fase de escrita (Passo 30/31), depois de CreateEvento/CreateProduto.
type ProdutoAlmoco struct {
	Nome       string
	Categoria  string // "bebida" — as cinco colunas I-M são todas bebida
	Quantidade int
}

// PagamentoAlmoco é um pagamento registrado na planilha (colunas P/Q/R).
type PagamentoAlmoco struct {
	Metodo   string // dinheiro|square|etransfer
	Centavos int
}

// ReservaAlmoco é uma linha de dado (não-template, não-cancelada) de uma aba
// do Almoço.
type ReservaAlmoco struct {
	Coord      Coordenada
	Contato    string // telefone cru
	Nome       string
	Checkin    bool // true = "ok" na coluna C (checkedInAt = data do evento)
	Items      []itemAlmoco
	Produtos   []ProdutoAlmoco
	ExtraCargo int // centavos
	Pagamentos []PagamentoAlmoco
}

// itemAlmoco é um item de prato (Type/Categoria/Quantidade) — nome
// deliberadamente minúsculo porque é convertido para almoco.ReservaItemPayload
// só no Passo 30 (este pacote não importa almoco, para não acoplar o parser
// aos tipos de wire do service).
type itemAlmoco struct {
	Type       string // tradicional|simples|vegana
	Categoria  string // adulto|infantil|pote|takeout-completo
	Quantidade int
}

// colunasPreco: coluna → (campo do EventoAlmoco a preencher, a partir da linha 2).
const (
	colContato = "A"
	colNome    = "B"
	colCheckin = "C"
	colNota    = "D"
	colTrad    = "E"
	colVeg     = "F"
	colSimples = "G"
	colPote    = "H"
	colDoce    = "I"
	colOther   = "J"
	colAgua    = "K"
	colRefri   = "L"
	colGuarana = "M"
	colExtra   = "N"
	// colAPagar = "O" — fórmula, nunca importada.
	colDinheiro  = "P"
	colSquare    = "Q"
	colEtransfer = "R"

	linhaPrecos       = 2
	linhaPrimeiroDado = 4

	// Marcador de conteúdo que distingue aba de evento real de cópia usada
	// só para impressão física do cronograma (AD-064, Architect.md §D14).
	colMarcadorNotas   = "T"
	linhaMarcadorNotas = 4
	marcadorNotas      = "Notas"
)

// anoCarga2026 é o ano fixo de todos os eventos desta carga — o cabeçalho de
// cada aba só tem dia+mês por escrito (ex. "31 de maio"). Hardcoded junto com
// capacidadePadrao2026 (capacidades.go) por decisão da dona (2026-09-06,
// AD-053): uma carga futura com datas de outro ano exige editar esta
// constante.
const anoCarga2026 = 2026

// validarAbaEventoAlmoco confere, pelo CONTEÚDO, que `aba` — a primeira aba
// visível da planilha, a ÚNICA que o importador lê do Almoço (AD-071,
// Architect.md §D15) — é mesmo um evento: (1) A1 é serial de data do ano da
// carga e (2) T4 é exatamente "Notas". Roda ANTES de qualquer linha de dado
// ser lida.
//
// Falhar é erro FATAL (não há outra aba a tentar — reordenar as abas é o
// conserto, e é da operadora). As três falhas têm mensagens distintas porque
// os consertos são distintos; nenhuma interpola valor de célula, só o nome
// da aba (contrato de integração, §D5/§D14) e anoCarga2026 (constante).
func validarAbaEventoAlmoco(p Planilha, aba string) (dia, mes int, err error) {
	cabecalho, err := celulaCrua(p, aba, colContato+"1")
	if err != nil {
		return 0, 0, err
	}
	d, m, errCab := parseCabecalhoDataAlmoco(cabecalho)
	if errCab != nil {
		if errors.Is(errCab, errCabecalhoForaDoAnoDaCarga) {
			return 0, 0, fmt.Errorf(
				"importacao: almoco: a primeira aba da planilha (%q) tem em A1 uma data fora do ano da carga (%d) — "+
					"o importador lê só a primeira aba do Almoço (AD-071).",
				aba, anoCarga2026,
			)
		}
		return 0, 0, fmt.Errorf(
			"importacao: almoco: a primeira aba da planilha (%q) não tem uma data válida em A1 — "+
				"o importador lê só a primeira aba do Almoço (AD-071). Mova a aba do evento para a primeira posição ou corrija A1.",
			aba,
		)
	}

	notas, err := celulaCrua(p, aba, fmt.Sprintf("%s%d", colMarcadorNotas, linhaMarcadorNotas))
	if err != nil {
		return 0, 0, err
	}
	if strings.TrimSpace(notas) != marcadorNotas {
		return 0, 0, fmt.Errorf(
			"importacao: almoco: a primeira aba da planilha (%q) não tem \"Notas\" em T4 (possível cópia para impressão) — "+
				"o importador lê só a primeira aba do Almoço (AD-071). Mova a aba do evento para a primeira posição.",
			aba,
		)
	}

	return d, m, nil
}

// ParseAlmoco lê o ÚNICO evento do Almoço: a aba `aba`, que é a primeira aba
// visível da planilha viva (FonteLida.Abas[0], AD-071, Architect.md §D15).
// Valida A1/T4 antes de ler qualquer linha — falha é erro fatal. Devolve um
// slice de UM evento, para que executor_almoco.go e a escrita não mudem de
// forma.
func ParseAlmoco(p Planilha, arquivo, aba string) ([]EventoAlmoco, error) {
	dia, mes, err := validarAbaEventoAlmoco(p, aba)
	if err != nil {
		return nil, err
	}
	ev, err := parseAbaAlmoco(p, arquivo, aba, dia, mes)
	if err != nil {
		return nil, err
	}
	return []EventoAlmoco{ev}, nil
}

func parseAbaAlmoco(p Planilha, arquivo, aba string, dia, mes int) (EventoAlmoco, error) {
	data := fmt.Sprintf("%04d-%02d-%02d", anoCarga2026, mes, dia)

	precoTrad, err := lerPrecoLinha2(p, aba, colTrad)
	if err != nil {
		return EventoAlmoco{}, fmt.Errorf("importacao: %s/%q: %w", arquivo, aba, err)
	}
	precoPote, err := lerPrecoLinha2(p, aba, colPote)
	if err != nil {
		return EventoAlmoco{}, fmt.Errorf("importacao: %s/%q: %w", arquivo, aba, err)
	}

	ev := EventoAlmoco{
		Arquivo:              arquivo,
		Aba:                  aba,
		Data:                 data,
		PrecoAdulto:          precoTrad,
		PrecoInfantil:        precoInfantilAlmoco2026,
		PrecoPote:            precoPote,
		PrecoTakeoutCompleto: precoTrad, // mesma coluna de prato cobra "to go" (Analyst.md R5)
	}

	linhas, err := p.Linhas(aba) // só para contar linhas — valores lidos via celulaCrua
	if err != nil {
		return EventoAlmoco{}, fmt.Errorf("importacao: %s/%q: %w", arquivo, aba, err)
	}

	for linha := linhaPrimeiroDado; linha <= len(linhas); linha++ {
		reserva, ocorrencia, ehTemplate, err := parseLinhaAlmoco(p, arquivo, aba, linha)
		if err != nil {
			return EventoAlmoco{}, err
		}
		if ehTemplate {
			continue
		}
		if ocorrencia != nil {
			ev.Ocorrencias = append(ev.Ocorrencias, *ocorrencia)
			continue
		}
		ev.Reservas = append(ev.Reservas, reserva)
	}

	// Preço de produto vem da planilha, como o dos pratos — nunca um valor
	// fixo no importador. Só os produtos usados exigem preço legível.
	ev.PrecosProdutos = map[string]int{}
	for _, prod := range produtosAlmoco {
		usado := false
		for _, r := range ev.Reservas {
			for _, pi := range r.Produtos {
				if pi.Nome == prod.Nome {
					usado = true
				}
			}
		}
		if !usado {
			continue
		}
		preco, err := lerPrecoLinha2(p, aba, prod.Coluna)
		if err != nil {
			return EventoAlmoco{}, fmt.Errorf("importacao: %s/%q: preço do produto %s (%s%d): %w", arquivo, aba, prod.Nome, prod.Coluna, linhaPrecos, err)
		}
		if preco <= 0 {
			return EventoAlmoco{}, fmt.Errorf("importacao: %s/%q: preço do produto %s (%s%d) deve ser maior que zero", arquivo, aba, prod.Nome, prod.Coluna, linhaPrecos)
		}
		ev.PrecosProdutos[prod.Nome] = preco
	}

	return ev, nil
}

func lerPrecoLinha2(p Planilha, aba, coluna string) (int, error) {
	valor, err := celulaCrua(p, aba, fmt.Sprintf("%s%d", coluna, linhaPrecos))
	if err != nil {
		return 0, err
	}
	return paraCentavos(valor)
}

// errCabecalhoForaDoAnoDaCarga distingue "A1 não é uma data válida" de "A1 É
// uma data válida, mas de outro ano" — os dois viram mensagens de erro fatal
// diferentes em validarAbaEventoAlmoco (consertos diferentes, AD-071/§D15).
var errCabecalhoForaDoAnoDaCarga = errors.New("cabeçalho de data fora do ano da carga")

// parseCabecalhoDataAlmoco nunca interpola `texto` (o cru de A1) no erro —
// mesma disciplina de normalizarData/paraCentavos (Architect.md §D8).
//
// A1 só aceita SERIAL de data daqui pra frente (decisão da dona, 2026-09-23,
// AD-064/§D14) — o formato de texto legado "<dia> de <mês>" (sem ano) foi
// REMOVIDO: uma aba de 2027 escrita em texto entraria como anoCarga2026 em
// silêncio, o mesmo risco que a guarda de abas por conteúdo existe para
// fechar. Com UNFORMATTED_VALUE (§D3) uma célula de data de verdade chega
// como serial numérico, e o ano dela precisa bater com anoCarga2026.
func parseCabecalhoDataAlmoco(texto string) (dia, mes int, err error) {
	texto = strings.TrimSpace(texto)
	if _, errNum := strconv.ParseFloat(texto, 64); errNum != nil {
		return 0, 0, fmt.Errorf("cabeçalho de data não é um serial de data válido")
	}
	iso, err := normalizarData(texto)
	if err != nil {
		return 0, 0, fmt.Errorf("serial de data inválido no cabeçalho de data")
	}
	t, err := time.Parse(isoDateLayout, iso)
	if err != nil {
		return 0, 0, fmt.Errorf("serial de data inválido no cabeçalho de data")
	}
	if t.Year() != anoCarga2026 {
		return 0, 0, fmt.Errorf("%w (%d)", errCabecalhoForaDoAnoDaCarga, anoCarga2026)
	}
	return t.Day(), int(t.Month()), nil
}

// parseLinhaAlmoco faz o parse de uma linha de dado (linha >= 4) de uma aba
// do Almoço. Devolve (reserva, ocorrência-de-recusa, é-template, erro) — só
// um dos três primeiros é não-zero.
func parseLinhaAlmoco(pln Planilha, arquivo, aba string, linha int) (ReservaAlmoco, *Ocorrencia, bool, error) {
	eixo := func(col string) string { return fmt.Sprintf("%s%d", col, linha) }
	coord := func(col string) Coordenada { return Coordenada{Arquivo: arquivo, Aba: aba, Linha: linha, Coluna: col} }

	nome, err := celulaCrua(pln, aba, eixo(colNome))
	if err != nil {
		return ReservaAlmoco{}, nil, false, err
	}
	nome = strings.TrimSpace(nome)

	trad, err := lerQuantidade(pln, aba, eixo(colTrad))
	if err != nil {
		return ReservaAlmoco{}, nil, false, err
	}
	veg, err := lerQuantidade(pln, aba, eixo(colVeg))
	if err != nil {
		return ReservaAlmoco{}, nil, false, err
	}
	simples, err := lerQuantidade(pln, aba, eixo(colSimples))
	if err != nil {
		return ReservaAlmoco{}, nil, false, err
	}
	pote, err := lerQuantidade(pln, aba, eixo(colPote))
	if err != nil {
		return ReservaAlmoco{}, nil, false, err
	}

	// Linha de template: sem nome E sem nenhum prato (Analyst.md §Correções
	// #2 — 128 linhas, todas não-vazias só por D="here" e pela fórmula de
	// "A pagar"; zero delas têm prato). infantil também exclui template —
	// uma célula solta com 0.5 (sem nome) não é um template, é dado real.
	if nome == "" && trad.inteiro == 0 && veg.inteiro == 0 && simples.inteiro == 0 && pote.inteiro == 0 &&
		!trad.fracionaria && !veg.fracionaria && !simples.fracionaria && !pote.fracionaria &&
		!trad.infantil && !veg.infantil && !simples.infantil && !pote.infantil {
		return ReservaAlmoco{}, nil, true, nil
	}

	// Fração inválida (qualquer valor não-.5, ex. 2.3) nunca decompõe — recusa
	// incondicional, independe de nota (AD-056).
	if trad.fracionaria || veg.fracionaria || simples.fracionaria || pote.fracionaria {
		return ReservaAlmoco{}, &Ocorrencia{Coord: coord(""), Motivo: MotivoQuantidadeFracionaria}, false, nil
	}

	// Pote é embalagem takeout — não tem conceito de meia-porção infantil
	// (validCategorias do service ao vivo não tem "infantil-pote"). .5 em
	// Pote continua recusado mesmo depois de AD-056 (escopo deliberadamente
	// estreito, mesmo padrão de AD-054 "nunca adivinha além do necessário").
	if pote.infantil {
		return ReservaAlmoco{}, &Ocorrencia{Coord: coord(colPote), Motivo: MotivoQuantidadeFracionaria}, false, nil
	}

	checkinMarcador, err := celulaCrua(pln, aba, eixo(colCheckin))
	if err != nil {
		return ReservaAlmoco{}, nil, false, err
	}
	checkinMarcador = strings.TrimSpace(checkinMarcador)
	if checkinMarcador == "Canc" {
		return ReservaAlmoco{}, &Ocorrencia{Coord: coord(colCheckin), Motivo: MotivoCancelada}, false, nil
	}

	nota, err := celulaCrua(pln, aba, eixo(colNota))
	if err != nil {
		return ReservaAlmoco{}, nil, false, err
	}
	nota = strings.TrimSpace(nota)

	var categoriaPrato string
	switch nota {
	case "here":
		categoriaPrato = "adulto"
	case "to go":
		categoriaPrato = "takeout-completo"
	case "":
		// linha só com nome, sem prato/nota (Analyst.md R1, "6 linhas só com
		// o nome") — categoriaPrato fica vazia, e como as quantidades E/F/G
		// também são zero, nenhum item é adicionado abaixo.
	default:
		return ReservaAlmoco{}, &Ocorrencia{Coord: coord(colNota), Motivo: MotivoNotaDesconhecida}, false, nil
	}

	var items []itemAlmoco

	// adicionarItemPrato monta o(s) item(ns) de uma coluna de prato
	// (Tradicional/Vegana/Simples), decompondo quantidade.infantil (AD-056)
	// em 1 item adulto (parte inteira, se > 0) + 1 item infantil (Quantidade
	// fixa 1 — infantil nunca é >1 nesta planilha, é sempre "meia porção a
	// mais"). Decomposição só é válida em categoriaPrato=="adulto" (nota
	// "here"): infantil é dine-in por definição no service ao vivo
	// (reserva_service.go isDineIn/categoriaWeight só reconhecem peso 0.5
	// para "infantil", nunca para takeout) — uma linha "to go" com fração
	// continua recusada, mesmo depois de AD-056.
	adicionarItemPrato := func(coluna, tipo string, q quantidadeLida) *Ocorrencia {
		if q.inteiro == 0 && !q.infantil {
			return nil
		}
		if categoriaPrato == "" {
			return &Ocorrencia{Coord: coord(coluna), Motivo: MotivoPratoSemNota}
		}
		if q.infantil && categoriaPrato != "adulto" {
			return &Ocorrencia{Coord: coord(coluna), Motivo: MotivoQuantidadeFracionaria}
		}
		if q.inteiro > 0 {
			items = append(items, itemAlmoco{Type: tipo, Categoria: categoriaPrato, Quantidade: q.inteiro})
		}
		if q.infantil {
			items = append(items, itemAlmoco{Type: tipo, Categoria: "infantil", Quantidade: 1})
		}
		return nil
	}

	if oc := adicionarItemPrato(colTrad, "tradicional", trad); oc != nil {
		return ReservaAlmoco{}, oc, false, nil
	}
	if oc := adicionarItemPrato(colVeg, "vegana", veg); oc != nil {
		return ReservaAlmoco{}, oc, false, nil
	}
	if oc := adicionarItemPrato(colSimples, "simples", simples); oc != nil {
		return ReservaAlmoco{}, oc, false, nil
	}
	if pote.inteiro > 0 {
		items = append(items, itemAlmoco{Type: "simples", Categoria: "pote", Quantidade: pote.inteiro})
	}

	produtos, err := lerProdutosAlmoco(pln, aba, linha)
	if err != nil {
		return ReservaAlmoco{}, nil, false, err
	}

	extraCru, err := celulaCrua(pln, aba, eixo(colExtra))
	if err != nil {
		return ReservaAlmoco{}, nil, false, err
	}
	extraCentavos := 0
	if strings.TrimSpace(extraCru) != "" {
		extraCentavos, err = paraCentavos(extraCru)
		if err != nil {
			return ReservaAlmoco{}, nil, false, fmt.Errorf("importacao: %s/%q linha %d coluna %s: %w", arquivo, aba, linha, colExtra, err)
		}
	}

	pagamentos, err := lerPagamentosAlmoco(pln, aba, linha)
	if err != nil {
		return ReservaAlmoco{}, nil, false, err
	}

	contato, err := celulaCrua(pln, aba, eixo(colContato))
	if err != nil {
		return ReservaAlmoco{}, nil, false, err
	}

	return ReservaAlmoco{
		Coord:      coord(""),
		Contato:    strings.TrimSpace(contato),
		Nome:       nome,
		Checkin:    checkinMarcador == "ok",
		Items:      items,
		Produtos:   produtos,
		ExtraCargo: extraCentavos,
		Pagamentos: pagamentos,
	}, nil, false, nil
}

// quantidadeLida é o resultado do parse de uma célula de quantidade.
// Exatamente um de {inteiro sozinho, inteiro+infantil, fracionaria} descreve
// o valor — nunca fracionaria E infantil ao mesmo tempo.
type quantidadeLida struct {
	inteiro int
	// infantil é true quando a parte fracionária da célula é exatamente .5 —
	// "1 adulto inteiro + 1 infantil (meia-porção)" na convenção da própria
	// planilha (AD-056: almoco.xlsx não tem coluna própria pra infantil, e
	// esse é o único jeito de representar isso numa única célula de
	// quantidade). `inteiro` já vem só com a parte inteira; o infantil em si
	// é sempre quantidade 1 (nunca 2+ nesta planilha).
	infantil bool
	// fracionaria é true para qualquer fração que NÃO seja .5 (ex.: 2.3) —
	// essa continua sem decomposição conhecida e é sempre recusada.
	fracionaria bool
}

func lerQuantidade(pln Planilha, aba, eixo string) (quantidadeLida, error) {
	cru, err := celulaCrua(pln, aba, eixo)
	if err != nil {
		return quantidadeLida{}, err
	}
	cru = strings.TrimSpace(strings.ReplaceAll(cru, ",", "."))
	if cru == "" {
		return quantidadeLida{}, nil
	}
	valor, err := strconv.ParseFloat(cru, 64)
	if err != nil {
		// Sem interpolar `cru` — coordenada nunca conteúdo (Architect.md §D8).
		return quantidadeLida{}, fmt.Errorf("importacao: %s!%s: valor não é uma quantidade válida", aba, eixo)
	}
	inteiro := math.Trunc(valor)
	if valor == inteiro {
		return quantidadeLida{inteiro: int(valor)}, nil
	}
	// AD-056: só a fração .5 decompõe (1 adulto + 1 infantil). Qualquer outra
	// fração (ex. 2.3) não tem decomposição conhecida — comparação com
	// epsilon porque valor veio de ParseFloat de texto decimal.
	if math.Abs(valor-inteiro-0.5) < 1e-9 {
		return quantidadeLida{inteiro: int(inteiro), infantil: true}, nil
	}
	return quantidadeLida{fracionaria: true}, nil
}

var produtosAlmoco = []struct {
	Coluna string
	Nome   string
}{
	{colDoce, "Doce"},
	{colOther, "Other"},
	{colAgua, "Agua"},
	{colRefri, "Refri"},
	{colGuarana, "Guaraná"},
}

func lerProdutosAlmoco(pln Planilha, aba string, linha int) ([]ProdutoAlmoco, error) {
	var produtos []ProdutoAlmoco
	for _, p := range produtosAlmoco {
		q, err := lerQuantidade(pln, aba, fmt.Sprintf("%s%d", p.Coluna, linha))
		if err != nil {
			return nil, err
		}
		// Bebidas não têm conceito de infantil/meia-porção (AD-056 é
		// escopo estreito ao prato principal dine-in) — .5 aqui continua
		// recusado, tanto a fração "válida" (q.infantil) quanto qualquer
		// outra (q.fracionaria).
		if q.fracionaria || q.infantil {
			return nil, fmt.Errorf("importacao: %s!%s%d: %s", aba, p.Coluna, linha, MotivoQuantidadeFracionaria)
		}
		if q.inteiro > 0 {
			produtos = append(produtos, ProdutoAlmoco{Nome: p.Nome, Categoria: "bebida", Quantidade: q.inteiro})
		}
	}
	return produtos, nil
}

var pagamentosAlmoco = []struct {
	Coluna string
	Metodo string
}{
	{colDinheiro, "dinheiro"},
	{colSquare, "square"},
	{colEtransfer, "etransfer"},
}

func lerPagamentosAlmoco(pln Planilha, aba string, linha int) ([]PagamentoAlmoco, error) {
	var pagamentos []PagamentoAlmoco
	for _, p := range pagamentosAlmoco {
		cru, err := celulaCrua(pln, aba, fmt.Sprintf("%s%d", p.Coluna, linha))
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(cru) == "" {
			continue
		}
		centavos, err := paraCentavos(cru)
		if err != nil {
			return nil, fmt.Errorf("importacao: %s!%s%d: %w", aba, p.Coluna, linha, err)
		}
		if centavos > 0 {
			pagamentos = append(pagamentos, PagamentoAlmoco{Metodo: p.Metodo, Centavos: centavos})
		}
	}
	return pagamentos, nil
}
