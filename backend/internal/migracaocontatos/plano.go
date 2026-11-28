// Package migracaocontatos é a migração one-time do telefone-padrao-busca-final:
// regrava em E.164 o `contact` das Pessoas e o `telefone` de filiação dos
// Membros, e preenche as chaves derivadas (phoneKey/phoneKeyRev/usernameKey)
// dos documentos já gravados. Este arquivo é o PLANO — função pura, sem I/O —
// para que dry-run e execução decidam pelo mesmo código (Architect D9).
package migracaocontatos

import (
	"strings"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Acao é o que o plano manda fazer com UM documento.
type Acao string

const (
	// AcaoNada: nada a gravar (já normalizado e com as chaves em dia, ou não é
	// telefone canonizável e as chaves já batem).
	AcaoNada Acao = "nada"
	// AcaoNormalizarContato: regrava o valor de negócio (`contact`/`telefone`)
	// em E.164 — e, em Pessoa, também as chaves. Gera audit (mesmo commit).
	AcaoNormalizarContato Acao = "normalizar_contato"
	// AcaoSoChaves: o valor de negócio fica como está; só as chaves derivadas
	// divergem do que DerivarContato calcula (ex.: phoneKeyRev ausente). Sem
	// audit e sem tocar `updatedAt` (R4, R1-N5).
	AcaoSoChaves Acao = "so_chaves"
	// AcaoIgnorarTombstone: Pessoa mesclada (mergedInto != ""); intocada.
	AcaoIgnorarTombstone Acao = "ignorar_tombstone"
)

// Categoria classifica o valor para a contagem do relatório (sem expor o valor).
type Categoria string

const (
	CategoriaVazio            Categoria = "vazio"
	CategoriaTelefone         Categoria = "telefone"              // telefone canonizável
	CategoriaTelefoneNaoCanon Categoria = "telefone_nao_canonico" // forma de telefone, não canoniza
	CategoriaNaoTelefone      Categoria = "nao_telefone"          // username, Instagram, texto livre
	CategoriaTombstone        Categoria = "tombstone"
)

// Origem diz de onde veio o país de um telefone canonizável — o relatório
// conta cada uma separadamente porque a inferência vira dado gravado (R1).
type Origem string

const (
	OrigemNenhuma        Origem = ""
	OrigemExplicito      Origem = "explicito"   // o texto já tinha "+"
	OrigemInferidoMais1  Origem = "inferido+1"  // sem "+", inferido +1
	OrigemInferidoMais55 Origem = "inferido+55" // sem "+", inferido +55
)

// CamposPessoa são os campos lidos de pessoas/{id} que o plano consulta.
type CamposPessoa struct {
	Contact     string
	PhoneKey    string
	PhoneKeyRev string
	UsernameKey string
	MergedInto  string
}

// PlanoPessoa é a decisão para uma Pessoa. Novo só vale quando Acao != nada.
type PlanoPessoa struct {
	Acao      Acao
	Categoria Categoria
	Origem    Origem
	Novo      pessoas.ContatoDerivado
}

// PlanoMembro é a decisão para `membros.telefone`.
type PlanoMembro struct {
	Acao      Acao
	Categoria Categoria
	Origem    Origem
	Novo      string
}

// classificar devolve a categoria do texto e, quando é telefone canonizável,
// o derivado e a origem do país.
func classificar(raw string) (Categoria, pessoas.ContatoDerivado, Origem) {
	d := pessoas.DerivarContato(raw)
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return CategoriaVazio, d, OrigemNenhuma
	}
	if pessoas.ClassificarContato(raw) != pessoas.ContatoTelefone {
		return CategoriaNaoTelefone, d, OrigemNenhuma
	}
	if d.PhoneKey == "" {
		return CategoriaTelefoneNaoCanon, d, OrigemNenhuma
	}
	switch {
	case strings.HasPrefix(trimmed, "+"):
		return CategoriaTelefone, d, OrigemExplicito
	case strings.HasPrefix(d.PhoneKey, "+55"):
		return CategoriaTelefone, d, OrigemInferidoMais55
	default:
		return CategoriaTelefone, d, OrigemInferidoMais1
	}
}

// PlanejarPessoa decide a ação para uma Pessoa. Só telefone canonizável tem o
// valor regravado (R1-W6): diferença de espaços num não-telefone ou num
// telefone não canonizável NÃO é regravada — conta na categoria dele e, se as
// chaves divergirem, vira reparo só de chaves.
func PlanejarPessoa(c CamposPessoa) PlanoPessoa {
	if c.MergedInto != "" {
		return PlanoPessoa{Acao: AcaoIgnorarTombstone, Categoria: CategoriaTombstone}
	}
	cat, d, origem := classificar(c.Contact)
	plano := PlanoPessoa{Acao: AcaoNada, Categoria: cat, Origem: origem, Novo: d}
	switch {
	case cat == CategoriaTelefone && c.Contact != d.Contato:
		plano.Acao = AcaoNormalizarContato
	case c.PhoneKey != d.PhoneKey || c.PhoneKeyRev != d.PhoneKeyRev || c.UsernameKey != d.UsernameKey:
		plano.Acao = AcaoSoChaves
	}
	return plano
}

// PlanejarMembro decide a ação para `membros.telefone`. Membro não tem chaves
// derivadas (a busca de Membros é client-side), então só há "normalizar" ou
// "nada".
func PlanejarMembro(telefone string) PlanoMembro {
	cat, d, origem := classificar(telefone)
	plano := PlanoMembro{Acao: AcaoNada, Categoria: cat, Origem: origem, Novo: d.Contato}
	if cat == CategoriaTelefone && telefone != d.Contato {
		plano.Acao = AcaoNormalizarContato
	}
	return plano
}
