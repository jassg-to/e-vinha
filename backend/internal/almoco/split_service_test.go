package almoco

// Unit tests de split_service.go — permissão, validação estrutural e helpers puros.
// Rodam com client nil — sem emulator. Casos com I/O real vivem em split_integration_test.go.

import (
	"context"
	"net/http"
	"testing"
)

// --- helpers para montar payloads válidos de base ---

// minimalSplitPayload retorna um payload estruturalmente válido para dividir uma reserva
// com 2 itens adulto entre os dois lados.
func minimalSplitPayload() SplitReservaPayload {
	return SplitReservaPayload{
		Left: SplitSide{
			Name:    "Esquerda",
			Contact: "",
			Items: []ReservaItemPayload{
				{Type: "tradicional", Categoria: "adulto", Quantidade: 1},
			},
			ProductItems: []ProductItemPayload{},
			ExtraCharge:  0,
			Payments:     []Payment{},
		},
		Right: SplitSide{
			Name:    "Direita",
			Contact: "",
			Items: []ReservaItemPayload{
				{Type: "tradicional", Categoria: "adulto", Quantidade: 1},
			},
			ProductItems: []ProductItemPayload{},
			ExtraCharge:  0,
			Payments:     []Payment{},
		},
	}
}

// --- 403: roles.almoco ausente ---

func TestSplitReserva_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.SplitReserva(context.Background(), "actor", map[string]string{}, "ev-1", "rsv-1", minimalSplitPayload())
	mustHTTPError(t, err, http.StatusForbidden)
}

// --- 400: nome vazio em algum lado ---

func TestSplitReserva_EmptyLeftNameRejected(t *testing.T) {
	p := minimalSplitPayload()
	p.Left.Name = ""
	err := validateSplitStructural(p)
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestSplitReserva_WhitespaceLeftNameRejected(t *testing.T) {
	p := minimalSplitPayload()
	p.Left.Name = "   "
	err := validateSplitStructural(p)
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestSplitReserva_EmptyRightNameRejected(t *testing.T) {
	p := minimalSplitPayload()
	p.Right.Name = ""
	err := validateSplitStructural(p)
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 400: contato inválido ---

func TestSplitReserva_InvalidLeftContactRejected(t *testing.T) {
	p := minimalSplitPayload()
	p.Left.Contact = "14165551234" // sem +
	err := validateSplitStructural(p)
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestSplitReserva_InvalidRightContactRejected(t *testing.T) {
	p := minimalSplitPayload()
	p.Right.Contact = "nao-e-telefone"
	err := validateSplitStructural(p)
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestSplitReserva_ValidE164ContactAccepted(t *testing.T) {
	p := minimalSplitPayload()
	p.Left.Contact = "+14165551234"
	p.Right.Contact = "+5511912345678"
	err := validateSplitStructural(p)
	if err != nil {
		t.Fatalf("esperava nil, got %v", err)
	}
}

// --- 400: quantidade negativa (diferente de validateReservaPayload — aqui >= 0 é ok) ---

func TestSplitReserva_NegativeItemQuantidadeLeftRejected(t *testing.T) {
	p := minimalSplitPayload()
	p.Left.Items = []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: -1}}
	err := validateSplitStructural(p)
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestSplitReserva_NegativeItemQuantidadeRightRejected(t *testing.T) {
	p := minimalSplitPayload()
	p.Right.Items = []ReservaItemPayload{{Type: "simples", Categoria: "pote", Quantidade: -1}}
	err := validateSplitStructural(p)
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestSplitReserva_ZeroItemQuantidadeAccepted(t *testing.T) {
	// Quantidade 0 é permitida — conservação fecha quando tudo vai para o outro lado
	p := minimalSplitPayload()
	p.Left.Items = []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 0}}
	p.Right.Items = []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}}
	err := validateSplitStructural(p)
	if err != nil {
		t.Fatalf("esperava nil (quantidade 0 é permitida na divisão), got %v", err)
	}
}

func TestSplitReserva_NegativeProductQuantityRejected(t *testing.T) {
	p := minimalSplitPayload()
	p.Left.ProductItems = []ProductItemPayload{{ProdutoID: "prod-1", Quantity: -1}}
	err := validateSplitStructural(p)
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestSplitReserva_NegativeExtraChargeRejected(t *testing.T) {
	p := minimalSplitPayload()
	p.Left.ExtraCharge = -1
	err := validateSplitStructural(p)
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 400: (type|categoria) duplicado dentro do mesmo lado (R1-W2) ---

func TestSplitReserva_DuplicateTypeCatLeftRejected(t *testing.T) {
	p := minimalSplitPayload()
	p.Left.Items = []ReservaItemPayload{
		{Type: "tradicional", Categoria: "adulto", Quantidade: 1},
		{Type: "tradicional", Categoria: "adulto", Quantidade: 1},
	}
	err := validateSplitStructural(p)
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestSplitReserva_DuplicateProdutoIDRightRejected(t *testing.T) {
	p := minimalSplitPayload()
	p.Right.ProductItems = []ProductItemPayload{
		{ProdutoID: "prod-1", Quantity: 1},
		{ProdutoID: "prod-1", Quantity: 1},
	}
	err := validateSplitStructural(p)
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 400: método de pagamento inválido ---

func TestSplitReserva_InvalidPaymentMethodRejected(t *testing.T) {
	p := minimalSplitPayload()
	p.Left.Payments = []Payment{{Method: "bitcoin", Amount: 500}}
	err := validateSplitStructural(p)
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 400: amount negativo no pagamento (R1-W2) ---

func TestSplitReserva_NegativePaymentAmountRejected(t *testing.T) {
	p := minimalSplitPayload()
	p.Right.Payments = []Payment{{Method: "dinheiro", Amount: -100}}
	err := validateSplitStructural(p)
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 400: type/categoria inválido em item ---

func TestSplitReserva_InvalidItemTypeRejected(t *testing.T) {
	p := minimalSplitPayload()
	p.Left.Items = []ReservaItemPayload{{Type: "frango", Categoria: "adulto", Quantidade: 0}}
	err := validateSplitStructural(p)
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestSplitReserva_InvalidItemCategoriaRejected(t *testing.T) {
	p := minimalSplitPayload()
	p.Left.Items = []ReservaItemPayload{{Type: "tradicional", Categoria: "para-viagem", Quantidade: 0}}
	err := validateSplitStructural(p)
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- validateSplitStructural válido: payload mínimo aceito ---

func TestValidateSplitStructural_ValidMinimal(t *testing.T) {
	err := validateSplitStructural(minimalSplitPayload())
	if err != nil {
		t.Fatalf("esperava nil, got %v", err)
	}
}

// --- aggregatePaymentsByMethod: tabela ---

func TestAggregatePaymentsByMethod(t *testing.T) {
	tests := []struct {
		name     string
		payments []Payment
		want     map[string]int
	}{
		{
			name:     "nil → mapa vazio",
			payments: nil,
			want:     map[string]int{},
		},
		{
			name:     "único método",
			payments: []Payment{{Method: "dinheiro", Amount: 1000}},
			want:     map[string]int{"dinheiro": 1000},
		},
		{
			name: "dois métodos",
			payments: []Payment{
				{Method: "dinheiro", Amount: 500},
				{Method: "square", Amount: 300},
			},
			want: map[string]int{"dinheiro": 500, "square": 300},
		},
		{
			name: "mesmo método duas entradas — agrega",
			payments: []Payment{
				{Method: "dinheiro", Amount: 600},
				{Method: "dinheiro", Amount: 400},
			},
			want: map[string]int{"dinheiro": 1000},
		},
		{
			name: "três métodos com múltiplas entradas",
			payments: []Payment{
				{Method: "dinheiro", Amount: 1000},
				{Method: "square", Amount: 500},
				{Method: "etransfer", Amount: 250},
				{Method: "dinheiro", Amount: 250},
			},
			want: map[string]int{"dinheiro": 1250, "square": 500, "etransfer": 250},
		},
		{
			name: "amount zero incluído (não filtrado aqui)",
			payments: []Payment{
				{Method: "dinheiro", Amount: 0},
				{Method: "square", Amount: 200},
			},
			want: map[string]int{"dinheiro": 0, "square": 200},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := aggregatePaymentsByMethod(tc.payments)
			if len(got) != len(tc.want) {
				t.Fatalf("comprimento: want=%d got=%d (%v)", len(tc.want), len(got), got)
			}
			for method, wantAmt := range tc.want {
				if got[method] != wantAmt {
					t.Errorf("método %s: want %d, got %d", method, wantAmt, got[method])
				}
			}
		})
	}
}
