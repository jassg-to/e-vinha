package importacao

import (
	"context"
	"strings"
	"testing"
)

// leitorFake é o LeitorDeCatalogo de teste (Architect.md §D4, §Plano de
// testes) — sem I/O, para os casos de catalogo_test.go rodarem sem
// emulador.
type leitorFake struct {
	pessoas []PessoaCatalogo
	membros []MembroCatalogo
	atorID  string
	atorOk  bool
}

func (l leitorFake) Pessoas(ctx context.Context) ([]PessoaCatalogo, error) { return l.pessoas, nil }
func (l leitorFake) Membros(ctx context.Context) ([]MembroCatalogo, error) { return l.membros, nil }
func (l leitorFake) Ator(ctx context.Context) (string, bool, error)        { return l.atorID, l.atorOk, nil }

func TestCarregarCatalogo_TombstoneResolveParaCanonica(t *testing.T) {
	leitor := leitorFake{
		pessoas: []PessoaCatalogo{
			{ID: "canonica", Name: "Maria Viva", NameFold: "maria viva"},
			{ID: "tombstone", Name: "Maria Absorvida", NameFold: "maria absorvida", MergedInto: "canonica"},
		},
	}
	cat, err := CarregarCatalogo(context.Background(), leitor)
	if err != nil {
		t.Fatalf("CarregarCatalogo: %v", err)
	}
	nomes := cat.Nomes("canonica")
	if !nomes["maria viva"] || !nomes["maria absorvida"] {
		t.Fatalf("Nomes(canonica) deveria conter os dois folds, veio %v", nomes)
	}
	if _, existeTombstoneComoChave := cat.canonicas["tombstone"]; existeTombstoneComoChave {
		t.Fatal("o tombstone não deveria virar entrada própria no índice — só alimenta a canônica")
	}
}

func TestCarregarCatalogo_CadeiaDeDoisSaltosResolveParaCanonica(t *testing.T) {
	leitor := leitorFake{
		pessoas: []PessoaCatalogo{
			{ID: "c", Name: "Final", NameFold: "final"},
			{ID: "b", Name: "Meio", NameFold: "meio", MergedInto: "c"},
			{ID: "a", Name: "Origem", NameFold: "origem", MergedInto: "b"},
		},
	}
	cat, err := CarregarCatalogo(context.Background(), leitor)
	if err != nil {
		t.Fatalf("CarregarCatalogo: %v", err)
	}
	nomes := cat.Nomes("c")
	if !nomes["final"] || !nomes["meio"] || !nomes["origem"] {
		t.Fatalf("Nomes(c) deveria conter os três folds (cadeia de 2 saltos), veio %v", nomes)
	}
}

func TestCarregarCatalogo_Fones_IncluiTombstoneEMembroTelefone(t *testing.T) {
	leitor := leitorFake{
		pessoas: []PessoaCatalogo{
			{ID: "canonica", Name: "Ana", NameFold: "ana", PhoneKey: "+14165550001"},
			{ID: "tombstone", Name: "Ana Antiga", NameFold: "ana antiga", PhoneKey: "+14165550002", MergedInto: "canonica"},
		},
		membros: []MembroCatalogo{
			{ID: "m1", PessoaID: "canonica", Telefone: "+14165550003"},
		},
	}
	cat, err := CarregarCatalogo(context.Background(), leitor)
	if err != nil {
		t.Fatalf("CarregarCatalogo: %v", err)
	}
	fones := cat.Fones("canonica")
	for _, esperado := range []string{"+14165550001", "+14165550002", "+14165550003"} {
		if !fones[esperado] {
			t.Errorf("Fones(canonica) deveria conter %q, veio %v", esperado, fones)
		}
	}
}

func TestCarregarCatalogo_EloQuebrado_Erro(t *testing.T) {
	leitor := leitorFake{
		pessoas: []PessoaCatalogo{
			{ID: "a", Name: "A", NameFold: "a", MergedInto: "nao-existe"},
		},
	}
	_, err := CarregarCatalogo(context.Background(), leitor)
	if err == nil {
		t.Fatal("esperava erro: elo quebrado")
	}
	if !strings.Contains(err.Error(), "a") {
		t.Errorf("mensagem deveria nomear o id, veio: %v", err)
	}
}

func TestCarregarCatalogo_CadeiaCircular_Erro(t *testing.T) {
	leitor := leitorFake{
		pessoas: []PessoaCatalogo{
			{ID: "a", Name: "A", NameFold: "a", MergedInto: "b"},
			{ID: "b", Name: "B", NameFold: "b", MergedInto: "a"},
		},
	}
	_, err := CarregarCatalogo(context.Background(), leitor)
	if err == nil {
		t.Fatal("esperava erro: cadeia circular")
	}
}

// TestCarregarCatalogo_AtorForaDoIndice prova que nem o ator apontado por
// importacaoControle/ator nem o legado (name==nomeAtorSintetico &&
// createdBy=="") entram no índice de correspondência (harden R1-N3).
func TestCarregarCatalogo_AtorForaDoIndice(t *testing.T) {
	leitor := leitorFake{
		pessoas: []PessoaCatalogo{
			{ID: "ator-atual", Name: nomeAtorSintetico, NameFold: "importacao de dados reais (carga historica)", CreatedBy: "ator-atual"},
			{ID: "ator-legado", Name: nomeAtorSintetico, NameFold: "importacao de dados reais (carga historica)", CreatedBy: ""},
			{ID: "pessoa-normal", Name: "Pessoa Normal", NameFold: "pessoa normal"},
		},
		atorID: "ator-atual", atorOk: true,
	}
	cat, err := CarregarCatalogo(context.Background(), leitor)
	if err != nil {
		t.Fatalf("CarregarCatalogo: %v", err)
	}
	ids := cat.IDs()
	for _, id := range ids {
		if id == "ator-atual" || id == "ator-legado" {
			t.Fatalf("o ator (%q) não deveria estar no índice, IDs()=%v", id, ids)
		}
	}
	if len(ids) != 1 || ids[0] != "pessoa-normal" {
		t.Fatalf("esperava só 'pessoa-normal' no índice, veio %v", ids)
	}
}

// TestCatalogo_Digital_DeterministicaEmNRepeticoes prova que Digital() não
// depende de ordem de mapa nem de nenhum estado externo.
func TestCatalogo_Digital_DeterministicaEmNRepeticoes(t *testing.T) {
	leitor := leitorFake{
		pessoas: []PessoaCatalogo{
			{ID: "a", Name: "Ana", NameFold: "ana", PhoneKey: "+14165550001"},
			{ID: "b", Name: "Beto", NameFold: "beto", Contact: "+14165550002", PhoneKey: "+14165550002"},
		},
		membros: []MembroCatalogo{{ID: "m1", PessoaID: "a", Telefone: "+14165550003"}},
	}
	cat, err := CarregarCatalogo(context.Background(), leitor)
	if err != nil {
		t.Fatalf("CarregarCatalogo: %v", err)
	}
	primeira := cat.Digital()
	for i := 0; i < 20; i++ {
		if cat.Digital() != primeira {
			t.Fatalf("Digital() não é determinística: repetição %d divergiu", i)
		}
	}
}

// TestCatalogo_Digital_InsensivelAUpdatedAtApelidosPapeis_SensivelAoResto
// prova exatamente o que muda e o que não muda a digital (Architect.md §D4).
// Monta Catalogo DIRETAMENTE (não via CarregarCatalogo) porque um dos casos
// sensíveis (mesclagem) aponta mergedInto para um id que não precisa
// existir no catálogo para este teste — Digital() só lê pessoasRaw/
// membrosRaw, nunca a cadeia resolvida.
func TestCatalogo_Digital_InsensivelAUpdatedAtApelidosPapeis_SensivelAoResto(t *testing.T) {
	base := func() []PessoaCatalogo {
		return []PessoaCatalogo{
			{ID: "a", Name: "Ana", NameFold: "ana", PhoneKey: "+14165550001"},
		}
	}
	digitalDe := func(pessoas []PessoaCatalogo, membrosL []MembroCatalogo) string {
		cat := Catalogo{pessoasRaw: pessoas, membrosRaw: membrosL}
		return cat.Digital()
	}

	original := digitalDe(base(), nil)

	// PessoaCatalogo não carrega updatedAt/apelidos/papéis (só os campos que
	// mudam a digital) — mudar esses campos no Firestore não muda NENHUM
	// campo de PessoaCatalogo, então a insensibilidade é estrutural: provada
	// mudando o CreatedAt (que TAMBÉM não entra na digital) como sentinela.
	comCreatedAtDiferente := base()
	comCreatedAtDiferente[0].CreatedAt = comCreatedAtDiferente[0].CreatedAt.AddDate(1, 0, 0)
	if digitalDe(comCreatedAtDiferente, nil) != original {
		t.Error("Digital() não deveria mudar com CreatedAt (não entra na fórmula)")
	}

	// Sensível: criar pessoa nova.
	comPessoaNova := append(base(), PessoaCatalogo{ID: "b", Name: "Beto", NameFold: "beto"})
	if digitalDe(comPessoaNova, nil) == original {
		t.Error("Digital() deveria mudar ao criar uma pessoa")
	}

	// Sensível: mesclar (mergedInto muda).
	comMesclagem := base()
	comMesclagem[0].MergedInto = "outra"
	if digitalDe(comMesclagem, nil) == original {
		t.Error("Digital() deveria mudar ao mesclar (mergedInto)")
	}

	// Sensível: mudar nome.
	comNomeMudado := base()
	comNomeMudado[0].NameFold = "ana diferente"
	if digitalDe(comNomeMudado, nil) == original {
		t.Error("Digital() deveria mudar ao mudar o nome (nameFold)")
	}

	// Sensível: mudar contato.
	comContatoMudado := base()
	comContatoMudado[0].Contact = "+14165559999"
	comContatoMudado[0].PhoneKey = "+14165559999"
	if digitalDe(comContatoMudado, nil) == original {
		t.Error("Digital() deveria mudar ao mudar o contato")
	}

	// Sensível: criar membro novo.
	if digitalDe(base(), []MembroCatalogo{{ID: "m1", PessoaID: "a", Telefone: "+14165550009"}}) == original {
		t.Error("Digital() deveria mudar ao criar um membro")
	}
}

// --- ContagemModulo ---

type contadorFake struct {
	valores map[string]int // colecao (ou "colecao|group") -> contagem
}

func (c contadorFake) Contar(ctx context.Context, colecao string, collectionGroup bool) (int, error) {
	chave := colecao
	if collectionGroup {
		chave += "|group"
	}
	return c.valores[chave], nil
}

func TestCarregarContagemModulo_SomaPorDescritor(t *testing.T) {
	contador := contadorFake{valores: map[string]int{
		"eventos":        5,
		"reservas|group": 431,
		"produtos|group": 17,
	}}
	contagem, err := CarregarContagemModulo(context.Background(), contador, FonteAlmoco)
	if err != nil {
		t.Fatalf("CarregarContagemModulo: %v", err)
	}
	if contagem["eventos"] != 5 || contagem["reservas"] != 431 || contagem["produtos"] != 17 {
		t.Fatalf("contagem inesperada: %+v", contagem)
	}
}

// TestCarregarCatalogo_AtorLegadoDeNomeAntigoEDeNomeNovo_ForaDoIndice cobre o
// renome do ator sintético (telefone-padrao-busca-final, R1-B1): sem o
// documento de controle, o legado de nome ANTIGO e o de nome NOVO (ambos com
// createdBy == "") ficam fora do índice de correspondência — um só helper
// (ehNomeAtorSintetico) decide, então as duas listas não divergem.
func TestCarregarCatalogo_AtorLegadoDeNomeAntigoEDeNomeNovo_ForaDoIndice(t *testing.T) {
	leitor := leitorFake{
		pessoas: []PessoaCatalogo{
			{ID: "legado-antigo", Name: nomeAtorSinteticoLegado, NameFold: "importacao de dados reais (carga historica)", CreatedBy: ""},
			{ID: "legado-novo", Name: nomeAtorSintetico, NameFold: "migracoes de sistema", CreatedBy: ""},
			{ID: "pessoa-real-mesmo-nome", Name: nomeAtorSintetico, NameFold: "migracoes de sistema", CreatedBy: "alguem"},
			{ID: "pessoa-normal", Name: "Pessoa Normal", NameFold: "pessoa normal"},
		},
		// sem importacaoControle/ator: só a regra do legado (nome + createdBy "") vale.
	}
	cat, err := CarregarCatalogo(context.Background(), leitor)
	if err != nil {
		t.Fatalf("CarregarCatalogo: %v", err)
	}
	vistos := map[string]bool{}
	for _, id := range cat.IDs() {
		vistos[id] = true
	}
	for _, fora := range []string{"legado-antigo", "legado-novo"} {
		if vistos[fora] {
			t.Errorf("%q (ator sintético legado) não deveria estar no índice: %v", fora, cat.IDs())
		}
	}
	// createdBy preenchido = Pessoa real, mesmo com o nome do ator: continua indexada.
	for _, dentro := range []string{"pessoa-real-mesmo-nome", "pessoa-normal"} {
		if !vistos[dentro] {
			t.Errorf("%q deveria estar no índice: %v", dentro, cat.IDs())
		}
	}
}

func TestEhNomeAtorSintetico(t *testing.T) {
	for nome, quer := range map[string]bool{
		"Migrações de sistema":                        true,
		"Importação de dados reais (carga histórica)": true,
		"Importação de dados reais":                   false, // o Nome do Principal antigo não é name de Pessoa
		"Fulano":                                      false,
		"":                                            false,
	} {
		if got := ehNomeAtorSintetico(nome); got != quer {
			t.Errorf("ehNomeAtorSintetico(%q) = %v, esperava %v", nome, got, quer)
		}
	}
	if !EhNomeAtorSinteticoLegado(nomeAtorSinteticoLegado) || EhNomeAtorSinteticoLegado(nomeAtorSintetico) {
		t.Error("EhNomeAtorSinteticoLegado deve ser verdadeiro só para o nome antigo")
	}
}
