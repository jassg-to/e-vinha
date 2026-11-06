package importacao

import (
	"strings"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/googlesheets"
)

// almocoFixture monta uma aba fiel ao layout real (Analyst.md §Esquema
// descoberto): A1 = cabeçalho de data por escrito, linha 2 = preços, linha 3
// pulada (não escrita — o parser nunca a lê), linha 4+ = dados. Via
// googlesheets.DeMatriz — sem excelize, sem disco (Architect.md §D2).
func almocoFixture(t *testing.T, aba, cabecalhoData string, linhas [][2]string /* [eixo, valor] adicionais por linha, formato livre */) Planilha {
	t.Helper()
	celulas := map[string]string{
		"A1": cabecalhoData,
		"E2": "25.00", "F2": "25.00", "G2": "25.00", "H2": "18.00",
		"T4": "Notas",
	}
	for _, kv := range linhas {
		celulas[kv[0]] = kv[1]
	}
	matriz := matrizDeCelulas(t, celulas)
	return googlesheets.DeMatriz([]string{aba}, map[string][][]string{aba: matriz})
}

func TestParseAlmoco_GradeParaModelo_HappyPath(t *testing.T) {
	f := almocoFixture(t, "25 de janeiro", "46047", [][2]string{
		{"A4", "555-0100"}, {"B4", "Fulana de Tal"}, {"C4", "ok"}, {"D4", "here"}, {"E4", "1"},
	})
	eventos, err := ParseAlmoco(f, "almoco.xlsx", "25 de janeiro")
	if err != nil {
		t.Fatalf("ParseAlmoco: %v", err)
	}
	if len(eventos) != 1 {
		t.Fatalf("esperava 1 evento, veio %d", len(eventos))
	}
	ev := eventos[0]
	if ev.Data != "2026-01-25" {
		t.Errorf("Data = %q, esperava 2026-01-25", ev.Data)
	}
	if ev.PrecoAdulto != 2500 || ev.PrecoPote != 1800 || ev.PrecoTakeoutCompleto != 2500 {
		t.Errorf("preços: adulto=%d pote=%d takeout=%d", ev.PrecoAdulto, ev.PrecoPote, ev.PrecoTakeoutCompleto)
	}
	if len(ev.Reservas) != 1 {
		t.Fatalf("esperava 1 reserva, veio %d", len(ev.Reservas))
	}
	r := ev.Reservas[0]
	if r.Nome != "Fulana de Tal" || r.Contato != "555-0100" || !r.Checkin {
		t.Errorf("reserva = %+v", r)
	}
	if len(r.Items) != 1 || r.Items[0].Type != "tradicional" || r.Items[0].Categoria != "adulto" || r.Items[0].Quantidade != 1 {
		t.Errorf("items = %+v", r.Items)
	}
}

func TestParseAlmoco_ToGoComPrato_CategoriaTakeoutCompleto(t *testing.T) {
	f := almocoFixture(t, "25 de janeiro", "46047", [][2]string{
		{"B4", "Beltrano Testes"}, {"D4", "to go"}, {"F4", "2"},
	})
	eventos, err := ParseAlmoco(f, "almoco.xlsx", "25 de janeiro")
	if err != nil {
		t.Fatalf("ParseAlmoco: %v", err)
	}
	r := eventos[0].Reservas[0]
	if len(r.Items) != 1 || r.Items[0].Type != "vegana" || r.Items[0].Categoria != "takeout-completo" || r.Items[0].Quantidade != 2 {
		t.Fatalf("items = %+v", r.Items)
	}
}

func TestParseAlmoco_LinhaDeTemplate_NaoViraReservaNemOcorrencia(t *testing.T) {
	f := almocoFixture(t, "25 de janeiro", "46047", [][2]string{
		{"D4", "here"}, // template: sem nome, sem prato — só D="here"
	})
	eventos, err := ParseAlmoco(f, "almoco.xlsx", "25 de janeiro")
	if err != nil {
		t.Fatalf("ParseAlmoco: %v", err)
	}
	if len(eventos[0].Reservas) != 0 || len(eventos[0].Ocorrencias) != 0 {
		t.Fatalf("linha de template deveria ser não-linha, veio reservas=%d ocorrencias=%d",
			len(eventos[0].Reservas), len(eventos[0].Ocorrencias))
	}
}

func TestParseAlmoco_Cancelada_Recusa(t *testing.T) {
	f := almocoFixture(t, "25 de janeiro", "46047", [][2]string{
		{"B4", "Cancelou Teste"}, {"C4", "Canc"}, {"D4", "here"}, {"E4", "1"},
	})
	eventos, err := ParseAlmoco(f, "almoco.xlsx", "25 de janeiro")
	if err != nil {
		t.Fatalf("ParseAlmoco: %v", err)
	}
	if len(eventos[0].Reservas) != 0 {
		t.Fatalf("Canc não deveria virar reserva, veio %d", len(eventos[0].Reservas))
	}
	if len(eventos[0].Ocorrencias) != 1 || eventos[0].Ocorrencias[0].Motivo != MotivoCancelada {
		t.Fatalf("esperava 1 ocorrência MotivoCancelada, veio %+v", eventos[0].Ocorrencias)
	}
}

func TestParseAlmoco_NAO_SemCheckin_NaoEhRecusa(t *testing.T) {
	f := almocoFixture(t, "25 de janeiro", "46047", [][2]string{
		{"B4", "Nao Veio Teste"}, {"C4", "NAO"}, {"D4", "here"}, {"E4", "1"},
	})
	eventos, err := ParseAlmoco(f, "almoco.xlsx", "25 de janeiro")
	if err != nil {
		t.Fatalf("ParseAlmoco: %v", err)
	}
	if len(eventos[0].Ocorrencias) != 0 {
		t.Fatalf("NAO não é recusa, veio ocorrências: %+v", eventos[0].Ocorrencias)
	}
	if len(eventos[0].Reservas) != 1 || eventos[0].Reservas[0].Checkin {
		t.Fatalf("esperava 1 reserva com Checkin=false, veio %+v", eventos[0].Reservas)
	}
}

// TestParseAlmoco_QuantidadeFracionaria_Recusa cobre a fração que AD-056
// deliberadamente NÃO decompõe: qualquer valor que não seja .5 (ex. 2.3) não
// tem leitura conhecida de "quantos adultos + quantos infantis" e continua
// recusado exatamente como antes de AD-056.
func TestParseAlmoco_QuantidadeFracionaria_Recusa(t *testing.T) {
	f := almocoFixture(t, "25 de janeiro", "46047", [][2]string{
		{"B4", "Fracionaria Teste"}, {"D4", "here"}, {"G4", "2.3"},
	})
	eventos, err := ParseAlmoco(f, "almoco.xlsx", "25 de janeiro")
	if err != nil {
		t.Fatalf("ParseAlmoco: %v", err)
	}
	if len(eventos[0].Reservas) != 0 {
		t.Fatalf("quantidade fracionária não deveria virar reserva, veio %d", len(eventos[0].Reservas))
	}
	if len(eventos[0].Ocorrencias) != 1 || eventos[0].Ocorrencias[0].Motivo != MotivoQuantidadeFracionaria {
		t.Fatalf("esperava 1 ocorrência MotivoQuantidadeFracionaria, veio %+v", eventos[0].Ocorrencias)
	}
}

// TestParseAlmoco_QuantidadeMeia_Here_DecompoeAdultoInfantil cobre a decisão
// da dona registrada em AD-056 (2026-09-12): quantidade .5 numa linha
// dine-in ("here") decompõe em 1 adulto (parte inteira) + 1 infantil (meia-
// porção), em vez de recusar.
func TestParseAlmoco_QuantidadeMeia_Here_DecompoeAdultoInfantil(t *testing.T) {
	f := almocoFixture(t, "25 de janeiro", "46047", [][2]string{
		{"B4", "Meia Porcao Teste"}, {"D4", "here"}, {"E4", "1.5"},
	})
	eventos, err := ParseAlmoco(f, "almoco.xlsx", "25 de janeiro")
	if err != nil {
		t.Fatalf("ParseAlmoco: %v", err)
	}
	if len(eventos[0].Ocorrencias) != 0 {
		t.Fatalf("1.5 numa linha here deveria decompor, não recusar, veio ocorrências: %+v", eventos[0].Ocorrencias)
	}
	if len(eventos[0].Reservas) != 1 {
		t.Fatalf("esperava 1 reserva, veio %d", len(eventos[0].Reservas))
	}
	items := eventos[0].Reservas[0].Items
	if len(items) != 2 {
		t.Fatalf("esperava 2 items (adulto + infantil), veio %+v", items)
	}
	if items[0].Type != "tradicional" || items[0].Categoria != "adulto" || items[0].Quantidade != 1 {
		t.Errorf("item adulto = %+v", items[0])
	}
	if items[1].Type != "tradicional" || items[1].Categoria != "infantil" || items[1].Quantidade != 1 {
		t.Errorf("item infantil = %+v", items[1])
	}
}

// TestParseAlmoco_QuantidadeMeia_SoInfantil_SemAdulto cobre o caso 0.5 puro
// (sem parte inteira) — decompõe só no infantil, sem item adulto.
func TestParseAlmoco_QuantidadeMeia_SoInfantil_SemAdulto(t *testing.T) {
	f := almocoFixture(t, "25 de janeiro", "46047", [][2]string{
		{"B4", "So Infantil Teste"}, {"D4", "here"}, {"E4", "0.5"},
	})
	eventos, err := ParseAlmoco(f, "almoco.xlsx", "25 de janeiro")
	if err != nil {
		t.Fatalf("ParseAlmoco: %v", err)
	}
	if len(eventos[0].Ocorrencias) != 0 {
		t.Fatalf("0.5 numa linha here deveria decompor, não recusar, veio ocorrências: %+v", eventos[0].Ocorrencias)
	}
	items := eventos[0].Reservas[0].Items
	if len(items) != 1 || items[0].Type != "tradicional" || items[0].Categoria != "infantil" || items[0].Quantidade != 1 {
		t.Fatalf("esperava só 1 item infantil, veio %+v", items)
	}
}

// TestParseAlmoco_QuantidadeMeia_ToGo_Recusa cobre o escopo deliberadamente
// estreito de AD-056: infantil só existe como categoria dine-in no service
// ao vivo (reserva_service.go isDineIn/categoriaWeight) — takeout não tem
// meia-porção, então .5 numa linha "to go" continua recusada.
func TestParseAlmoco_QuantidadeMeia_ToGo_Recusa(t *testing.T) {
	f := almocoFixture(t, "25 de janeiro", "46047", [][2]string{
		{"B4", "Meia ToGo Teste"}, {"D4", "to go"}, {"F4", "1.5"},
	})
	eventos, err := ParseAlmoco(f, "almoco.xlsx", "25 de janeiro")
	if err != nil {
		t.Fatalf("ParseAlmoco: %v", err)
	}
	if len(eventos[0].Reservas) != 0 {
		t.Fatalf("quantidade .5 to go não deveria virar reserva, veio %d", len(eventos[0].Reservas))
	}
	if len(eventos[0].Ocorrencias) != 1 || eventos[0].Ocorrencias[0].Motivo != MotivoQuantidadeFracionaria {
		t.Fatalf("esperava 1 ocorrência MotivoQuantidadeFracionaria, veio %+v", eventos[0].Ocorrencias)
	}
}

// TestParseAlmoco_QuantidadeMeia_Pote_Recusa: Pote é embalagem takeout sem
// conceito de infantil — .5 em Pote continua recusado mesmo em linha here.
func TestParseAlmoco_QuantidadeMeia_Pote_Recusa(t *testing.T) {
	f := almocoFixture(t, "25 de janeiro", "46047", [][2]string{
		{"B4", "Meia Pote Teste"}, {"D4", "here"}, {"H4", "1.5"},
	})
	eventos, err := ParseAlmoco(f, "almoco.xlsx", "25 de janeiro")
	if err != nil {
		t.Fatalf("ParseAlmoco: %v", err)
	}
	if len(eventos[0].Reservas) != 0 {
		t.Fatalf("quantidade .5 em Pote não deveria virar reserva, veio %d", len(eventos[0].Reservas))
	}
	if len(eventos[0].Ocorrencias) != 1 || eventos[0].Ocorrencias[0].Motivo != MotivoQuantidadeFracionaria {
		t.Fatalf("esperava 1 ocorrência MotivoQuantidadeFracionaria, veio %+v", eventos[0].Ocorrencias)
	}
}

func TestParseAlmoco_LinhaSoComNome_ParseiaSemItems(t *testing.T) {
	f := almocoFixture(t, "25 de janeiro", "46047", [][2]string{
		{"B4", "So O Nome Teste"},
	})
	eventos, err := ParseAlmoco(f, "almoco.xlsx", "25 de janeiro")
	if err != nil {
		t.Fatalf("ParseAlmoco: %v", err)
	}
	if len(eventos[0].Ocorrencias) != 0 {
		t.Fatalf("linha só com nome não é recusa, veio: %+v", eventos[0].Ocorrencias)
	}
	if len(eventos[0].Reservas) != 1 || len(eventos[0].Reservas[0].Items) != 0 {
		t.Fatalf("esperava 1 reserva sem items, veio %+v", eventos[0].Reservas)
	}
}

func TestParseAlmoco_ProdutosEPagamentos(t *testing.T) {
	f := almocoFixture(t, "25 de janeiro", "46047", [][2]string{
		{"B4", "Produtos Teste"}, {"D4", "here"}, {"I2", "3.50"}, {"I4", "2"}, {"N4", "5.00"}, {"P4", "10.00"}, {"Q4", "5.00"},
	})
	eventos, err := ParseAlmoco(f, "almoco.xlsx", "25 de janeiro")
	if err != nil {
		t.Fatalf("ParseAlmoco: %v", err)
	}
	r := eventos[0].Reservas[0]
	if len(r.Produtos) != 1 || r.Produtos[0].Nome != "Doce" || r.Produtos[0].Quantidade != 2 {
		t.Errorf("produtos = %+v", r.Produtos)
	}
	if r.ExtraCargo != 500 {
		t.Errorf("extraCargo = %d, esperava 500", r.ExtraCargo)
	}
	if len(r.Pagamentos) != 2 {
		t.Fatalf("esperava 2 pagamentos, veio %+v", r.Pagamentos)
	}
	if got := eventos[0].PrecosProdutos; len(got) != 1 || got["Doce"] != 350 {
		t.Errorf("PrecosProdutos = %v, esperava só Doce=350 (I2 da planilha)", got)
	}
}

// Preço de produto vem da linha 2; produto usado sem preço legível (ou ≤ 0)
// é erro nomeando só a coordenada — nunca cai num valor fixo do importador.
func TestParseAlmoco_PrecoDeProdutoUsado_AusenteOuZero_Recusa(t *testing.T) {
	casos := map[string][][2]string{
		"ausente": {{"B4", "X"}, {"D4", "here"}, {"I4", "1"}},
		"zero":    {{"B4", "X"}, {"D4", "here"}, {"I2", "0"}, {"I4", "1"}},
	}
	for nome, linhas := range casos {
		t.Run(nome, func(t *testing.T) {
			f := almocoFixture(t, "25 de janeiro", "46047", linhas)
			_, err := ParseAlmoco(f, "almoco.xlsx", "25 de janeiro")
			if err == nil || !strings.Contains(err.Error(), "I2") {
				t.Fatalf("esperava erro citando I2, veio %v", err)
			}
		})
	}
}

// TestParseCabecalhoDataAlmoco_TextoLegado_Recusa prova a decisão da dona
// (2026-09-23, AD-064/§D14): A1 só aceita SERIAL de data daqui pra frente —
// o formato de texto "<dia> de <mês>" (sem ano) foi REMOVIDO, porque uma
// aba de 2027 escrita em texto entraria com anoCarga2026 em silêncio.
func TestParseCabecalhoDataAlmoco_TextoLegado_Recusa(t *testing.T) {
	for _, entrada := range []string{"25 de janeiro", "22 de fevereiro", "31 de maio"} {
		if _, _, err := parseCabecalhoDataAlmoco(entrada); err == nil {
			t.Errorf("parseCabecalhoDataAlmoco(%q): esperava recusa — texto legado não é mais aceito desde AD-064", entrada)
		}
	}
}

func TestParseCabecalhoDataAlmoco_SerialDeData(t *testing.T) {
	// 46173 = 2026-05-31; 46023 = 2026-01-01 (época 1899-12-30).
	casos := map[string][2]int{
		"46173":   {31, 5},
		"46023":   {1, 1},
		" 46173 ": {31, 5},
	}
	for entrada, esperado := range casos {
		dia, mes, err := parseCabecalhoDataAlmoco(entrada)
		if err != nil {
			t.Errorf("parseCabecalhoDataAlmoco(%q): %v", entrada, err)
			continue
		}
		if dia != esperado[0] || mes != esperado[1] {
			t.Errorf("parseCabecalhoDataAlmoco(%q) = (%d,%d), esperava (%d,%d)", entrada, dia, mes, esperado[0], esperado[1])
		}
	}
}

func TestParseCabecalhoDataAlmoco_SerialForaDoAnoDaCargaRecusa(t *testing.T) {
	// 46022 = 2025-12-31; 46388 = 2027-01-01.
	for _, entrada := range []string{"46022", "46388"} {
		if _, _, err := parseCabecalhoDataAlmoco(entrada); err == nil {
			t.Errorf("parseCabecalhoDataAlmoco(%q): esperava recusa por ano fora da carga", entrada)
		} else if strings.Contains(err.Error(), entrada) {
			t.Errorf("erro interpola o valor cru de A1: %v", err)
		}
	}
}

// almocoFixtureMultiAbas monta um snapshot com múltiplas abas, cada uma
// descrita por celulasPorAba[aba]. Desde AD-071 (§D15) ParseAlmoco lê uma
// aba só; o helper serve aos testes que provam que as OUTRAS abas presentes
// no snapshot nunca são lidas (executor_almoco_test.go).
func almocoFixtureMultiAbas(t *testing.T, abas []string, celulasPorAba map[string]map[string]string) Planilha {
	t.Helper()
	matriz := make(map[string][][]string, len(abas))
	for _, aba := range abas {
		matriz[aba] = matrizDeCelulas(t, celulasPorAba[aba])
	}
	return googlesheets.DeMatriz(abas, matriz)
}

// TestParseAlmoco_PrimeiraAbaValida_UmEventoComDataDeA1: a primeira aba
// visível (a única lida, AD-071/§D15) com A1 serial do ano da carga e
// "Notas" em T4 vira exatamente um evento, com a data de A1.
func TestParseAlmoco_PrimeiraAbaValida_UmEventoComDataDeA1(t *testing.T) {
	aba := "Setembro" // 46292 = 2026-09-27
	f := almocoFixtureMultiAbas(t, []string{aba}, map[string]map[string]string{
		aba: {"A1": "46292", "E2": "25.00", "H2": "18.00", "T4": "Notas"},
	})
	eventos, err := ParseAlmoco(f, "almoco.xlsx", aba)
	if err != nil {
		t.Fatalf("ParseAlmoco: %v", err)
	}
	if len(eventos) != 1 || eventos[0].Aba != aba || eventos[0].Data != "2026-09-27" {
		t.Fatalf("esperava 1 evento (%q, 2026-09-27), veio %+v", aba, eventos)
	}
}

// TestParseAlmoco_PrimeiraAbaSemMarcadorNotas_ErroFatal cobre a checagem de
// T4 (AD-071, §D15): A1 válido não basta — T4 precisa ser exatamente
// "Notas". Uma cópia de impressão na primeira posição é ERRO FATAL (não há
// outra aba a tentar), nomeando a aba e T4.
func TestParseAlmoco_PrimeiraAbaSemMarcadorNotas_ErroFatal(t *testing.T) {
	for _, valorT4 := range []string{"Observações", "", "notas"} {
		t.Run("T4="+valorT4, func(t *testing.T) {
			aba := "Maio (impressão)"
			f := almocoFixtureMultiAbas(t, []string{aba}, map[string]map[string]string{
				aba: {"A1": "46173", "E2": "25.00", "H2": "18.00", "T4": valorT4},
			})
			eventos, err := ParseAlmoco(f, "almoco.xlsx", aba)
			if err == nil {
				t.Fatal("esperava erro fatal: primeira aba sem \"Notas\" em T4")
			}
			if eventos != nil {
				t.Errorf("erro fatal não deveria devolver eventos, veio %+v", eventos)
			}
			if !strings.Contains(err.Error(), aba) || !strings.Contains(err.Error(), "T4") {
				t.Errorf("erro deveria nomear a aba %q e T4, veio: %v", aba, err)
			}
		})
	}
}

// TestParseAlmoco_PrimeiraAbaComA1Invalido_ErrosFatalDistintos: texto que não
// é serial de data e serial válido de outro ano (2027) são dois erros FATAIS
// com mensagens DIFERENTES — os consertos são diferentes (corrigir A1/mover
// a aba vs. atualizar o ano da carga). Nenhum interpola o valor de A1.
func TestParseAlmoco_PrimeiraAbaComA1Invalido_ErrosFatalDistintos(t *testing.T) {
	casos := []struct {
		nome, valorA1, trechoWant string
	}{
		{"texto que nao e serial", "Resumo", "não tem uma data válida em A1"},
		{"serial fora do ano (2027)", "46388", "fora do ano da carga"},
	}
	mensagens := make([]string, 0, len(casos))
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			aba := "Aba Invalida"
			f := almocoFixtureMultiAbas(t, []string{aba}, map[string]map[string]string{
				aba: {"A1": c.valorA1, "T4": "Notas"},
			})
			_, err := ParseAlmoco(f, "almoco.xlsx", aba)
			if err == nil {
				t.Fatal("esperava erro fatal")
			}
			if !strings.Contains(err.Error(), c.trechoWant) || !strings.Contains(err.Error(), aba) {
				t.Errorf("erro deveria conter %q e o nome da aba, veio: %v", c.trechoWant, err)
			}
			if strings.Contains(err.Error(), c.valorA1) {
				t.Errorf("erro interpola o valor cru de A1: %v", err)
			}
			mensagens = append(mensagens, err.Error())
		})
	}
	if len(mensagens) == 2 && mensagens[0] == mensagens[1] {
		t.Errorf("os dois erros de A1 deveriam ser distintos, vieram iguais: %q", mensagens[0])
	}
}

// TestParseAlmoco_A1InvalidoComLixoNasLinhas_ErroDeA1 prova "validar antes
// de ler linha de dado" (Delta.md §Mudança 2026-09-27, "Mantido,
// explicitamente"; Fase 3 R2-W3): lixo em E2/E4 quebraria paraCentavos/
// lerQuantidade se fosse lido, mas o erro devolvido é o de A1 — a aba é
// recusada antes de qualquer linha de dado.
func TestParseAlmoco_A1InvalidoComLixoNasLinhas_ErroDeA1(t *testing.T) {
	aba := "Resumo"
	f := almocoFixtureMultiAbas(t, []string{aba}, map[string]map[string]string{
		aba: {
			"A1": "não é uma data", "T4": "Notas",
			"E2": "isto não é dinheiro", "E4": "isto não é uma quantidade válida",
		},
	})
	_, err := ParseAlmoco(f, "almoco.xlsx", aba)
	if err == nil {
		t.Fatal("esperava erro fatal de A1")
	}
	if !strings.Contains(err.Error(), "não tem uma data válida em A1") {
		t.Errorf("esperava o erro de A1 (validação antes das linhas), veio: %v", err)
	}
}

// TestParseAlmoco_SalvaEReabreArquivoReal foi REMOVIDO nesta migração
// (Architect.md AD-058/Delta.md — migração total para fonte Google Sheets):
// provava que o parser funcionava sobre um `.xlsx` de verdade salvo em
// disco, via `AbrirPlanilha`. `AbrirPlanilha` foi removida — o modo `.xlsx`
// saiu por inteiro do caminho de produção e de teste. O equivalente de
// "funciona sobre a coisa real" agora é `googlesheets.Baixar` (testado em
// `internal/googlesheets`, sem rede) e o snapshot resultante satisfazendo
// `Planilha` estruturalmente — não há mais "disco" a reabrir.
