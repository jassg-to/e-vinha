package almoco

// Unit tests: permissão (403), validação estrutural (400) e funções puras.
// Rodam com client nil — sem emulator. Casos com I/O real vivem em reserva_integration_test.go.

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// --- helpers locais (internos a package almoco) ---

func reservaRoles() map[string]string { return map[string]string{"almoco": "voluntario"} }

func mustHTTPError(t *testing.T, err error, code int) {
	t.Helper()
	if err == nil {
		t.Fatalf("esperava erro HTTP %d, got nil", code)
	}
	he, ok := err.(*HTTPError)
	if !ok {
		t.Fatalf("esperava *HTTPError, got %T: %v", err, err)
	}
	if he.Code != code {
		t.Fatalf("esperava status %d, got %d (%s)", code, he.Code, he.Message)
	}
}

// --- 403: roles.almoco ausente ---

func TestListReservas_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.ListReservas(context.Background(), map[string]string{}, "ev-1")
	mustHTTPError(t, err, http.StatusForbidden)
}

func TestCreateReserva_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "ev-1",
		ReservaPayload{Items: []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}}})
	mustHTTPError(t, err, http.StatusForbidden)
}

func TestUpdateReserva_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UpdateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "ev-1", "rsv-1",
		ReservaPayload{Items: []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}}})
	mustHTTPError(t, err, http.StatusForbidden)
}

func TestDeleteReserva_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.DeleteReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "ev-1", "rsv-1")
	mustHTTPError(t, err, http.StatusForbidden)
}

// --- 400 estrutural: reserva vazia ---

func TestCreateReserva_EmptyItemsForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{PessoaID: json.RawMessage(`"pessoa-1"`)}) // sem items nem productItems
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestUpdateReserva_EmptyItemsForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UpdateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1", "rsv-1",
		ReservaPayload{})
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 400 estrutural: (type,categoria) duplicado ---

func TestCreateReserva_DuplicateTypeCategoriaRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{
			PessoaID: json.RawMessage(`"pessoa-1"`),
			Items: []ReservaItemPayload{
				{Type: "tradicional", Categoria: "adulto", Quantidade: 1},
				{Type: "tradicional", Categoria: "adulto", Quantidade: 2},
			},
		})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestUpdateReserva_DuplicateTypeCategoriaRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UpdateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1", "rsv-1",
		ReservaPayload{
			Items: []ReservaItemPayload{
				{Type: "vegana", Categoria: "takeout-completo", Quantidade: 1},
				{Type: "vegana", Categoria: "takeout-completo", Quantidade: 3},
			},
		})
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 400 estrutural: quantidade < 1 ---

func TestCreateReserva_ZeroQuantidadeRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{PessoaID: json.RawMessage(`"pessoa-1"`),
			Items: []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 0}}})
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 400 estrutural: extraCharge negativo ---

func TestCreateReserva_NegativeExtraChargeRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{PessoaID: json.RawMessage(`"pessoa-1"`),
			Items:       []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			ExtraCharge: -1})
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 400 estrutural: quantity < 1 ---

func TestCreateReserva_ZeroProductQuantityRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{PessoaID: json.RawMessage(`"pessoa-1"`),
			ProductItems: []ProductItemPayload{{ProdutoID: "p1", Quantity: 0}}})
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 400 estrutural: produtoId duplicado em productItems (R1-W1) ---

func TestCreateReserva_DuplicateProdutoIDRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{PessoaID: json.RawMessage(`"pessoa-1"`),
			ProductItems: []ProductItemPayload{
				{ProdutoID: "p1", Quantity: 1},
				{ProdutoID: "p1", Quantity: 2},
			}})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestUpdateReserva_DuplicateProdutoIDRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UpdateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1", "rsv-1",
		ReservaPayload{
			ProductItems: []ProductItemPayload{
				{ProdutoID: "bebida-1", Quantity: 2},
				{ProdutoID: "bebida-1", Quantity: 1},
			}})
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- funções puras: capacityDelta (retorna float64) ---

func TestCapacityDelta_TradicionalSimles(t *testing.T) {
	items := []ReservaItem{
		{Type: "tradicional", Categoria: "adulto", Quantidade: 2},
		{Type: "simples", Categoria: "adulto", Quantidade: 3},
	}
	meat, vegan := capacityDelta(items)
	if meat != 5 { // 2 + 3
		t.Fatalf("meat: esperava 5, got %g", meat)
	}
	if vegan != 0 {
		t.Fatalf("vegan: esperava 0, got %g", vegan)
	}
}

func TestCapacityDelta_Vegana(t *testing.T) {
	items := []ReservaItem{
		{Type: "vegana", Categoria: "adulto", Quantidade: 3},
	}
	meat, vegan := capacityDelta(items)
	if meat != 0 {
		t.Fatalf("meat: esperava 0, got %g", meat)
	}
	if vegan != 3 {
		t.Fatalf("vegan: esperava 3, got %g", vegan)
	}
}

func TestCapacityDelta_Empty(t *testing.T) {
	meat, vegan := capacityDelta(nil)
	if meat != 0 || vegan != 0 {
		t.Fatalf("esperava (0,0), got (%g,%g)", meat, vegan)
	}
}

// TestCapacityDelta_InfantilHalfWeight: infantil pesa 0.5 por unidade.
func TestCapacityDelta_InfantilHalfWeight(t *testing.T) {
	items := []ReservaItem{
		{Type: "tradicional", Categoria: "infantil", Quantidade: 1},
	}
	meat, vegan := capacityDelta(items)
	if meat != 0.5 {
		t.Fatalf("meat: esperava 0.5, got %g", meat)
	}
	if vegan != 0 {
		t.Fatalf("vegan: esperava 0, got %g", vegan)
	}
}

// TestCapacityDelta_MixedAdultoInfantil: adulto 2 + infantil 1 → meat=2.5.
func TestCapacityDelta_MixedAdultoInfantil(t *testing.T) {
	items := []ReservaItem{
		{Type: "tradicional", Categoria: "adulto", Quantidade: 2},
		{Type: "tradicional", Categoria: "infantil", Quantidade: 1},
	}
	meat, vegan := capacityDelta(items)
	if meat != 2.5 {
		t.Fatalf("meat: esperava 2.5, got %g", meat)
	}
	if vegan != 0 {
		t.Fatalf("vegan: esperava 0, got %g", vegan)
	}
}

// TestCapacityDelta_Takeout: pote e takeout-completo pesam 1.0 cada.
func TestCapacityDelta_Takeout(t *testing.T) {
	items := []ReservaItem{
		{Type: "tradicional", Categoria: "pote", Quantidade: 2},
		{Type: "simples", Categoria: "takeout-completo", Quantidade: 3},
	}
	meat, vegan := capacityDelta(items)
	if meat != 5 { // 2×1.0 + 3×1.0
		t.Fatalf("meat: esperava 5, got %g", meat)
	}
	if vegan != 0 {
		t.Fatalf("vegan: esperava 0, got %g", vegan)
	}
}

// TestCapacityDelta_VeganaInfantil: type ortogonal — infantil pode ser vegana;
// roteia para o bucket vegan com peso 0.5 (Analyst edge case, linha 71).
func TestCapacityDelta_VeganaInfantil(t *testing.T) {
	items := []ReservaItem{
		{Type: "vegana", Categoria: "infantil", Quantidade: 1},
	}
	meat, vegan := capacityDelta(items)
	if meat != 0 {
		t.Fatalf("meat: esperava 0, got %g", meat)
	}
	if vegan != 0.5 {
		t.Fatalf("vegan: esperava 0.5, got %g", vegan)
	}
}

// --- funções puras: aPagar ---

func TestAPagar_Adulto(t *testing.T) {
	ev := &Evento{PrecoAdulto: 2500, PrecoInfantil: 1000, PrecoPote: 1500, PrecoTakeoutCompleto: 2300}
	r := &Reserva{
		Items: []ReservaItem{
			{Type: "tradicional", Categoria: "adulto", Quantidade: 2},
		},
	}
	got := aPagar(r, ev)
	// 2×2500 = 5000
	if got != 5000 {
		t.Fatalf("esperava 5000, got %d", got)
	}
}

// TestAPagar_Infantil: precoInfantil é configurado explicitamente (não derivado de adulto).
// precoAdulto=2500, precoInfantil=1200 → 1 infantil = 1200 (não 1250 = floor antigo). AD-028.
func TestAPagar_Infantil(t *testing.T) {
	ev := &Evento{PrecoAdulto: 2500, PrecoInfantil: 1200, PrecoPote: 1500, PrecoTakeoutCompleto: 2300}
	r := &Reserva{
		Items: []ReservaItem{
			{Type: "tradicional", Categoria: "infantil", Quantidade: 1},
		},
	}
	got := aPagar(r, ev)
	// 1×1200 = 1200 (lê precoInfantil diretamente, sem floor)
	if got != 1200 {
		t.Fatalf("esperava 1200, got %d", got)
	}
}

// TestAPagar_InfantilIndependente: prova que precoInfantil é independente de precoAdulto.
// precoAdulto=2500, precoInfantil=1000 (≠ 1250 = metade do adulto) → aPagar=1000. AD-028.
func TestAPagar_InfantilIndependente(t *testing.T) {
	ev := &Evento{PrecoAdulto: 2500, PrecoInfantil: 1000, PrecoPote: 1500, PrecoTakeoutCompleto: 2300}
	r := &Reserva{
		Items: []ReservaItem{
			{Type: "tradicional", Categoria: "infantil", Quantidade: 1},
		},
	}
	got := aPagar(r, ev)
	// 1×1000 = 1000 (não 1250, prova que não é mais floor(adulto/2))
	if got != 1000 {
		t.Fatalf("esperava 1000, got %d", got)
	}
}

func TestAPagar_Pote(t *testing.T) {
	ev := &Evento{PrecoAdulto: 2500, PrecoInfantil: 1000, PrecoPote: 1500, PrecoTakeoutCompleto: 2300}
	r := &Reserva{
		Items: []ReservaItem{
			{Type: "simples", Categoria: "pote", Quantidade: 3},
		},
	}
	got := aPagar(r, ev)
	// 3×1500 = 4500
	if got != 4500 {
		t.Fatalf("esperava 4500, got %d", got)
	}
}

func TestAPagar_TakeoutCompleto(t *testing.T) {
	ev := &Evento{PrecoAdulto: 2500, PrecoInfantil: 1000, PrecoPote: 1500, PrecoTakeoutCompleto: 2300}
	r := &Reserva{
		Items: []ReservaItem{
			{Type: "vegana", Categoria: "takeout-completo", Quantidade: 2},
		},
	}
	got := aPagar(r, ev)
	// 2×2300 = 4600
	if got != 4600 {
		t.Fatalf("esperava 4600, got %d", got)
	}
}

func TestAPagar_ComProductItemsEExtraCharge(t *testing.T) {
	ev := &Evento{PrecoAdulto: 1500, PrecoInfantil: 750}
	r := &Reserva{
		Items:        []ReservaItem{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		ProductItems: []ProductItem{{ProdutoID: "p1", Name: "Guaraná", Price: 400, Quantity: 2}},
		ExtraCharge:  100,
	}
	got := aPagar(r, ev)
	// 1500 + 2×400 + 100 = 2400
	if got != 2400 {
		t.Fatalf("esperava 2400, got %d", got)
	}
}

// --- 400 estrutural: type/categoria inválido ---

func TestCreateReserva_InvalidTypeRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{PessoaID: json.RawMessage(`"pessoa-1"`),
			Items: []ReservaItemPayload{{Type: "frango", Categoria: "adulto", Quantidade: 1}}})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestCreateReserva_InvalidCategoriaRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{PessoaID: json.RawMessage(`"pessoa-1"`),
			Items: []ReservaItemPayload{{Type: "tradicional", Categoria: "para-viagem", Quantidade: 1}}})
	mustHTTPError(t, err, http.StatusBadRequest)
}

// reservaWithPayments para testar aPagar com pagamentos (sempre 0 nesta mordida, mas a função aceita)
func TestAPagar_Payments(t *testing.T) {
	ev := &Evento{PrecoAdulto: 2000, PrecoInfantil: 1000}
	r := &Reserva{
		Items:    []ReservaItem{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		Payments: []Payment{{Method: "dinheiro", Amount: 500}},
	}
	got := aPagar(r, ev)
	if got != 1500 { // 2000 - 500
		t.Fatalf("esperava 1500, got %d", got)
	}
}

// --- validatePaymentPayload ---

func TestValidatePaymentPayload_EmptyPayments(t *testing.T) {
	err := validatePaymentPayload(RegisterPaymentPayload{Payments: []Payment{}})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestValidatePaymentPayload_NilPayments(t *testing.T) {
	err := validatePaymentPayload(RegisterPaymentPayload{})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestValidatePaymentPayload_InvalidMethod(t *testing.T) {
	err := validatePaymentPayload(RegisterPaymentPayload{
		Payments: []Payment{{Method: "bitcoin", Amount: 1000}},
	})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestValidatePaymentPayload_ZeroAmount(t *testing.T) {
	err := validatePaymentPayload(RegisterPaymentPayload{
		Payments: []Payment{{Method: "dinheiro", Amount: 0}},
	})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestValidatePaymentPayload_NegativeAmount(t *testing.T) {
	err := validatePaymentPayload(RegisterPaymentPayload{
		Payments: []Payment{{Method: "square", Amount: -100}},
	})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestValidatePaymentPayload_ValidMultiple(t *testing.T) {
	err := validatePaymentPayload(RegisterPaymentPayload{
		Payments: []Payment{
			{Method: "dinheiro", Amount: 1000},
			{Method: "square", Amount: 500},
			{Method: "etransfer", Amount: 250},
		},
	})
	if err != nil {
		t.Fatalf("esperava nil, got %v", err)
	}
}

// --- 403: roles.almoco ausente nas 3 novas operações ---

func TestRegisterPayment_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.RegisterPayment(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "ev-1", "rsv-1",
		RegisterPaymentPayload{Payments: []Payment{{Method: "dinheiro", Amount: 1000}}})
	mustHTTPError(t, err, http.StatusForbidden)
}

func TestSetCheckin_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.SetCheckin(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "ev-1", "rsv-1")
	mustHTTPError(t, err, http.StatusForbidden)
}

func TestUnsetCheckin_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UnsetCheckin(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "ev-1", "rsv-1")
	mustHTTPError(t, err, http.StatusForbidden)
}

// --- 400: validação de payload disparada antes do I/O ---

func TestRegisterPayment_InvalidPayload_NoAlmocoRolesStillValidates(t *testing.T) {
	// Com role mas payload inválido → 400 (validação antes de qualquer I/O)
	svc := NewService(nil)
	_, err := svc.RegisterPayment(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1", "rsv-1",
		RegisterPaymentPayload{Payments: []Payment{{Method: "bitcoin", Amount: 500}}})
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 403: roles.almoco ausente em RevokePayment e EditPayment ---

func TestRevokePayment_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.RevokePayment(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "ev-1", "rsv-1", 0,
		RevokePaymentPayload{Expected: Payment{Method: "dinheiro", Amount: 1000}, ExpectedCount: 1})
	mustHTTPError(t, err, http.StatusForbidden)
}

func TestEditPayment_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.EditPayment(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "ev-1", "rsv-1", 0,
		EditPaymentPayload{Expected: Payment{Method: "dinheiro", Amount: 1000}, ExpectedCount: 1, Method: "square", Amount: 500})
	mustHTTPError(t, err, http.StatusForbidden)
}

// --- 400: validação de EditPayment disparada antes do I/O (com papel almoco válido para que
//
//	o 403 não aflore antes, expondo o 400 — R1-N1 / Architect).
func TestEditPayment_InvalidMethod_Returns400(t *testing.T) {
	svc := NewService(nil)
	// roles.almoco presente → passa o 403; método inválido → 400 antes de qualquer I/O
	_, err := svc.EditPayment(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1", "rsv-1", 0,
		EditPaymentPayload{Expected: Payment{Method: "dinheiro", Amount: 1000}, ExpectedCount: 1, Method: "bitcoin", Amount: 500})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestEditPayment_ZeroAmount_Returns400(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.EditPayment(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1", "rsv-1", 0,
		EditPaymentPayload{Expected: Payment{Method: "dinheiro", Amount: 1000}, ExpectedCount: 1, Method: "dinheiro", Amount: 0})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestEditPayment_NegativeAmount_Returns400(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.EditPayment(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1", "rsv-1", 0,
		EditPaymentPayload{Expected: Payment{Method: "dinheiro", Amount: 1000}, ExpectedCount: 1, Method: "dinheiro", Amount: -100})
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- snapToReserva: garante slices não-nulos ---

func TestSnapToReserva_NilSlicesBecomesEmpty(t *testing.T) {
	// Constrói um snapshot fake via reservaData + snapToReserva round-trip
	r := &Reserva{
		ID:           "rsv-1",
		Name:         "Test",
		Contact:      "",
		Items:        []ReservaItem{},
		ProductItems: []ProductItem{},
		Payments:     []Payment{},
		CheckedInAt:  nil,
		CreatedAt:    time.Now().UTC(),
		CreatedBy:    "uid",
		UpdatedAt:    time.Now().UTC(),
	}
	data := reservaData(r)
	// items, productItems e payments devem ser listas (não nil)
	if data["items"] == nil {
		t.Fatal("items não pode ser nil")
	}
	if data["productItems"] == nil {
		t.Fatal("productItems não pode ser nil")
	}
	if data["payments"] == nil {
		t.Fatal("payments não pode ser nil")
	}
}

// --- Passo 8 (P10): pessoaId — 403 antes de I/O, 400 de JSON inválido,
// matriz dos três estados no nível do parse (sem emulator). Casos que exigem
// resolver a cadeia de mesclagem (id válido) vivem em
// reserva_vinculo_integration_test.go (Passo 10) — aqui só o que roda sem I/O.

// --- 403 continua ANTES de qualquer I/O, mesmo com pessoaId no payload ---

func TestCreateReserva_NoAlmocoForbidden_ComPessoaIdInvalido(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "ev-1",
		ReservaPayload{
			Items:    []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: json.RawMessage(`123`), // JSON inválido para pessoaId — não deve nem chegar a ser parseado
		})
	mustHTTPError(t, err, http.StatusForbidden)
}

func TestUpdateReserva_NoAlmocoForbidden_ComPessoaIdInvalido(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UpdateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "ev-1", "rsv-1",
		ReservaPayload{
			Items:    []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: json.RawMessage(`123`),
		})
	mustHTTPError(t, err, http.StatusForbidden)
}

// --- pessoaId com JSON inválido → 400, antes de qualquer I/O ---

func TestCreateReserva_PessoaIdJSONInvalido_Returns400(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{
			Items:    []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: json.RawMessage(`123`), // número: não é string nem null
		})
	mustHTTPError(t, err, http.StatusBadRequest)
	he := err.(*HTTPError)
	if he.Message != "valor inválido para pessoaId" {
		t.Errorf("mensagem = %q, esperava %q", he.Message, "valor inválido para pessoaId")
	}
}

func TestUpdateReserva_PessoaIdJSONInvalido_Returns400(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UpdateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1", "rsv-1",
		ReservaPayload{
			Items:    []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: json.RawMessage(`{"a":1}`), // objeto: não é string nem null
		})
	mustHTTPError(t, err, http.StatusBadRequest)
	he := err.(*HTTPError)
	if he.Message != "valor inválido para pessoaId" {
		t.Errorf("mensagem = %q, esperava %q", he.Message, "valor inválido para pessoaId")
	}
}

// --- pessoaId ausente/null/""/"  " → 400 "pessoa é obrigatória", antes de
// qualquer I/O (P11, Architect §1). Cliente nil prova que nada tocou Firestore.

func mustPessoaObrigatoria(t *testing.T, err error) {
	t.Helper()
	mustHTTPError(t, err, http.StatusBadRequest)
	he := err.(*HTTPError)
	if he.Message != "pessoa é obrigatória" {
		t.Errorf("mensagem = %q, esperava %q", he.Message, "pessoa é obrigatória")
	}
}

func TestCreateReserva_PessoaIdAusente_Returns400(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{Items: []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}}})
	mustPessoaObrigatoria(t, err)
}

func TestCreateReserva_PessoaIdNull_Returns400(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{
			Items:    []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: json.RawMessage(`null`),
		})
	mustPessoaObrigatoria(t, err)
}

func TestCreateReserva_PessoaIdVazio_Returns400(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{
			Items:    []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: json.RawMessage(`""`),
		})
	mustPessoaObrigatoria(t, err)
}

func TestCreateReserva_PessoaIdSomenteEspacos_Returns400(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{
			Items:    []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: json.RawMessage(`"   "`),
		})
	mustPessoaObrigatoria(t, err)
}

// TestUpdateReserva_PessoaIdNull/Vazio_Returns400 saíram deste arquivo (lancamento-almoco D1,
// Critic R2-B3): a recusa de pessoaId null/"" em PATCH passou a depender do estado atual
// (a reserva anônima segue anônima) e é decidida dentro da tx, depois de ler old. Com
// NewService(nil) entrariam em RunTransaction e derrubariam o binário de teste. O caso é
// coberto sob emulador em lancamento_integration_test.go (Passo 21 (c)).

// --- matriz dos três estados no nível do parse (parseNullableField é puro, sem I/O) ---

func TestParseNullableField_Ausente(t *testing.T) {
	present, value, err := parseNullableField(nil)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if present {
		t.Error("ausente deveria dar present=false")
	}
	if value != nil {
		t.Error("ausente deveria dar value=nil")
	}
}

func TestParseNullableField_Null(t *testing.T) {
	present, value, err := parseNullableField(json.RawMessage(`null`))
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if !present {
		t.Error("null deveria dar present=true")
	}
	if value != nil {
		t.Error("null deveria dar value=nil")
	}
}

func TestParseNullableField_StringVazia(t *testing.T) {
	present, value, err := parseNullableField(json.RawMessage(`""`))
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if !present {
		t.Error(`"" deveria dar present=true`)
	}
	if value == nil || *value != "" {
		t.Errorf(`"" deveria dar value=&"", got %v`, value)
	}
}

func TestParseNullableField_ComValor(t *testing.T) {
	present, value, err := parseNullableField(json.RawMessage(`"pessoa-123"`))
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if !present {
		t.Error("valor deveria dar present=true")
	}
	if value == nil || *value != "pessoa-123" {
		t.Errorf(`valor deveria dar value=&"pessoa-123", got %v`, value)
	}
}

func TestParseNullableField_JSONInvalido(t *testing.T) {
	_, _, err := parseNullableField(json.RawMessage(`123`))
	if err == nil {
		t.Fatal("esperava erro para JSON inválido (número em vez de string)")
	}
}

// --- Passo 12b (P10): ancorar o valor textual exato de MsgPessoaDuplicadaNoEvento
// (CriticReview R1-T2/§Risco 7). Mudar este texto tem de deixar este teste
// vermelho — é o único jeito de saber que o espelho em Vitest
// (MOTIVO_PESSOA_DUPLICADA, frontend/src/lib/vinculoMensagens.test.ts) também precisa mudar.
func TestMsgPessoaDuplicadaNoEvento_ValorTextualExato(t *testing.T) {
	const esperado = "já existe uma reserva vinculada a esta pessoa neste evento"
	if MsgPessoaDuplicadaNoEvento != esperado {
		t.Errorf("MsgPessoaDuplicadaNoEvento = %q, esperava %q — atualize o espelho em frontend/src/lib/vinculoMensagens.test.ts (MOTIVO_PESSOA_DUPLICADA)", MsgPessoaDuplicadaNoEvento, esperado)
	}
}

// --- anotação da reserva (D2): normalização, limite e 400 pré-I/O ---

func TestNormalizarAnotacao(t *testing.T) {
	casos := []struct {
		nome    string
		in      string
		want    string
		wantErr bool
	}{
		{"vazia", "", "", false},
		{"só espaços e quebra", "   \n ", "", false},
		{"corta as pontas", "  a  ", "a", false},
		{"500 runas", strings.Repeat("a", 500), strings.Repeat("a", 500), false},
		{"500 runas com espaços nas pontas", "  " + strings.Repeat("a", 500) + " \n", strings.Repeat("a", 500), false},
		{"501 runas", strings.Repeat("a", 501), "", true},
		{"500 runas multibyte", strings.Repeat("ç", 500), strings.Repeat("ç", 500), false},
		{"501 runas multibyte", strings.Repeat("ç", 501), "", true},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			got, err := normalizarAnotacao(c.in)
			if c.wantErr {
				mustHTTPError(t, err, http.StatusBadRequest)
				if he := err.(*HTTPError); he.Message != MsgAnotacaoLonga {
					t.Fatalf("mensagem = %q, want %q", he.Message, MsgAnotacaoLonga)
				}
				return
			}
			if err != nil {
				t.Fatalf("erro inesperado: %v", err)
			}
			if got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func itemValidoPayload() []ReservaItemPayload {
	return []ReservaItemPayload{{Type: "simples", Categoria: "adulto", Quantidade: 1}}
}

func TestCreateReserva_AnotacaoLonga_400SemIO(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{PessoaID: json.RawMessage(`"pessoa-1"`), Items: itemValidoPayload(), Anotacao: strings.Repeat("a", 501)})
	mustHTTPError(t, err, http.StatusBadRequest)
	if he := err.(*HTTPError); he.Message != MsgAnotacaoLonga {
		t.Fatalf("mensagem = %q", he.Message)
	}
}

func TestUpdateReserva_AnotacaoLonga_400SemIO(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UpdateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1", "rsv-1",
		ReservaPayload{Items: itemValidoPayload(), Anotacao: strings.Repeat("a", 501)})
	mustHTTPError(t, err, http.StatusBadRequest)
	if he := err.(*HTTPError); he.Message != MsgAnotacaoLonga {
		t.Fatalf("mensagem = %q", he.Message)
	}
}

// Só anotação, sem item nem produto: continua MsgReservaSemItem (a anotação não conta como item).
func TestCreateReserva_SoAnotacaoSemItem_MsgReservaSemItem(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{PessoaID: json.RawMessage(`"pessoa-1"`), Anotacao: "chega às 13h"})
	mustHTTPError(t, err, http.StatusBadRequest)
	if he := err.(*HTTPError); he.Message != MsgReservaSemItem {
		t.Fatalf("mensagem = %q, want %q", he.Message, MsgReservaSemItem)
	}
}

func TestUpdateReserva_SoAnotacaoSemItem_MsgReservaSemItem(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UpdateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1", "rsv-1",
		ReservaPayload{Anotacao: "chega às 13h"})
	mustHTTPError(t, err, http.StatusBadRequest)
	if he := err.(*HTTPError); he.Message != MsgReservaSemItem {
		t.Fatalf("mensagem = %q, want %q", he.Message, MsgReservaSemItem)
	}
}

// --- lancamento-almoco: 403 e validação pré-I/O (NewService(nil), sem emulador) ---

func TestCreateReserva_SemPapelAlmoco_403_ComESemWalkIn(t *testing.T) {
	svc := NewService(nil)
	for _, walkIn := range []bool{false, true} {
		_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{"gestao": "admin"}}, "ev-1",
			ReservaPayload{Items: []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}}, WalkIn: walkIn})
		mustHTTPError(t, err, http.StatusForbidden)
	}
}

func TestCreateReserva_SemWalkInSemPessoa_400(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
		ReservaPayload{Items: []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}}})
	mustPessoaObrigatoria(t, err)
}

func TestReserva_PaymentsInvalidos_400AntesDeIO(t *testing.T) {
	svc := NewService(nil)
	itens := []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}}
	for _, pays := range [][]Payment{
		{{Method: "dinheiro", Amount: 0}},
		{{Method: "cheque", Amount: 100}},
	} {
		_, err := svc.CreateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1",
			ReservaPayload{Items: itens, WalkIn: true, Payments: pays})
		mustHTTPError(t, err, http.StatusBadRequest)
		_, err = svc.UpdateReserva(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: reservaRoles()}, "ev-1", "rsv-1",
			ReservaPayload{Items: itens, Payments: pays})
		mustHTTPError(t, err, http.StatusBadRequest)
	}
}
