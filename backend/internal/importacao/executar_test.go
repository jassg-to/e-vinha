package importacao

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// sondaFake é o fake de struct que R2-F3 pede — SEM emulador, sem bufconn.
// verificarAlvo carrega toda a decisão; o fake só devolve o que o teste
// programou. `contagens` é chaveado por `colecao` (coleção de topo) ou
// `colecao+"#group"` (collection group) — a mesma distinção que
// DescritorColecao.CollectionGroup carrega.
type sondaFake struct {
	contagens map[string]int
	topo      map[string]int
	erro      error
}

func chaveContagem(colecao string, collectionGroup bool) string {
	if collectionGroup {
		return colecao + "#group"
	}
	return colecao
}

func (s sondaFake) Contar(ctx context.Context, colecao string, collectionGroup bool) (int, error) {
	if s.erro != nil {
		return 0, s.erro
	}
	return s.contagens[chaveContagem(colecao, collectionGroup)], nil
}

func (s sondaFake) ColecoesDeTopo(ctx context.Context) (map[string]int, error) {
	if s.erro != nil {
		return nil, s.erro
	}
	return s.topo, nil
}

// TestVerificarAlvo_EstadoAntes_ContaTodosOsDescritores prova o Passo 19/20
// (Architect.md §D10, tasks.md "estado antes com todos os descritores"):
// ContagensModulos cobre TODOS os descritores das TRÊS fontes, não só a da
// execução — inclusive as duas coleções de collection group do Almoço.
func TestVerificarAlvo_EstadoAntes_ContaTodosOsDescritores(t *testing.T) {
	sonda := sondaFake{
		contagens: map[string]int{
			"eventos":                       5,
			chaveContagem("reservas", true): 431,
			chaveContagem("produtos", true): 17,
			chaveContagem("compras", true):  6,
			"agendamentos":                  9,
			"passes":                        3,
			"prescricoes":                   2,
			"inscricoesServicoMensal":       1,
			"servicosMensais":               4,
			"membros":                       20,
			"pessoas":                       100,
		},
		topo: map[string]int{},
	}
	estado, err := verificarAlvo(context.Background(), sonda, "emulador", FonteAlmoco)
	if err != nil {
		t.Fatalf("verificarAlvo: %v", err)
	}

	esperado := map[string]int{
		"eventos": 5, "reservas": 431, "produtos": 17, "compras": 6,
		"agendamentos": 9, "passes": 3, "prescricoes": 2, "inscricoesServicoMensal": 1, "servicosMensais": 4,
		"membros": 20,
	}
	if len(estado.ContagensModulos) != len(esperado) {
		t.Fatalf("esperava %d descritores contados, veio %d: %+v", len(esperado), len(estado.ContagensModulos), estado.ContagensModulos)
	}
	for col, n := range esperado {
		if estado.ContagensModulos[col] != n {
			t.Errorf("ContagensModulos[%q] = %d, esperava %d", col, estado.ContagensModulos[col], n)
		}
	}
	if estado.Pessoas != 100 {
		t.Errorf("Pessoas = %d, esperava 100", estado.Pessoas)
	}
}

// TestVerificarAlvo_Producao_ColecaoDeTopoConhecida_NaoAborta prova que o
// conjunto conhecido (colecoesDeTopoConhecidas, modulo.go) passa em
// produção sem abortar — inclusive pessoas/users/audit/importacoes/
// importacaoControle e as coleções de topo dos três descritores.
func TestVerificarAlvo_Producao_ColecaoDeTopoConhecida_NaoAborta(t *testing.T) {
	sonda := sondaFake{
		contagens: map[string]int{},
		topo: map[string]int{
			"pessoas": 100, "users": 5, "audit": 900, "importacoes": 12, CollectionImportacaoControle: 2,
			"eventos": 5, "agendamentos": 9, "membros": 20,
		},
	}
	estado, err := verificarAlvo(context.Background(), sonda, "producao", FonteAlmoco)
	if err != nil {
		t.Fatalf("coleções conhecidas não deveriam abortar em produção: %v", err)
	}
	if estado.ColecoesDeTopo["pessoas"] != 100 {
		t.Errorf("estadoAntes deveria registrar as contagens de topo, veio %+v", estado.ColecoesDeTopo)
	}
}

// TestVerificarAlvo_Producao_ColecaoDeTopoDesconhecida_Aborta prova a
// Barreira 5b (Architect.md §D10): em produção, coleção de topo FORA do
// conjunto conhecido aborta antes de qualquer escrita.
func TestVerificarAlvo_Producao_ColecaoDeTopoDesconhecida_Aborta(t *testing.T) {
	sonda := sondaFake{contagens: map[string]int{}, topo: map[string]int{"misteriosa": 3}}
	_, err := verificarAlvo(context.Background(), sonda, "producao", FonteMembros)
	if err == nil {
		t.Fatal("coleção de topo desconhecida deveria abortar em --producao")
	}
}

// TestVerificarAlvo_DestinosDeTeste_ColecaoDesconhecidaNaoAborta prova que
// a checagem estrita só vale em --producao (Architect.md §D10) — nos
// destinos de teste, qualquer coleção de topo passa (a carga não exige
// mais alvo vazio, Q10/harden R2-W10).
func TestVerificarAlvo_DestinosDeTeste_ColecaoDesconhecidaNaoAborta(t *testing.T) {
	for _, destino := range []string{"emulador", "test-evinha"} {
		sonda := sondaFake{contagens: map[string]int{}, topo: map[string]int{"misteriosa": 3}}
		_, err := verificarAlvo(context.Background(), sonda, destino, FonteAtendimento)
		if err != nil {
			t.Errorf("destino %q não deveria aplicar a checagem de produção: %v", destino, err)
		}
	}
}

// TestVerificarAlvo_ErroDaSonda_Propaga prova que um erro de leitura (ex.:
// emulador fora do ar) propaga sem ser engolido.
func TestVerificarAlvo_ErroDaSonda_Propaga(t *testing.T) {
	sonda := sondaFake{erro: context.DeadlineExceeded}
	_, err := verificarAlvo(context.Background(), sonda, "emulador", FonteMembros)
	if err == nil {
		t.Fatal("esperava o erro da sonda propagado")
	}
}

func TestResolverContraRaiz_NaoResolveContraCWD(t *testing.T) {
	dir := t.TempDir()
	outroDir := t.TempDir()

	cwdAntes, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	defer os.Chdir(cwdAntes)
	if err := os.Chdir(outroDir); err != nil {
		t.Fatalf("Chdir: %v", err)
	}

	got := resolverContraRaiz(dir, "dados-reais")
	esperado := filepath.Join(dir, "dados-reais")
	if got != esperado {
		t.Fatalf("resolverContraRaiz = %q, esperava %q (não deveria depender do CWD %q)", got, esperado, outroDir)
	}
}

func TestObservadorDeGuarda_ContaPorCoordenada_DuasNotificacoesMesmaCoordenadaContam1(t *testing.T) {
	rel := NovoRelatorio("emulador", false)
	obs := NovoObservador(rel)

	coord := Coordenada{Arquivo: "almoco.xlsx", Aba: "25 de janeiro", Linha: 10}
	obs.ObservarCoordenada(coord)
	obs.GuardaSuspensa("BR-ACL-014")
	obs.GuardaSuspensa("BR-ACL-014") // retry da mesma transação — mesma coordenada em voo

	if rel.GuardasSuspensas["BR-ACL-014"] != 1 {
		t.Fatalf("duas notificações da MESMA coordenada deveriam contar 1, veio %d", rel.GuardasSuspensas["BR-ACL-014"])
	}

	outraCoord := Coordenada{Arquivo: "almoco.xlsx", Aba: "25 de janeiro", Linha: 11}
	obs.ObservarCoordenada(outraCoord)
	obs.GuardaSuspensa("BR-ACL-014")

	if rel.GuardasSuspensas["BR-ACL-014"] != 2 {
		t.Fatalf("coordenada NOVA deveria incrementar para 2, veio %d", rel.GuardasSuspensas["BR-ACL-014"])
	}
}

// TestCheckinAoMeioDia_MeioDiaTorontoNaoMeiaNoite prova a decisão do §D4
// (F3, EvalReport): meio-dia de America/Toronto convertido para UTC, nunca
// meia-noite — que cairia no dia anterior sob fuso vizinho a leste.
func TestCheckinAoMeioDia_MeioDiaTorontoNaoMeiaNoite(t *testing.T) {
	loc, err := time.LoadLocation("America/Toronto")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}

	// 2026-05-31 cai em EDT (UTC-4) — meio-dia Toronto = 16:00 UTC.
	got, err := checkinAoMeioDia("2026-05-31")
	if err != nil {
		t.Fatalf("checkinAoMeioDia: %v", err)
	}
	esperado := time.Date(2026, 5, 31, 12, 0, 0, 0, loc).UTC()
	if !got.Equal(esperado) {
		t.Fatalf("checkinAoMeioDia(2026-05-31) = %v, esperava %v (meio-dia Toronto em UTC)", got, esperado)
	}
	if got.UTC().Hour() == 0 {
		t.Fatal("checkinAoMeioDia não pode resolver para meia-noite UTC — é exatamente o bug que o §D4 evita")
	}

	// 2026-01-15 cai em EST (UTC-5) — confere que o fuso não fica fixo.
	gotInverno, err := checkinAoMeioDia("2026-01-15")
	if err != nil {
		t.Fatalf("checkinAoMeioDia (inverno): %v", err)
	}
	esperadoInverno := time.Date(2026, 1, 15, 12, 0, 0, 0, loc).UTC()
	if !gotInverno.Equal(esperadoInverno) {
		t.Fatalf("checkinAoMeioDia(2026-01-15) = %v, esperava %v", gotInverno, esperadoInverno)
	}

	if _, err := checkinAoMeioDia("não-é-uma-data"); err == nil {
		t.Fatal("data inválida deveria devolver erro, não zero-value silencioso")
	}
}
