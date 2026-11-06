package atendimento_test

import (
	"context"
	"testing"
	"time"

	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
)

// Pure-logic tests de af-passes-prescricoes (Passo 14) — sem emulator, sobre
// fixtures em memória.

// --- Janela28Floor / ReferenciaVisibilidadeJanela / PrescricaoVisivelNaJanela ---

func TestJanela28Floor(t *testing.T) {
	got, err := atendimento.Janela28Floor("2026-08-28")
	if err != nil {
		t.Fatalf("erro: %v", err)
	}
	if got != "2026-07-31" {
		t.Errorf("esperava 2026-07-31, veio %q", got)
	}
}

func TestReferenciaVisibilidadeJanela_UsaUltimoPasseEmQuandoPreenchido(t *testing.T) {
	p := &atendimento.Prescricao{UltimoPasseEm: "2026-08-01", CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	got, err := atendimento.ReferenciaVisibilidadeJanela(p)
	if err != nil {
		t.Fatalf("erro: %v", err)
	}
	if got != "2026-08-01" {
		t.Errorf("esperava 2026-08-01, veio %q", got)
	}
}

// "se nunca houve passe, a criação" (Analyst.md, edge case).
func TestReferenciaVisibilidadeJanela_UsaCreatedAtQuandoNuncaTevePasse(t *testing.T) {
	p := &atendimento.Prescricao{UltimoPasseEm: "", CreatedAt: time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC)}
	got, err := atendimento.ReferenciaVisibilidadeJanela(p)
	if err != nil {
		t.Fatalf("erro: %v", err)
	}
	// 12:00 UTC cai no mesmo dia civil em America/Toronto (UTC-4/-5).
	if got != "2026-08-05" {
		t.Errorf("esperava 2026-08-05, veio %q", got)
	}
}

// Variante 1: dentro da janela via ultimoPasseEm.
func TestPrescricaoVisivelNaJanela_UltimoPasseEmDentro(t *testing.T) {
	floor, _ := atendimento.Janela28Floor("2026-08-28")
	p := &atendimento.Prescricao{UltimoPasseEm: "2026-08-01"} // == floor, limite inclusivo
	visivel, err := atendimento.PrescricaoVisivelNaJanela(p, floor)
	if err != nil {
		t.Fatalf("erro: %v", err)
	}
	if !visivel {
		t.Error("esperava visível (no limite da janela)")
	}
}

func TestPrescricaoVisivelNaJanela_UltimoPasseEmFora(t *testing.T) {
	floor, _ := atendimento.Janela28Floor("2026-08-28")
	p := &atendimento.Prescricao{UltimoPasseEm: "2026-07-30"} // 1 dia antes do floor
	visivel, err := atendimento.PrescricaoVisivelNaJanela(p, floor)
	if err != nil {
		t.Fatalf("erro: %v", err)
	}
	if visivel {
		t.Error("esperava oculta (fora da janela)")
	}
}

// Variante 2: dentro/fora via createdAt (nunca teve passe).
func TestPrescricaoVisivelNaJanela_CreatedAtDentro(t *testing.T) {
	floor, _ := atendimento.Janela28Floor("2026-08-28")
	p := &atendimento.Prescricao{UltimoPasseEm: "", CreatedAt: time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)}
	visivel, err := atendimento.PrescricaoVisivelNaJanela(p, floor)
	if err != nil {
		t.Fatalf("erro: %v", err)
	}
	if !visivel {
		t.Error("esperava visível (createdAt dentro da janela)")
	}
}

func TestPrescricaoVisivelNaJanela_CreatedAtFora(t *testing.T) {
	floor, _ := atendimento.Janela28Floor("2026-08-28")
	p := &atendimento.Prescricao{UltimoPasseEm: "", CreatedAt: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	visivel, err := atendimento.PrescricaoVisivelNaJanela(p, floor)
	if err != nil {
		t.Fatalf("erro: %v", err)
	}
	if visivel {
		t.Error("esperava oculta (createdAt fora da janela)")
	}
}

// --- AvulsosDaFonte3: exclusão cruzada (PSS-001) + dedupe (R1-W1) ---

func TestAvulsosDaFonte3_ExcluiAvulsoDeAgendamentoJaListado(t *testing.T) {
	passes := []*atendimento.Passe{
		{ID: "passe-1", PessoaID: "p1", AppointmentID: "ag-1"},
	}
	agendamentoIDs := map[string]bool{"ag-1": true}
	got := atendimento.AvulsosDaFonte3(passes, agendamentoIDs)
	if len(got) != 0 {
		t.Errorf("esperava 0 (excluído por PSS-001), veio %d", len(got))
	}
}

func TestAvulsosDaFonte3_MantemAvulsoSemAgendamento(t *testing.T) {
	passes := []*atendimento.Passe{
		{ID: "passe-1", PessoaID: "p1"},
	}
	got := atendimento.AvulsosDaFonte3(passes, map[string]bool{})
	if len(got) != 1 || got[0].ID != "passe-1" {
		t.Fatalf("esperava [passe-1], veio %+v", got)
	}
}

func TestAvulsosDaFonte3_MantemAvulsoDeAgendamentoNaoListado(t *testing.T) {
	// appointmentId aponta para um agendamento que NÃO está na fonte 1 desta
	// data (ex.: mudou de data) — não é excluído.
	passes := []*atendimento.Passe{
		{ID: "passe-1", PessoaID: "p1", AppointmentID: "ag-fora-da-lista"},
	}
	got := atendimento.AvulsosDaFonte3(passes, map[string]bool{"ag-1": true})
	if len(got) != 1 {
		t.Fatalf("esperava 1, veio %d", len(got))
	}
}

// Vinculados (prescricaoId != "") nunca aparecem na fonte 3 — são fonte 2.
func TestAvulsosDaFonte3_ExcluiVinculado(t *testing.T) {
	passes := []*atendimento.Passe{
		{ID: "passe-1", PessoaID: "p1", PrescricaoID: "presc-1"},
	}
	got := atendimento.AvulsosDaFonte3(passes, map[string]bool{})
	if len(got) != 0 {
		t.Errorf("esperava 0 (vinculado não é avulso), veio %d", len(got))
	}
}

// Dedupe por pessoa: dois avulsos da mesma pessoa no mesmo dia → só o mais
// recente por CreatedAt aparece (R1-W1).
func TestAvulsosDaFonte3_DedupePorPessoa_MaisRecenteVence(t *testing.T) {
	antigo := time.Date(2026, 8, 19, 9, 0, 0, 0, time.UTC)
	recente := time.Date(2026, 8, 19, 15, 0, 0, 0, time.UTC)
	passes := []*atendimento.Passe{
		{ID: "passe-antigo", PessoaID: "p1", CreatedAt: antigo},
		{ID: "passe-recente", PessoaID: "p1", CreatedAt: recente},
	}
	got := atendimento.AvulsosDaFonte3(passes, map[string]bool{})
	if len(got) != 1 || got[0].ID != "passe-recente" {
		t.Fatalf("esperava só passe-recente, veio %+v", got)
	}
}

// --- MaisRecentePorPessoa: recebeuPasseHoje/passeHojeId ---

func TestMaisRecentePorPessoa_UmPassePorPessoa(t *testing.T) {
	passes := []*atendimento.Passe{
		{ID: "passe-1", PessoaID: "p1", CreatedAt: time.Now()},
		{ID: "passe-2", PessoaID: "p2", CreatedAt: time.Now()},
	}
	got := atendimento.MaisRecentePorPessoa(passes)
	if len(got) != 2 || got["p1"].ID != "passe-1" || got["p2"].ID != "passe-2" {
		t.Fatalf("mapa inesperado: %+v", got)
	}
}

func TestMaisRecentePorPessoa_DoisPassesMesmaPessoa_EscolheOMaisRecente(t *testing.T) {
	antigo := time.Date(2026, 8, 19, 9, 0, 0, 0, time.UTC)
	recente := time.Date(2026, 8, 19, 15, 0, 0, 0, time.UTC)
	passes := []*atendimento.Passe{
		{ID: "passe-antigo", PessoaID: "p1", CreatedAt: antigo},
		{ID: "passe-recente", PessoaID: "p1", CreatedAt: recente},
	}
	got := atendimento.MaisRecentePorPessoa(passes)
	if got["p1"].ID != "passe-recente" {
		t.Errorf("esperava passe-recente, veio %s", got["p1"].ID)
	}
}

// --- OrdenarItensAgendamento / OrdenarItensPorNome ---

func TestOrdenarItensAgendamento_PorSlotDepoisCreatedAt(t *testing.T) {
	itens := []*atendimento.CheckinItem{
		{Agendamento: &atendimento.Agendamento{ID: "a", Slot: atendimento.Slot1930}},
		{Agendamento: &atendimento.Agendamento{ID: "b", Slot: atendimento.Slot1810}},
		{Agendamento: &atendimento.Agendamento{ID: "c", Slot: atendimento.Slot1835}},
	}
	atendimento.OrdenarItensAgendamento(itens)
	got := []string{itens[0].Agendamento.ID, itens[1].Agendamento.ID, itens[2].Agendamento.ID}
	want := []string{"b", "c", "a"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ordem errada: got %v, want %v", got, want)
		}
	}
}

func TestOrdenarItensPorNome(t *testing.T) {
	itens := []*atendimento.CheckinItem{
		{Name: "Carla"},
		{Name: "Ana"},
		{Name: "Bruno"},
	}
	atendimento.OrdenarItensPorNome(itens)
	got := []string{itens[0].Name, itens[1].Name, itens[2].Name}
	want := []string{"Ana", "Bruno", "Carla"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ordem errada: got %v, want %v", got, want)
		}
	}
}

// --- ListCheckin: gate PRÉ-I/O ---

func TestListCheckin_NoAtendimentoForbidden(t *testing.T) {
	svc := atendimento.NewService(nil)
	_, err := svc.ListCheckin(context.Background(), map[string]string{}, "2026-08-19")
	expectHTTPError(t, err, 403)
}
