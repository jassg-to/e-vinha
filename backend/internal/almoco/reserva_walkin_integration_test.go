package almoco_test

// Integration tests para ajuste automático das pools de walk-in via operações de reserva.
// Exigem emulador Firestore em localhost:8080. Skip quando inalcançável (via newTestClient).
// Cada test limpa coleções relevantes. Passo 10 do tasks.md (caixa-walkin-decremento).

import (
	"context"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// seedEventoModoDia semeia um evento no modo dia: as três pools de walk-in setadas (não-nil),
// com capacidade dine-in folgada (90/10). Retorna o ID.
func seedEventoModoDia(t *testing.T, client *firestore.Client, trad, simp, veg float64) string {
	t.Helper()
	return seedEventoModoDiaCap(t, client, trad, simp, veg, 90, 10)
}

// seedEventoModoDiaCap é seedEventoModoDia com meatRemaining/veganRemaining explícitos —
// usado para exercitar a interação entre o gate de capacidade e o ajuste de pool.
func seedEventoModoDiaCap(t *testing.T, client *firestore.Client, trad, simp, veg, meatRemaining, veganRemaining float64) string {
	t.Helper()
	ctx := context.Background()
	ref := client.Collection("eventos").NewDoc()
	now := time.Now().UTC()
	if _, err := ref.Set(ctx, map[string]interface{}{
		"date":                       dateOffset(t, 1), // amanhã — dentro da janela de edição
		"precoAdulto":                2500,
		"precoInfantil":              1000,
		"precoPote":                  1500,
		"precoTakeoutCompleto":       2300,
		"meatCapacity":               90,
		"veganCapacity":              10,
		"meatRemaining":              meatRemaining,
		"veganRemaining":             veganRemaining,
		"tradicionalWalkinRemaining": trad,
		"simplesWalkinRemaining":     simp,
		"veganWalkinRemaining":       veg,
		"createdAt":                  now,
		"createdBy":                  "seed",
		"updatedAt":                  now,
	}); err != nil {
		t.Fatalf("seedEventoModoDiaCap: %v", err)
	}
	return ref.ID
}

// lerPoolsEvento relê o evento do Firestore e devolve as três pools.
func lerPoolsEvento(t *testing.T, client *firestore.Client, eventoID string) (trad, simp, veg *float64) {
	t.Helper()
	snap, err := client.Collection("eventos").Doc(eventoID).Get(context.Background())
	if err != nil {
		t.Fatalf("lerPoolsEvento: %v", err)
	}
	data := snap.Data()
	if v, ok := data["tradicionalWalkinRemaining"].(float64); ok {
		trad = &v
	}
	if v, ok := data["simplesWalkinRemaining"].(float64); ok {
		simp = &v
	}
	if v, ok := data["veganWalkinRemaining"].(float64); ok {
		veg = &v
	}
	return
}

// (a) Criar reserva dine-in em modo dia decrementa pool por tipo (adulto=1, infantil=0.5)
func TestIntegration_WalkinPool_CreateDecrementaPool(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	eventoID := seedEventoModoDia(t, client, 10, 8, 5)

	// seedPessoa grava contact="" — prova que o walk-in não exige telefone
	// (BR-ALM-RSV-002), só a Pessoa em si (P11).
	pessoaAna := seedPessoa(t, client, "Ana")
	_, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaAna),
		Items: []almoco.ReservaItemPayload{
			{Type: "tradicional", Categoria: "adulto", Quantidade: 2}, // trad −2
			{Type: "simples", Categoria: "infantil", Quantidade: 2},   // simp −1 (2×0.5)
			{Type: "vegana", Categoria: "adulto", Quantidade: 1},      // veg −1
		},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	trad, simp, veg := lerPoolsEvento(t, client, eventoID)
	if trad == nil || *trad != 8 {
		t.Errorf("trad: esperava 8, veio %v", trad)
	}
	if simp == nil || *simp != 7 {
		t.Errorf("simp: esperava 7, veio %v", simp)
	}
	if veg == nil || *veg != 4 {
		t.Errorf("veg: esperava 4, veio %v", veg)
	}
}

// (b) Criar reserva na véspera (pools nil) → pools seguem nil, não-tocadas
func TestIntegration_WalkinPool_VesperaNoOp(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	// Cria evento via service → pools são nil (véspera)
	ev, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, fullCreate(dateOffset(t, 7)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}

	pessoaBia := seedPessoa(t, client, "Bia")
	_, err = svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaBia),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	trad, simp, veg := lerPoolsEvento(t, client, ev.ID)
	if trad != nil || simp != nil || veg != nil {
		t.Errorf("véspera: pools devem permanecer nil; veio trad=%v simp=%v veg=%v", trad, simp, veg)
	}
}

// (c) Editar reserva adicionando item dine-in decrementa pelo delta
func TestIntegration_WalkinPool_UpdateAddItemDecrementa(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	eventoID := seedEventoModoDia(t, client, 10, 10, 10)

	// Cria com 1 adulto tradicional (trad −1)
	pessoaCarla := seedPessoa(t, client, "Carla")
	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaCarla),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	// Após criação: trad=9
	trad, _, _ := lerPoolsEvento(t, client, eventoID)
	if trad == nil || *trad != 9 {
		t.Fatalf("pré-update trad: esperava 9, veio %v", trad)
	}

	// Edita: adiciona 1 adulto tradicional → delta = +1 → trad −1 mais (pessoaId ausente = no-op)
	_, err = svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, rsv.ID, almoco.ReservaPayload{
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	if err != nil {
		t.Fatalf("UpdateReserva: %v", err)
	}

	trad, _, _ = lerPoolsEvento(t, client, eventoID)
	if trad == nil || *trad != 8 {
		t.Errorf("pós-add trad: esperava 8, veio %v", trad)
	}
}

// (d) Editar reserva removendo item dine-in incrementa a pool (delta negativo)
func TestIntegration_WalkinPool_UpdateRemoveItemIncrementa(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	eventoID := seedEventoModoDia(t, client, 5, 5, 5)

	// Cria com 2 adultos tradicionais (trad −2 → 3)
	pessoaDani := seedPessoa(t, client, "Dani")
	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaDani),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	// Edita: 1 adulto tradicional → remove 1 → trad +1 → 4 (pessoaId ausente = no-op)
	_, err = svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, rsv.ID, almoco.ReservaPayload{
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	if err != nil {
		t.Fatalf("UpdateReserva: %v", err)
	}

	trad, _, _ := lerPoolsEvento(t, client, eventoID)
	if trad == nil || *trad != 4 {
		t.Errorf("pós-remove trad: esperava 4, veio %v", trad)
	}
}

// (e) Editar reserva trocando o tipo de item move duas pools
func TestIntegration_WalkinPool_UpdateTrocaTipoMoveDuasPools(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	eventoID := seedEventoModoDia(t, client, 10, 10, 10)

	// Cria: 1 adulto tradicional (trad −1 → 9)
	pessoaEva := seedPessoa(t, client, "Eva")
	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaEva),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	// Edita: troca para 1 adulto vegana → trad +1 (→10), veg −1 (→9). pessoaId ausente = no-op.
	_, err = svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, rsv.ID, almoco.ReservaPayload{
		Items: []almoco.ReservaItemPayload{{Type: "vegana", Categoria: "adulto", Quantidade: 1}},
	})
	if err != nil {
		t.Fatalf("UpdateReserva: %v", err)
	}

	trad, _, veg := lerPoolsEvento(t, client, eventoID)
	if trad == nil || *trad != 10 {
		t.Errorf("trad: esperava 10 (devolvido), veio %v", trad)
	}
	if veg == nil || *veg != 9 {
		t.Errorf("veg: esperava 9 (decrementado), veio %v", veg)
	}
}

// (f) Cancelar reserva restaura a pool dos tipos dine-in cancelados
func TestIntegration_WalkinPool_DeleteRestauraPool(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	eventoID := seedEventoModoDia(t, client, 10, 10, 10)

	// Cria: 2 adultos tradicional + 1 infantil vegana
	pessoaFabi := seedPessoa(t, client, "Fabi")
	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaFabi),
		Items: []almoco.ReservaItemPayload{
			{Type: "tradicional", Categoria: "adulto", Quantidade: 2}, // trad −2 → 8
			{Type: "vegana", Categoria: "infantil", Quantidade: 1},    // veg −0.5 → 9.5
		},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	// Cancela → trad +2 → 10, veg +0.5 → 10
	_, err = svc.DeleteReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, rsv.ID)
	if err != nil {
		t.Fatalf("DeleteReserva: %v", err)
	}

	trad, _, veg := lerPoolsEvento(t, client, eventoID)
	if trad == nil || *trad != 10 {
		t.Errorf("trad: esperava 10 (restaurado), veio %v", trad)
	}
	if veg == nil || *veg != 10 {
		t.Errorf("veg: esperava 10 (restaurado), veio %v", veg)
	}
}

// (g) Reserva takeout-only não mexe na pool
func TestIntegration_WalkinPool_TakeoutOnlyNaoMexe(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	eventoID := seedEventoModoDia(t, client, 5, 5, 5)

	pessoaGabi := seedPessoa(t, client, "Gabi")
	_, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaGabi),
		Items: []almoco.ReservaItemPayload{
			{Type: "tradicional", Categoria: "pote", Quantidade: 3},
			{Type: "vegana", Categoria: "takeout-completo", Quantidade: 1},
		},
	})
	if err != nil {
		t.Fatalf("CreateReserva takeout: %v", err)
	}

	trad, simp, veg := lerPoolsEvento(t, client, eventoID)
	if trad == nil || *trad != 5 {
		t.Errorf("trad: esperava 5 (inalterada), veio %v", trad)
	}
	if simp == nil || *simp != 5 {
		t.Errorf("simp: esperava 5 (inalterada), veio %v", simp)
	}
	if veg == nil || *veg != 5 {
		t.Errorf("veg: esperava 5 (inalterada), veio %v", veg)
	}
}

// (h) Decremento abaixo de zero persiste negativo (overbooking — BR-ALM-EVT-019)
func TestIntegration_WalkinPool_NegativoPersisteOverbooking(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	eventoID := seedEventoModoDia(t, client, 0, 0, 0)

	pessoaHelo := seedPessoa(t, client, "Helo")
	_, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaHelo),
		Items: []almoco.ReservaItemPayload{
			{Type: "tradicional", Categoria: "adulto", Quantidade: 2}, // trad 0 −2 → −2
		},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	trad, _, _ := lerPoolsEvento(t, client, eventoID)
	if trad == nil || *trad != -2 {
		t.Errorf("trad: esperava −2 (overbooking), veio %v", trad)
	}
}

// (i) Pool + audit na mesma transação (AD-002)
func TestIntegration_WalkinPool_AuditNaMesmaTx(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	eventoID := seedEventoModoDia(t, client, 10, 10, 10)

	pessoaIsa := seedPessoa(t, client, "Isa")
	_, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaIsa),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	// Exatamente 1 audit criado pelo CreateReserva
	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(audits) != 1 {
		t.Errorf("esperava 1 audit, veio %d", len(audits))
	}
	// Pool decrementada na mesma operação
	trad, _, _ := lerPoolsEvento(t, client, eventoID)
	if trad == nil || *trad != 9 {
		t.Errorf("trad: esperava 9 (mesma tx), veio %v", trad)
	}
}

// (j) SplitReserva conserva a pool (operação conservativa — RSV-020)
func TestIntegration_WalkinPool_SplitConservaPool(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	eventoID := seedEventoModoDia(t, client, 10, 10, 10)

	// Cria reserva com 2 adultos tradicional (trad −2 → 8)
	pessoaJulia := seedPessoa(t, client, "Julia")
	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaJulia),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	trad, _, _ := lerPoolsEvento(t, client, eventoID)
	if trad == nil || *trad != 8 {
		t.Fatalf("pré-split trad: esperava 8, veio %v", trad)
	}

	// SplitReserva: 1 adulto cada lado — conservativo, pool não muda.
	// PessoaID ausente nos dois lados: herdam o da original (P11).
	_, err = svc.SplitReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			Payments: []almoco.Payment{},
		},
		Right: almoco.SplitSide{
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			Payments: []almoco.Payment{},
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva: %v", err)
	}

	// Pool deve permanecer em 8 — split não move
	trad, _, _ = lerPoolsEvento(t, client, eventoID)
	if trad == nil || *trad != 8 {
		t.Errorf("pós-split trad: esperava 8 (conservado), veio %v", trad)
	}
}

// (k) force sobre capacidade esgotada: operação prossegue e a pool ainda se move
// (Analyst.md edge "force no gate de capacidade") — a pool nunca é o bloqueador (BR-ALM-EVT-019);
// o fio da pool entra no mesmo tx.Update da capacidade, após o gate, então force não o desvia.
func TestIntegration_WalkinPool_ForceCapacidadeEsgotadaMovePool(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	// meatRemaining=0 → sem force a criação de 2 adultos daria 409; pool trad=1 para
	// evidenciar que a pool vai a negativo sob o override.
	eventoID := seedEventoModoDiaCap(t, client, 1, 5, 5, 0, 10)

	pessoaKarla := seedPessoa(t, client, "Karla")
	_, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaKarla),
		Force:    true,
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	if err != nil {
		t.Fatalf("CreateReserva com force: %v", err)
	}

	// Pool moveu apesar do force: 1 − 2 = −1 (overbooking); pool não é o bloqueador.
	trad, _, _ := lerPoolsEvento(t, client, eventoID)
	if trad == nil || *trad != -1 {
		t.Errorf("trad: esperava −1 (pool moveu sob force), veio %v", trad)
	}
}

// (l) capacidade barra sem force: a transação aborta inteira e a pool fica inalterada
// (Analyst.md edge "capacidade bloqueia → pool também não se move").
func TestIntegration_WalkinPool_CapacidadeBarraPoolInalterada(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	// meatRemaining=0, pool trad=5; sem force a criação de 2 adultos tradicional dá 409.
	eventoID := seedEventoModoDiaCap(t, client, 5, 5, 5, 0, 10)

	pessoaLia := seedPessoa(t, client, "Lia")
	_, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-w", Roles: roles()}, eventoID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaLia),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	expectHTTPError(t, err, 409)

	// Transação abortou antes de qualquer escrita → pool intacta em 5.
	trad, _, _ := lerPoolsEvento(t, client, eventoID)
	if trad == nil || *trad != 5 {
		t.Errorf("trad: esperava 5 (pool inalterada após rejeição), veio %v", trad)
	}
}
