package importacao

import (
	"strings"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/googlesheets"
)

func afFixture(t *testing.T, linhas [][2]string) Planilha {
	t.Helper()
	aba := "AF 2026"
	celulas := map[string]string{
		"A1": "Atendimento Fraterno 2026", // título, linha 1
		"A2": "Atendente", "B2": "NOME ATENDIDO", "C2": "WHATSAPP",
		"D2": "Data", "E2": "Horário", "F2": "Status", "G2": "Anotação",
	}
	for _, kv := range linhas {
		celulas[kv[0]] = kv[1]
	}
	matriz := matrizDeCelulas(t, celulas)
	return googlesheets.DeMatriz([]string{aba}, map[string][][]string{aba: matriz})
}

func TestParseAtendimentoAF_QuatroFaixasParaOsQuatroSlots(t *testing.T) {
	casos := map[string]string{
		"6:10 PM - 6:35 PM": "18:10",
		"6:35 PM - 7:00 PM": "18:35",
		"7:00 PM - 7:25 PM": "19:00",
		"7:30 PM - 7:55 PM": "19:30",
	}
	for faixa, slotEsperado := range casos {
		f := afFixture(t, [][2]string{
			{"A3", "Atendente Teste"}, {"B3", "Atendida Teste"}, {"D3", "2026-06-24"},
			{"E3", faixa}, {"F3", "atendido"},
		})
		agendamentos, ocorrencias, err := ParseAtendimentoAF(f, "atendimento.xlsx", "AF 2026")
		if err != nil {
			t.Fatalf("ParseAtendimentoAF(%q): %v", faixa, err)
		}
		if len(ocorrencias) != 0 {
			t.Fatalf("faixa %q não deveria gerar ocorrência, veio %+v", faixa, ocorrencias)
		}
		if len(agendamentos) != 1 || agendamentos[0].Slot != slotEsperado {
			t.Fatalf("faixa %q → slot %+v, esperava %q", faixa, agendamentos, slotEsperado)
		}
	}
}

// TestParseAtendimentoAF_SemHorarioNaoWalkin_ForcaSlotPadrao prova AD-055
// (2026-09-07): uma linha real sem horário reconhecível e não-walkin não é
// mais recusada (BR-AF-AGD-002) — vira agendamento com Slot forçado para
// slotForcadoSemHorario e HorarioForcado=true, para o relatório saber que precisa avisar.
func TestParseAtendimentoAF_SemHorarioNaoWalkin_ForcaSlotPadrao(t *testing.T) {
	f := afFixture(t, [][2]string{
		{"A3", "Atendente Teste"}, {"B3", "Atendida SemHorario"}, {"D3", "2026-06-24"}, {"F3", "atendido"},
	})
	agendamentos, ocorrencias, err := ParseAtendimentoAF(f, "atendimento.xlsx", "AF 2026")
	if err != nil {
		t.Fatalf("ParseAtendimentoAF: %v", err)
	}
	if len(ocorrencias) != 0 {
		t.Fatalf("sem horário não-walkin não é mais recusa (AD-055), veio %+v", ocorrencias)
	}
	if len(agendamentos) != 1 {
		t.Fatalf("esperava 1 agendamento com slot forçado, veio %+v", agendamentos)
	}
	ag := agendamentos[0]
	if ag.Slot != slotForcadoSemHorario || !ag.HorarioForcado || ag.Walkin {
		t.Fatalf("esperava Slot=%q HorarioForcado=true Walkin=false, veio %+v", slotForcadoSemHorario, ag)
	}
}

func TestParseAtendimentoAF_Walkin_SemHorario_NaoEhRecusa(t *testing.T) {
	f := afFixture(t, [][2]string{
		{"A3", "Atendente Teste"}, {"B3", "Atendida Walkin"}, {"D3", "2026-06-24"}, {"F3", "walk-in"},
	})
	agendamentos, ocorrencias, err := ParseAtendimentoAF(f, "atendimento.xlsx", "AF 2026")
	if err != nil {
		t.Fatalf("ParseAtendimentoAF: %v", err)
	}
	if len(ocorrencias) != 0 {
		t.Fatalf("walk-in sem horário não é recusa, veio %+v", ocorrencias)
	}
	if len(agendamentos) != 1 || !agendamentos[0].Walkin {
		t.Fatalf("esperava 1 agendamento walk-in, veio %+v", agendamentos)
	}
}

func TestParseAtendimentoAF_AtendenteHerdadoPorPreenchimento(t *testing.T) {
	f := afFixture(t, [][2]string{
		{"A3", "Fulana Atendente"}, {"B3", "Atendida 1"}, {"D3", "2026-06-24"}, {"E3", "6:10 PM - 6:35 PM"}, {"F3", "atendido"},
		// linha 4: Atendente vazio → herda "Fulana Atendente"
		{"B4", "Atendida 2"}, {"D4", "2026-07-01"}, {"E4", "6:10 PM - 6:35 PM"}, {"F4", "atendido"},
	})
	agendamentos, ocorrencias, err := ParseAtendimentoAF(f, "atendimento.xlsx", "AF 2026")
	if err != nil {
		t.Fatalf("ParseAtendimentoAF: %v", err)
	}
	if len(ocorrencias) != 0 {
		t.Fatalf("não esperava ocorrências, veio %+v", ocorrencias)
	}
	if len(agendamentos) != 2 || agendamentos[1].Atendente != "Fulana Atendente" {
		t.Fatalf("esperava herança do atendente na linha 2, veio %+v", agendamentos)
	}
}

// TestParseAtendimentoAF_CoordAtendente_LinhaHerdada prova o harden R2-B4
// (Architect.md §D1): CoordAtendente é preenchida na MESMA linha do
// agendamento, coluna "A" (colAtendente) — inclusive na linha 4, onde
// Atendente é herdado por preenchimento e a célula A4 está vazia. A
// coordenada aponta para a linha do agendamento, nunca para a célula onde
// o nome foi escrito de fato.
func TestParseAtendimentoAF_CoordAtendente_LinhaHerdada(t *testing.T) {
	f := afFixture(t, [][2]string{
		{"A3", "Fulana Atendente"}, {"B3", "Atendida 1"}, {"D3", "2026-06-24"}, {"E3", "6:10 PM - 6:35 PM"}, {"F3", "atendido"},
		// linha 4: Atendente vazio → herda "Fulana Atendente"
		{"B4", "Atendida 2"}, {"D4", "2026-07-01"}, {"E4", "6:10 PM - 6:35 PM"}, {"F4", "atendido"},
	})
	agendamentos, ocorrencias, err := ParseAtendimentoAF(f, "atendimento.xlsx", "AF 2026")
	if err != nil {
		t.Fatalf("ParseAtendimentoAF: %v", err)
	}
	if len(ocorrencias) != 0 {
		t.Fatalf("não esperava ocorrências, veio %+v", ocorrencias)
	}
	if len(agendamentos) != 2 {
		t.Fatalf("esperava 2 agendamentos, veio %d", len(agendamentos))
	}
	esperado := []Coordenada{
		{Arquivo: "atendimento.xlsx", Aba: "AF 2026", Linha: 3, Coluna: "A"},
		{Arquivo: "atendimento.xlsx", Aba: "AF 2026", Linha: 4, Coluna: "A"},
	}
	for i, ag := range agendamentos {
		if ag.CoordAtendente != esperado[i] {
			t.Errorf("agendamentos[%d].CoordAtendente = %+v, esperava %+v", i, ag.CoordAtendente, esperado[i])
		}
	}
	if agendamentos[1].Atendente != "Fulana Atendente" {
		t.Fatalf("esperava herança do atendente na linha 4, veio %+v", agendamentos[1])
	}
	// CoordAtendente nunca coincide com Coord (que não tem Coluna
	// preenchida) — é o que garante coordenada única por ocorrência quando
	// o executor monta atendido+atendente da mesma linha.
	for i, ag := range agendamentos {
		if ag.CoordAtendente == ag.Coord {
			t.Errorf("agendamentos[%d]: CoordAtendente não deveria coincidir com Coord (%+v)", i, ag.Coord)
		}
	}
}

func TestParseAtendimentoAF_StatusNaColunaErrada_R10(t *testing.T) {
	f := afFixture(t, [][2]string{
		{"A3", "Atendente Teste"}, {"B3", "Atendida Anotacao"}, {"D3", "2026-06-24"},
		{"E3", "6:10 PM - 6:35 PM"}, {"G3", "ausente"}, // Status vazio, Anotação = valor de enum
	})
	agendamentos, ocorrencias, err := ParseAtendimentoAF(f, "atendimento.xlsx", "AF 2026")
	if err != nil {
		t.Fatalf("ParseAtendimentoAF: %v", err)
	}
	if len(ocorrencias) != 0 {
		t.Fatalf("não esperava ocorrências, veio %+v", ocorrencias)
	}
	if len(agendamentos) != 1 || agendamentos[0].Status != "no-show" || agendamentos[0].Notes != "" {
		t.Fatalf("esperava status=no-show derivado da Anotação e notes vazio, veio %+v", agendamentos)
	}
}

func TestParseAtendimentoAF_LinhaDeTemplate_NaoViraNadaNemRecusa(t *testing.T) {
	f := afFixture(t, [][2]string{
		{"D3", "2026-06-24"}, // só a data — grade pré-impressa
	})
	agendamentos, ocorrencias, err := ParseAtendimentoAF(f, "atendimento.xlsx", "AF 2026")
	if err != nil {
		t.Fatalf("ParseAtendimentoAF: %v", err)
	}
	if len(agendamentos) != 0 || len(ocorrencias) != 0 {
		t.Fatalf("linha de template deveria ser não-linha, veio agendamentos=%+v ocorrencias=%+v", agendamentos, ocorrencias)
	}
}

func TestParseAtendimentoAF_CabecalhoRenomeado_RecusaAba(t *testing.T) {
	aba := "AF 2026"
	matriz := matrizDeCelulas(t, map[string]string{"B2": "Nome do Atendido"}) // renomeado
	f := googlesheets.DeMatriz([]string{aba}, map[string][][]string{aba: matriz})
	_, _, err := ParseAtendimentoAF(f, "atendimento.xlsx", aba)
	if err == nil {
		t.Fatal("esperava recusa por cabeçalho renomeado")
	}
}

// --- Passe 2026 ---

func passeFixture(t *testing.T) Planilha {
	t.Helper()
	aba := "Passe 2026"
	celulas := map[string]string{
		"C1": "Janeiro", "D1": "Fevereiro",
		"A2": "Total Atendimentos",
		"A3": "NOME ATENDIDO", "B3": "PASSES", "C3": "7", "D3": "4", // 7 de janeiro, 4 de fevereiro
		"A4": "Fulana de Tal", "B4": "2", "C4": "1", "D4": "1",
		"A5": "Beltrano Testes", "B5": "1", "C5": "1",
	}
	matriz := matrizDeCelulas(t, celulas)
	return googlesheets.DeMatriz([]string{aba}, map[string][][]string{aba: matriz})
}

// TestParseAtendimentoPasse_MesesEmIngles reproduz o layout da planilha viva
// (Passo 23, 2026-09-23): meses em inglês na linha 1, "#" em B1, total por
// sessão na linha 2 e uma última coluna de total sem dia na linha 3, que
// não pode virar sessão.
func TestParseAtendimentoPasse_MesesEmIngles(t *testing.T) {
	aba := "Passe 2026"
	celulas := map[string]string{
		"B1": "#", "C1": "January", "E1": "February", "G1": "TOTAL\n PASSES",
		"C2": "1", "D2": "0", "E2": "1", "F2": "1", "G2": "3",
		"B3": "PASSES", "C3": "7", "D3": "14", "E3": "4", "F3": "11",
		"A4": "Fulana de Tal", "C4": "1", "F4": "1", "G4": "2",
		"A5": "Beltrano Testes", "E5": "1", "G5": "1",
	}
	f := googlesheets.DeMatriz([]string{aba}, map[string][][]string{aba: matrizDeCelulas(t, celulas)})
	passes, _, err := ParseAtendimentoPasse(f, "atendimento", aba)
	if err != nil {
		t.Fatalf("ParseAtendimentoPasse: %v", err)
	}
	datas := map[string]bool{}
	for _, p := range passes {
		datas[p.NomeAtendido+" "+p.SessionDate] = true
	}
	esperado := []string{"Fulana de Tal 2026-01-07", "Fulana de Tal 2026-02-11", "Beltrano Testes 2026-02-04"}
	if len(passes) != len(esperado) {
		t.Fatalf("esperava %d passes, veio %d: %+v", len(esperado), len(passes), passes)
	}
	for _, e := range esperado {
		if !datas[e] {
			t.Errorf("faltou o passe %q; veio %+v", e, passes)
		}
	}
}

// TestParseAtendimentoPasse_NenhumaSessaoReconhecida_Recusa: meses num
// idioma/formato desconhecido + marcações "1" → recusa alto, nunca zero
// passes em silêncio.
func TestParseAtendimentoPasse_NenhumaSessaoReconhecida_Recusa(t *testing.T) {
	aba := "Passe 2026"
	celulas := map[string]string{
		"C1": "Janvier", "D1": "Février",
		"B3": "PASSES", "C3": "7", "D3": "4",
		"A4": "Fulana de Tal", "C4": "1",
	}
	f := googlesheets.DeMatriz([]string{aba}, map[string][][]string{aba: matrizDeCelulas(t, celulas)})
	_, _, err := ParseAtendimentoPasse(f, "atendimento", aba)
	if err == nil {
		t.Fatal("esperava recusa: marcações sem nenhuma sessão reconhecida")
	}
	if strings.Contains(err.Error(), "Fulana") || strings.Contains(err.Error(), "Janvier") {
		t.Errorf("erro interpola conteúdo de célula: %v", err)
	}
}

// Sem marcação nenhuma e sem sessão reconhecida não há o que perder — não
// recusa (aba vazia é legítima).
func TestParseAtendimentoPasse_SemSessaoESemMarcacao_NaoRecusa(t *testing.T) {
	aba := "Passe 2026"
	celulas := map[string]string{"C1": "Janvier", "B3": "PASSES", "C3": "7", "A4": "Fulana de Tal"}
	f := googlesheets.DeMatriz([]string{aba}, map[string][][]string{aba: matrizDeCelulas(t, celulas)})
	passes, _, err := ParseAtendimentoPasse(f, "atendimento", aba)
	if err != nil || len(passes) != 0 {
		t.Fatalf("esperava zero passes sem erro, veio %d / %v", len(passes), err)
	}
}

func TestParseAtendimentoPasse_MatrizParaPassesAvulsos(t *testing.T) {
	f := passeFixture(t)
	passes, _, err := ParseAtendimentoPasse(f, "atendimento.xlsx", "Passe 2026")
	if err != nil {
		t.Fatalf("ParseAtendimentoPasse: %v", err)
	}
	if len(passes) != 3 {
		t.Fatalf("esperava 3 passes (2 de Fulana + 1 de Beltrano), veio %d: %+v", len(passes), passes)
	}
	porNome := map[string]int{}
	for _, p := range passes {
		porNome[p.NomeAtendido]++
		if p.SessionDate != "2026-01-07" && p.SessionDate != "2026-02-04" {
			t.Errorf("SessionDate inesperada: %q", p.SessionDate)
		}
	}
	if porNome["Fulana de Tal"] != 2 || porNome["Beltrano Testes"] != 1 {
		t.Fatalf("contagem por nome errada: %+v", porNome)
	}
}

// Mês vazio herda o mês da célula preenchida à esquerda (formato real:
// "January" em C1, D1 vazia). Colunas normais seguem iguais, e a coluna de
// total (texto sem dia na linha 3) não vira recusa.
func TestParseAtendimentoPasse_MesVazioHerdaMesMesclado_SemRecusa(t *testing.T) {
	aba := "Passe 2026"
	celulas := map[string]string{
		"C1": "January", "F1": "February", "H1": "TOTAL\n PASSES",
		"B3": "PASSES", "C3": "7", "D3": "14", "E3": "21", "F3": "4", "G3": "11",
		"A4": "Fulana de Tal", "D4": "1", "E4": "1", "G4": "1", "H4": "3",
	}
	f := googlesheets.DeMatriz([]string{aba}, map[string][][]string{aba: matrizDeCelulas(t, celulas)})
	passes, ocs, err := ParseAtendimentoPasse(f, "atendimento", aba)
	if err != nil || len(ocs) != 0 {
		t.Fatalf("esperava sem erro nem recusa, veio %v / %+v", err, ocs)
	}
	datas := map[string]bool{}
	for _, p := range passes {
		datas[p.SessionDate] = true
	}
	for _, e := range []string{"2026-01-14", "2026-01-21", "2026-02-11"} {
		if !datas[e] {
			t.Errorf("faltou sessão %s; veio %+v", e, passes)
		}
	}
	if len(passes) != 3 {
		t.Errorf("esperava 3 passes, veio %d", len(passes))
	}
}

// Texto de mês não reconhecido ("Sept") com dia na linha 3 NÃO herda o mês
// anterior: a coluna e as vazias que a seguem viram Recusa (só se têm "1"),
// sem passes; colunas de mês válido seguem normais.
func TestParseAtendimentoPasse_MesDesconhecido_RecusaColuna(t *testing.T) {
	aba := "Passe 2026"
	celulas := map[string]string{
		"C1": "January", "D1": "Sept", "F1": "February",
		"B3": "PASSES", "C3": "7", "D3": "14", "E3": "21", "F3": "4",
		"A4": "Fulana de Tal", "C4": "1", "D4": "1", "E4": "1", "F4": "1",
		"A5": "Beltrano Testes", "D5": "1",
	}
	f := googlesheets.DeMatriz([]string{aba}, map[string][][]string{aba: matrizDeCelulas(t, celulas)})
	passes, ocs, err := ParseAtendimentoPasse(f, "atendimento", aba)
	if err != nil {
		t.Fatalf("não deveria abortar a aba: %v", err)
	}
	if len(passes) != 2 {
		t.Fatalf("esperava só os passes de C4 e F4, veio %+v", passes)
	}
	for _, p := range passes {
		if p.SessionDate != "2026-01-07" && p.SessionDate != "2026-02-04" {
			t.Errorf("data inesperada %q", p.SessionDate)
		}
	}
	if len(ocs) != 2 || ocs[0].Coord.Coluna != "D" || ocs[1].Coord.Coluna != "E" ||
		ocs[0].Coord.Linha != 1 || ocs[0].Coord.Aba != aba || ocs[0].Motivo != MotivoMesNaoReconhecido {
		t.Fatalf("recusas inesperadas: %+v", ocs)
	}
}

// Coluna com dia e marcação mas SEM nenhum mês antes dela: recusa (antes era
// descartada em silêncio); sem marcação, nada a perder.
func TestParseAtendimentoPasse_SemMesNenhum_RecusaColunaComMarcacao(t *testing.T) {
	aba := "Passe 2026"
	celulas := map[string]string{
		"E1": "January",
		"C3": "7", "D3": "14", "E3": "21",
		"A4": "Fulana de Tal", "C4": "1", "E4": "1",
	}
	f := googlesheets.DeMatriz([]string{aba}, map[string][][]string{aba: matrizDeCelulas(t, celulas)})
	passes, ocs, err := ParseAtendimentoPasse(f, "atendimento", aba)
	if err != nil {
		t.Fatal(err)
	}
	if len(passes) != 1 || passes[0].SessionDate != "2026-01-21" {
		t.Fatalf("passes inesperados: %+v", passes)
	}
	if len(ocs) != 1 || ocs[0].Coord.Coluna != "C" {
		t.Fatalf("recusas inesperadas: %+v", ocs)
	}
}
