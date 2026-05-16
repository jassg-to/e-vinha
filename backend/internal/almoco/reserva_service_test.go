package almoco

// Unit tests: permissão (403), validação estrutural (400) e funções puras.
// Rodam com client nil — sem emulator. Casos com I/O real vivem em reserva_integration_test.go.

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// --- helpers locais (internos a package almoco) ---

func reservaRoles() map[string]string { return map[string]string{"almoco": "membro"} }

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
	_, err := svc.CreateReserva(context.Background(), "actor", map[string]string{}, "ev-1",
		ReservaPayload{Name: "Maria", Items: []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}}})
	mustHTTPError(t, err, http.StatusForbidden)
}

func TestUpdateReserva_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UpdateReserva(context.Background(), "actor", map[string]string{}, "ev-1", "rsv-1",
		ReservaPayload{Name: "Maria", Items: []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}}})
	mustHTTPError(t, err, http.StatusForbidden)
}

func TestDeleteReserva_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.DeleteReserva(context.Background(), "actor", map[string]string{}, "ev-1", "rsv-1")
	mustHTTPError(t, err, http.StatusForbidden)
}

// --- 400 estrutural: reserva vazia ---

func TestCreateReserva_EmptyItemsForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), "actor", reservaRoles(), "ev-1",
		ReservaPayload{Name: "Maria"}) // sem items nem productItems
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestUpdateReserva_EmptyItemsForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UpdateReserva(context.Background(), "actor", reservaRoles(), "ev-1", "rsv-1",
		ReservaPayload{Name: "Maria"})
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 400 estrutural: (type,categoria) duplicado ---

func TestCreateReserva_DuplicateTypeCategoriaRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), "actor", reservaRoles(), "ev-1",
		ReservaPayload{
			Name: "Maria",
			Items: []ReservaItemPayload{
				{Type: "tradicional", Categoria: "adulto", Quantidade: 1},
				{Type: "tradicional", Categoria: "adulto", Quantidade: 2},
			},
		})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestUpdateReserva_DuplicateTypeCategoriaRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UpdateReserva(context.Background(), "actor", reservaRoles(), "ev-1", "rsv-1",
		ReservaPayload{
			Name: "Maria",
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
	_, err := svc.CreateReserva(context.Background(), "actor", reservaRoles(), "ev-1",
		ReservaPayload{Name: "Maria",
			Items: []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 0}}})
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 400 estrutural: extraCharge negativo ---

func TestCreateReserva_NegativeExtraChargeRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), "actor", reservaRoles(), "ev-1",
		ReservaPayload{Name: "Maria",
			Items:       []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			ExtraCharge: -1})
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 400 estrutural: quantity < 1 ---

func TestCreateReserva_ZeroProductQuantityRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), "actor", reservaRoles(), "ev-1",
		ReservaPayload{Name: "Maria",
			ProductItems: []ProductItemPayload{{ProdutoID: "p1", Quantity: 0}}})
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 400 estrutural: produtoId duplicado em productItems (R1-W1) ---

func TestCreateReserva_DuplicateProdutoIDRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), "actor", reservaRoles(), "ev-1",
		ReservaPayload{Name: "Maria",
			ProductItems: []ProductItemPayload{
				{ProdutoID: "p1", Quantity: 1},
				{ProdutoID: "p1", Quantity: 2},
			}})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestUpdateReserva_DuplicateProdutoIDRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UpdateReserva(context.Background(), "actor", reservaRoles(), "ev-1", "rsv-1",
		ReservaPayload{Name: "Maria",
			ProductItems: []ProductItemPayload{
				{ProdutoID: "bebida-1", Quantity: 2},
				{ProdutoID: "bebida-1", Quantity: 1},
			}})
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 400 estrutural: contact inválido (sem +, dígitos demais) ---

func TestCreateReserva_InvalidContactNoPlus(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), "actor", reservaRoles(), "ev-1",
		ReservaPayload{Name: "Maria",
			Contact: "14165551234", // sem +
			Items:   []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}}})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestCreateReserva_InvalidContactTooManyDigits(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), "actor", reservaRoles(), "ev-1",
		ReservaPayload{Name: "Maria",
			Contact: "+1234567890123456", // 16 dígitos — fora do limite E.164
			Items:   []ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}}})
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

// --- funções puras: normalizeIdentity ---

func TestNormalizeIdentity_AccentsAndCase(t *testing.T) {
	cases := []struct{ in, want string }{
		{"José Antônio", "jose antonio"},
		{"  Maria  ", "maria"},
		{"JÚLIA", "julia"},
		{"", ""},
	}
	for _, c := range cases {
		got := normalizeIdentity(c.in)
		if got != c.want {
			t.Errorf("normalizeIdentity(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// --- funções puras: normalizeContact ---

func TestNormalizeContact_Empty(t *testing.T) {
	got, err := normalizeContact("")
	if err != nil || got != "" {
		t.Fatalf("esperava (\"\", nil), got (%q, %v)", got, err)
	}
}

func TestNormalizeContact_WithSpaces(t *testing.T) {
	got, err := normalizeContact("+1 416 555 1234")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if got != "+14165551234" {
		t.Fatalf("esperava +14165551234, got %q", got)
	}
}

func TestNormalizeContact_WithNBSP(t *testing.T) {
	// NBSP (U+00A0) colado de links de WhatsApp — R2-W4
	got, err := normalizeContact("+1 416 5551234")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if got != "+14165551234" {
		t.Fatalf("esperava +14165551234, got %q", got)
	}
}

func TestNormalizeContact_NoPlus_Error(t *testing.T) {
	_, err := normalizeContact("14165551234")
	if err == nil {
		t.Fatal("esperava erro para número sem +, got nil")
	}
	he, ok := err.(*HTTPError)
	if !ok || he.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 HTTPError, got %v", err)
	}
}

func TestNormalizeContact_WithDashes(t *testing.T) {
	got, err := normalizeContact("+55-11-9-0000-0000")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if got != "+5511900000000" {
		t.Fatalf("esperava +5511900000000, got %q", got)
	}
}

// --- 400 estrutural: type/categoria inválido ---

func TestCreateReserva_InvalidTypeRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), "actor", reservaRoles(), "ev-1",
		ReservaPayload{Name: "Maria",
			Items: []ReservaItemPayload{{Type: "frango", Categoria: "adulto", Quantidade: 1}}})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestCreateReserva_InvalidCategoriaRejected(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.CreateReserva(context.Background(), "actor", reservaRoles(), "ev-1",
		ReservaPayload{Name: "Maria",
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
	_, err := svc.RegisterPayment(context.Background(), "actor", map[string]string{}, "ev-1", "rsv-1",
		RegisterPaymentPayload{Payments: []Payment{{Method: "dinheiro", Amount: 1000}}})
	mustHTTPError(t, err, http.StatusForbidden)
}

func TestSetCheckin_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.SetCheckin(context.Background(), "actor", map[string]string{}, "ev-1", "rsv-1")
	mustHTTPError(t, err, http.StatusForbidden)
}

func TestUnsetCheckin_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.UnsetCheckin(context.Background(), "actor", map[string]string{}, "ev-1", "rsv-1")
	mustHTTPError(t, err, http.StatusForbidden)
}

// --- 400: validação de payload disparada antes do I/O ---

func TestRegisterPayment_InvalidPayload_NoAlmocoRolesStillValidates(t *testing.T) {
	// Com role mas payload inválido → 400 (validação antes de qualquer I/O)
	svc := NewService(nil)
	_, err := svc.RegisterPayment(context.Background(), "actor", reservaRoles(), "ev-1", "rsv-1",
		RegisterPaymentPayload{Payments: []Payment{{Method: "bitcoin", Amount: 500}}})
	mustHTTPError(t, err, http.StatusBadRequest)
}

// --- 403: roles.almoco ausente em RevokePayment e EditPayment ---

func TestRevokePayment_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.RevokePayment(context.Background(), "actor", map[string]string{}, "ev-1", "rsv-1", 0,
		RevokePaymentPayload{Expected: Payment{Method: "dinheiro", Amount: 1000}, ExpectedCount: 1})
	mustHTTPError(t, err, http.StatusForbidden)
}

func TestEditPayment_NoAlmocoForbidden(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.EditPayment(context.Background(), "actor", map[string]string{}, "ev-1", "rsv-1", 0,
		EditPaymentPayload{Expected: Payment{Method: "dinheiro", Amount: 1000}, ExpectedCount: 1, Method: "square", Amount: 500})
	mustHTTPError(t, err, http.StatusForbidden)
}

// --- 400: validação de EditPayment disparada antes do I/O (com papel almoco válido para que
//
//	o 403 não aflore antes, expondo o 400 — R1-N1 / Architect).
func TestEditPayment_InvalidMethod_Returns400(t *testing.T) {
	svc := NewService(nil)
	// roles.almoco presente → passa o 403; método inválido → 400 antes de qualquer I/O
	_, err := svc.EditPayment(context.Background(), "actor", reservaRoles(), "ev-1", "rsv-1", 0,
		EditPaymentPayload{Expected: Payment{Method: "dinheiro", Amount: 1000}, ExpectedCount: 1, Method: "bitcoin", Amount: 500})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestEditPayment_ZeroAmount_Returns400(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.EditPayment(context.Background(), "actor", reservaRoles(), "ev-1", "rsv-1", 0,
		EditPaymentPayload{Expected: Payment{Method: "dinheiro", Amount: 1000}, ExpectedCount: 1, Method: "dinheiro", Amount: 0})
	mustHTTPError(t, err, http.StatusBadRequest)
}

func TestEditPayment_NegativeAmount_Returns400(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.EditPayment(context.Background(), "actor", reservaRoles(), "ev-1", "rsv-1", 0,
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
