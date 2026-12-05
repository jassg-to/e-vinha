package almoco_test

// Integration tests da spec lancamento-almoco (emulator Firestore em localhost:8080; skip
// via newTestClient quando inalcançável): walk-in anônimo (D1), gate por fase (D2),
// pagamento junto (D3), remoção com check-in (D4) e divisão de anônima.
// Helpers reusados do pacote: newTestClient, clearCollection, roles, dateOffset,
// seedPessoa, rawID, expectHTTPError, auditDetalheParaAlvo, countAuditFor.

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

type lanEv struct {
	days             int // offset de hoje em Toronto
	meat, vegan      float64
	trad, simp, vegp *float64 // pools de walk-in (nil = vagas fechadas)
}

func f64(v float64) *float64 { return &v }

func lanSeedEvento(t *testing.T, client *firestore.Client, e lanEv) string {
	t.Helper()
	now := time.Now().UTC()
	data := map[string]interface{}{
		"date": dateOffset(t, e.days), "precoAdulto": 2500, "precoInfantil": 1000, "precoPote": 1500,
		"precoTakeoutCompleto": 2300, "meatCapacity": 90, "veganCapacity": 10,
		"meatRemaining": e.meat, "veganRemaining": e.vegan,
		"createdAt": now, "createdBy": "seed", "updatedAt": now,
	}
	if e.trad != nil {
		data["tradicionalWalkinRemaining"] = *e.trad
	}
	if e.simp != nil {
		data["simplesWalkinRemaining"] = *e.simp
	}
	if e.vegp != nil {
		data["veganWalkinRemaining"] = *e.vegp
	}
	ref := client.Collection("eventos").NewDoc()
	if _, err := ref.Set(context.Background(), data); err != nil {
		t.Fatalf("seed evento: %v", err)
	}
	return ref.ID
}

func lanSeedProduto(t *testing.T, client *firestore.Client, eventoID, nome string, remaining int) string {
	t.Helper()
	now := time.Now().UTC()
	ref := client.Collection("eventos").Doc(eventoID).Collection("produtos").NewDoc()
	if _, err := ref.Set(context.Background(), map[string]interface{}{
		"name": nome, "category": "sobremesa", "price": 500, "remaining": remaining,
		"createdAt": now, "createdBy": "seed", "updatedAt": now,
	}); err != nil {
		t.Fatalf("seed produto: %v", err)
	}
	return ref.ID
}

func lanReadEvento(t *testing.T, client *firestore.Client, id string) map[string]interface{} {
	t.Helper()
	snap, err := client.Collection("eventos").Doc(id).Get(context.Background())
	if err != nil {
		t.Fatalf("get evento: %v", err)
	}
	return snap.Data()
}

func lanNum(t *testing.T, v interface{}) float64 {
	t.Helper()
	switch n := v.(type) {
	case float64:
		return n
	case int64:
		return float64(n)
	}
	t.Fatalf("tipo numérico inesperado: %T (%v)", v, v)
	return 0
}

func lanCountReservas(t *testing.T, client *firestore.Client, evID string) int {
	t.Helper()
	snaps, err := client.Collection("eventos").Doc(evID).Collection("reservas").Documents(context.Background()).GetAll()
	if err != nil {
		t.Fatalf("listar reservas: %v", err)
	}
	return len(snaps)
}

func lanReadReserva(t *testing.T, client *firestore.Client, evID, rID string) map[string]interface{} {
	t.Helper()
	snap, err := client.Collection("eventos").Doc(evID).Collection("reservas").Doc(rID).Get(context.Background())
	if err != nil {
		t.Fatalf("get reserva: %v", err)
	}
	return snap.Data()
}

func lanItem(typ, cat string, q int) []almoco.ReservaItemPayload {
	return []almoco.ReservaItemPayload{{Type: typ, Categoria: cat, Quantidade: q}}
}

func lanPr() pessoas.Principal { return pessoas.Principal{PessoaID: "uid-lan", Roles: roles()} }

func lanSetup(t *testing.T) (*firestore.Client, *almoco.Service) {
	t.Helper()
	client := newTestClient(t)
	t.Cleanup(func() { client.Close() })
	clearCollection(t, client, "eventos")
	clearCollection(t, client, "audit")
	clearCollection(t, client, "pessoas")
	return client, almoco.NewService(client)
}

func lanEstouros(t *testing.T, err error) []almoco.Estouro {
	t.Helper()
	expectHTTPError(t, err, 409)
	return err.(*almoco.HTTPError).Estouros
}

func lanWalkIn(ev string, items []almoco.ReservaItemPayload) almoco.ReservaPayload {
	return almoco.ReservaPayload{Items: items, WalkIn: true}
}

// (a) walk-in anônimo só com produto e com prato.
func TestIntegration_Lancamento_WalkInAnonimo(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 7, meat: 50, vegan: 10})
	prod := lanSeedProduto(t, client, evID, "Pudim", -1)

	r1, err := svc.CreateReserva(ctx, lanPr(), evID, almoco.ReservaPayload{WalkIn: true, ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod, Quantity: 1}}})
	if err != nil {
		t.Fatalf("walk-in anônimo só com produto: %v", err)
	}
	r2, err := svc.CreateReserva(ctx, lanPr(), evID, lanWalkIn(evID, lanItem("tradicional", "adulto", 1)))
	if err != nil {
		t.Fatalf("segundo walk-in anônimo (sem 409 de duplicidade): %v", err)
	}
	for _, r := range []*almoco.Reserva{r1, r2} {
		if r.Name != "" || !r.Anonimo || r.PessoaID != "" {
			t.Errorf("resposta: name=%q anonimo=%v pessoaId=%q", r.Name, r.Anonimo, r.PessoaID)
		}
		d := lanReadReserva(t, client, evID, r.ID)
		if d["anonimo"] != true || d["pessoaId"] != "" {
			t.Errorf("doc: anonimo=%v pessoaId=%v", d["anonimo"], d["pessoaId"])
		}
		if a := auditDetalheParaAlvo(t, client, r.ID); !strings.Contains(a, "walk-in anônim") {
			t.Errorf("audit = %q", a)
		}
	}
}

// (b) anonimo sobrevive a pagamento, check-in e remoção de check-in (Risco 2).
func TestIntegration_Lancamento_AnonimoSobreviveAPagamentoECheckin(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 7, meat: 50, vegan: 10})
	r, err := svc.CreateReserva(ctx, lanPr(), evID, lanWalkIn(evID, lanItem("tradicional", "adulto", 1)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterPayment(ctx, lanPr(), evID, r.ID, almoco.RegisterPaymentPayload{Payments: []almoco.Payment{{Method: "dinheiro", Amount: 100}}}); err != nil {
		t.Fatal(err)
	}
	if d := lanReadReserva(t, client, evID, r.ID); d["anonimo"] != true {
		t.Errorf("após pagamento: anonimo=%v", d["anonimo"])
	}
	out, err := svc.UnsetCheckin(ctx, lanPr(), evID, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Name != "" || !out.Anonimo {
		t.Errorf("UnsetCheckin: name=%q anonimo=%v", out.Name, out.Anonimo)
	}
	if _, err := svc.SetCheckin(ctx, lanPr(), evID, r.ID); err != nil {
		t.Fatal(err)
	}
	if d := lanReadReserva(t, client, evID, r.ID); d["anonimo"] != true {
		t.Errorf("após check-in: anonimo=%v", d["anonimo"])
	}
}

// (c) PATCH de anônima sem pessoaId / null / "" continua anônima; com id vincula; null em
// reserva com pessoa → 400.
func TestIntegration_Lancamento_PatchAnonima(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 7, meat: 50, vegan: 10})
	r, err := svc.CreateReserva(ctx, lanPr(), evID, lanWalkIn(evID, lanItem("tradicional", "adulto", 1)))
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []json.RawMessage{nil, json.RawMessage(`null`), json.RawMessage(`""`), json.RawMessage(`"  "`)} {
		out, err := svc.UpdateReserva(ctx, lanPr(), evID, r.ID, almoco.ReservaPayload{Items: lanItem("tradicional", "adulto", 1), PessoaID: raw})
		if err != nil {
			t.Fatalf("PATCH com pessoaId=%s: %v", raw, err)
		}
		if !out.Anonimo || out.Name != "" {
			t.Errorf("pessoaId=%s: anonimo=%v name=%q", raw, out.Anonimo, out.Name)
		}
		if d := lanReadReserva(t, client, evID, r.ID); d["anonimo"] != true {
			t.Errorf("pessoaId=%s: doc anonimo=%v", raw, d["anonimo"])
		}
	}
	pid := seedPessoa(t, client, "Vinculada")
	out, err := svc.UpdateReserva(ctx, lanPr(), evID, r.ID, almoco.ReservaPayload{Items: lanItem("tradicional", "adulto", 1), PessoaID: rawID(pid)})
	if err != nil {
		t.Fatalf("vincular: %v", err)
	}
	if out.Anonimo || out.PessoaID != pid || out.Name != "Vinculada" {
		t.Errorf("vinculada: %+v", out)
	}
	if d := lanReadReserva(t, client, evID, r.ID); d["anonimo"] != false {
		t.Errorf("doc anonimo=%v, esperava false", d["anonimo"])
	}
	for _, raw := range []json.RawMessage{json.RawMessage(`null`), json.RawMessage(`""`)} {
		_, err := svc.UpdateReserva(ctx, lanPr(), evID, r.ID, almoco.ReservaPayload{Items: lanItem("tradicional", "adulto", 1), PessoaID: raw})
		expectHTTPError(t, err, 400)
	}
}

// (d) walk-in no dia, vagas abertas: pool de vegana 0 + 1 vegana → 409 com estouros; force → 201.
func TestIntegration_Lancamento_EstouroDeVagaNoDia(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 0, meat: 50, vegan: 10, trad: f64(5), simp: f64(5), vegp: f64(0)})
	_, err := svc.CreateReserva(ctx, lanPr(), evID, lanWalkIn(evID, lanItem("vegana", "adulto", 1)))
	est := lanEstouros(t, err)
	if len(est) != 1 || est[0] != (almoco.Estouro{Motivo: "vaga", Nome: "vegana"}) {
		t.Fatalf("estouros = %+v", est)
	}
	if !strings.Contains(err.Error(), "Sem vaga de walk-in: vegana.") {
		t.Errorf("mensagem = %v", err)
	}
	if n := lanCountReservas(t, client, evID); n != 0 {
		t.Errorf("nada deveria ter sido gravado, há %d reservas", n)
	}
	p := lanWalkIn(evID, lanItem("vegana", "adulto", 1))
	p.Force = true
	if _, err := svc.CreateReserva(ctx, lanPr(), evID, p); err != nil {
		t.Fatalf("com force: %v", err)
	}
	if got := lanNum(t, lanReadEvento(t, client, evID)["veganWalkinRemaining"]); got != -1 {
		t.Errorf("pool de vegana = %v, esperava -1", got)
	}
}

// (e) walk-in no dia: carne em 0 não gateia (3 tipos não checa carne/vegana).
func TestIntegration_Lancamento_WalkInNoDia_CarneNaoGateia(t *testing.T) {
	client, svc := lanSetup(t)
	evID := lanSeedEvento(t, client, lanEv{days: 0, meat: 0, vegan: 10, trad: f64(5)})
	if _, err := svc.CreateReserva(context.Background(), lanPr(), evID, lanWalkIn(evID, lanItem("tradicional", "adulto", 1))); err != nil {
		t.Fatalf("walk-in: %v", err)
	}
	if got := lanNum(t, lanReadEvento(t, client, evID)["meatRemaining"]); got != -1 {
		t.Errorf("meatRemaining = %v, esperava -1", got)
	}
}

// (e2) Nova reserva (sem walkIn) no dia, vagas abertas: gate de 3 tipos.
func TestIntegration_Lancamento_NovaReservaNoDia_GateDeTresTipos(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	pid := seedPessoa(t, client, "Nova Um")
	evID := lanSeedEvento(t, client, lanEv{days: 0, meat: 0, vegan: 10, trad: f64(5)})
	if _, err := svc.CreateReserva(ctx, lanPr(), evID, almoco.ReservaPayload{PessoaID: rawID(pid), Items: lanItem("tradicional", "adulto", 1)}); err != nil {
		t.Fatalf("meat 0 com vaga 5 deveria passar: %v", err)
	}
	pid2 := seedPessoa(t, client, "Nova Dois")
	evID2 := lanSeedEvento(t, client, lanEv{days: 0, meat: 50, vegan: 10, trad: f64(0)})
	_, err := svc.CreateReserva(ctx, lanPr(), evID2, almoco.ReservaPayload{PessoaID: rawID(pid2), Items: lanItem("tradicional", "adulto", 1)})
	est := lanEstouros(t, err)
	if len(est) != 1 || est[0].Nome != "tradicional" {
		t.Errorf("estouros = %+v", est)
	}
}

// (e3) PATCH sem caixa, evento de hoje, que só tira itens com carne negativa → 200.
func TestIntegration_Lancamento_PatchSoTirandoItens_CarneNegativa(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 0, meat: -3, vegan: 10, trad: f64(5)})
	pid := seedPessoa(t, client, "Tira Itens")
	p := almoco.ReservaPayload{PessoaID: rawID(pid), Items: lanItem("tradicional", "adulto", 2), Force: true}
	r, err := svc.CreateReserva(ctx, lanPr(), evID, p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateReserva(ctx, lanPr(), evID, r.ID, almoco.ReservaPayload{Items: lanItem("tradicional", "adulto", 1)}); err != nil {
		t.Fatalf("só tirando itens deveria ser 200: %v", err)
	}
}

// (e4) evento de hoje, vagas null (Q7 (a)): carne estourada passa; estoque 0 → 409 só com estoque.
func TestIntegration_Lancamento_NoDiaSemVagas_SoEstoque(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 0, meat: 0, vegan: 0})
	pid := seedPessoa(t, client, "Sem Vagas")
	if _, err := svc.CreateReserva(ctx, lanPr(), evID, almoco.ReservaPayload{PessoaID: rawID(pid), Items: lanItem("tradicional", "adulto", 1)}); err != nil {
		t.Fatalf("carne estourada sem vagas deveria passar: %v", err)
	}
	prod := lanSeedProduto(t, client, evID, "Pudim", 0)
	pid2 := seedPessoa(t, client, "Sem Vagas 2")
	_, err := svc.CreateReserva(ctx, lanPr(), evID, almoco.ReservaPayload{PessoaID: rawID(pid2), ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod, Quantity: 1}}})
	est := lanEstouros(t, err)
	if len(est) != 1 || est[0] != (almoco.Estouro{Motivo: "estoque", Nome: "Pudim"}) {
		t.Errorf("estouros = %+v", est)
	}
}

// (e5) data passada dentro da janela segue a regra do dia (Q8 (a)).
func TestIntegration_Lancamento_DataPassadaSegueRegraDoDia(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: -3, meat: 0, vegan: 10, trad: f64(5)})
	pid := seedPessoa(t, client, "Passada")
	if _, err := svc.CreateReserva(ctx, lanPr(), evID, almoco.ReservaPayload{PessoaID: rawID(pid), Items: lanItem("tradicional", "adulto", 1)}); err != nil {
		t.Fatalf("passada com carne 0 e vaga 5: %v", err)
	}
	evID2 := lanSeedEvento(t, client, lanEv{days: -3, meat: 50, vegan: 10, trad: f64(0)})
	pid2 := seedPessoa(t, client, "Passada 2")
	_, err := svc.CreateReserva(ctx, lanPr(), evID2, almoco.ReservaPayload{PessoaID: rawID(pid2), Items: lanItem("tradicional", "adulto", 1)})
	if est := lanEstouros(t, err); len(est) != 1 || est[0].Nome != "tradicional" {
		t.Errorf("estouros = %+v", est)
	}
}

// (e6) evento futuro: gate de 2 grupos, só aumento (Q6 (b)).
func TestIntegration_Lancamento_PeriodoDeReservas_GateDeDoisGrupos(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 7, meat: 0, vegan: 10})
	pid := seedPessoa(t, client, "Futura")
	_, err := svc.CreateReserva(ctx, lanPr(), evID, almoco.ReservaPayload{PessoaID: rawID(pid), Items: lanItem("tradicional", "adulto", 1)})
	expectHTTPError(t, err, 409)
	he := err.(*almoco.HTTPError)
	if he.Message != "capacidade de carne insuficiente" || len(he.Estouros) != 0 {
		t.Errorf("409 = %q estouros=%+v", he.Message, he.Estouros)
	}
	// Δcarne = 0 (só vegana) com carne negativa e vegana sobrando → 201.
	evNeg := lanSeedEvento(t, client, lanEv{days: 7, meat: -2, vegan: 10})
	pidV := seedPessoa(t, client, "Só Vegana")
	if _, err := svc.CreateReserva(ctx, lanPr(), evNeg, almoco.ReservaPayload{PessoaID: rawID(pidV), Items: lanItem("vegana", "adulto", 1)}); err != nil {
		t.Fatalf("só vegana com carne negativa: %v", err)
	}
	// Edição que só remove prato com carne negativa → 200; que acrescenta carne com carne 0 → 409.
	evTwo := lanSeedEvento(t, client, lanEv{days: 7, meat: -1, vegan: 10})
	pidE := seedPessoa(t, client, "Editora")
	r, err := svc.CreateReserva(ctx, lanPr(), evTwo, almoco.ReservaPayload{PessoaID: rawID(pidE), Items: lanItem("tradicional", "adulto", 2), Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateReserva(ctx, lanPr(), evTwo, r.ID, almoco.ReservaPayload{Items: lanItem("tradicional", "adulto", 1)}); err != nil {
		t.Fatalf("remover prato com carne negativa: %v", err)
	}
	if _, err := svc.UpdateReserva(ctx, lanPr(), evTwo, r.ID, almoco.ReservaPayload{Items: lanItem("tradicional", "adulto", 3)}); err == nil {
		t.Fatal("acrescentar carne com carne negativa deveria dar 409")
	} else {
		expectHTTPError(t, err, 409)
	}
}

// (f) Caixa, data futura, vagas nil + produto com remaining 0 → 409 só com estoque; force → 0.
func TestIntegration_Lancamento_CaixaFuturo_SoEstoque(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 7, meat: 50, vegan: 10})
	prod := lanSeedProduto(t, client, evID, "Pudim", 0)
	p := almoco.ReservaPayload{WalkIn: true, ProductItems: []almoco.ProductItemPayload{{ProdutoID: prod, Quantity: 1}}}
	_, err := svc.CreateReserva(ctx, lanPr(), evID, p)
	est := lanEstouros(t, err)
	if len(est) != 1 || est[0].Motivo != "estoque" {
		t.Fatalf("estouros = %+v", est)
	}
	p.Force = true
	if _, err := svc.CreateReserva(ctx, lanPr(), evID, p); err != nil {
		t.Fatal(err)
	}
	snap, _ := client.Collection("eventos").Doc(evID).Collection("produtos").Doc(prod).Get(ctx)
	if got := lanNum(t, snap.Data()["remaining"]); got != 0 {
		t.Errorf("remaining = %v, esperava 0", got)
	}
}

// (f2) Caixa, data futura COM vagas abertas: walk-in gateia pelas vagas; Nova reserva segue 2 grupos.
func TestIntegration_Lancamento_CaixaFuturoComVagasAbertas(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 7, meat: 50, vegan: 10, trad: f64(5), simp: f64(0), vegp: f64(5)})
	_, err := svc.CreateReserva(ctx, lanPr(), evID, lanWalkIn(evID, lanItem("simples", "adulto", 1)))
	est := lanEstouros(t, err)
	if len(est) != 1 || est[0] != (almoco.Estouro{Motivo: "vaga", Nome: "simples"}) {
		t.Fatalf("estouros = %+v", est)
	}
	pid := seedPessoa(t, client, "Nova No Futuro")
	if _, err := svc.CreateReserva(ctx, lanPr(), evID, almoco.ReservaPayload{PessoaID: rawID(pid), Items: lanItem("simples", "adulto", 1)}); err != nil {
		t.Fatalf("Nova reserva no futuro segue o gate de 2 grupos: %v", err)
	}
}

// (g)(g2)(g3) PATCH com caixa:true.
func TestIntegration_Lancamento_PatchCaixa(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 0, meat: 50, vegan: 0, trad: f64(-2), simp: f64(5), vegp: f64(0)})
	pid := seedPessoa(t, client, "Caixa Edita")
	r, err := svc.CreateReserva(ctx, lanPr(), evID, almoco.ReservaPayload{PessoaID: rawID(pid), Items: lanItem("tradicional", "adulto", 3), Force: true})
	if err != nil {
		t.Fatal(err)
	}
	// (g) só tira itens, pool negativa → 200
	if _, err := svc.UpdateReserva(ctx, lanPr(), evID, r.ID, almoco.ReservaPayload{Items: lanItem("tradicional", "adulto", 1), Caixa: true}); err != nil {
		t.Fatalf("(g): %v", err)
	}
	// (g2) acrescenta 1 vegana com pool 0 → 409 com estouros; nada gravado; force → 200
	vegItems := append(lanItem("tradicional", "adulto", 1), almoco.ReservaItemPayload{Type: "vegana", Categoria: "adulto", Quantidade: 1})
	veganRemAntes := lanNum(t, lanReadEvento(t, client, evID)["veganRemaining"])
	_, err = svc.UpdateReserva(ctx, lanPr(), evID, r.ID, almoco.ReservaPayload{Items: vegItems, Caixa: true})
	est := lanEstouros(t, err)
	if len(est) != 1 || est[0] != (almoco.Estouro{Motivo: "vaga", Nome: "vegana"}) {
		t.Fatalf("(g2) estouros = %+v", est)
	}
	if got := lanNum(t, lanReadEvento(t, client, evID)["veganRemaining"]); got != veganRemAntes {
		t.Errorf("nada deveria ter sido gravado: veganRemaining %v → %v", veganRemAntes, got)
	}
	if _, err := svc.UpdateReserva(ctx, lanPr(), evID, r.ID, almoco.ReservaPayload{Items: vegItems, Caixa: true, Force: true}); err != nil {
		t.Fatalf("(g2) force: %v", err)
	}
	ev := lanReadEvento(t, client, evID)
	if lanNum(t, ev["veganWalkinRemaining"]) != -1 || lanNum(t, ev["veganRemaining"]) != veganRemAntes-1 {
		t.Errorf("(g2) pools: walkin=%v vegan=%v", ev["veganWalkinRemaining"], ev["veganRemaining"])
	}
}

func TestIntegration_Lancamento_PatchAnonima_MantemAnonimoEAudit(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 7, meat: 50, vegan: 10})
	r, err := svc.CreateReserva(ctx, lanPr(), evID, lanWalkIn(evID, lanItem("tradicional", "adulto", 1)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateReserva(ctx, lanPr(), evID, r.ID, almoco.ReservaPayload{Items: lanItem("tradicional", "adulto", 2), Caixa: true}); err != nil {
		t.Fatal(err)
	}
	if d := lanReadReserva(t, client, evID, r.ID); d["anonimo"] != true {
		t.Errorf("anonimo = %v", d["anonimo"])
	}
	if a := auditDetalheParaAlvo(t, client, r.ID); !strings.Contains(a, "walk-in anônimo") {
		t.Errorf("audit = %q", a)
	}
}

// (h) período de reservas: PATCH sem caixa mantém o gate de carne; com caixa:true passa.
func TestIntegration_Lancamento_PatchFuturo_CaixaFlag(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 7, meat: 0, vegan: 10})
	pid := seedPessoa(t, client, "Futuro Edita")
	r, err := svc.CreateReserva(ctx, lanPr(), evID, almoco.ReservaPayload{PessoaID: rawID(pid), Items: lanItem("tradicional", "adulto", 1), Force: true})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.UpdateReserva(ctx, lanPr(), evID, r.ID, almoco.ReservaPayload{Items: lanItem("tradicional", "adulto", 2)})
	expectHTTPError(t, err, 409)
	if he := err.(*almoco.HTTPError); he.Message != "capacidade de carne insuficiente" || len(he.Estouros) != 0 {
		t.Errorf("409 = %q %+v", he.Message, he.Estouros)
	}
	if _, err := svc.UpdateReserva(ctx, lanPr(), evID, r.ID, almoco.ReservaPayload{Items: lanItem("tradicional", "adulto", 2), Caixa: true}); err != nil {
		t.Fatalf("com caixa:true: %v", err)
	}
}

// (i)(j) pagamento junto.
func TestIntegration_Lancamento_PagamentoJunto(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 7, meat: 50, vegan: 10})
	p := lanWalkIn(evID, lanItem("tradicional", "adulto", 1))
	p.Payments = []almoco.Payment{{Method: "dinheiro", Amount: 1000}}
	r, err := svc.CreateReserva(ctx, lanPr(), evID, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Payments) != 1 || r.APagar != 2500-1000 {
		t.Errorf("payments=%+v aPagar=%d", r.Payments, r.APagar)
	}
	if a := auditDetalheParaAlvo(t, client, r.ID); !strings.Contains(a, "; pagamento registrado (dinheiro 1000 centavos)") {
		t.Errorf("audit = %q", a)
	}
	out, err := svc.UpdateReserva(ctx, lanPr(), evID, r.ID, almoco.ReservaPayload{Items: lanItem("tradicional", "adulto", 1), Payments: []almoco.Payment{{Method: "square", Amount: 500}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Payments) != 2 {
		t.Errorf("PATCH deveria fazer append: %+v", out.Payments)
	}

	// (j) estouro sem force → nada gravado, nem pagamento
	evB := lanSeedEvento(t, client, lanEv{days: 0, meat: 50, vegan: 10, trad: f64(5), simp: f64(5), vegp: f64(0)})
	rb, err := svc.CreateReserva(ctx, lanPr(), evB, lanWalkIn(evB, lanItem("tradicional", "adulto", 1)))
	if err != nil {
		t.Fatal(err)
	}
	vegItems := append(lanItem("tradicional", "adulto", 1), almoco.ReservaItemPayload{Type: "vegana", Categoria: "adulto", Quantidade: 1})
	_, err = svc.UpdateReserva(ctx, lanPr(), evB, rb.ID, almoco.ReservaPayload{Items: vegItems, Caixa: true, Payments: []almoco.Payment{{Method: "dinheiro", Amount: 700}}})
	lanEstouros(t, err)
	if d := lanReadReserva(t, client, evB, rb.ID); len(d["payments"].([]interface{})) != 0 {
		t.Errorf("pagamento não deveria ter sido gravado: %v", d["payments"])
	}
}

// (k) DELETE com check-in e pagamento.
func TestIntegration_Lancamento_RemoverComCheckinEPagamento(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 0, meat: 50, vegan: 10, trad: f64(5), simp: f64(5), vegp: f64(5)})
	p := lanWalkIn(evID, lanItem("tradicional", "adulto", 2))
	p.Payments = []almoco.Payment{{Method: "dinheiro", Amount: 1500}, {Method: "square", Amount: 500}}
	r, err := svc.CreateReserva(ctx, lanPr(), evID, p)
	if err != nil {
		t.Fatal(err)
	}
	if got := lanNum(t, lanReadEvento(t, client, evID)["tradicionalWalkinRemaining"]); got != 3 {
		t.Fatalf("pool após criar = %v", got)
	}
	if _, err := svc.DeleteReserva(ctx, lanPr(), evID, r.ID); err != nil {
		t.Fatalf("DELETE: %v", err)
	}
	ev := lanReadEvento(t, client, evID)
	if lanNum(t, ev["tradicionalWalkinRemaining"]) != 5 || lanNum(t, ev["meatRemaining"]) != 50 {
		t.Errorf("restauração: pool=%v meat=%v", ev["tradicionalWalkinRemaining"], ev["meatRemaining"])
	}
	a := auditDetalheParaAlvo(t, client, r.ID)
	for _, want := range []string{"reserva removida em evento", "walk-in anônimo", "; tinha check-in", "total 2000 centavos", "dinheiro 1500", "square 500"} {
		if !strings.Contains(a, want) {
			t.Errorf("audit = %q, falta %q", a, want)
		}
	}
}

// (l) divisão de anônima.
func TestIntegration_Lancamento_DivisaoDeAnonima(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 7, meat: 50, vegan: 10})
	mk := func() *almoco.Reserva {
		r, err := svc.CreateReserva(ctx, lanPr(), evID, lanWalkIn(evID, lanItem("tradicional", "adulto", 2)))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	split := func(r *almoco.Reserva, rightPessoa string) *almoco.SplitReservaResult {
		out, err := svc.SplitReserva(ctx, lanPr(), evID, r.ID, almoco.SplitReservaPayload{
			Left:  almoco.SplitSide{Items: lanItem("tradicional", "adulto", 1)},
			Right: almoco.SplitSide{Items: lanItem("tradicional", "adulto", 1), PessoaID: rightPessoa},
		})
		if err != nil {
			t.Fatalf("split: %v", err)
		}
		return out
	}
	out := split(mk(), "")
	if !out.Original.Anonimo || !out.Nova.Anonimo || out.Nova.Name != "" {
		t.Errorf("dois lados vazios: %+v / %+v", out.Original, out.Nova)
	}
	if d := lanReadReserva(t, client, evID, out.Nova.ID); d["anonimo"] != true {
		t.Errorf("doc da nova: anonimo=%v", d["anonimo"])
	}
	pid := seedPessoa(t, client, "Lado Com Pessoa")
	out2 := split(mk(), pid)
	if !out2.Original.Anonimo || out2.Nova.Anonimo || out2.Nova.PessoaID != pid || out2.Nova.Name != "Lado Com Pessoa" {
		t.Errorf("um lado com pessoa: %+v / %+v", out2.Original, out2.Nova)
	}
}

// (m) pessoa duplicada no POST com pessoa não casa reserva anônima.
func TestIntegration_Lancamento_DuplicidadeNaoCasaAnonima(t *testing.T) {
	client, svc := lanSetup(t)
	ctx := context.Background()
	evID := lanSeedEvento(t, client, lanEv{days: 7, meat: 50, vegan: 10})
	if _, err := svc.CreateReserva(ctx, lanPr(), evID, lanWalkIn(evID, lanItem("tradicional", "adulto", 1))); err != nil {
		t.Fatal(err)
	}
	pid := seedPessoa(t, client, "Pessoa Com Nome")
	if _, err := svc.CreateReserva(ctx, lanPr(), evID, almoco.ReservaPayload{PessoaID: rawID(pid), Items: lanItem("tradicional", "adulto", 1)}); err != nil {
		t.Fatalf("pessoa com nome não pode colidir com anônima: %v", err)
	}
}

// (n) janela de 90 dias com o gate de 3 tipos → 409 sem estouros.
func TestIntegration_Lancamento_JanelaDe90Dias_SemEstouros(t *testing.T) {
	client, svc := lanSetup(t)
	evID := lanSeedEvento(t, client, lanEv{days: -100, meat: 50, vegan: 10, trad: f64(0)})
	_, err := svc.CreateReserva(context.Background(), lanPr(), evID, lanWalkIn(evID, lanItem("tradicional", "adulto", 1)))
	expectHTTPError(t, err, 409)
	if he := err.(*almoco.HTTPError); len(he.Estouros) != 0 {
		t.Errorf("janela de 90 dias não pode ser confirmável: %+v", he.Estouros)
	}
}
