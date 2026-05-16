package almoco_test

// Integration tests de SplitReserva — exigem emulator Firestore em localhost:8080.
// Skip quando inalcançável (via newTestClient). Cada test limpa coleções relevantes.

import (
	"context"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/jassg-to/e-vinha/backend/internal/almoco"
)

func TestIntegration_SplitReserva_HappyPath(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	// Seed evento + reserva com 2 itens adulto e 1 pagamento dinheiro=1000
	ev, err := svc.CreateEvento(ctx, "uid-s", roles(), fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	rsv, err := svc.CreateReserva(ctx, "uid-s", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Maria",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	rsv, err = svc.RegisterPayment(ctx, "uid-s", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})
	if err != nil {
		t.Fatalf("RegisterPayment: %v", err)
	}
	origAPagar := rsv.APagar // 2×2500 − 1000 = 4000

	result, err := svc.SplitReserva(ctx, "uid-s", roles(), ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Name:     "Maria Esquerda",
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}},
		},
		Right: almoco.SplitSide{
			Name:     "Maria Direita",
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			Payments: []almoco.Payment{},
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva: %v", err)
	}

	if result.Original == nil || result.Nova == nil {
		t.Fatal("result.Original e result.Nova não podem ser nil")
	}
	if result.Original.ID != rsv.ID {
		t.Errorf("original.ID = %q, esperava %q", result.Original.ID, rsv.ID)
	}
	if result.Nova.ID == "" || result.Nova.ID == rsv.ID {
		t.Errorf("nova.ID deve ser novo, got %q", result.Nova.ID)
	}
	if result.Original.Name != "Maria Esquerda" {
		t.Errorf("original.Name = %q, esperava 'Maria Esquerda'", result.Original.Name)
	}
	if result.Nova.Name != "Maria Direita" {
		t.Errorf("nova.Name = %q, esperava 'Maria Direita'", result.Nova.Name)
	}
	// aPagar: esquerda=1×2500−1000=1500; direita=1×2500−0=2500; soma=4000
	if result.Original.APagar != 1500 {
		t.Errorf("original.APagar = %d, esperava 1500", result.Original.APagar)
	}
	if result.Nova.APagar != 2500 {
		t.Errorf("nova.APagar = %d, esperava 2500", result.Nova.APagar)
	}
	if result.Original.APagar+result.Nova.APagar != origAPagar {
		t.Errorf("soma aPagar = %d, esperava %d (orig)", result.Original.APagar+result.Nova.APagar, origAPagar)
	}

	// Duas reservas na lista após a divisão
	lista, err := svc.ListReservas(ctx, roles(), ev.ID)
	if err != nil {
		t.Fatalf("ListReservas pós-split: %v", err)
	}
	if len(lista) != 2 {
		t.Fatalf("esperava 2 reservas pós-split, veio %d", len(lista))
	}
}

func TestIntegration_SplitReserva_ConservationBrokenItem(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-s", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-s", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Ana",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})

	// left=1 + right=[] → soma=1 ≠ 2
	_, err := svc.SplitReserva(ctx, "uid-s", roles(), ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Name:  "Ana E",
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
			Name:  "Ana D",
			Items: []almoco.ReservaItemPayload{},
		},
	})
	expectHTTPError(t, err, 400)
}

func TestIntegration_SplitReserva_ConservationBrokenExtraCharge(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-s", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-s", roles(), ev.ID, almoco.ReservaPayload{
		Name:        "Carlos",
		Items:       []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		ExtraCharge: 500,
	})

	// 200 + 200 = 400 ≠ 500
	_, err := svc.SplitReserva(ctx, "uid-s", roles(), ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Name:        "Carlos E",
			Items:       []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			ExtraCharge: 200,
		},
		Right: almoco.SplitSide{
			Name:        "Carlos D",
			Items:       []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			ExtraCharge: 200,
		},
	})
	expectHTTPError(t, err, 400)
}

func TestIntegration_SplitReserva_ConservationBrokenPaymentByMethod(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-s", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-s", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Pedro",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	rsv, _ = svc.RegisterPayment(ctx, "uid-s", roles(), ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{
			{Method: "dinheiro", Amount: 1000},
			{Method: "square", Amount: 500},
		}})
	_ = rsv

	// dinheiro esquerda=600 + direita=0 = 600 ≠ orig 1000
	_, err := svc.SplitReserva(ctx, "uid-s", roles(), ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Name:     "Pedro E",
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			Payments: []almoco.Payment{{Method: "dinheiro", Amount: 600}},
		},
		Right: almoco.SplitSide{
			Name:     "Pedro D",
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			Payments: []almoco.Payment{{Method: "square", Amount: 500}},
		},
	})
	expectHTTPError(t, err, 400)
}

func TestIntegration_SplitReserva_EffectivenessViolation(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-s", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-s", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Julia",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})

	// Tudo para esquerda, direita com 0 → RSV-020
	_, err := svc.SplitReserva(ctx, "uid-s", roles(), ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Name:  "Julia E",
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		},
		Right: almoco.SplitSide{
			Name:  "Julia D",
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 0}},
		},
	})
	expectHTTPError(t, err, 400)
}

func TestIntegration_SplitReserva_CheckedInAtNullOriginalPreserved(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-s", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-s", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Sem Checkin",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	if rsv.CheckedInAt != nil {
		t.Fatal("reserva semeada não deve ter check-in")
	}

	result, err := svc.SplitReserva(ctx, "uid-s", roles(), ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Name:  "Sem Checkin E",
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
			Name:  "Sem Checkin D",
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva: %v", err)
	}

	// original: checkedInAt null preservado
	if result.Original.CheckedInAt != nil {
		t.Errorf("original.CheckedInAt deveria ser null, got %v", result.Original.CheckedInAt)
	}
	// nova: herda o checkedInAt da original = null (divisão estrutural não gera check-in — BR-RSV-026)
	if result.Nova.CheckedInAt != nil {
		t.Errorf("nova.CheckedInAt deveria herdar null da original, got %v", result.Nova.CheckedInAt)
	}
}

func TestIntegration_SplitReserva_CheckedInAtOriginalPreserved(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-s", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-s", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Com Checkin",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	rsv, err := svc.SetCheckin(ctx, "uid-s", roles(), ev.ID, rsv.ID)
	if err != nil {
		t.Fatalf("SetCheckin: %v", err)
	}
	origCheckedInAt := *rsv.CheckedInAt

	result, err := svc.SplitReserva(ctx, "uid-s", roles(), ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Name:  "Com Checkin E",
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
			Name:  "Com Checkin D",
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva: %v", err)
	}

	// original: checkedInAt preservado com o mesmo valor (truncado para µs — Firestore tem precisão de µs)
	if result.Original.CheckedInAt == nil {
		t.Fatal("original.CheckedInAt não deve ser null")
	}
	if !result.Original.CheckedInAt.Truncate(time.Microsecond).Equal(origCheckedInAt.Truncate(time.Microsecond)) {
		t.Errorf("original.CheckedInAt = %v, esperava %v", result.Original.CheckedInAt, origCheckedInAt)
	}
	// nova: herda o mesmo checkedInAt da original (divisão estrutural não gera check-in — BR-RSV-026)
	if result.Nova.CheckedInAt == nil {
		t.Fatal("nova.CheckedInAt deveria herdar o timestamp da original, got nil")
	}
	if !result.Nova.CheckedInAt.Truncate(time.Microsecond).Equal(origCheckedInAt.Truncate(time.Microsecond)) {
		t.Errorf("nova.CheckedInAt = %v, esperava herdar %v da original", result.Nova.CheckedInAt, origCheckedInAt)
	}
}

func TestIntegration_SplitReserva_CheckInNova_OriginalNull(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-s", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-s", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "CheckInNova Null",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	if rsv.CheckedInAt != nil {
		t.Fatal("reserva semeada não deve ter check-in")
	}

	result, err := svc.SplitReserva(ctx, "uid-s", roles(), ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Name:  "CheckInNova Null E",
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
			Name:  "CheckInNova Null D",
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		CheckInNova: true,
	})
	if err != nil {
		t.Fatalf("SplitReserva: %v", err)
	}

	// original: checkedInAt null preservado (BR-RSV-026 — original não é tocado)
	if result.Original.CheckedInAt != nil {
		t.Errorf("original.CheckedInAt deveria ser null, got %v", result.Original.CheckedInAt)
	}
	// nova: recebe checkedInAt = agora (BR-RSV-022, checkInNova=true)
	if result.Nova.CheckedInAt == nil {
		t.Error("nova.CheckedInAt deveria ser não-nulo quando checkInNova=true")
	}
}

func TestIntegration_SplitReserva_CheckInNova_OriginalCheckedIn(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-s", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-s", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "CheckInNova OrigCheckedIn",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})

	// Semear checkedInAt claramente no passado para comparação determinística.
	// SetCheckin usa time.Now() — poderia coincidir com o "now" do split se executados no mesmo µs.
	// Escreve diretamente via cliente para garantir uma hora de diferença.
	pastTime := time.Now().Add(-1 * time.Hour)
	_, err := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Doc(rsv.ID).Update(ctx, []firestore.Update{
		{Path: "checkedInAt", Value: pastTime},
	})
	if err != nil {
		t.Fatalf("seed checkedInAt: %v", err)
	}
	originalTs := pastTime.Truncate(time.Microsecond) // Firestore tem precisão de µs

	result, err := svc.SplitReserva(ctx, "uid-s", roles(), ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Name:  "OrigCheckedIn E",
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
			Name:  "OrigCheckedIn D",
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		CheckInNova: true,
	})
	if err != nil {
		t.Fatalf("SplitReserva: %v", err)
	}

	// original: checkedInAt inalterado (mesmo timestamp do passado — BR-RSV-026)
	if result.Original.CheckedInAt == nil {
		t.Fatal("original.CheckedInAt não deve ser null")
	}
	if !result.Original.CheckedInAt.Truncate(time.Microsecond).Equal(originalTs) {
		t.Errorf("original.CheckedInAt = %v, esperava %v (inalterado)", result.Original.CheckedInAt, originalTs)
	}
	// nova: recebe checkedInAt = agora (BR-RSV-022), posterior ao da original semeada 1h atrás
	if result.Nova.CheckedInAt == nil {
		t.Fatal("nova.CheckedInAt deveria ser não-nulo quando checkInNova=true")
	}
	if !result.Nova.CheckedInAt.After(*result.Original.CheckedInAt) {
		t.Errorf("nova.CheckedInAt (%v) deveria ser posterior ao da original (%v)", result.Nova.CheckedInAt, result.Original.CheckedInAt)
	}
}

func TestIntegration_SplitReserva_MeatRemainingIntocado(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-s", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-s", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Capacidade",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 4}},
	})

	evSnapPre, _ := client.Collection("eventos").Doc(ev.ID).Get(ctx)
	mrPre := evSnapPre.Data()["meatRemaining"].(float64) // deve ser 86

	_, err := svc.SplitReserva(ctx, "uid-s", roles(), ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Name:  "Cap E",
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		},
		Right: almoco.SplitSide{
			Name:  "Cap D",
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva: %v", err)
	}

	evSnapPost, _ := client.Collection("eventos").Doc(ev.ID).Get(ctx)
	mrPost := evSnapPost.Data()["meatRemaining"].(float64)
	if mrPost != mrPre {
		t.Errorf("meatRemaining mudou: era %g, ficou %g — deve ser conservado", mrPre, mrPost)
	}
}

func TestIntegration_SplitReserva_ProdutoRemainingIntocado(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-s", roles(), fullCreate(dateOffset(t, 30)))
	prod, _ := svc.CreateProduto(ctx, "uid-s", roles(), ev.ID,
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(250), Remaining: intPtr(10)})

	rsv, _ := svc.CreateReserva(ctx, "uid-s", roles(), ev.ID, almoco.ReservaPayload{
		Name:         "Produto Test",
		Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 4}},
	})
	// remaining = 10 − 4 = 6

	prodSnapPre, _ := client.Collection("eventos").Doc(ev.ID).Collection("produtos").Doc(prod.ID).Get(ctx)
	remainingPre := prodSnapPre.Data()["remaining"].(int64)

	_, err := svc.SplitReserva(ctx, "uid-s", roles(), ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Name:         "Produto E",
			Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 2}},
		},
		Right: almoco.SplitSide{
			Name:         "Produto D",
			Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 2}},
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva: %v", err)
	}

	prodSnapPost, _ := client.Collection("eventos").Doc(ev.ID).Collection("produtos").Doc(prod.ID).Get(ctx)
	remainingPost := prodSnapPost.Data()["remaining"].(int64)
	if remainingPost != remainingPre {
		t.Errorf("produto.remaining mudou: era %d, ficou %d — deve ser conservado", remainingPre, remainingPost)
	}
}

func TestIntegration_SplitReserva_ProdutoDeletedAfterOK(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-s", roles(), fullCreate(dateOffset(t, 30)))
	prod, _ := svc.CreateProduto(ctx, "uid-s", roles(), ev.ID,
		almoco.CreateProdutoPayload{Name: "Suco", Category: "bebida", Price: intPtr(300), Remaining: intPtr(5)})

	rsv, _ := svc.CreateReserva(ctx, "uid-s", roles(), ev.ID, almoco.ReservaPayload{
		Name:         "Prod Deletado",
		Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 2}},
	})

	// Deleta o produto DEPOIS de criar a reserva
	if _, err := client.Collection("eventos").Doc(ev.ID).Collection("produtos").Doc(prod.ID).Delete(ctx); err != nil {
		t.Fatalf("Delete produto: %v", err)
	}

	// Split deve prosseguir normalmente (usa snapshot da reserva, não relê doc do produto)
	_, err := svc.SplitReserva(ctx, "uid-s", roles(), ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Name:         "Prod Del E",
			Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 1}},
		},
		Right: almoco.SplitSide{
			Name:         "Prod Del D",
			Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 1}},
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva com produto deletado-depois deve ter sucesso: %v", err)
	}
}

func TestIntegration_SplitReserva_TwoAuditsCreated(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, "uid-s", roles(), fullCreate(dateOffset(t, 30)))
	rsv, _ := svc.CreateReserva(ctx, "uid-s", roles(), ev.ID, almoco.ReservaPayload{
		Name:  "Audit Test",
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})

	auditsBefore, _ := client.Collection("audit").Documents(ctx).GetAll()
	countBefore := len(auditsBefore)

	_, err := svc.SplitReserva(ctx, "uid-s", roles(), ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Name:  "Audit E",
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
			Name:  "Audit D",
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva: %v", err)
	}

	// Exatamente 2 novos audits (um por reserva — AD-002)
	auditsAfter, _ := client.Collection("audit").Documents(ctx).GetAll()
	newAudits := len(auditsAfter) - countBefore
	if newAudits != 2 {
		t.Errorf("esperava 2 novos audits, veio %d", newAudits)
	}
}
