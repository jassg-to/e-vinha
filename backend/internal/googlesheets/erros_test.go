package googlesheets

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"golang.org/x/oauth2"
	"google.golang.org/api/googleapi"
)

const sentinelaErro = "ZZSENTINELA-CORPO-DE-RESPOSTA"

// gerrComTudoPlantado monta um *googleapi.Error com a sentinela plantada nos
// QUATRO campos que podem carregar corpo de resposta (Architect.md §D10,
// R1-W4: Error() tem dois ramos — com Errors/Message vazios imprime .Body;
// caso contrário imprime .Message e .Details serializados em JSON).
func gerrComTudoPlantado(code int) *googleapi.Error {
	return &googleapi.Error{
		Code:    code,
		Message: sentinelaErro,
		Body:    sentinelaErro,
		Details: []interface{}{sentinelaErro},
		Errors:  []googleapi.ErrorItem{{Reason: sentinelaErro, Message: sentinelaErro}},
	}
}

func TestClassificarErro_ClasseCertaPorCodigo(t *testing.T) {
	casos := []struct {
		code   int
		classe ClasseErro
	}{
		{401, ClasseAutenticacao},
		{403, ClassePermissao},
		{404, ClasseNaoEncontrada},
		{429, ClasseQuota},
		{400, ClasseAbaInexistente},
		{503, ClasseTransporte},
	}
	for _, c := range casos {
		erro := ClassificarErro(gerrComTudoPlantado(c.code))
		if erro == nil {
			t.Fatalf("code %d: ClassificarErro devolveu nil", c.code)
		}
		if erro.Classe != c.classe {
			t.Errorf("code %d: Classe = %q, want %q", c.code, erro.Classe, c.classe)
		}
	}
}

// TestClassificarErro_NuncaVazaSentinela é o teste G10: planta a sentinela
// nos quatro campos de *googleapi.Error e afirma que ela não aparece em
// lugar nenhum da mensagem produzida, para nenhuma classe.
func TestClassificarErro_NuncaVazaSentinela(t *testing.T) {
	for _, code := range []int{401, 403, 404, 429, 400, 500} {
		erro := ClassificarErro(gerrComTudoPlantado(code))
		if strings.Contains(erro.Error(), sentinelaErro) {
			t.Errorf("code %d: sentinela vazou na mensagem: %q", code, erro.Error())
		}
	}
}

// TestClassificarErro_ErroDeTransporteSemGoogleapiError prova a classe
// Transporte para erros que não são *googleapi.Error (timeout, DNS, conexão
// recusada) — e que o erro original não é interpolado.
func TestClassificarErro_ErroDeTransporteSemGoogleapiError(t *testing.T) {
	original := fmt.Errorf("dial tcp: connection refused — %s", sentinelaErro)
	erro := ClassificarErro(original)
	if erro.Classe != ClasseTransporte {
		t.Fatalf("Classe = %q, want %q", erro.Classe, ClasseTransporte)
	}
	if strings.Contains(erro.Error(), sentinelaErro) {
		t.Errorf("sentinela do erro original vazou: %q", erro.Error())
	}
}

func TestClassificarErro_ErroEnvolvidoComWrap_AindaClassifica(t *testing.T) {
	// errors.As precisa enxergar através de %w.
	gerr := gerrComTudoPlantado(403)
	envolvido := fmt.Errorf("chamando Sheets API: %w", gerr)
	var alvo *googleapi.Error
	if !errors.As(envolvido, &alvo) {
		t.Fatal("sanity check: errors.As deveria enxergar o *googleapi.Error através do %w")
	}
	erro := ClassificarErro(envolvido)
	if erro.Classe != ClassePermissao {
		t.Fatalf("Classe = %q, want %q", erro.Classe, ClassePermissao)
	}
}

// TestClassificarErro_RetrieveErrorEhAutenticacao é a regressão do achado F3
// da avaliação de Fase 5: confirmado AO VIVO contra o endpoint do Google que
// uma troca de token OAuth2 falha com *oauth2.RetrieveError (não
// *googleapi.Error), e sem este branch caía no fallback genérico de
// Transporte — mascarando "credencial revogada" como "falha de rede".
func TestClassificarErro_RetrieveErrorEhAutenticacao(t *testing.T) {
	retrieveErr := &oauth2.RetrieveError{
		ErrorCode:        "invalid_grant",
		ErrorDescription: sentinelaErro,
		Body:             []byte(sentinelaErro),
	}
	erro := ClassificarErro(retrieveErr)
	if erro == nil {
		t.Fatal("ClassificarErro devolveu nil")
	}
	if erro.Classe != ClasseAutenticacao {
		t.Fatalf("Classe = %q, want %q", erro.Classe, ClasseAutenticacao)
	}
	if strings.Contains(erro.Error(), sentinelaErro) {
		t.Errorf("sentinela do RetrieveError original vazou na mensagem: %q", erro.Error())
	}
}

// TestClassificarErro_RetrieveErrorEnvolvidoComWrap_AindaClassifica garante
// que errors.As enxerga o *oauth2.RetrieveError através de %w, do mesmo jeito
// que já é garantido para *googleapi.Error acima.
func TestClassificarErro_RetrieveErrorEnvolvidoComWrap_AindaClassifica(t *testing.T) {
	retrieveErr := &oauth2.RetrieveError{ErrorCode: "invalid_grant"}
	envolvido := fmt.Errorf("trocando token OAuth2: %w", retrieveErr)
	erro := ClassificarErro(envolvido)
	if erro.Classe != ClasseAutenticacao {
		t.Fatalf("Classe = %q, want %q", erro.Classe, ClasseAutenticacao)
	}
}

func TestClassificarErro_Nil(t *testing.T) {
	if ClassificarErro(nil) != nil {
		t.Fatal("ClassificarErro(nil) deveria devolver nil")
	}
}
