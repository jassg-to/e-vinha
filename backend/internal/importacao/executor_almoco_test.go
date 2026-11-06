package importacao

import (
	"strings"
	"testing"
)

// TestExecutorAlmoco_Parsear_IndicePorReservaNaOrdem prova o Passo 15
// (Architect.md §D1, tasks.md "um índice por reserva, na ordem"): Parsear
// monta UMA ocorrência de identidade por reserva, e idxReserva[e][r] aponta
// para o índice certo em Ocorrencias() — na mesma ordem de iteração que
// Escrever usa.
//
// Desde AD-071 (§D15) só há um evento — o da primeira aba de FonteLida.Abas.
// A segunda aba do snapshot tem lixo que quebraria o parser se fosse lida:
// o teste prova também que Parsear usa só Abas[0].
func TestExecutorAlmoco_Parsear_IndicePorReservaNaOrdem(t *testing.T) {
	abaSetembro := "Setembro" // 46292 = 2026-09-27
	abaLixo := "Janeiro"
	celulas := map[string]map[string]string{
		abaSetembro: {
			"A1": "46292", "E2": "25.00", "H2": "18.00", "T4": "Notas",
			"A4": "555-0001", "B4": "Ana", "D4": "here", "E4": "1",
			"A5": "555-0002", "B5": "Bruno", "D5": "here", "E5": "1",
			"A6": "555-0003", "B6": "Carla", "D6": "here", "E6": "1",
		},
		abaLixo: {
			// Nada disto pode ser lido: A1 inválido e dinheiro ilegível
			// quebrariam validarAbaEventoAlmoco/paraCentavos.
			"A1": "não é data", "E2": "isto não é dinheiro", "E4": "isto não é quantidade",
		},
	}
	f := almocoFixtureMultiAbas(t, []string{abaSetembro, abaLixo}, celulas)

	exec := novoExecutorAlmoco(nil)
	rel := NovoRelatorio("emulador", true)
	if err := exec.Parsear(FonteLida{Planilha: f, Abas: []string{abaSetembro, abaLixo}}, rel); err != nil {
		t.Fatalf("Parsear não deveria ler a segunda aba (AD-071): %v", err)
	}
	if exec.Fonte() != FonteAlmoco {
		t.Errorf("Fonte() = %q, esperava %q", exec.Fonte(), FonteAlmoco)
	}

	if len(exec.eventos) != 1 || exec.eventos[0].Aba != abaSetembro {
		t.Fatalf("esperava 1 evento (%q), veio %+v", abaSetembro, exec.eventos)
	}
	if len(exec.eventos[0].Reservas) != 3 {
		t.Fatalf("esperava 3 reservas, veio %d", len(exec.eventos[0].Reservas))
	}

	ocorrencias := exec.Ocorrencias()
	if len(ocorrencias) != 3 {
		t.Fatalf("esperava 3 ocorrências (uma por reserva), veio %d", len(ocorrencias))
	}

	esperado := []int{0, 1, 2}
	if len(exec.idxReserva) != 1 || len(exec.idxReserva[0]) != len(esperado) {
		t.Fatalf("idxReserva = %v, esperava [%v]", exec.idxReserva, esperado)
	}
	for ri, want := range esperado {
		if exec.idxReserva[0][ri] != want {
			t.Errorf("idxReserva[0][%d] = %d, esperava %d", ri, exec.idxReserva[0][ri], want)
		}
	}

	// Cada ocorrência traz o nome e o papel certos, na mesma ordem — prova
	// que "um índice por reserva" não é coincidência de contagem.
	nomesEsperados := []string{"Ana", "Bruno", "Carla"}
	for i, nome := range nomesEsperados {
		if ocorrencias[i].NomeCru != nome {
			t.Errorf("ocorrencias[%d].NomeCru = %q, esperava %q", i, ocorrencias[i].NomeCru, nome)
		}
		if ocorrencias[i].Papel != "reservante" || ocorrencias[i].Origem != "almoco" {
			t.Errorf("ocorrencias[%d] = %+v, esperava Papel=reservante Origem=almoco", i, ocorrencias[i])
		}
	}

	// O relatório diz qual aba foi importada (Analyst.md, EARS de AD-071).
	avisoWant := `almoco: aba "Setembro" aceita como evento de 2026-09-27`
	achou := 0
	for _, a := range rel.Avisos {
		if strings.Contains(a, "aceita como evento") {
			achou++
			if a != avisoWant {
				t.Errorf("aviso = %q, esperava %q", a, avisoWant)
			}
		}
	}
	if achou != 1 {
		t.Errorf("esperava exatamente 1 aviso 'aceita como evento', veio %d: %v", achou, rel.Avisos)
	}
}

// TestExecutorAlmoco_Parsear_SemAbas_Recusa prova a guarda de FonteLida sem
// Abas preenchidas (bug de quem montou FonteLida, não dado ruim).
func TestExecutorAlmoco_Parsear_SemAbas_Recusa(t *testing.T) {
	exec := novoExecutorAlmoco(nil)
	rel := NovoRelatorio("emulador", true)
	if err := exec.Parsear(FonteLida{}, rel); err == nil {
		t.Fatal("esperava recusa: FonteLida sem lista de abas")
	}
}
