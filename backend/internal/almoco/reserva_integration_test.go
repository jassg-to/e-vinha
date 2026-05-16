package almoco_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
)

// Integration tests de reserva — exigem emulator Firestore em localhost:8080.
// Skip quando inalcançável (via newTestClient). Cada test limpa coleções relevantes.

// seedEventoOpen semeia um evento com remaining customizável (float64, Firestore double —
// fiel ao tipo de produção pós-reservas-modos).
func seedEventoOpen(t *testing.T, client *firestore.Client, meatRemaining, veganRemaining float64) string {
	t.Helper()
	ctx := context.Background()
	ref := client.Collection("eventos").NewDoc()
	now := time.Now().UTC()
	if _, err := ref.Set(ctx, map[string]interface{}{
		"date":                 dateOffset(t, 30),
		"precoAdulto":          2500,
		"precoInfantil":        1000,
		"precoPote":            1500,
		"precoTakeoutCompleto": 2300,
		"meatCapacity":         90,
		"veganCapacity":        10,
		"meatRemaining":        meatRemaining,
		"veganRemaining":       veganRemaining,
		"createdAt":            now,
		"createdBy":            "seed",
		"updatedAt":            now,
	}); err != nil {
		t.Fatalf("seedEventoOpen: %v", err)
	}
	return ref.ID
}

func TestIntegration_Reserva_CreateAndList(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, err := svc.CreateEvento(ctx, "uid-r", roles(), fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}

	// adulto q=2 + infantil q=1 → delta=2.5; meatRemaining = 90 − 2.5 = 87.5
	rsv, err := svc.CreateReserva(ctx, "uid-r", roles(), ev.ID, almoco.ReservaPayload{
		Name: "Maria",
		Items: []almoco.ReservaItemPayload{
			{Type: "tradicional", Categoria: "adulto", Quantidade: 2},
			{Type: "tradicional", Categoria: "infantil", Quantidade: 1},
		},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	if rsv.ID == "" {
		t.Fatal("reserva sem id")
	}
	if rsv.CreatedBy != "uid-r" {
		t.Errorf("createdBy = %q, esperava uid-r", rsv.CreatedBy)
	}
	// aPagar: 2×precoAdulto(2500) + 1×precoInfantil(1000) = 5000+1000 = 6000
	// precoInfantil=1000 ≠ precoAdulto/2=1250: prova que infantil é independente (AD-028).
	if rsv.APagar != 6000 {
		t.Errorf("aPagar = %d, esperava 6000", rsv.APagar)
	}
	// meatRemaining: 90 − 2.5 = 87.5 (infantil pesa 0.5)
	evSnap, _ := client.Collection("eventos").Doc(ev.ID).Get(ctx)
	mr := evSnap.Data()["meatRemaining"].(float64)
	if mr != 87.5 {
		t.Errorf("meatRemaining = %g, esperava 87.5", mr)
	}

	lista, err := svc.ListReservas(ctx, roles(), ev.ID)
	if err != nil {
		t.Fatalf("ListReservas: %v", err)
	}
	if len(lista) != 1 {
		t.Fatalf("esperava 1 reserva, veio %d", len(lista))
	}
	if lista[0].ID != rsv.ID {
		t.Errorf("id = %q, esperava %q", lista[0].ID, rsv.ID)
	}
}

// Walk-in: reserva criada pelo Caixa para quem chega sem reserva prévia nasce
// presente (checkedInAt != nil), enquanto a criação normal nasce não-presente.
func TestIntegration_Reserva_WalkInIsCheckedIn(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, err := svc.CreateEvento(ctx, "uid-wi", roles(), fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}

	walkIn, err := svc.CreateReserva(ctx, "uid-wi", roles(), ev.ID, almoco.ReservaPayload{
		Name:   "Joana Walk-in",
		Items:  []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		WalkIn: true,
	})
	if err != nil {
		t.Fatalf("CreateReserva walk-in: %v", err)
	}
	if walkIn.CheckedInAt == nil {
		t.Fatal("walk-in deveria nascer presente (checkedInAt != nil)")
	}

	// Controle: criação normal (sem WalkIn) nasce não-presente.
	normal, err := svc.CreateReserva(ctx, "uid-wi", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Carlos Normal",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	if err != nil {
		t.Fatalf("CreateReserva normal: %v", err)
	}
	if normal.CheckedInAt != nil {
		t.Errorf("reserva normal não deveria nascer presente, veio checkedInAt=%v", normal.CheckedInAt)
	}

	// Persistência: o checkedInAt do walk-in sobrevive ao round-trip do Firestore.
	snap, _ := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Doc(walkIn.ID).Get(ctx)
	if snap.Data()["checkedInAt"] == nil {
		t.Error("checkedInAt do walk-in não foi persistido")
	}
}

func TestIntegration_Reserva_UpdateFullArray(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-ru", roles(), fullCreate(dateOffset(t, 30)))

	rsv, _ := svc.CreateReserva(ctx, "uid-ru", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Pedro",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	// meatRemaining = 88

	// PATCH: adulto quantidade 2→4 (delta +2)
	updated, err := svc.UpdateReserva(ctx, "uid-ru", roles(), ev.ID, rsv.ID, almoco.ReservaPayload{
		Name:  "Pedro Souza",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 4}},
	})
	if err != nil {
		t.Fatalf("UpdateReserva: %v", err)
	}
	if updated.Name != "Pedro Souza" {
		t.Errorf("name = %q, esperava 'Pedro Souza'", updated.Name)
	}
	// meatRemaining: 90 − 4 = 86
	evSnap, _ := client.Collection("eventos").Doc(ev.ID).Get(ctx)
	mr := evSnap.Data()["meatRemaining"].(float64)
	if mr != 86 {
		t.Errorf("meatRemaining = %g, esperava 86", mr)
	}
	// payments preservados (vazio nesta mordida)
	if len(updated.Payments) != 0 {
		t.Errorf("payments deveria ser vazio, veio %v", updated.Payments)
	}
}

func TestIntegration_Reserva_DeleteRestoresCapacity(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-rd", roles(), fullCreate(dateOffset(t, 30)))

	rsv, _ := svc.CreateReserva(ctx, "uid-rd", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Ana",
		Items: []almoco.ReservaItemPayload{{Type: "vegana", Categoria: "adulto", Quantidade: 3}},
	})
	// veganRemaining = 10 − 3 = 7

	delRes, err := svc.DeleteReserva(ctx, "uid-rd", roles(), ev.ID, rsv.ID)
	if err != nil {
		t.Fatalf("DeleteReserva: %v", err)
	}
	if delRes.ReservaID != rsv.ID {
		t.Errorf("reservaId = %q, esperava %q", delRes.ReservaID, rsv.ID)
	}
	// veganRemaining restaurado: 10
	evSnap, _ := client.Collection("eventos").Doc(ev.ID).Get(ctx)
	vr := evSnap.Data()["veganRemaining"].(float64)
	if vr != 10 {
		t.Errorf("veganRemaining = %g, esperava 10", vr)
	}
	// hard delete: reserva não existe mais
	rsnap, err := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Doc(rsv.ID).Get(ctx)
	if err == nil && rsnap.Exists() {
		t.Error("reserva deveria ter sido deletada, mas ainda existe")
	}
}

func TestIntegration_Reserva_Delete_ProdutoDeletedAfter(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-rpd", roles(), fullCreate(dateOffset(t, 30)))
	prod, _ := svc.CreateProduto(ctx, "uid-rpd", roles(), ev.ID,
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(250), Remaining: intPtr(5)})

	// Cria reserva com produto (qty=2) → remaining=3
	rsv, err := svc.CreateReserva(ctx, "uid-rpd", roles(), ev.ID, almoco.ReservaPayload{
		Name:         "Carlos",
		Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	// Deleta o produto (simula "deletado depois")
	if _, err := svc.DeleteProduto(ctx, "uid-rpd", roles(), ev.ID, prod.ID); err != nil {
		t.Fatalf("DeleteProduto: %v", err)
	}

	// Cancela a reserva → pula restauração do produto inexistente; deve ser 200
	if _, err := svc.DeleteReserva(ctx, "uid-rpd", roles(), ev.ID, rsv.ID); err != nil {
		t.Fatalf("DeleteReserva com produto deletado-depois deve ser 200: %v", err)
	}
}

func TestIntegration_Reserva_R3W1_PatchNewProdutoNotFound(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-r3w1a", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-r3w1a", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Paula",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})

	// PATCH com produtoId NOVO inexistente → 404 (nunca dispensado por force — R3-W1)
	_, err := svc.UpdateReserva(ctx, "uid-r3w1a", roles(), ev.ID, rsv.ID, almoco.ReservaPayload{
		Name:         "Paula",
		Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		ProductItems: []almoco.ProductItemPayload{{ProdutoID: "pid-nao-existe", Quantity: 1}},
	})
	expectHTTPError(t, err, 404)
}

func TestIntegration_Reserva_R3W1_PatchRemoveDeletedProduto(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-r3w1b", roles(), fullCreate(dateOffset(t, 30)))
	prod, _ := svc.CreateProduto(ctx, "uid-r3w1b", roles(), ev.ID,
		almoco.CreateProdutoPayload{Name: "Suco", Category: "bebida", Price: intPtr(300), Remaining: intPtr(5)})

	rsv, _ := svc.CreateReserva(ctx, "uid-r3w1b", roles(), ev.ID, almoco.ReservaPayload{
		Name:         "Lúcia",
		Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 2}},
	})

	// Deleta o produto (deletado-depois)
	if _, err := svc.DeleteProduto(ctx, "uid-r3w1b", roles(), ev.ID, prod.ID); err != nil {
		t.Fatalf("DeleteProduto: %v", err)
	}

	// PATCH removendo o produto deletado do conjunto (só-antigo, Δ<0) → 200, pula restauração
	_, err := svc.UpdateReserva(ctx, "uid-r3w1b", roles(), ev.ID, rsv.ID, almoco.ReservaPayload{
		Name:  "Lúcia",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		// ProductItems vazio: remove o produto deletado do conjunto
	})
	if err != nil {
		t.Fatalf("UpdateReserva removendo produto deletado-depois deve ser 200: %v", err)
	}
}

func TestIntegration_Reserva_Gate_CapacidadeEsgotada(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	// meatRemaining=0
	eventoID := seedEventoOpen(t, client, 0, 10)

	_, err := svc.CreateReserva(ctx, "uid-rgce", roles(), eventoID, almoco.ReservaPayload{
		Name:  "Marta",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	expectHTTPError(t, err, 409)
}

func TestIntegration_Reserva_Gate_NomeDuplicado(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-rgnd", roles(), fullCreate(dateOffset(t, 30)))

	_, _ = svc.CreateReserva(ctx, "uid-rgnd", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "José Antônio",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	// Nome equivalente após normalização (diacríticos removidos + casefold) → 409
	_, err := svc.CreateReserva(ctx, "uid-rgnd", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "jose antonio",
		Items: []almoco.ReservaItemPayload{{Type: "simples", Categoria: "adulto", Quantidade: 1}},
	})
	expectHTTPError(t, err, 409)
}

func TestIntegration_Reserva_Force_PratoNegativoEProdutoPiso(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	// meatRemaining=1, produto remaining=1
	eventoID := seedEventoOpen(t, client, 1, 0)
	prod, _ := svc.CreateProduto(ctx, "uid-rf", roles(), eventoID,
		almoco.CreateProdutoPayload{Name: "Pudim", Category: "sobremesa", Price: intPtr(400), Remaining: intPtr(1)})

	// force=true: adulto quantidade=3 > meatRemaining=1 (prato vai negativo); qty=2 > remaining=1 (piso 0, Opção C)
	rsv, err := svc.CreateReserva(ctx, "uid-rf", roles(), eventoID, almoco.ReservaPayload{
		Name:         "Roberto",
		Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 3}},
		ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 2}},
		Force:        true,
	})
	if err != nil {
		t.Fatalf("CreateReserva com force: %v", err)
	}
	if rsv.ID == "" {
		t.Fatal("reserva sem id")
	}

	// meatRemaining = 1 − 3 = −2
	evSnap, _ := client.Collection("eventos").Doc(eventoID).Get(ctx)
	mr := evSnap.Data()["meatRemaining"].(float64)
	if mr != -2 {
		t.Errorf("meatRemaining = %g, esperava -2", mr)
	}
	// produto remaining = max(0, 1−2) = 0 (piso em 0, Opção C)
	prodSnap, _ := client.Collection("eventos").Doc(eventoID).Collection("produtos").Doc(prod.ID).Get(ctx)
	rem := int(prodSnap.Data()["remaining"].(int64))
	if rem != 0 {
		t.Errorf("remaining = %d, esperava 0 (piso Opção C)", rem)
	}
}

func TestIntegration_Reserva_Force_DuplicidadeAceita(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-rfd", roles(), fullCreate(dateOffset(t, 30)))

	_, _ = svc.CreateReserva(ctx, "uid-rfd", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Luisa",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	// Mesmo nome + force=true → 200 (duplicidade dispensada)
	_, err := svc.CreateReserva(ctx, "uid-rfd", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Luisa",
		Items: []almoco.ReservaItemPayload{{Type: "simples", Categoria: "adulto", Quantidade: 1}},
		Force: true,
	})
	if err != nil {
		t.Fatalf("CreateReserva com force+duplicidade: %v", err)
	}
}

func TestIntegration_Reserva_ProdutoIlimitado_NaoToca(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-ril", roles(), fullCreate(dateOffset(t, 30)))
	prod, _ := svc.CreateProduto(ctx, "uid-ril", roles(), ev.ID,
		almoco.CreateProdutoPayload{Name: "Água", Category: "bebida", Price: intPtr(150), Remaining: intPtr(-1)})

	rsv, err := svc.CreateReserva(ctx, "uid-ril", roles(), ev.ID, almoco.ReservaPayload{
		Name:         "Sandra",
		Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 5}},
	})
	if err != nil {
		t.Fatalf("CreateReserva com ilimitado: %v", err)
	}
	// remaining=-1 intocado após criação
	prodSnap, _ := client.Collection("eventos").Doc(ev.ID).Collection("produtos").Doc(prod.ID).Get(ctx)
	if rem := int(prodSnap.Data()["remaining"].(int64)); rem != -1 {
		t.Errorf("remaining = %d, esperava -1 após criar reserva", rem)
	}

	// Cancelar também não toca remaining=-1
	if _, err := svc.DeleteReserva(ctx, "uid-ril", roles(), ev.ID, rsv.ID); err != nil {
		t.Fatalf("DeleteReserva: %v", err)
	}
	prodSnap2, _ := client.Collection("eventos").Doc(ev.ID).Collection("produtos").Doc(prod.ID).Get(ctx)
	if rem2 := int(prodSnap2.Data()["remaining"].(int64)); rem2 != -1 {
		t.Errorf("remaining = %d após cancel, esperava -1", rem2)
	}
}

// --- Integration tests de pagamento, check-in e trava RSV-015 ---

func TestIntegration_RegisterPayment_AppendsMudaAPagar(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, err := svc.CreateEvento(ctx, "uid-pay", roles(), fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	rsv, err := svc.CreateReserva(ctx, "uid-pay", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Pagadora",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	// aPagar inicial: 1×2500 = 2500
	if rsv.APagar != 2500 {
		t.Fatalf("aPagar inicial = %d, esperava 2500", rsv.APagar)
	}

	// Registra pagamento parcial de $10.00
	updated, err := svc.RegisterPayment(ctx, "uid-pay", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})
	if err != nil {
		t.Fatalf("RegisterPayment: %v", err)
	}
	if len(updated.Payments) != 1 {
		t.Fatalf("payments len = %d, esperava 1", len(updated.Payments))
	}
	if updated.Payments[0].Method != "dinheiro" || updated.Payments[0].Amount != 1000 {
		t.Errorf("payment inesperado: %+v", updated.Payments[0])
	}
	// aPagar = 2500 - 1000 = 1500
	if updated.APagar != 1500 {
		t.Errorf("aPagar após pagamento = %d, esperava 1500", updated.APagar)
	}

	// Segundo pagamento → append cumulativo
	updated2, err := svc.RegisterPayment(ctx, "uid-pay", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "square", Amount: 1000}}})
	if err != nil {
		t.Fatalf("RegisterPayment 2: %v", err)
	}
	if len(updated2.Payments) != 2 {
		t.Fatalf("payments len = %d, esperava 2", len(updated2.Payments))
	}
	// aPagar = 2500 - 1000 - 1000 = 500
	if updated2.APagar != 500 {
		t.Errorf("aPagar após 2º pagamento = %d, esperava 500", updated2.APagar)
	}

	// Audit gravado
	auditSnaps, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("audit list: %v", err)
	}
	// criação da reserva + 2 pagamentos = ao menos 3 entradas
	if len(auditSnaps) < 3 {
		t.Errorf("audit entries = %d, esperava >= 3", len(auditSnaps))
	}
}

func TestIntegration_RegisterPayment_ExcessoNegativo(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-payex", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-payex", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Doadora",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	// aPagar = 2500; paga 5000 → aPagar fica -2500 (doação implícita, RSV-010)
	updated, err := svc.RegisterPayment(ctx, "uid-payex", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "etransfer", Amount: 5000}}})
	if err != nil {
		t.Fatalf("RegisterPayment excesso: %v", err)
	}
	if updated.APagar != -2500 {
		t.Errorf("aPagar com excesso = %d, esperava -2500", updated.APagar)
	}
}

func TestIntegration_SetCheckin_SetaCheckedInAt(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-ci", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-ci", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Check-inner",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	if rsv.CheckedInAt != nil {
		t.Fatal("checkedInAt deveria ser nil antes do check-in")
	}

	updated, err := svc.SetCheckin(ctx, "uid-ci", roles(), ev.ID, rsv.ID)
	if err != nil {
		t.Fatalf("SetCheckin: %v", err)
	}
	if updated.CheckedInAt == nil {
		t.Fatal("checkedInAt deveria ser não-nil após check-in")
	}

	// Read-back do Firestore confirma persistência
	snap, err := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Doc(rsv.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva: %v", err)
	}
	if _, ok := snap.Data()["checkedInAt"].(time.Time); !ok {
		t.Errorf("checkedInAt não é timestamp no Firestore: %T = %v", snap.Data()["checkedInAt"], snap.Data()["checkedInAt"])
	}
}

func TestIntegration_UnsetCheckin_LimpaCheckedInAt(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-uci", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-uci", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Undoer",
		Items: []almoco.ReservaItemPayload{{Type: "simples", Categoria: "adulto", Quantidade: 1}},
	})

	// Faz check-in
	if _, err := svc.SetCheckin(ctx, "uid-uci", roles(), ev.ID, rsv.ID); err != nil {
		t.Fatalf("SetCheckin: %v", err)
	}

	// Desfaz check-in
	undone, err := svc.UnsetCheckin(ctx, "uid-uci", roles(), ev.ID, rsv.ID)
	if err != nil {
		t.Fatalf("UnsetCheckin: %v", err)
	}
	if undone.CheckedInAt != nil {
		t.Errorf("checkedInAt deveria ser nil após UnsetCheckin, got %v", undone.CheckedInAt)
	}

	// Read-back: confirma que checkedInAt é null (R6 do Architect)
	snap, err := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Doc(rsv.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva: %v", err)
	}
	if v := snap.Data()["checkedInAt"]; v != nil {
		t.Errorf("checkedInAt no Firestore deveria ser nil, got %v (%T)", v, v)
	}
}

func TestIntegration_DeleteReserva_RSV015_CheckInBloqueiaCancel(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-rsv15", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-rsv15", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Confirmado",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})

	// Faz check-in
	if _, err := svc.SetCheckin(ctx, "uid-rsv15", roles(), ev.ID, rsv.ID); err != nil {
		t.Fatalf("SetCheckin: %v", err)
	}

	// Tentar cancelar → deve retornar 409
	_, err := svc.DeleteReserva(ctx, "uid-rsv15", roles(), ev.ID, rsv.ID)
	expectHTTPError(t, err, 409)
}

func TestIntegration_RegisterPayment_APagarZeroAceitaPagamento(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-pz", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-pz", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Quitada",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	// aPagar = 2500; quita exatamente
	paid, err := svc.RegisterPayment(ctx, "uid-pz", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 2500}}})
	if err != nil {
		t.Fatalf("RegisterPayment quitação: %v", err)
	}
	if paid.APagar != 0 {
		t.Fatalf("aPagar após quitação = %d, esperava 0", paid.APagar)
	}
	// Com aPagar=0, novo pagamento ainda é aceito (excesso → doação, RSV-010)
	extra, err := svc.RegisterPayment(ctx, "uid-pz", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "square", Amount: 500}}})
	if err != nil {
		t.Fatalf("RegisterPayment sobre aPagar=0: %v", err)
	}
	if len(extra.Payments) != 2 {
		t.Fatalf("payments len = %d, esperava 2", len(extra.Payments))
	}
	if extra.APagar != -500 {
		t.Errorf("aPagar após pagamento extra = %d, esperava -500", extra.APagar)
	}
}

func TestIntegration_Checkin_Pagamento_UndoCheckin_Encadeados(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-enc", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-enc", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Encadeada",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})

	// Check-in
	if _, err := svc.SetCheckin(ctx, "uid-enc", roles(), ev.ID, rsv.ID); err != nil {
		t.Fatalf("SetCheckin: %v", err)
	}
	// Pagamento enquanto com check-in
	paid, err := svc.RegisterPayment(ctx, "uid-enc", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})
	if err != nil {
		t.Fatalf("RegisterPayment com check-in: %v", err)
	}
	if paid.CheckedInAt == nil {
		t.Error("check-in deveria ser preservado após pagamento")
	}
	if len(paid.Payments) != 1 {
		t.Errorf("payments len = %d, esperava 1", len(paid.Payments))
	}
	// Desfaz check-in — pagamento deve ser preservado (independência)
	undone, err := svc.UnsetCheckin(ctx, "uid-enc", roles(), ev.ID, rsv.ID)
	if err != nil {
		t.Fatalf("UnsetCheckin: %v", err)
	}
	if undone.CheckedInAt != nil {
		t.Error("check-in deveria estar desfeito")
	}
	if len(undone.Payments) != 1 {
		t.Errorf("payments deveria ser preservado após undo, len = %d, esperava 1", len(undone.Payments))
	}
	if undone.APagar != 1500 {
		t.Errorf("aPagar = %d, esperava 1500 (2500 - 1000)", undone.APagar)
	}
}

func TestIntegration_SetCheckin_TakeoutCompleto(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-tk", roles(), fullCreate(dateOffset(t, 30)))
	// Reserva 100% takeout (sem dine-in)
	rsv, _ := svc.CreateReserva(ctx, "uid-tk", roles(), ev.ID, almoco.ReservaPayload{
		Name: "Só Takeout",
		Items: []almoco.ReservaItemPayload{
			{Type: "tradicional", Categoria: "pote", Quantidade: 2},
			{Type: "vegana", Categoria: "takeout-completo", Quantidade: 1},
		},
	})
	// Check-in de reserva takeout deve funcionar igual (sem restrição de categoria)
	updated, err := svc.SetCheckin(ctx, "uid-tk", roles(), ev.ID, rsv.ID)
	if err != nil {
		t.Fatalf("SetCheckin takeout: %v", err)
	}
	if updated.CheckedInAt == nil {
		t.Error("checkedInAt deveria ser setado em reserva takeout")
	}
}

func TestIntegration_Checkin_Undo_AuditGravado(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-ciaud", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-ciaud", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Auditada",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})

	// Audit baseline após criação (1 entrada de criação)
	baseSnaps, _ := client.Collection("audit").Documents(ctx).GetAll()
	base := len(baseSnaps)

	if _, err := svc.SetCheckin(ctx, "uid-ciaud", roles(), ev.ID, rsv.ID); err != nil {
		t.Fatalf("SetCheckin: %v", err)
	}
	if _, err := svc.UnsetCheckin(ctx, "uid-ciaud", roles(), ev.ID, rsv.ID); err != nil {
		t.Fatalf("UnsetCheckin: %v", err)
	}

	// Check-in + undo devem ter gravado 2 audits adicionais na mesma tx (AD-002)
	afterSnaps, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("audit list: %v", err)
	}
	if len(afterSnaps)-base != 2 {
		t.Errorf("audits de check-in/undo = %d, esperava 2", len(afterSnaps)-base)
	}
}

func TestIntegration_Reserva_VendaADescoberto_CancelarRestora(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	eventoID := seedEventoOpen(t, client, 90, 10)
	prod, _ := svc.CreateProduto(ctx, "uid-rvad", roles(), eventoID,
		almoco.CreateProdutoPayload{Name: "Pudim", Category: "sobremesa", Price: intPtr(400), Remaining: intPtr(1)})

	// force: qty=3 > remaining=1 → piso em 0 (Opção C)
	rsv, err := svc.CreateReserva(ctx, "uid-rvad", roles(), eventoID, almoco.ReservaPayload{
		Name:         "Fernanda",
		Items:        []almoco.ReservaItemPayload{{Type: "simples", Categoria: "adulto", Quantidade: 1}},
		ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 3}},
		Force:        true,
	})
	if err != nil {
		t.Fatalf("CreateReserva force: %v", err)
	}
	prodSnap, _ := client.Collection("eventos").Doc(eventoID).Collection("produtos").Doc(prod.ID).Get(ctx)
	if rem := int(prodSnap.Data()["remaining"].(int64)); rem != 0 {
		t.Errorf("remaining = %d, esperava 0 após force", rem)
	}

	// Cancelar → restaura aditivo: 0 + 3 = 3 (reembolso de venda a descoberto)
	if _, err := svc.DeleteReserva(ctx, "uid-rvad", roles(), eventoID, rsv.ID); err != nil {
		t.Fatalf("DeleteReserva: %v", err)
	}
	prodSnap2, _ := client.Collection("eventos").Doc(eventoID).Collection("produtos").Doc(prod.ID).Get(ctx)
	rem2 := int(prodSnap2.Data()["remaining"].(int64))
	if rem2 != 3 {
		t.Errorf("remaining após cancel = %d, esperava 3 (reembolso)", rem2)
	}
}

// --- RevokePayment integration tests ---

func TestIntegration_RevokePayment_Happy_RemoveEntradaRecomputa(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-rvk", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-rvk", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Revogável",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	// aPagar inicial = 2500; registra 2 pagamentos
	r1, _ := svc.RegisterPayment(ctx, "uid-rvk", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})
	_, _ = svc.RegisterPayment(ctx, "uid-rvk", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "square", Amount: 500}}})
	_ = r1

	// Estado após 2 pagamentos: payments = [{dinheiro,1000}, {square,500}]; aPagar = 1000
	// Revoga index 0 (dinheiro, 1000)
	baseAuditSnaps, _ := client.Collection("audit").Documents(ctx).GetAll()
	baseAudit := len(baseAuditSnaps)

	updated, err := svc.RevokePayment(ctx, "uid-rvk", roles(), ev.ID, rsv.ID, 0,
		almoco.RevokePaymentPayload{
			Expected:      almoco.Payment{Method: "dinheiro", Amount: 1000},
			ExpectedCount: 2,
		})
	if err != nil {
		t.Fatalf("RevokePayment: %v", err)
	}
	// payments deve ter 1 entrada (só square,500 restou)
	if len(updated.Payments) != 1 {
		t.Fatalf("payments len = %d, esperava 1 após revogar index 0", len(updated.Payments))
	}
	if updated.Payments[0].Method != "square" || updated.Payments[0].Amount != 500 {
		t.Errorf("payment restante inesperado: %+v", updated.Payments[0])
	}
	// aPagar = 2500 - 500 = 2000 (dinheiro foi removido)
	if updated.APagar != 2000 {
		t.Errorf("aPagar = %d, esperava 2000 após revogar dinheiro 1000", updated.APagar)
	}
	// Audit gravado atomicamente (R1-N2): action contém método+valor revogado
	afterAuditSnaps, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("audit list: %v", err)
	}
	if len(afterAuditSnaps)-baseAudit != 1 {
		t.Errorf("novo audit = %d, esperava 1", len(afterAuditSnaps)-baseAudit)
	}
	// Coletar IDs do baseline para filtrar só os novos
	baseIDs := make(map[string]bool, baseAudit)
	for _, s := range baseAuditSnaps {
		baseIDs[s.Ref.ID] = true
	}
	var newAction string
	for _, s := range afterAuditSnaps {
		if !baseIDs[s.Ref.ID] {
			newAction, _ = s.Data()["action"].(string)
			break
		}
	}
	// A nova entrada deve conter "dinheiro" e "1000" na action (R1-N2)
	if !strings.Contains(newAction, "dinheiro") || !strings.Contains(newAction, "1000") {
		t.Errorf("action do audit não descreve a revogação: %q", newAction)
	}
	if !strings.Contains(newAction, "revogado") {
		t.Errorf("action do audit não menciona 'revogado': %q", newAction)
	}
}

func TestIntegration_RevokePayment_409_ExpectedDivergente(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-rvk409a", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-rvk409a", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Conflito A",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	_, _ = svc.RegisterPayment(ctx, "uid-rvk409a", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	// Envia Expected errado (square em vez de dinheiro) → 409
	_, err := svc.RevokePayment(ctx, "uid-rvk409a", roles(), ev.ID, rsv.ID, 0,
		almoco.RevokePaymentPayload{
			Expected:      almoco.Payment{Method: "square", Amount: 1000}, // divergente
			ExpectedCount: 1,
		})
	expectHTTPError(t, err, 409)
}

func TestIntegration_RevokePayment_409_ExpectedCountDivergente(t *testing.T) {
	// Dois pagamentos value-idênticos; expõe o buraco que expectedCount fecha:
	// se um outro operador removeu um deles, a contagem encolheu → 409.
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-rvk409b", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-rvk409b", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Conflito B",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	// 2 pagamentos idênticos: dinheiro 1000 + dinheiro 1000
	_, _ = svc.RegisterPayment(ctx, "uid-rvk409b", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{
			{Method: "dinheiro", Amount: 1000},
			{Method: "dinheiro", Amount: 1000},
		}})

	// Envia expectedCount=1 mas há 2 no array → 409 (contagem divergente)
	_, err := svc.RevokePayment(ctx, "uid-rvk409b", roles(), ev.ID, rsv.ID, 0,
		almoco.RevokePaymentPayload{
			Expected:      almoco.Payment{Method: "dinheiro", Amount: 1000},
			ExpectedCount: 1, // divergente — array tem 2
		})
	expectHTTPError(t, err, 409)
}

func TestIntegration_RevokePayment_409_IndexForaDeRange(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-rvk409c", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-rvk409c", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Conflito C",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	_, _ = svc.RegisterPayment(ctx, "uid-rvk409c", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	// index=5 fora de range (só há 1 pagamento) → 409
	_, err := svc.RevokePayment(ctx, "uid-rvk409c", roles(), ev.ID, rsv.ID, 5,
		almoco.RevokePaymentPayload{
			Expected:      almoco.Payment{Method: "dinheiro", Amount: 1000},
			ExpectedCount: 1,
		})
	expectHTTPError(t, err, 409)
}

func TestIntegration_RevokePayment_409_IndexNegativo(t *testing.T) {
	// index=-1: strconv.Atoi("-1") faz parse sem erro → guard index<0 no service → 409 (R1-W2)
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-rvk409d", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-rvk409d", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Conflito D",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	_, _ = svc.RegisterPayment(ctx, "uid-rvk409d", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	// index=-1 → guard index<0 → 409
	_, err := svc.RevokePayment(ctx, "uid-rvk409d", roles(), ev.ID, rsv.ID, -1,
		almoco.RevokePaymentPayload{
			Expected:      almoco.Payment{Method: "dinheiro", Amount: 1000},
			ExpectedCount: 1,
		})
	expectHTTPError(t, err, 409)
}

// --- EditPayment integration tests ---

func TestIntegration_EditPayment_Happy_TrocaMetodoValorRecomputa(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-edt", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-edt", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Editável",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	// aPagar inicial = 2500; registra 1 pagamento (dinheiro, 1000)
	_, _ = svc.RegisterPayment(ctx, "uid-edt", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	baseAuditSnaps, _ := client.Collection("audit").Documents(ctx).GetAll()
	baseAudit := len(baseAuditSnaps)

	// Edita para square, 2000
	updated, err := svc.EditPayment(ctx, "uid-edt", roles(), ev.ID, rsv.ID, 0,
		almoco.EditPaymentPayload{
			Expected:      almoco.Payment{Method: "dinheiro", Amount: 1000},
			ExpectedCount: 1,
			Method:        "square",
			Amount:        2000,
		})
	if err != nil {
		t.Fatalf("EditPayment: %v", err)
	}
	// payments deve ter 1 entrada, agora square 2000
	if len(updated.Payments) != 1 {
		t.Fatalf("payments len = %d, esperava 1 após edição", len(updated.Payments))
	}
	if updated.Payments[0].Method != "square" || updated.Payments[0].Amount != 2000 {
		t.Errorf("payment editado inesperado: %+v", updated.Payments[0])
	}
	// aPagar = 2500 - 2000 = 500
	if updated.APagar != 500 {
		t.Errorf("aPagar = %d, esperava 500 após edição para square 2000", updated.APagar)
	}
	// Audit gravado atomicamente (R1-N2): action no formato antes→depois
	afterAuditSnaps, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("audit list: %v", err)
	}
	if len(afterAuditSnaps)-baseAudit != 1 {
		t.Errorf("novo audit = %d, esperava 1", len(afterAuditSnaps)-baseAudit)
	}
	// Coletar IDs do baseline para filtrar só os novos
	baseIDs2 := make(map[string]bool, baseAudit)
	for _, s := range baseAuditSnaps {
		baseIDs2[s.Ref.ID] = true
	}
	var editAction string
	for _, s := range afterAuditSnaps {
		if !baseIDs2[s.Ref.ID] {
			editAction, _ = s.Data()["action"].(string)
			break
		}
	}
	// Deve conter dinheiro (antes), square (depois) e "editado" (R1-N2)
	if !strings.Contains(editAction, "dinheiro") || !strings.Contains(editAction, "square") {
		t.Errorf("action do audit não descreve antes→depois: %q", editAction)
	}
	if !strings.Contains(editAction, "editado") {
		t.Errorf("action do audit não menciona 'editado': %q", editAction)
	}
}

func TestIntegration_EditPayment_409_Mismatch(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-edt409", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-edt409", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Conflito Edit",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	_, _ = svc.RegisterPayment(ctx, "uid-edt409", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	// Envia expected errado (square 999 em vez de dinheiro 1000) → 409
	_, err := svc.EditPayment(ctx, "uid-edt409", roles(), ev.ID, rsv.ID, 0,
		almoco.EditPaymentPayload{
			Expected:      almoco.Payment{Method: "square", Amount: 999}, // divergente
			ExpectedCount: 1,
			Method:        "etransfer",
			Amount:        1500,
		})
	expectHTTPError(t, err, 409)
}

func TestIntegration_EditPayment_409_IndexForaDeRange(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-edt409c", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-edt409c", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Conflito Edit C",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	_, _ = svc.RegisterPayment(ctx, "uid-edt409c", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	// index=5 fora de range (só há 1 pagamento) → 409
	_, err := svc.EditPayment(ctx, "uid-edt409c", roles(), ev.ID, rsv.ID, 5,
		almoco.EditPaymentPayload{
			Expected:      almoco.Payment{Method: "dinheiro", Amount: 1000},
			ExpectedCount: 1,
			Method:        "square",
			Amount:        2000,
		})
	expectHTTPError(t, err, 409)
}

func TestIntegration_EditPayment_409_IndexNegativo(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-edt409d", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-edt409d", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Conflito Edit D",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	_, _ = svc.RegisterPayment(ctx, "uid-edt409d", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	// index=-1 → guard index<0 → 409
	_, err := svc.EditPayment(ctx, "uid-edt409d", roles(), ev.ID, rsv.ID, -1,
		almoco.EditPaymentPayload{
			Expected:      almoco.Payment{Method: "dinheiro", Amount: 1000},
			ExpectedCount: 1,
			Method:        "square",
			Amount:        2000,
		})
	expectHTTPError(t, err, 409)
}

func TestIntegration_RevokePayment_Happy_UltimoRemovido_ArrayVazio(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-rvkvazio", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-rvkvazio", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Vazio",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	// Registra 1 pagamento dinheiro 1000 → aPagar = 2500 - 1000 = 1500
	_, _ = svc.RegisterPayment(ctx, "uid-rvkvazio", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	// Revoga o único pagamento → payments vazio, aPagar volta ao total
	updated, err := svc.RevokePayment(ctx, "uid-rvkvazio", roles(), ev.ID, rsv.ID, 0,
		almoco.RevokePaymentPayload{
			Expected:      almoco.Payment{Method: "dinheiro", Amount: 1000},
			ExpectedCount: 1,
		})
	if err != nil {
		t.Fatalf("RevokePayment (único): %v", err)
	}
	if len(updated.Payments) != 0 {
		t.Errorf("payments = %d, esperava 0 após revogar o único", len(updated.Payments))
	}
	// aPagar volta ao total: 1 adulto × precoAdulto(2500) = 2500
	if updated.APagar != 2500 {
		t.Errorf("aPagar = %d, esperava 2500 após revogar o único pagamento", updated.APagar)
	}
}
