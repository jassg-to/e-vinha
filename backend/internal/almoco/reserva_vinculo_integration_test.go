package almoco_test

// Integration tests do vínculo editável (P10) na reserva — exigem emulator
// Firestore em localhost:8080. Skip quando inalcançável (via newTestClient).
// Arquivo próprio (não inflar reserva_integration_test.go, 1434 linhas —
// Architect.md §Arquivos a criar).
//
// Helpers reusados de reserva_integration_test.go / service_integration_test.go /
// service_test.go, mesmo pacote almoco_test: newTestClient, clearCollection,
// roles/almocoRoles, fullCreate, dateOffset, seedPessoa, rawID, expectHTTPError.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// auditDetalheParaAlvo devolve o "action" do audit doc mais recente (por
// campo "timestamp", não pela ordem de iteração — Documents(ctx).GetAll() do
// Firestore NÃO garante ordem cronológica; iterar e sobrescrever "latest" às
// cegas produziu falha intermitente real neste arquivo) cujo targetId bate
// com o dado. Usado para pinar que a mutação e o audit saíram da mesma
// transação (AD-002) e que a menção de vínculo aparece/some conforme o
// predicado de mudança efetiva.
func auditDetalheParaAlvo(t *testing.T, client *firestore.Client, targetID string) string {
	t.Helper()
	ctx := context.Background()
	snaps, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	var latest string
	var latestAt time.Time
	for _, s := range snaps {
		if s.Data()["targetId"] != targetID {
			continue
		}
		ts, _ := s.Data()["timestamp"].(time.Time)
		a, ok := s.Data()["action"].(string)
		if !ok {
			continue
		}
		if latest == "" || ts.After(latestAt) {
			latest = a
			latestAt = ts
		}
	}
	return latest
}

func countAuditFor(t *testing.T, client *firestore.Client, targetID string) int {
	t.Helper()
	ctx := context.Background()
	snaps, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	n := 0
	for _, s := range snaps {
		if s.Data()["targetId"] == targetID {
			n++
		}
	}
	return n
}

func setupEventoEReservaVinculo(t *testing.T, client *firestore.Client, actorUID string) (svc *almoco.Service, eventoID string) {
	t.Helper()
	ctx := context.Background()
	svc = almoco.NewService(client)
	ev, err := svc.CreateEvento(ctx, pessoas.Principal{PessoaID: actorUID, Roles: roles()}, fullCreate(dateOffset(t, 30)))
	if err != nil {
		t.Fatalf("CreateEvento: %v", err)
	}
	return svc, ev.ID
}

// --- troca ---

func TestIntegration_ReservaVinculo_Troca(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-vtroca")
	ctx := context.Background()

	pessoaA := seedPessoa(t, client, "Pessoa A")
	pessoaB := seedPessoa(t, client, "Pessoa B")

	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-vtroca", Roles: roles()}, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaA),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	updated, err := svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-vtroca", Roles: roles()}, evID, rsv.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaB),
	})
	if err != nil {
		t.Fatalf("UpdateReserva (troca): %v", err)
	}
	if updated.PessoaID != pessoaB {
		t.Errorf("PessoaID = %q, esperava %q (pessoaB)", updated.PessoaID, pessoaB)
	}
	snap, err := client.Collection("eventos").Doc(evID).Collection("reservas").Doc(rsv.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva: %v", err)
	}
	if snap.Data()["pessoaId"] != pessoaB {
		t.Errorf("persisted pessoaId = %v, esperava %s", snap.Data()["pessoaId"], pessoaB)
	}
	detalhe := auditDetalheParaAlvo(t, client, rsv.ID)
	if detalhe == "" {
		t.Fatal("audit ausente para a reserva após a troca")
	}
	if !strings.Contains(detalhe, "vínculo") {
		t.Errorf("audit detalhe = %q, esperava menção de vínculo", detalhe)
	}
}

// --- adoção de órfã ---

// seedReservaOrfa grava direto no Firestore uma reserva com pessoaId="" —
// P11 torna esse estado inalcançável via CreateReserva (vínculo obrigatório
// na criação), mas ele continua existindo defensivamente em documento
// pré-P11 restaurado de backup (Analyst.md, edge case "Reserva antiga sem
// vínculo"). O caminho de ADOÇÃO via PATCH continua válido para esse caso —
// só a maneira de chegar ao estado órfão mudou.
func seedReservaOrfa(t *testing.T, client *firestore.Client, evID string) string {
	t.Helper()
	ctx := context.Background()
	ref := client.Collection("eventos").Doc(evID).Collection("reservas").NewDoc()
	now := time.Now().UTC()
	if _, err := ref.Set(ctx, map[string]interface{}{
		"pessoaId":     "",
		"items":        []interface{}{map[string]interface{}{"type": "tradicional", "categoria": "adulto", "quantidade": 1, "notes": ""}},
		"productItems": []interface{}{},
		"extraCharge":  0,
		"payments":     []interface{}{},
		"checkedInAt":  nil,
		"createdAt":    now,
		"createdBy":    "seed",
		"updatedAt":    now,
	}); err != nil {
		t.Fatalf("seedReservaOrfa: %v", err)
	}
	return ref.ID
}

func TestIntegration_ReservaVinculo_AdocaoDeOrfa(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-vadocao")
	ctx := context.Background()

	pessoaA := seedPessoa(t, client, "Pessoa Adotante")
	reservaID := seedReservaOrfa(t, client, evID)

	updated, err := svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-vadocao", Roles: roles()}, evID, reservaID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaA),
	})
	if err != nil {
		t.Fatalf("UpdateReserva (adoção): %v", err)
	}
	if updated.PessoaID != pessoaA {
		t.Errorf("PessoaID = %q, esperava %q (adoção)", updated.PessoaID, pessoaA)
	}
	detalhe := auditDetalheParaAlvo(t, client, reservaID)
	if !strings.Contains(detalhe, "vínculo") {
		t.Errorf("audit detalhe = %q, esperava menção de vínculo na adoção", detalhe)
	}
}

// --- desvínculo ---

func TestIntegration_ReservaVinculo_Desvinculo(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-vdesv")
	ctx := context.Background()

	pessoaA := seedPessoa(t, client, "Pessoa A")

	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-vdesv", Roles: roles()}, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaA),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	auditCountAntes := countAuditFor(t, client, rsv.ID)

	// P11 revoga o desvínculo que a P10 entregava: null/"" no PATCH passa a
	// ser 400 "pessoa é obrigatória", sem escrita nenhuma — mesmo padrão do
	// agendamento desde a P7 (Analyst Q7). Era o último caminho de reserva
	// órfã depois de POST e divisão fecharem.
	_, err = svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-vdesv", Roles: roles()}, evID, rsv.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: json.RawMessage(`null`),
	})
	expectHTTPError(t, err, 400)
	if he, ok := err.(*almoco.HTTPError); ok && he.Message != "pessoa é obrigatória" {
		t.Errorf("mensagem = %q, esperava %q", he.Message, "pessoa é obrigatória")
	}

	// Reler o documento: pessoaId continua o de antes — nenhuma escrita.
	snap, err := client.Collection("eventos").Doc(evID).Collection("reservas").Doc(rsv.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva: %v", err)
	}
	if snap.Data()["pessoaId"] != pessoaA {
		t.Errorf("persisted pessoaId = %v, esperava preservado %q (400 não deve escrever)", snap.Data()["pessoaId"], pessoaA)
	}
	if got := countAuditFor(t, client, rsv.ID); got != auditCountAntes {
		t.Errorf("audit count = %d, esperava %d (nenhum audit novo após 400)", got, auditCountAntes)
	}
}

// --- omissão preserva (sem mencionar pessoa no audit) ---

func TestIntegration_ReservaVinculo_OmissaoPreservaSemAuditDePessoa(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-vomit")
	ctx := context.Background()

	pessoaA := seedPessoa(t, client, "Pessoa A")

	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-vomit", Roles: roles()}, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaA),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	// PATCH sem pessoaId no payload: editar só os itens. Vínculo preservado.
	updated, err := svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-vomit", Roles: roles()}, evID, rsv.ID, almoco.ReservaPayload{
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	if err != nil {
		t.Fatalf("UpdateReserva (omissão): %v", err)
	}
	if updated.PessoaID != pessoaA {
		t.Errorf("PessoaID = %q, esperava preservado %q", updated.PessoaID, pessoaA)
	}
	detalhe := auditDetalheParaAlvo(t, client, rsv.ID)
	if strings.Contains(detalhe, "vínculo") {
		t.Errorf("audit detalhe = %q, NÃO deveria mencionar vínculo (omissão preserva)", detalhe)
	}
}

// --- pessoaId inexistente → 400, reserva intacta ---

func TestIntegration_ReservaVinculo_Inexistente400_ReservaIntacta(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-v404")
	ctx := context.Background()

	pessoaA := seedPessoa(t, client, "Pessoa A")

	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-v404", Roles: roles()}, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaA),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	auditCountAntes := countAuditFor(t, client, rsv.ID)

	_, err = svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-v404", Roles: roles()}, evID, rsv.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID("nao-existe"),
	})
	expectHTTPError(t, err, 400)

	// P11: name/contact deixaram de ser persistidos no documento — a prova de
	// "reserva intacta" passa a ser só o pessoaId (e a ausência de audit novo),
	// não mais um campo "name" que o documento não carrega.
	snap, err := client.Collection("eventos").Doc(evID).Collection("reservas").Doc(rsv.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get reserva: %v", err)
	}
	if snap.Data()["pessoaId"] != pessoaA {
		t.Errorf("reserva deveria ficar intacta (pessoaId=%s), veio %v", pessoaA, snap.Data()["pessoaId"])
	}
	if got := countAuditFor(t, client, rsv.ID); got != auditCountAntes {
		t.Errorf("audit count = %d, esperava %d (nenhum audit novo após 400)", got, auditCountAntes)
	}
}

// --- tombstone → grava a canônica ---

func TestIntegration_ReservaVinculo_Tombstone_GravaCanonica(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-vts")
	ctx := context.Background()

	canonica := seedPessoa(t, client, "Canônica")
	fantasma := seedPessoa(t, client, "Fantasma")
	if _, err := client.Collection("pessoas").Doc(fantasma).Update(ctx, []firestore.Update{
		{Path: "mergedInto", Value: canonica},
	}); err != nil {
		t.Fatalf("tombstoning pessoa: %v", err)
	}

	pessoaAntiga := seedPessoa(t, client, "Antiga")
	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-vts", Roles: roles()}, evID, almoco.ReservaPayload{
		PessoaID: rawID(pessoaAntiga),
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}

	updated, err := svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-vts", Roles: roles()}, evID, rsv.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(fantasma),
	})
	if err != nil {
		t.Fatalf("UpdateReserva com pessoaId tombstoned deveria RESOLVER, não rejeitar: %v", err)
	}
	if updated.PessoaID != canonica {
		t.Errorf("PessoaID = %q, esperava a canônica %q (nunca o tombstone)", updated.PessoaID, canonica)
	}
}

// --- 409 soft sem force, passa com force ---

func TestIntegration_ReservaVinculo_409SemForce_PassaComForce(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-v409")
	ctx := context.Background()

	pessoaC := seedPessoa(t, client, "Pessoa Compartilhada")
	pessoaSegunda := seedPessoa(t, client, "Pessoa Segunda")

	// reserva A já vinculada a pessoaC
	if _, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-v409", Roles: roles()}, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaC),
	}); err != nil {
		t.Fatalf("CreateReserva A: %v", err)
	}

	// reserva B, vinculada a outra Pessoa (vínculo obrigatório na criação, P11)
	rsvB, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-v409", Roles: roles()}, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaSegunda),
	})
	if err != nil {
		t.Fatalf("CreateReserva B: %v", err)
	}

	// tentar vincular B a pessoaC sem force → 409
	_, err = svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-v409", Roles: roles()}, evID, rsvB.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaC),
	})
	expectHTTPError(t, err, 409)
	if he, ok := err.(*almoco.HTTPError); ok && he.Message != "já existe uma reserva vinculada a esta pessoa neste evento" {
		t.Errorf("mensagem = %q, esperava a mensagem de pessoa duplicada", he.Message)
	}

	// com force:true, passa
	updated, err := svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-v409", Roles: roles()}, evID, rsvB.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaC),
		Force:    true,
	})
	if err != nil {
		t.Fatalf("UpdateReserva com force: %v", err)
	}
	if updated.PessoaID != pessoaC {
		t.Errorf("PessoaID = %q, esperava %q (force)", updated.PessoaID, pessoaC)
	}
}

// TestIntegration_ReservaVinculo_JanelaAceita_TombstoneNaoCuradoEscapaDoAviso409
// fixa a janela aceita do aviso de duplicidade (A8/F6, Passo 23,
// catalogo-pessoas-consistencia P12) como comportamento ESPERADO, não bug: a
// checagem de pessoaId duplicado em CreateReserva/UpdateReserva compara o
// pessoaId CRU persistido, não a identidade canônica resolvida — reserva A
// vinculada a um tombstone ainda não curado escapa do aviso quando reserva B
// é criada com o id CANÔNICO direto, porque fantasma != canonica na
// comparação crua, mesmo os dois resolvendo à mesma Pessoa. A cura (A4) fecha
// esta janela com o uso; pagar N leituras para fechá-la no caminho mais
// quente do balcão foi decisão explícita da dona (2026-08-19, Architect.md
// §A8) — este teste existe para que um leitor futuro não "console" isso.
func TestIntegration_ReservaVinculo_JanelaAceita_TombstoneNaoCuradoEscapaDoAviso409(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-vjanela")
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-vjanela", Roles: roles()}

	canonica := seedPessoa(t, client, "Janela Canônica")
	fantasma := seedPessoa(t, client, "Janela Fantasma")

	// reserva A vinculada ao registro AINDA VIVO (CreateReserva rejeita
	// tombstone, D16/A5b) — só depois ele é absorvido pela canônica, e o
	// pessoaId persistido em A continua sendo o do tombstone (não curado:
	// nenhum pagamento/check-in/PATCH aconteceu em A desde a mesclagem).
	if _, err := svc.CreateReserva(ctx, pr, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(fantasma),
	}); err != nil {
		t.Fatalf("CreateReserva A: %v", err)
	}
	tombstonear(t, client, fantasma, canonica)

	// reserva B, criada com o id CANÔNICO direto (a mesma Pessoa que A
	// resolveria, se a checagem atravessasse a cadeia) — sem force, e SEM
	// 409: a comparação é pessoaId cru (fantasma) contra pessoaId cru
	// (canonica), e eles são strings diferentes.
	rsvB, err := svc.CreateReserva(ctx, pr, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(canonica),
	})
	if err != nil {
		t.Fatalf("CreateReserva B com id canônico não deveria disparar 409 (janela aceita, A8/F6): %v", err)
	}
	if rsvB.PessoaID != canonica {
		t.Errorf("PessoaID de B = %q, esperava %q", rsvB.PessoaID, canonica)
	}
}

// --- editar itens de reserva já vinculada não dispara o 409 (Passo 4 Done) ---

func TestIntegration_ReservaVinculo_EditarItensDeVinculadaNaoDisparaAviso(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-vnoop")
	ctx := context.Background()

	pessoaE := seedPessoa(t, client, "Pessoa E")

	// duas reservas já vinculadas à MESMA pessoa via force na criação —
	// estado legítimo pós-merge (BR-ALM-RSV-028 nota).
	rsvA, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-vnoop", Roles: roles()}, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaE),
	})
	if err != nil {
		t.Fatalf("CreateReserva A: %v", err)
	}
	if _, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-vnoop", Roles: roles()}, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaE),
		Force:    true,
	}); err != nil {
		t.Fatalf("CreateReserva B (force): %v", err)
	}

	// editar só os itens da reserva A, sem tocar pessoaId — não deve 409.
	updated, err := svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-vnoop", Roles: roles()}, evID, rsvA.ID, almoco.ReservaPayload{
		Items: []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}},
	})
	if err != nil {
		t.Fatalf("editar itens de reserva vinculada não deveria disparar 409: %v", err)
	}
	if updated.PessoaID != pessoaE {
		t.Errorf("PessoaID = %q, esperava preservado %q", updated.PessoaID, pessoaE)
	}
}

// --- troca com check-in/pagamentos registrados é permitida ---

func TestIntegration_ReservaVinculo_ComCheckInEPagamentos_Permitido(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc, evID := setupEventoEReservaVinculo(t, client, "uid-vfin")
	ctx := context.Background()

	pessoaA := seedPessoa(t, client, "Pessoa A")
	pessoaB := seedPessoa(t, client, "Pessoa B")

	rsv, err := svc.CreateReserva(ctx, pessoas.Principal{PessoaID: "uid-vfin", Roles: roles()}, evID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaA),
	})
	if err != nil {
		t.Fatalf("CreateReserva: %v", err)
	}
	if _, err := svc.SetCheckin(ctx, pessoas.Principal{PessoaID: "uid-vfin", Roles: roles()}, evID, rsv.ID); err != nil {
		t.Fatalf("SetCheckin: %v", err)
	}
	if _, err := svc.RegisterPayment(ctx, pessoas.Principal{PessoaID: "uid-vfin", Roles: roles()}, evID, rsv.ID,
		almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 2500}}}); err != nil {
		t.Fatalf("RegisterPayment: %v", err)
	}

	updated, err := svc.UpdateReserva(ctx, pessoas.Principal{PessoaID: "uid-vfin", Roles: roles()}, evID, rsv.ID, almoco.ReservaPayload{
		Items:    []almoco.ReservaItemPayload{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}},
		PessoaID: rawID(pessoaB),
	})
	if err != nil {
		t.Fatalf("troca de vínculo com check-in/pagamentos deveria ser permitida: %v", err)
	}
	if updated.PessoaID != pessoaB {
		t.Errorf("PessoaID = %q, esperava %q", updated.PessoaID, pessoaB)
	}
	if updated.CheckedInAt == nil {
		t.Error("check-in deveria continuar setado após a troca de vínculo")
	}
	if len(updated.Payments) != 1 {
		t.Errorf("payments = %d, esperava 1 preservado após a troca de vínculo", len(updated.Payments))
	}
}
