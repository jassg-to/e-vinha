package googlesheets

import (
	"testing"
	"time"
)

// --- G5: Celula em linha curta, além do fim, em aba inexistente ---

func TestSnapshot_Celula_ForaDaAreaOuLinhaCurta_SemErro(t *testing.T) {
	s := DeMatriz([]string{"aba1"}, map[string][][]string{
		"aba1": {{"A1", "B1"}, {"A2"}}, // linha 2 é curta — só uma coluna
	})
	got, err := s.Celula("aba1", "A1")
	if err != nil || got != "A1" {
		t.Fatalf("Celula(A1) = (%q, %v), want (%q, nil)", got, err, "A1")
	}
	// Além do fim da linha 2 (curta).
	got, err = s.Celula("aba1", "B2")
	if err != nil || got != "" {
		t.Fatalf("Celula(B2) além da linha curta = (%q, %v), want (\"\", nil)", got, err)
	}
	// Além do fim de todas as linhas.
	got, err = s.Celula("aba1", "Z99")
	if err != nil || got != "" {
		t.Fatalf("Celula(Z99) fora da área = (%q, %v), want (\"\", nil)", got, err)
	}
}

func TestSnapshot_Celula_AbaInexistente_ErroNomeandoAba(t *testing.T) {
	s := DeMatriz([]string{"aba1"}, map[string][][]string{"aba1": {{"A1"}}})
	_, err := s.Celula("aba-que-nao-existe", "A1")
	if err == nil {
		t.Fatal("esperava erro para aba inexistente")
	}
}

func TestSnapshot_Linhas_AbaInexistente_Erro(t *testing.T) {
	s := DeMatriz([]string{"aba1"}, map[string][][]string{"aba1": {{"A1"}}})
	if _, err := s.Linhas("aba-fantasma"); err == nil {
		t.Fatal("esperava erro para aba inexistente")
	}
}

// --- G6: Linhas preserva comprimentos diferentes ---

func TestSnapshot_Linhas_PreservaComprimentosDiferentes(t *testing.T) {
	s := DeMatriz([]string{"Passe 2026"}, map[string][][]string{
		"Passe 2026": {
			{"A1", "B1", "C1"},
			{"A2"}, // curta — normal, API omite células vazias de cauda
			{},     // vazia
		},
	})
	linhas, err := s.Linhas("Passe 2026")
	if err != nil {
		t.Fatalf("Linhas: %v", err)
	}
	if len(linhas) != 3 || len(linhas[0]) != 3 || len(linhas[1]) != 1 || len(linhas[2]) != 0 {
		t.Fatalf("Linhas não preservou comprimentos: %+v", linhas)
	}
}

// --- G8: Hash — determinismo, sensibilidade, injetividade, estabilidade ---

func TestSnapshotHash_MesmaMatriz_MesmoHash(t *testing.T) {
	s1 := DeMatriz([]string{"aba1"}, map[string][][]string{"aba1": {{"x", "y"}}})
	s2 := DeMatriz([]string{"aba1"}, map[string][][]string{"aba1": {{"x", "y"}}})
	if s1.Hash() != s2.Hash() {
		t.Fatal("mesma matriz deveria produzir o mesmo hash")
	}
}

func TestSnapshotHash_MudarUmaCelula_MudaHash(t *testing.T) {
	s1 := DeMatriz([]string{"aba1"}, map[string][][]string{"aba1": {{"x", "y"}}})
	s2 := DeMatriz([]string{"aba1"}, map[string][][]string{"aba1": {{"x", "Y"}}})
	if s1.Hash() == s2.Hash() {
		t.Fatal("mudar 1 célula deveria mudar o hash")
	}
}

// TestSnapshotHash_PrefixoDeComprimento_NaoColide prova a necessidade do
// prefixo de comprimento: sem ele, ["ab","c"] e ["a","bc"] produziriam o
// mesmo fluxo de bytes.
func TestSnapshotHash_PrefixoDeComprimento_NaoColide(t *testing.T) {
	s1 := DeMatriz([]string{"aba1"}, map[string][][]string{"aba1": {{"ab", "c"}}})
	s2 := DeMatriz([]string{"aba1"}, map[string][][]string{"aba1": {{"a", "bc"}}})
	if s1.Hash() == s2.Hash() {
		t.Fatal(`["ab","c"] e ["a","bc"] não deveriam colidir no mesmo hash`)
	}
}

// TestSnapshotHash_LidoEmDiferente_HashIgual prova a proibição 3 de §D8:
// LidoEm não entra no digest.
func TestSnapshotHash_LidoEmDiferente_HashIgual(t *testing.T) {
	s1 := &Snapshot{abas: []string{"aba1"}, celulas: map[string][][]string{"aba1": {{"x"}}}, lidoEm: time.Unix(0, 0)}
	s2 := &Snapshot{abas: []string{"aba1"}, celulas: map[string][][]string{"aba1": {{"x"}}}, lidoEm: time.Now()}
	if s1.Hash() != s2.Hash() {
		t.Fatal("LidoEm diferente não deveria mudar o hash")
	}
}

// TestSnapshotHash_EstavelEmNRepeticoes pega iteração de mapa (§D8,
// proibição 1): várias abas, chamado repetidamente no mesmo processo, tem de
// devolver sempre o mesmo hash.
func TestSnapshotHash_EstavelEmNRepeticoes(t *testing.T) {
	abas := []string{"Maio", "Abril", "Março", "Fevereiro", "Janeiro"}
	celulas := map[string][][]string{
		"Maio": {{"1", "2", "3"}}, "Abril": {{"4", "5"}}, "Março": {{"6"}},
		"Fevereiro": {{"7", "8", "9", "10"}}, "Janeiro": {{"11"}},
	}
	s := DeMatriz(abas, celulas)
	primeiro := s.Hash()
	for i := 0; i < 20; i++ {
		if got := s.Hash(); got != primeiro {
			t.Fatalf("repetição %d: hash mudou de %q para %q", i, primeiro, got)
		}
	}
	// Um segundo Snapshot construído com a MESMA ordem de abas também bate.
	s2 := DeMatriz(abas, celulas)
	if s2.Hash() != primeiro {
		t.Fatal("segundo snapshot com mesma ordem/conteúdo deveria bater")
	}
}

func TestSnapshotHash_AbasReordenadas_HashDiferente(t *testing.T) {
	// Reordenar a ordem em que as abas foram PEDIDAS muda o hash — é a
	// própria ordem de pedido que ancora a conferência (não a ordem na
	// planilha de origem, que Snapshot nem conhece).
	celulas := map[string][][]string{"a": {{"1"}}, "b": {{"2"}}}
	s1 := DeMatriz([]string{"a", "b"}, celulas)
	s2 := DeMatriz([]string{"b", "a"}, celulas)
	if s1.Hash() == s2.Hash() {
		t.Fatal("ordem diferente de abas deveria produzir hash diferente")
	}
}

func TestSnapshotAbas_PreservaOrdem(t *testing.T) {
	s := DeMatriz([]string{"z", "a", "m"}, map[string][][]string{"z": {}, "a": {}, "m": {}})
	got := s.Abas()
	want := []string{"z", "a", "m"}
	if len(got) != len(want) {
		t.Fatalf("Abas() = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Abas()[%d] = %q, want %q (ordem não é alfabética nem de mapa)", i, got[i], want[i])
		}
	}
}
