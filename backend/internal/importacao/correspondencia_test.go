package importacao

import (
	"context"
	"testing"
)

func catalogoDeTeste(t *testing.T, pessoas []PessoaCatalogo, membros []MembroCatalogo) Catalogo {
	t.Helper()
	cat, err := CarregarCatalogo(context.Background(), leitorFake{pessoas: pessoas, membros: membros})
	if err != nil {
		t.Fatalf("CarregarCatalogo: %v", err)
	}
	return cat
}

func grupo(fold, foneEvidencia string) PessoaResolvida {
	return PessoaResolvida{FoldName: fold, FoneEvidencia: foneEvidencia}
}

func achaPendente(pendentes []ParCandidato, pessoaID string) (ParCandidato, bool) {
	for _, p := range pendentes {
		if p.PessoaID == pessoaID {
			return p, true
		}
	}
	return ParCandidato{}, false
}

// --- Tabela de edge cases (Architect.md §Plano de testes) ---

func TestCorresponder_Regra1_TelefoneUnico_Liga(t *testing.T) {
	cat := catalogoDeTeste(t, []PessoaCatalogo{{ID: "c1", NameFold: "outro nome", PhoneKey: "+14165550001"}}, nil)
	g := grupo("nome bem diferente", "+14165550001")
	res := Corresponder([]PessoaResolvida{g}, nil, cat, ProcedenciaCarga{})
	if res.LigacaoAuto[0] != "c1" {
		t.Fatalf("LigacaoAuto[0] = %q, esperava 'c1' (telefone igual, nome diferente → liga)", res.LigacaoAuto[0])
	}
	if len(res.Pendentes[0]) != 0 {
		t.Fatalf("não esperava pendente, veio %+v", res.Pendentes[0])
	}
}

func TestCorresponder_Regra1_TelefoneDeMaisDeUma_Ambiguo(t *testing.T) {
	cat := catalogoDeTeste(t, []PessoaCatalogo{
		{ID: "c1", NameFold: "maria um", PhoneKey: "+14165550001"},
		{ID: "c2", NameFold: "maria dois", PhoneKey: "+14165550001"},
	}, nil)
	g := grupo("outro nome", "+14165550001")
	res := Corresponder([]PessoaResolvida{g}, nil, cat, ProcedenciaCarga{})
	if res.LigacaoAuto[0] != "" {
		t.Fatalf("não esperava ligação automática (ambíguo sem procedência), veio %q", res.LigacaoAuto[0])
	}
	if len(res.Pendentes[0]) != 2 {
		t.Fatalf("esperava 2 itens pendentes, veio %d: %+v", len(res.Pendentes[0]), res.Pendentes[0])
	}
	for _, p := range res.Pendentes[0] {
		if p.Motivo != MotivoCorrespTelefoneMaisDeUma {
			t.Errorf("motivo = %q, esperava %q", p.Motivo, MotivoCorrespTelefoneMaisDeUma)
		}
	}
}

func TestCorresponder_Regra2_MesmoNomeSemTelefone_Liga(t *testing.T) {
	cat := catalogoDeTeste(t, []PessoaCatalogo{{ID: "c1", NameFold: "maria silva"}}, nil)
	g := grupo("maria silva", "")
	res := Corresponder([]PessoaResolvida{g}, nil, cat, ProcedenciaCarga{})
	if res.LigacaoAuto[0] != "c1" {
		t.Fatalf("LigacaoAuto[0] = %q, esperava 'c1'", res.LigacaoAuto[0])
	}
}

// TestCorresponder_Regra3_MesmoNomeTelefonesDistintos_AmbiguoSemDesempate
// prova o ramo |C2|=1 NÃO-elegível: mesmo com procedência apontando para a
// única existente, o desempate não se aplica aqui (explícito no
// Architect.md §D5 — "não vale para o ramo |C2|=1 não-elegível").
func TestCorresponder_Regra3_MesmoNomeTelefonesDistintos_AmbiguoSemDesempate(t *testing.T) {
	cat := catalogoDeTeste(t, []PessoaCatalogo{{ID: "c1", NameFold: "maria", PhoneKey: "+14165550099"}}, nil)
	g := grupo("maria", "+14165550001")                          // telefone DIFERENTE do de c1
	ultimaCarga := ProcedenciaCarga{ComTelefone: []string{"c1"}} // mesmo assim, não deveria decidir
	res := Corresponder([]PessoaResolvida{g}, nil, cat, ultimaCarga)
	if res.LigacaoAuto[0] != "" {
		t.Fatalf("regra 3 (|C2|=1 não-elegível) nunca usa desempate — esperava sem ligação, veio %q", res.LigacaoAuto[0])
	}
	if len(res.Pendentes[0]) != 1 || res.Pendentes[0][0].Motivo != MotivoCorrespTelefonesDistintos {
		t.Fatalf("esperava 1 pendente com motivo %q, veio %+v", MotivoCorrespTelefonesDistintos, res.Pendentes[0])
	}
}

func TestCorresponder_Tombstone_LigaACanonica(t *testing.T) {
	cat := catalogoDeTeste(t, []PessoaCatalogo{
		{ID: "canonica", NameFold: "maria viva"},
		{ID: "tombstone", NameFold: "maria absorvida", MergedInto: "canonica"},
	}, nil)
	g := grupo("maria absorvida", "")
	res := Corresponder([]PessoaResolvida{g}, nil, cat, ProcedenciaCarga{})
	if res.LigacaoAuto[0] != "canonica" {
		t.Fatalf("LigacaoAuto[0] = %q, esperava 'canonica' (tombstone deveria resolver à canônica)", res.LigacaoAuto[0])
	}
}

// TestCorresponder_GrupoRegra3Interna_NaoLigaPorNome prova o núcleo do
// harden R1-B1: mesmo com |C2|=1 e "elegível" pela regra normal, um grupo
// que participa de um candidato interno de regra 3 NÃO liga por nome.
func TestCorresponder_GrupoRegra3Interna_NaoLigaPorNome(t *testing.T) {
	cat := catalogoDeTeste(t, []PessoaCatalogo{{ID: "c1", NameFold: "maria"}}, nil) // sem telefone → seria "elegível" pela regra normal
	g := grupo("maria", "")
	candidatosInternos := []CandidatoMesclagem{{Motivo: "mesmo nome (maria), telefones distintos", Grupo: []int{0}}}
	res := Corresponder([]PessoaResolvida{g}, candidatosInternos, cat, ProcedenciaCarga{})
	if res.LigacaoAuto[0] != "" {
		t.Fatalf("grupo em regra 3 interna não deveria ligar por nome, veio %q", res.LigacaoAuto[0])
	}
	if len(res.Pendentes[0]) != 1 || res.Pendentes[0][0].PessoaID != "c1" {
		t.Fatalf("esperava 1 pendente contra c1, veio %+v", res.Pendentes[0])
	}
}

func TestCorresponder_HeuristicaPrefixo_NovoMaisItem(t *testing.T) {
	cat := catalogoDeTeste(t, []PessoaCatalogo{{ID: "c1", NameFold: "maria silva"}}, nil)
	g := grupo("maria", "") // prefixo de "maria silva"
	res := Corresponder([]PessoaResolvida{g}, nil, cat, ProcedenciaCarga{})
	if res.LigacaoAuto[0] != "" {
		t.Fatalf("heurística nunca liga automaticamente, veio %q", res.LigacaoAuto[0])
	}
	if len(res.Pendentes[0]) != 1 || res.Pendentes[0][0].Motivo != MotivoCorrespPrefixo {
		t.Fatalf("esperava 1 pendente com motivo %q, veio %+v", MotivoCorrespPrefixo, res.Pendentes[0])
	}
}

func TestCorresponder_HeuristicaPrimeiroUltimoToken_NovoMaisItem(t *testing.T) {
	cat := catalogoDeTeste(t, []PessoaCatalogo{{ID: "c1", NameFold: "maria silva"}}, nil)
	g := grupo("maria aparecida silva", "")
	res := Corresponder([]PessoaResolvida{g}, nil, cat, ProcedenciaCarga{})
	if res.LigacaoAuto[0] != "" {
		t.Fatalf("heurística nunca liga automaticamente, veio %q", res.LigacaoAuto[0])
	}
	if len(res.Pendentes[0]) != 1 || res.Pendentes[0][0].Motivo != MotivoCorrespPrimeiroUltimoTok {
		t.Fatalf("esperava 1 pendente com motivo %q, veio %+v", MotivoCorrespPrimeiroUltimoTok, res.Pendentes[0])
	}
}

// TestCorresponder_Atendente_LigaPelaEscada prova que Papel (Passo 7) nunca
// entra na escada — um grupo cuja única ocorrência é "atendente" corresponde
// exatamente como qualquer outro, pela mesma Regra 1.
func TestCorresponder_Atendente_LigaPelaEscada(t *testing.T) {
	cat := catalogoDeTeste(t, []PessoaCatalogo{{ID: "c1", NameFold: "fulano atendente", PhoneKey: "+14165550077"}}, nil)
	g := PessoaResolvida{
		FoldName: "fulano atendente", FoneEvidencia: "+14165550077",
		Ocorrencias: []OcorrenciaIdentidade{{Origem: "atendimento", Papel: "atendente", NomeCru: "Fulano Atendente"}},
	}
	res := Corresponder([]PessoaResolvida{g}, nil, cat, ProcedenciaCarga{})
	if res.LigacaoAuto[0] != "c1" {
		t.Fatalf("atendente deveria ligar pela escada como qualquer ocorrência, veio %q", res.LigacaoAuto[0])
	}
}

// TestCorresponder_PonteiroDeProcedenciaComIDInexistente_IgnoradoSemErro
// prova "ponteiro/registro ausente → lista vazia + aviso, sem erro"
// (Architect.md §D5) no nível do desempate: um id de procedência que já não
// existe no catálogo é simplesmente ignorado.
func TestCorresponder_PonteiroDeProcedenciaComIDInexistente_IgnoradoSemErro(t *testing.T) {
	cat := catalogoDeTeste(t, []PessoaCatalogo{
		{ID: "c1", NameFold: "maria"},
		{ID: "c2", NameFold: "maria"},
	}, nil)
	g := grupo("maria", "")
	ultimaCarga := ProcedenciaCarga{SemTelefone: []string{"id-que-nao-existe-mais"}}
	res := Corresponder([]PessoaResolvida{g}, nil, cat, ultimaCarga)
	if res.LigacaoAuto[0] != "" {
		t.Fatalf("id de procedência inexistente não deveria decidir nada, veio %q", res.LigacaoAuto[0])
	}
	if len(res.Pendentes[0]) != 2 {
		t.Fatalf("esperava os 2 pares pendentes normais (ambiguidade não resolvida), veio %+v", res.Pendentes[0])
	}
}

// --- Q-B: aprovação sobrevive à recarga (procedência inclui aprovações) ---

func TestCorresponder_QB_ProcedenciaComAprovacao_LigaSemPerguntarDeNovo(t *testing.T) {
	cat := catalogoDeTeste(t, []PessoaCatalogo{
		{ID: "c1", NameFold: "maria"},
		{ID: "c2", NameFold: "maria"},
	}, nil)
	g := grupo("maria", "")
	// Simula: a dona aprovou g↔c1 na carga anterior, e a procedência gravada
	// (Passo 19/11b) inclui c1 (não só as criadas — harden R1-B1b/Q-B).
	ultimaCarga := ProcedenciaCarga{SemTelefone: []string{"c1"}}
	res := Corresponder([]PessoaResolvida{g}, nil, cat, ultimaCarga)
	if res.LigacaoAuto[0] != "c1" {
		t.Fatalf("esperava ligar a c1 (aprovação da carga anterior), veio %q", res.LigacaoAuto[0])
	}
	if p, achou := achaPendente(res.Pendentes[0], "c2"); !achou || p.Motivo == "" {
		t.Fatalf("c2 deveria continuar como par pendente (a dona pode aprovar outro), veio %+v", res.Pendentes[0])
	}
	if _, achouC1 := achaPendente(res.Pendentes[0], "c1"); achouC1 {
		t.Fatalf("c1 (o vencedor do desempate) não deveria aparecer como pendente também, veio %+v", res.Pendentes[0])
	}
}

// TestCorresponder_ResidualDuasDaProcedenciaNoMesmoC2_FicaPendente prova o
// residual aceito (Architect.md §D5, "Residual aceito"): se a lista de
// procedência tem DUAS pessoas dentro do mesmo conjunto ambíguo, "exatamente
// uma" não decide, e o item fica pendente (nasce pessoa nova se ninguém
// aprovar).
func TestCorresponder_ResidualDuasDaProcedenciaNoMesmoC2_FicaPendente(t *testing.T) {
	cat := catalogoDeTeste(t, []PessoaCatalogo{
		{ID: "c1", NameFold: "maria"},
		{ID: "c2", NameFold: "maria"},
	}, nil)
	g := grupo("maria", "")
	ultimaCarga := ProcedenciaCarga{SemTelefone: []string{"c1", "c2"}}
	res := Corresponder([]PessoaResolvida{g}, nil, cat, ultimaCarga)
	if res.LigacaoAuto[0] != "" {
		t.Fatalf("duas da procedência no mesmo conjunto ambíguo não deveriam decidir, veio %q", res.LigacaoAuto[0])
	}
	if len(res.Pendentes[0]) != 2 {
		t.Fatalf("esperava os 2 pares pendentes, veio %+v", res.Pendentes[0])
	}
}

// TestCorresponder_Idempotencia_TresCargas é o teste central do harden
// (R1-B1/R1-B1b): planilha com "Maria" telefone A, "Maria" telefone B e
// "Maria" sem telefone (regra 3 interna), catálogo com uma "Maria" c SEM
// telefone. Carga 1 cria 3 pessoas novas (nenhuma liga). Carga 2 (com a
// procedência da carga 1) liga as 3 automaticamente — zero pessoas novas.
// Carga 3 (mesma procedência, porque nada mudou) repete: zero pessoas novas.
func TestCorresponder_Idempotencia_TresCargas(t *testing.T) {
	grupos := []PessoaResolvida{
		grupo("maria", "+15145550100"), // A
		grupo("maria", "+15145550200"), // B
		grupo("maria", ""),             // sem telefone
	}
	candidatosInternos := []CandidatoMesclagem{
		{Motivo: "mesmo nome (maria), telefones distintos", Grupo: []int{0, 1, 2}},
	}

	// --- Carga 1: catálogo só com a "Maria" c original, sem telefone. ---
	catalogo1 := catalogoDeTeste(t, []PessoaCatalogo{{ID: "c", NameFold: "maria"}}, nil)
	res1 := Corresponder(grupos, candidatosInternos, catalogo1, ProcedenciaCarga{})
	for i, id := range res1.LigacaoAuto {
		if id != "" {
			t.Fatalf("carga 1: grupo %d não deveria ligar automaticamente (catálogo só tem 'c', sem telefone), veio %q", i, id)
		}
	}

	// --- Carga 2: catálogo com c + as 3 pessoas que a carga 1 teria criado
	// (n1=tel A, n2=tel B, n3=sem telefone), procedência da carga 1
	// (R1-B1b: TODAS as finais, não só as criadas — aqui são todas criadas). ---
	catalogo2 := catalogoDeTeste(t, []PessoaCatalogo{
		{ID: "c", NameFold: "maria"},
		{ID: "n1", NameFold: "maria", PhoneKey: "+15145550100"},
		{ID: "n2", NameFold: "maria", PhoneKey: "+15145550200"},
		{ID: "n3", NameFold: "maria"},
	}, nil)
	procedencia2 := ProcedenciaCarga{ComTelefone: []string{"n1", "n2"}, SemTelefone: []string{"n3"}}

	res2 := Corresponder(grupos, candidatosInternos, catalogo2, procedencia2)
	esperado2 := map[int]string{0: "n1", 1: "n2", 2: "n3"}
	for i, esperadoID := range esperado2 {
		if res2.LigacaoAuto[i] != esperadoID {
			t.Errorf("carga 2: grupo %d ligou a %q, esperava %q (zero pessoas novas)", i, res2.LigacaoAuto[i], esperadoID)
		}
	}

	// --- Carga 3: nada mudou desde a carga 2 (zero pessoas novas na carga
	// 2 ⇒ catálogo e procedência idênticos) — mesmo resultado. ---
	res3 := Corresponder(grupos, candidatosInternos, catalogo2, procedencia2)
	for i, esperadoID := range esperado2 {
		if res3.LigacaoAuto[i] != esperadoID {
			t.Errorf("carga 3: grupo %d ligou a %q, esperava %q (idempotência)", i, res3.LigacaoAuto[i], esperadoID)
		}
	}
}
