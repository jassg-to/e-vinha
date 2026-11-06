package importacao

// Capacidade é a capacidade do Almoço num evento.
//
// Hardcoded para a carga única de 2026 (decisão da dona, 2026-09-06 —
// specs/STATE.md AD-053): capacidades.csv, o flag --capacidades e a
// resolução de ano por planilha externa (Architect.md §D5 original) foram
// removidos em favor de um valor fixo. Isso reverte a garantia "nunca
// default, nunca cair no realizado" que o mecanismo original protegia, e
// perde a reexecutabilidade para uma carga mensal futura — a troca foi
// deliberada, para simplicidade da carga única de 2026. Uma carga com
// capacidades ou ano diferentes exige editar esta constante e
// anoCarga2026 (almoco.go).
type Capacidade struct {
	MeatCapacity  int
	VeganCapacity int
}

var capacidadePadrao2026 = Capacidade{MeatCapacity: 80, VeganCapacity: 10}
