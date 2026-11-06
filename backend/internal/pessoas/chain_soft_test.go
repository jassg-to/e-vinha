package pessoas

import (
	"context"
	"errors"
	"testing"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Unit de ResolveChainSoft e ResolveChainBatch (A1, catalogo-pessoas-consistencia).
// Reusa a infraestrutura de chain_test.go (newChainTestClient/fakeChainServer,
// bufconn in-process — sem emulador, AD-008) porque as duas formas de leitura
// compartilham o mesmo laço/teto que ResolveChain já testa ali; aqui o foco é
// o contrato de DEGRADAÇÃO (par vazio em vez de erro sentinela) e o custo em
// rodadas do lote (R1 do Architect.md).

// chainGetAllFunc empacota client.GetAll(ctx, refs) na assinatura injetada de
// ResolveChainBatch (ids, não refs — R1-W1) e conta quantas vezes foi chamada,
// para os testes de "rodadas do lote" (R1) sem precisar instrumentar o server
// fake compartilhado.
func chainGetAllFunc(ctx context.Context, client *firestore.Client, rounds *int) func(ids []string) ([]*firestore.DocumentSnapshot, error) {
	return func(ids []string) ([]*firestore.DocumentSnapshot, error) {
		if rounds != nil {
			*rounds++
		}
		refs := make([]*firestore.DocumentRef, len(ids))
		for i, id := range ids {
			refs[i] = client.Collection(Collection).Doc(id)
		}
		return client.GetAll(ctx, refs)
	}
}

// --- ResolveChainSoft ---

func TestResolveChainSoft_IDVazio(t *testing.T) {
	chamou := false
	get := func(id string) (*firestore.DocumentSnapshot, error) {
		chamou = true
		return nil, status.Error(codes.NotFound, "não deveria ser chamado")
	}
	canonicalID, snap, err := ResolveChainSoft(get, "")
	if err != nil || canonicalID != "" || snap != nil {
		t.Fatalf("id vazio: esperava par vazio sem erro, veio (%q, %v, %v)", canonicalID, snap, err)
	}
	if chamou {
		t.Fatalf("id vazio: comportamento atual preservado é ZERO leitura — get foi chamado")
	}
}

func TestResolveChainSoft_RegistroVivoDireto(t *testing.T) {
	client, fake := newChainTestClient(t)
	fake.seed("a", "")
	ctx := context.Background()

	canonicalID, snap, err := ResolveChainSoft(chainGetFunc(ctx, client), "a")
	if err != nil {
		t.Fatalf("esperava nil error, veio %v", err)
	}
	if canonicalID != "a" {
		t.Errorf("canonicalID = %q, esperava %q", canonicalID, "a")
	}
	if snap == nil || !snap.Exists() {
		t.Errorf("esperava snapshot existente")
	}
}

func TestResolveChainSoft_UmSalto(t *testing.T) {
	client, fake := newChainTestClient(t)
	fake.seed("a", "b")
	fake.seed("b", "")
	ctx := context.Background()

	canonicalID, snap, err := ResolveChainSoft(chainGetFunc(ctx, client), "a")
	if err != nil {
		t.Fatalf("esperava nil error, veio %v", err)
	}
	if canonicalID != "b" {
		t.Errorf("canonicalID = %q, esperava %q", canonicalID, "b")
	}
	if snap == nil || !snap.Exists() {
		t.Errorf("esperava snapshot existente")
	}
}

func TestResolveChainSoft_DoisSaltosEncadeados(t *testing.T) {
	client, fake := newChainTestClient(t)
	fake.seed("a", "b")
	fake.seed("b", "c")
	fake.seed("c", "")
	ctx := context.Background()

	canonicalID, _, err := ResolveChainSoft(chainGetFunc(ctx, client), "a")
	if err != nil {
		t.Fatalf("esperava nil error, veio %v", err)
	}
	if canonicalID != "c" {
		t.Errorf("canonicalID = %q, esperava %q", canonicalID, "c")
	}
}

func TestResolveChainSoft_EloInexistenteDegradaParaParVazio(t *testing.T) {
	client, fake := newChainTestClient(t)
	fake.seed("a", "fantasma") // "fantasma" nunca é seedado — elo apagado no meio
	ctx := context.Background()

	canonicalID, snap, err := ResolveChainSoft(chainGetFunc(ctx, client), "a")
	if err != nil {
		t.Fatalf("leitura tolerante nunca deve devolver erro para registro ausente, veio %v", err)
	}
	if canonicalID != "" || snap != nil {
		t.Fatalf("esperava par vazio, veio (%q, %v)", canonicalID, snap)
	}
}

func TestResolveChainSoft_CadeiaAcimaDoTetoDegradaParaParVazio(t *testing.T) {
	client, fake := newChainTestClient(t)
	// 6 saltos: a→b→c→d→e→f→g (vivo). MaxMergeHops=5 não alcança g.
	fake.seed("a", "b")
	fake.seed("b", "c")
	fake.seed("c", "d")
	fake.seed("d", "e")
	fake.seed("e", "f")
	fake.seed("f", "g")
	fake.seed("g", "")
	ctx := context.Background()

	canonicalID, snap, err := ResolveChainSoft(chainGetFunc(ctx, client), "a")
	if err != nil {
		t.Fatalf("leitura tolerante nunca deve devolver erro para cadeia estourada, veio %v", err)
	}
	if canonicalID != "" || snap != nil {
		t.Fatalf("esperava par vazio, veio (%q, %v)", canonicalID, snap)
	}
}

func TestResolveChainSoft_ErroDeInfraPropagaCruSemDegradar(t *testing.T) {
	boom := status.Error(codes.Unavailable, "boom")
	get := func(id string) (*firestore.DocumentSnapshot, error) {
		return nil, boom
	}
	canonicalID, snap, err := ResolveChainSoft(get, "a")
	if !errors.Is(err, boom) {
		t.Fatalf("esperava o erro de infra propagado cru, veio %v", err)
	}
	if canonicalID != "" || snap != nil {
		t.Fatalf("erro de infra não deve vir acompanhado de par parcial, veio (%q, %v)", canonicalID, snap)
	}
}

// --- ResolveChainBatch ---

func TestResolveChainBatch_LoteMistoVivoETombstone(t *testing.T) {
	client, fake := newChainTestClient(t)
	fake.seed("vivo1", "")
	fake.seed("vivo2", "")
	fake.seed("tomb", "vivo2") // 1 salto até vivo2
	ctx := context.Background()

	result, err := ResolveChainBatch(chainGetAllFunc(ctx, client, nil), []string{"vivo1", "vivo2", "tomb"})
	if err != nil {
		t.Fatalf("esperava nil error, veio %v", err)
	}
	if got := result["vivo1"]; got.CanonicalID != "vivo1" || got.Snap == nil {
		t.Errorf("vivo1: esperava resolver para si mesmo, veio %+v", got)
	}
	if got := result["vivo2"]; got.CanonicalID != "vivo2" || got.Snap == nil {
		t.Errorf("vivo2: esperava resolver para si mesmo, veio %+v", got)
	}
	if got := result["tomb"]; got.CanonicalID != "vivo2" || got.Snap == nil {
		t.Errorf("tomb: esperava resolver para vivo2 (id pedido, não intermediário), veio %+v", got)
	}
}

// TestResolveChainBatch_ContagemDeRodadas fixa o contrato central de R1: a
// implementação errada (um ResolveChainSoft por id, em laço) devolve os
// mesmos nomes e só é vermelha aqui. 50 ids, dos quais 49 já vivos e 1
// tombstone apontando para um id FORA do conjunto original ⇒ 2 rodadas —
// nunca 51 (uma por id) nem 50 (uma por id da rodada 1, sem contar a 2ª).
func TestResolveChainBatch_ContagemDeRodadas(t *testing.T) {
	client, fake := newChainTestClient(t)
	ids := make([]string, 0, 50)
	for i := 0; i < 49; i++ {
		id := "vivo" + string(rune('a'+i%26)) + string(rune('0'+i/26))
		fake.seed(id, "")
		ids = append(ids, id)
	}
	fake.seed("alvo-fora-do-lote", "")
	fake.seed("tomb50", "alvo-fora-do-lote")
	ids = append(ids, "tomb50")
	if len(ids) != 50 {
		t.Fatalf("setup do teste: esperava 50 ids, montou %d", len(ids))
	}
	ctx := context.Background()

	rounds := 0
	result, err := ResolveChainBatch(chainGetAllFunc(ctx, client, &rounds), ids)
	if err != nil {
		t.Fatalf("esperava nil error, veio %v", err)
	}
	if rounds != 2 {
		t.Fatalf("esperava exatamente 2 rodadas de getAll (1 tombstone no lote de 50), veio %d", rounds)
	}
	if got := result["tomb50"]; got.CanonicalID != "alvo-fora-do-lote" {
		t.Errorf("tomb50: esperava resolver para alvo-fora-do-lote, veio %+v", got)
	}
	if len(result) != 50 {
		t.Errorf("esperava os 50 ids pedidos resolvidos, veio %d", len(result))
	}
}

// TestResolveChainBatch_UmIDComCadeiaCorrompidaDegradaSoEle é o R1-B2: uma
// Pessoa ruim no meio de um lote saudável não pode derrubar o lote inteiro
// — é exatamente o cenário da listagem do Caixa com um tombstone quebrado
// no meio de reservas normais.
func TestResolveChainBatch_UmIDComCadeiaCorrompidaDegradaSoEle(t *testing.T) {
	client, fake := newChainTestClient(t)
	fake.seed("a", "")
	fake.seed("b", "")
	fake.seed("corrupt", "x1")
	fake.seed("x1", "x2")
	fake.seed("x2", "x3")
	fake.seed("x3", "x4")
	fake.seed("x4", "x5")
	fake.seed("x5", "x6")
	fake.seed("x6", "") // 6 saltos a partir de "corrupt" — estoura MaxMergeHops=5
	ctx := context.Background()

	result, err := ResolveChainBatch(chainGetAllFunc(ctx, client, nil), []string{"a", "b", "corrupt"})
	if err != nil {
		t.Fatalf("um id corrompido não pode fazer o lote inteiro devolver erro, veio %v", err)
	}
	if got := result["a"]; got.CanonicalID != "a" {
		t.Errorf("a: esperava resolvido, veio %+v", got)
	}
	if got := result["b"]; got.CanonicalID != "b" {
		t.Errorf("b: esperava resolvido, veio %+v", got)
	}
	if _, ok := result["corrupt"]; ok {
		t.Errorf("corrupt: esperava ausente de result (degradado), veio presente")
	}
}

func TestResolveChainBatch_ErroDeInfraPropaga(t *testing.T) {
	boom := status.Error(codes.Unavailable, "boom")
	getAll := func(ids []string) ([]*firestore.DocumentSnapshot, error) {
		return nil, boom
	}
	_, err := ResolveChainBatch(getAll, []string{"a", "b"})
	if !errors.Is(err, boom) {
		t.Fatalf("esperava o erro de infra propagado cru, veio %v", err)
	}
}

func TestResolveChainBatch_IDsVaziosNaoEntramNoLote(t *testing.T) {
	client, fake := newChainTestClient(t)
	fake.seed("a", "")
	ctx := context.Background()

	result, err := ResolveChainBatch(chainGetAllFunc(ctx, client, nil), []string{"a", "", "a"})
	if err != nil {
		t.Fatalf("esperava nil error, veio %v", err)
	}
	if _, ok := result[""]; ok {
		t.Errorf("id vazio não deve aparecer em result")
	}
	if got := result["a"]; got.CanonicalID != "a" {
		t.Errorf("a: esperava resolvido, veio %+v", got)
	}
}
