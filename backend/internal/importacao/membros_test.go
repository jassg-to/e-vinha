package importacao

import (
	"strings"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/googlesheets"
)

// membrosFixtureMutavel monta as três abas de membros como matrizes
// (map[aba][][]string) MUTÁVEIS — os testes que precisam adicionar linhas
// (SetCellStr(abaX, "B2", ...) depois da fixture pronta) escrevem
// diretamente nesta matriz antes de chamar snapshotDeFixtureMembros.
type membrosFixtureMutavel struct {
	celulas map[string]map[string]string // aba → eixo → valor
}

func novaMembrosFixtureMutavel() *membrosFixtureMutavel {
	return &membrosFixtureMutavel{celulas: map[string]map[string]string{
		abaMasterMemberList: {
			"A1": "ID Membro", "B1": "Nome completo", "C1": "Email", "D1": "Telefone",
			"E1": "Endereço Completo", "F1": "Data membro desde", "G1": "Status atual",
			"H1": "Data do último pagamento",
		},
		abaPaymentHistory: {
			"A1": "ID_Transação", "B1": "Nome do membro", "C1": "E-mail do membro",
			"D1": "Data do pagamento", "E1": "Ano Referência",
		},
		abaFormResponses: {
			"A1": "Consentimento CASL", "B1": "Uso de imagem",
		},
	}}
}

func (m *membrosFixtureMutavel) SetCellStr(aba, eixo, valor string) error {
	if m.celulas[aba] == nil {
		m.celulas[aba] = map[string]string{}
	}
	m.celulas[aba][eixo] = valor
	return nil
}

func (m *membrosFixtureMutavel) planilha(t *testing.T) Planilha {
	t.Helper()
	abas := []string{abaMasterMemberList, abaPaymentHistory, abaFormResponses}
	celulas := make(map[string][][]string, len(abas))
	for _, aba := range abas {
		celulas[aba] = matrizDeCelulas(t, m.celulas[aba])
	}
	return googlesheets.DeMatriz(abas, celulas)
}

// membrosFixture preserva a assinatura antiga (devolve algo que aceita
// SetCellStr) — os call sites que faziam `f.SetCellStr(...)` depois de
// montar a fixture continuam funcionando sem mudança de corpo.
func membrosFixture(t *testing.T) *membrosFixtureMutavel {
	t.Helper()
	return novaMembrosFixtureMutavel()
}

func TestParseMembros_JuncaoPorEmail(t *testing.T) {
	f := membrosFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("SetCellStr: %v", err)
		}
	}
	must(f.SetCellStr(abaMasterMemberList, "A2", "1"))
	must(f.SetCellStr(abaMasterMemberList, "B2", "Fulana de Tal"))
	must(f.SetCellStr(abaMasterMemberList, "C2", "fulana@example.test"))
	must(f.SetCellStr(abaMasterMemberList, "D2", "555-0100"))
	must(f.SetCellStr(abaMasterMemberList, "F2", "2020"))
	must(f.SetCellStr(abaMasterMemberList, "G2", "Active"))

	must(f.SetCellStr(abaPaymentHistory, "A2", "T1"))
	must(f.SetCellStr(abaPaymentHistory, "B2", "Fulana de Tal"))
	must(f.SetCellStr(abaPaymentHistory, "C2", "FULANA@example.test")) // maiúsculo — junção case-insensitive
	must(f.SetCellStr(abaPaymentHistory, "D2", "15/01/2026"))
	must(f.SetCellStr(abaPaymentHistory, "E2", "2026"))

	resultado, err := ParseMembros(f.planilha(t), "membros.xlsx")
	if err != nil {
		t.Fatalf("ParseMembros: %v", err)
	}
	if len(resultado.Membros) != 1 {
		t.Fatalf("esperava 1 membro, veio %d", len(resultado.Membros))
	}
	m := resultado.Membros[0]
	if m.DataRegistro != "2020-01-01" {
		t.Errorf("DataRegistro = %q, esperava 2020-01-01", m.DataRegistro)
	}
	if len(m.Renovacoes) != 1 || m.Renovacoes[0].Ano != 2026 || m.Renovacoes[0].Data != "2026-01-15" {
		t.Fatalf("renovações = %+v", m.Renovacoes)
	}
}

// TestParseMembros_PaganteSemMembro_CriaMembroRascunho prova a decisão da
// dona (AD-057): uma linha de Payment History sem match na Master member
// list não é mais recusada — vira membro rascunho, com telefone vazio (a
// aba não tem essa coluna) e um Aviso (não uma Ocorrência de recusa)
// nomeando a coordenada.
func TestParseMembros_PaganteSemMembro_CriaMembroRascunho(t *testing.T) {
	f := membrosFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("SetCellStr: %v", err)
		}
	}
	must(f.SetCellStr(abaPaymentHistory, "B2", "Orfao Novo"))
	must(f.SetCellStr(abaPaymentHistory, "C2", "orfao@example.test"))
	must(f.SetCellStr(abaPaymentHistory, "D2", "15/01/2026"))
	must(f.SetCellStr(abaPaymentHistory, "E2", "2026"))

	resultado, err := ParseMembros(f.planilha(t), "membros.xlsx")
	if err != nil {
		t.Fatalf("ParseMembros: %v", err)
	}
	if len(resultado.Ocorrencias) != 0 {
		t.Fatalf("não deveria haver recusa, veio %+v", resultado.Ocorrencias)
	}
	if len(resultado.Membros) != 1 {
		t.Fatalf("esperava 1 membro rascunho, veio %d", len(resultado.Membros))
	}
	m := resultado.Membros[0]
	if m.Nome != "Orfao Novo" {
		t.Errorf("Nome = %q, esperava %q", m.Nome, "Orfao Novo")
	}
	if m.Email != "orfao@example.test" {
		t.Errorf("Email = %q, esperava %q", m.Email, "orfao@example.test")
	}
	if m.Telefone != "" {
		t.Errorf("Telefone = %q, esperava vazio (Payment History não tem telefone)", m.Telefone)
	}
	if m.DataRegistro != "2026-01-01" {
		t.Errorf("DataRegistro = %q, esperava 2026-01-01 (ano da própria linha fundadora)", m.DataRegistro)
	}
	// linha fundadora é consumida pela criação — não vira TAMBÉM renovação
	// do mesmo ano (não contar o pagamento fundador duas vezes).
	if len(m.Renovacoes) != 0 {
		t.Fatalf("linha fundadora não deveria virar renovação, veio %+v", m.Renovacoes)
	}
	if len(resultado.Avisos) != 1 || !strings.Contains(resultado.Avisos[0], "AD-057") {
		t.Fatalf("esperava 1 aviso de membro incompleto (AD-057), veio %+v", resultado.Avisos)
	}
}

// TestParseMembros_DuasLinhasMesmoEmailNovo_NaoDuplica prova o ponto 1 da
// decisão (AD-057): duas linhas de Payment History sem match, com o MESMO
// e-mail ainda não visto nesta carga, não podem gerar dois membros. A
// primeira funda o rascunho; a segunda deve encontrá-lo via indicePorEmail
// (atualizado no momento da criação, não só ao final) e seguir o caminho
// normal — aqui, mesmo ano do registro, então BR-MBR-004 recusa a
// "renovação" redundante em vez de duplicar.
func TestParseMembros_DuasLinhasMesmoEmailNovo_NaoDuplica(t *testing.T) {
	f := membrosFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("SetCellStr: %v", err)
		}
	}
	must(f.SetCellStr(abaPaymentHistory, "B2", "Duplicado Novo"))
	must(f.SetCellStr(abaPaymentHistory, "C2", "duplicado-novo@example.test"))
	must(f.SetCellStr(abaPaymentHistory, "D2", "15/01/2026"))
	must(f.SetCellStr(abaPaymentHistory, "E2", "2026"))
	must(f.SetCellStr(abaPaymentHistory, "B3", "Duplicado Novo"))
	must(f.SetCellStr(abaPaymentHistory, "C3", "duplicado-novo@example.test"))
	must(f.SetCellStr(abaPaymentHistory, "D3", "20/01/2026"))
	must(f.SetCellStr(abaPaymentHistory, "E3", "2026")) // mesmo ano do registro fundado na linha 2

	resultado, err := ParseMembros(f.planilha(t), "membros.xlsx")
	if err != nil {
		t.Fatalf("ParseMembros: %v", err)
	}
	if len(resultado.Membros) != 1 {
		t.Fatalf("esperava 1 membro só (sem duplicar), veio %d: %+v", len(resultado.Membros), resultado.Membros)
	}
	if len(resultado.Membros[0].Renovacoes) != 0 {
		t.Fatalf("segunda linha (mesmo ano do registro) não deveria virar renovação, veio %+v", resultado.Membros[0].Renovacoes)
	}
	achouBRMBR004 := false
	for _, o := range resultado.Ocorrencias {
		if o.BR == "BR-MBR-004" {
			achouBRMBR004 = true
		}
	}
	if !achouBRMBR004 {
		t.Fatalf("esperava ocorrência BR-MBR-004 para a segunda linha, veio %+v", resultado.Ocorrencias)
	}
	if len(resultado.Avisos) != 1 {
		t.Fatalf("esperava exatamente 1 aviso (só a criação, não a segunda linha), veio %+v", resultado.Avisos)
	}
}

// TestParseMembros_DuasLinhasMesmoEmailNovo_AnoDiferente_RenovacaoNormal
// completa o ponto 1: quando a segunda linha do mesmo e-mail novo é de ano
// DIFERENTE do registro, ela vira renovação normal — não BR-MBR-004, não
// duplicata.
func TestParseMembros_DuasLinhasMesmoEmailNovo_AnoDiferente_RenovacaoNormal(t *testing.T) {
	f := membrosFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("SetCellStr: %v", err)
		}
	}
	must(f.SetCellStr(abaPaymentHistory, "B2", "Renovador Novo"))
	must(f.SetCellStr(abaPaymentHistory, "C2", "renovador-novo@example.test"))
	must(f.SetCellStr(abaPaymentHistory, "D2", "15/01/2025"))
	must(f.SetCellStr(abaPaymentHistory, "E2", "2025"))
	must(f.SetCellStr(abaPaymentHistory, "B3", "Renovador Novo"))
	must(f.SetCellStr(abaPaymentHistory, "C3", "renovador-novo@example.test"))
	must(f.SetCellStr(abaPaymentHistory, "D3", "20/01/2026"))
	must(f.SetCellStr(abaPaymentHistory, "E3", "2026"))

	resultado, err := ParseMembros(f.planilha(t), "membros.xlsx")
	if err != nil {
		t.Fatalf("ParseMembros: %v", err)
	}
	if len(resultado.Membros) != 1 {
		t.Fatalf("esperava 1 membro, veio %d", len(resultado.Membros))
	}
	if resultado.Membros[0].DataRegistro != "2025-01-01" {
		t.Fatalf("DataRegistro deveria ser o ano da linha fundadora (2025), veio %q", resultado.Membros[0].DataRegistro)
	}
	if len(resultado.Membros[0].Renovacoes) != 1 || resultado.Membros[0].Renovacoes[0].Ano != 2026 {
		t.Fatalf("esperava 1 renovação de 2026, veio %+v", resultado.Membros[0].Renovacoes)
	}
}

// TestParseMembros_EmailJaCasaComMaster_ComportamentoInalterado é a
// regressão exigida pelo ponto 5c: e-mail que JÁ casa com a Master member
// list continua seguindo o caminho de junção normal, nunca o de criação de
// rascunho — mesmo cenário de TestParseMembros_JuncaoPorEmail, checado aqui
// de novo lado a lado com os testes de rascunho para deixar a cobertura de
// não-regressão explícita.
func TestParseMembros_EmailJaCasaComMaster_ComportamentoInalterado(t *testing.T) {
	f := membrosFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("SetCellStr: %v", err)
		}
	}
	must(f.SetCellStr(abaMasterMemberList, "B2", "Ja Cadastrada"))
	must(f.SetCellStr(abaMasterMemberList, "C2", "jacadastrada@example.test"))
	must(f.SetCellStr(abaMasterMemberList, "D2", "555-0199"))
	must(f.SetCellStr(abaMasterMemberList, "F2", "2020"))

	must(f.SetCellStr(abaPaymentHistory, "B2", "Ja Cadastrada"))
	must(f.SetCellStr(abaPaymentHistory, "C2", "JACADASTRADA@example.test"))
	must(f.SetCellStr(abaPaymentHistory, "D2", "15/01/2026"))
	must(f.SetCellStr(abaPaymentHistory, "E2", "2026"))

	resultado, err := ParseMembros(f.planilha(t), "membros.xlsx")
	if err != nil {
		t.Fatalf("ParseMembros: %v", err)
	}
	if len(resultado.Membros) != 1 {
		t.Fatalf("esperava 1 membro (o já cadastrado, sem rascunho extra), veio %d", len(resultado.Membros))
	}
	m := resultado.Membros[0]
	if m.Telefone != "555-0199" {
		t.Errorf("Telefone = %q, esperava o telefone da Master member list preservado (%q)", m.Telefone, "555-0199")
	}
	if m.DataRegistro != "2020-01-01" {
		t.Errorf("DataRegistro = %q, esperava 2020-01-01 (da Master member list, não da linha de pagamento)", m.DataRegistro)
	}
	if len(m.Renovacoes) != 1 || m.Renovacoes[0].Ano != 2026 {
		t.Fatalf("esperava 1 renovação de 2026, veio %+v", m.Renovacoes)
	}
	if len(resultado.Avisos) != 0 {
		t.Fatalf("não deveria haver aviso de rascunho para membro já cadastrado, veio %+v", resultado.Avisos)
	}
}

func TestParseMembros_RenovacaoAnoDeRegistro_RecusaBRMBR004(t *testing.T) {
	f := membrosFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("SetCellStr: %v", err)
		}
	}
	must(f.SetCellStr(abaMasterMemberList, "B2", "Recem Filiada"))
	must(f.SetCellStr(abaMasterMemberList, "C2", "recem@example.test"))
	must(f.SetCellStr(abaMasterMemberList, "F2", "2026"))

	must(f.SetCellStr(abaPaymentHistory, "C2", "recem@example.test"))
	must(f.SetCellStr(abaPaymentHistory, "D2", "15/01/2026"))
	must(f.SetCellStr(abaPaymentHistory, "E2", "2026")) // mesmo ano do registro

	resultado, err := ParseMembros(f.planilha(t), "membros.xlsx")
	if err != nil {
		t.Fatalf("ParseMembros: %v", err)
	}
	if len(resultado.Membros) != 1 || len(resultado.Membros[0].Renovacoes) != 0 {
		t.Fatalf("renovação do ano de registro não deveria ser aceita, veio %+v", resultado.Membros)
	}
	achou := false
	for _, o := range resultado.Ocorrencias {
		if o.BR == "BR-MBR-004" {
			achou = true
		}
	}
	if !achou {
		t.Fatalf("esperava ocorrência BR-MBR-004, veio %+v", resultado.Ocorrencias)
	}
}

func TestParseMembros_SegundaLinhaMesmoEmail_RecusaBRMBR001(t *testing.T) {
	f := membrosFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("SetCellStr: %v", err)
		}
	}
	must(f.SetCellStr(abaMasterMemberList, "B2", "Primeira Linha"))
	must(f.SetCellStr(abaMasterMemberList, "C2", "duplicado@example.test"))
	must(f.SetCellStr(abaMasterMemberList, "F2", "2020"))
	must(f.SetCellStr(abaMasterMemberList, "B3", "Segunda Linha"))
	must(f.SetCellStr(abaMasterMemberList, "C3", "duplicado@example.test"))
	must(f.SetCellStr(abaMasterMemberList, "F3", "2021"))

	resultado, err := ParseMembros(f.planilha(t), "membros.xlsx")
	if err != nil {
		t.Fatalf("ParseMembros: %v", err)
	}
	if len(resultado.Membros) != 1 {
		t.Fatalf("esperava 1 membro (a segunda linha é recusada), veio %d", len(resultado.Membros))
	}
	if len(resultado.Ocorrencias) != 1 || resultado.Ocorrencias[0].BR != "BR-MBR-001" {
		t.Fatalf("esperava 1 ocorrência BR-MBR-001, veio %+v", resultado.Ocorrencias)
	}
}

func TestParseMembros_FormResponsesIgnoradaEReportadaPorColuna(t *testing.T) {
	f := membrosFixture(t)
	resultado, err := ParseMembros(f.planilha(t), "membros.xlsx")
	if err != nil {
		t.Fatalf("ParseMembros: %v", err)
	}
	achouCASL := false
	for _, c := range resultado.ColunasIgnoradas {
		if c == "Consentimento CASL" {
			achouCASL = true
		}
	}
	if !achouCASL {
		t.Fatalf("esperava 'Consentimento CASL' entre as colunas ignoradas, veio %+v", resultado.ColunasIgnoradas)
	}
}

func TestParseMembros_CabecalhoRenomeado_RecusaAba(t *testing.T) {
	f := membrosFixture(t)
	if err := f.SetCellStr(abaMasterMemberList, "C1", "E-mail"); err != nil { // renomeado
		t.Fatalf("SetCellStr: %v", err)
	}
	_, err := ParseMembros(f.planilha(t), "membros.xlsx")
	if err == nil {
		t.Fatal("esperava recusa por cabeçalho renomeado")
	}
}

// --- parseAno ---

func TestParseAno_Inteiro(t *testing.T) {
	got, err := parseAno("2019")
	if err != nil || got != 2019 {
		t.Fatalf("parseAno(\"2019\") = (%d, %v), want (2019, nil)", got, err)
	}
}

// TestParseAno_FloatSemCasaDecimal prova a razão de existir desta função:
// uma célula numérica sem casa decimal visível ("2019") ainda pode devolver
// "2019.0" via RawCellValue — achado real em membros.xlsx linha 2
// (2026-09-06), depois que a resolução de coluna por texto (AD-053) parou de
// mascarar o problema apontando para a coluna errada.
func TestParseAno_FloatSemCasaDecimal(t *testing.T) {
	got, err := parseAno("2019.0")
	if err != nil || got != 2019 {
		t.Fatalf("parseAno(\"2019.0\") = (%d, %v), want (2019, nil)", got, err)
	}
}

func TestParseAno_FracionarioDeVerdade_Recusa(t *testing.T) {
	if _, err := parseAno("2019.5"); err == nil {
		t.Fatal("esperava recusa: 2019.5 não é um ano")
	}
}

func TestParseAno_NaoNumerico_Recusa(t *testing.T) {
	if _, err := parseAno("vinte e dezenove"); err == nil {
		t.Fatal("esperava recusa: não numérico")
	}
}

// --- heuristicaDataAmbigua ---

func TestHeuristicaDataAmbigua_JaNaoFutura_NaoTroca(t *testing.T) {
	got, trocou := heuristicaDataAmbigua("2026-02-11", "2026-09-06")
	if trocou || got != "2026-02-11" {
		t.Fatalf("data já não-futura não deveria trocar, veio (%q, %v)", got, trocou)
	}
}

// TestHeuristicaDataAmbigua_FuturaDiaSwappable_Troca prova o achado real
// (membros.xlsx "Payment  History", 2026-09-06): serial do Excel guardou
// "2026-11-02" (novembro) porque quem digitou pensava em dd/mm ("11/02" =
// 11 de fevereiro) e o Excel leu mm/dd. Dia=02 <=12, então a troca produz
// 2026-02-11, que não é mais futura.
func TestHeuristicaDataAmbigua_FuturaDiaSwappable_Troca(t *testing.T) {
	got, trocou := heuristicaDataAmbigua("2026-11-02", "2026-09-06")
	if !trocou || got != "2026-02-11" {
		t.Fatalf("heuristicaDataAmbigua(\"2026-11-02\", \"2026-09-06\") = (%q, %v), want (\"2026-02-11\", true)", got, trocou)
	}
}

func TestHeuristicaDataAmbigua_DiaMaiorQue12_NaoTroca(t *testing.T) {
	got, trocou := heuristicaDataAmbigua("2026-11-13", "2026-09-06")
	if trocou || got != "2026-11-13" {
		t.Fatalf("dia>12 não tem para onde trocar, veio (%q, %v)", got, trocou)
	}
}

func TestHeuristicaDataAmbigua_TrocaAindaFutura_MantemOriginal(t *testing.T) {
	// 2026-11-08 trocada vira 2026-08-11 — mas se "hoje" for 2026-01-01, os
	// dois lados continuam no futuro. Nem a troca ajuda; mantém a original.
	got, trocou := heuristicaDataAmbigua("2026-11-08", "2026-01-01")
	if trocou || got != "2026-11-08" {
		t.Fatalf("troca que continua futura não deveria ser aplicada, veio (%q, %v)", got, trocou)
	}
}

// TestParseMembros_LinhasSemAnoOuSemEmail_ViramOcorrencia prova a decisão da
// dona (2026-09-23): linha da Master member list sem "Data membro desde" ou
// com nome mas sem e-mail é recusada como Ocorrencia e a carga segue — sem
// abortar e sem sumir calada. Linha sem nome e sem e-mail continua sendo
// cauda da grade, sem Ocorrencia.
func TestParseMembros_LinhasSemAnoOuSemEmail_ViramOcorrencia(t *testing.T) {
	f := membrosFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("SetCellStr: %v", err)
		}
	}
	// Linha 2: membro válido.
	must(f.SetCellStr(abaMasterMemberList, "B2", "Fulana de Tal"))
	must(f.SetCellStr(abaMasterMemberList, "C2", "fulana@example.test"))
	must(f.SetCellStr(abaMasterMemberList, "F2", "2020"))
	// Linha 3: e-mail mas sem ano.
	must(f.SetCellStr(abaMasterMemberList, "B3", "Sem Ano Teste"))
	must(f.SetCellStr(abaMasterMemberList, "C3", "semano@example.test"))
	must(f.SetCellStr(abaMasterMemberList, "G3", "Inactive"))
	// Linha 4: nome mas sem e-mail.
	must(f.SetCellStr(abaMasterMemberList, "B4", "Sem Email Teste"))
	must(f.SetCellStr(abaMasterMemberList, "D4", "555-0199"))
	// Linha 5: cauda vazia com só o status — não é Ocorrencia.
	must(f.SetCellStr(abaMasterMemberList, "G5", "Inactive"))

	resultado, err := ParseMembros(f.planilha(t), "membros.xlsx")
	if err != nil {
		t.Fatalf("ParseMembros não deveria abortar: %v", err)
	}
	if len(resultado.Membros) != 1 || resultado.Membros[0].Email != "fulana@example.test" {
		t.Fatalf("esperava só o membro válido, veio %+v", resultado.Membros)
	}
	esperado := map[int]Ocorrencia{
		3: {Coord: Coordenada{Arquivo: "membros.xlsx", Aba: abaMasterMemberList, Linha: 3, Coluna: "F"}, Motivo: MotivoMembroSemAnoEntrada},
		4: {Coord: Coordenada{Arquivo: "membros.xlsx", Aba: abaMasterMemberList, Linha: 4, Coluna: "C"}, Motivo: MotivoMembroSemEmail},
	}
	if len(resultado.Ocorrencias) != len(esperado) {
		t.Fatalf("esperava %d ocorrências, veio %+v", len(esperado), resultado.Ocorrencias)
	}
	for _, o := range resultado.Ocorrencias {
		if e, ok := esperado[o.Coord.Linha]; !ok || o != e {
			t.Errorf("ocorrência inesperada %+v", o)
		}
	}
}
