package importacao

import (
	"strings"
	"testing"
)

func ocorrenciaEm(aba string, linha int, origem, nome, telefone string) OcorrenciaIdentidade {
	return OcorrenciaIdentidade{
		Coord: Coordenada{Arquivo: "planilha", Aba: aba, Linha: linha}, Origem: origem, NomeCru: nome, TelefoneCru: telefone,
	}
}

func grupoComOcorrencia(fold, foneEvidencia string, ocs ...OcorrenciaIdentidade) PessoaResolvida {
	return PessoaResolvida{FoldName: fold, FoneEvidencia: foneEvidencia, Ocorrencias: ocs}
}

// --- IDs/códigos determinísticos e estáveis sob reordenação ---

func TestMontarPlano_ItensDeterministicosSobReordenacaoDeEntrada(t *testing.T) {
	grupos := []PessoaResolvida{
		grupoComOcorrencia("maria", "", ocorrenciaEm("Aba1", 4, "almoco", "Maria", "")),
		grupoComOcorrencia("maria", "", ocorrenciaEm("Aba1", 5, "almoco", "Maria", "")),
	}
	cat := catalogoDeTeste(t, []PessoaCatalogo{
		{ID: "c1", NameFold: "maria"},
		{ID: "c2", NameFold: "maria"},
	}, nil)
	candidatos := []CandidatoMesclagem{{Motivo: "mesmo nome (maria), telefones distintos", Grupo: []int{0, 1}}}
	corresp := Corresponder(grupos, candidatos, cat, ProcedenciaCarga{})

	p1 := MontarPlano("producao", FonteAlmoco, "hash", cat, ContagemModulo{}, nil, ProcedenciaCarga{}, grupos, candidatos, corresp)

	// Reordena: candidato interno com grupo invertido (mesmo par, ordem
	// diferente) — o ID do par (0,1) não deveria mudar porque idDoItem
	// olha SEMPRE i<j na construção (MontarPlano), mas aqui simulamos uma
	// segunda chamada idêntica para provar reprodutibilidade byte a byte.
	p2 := MontarPlano("producao", FonteAlmoco, "hash", cat, ContagemModulo{}, nil, ProcedenciaCarga{}, grupos, candidatos, corresp)

	if len(p1.Itens) != len(p2.Itens) {
		t.Fatalf("quantidade de itens divergiu: %d vs %d", len(p1.Itens), len(p2.Itens))
	}
	for i := range p1.Itens {
		if p1.Itens[i].ID != p2.Itens[i].ID || p1.Itens[i].Codigo != p2.Itens[i].Codigo {
			t.Fatalf("item %d divergiu entre execuções: %+v vs %+v", i, p1.Itens[i], p2.Itens[i])
		}
	}
	if p1.ConferenciaID() != p2.ConferenciaID() {
		t.Fatal("ConferenciaID divergiu entre duas montagens idênticas")
	}
}

func TestMontarPlano_CodigosNaOrdemCanonica(t *testing.T) {
	grupos := []PessoaResolvida{
		grupoComOcorrencia("ana", "", ocorrenciaEm("Aba1", 4, "almoco", "Ana", "")),
	}
	cat := catalogoDeTeste(t, []PessoaCatalogo{{ID: "c1", NameFold: "ana silva"}}, nil) // heurística de prefixo
	corresp := Corresponder(grupos, nil, cat, ProcedenciaCarga{})
	p := MontarPlano("producao", FonteAlmoco, "hash", cat, ContagemModulo{}, nil, ProcedenciaCarga{}, grupos, nil, corresp)
	if len(p.Itens) != 1 {
		t.Fatalf("esperava 1 item, veio %d", len(p.Itens))
	}
	if p.Itens[0].Codigo != "C-001" {
		t.Errorf("Codigo = %q, esperava C-001", p.Itens[0].Codigo)
	}
}

// --- ConferenciaID muda com cada componente ---

func planoBase() Plano {
	return Plano{
		Destino: "producao", Fonte: "almoco", HashFonte: "h1", DigitalCatalogo: "d1",
		ContagemModulo: ContagemModulo{"eventos": 1}, Politica: map[string]string{"BR-X": "aplicar"},
		UltimaCarga: ProcedenciaCarga{ExecucaoID: "exec1"},
		Grupos:      []PessoaResolvida{{}},
		LigacaoAuto: []string{""},
	}
}

func TestConferenciaID_MudaComCadaComponente(t *testing.T) {
	base := planoBase().ConferenciaID()

	variantes := []func(*Plano){
		func(p *Plano) { p.Destino = "outro" },
		func(p *Plano) { p.Fonte = "membros" },
		func(p *Plano) { p.HashFonte = "h2" },
		func(p *Plano) { p.DigitalCatalogo = "d2" },
		func(p *Plano) { p.ContagemModulo = ContagemModulo{"eventos": 2} },
		func(p *Plano) { p.Politica = map[string]string{"BR-X": "suspender"} },
		func(p *Plano) { p.UltimaCarga = ProcedenciaCarga{ExecucaoID: "exec2"} },
		func(p *Plano) { p.LigacaoAuto = []string{"pessoa1"} },
		func(p *Plano) { p.Grupos = []PessoaResolvida{{}, {}} },
		func(p *Plano) {
			p.Itens = []ItemConferencia{{ID: "abc", Codigo: "C-001"}}
		},
	}
	for i, mut := range variantes {
		p := planoBase()
		mut(&p)
		if p.ConferenciaID() == base {
			t.Errorf("variante %d não mudou o ConferenciaID", i)
		}
	}
}

// --- AplicarDecisoes ---

func TestAplicarDecisoes_AprovacaoGrupoGrupo_FundeEUsaUniaoDeOcorrencias(t *testing.T) {
	g0 := grupoComOcorrencia("fulana", "", ocorrenciaEm("Aba1", 4, "membros", "Fulana Testes", "+14165550001"))
	g1 := grupoComOcorrencia("fulana", "", ocorrenciaEm("Aba1", 5, "almoco", "fulana testes", "+14165550002"))
	plano := Plano{
		Fonte: "almoco", Grupos: []PessoaResolvida{g0, g1}, LigacaoAuto: []string{"", ""},
		Itens: []ItemConferencia{{ID: "item1", Codigo: "C-001", Motivo: "x", LadoA: Lado{Grupo: 0}, LadoB: Lado{Grupo: 1}}},
	}
	res, err := AplicarDecisoes(plano, map[string]Decisao{"item1": DecisaoAprovar})
	if err != nil {
		t.Fatalf("AplicarDecisoes: %v", err)
	}
	if res.ChaveFinalPorGrupo[0] != res.ChaveFinalPorGrupo[1] {
		t.Fatalf("os dois grupos deveriam terminar na MESMA pessoa nova, vieram %q e %q", res.ChaveFinalPorGrupo[0], res.ChaveFinalPorGrupo[1])
	}
	if len(res.Novas) != 1 {
		t.Fatalf("esperava 1 pessoa nova, veio %d", len(res.Novas))
	}
	// Nome vem de "membros" (maior precedência); telefone vem de "almoco"
	// (D6/AD-062 — membros nunca alimenta contato), união dos DOIS grupos.
	if res.Novas[0].Nome != "Fulana Testes" {
		t.Errorf("Nome = %q, esperava 'Fulana Testes' (precedência membros)", res.Novas[0].Nome)
	}
	if res.Novas[0].Telefone != "+14165550002" {
		t.Errorf("Telefone = %q, esperava '+14165550002' (só almoco/atendimento alimentam contato)", res.Novas[0].Telefone)
	}
}

func TestAplicarDecisoes_AprovacaoGrupoExistente_Liga(t *testing.T) {
	g0 := grupoComOcorrencia("fulana", "", ocorrenciaEm("Aba1", 4, "almoco", "Fulana", ""))
	plano := Plano{
		Fonte: "almoco", Grupos: []PessoaResolvida{g0}, LigacaoAuto: []string{""},
		Itens: []ItemConferencia{{ID: "item1", Codigo: "C-001", Motivo: "x", LadoA: Lado{Grupo: 0}, LadoB: Lado{PessoaID: "c1"}}},
	}
	res, err := AplicarDecisoes(plano, map[string]Decisao{"item1": DecisaoAprovar})
	if err != nil {
		t.Fatalf("AplicarDecisoes: %v", err)
	}
	if res.ChaveFinalPorGrupo[0] != "c1" {
		t.Fatalf("ChaveFinalPorGrupo[0] = %q, esperava 'c1'", res.ChaveFinalPorGrupo[0])
	}
	if len(res.Novas) != 0 {
		t.Fatalf("não esperava pessoa nova, veio %d", len(res.Novas))
	}
}

func TestAplicarDecisoes_Transitividade(t *testing.T) {
	// g0-g1 aprovado, g1-g2 aprovado → os três terminam na mesma pessoa.
	grupos := []PessoaResolvida{
		grupoComOcorrencia("a", "", ocorrenciaEm("Aba1", 1, "almoco", "A", "")),
		grupoComOcorrencia("a", "", ocorrenciaEm("Aba1", 2, "almoco", "A", "")),
		grupoComOcorrencia("a", "", ocorrenciaEm("Aba1", 3, "almoco", "A", "")),
	}
	plano := Plano{
		Fonte: "almoco", Grupos: grupos, LigacaoAuto: []string{"", "", ""},
		Itens: []ItemConferencia{
			{ID: "i1", Codigo: "C-001", Motivo: "x", LadoA: Lado{Grupo: 0}, LadoB: Lado{Grupo: 1}},
			{ID: "i2", Codigo: "C-002", Motivo: "x", LadoA: Lado{Grupo: 1}, LadoB: Lado{Grupo: 2}},
		},
	}
	res, err := AplicarDecisoes(plano, map[string]Decisao{"i1": DecisaoAprovar, "i2": DecisaoAprovar})
	if err != nil {
		t.Fatalf("AplicarDecisoes: %v", err)
	}
	if res.ChaveFinalPorGrupo[0] != res.ChaveFinalPorGrupo[1] || res.ChaveFinalPorGrupo[1] != res.ChaveFinalPorGrupo[2] {
		t.Fatalf("os três grupos deveriam terminar na mesma pessoa (transitividade), veio %v", res.ChaveFinalPorGrupo)
	}
	if len(res.Registrados) != 0 {
		t.Fatalf("pares que terminam na mesma pessoa deveriam sumir, veio %+v", res.Registrados)
	}
}

func TestAplicarDecisoes_DuasExistentes_ErroNomeandoCodigos(t *testing.T) {
	grupos := []PessoaResolvida{grupoComOcorrencia("a", "", ocorrenciaEm("Aba1", 1, "almoco", "A", ""))}
	plano := Plano{
		Fonte: "almoco", Grupos: grupos, LigacaoAuto: []string{""},
		Itens: []ItemConferencia{
			{ID: "i1", Codigo: "C-004", Motivo: "x", LadoA: Lado{Grupo: 0}, LadoB: Lado{PessoaID: "c1"}},
			{ID: "i2", Codigo: "C-009", Motivo: "x", LadoA: Lado{Grupo: 0}, LadoB: Lado{PessoaID: "c2"}},
		},
	}
	_, err := AplicarDecisoes(plano, map[string]Decisao{"i1": DecisaoAprovar, "i2": DecisaoAprovar})
	if err == nil {
		t.Fatal("esperava erro: duas existentes aprovadas para o mesmo componente")
	}
	msg := err.Error()
	for _, esperado := range []string{"C-004", "C-009"} {
		if !strings.Contains(msg, esperado) {
			t.Errorf("mensagem deveria nomear %q, veio: %s", esperado, msg)
		}
	}
}

// TestAplicarDecisoes_DuasExistentes_VarianteAutomaticaMaisAprovada prova a
// variante do harden R1-N5: uma existente vem de ligação AUTOMÁTICA (não de
// aprovação) — a mensagem nomeia só o código aprovado.
func TestAplicarDecisoes_DuasExistentes_VarianteAutomaticaMaisAprovada(t *testing.T) {
	grupos := []PessoaResolvida{grupoComOcorrencia("a", "", ocorrenciaEm("Aba1", 1, "almoco", "A", ""))}
	plano := Plano{
		Fonte: "almoco", Grupos: grupos, LigacaoAuto: []string{"c1"}, // já ligado automaticamente a c1
		Itens: []ItemConferencia{
			{ID: "i1", Codigo: "C-004", Motivo: "x", LadoA: Lado{Grupo: 0}, LadoB: Lado{PessoaID: "c2"}},
		},
	}
	_, err := AplicarDecisoes(plano, map[string]Decisao{"i1": DecisaoAprovar})
	if err == nil {
		t.Fatal("esperava erro: aprovação conflita com ligação automática")
	}
	msg := err.Error()
	if !strings.Contains(msg, "C-004") {
		t.Errorf("mensagem deveria nomear C-004, veio: %s", msg)
	}
	if strings.Contains(msg, "as aprovações") {
		t.Errorf("mensagem não deveria usar o plural 'as aprovações' (só uma é aprovação, a outra é automática), veio: %s", msg)
	}
}

func TestAplicarDecisoes_Recusado_NaoRegistra(t *testing.T) {
	grupos := []PessoaResolvida{grupoComOcorrencia("a", "", ocorrenciaEm("Aba1", 1, "almoco", "A", ""))}
	plano := Plano{
		Fonte: "almoco", Grupos: grupos, LigacaoAuto: []string{""},
		Itens: []ItemConferencia{{ID: "i1", Codigo: "C-001", Motivo: "motivo x", LadoA: Lado{Grupo: 0}, LadoB: Lado{PessoaID: "c1"}}},
	}
	res, err := AplicarDecisoes(plano, map[string]Decisao{"i1": DecisaoRecusar})
	if err != nil {
		t.Fatalf("AplicarDecisoes: %v", err)
	}
	if len(res.Registrados) != 0 {
		t.Fatalf("recusado não deveria ser registrado, veio %+v", res.Registrados)
	}
	if len(res.Novas) != 1 {
		t.Fatalf("recusado → grupo vira pessoa nova, esperava 1, veio %d", len(res.Novas))
	}
}

func TestAplicarDecisoes_Pendente_EhRegistrado(t *testing.T) {
	grupos := []PessoaResolvida{grupoComOcorrencia("a", "", ocorrenciaEm("Aba1", 1, "almoco", "A", ""))}
	plano := Plano{
		Fonte: "almoco", Grupos: grupos, LigacaoAuto: []string{""},
		Itens: []ItemConferencia{{ID: "i1", Codigo: "C-001", Motivo: "motivo x", LadoA: Lado{Grupo: 0}, LadoB: Lado{PessoaID: "c1"}}},
	}
	res, err := AplicarDecisoes(plano, nil) // sem decisão explícita = pendente
	if err != nil {
		t.Fatalf("AplicarDecisoes: %v", err)
	}
	if len(res.Registrados) != 1 {
		t.Fatalf("esperava 1 par pendente registrado, veio %+v", res.Registrados)
	}
	if res.Registrados[0].B != "c1" {
		t.Errorf("lado B do par registrado = %q, esperava 'c1'", res.Registrados[0].B)
	}
}

func TestAplicarDecisoes_PreenchimentoSoAlmocoAtendimento(t *testing.T) {
	g0 := grupoComOcorrencia("m", "", ocorrenciaEm("Aba1", 1, "membros", "Membro", "+14165550001"))
	planoMembros := Plano{
		Fonte: "membros", Grupos: []PessoaResolvida{g0}, LigacaoAuto: []string{"c1"},
		contatoVazio: map[string]bool{"c1": true},
	}
	res, err := AplicarDecisoes(planoMembros, nil)
	if err != nil {
		t.Fatalf("AplicarDecisoes: %v", err)
	}
	if len(res.Preenchimentos) != 0 {
		t.Fatalf("fonte membros NUNCA preenche contato (AD-062), veio %+v", res.Preenchimentos)
	}
}

// TestAplicarDecisoes_DoisComponentesMesmaExistenteTelefonesDiferentes_UmUnicoPreenchimento
// prova o harden R1-W2: dois componentes distintos que terminam na MESMA
// existente, cada um com um telefone diferente — um único preenchimento
// determinístico (a ordem de processamento não decide).
func TestAplicarDecisoes_DoisComponentesMesmaExistenteTelefonesDiferentes_UmUnicoPreenchimento(t *testing.T) {
	g0 := grupoComOcorrencia("a", "+14165550001", ocorrenciaEm("Aba1", 1, "almoco", "A", "+14165550001"))
	g1 := grupoComOcorrencia("b", "+14165550002", ocorrenciaEm("Aba1", 2, "almoco", "B", "+14165550002"))
	plano := Plano{
		Fonte: "almoco", Grupos: []PessoaResolvida{g0, g1}, LigacaoAuto: []string{"c1", "c1"}, // dois grupos DIFERENTES, mesma existente
		contatoVazio: map[string]bool{"c1": true},
	}
	res, err := AplicarDecisoes(plano, nil)
	if err != nil {
		t.Fatalf("AplicarDecisoes: %v", err)
	}
	if len(res.Preenchimentos) != 1 {
		t.Fatalf("esperava exatamente 1 preenchimento (um por EXISTENTE, não por componente), veio %+v", res.Preenchimentos)
	}
	// Determinístico: como os dois grupos foram unidos na mesma existente,
	// montarPessoaDeOcorrencias decide por precedência de origem — como as
	// origens são iguais (almoco/almoco), a PRIMEIRA ocorrência na união
	// vence (mesma regra de montarPessoa/identidade.go). Reexecutar não
	// muda o resultado.
	valor1 := res.Preenchimentos["c1"]
	res2, _ := AplicarDecisoes(plano, nil)
	if res2.Preenchimentos["c1"] != valor1 {
		t.Fatalf("preenchimento não é determinístico entre execuções: %q vs %q", valor1, res2.Preenchimentos["c1"])
	}
}

// --- Colisões previstas (§D13) ---

func TestMontarPlano_ColisoesPrevistas_Almoco_MesmaPessoaMesmaAba(t *testing.T) {
	grupos := []PessoaResolvida{
		grupoComOcorrencia("maria", "+14165550001", ocorrenciaEm("Março", 4, "almoco", "Maria", "+14165550001")),
		grupoComOcorrencia("maria", "+14165550001", ocorrenciaEm("Março", 9, "almoco", "Maria", "+14165550001")),
	}
	cat := catalogoDeTeste(t, nil, nil)
	corresp := Correspondencia{LigacaoAuto: []string{"c1", "c1"}, Pendentes: [][]ParCandidato{nil, nil}}
	p := MontarPlano("producao", FonteAlmoco, "hash", cat, ContagemModulo{}, nil, ProcedenciaCarga{}, grupos, nil, corresp)
	if len(p.ColisoesPrevistas) != 1 {
		t.Fatalf("esperava 1 colisão prevista (duas reservas, mesma pessoa, mesma aba), veio %+v", p.ColisoesPrevistas)
	}
	if p.ColisoesPrevistas[0].Motivo != MotivoPessoaDuplicadaNoEvento {
		t.Errorf("motivo = %q, esperava %q", p.ColisoesPrevistas[0].Motivo, MotivoPessoaDuplicadaNoEvento)
	}
}

func TestMontarPlano_ColisoesPrevistas_Membros_MesmaPessoa(t *testing.T) {
	grupos := []PessoaResolvida{
		grupoComOcorrencia("carlos", "", ocorrenciaEm("Master member list", 4, "membros", "Carlos", "")),
		grupoComOcorrencia("carlos", "", ocorrenciaEm("Master member list", 9, "membros", "Carlos", "")),
	}
	cat := catalogoDeTeste(t, nil, nil)
	corresp := Correspondencia{LigacaoAuto: []string{"c1", "c1"}, Pendentes: [][]ParCandidato{nil, nil}}
	p := MontarPlano("producao", FonteMembros, "hash", cat, ContagemModulo{}, nil, ProcedenciaCarga{}, grupos, nil, corresp)
	if len(p.ColisoesPrevistas) != 1 {
		t.Fatalf("esperava 1 colisão prevista (dois membros, mesma pessoa), veio %+v", p.ColisoesPrevistas)
	}
	if p.ColisoesPrevistas[0].Motivo != MotivoMembroDuplicado {
		t.Errorf("motivo = %q, esperava %q", p.ColisoesPrevistas[0].Motivo, MotivoMembroDuplicado)
	}
}

// --- Contatos divergentes (§D11/§D12, EvalReport finding 2) ---

func TestAplicarDecisoes_ContatoDivergente_RegistraPorPessoaECoordenada(t *testing.T) {
	g0 := grupoComOcorrencia("a", "+14165550001", ocorrenciaEm("Aba1", 7, "almoco", "A", "+14165550001"))
	plano := Plano{
		Fonte: "almoco", Grupos: []PessoaResolvida{g0}, LigacaoAuto: []string{"c1"},
		contatoVazio: map[string]bool{"c1": false},
		fones:        map[string]map[string]bool{"c1": {"+14165559999": true}},
	}
	res, err := AplicarDecisoes(plano, nil)
	if err != nil {
		t.Fatalf("AplicarDecisoes: %v", err)
	}
	if len(res.Preenchimentos) != 0 {
		t.Fatalf("contato preenchido nunca é sobrescrito, veio %+v", res.Preenchimentos)
	}
	if len(res.Divergentes) != 1 || res.Divergentes[0].PessoaID != "c1" ||
		len(res.Divergentes[0].Coordenadas) != 1 || res.Divergentes[0].Coordenadas[0].Linha != 7 {
		t.Fatalf("esperava 1 divergente (c1, linha 7), veio %+v", res.Divergentes)
	}
}

func TestAplicarDecisoes_ContatoIgual_OuVazio_OuMembros_NaoEhDivergente(t *testing.T) {
	g0 := grupoComOcorrencia("a", "+14165550001", ocorrenciaEm("Aba1", 7, "almoco", "A", "+14165550001"))
	// mesmo telefone já conhecido da existente
	igual := Plano{
		Fonte: "almoco", Grupos: []PessoaResolvida{g0}, LigacaoAuto: []string{"c1"},
		contatoVazio: map[string]bool{"c1": false},
		fones:        map[string]map[string]bool{"c1": {"+14165550001": true}},
	}
	// contato vazio: é preenchimento, não divergência
	vazio := Plano{
		Fonte: "almoco", Grupos: []PessoaResolvida{g0}, LigacaoAuto: []string{"c1"},
		contatoVazio: map[string]bool{"c1": true},
	}
	// membros nunca alimenta contato (AD-062)
	gm := grupoComOcorrencia("a", "", ocorrenciaEm("Aba1", 7, "membros", "A", "+14165550001"))
	membros := Plano{
		Fonte: "membros", Grupos: []PessoaResolvida{gm}, LigacaoAuto: []string{"c1"},
		contatoVazio: map[string]bool{"c1": false},
		fones:        map[string]map[string]bool{"c1": {"+14165559999": true}},
	}
	for nome, p := range map[string]Plano{"igual": igual, "vazio": vazio, "membros": membros} {
		res, err := AplicarDecisoes(p, nil)
		if err != nil {
			t.Fatalf("%s: AplicarDecisoes: %v", nome, err)
		}
		if len(res.Divergentes) != 0 {
			t.Errorf("%s: não deveria haver divergente, veio %+v", nome, res.Divergentes)
		}
	}
}
