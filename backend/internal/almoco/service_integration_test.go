package almoco_test

import (
	"context"
	"net"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/option"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
)

// Integration tests que exercitam transações, range queries e cascade de delete.
// Exigem o emulador Firestore em localhost:8080 e dão Skip quando inalcançável.
// Rodar com FIRESTORE_EMULATOR_HOST setado (AD-011 — via `just`; sem a var o
// Admin SDK escreveria em prod). Testes de permissão/validação puros vivem em
// service_test.go e rodam incondicionalmente.

const torontoTZ = "America/Toronto"

// newTestClient conecta ao emulador Firestore. Skip quando inalcançável.
func newTestClient(t *testing.T) *firestore.Client {
	t.Helper()
	if _, err := net.DialTimeout("tcp", "localhost:8080", 2*time.Second); err != nil {
		t.Skipf("firestore emulator not reachable: %v", err)
	}
	ctx := context.Background()
	client, err := firestore.NewClient(ctx, "test-evinha",
		option.WithEndpoint("localhost:8080"),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Skipf("firestore emulator unavailable: %v", err)
	}
	return client
}

func clearCollection(t *testing.T, client *firestore.Client, col string) {
	t.Helper()
	ctx := context.Background()
	snaps, err := client.Collection(col).Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("clearCollection(%s): %v", col, err)
	}
	for _, snap := range snaps {
		if _, err := snap.Ref.Delete(ctx); err != nil {
			t.Fatalf("delete %s/%s: %v", col, snap.Ref.ID, err)
		}
	}
}

// dateOffset devolve hoje±days em America/Toronto, formato YYYY-MM-DD.
func dateOffset(t *testing.T, days int) string {
	t.Helper()
	loc, err := time.LoadLocation(torontoTZ)
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	return time.Now().In(loc).AddDate(0, 0, days).Format("2006-01-02")
}

// seedEvento escreve um documento de evento diretamente (bypass de CreateEvento),
// para montar cenários de data passada que CreateEvento rejeitaria.
func seedEvento(t *testing.T, client *firestore.Client, date string) string {
	t.Helper()
	ctx := context.Background()
	ref := client.Collection("eventos").NewDoc()
	now := time.Now().UTC()
	_, err := ref.Set(ctx, map[string]interface{}{
		"date":                 date,
		"precoAdulto":          2500,
		"precoInfantil":        1000,
		"precoPote":            1500,
		"precoTakeoutCompleto": 2300,
		"meatCapacity":         90,
		"veganCapacity":        10,
		"meatRemaining":        90,
		"veganRemaining":       10,
		"createdAt":            now,
		"createdBy":            "seed",
		"updatedAt":            now,
	})
	if err != nil {
		t.Fatalf("seedEvento: %v", err)
	}
	return ref.ID
}

func roles() map[string]string { return map[string]string{"almoco": "membro"} }

func fullCreate(date string) almoco.CreateEventoPayload {
	return almoco.CreateEventoPayload{
		Date:                 date,
		PrecoAdulto:          intPtr(2500),
		PrecoInfantil:        intPtr(1000),
		PrecoPote:            intPtr(1500),
		PrecoTakeoutCompleto: intPtr(2300),
		MeatCapacity:         intPtr(90),
		VeganCapacity:        intPtr(10),
	}
}

func TestIntegration_CreateListUpdateDelete_HappyPath(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	created, err := svc.CreateEvento(ctx, "uid-1", roles(), fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	if created.MeatRemaining != 90 || created.VeganRemaining != 10 {
		t.Errorf("remaining init: meat=%g vegan=%g", created.MeatRemaining, created.VeganRemaining)
	}
	list, err := svc.ListEventos(ctx, roles())
	if err != nil {
		t.Fatalf("ListEventos: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("esperava 1 evento, veio %d", len(list))
	}

	updated, err := svc.UpdateEvento(ctx, "uid-1", roles(), created.ID,
		almoco.UpdateEventoPayload{PrecoAdulto: intPtr(3000)})
	if err != nil {
		t.Fatalf("UpdateEvento: %v", err)
	}
	if updated.PrecoAdulto != 3000 {
		t.Errorf("precoAdulto = %d, esperava 3000", updated.PrecoAdulto)
	}

	res, err := svc.DeleteEvento(ctx, "uid-1", roles(), created.ID)
	if err != nil {
		t.Fatalf("DeleteEvento: %v", err)
	}
	if res.ReservasRemovidas != 0 {
		t.Errorf("reservasRemovidas = %d, esperava 0", res.ReservasRemovidas)
	}
	after, _ := svc.ListEventos(ctx, roles())
	if len(after) != 0 {
		t.Errorf("esperava 0 eventos após delete, veio %d", len(after))
	}
}

func TestIntegration_ProximityBoundary(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	if _, err := svc.CreateEvento(ctx, "uid-1", roles(), fullCreate(dateOffset(t, 30))); err != nil {
		t.Fatalf("create base: %v", err)
	}

	// 14 dias de distância → dentro da janela inclusiva → 409.
	_, err := svc.CreateEvento(ctx, "uid-1", roles(), fullCreate(dateOffset(t, 44)))
	expectHTTPError(t, err, 409)

	// 15 dias exatos → fora da janela → permitido.
	if _, err := svc.CreateEvento(ctx, "uid-1", roles(), fullCreate(dateOffset(t, 45))); err != nil {
		t.Fatalf("create a 15 dias deveria passar: %v", err)
	}
}

func TestIntegration_FirstEventWithoutPrices(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	_, err := svc.CreateEvento(ctx, "uid-1", roles(),
		almoco.CreateEventoPayload{Date: dateOffset(t, 30)})
	expectHTTPError(t, err, 400)
}

// TestIntegration_FirstEventWithoutPrecoInfantil: todos os campos obrigatórios
// presentes, exceto precoInfantil — deve rejeitar com 400 (EVT-003 + AD-028).
// Complementa TestIntegration_FirstEventWithoutPrices (que omite tudo) provando
// que o nil-check isola precoInfantil de forma independente dos outros campos.
func TestIntegration_FirstEventWithoutPrecoInfantil(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	_, err := svc.CreateEvento(ctx, "uid-1", roles(), almoco.CreateEventoPayload{
		Date:        dateOffset(t, 30),
		PrecoAdulto: intPtr(2500),
		// PrecoInfantil ausente — deve disparar 400 no nil-check do 1º evento.
		PrecoPote:            intPtr(1500),
		PrecoTakeoutCompleto: intPtr(2300),
		MeatCapacity:         intPtr(90),
		VeganCapacity:        intPtr(10),
	})
	expectHTTPError(t, err, 400)
}

func TestIntegration_CopyFieldsFromLatest(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	if _, err := svc.CreateEvento(ctx, "uid-1", roles(), fullCreate(dateOffset(t, 30))); err != nil {
		t.Fatalf("create base: %v", err)
	}

	// Segundo evento a 20 dias (sem conflito), sem preços → copia do mais recente.
	copied, err := svc.CreateEvento(ctx, "uid-1", roles(),
		almoco.CreateEventoPayload{Date: dateOffset(t, 50)})
	if err != nil {
		t.Fatalf("create cópia: %v", err)
	}
	if copied.PrecoAdulto != 2500 || copied.PrecoInfantil != 1000 || copied.PrecoPote != 1500 || copied.PrecoTakeoutCompleto != 2300 ||
		copied.MeatCapacity != 90 || copied.VeganCapacity != 10 {
		t.Errorf("cópia falhou: %+v", copied)
	}
	if copied.MeatRemaining != 90 || copied.VeganRemaining != 10 {
		t.Errorf("remaining da cópia: meat=%g vegan=%g", copied.MeatRemaining, copied.VeganRemaining)
	}
}

func TestIntegration_EditOutside90DaysWindow(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	id := seedEvento(t, client, dateOffset(t, -100))
	_, err := svc.UpdateEvento(ctx, "uid-1", roles(), id,
		almoco.UpdateEventoPayload{PrecoAdulto: intPtr(3000)})
	expectHTTPError(t, err, 409)
}

func TestIntegration_EditRecentPastEventDateOmitted(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	pastWithinWindow := dateOffset(t, -10)
	id := seedEvento(t, client, pastWithinWindow)

	// date omitido → mantém a data passada (OK); só muda o preço.
	updated, err := svc.UpdateEvento(ctx, "uid-1", roles(), id,
		almoco.UpdateEventoPayload{PrecoAdulto: intPtr(3000)})
	if err != nil {
		t.Fatalf("edit de passado-recente com date omitido deveria passar: %v", err)
	}
	if updated.Date != pastWithinWindow {
		t.Errorf("data mudou: %q, esperava %q", updated.Date, pastWithinWindow)
	}
	if updated.PrecoAdulto != 3000 {
		t.Errorf("precoAdulto não atualizou: %d", updated.PrecoAdulto)
	}
}

// TestIntegration_PatchPrecoInfantil: PATCH de precoInfantil persiste o novo valor;
// prova que precoInfantil é editável como os demais preços (AD-028).
func TestIntegration_PatchPrecoInfantil(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	created, err := svc.CreateEvento(ctx, "uid-pi", roles(), fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	if created.PrecoInfantil != 1000 {
		t.Fatalf("precoInfantil inicial = %d, esperava 1000", created.PrecoInfantil)
	}

	updated, err := svc.UpdateEvento(ctx, "uid-pi", roles(), created.ID,
		almoco.UpdateEventoPayload{PrecoInfantil: intPtr(800)})
	if err != nil {
		t.Fatalf("UpdateEvento (precoInfantil): %v", err)
	}
	if updated.PrecoInfantil != 800 {
		t.Errorf("precoInfantil = %d, esperava 800", updated.PrecoInfantil)
	}
	// Outros preços inalterados.
	if updated.PrecoAdulto != 2500 {
		t.Errorf("precoAdulto alterado inesperadamente: %d", updated.PrecoAdulto)
	}
}

func TestIntegration_DeleteNonFutureRejected(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	// Evento de hoje não é excluível (apenas date > hoje).
	id := seedEvento(t, client, dateOffset(t, 0))
	_, err := svc.DeleteEvento(ctx, "uid-1", roles(), id)
	expectHTTPError(t, err, 409)
}
