package almoco_test

// Integration tests do contrato novo de vínculo obrigatório no Almoço (P11) —
// exigem emulator Firestore em localhost:8080. Skip quando inalcançável (via
// newTestClient). Arquivo próprio: reserva_integration_test.go já tem 47
// literais de payload migrados e reserva_vinculo_integration_test.go é da
// P10 (Architect.md §Arquivos a criar).
//
// Helpers reusados de reserva_integration_test.go / reserva_vinculo_integration_test.go,
// mesmo pacote almoco_test: newTestClient, clearCollection, roles, fullCreate,
// dateOffset, seedPessoa, rawID, expectHTTPError, auditDetalheParaAlvo.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// (a) POST sem pessoaId resolvido (ausente/null/""/"   ") → 400
// "pessoa é obrigatória", e nenhuma reserva é criada.
func TestIntegration_PessoaObrigatoria_POST_Rejeita(t *testing.T) {
	cases := []struct {
		name string
		raw  json.RawMessage
	}{
		{"ausente", nil},
		{"null", json.RawMessage(`null`)},
		{"vazio", json.RawMessage(`""`)},
		{"somente espaços", json.RawMessage(`"   "`)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client := newTestClient(t)
			defer client.Close()
			clearCollection(t, client, "eventos")
			clearCollection(t, client, "audit")
			svc := almoco.NewService(client)
			ctx := context.Background()

			ev, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-pobr", Roles: roles()}, fullCreate(dateOffset(t, 30)))
			if err != nil {
				t.Fatalf("CreateEvento: %v", err)
			}

			_, err = svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-pobr", Roles: roles()}, ev.ID, almoco.ReservaPayload{
				Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
				PessoaID: c.raw,
			})
			expectHTTPError(t, err, 400)
			if he, ok := err.(*almoco.HTTPError); ok && he.Message != "pessoa é obrigatória" {
				t.Errorf("mensagem = %q, esperava %q", he.Message, "pessoa é obrigatória")
			}

			snaps, err := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Documents(ctx).GetAll()
			if err != nil {
				t.Fatalf("listar reservas: %v", err)
			}
			if len(snaps) != 0 {
				t.Errorf("esperava 0 reservas após 400, veio %d", len(snaps))
			}
		})
	}
}

// (b) PATCH com null/"" → 400 "pessoa é obrigatória", documento intacto —
// não há mais caminho de desvínculo (P11 revoga a P10).
func TestIntegration_PessoaObrigatoria_PATCH_Rejeita(t *testing.T) {
	cases := []struct {
		name string
		raw  json.RawMessage
	}{
		{"null", json.RawMessage(`null`)},
		{"vazio", json.RawMessage(`""`)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client := newTestClient(t)
			defer client.Close()
			clearCollection(t, client, "eventos")
			clearCollection(t, client, "audit")
			clearCollection(t, client, "pessoas")
			svc := almoco.NewService(client)
			ctx := context.Background()

			ev, _ := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: "uid-pobrp", Roles: roles()}, fullCreate(dateOffset(t, 30)))
			pessoaID := seedPessoa(t, client, "Estável")
			rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-pobrp", Roles: roles()}, ev.ID, almoco.ReservaPayload{
				Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
				PessoaID: rawID(pessoaID),
			})
			if err != nil {
				t.Fatalf("CreateReserva: %v", err)
			}
			auditCountAntes := countAuditFor(t, client, rsv.ID)

			_, err = svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-pobrp", Roles: roles()}, ev.ID, rsv.ID, almoco.ReservaPayload{
				Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
				PessoaID: c.raw,
			})
			expectHTTPError(t, err, 400)
			if he, ok := err.(*almoco.HTTPError); ok && he.Message != "pessoa é obrigatória" {
				t.Errorf("mensagem = %q, esperava %q", he.Message, "pessoa é obrigatória")
			}

			snap, err := client.Collection("eventos").Doc(ev.ID).Collection("reservas").Doc(rsv.ID).Get(ctx)
			if err != nil {
				t.Fatalf("get reserva: %v", err)
			}
			if snap.Data()["pessoaId"] != pessoaID {
				t.Errorf("pessoaId persistido = %v, esperava preservado %q (400 não escreve)", snap.Data()["pessoaId"], pessoaID)
			}
			if got := countAuditFor(t, client, rsv.ID); got != auditCountAntes {
				t.Errorf("audit count = %d, esperava %d (nenhum audit novo após 400)", got, auditCountAntes)
			}
		})
	}
}

// (c) name/contact da resposta vêm da Pessoa vinculada em TODOS os caminhos
// que devolvem uma Reserva: criação, edição, listagem, pagamento e check-in —
// cinco asserções, uma por caminho, porque é exatamente onde um join
// esquecido passa despercebido (Architect §Abordagem 4).
func TestIntegration_PessoaObrigatoria_IdentidadeResolvidaEmTodosOsCaminhos(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-pident", Roles: roles()}

	ev, _ := svc.CreateEvento(ctx, pr, fullCreate(dateOffset(t, 30)))
	pessoaID := seedPessoa(t, client, "Identidade Viva")

	// (1) criação
	rsv, err := svc.CreateReserva(ctx, pr, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaID),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	if rsv.Name != "Identidade Viva" {
		t.Errorf("criação: name = %q, esperava %q", rsv.Name, "Identidade Viva")
	}

	// (2) edição (pessoaId ausente = no-op; identidade resolvida mesmo assim)
	updated, err := svc.UpdateReserva(ctx, pr, ev.ID, rsv.ID, almoco.ReservaPayload{
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	if err != nil {
		t.Fatalf("UpdateReserva: %v", err)
	}
	if updated.Name != "Identidade Viva" {
		t.Errorf("edição: name = %q, esperava %q", updated.Name, "Identidade Viva")
	}

	// (3) listagem
	lista, err := svc.ListReservas(ctx, roles(), ev.ID)
	if err != nil {
		t.Fatalf("ListReservas: %v", err)
	}
	if len(lista) != 1 || lista[0].Name != "Identidade Viva" {
		t.Fatalf("listagem: esperava 1 reserva com name %q, veio %+v", "Identidade Viva", lista)
	}

	// (4) pagamento
	paid, err := svc.RegisterPayment(ctx, pr, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 500}}})
	if err != nil {
		t.Fatalf("RegisterPayment: %v", err)
	}
	if paid.Name != "Identidade Viva" {
		t.Errorf("pagamento: name = %q, esperava %q", paid.Name, "Identidade Viva")
	}

	// (5) check-in
	checked, err := svc.SetCheckin(ctx, pr, ev.ID, rsv.ID)
	if err != nil {
		t.Fatalf("SetCheckin: %v", err)
	}
	if checked.Name != "Identidade Viva" {
		t.Errorf("check-in: name = %q, esperava %q", checked.Name, "Identidade Viva")
	}
}

// (d) Pessoa apagada depois da criação → placeholder de identidade ausente,
// nunca string vazia — em TRÊS caminhos, não só a listagem (Passo 21,
// catalogo-pessoas-consistencia P12): antes desta mordida ListReservas já
// tolerava o vínculo órfão (era o único caminho que já funcionava, D1/join
// tolerante do próprio pacote), mas RegisterPayment/SetCheckin faziam
// tx.Get(pessoas/{id}) cru e devolviam 500 (codes.NotFound tratado como erro
// hard, F3). Este teste falharia com 500 nos dois novos caminhos se o
// Passo 3 (migração dos 7 sites para ResolveChainSoft) fosse revertido —
// é o que o Done: exige.
func TestIntegration_PessoaObrigatoria_PessoaApagadaDepois_Placeholder(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-porf", Roles: roles()}

	ev, _ := svc.CreateEvento(ctx, pr, fullCreate(dateOffset(t, 30)))
	pessoaID := seedPessoa(t, client, "Efêmera")
	rsv, err := svc.CreateReserva(ctx, pr, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaID),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	if _, err := client.Collection("pessoas").Doc(pessoaID).Delete(ctx); err != nil {
		t.Fatalf("delete pessoa: %v", err)
	}

	// (d1) listagem.
	lista, err := svc.ListReservas(ctx, roles(), ev.ID)
	if err != nil {
		t.Fatalf("ListReservas: %v", err)
	}
	if len(lista) != 1 {
		t.Fatalf("esperava 1 reserva, veio %d", len(lista))
	}
	if lista[0].Name != "(pessoa não encontrada)" {
		t.Errorf("name = %q, esperava o placeholder de identidade ausente", lista[0].Name)
	}
	if lista[0].Contact != "" {
		t.Errorf("contact = %q, esperava vazio junto com o placeholder", lista[0].Contact)
	}
	if lista[0].ID != rsv.ID {
		t.Errorf("id da reserva listada = %q, esperava %q", lista[0].ID, rsv.ID)
	}

	// (d2) pagamento — antes desta mordida, tx.Get cru devolvia
	// codes.NotFound tratado como erro hard, e este caminho quebrava com 500.
	paid, err := svc.RegisterPayment(ctx, pr, ev.ID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 100}}})
	if err != nil {
		t.Fatalf("RegisterPayment com Pessoa apagada não deveria ser 500: %v", err)
	}
	if paid.Name != "(pessoa não encontrada)" {
		t.Errorf("RegisterPayment: name = %q, esperava o placeholder", paid.Name)
	}

	// (d3) check-in — mesmo defeito do (d2), caminho diferente.
	checked, err := svc.SetCheckin(ctx, pr, ev.ID, rsv.ID)
	if err != nil {
		t.Fatalf("SetCheckin com Pessoa apagada não deveria ser 500: %v", err)
	}
	if checked.Name != "(pessoa não encontrada)" {
		t.Errorf("SetCheckin: name = %q, esperava o placeholder", checked.Name)
	}
}

// (e) audit citando o nome resolvido, no mesmo commit da mutação (AD-002) —
// incluindo o audit de CANCELAMENTO (DELETE, Passo 6b): hoje NENHUM teste do
// repo asserta esse texto (R2-B2), e é a única coisa que impediria a
// regressão (audit gravando nome vazio) de voltar em silêncio.
func TestIntegration_PessoaObrigatoria_AuditCitaNomeResolvido(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := almoco.NewService(client)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-paud", Roles: roles()}

	ev, _ := svc.CreateEvento(ctx, pr, fullCreate(dateOffset(t, 30)))
	pessoaID := seedPessoa(t, client, "Auditável")
	rsv, err := svc.CreateReserva(ctx, pr, ev.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaID),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	criacao := auditDetalheParaAlvo(t, client, rsv.ID)
	if !strings.Contains(criacao, "Auditável") {
		t.Errorf("audit de criação = %q, esperava conter o nome resolvido", criacao)
	}

	if _, err := svc.DeleteReserva(ctx, pr, ev.ID, rsv.ID); err != nil {
		t.Fatalf("DeleteReserva: %v", err)
	}
	cancelamento := auditDetalheParaAlvo(t, client, rsv.ID)
	if !strings.Contains(cancelamento, "reserva cancelada em evento") {
		t.Fatalf("audit de cancelamento = %q, esperava mencionar o cancelamento", cancelamento)
	}
	if strings.HasSuffix(cancelamento, ": ") {
		t.Errorf("audit de cancelamento = %q termina em nome vazio — join esquecido no DeleteReserva (R2-B2)", cancelamento)
	}
	if !strings.Contains(cancelamento, "Auditável") {
		t.Errorf("audit de cancelamento = %q, esperava conter o nome resolvido %q", cancelamento, "Auditável")
	}
}
