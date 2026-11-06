package almoco_test

import (
	"context"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Unit tests: permissão (403) e validação (400) de UpdateFundoCaixa.
// Client nil — rodam sem emulator (regras checadas antes de qualquer I/O).
// Espelha pools_service_test.go.

// --- permissão ---

func TestUpdateFundoCaixa_NoAlmocoForbidden(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdateFundoCaixa(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "ev-1",
		almoco.FundoCaixaPayload{FundoCaixaInicial: &almoco.ContaDenominacoes{C100: 1}})
	expectHTTPError(t, err, 403)
}

// --- validação: nenhum campo informado (os três nil → 400) ---

func TestUpdateFundoCaixa_NoFieldsBadRequest(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdateFundoCaixa(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "ev-1",
		almoco.FundoCaixaPayload{})
	expectHTTPError(t, err, 400)
}

// TestUpdateFundoCaixa_SoFlagValida garante que payload com apenas
// FundoFinalIncluiInicial preenchida não retorna 400 (guard relaxado — R-E, AD-035).
// Com client nil, a chamada vai panicar ao atingir RunTransaction (pós-guard) —
// esse pânico é capturado com recover e indica que o guard foi relaxado corretamente.
func TestUpdateFundoCaixa_SoFlagValida(t *testing.T) {
	svc := almoco.NewService(nil)
	v := true

	var gotErr error
	func() {
		defer func() { recover() }() //nolint:errcheck // pânico de client nil esperado pós-guard
		_, gotErr = svc.UpdateFundoCaixa(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "ev-1",
			almoco.FundoCaixaPayload{FundoFinalIncluiInicial: &v})
	}()

	// Se chegou aqui com gotErr == nil (pânico capturado) ou com erro de I/O ≠ 400: guard relaxado.
	if he, ok := gotErr.(*almoco.HTTPError); ok && he.Code == 400 {
		t.Errorf("payload só-flag não deveria retornar 400; veio: %v", gotErr)
	}
}

// --- validação: denominação negativa em fundoCaixaInicial ---

func TestUpdateFundoCaixa_NegativeDenomInicialBadRequest(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdateFundoCaixa(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "ev-1",
		almoco.FundoCaixaPayload{FundoCaixaInicial: &almoco.ContaDenominacoes{C100: -1}})
	expectHTTPError(t, err, 400)
}

func TestUpdateFundoCaixa_NegativeDenomInicialC5BadRequest(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdateFundoCaixa(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "ev-1",
		almoco.FundoCaixaPayload{FundoCaixaInicial: &almoco.ContaDenominacoes{C5: -3}})
	expectHTTPError(t, err, 400)
}

// --- validação: denominação negativa em fundoCaixaFinal ---

func TestUpdateFundoCaixa_NegativeDenomFinalBadRequest(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdateFundoCaixa(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: almocoRoles()}, "ev-1",
		almoco.FundoCaixaPayload{FundoCaixaFinal: &almoco.ContaDenominacoes{C010: -1}})
	expectHTTPError(t, err, 400)
}

// --- ContaDenominacoes.Total() — tabela canônica W1 (BR-CXA-014) ---
// Espelha o teste Go correspondente no frontend (fundoCaixa.test.ts).

func TestContaDenominacoes_Total_TabelaCanonica(t *testing.T) {
	cases := []struct {
		name   string
		conta  almoco.ContaDenominacoes
		expect int
	}{
		{"c100 = 10000 centavos", almoco.ContaDenominacoes{C100: 1}, 10000},
		{"c50  = 5000  centavos", almoco.ContaDenominacoes{C50: 1}, 5000},
		{"c20  = 2000  centavos", almoco.ContaDenominacoes{C20: 1}, 2000},
		{"c10  = 1000  centavos", almoco.ContaDenominacoes{C10: 1}, 1000},
		{"c5   = 500   centavos", almoco.ContaDenominacoes{C5: 1}, 500},
		{"c2   = 200   centavos", almoco.ContaDenominacoes{C2: 1}, 200},
		{"c1   = 100   centavos", almoco.ContaDenominacoes{C1: 1}, 100},
		{"c025 = 25    centavos", almoco.ContaDenominacoes{C025: 1}, 25},
		{"c010 = 10    centavos", almoco.ContaDenominacoes{C010: 1}, 10},
		{"c005 = 5     centavos", almoco.ContaDenominacoes{C005: 1}, 5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.conta.Total(); got != tc.expect {
				t.Errorf("Total() = %d, esperava %d", got, tc.expect)
			}
		})
	}
}

func TestContaDenominacoes_Total_TodosZeroRetornaZero(t *testing.T) {
	var c almoco.ContaDenominacoes
	if got := c.Total(); got != 0 {
		t.Errorf("Total() de contagem vazia = %d, esperava 0", got)
	}
}

func TestContaDenominacoes_Total_Combinado(t *testing.T) {
	// 1×$20 + 2×$1 + 3×$0.25 = 2000 + 200 + 75 = 2275 centavos
	c := almoco.ContaDenominacoes{C20: 1, C1: 2, C025: 3}
	if got := c.Total(); got != 2275 {
		t.Errorf("Total() = %d, esperava 2275", got)
	}
}
