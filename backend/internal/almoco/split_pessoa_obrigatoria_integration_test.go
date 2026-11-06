package almoco_test

// Integration tests da divisão sob vínculo obrigatório (P11) — exigem
// emulator Firestore em localhost:8080. Skip quando inalcançável (via
// newTestClient). Arquivo próprio: split_integration_test.go já migrou os 38
// literais de ReservaPayload/SplitSide existentes; este cobre a cobertura
// NOVA da herança e da assimetria de tombstone (Architect.md §Arquivos a criar).
//
// Helpers reusados de reserva_integration_test.go / reserva_vinculo_integration_test.go,
// mesmo pacote almoco_test: newTestClient, clearCollection, roles, fullCreate,
// dateOffset, seedPessoa, rawID, expectHTTPError, seedReservaOrfa.

import (
	"context"
	"testing"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// (a) lado sem pessoaId herda o da original; o outro lado, explícito, é
// autoritativo — os dois no mesmo split para provar que a herança é por
// lado, não tudo-ou-nada.
func TestIntegration_SplitPessoaObrigatoria_LadoOmissoHerdaOutroExplicito(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-spoA", Roles: roles()}

	ev, _ := svc.CreateEvento(ctx, pr, fullCreate(dateOffset(t, 30)))
	pessoaOriginal := seedPessoa(t, client, "Original")
	pessoaDireita := seedPessoa(t, client, "Escolhida no Picker")
	rsv, err := svc.CreateReserva(ctx, pr, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		PessoaID: rawID(pessoaOriginal),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	result, err := svc.SplitReserva(ctx, pr, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			// PessoaID ausente: herda o da original.
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
			// PessoaID explícito: autoritativo, mesmo diferente da original.
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: pessoaDireita,
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva: %v", err)
	}
	if result.Original.PessoaID != pessoaOriginal {
		t.Errorf("original.PessoaID = %q, esperava herdar %q", result.Original.PessoaID, pessoaOriginal)
	}
	if result.Nova.PessoaID != pessoaDireita {
		t.Errorf("nova.PessoaID = %q, esperava o explícito %q (payload autoritativo)", result.Nova.PessoaID, pessoaDireita)
	}
}

// (b) os dois lados sem pessoaId herdam — nunca fica vazio.
func TestIntegration_SplitPessoaObrigatoria_AmbosOmitidosHerdamOriginal(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-spoB", Roles: roles()}

	ev, _ := svc.CreateEvento(ctx, pr, fullCreate(dateOffset(t, 30)))
	pessoaOriginal := seedPessoa(t, client, "Original")
	rsv, err := svc.CreateReserva(ctx, pr, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		PessoaID: rawID(pessoaOriginal),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	result, err := svc.SplitReserva(ctx, pr, ev.ID, rsv.ID, almoco.SplitReservaPayload{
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
	if result.Original.PessoaID != pessoaOriginal || result.Nova.PessoaID != pessoaOriginal {
		t.Errorf("esperava os dois lados herdando %q, veio original=%q nova=%q", pessoaOriginal, result.Original.PessoaID, result.Nova.PessoaID)
	}
}

// (c) lado com pessoaId explícito é autoritativo mesmo quando difere do que
// seria herdado — reforça (a) isolando só este caminho.
func TestIntegration_SplitPessoaObrigatoria_ExplicitoAutoritativo(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-spoC", Roles: roles()}

	ev, _ := svc.CreateEvento(ctx, pr, fullCreate(dateOffset(t, 30)))
	pessoaOriginal := seedPessoa(t, client, "Original")
	pessoaExplicita := seedPessoa(t, client, "Explícita")
	rsv, err := svc.CreateReserva(ctx, pr, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		PessoaID: rawID(pessoaOriginal),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	result, err := svc.SplitReserva(ctx, pr, ev.ID, rsv.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: pessoaExplicita,
		},
		Right: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
	})
	if err != nil {
		t.Fatalf("SplitReserva: %v", err)
	}
	if result.Original.PessoaID != pessoaExplicita {
		t.Errorf("original.PessoaID = %q, esperava o explícito %q (não herdar a original)", result.Original.PessoaID, pessoaExplicita)
	}
}

// (d) os dois lados com o mesmo pessoaId NÃO disparam 409 — BR-ALM-RSV-028.
func TestIntegration_SplitPessoaObrigatoria_MesmoPessoaIdNosDoisLados_Sem409(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-spoD", Roles: roles()}

	ev, _ := svc.CreateEvento(ctx, pr, fullCreate(dateOffset(t, 30)))
	pessoaID := seedPessoa(t, client, "Compartilhada")
	rsv, err := svc.CreateReserva(ctx, pr, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		PessoaID: rawID(pessoaID),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	result, err := svc.SplitReserva(ctx, pr, ev.ID, rsv.ID, almoco.SplitReservaPayload{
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
		t.Fatalf("SplitReserva com pessoaId idêntico nos dois lados não deveria disparar 409: %v", err)
	}
	if result.Original.PessoaID != pessoaID || result.Nova.PessoaID != pessoaID {
		t.Errorf("esperava pessoaId=%q nos dois lados, veio original=%q nova=%q", pessoaID, result.Original.PessoaID, result.Nova.PessoaID)
	}
}

// (e) tombstone → canônica nos dois caminhos (explícito e herdado), pinando
// também a metade que REJEITA (CreateReserva com o mesmo id → 400) — a
// assimetria deliberada entre criação e divisão (Architect §Abordagem 5).
func TestIntegration_SplitPessoaObrigatoria_TombstoneNosDoisCaminhos_CreateContinuaRejeitando(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-spoE", Roles: roles()}

	ev, _ := svc.CreateEvento(ctx, pr, fullCreate(dateOffset(t, 30)))
	canonica := seedPessoa(t, client, "Canônica")
	fantasma := seedPessoa(t, client, "Fantasma")
	if _, err := client.Collection("pessoas").Doc(fantasma).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: canonica},
	}); err != nil {
		t.Fatalf("tombstoning pessoa: %v", err)
	}

	// Caminho EXPLÍCITO: lado direito aponta direto para o tombstone.
	rsv1, err := svc.CreateReserva(ctx, pr, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		PessoaID: rawID(canonica),
	})
	if err != nil {
		t.Fatalf("CreateReserva (base do explícito): %v", err)
	}
	result1, err := svc.SplitReserva(ctx, pr, ev.ID, rsv1.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
			Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
			PessoaID: fantasma,
		},
	})
	if err != nil {
		t.Fatalf("split com pessoaId tombstoned EXPLÍCITO deveria RESOLVER, não rejeitar: %v", err)
	}
	if result1.Nova.PessoaID != canonica {
		t.Errorf("explícito: nova.PessoaID = %q, esperava a canônica %q", result1.Nova.PessoaID, canonica)
	}

	// Caminho HERDADO: a reserva original já aponta para o tombstone (cenário
	// realista — a Pessoa foi mesclada DEPOIS que a reserva foi criada), e o
	// lado omite pessoaId, herdando o id tombstoned.
	pessoaFantasma2 := seedPessoa(t, client, "Fantasma 2")
	canonica2 := seedPessoa(t, client, "Canônica 2")
	rsv2, err := svc.CreateReserva(ctx, pr, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
		PessoaID: rawID(pessoaFantasma2),
	})
	if err != nil {
		t.Fatalf("CreateReserva (base do herdado): %v", err)
	}
	if _, err := client.Collection("pessoas").Doc(pessoaFantasma2).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: canonica2},
	}); err != nil {
		t.Fatalf("tombstoning pessoa (herdado): %v", err)
	}
	result2, err := svc.SplitReserva(ctx, pr, ev.ID, rsv2.ID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			// PessoaID ausente: herda pessoaFantasma2 (agora tombstoned).
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
	})
	if err != nil {
		t.Fatalf("split com pessoaId tombstoned HERDADO deveria RESOLVER, não rejeitar: %v", err)
	}
	if result2.Original.PessoaID != canonica2 {
		t.Errorf("herdado: original.PessoaID = %q, esperava a canônica %q", result2.Original.PessoaID, canonica2)
	}
	if result2.Nova.PessoaID != canonica2 {
		t.Errorf("herdado: nova.PessoaID = %q, esperava a canônica %q", result2.Nova.PessoaID, canonica2)
	}

	// Metade que CONTINUA rejeitando: CreateReserva com o mesmo tombstone
	// (fantasma) → 400. A divergência entre criar e dividir é deliberada, não
	// esquecimento — pinar as duas metades juntas é o que prova isso.
	_, err = svc.CreateReserva(ctx, pr, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(fantasma),
	})
	expectHTTPError(t, err, 400)
}

// (f) original sem vínculo (documento pré-P11 semeado à mão) + lado omisso
// → 400 "pessoa é obrigatória". A herança nunca produz reserva órfã.
func TestIntegration_SplitPessoaObrigatoria_OriginalSemVinculo_400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-spoF", Roles: roles()}

	ev, _ := svc.CreateEvento(ctx, pr, fullCreate(dateOffset(t, 30)))
	reservaID := seedReservaOrfa(t, client, ev.ID)

	_, err := svc.SplitReserva(ctx, pr, ev.ID, reservaID, almoco.SplitReservaPayload{
		Left: almoco.SplitSide{
			// PessoaID ausente: herdaria "" da original — rejeitado.
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		},
		Right: almoco.SplitSide{
			Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 0}},
		},
	})
	expectHTTPError(t, err, 400)
	if he, ok := err.(*almoco.HTTPError); ok && he.Message != "pessoa é obrigatória" {
		t.Errorf("mensagem = %q, esperava %q", he.Message, "pessoa é obrigatória")
	}

	// Nenhum novo doc foi criado — só a original (órfã) continua existindo.
	lista, err := svc.ListReservas(ctx, roles(), ev.ID)
	if err != nil {
		t.Fatalf("ListReservas: %v", err)
	}
	if len(lista) != 1 {
		t.Fatalf("esperava 1 reserva (só a original, split abortado), veio %d", len(lista))
	}
}
