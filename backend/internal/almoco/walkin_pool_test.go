package almoco

// Unit tests para os helpers puros dineInWeightByType e walkinPoolUpdates.
// Rodam sem emulador (sem I/O Firestore). Separados de *_integration_test.go
// para evitar falso verde com t.Skip quando o emulador está ausente.

import (
	"testing"

	"cloud.google.com/go/firestore"
)

// --- helpers locais ---

func p64(v float64) *float64 { return &v }

func eventoComPools(trad, simp, veg float64) *Evento {
	return &Evento{
		TradicionalWalkinRemaining: p64(trad),
		SimplesWalkinRemaining:     p64(simp),
		VeganWalkinRemaining:       p64(veg),
	}
}

func eventoSemPools() *Evento {
	return &Evento{} // todos nil = véspera
}

func getUpdateValue(updates []firestore.Update, path string) (float64, bool) {
	for _, u := range updates {
		if u.Path == path {
			v, ok := u.Value.(float64)
			return v, ok
		}
	}
	return 0, false
}

// --- dineInWeightByType ---

func TestDineInWeightByType_Empty(t *testing.T) {
	trad, simp, veg := dineInWeightByType(nil)
	if trad != 0 || simp != 0 || veg != 0 {
		t.Errorf("esperava (0,0,0), veio (%.1f,%.1f,%.1f)", trad, simp, veg)
	}
}

func TestDineInWeightByType_TakeoutExcluido(t *testing.T) {
	items := []ReservaItem{
		{Type: "tradicional", Categoria: "pote", Quantidade: 3},
		{Type: "vegana", Categoria: "takeout-completo", Quantidade: 2},
	}
	trad, simp, veg := dineInWeightByType(items)
	if trad != 0 || simp != 0 || veg != 0 {
		t.Errorf("takeout não deve mover pools; veio (%.1f,%.1f,%.1f)", trad, simp, veg)
	}
}

func TestDineInWeightByType_AdultoInteiro(t *testing.T) {
	items := []ReservaItem{
		{Type: "tradicional", Categoria: "adulto", Quantidade: 2},
		{Type: "simples", Categoria: "adulto", Quantidade: 1},
		{Type: "vegana", Categoria: "adulto", Quantidade: 3},
	}
	trad, simp, veg := dineInWeightByType(items)
	if trad != 2 {
		t.Errorf("trad esperava 2, veio %.1f", trad)
	}
	if simp != 1 {
		t.Errorf("simp esperava 1, veio %.1f", simp)
	}
	if veg != 3 {
		t.Errorf("veg esperava 3, veio %.1f", veg)
	}
}

func TestDineInWeightByType_InfantilMeioWeight(t *testing.T) {
	items := []ReservaItem{
		{Type: "tradicional", Categoria: "infantil", Quantidade: 2}, // 2 × 0.5 = 1.0
		{Type: "vegana", Categoria: "infantil", Quantidade: 1},      // 1 × 0.5 = 0.5
	}
	trad, simp, veg := dineInWeightByType(items)
	if trad != 1.0 {
		t.Errorf("trad esperava 1.0, veio %.2f", trad)
	}
	if simp != 0 {
		t.Errorf("simp esperava 0, veio %.2f", simp)
	}
	if veg != 0.5 {
		t.Errorf("veg esperava 0.5, veio %.2f", veg)
	}
}

func TestDineInWeightByType_MistoAdultoInfantil(t *testing.T) {
	items := []ReservaItem{
		{Type: "simples", Categoria: "adulto", Quantidade: 2},   // 2.0
		{Type: "simples", Categoria: "infantil", Quantidade: 2}, // 1.0
	}
	_, simp, _ := dineInWeightByType(items)
	if simp != 3.0 {
		t.Errorf("simp esperava 3.0, veio %.2f", simp)
	}
}

// --- walkinPoolUpdates ---

func TestWalkinPoolUpdates_VesperaNoOp(t *testing.T) {
	ev := eventoSemPools()
	items := []ReservaItem{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}}
	updates := walkinPoolUpdates(ev, nil, items)
	if len(updates) != 0 {
		t.Errorf("véspera: esperava 0 updates, veio %d", len(updates))
	}
}

func TestWalkinPoolUpdates_CriacaoDecrementa(t *testing.T) {
	ev := eventoComPools(10, 8, 5)
	items := []ReservaItem{
		{Type: "tradicional", Categoria: "adulto", Quantidade: 2}, // −2
		{Type: "vegana", Categoria: "infantil", Quantidade: 1},    // −0.5
	}
	updates := walkinPoolUpdates(ev, nil, items)
	if len(updates) != 3 {
		t.Fatalf("esperava 3 updates, veio %d", len(updates))
	}
	trad, ok := getUpdateValue(updates, "tradicionalWalkinRemaining")
	if !ok || trad != 8 {
		t.Errorf("trad: esperava 8, veio %v (ok=%v)", trad, ok)
	}
	simp, ok := getUpdateValue(updates, "simplesWalkinRemaining")
	if !ok || simp != 8 {
		t.Errorf("simp: esperava 8 (sem alteração), veio %v (ok=%v)", simp, ok)
	}
	veg, ok := getUpdateValue(updates, "veganWalkinRemaining")
	if !ok || veg != 4.5 {
		t.Errorf("veg: esperava 4.5, veio %v (ok=%v)", veg, ok)
	}
}

func TestWalkinPoolUpdates_CancelamentoRestaura(t *testing.T) {
	ev := eventoComPools(3, 2, 1)
	items := []ReservaItem{
		{Type: "simples", Categoria: "adulto", Quantidade: 2}, // +2
	}
	updates := walkinPoolUpdates(ev, items, nil) // newItems=nil = cancelamento
	simp, ok := getUpdateValue(updates, "simplesWalkinRemaining")
	if !ok || simp != 4 {
		t.Errorf("simp após cancelamento: esperava 4, veio %v (ok=%v)", simp, ok)
	}
}

func TestWalkinPoolUpdates_DeltaEdicao(t *testing.T) {
	// oldItems: 1 adulto tradicional = peso 1.0
	// newItems: 2 adultos tradicional = peso 2.0 → delta = +1.0 → pool −1
	ev := eventoComPools(10, 10, 10)
	oldItems := []ReservaItem{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}}
	newItems := []ReservaItem{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}}
	updates := walkinPoolUpdates(ev, oldItems, newItems)
	trad, ok := getUpdateValue(updates, "tradicionalWalkinRemaining")
	if !ok || trad != 9 {
		t.Errorf("trad: esperava 9, veio %v (ok=%v)", trad, ok)
	}
}

func TestWalkinPoolUpdates_TrocaDeTipo(t *testing.T) {
	// Remove tradicional adulto (+ 1 de volta) e adiciona vegana adulto (−1)
	ev := eventoComPools(5, 5, 5)
	oldItems := []ReservaItem{{Type: "tradicional", Categoria: "adulto", Quantidade: 1}}
	newItems := []ReservaItem{{Type: "vegana", Categoria: "adulto", Quantidade: 1}}
	updates := walkinPoolUpdates(ev, oldItems, newItems)
	trad, _ := getUpdateValue(updates, "tradicionalWalkinRemaining")
	veg, _ := getUpdateValue(updates, "veganWalkinRemaining")
	if trad != 6 { // 5 + 1
		t.Errorf("trad: esperava 6, veio %.1f", trad)
	}
	if veg != 4 { // 5 − 1
		t.Errorf("veg: esperava 4, veio %.1f", veg)
	}
}

func TestWalkinPoolUpdates_NegativoPermitido(t *testing.T) {
	ev := eventoComPools(0, 0, 0)
	items := []ReservaItem{{Type: "tradicional", Categoria: "adulto", Quantidade: 2}}
	updates := walkinPoolUpdates(ev, nil, items)
	trad, ok := getUpdateValue(updates, "tradicionalWalkinRemaining")
	if !ok || trad != -2 {
		t.Errorf("trad: esperava −2 (overbooking), veio %v (ok=%v)", trad, ok)
	}
}

func TestWalkinPoolUpdates_PoolNilOmitida(t *testing.T) {
	// Apenas tradicional está setada; simples e vegan são nil → só 1 update
	ev := &Evento{TradicionalWalkinRemaining: p64(10)}
	items := []ReservaItem{
		{Type: "tradicional", Categoria: "adulto", Quantidade: 1},
		{Type: "simples", Categoria: "adulto", Quantidade: 1},
	}
	updates := walkinPoolUpdates(ev, nil, items)
	if len(updates) != 1 {
		t.Errorf("esperava 1 update (só trad), veio %d", len(updates))
	}
	if updates[0].Path != "tradicionalWalkinRemaining" {
		t.Errorf("path esperado 'tradicionalWalkinRemaining', veio '%s'", updates[0].Path)
	}
}
