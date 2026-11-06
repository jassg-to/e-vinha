package atendimento_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/carga"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
	"github.com/jassg-to/e-vinha/backend/internal/testsupport"
)

// Integration tests que exercitam transações e capacidade de slot. Exigem o
// emulador Firestore em localhost:8080 e dão Skip quando inalcançável. Rodar
// com FIRESTORE_EMULATOR_HOST setado (AD-011 — via `just test`). Testes de
// permissão/validação puros vivem em service_test.go e rodam incondicionalmente.

// newTestClient conecta ao emulador Firestore. Skip quando inalcançável.
func newTestClient(t *testing.T) *firestore.Client {
	t.Helper()
	return testsupport.NewClient(t)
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

// wednesdayDate devolve a próxima quarta-feira (hoje, se hoje já for quarta)
// em America/Toronto, formato YYYY-MM-DD — BR-AF-AGD-001.
func wednesdayDate(t *testing.T) string {
	t.Helper()
	now := torontoNow(t)
	offset := (int(time.Wednesday) - int(now.Weekday()) + 7) % 7
	return now.AddDate(0, 0, offset).Format("2006-01-02")
}

// todayTorontoDate devolve a data de hoje em America/Toronto — usado para
// criar walk-ins (que não podem ter data futura) antes de movê-los via PATCH.
func todayTorontoDate(t *testing.T) string {
	t.Helper()
	return torontoNow(t).Format("2006-01-02")
}

func torontoNow(t *testing.T) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("America/Toronto")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	return time.Now().In(loc)
}

// seedPessoa cria uma Pessoa mínima no catálogo (name/nameFold/contact/phoneKey)
// para satisfazer o vínculo pessoaId agora obrigatório em CreateAgendamento —
// devolve o ID gerado. Boilerplate compartilhado entre os testes que não
// exercitam a identidade em si, só precisam de um pessoaId válido.
func seedPessoa(t *testing.T, client *firestore.Client, name, contact string) string {
	t.Helper()
	ctx := context.Background()
	ref := client.Collection(pessoas.Collection).NewDoc()
	if _, err := ref.Set(ctx, map[string]interface{}{
		"name":     name,
		"nameFold": strings.ToLower(name),
		"contact":  contact,
		"phoneKey": contact,
	}); err != nil {
		t.Fatalf("seedPessoa(%s): %v", name, err)
	}
	return ref.ID
}

// BR-AF-AGD-003 virou aviso de UI (AD-072): a API aceita o 3º e o 4º no mesmo (date, slot).
func TestIntegration_CreateAgendamento_TerceiroEQuartoNoMesmoSlot_Aceita(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	for i := 0; i < 2; i++ {
		_, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
			atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:10"), PessoaID: seedPessoa(t, client, "Pessoa", "")})
		if err != nil {
			t.Fatalf("CreateAgendamento #%d: %v", i+1, err)
		}
	}

	for i, nome := range []string{"Terceira Pessoa", "Quarta Pessoa"} {
		if _, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
			atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:10"), PessoaID: seedPessoa(t, client, nome, "")}); err != nil {
			t.Fatalf("CreateAgendamento #%d acima do recomendado deveria ser aceito: %v", i+3, err)
		}
	}

	list, err := svc.ListAgendamentos(ctx, atendimentoRoles(), date, false)
	if err != nil {
		t.Fatalf("ListAgendamentos: %v", err)
	}
	n := 0
	for _, ag := range list {
		if ag.Slot == "18:10" {
			n++
		}
	}
	if n != 4 {
		t.Errorf("agendamentos em 18:10 = %d, esperava 4 (sem teto)", n)
	}
}

func TestIntegration_CreateAgendamento_AuditInSameTx(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	ag, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("19:00"), PessoaID: seedPessoa(t, client, "Pessoa", "")})
	if err != nil {
		t.Fatalf("CreateAgendamento: %v", err)
	}

	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(audits) != 1 {
		t.Fatalf("esperava 1 audit, veio %d", len(audits))
	}
	data := audits[0].Data()
	if data["entityType"] != "agendamento" {
		t.Errorf("entityType = %v, esperava agendamento", data["entityType"])
	}
	if data["targetId"] != ag.ID {
		t.Errorf("targetId = %v, esperava %s", data["targetId"], ag.ID)
	}
}

// AD-072: mover para um slot que já tem 2 é aceito (o aviso é só de UI).
func TestIntegration_UpdateAgendamento_MoverParaSlotComDois_Aceita(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	for i := 0; i < 2; i++ {
		_, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
			atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("19:30"), PessoaID: seedPessoa(t, client, "Pessoa", "")})
		if err != nil {
			t.Fatalf("CreateAgendamento #%d: %v", i+1, err)
		}
	}

	// Walk-in criado hoje (data futura seria rejeitada na criação), depois
	// tentamos movê-lo via PATCH pro slot da quarta-feira já cheio.
	walkin, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: todayTorontoDate(t), Walkin: true, PessoaID: seedPessoa(t, client, "Walk-in", "")})
	if err != nil {
		t.Fatalf("CreateAgendamento walk-in: %v", err)
	}

	got, err := svc.UpdateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()}, walkin.ID,
		atendimento.UpdateAgendamentoPayload{
			Date:   strPtr(date),
			Slot:   json.RawMessage(`"19:30"`),
			Status: strPtr("agendado"),
		})
	if err != nil {
		t.Fatalf("mover para slot com 2 deveria ser aceito: %v", err)
	}
	if got.Slot != "19:30" || got.Date != date {
		t.Errorf("retorno = (%s, %s), esperava (%s, 19:30)", got.Date, got.Slot, date)
	}
}

// Editar só notas de um agendamento num slot com 2 continua aceito (regressão;
// desde AD-072 não há mais contagem no backend).
func TestIntegration_UpdateAgendamento_NotasNumSlotComDois_Aceita(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	a, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:10"), PessoaID: seedPessoa(t, client, "A", "")})
	if err != nil {
		t.Fatalf("CreateAgendamento A: %v", err)
	}
	_, err = svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:10"), PessoaID: seedPessoa(t, client, "B", "")})
	if err != nil {
		t.Fatalf("CreateAgendamento B: %v", err)
	}

	// Edita A (notes) sem mudar date/slot/status — slot com 2 — edição aceita.
	_, err = svc.UpdateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()}, a.ID,
		atendimento.UpdateAgendamentoPayload{Notes: json.RawMessage(`"nota qualquer"`)})
	if err != nil {
		t.Fatalf("UpdateAgendamento deveria ser aceito: %v", err)
	}
}

// AD-072: reativar um cancelado num slot com 2 ativos é aceito (antes: 409, R1-B1 do af-recepcao-base).
func TestIntegration_UpdateAgendamento_ReativarNumSlotComDois_Aceita(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	c, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:35"), PessoaID: seedPessoa(t, client, "C", "")})
	if err != nil {
		t.Fatalf("CreateAgendamento C: %v", err)
	}
	if _, err := svc.UpdateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()}, c.ID,
		atendimento.UpdateAgendamentoPayload{Status: strPtr("cancelado")}); err != nil {
		t.Fatalf("cancelar C: %v", err)
	}

	// Slot livre agora — A e B ocupam as 2 vagas.
	if _, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:35"), PessoaID: seedPessoa(t, client, "A", "")}); err != nil {
		t.Fatalf("CreateAgendamento A: %v", err)
	}
	if _, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:35"), PessoaID: seedPessoa(t, client, "B", "")}); err != nil {
		t.Fatalf("CreateAgendamento B: %v", err)
	}

	// AD-072: reativar C num slot com 2 ativos é aceito (o aviso é só de UI).
	got, err := svc.UpdateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()}, c.ID,
		atendimento.UpdateAgendamentoPayload{Status: strPtr("agendado")})
	if err != nil {
		t.Fatalf("reativar num slot com 2 deveria ser aceito: %v", err)
	}
	if got.Status != "agendado" {
		t.Errorf("Status = %q, esperava agendado", got.Status)
	}
}

// TestIntegration_ListAgendamentos_FromOnwardIncludesFuture cobre a tela
// principal da recepção: sem date (fromOnward) traz hoje + futuros, exclui
// passado, ordenado por date crescente.
func TestIntegration_ListAgendamentos_FromOnwardIncludesFuture(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()

	today := todayTorontoDate(t)
	futureWed := wednesdayDate(t)
	// Garante uma quarta futura distinta de hoje (se hoje já for quarta, +7d).
	if futureWed == today {
		futureWed = torontoNow(t).AddDate(0, 0, 7).Format("2006-01-02")
	}

	// Walk-in de hoje.
	if _, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: today, Walkin: true, PessoaID: seedPessoa(t, client, "Hoje", "")}); err != nil {
		t.Fatalf("CreateAgendamento hoje: %v", err)
	}
	// Regular numa quarta futura.
	if _, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: futureWed, Slot: strPtr("18:10"), PessoaID: seedPessoa(t, client, "Futuro", "")}); err != nil {
		t.Fatalf("CreateAgendamento futuro: %v", err)
	}
	// Walk-in de ontem (passado) — não deve aparecer.
	ontem := torontoNow(t).AddDate(0, 0, -1).Format("2006-01-02")
	if _, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: ontem, Walkin: true, PessoaID: seedPessoa(t, client, "Ontem", "")}); err != nil {
		t.Fatalf("CreateAgendamento ontem: %v", err)
	}

	list, err := svc.ListAgendamentos(ctx, atendimentoRoles(), today, true)
	if err != nil {
		t.Fatalf("ListAgendamentos fromOnward: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("esperava 2 (hoje + futuro), veio %d", len(list))
	}
	if list[0].Name != "Hoje" || list[1].Name != "Futuro" {
		t.Errorf("ordem por date esperava [Hoje, Futuro], veio [%s, %s]", list[0].Name, list[1].Name)
	}

	// Com date exata de hoje (fromOnward=false) → só o de hoje.
	exact, err := svc.ListAgendamentos(ctx, atendimentoRoles(), today, false)
	if err != nil {
		t.Fatalf("ListAgendamentos exato: %v", err)
	}
	if len(exact) != 1 || exact[0].Name != "Hoje" {
		t.Errorf("date exata esperava só [Hoje], veio %d itens", len(exact))
	}
}

func TestIntegration_UpdateAgendamento_NonExistent_Returns404(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	svc := atendimento.NewService(client)
	ctx := context.Background()

	_, err := svc.UpdateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()}, "nao-existe",
		atendimento.UpdateAgendamentoPayload{Status: strPtr("cancelado")})
	expectHTTPError(t, err, 404)
}

// TestIntegration_CreateAgendamento_CreatedByIsPessoaID é a regressão do
// retrofit de autoria da P5 (catalogo-pessoas-autorizacao, Step 34): o autor
// gravado é a Pessoa do ator, nunca o uid do login. O Principal leva UID e
// PessoaID DISTINTOS de propósito — com um dos dois vazio a asserção passaria
// mesmo se o service gravasse o campo errado.
func TestIntegration_CreateAgendamento_CreatedByIsPessoaID(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	pr := pessoas.Principal{
		UID:      "uid-do-login",
		PessoaID: "pessoa-do-ator",
		Nome:     "Ator P5",
		Roles:    atendimentoRoles(),
	}
	ag, err := svc.CreateAgendamento(ctx, pr,
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:10"), PessoaID: seedPessoa(t, client, "Pessoa", "")})
	if err != nil {
		t.Fatalf("CreateAgendamento: %v", err)
	}
	if ag.CreatedBy != pr.PessoaID {
		t.Errorf("CreatedBy = %q, esperava o pessoaId %q", ag.CreatedBy, pr.PessoaID)
	}
	if ag.CreatedBy == pr.UID {
		t.Errorf("CreatedBy gravou o uid %q — a autoria é da Pessoa (D8)", pr.UID)
	}

	// Persistido no doc, não só no retorno.
	snap, err := client.Collection("agendamentos").Doc(ag.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get agendamento: %v", err)
	}
	if snap.Data()["createdBy"] != pr.PessoaID {
		t.Errorf("createdBy persistido = %v, esperava %s", snap.Data()["createdBy"], pr.PessoaID)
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

// TestIntegration_CreateAgendamento_WithValidPessoaId_Links verifica o vínculo com
// o catálogo (catalogo-pessoas): pessoaId de uma Pessoa existente é gravado no doc.
func TestIntegration_CreateAgendamento_WithValidPessoaId_Links(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	ctx := context.Background()

	// Cria uma Pessoa direto no emulador (o service de pessoas tem seu próprio
	// pacote; aqui basta o doc existir para o tx.Get de validação passar).
	pref := client.Collection("pessoas").NewDoc()
	if _, err := pref.Set(ctx, map[string]interface{}{
		"name":     "Maria Catálogo",
		"nameFold": "maria catalogo",
		"contact":  "",
		"phoneKey": "",
	}); err != nil {
		t.Fatalf("seed pessoa: %v", err)
	}

	svc := atendimento.NewService(client)
	date := wednesdayDate(t)
	ag, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:10"), PessoaID: pref.ID})
	if err != nil {
		t.Fatalf("CreateAgendamento com pessoaId válido: %v", err)
	}
	if ag.PessoaID != pref.ID {
		t.Errorf("PessoaID = %q, esperava %q", ag.PessoaID, pref.ID)
	}

	// Persistido no doc.
	snap, err := client.Collection("agendamentos").Doc(ag.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get agendamento: %v", err)
	}
	if snap.Data()["pessoaId"] != pref.ID {
		t.Errorf("persisted pessoaId = %v, esperava %s", snap.Data()["pessoaId"], pref.ID)
	}
}

// TestIntegration_CreateAgendamento_PessoaIdInexistente_Returns400 garante que um
// pessoaId inexistente é rejeitado (400) antes de gravar o agendamento.
func TestIntegration_CreateAgendamento_PessoaIdInexistente_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	_, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:10"), PessoaID: "nao-existe"})
	expectHTTPError(t, err, 400)

	// Nenhum agendamento deve ter sido criado (a transação aborta na validação).
	snaps, err := client.Collection("agendamentos").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar agendamentos: %v", err)
	}
	if len(snaps) != 0 {
		t.Errorf("esperava 0 agendamentos após 400, veio %d", len(snaps))
	}
}

// TestIntegration_CreateAgendamento_PessoaTombstoned_Returns400 garante que
// CreateAgendamento rejeita vínculo com Pessoa mesclada (D16/R2-B1) — o doc
// existe, mas mergedInto preenchido significa referência morta.
func TestIntegration_CreateAgendamento_PessoaTombstoned_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	ctx := context.Background()

	pref := client.Collection("pessoas").NewDoc()
	if _, err := pref.Set(ctx, map[string]interface{}{
		"name":       "Mesclada Fantasma",
		"nameFold":   "mesclada fantasma",
		"contact":    "",
		"phoneKey":   "",
		"mergedInto": "pessoa-canonica-x",
	}); err != nil {
		t.Fatalf("seed pessoa tombstoned: %v", err)
	}

	svc := atendimento.NewService(client)
	date := wednesdayDate(t)
	_, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:10"), PessoaID: pref.ID})
	expectHTTPError(t, err, 400)

	snaps, err := client.Collection("agendamentos").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar agendamentos: %v", err)
	}
	if len(snaps) != 0 {
		t.Errorf("esperava 0 agendamentos após 400, veio %d", len(snaps))
	}
}

// TestIntegration_ListAgendamentos_JoinsPessoaIdentity prova que name/contact
// vêm sempre de leitura viva da Pessoa (join), nunca de um snapshot gravado
// no documento agendamentos/{id} — mudar o nome da Pessoa depois da criação
// do agendamento deve refletir na listagem seguinte.
func TestIntegration_ListAgendamentos_JoinsPessoaIdentity(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	pessoaID := seedPessoa(t, client, "Nome Original", "555-0001")
	_, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:10"), PessoaID: pessoaID})
	if err != nil {
		t.Fatalf("CreateAgendamento: %v", err)
	}

	list, err := svc.ListAgendamentos(ctx, atendimentoRoles(), date, false)
	if err != nil {
		t.Fatalf("ListAgendamentos: %v", err)
	}
	if len(list) != 1 || list[0].Name != "Nome Original" || list[0].Contact != "555-0001" {
		t.Fatalf("esperava [Nome Original/555-0001], veio %+v", list)
	}

	// Muda o nome da Pessoa diretamente no doc — sem passar por CreateAgendamento/UpdateAgendamento.
	if _, err := client.Collection(pessoas.Collection).Doc(pessoaID).Set(ctx, map[string]interface{}{
		"name":     "Nome Atualizado",
		"nameFold": "nome atualizado",
		"contact":  "555-0002",
		"phoneKey": "555-0002",
	}); err != nil {
		t.Fatalf("atualizar pessoa: %v", err)
	}

	list, err = svc.ListAgendamentos(ctx, atendimentoRoles(), date, false)
	if err != nil {
		t.Fatalf("ListAgendamentos após update: %v", err)
	}
	if len(list) != 1 || list[0].Name != "Nome Atualizado" || list[0].Contact != "555-0002" {
		t.Fatalf("esperava reflexo do nome atualizado da Pessoa (join vivo, não snapshot); veio %+v", list)
	}
}

// TestIntegration_ListAgendamentos_PessoaIdVazioOuOrfao_MostraPlaceholder cobre
// o Edge Case da Analyst: pessoaId == "" (dado pré-lançamento) e pessoaId que
// não resolve nenhum doc em pessoas (tombstone fora do fluxo de merge) devem
// aparecer na lista com o placeholder, sem quebrar a query em lote.
func TestIntegration_ListAgendamentos_PessoaIdVazioOuOrfao_MostraPlaceholder(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	// Escrita direta no Firestore (simula dado pré-lançamento com pessoaId == "").
	vazioRef := client.Collection("agendamentos").NewDoc()
	if _, err := vazioRef.Set(ctx, map[string]interface{}{
		"date": date, "slot": "18:10", "status": "agendado", "pessoaId": "",
		"createdAt": time.Now().UTC(), "createdBy": "uid-1", "updatedAt": time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed agendamento pessoaId vazio: %v", err)
	}
	// pessoaId aponta pra um doc que não existe.
	orfaoRef := client.Collection("agendamentos").NewDoc()
	if _, err := orfaoRef.Set(ctx, map[string]interface{}{
		"date": date, "slot": "18:35", "status": "agendado", "pessoaId": "pessoa-inexistente",
		"createdAt": time.Now().UTC(), "createdBy": "uid-1", "updatedAt": time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed agendamento pessoaId órfão: %v", err)
	}

	list, err := svc.ListAgendamentos(ctx, atendimentoRoles(), date, false)
	if err != nil {
		t.Fatalf("ListAgendamentos: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("esperava 2 agendamentos, veio %d", len(list))
	}
	for _, a := range list {
		if a.Name != "(pessoa não encontrada)" || a.Contact != "" {
			t.Errorf("agendamento %s: esperava placeholder, veio Name=%q Contact=%q", a.ID, a.Name, a.Contact)
		}
	}

	// Variante: refs monta com tamanho zero (nenhum agendamento tem pessoaId
	// válido) — o formato do dataset de desenvolvimento pré-lançamento hoje.
	clearCollection(t, client, "agendamentos")
	soVazioRef := client.Collection("agendamentos").NewDoc()
	if _, err := soVazioRef.Set(ctx, map[string]interface{}{
		"date": date, "slot": "19:00", "status": "agendado", "pessoaId": "",
		"createdAt": time.Now().UTC(), "createdBy": "uid-1", "updatedAt": time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed agendamento único pessoaId vazio: %v", err)
	}
	soVazio, err := svc.ListAgendamentos(ctx, atendimentoRoles(), date, false)
	if err != nil {
		t.Fatalf("ListAgendamentos (refs totalmente vazio): %v", err)
	}
	if len(soVazio) != 1 || soVazio[0].Name != "(pessoa não encontrada)" {
		t.Fatalf("esperava 1 agendamento com placeholder (refs vazio), veio %+v", soVazio)
	}
}

// TestIntegration_UpdateAgendamento_AuditUsaNomeDaPessoaAtual prova a mesma
// afirmação da Analyst ("nunca de um snapshot gravado no próprio documento")
// do lado do PATCH: o audit de edição deve refletir o nome ATUAL da Pessoa,
// não o nome de quando o agendamento foi criado.
func TestIntegration_UpdateAgendamento_AuditUsaNomeDaPessoaAtual(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()
	date := wednesdayDate(t)

	pessoaID := seedPessoa(t, client, "Nome Na Criação", "")
	ag, err := svc.CreateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: date, Slot: strPtr("18:10"), PessoaID: pessoaID})
	if err != nil {
		t.Fatalf("CreateAgendamento: %v", err)
	}

	if _, err := client.Collection(pessoas.Collection).Doc(pessoaID).Set(ctx, map[string]interface{}{
		"name": "Nome Na Edição", "nameFold": "nome na edicao", "contact": "", "phoneKey": "",
	}); err != nil {
		t.Fatalf("atualizar pessoa: %v", err)
	}
	clearCollection(t, client, "audit") // limpa o audit de criação — só interessa o de edição

	if _, err := svc.UpdateAgendamento(ctx, pessoas.Principal{PessoaID: "uid-1", Roles: atendimentoRoles()}, ag.ID,
		atendimento.UpdateAgendamentoPayload{Status: strPtr("confirmado")}); err != nil {
		t.Fatalf("UpdateAgendamento: %v", err)
	}

	audits, err := client.Collection("audit").Documents(ctx).GetAll()
	if err != nil {
		t.Fatalf("listar audit: %v", err)
	}
	if len(audits) != 1 {
		t.Fatalf("esperava 1 audit de edição, veio %d", len(audits))
	}
	action, _ := audits[0].Data()["action"].(string)
	if !strings.Contains(action, "Nome Na Edição") {
		t.Errorf("audit action = %q, esperava conter o nome ATUAL da Pessoa (Nome Na Edição)", action)
	}
	if strings.Contains(action, "Nome Na Criação") {
		t.Errorf("audit action = %q, contém o nome de criação — não deveria (snapshot velho)", action)
	}
}

// TestIntegration_Handler_CreateAgendamento_Returns201 é o único teste que
// exercita o caminho HTTP completo (router → handler → service → writeJSON)
// com sucesso de verdade — os testes de handler_test.go rodam com client nil
// e por isso nunca alcançam um 200/201 real. Prova que o handler decodifica,
// chama o service, e serializa a resposta 201 com name/contact já populados
// pelo join (não hardcoded no payload — o POST não envia esses campos).
func TestIntegration_Handler_CreateAgendamento_Returns201(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	ctx := context.Background()
	date := wednesdayDate(t)

	pessoaID := seedPessoa(t, client, "Handler Sucesso", "555-9999")

	svc := atendimento.NewService(client)
	router := atendimento.NewHandler(svc).Router()

	body, err := json.Marshal(map[string]interface{}{
		"date": date, "slot": "18:10", "pessoaId": pessoaID,
	})
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/agendamentos", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(pessoas.WithPrincipal(ctx, pessoas.Principal{
		PessoaID: "ator-teste", Nome: "Ator Teste", Roles: atendimentoRoles(),
	}))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("esperava 201, veio %d: %s", rec.Code, rec.Body.String())
	}

	var got atendimento.Agendamento
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal resposta: %v", err)
	}
	if got.Name != "Handler Sucesso" || got.Contact != "555-9999" {
		t.Errorf("esperava name/contact via join = Handler Sucesso/555-9999, veio %q/%q", got.Name, got.Contact)
	}
	if got.PessoaID != pessoaID {
		t.Errorf("pessoaId na resposta = %q, esperava %q", got.PessoaID, pessoaID)
	}
	if got.ID == "" {
		t.Error("esperava id não-vazio na resposta")
	}
}

// =====================================================================
// #8b — af-agendamentos-atendente: trava, voluntários e ListAtendentes
// =====================================================================

func atendenteRoles() map[string]string { return map[string]string{"atendimento": "atendente"} }

// seedPessoaComRoles é a variante de seedPessoa que grava também o mapa `roles`.
// Desde AD-041 os papéis vivem em pessoas/{id} — NÃO existe seed de users/{uid}
// aqui de propósito: resolveVoluntario e ListAtendentes leem `pessoas`, e
// users/{uid} é só ponteiro por pessoaId, sem roles.
func seedPessoaComRoles(t *testing.T, client *firestore.Client, name string, roles map[string]string) string {
	t.Helper()
	ctx := context.Background()
	ref := client.Collection(pessoas.Collection).NewDoc()
	if _, err := ref.Set(ctx, map[string]interface{}{
		"name":     name,
		"nameFold": strings.ToLower(name),
		"contact":  "",
		"phoneKey": "",
		"roles":    roles,
	}); err != nil {
		t.Fatalf("seedPessoaComRoles(%s): %v", name, err)
	}
	return ref.ID
}

// pastWednesdayDate devolve uma quarta-feira do passado — longe o bastante para
// a fronteira de trava (00:00 de date+2, Toronto) já ter cruzado.
func pastWednesdayDate(t *testing.T) string {
	t.Helper()
	base, err := time.Parse("2006-01-02", wednesdayDate(t))
	if err != nil {
		t.Fatalf("parse wednesdayDate: %v", err)
	}
	return base.AddDate(0, 0, -14).Format("2006-01-02")
}

func rawID(id string) json.RawMessage { return json.RawMessage(`"` + id + `"`) }

// Emergencial com voluntário efetivo trava na criação: nem quem criou edita
// depois (BR-AF-AGD-006, edge case aceito pela dona em 2026-07-09). A dona da
// trava edita normalmente.
func TestIntegration_Emergencial_TravaImediataParaTerceiro(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Emergencial", "555-0001")
	atendenteID := seedPessoaComRoles(t, client, "Ana Atendente", atendenteRoles())
	criadora := pessoas.Principal{UID: "uid-vol", PessoaID: "voluntaria-1", Nome: "Voluntária", Roles: atendimentoRoles()}

	ag, err := svc.CreateAgendamento(ctx, criadora, atendimento.CreateAgendamentoPayload{
		Date: todayTorontoDate(t), Emergency: true, PessoaID: atendida,
		ActualVolunteerPessoaID: &atendenteID,
	})
	if err != nil {
		t.Fatalf("CreateAgendamento emergencial: %v", err)
	}
	if !ag.IsEmergency || ag.Status != atendimento.StatusRealizado || ag.Slot != "" {
		t.Fatalf("emergencial deve nascer realizado e sem slot, veio isEmergency=%v status=%q slot=%q",
			ag.IsEmergency, ag.Status, ag.Slot)
	}
	if !ag.Locked {
		t.Fatal("emergencial com voluntário efetivo deve nascer travado")
	}
	if ag.ActualVolunteerName != "Ana Atendente" {
		t.Errorf("actualVolunteerName por join = %q, esperava Ana Atendente", ag.ActualVolunteerName)
	}

	// Terceiro (aqui, a própria criadora) → 403 imediato.
	_, err = svc.UpdateAgendamento(ctx, criadora, ag.ID,
		atendimento.UpdateAgendamentoPayload{Notes: json.RawMessage(`"tentativa de terceiro"`)})
	expectHTTPError(t, err, 403)
	he, ok := err.(*atendimento.HTTPError)
	if !ok || !strings.Contains(he.Message, "Ana Atendente") {
		t.Errorf("mensagem do 403 deve nomear a dona da trava, veio: %v", err)
	}

	// A dona da trava edita normalmente.
	dona := pessoas.Principal{UID: "uid-ana", PessoaID: atendenteID, Nome: "Ana Atendente", Roles: atendenteRoles()}
	upd, err := svc.UpdateAgendamento(ctx, dona, ag.ID,
		atendimento.UpdateAgendamentoPayload{Notes: json.RawMessage(`"corrigido pela dona"`)})
	if err != nil {
		t.Fatalf("dona da trava deveria editar: %v", err)
	}
	if upd.Notes != "corrigido pela dona" {
		t.Errorf("notes = %q, esperava a correção da dona", upd.Notes)
	}
}

// A titularidade da trava é da PESSOA, não do login (AD-041): outro UID Firebase
// vinculado à mesma Pessoa destrava o registro. Fixa a intenção do Architect
// §Risco 10 — correto por construção, mas fácil de quebrar sem teste.
func TestIntegration_Trava_EPorPessoaNaoPorLogin(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Dois Logins", "")
	atendenteID := seedPessoaComRoles(t, client, "Bia Atendente", atendenteRoles())
	criadora := pessoas.Principal{UID: "uid-vol", PessoaID: "voluntaria-1", Nome: "Voluntária", Roles: atendimentoRoles()}

	ag, err := svc.CreateAgendamento(ctx, criadora, atendimento.CreateAgendamentoPayload{
		Date: todayTorontoDate(t), Emergency: true, PessoaID: atendida,
		ActualVolunteerPessoaID: &atendenteID,
	})
	if err != nil {
		t.Fatalf("CreateAgendamento emergencial: %v", err)
	}

	// MESMO PessoaID, UID diferente do usado acima: destrava.
	outroLogin := pessoas.Principal{UID: "uid-completamente-outro", PessoaID: atendenteID, Nome: "Bia Atendente", Roles: atendenteRoles()}
	if _, err := svc.UpdateAgendamento(ctx, outroLogin, ag.ID,
		atendimento.UpdateAgendamentoPayload{Notes: json.RawMessage(`"editado do outro login"`)}); err != nil {
		t.Fatalf("segundo login da mesma Pessoa deveria destravar: %v", err)
	}

	// UID igual ao da criadora mas PessoaID diferente do dono → segue travado.
	terceiro := pessoas.Principal{UID: "uid-ana", PessoaID: "outra-pessoa", Nome: "Outra", Roles: atendenteRoles()}
	_, err = svc.UpdateAgendamento(ctx, terceiro, ag.ID,
		atendimento.UpdateAgendamentoPayload{Notes: json.RawMessage(`"nao devia passar"`)})
	expectHTTPError(t, err, 403)
}

// Regular com voluntário efetivo e data antiga: a janela de correção já fechou
// (00:00 de date+2, Toronto), então terceiro leva 403 — BR-AF-AGD-013.
func TestIntegration_RegularAposFronteira_TerceiroRecebe403(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Regular", "")
	atendenteID := seedPessoaComRoles(t, client, "Célia Atendente", atendenteRoles())
	criadora := pessoas.Principal{PessoaID: "voluntaria-1", Nome: "Voluntária", Roles: atendimentoRoles()}

	ag, err := svc.CreateAgendamento(ctx, criadora, atendimento.CreateAgendamentoPayload{
		Date: pastWednesdayDate(t), Slot: strPtr("18:10"), PessoaID: atendida,
	})
	if err != nil {
		t.Fatalf("CreateAgendamento regular: %v", err)
	}
	if ag.Locked {
		t.Fatal("registro sem voluntário efetivo não pode nascer travado")
	}

	// O PATCH que SETA o voluntário ainda passa: a trava é avaliada sobre o
	// documento PRÉ-patch, que ainda não tinha voluntário efetivo.
	upd, err := svc.UpdateAgendamento(ctx, criadora, ag.ID, atendimento.UpdateAgendamentoPayload{
		Status:                  strPtr(atendimento.StatusRealizado),
		ActualVolunteerPessoaID: rawID(atendenteID),
	})
	if err != nil {
		t.Fatalf("setar voluntário efetivo em registro ainda destravado: %v", err)
	}
	if !upd.Locked {
		t.Fatal("registro de data antiga com voluntário efetivo deve ficar travado")
	}

	// Da próxima vez, a mesma pessoa que setou já não edita.
	_, err = svc.UpdateAgendamento(ctx, criadora, ag.ID,
		atendimento.UpdateAgendamentoPayload{Notes: json.RawMessage(`"tarde demais"`)})
	expectHTTPError(t, err, 403)

	// A dona edita — inclusive para LIMPAR o próprio campo e destravar
	// (BR-AF-AGD-014).
	dona := pessoas.Principal{PessoaID: atendenteID, Nome: "Célia Atendente", Roles: atendenteRoles()}
	destravado, err := svc.UpdateAgendamento(ctx, dona, ag.ID, atendimento.UpdateAgendamentoPayload{
		ActualVolunteerPessoaID: json.RawMessage(`null`),
	})
	if err != nil {
		t.Fatalf("dona limpando o próprio campo: %v", err)
	}
	if destravado.Locked || destravado.ActualVolunteerPessoaID != "" {
		t.Fatalf("limpar o voluntário efetivo destrava o registro, veio locked=%v id=%q",
			destravado.Locked, destravado.ActualVolunteerPessoaID)
	}
}

// Sair de `realizado` limpa actualVolunteerPessoaId automaticamente, na mesma
// mutação auditada (BR-AF-AGD-012). Limpa UM campo: o nome nunca esteve no
// documento.
func TestIntegration_SaiDeRealizado_AutoLimpaVoluntarioEfetivo(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Encaixe", "")
	atendenteID := seedPessoaComRoles(t, client, "Dora Atendente", atendenteRoles())
	pr := pessoas.Principal{PessoaID: "voluntaria-1", Nome: "Voluntária", Roles: atendimentoRoles()}

	ag, err := svc.CreateAgendamento(ctx, pr, atendimento.CreateAgendamentoPayload{
		Date: todayTorontoDate(t), Walkin: true, PessoaID: atendida,
	})
	if err != nil {
		t.Fatalf("CreateAgendamento walk-in: %v", err)
	}

	upd, err := svc.UpdateAgendamento(ctx, pr, ag.ID, atendimento.UpdateAgendamentoPayload{
		Status:                  strPtr(atendimento.StatusRealizado),
		ActualVolunteerPessoaID: rawID(atendenteID),
	})
	if err != nil {
		t.Fatalf("setar realizado + voluntário: %v", err)
	}
	if upd.ActualVolunteerPessoaID != atendenteID || upd.ActualVolunteerName != "Dora Atendente" {
		t.Fatalf("voluntário efetivo mal gravado: id=%q nome=%q", upd.ActualVolunteerPessoaID, upd.ActualVolunteerName)
	}
	if upd.Locked {
		t.Fatal("registro de hoje ainda está dentro da janela de correção")
	}

	// Patch que só mexe no status — o campo de voluntário sequer é enviado.
	limpo, err := svc.UpdateAgendamento(ctx, pr, ag.ID, atendimento.UpdateAgendamentoPayload{
		Status: strPtr(atendimento.StatusNoShow),
	})
	if err != nil {
		t.Fatalf("realizado→no-show: %v", err)
	}
	if limpo.ActualVolunteerPessoaID != "" || limpo.ActualVolunteerName != "" {
		t.Fatalf("auto-clear falhou: id=%q nome=%q", limpo.ActualVolunteerPessoaID, limpo.ActualVolunteerName)
	}

	// E no documento persistido: campo zerado, e os NOMES nunca gravados.
	snap, err := client.Collection("agendamentos").Doc(ag.ID).Get(ctx)
	if err != nil {
		t.Fatalf("get do documento: %v", err)
	}
	data := snap.Data()
	if v, _ := data["actualVolunteerPessoaId"].(string); v != "" {
		t.Errorf("documento ainda tem actualVolunteerPessoaId = %q", v)
	}
	for _, campo := range []string{"actualVolunteerName", "plannedVolunteerName", "locked", "name", "contact"} {
		if _, ok := data[campo]; ok {
			t.Errorf("%q não pode ser persistido em agendamentos/{id} — é derivado", campo)
		}
	}
}

// Setar o voluntário efetivo explicitamente no MESMO patch que tira o registro
// de `realizado` é conflito, não auto-clear → 400 (Architect §Risco 1).
func TestIntegration_VoluntarioEfetivoComStatusNaoRealizado_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Conflito", "")
	atendenteID := seedPessoaComRoles(t, client, "Elza Atendente", atendenteRoles())
	pr := pessoas.Principal{PessoaID: "voluntaria-1", Nome: "Voluntária", Roles: atendimentoRoles()}

	ag, err := svc.CreateAgendamento(ctx, pr, atendimento.CreateAgendamentoPayload{
		Date: todayTorontoDate(t), Walkin: true, PessoaID: atendida,
	})
	if err != nil {
		t.Fatalf("CreateAgendamento walk-in: %v", err)
	}

	_, err = svc.UpdateAgendamento(ctx, pr, ag.ID, atendimento.UpdateAgendamentoPayload{
		Status:                  strPtr(atendimento.StatusAgendado),
		ActualVolunteerPessoaID: rawID(atendenteID),
	})
	expectHTTPError(t, err, 400)
}

// A Pessoa referenciada precisa ter roles.atendimento == "atendente" — na
// criação e na edição, para planejado e efetivo (BR-AF-AGD-006/011/012).
func TestIntegration_VoluntarioSemPapelAtendente_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Papel", "")
	semPapel := seedPessoa(t, client, "Fulana Sem Papel", "")
	soVoluntaria := seedPessoaComRoles(t, client, "Gina Voluntária", atendimentoRoles())
	inexistente := "pessoa-que-nao-existe"
	pr := pessoas.Principal{PessoaID: "voluntaria-1", Nome: "Voluntária", Roles: atendimentoRoles()}
	date := wednesdayDate(t)

	for _, caso := range []struct {
		nome string
		id   string
	}{
		{"sem roles", semPapel},
		{"roles.atendimento = voluntario", soVoluntaria},
		{"pessoa inexistente", inexistente},
	} {
		alvo := caso.id
		_, err := svc.CreateAgendamento(ctx, pr, atendimento.CreateAgendamentoPayload{
			Date: date, Slot: strPtr("18:10"), PessoaID: atendida,
			PlannedVolunteerPessoaID: &alvo,
		})
		if err == nil {
			t.Fatalf("%s: esperava 400 no planejado", caso.nome)
		}
		expectHTTPError(t, err, 400)
	}

	// E na edição, para o efetivo.
	ag, err := svc.CreateAgendamento(ctx, pr, atendimento.CreateAgendamentoPayload{
		Date: date, Slot: strPtr("18:10"), PessoaID: atendida,
	})
	if err != nil {
		t.Fatalf("CreateAgendamento regular: %v", err)
	}
	_, err = svc.UpdateAgendamento(ctx, pr, ag.ID, atendimento.UpdateAgendamentoPayload{
		Status:                  strPtr(atendimento.StatusRealizado),
		ActualVolunteerPessoaID: rawID(soVoluntaria),
	})
	expectHTTPError(t, err, 400)
}

// ListAtendentes lê `pessoas` (não `users`), filtra por roles.atendimento ==
// "atendente", descarta tombstones e ordena por nome.
func TestIntegration_ListAtendentes_FiltraEOrdena(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()

	zulmira := seedPessoaComRoles(t, client, "Zulmira Atendente", atendenteRoles())
	ana := seedPessoaComRoles(t, client, "Ana Atendente", atendenteRoles())
	seedPessoaComRoles(t, client, "Bruna Voluntária", atendimentoRoles())
	seedPessoaComRoles(t, client, "Carla Admin", map[string]string{"gestao": "admin"})
	seedPessoa(t, client, "Dalva Sem Papel", "")

	// Tombstone com papel de atendente: não pode ser escolhível.
	mesclada := seedPessoaComRoles(t, client, "Aaa Mesclada", atendenteRoles())
	if _, err := client.Collection(pessoas.Collection).Doc(mesclada).
		Set(ctx, map[string]interface{}{"mergedInto": ana}, firestore.MergeAll); err != nil {
		t.Fatalf("marcar tombstone: %v", err)
	}

	got, err := svc.ListAtendentes(ctx, pessoas.Principal{PessoaID: "voluntaria-1", Roles: atendimentoRoles()})
	if err != nil {
		t.Fatalf("ListAtendentes: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("esperava 2 atendentes, veio %d: %+v", len(got), got)
	}
	if got[0].Nome != "Ana Atendente" || got[0].PessoaID != ana {
		t.Errorf("primeiro item = %+v, esperava Ana Atendente (%s)", got[0], ana)
	}
	if got[1].Nome != "Zulmira Atendente" || got[1].PessoaID != zulmira {
		t.Errorf("segundo item = %+v, esperava Zulmira Atendente (%s)", got[1], zulmira)
	}
}

// Emergencial nunca ganha slot, nem por PATCH — rejeição explícita, não a
// mensagem de quarta-feira do ramo regular (Architect §Risco 3).
func TestIntegration_EmergencialComSlotNoPatch_Returns400(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	svc := atendimento.NewService(client)
	ctx := context.Background()

	atendida := seedPessoa(t, client, "Atendida Slot", "")
	pr := pessoas.Principal{PessoaID: "voluntaria-1", Nome: "Voluntária", Roles: atendimentoRoles()}

	// Sem voluntário efetivo: não trava, então o 400 vem da regra de slot.
	ag, err := svc.CreateAgendamento(ctx, pr, atendimento.CreateAgendamentoPayload{
		Date: wednesdayDate(t), Emergency: true, PessoaID: atendida,
	})
	if err != nil {
		t.Fatalf("CreateAgendamento emergencial: %v", err)
	}

	_, err = svc.UpdateAgendamento(ctx, pr, ag.ID, atendimento.UpdateAgendamentoPayload{
		Slot: json.RawMessage(`"18:10"`),
	})
	expectHTTPError(t, err, 400)
	he, ok := err.(*atendimento.HTTPError)
	if !ok || !strings.Contains(he.Message, "emergencial") {
		t.Errorf("esperava a rejeição explícita do emergencial, veio: %v", err)
	}
}

// observadorFakeAtendimento conta os avisos de guarda suspensa — espelha
// almoco.observadorFakeAlmoco, local a este pacote.
type observadorFakeAtendimento struct {
	avisos []string
}

func (o *observadorFakeAtendimento) GuardaSuspensa(br string) {
	o.avisos = append(o.avisos, br)
}

// TestIntegration_Walkin_BRAFAGD004_GuardaSuspensa_ContaLinhasQueTeriaRecusado
// é o teste do Passo 11 (Architect.md §D4): com BR-AF-AGD-004 suspensa, um
// walk-in de MAIS de 15 dias no passado (condição verdadeira) passa a ser
// aceito e conta 1; um walk-in de ontem (condição falsa — dentro da janela)
// segue sendo aceito sem incrementar o contador; e uma data FUTURA continua
// SEMPRE recusada mesmo com a guarda suspensa (R2-F6 — o limite futuro não é
// suspensível, mora no mesmo `if` mas em ramo separado da forma canônica).
func TestIntegration_Walkin_BRAFAGD004_GuardaSuspensa_ContaLinhasQueTeriaRecusado(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "agendamentos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")

	obs := &observadorFakeAtendimento{}
	pol, err := carga.ConstruirPolitica(carga.Aplicar, map[string]carga.Regra{"BR-AF-AGD-004": carga.Suspender}, obs)
	if err != nil {
		t.Fatalf("carga.ConstruirPolitica: %v", err)
	}
	_, auth, err := carga.Abrir(context.Background(), carga.Opcoes{})
	if err != nil {
		t.Fatalf("carga.Abrir: %v", err)
	}

	svc := atendimento.NewService(client)
	svc.DefinirPoliticaDeData(auth, pol)
	ctx := context.Background()
	pr := pessoas.Principal{PessoaID: "uid-susp", Roles: atendimentoRoles()}

	muitoNoPassado := torontoNow(t).AddDate(0, 0, -100).Format("2006-01-02")
	if _, err := svc.CreateAgendamento(ctx, pr, atendimento.CreateAgendamentoPayload{
		Date: muitoNoPassado, Walkin: true, PessoaID: seedPessoa(t, client, "Muito Passado", ""),
	}); err != nil {
		t.Fatalf("walk-in de 100 dias atrás com guarda suspensa deveria passar: %v", err)
	}
	if len(obs.avisos) != 1 || obs.avisos[0] != "BR-AF-AGD-004" {
		t.Fatalf("esperava exatamente 1 aviso de BR-AF-AGD-004, obteve: %v", obs.avisos)
	}

	ontem := torontoNow(t).AddDate(0, 0, -1).Format("2006-01-02")
	if _, err := svc.CreateAgendamento(ctx, pr, atendimento.CreateAgendamentoPayload{
		Date: ontem, Walkin: true, PessoaID: seedPessoa(t, client, "Ontem Susp", ""),
	}); err != nil {
		t.Fatalf("walk-in de ontem (dentro da janela) deveria passar: %v", err)
	}
	if len(obs.avisos) != 1 {
		t.Fatalf("condição falsa (dentro da janela) não deveria incrementar o contador, obteve: %v", obs.avisos)
	}

	amanha := torontoNow(t).AddDate(0, 0, 1).Format("2006-01-02")
	_, err = svc.CreateAgendamento(ctx, pr, atendimento.CreateAgendamentoPayload{
		Date: amanha, Walkin: true, PessoaID: seedPessoa(t, client, "Amanha Susp", ""),
	})
	expectHTTPError(t, err, 400)
	if len(obs.avisos) != 1 {
		t.Fatalf("data futura recusada não deveria mexer no contador, obteve: %v", obs.avisos)
	}
}
