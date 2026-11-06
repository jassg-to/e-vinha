package almoco_test

import (
	"context"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/carga"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Integration tests de produto — exigem emulator Firestore em localhost:8080.
// Skip quando inalcançável (via newTestClient). Cada test limpa coleções relevantes.

func TestIntegration_Produto_CRUD_HappyPath(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-p", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	eventoID := ev.ID

	// POST produto → deve persistir
	prod, err := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-p", Roles: roles()}, eventoID,
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(250), Remaining: intPtr(-1)})
	if err != nil {
		t.Fatalf("CreateProduto: %v", err)
	}
	if prod.ID == "" || prod.Name != "Guaraná" || prod.Category != "bebida" || prod.Price != 250 || prod.Remaining != -1 {
		t.Errorf("produto criado incorreto: %+v", prod)
	}

	// GET lista → deve conter 1 produto
	lista, err := svc.ListProdutos(ctx, roles(), eventoID)
	if err != nil {
		t.Fatalf("ListProdutos: %v", err)
	}
	if len(lista) != 1 {
		t.Fatalf("esperava 1 produto, veio %d", len(lista))
	}

	// PATCH → atualiza nome e price
	updated, err := svc.UpdateProduto(ctx, pessoas.Principal{PessoaID: "uid-p", Roles: roles()}, eventoID, prod.ID,
		almoco.UpdateProdutoPayload{Name: strPtr("Guaraná Zero"), Price: intPtr(300)})
	if err != nil {
		t.Fatalf("UpdateProduto: %v", err)
	}
	if updated.Name != "Guaraná Zero" || updated.Price != 300 {
		t.Errorf("update incorreto: %+v", updated)
	}

	// DELETE → produto removido
	delRes, err := svc.DeleteProduto(ctx, pessoas.Principal{PessoaID: "uid-p", Roles: roles()}, eventoID, prod.ID)
	if err != nil {
		t.Fatalf("DeleteProduto: %v", err)
	}
	if delRes.ProdutoID != prod.ID {
		t.Errorf("produtoId = %q, esperava %q", delRes.ProdutoID, prod.ID)
	}
	listaApos, _ := svc.ListProdutos(ctx, roles(), eventoID)
	if len(listaApos) != 0 {
		t.Errorf("esperava 0 produtos após delete, veio %d", len(listaApos))
	}
}

func TestIntegration_Produto_CopiaBebidasNoCriarEvento(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	// Cria primeiro evento e adiciona bebidas + sobremesa.
	ev1, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-copy", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento 1: %v", err)
	}
	if _, err := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-copy", Roles: roles()}, ev1.ID,
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(250), Remaining: intPtr(-1)}); err != nil {
		t.Fatalf("criar bebida 1: %v", err)
	}
	if _, err := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-copy", Roles: roles()}, ev1.ID,
		almoco.CreateProdutoPayload{Name: "Suco", Category: "bebida", Price: intPtr(300), Remaining: intPtr(10)}); err != nil {
		t.Fatalf("criar bebida 2: %v", err)
	}
	if _, err := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-copy", Roles: roles()}, ev1.ID,
		almoco.CreateProdutoPayload{Name: "Pudim", Category: "sobremesa", Price: intPtr(400), Remaining: intPtr(5)}); err != nil {
		t.Fatalf("criar sobremesa: %v", err)
	}

	// Cria segundo evento (a 50 dias — sem conflito de proximidade).
	ev2, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-copy", Roles: roles()},
		almoco.CreateEventoPayload{Date: dateOffset(t, 50)})
	if err != nil {
		t.Fatalf("CreateEvento 2: %v", err)
	}

	// Lista produtos do segundo evento: deve ter 2 bebidas, sem sobremesas.
	produtos2, err := svc.ListProdutos(ctx, roles(), ev2.ID)
	if err != nil {
		t.Fatalf("ListProdutos ev2: %v", err)
	}
	if len(produtos2) != 2 {
		t.Fatalf("esperava 2 bebidas copiadas, veio %d", len(produtos2))
	}
	for _, p := range produtos2 {
		if p.Category != "bebida" {
			t.Errorf("sobremesa foi copiada (não deveria): %+v", p)
		}
		if p.Remaining != -1 {
			t.Errorf("remaining da cópia deveria ser -1, veio %d (produto: %s)", p.Remaining, p.Name)
		}
	}
}

func TestIntegration_Produto_PrimeiroEventoSemCopia(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	// Primeiro evento → sem cópia de bebidas.
	ev, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-first", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	produtos, err := svc.ListProdutos(ctx, roles(), ev.ID)
	if err != nil {
		t.Fatalf("ListProdutos: %v", err)
	}
	if len(produtos) != 0 {
		t.Errorf("primeiro evento deveria ter 0 produtos, veio %d", len(produtos))
	}
}

func TestIntegration_Produto_CascadeNoDeleteEvento(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-cascade", Roles: roles()}, fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	if _, err := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-cascade", Roles: roles()}, ev.ID,
		almoco.CreateProdutoPayload{Name: "Água", Category: "bebida", Price: intPtr(150), Remaining: intPtr(-1)}); err != nil {
		t.Fatalf("criar produto: %v", err)
	}
	if _, err := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-cascade", Roles: roles()}, ev.ID,
		almoco.CreateProdutoPayload{Name: "Pudim", Category: "sobremesa", Price: intPtr(350), Remaining: intPtr(10)}); err != nil {
		t.Fatalf("criar produto 2: %v", err)
	}

	delRes, err := svc.DeleteEvento(ctx, pessoas.Principal{PessoaID: "uid-cascade", Roles: roles()}, ev.ID)
	if err != nil {
		t.Fatalf("DeleteEvento: %v", err)
	}
	if delRes.ProdutosRemovidos != 2 {
		t.Errorf("produtosRemovidos = %d, esperava 2", delRes.ProdutosRemovidos)
	}
}

func TestIntegration_Produto_ForeWindowRejects409(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	// Evento fora da janela de 90 dias.
	eventoID := seedEvento(t, client, dateOffset(t, -100))

	_, err := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-win", Roles: roles()}, eventoID,
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(250), Remaining: intPtr(-1)})
	expectHTTPError(t, err, 409)
}

// TestIntegration_Produto_BRACL014_GuardaSuspensa_ContaLinhasQueTeriaRecusado
// é o teste do Passo 8b (Architect.md §D4): com BR-ACL-014 suspensa, um
// evento fora da janela de 90 dias PASSA a aceitar escrita de produto (a
// condição verdadeira é contada: 1) e um evento DENTRO da janela (condição
// falsa) segue aceitando sem incrementar o contador — prova a ordem dos
// operandos do "&&" em checkEditWindow.
func TestIntegration_Produto_BRACL014_GuardaSuspensa_ContaLinhasQueTeriaRecusado(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")

	auth, err := abrirAutorizacaoDeTeste(t)
	if err != nil {
		t.Fatalf("carga.Abrir: %v", err)
	}
	obs := &observadorFakeAlmoco{}
	pol, err := carga.ConstruirPolitica(carga.Aplicar, map[string]carga.Regra{"BR-ACL-014": carga.Suspender}, obs)
	if err != nil {
		t.Fatalf("carga.ConstruirPolitica: %v", err)
	}

	svc := almoco.NewService(client)
	svc.DefinirPoliticaDeData(auth, pol)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-win-susp", Roles: roles()}

	// condição verdadeira (fora da janela de 90 dias) + suspensa → passa, conta 1.
	eventoForaDaJanela := seedEvento(t, client, dateOffset(t, -100))
	if _, err := svc.CreateProduto(ctx, pr, eventoForaDaJanela,
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(250), Remaining: intPtr(-1)}); err != nil {
		t.Fatalf("CreateProduto com guarda suspensa deveria passar: %v", err)
	}
	if len(obs.avisos) != 1 || obs.avisos[0] != "BR-ACL-014" {
		t.Fatalf("esperava exatamente 1 aviso de BR-ACL-014, obteve: %v", obs.avisos)
	}

	// condição falsa (dentro da janela) + suspensa → contador NÃO incrementa.
	eventoDentroDaJanela := seedEvento(t, client, dateOffset(t, -10))
	if _, err := svc.CreateProduto(ctx, pr, eventoDentroDaJanela,
		almoco.CreateProdutoPayload{Name: "Água", Category: "bebida", Price: intPtr(200), Remaining: intPtr(-1)}); err != nil {
		t.Fatalf("CreateProduto dentro da janela deveria passar: %v", err)
	}
	if len(obs.avisos) != 1 {
		t.Fatalf("condição falsa (dentro da janela) não deveria incrementar o contador, obteve: %v", obs.avisos)
	}
}

func TestIntegration_Produto_EventoInexistente404(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	svc := almoco.NewService(client)
	ctx := context.Background()

	_, err := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-404", Roles: roles()}, "nao-existe",
		almoco.CreateProdutoPayload{Name: "Guaraná", Category: "bebida", Price: intPtr(250), Remaining: intPtr(-1)})
	expectHTTPError(t, err, 404)
}

func TestIntegration_Produto_ProdutoInexistente404(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-404p", Roles: roles()}, fullCreate(dateOffset(t, 30)))

	_, err := svc.UpdateProduto(ctx, pessoas.Principal{PessoaID: "uid-404p", Roles: roles()}, ev.ID, "nao-existe",
		almoco.UpdateProdutoPayload{Price: intPtr(999)})
	expectHTTPError(t, err, 404)

	_, err = svc.DeleteProduto(ctx, pessoas.Principal{PessoaID: "uid-404p", Roles: roles()}, ev.ID, "nao-existe")
	expectHTTPError(t, err, 404)
}

func TestIntegration_Produto_RemainingZeroAceito(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	svc := almoco.NewService(client)
	ctx := context.Background()

	ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-rem", Roles: roles()}, fullCreate(dateOffset(t, 30)))

	// remaining=0 (esgotado) deve ser aceito.
	prod, err := svc.CreateProduto(ctx, pessoas.Principal{PessoaID: "uid-rem", Roles: roles()}, ev.ID,
		almoco.CreateProdutoPayload{Name: "Pudim", Category: "sobremesa", Price: intPtr(400), Remaining: intPtr(0)})
	if err != nil {
		t.Fatalf("remaining=0 deveria ser aceito: %v", err)
	}
	if prod.Remaining != 0 {
		t.Errorf("remaining = %d, esperava 0", prod.Remaining)
	}
}
