package migracaocontatos

import (
	"strings"
	"testing"
)

// O relatório NÃO pode vazar telefone: semeia números distintivos em todas as
// categorias e afirma que nenhum aparece na saída, em nenhuma forma.
func TestRelatorio_NaoContemValorDeContato(t *testing.T) {
	segredos := []string{
		"416 555 8801", "4165558801", "+1 (514) 555-8802", "5145558802",
		"11 98765-8803", "11987658803", "555-8804", "5558804", "8801", "8802", "8803", "8804",
	}
	var r Relatorio
	r.Ator = "Pessoa ator existente (id p-ator)"
	r.AdicionarPessoa("p1", PlanejarPessoa(CamposPessoa{Contact: segredos[0]}))
	r.AdicionarPessoa("p2", PlanejarPessoa(CamposPessoa{Contact: segredos[2]}))
	r.AdicionarPessoa("p3", PlanejarPessoa(CamposPessoa{Contact: segredos[4]}))
	r.AdicionarPessoa("p4", PlanejarPessoa(CamposPessoa{Contact: segredos[6]}))
	r.AdicionarPessoa("p5", PlanejarPessoa(CamposPessoa{Contact: "@maria.silva"}))
	r.AdicionarPessoa("p6", PlanejarPessoa(CamposPessoa{Contact: "x", MergedInto: "p1"}))
	r.AdicionarMembro("m1", PlanejarMembro(segredos[0]))
	r.AdicionarMembro("m2", PlanejarMembro(segredos[6]))
	r.AdicionarFalha("pessoas", "p9")
	for _, aplicado := range []bool{false, true} {
		saida := r.Texto(aplicado)
		for _, s := range segredos {
			if strings.Contains(saida, s) {
				t.Errorf("relatório (aplicado=%v) contém o valor %q:\n%s", aplicado, s, saida)
			}
		}
	}
}

func TestRelatorio_ContagensEIds(t *testing.T) {
	var r Relatorio
	r.AdicionarPessoa("a", PlanejarPessoa(CamposPessoa{Contact: "+1 (416) 555-1234"}))                                                  // explícito
	r.AdicionarPessoa("b", PlanejarPessoa(CamposPessoa{Contact: "416 555 1234"}))                                                       // inferido +1
	r.AdicionarPessoa("c", PlanejarPessoa(CamposPessoa{Contact: "11987654321"}))                                                        // inferido +55
	r.AdicionarPessoa("d", PlanejarPessoa(CamposPessoa{Contact: "+14165551234", PhoneKey: "+14165551234", PhoneKeyRev: "43215556141"})) // já ok
	r.AdicionarPessoa("e", PlanejarPessoa(CamposPessoa{Contact: "+14165551234", PhoneKey: "+14165551234"}))                             // só chaves
	r.AdicionarPessoa("f", PlanejarPessoa(CamposPessoa{Contact: "555-1234"}))                                                           // não canonizável
	r.AdicionarPessoa("g", PlanejarPessoa(CamposPessoa{MergedInto: "a"}))                                                               // tombstone
	p := r.Pessoas
	if p.Total != 7 || p.ANormalizar != 3 || p.ExplicitosMais != 1 || p.InferidosMais1 != 1 || p.InferidosMais55 != 1 ||
		p.JaNormalizados != 1 || p.ChavesACorrigir != 1 || p.TelefoneNaoCanon != 1 || p.Tombstones != 1 {
		t.Errorf("contagens inesperadas: %+v", p)
	}
	if got := idsOrdenados(p.IDsInferidos); got != "b, c" {
		t.Errorf("IDsInferidos = %q, esperava 'b, c'", got)
	}
	texto := r.Texto(false)
	for _, quer := range []string{"SIMULAÇÃO", "país inferido +55", "ids com país inferido (conferir): b, c"} {
		if !strings.Contains(texto, quer) {
			t.Errorf("texto sem %q:\n%s", quer, texto)
		}
	}
	if !strings.Contains(r.Texto(true), "APLICADA") {
		t.Error("texto aplicado sem 'APLICADA'")
	}
}
