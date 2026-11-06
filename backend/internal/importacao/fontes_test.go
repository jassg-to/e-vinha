package importacao

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/googlesheets"
)

// --- I3: lerFontes ---

func escreverFontesJSON(t *testing.T, dir, conteudo string) string {
	t.Helper()
	caminho := filepath.Join(dir, "fontes.json")
	if err := os.WriteFile(caminho, []byte(conteudo), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return caminho
}

func TestLerFontes_OK_TresChaves(t *testing.T) {
	dir := t.TempDir()
	caminho := escreverFontesJSON(t, dir, `{
		"almoco": "https://docs.google.com/spreadsheets/d/AAA111/edit",
		"atendimento": "https://docs.google.com/spreadsheets/d/BBB222/edit",
		"membros": "https://docs.google.com/spreadsheets/d/CCC333/edit"
	}`)
	f, err := lerFontes(caminho, FonteAlmoco)
	if err != nil {
		t.Fatalf("lerFontes: %v", err)
	}
	if f.Almoco == "" || f.Atendimento == "" || f.Membros == "" {
		t.Fatalf("fontes incompletas: %+v", f)
	}
}

// TestLerFontes_SoAChaveEscolhida_Aceita prova o núcleo de §D1: a dona pode
// carregar uma fonte sem ter as outras duas no arquivo.
func TestLerFontes_SoAChaveEscolhida_Aceita(t *testing.T) {
	dir := t.TempDir()
	caminho := escreverFontesJSON(t, dir, `{
		"membros": "https://docs.google.com/spreadsheets/d/CCC333/edit"
	}`)
	f, err := lerFontes(caminho, FonteMembros)
	if err != nil {
		t.Fatalf("lerFontes: %v", err)
	}
	if f.Membros == "" {
		t.Fatal("esperava f.Membros preenchido")
	}
	if f.Almoco != "" || f.Atendimento != "" {
		t.Fatalf("fontes não pedidas deveriam ficar vazias, veio: %+v", f)
	}
}

func TestLerFontes_ArquivoAusente_Recusa(t *testing.T) {
	dir := t.TempDir()
	_, err := lerFontes(filepath.Join(dir, "nao-existe.json"), FonteAlmoco)
	if err == nil {
		t.Fatal("esperava recusa: arquivo ausente")
	}
}

func TestLerFontes_JSONInvalido_Recusa(t *testing.T) {
	dir := t.TempDir()
	caminho := escreverFontesJSON(t, dir, "isto não é json")
	if _, err := lerFontes(caminho, FonteAlmoco); err == nil {
		t.Fatal("esperava recusa: JSON inválido")
	}
}

// TestLerFontes_ChaveEscolhidaAusente_Recusa: a chave da FONTE PEDIDA é a
// única obrigatória — ausente, recusa nomeando-a (Architect.md §D1).
func TestLerFontes_ChaveEscolhidaAusente_Recusa(t *testing.T) {
	dir := t.TempDir()
	caminho := escreverFontesJSON(t, dir, `{
		"almoco": "https://docs.google.com/spreadsheets/d/AAA111/edit",
		"atendimento": "https://docs.google.com/spreadsheets/d/BBB222/edit"
	}`)
	_, err := lerFontes(caminho, FonteMembros)
	if err == nil {
		t.Fatal("esperava recusa: chave 'membros' (a fonte escolhida) ausente")
	}
	if !strings.Contains(err.Error(), "membros") {
		t.Errorf("mensagem deveria nomear a chave ausente ('membros'), veio: %v", err)
	}
}

// TestLerFontes_OutraChaveAusente_Aceita: a chave de uma fonte NÃO
// escolhida pode faltar (Architect.md §D1, Q1 — ordem livre).
func TestLerFontes_OutraChaveAusente_Aceita(t *testing.T) {
	dir := t.TempDir()
	caminho := escreverFontesJSON(t, dir, `{
		"almoco": "https://docs.google.com/spreadsheets/d/AAA111/edit"
	}`)
	if _, err := lerFontes(caminho, FonteAlmoco); err != nil {
		t.Fatalf("chave de fonte não escolhida ausente não deveria recusar: %v", err)
	}
}

// TestLerFontes_OutraChaveVazia_Recusa: se a chave de uma fonte não
// escolhida ESTÁ presente, ela continua validada (não pode ser vazia).
func TestLerFontes_OutraChaveVazia_Recusa(t *testing.T) {
	dir := t.TempDir()
	caminho := escreverFontesJSON(t, dir, `{
		"almoco": "https://docs.google.com/spreadsheets/d/AAA111/edit",
		"atendimento": ""
	}`)
	if _, err := lerFontes(caminho, FonteAlmoco); err == nil {
		t.Fatal("esperava recusa: 'atendimento' presente mas vazia, mesmo não sendo a fonte escolhida")
	}
}

func TestLerFontes_ValorVazio_Recusa(t *testing.T) {
	dir := t.TempDir()
	caminho := escreverFontesJSON(t, dir, `{
		"almoco": "",
		"atendimento": "https://docs.google.com/spreadsheets/d/BBB222/edit",
		"membros": "https://docs.google.com/spreadsheets/d/CCC333/edit"
	}`)
	if _, err := lerFontes(caminho, FonteAlmoco); err == nil {
		t.Fatal("esperava recusa: valor vazio para 'almoco'")
	}
}

// TestLerFontes_ChaveDesconhecida_RecusaSemEcoarValor prova duas coisas ao
// mesmo tempo: a recusa por chave desconhecida (typo, ou "almoço" com
// cedilha) e que o VALOR da chave desconhecida nunca aparece na mensagem —
// é um link para um documento privado com dado pessoal real.
func TestLerFontes_ChaveDesconhecida_RecusaSemEcoarValor(t *testing.T) {
	dir := t.TempDir()
	valorSentinela := "https://docs.google.com/spreadsheets/d/ZZSENTINELA999/edit"
	caminho := escreverFontesJSON(t, dir, `{
		"almoco": "https://docs.google.com/spreadsheets/d/AAA111/edit",
		"atendimento": "https://docs.google.com/spreadsheets/d/BBB222/edit",
		"membros": "https://docs.google.com/spreadsheets/d/CCC333/edit",
		"almoço": "`+valorSentinela+`"
	}`)
	_, err := lerFontes(caminho, FonteAlmoco)
	if err == nil {
		t.Fatal("esperava recusa: chave desconhecida ('almoço' com cedilha)")
	}
	if strings.Contains(err.Error(), "ZZSENTINELA999") {
		t.Fatal("o valor da chave desconhecida vazou na mensagem de erro")
	}
}

// --- I2: GuardaDeAbas ---

func TestGuardaDeAbas_ConjuntoExato_Passa(t *testing.T) {
	err := GuardaDeAbas("almoco",
		[]string{"Maio", "Abril", "Março", "Fevereiro", "Janeiro"},
		[]string{"Maio", "Abril", "Março", "Fevereiro", "Janeiro"},
		nil,
	)
	if err != nil {
		t.Fatalf("conjunto exato deveria passar: %v", err)
	}
}

func TestGuardaDeAbas_AbaAMais_RecusaNomeandoAbaEFonte(t *testing.T) {
	err := GuardaDeAbas("almoco",
		[]string{"Maio", "Abril", "Março", "Fevereiro", "Janeiro", "12 de abril"},
		[]string{"Maio", "Abril", "Março", "Fevereiro", "Janeiro"},
		nil,
	)
	if err == nil {
		t.Fatal("esperava recusa: aba a mais")
	}
	if !strings.Contains(err.Error(), "12 de abril") || !strings.Contains(err.Error(), "almoco") {
		t.Errorf("mensagem deveria nomear a aba e a fonte, veio: %v", err)
	}
}

func TestGuardaDeAbas_AbaAMenos_Recusa(t *testing.T) {
	err := GuardaDeAbas("almoco",
		[]string{"Maio", "Abril", "Março", "Fevereiro"}, // falta Janeiro
		[]string{"Maio", "Abril", "Março", "Fevereiro", "Janeiro"},
		nil,
	)
	if err == nil {
		t.Fatal("esperava recusa: aba a menos (Janeiro ausente)")
	}
	if !strings.Contains(err.Error(), "Janeiro") {
		t.Errorf("mensagem deveria nomear a aba ausente, veio: %v", err)
	}
}

func TestGuardaDeAbas_Toleradas_NaoRecusam(t *testing.T) {
	err := GuardaDeAbas("atendimento",
		[]string{"AF 2026", "Passe 2026", "AF 2025", "Passe 2025"},
		[]string{"AF 2026", "Passe 2026"},
		[]string{"AF 2025", "Passe 2025"},
	)
	if err != nil {
		t.Fatalf("abas toleradas não deveriam recusar: %v", err)
	}
}

// TestGuardaDeAbas_DivergenciaDeNormalizacao_MensagemNomeiaOsDois prova a
// armadilha NFC/NFD nomeada em §D5 (R10): "Março" em duas formas Unicode
// diferentes é visualmente idêntico, mas a comparação é byte a byte.
func TestGuardaDeAbas_DivergenciaDeNormalizacao_MensagemNomeiaOsDois(t *testing.T) {
	nfc := "Março"            // ç = U+00E7 (um code point)
	nfd := "Marc" + "̧" + "o" // c + combining cedilla (duas formas)
	if nfc == nfd {
		t.Fatal("sanity check: as duas formas deveriam ser byte-diferentes")
	}
	err := GuardaDeAbas("almoco",
		[]string{"Maio", "Abril", nfd, "Fevereiro", "Janeiro"},
		[]string{"Maio", "Abril", nfc, "Fevereiro", "Janeiro"},
		nil,
	)
	if err == nil {
		t.Fatal("esperava recusa: NFC vs NFD divergem byte a byte")
	}
	if !strings.Contains(err.Error(), "normalização") {
		t.Errorf("mensagem deveria mencionar normalização Unicode, veio: %v", err)
	}
}

// --- planejarBusca (AD-071, Architect.md §D15) ---

// TestPlanejarBusca_Almoco_SoAPrimeiraAba prova que, com soPrimeiraAba=true
// (só "almoco"), planejarBusca baixa UMA faixa — a primeira aba visível —
// sem guarda de nome, e as demais (eventos antigos, cópias de impressão)
// nem são pedidas à API. Se a primeira é mesmo evento, decide ParseAlmoco.
func TestPlanejarBusca_Almoco_SoAPrimeiraAba(t *testing.T) {
	esp := especificacaoFonte{nome: "almoco", soPrimeiraAba: true}
	encontradas := []string{"Setembro", "Maio (impressão)", "Maio"}
	faixas, err := planejarBusca(esp, encontradas)
	if err != nil {
		t.Fatalf("planejarBusca: %v", err)
	}
	if len(faixas) != 1 {
		t.Fatalf("esperava exatamente 1 faixa, veio %d: %+v", len(faixas), faixas)
	}
	if faixas[0].Aba != "Setembro" || faixas[0].LinhasIniciais != 0 {
		t.Errorf("faixa = %+v, esperava a primeira aba inteira (Setembro)", faixas[0])
	}
}

// TestPlanejarBusca_Almoco_NenhumaAbaVisivel_Erro: todas as abas ocultas (ou
// planilha sem aba) → erro fatal nomeando a fonte, antes de qualquer busca.
func TestPlanejarBusca_Almoco_NenhumaAbaVisivel_Erro(t *testing.T) {
	esp := especificacaoFonte{nome: "almoco", soPrimeiraAba: true}
	_, err := planejarBusca(esp, nil)
	if err == nil {
		t.Fatal("esperava erro: nenhuma aba visível")
	}
	if !strings.Contains(err.Error(), "almoco") || !strings.Contains(err.Error(), "nenhuma aba visível") {
		t.Errorf("mensagem deveria nomear a fonte e dizer 'nenhuma aba visível', veio: %v", err)
	}
}

// TestPlanejarBusca_Atendimento_AbaExtra_ErroDeGuardaDeAbas prova o
// isolamento no sentido inverso: uma fonte SEM soPrimeiraAba (Atendimento)
// continua passando por GuardaDeAbas normalmente — uma aba a mais continua
// sendo recusada, exatamente como antes de AD-064/AD-071.
func TestPlanejarBusca_Atendimento_AbaExtra_ErroDeGuardaDeAbas(t *testing.T) {
	esp := especificacaoFonte{
		nome:  "atendimento",
		lidas: abasAtendimentoLidas, toleradas: abasAtendimentoToleradas,
		faixas: []googlesheets.Faixa{{Aba: "AF 2026"}, {Aba: "Passe 2026"}},
	}
	encontradas := []string{"AF 2026", "Passe 2026", "AF 2025", "Passe 2025", "Aba Inesperada"}
	if _, err := planejarBusca(esp, encontradas); err == nil {
		t.Fatal("esperava recusa de GuardaDeAbas: aba a mais no Atendimento (isolamento de AD-064)")
	}
}

// TestPlanejarBusca_Membros_AbaFaltando_ErroDeGuardaDeAbas: mesma prova de
// isolamento para Membros, no sentido "aba a menos".
func TestPlanejarBusca_Membros_AbaFaltando_ErroDeGuardaDeAbas(t *testing.T) {
	esp := especificacaoFonte{
		nome: "membros", lidas: abasMembrosLidas,
		faixas: []googlesheets.Faixa{{Aba: abaMasterMemberList}, {Aba: abaPaymentHistory}},
	}
	encontradas := []string{abaMasterMemberList, abaPaymentHistory} // falta abaFormResponses
	if _, err := planejarBusca(esp, encontradas); err == nil {
		t.Fatal("esperava recusa de GuardaDeAbas: aba a menos nos Membros (isolamento de AD-064)")
	}
}

// TestPlanejarBusca_Atendimento_ConjuntoExato_PassaESegueEspFaixas prova que
// o caminho feliz (sem soPrimeiraAba) devolve esp.faixas tal como
// declarado — sem mudança de comportamento.
func TestPlanejarBusca_Atendimento_ConjuntoExato_PassaESegueEspFaixas(t *testing.T) {
	espFaixas := []googlesheets.Faixa{{Aba: "AF 2026"}, {Aba: "Passe 2026"}}
	esp := especificacaoFonte{
		nome:  "atendimento",
		lidas: abasAtendimentoLidas, toleradas: abasAtendimentoToleradas,
		faixas: espFaixas,
	}
	encontradas := []string{"AF 2026", "Passe 2026", "AF 2025", "Passe 2025"}
	faixas, err := planejarBusca(esp, encontradas)
	if err != nil {
		t.Fatalf("planejarBusca: %v", err)
	}
	if len(faixas) != len(espFaixas) {
		t.Fatalf("esperava esp.faixas tal como declarado (%d), veio %d", len(espFaixas), len(faixas))
	}
}

// --- I6: GuardaCredencialCompartilhada ---

func TestGuardaCredencialCompartilhada_ArquivosDiferentes_Passa(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "leitura.json")
	b := filepath.Join(dir, "producao.json")
	os.WriteFile(a, []byte("{}"), 0o600)
	os.WriteFile(b, []byte("{}"), 0o600)
	if err := GuardaCredencialCompartilhada(a, b); err != nil {
		t.Fatalf("arquivos diferentes não deveriam recusar: %v", err)
	}
}

func TestGuardaCredencialCompartilhada_MesmoArquivo_Recusa(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "mesma.json")
	os.WriteFile(a, []byte("{}"), 0o600)
	if err := GuardaCredencialCompartilhada(a, a); err == nil {
		t.Fatal("esperava recusa: mesmo arquivo para as duas credenciais")
	}
}

func TestGuardaCredencialCompartilhada_MesmoArquivoCaminhosDiferentes_Recusa(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.json")
	os.WriteFile(real, []byte("{}"), 0o600)
	// Caminho relativo diferente do absoluto, mas resolve para o mesmo arquivo.
	semBarra := dir + string(filepath.Separator) + "." + string(filepath.Separator) + "real.json"
	if err := GuardaCredencialCompartilhada(real, semBarra); err == nil {
		t.Fatal("esperava recusa: caminhos textualmente diferentes que resolvem para o mesmo arquivo")
	}
}

func TestGuardaCredencialCompartilhada_UmaVazia_NaoRecusa(t *testing.T) {
	if err := GuardaCredencialCompartilhada("", "/algum/caminho.json"); err != nil {
		t.Fatalf("uma das duas vazia não deveria recusar aqui (ausência é responsabilidade de outra checagem): %v", err)
	}
}
