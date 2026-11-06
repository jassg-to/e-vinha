package importacao

import (
	"context"
	"testing"
)

// TestIntegration_ContadorFirestore_ContaTopoECollectionGroup é a
// verificação R11 (Architect.md §Riscos, harden): confirma que o SDK pinado
// (cloud.google.com/go/firestore v1.22.0) tem Count() via agregação
// funcionando contra o emulador (firebase-tools 15.10.0) — inclusive sobre
// collection group, que é o que Almoço usa para reservas/produtos
// (Architect.md §D3/§D4).
func TestIntegration_ContadorFirestore_ContaTopoECollectionGroup(t *testing.T) {
	client := newImportacaoTestClient(t)
	defer client.Close()
	ctx := context.Background()

	clearTopLevel := func(col string) {
		snaps, err := client.Collection(col).Documents(ctx).GetAll()
		if err != nil {
			t.Fatalf("limpando %s: %v", col, err)
		}
		for _, s := range snaps {
			s.Ref.Delete(ctx)
		}
	}
	clearTopLevel("eventos")
	// Limpa TAMBÉM via collection group (não só sob os "eventos" que este
	// teste acabou de apagar): apagar um doc de "eventos" não cascateia
	// para a subcoleção "reservas" dele, e outros pacotes (almoco,
	// atendimento) semeiam eventos/reservas no MESMO emulador compartilhado
	// (testing.md §3) — sem isto, `Contar(reservas, collection group)`
	// soma órfãs de execuções anteriores e o teste fica dependente de
	// ordem/pacote vizinho.
	orfas, err := client.CollectionGroup("reservas").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("limpando reservas órfãs: %v", err)
	}
	for _, s := range orfas {
		s.Ref.Delete(ctx)
	}

	// Duas coleções de topo "eventos", cada uma com uma subcoleção
	// "reservas" — o collection group precisa somar as DUAS.
	ev1 := client.Collection("eventos").NewDoc()
	ev2 := client.Collection("eventos").NewDoc()
	if _, err := ev1.Set(ctx, map[string]interface{}{"date": "2026-01-01"}); err != nil {
		t.Fatalf("seed ev1: %v", err)
	}
	if _, err := ev2.Set(ctx, map[string]interface{}{"date": "2026-02-01"}); err != nil {
		t.Fatalf("seed ev2: %v", err)
	}
	for i := 0; i < 3; i++ {
		if _, err := ev1.Collection("reservas").NewDoc().Set(ctx, map[string]interface{}{"n": i}); err != nil {
			t.Fatalf("seed reserva ev1: %v", err)
		}
	}
	for i := 0; i < 2; i++ {
		if _, err := ev2.Collection("reservas").NewDoc().Set(ctx, map[string]interface{}{"n": i}); err != nil {
			t.Fatalf("seed reserva ev2: %v", err)
		}
	}

	contador := NovoContadorDeModuloFirestore(client)

	nEventos, err := contador.Contar(ctx, "eventos", false)
	if err != nil {
		t.Fatalf("Contar(eventos, topo): %v", err)
	}
	if nEventos != 2 {
		t.Errorf("Contar(eventos, topo) = %d, esperava 2", nEventos)
	}

	nReservas, err := contador.Contar(ctx, "reservas", true)
	if err != nil {
		t.Fatalf("Contar(reservas, collection group): %v", err)
	}
	if nReservas != 5 {
		t.Errorf("Contar(reservas, collection group) = %d, esperava 5 (3+2, das duas coleções eventos)", nReservas)
	}

	// Limpeza.
	iter := client.CollectionGroup("reservas").Documents(ctx)
	docs, _ := iter.GetAll()
	for _, d := range docs {
		d.Ref.Delete(ctx)
	}
	ev1.Delete(ctx)
	ev2.Delete(ctx)
}
