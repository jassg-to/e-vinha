package googlesheets

import "testing"

// --- G2/G3: celulaParaString — tabela de §D3, contra a lib real ---

func TestCelulaParaString_TabelaCompleta(t *testing.T) {
	casos := []struct {
		nome    string
		entrada interface{}
		quer    string
	}{
		{"serial de data", float64(46047), "46047"},
		{"decimal", float64(12.5), "12.5"},
		{"marcador do Passe", float64(1), "1"},
		{"string crua", "texto qualquer", "texto qualquer"},
		{"bool true", true, "TRUE"},
		{"bool false", false, "FALSE"},
		{"nil", nil, ""},
	}
	for _, c := range casos {
		got, err := celulaParaString(c.entrada)
		if err != nil {
			t.Errorf("%s: erro inesperado: %v", c.nome, err)
			continue
		}
		if got != c.quer {
			t.Errorf("%s: got %q, want %q", c.nome, got, c.quer)
		}
	}
}

func TestCelulaParaString_TipoInesperado_Recusa(t *testing.T) {
	if _, err := celulaParaString([]interface{}{"array"}); err == nil {
		t.Fatal("esperava recusa para tipo inesperado (array)")
	}
	if _, err := celulaParaString(map[string]interface{}{"k": "v"}); err == nil {
		t.Fatal("esperava recusa para tipo inesperado (objeto)")
	}
}

// TestCelulaParaString_FloatGrande_NuncaNotacaoCientifica é o teste que pega
// %v/%g: um float64 grande em notação científica quebraria paraCentavos (que
// faz SplitN por "." e Atoi da parte inteira) em silêncio (Architect.md §D3).
func TestCelulaParaString_FloatGrande_NuncaNotacaoCientifica(t *testing.T) {
	got, err := celulaParaString(float64(1234567890123))
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if got != "1234567890123" {
		t.Fatalf("got %q, want %q (decimal completo, nunca notação científica)", got, "1234567890123")
	}
	for _, proibido := range []string{"e+", "e-", "E+"} {
		if contains(got, proibido) {
			t.Fatalf("resultado %q contém notação científica (%q)", got, proibido)
		}
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

// --- G4: eixo A1 → índice de matriz ---

func TestIndiceDeEixo_CasosConhecidos(t *testing.T) {
	casos := []struct {
		eixo       string
		linha, col int
	}{
		{"A1", 0, 0},
		{"Z9", 8, 25},
		{"AA1", 0, 26},
		{"AB14", 13, 27},
		{"ZZ1", 0, 701},
	}
	for _, c := range casos {
		linha, col, err := indiceDeEixo(c.eixo)
		if err != nil {
			t.Errorf("indiceDeEixo(%q): erro inesperado: %v", c.eixo, err)
			continue
		}
		if linha != c.linha || col != c.col {
			t.Errorf("indiceDeEixo(%q) = (%d,%d), want (%d,%d)", c.eixo, linha, col, c.linha, c.col)
		}
	}
}

func TestIndiceDeEixo_Malformado_Recusa(t *testing.T) {
	for _, eixo := range []string{"", "14", "A", "1A", "A-1", "A1B2"} {
		if _, _, err := indiceDeEixo(eixo); err == nil {
			t.Errorf("indiceDeEixo(%q) deveria recusar", eixo)
		}
	}
}
