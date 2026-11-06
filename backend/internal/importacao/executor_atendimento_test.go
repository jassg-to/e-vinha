package importacao

import (
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/googlesheets"
)

// celulasAFMinimas é o cabeçalho de "AF 2026" sem nenhuma linha de dado —
// usada pelos testes que só querem exercitar o Passe.
var celulasAFMinimas = map[string]string{
	"A1": "Atendimento Fraterno 2026",
	"A2": "Atendente", "B2": "NOME ATENDIDO", "C2": "WHATSAPP",
	"D2": "Data", "E2": "Horário", "F2": "Status", "G2": "Anotação",
}

// celulasPasseMinimas é o cabeçalho de "Passe 2026" sem nenhuma sessão nem
// linha de dado — usada pelos testes que só querem exercitar o AF.
var celulasPasseMinimas = map[string]string{
	"A3": "NOME ATENDIDO", "B3": "PASSES",
}

// afEPasseFixture monta um Planilha com as DUAS abas que
// executorAtendimento.Parsear sempre lê (AF 2026 + Passe 2026) — um teste
// que só quer exercitar uma das duas passa a MÍNIMA da outra.
func afEPasseFixture(t *testing.T, celulasAF, celulasPasse map[string]string) Planilha {
	t.Helper()
	abaAF, abaPasse := "AF 2026", "Passe 2026"
	matriz := map[string][][]string{
		abaAF:    matrizDeCelulas(t, celulasAF),
		abaPasse: matrizDeCelulas(t, celulasPasse),
	}
	return googlesheets.DeMatriz([]string{abaAF, abaPasse}, matriz)
}

func mesclarCelulas(base map[string]string, extra [][2]string) map[string]string {
	m := make(map[string]string, len(base)+len(extra))
	for k, v := range base {
		m[k] = v
	}
	for _, kv := range extra {
		m[kv[0]] = kv[1]
	}
	return m
}

// TestExecutorAtendimento_Parsear_LinhaComAtendente_DuasOcorrenciasComCoordenadasDistintas
// prova o Passo 16 (Architect.md §D1, Q7a): uma linha do AF com atendente
// gera DUAS ocorrências de identidade — "atendido" e "atendente" — com
// coordenadas distintas, e idxAtendido aponta para o índice da primeira
// (a do atendido), não da segunda.
func TestExecutorAtendimento_Parsear_LinhaComAtendente_DuasOcorrenciasComCoordenadasDistintas(t *testing.T) {
	celulasAF := mesclarCelulas(celulasAFMinimas, [][2]string{
		{"A3", "Fulana Atendente"}, {"B3", "Atendida 1"}, {"C3", "555-0100"},
		{"D3", "2026-06-24"}, {"E3", "6:10 PM - 6:35 PM"}, {"F3", "atendido"},
	})
	f := afEPasseFixture(t, celulasAF, celulasPasseMinimas)

	exec := novoExecutorAtendimento(nil)
	rel := NovoRelatorio("emulador", true)
	if err := exec.Parsear(FonteLida{Planilha: f}, rel); err != nil {
		t.Fatalf("Parsear: %v", err)
	}
	if exec.Fonte() != FonteAtendimento {
		t.Errorf("Fonte() = %q, esperava %q", exec.Fonte(), FonteAtendimento)
	}

	if len(exec.agendamentos) != 1 {
		t.Fatalf("esperava 1 agendamento, veio %d", len(exec.agendamentos))
	}

	ocorrencias := exec.Ocorrencias()
	if len(ocorrencias) != 2 {
		t.Fatalf("esperava 2 ocorrências (atendido + atendente), veio %d: %+v", len(ocorrencias), ocorrencias)
	}

	atendido, atendente := ocorrencias[0], ocorrencias[1]
	if atendido.Papel != "atendido" || atendido.NomeCru != "Atendida 1" || atendido.TelefoneCru != "555-0100" {
		t.Errorf("ocorrencias[0] (atendido) = %+v", atendido)
	}
	if atendente.Papel != "atendente" || atendente.NomeCru != "Fulana Atendente" {
		t.Errorf("ocorrencias[1] (atendente) = %+v", atendente)
	}
	if atendido.Coord == atendente.Coord {
		t.Errorf("coordenadas deveriam ser distintas — atendido=%+v atendente=%+v", atendido.Coord, atendente.Coord)
	}
	if atendente.Coord.Coluna != "A" {
		t.Errorf("Coord.Coluna do atendente = %q, esperava %q (CoordAtendente)", atendente.Coord.Coluna, "A")
	}

	// idxAtendido aponta para a ocorrência do ATENDIDO (índice 0), não a do
	// atendente (índice 1) — é o que o agendamento referencia.
	if len(exec.idxAtendido) != 1 || exec.idxAtendido[0] != 0 {
		t.Errorf("idxAtendido = %v, esperava [0]", exec.idxAtendido)
	}
	if len(exec.idxAtendente) != 1 || exec.idxAtendente[0] != 1 {
		t.Errorf("idxAtendente = %v, esperava [1]", exec.idxAtendente)
	}
}

// TestExecutorAtendimento_Parsear_SemAtendente_UmaSoOcorrenciaEIdxAtendenteNegativo
// prova que uma linha sem atendente não produz ocorrência de atendente, e
// idxAtendente fica -1 (sentinela "sem atendente") — nunca aponta para um
// índice arbitrário.
func TestExecutorAtendimento_Parsear_SemAtendente_UmaSoOcorrenciaEIdxAtendenteNegativo(t *testing.T) {
	celulasAF := mesclarCelulas(celulasAFMinimas, [][2]string{
		{"B3", "Atendida Sem Atendente"}, {"D3", "2026-06-24"}, {"E3", "6:10 PM - 6:35 PM"}, {"F3", "atendido"},
	})
	f := afEPasseFixture(t, celulasAF, celulasPasseMinimas)

	exec := novoExecutorAtendimento(nil)
	rel := NovoRelatorio("emulador", true)
	if err := exec.Parsear(FonteLida{Planilha: f}, rel); err != nil {
		t.Fatalf("Parsear: %v", err)
	}

	ocorrencias := exec.Ocorrencias()
	if len(ocorrencias) != 1 {
		t.Fatalf("esperava 1 ocorrência (só atendido), veio %d: %+v", len(ocorrencias), ocorrencias)
	}
	if len(exec.idxAtendente) != 1 || exec.idxAtendente[0] != -1 {
		t.Errorf("idxAtendente = %v, esperava [-1]", exec.idxAtendente)
	}
}

// TestExecutorAtendimento_Parsear_PasseViraOcorrenciaAposAgendamentos prova
// que os passes avulsos também viram ocorrência de identidade (Papel
// "passe"), depois das de AF.
func TestExecutorAtendimento_Parsear_PasseViraOcorrenciaAposAgendamentos(t *testing.T) {
	celulasPasse := mesclarCelulas(celulasPasseMinimas, [][2]string{
		{"C1", "Janeiro"}, {"C3", "7"}, {"A4", "Fulana Passe"}, {"C4", "1"},
	})
	f := afEPasseFixture(t, celulasAFMinimas, celulasPasse)

	exec := novoExecutorAtendimento(nil)
	rel := NovoRelatorio("emulador", true)
	if err := exec.Parsear(FonteLida{Planilha: f}, rel); err != nil {
		t.Fatalf("Parsear: %v", err)
	}
	if len(exec.passes) != 1 {
		t.Fatalf("esperava 1 passe, veio %d", len(exec.passes))
	}
	ocorrencias := exec.Ocorrencias()
	if len(ocorrencias) != 1 || ocorrencias[0].Papel != "passe" || ocorrencias[0].NomeCru != "Fulana Passe" {
		t.Fatalf("ocorrencias = %+v, esperava 1 ocorrência Papel=passe NomeCru=\"Fulana Passe\"", ocorrencias)
	}
	if len(exec.idxPasse) != 1 || exec.idxPasse[0] != 0 {
		t.Errorf("idxPasse = %v, esperava [0]", exec.idxPasse)
	}
}
