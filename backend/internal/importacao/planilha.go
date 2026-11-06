package importacao

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// Planilha é a fonte de célula CRUA que todo parser do importador consome.
// Dois métodos, porque dois é toda a dependência que os parsers têm do
// formato da fonte (Analyst.md §Q3, Architect.md §D1) — trocar .xlsx por
// Google Sheets é trocar a implementação desta interface, e mais nada.
//
// Por que não há um terceiro método (Abas()): a Fase 2 desenhou três,
// derivando o terceiro do único sítio de GetSheetList() em almoco.go. Mas
// §D5 elimina esse sítio — a descoberta de abas da planilha viva é feita por
// googlesheets.Cliente.ListarAbas ANTES do batchGet (não dá para baixar uma
// aba cujo nome não se conhece), e a lista resultante viaja como
// FonteLida.Abas (executar.go), nunca como método desta interface. Um
// método Abas() aqui seria o convite para reescrever "for _, aba :=
// range p.Abas()" dentro de um parser — exatamente o laço que §D5 existe
// para matar nas fontes que ainda usam GuardaDeAbas (Atendimento, Membros).
// Para o Almoço (AD-071, §D15), a proteção deixou de ser "nome esperado"
// (GuardaDeAbas): só a primeira aba visível é baixada e chega em
// FonteLida.Abas, e ela passa pela validação de conteúdo (A1 + T4, em
// validarAbaEventoAlmoco) antes de virar evento — falhar é erro fatal.
// `googlesheets.Snapshot` continua expondo Abas() — lá ele é parte da
// superfície genérica do pacote, usada pelo Hash(); o que muda é só o que
// este CONSUMIDOR declara precisar.
//
// backend/internal/googlesheets.Snapshot satisfaz esta interface
// ESTRUTURALMENTE, sem nunca a importar — o consumidor define a interface,
// não o provedor (idioma Go), e é o que mantém internal/googlesheets
// ignorante de internal/importacao (AD-059).
type Planilha interface {
	// Celula devolve o valor CRU de uma célula por eixo A1 ("B14") — nunca o
	// formatado. Célula vazia ou fora da área preenchida devolve "" sem
	// erro; aba inexistente é erro nomeando a aba.
	Celula(aba, eixo string) (string, error)

	// Linhas devolve as linhas da aba, sem as linhas e colunas vazias de
	// cauda — é o que os parsers usam para contar linhas e para ler a linha
	// de cabeçalho. Linhas podem ter comprimentos diferentes entre si.
	Linhas(aba string) ([][]string, error)
}

// celulaCrua lê o valor CRU de uma célula — nunca o formatado. Toda leitura
// do importador passa por aqui (Architect.md §D1). Com fonte viva, o
// contrato equivalente a RawCellValue é pedir UNFORMATTED_VALUE à Sheets API
// (googlesheets.Cliente.Baixar, §D3) — sem isso, o valor viria formatado
// com o locale da planilha (uma data guardada como serial 46047 voltaria
// como a string que a UI mostraria, e um número com formato de moeda
// voltaria com símbolo), o que tornaria a normalização de data/dinheiro
// dependente do locale de quem editou a planilha.
func celulaCrua(p Planilha, aba, eixo string) (string, error) {
	v, err := p.Celula(aba, eixo)
	if err != nil {
		return "", fmt.Errorf("importacao: lendo %s!%s: %w", aba, eixo, err)
	}
	return v, nil
}

// ResolverColunas localiza, por TEXTO (nunca posição), a coluna de cada
// cabeçalho esperado na linha `linha` da aba `aba` — devolve um mapa texto
// do cabeçalho → letra da coluna ("A", "B", ...). Uma planilha que ganha,
// perde ou reordena colunas não quebra o import, contanto que os cabeçalhos
// esperados continuem presentes em algum lugar da linha, com o texto exato
// (2026-09-06: "ID Membro" mudou de posição em membros.xlsx sem aviso — a
// posição nunca foi o contrato real, o texto do cabeçalho é). Recusa a ABA
// INTEIRA nomeando o PRIMEIRO cabeçalho esperado que não foi encontrado —
// cabeçalho é contrato de integração (Analyst.md §R11): uma planilha
// reorganizada em silêncio não deve produzir dado no lugar errado.
func ResolverColunas(p Planilha, arquivo, aba string, linha int, esperado []string) (map[string]string, error) {
	linhas, err := p.Linhas(aba)
	if err != nil {
		return nil, fmt.Errorf("importacao: %s/%q: %w", arquivo, aba, err)
	}
	if linha > len(linhas) {
		return nil, fmt.Errorf(
			"importacao: %s/%q: linha de cabeçalho %d não existe — %s",
			arquivo, aba, linha, MotivoCabecalhoAusente,
		)
	}

	colunaPorTexto := make(map[string]string, len(linhas[linha-1]))
	for i, valor := range linhas[linha-1] {
		texto := strings.TrimSpace(valor)
		if texto == "" {
			continue
		}
		if _, existe := colunaPorTexto[texto]; existe {
			continue // primeira ocorrência vence — cabeçalho duplicado não é o caso previsto aqui
		}
		coluna, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return nil, err
		}
		colunaPorTexto[texto] = coluna
	}

	resolvido := make(map[string]string, len(esperado))
	for _, cabecalho := range esperado {
		coluna, ok := colunaPorTexto[cabecalho]
		if !ok {
			return nil, fmt.Errorf(
				"importacao: %s/%q: cabeçalho %q não encontrado na linha %d — %s",
				arquivo, aba, cabecalho, linha, MotivoCabecalhoAusente,
			)
		}
		resolvido[cabecalho] = coluna
	}
	return resolvido, nil
}

const isoDateLayout = "2006-01-02"

// normalizarData converte um valor CRU de célula de data para ISO
// YYYY-MM-DD. Cobre os formatos que as três planilhas realmente usam
// (Analyst.md §Esquema descoberto): serial numérico do Excel/Sheets; texto
// dd/MM/yyyy com ou sem zero à esquerda (o layout de referência do Go com
// elementos de um dígito — "2/1/2006" — aceita as duas formas); e
// data-hora com fuso (RFC3339 e a variante com espaço). Qualquer valor que
// não bata em NENHUM desses formatos é AMBÍGUO e é recusado — nunca
// adivinhado (Analyst.md §Edge cases).
//
// Distinção número-vs-texto: tentada por strconv.ParseFloat, não por um tipo
// de célula explícito — com UNFORMATTED_VALUE (Architect.md §D3), o valor
// cru de uma célula de data já é só o número (serial) ou só o texto
// digitado, então a tentativa de parse já basta para as três planilhas
// fonte desta feature (só serial ou só dd/MM/yyyy, nunca um texto puramente
// numérico tentando representar uma data).
//
// NENHUM erro devolvido por esta função interpola o valor cru da célula —
// só coordenada e motivo de conjunto fechado (Architect.md §D8, "coordenada
// nunca conteúdo"; provado por redacao_test.go). O chamador que quer dizer
// ONDE a data ambígua estava usa a Coordenada da célula, não o texto dela.
func normalizarData(valorCru string) (string, error) {
	valorCru = strings.TrimSpace(valorCru)
	if valorCru == "" {
		return "", fmt.Errorf("importacao: %s", MotivoDataAmbigua)
	}

	if serial, err := strconv.ParseFloat(valorCru, 64); err == nil {
		// O Sheets conta dias desde 1899-12-30 (DateTimeRenderOption,
		// documentação oficial) — a MESMA época que ExcelDateToTime(serial,
		// false) implementa. Continua sendo a conversão certa (Architect.md
		// §D1, "o que sobra de excelize").
		t, err := excelize.ExcelDateToTime(serial, false)
		if err != nil {
			return "", fmt.Errorf("importacao: serial de data inválido: %s", MotivoDataAmbigua)
		}
		return t.Format(isoDateLayout), nil
	}

	if t, err := time.Parse(isoDateLayout, valorCru); err == nil {
		return t.Format(isoDateLayout), nil
	}

	// dd/MM/yyyy — "2/1/2006" é variável em largura no parser de referência
	// do Go: aceita "3/4/2026" e "03/04/2026" com o MESMO layout.
	if t, err := time.Parse("2/1/2006", valorCru); err == nil {
		return t.Format(isoDateLayout), nil
	}

	// data-hora com fuso.
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05 -0700", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, valorCru); err == nil {
			return t.Format(isoDateLayout), nil
		}
	}

	return "", fmt.Errorf("importacao: %s", MotivoDataAmbigua)
}

// paraCentavos converte um valor monetário CRU (decimal com "." ou ",") para
// centavos (int). Recusa qualquer valor que não converta em centavos EXATOS
// — arredondar dinheiro em silêncio é o pior default possível aqui
// (Architect.md §Plano de testes).
//
// Mesma disciplina de normalizarData: nenhum erro devolvido interpola o
// valor cru — só o motivo de conjunto fechado.
func paraCentavos(valorCru string) (int, error) {
	valorCru = strings.TrimSpace(valorCru)
	if valorCru == "" {
		return 0, fmt.Errorf("importacao: %s", MotivoDinheiroNaoConverte)
	}
	valorCru = strings.ReplaceAll(valorCru, ",", ".")

	partes := strings.SplitN(valorCru, ".", 2)
	inteiro, err := strconv.Atoi(partes[0])
	if err != nil {
		return 0, fmt.Errorf("importacao: %s", MotivoDinheiroNaoConverte)
	}

	centavos := 0
	if len(partes) == 2 {
		frac := partes[1]
		if len(frac) > 2 {
			for _, r := range frac[2:] {
				if r != '0' {
					return 0, fmt.Errorf("importacao: %s", MotivoDinheiroNaoConverte)
				}
			}
			frac = frac[:2]
		}
		for len(frac) < 2 {
			frac += "0"
		}
		centavos, err = strconv.Atoi(frac)
		if err != nil {
			return 0, fmt.Errorf("importacao: %s", MotivoDinheiroNaoConverte)
		}
	}

	if inteiro < 0 {
		return inteiro*100 - centavos, nil
	}
	return inteiro*100 + centavos, nil
}
