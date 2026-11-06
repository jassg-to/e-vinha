package almoco_test

import (
	"context"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Integration tests para UpdateFundoCaixa. Exigem emulador Firestore em localhost:8080;
// dão Skip quando inalcançável (via newTestClient). Rodar com FIRESTORE_EMULATOR_HOST
// setado — `just test` injeta a var automaticamente (AD-011).
// Espelha pools_integration_test.go.

func TestIntegration_UpdateFundoCaixa_GravaInicialEFinal(t *testing.T) {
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
	// Recém-criado: contagens nil (não contado).
	if ev.FundoCaixaInicial != nil || ev.FundoCaixaFinal != nil {
		t.Fatal("contagens devem iniciar nil (não contado)")
	}

	// Grava inicial e final em um PATCH.
	inicial := &almoco.ContaDenominacoes{C20: 5, C2: 10}      // $120
	final := &almoco.ContaDenominacoes{C50: 2, C10: 1, C1: 3} // $113
	updated, err := svc.UpdateFundoCaixa(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID, almoco.FundoCaixaPayload{
		FundoCaixaInicial: inicial,
		FundoCaixaFinal:   final,
	})
	if err != nil {
		t.Fatalf("UpdateFundoCaixa: %v", err)
	}
	if updated.FundoCaixaInicial == nil {
		t.Fatal("fundoCaixaInicial deveria ter sido gravado")
	}
	if updated.FundoCaixaInicial.C20 != 5 || updated.FundoCaixaInicial.C2 != 10 {
		t.Errorf("inicial c20=%d c2=%d, esperava c20=5 c2=10",
			updated.FundoCaixaInicial.C20, updated.FundoCaixaInicial.C2)
	}
	if updated.FundoCaixaFinal == nil {
		t.Fatal("fundoCaixaFinal deveria ter sido gravado")
	}
	if updated.FundoCaixaFinal.C50 != 2 || updated.FundoCaixaFinal.C10 != 1 || updated.FundoCaixaFinal.C1 != 3 {
		t.Errorf("final c50=%d c10=%d c1=%d, esperava c50=2 c10=1 c1=3",
			updated.FundoCaixaFinal.C50, updated.FundoCaixaFinal.C10, updated.FundoCaixaFinal.C1)
	}

	// GET via ListEventos confirma round-trip Firestore.
	list, err := svc.ListEventos(ctx, roles())
	if err != nil {
		t.Fatalf("ListEventos: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("esperava 1 evento, veio %d", len(list))
	}
	got := list[0]
	if got.FundoCaixaInicial == nil || got.FundoCaixaInicial.C20 != 5 {
		t.Errorf("round-trip inicial c20=%v", got.FundoCaixaInicial)
	}
	if got.FundoCaixaFinal == nil || got.FundoCaixaFinal.C50 != 2 {
		t.Errorf("round-trip final c50=%v", got.FundoCaixaFinal)
	}
}

// TestIntegration_UpdateFundoCaixa_CampoNaoEnviadoPermaneceNil garante que enviar
// só fundoCaixaFinal não toca fundoCaixaInicial (R1 — no-op de campo ausente).
func TestIntegration_UpdateFundoCaixa_CampoNaoEnviadoPermaneceNil(t *testing.T) {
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

	// Envia só fundoCaixaFinal; inicial deve permanecer nil.
	updated, err := svc.UpdateFundoCaixa(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID, almoco.FundoCaixaPayload{
		FundoCaixaFinal: &almoco.ContaDenominacoes{C100: 1},
	})
	if err != nil {
		t.Fatalf("UpdateFundoCaixa: %v", err)
	}
	if updated.FundoCaixaInicial != nil {
		t.Errorf("fundoCaixaInicial deveria ser nil (no-op), veio %+v", updated.FundoCaixaInicial)
	}
	if updated.FundoCaixaFinal == nil || updated.FundoCaixaFinal.C100 != 1 {
		t.Errorf("fundoCaixaFinal.c100 = %v, esperava 1", updated.FundoCaixaFinal)
	}
}

// TestIntegration_UpdateFundoCaixa_UpdateEventoNaoApagaContagem garante que um
// PATCH de preço via UpdateEvento não apaga contagens existentes (R2).
// Espelha TestIntegration_UpdatePools_UpdateEventoPreservesPool.
func TestIntegration_UpdateFundoCaixa_UpdateEventoNaoApagaContagem(t *testing.T) {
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

	// Grava contagens via UpdateFundoCaixa.
	ev, err = svc.UpdateFundoCaixa(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID, almoco.FundoCaixaPayload{
		FundoCaixaInicial: &almoco.ContaDenominacoes{C50: 3},
		FundoCaixaFinal:   &almoco.ContaDenominacoes{C100: 1, C20: 2},
	})
	if err != nil {
		t.Fatalf("UpdateFundoCaixa: %v", err)
	}

	// Edita preço via UpdateEvento — contagens devem permanecer (R2).
	updated, err := svc.UpdateEvento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID,
		almoco.UpdateEventoPayload{PrecoAdulto: intPtr(3000)})
	if err != nil {
		t.Fatalf("UpdateEvento após fundo: %v", err)
	}
	if updated.FundoCaixaInicial == nil || updated.FundoCaixaInicial.C50 != 3 {
		t.Errorf("inicial após UpdateEvento = %v, esperava c50=3", updated.FundoCaixaInicial)
	}
	if updated.FundoCaixaFinal == nil || updated.FundoCaixaFinal.C100 != 1 || updated.FundoCaixaFinal.C20 != 2 {
		t.Errorf("final após UpdateEvento = %v, esperava c100=1 c20=2", updated.FundoCaixaFinal)
	}
}

// TestIntegration_UpdateFundoCaixa_UpdateFundoNaoApagaPool garante a simetria
// inversa: PATCH de fundo-caixa não apaga os pools de walk-in existentes (R2).
func TestIntegration_UpdateFundoCaixa_UpdateFundoNaoApagaPool(t *testing.T) {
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
		TradicionalWalkinRemaining: floatPtr(20),
	})
	if err != nil {
		t.Fatalf("UpdatePools: %v", err)
	}

	// PATCH fundo-caixa não deve apagar o pool.
	updated, err := svc.UpdateFundoCaixa(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID, almoco.FundoCaixaPayload{
		FundoCaixaInicial: &almoco.ContaDenominacoes{C10: 5},
	})
	if err != nil {
		t.Fatalf("UpdateFundoCaixa: %v", err)
	}
	if updated.TradicionalWalkinRemaining == nil || *updated.TradicionalWalkinRemaining != 20 {
		t.Errorf("pool tradicional após UpdateFundoCaixa = %v, esperava 20", updated.TradicionalWalkinRemaining)
	}
}

// TestIntegration_UpdateFundoCaixa_EventoInexistente_Returns404 verifica 404.
func TestIntegration_UpdateFundoCaixa_EventoInexistente_Returns404(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	_, err := svc.UpdateFundoCaixa(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, "nao-existe", almoco.FundoCaixaPayload{
		FundoCaixaInicial: &almoco.ContaDenominacoes{C100: 1},
	})
	expectHTTPError(t, err, 404)
}

// TestIntegration_UpdateFundoCaixa_AuditNaMesmaTx verifica que audit é criado na mesma tx.
func TestIntegration_UpdateFundoCaixa_AuditNaMesmaTx(t *testing.T) {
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
	// Limpa audit criado pelo CreateEvento para contar só o do UpdateFundoCaixa.
	clearCollection(t, client, "audit")

	_, err = svc.UpdateFundoCaixa(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID, almoco.FundoCaixaPayload{
		FundoCaixaFinal: &almoco.ContaDenominacoes{C20: 2},
	})
	if err != nil {
		t.Fatalf("UpdateFundoCaixa: %v", err)
	}

	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(audits) != 1 {
		t.Errorf("esperava 1 audit, veio %d", len(audits))
	}
}

// TestIntegration_UpdateFundoCaixa_FlagRoundTrip garante que a flag
// fundoFinalIncluiInicial é gravada e relida corretamente (AD-035).
func TestIntegration_UpdateFundoCaixa_FlagRoundTrip(t *testing.T) {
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

	// Recém-criado: flag deve ser false (default ausente → false).
	if ev.FundoFinalIncluiInicial {
		t.Error("flag deveria ser false (default) após CreateEvento")
	}

	// PATCH só com a flag true.
	vTrue := true
	updated, err := svc.UpdateFundoCaixa(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID, almoco.FundoCaixaPayload{
		FundoFinalIncluiInicial: &vTrue,
	})
	if err != nil {
		t.Fatalf("UpdateFundoCaixa só-flag: %v", err)
	}
	if !updated.FundoFinalIncluiInicial {
		t.Error("flag deveria ser true após PATCH")
	}

	// GET via ListEventos confirma round-trip Firestore.
	list, err := svc.ListEventos(ctx, roles())
	if err != nil {
		t.Fatalf("ListEventos: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("esperava 1 evento, veio %d", len(list))
	}
	if !list[0].FundoFinalIncluiInicial {
		t.Error("flag true deveria persistir no Firestore (round-trip)")
	}

	// PATCH de volta para false — flag deve ser gravada como false (não "ausente").
	vFalse := false
	updated, err = svc.UpdateFundoCaixa(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID, almoco.FundoCaixaPayload{
		FundoFinalIncluiInicial: &vFalse,
	})
	if err != nil {
		t.Fatalf("UpdateFundoCaixa volta-pra-false: %v", err)
	}
	if updated.FundoFinalIncluiInicial {
		t.Error("flag deveria ser false após segundo PATCH")
	}
}

// TestIntegration_UpdateFundoCaixa_FlagPreservadaPorUpdateEvento garante que
// UpdateEvento (PATCH de preço) não apaga a flag (R2/R-F, AD-035).
func TestIntegration_UpdateFundoCaixa_FlagPreservadaPorUpdateEvento(t *testing.T) {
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

	// Grava flag = true.
	vTrue := true
	ev, err = svc.UpdateFundoCaixa(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID, almoco.FundoCaixaPayload{
		FundoFinalIncluiInicial: &vTrue,
	})
	if err != nil {
		t.Fatalf("UpdateFundoCaixa: %v", err)
	}

	// Edita preço — flag deve ser preservada (R2/R-F).
	updated, err := svc.UpdateEvento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID,
		almoco.UpdateEventoPayload{PrecoAdulto: intPtr(3000)})
	if err != nil {
		t.Fatalf("UpdateEvento após flag: %v", err)
	}
	if !updated.FundoFinalIncluiInicial {
		t.Error("flag true deveria ser preservada após UpdateEvento (R-F)")
	}
}

// TestIntegration_UpdateFundoCaixa_DefaultFalseQuandoAusente garante que evento
// sem o campo no Firestore lê fundoFinalIncluiInicial = false (AD-035).
func TestIntegration_UpdateFundoCaixa_DefaultFalseQuandoAusente(t *testing.T) {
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
	// Evento recém-criado não tem o campo: deve ler false.
	if ev.FundoFinalIncluiInicial {
		t.Error("evento sem o campo deveria retornar fundoFinalIncluiInicial = false")
	}

	// Confirmar via round-trip Firestore.
	list, err := svc.ListEventos(ctx, roles())
	if err != nil {
		t.Fatalf("ListEventos: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("esperava 1 evento, veio %d", len(list))
	}
	if list[0].FundoFinalIncluiInicial {
		t.Error("round-trip Firestore: flag deveria ser false (ausente → false)")
	}
}

// TestIntegration_UpdateFundoCaixa_ContagemZeradaValida verifica que todos-zero
// é diferente de nil (contagem feita com $0 ≠ não contado — BR-CXA-013).
func TestIntegration_UpdateFundoCaixa_ContagemZeradaValida(t *testing.T) {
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

	updated, err := svc.UpdateFundoCaixa(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: roles()}, ev.ID, almoco.FundoCaixaPayload{
		FundoCaixaInicial: &almoco.ContaDenominacoes{}, // todos-zero
	})
	if err != nil {
		t.Fatalf("UpdateFundoCaixa com zeros deveria passar: %v", err)
	}
	if updated.FundoCaixaInicial == nil {
		t.Error("fundoCaixaInicial todos-zero deveria ser não-nil (contagem feita de $0,00)")
	}
	if got := updated.FundoCaixaInicial.Total(); got != 0 {
		t.Errorf("Total() = %d, esperava 0", got)
	}

	// Round-trip Firestore real: o struct retornado pelo service vem da memória.
	// O risco de R1/BR-CXA-013 mora na persistência — um mapa de zeros poderia
	// coalescer para nil na ida/volta do Firestore. ListEventos re-lê do banco.
	list, err := svc.ListEventos(ctx, roles())
	if err != nil {
		t.Fatalf("ListEventos: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("esperava 1 evento, veio %d", len(list))
	}
	got := list[0]
	if got.FundoCaixaInicial == nil {
		t.Error("fundoCaixaInicial todos-zero após round-trip Firestore deveria ser não-nil (contagem ≠ não contado)")
	} else if total := got.FundoCaixaInicial.Total(); total != 0 {
		t.Errorf("Total() após round-trip = %d, esperava 0", total)
	}
}
