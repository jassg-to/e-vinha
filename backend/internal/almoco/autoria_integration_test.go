package almoco_test

// Integration tests do retrofit de autoria da P5 (catalogo-pessoas-autorizacao,
// Step 34): todo `createdBy` gravado pelo Almoço é o pessoaId do ator, nunca o
// uid do login (D8). Exigem emulator Firestore em localhost:8080 — skip quando
// inalcançável (via newTestClient).
//
// Em todos os casos o Principal leva UID e PessoaID DISTINTOS de propósito.
// Com um dos dois vazio a asserção passaria mesmo se o service gravasse o campo
// errado — foi o que deixou o retrofit sem rede na primeira rodada (EvalReport
// Finding 1); é o risco #9 do Architect, que o `go vet` não pega.

import (
	"context"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// atorP5 é o Principal padrão destes testes: uid e pessoaId distintos e não-vazios.
func atorP5() pessoas.Principal {
	return pessoas.Principal{
		UID:      "uid-do-login",
		PessoaID: "pessoa-do-ator",
		Nome:     "Ator P5",
		Roles:    roles(),
	}
}

// assertAutoria falha se o campo gravado não for o pessoaId, e falha
// separadamente se tiver gravado o uid — as duas mensagens dizem coisas
// diferentes para quem for ler o relatório de falha.
func assertAutoria(t *testing.T, entidade, got string, pr pessoas.Principal) {
	t.Helper()
	if got != pr.PessoaID {
		t.Errorf("%s: createdBy = %q, esperava o pessoaId %q", entidade, got, pr.PessoaID)
	}
	if got == pr.UID {
		t.Errorf("%s: createdBy gravou o uid %q — a autoria é da Pessoa (D8)", entidade, pr.UID)
	}
}

func TestIntegration_Autoria_Evento_CreatedByIsPessoaID(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()
	pr := atorP5()

	ev, err := svc.CreateEvento(ctx, pr, fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	assertAutoria(t, "evento", ev.CreatedBy, pr)

	// Persistido no doc, não só no retorno.
	snap, err := client.Collection("eventos").Doc(ev.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get evento: %v", err)
	}
	if snap.Data()["createdBy"] != pr.PessoaID {
		t.Errorf("evento: createdBy persistido = %v, esperava %s", snap.Data()["createdBy"], pr.PessoaID)
	}

	// O ator do audit é a mesma Pessoa, com o nome em snapshot (D8).
	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(audits) != 1 {
		t.Fatalf("esperava 1 audit, veio %d", len(audits))
	}
	data := audits[0].Data()
	if data["actorPessoaId"] != pr.PessoaID {
		t.Errorf("actorPessoaId = %v, esperava %s", data["actorPessoaId"], pr.PessoaID)
	}
	if data["actorNome"] != pr.Nome {
		t.Errorf("actorNome = %v, esperava %s", data["actorNome"], pr.Nome)
	}
}

func TestIntegration_Autoria_Produto_CreatedByIsPessoaID(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()
	pr := atorP5()

	ev, err := svc.CreateEvento(ctx, pr, fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}

	prod, err := svc.CreateProduto(ctx, pr, ev.ID, almoco.CreateProdutoPayload{
		Name:      "Guaraná",
		Category:  "bebida",
		Price:     intPtr(300),
		Remaining: intPtr(24),
	})
	if err != nil {
		t.Fatalf("CreateProduto: %v", err)
	}
	assertAutoria(t, "produto", prod.CreatedBy, pr)

	snap, err := client.Collection("eventos").Doc(ev.ID).Collection("produtos").Doc(prod.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get produto: %v", err)
	}
	if snap.Data()["createdBy"] != pr.PessoaID {
		t.Errorf("produto: createdBy persistido = %v, esperava %s", snap.Data()["createdBy"], pr.PessoaID)
	}
}

func TestIntegration_Autoria_Reserva_CreatedByIsPessoaID(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()
	pr := atorP5()

	ev, err := svc.CreateEvento(ctx, pr, fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	pessoaMaria := seedPessoa(t, client, "Maria")
	rsv, err := svc.CreateReserva(ctx, pr, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaMaria),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	assertAutoria(t, "reserva", rsv.CreatedBy, pr)

	snap, err := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Doc(rsv.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva: %v", err)
	}
	if snap.Data()["createdBy"] != pr.PessoaID {
		t.Errorf("reserva: createdBy persistido = %v, esperava %s", snap.Data()["createdBy"], pr.PessoaID)
	}
}

// TestIntegration_Autoria_Split_NovaDoAtorOriginalPreservada cobre os DOIS
// lados de SplitReserva de uma vez, porque eles seguem regras opostas:
//   - o lado novo (direita) nasce do ator que dividiu → createdBy = pr.PessoaID
//   - o lado original (esquerda) mantém a autoria de quem criou a reserva
//     ("autoria é histórica", Analyst) → createdBy NÃO é reescrito
//
// Por isso o split roda com um Principal DIFERENTE do que criou a reserva: se
// o service reescrevesse a autoria do lado esquerdo, o teste acusaria.
func TestIntegration_Autoria_Split_NovaDoAtorOriginalPreservada(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	autor := pessoas.Principal{
		UID:      "uid-de-quem-criou",
		PessoaID: "pessoa-de-quem-criou",
		Nome:     "Autora Original",
		Roles:    roles(),
	}
	divisor := pessoas.Principal{
		UID:      "uid-de-quem-dividiu",
		PessoaID: "pessoa-de-quem-dividiu",
		Nome:     "Caixa Que Dividiu",
		Roles:    roles(),
	}

	ev, err := svc.CreateEvento(ctx, autor, fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	pessoaMaria := seedPessoa(t, client, "Maria")
	rsv, err := svc.CreateReserva(ctx, autor, ev.ID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaMaria),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	// PessoaID ausente nos dois lados: herdam o da original (P11).
	result, err := svc.SplitReserva(ctx, divisor, ev.ID, rsv.ID, almoco.SplitReservaPayload{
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

	// Lado novo: autoria de quem dividiu.
	assertAutoria(t, "split/nova", result.Nova.CreatedBy, divisor)

	// Lado original: autoria histórica preservada — não vira a de quem dividiu.
	if result.Original.CreatedBy != autor.PessoaID {
		t.Errorf("split/original: createdBy = %q, esperava a autoria histórica %q",
			result.Original.CreatedBy, autor.PessoaID)
	}
	if result.Original.CreatedBy == divisor.PessoaID {
		t.Errorf("split/original: autoria foi reescrita para quem dividiu (%q) — autoria é histórica (Analyst)",
			divisor.PessoaID)
	}

	// Persistido nos dois docs.
	novaSnap, err := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Doc(result.Nova.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva nova: %v", err)
	}
	if novaSnap.Data()["createdBy"] != divisor.PessoaID {
		t.Errorf("split/nova: createdBy persistido = %v, esperava %s", novaSnap.Data()["createdBy"], divisor.PessoaID)
	}
	origSnap, err := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Doc(result.Original.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva original: %v", err)
	}
	if origSnap.Data()["createdBy"] != autor.PessoaID {
		t.Errorf("split/original: createdBy persistido = %v, esperava %s", origSnap.Data()["createdBy"], autor.PessoaID)
	}
}
