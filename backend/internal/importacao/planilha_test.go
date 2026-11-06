package importacao

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/googlesheets"
)

// Fixtures são geradas EM CÓDIGO via googlesheets.DeMatriz — não existe
// nenhum arquivo binário de fixture commitado, nem rede, nem disco
// (Architect.md §Plano de testes, §D2 "DeMatriz não é detalhe de teste").
// Fecha estruturalmente o vetor "copiei três linhas pra testar o parser":
// não há onde colar dado real, porque não há arquivo para editar.

var eixoTesteRegexp = regexp.MustCompile(`^([A-Za-z]+)([0-9]+)$`)

// eixoParaIndiceTeste replica, só para montar fixture de teste, a mesma
// aritmética base-26 bijetiva de googlesheets (que é interna àquele
// pacote e não pode ser importada daqui). "B4" → (3, 1) 0-based.
func eixoParaIndiceTeste(t *testing.T, eixo string) (linha, coluna int) {
	t.Helper()
	m := eixoTesteRegexp.FindStringSubmatch(eixo)
	if m == nil {
		t.Fatalf("eixo A1 inválido na fixture de teste: %q", eixo)
	}
	col := 0
	for _, r := range strings.ToUpper(m[1]) {
		col = col*26 + int(r-'A'+1)
	}
	lin, err := strconv.Atoi(m[2])
	if err != nil {
		t.Fatalf("linha inválida no eixo de teste: %q", eixo)
	}
	return lin - 1, col - 1
}

// matrizDeCelulas monta a matriz [][]string de uma aba a partir de um mapa
// eixo A1 → valor — o equivalente, para fixture, do que SetCellStr fazia
// contra um *excelize.File em memória.
func matrizDeCelulas(t *testing.T, celulas map[string]string) [][]string {
	t.Helper()
	maxLinha, maxColuna := -1, -1
	posicoes := make(map[[2]int]string, len(celulas))
	for eixo, valor := range celulas {
		linha, coluna := eixoParaIndiceTeste(t, eixo)
		posicoes[[2]int{linha, coluna}] = valor
		if linha > maxLinha {
			maxLinha = linha
		}
		if coluna > maxColuna {
			maxColuna = coluna
		}
	}
	matriz := make([][]string, maxLinha+1)
	for i := range matriz {
		matriz[i] = make([]string, maxColuna+1)
	}
	for pos, valor := range posicoes {
		matriz[pos[0]][pos[1]] = valor
	}
	return matriz
}

// novaPlanilhaFixture monta um Planilha (via googlesheets.DeMatriz) com UMA
// aba — o equivalente do antigo novaPlanilhaFixture(*excelize.File).
func novaPlanilhaFixture(t *testing.T, aba string, celulas map[string]string) (Planilha, string) {
	t.Helper()
	matriz := matrizDeCelulas(t, celulas)
	return googlesheets.DeMatriz([]string{aba}, map[string][][]string{aba: matriz}), "fixture.xlsx"
}

// --- normalizarData ---

func TestNormalizarData_SerialDoExcel(t *testing.T) {
	// 46047 = 2026-01-25 (serial do sistema de datas do Excel/Sheets, base 1899-12-30).
	got, err := normalizarData("46047")
	if err != nil {
		t.Fatalf("normalizarData: %v", err)
	}
	if got != "2026-01-25" {
		t.Fatalf("got %q, want 2026-01-25", got)
	}
}

func TestNormalizarData_TextoComZeroALeft(t *testing.T) {
	got, err := normalizarData("25/01/2026")
	if err != nil {
		t.Fatalf("normalizarData: %v", err)
	}
	if got != "2026-01-25" {
		t.Fatalf("got %q, want 2026-01-25", got)
	}
}

func TestNormalizarData_TextoSemZeroALeft(t *testing.T) {
	got, err := normalizarData("3/4/2026")
	if err != nil {
		t.Fatalf("normalizarData: %v", err)
	}
	if got != "2026-04-03" {
		t.Fatalf("got %q, want 2026-04-03", got)
	}
}

func TestNormalizarData_DataHoraComFuso(t *testing.T) {
	got, err := normalizarData("2026-05-31T14:30:00-04:00")
	if err != nil {
		t.Fatalf("normalizarData: %v", err)
	}
	if got != "2026-05-31" {
		t.Fatalf("got %q, want 2026-05-31", got)
	}
}

func TestNormalizarData_JaISO(t *testing.T) {
	got, err := normalizarData("2026-02-22")
	if err != nil {
		t.Fatalf("normalizarData: %v", err)
	}
	if got != "2026-02-22" {
		t.Fatalf("got %q, want 2026-02-22", got)
	}
}

func TestNormalizarData_Ambigua_Recusa(t *testing.T) {
	casos := []string{"", "não é data", "2026-13-45", "quarta-feira"}
	for _, c := range casos {
		if _, err := normalizarData(c); err == nil {
			t.Errorf("normalizarData(%q) deveria recusar (ambígua)", c)
		}
	}
}

// --- paraCentavos ---

func TestParaCentavos_DecimalExato(t *testing.T) {
	casos := map[string]int{
		"25.00":  2500,
		"25":     2500,
		"25,50":  2550,
		"0.05":   5,
		"25.5":   2550,
		"25.500": 2550,
	}
	for entrada, esperado := range casos {
		got, err := paraCentavos(entrada)
		if err != nil {
			t.Errorf("paraCentavos(%q): %v", entrada, err)
			continue
		}
		if got != esperado {
			t.Errorf("paraCentavos(%q) = %d, want %d", entrada, got, esperado)
		}
	}
}

func TestParaCentavos_NaoConverteExato_Recusa(t *testing.T) {
	casos := []string{"25.505", "25.999", "não é dinheiro"}
	for _, c := range casos {
		if _, err := paraCentavos(c); err == nil {
			t.Errorf("paraCentavos(%q) deveria recusar (não converte exato)", c)
		}
	}
}

// --- ResolverColunas ---

func TestResolverColunas_OK(t *testing.T) {
	f, _ := novaPlanilhaFixture(t, "aba1", map[string]string{
		"A1": "Contato", "B1": "Nome",
	})
	got, err := ResolverColunas(f, "fixture.xlsx", "aba1", 1, []string{"Contato", "Nome"})
	if err != nil {
		t.Fatalf("ResolverColunas: %v", err)
	}
	if got["Contato"] != "A" || got["Nome"] != "B" {
		t.Fatalf("got %+v, want Contato=A Nome=B", got)
	}
}

// TestResolverColunas_CabecalhoDeslocado_AindaResolve prova a razão de existir
// deste mecanismo (2026-09-06, AD-053): membros.xlsx ganhou uma coluna nova e
// "ID Membro" pulou de A1 para B1 sem aviso. O contrato real sempre foi o
// TEXTO do cabeçalho, nunca a posição — uma coluna inserida antes não deveria
// quebrar o import.
func TestResolverColunas_CabecalhoDeslocado_AindaResolve(t *testing.T) {
	f, _ := novaPlanilhaFixture(t, "aba1", map[string]string{
		"A1": "Coluna Nova", "B1": "Contato", "C1": "Nome",
	})
	got, err := ResolverColunas(f, "fixture.xlsx", "aba1", 1, []string{"Contato", "Nome"})
	if err != nil {
		t.Fatalf("ResolverColunas: %v", err)
	}
	if got["Contato"] != "B" || got["Nome"] != "C" {
		t.Fatalf("got %+v, want Contato=B Nome=C (deslocadas pela coluna nova em A)", got)
	}
}

func TestResolverColunas_CabecalhoAusente_RecusaAbaInteira(t *testing.T) {
	f, _ := novaPlanilhaFixture(t, "aba1", map[string]string{
		"A1": "Contato", "B1": "NomeCompleto", // "Nome" não existe em lugar nenhum
	})
	_, err := ResolverColunas(f, "fixture.xlsx", "aba1", 1, []string{"Contato", "Nome"})
	if err == nil {
		t.Fatal("esperava recusa por cabeçalho ausente")
	}
}
