// Package googlesheets é um cliente read-only genérico para o Google
// Sheets — infraestrutura de conexão, sem regra de negócio (Architect.md
// §D2, AD-059). Nada aqui menciona Almoço, Atendimento, Membros, importação,
// carga ou dados-reais/; se um dia mencionar, o pacote deixou de ser a peça
// reutilizável que a dona pediu.
package googlesheets

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// celulaParaString converte o valor JSON-decodificado que a Sheets API
// devolve para uma célula (Architect.md §D3) na mesma string CRUA que o
// excelize entregava com RawCellValue: true. A tabela é fechada e cada ramo
// tem um motivo:
//
//   - string: devolvida tal como veio, SEM trim — os parsers de
//     internal/importacao já fazem o próprio TrimSpace; aparar aqui mudaria a
//     semântica de uma célula com espaço.
//   - float64: strconv.FormatFloat(v, 'f', -1, 64) — 'f' nunca usa notação
//     científica; -1 dá a representação mais curta que faz round-trip.
//     Proibido fmt.Sprintf("%v"/"%g", ...): um serial grande sairia em
//     notação científica e quebraria paraCentavos/normalizarData em
//     silêncio (Architect.md §D3).
//   - bool: "TRUE"/"FALSE", explícito — nunca "true"/"1".
//   - nil (célula vazia/ausente): "".
//   - qualquer outro tipo: erro nomeando só o TIPO Go, nunca o valor — não
//     deveria acontecer (encoding/json sem UseNumber() só produz os quatro
//     tipos acima para uma célula), e se acontecer é rede de segurança, não
//     caso esperado.
func celulaParaString(v interface{}) (string, error) {
	switch t := v.(type) {
	case nil:
		return "", nil
	case string:
		return t, nil
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64), nil
	case bool:
		if t {
			return "TRUE", nil
		}
		return "FALSE", nil
	default:
		return "", fmt.Errorf("googlesheets: tipo de valor de célula inesperado: %T", v)
	}
}

// eixoRegexp casa um eixo A1 ("A1", "AB14", "ZZ100") em duas partes: letras
// da coluna e dígitos da linha. Qualquer outra coisa é malformada.
var eixoRegexp = regexp.MustCompile(`^([A-Za-z]+)([0-9]+)$`)

// indiceDeEixo converte um eixo A1 ("AB14") no índice de matriz 0-based
// (linha, coluna) — "AB14" → (13, 27): linha 14 é índice 13; coluna AB
// (base-26 bijetiva: A=1 … Z=26, AA=27, AB=28) é índice 27.
//
// Invariante que este pacote assume (Architect.md §D3, "invariante do
// índice"): toda faixa buscada começa em A1, então índice de matriz i =
// linha i+1 e índice j = coluna j+1, sem offset guardado.
func indiceDeEixo(eixo string) (linha, coluna int, err error) {
	m := eixoRegexp.FindStringSubmatch(eixo)
	if m == nil {
		return 0, 0, fmt.Errorf("googlesheets: eixo A1 inválido: %q", eixo)
	}
	numColuna, err := colunaLetraParaNumero(strings.ToUpper(m[1]))
	if err != nil {
		return 0, 0, err
	}
	numLinha, err := strconv.Atoi(m[2])
	if err != nil || numLinha < 1 {
		return 0, 0, fmt.Errorf("googlesheets: linha inválida no eixo %q", eixo)
	}
	return numLinha - 1, numColuna - 1, nil
}

// colunaLetraParaNumero converte a letra de uma coluna ("A".."Z", "AA".."ZZ",
// ...) para o número 1-based da coluna, em base-26 BIJETIVA (não há dígito
// zero: A=1 … Z=26, AA=27). É a mesma aritmética que excelize.
// ColumnNameToNumber implementa — reescrita aqui em ~25 linhas de stdlib
// para este pacote não importar excelize (Architect.md §D2: um pacote
// genérico de Google Sheets que arrasta uma lib de .xlsx é cheiro).
func colunaLetraParaNumero(letras string) (int, error) {
	if letras == "" {
		return 0, fmt.Errorf("googlesheets: coluna vazia no eixo A1")
	}
	n := 0
	for _, r := range letras {
		if r < 'A' || r > 'Z' {
			return 0, fmt.Errorf("googlesheets: coluna inválida no eixo A1: %q", letras)
		}
		n = n*26 + int(r-'A'+1)
	}
	return n, nil
}
