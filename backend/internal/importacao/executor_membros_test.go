package importacao

import "testing"

// TestExecutorMembros_Parsear_UmaOcorrenciaPorMembro prova a montagem
// básica do Passo 17 (Architect.md §D1): uma ocorrência de identidade
// (Papel "membro") por linha de membro, com idxMembro apontando na ordem.
func TestExecutorMembros_Parsear_UmaOcorrenciaPorMembro(t *testing.T) {
	f := membrosFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("SetCellStr: %v", err)
		}
	}
	must(f.SetCellStr(abaMasterMemberList, "A2", "1"))
	must(f.SetCellStr(abaMasterMemberList, "B2", "Fulana de Tal"))
	must(f.SetCellStr(abaMasterMemberList, "C2", "fulana@example.test"))
	must(f.SetCellStr(abaMasterMemberList, "D2", "555-0100"))
	must(f.SetCellStr(abaMasterMemberList, "F2", "2020"))
	must(f.SetCellStr(abaMasterMemberList, "G2", "Active"))

	exec := novoExecutorMembros(nil)
	rel := NovoRelatorio("emulador", true)
	if err := exec.Parsear(FonteLida{Planilha: f.planilha(t)}, rel); err != nil {
		t.Fatalf("Parsear: %v", err)
	}
	if exec.Fonte() != FonteMembros {
		t.Errorf("Fonte() = %q, esperava %q", exec.Fonte(), FonteMembros)
	}
	if len(exec.crus) != 1 {
		t.Fatalf("esperava 1 membro, veio %d", len(exec.crus))
	}

	ocorrencias := exec.Ocorrencias()
	if len(ocorrencias) != 1 {
		t.Fatalf("esperava 1 ocorrência, veio %d", len(ocorrencias))
	}
	if ocorrencias[0].Papel != "membro" || ocorrencias[0].Origem != "membros" ||
		ocorrencias[0].NomeCru != "Fulana de Tal" || ocorrencias[0].TelefoneCru != "555-0100" {
		t.Errorf("ocorrencias[0] = %+v", ocorrencias[0])
	}
	if len(exec.idxMembro) != 1 || exec.idxMembro[0] != 0 {
		t.Errorf("idxMembro = %v, esperava [0]", exec.idxMembro)
	}
}

// TestExecutorMembros_ResolucaoParaFonteMembros_ListaDePreenchimentosVazia
// prova o Passo 17 (Architect.md §D11, AD-062): o executor de Membros
// NUNCA gera preenchimento de contato — por inspeção da Resolucao (não só
// por comentário), alimentada com as ocorrências REAIS que
// executorMembros.Parsear monta (telefone incluso, para provar que o
// telefone de Membros é ignorado pela fonte, não porque a ocorrência não
// o carregava).
func TestExecutorMembros_ResolucaoParaFonteMembros_ListaDePreenchimentosVazia(t *testing.T) {
	f := membrosFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("SetCellStr: %v", err)
		}
	}
	must(f.SetCellStr(abaMasterMemberList, "A2", "1"))
	must(f.SetCellStr(abaMasterMemberList, "B2", "Fulana de Tal"))
	must(f.SetCellStr(abaMasterMemberList, "C2", "fulana@example.test"))
	must(f.SetCellStr(abaMasterMemberList, "D2", "555-0100"))
	must(f.SetCellStr(abaMasterMemberList, "F2", "2020"))
	must(f.SetCellStr(abaMasterMemberList, "G2", "Active"))

	exec := novoExecutorMembros(nil)
	rel := NovoRelatorio("emulador", true)
	if err := exec.Parsear(FonteLida{Planilha: f.planilha(t)}, rel); err != nil {
		t.Fatalf("Parsear: %v", err)
	}

	grupos, _, _ := ResolverIdentidade(exec.Ocorrencias())
	if len(grupos) == 0 {
		t.Fatal("esperava ao menos 1 grupo resolvido")
	}

	plano := Plano{
		Destino: "emulador", Fonte: string(FonteMembros),
		Grupos:      grupos,
		LigacaoAuto: make([]string, len(grupos)), // nenhum grupo liga a existente — todos viram "novo"
	}
	resolucao, err := AplicarDecisoes(plano, nil)
	if err != nil {
		t.Fatalf("AplicarDecisoes: %v", err)
	}
	if len(resolucao.Preenchimentos) != 0 {
		t.Errorf("Resolucao.Preenchimentos deveria ser vazio para a fonte membros, veio %+v", resolucao.Preenchimentos)
	}
}
