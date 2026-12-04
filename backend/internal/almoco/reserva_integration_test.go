package almoco_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/carga"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Integration tests de reserva — exigem emulator Firestore em localhost:8080.
// Skip quando inalcançável (via newTestClient). Cada test limpa coleções relevantes.

// rawID converte um id de string para o json.RawMessage que ReservaPayload.PessoaID
// espera (AD-003, semântica de três estados) — usado em literais de teste em todo
// o pacote almoco_test (inclusive split_integration_test.go).
func rawID(id string) json.RawMessage { return json.RawMessage(`"` + id + `"`) }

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

	ev, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-r", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}

	// adulto q=2 + infantil q=1 → delta=2.5; meatRemaining = 90 − 2.5 = 87.5
	pessoaID := seedPessoa(t, client, "Maria")
	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-r", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaID),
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

	ev, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-wi", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}

	pessoaWalkIn := seedPessoa(t, client, "Joana Walk-in")
	walkIn, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-wi", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaWalkIn),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		WalkIn:   true,
	})
	if err != nil {
		t.Fatalf("CreateReserva walk-in: %v", err)
	}
	if walkIn.CheckedInAt == nil {
		t.Fatal("walk-in deveria nascer presente (checkedInAt != nil)")
	}

	// Controle: criação normal (sem WalkIn) nasce não-presente.
	pessoaNormal := seedPessoa(t, client, "Carlos Normal")
	normal, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-wi", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaNormal),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-ru", Roles: roles()}, fullCreate(dateOffset(t, 30)))

	pessoaPedro := seedPessoa(t, client, "Pedro")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-ru", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaPedro),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	// meatRemaining = 88

	// PATCH: adulto quantidade 2→4 (delta +2). pessoaId ausente = no-op, preserva o vínculo.
	updated, err := svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-ru", Roles: roles()}, ev.ID, rsv.ID, almoco.ReservaPayload{
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 4}},
	})
	if err != nil {
		t.Fatalf("UpdateReserva: %v", err)
	}
	if updated.Name != "Pedro" {
		t.Errorf("name = %q, esperava 'Pedro' (derivado da Pessoa vinculada)", updated.Name)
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rd", Roles: roles()}, fullCreate(dateOffset(t, 30)))

	pessoaAna := seedPessoa(t, client, "Ana")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rd", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaAna),
		Items:    []almoco.ReservaItemPayload{{Type: "vegana", Categoria: "adulto", Quantidade: 3}},
	})
	// veganRemaining = 10 − 3 = 7

	delRes, err := svc.DeleteReserva(ctx, pessoas.Principal{PessoaID: "uid-rd", Roles: roles()}, ev.ID, rsv.ID)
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rpd", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	prod, _ := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-rpd", Roles: roles()}, ev.ID,
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(250), Remaining: intPtr(5)})

	// Cria reserva com produto (qty=2) → remaining=3
	pessoaCarlos := seedPessoa(t, client, "Carlos")
	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rpd", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID:     rawID(pessoaCarlos),
		Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	// Deleta o produto (simula "deletado depois")
	if _, err := svc.DeleteProduto(ctx, pessoas.Principal{PessoaID: "uid-rpd", Roles: roles()}, ev.ID, prod.ID); err != nil {
		t.Fatalf("DeleteProduto: %v", err)
	}

	// Cancela a reserva → pula restauração do produto inexistente; deve ser 200
	if _, err := svc.DeleteReserva(ctx, pessoas.Principal{PessoaID: "uid-rpd", Roles: roles()}, ev.ID, rsv.ID); err != nil {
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-r3w1a", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaPaula := seedPessoa(t, client, "Paula")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-r3w1a", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaPaula),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})

	// PATCH com produtoId NOVO inexistente → 404 (nunca dispensado por force — R3-W1)
	_, err := svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-r3w1a", Roles: roles()}, ev.ID, rsv.ID, almoco.ReservaPayload{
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-r3w1b", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	prod, _ := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-r3w1b", Roles: roles()}, ev.ID,
		almoco.CreateProdutoPayload{Name: "Suco", Category: "bebida", Price: intPtr(300), Remaining: intPtr(5)})

	pessoaLucia := seedPessoa(t, client, "Lúcia")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-r3w1b", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID:     rawID(pessoaLucia),
		Items:        []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod.ID, Quantity: 2}},
	})

	// Deleta o produto (deletado-depois)
	if _, err := svc.DeleteProduto(ctx, pessoas.Principal{PessoaID: "uid-r3w1b", Roles: roles()}, ev.ID, prod.ID); err != nil {
		t.Fatalf("DeleteProduto: %v", err)
	}

	// PATCH removendo o produto deletado do conjunto (só-antigo, Δ<0) → 200, pula restauração
	_, err := svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-r3w1b", Roles: roles()}, ev.ID, rsv.ID, almoco.ReservaPayload{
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

	pessoaMarta := seedPessoa(t, client, "Marta")
	_, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rgce", Roles: roles()}, eventoID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaMarta),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	expectHTTPError(t, err, 409)
}

// TestIntegration_Reserva_Gate_NomeDuplicado (checagem de duplicidade por
// nome/contato) foi REMOVIDO nesta mordida (P11): a checagem por nome/contato
// deixou de existir — superada pela checagem por pessoaId, já coberta por
// TestIntegration_Reserva_PessoaId_DuplicadoNoEvento_409SemForce_CriaComForce
// e por split_pessoa_obrigatoria/reserva_pessoa_obrigatoria (Passo 19/20).

func TestIntegration_Reserva_Force_PratoNegativoEProdutoPiso(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	// meatRemaining=1, produto remaining=1
	eventoID := seedEventoOpen(t, client, 1, 0)
	prod, _ := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-rf", Roles: roles()}, eventoID,
		almoco.CreateProdutoPayload{Name: "Pudim", Category: "sobremesa", Price: intPtr(400), Remaining: intPtr(1)})

	// force=true: adulto quantidade=3 > meatRemaining=1 (prato vai negativo); qty=2 > remaining=1 (piso 0, Opção C)
	pessoaRoberto := seedPessoa(t, client, "Roberto")
	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rf", Roles: roles()}, eventoID, almoco.ReservaPayload{
		PessoaID:     rawID(pessoaRoberto),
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rfd", Roles: roles()}, fullCreate(dateOffset(t, 30)))

	pessoaLuisa := seedPessoa(t, client, "Luisa")
	_, _ = svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rfd", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaLuisa),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	// Mesma pessoaId + force=true → 200 (duplicidade dispensada)
	_, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rfd", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaLuisa),
		Items:    []almoco.ReservaItemPayload{{Type: "simples", Categoria: "adulto", Quantidade: 1}},
		Force:    true,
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-ril", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	prod, _ := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-ril", Roles: roles()}, ev.ID,
		almoco.CreateProdutoPayload{Name: "Água", Category: "bebida", Price: intPtr(150), Remaining: intPtr(-1)})

	pessoaSandra := seedPessoa(t, client, "Sandra")
	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-ril", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID:     rawID(pessoaSandra),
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
	if _, err := svc.DeleteReserva(ctx, pessoas.Principal{PessoaID: "uid-ril", Roles: roles()}, ev.ID, rsv.ID); err != nil {
		t.Fatalf("DeleteReserva: %v", err)
	}
	prodSnap2, _ := client.Collection("eventos").Doc(ev.ID).Collection("produtos").Doc(prod.ID).Get(ctx)
	if rem2 := int(prodSnap2.Data()["remaining"].(int64)); rem2 != -1 {
		t.Errorf("remaining = %d após cancel, esperava -1", rem2)
	}
}

// --- Integration tests de pagamento, check-in e remoção com check-in (RSV-015 revogada) ---

func TestIntegration_RegisterPayment_AppendsMudaAPagar(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-pay", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	pessoaPagadora := seedPessoa(t, client, "Pagadora")
	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-pay", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaPagadora),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	// aPagar inicial: 1×2500 = 2500
	if rsv.APagar != 2500 {
		t.Fatalf("aPagar inicial = %d, esperava 2500", rsv.APagar)
	}

	// Registra pagamento parcial de $10.00
	updated, err := svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-pay", Roles: roles()}, ev.ID, rsv.ID,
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
	updated2, err := svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-pay", Roles: roles()}, ev.ID, rsv.ID,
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-payex", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaDoadora := seedPessoa(t, client, "Doadora")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-payex", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaDoadora),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	// aPagar = 2500; paga 5000 → aPagar fica -2500 (doação implícita, RSV-010)
	updated, err := svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-payex", Roles: roles()}, ev.ID, rsv.ID,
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-ci", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaCheckinner := seedPessoa(t, client, "Check-inner")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-ci", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaCheckinner),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	if rsv.CheckedInAt != nil {
		t.Fatal("checkedInAt deveria ser nil antes do check-in")
	}

	updated, err := svc.SetCheckin(ctx, pessoas.Principal{PessoaID: "uid-ci", Roles: roles()}, ev.ID, rsv.ID)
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

// TestIntegration_SetCheckinEm_PassaAposDefinirPoliticaDeData é a metade
// positiva do Passo 9 (Architect.md §D4, R2-F8): DefinirPoliticaDeData com um
// token de destino válido marca s.cargaAutorizada, e a MESMA chamada que
// falhava com 409 em client nil passa a gravar checkedInAt no instante
// explícito fornecido (meio-dia de Toronto da data do evento, na prática —
// aqui só o valor bruto passado, a conversão de fuso é responsabilidade do
// orquestrador, não deste método).
func TestIntegration_SetCheckinEm_PassaAposDefinirPoliticaDeData(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")

	auth, err := abrirAutorizacaoDeTeste(t)
	if err != nil {
		t.Fatalf("carga.Abrir: %v", err)
	}

	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-ci-em", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaCheckinner := seedPessoa(t, client, "Check-inner (carga)")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-ci-em", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaCheckinner),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})

	// Instala a política DEPOIS de criar evento/reserva — s.cargaAutorizada
	// só passa a valer a partir desta chamada.
	svc.DefinirPoliticaDeData(auth, carga.Politica{})

	quando := time.Date(2026, 5, 31, 12, 0, 0, 0, time.UTC)
	updated, err := svc.SetCheckinEm(ctx, pessoas.Principal{PessoaID: "uid-ci-em", Roles: roles()}, ev.ID, rsv.ID, quando)
	if err != nil {
		t.Fatalf("SetCheckinEm após DefinirPoliticaDeData deveria passar: %v", err)
	}
	if updated.CheckedInAt == nil || !updated.CheckedInAt.Equal(quando) {
		t.Fatalf("checkedInAt = %v, esperava %v", updated.CheckedInAt, quando)
	}
}

func TestIntegration_UnsetCheckin_LimpaCheckedInAt(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-uci", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaUndoer := seedPessoa(t, client, "Undoer")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-uci", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaUndoer),
		Items:    []almoco.ReservaItemPayload{{Type: "simples", Categoria: "adulto", Quantidade: 1}},
	})

	// Faz check-in
	if _, err := svc.SetCheckin(ctx, pessoas.Principal{PessoaID: "uid-uci", Roles: roles()}, ev.ID, rsv.ID); err != nil {
		t.Fatalf("SetCheckin: %v", err)
	}

	// Desfaz check-in
	undone, err := svc.UnsetCheckin(ctx, pessoas.Principal{PessoaID: "uid-uci", Roles: roles()}, ev.ID, rsv.ID)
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

// RSV-015 (409 por check-in) foi REVOGADA (lancamento-almoco D4, AD-080): remover com
// check-in agora é 200 e restaura capacidade. A intenção do teste original (a regra de
// check-in no delete) passou a afirmar o comportamento novo.
func TestIntegration_DeleteReserva_RSV015_CheckInPermiteRemocao(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rsv15", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaConfirmado := seedPessoa(t, client, "Confirmado")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rsv15", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaConfirmado),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})

	// Faz check-in
	if _, err := svc.SetCheckin(ctx, pessoas.Principal{PessoaID: "uid-rsv15", Roles: roles()}, ev.ID, rsv.ID); err != nil {
		t.Fatalf("SetCheckin: %v", err)
	}

	meatAntes := readMeatRemaining(t, client, ev.ID)

	// Remover com check-in → 200 (antes 409) e a capacidade volta
	if _, err := svc.DeleteReserva(ctx, pessoas.Principal{PessoaID: "uid-rsv15", Roles: roles()}, ev.ID, rsv.ID); err != nil {
		t.Fatalf("DeleteReserva com check-in deveria ser permitido: %v", err)
	}
	if got := readMeatRemaining(t, client, ev.ID); got != meatAntes+1 {
		t.Errorf("meatRemaining = %v, esperava %v (restaurado)", got, meatAntes+1)
	}
}

func readMeatRemaining(t *testing.T, client *firestore.Client, eventoID string) float64 {
	t.Helper()
	snap, err := client.Collection("eventos").Doc(eventoID).Get(context.Background())
	if err != nil {
		t.Fatalf("get evento: %v", err)
	}
	switch v := snap.Data()["meatRemaining"].(type) {
	case float64:
		return v
	case int64:
		return float64(v)
	}
	t.Fatalf("meatRemaining com tipo inesperado: %T", snap.Data()["meatRemaining"])
	return 0
}

func TestIntegration_RegisterPayment_APagarZeroAceitaPagamento(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-pz", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaQuitada := seedPessoa(t, client, "Quitada")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-pz", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaQuitada),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	// aPagar = 2500; quita exatamente
	paid, err := svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-pz", Roles: roles()}, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 2500}}})
	if err != nil {
		t.Fatalf("RegisterPayment quitação: %v", err)
	}
	if paid.APagar != 0 {
		t.Fatalf("aPagar após quitação = %d, esperava 0", paid.APagar)
	}
	// Com aPagar=0, novo pagamento ainda é aceito (excesso → doação, RSV-010)
	extra, err := svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-pz", Roles: roles()}, ev.ID, rsv.ID,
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-enc", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaEncadeada := seedPessoa(t, client, "Encadeada")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-enc", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaEncadeada),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})

	// Check-in
	if _, err := svc.SetCheckin(ctx, pessoas.Principal{PessoaID: "uid-enc", Roles: roles()}, ev.ID, rsv.ID); err != nil {
		t.Fatalf("SetCheckin: %v", err)
	}
	// Pagamento enquanto com check-in
	paid, err := svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-enc", Roles: roles()}, ev.ID, rsv.ID,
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
	undone, err := svc.UnsetCheckin(ctx, pessoas.Principal{PessoaID: "uid-enc", Roles: roles()}, ev.ID, rsv.ID)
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-tk", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	// Reserva 100% takeout (sem dine-in)
	pessoaTakeout := seedPessoa(t, client, "Só Takeout")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-tk", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaTakeout),
		Items: []almoco.ReservaItemPayload{
			{Type: "tradicional", Categoria: "pote", Quantidade: 2},
			{Type: "vegana", Categoria: "takeout-completo", Quantidade: 1},
		},
	})
	// Check-in de reserva takeout deve funcionar igual (sem restrição de categoria)
	updated, err := svc.SetCheckin(ctx, pessoas.Principal{PessoaID: "uid-tk", Roles: roles()}, ev.ID, rsv.ID)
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-ciaud", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaAuditada := seedPessoa(t, client, "Auditada")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-ciaud", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaAuditada),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})

	// Audit baseline após criação (1 entrada de criação)
	baseSnaps, _ := client.Collection("audit").Documents(ctx).GetAll()
	base := len(baseSnaps)

	if _, err := svc.SetCheckin(ctx, pessoas.Principal{PessoaID: "uid-ciaud", Roles: roles()}, ev.ID, rsv.ID); err != nil {
		t.Fatalf("SetCheckin: %v", err)
	}
	if _, err := svc.UnsetCheckin(ctx, pessoas.Principal{PessoaID: "uid-ciaud", Roles: roles()}, ev.ID, rsv.ID); err != nil {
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
	prod, _ := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-rvad", Roles: roles()}, eventoID,
		almoco.CreateProdutoPayload{Name: "Pudim", Category: "sobremesa", Price: intPtr(400), Remaining: intPtr(1)})

	// force: qty=3 > remaining=1 → piso em 0 (Opção C)
	pessoaFernanda := seedPessoa(t, client, "Fernanda")
	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rvad", Roles: roles()}, eventoID, almoco.ReservaPayload{
		PessoaID:     rawID(pessoaFernanda),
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
	if _, err := svc.DeleteReserva(ctx, pessoas.Principal{PessoaID: "uid-rvad", Roles: roles()}, eventoID, rsv.ID); err != nil {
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rvk", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaRevogavel := seedPessoa(t, client, "Revogável")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rvk", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaRevogavel),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	// aPagar inicial = 2500; registra 2 pagamentos
	r1, _ := svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-rvk", Roles: roles()}, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})
	_, _ = svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-rvk", Roles: roles()}, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "square", Amount: 500}}})
	_ = r1

	// Estado após 2 pagamentos: payments = [{dinheiro,1000}, {square,500}]; aPagar = 1000
	// Revoga index 0 (dinheiro, 1000)
	baseAuditSnaps, _ := client.Collection("audit").Documents(ctx).GetAll()
	baseAudit := len(baseAuditSnaps)

	updated, err := svc.RevokePayment(ctx, pessoas.Principal{PessoaID: "uid-rvk", Roles: roles()}, ev.ID, rsv.ID, 0,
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rvk409a", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaConflitoA := seedPessoa(t, client, "Conflito A")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rvk409a", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaConflitoA),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	_, _ = svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-rvk409a", Roles: roles()}, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	// Envia Expected errado (square em vez de dinheiro) → 409
	_, err := svc.RevokePayment(ctx, pessoas.Principal{PessoaID: "uid-rvk409a", Roles: roles()}, ev.ID, rsv.ID, 0,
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rvk409b", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaConflitoB := seedPessoa(t, client, "Conflito B")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rvk409b", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaConflitoB),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	// 2 pagamentos idênticos: dinheiro 1000 + dinheiro 1000
	_, _ = svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-rvk409b", Roles: roles()}, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{
			{Method: "dinheiro", Amount: 1000},
			{Method: "dinheiro", Amount: 1000},
		}})

	// Envia expectedCount=1 mas há 2 no array → 409 (contagem divergente)
	_, err := svc.RevokePayment(ctx, pessoas.Principal{PessoaID: "uid-rvk409b", Roles: roles()}, ev.ID, rsv.ID, 0,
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rvk409c", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaConflitoC := seedPessoa(t, client, "Conflito C")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rvk409c", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaConflitoC),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	_, _ = svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-rvk409c", Roles: roles()}, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	// index=5 fora de range (só há 1 pagamento) → 409
	_, err := svc.RevokePayment(ctx, pessoas.Principal{PessoaID: "uid-rvk409c", Roles: roles()}, ev.ID, rsv.ID, 5,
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rvk409d", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaConflitoD := seedPessoa(t, client, "Conflito D")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rvk409d", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaConflitoD),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	_, _ = svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-rvk409d", Roles: roles()}, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	// index=-1 → guard index<0 → 409
	_, err := svc.RevokePayment(ctx, pessoas.Principal{PessoaID: "uid-rvk409d", Roles: roles()}, ev.ID, rsv.ID, -1,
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-edt", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaEditavel := seedPessoa(t, client, "Editável")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-edt", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaEditavel),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	// aPagar inicial = 2500; registra 1 pagamento (dinheiro, 1000)
	_, _ = svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-edt", Roles: roles()}, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	baseAuditSnaps, _ := client.Collection("audit").Documents(ctx).GetAll()
	baseAudit := len(baseAuditSnaps)

	// Edita para square, 2000
	updated, err := svc.EditPayment(ctx, pessoas.Principal{PessoaID: "uid-edt", Roles: roles()}, ev.ID, rsv.ID, 0,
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-edt409", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaConflitoEdit := seedPessoa(t, client, "Conflito Edit")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-edt409", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaConflitoEdit),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	_, _ = svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-edt409", Roles: roles()}, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	// Envia expected errado (square 999 em vez de dinheiro 1000) → 409
	_, err := svc.EditPayment(ctx, pessoas.Principal{PessoaID: "uid-edt409", Roles: roles()}, ev.ID, rsv.ID, 0,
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-edt409c", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaConflitoEditC := seedPessoa(t, client, "Conflito Edit C")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-edt409c", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaConflitoEditC),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	_, _ = svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-edt409c", Roles: roles()}, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	// index=5 fora de range (só há 1 pagamento) → 409
	_, err := svc.EditPayment(ctx, pessoas.Principal{PessoaID: "uid-edt409c", Roles: roles()}, ev.ID, rsv.ID, 5,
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-edt409d", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaConflitoEditD := seedPessoa(t, client, "Conflito Edit D")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-edt409d", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaConflitoEditD),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	_, _ = svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-edt409d", Roles: roles()}, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	// index=-1 → guard index<0 → 409
	_, err := svc.EditPayment(ctx, pessoas.Principal{PessoaID: "uid-edt409d", Roles: roles()}, ev.ID, rsv.ID, -1,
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

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rvkvazio", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaVazio := seedPessoa(t, client, "Vazio")
	rsv, _ := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rvkvazio", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaVazio),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	// Registra 1 pagamento dinheiro 1000 → aPagar = 2500 - 1000 = 1500
	_, _ = svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-rvkvazio", Roles: roles()}, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 1000}}})

	// Revoga o único pagamento → payments vazio, aPagar volta ao total
	updated, err := svc.RevokePayment(ctx, pessoas.Principal{PessoaID: "uid-rvkvazio", Roles: roles()}, ev.ID, rsv.ID, 0,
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

// seedPessoa cria uma Pessoa direto no emulador (espelha
// atendimento/agendamento_integration_test.go:~354-362) — basta o doc existir
// para o tx.Get de validação do almoco passar.
func seedPessoa(t *testing.T, client *firestore.Client, name string) string {
	t.Helper()
	ctx := context.Background()
	pref := client.Collection("pessoas").NewDoc()
	if _, err := pref.Set(ctx, map[string]interface{}{
		"name":     name,
		"nameFold": strings.ToLower(name),
		"contact":  "",
		"phoneKey": "",
	}); err != nil {
		t.Fatalf("seed pessoa: %v", err)
	}
	return pref.ID
}

// TestIntegration_Reserva_PessoaId_ValidoLinka verifica o vínculo com o catálogo
// (catalogo-pessoas-almoco): pessoaId de uma Pessoa existente é gravado no doc e
// retornado.
func TestIntegration_Reserva_PessoaId_ValidoLinka(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rpid", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaID := seedPessoa(t, client, "Maria Catálogo")

	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rpid", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaID),
	})
	if err != nil {
		t.Fatalf("CreateReserva com pessoaId válido: %v", err)
	}
	if rsv.PessoaID != pessoaID {
		t.Errorf("PessoaID = %q, esperava %q", rsv.PessoaID, pessoaID)
	}
	snap, err := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Doc(rsv.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva: %v", err)
	}
	if snap.Data()["pessoaId"] != pessoaID {
		t.Errorf("persisted pessoaId = %v, esperava %s", snap.Data()["pessoaId"], pessoaID)
	}
}

// TestIntegration_Reserva_PessoaId_InexistenteRetorna400 garante que um pessoaId
// que não existe no catálogo é rejeitado (400) antes de gravar a reserva.
func TestIntegration_Reserva_PessoaId_InexistenteRetorna400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rpid404", Roles: roles()}, fullCreate(dateOffset(t, 30)))

	_, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rpid404", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID("nao-existe"),
	})
	expectHTTPError(t, err, 400)

	snaps, err := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar reservas: %v", err)
	}
	if len(snaps) != 0 {
		t.Errorf("esperava 0 reservas após 400, veio %d", len(snaps))
	}
}

// TestIntegration_Reserva_PessoaId_Tombstoned_Retorna400 garante que CreateReserva
// rejeita vínculo com uma Pessoa mesclada (mergedInto preenchido), mesmo o doc
// existindo — D16/R2-B1: sem isso o tombstone não segura nada, uma aba velha
// ainda consegue criar referência para o registro morto.
func TestIntegration_Reserva_PessoaId_Tombstoned_Retorna400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rpidts", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaID := seedPessoa(t, client, "Mesclada Fantasma")
	if _, err := client.Collection("pessoas").Doc(pessoaID).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: "pessoa-canonica-x"},
	}); err != nil {
		t.Fatalf("tombstoning pessoa: %v", err)
	}

	_, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rpidts", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaID),
	})
	expectHTTPError(t, err, 400)

	snaps, err := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar reservas: %v", err)
	}
	if len(snaps) != 0 {
		t.Errorf("esperava 0 reservas após 400, veio %d", len(snaps))
	}
}

// TestIntegration_Reserva_PessoaId_AusenteRetorna400 (P11: vínculo obrigatório
// no Almoço) substitui o antigo AusenteFicaVazio — sem pessoaId no payload, a
// criação é rejeitada com 400 "pessoa é obrigatória" e nenhuma reserva é
// gravada. Cobertura mais ampla (null/""/"  ", PATCH) vive em
// reserva_pessoa_obrigatoria_integration_test.go (Passo 19).
func TestIntegration_Reserva_PessoaId_AusenteRetorna400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rpidvazio", Roles: roles()}, fullCreate(dateOffset(t, 30)))

	_, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rpidvazio", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	expectHTTPError(t, err, 400)

	snaps, err := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar reservas: %v", err)
	}
	if len(snaps) != 0 {
		t.Errorf("esperava 0 reservas após 400, veio %d", len(snaps))
	}
}

// TestIntegration_Reserva_PessoaId_DuplicadoNoEvento_409SemForce_CriaComForce
// verifica o warning D6: pessoaId já vinculado a outra reserva do evento gera
// 409 dispensável por force. Desde a P11 a checagem por pessoaId é a ÚNICA —
// a de nome/contato saiu do service (superada, o documento não carrega mais
// os dois campos).
func TestIntegration_Reserva_PessoaId_DuplicadoNoEvento_409SemForce_CriaComForce(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rpiddup", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaID := seedPessoa(t, client, "Pessoa Duplicada")

	_, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rpiddup", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaID),
	})
	if err != nil {
		t.Fatalf("primeira CreateReserva: %v", err)
	}

	// mesma pessoaId → 409 deve ser o de pessoaId (não há mais checagem de nome/contato)
	_, err = svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rpiddup", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaID),
	})
	expectHTTPError(t, err, 409)
	if he, ok := err.(*almoco.HTTPError); ok && he.Message != "já existe uma reserva vinculada a esta pessoa neste evento" {
		t.Errorf("mensagem = %q, esperava a mensagem do warning D6", he.Message)
	}

	// com force: true, a segunda reserva é criada mesmo com pessoaId duplicado
	rsv2, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rpiddup", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaID),
		Force:    true,
	})
	if err != nil {
		t.Fatalf("CreateReserva com force: %v", err)
	}
	if rsv2.PessoaID != pessoaID {
		t.Errorf("PessoaID = %q, esperava %q", rsv2.PessoaID, pessoaID)
	}
}

// TestIntegration_Reserva_PessoaId_PatchPreserva garante preservação por
// OMISSÃO: UpdateReserva (PATCH) preserva o pessoaId existente quando o campo
// não vem no payload (P10, revoga D7 — o valor enviado agora GRAVA; ver
// reserva_vinculo_integration_test.go para a cobertura da troca/adoção/
// desvínculo). D7 dizia "imutável via PATCH" para qualquer payload; o
// comportamento atual é mais estreito: só a AUSÊNCIA da chave preserva.
func TestIntegration_Reserva_PessoaId_PatchPreserva(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rpidpatch", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	pessoaID := seedPessoa(t, client, "Vínculo Estável")

	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-rpidpatch", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaID),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	// PATCH não envia pessoaId — deve permanecer preservado por omissão (P10), não zerado.
	updated, err := svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-rpidpatch", Roles: roles()}, ev.ID, rsv.ID, almoco.ReservaPayload{
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	if err != nil {
		t.Fatalf("UpdateReserva: %v", err)
	}
	if updated.PessoaID != pessoaID {
		t.Errorf("PessoaID após PATCH = %q, esperava preservado %q (omissão)", updated.PessoaID, pessoaID)
	}
	snap, err := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Doc(rsv.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva: %v", err)
	}
	if snap.Data()["pessoaId"] != pessoaID {
		t.Errorf("persisted pessoaId após PATCH = %v, esperava %s", snap.Data()["pessoaId"], pessoaID)
	}
}

// --- anotação da reserva (D1–D5) ---

// ultimoAuditDaReserva devolve o `action` do audit mais recente cujo targetId é a reserva.
func ultimoAuditDaReserva(t *testing.T, client *firestore.Client, reservaID string) string {
	t.Helper()
	snaps, err := client.Collection("audit").Where("targetId", "==", reservaID).Documents(context.Background()).GetAll()
	if err != nil {
		t.Fatalf("audit query: %v", err)
	}
	var (
		melhor string
		quando time.Time
	)
	for _, s := range snaps {
		ts, _ := s.Data()["timestamp"].(time.Time)
		if melhor == "" || ts.After(quando) {
			melhor = s.Data()["action"].(string)
			quando = ts
		}
	}
	if melhor == "" {
		t.Fatalf("nenhum audit para a reserva %s", reservaID)
	}
	return melhor
}

// anotacaoSetup cria evento + pessoa + reserva (1 adulto) com a anotação dada.
func anotacaoSetup(t *testing.T, client *firestore.Client, svc *almoco.Service, anotacao string) (evID, pessoaID string, rsv *almoco.Reserva) {
	t.Helper()
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-anot", Roles: roles()}
	ev, err := svc.CreateEvento(ctx, pr, fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	pessoaID = seedPessoa(t, client, "Maria Anotada")
	rsv, err = svc.CreateReserva(ctx, pr, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaID),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		Anotacao: anotacao,
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	return ev.ID, pessoaID, rsv
}

func docAnotacao(t *testing.T, client *firestore.Client, evID, rsvID string) map[string]interface{} {
	t.Helper()
	snap, err := client.Collection("eventos").Doc(evID).Collection("reservas").Doc(rsvID).Get(context.Background())
	if err != nil {
		t.Fatalf("get reserva: %v", err)
	}
	return snap.Data()
}

// (a) criar com espaços nas pontas grava e devolve cortado.
func TestIntegration_Reserva_Anotacao_CriaCortada(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)

	evID, _, rsv := anotacaoSetup(t, client, svc, "  chega às 13h  ")
	if rsv.Anotacao != "chega às 13h" {
		t.Errorf("resposta anotacao = %q", rsv.Anotacao)
	}
	if got := docAnotacao(t, client, evID, rsv.ID)["anotacao"]; got != "chega às 13h" {
		t.Errorf("doc anotacao = %v", got)
	}
}

// (b) PATCH só da anotação → updatedAt sobe e o audit ganha o sufixo; PATCH só dos
// itens (mesma anotação, inclusive com espaços nas pontas) não ganha.
func TestIntegration_Reserva_Anotacao_PatchAuditSufixo(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-anot", Roles: roles()}

	evID, _, rsv := anotacaoSetup(t, client, svc, "a")
	itens := []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}}
	const textoAnotacao = "paga o da mãe também" // distintivo: não pode aparecer no audit (D4)

	time.Sleep(10 * time.Millisecond)
	up, err := svc.UpdateReserva(ctx, pr, evID, rsv.ID, almoco.ReservaPayload{Items: itens, Anotacao: textoAnotacao})
	if err != nil {
		t.Fatalf("UpdateReserva: %v", err)
	}
	if !up.UpdatedAt.After(rsv.UpdatedAt) {
		t.Errorf("updatedAt não subiu: %v → %v", rsv.UpdatedAt, up.UpdatedAt)
	}
	if a := ultimoAuditDaReserva(t, client, rsv.ID); !strings.HasSuffix(a, "; anotação alterada") {
		t.Errorf("audit = %q, esperava sufixo '; anotação alterada'", a)
	}
	if a := ultimoAuditDaReserva(t, client, rsv.ID); strings.Contains(a, "paga o da mãe") {
		t.Errorf("o texto da anotação não pode ir para o audit: %q", a)
	}

	// Caso negativo: muda só os itens, mesma anotação (com espaços nas pontas, que o trim corta).
	time.Sleep(10 * time.Millisecond)
	if _, err := svc.UpdateReserva(ctx, pr, evID, rsv.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		Anotacao: "  " + textoAnotacao + "  ",
	}); err != nil {
		t.Fatalf("UpdateReserva itens: %v", err)
	}
	if a := ultimoAuditDaReserva(t, client, rsv.ID); strings.Contains(a, "anotação alterada") {
		t.Errorf("audit = %q, não deveria conter 'anotação alterada'", a)
	}
}

// (c) PATCH sem a chave = full replace = "".
func TestIntegration_Reserva_Anotacao_PatchSemChaveApaga(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)

	evID, _, rsv := anotacaoSetup(t, client, svc, "algo")
	up, err := svc.UpdateReserva(context.Background(), pessoas.Principal{PessoaID: "uid-anot", Roles: roles()}, evID, rsv.ID, almoco.ReservaPayload{
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	if err != nil {
		t.Fatalf("UpdateReserva: %v", err)
	}
	if up.Anotacao != "" {
		t.Errorf("anotacao = %q, esperava vazia", up.Anotacao)
	}
	if got := docAnotacao(t, client, evID, rsv.ID)["anotacao"]; got != "" {
		t.Errorf("doc anotacao = %v, esperava vazia", got)
	}
}

// (d) doc legado com items[].notes: lê sem erro e o PATCH remove o campo.
func TestIntegration_Reserva_Anotacao_DocLegadoNotesIgnorado(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	evID, pessoaID, rsv := anotacaoSetup(t, client, svc, "")
	ref := client.Collection("eventos").Doc(evID).Collection("reservas").Doc(rsv.ID)
	now := time.Now().UTC()
	if _, err := ref.Set(ctx, map[string]interface{}{
		"items":        []map[string]interface{}{{"type": "tradicional", "categoria": "adulto", "quantidade": 1, "notes": "x"}},
		"productItems": []map[string]interface{}{},
		"extraCharge":  0,
		"payments":     []map[string]interface{}{},
		"createdAt":    now,
		"createdBy":    "seed",
		"updatedAt":    now,
		"pessoaId":     pessoaID,
	}); err != nil {
		t.Fatalf("seed legado: %v", err)
	}
	lista, err := svc.ListReservas(ctx, roles(), evID)
	if err != nil {
		t.Fatalf("ListReservas com doc legado: %v", err)
	}
	if len(lista) != 1 || lista[0].Anotacao != "" {
		t.Fatalf("lista = %+v", lista)
	}
	if _, err := svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-anot", Roles: roles()}, evID, rsv.ID, almoco.ReservaPayload{
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	}); err != nil {
		t.Fatalf("UpdateReserva: %v", err)
	}
	itens := docAnotacao(t, client, evID, rsv.ID)["items"].([]interface{})
	if _, tem := itens[0].(map[string]interface{})["notes"]; tem {
		t.Error("items[0].notes deveria ter sumido depois do PATCH")
	}
}

// (e) a anotação sobrevive a pagamento, check-in e desfazer check-in (reservaData/snapToReserva, Risco 2).
func TestIntegration_Reserva_Anotacao_SobreviveAMutacoes(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-anot", Roles: roles()}

	evID, _, rsv := anotacaoSetup(t, client, svc, "sobrevive")

	if r, err := svc.RegisterPayment(ctx, pr, evID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 500}}}); err != nil || r.Anotacao != "sobrevive" {
		t.Fatalf("RegisterPayment: err=%v anotacao=%q", err, anotacaoDe(r))
	}
	if got := docAnotacao(t, client, evID, rsv.ID)["anotacao"]; got != "sobrevive" {
		t.Errorf("após pagamento, doc anotacao = %v", got)
	}
	if r, err := svc.SetCheckin(ctx, pr, evID, rsv.ID); err != nil || r.Anotacao != "sobrevive" {
		t.Fatalf("SetCheckin: err=%v anotacao=%q", err, anotacaoDe(r))
	}
	if got := docAnotacao(t, client, evID, rsv.ID)["anotacao"]; got != "sobrevive" {
		t.Errorf("após check-in, doc anotacao = %v", got)
	}
	if r, err := svc.UnsetCheckin(ctx, pr, evID, rsv.ID); err != nil || r.Anotacao != "sobrevive" {
		t.Fatalf("UnsetCheckin: err=%v anotacao=%q", err, anotacaoDe(r))
	}
	if got := docAnotacao(t, client, evID, rsv.ID)["anotacao"]; got != "sobrevive" {
		t.Errorf("após desfazer check-in, doc anotacao = %v", got)
	}
}

func anotacaoDe(r *almoco.Reserva) string {
	if r == nil {
		return "<nil>"
	}
	return r.Anotacao
}
