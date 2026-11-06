package atendimento_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Pure-logic tests: permissão e validação que retornam ANTES de qualquer I/O
// Firestore. Rodam com client nil e NÃO dependem do emulator. Casos que
// dependem de dados existentes (capacidade de slot, audit, revalidação no
// PATCH) vivem em agendamento_integration_test.go.

func strPtr(s string) *string { return &s }

func atendimentoRoles() map[string]string { return map[string]string{"atendimento": "voluntario"} }

func expectHTTPError(t *testing.T, err error, code int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected HTTP %d error, got nil", code)
	}
	he, ok := err.(*atendimento.HTTPError)
	if !ok {
		t.Fatalf("expected *atendimento.HTTPError, got %T (%v)", err, err)
	}
	if he.Code != code {
		t.Fatalf("expected status %d, got %d (%s)", code, he.Code, he.Message)
	}
}

// --- permissão: roles.atendimento ausente → 403 antes de qualquer I/O ---

func TestCreateAgendamento_NoAtendimentoForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}},
		atendimento.CreateAgendamentoPayload{Date: "2026-06-24", Slot: strPtr("18:10"), PessoaID: "qualquer-id"})
	expectHTTPError(t, err, 403)
}

func TestListAgendamentos_NoAtendimentoForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.ListAgendamentos(context.Background(), map[string]string{}, "2026-06-24", false)
	expectHTTPError(t, err, 403)
}

func TestUpdateAgendamento_NoAtendimentoForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.UpdateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}}, "id",
		atendimento.UpdateAgendamentoPayload{})
	expectHTTPError(t, err, 403)
}

// --- create: validações pré-I/O ---

func TestCreateAgendamento_MissingPessoaId_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: "2026-06-24", Slot: strPtr("18:10")})
	expectHTTPError(t, err, 400)
}

func TestCreateAgendamento_InvalidDateFormat(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: "not-a-date", PessoaID: "qualquer-id"})
	expectHTTPError(t, err, 400)
}

func TestCreateAgendamento_RegularNotWednesday(t *testing.T) {
	svc := atendimento.NewService(nil)
	// 2026-06-25 é quinta-feira — BR-AF-AGD-001.
	_, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: "2026-06-25", Slot: strPtr("18:10"), PessoaID: "qualquer-id"})
	expectHTTPError(t, err, 400)
}

func TestCreateAgendamento_RegularMissingSlot(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: "2026-06-24", PessoaID: "qualquer-id"})
	expectHTTPError(t, err, 400)
}

func TestCreateAgendamento_RegularInvalidSlot(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: "2026-06-24", Slot: strPtr("20:00"), PessoaID: "qualquer-id"})
	expectHTTPError(t, err, 400)
}

func TestCreateAgendamento_WalkinTooFarInPast(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: "2000-01-01", Walkin: true, PessoaID: "qualquer-id"})
	expectHTTPError(t, err, 400)
}

func TestCreateAgendamento_WalkinFutureDate(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: "2099-01-01", Walkin: true, PessoaID: "qualquer-id"})
	expectHTTPError(t, err, 400)
}

// --- create: vínculo com catálogo (catalogo-pessoas) ---

// A validação do vínculo (tx.Get em pessoas/{id}) roda DENTRO da transação, depois
// do gate e das validações pré-I/O. Estes testes provam que incluir pessoaId no
// payload não altera a ordem: gate e validação de data continuam retornando
// ANTES de qualquer I/O — com nil client, sem panic (retornam antes da tx).

func TestCreateAgendamento_WithPessoaId_GateStillFirst(t *testing.T) {
	svc := atendimento.NewService(nil)
	// Sem roles.atendimento → 403 antes de qualquer coisa, mesmo com pessoaId presente.
	_, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}},
		atendimento.CreateAgendamentoPayload{Date: "2026-06-24", Slot: strPtr("18:10"), PessoaID: "qualquer-id"})
	expectHTTPError(t, err, 403)
}

func TestCreateAgendamento_WithPessoaId_DateValidationStillFirst(t *testing.T) {
	svc := atendimento.NewService(nil)
	// Data inválida → 400 antes da tx, mesmo com pessoaId presente (a validação de
	// pessoa nunca chega a rodar; nil client não é tocado → sem panic).
	_, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: "not-a-date", PessoaID: "qualquer-id"})
	expectHTTPError(t, err, 400)
}

// --- update: validações pré-I/O ---

func TestUpdateAgendamento_InvalidDateFormat(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.UpdateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()}, "id",
		atendimento.UpdateAgendamentoPayload{Date: strPtr("not-a-date")})
	expectHTTPError(t, err, 400)
}

func TestUpdateAgendamento_InvalidStatus(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.UpdateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()}, "id",
		atendimento.UpdateAgendamentoPayload{Status: strPtr("bagunçado")})
	expectHTTPError(t, err, 400)
}

func TestUpdateAgendamento_InvalidSlotValue(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.UpdateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()}, "id",
		atendimento.UpdateAgendamentoPayload{Slot: json.RawMessage(`"20:00"`)})
	expectHTTPError(t, err, 400)
}

// TestUpdateAgendamento_InvalidNotesJSON_Returns400 cobre o branch de erro do
// json.Unmarshal em parseNullableField (RawMessage que não é string nem
// null) — malformado o bastante para falhar o parse de "notes", mas ainda
// pré-I/O (client nil, sem panic).
func TestUpdateAgendamento_InvalidNotesJSON_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.UpdateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()}, "id",
		atendimento.UpdateAgendamentoPayload{Notes: json.RawMessage(`123`)})
	expectHTTPError(t, err, 400)
}

// =====================================================================
// #8b — af-agendamentos-atendente
// =====================================================================

// --- permissão: ListAtendentes ---

func TestListAtendentes_NoAtendimentoForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.ListAtendentes(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: map[string]string{}})
	expectHTTPError(t, err, 403)
}

// --- create: ramo emergencial (validações pré-I/O) ---

// Emergencial e encaixe são flags mutuamente exclusivas: uma é atendimento já
// realizado fora de sessão, a outra é entrada na fila da sessão do dia.
func TestCreateAgendamento_EmergencyAndWalkin_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: "2026-06-24", Walkin: true, Emergency: true, PessoaID: "qualquer-id"})
	expectHTTPError(t, err, 400)
}

// Emergencial nunca tem slot — rejeição explícita, não silêncio por slot vazio.
func TestCreateAgendamento_EmergencyWithSlot_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{Date: "2026-06-24", Slot: strPtr("18:10"), Emergency: true, PessoaID: "qualquer-id"})
	expectHTTPError(t, err, 400)
}

// actualVolunteer exige status resultante `realizado`; criação regular nasce
// `agendado` e encaixe nasce `walk-in`, então só o emergencial o aceita no POST.
func TestCreateAgendamento_ActualVolunteerWithoutEmergency_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{
			Date: "2026-06-24", Slot: strPtr("18:10"), PessoaID: "qualquer-id",
			ActualVolunteerPessoaID: strPtr("atendente-id"),
		})
	expectHTTPError(t, err, 400)
}

func TestCreateAgendamento_ActualVolunteerInWalkin_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{
			Date: "2026-06-24", Walkin: true, PessoaID: "qualquer-id",
			ActualVolunteerPessoaID: strPtr("atendente-id"),
		})
	expectHTTPError(t, err, 400)
}

// String vazia é o mesmo que ausente — não dispara a rejeição de "efetivo sem
// emergencial". O 400 que sobra é o da quinta-feira, não o do voluntário.
func TestCreateAgendamento_ActualVolunteerVazio_NaoDisparaRegra(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.CreateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()},
		atendimento.CreateAgendamentoPayload{
			Date: "2026-06-25", Slot: strPtr("18:10"), PessoaID: "qualquer-id", // quinta-feira
			ActualVolunteerPessoaID: strPtr(""),
		})
	he, ok := err.(*atendimento.HTTPError)
	if !ok {
		t.Fatalf("esperava *atendimento.HTTPError, veio %T (%v)", err, err)
	}
	if he.Message != "agendamento regular só pode ser criado para uma quarta-feira" {
		t.Fatalf("esperava a rejeição de quarta-feira, veio: %s", he.Message)
	}
}

// --- fronteiras de IsLockedAt (puras, sem emulator) ---

func toronto(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Toronto")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	return loc
}

// Sem voluntário efetivo não há trava, nem mesmo em registro `realizado` de
// data antiga (BR-AF-AGD-014).
func TestIsLockedAt_SemVoluntarioNuncaTrava(t *testing.T) {
	loc := toronto(t)
	ag := &atendimento.Agendamento{Date: "2020-01-01", Status: "realizado"}
	if atendimento.IsLockedAt(ag, time.Date(2026, 8, 16, 12, 0, 0, 0, loc)) {
		t.Fatal("registro sem actualVolunteerPessoaId não pode travar")
	}
}

// Emergencial com voluntário efetivo trava na hora — a trava é propriedade do
// emergencial, não do relógio (BR-AF-AGD-006).
func TestIsLockedAt_EmergencialTravaImediatamente(t *testing.T) {
	loc := toronto(t)
	ag := &atendimento.Agendamento{
		Date: "2026-08-16", IsEmergency: true, ActualVolunteerPessoaID: "atendente",
	}
	// Meio-dia do PRÓPRIO dia do atendimento: para um regular a janela estaria
	// bem aberta; para o emergencial já está travado.
	if !atendimento.IsLockedAt(ag, time.Date(2026, 8, 16, 12, 0, 0, 0, loc)) {
		t.Fatal("emergencial com voluntário efetivo deve travar imediatamente")
	}
}

// A janela de correção cobre todo `date` e todo `date + 1`; a trava cai às
// 00:00 de `date + 2` (BR-AF-AGD-013, interpretação da dona 2026-07-09).
func TestIsLockedAt_FronteiraDeMeiaNoite(t *testing.T) {
	loc := toronto(t)
	ag := &atendimento.Agendamento{Date: "2026-08-12", ActualVolunteerPessoaID: "atendente"}

	casos := []struct {
		nome    string
		momento time.Time
		travado bool
	}{
		{"00:00 do próprio dia", time.Date(2026, 8, 12, 0, 0, 0, 0, loc), false},
		{"23:59:59 do próprio dia", time.Date(2026, 8, 12, 23, 59, 59, 0, loc), false},
		{"meio-dia de date+1", time.Date(2026, 8, 13, 12, 0, 0, 0, loc), false},
		{"23:59:59 de date+1", time.Date(2026, 8, 13, 23, 59, 59, 0, loc), false},
		{"00:00:00 de date+2", time.Date(2026, 8, 14, 0, 0, 0, 0, loc), true},
		{"muito depois", time.Date(2026, 9, 1, 0, 0, 0, 0, loc), true},
	}
	for _, c := range casos {
		if got := atendimento.IsLockedAt(ag, c.momento); got != c.travado {
			t.Errorf("%s: esperava travado=%v, veio %v", c.nome, c.travado, got)
		}
	}
}

// DST: a fronteira é a meia-noite CIVIL de date+2, não "date + 48h". No fim de
// semana da virada para o horário de verão (2026-03-08, +1h às 02:00) a janela
// dura 47h reais; no da volta (2026-11-01, -1h) dura 49h. Em ambos, o corte é
// a mesma meia-noite do calendário.
func TestLockBoundary_TravessiaDeDST(t *testing.T) {
	loc := toronto(t)
	casos := []struct {
		nome     string
		date     string
		esperada time.Time
	}{
		{"primavera (adianta 1h em 2026-03-08)", "2026-03-07", time.Date(2026, 3, 9, 0, 0, 0, 0, loc)},
		{"outono (atrasa 1h em 2026-11-01)", "2026-10-31", time.Date(2026, 11, 2, 0, 0, 0, 0, loc)},
		{"virada de mês", "2026-01-30", time.Date(2026, 2, 1, 0, 0, 0, 0, loc)},
		{"virada de ano", "2026-12-30", time.Date(2027, 1, 1, 0, 0, 0, 0, loc)},
	}
	for _, c := range casos {
		got, err := atendimento.LockBoundary(c.date)
		if err != nil {
			t.Fatalf("%s: LockBoundary(%s): %v", c.nome, c.date, err)
		}
		if !got.Equal(c.esperada) {
			t.Errorf("%s: esperava %s, veio %s", c.nome, c.esperada, got)
		}
	}
}

func TestIsLockedAt_FronteiraNosDiasDeDST(t *testing.T) {
	loc := toronto(t)
	casos := []struct {
		nome    string
		date    string
		momento time.Time
		travado bool
	}{
		// Primavera: 23:59:59 de date+1 (já em EDT) ainda é janela aberta.
		{"primavera, fim de date+1", "2026-03-07", time.Date(2026, 3, 8, 23, 59, 59, 0, loc), false},
		{"primavera, 00:00 de date+2", "2026-03-07", time.Date(2026, 3, 9, 0, 0, 0, 0, loc), true},
		// Outono: o dia extra de 25h não adianta a trava.
		{"outono, fim de date+1", "2026-10-31", time.Date(2026, 11, 1, 23, 59, 59, 0, loc), false},
		{"outono, 00:00 de date+2", "2026-10-31", time.Date(2026, 11, 2, 0, 0, 0, 0, loc), true},
	}
	for _, c := range casos {
		ag := &atendimento.Agendamento{Date: c.date, ActualVolunteerPessoaID: "atendente"}
		if got := atendimento.IsLockedAt(ag, c.momento); got != c.travado {
			t.Errorf("%s: esperava travado=%v, veio %v", c.nome, c.travado, got)
		}
	}
}

// --- update: validações pré-I/O dos campos novos ---

func TestUpdateAgendamento_InvalidPlannedVolunteerJSON_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.UpdateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()}, "id",
		atendimento.UpdateAgendamentoPayload{PlannedVolunteerPessoaID: json.RawMessage(`123`)})
	expectHTTPError(t, err, 400)
}

func TestUpdateAgendamento_InvalidActualVolunteerJSON_Returns400(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.UpdateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()}, "id",
		atendimento.UpdateAgendamentoPayload{ActualVolunteerPessoaID: json.RawMessage(`{"a":1}`)})
	expectHTTPError(t, err, 400)
}

// --- Passo 9 (P10): pessoaId — validação de remoção é PRÉ-transação (mesmo
// padrão de slot/status inválidos): cliente nil prova que nenhum I/O acontece
// antes do 400. pessoaId é a EXCEÇÃO entre os RawMessage do struct — null/""
// não limpa, é 400 (pessoaId obrigatório desde a P7). Casos de troca válida
// (resolução de cadeia, tombstone) exigem I/O e vivem em
// agendamento_vinculo_integration_test.go (Passo 11).

func TestUpdateAgendamento_PessoaIdNull_Returns400_SemTocarFirestore(t *testing.T) {
	svc := atendimento.NewService(nil) // client nil: I/O panicaria se o guard não rodasse antes
	_, err := svc.UpdateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()}, "id",
		atendimento.UpdateAgendamentoPayload{PessoaID: json.RawMessage(`null`)})
	expectHTTPError(t, err, 400)
	if he, ok := err.(*atendimento.HTTPError); ok && he.Message != "pessoa é obrigatória" {
		t.Errorf("mensagem = %q, esperava %q", he.Message, "pessoa é obrigatória")
	}
}

func TestUpdateAgendamento_PessoaIdVazio_Returns400_SemTocarFirestore(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.UpdateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()}, "id",
		atendimento.UpdateAgendamentoPayload{PessoaID: json.RawMessage(`""`)})
	expectHTTPError(t, err, 400)
	if he, ok := err.(*atendimento.HTTPError); ok && he.Message != "pessoa é obrigatória" {
		t.Errorf("mensagem = %q, esperava %q", he.Message, "pessoa é obrigatória")
	}
}

func TestUpdateAgendamento_PessoaIdEspacosEmBranco_Returns400_SemTocarFirestore(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.UpdateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()}, "id",
		atendimento.UpdateAgendamentoPayload{PessoaID: json.RawMessage(`"   "`)})
	expectHTTPError(t, err, 400)
	if he, ok := err.(*atendimento.HTTPError); ok && he.Message != "pessoa é obrigatória" {
		t.Errorf("mensagem = %q, esperava %q", he.Message, "pessoa é obrigatória")
	}
}

func TestUpdateAgendamento_PessoaIdJSONInvalido_Returns400_SemTocarFirestore(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.UpdateAgendamento(context.Background(), pessoas.Principal{PessoaID: "actor", Roles: atendimentoRoles()}, "id",
		atendimento.UpdateAgendamentoPayload{PessoaID: json.RawMessage(`123`)})
	expectHTTPError(t, err, 400)
	if he, ok := err.(*atendimento.HTTPError); ok && he.Message != "valor inválido para pessoaId" {
		t.Errorf("mensagem = %q, esperava %q", he.Message, "valor inválido para pessoaId")
	}
}
