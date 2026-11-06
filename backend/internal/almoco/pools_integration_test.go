package almoco_test

import (
	"context"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Integration tests para UpdatePools. Exigem emulador Firestore em localhost:8080;
// dão Skip quando inalcançável (via newTestClient). Rodar com FIRESTORE_EMULATOR_HOST
// setado — `just test` injeta a var automaticamente (AD-011).

func TestIntegration_UpdatePools_OpenDay_NullToValue(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, fullCreate(dateOffset(t, 7)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	// Recém-criado: todos os pools nil → modo véspera.
	if ev.TradicionalWalkinRemaining != nil || ev.SimplesWalkinRemaining != nil || ev.VeganWalkinRemaining != nil {
		t.Fatal("pools devem iniciar nil (modo véspera)")
	}

	// Abre o dia: seta os 3 pools → modo dia.
	updated, err := svc.UpdatePools(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID, almoco.UpdatePoolsPayload{
		TradicionalWalkinRemaining: floatPtr(30),
		SimplesWalkinRemaining:     floatPtr(20),
		VeganWalkinRemaining:       floatPtr(10),
	})
	if err != nil {
		t.Fatalf("UpdatePools: %v", err)
	}
	if updated.TradicionalWalkinRemaining == nil || *updated.TradicionalWalkinRemaining != 30 {
		t.Errorf("tradicional = %v, esperava 30", updated.TradicionalWalkinRemaining)
	}
	if updated.SimplesWalkinRemaining == nil || *updated.SimplesWalkinRemaining != 20 {
		t.Errorf("simples = %v, esperava 20", updated.SimplesWalkinRemaining)
	}
	if updated.VeganWalkinRemaining == nil || *updated.VeganWalkinRemaining != 10 {
		t.Errorf("vegan = %v, esperava 10", updated.VeganWalkinRemaining)
	}
}

func TestIntegration_UpdatePools_EditOneIsolated(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, fullCreate(dateOffset(t, 7)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	// Abre o dia com valores iniciais.
	ev, err = svc.UpdatePools(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID, almoco.UpdatePoolsPayload{
		TradicionalWalkinRemaining: floatPtr(30),
		SimplesWalkinRemaining:     floatPtr(20),
		VeganWalkinRemaining:       floatPtr(10),
	})
	if err != nil {
		t.Fatalf("UpdatePools abre dia: %v", err)
	}

	// Edita apenas tradicional → simples e vegan permanecem.
	updated, err := svc.UpdatePools(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID, almoco.UpdatePoolsPayload{
		TradicionalWalkinRemaining: floatPtr(25),
	})
	if err != nil {
		t.Fatalf("UpdatePools edita tradicional: %v", err)
	}
	if updated.TradicionalWalkinRemaining == nil || *updated.TradicionalWalkinRemaining != 25 {
		t.Errorf("tradicional = %v, esperava 25", updated.TradicionalWalkinRemaining)
	}
	if updated.SimplesWalkinRemaining == nil || *updated.SimplesWalkinRemaining != 20 {
		t.Errorf("simples alterado inesperadamente: %v", updated.SimplesWalkinRemaining)
	}
	if updated.VeganWalkinRemaining == nil || *updated.VeganWalkinRemaining != 10 {
		t.Errorf("vegan alterado inesperadamente: %v", updated.VeganWalkinRemaining)
	}
}

func TestIntegration_UpdatePools_ZeroIsValid(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, fullCreate(dateOffset(t, 7)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	updated, err := svc.UpdatePools(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID, almoco.UpdatePoolsPayload{
		TradicionalWalkinRemaining: floatPtr(0),
	})
	if err != nil {
		t.Fatalf("UpdatePools com zero deveria passar: %v", err)
	}
	if updated.TradicionalWalkinRemaining == nil || *updated.TradicionalWalkinRemaining != 0 {
		t.Errorf("tradicional = %v, esperava 0", updated.TradicionalWalkinRemaining)
	}
}

func TestIntegration_UpdatePools_NonExistentEvento_Returns404(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	_, err := svc.UpdatePools(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, "nao-existe", almoco.UpdatePoolsPayload{
		TradicionalWalkinRemaining: floatPtr(10),
	})
	expectHTTPError(t, err, 404)
}

func TestIntegration_UpdatePools_AuditInSameTx(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, fullCreate(dateOffset(t, 7)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	// Limpa audit criado pelo CreateEvento para contar só o do UpdatePools.
	clearCollection(t, client, "audit")

	_, err = svc.UpdatePools(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID, almoco.UpdatePoolsPayload{
		TradicionalWalkinRemaining: floatPtr(5),
	})
	if err != nil {
		t.Fatalf("UpdatePools: %v", err)
	}

	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(audits) != 1 {
		t.Errorf("esperava 1 audit, veio %d", len(audits))
	}
}

// TestIntegration_UpdatePools_UpdateEventoPreservesPool garante que editar preço
// via UpdateEvento não zera os pools (W2 do CriticReview — eventoData deve incluir os 3 campos).
func TestIntegration_UpdatePools_UpdateEventoPreservesPool(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, fullCreate(dateOffset(t, 7)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	ev, err = svc.UpdatePools(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID, almoco.UpdatePoolsPayload{
		TradicionalWalkinRemaining: floatPtr(15),
		SimplesWalkinRemaining:     floatPtr(10),
		VeganWalkinRemaining:       floatPtr(5),
	})
	if err != nil {
		t.Fatalf("UpdatePools: %v", err)
	}

	// Edita preço via UpdateEvento — pools devem permanecer.
	updated, err := svc.UpdateEvento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID,
		almoco.UpdateEventoPayload{PrecoAdulto: intPtr(3000)})
	if err != nil {
		t.Fatalf("UpdateEvento: %v", err)
	}
	if updated.TradicionalWalkinRemaining == nil || *updated.TradicionalWalkinRemaining != 15 {
		t.Errorf("tradicional após UpdateEvento = %v, esperava 15", updated.TradicionalWalkinRemaining)
	}
	if updated.SimplesWalkinRemaining == nil || *updated.SimplesWalkinRemaining != 10 {
		t.Errorf("simples após UpdateEvento = %v, esperava 10", updated.SimplesWalkinRemaining)
	}
	if updated.VeganWalkinRemaining == nil || *updated.VeganWalkinRemaining != 5 {
		t.Errorf("vegan após UpdateEvento = %v, esperava 5", updated.VeganWalkinRemaining)
	}
}
