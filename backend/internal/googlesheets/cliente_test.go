package googlesheets

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"
)

// --- G7: citarFaixa ---

func TestCitarFaixa_NomeSimples(t *testing.T) {
	got := citarFaixa(Faixa{Aba: "aba1"})
	if got != "'aba1'" {
		t.Fatalf("got %q, want %q", got, "'aba1'")
	}
}

func TestCitarFaixa_ComEspaco(t *testing.T) {
	got := citarFaixa(Faixa{Aba: "AF 2026"})
	if got != "'AF 2026'" {
		t.Fatalf("got %q, want %q", got, "'AF 2026'")
	}
}

// TestCitarFaixa_ComDoisEspacos prova o caso literal de membros.xlsx
// ("Payment  History", dois espaços) — a citação preserva os dois.
func TestCitarFaixa_ComDoisEspacos(t *testing.T) {
	got := citarFaixa(Faixa{Aba: "Payment  History"})
	if got != "'Payment  History'" {
		t.Fatalf("got %q, want %q", got, "'Payment  History'")
	}
}

func TestCitarFaixa_ComAspaSimples(t *testing.T) {
	got := citarFaixa(Faixa{Aba: "It's a sheet"})
	if got != "'It''s a sheet'" {
		t.Fatalf("got %q, want %q (aspa simples dobrada)", got, "'It''s a sheet'")
	}
}

func TestCitarFaixa_ComLinhasIniciais(t *testing.T) {
	got := citarFaixa(Faixa{Aba: "Form Responses 1", LinhasIniciais: 1})
	if got != "'Form Responses 1'!1:1" {
		t.Fatalf("got %q, want %q", got, "'Form Responses 1'!1:1")
	}
}

// --- Baixar (F2 do EvalReport de Fase 5, 2026-09-23): o adaptador
// ValueRange → Snapshot estava em 0%. Os testes abaixo isolam Baixar de
// rede e de autenticação com um http.RoundTripper falso injetado via
// option.WithHTTPClient — o próprio pacote google.golang.org/api devolve o
// http.Client passado tal como está quando ele é setado explicitamente
// (transport/http/dial.go: "if settings.HTTPClient != nil { return
// settings.HTTPClient, ... }"), sem tentar montar credencial nenhuma. Isto
// é diferente de NovoCliente (abaixo), que exercita o caminho real de
// credencial de arquivo — os dois cobrem fronteiras diferentes.

// fakeRoundTripper é um http.RoundTripper cujo comportamento é 100%
// controlado pelo teste — nunca abre socket, nunca resolve DNS.
type fakeRoundTripper struct {
	do func(*http.Request) (*http.Response, error)
}

func (f fakeRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f.do(req)
}

// clienteFalso monta um *Cliente cujo transporte HTTP é o fake acima —
// convém para testar Baixar isolado da autenticação real.
func clienteFalso(t *testing.T, do func(*http.Request) (*http.Response, error)) *Cliente {
	t.Helper()
	svc, err := sheets.NewService(context.Background(),
		option.WithHTTPClient(&http.Client{Transport: fakeRoundTripper{do: do}}),
	)
	if err != nil {
		t.Fatalf("sheets.NewService: %v", err)
	}
	return &Cliente{svc: svc}
}

// respostaJSON monta uma *http.Response 200 com o corpo serializado — o
// fake round tripper devolve isto no lugar de uma resposta de rede real.
func respostaJSON(t *testing.T, corpo interface{}) *http.Response {
	t.Helper()
	b, err := json.Marshal(corpo)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(bytes.NewReader(b)),
		Header:     make(http.Header),
	}
}

// TestBaixar_PedeUnformattedValueSerialNumberRows prova o Passo 5 do
// tasks.md ("Done quando o batchGet peça UNFORMATTED_VALUE + SERIAL_NUMBER
// + ROWS") e a citação correta das faixas pedidas — direto na requisição
// HTTP capturada, não por inferência de comportamento.
func TestBaixar_PedeUnformattedValueSerialNumberRows(t *testing.T) {
	var capturada *http.Request
	cliente := clienteFalso(t, func(req *http.Request) (*http.Response, error) {
		capturada = req
		return respostaJSON(t, sheets.BatchGetValuesResponse{
			ValueRanges: []*sheets.ValueRange{
				{Range: "'aba1'", Values: [][]interface{}{{"x"}}},
			},
		}), nil
	})

	if _, err := cliente.Baixar(context.Background(), "planilha-1", []Faixa{{Aba: "aba1"}}); err != nil {
		t.Fatalf("Baixar: %v", err)
	}
	if capturada == nil {
		t.Fatal("nenhuma requisição HTTP foi feita")
	}

	q := capturada.URL.Query()
	if got := q.Get("valueRenderOption"); got != "UNFORMATTED_VALUE" {
		t.Errorf("valueRenderOption = %q, want UNFORMATTED_VALUE (§D3: sem isto, data vem formatada pelo locale)", got)
	}
	if got := q.Get("dateTimeRenderOption"); got != "SERIAL_NUMBER" {
		t.Errorf("dateTimeRenderOption = %q, want SERIAL_NUMBER", got)
	}
	if got := q.Get("majorDimension"); got != "ROWS" {
		t.Errorf("majorDimension = %q, want ROWS", got)
	}
	if got := q["ranges"]; len(got) != 1 || got[0] != "'aba1'" {
		t.Errorf("ranges = %v, want [%q]", got, "'aba1'")
	}
}

// TestBaixar_ValorNumericoViraSerialSemNotacaoCientifica fecha o laço
// UNFORMATTED_VALUE+SERIAL_NUMBER → Snapshot: um valor numérico cru vindo
// da API (o formato de uma data como serial) chega ao Snapshot como a
// string decimal completa, nunca notação científica — celulaParaString já
// tem cobertura própria (valor_test.go); este teste prova que Baixar de
// fato passa o valor por ela, célula a célula.
func TestBaixar_ValorNumericoViraSerialSemNotacaoCientifica(t *testing.T) {
	cliente := clienteFalso(t, func(req *http.Request) (*http.Response, error) {
		return respostaJSON(t, sheets.BatchGetValuesResponse{
			ValueRanges: []*sheets.ValueRange{
				{Range: "'Almoco'", Values: [][]interface{}{{float64(46292)}}},
			},
		}), nil
	})

	snap, err := cliente.Baixar(context.Background(), "planilha-1", []Faixa{{Aba: "Almoco"}})
	if err != nil {
		t.Fatalf("Baixar: %v", err)
	}
	got, err := snap.Celula("Almoco", "A1")
	if err != nil {
		t.Fatalf("Celula: %v", err)
	}
	if got != "46292" {
		t.Fatalf("got %q, want %q (serial de data, não string formatada)", got, "46292")
	}
}

// TestBaixar_ErroQuandoRespostaTemMenosFaixasQuePedido prova a checagem
// `len(resp.ValueRanges) != len(faixas)` de cliente.go:107 — a suposição
// "a resposta vem na mesma ordem/tamanho do pedido" virando suposição
// CHECADA (Architect.md, comentário da linha, Fase 3 Passo 5).
func TestBaixar_ErroQuandoRespostaTemMenosFaixasQuePedido(t *testing.T) {
	cliente := clienteFalso(t, func(req *http.Request) (*http.Response, error) {
		return respostaJSON(t, sheets.BatchGetValuesResponse{
			ValueRanges: []*sheets.ValueRange{
				{Range: "'aba1'", Values: [][]interface{}{{"x"}}},
			},
		}), nil
	})

	_, err := cliente.Baixar(context.Background(), "planilha-1", []Faixa{{Aba: "aba1"}, {Aba: "aba2"}})
	if err == nil {
		t.Fatal("esperava erro: resposta com menos faixas do que o pedido")
	}
	if !strings.Contains(err.Error(), "esperava 2") || !strings.Contains(err.Error(), "veio 1") {
		t.Errorf("mensagem não nomeia os tamanhos esperado/recebido: %q", err.Error())
	}
}

// TestBaixar_CasamentoPorIndiceEntreFaixasEValueRanges prova que o
// casamento faixa↔ValueRange é por ÍNDICE (cliente.go:114-133): duas
// faixas pedidas em uma ordem, resposta com o mesmo número de
// ValueRanges na mesma ordem, e o conteúdo de cada aba no Snapshot tem de
// bater com a faixa do MESMO índice — nunca trocado.
func TestBaixar_CasamentoPorIndiceEntreFaixasEValueRanges(t *testing.T) {
	cliente := clienteFalso(t, func(req *http.Request) (*http.Response, error) {
		return respostaJSON(t, sheets.BatchGetValuesResponse{
			ValueRanges: []*sheets.ValueRange{
				{Range: "'Almoco'", Values: [][]interface{}{{"almoco-linha1"}}},
				{Range: "'Membros'", Values: [][]interface{}{{"membros-linha1"}}},
			},
		}), nil
	})

	snap, err := cliente.Baixar(context.Background(), "planilha-1", []Faixa{{Aba: "Almoco"}, {Aba: "Membros"}})
	if err != nil {
		t.Fatalf("Baixar: %v", err)
	}

	almoco, err := snap.Linhas("Almoco")
	if err != nil {
		t.Fatalf("Linhas(Almoco): %v", err)
	}
	if len(almoco) != 1 || almoco[0][0] != "almoco-linha1" {
		t.Fatalf("aba Almoco: got %v, want [[almoco-linha1]]", almoco)
	}

	membros, err := snap.Linhas("Membros")
	if err != nil {
		t.Fatalf("Linhas(Membros): %v", err)
	}
	if len(membros) != 1 || membros[0][0] != "membros-linha1" {
		t.Fatalf("aba Membros: got %v, want [[membros-linha1]]", membros)
	}
}

// TestBaixar_ErroDeTransporte_ClassificaSemVazarDetalhe prova que uma
// falha de transporte (não *googleapi.Error — dial recusado, timeout de
// context, etc.) passa por ClassificarErro (erros.go) e nunca interpola o
// erro original na mensagem devolvida por Baixar.
func TestBaixar_ErroDeTransporte_ClassificaSemVazarDetalhe(t *testing.T) {
	const sentinela = "ENDERECO-INTERNO-SENTINELA-NUNCA-DEVOLVIDA"
	cliente := clienteFalso(t, func(req *http.Request) (*http.Response, error) {
		return nil, errors.New("dial tcp: conexão recusada — " + sentinela)
	})

	_, err := cliente.Baixar(context.Background(), "planilha-1", []Faixa{{Aba: "aba1"}})
	if err == nil {
		t.Fatal("esperava erro")
	}
	var erroAPI *ErroAPI
	if !errors.As(err, &erroAPI) {
		t.Fatalf("erro não é *ErroAPI (via %%w): %v (%T)", err, err)
	}
	if erroAPI.Classe != ClasseTransporte {
		t.Errorf("Classe = %q, want %q", erroAPI.Classe, ClasseTransporte)
	}
	if strings.Contains(err.Error(), sentinela) {
		t.Errorf("detalhe do erro de transporte original vazou: %q", err.Error())
	}
}

// --- ListarAbasVisiveis (AD-071, Architect.md §D15): o Almoço lê só a
// primeira aba VISÍVEL. O corpo falso é JSON cru, e não um sheets.Spreadsheet
// serializado, para que a omissão de "hidden" nas abas visíveis seja
// explícita — é assim que a API real responde (omitempty: o campo só vem
// quando é true).

// respostaAbas devolve o corpo de spreadsheets.get com as abas dadas; cada
// aba é {"title": ..., "hidden": true} (oculta) ou só {"title": ...}.
func respostaAbas(t *testing.T, props ...map[string]interface{}) *http.Response {
	t.Helper()
	sheetsJSON := make([]map[string]interface{}, len(props))
	for i, p := range props {
		sheetsJSON[i] = map[string]interface{}{"properties": p}
	}
	return respostaJSON(t, map[string]interface{}{"sheets": sheetsJSON})
}

func TestListarAbasVisiveis_FiltraOcultasPreservaOrdemEPedeOsDoisCampos(t *testing.T) {
	var capturada *http.Request
	cliente := clienteFalso(t, func(req *http.Request) (*http.Response, error) {
		capturada = req
		return respostaAbas(t,
			map[string]interface{}{"title": "Oculta", "hidden": true},
			map[string]interface{}{"title": "Setembro"}, // hidden ausente = visível
			map[string]interface{}{"title": "Impressão", "hidden": true},
			map[string]interface{}{"title": "Maio"},
		), nil
	})

	abas, err := cliente.ListarAbasVisiveis(context.Background(), "planilha-1")
	if err != nil {
		t.Fatalf("ListarAbasVisiveis: %v", err)
	}
	if len(abas) != 2 || abas[0] != "Setembro" || abas[1] != "Maio" {
		t.Errorf("abas = %q, want [Setembro Maio] (ocultas fora, ordem da planilha)", abas)
	}
	if capturada == nil {
		t.Fatal("nenhuma requisição HTTP foi feita")
	}
	if got := capturada.URL.Query().Get("fields"); got != "sheets.properties(title,hidden)" {
		t.Errorf("fields = %q, want sheets.properties(title,hidden) — sem hidden, oculta pareceria visível", got)
	}
}

func TestListarAbasVisiveis_TodasOcultas_SliceVazioSemErro(t *testing.T) {
	cliente := clienteFalso(t, func(req *http.Request) (*http.Response, error) {
		return respostaAbas(t,
			map[string]interface{}{"title": "A", "hidden": true},
			map[string]interface{}{"title": "B", "hidden": true},
		), nil
	})

	abas, err := cliente.ListarAbasVisiveis(context.Background(), "planilha-1")
	if err != nil {
		t.Fatalf("ListarAbasVisiveis: %v — 'nenhuma aba visível' é erro do importador, não do pacote genérico", err)
	}
	if len(abas) != 0 {
		t.Errorf("abas = %q, want vazio", abas)
	}
}

func TestListarAbasVisiveis_ErroDeTransporte_ClassificaSemVazarDetalhe(t *testing.T) {
	const sentinela = "ENDERECO-INTERNO-SENTINELA-NUNCA-DEVOLVIDA"
	cliente := clienteFalso(t, func(req *http.Request) (*http.Response, error) {
		return nil, errors.New("dial tcp: conexão recusada — " + sentinela)
	})

	_, err := cliente.ListarAbasVisiveis(context.Background(), "planilha-1")
	if err == nil {
		t.Fatal("esperava erro")
	}
	var erroAPI *ErroAPI
	if !errors.As(err, &erroAPI) {
		t.Fatalf("erro não é *ErroAPI (via %%w): %v (%T)", err, err)
	}
	if strings.Contains(err.Error(), sentinela) {
		t.Errorf("detalhe do erro de transporte original vazou: %q", err.Error())
	}
}

// --- NovoCliente (F2 do EvalReport): 0% de cobertura, e o status.json
// afirmava um "teste próprio" para o escopo read-only que não existia. O
// escopo em si (sheets.SpreadsheetsReadonlyScope, cliente.go:28) não é
// observável de fora do pacote oauth2 sem um round-trip de token real de
// verdade — o próprio Architect.md §Plano de testes já registra isso como
// "não é observável em teste unitário". O que ESTES testes cobrem, e que
// estava genuinamente em 0%, é o caminho de construção do cliente: sucesso
// com uma credencial sintaticamente válida, e as duas recusas óbvias. A
// garantia de que só o escopo readonly é pedido continua sendo a leitura
// de código da linha WithScopes — como o próprio Architect assume.

// credencialServiceAccountDeTeste gera uma credencial de service account
// SINTETICAMENTE válida (chave RSA gerada em memória, nunca uma chave real
// nem um literal de PEM no código-fonte — evita falso-positivo de
// gitleaks e, mais importante, nunca finge ser segredo real). Suficiente
// para google.golang.org/api montar o *sheets.Service sem tocar rede: a
// troca de token só aconteceria na primeira chamada de API de verdade, que
// estes testes não fazem.
func credencialServiceAccountDeTeste(t *testing.T) string {
	t.Helper()
	chave, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(chave)
	if err != nil {
		t.Fatalf("x509.MarshalPKCS8PrivateKey: %v", err)
	}
	chavePEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})

	cred := map[string]string{
		"type":           "service_account",
		"project_id":     "evinha-teste",
		"private_key_id": "fake-key-id",
		"private_key":    string(chavePEM),
		"client_email":   "robo-teste@evinha-teste.iam.gserviceaccount.com",
		"client_id":      "123456789",
		"token_uri":      "https://oauth2.googleapis.com/token",
	}
	b, err := json.Marshal(cred)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	caminho := filepath.Join(t.TempDir(), "sa.json")
	if err := os.WriteFile(caminho, b, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return caminho
}

func TestNovoCliente_CredencialValida_ConstroiCliente(t *testing.T) {
	caminho := credencialServiceAccountDeTeste(t)

	cliente, err := NovoCliente(context.Background(), caminho)
	if err != nil {
		t.Fatalf("NovoCliente: %v", err)
	}
	if cliente == nil || cliente.svc == nil {
		t.Fatal("NovoCliente devolveu cliente sem *sheets.Service interno")
	}
}

func TestNovoCliente_CredencialInexistente_Recusa(t *testing.T) {
	_, err := NovoCliente(context.Background(), filepath.Join(t.TempDir(), "nao-existe.json"))
	if err == nil {
		t.Fatal("esperava recusa: credencial inexistente")
	}
	if !strings.Contains(err.Error(), "abrindo cliente da Sheets API") {
		t.Errorf("mensagem não nomeia o que falhou: %q", err.Error())
	}
}

func TestNovoCliente_CredencialJSONInvalido_Recusa(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "sa.json")
	if err := os.WriteFile(caminho, []byte("não é json"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := NovoCliente(context.Background(), caminho); err == nil {
		t.Fatal("esperava recusa: credencial não é um JSON de service account válido")
	}
}
