package almoco_test

// Integration tests da cadeia de mesclagem no Almoço (F1/F3/F5,
// catalogo-pessoas-consistencia — P12) — exigem emulator Firestore em
// localhost:8080. Skip quando inalcançável (via newTestClient). Arquivo
// próprio (Architect.md §Arquivos a criar): identidade canônica na listagem
// e nos 7 caminhos quentes; Pessoa apagada não derruba mais o balcão (F3);
// cura verificada relendo o documento; sufixo de audit presente com cura e
// ausente sem cura (R7).
//
// Tombstone é simulado com Update direto em pessoas/{id}.mergedInto — nunca
// via pessoasmerge.Merge: pessoasmerge IMPORTA almoco (para a classe de
// referência de reservas), então o inverso criaria ciclo de import. O
// ResolveChainSoft só olha o campo mergedInto — não importa a origem.
//
// Helpers reusados de reserva_integration_test.go / reserva_vinculo_integration_test.go,
// mesmo pacote almoco_test: newTestClient, clearCollection, roles, fullCreate,
// dateOffset, seedPessoa, rawID, setupEventoEReservaVinculo, auditDetalheParaAlvo.

import (
	"context"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// tombstonear grava mergedInto direto no doc pessoas/{id} — atalho de seed
// para simular o efeito de uma mesclagem sem chamar pessoasmerge (ciclo de
// import, ver cabeçalho do arquivo).
func tombstonear(t *testing.T, client *firestore.Client, id, mergedInto string) {
	t.Helper()
	if _, err := client.Collection(pessoas.Collection).Doc(id).Update(context.Background(), []firestore.Update{
		{Path: "mergedInto", Value: mergedInto},
	}); err != nil {
		t.Fatalf("tombstonear(%s → %s): %v", id, mergedInto, err)
	}
}

// (1) F1/F5 — identidade canônica na listagem e nos 7 caminhos quentes que
// hidratam uma Pessoa a partir de pessoaId: ListReservas, RegisterPayment,
// RevokePayment, EditPayment, SetCheckin, UnsetCheckin e o audit de
// DeleteReserva. A reserva é criada vinculada a um registro AINDA vivo
// (CreateReserva rejeita tombstone, D16/A5b) e só depois mesclada — o mesmo
// arranjo de TestIntegration_ReservaVinculo_Tombstone_GravaCanonica.
func TestIntegration_ReservaCadeia_IdentidadeCanonicaNosSeteCaminhos(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-rcadeia")
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-rcadeia", Roles: roles()}
	const nomeCanonico = "Canônica Sete Caminhos"

	canonica := seedPessoa(t, client, nomeCanonico)
	fantasma := seedPessoa(t, client, "Fantasma Sete Caminhos")

	rsv, err := svc.CreateReserva(ctx, pr, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(fantasma),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	tombstonear(t, client, fantasma, canonica)

	// (1) Listagem.
	lista, err := svc.ListReservas(ctx, roles(), evID)
	if err != nil {
		t.Fatalf("ListReservas: %v", err)
	}
	if len(lista) != 1 || lista[0].Name != nomeCanonico {
		t.Fatalf("listagem: esperava nome canônico %q, veio %+v", nomeCanonico, lista)
	}

	// (2) RegisterPayment.
	paid, err := svc.RegisterPayment(ctx, pr, evID, rsv.ID, almoco.RegisterPaymentPayload{
		Payments: []almoco.Payment{{Method: "dinheiro", Amount: 100}},
	})
	if err != nil {
		t.Fatalf("RegisterPayment: %v", err)
	}
	if paid.Name != nomeCanonico {
		t.Errorf("RegisterPayment: name = %q, esperava %q", paid.Name, nomeCanonico)
	}

	// (3) RevokePayment.
	revoked, err := svc.RevokePayment(ctx, pr, evID, rsv.ID, 0, almoco.RevokePaymentPayload{
		ExpectedCount: 1, Expected: almoco.Payment{Method: "dinheiro", Amount: 100},
	})
	if err != nil {
		t.Fatalf("RevokePayment: %v", err)
	}
	if revoked.Name != nomeCanonico {
		t.Errorf("RevokePayment: name = %q, esperava %q", revoked.Name, nomeCanonico)
	}

	// Registrar de novo para ter algo a editar.
	if _, err := svc.RegisterPayment(ctx, pr, evID, rsv.ID, almoco.RegisterPaymentPayload{
		Payments: []almoco.Payment{{Method: "dinheiro", Amount: 200}},
	}); err != nil {
		t.Fatalf("RegisterPayment 2: %v", err)
	}

	// (4) EditPayment.
	edited, err := svc.EditPayment(ctx, pr, evID, rsv.ID, 0, almoco.EditPaymentPayload{
		ExpectedCount: 1, Expected: almoco.Payment{Method: "dinheiro", Amount: 200},
		Method: "square", Amount: 300,
	})
	if err != nil {
		t.Fatalf("EditPayment: %v", err)
	}
	if edited.Name != nomeCanonico {
		t.Errorf("EditPayment: name = %q, esperava %q", edited.Name, nomeCanonico)
	}

	// (5) SetCheckin.
	checked, err := svc.SetCheckin(ctx, pr, evID, rsv.ID)
	if err != nil {
		t.Fatalf("SetCheckin: %v", err)
	}
	if checked.Name != nomeCanonico {
		t.Errorf("SetCheckin: name = %q, esperava %q", checked.Name, nomeCanonico)
	}

	// (6) UnsetCheckin.
	unchecked, err := svc.UnsetCheckin(ctx, pr, evID, rsv.ID)
	if err != nil {
		t.Fatalf("UnsetCheckin: %v", err)
	}
	if unchecked.Name != nomeCanonico {
		t.Errorf("UnsetCheckin: name = %q, esperava %q", unchecked.Name, nomeCanonico)
	}

	// (7) DeleteReserva — o audit de cancelamento cita o nome CANÔNICO, nunca
	// o congelado do tombstone.
	if _, err := svc.DeleteReserva(ctx, pr, evID, rsv.ID); err != nil {
		t.Fatalf("DeleteReserva: %v", err)
	}
	cancelamento := auditDetalheParaAlvo(t, client, rsv.ID)
	if !strings.Contains(cancelamento, nomeCanonico) {
		t.Errorf("audit de cancelamento = %q, esperava conter o nome canônico %q", cancelamento, nomeCanonico)
	}
}

// (2) F3 — Pessoa apagada de verdade (não tombstone: o documento deixou de
// existir) não derruba mais nenhum dos seis caminhos quentes do balcão.
// Antes desta mordida, tx.Get(pessoas/{id}) com o documento ausente
// devolvia codes.NotFound tratado como erro hard → 500.
func TestIntegration_ReservaCadeia_PessoaApagadaNaoQuebraCaminhosQuentes(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-rf3")
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-rf3", Roles: roles()}

	pessoaID := seedPessoa(t, client, "Efêmera Sete Caminhos")
	rsv, err := svc.CreateReserva(ctx, pr, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaID),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	if _, err := client.Collection(pessoas.Collection).Doc(pessoaID).Delete(ctx); err != nil {
		t.Fatalf("delete pessoa: %v", err)
	}

	// (a) pagamento
	if _, err := svc.RegisterPayment(ctx, pr, evID, rsv.ID, almoco.RegisterPaymentPayload{
		Payments: []almoco.Payment{{Method: "dinheiro", Amount: 100}},
	}); err != nil {
		t.Fatalf("RegisterPayment com Pessoa apagada não deveria falhar: %v", err)
	}
	// (b) check-in
	if _, err := svc.SetCheckin(ctx, pr, evID, rsv.ID); err != nil {
		t.Fatalf("SetCheckin com Pessoa apagada não deveria falhar: %v", err)
	}
	// (c) edição de pagamento
	if _, err := svc.EditPayment(ctx, pr, evID, rsv.ID, 0, almoco.EditPaymentPayload{
		ExpectedCount: 1, Expected: almoco.Payment{Method: "dinheiro", Amount: 100},
		Method: "square", Amount: 150,
	}); err != nil {
		t.Fatalf("EditPayment com Pessoa apagada não deveria falhar: %v", err)
	}
	// (d) remoção de check-in
	if _, err := svc.UnsetCheckin(ctx, pr, evID, rsv.ID); err != nil {
		t.Fatalf("UnsetCheckin com Pessoa apagada não deveria falhar: %v", err)
	}
	// (e) estorno
	if _, err := svc.RevokePayment(ctx, pr, evID, rsv.ID, 0, almoco.RevokePaymentPayload{
		ExpectedCount: 1, Expected: almoco.Payment{Method: "square", Amount: 150},
	}); err != nil {
		t.Fatalf("RevokePayment com Pessoa apagada não deveria falhar: %v", err)
	}
	// (f) cancelamento
	if _, err := svc.DeleteReserva(ctx, pr, evID, rsv.ID); err != nil {
		t.Fatalf("DeleteReserva com Pessoa apagada não deveria falhar: %v", err)
	}
}

// (3) Cura de carona (A4): RegisterPayment já regrava o documento por outro
// motivo — o pessoaId tombstoneado é curado para o canônico na MESMA
// escrita, e o audit ganha o sufixo de cura.
func TestIntegration_ReservaCadeia_CuraNoRegisterPayment(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-rcura")
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-rcura", Roles: roles()}

	canonica := seedPessoa(t, client, "Canônica Cura")
	fantasma := seedPessoa(t, client, "Fantasma Cura")

	rsv, err := svc.CreateReserva(ctx, pr, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(fantasma),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	tombstonear(t, client, fantasma, canonica)

	if _, err := svc.RegisterPayment(ctx, pr, evID, rsv.ID, almoco.RegisterPaymentPayload{
		Payments: []almoco.Payment{{Method: "dinheiro", Amount: 100}},
	}); err != nil {
		t.Fatalf("RegisterPayment: %v", err)
	}

	snap, err := client.Collection("eventos").Doc(evID).Collection("reservas").Doc(rsv.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva pós-cura: %v", err)
	}
	if snap.Data()["pessoaId"] != canonica {
		t.Errorf("pessoaId persistido = %v, esperava curado para %q", snap.Data()["pessoaId"], canonica)
	}

	detalhe := auditDetalheParaAlvo(t, client, rsv.ID)
	if !strings.Contains(detalhe, "vínculo de pessoa atualizado para o registro canônico após mesclagem") {
		t.Errorf("audit = %q, esperava o sufixo de cura", detalhe)
	}
}

// (4) R7 — sem cura, o sufixo não aparece (nenhum teste de audit existente
// deveria mudar byte a byte).
func TestIntegration_ReservaCadeia_SemCuraSufixoAusente(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-rsemcura")
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-rsemcura", Roles: roles()}

	pessoaID := seedPessoa(t, client, "Já Canônica")
	rsv, err := svc.CreateReserva(ctx, pr, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaID),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	if _, err := svc.RegisterPayment(ctx, pr, evID, rsv.ID, almoco.RegisterPaymentPayload{
		Payments: []almoco.Payment{{Method: "dinheiro", Amount: 100}},
	}); err != nil {
		t.Fatalf("RegisterPayment: %v", err)
	}

	snap, err := client.Collection("eventos").Doc(evID).Collection("reservas").Doc(rsv.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva: %v", err)
	}
	if snap.Data()["pessoaId"] != pessoaID {
		t.Errorf("pessoaId persistido = %v, esperava inalterado %q", snap.Data()["pessoaId"], pessoaID)
	}

	detalhe := auditDetalheParaAlvo(t, client, rsv.ID)
	if strings.Contains(detalhe, "vínculo de pessoa atualizado para o registro canônico após mesclagem") {
		t.Errorf("audit = %q, NÃO deveria conter o sufixo de cura (nada foi curado)", detalhe)
	}
}

// (5) Cura no ramo NO-OP do UpdateReserva (Passo 5 — a metade que não é
// pagamento/check-in): editar itens sem tocar pessoaId no corpo também cura,
// porque o documento inteiro já vai ser regravado de qualquer forma.
func TestIntegration_ReservaCadeia_CuraNoRamoNoOpDoUpdateReserva(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-rcuranoop")
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-rcuranoop", Roles: roles()}

	canonica := seedPessoa(t, client, "Canônica NoOp")
	fantasma := seedPessoa(t, client, "Fantasma NoOp")

	rsv, err := svc.CreateReserva(ctx, pr, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(fantasma),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	tombstonear(t, client, fantasma, canonica)

	// PATCH sem pessoaId no corpo — só edita itens.
	updated, err := svc.UpdateReserva(ctx, pr, evID, rsv.ID, almoco.ReservaPayload{
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	if err != nil {
		t.Fatalf("UpdateReserva (no-op de vínculo): %v", err)
	}
	if updated.PessoaID != canonica {
		t.Errorf("PessoaID na resposta = %q, esperava curado para %q", updated.PessoaID, canonica)
	}

	snap, err := client.Collection("eventos").Doc(evID).Collection("reservas").Doc(rsv.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva pós-cura: %v", err)
	}
	if snap.Data()["pessoaId"] != canonica {
		t.Errorf("pessoaId persistido = %v, esperava curado para %q", snap.Data()["pessoaId"], canonica)
	}

	detalhe := auditDetalheParaAlvo(t, client, rsv.ID)
	if !strings.Contains(detalhe, "vínculo de pessoa atualizado para o registro canônico após mesclagem") {
		t.Errorf("audit = %q, esperava o sufixo de cura", detalhe)
	}
}

// (6) R1-B1 — cadeia irrecuperável (elo apagado no meio) NUNCA apaga o
// vínculo obrigatório: curarVinculo exige id resolvido não-vazio. Sem a
// guarda, gravar "" destruiria um campo obrigatório desde a P11 (AD-046) no
// caso degenerado, silenciosamente.
func TestIntegration_ReservaCadeia_CadeiaIrrecuperavelNaoApagaVinculo(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-rirrec")
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-rirrec", Roles: roles()}

	pessoaA := seedPessoa(t, client, "Elo Quebrado")
	rsv, err := svc.CreateReserva(ctx, pr, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaA),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	// mergedInto aponta para um id que nunca existiu — elo apagado.
	tombstonear(t, client, pessoaA, "id-inexistente-nunca-criado")

	if _, err := svc.RegisterPayment(ctx, pr, evID, rsv.ID, almoco.RegisterPaymentPayload{
		Payments: []almoco.Payment{{Method: "dinheiro", Amount: 100}},
	}); err != nil {
		t.Fatalf("RegisterPayment com cadeia irrecuperável não deveria falhar: %v", err)
	}

	snap, err := client.Collection("eventos").Doc(evID).Collection("reservas").Doc(rsv.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva: %v", err)
	}
	if snap.Data()["pessoaId"] != pessoaA {
		t.Errorf("pessoaId persistido = %v, esperava PRESERVADO %q (cadeia irrecuperável nunca apaga)", snap.Data()["pessoaId"], pessoaA)
	}
}
