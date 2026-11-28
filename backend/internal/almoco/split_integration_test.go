package almoco_test

// Integration tests de SplitReserva — exigem emulator Firestore em localhost:8080.
// Skip quando inalcançável (via newTestClient). Cada test limpa coleções relevantes.

import (
	"context"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

func TestIntegration_SplitReserva_HappyPath(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	// Seed evento + reserva com 2 itens adulto e 1 pagamento dinheiro=1000
	ev, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	pessoaEsquerda := seedPessoa(t, client, "Maria Esquerda")
	pessoaDireita := seedPessoa(t, client, "Maria Direita")
	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaEsquerda),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	rsv, err = svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})
	if err != nil {
		t.Fatalf("RegisterPayment: %v", err)
	}
	origAPagar := rsv.APagar // 2×2500 − 1000 = 4000

	// Nome/contato deixaram de ser texto livre por lado (P11) — o que distingue
	// os dois lados agora é a Pessoa vinculada, não um campo do payload.
	result, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}},
			PessoaID: pessoaEsquerda,
		},
		Right: almoco.SplitSide{
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			Payments: []almoco.Payment{},
			PessoaID: pessoaDireita,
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
		t.Errorf("original.Name = %q, esperava 'Maria Esquerda' (derivado da Pessoa vinculada)", result.Original.Name)
	}
	if result.Nova.Name != "Maria Direita" {
		t.Errorf("nova.Name = %q, esperava 'Maria Direita' (derivado da Pessoa vinculada)", result.Nova.Name)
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaAna := seedPessoa(t, client, "Ana")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaAna),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})

	// left=1 + right=[] → soma=1 ≠ 2
	_, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaCarlos := seedPessoa(t, client, "Carlos")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID:    rawID(pessoaCarlos),
		Items:       []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		ExtraCharge: 500,
	})

	// 200 + 200 = 400 ≠ 500
	_, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items:       []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			ExtraCharge: 200,
		},
		Right: almoco.SplitSide{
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaPedro := seedPessoa(t, client, "Pedro")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaPedro),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	rsv, _ = svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{
			{Method: "dinheiro", Amount: 1000},
			{Method: "square", Amount: 500},
		}})
	_ = rsv

	// dinheiro esquerda=600 + direita=0 = 600 ≠ orig 1000
	_, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			Payments: []almoco.Payment{{Method: "dinheiro", Amount: 600}},
		},
		Right: almoco.SplitSide{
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaJulia := seedPessoa(t, client, "Julia")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaJulia),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})

	// Tudo para esquerda, direita com 0 → RSV-020
	_, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		},
		Right: almoco.SplitSide{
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaSemCheckin := seedPessoa(t, client, "Sem Checkin")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaSemCheckin),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	if rsv.CheckedInAt != nil {
		t.Fatal("reserva semeada não deve ter check-in")
	}

	result, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaComCheckin := seedPessoa(t, client, "Com Checkin")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaComCheckin),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	rsv, err := svc.SetCheckin(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID)
	if err != nil {
		t.Fatalf("SetCheckin: %v", err)
	}
	origCheckedInAt := *rsv.CheckedInAt

	result, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaCheckInNovaNull := seedPessoa(t, client, "CheckInNova Null")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaCheckInNovaNull),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	if rsv.CheckedInAt != nil {
		t.Fatal("reserva semeada não deve ter check-in")
	}

	result, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaCheckInNovaOrig := seedPessoa(t, client, "CheckInNova OrigCheckedIn")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaCheckInNovaOrig),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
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

	result, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaCapacidade := seedPessoa(t, client, "Capacidade")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaCapacidade),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 4}},
	})

	evSnapPre, _ := client.Collection("eventos").Doc(ev.ID).Get(ctx)
	mrPre := evSnapPre.Data()["meatRemaining"].(float64) // deve ser 86

	_, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		},
		Right: almoco.SplitSide{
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	prod, _ := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID,
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(250), Remaining: intPtr(10)})

	pessoaProdutoTest := seedPessoa(t, client, "Produto Test")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID:     rawID(pessoaProdutoTest),
		Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 4}},
	})
	// remaining = 10 − 4 = 6

	prodSnapPre, _ := client.Collection("eventos").Doc(ev.ID).Collection("produtos").Doc(prod.ID).Get(ctx)
	remainingPre := prodSnapPre.Data()["remaining"].(int64)

	_, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 2}},
		},
		Right: almoco.SplitSide{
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	prod, _ := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID,
		almoco.CreateProdutoPayload{Name: "Suco", Category: "bebida", Price: intPtr(300), Remaining: intPtr(5)})

	pessoaProdDeletado := seedPessoa(t, client, "Prod Deletado")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID:     rawID(pessoaProdDeletado),
		Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 2}},
	})

	// Deleta o produto DEPOIS de criar a reserva
	if _, err := client.Collection("eventos").Doc(ev.ID).Collection("produtos").Doc(prod.ID).Delete(ctx); err != nil {
		t.Fatalf("Delete produto: %v", err)
	}

	// Split deve prosseguir normalmente (usa snapshot da reserva, não relê doc do produto)
	_, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 1}},
		},
		Right: almoco.SplitSide{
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaAuditTest := seedPessoa(t, client, "Audit Test")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaAuditTest),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})

	auditsBefore, _ := client.Collection("audit").Documents(ctx).GetAll()
	countBefore := len(auditsBefore)

	_, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-s", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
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

// TestIntegration_SplitReserva_PessoaId_AmbosLadosValidos verifica que cada
// lado (esquerdo/original e direito/nova) pode vincular uma Pessoa própria,
// e que ambos os vínculos são persistidos nos respectivos docs.
func TestIntegration_SplitReserva_PessoaId_AmbosLadosValidos(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-spid", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	leftPessoaID := seedPessoa(t, client, "Pessoa Esquerda")
	rightPessoaID := seedPessoa(t, client, "Pessoa Direita")
	pessoaOriginal := seedPessoa(t, client, "Original")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-spid", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaOriginal),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})

	result, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-spid", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: leftPessoaID,
		},
		Right: almoco.SplitSide{
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: rightPessoaID,
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva: %v", err)
	}
	if result.Original.PessoaID != leftPessoaID {
		t.Errorf("original.PessoaID = %q, esperava %q", result.Original.PessoaID, leftPessoaID)
	}
	if result.Nova.PessoaID != rightPessoaID {
		t.Errorf("nova.PessoaID = %q, esperava %q", result.Nova.PessoaID, rightPessoaID)
	}

	leftSnap, _ := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Doc(result.Original.ID).Get(ctx)
	if leftSnap.Data()["pessoaId"] != leftPessoaID {
		t.Errorf("persisted left pessoaId = %v, esperava %s", leftSnap.Data()["pessoaId"], leftPessoaID)
	}
	rightSnap, _ := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Doc(result.Nova.ID).Get(ctx)
	if rightSnap.Data()["pessoaId"] != rightPessoaID {
		t.Errorf("persisted right pessoaId = %v, esperava %s", rightSnap.Data()["pessoaId"], rightPessoaID)
	}
}

// TestIntegration_SplitReserva_PessoaId_InexistenteUmLado_400NenhumEscrito
// garante que um pessoaId inexistente em qualquer um dos lados aborta a
// transação inteira — nenhum dos dois docs é escrito.
func TestIntegration_SplitReserva_PessoaId_InexistenteUmLado_400NenhumEscrito(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-spid404", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaOriginal := seedPessoa(t, client, "Original")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-spid404", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaOriginal),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})

	_, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-spid404", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: "nao-existe",
		},
	})
	expectHTTPError(t, err, 400)

	// A reserva original permanece intocada (nenhum tx.Set/tx.Create commitou).
	lista, err := svc.ListReservas(ctx, roles(), ev.ID)
	if err != nil {
		t.Fatalf("ListReservas: %v", err)
	}
	if len(lista) != 1 {
		t.Fatalf("esperava 1 reserva (só a original, split abortado), veio %d", len(lista))
	}
	if lista[0].Name != "Original" {
		t.Errorf("nome = %q, esperava 'Original' (não sobrescrito pelo split abortado)", lista[0].Name)
	}
}

// TestIntegration_SplitReserva_PessoaId_Tombstoned_ResolveParaCanonica garante
// que SplitReserva RESOLVE um lado apontando para Pessoa mesclada, em vez de
// rejeitar (P11, Architect §Abordagem 5, revoga D16 SÓ para o split). Diverge
// deliberadamente de CreateReserva, que continua rejeitando tombstone (D16
// intacta lá — o id vem de um picker que acabou de buscar, tombstone ali é
// sinal de corrida; na divisão o id vem pré-preenchido da reserva original,
// então rejeitar viraria beco sem saída). Esta era
// TestIntegration_SplitReserva_PessoaId_Tombstoned_400NenhumEscrito antes da
// P11 — o nome e a asserção mudaram porque o comportamento mudou.
func TestIntegration_SplitReserva_PessoaId_Tombstoned_ResolveParaCanonica(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-spidts", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaOriginal := seedPessoa(t, client, "Original")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-spidts", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaOriginal),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	canonicaID := seedPessoa(t, client, "Canônica")
	tombstoneID := seedPessoa(t, client, "Mesclada Fantasma")
	if _, err := client.Collection("pessoas").Doc(tombstoneID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: canonicaID},
	}); err != nil {
		t.Fatalf("tombstoning pessoa: %v", err)
	}

	result, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-spidts", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: tombstoneID,
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva com pessoaId tombstoned deveria RESOLVER para a canônica, não rejeitar: %v", err)
	}
	if result.Nova.PessoaID != canonicaID {
		t.Errorf("nova.PessoaID = %q, esperava a canônica %q", result.Nova.PessoaID, canonicaID)
	}
}

// TestIntegration_SplitReserva_PessoaId_AusenteNosDoisLadosHerdaOriginal (P11)
// substitui o antigo AusenteFicaVazioNosDoisLados: com vínculo obrigatório,
// quando os dois lados omitem pessoaId, os dois HERDAM o pessoaId da reserva
// original — nunca fica vazio, porque a original já é obrigatoriamente
// vinculada (Q3 do Analyst, Architect §Abordagem 5).
func TestIntegration_SplitReserva_PessoaId_AusenteNosDoisLadosHerdaOriginal(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-spidvazio", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaOriginal := seedPessoa(t, client, "Original")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-spidvazio", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaOriginal),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})

	result, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-spidvazio", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			// PessoaID ausente: herda o da original (P11)
		},
		Right: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			// PessoaID ausente: herda o da original (P11)
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva: %v", err)
	}
	if result.Original.PessoaID != pessoaOriginal {
		t.Errorf("original.PessoaID = %q, esperava herdar %q da reserva original", result.Original.PessoaID, pessoaOriginal)
	}
	if result.Nova.PessoaID != pessoaOriginal {
		t.Errorf("nova.PessoaID = %q, esperava herdar %q da reserva original", result.Nova.PessoaID, pessoaOriginal)
	}
}

// TestIntegration_SplitReserva_PessoaId_AmbosLadosHerdamOriginal_SemConflito409
// garante que D6 (409 dispensável por pessoaId duplicado) NÃO se aplica à
// divisão: os dois lados podem herdar o mesmo pessoaId da original sem
// checagem de unicidade (mesmo padrão de nome/contato duplicado, BR-ALM-RSV-022).
// Gate da BR-ALM-RSV-028 (P8): a divisão ACEITA pessoaId idêntico nos dois
// lados. Não é lacuna da checagem de duplicidade que o CreateReserva faz — é
// o caminho padrão do formulário, que pré-preenche os dois lados com o
// pessoaId da original. Se este teste quebrar porque alguém "consertou" a
// assimetria lendo só o caminho de criação, a mudança é que está errada.
func TestIntegration_SplitReserva_PessoaId_AmbosLadosHerdamOriginal_SemConflito409(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-spidherda", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaID := seedPessoa(t, client, "Pessoa Herdada")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-spidherda", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		PessoaID: rawID(pessoaID),
	})

	// Operador não toca em nenhum dos dois pickers: ambos os lados herdam o
	// mesmo pessoaId do original — deve ser aceito sem 409.
	result, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-spidherda", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: pessoaID,
		},
		Right: almoco.SplitSide{
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: pessoaID,
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva com pessoaId igual nos dois lados não deveria falhar: %v", err)
	}
	if result.Original.PessoaID != pessoaID || result.Nova.PessoaID != pessoaID {
		t.Errorf("esperava pessoaId=%q nos dois lados, veio original=%q nova=%q", pessoaID, result.Original.PessoaID, result.Nova.PessoaID)
	}
}

// TestIntegration_SplitReserva_PessoaId_AusenteHerdaOriginal_NaoDesvincula
// (P11) substitui o antigo PayloadAutoritativoDesvinculaLadoEsquerdo — a
// premissa daquele teste (payload ausente = desvínculo, sem fallback
// server-side) é exatamente o que esta mordida inverte. Com vínculo
// obrigatório, o lado esquerdo que omite pessoaId HERDA o da reserva
// original — nunca desvincula (Q3 do Analyst, Architect §Abordagem 5). É a
// herança que torna a divisão segura: a tela pré-preenche os dois lados com
// o pessoaId da original, e o operador não precisa reafirmá-lo para não
// perder o vínculo.
func TestIntegration_SplitReserva_PessoaId_AusenteHerdaOriginal_NaoDesvincula(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-spiddesvincula", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaID := seedPessoa(t, client, "Pessoa Original")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-spiddesvincula", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		PessoaID: rawID(pessoaID),
	})

	result, err := svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-spiddesvincula", Roles: roles()}, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			// PessoaID ausente: herda o da original (P11) — nunca desvincula
		},
		Right: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva: %v", err)
	}
	if result.Original.PessoaID != pessoaID {
		t.Errorf("original.PessoaID = %q, esperava herdar %q da reserva original (P11 nunca desvincula)", result.Original.PessoaID, pessoaID)
	}
}

// Anotação por lado é autoritativa (D3): "a" no esquerdo e "" no direito são gravados como
// enviados, sem herança no servidor — mesmo a original tendo texto.
func TestIntegration_SplitReserva_AnotacaoAutoritativaPorLado(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-s-anot", Roles: roles()}

	ev, err := svc.CreateEvento(ctx, pr, fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	pessoaEsq := seedPessoa(t, client, "Ana Esquerda")
	pessoaDir := seedPessoa(t, client, "Ana Direita")
	rsv, err := svc.CreateReserva(ctx, pr, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaEsq),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		Anotacao: "texto da original",
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	result, err := svc.SplitReserva(ctx, pr, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			Payments: []almoco.Payment{},
			PessoaID: pessoaEsq,
			Anotacao: "a",
		},
		Right: almoco.SplitSide{
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			Payments: []almoco.Payment{},
			PessoaID: pessoaDir,
			Anotacao: "",
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva: %v", err)
	}
	if result.Original.Anotacao != "a" || result.Nova.Anotacao != "" {
		t.Errorf("resposta: original=%q nova=%q", result.Original.Anotacao, result.Nova.Anotacao)
	}
	lista, err := svc.ListReservas(ctx, roles(), ev.ID)
	if err != nil {
		t.Fatalf("ListReservas: %v", err)
	}
	for _, r := range lista {
		want := ""
		if r.ID == rsv.ID {
			want = "a"
		}
		if r.Anotacao != want {
			t.Errorf("reserva %s: anotacao persistida = %q, esperava %q", r.ID, r.Anotacao, want)
		}
	}
}
