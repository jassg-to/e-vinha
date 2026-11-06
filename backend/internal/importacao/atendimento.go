package importacao

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// excelize é mantido neste arquivo só pelas funções PURAS, sem I/O, que
// continuam corretas com fonte viva: ColumnNumberToName/ColumnNameToNumber
// (aritmética de eixo A1, planilha.go/Architect.md §D1). Nenhuma leitura de
// arquivo acontece mais aqui.

// --- AF 2026 (agendamentos) ---

const (
	linhaCabecalhoAF    = 2 // cabeçalho real — linha 1 é só título (Analyst.md §Esquema)
	linhaPrimeiroDadoAF = 3

	colAtendente    = "Atendente"
	colNomeAtendido = "NOME ATENDIDO"
	colWhatsapp     = "WHATSAPP"
	colDataAF       = "Data"
	colHorarioAF    = "Horário"
	colStatusAF     = "Status"
	colAnotacaoAF   = "Anotação"
)

var cabecalhoAF = []string{
	colAtendente, colNomeAtendido, colWhatsapp, colDataAF, colHorarioAF, colStatusAF, colAnotacaoAF,
}

// statusPlanilhaAF → status do modelo (Architect.md §Modelo de dados,
// Analyst.md R9/R10). "walk-in" não vira Status — vira o próprio Walkin=true.
var statusPlanilhaParaModelo = map[string]string{
	"atendido":   "realizado",
	"ausente":    "no-show",
	"confirmado": "confirmado",
	"remarcado":  "remarcado",
}

// slotsValidosAF são os quatro slots fixos (18:10/18:35/19:00/19:30) —
// espelha atendimento.validSlots sem importar o pacote (o parser não se
// acopla aos tipos de wire do service).
var slotsValidosAF = map[string]bool{"18:10": true, "18:35": true, "19:00": true, "19:30": true}

// slotForcadoSemHorario é o slot atribuído a uma linha real (não-walkin) sem
// horário reconhecível — decisão da dona (2026-09-07, AD-055), reverte a
// leitura original do Analyst.md ("RECUSA ESPERADA... é o achado de produto,
// não um defeito do importador", §Comportamento) para estas 45 linhas (24%
// dos atendimentos reais). Preservar PRESENÇA (a pessoa foi atendida) importa
// mais, pro caso de uso desta carga, do que preservar a ausência de horário
// como sinal de "não sabemos quando". `HorarioForcado` marca cada linha
// atribuída assim para o relatório — nunca silencioso.
const slotForcadoSemHorario = "18:10"

var faixaHorarioRegexp = regexp.MustCompile(`^(.+?)\s*-\s*.+$`)

// AgendamentoAF é uma linha real (com nome, ou incompleta) da aba "AF 2026".
type AgendamentoAF struct {
	Coord     Coordenada
	Atendente string // herdado por preenchimento — pode ser "" se nunca preenchido até aqui
	// CoordAtendente é a coordenada da OCORRÊNCIA de identidade do atendente
	// (Architect.md §D1, harden R2-B4) — mesma linha do agendamento, coluna
	// "Atendente" (col[colAtendente]): só o parser conhece essa letra. Como
	// Atendente é herdado por preenchimento, a coordenada aponta para a
	// linha do agendamento, não para a célula (possivelmente vazia) onde o
	// nome foi escrito de fato — é o que garante coordenada única por
	// ocorrência (distinta de Coord, que não tem Coluna preenchida).
	CoordAtendente Coordenada
	NomeAtendido   string
	Whatsapp       string
	Data           string // ISO
	Slot           string // "" se ausente/não reconhecido
	Walkin         bool
	// HorarioForcado marca uma linha SEM horário reconhecível (não-walkin)
	// cujo Slot foi atribuído para slotForcadoSemHorario em vez de recusada
	// (AD-055) — o escritor usa isto só para gerar o Aviso correspondente.
	// Capacidade do slot não é mais barreira (AD-072), então não há bypass.
	HorarioForcado bool
	Status         string // "" = sem status (nasce "agendado", R9)
	Notes          string // NUNCA aparece em relatório/log/erro (Analyst.md R14)
}

// ParseAtendimentoAF lê a aba "AF 2026" inteira. Devolve as linhas reais
// (Reservas análogas — aqui Agendamentos) e as Ocorrencias de recusa (só
// linha incompleta sem nome — linha real sem horário e não-walkin não é mais
// recusa, AD-055: vira agendamento com Slot forçado, `HorarioForcado=true`).
func ParseAtendimentoAF(pln Planilha, arquivo, aba string) ([]AgendamentoAF, []Ocorrencia, error) {
	col, err := ResolverColunas(pln, arquivo, aba, linhaCabecalhoAF, cabecalhoAF)
	if err != nil {
		return nil, nil, err
	}

	linhas, err := pln.Linhas(aba)
	if err != nil {
		return nil, nil, fmt.Errorf("importacao: %s/%q: %w", arquivo, aba, err)
	}

	var agendamentos []AgendamentoAF
	var ocorrencias []Ocorrencia
	atendenteAtual := ""

	for linha := linhaPrimeiroDadoAF; linha <= len(linhas); linha++ {
		eixo := func(col string) string { return fmt.Sprintf("%s%d", col, linha) }
		coord := func(col string) Coordenada { return Coordenada{Arquivo: arquivo, Aba: aba, Linha: linha, Coluna: col} }

		atendenteCru, err := celulaCrua(pln, aba, eixo(col[colAtendente]))
		if err != nil {
			return nil, nil, err
		}
		if strings.TrimSpace(atendenteCru) != "" {
			atendenteAtual = strings.TrimSpace(atendenteCru)
		}

		nome, err := celulaCrua(pln, aba, eixo(col[colNomeAtendido]))
		if err != nil {
			return nil, nil, err
		}
		nome = strings.TrimSpace(nome)

		horarioCru, err := celulaCrua(pln, aba, eixo(col[colHorarioAF]))
		if err != nil {
			return nil, nil, err
		}
		horarioCru = strings.TrimSpace(horarioCru)

		statusCru, err := celulaCrua(pln, aba, eixo(col[colStatusAF]))
		if err != nil {
			return nil, nil, err
		}
		statusCru = strings.TrimSpace(statusCru)

		if nome == "" && horarioCru == "" && statusCru == "" {
			continue // template: grade pré-impressa, nunca preenchida
		}

		if nome == "" {
			// registro genuinamente incompleto (Analyst.md: "1 sem nome mas
			// com horário e status") — recusa de uma linha.
			ocorrencias = append(ocorrencias, Ocorrencia{Coord: coord(col[colNomeAtendido]), Motivo: "linha sem NOME ATENDIDO, mas com horário ou status preenchido"})
			continue
		}

		whatsapp, err := celulaCrua(pln, aba, eixo(col[colWhatsapp]))
		if err != nil {
			return nil, nil, err
		}

		dataCru, err := celulaCrua(pln, aba, eixo(col[colDataAF]))
		if err != nil {
			return nil, nil, err
		}
		data, err := normalizarData(dataCru)
		if err != nil {
			return nil, nil, fmt.Errorf("importacao: %s/%q linha %d coluna %s (Data): %w", arquivo, aba, linha, col[colDataAF], err)
		}

		anotacaoCru, err := celulaCrua(pln, aba, eixo(col[colAnotacaoAF]))
		if err != nil {
			return nil, nil, err
		}
		anotacaoCru = strings.TrimSpace(anotacaoCru)

		status := statusCru
		notes := anotacaoCru
		// R10: Anotação com valor de enum de Status, na ausência de Status —
		// trata como Status, e notes fica vazio para não vazar a anotação.
		if status == "" {
			if _, ehEnum := statusPlanilhaParaModelo[anotacaoCru]; ehEnum {
				status = anotacaoCru
				notes = ""
			} else if anotacaoCru == "walk-in" {
				status = "walk-in"
				notes = ""
			}
		}

		walkin := status == "walk-in"

		slot := ""
		if horarioCru != "" {
			s, err := parseFaixaHorarioAF(horarioCru)
			if err == nil && slotsValidosAF[s] {
				slot = s
			}
		}

		horarioForcado := false
		if !walkin && slot == "" {
			slot = slotForcadoSemHorario
			horarioForcado = true
		}

		statusModelo := ""
		if status != "" && status != "walk-in" {
			if traduzido, ok := statusPlanilhaParaModelo[status]; ok {
				statusModelo = traduzido
			} else {
				statusModelo = status // confirmado/remarcado já batem 1:1
			}
		}

		agendamentos = append(agendamentos, AgendamentoAF{
			Coord:          coord(""),
			Atendente:      atendenteAtual,
			CoordAtendente: coord(col[colAtendente]),
			NomeAtendido:   nome,
			Whatsapp:       strings.TrimSpace(whatsapp),
			Data:           data,
			Slot:           slot,
			Walkin:         walkin,
			HorarioForcado: horarioForcado,
			Status:         statusModelo,
			Notes:          notes,
		})
	}

	return agendamentos, ocorrencias, nil
}

func parseFaixaHorarioAF(faixa string) (string, error) {
	m := faixaHorarioRegexp.FindStringSubmatch(faixa)
	if m == nil {
		return "", fmt.Errorf("horário não reconhecido")
	}
	inicio := strings.TrimSpace(m[1])
	t, err := time.Parse("3:04 PM", inicio)
	if err != nil {
		return "", fmt.Errorf("horário de início não reconhecido")
	}
	return t.Format("15:04"), nil
}

// --- Passe 2026 (passes avulsos) ---

const (
	linhaMesesPasse        = 1
	linhaCabecalhoPasse    = 3
	linhaPrimeiroDadoPasse = 4
	colNomeAtendidoPasse   = "A"
	colPassesTotal         = "B"
	colPrimeiraSessao      = "C"
)

// mesesAbreviadosPasse aceita pt-BR e inglês: a linha 1 da "Passe 2026" viva
// está em inglês ("January"…), achado da verificação ao vivo (Passo 23,
// 2026-09-23). Só com pt-BR nenhuma coluna de sessão resolvia e os passes
// sumiam inteiros, em silêncio.
var mesesAbreviadosPasse = map[string]int{
	"janeiro": 1, "fevereiro": 2, "março": 3, "abril": 4, "maio": 5, "junho": 6,
	"julho": 7, "agosto": 8, "setembro": 9, "outubro": 10, "novembro": 11, "dezembro": 12,
	"january": 1, "february": 2, "march": 3, "april": 4, "may": 5, "june": 6,
	"july": 7, "august": 8, "september": 9, "october": 10, "november": 11, "december": 12,
}

var anoNoNomeDaAbaRegexp = regexp.MustCompile(`\d{4}`)

// PasseAvulso é uma ocorrência de "1" na matriz de presença — um Passe
// avulso (prescricaoId="", appointmentId="" — BR-AF-PSS-010, Analyst.md R3).
type PasseAvulso struct {
	Coord        Coordenada
	NomeAtendido string
	SessionDate  string // ISO
}

// ParseAtendimentoPasse lê a aba "Passe 2026": matriz de presença, cabeçalho
// real na linha 3, colunas C em diante = sessões semanais. Cada "1" vira um
// PasseAvulso.
//
// Mês da coluna: célula vazia na linha 1 HERDA o mês da última célula
// preenchida à esquerda (formato real: "January" em C1, D1 vazia, "February"
// em E1 — mesclagem). Texto NÃO vazio que não é mês reconhecido ("Sept",
// "TOTAL PASSES") invalida a herança até o próximo mês reconhecido: coluna
// com dia na linha 3 sob mês inválido (ou sem nenhum mês antes dela) não é
// datada com o mês anterior — vira Recusa (MotivoMesNaoReconhecido) na
// coordenada da célula de mês da coluna, e só se a coluna tem marcação "1"
// (sem marcação não há passe a perder). Coluna sem dia na linha 3 (total)
// nunca é sessão nem recusa.
func ParseAtendimentoPasse(pln Planilha, arquivo, aba string) ([]PasseAvulso, []Ocorrencia, error) {
	ano := anoDoNomeDaAba(aba)
	if ano == 0 {
		return nil, nil, fmt.Errorf("importacao: %s/%q: não foi possível extrair o ano do nome da aba", arquivo, aba)
	}

	cabecalho, err := pln.Linhas(aba)
	if err != nil {
		return nil, nil, fmt.Errorf("importacao: %s/%q: %w", arquivo, aba, err)
	}
	if len(cabecalho) < linhaCabecalhoPasse {
		return nil, nil, fmt.Errorf("importacao: %s/%q: aba não tem linha de cabeçalho esperada (3)", arquivo, aba)
	}

	numColunas := len(cabecalho[linhaCabecalhoPasse-1])
	sessoes := make([]string, 0, numColunas) // índice → data ISO da sessão, "" se não resolvida
	mesAtual := 0
	var colunasSemMes []int // índices de coluna (0-based) com dia mas sem mês válido
	for i := colunaIndice(colPrimeiraSessao); i < numColunas; i++ {
		coluna, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return nil, nil, err
		}
		mesCru, err := celulaCrua(pln, aba, fmt.Sprintf("%s%d", coluna, linhaMesesPasse))
		if err != nil {
			return nil, nil, err
		}
		if mesTxt := strings.TrimSpace(mesCru); mesTxt != "" {
			// Texto presente: ou é mês reconhecido, ou invalida a herança.
			mesAtual = mesesAbreviadosPasse[strings.ToLower(mesTxt)] // 0 se desconhecido
		}
		diaCru, err := celulaCrua(pln, aba, fmt.Sprintf("%s%d", coluna, linhaCabecalhoPasse))
		if err != nil {
			return nil, nil, err
		}
		diaCru = strings.TrimSpace(diaCru)
		if diaCru == "" {
			sessoes = append(sessoes, "")
			continue
		}
		dia, err := strconv.Atoi(diaCru)
		if err != nil {
			sessoes = append(sessoes, "")
			continue
		}
		if mesAtual == 0 {
			colunasSemMes = append(colunasSemMes, i)
			sessoes = append(sessoes, "")
			continue
		}
		sessoes = append(sessoes, fmt.Sprintf("%04d-%02d-%02d", ano, mesAtual, dia))
	}

	// Guarda (decisão da dona, 2026-09-23): se NENHUMA coluna virou sessão
	// mas a matriz tem marcador "1", o layout do cabeçalho mudou — recusa a
	// aba em vez de importar zero passes em silêncio (foi assim que os meses
	// em inglês passaram despercebidos). Não dá para exigir sessão em TODA
	// coluna com "1": a coluna de total no fim é legítima e sem dia.
	algumaSessao := false
	for _, s := range sessoes {
		if s != "" {
			algumaSessao = true
			break
		}
	}
	if !algumaSessao {
		for _, r := range cabecalho[min(linhaPrimeiroDadoPasse-1, len(cabecalho)):] {
			for j := colunaIndice(colPrimeiraSessao); j < len(r); j++ {
				if strings.TrimSpace(r[j]) == "1" {
					return nil, nil, fmt.Errorf(
						"importacao: %s/%q: a matriz tem marcações de passe, mas nenhuma coluna de sessão foi "+
							"reconhecida (mês na linha %d + dia na linha %d) — o cabeçalho mudou de formato",
						arquivo, aba, linhaMesesPasse, linhaCabecalhoPasse,
					)
				}
			}
		}
	}

	var ocorrencias []Ocorrencia
	for _, idx := range colunasSemMes {
		temMarca := false
		for _, r := range cabecalho[min(linhaPrimeiroDadoPasse-1, len(cabecalho)):] {
			if idx < len(r) && strings.TrimSpace(r[idx]) == "1" {
				temMarca = true
				break
			}
		}
		if !temMarca {
			continue
		}
		coluna, err := excelize.ColumnNumberToName(idx + 1)
		if err != nil {
			return nil, nil, err
		}
		ocorrencias = append(ocorrencias, NovaOcorrencia(
			Coordenada{Arquivo: arquivo, Aba: aba, Linha: linhaMesesPasse, Coluna: coluna},
			MotivoMesNaoReconhecido, ""))
	}

	var passes []PasseAvulso
	for linha := linhaPrimeiroDadoPasse; linha <= len(cabecalho); linha++ {
		nome, err := celulaCrua(pln, aba, fmt.Sprintf("%s%d", colNomeAtendidoPasse, linha))
		if err != nil {
			return nil, nil, err
		}
		nome = strings.TrimSpace(nome)
		if nome == "" {
			continue
		}
		for idx := colunaIndice(colPrimeiraSessao); idx < numColunas; idx++ {
			sessaoData := sessoes[idx-colunaIndice(colPrimeiraSessao)]
			if sessaoData == "" {
				continue
			}
			coluna, err := excelize.ColumnNumberToName(idx + 1)
			if err != nil {
				return nil, nil, err
			}
			marcador, err := celulaCrua(pln, aba, fmt.Sprintf("%s%d", coluna, linha))
			if err != nil {
				return nil, nil, err
			}
			if strings.TrimSpace(marcador) == "1" {
				passes = append(passes, PasseAvulso{
					Coord:        Coordenada{Arquivo: arquivo, Aba: aba, Linha: linha, Coluna: coluna},
					NomeAtendido: nome,
					SessionDate:  sessaoData,
				})
			}
		}
	}

	return passes, ocorrencias, nil
}

func anoDoNomeDaAba(aba string) int {
	m := anoNoNomeDaAbaRegexp.FindString(aba)
	if m == "" {
		return 0
	}
	ano, err := strconv.Atoi(m)
	if err != nil {
		return 0
	}
	return ano
}

func colunaIndice(letra string) int {
	n, _ := excelize.ColumnNameToNumber(letra)
	return n - 1
}
