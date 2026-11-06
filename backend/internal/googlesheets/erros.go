package googlesheets

import (
	"errors"
	"fmt"

	"golang.org/x/oauth2"
	"google.golang.org/api/googleapi"
)

// ClasseErro é o conjunto FECHADO de classes de falha que este pacote
// reconhece (Architect.md §D10/§Falha de rede — Analyst.md). Autenticação e
// permissão são consertos DIFERENTES ("a chave está quebrada" vs "a planilha
// não foi compartilhada com o robô"), por isso nunca colapsam numa classe só.
type ClasseErro string

const (
	ClasseAutenticacao   ClasseErro = "autenticacao"    // 401
	ClassePermissao      ClasseErro = "permissao"       // 403
	ClasseNaoEncontrada  ClasseErro = "nao-encontrada"  // 404
	ClasseAbaInexistente ClasseErro = "aba-inexistente" // 400 "Unable to parse range" (nome de aba/faixa não resolve)
	ClasseQuota          ClasseErro = "quota"           // 429
	ClasseTransporte     ClasseErro = "transporte"      // timeout, DNS, TLS, 5xx, ou qualquer outro código
)

// ErroAPI é a ÚNICA forma pela qual este pacote deixa escapar uma falha da
// Sheets API. Carrega uma Classe (conjunto fechado, acima) e uma mensagem
// pt-BR genérica — NUNCA o .Body/.Message/.Details/.Errors do
// *googleapi.Error original, que podem carregar o corpo cru da resposta
// (Architect.md §D10: "um corpo JSON de values.get é uma linha de planilha
// em outra roupa"). Quem chama (internal/importacao) decora esta mensagem
// com o nome da fonte e, na Classe de permissão, com o client_email da
// credencial — nomes que este pacote genérico não conhece.
type ErroAPI struct {
	Classe ClasseErro
	msg    string
}

func (e *ErroAPI) Error() string { return e.msg }

// ClassificarErro converte um erro devolvido por uma chamada deste pacote
// (ListarAbas, Baixar) num *ErroAPI de classe fechada. Nunca envolve o erro
// original com %w/%v — só o .Code de um *googleapi.Error é lido; todo o
// resto do erro original (que pode conter corpo cru de resposta) é
// descartado no processo, por construção, não por disciplina.
func ClassificarErro(err error) *ErroAPI {
	if err == nil {
		return nil
	}
	var gerr *googleapi.Error
	if errors.As(err, &gerr) {
		switch gerr.Code {
		case 401:
			return &ErroAPI{Classe: ClasseAutenticacao, msg: fmt.Sprintf(
				"não foi possível autenticar na API do Google Sheets (HTTP %d) — a chave pode ter sido "+
					"revogada ou a service account desabilitada. Isto é falha de AUTENTICAÇÃO, não de acesso à planilha.",
				gerr.Code,
			)}
		case 403:
			return &ErroAPI{Classe: ClassePermissao, msg: fmt.Sprintf(
				"a credencial autenticou, mas não tem acesso a esta planilha (HTTP %d). Isto é diferente de falha de autenticação.",
				gerr.Code,
			)}
		case 404:
			return &ErroAPI{Classe: ClasseNaoEncontrada, msg: fmt.Sprintf(
				"a planilha não foi encontrada (HTTP %d) — o link pode estar incorreto, ou a planilha foi movida para o lixo.",
				gerr.Code,
			)}
		case 429:
			return &ErroAPI{Classe: ClasseQuota, msg: "a API do Google Sheets recusou por limite de requisições (HTTP 429). Nada foi escrito. Espere um minuto e rode de novo."}
		case 400:
			return &ErroAPI{Classe: ClasseAbaInexistente, msg: fmt.Sprintf(
				"a aba ou faixa pedida não foi encontrada, ou o nome não pôde ser interpretado (HTTP %d).",
				gerr.Code,
			)}
		default:
			return &ErroAPI{Classe: ClasseTransporte, msg: fmt.Sprintf(
				"falha ao acessar a API do Google Sheets (HTTP %d).", gerr.Code,
			)}
		}
	}
	// *oauth2.RetrieveError: a troca de token OAuth2 falhou (credencial
	// revogada, service account desabilitada, invalid_grant). Sem isto, cai
	// no fallback genérico de Transporte abaixo e mascara uma falha de
	// autenticação como "falha de rede" — confirmado ao vivo contra o
	// endpoint do Google (Fase 5, achado F3). Mesma disciplina do
	// *googleapi.Error: nunca interpola .Body/.ErrorDescription/.Response,
	// que podem carregar o corpo cru da resposta do token endpoint.
	var retrieveErr *oauth2.RetrieveError
	if errors.As(err, &retrieveErr) {
		return &ErroAPI{Classe: ClasseAutenticacao, msg: "não foi possível autenticar na API do Google Sheets — " +
			"a chave pode ter sido revogada ou a service account desabilitada."}
	}
	// Sem *googleapi.Error nem *oauth2.RetrieveError identificável: timeout,
	// DNS, TLS, conexão recusada — classe Transporte, sem interpolar o erro
	// original (que pode incluir endpoint/detalhe de transporte irrelevante
	// para a operadora).
	return &ErroAPI{Classe: ClasseTransporte, msg: "falha de rede ao acessar a API do Google Sheets."}
}
