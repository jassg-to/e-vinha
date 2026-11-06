package googlesheets

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// credencialServiceAccount é o subconjunto do JSON de uma service account que
// este pacote lê. NUNCA inclui private_key nem qualquer outro campo
// sensível — o tipo simplesmente não tem onde guardar (Analyst.md
// §Privacidade).
type credencialServiceAccount struct {
	ClientEmail string `json:"client_email"`
}

// EmailDaCredencial devolve o client_email do JSON da service account — e SÓ
// ele. Serve para a mensagem de 403 (permissão) dizer com QUEM a planilha
// precisa ser compartilhada. Nunca lê nem devolve a chave privada.
func EmailDaCredencial(caminhoCredencial string) (string, error) {
	bytes, err := os.ReadFile(caminhoCredencial)
	if err != nil {
		return "", fmt.Errorf("googlesheets: lendo credencial: %w", err)
	}
	var sa credencialServiceAccount
	if err := json.Unmarshal(bytes, &sa); err != nil {
		return "", fmt.Errorf("googlesheets: credencial não é um JSON de service account válido")
	}
	if sa.ClientEmail == "" {
		return "", fmt.Errorf("googlesheets: credencial não tem client_email")
	}
	return sa.ClientEmail, nil
}

// sheetIDNoLinkRegexp casa o Sheet ID dentro de uma URL completa colada do
// browser: .../spreadsheets/d/<ID>/edit#gid=0, ?usp=sharing, etc. O #gid é
// ignorado deliberadamente (Architect.md §D6) — aponta para a aba que estava
// aberta quando o link foi copiado, não para configuração.
var sheetIDNoLinkRegexp = regexp.MustCompile(`/spreadsheets/d/([A-Za-z0-9_-]+)`)

// idNuRegexp casa um Sheet ID colado sem URL ao redor — o engano simpático de
// colar só o ID. IDs reais do Google Sheets têm bem mais de 20 caracteres;
// 20 é uma faixa segura que não colide com nada menor e mais provável de ser
// outra coisa.
var idNuRegexp = regexp.MustCompile(`^[A-Za-z0-9_-]{20,}$`)

// ExtrairID extrai o Sheet ID de um link de Google Sheets — a URL inteira
// colada do browser, ou um ID nu. Qualquer outra coisa (link de Docs, de
// Drive, URL encurtada) é erro — nunca adivinha (Architect.md §D6).
func ExtrairID(link string) (string, error) {
	link = strings.TrimSpace(link)
	if link == "" {
		return "", fmt.Errorf("googlesheets: link de planilha vazio")
	}
	if m := sheetIDNoLinkRegexp.FindStringSubmatch(link); m != nil {
		return m[1], nil
	}
	if !strings.Contains(link, "/") && idNuRegexp.MatchString(link) {
		return link, nil
	}
	return "", fmt.Errorf("googlesheets: não foi possível extrair o ID de planilha do valor informado — use o link completo do Google Sheets (contendo /spreadsheets/d/<ID>) ou o ID nu")
}
