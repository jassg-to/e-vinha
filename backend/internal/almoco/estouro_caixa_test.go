package almoco

import (
	"testing"
	"time"
)

func fp(v float64) *float64 { return &v }

func TestEstourosVagas(t *testing.T) {
	item := func(typ, cat string, q int) []ReservaItem {
		return []ReservaItem{{Type: typ, Categoria: cat, Quantidade: q}}
	}
	cases := []struct {
		name     string
		ev       *Evento
		old, new []ReservaItem
		want     []Estouro
	}{
		{"pool nil (véspera) nunca dispara", &Evento{}, nil, item("vegana", "adulto", 5), nil},
		{"pool 0 + 1 vegana", &Evento{VeganWalkinRemaining: fp(0)}, nil, item("vegana", "adulto", 1),
			[]Estouro{{Motivo: "vaga", Nome: "vegana"}}},
		{"infantil com pool 0,5 não dispara", &Evento{VeganWalkinRemaining: fp(0.5)}, nil, item("vegana", "infantil", 1), nil},
		{"infantil com pool 0,25 dispara", &Evento{VeganWalkinRemaining: fp(0.25)}, nil, item("vegana", "infantil", 1),
			[]Estouro{{Motivo: "vaga", Nome: "vegana"}}},
		{"pool negativa e edição que só tira itens não dispara", &Evento{TradicionalWalkinRemaining: fp(-2)},
			item("tradicional", "adulto", 2), item("tradicional", "adulto", 1), nil},
		{"pool negativa sem mudança (só anotação) não dispara", &Evento{TradicionalWalkinRemaining: fp(-2)},
			item("tradicional", "adulto", 2), item("tradicional", "adulto", 2), nil},
		{"take-out não dispara", &Evento{TradicionalWalkinRemaining: fp(0)}, nil, item("tradicional", "pote", 3), nil},
		{"três tipos na ordem fixa", &Evento{TradicionalWalkinRemaining: fp(0), SimplesWalkinRemaining: fp(0), VeganWalkinRemaining: fp(0)},
			nil, []ReservaItem{
				{Type: "vegana", Categoria: "adulto", Quantidade: 1},
				{Type: "simples", Categoria: "adulto", Quantidade: 1},
				{Type: "tradicional", Categoria: "adulto", Quantidade: 1},
			},
			[]Estouro{{Motivo: "vaga", Nome: "tradicional"}, {Motivo: "vaga", Nome: "simples"}, {Motivo: "vaga", Nome: "vegana"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := estourosVagas(c.ev, c.old, c.new)
			if len(got) != len(c.want) {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("got[%d] = %+v, want %+v", i, got[i], c.want[i])
				}
			}
		})
	}
}

func TestMensagemEstouros(t *testing.T) {
	cases := []struct {
		name string
		in   []Estouro
		want string
	}{
		{"só vaga", []Estouro{{Motivo: "vaga", Nome: "vegana"}}, "Sem vaga de walk-in: vegana."},
		{"só estoque", []Estouro{{Motivo: "estoque", Nome: "Pudim"}}, "Estoque esgotado: Pudim."},
		{"só pessoa", []Estouro{{Motivo: "pessoa-duplicada"}}, "Já existe uma reserva vinculada a esta pessoa neste evento."},
		{"ordem fixa: pessoa, vagas, produtos (entrada embaralhada)", []Estouro{
			{Motivo: "estoque", Nome: "Pudim"},
			{Motivo: "vaga", Nome: "vegana"},
			{Motivo: "pessoa-duplicada"},
		}, "Já existe uma reserva vinculada a esta pessoa neste evento. Sem vaga de walk-in: vegana. Estoque esgotado: Pudim."},
		{"vários de cada", []Estouro{
			{Motivo: "vaga", Nome: "tradicional"}, {Motivo: "vaga", Nome: "vegana"},
			{Motivo: "estoque", Nome: "Pudim"}, {Motivo: "estoque", Nome: "Brigadeiro"},
		}, "Sem vaga de walk-in: tradicional, vegana. Estoque esgotado: Pudim, Brigadeiro."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := mensagemEstouros(c.in); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
	if MsgPessoaDuplicadaNoEvento != "já existe uma reserva vinculada a esta pessoa neste evento" {
		t.Error("a constante MsgPessoaDuplicadaNoEvento não pode mudar (Critic R4-N1)")
	}
}

func TestDetalheRemocao(t *testing.T) {
	agora := time.Now()
	cases := []struct {
		name string
		r    *Reserva
		want string
	}{
		{"sem nada", &Reserva{}, ""},
		{"só check-in", &Reserva{CheckedInAt: &agora}, "; tinha check-in"},
		{"pagamentos mistos com total", &Reserva{Payments: []Payment{
			{Method: "dinheiro", Amount: 1000}, {Method: "etransfer", Amount: 500}, {Method: "dinheiro", Amount: 250},
		}}, "; pagamentos removidos: total 1750 centavos (dinheiro 1250, etransfer 500)"},
		{"os dois", &Reserva{CheckedInAt: &agora, Payments: []Payment{{Method: "square", Amount: 300}}},
			"; tinha check-in; pagamentos removidos: total 300 centavos (square 300)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := detalheRemocao(c.r); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestUsaGateTresTipos(t *testing.T) {
	ev := &Evento{Date: "2026-12-10"}
	if usaGateTresTipos(ev, "2026-12-04", false) {
		t.Error("data futura fora do Caixa deve usar o gate de 2 grupos")
	}
	if !usaGateTresTipos(ev, "2026-12-04", true) {
		t.Error("Caixa (exceção E) usa o gate de 3 tipos mesmo em data futura")
	}
	if !usaGateTresTipos(ev, "2026-12-10", false) {
		t.Error("dia do evento usa o gate de 3 tipos")
	}
	if !usaGateTresTipos(ev, "2026-12-20", false) {
		t.Error("data passada na janela segue a regra do dia (Q8 (a))")
	}
}
