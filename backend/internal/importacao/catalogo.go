package importacao

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	firestorepb "cloud.google.com/go/firestore/apiv1/firestorepb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/membros"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// PessoaCatalogo é a projeção plana de pessoas/{id} que o catálogo lê — só
// os campos que participam da correspondência, do desempate de procedência
// ou da impressão digital (Architect.md §D4). createdAt só serve à adoção
// do ator legado (§D11).
type PessoaCatalogo struct {
	ID         string
	Name       string
	NameFold   string
	Contact    string
	PhoneKey   string
	MergedInto string // "" = vivo (ausente no doc = "", sem backfill — pessoas/types.go)
	CreatedBy  string
	CreatedAt  time.Time
}

// MembroCatalogo é a projeção plana de membros/{id}.
type MembroCatalogo struct {
	ID       string
	PessoaID string
	Telefone string
}

// LeitorDeCatalogo é a interface MÍNIMA que CarregarCatalogo precisa — o
// mesmo seam de SondaDeAlvo (executar.go), para testar sem emulador
// (Architect.md §D4).
type LeitorDeCatalogo interface {
	Pessoas(ctx context.Context) ([]PessoaCatalogo, error)
	Membros(ctx context.Context) ([]MembroCatalogo, error)
	// Ator lê importacaoControle/ator. existe=false quando o documento não
	// existe (destino ainda sem nenhuma execução — bootstrap, §D11).
	Ator(ctx context.Context) (pessoaID string, existe bool, err error)
}

type leitorCatalogoFirestore struct{ fs *firestore.Client }

func (l leitorCatalogoFirestore) Pessoas(ctx context.Context) ([]PessoaCatalogo, error) {
	snaps, err := l.fs.Collection(pessoas.Collection).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	out := make([]PessoaCatalogo, 0, len(snaps))
	for _, snap := range snaps {
		d := snap.Data()
		p := PessoaCatalogo{ID: snap.Ref.ID}
		if v, ok := d["name"].(string); ok {
			p.Name = v
		}
		if v, ok := d["nameFold"].(string); ok {
			p.NameFold = v
		}
		if v, ok := d["contact"].(string); ok {
			p.Contact = v
		}
		if v, ok := d["phoneKey"].(string); ok {
			p.PhoneKey = v
		}
		if v, ok := d["mergedInto"].(string); ok {
			p.MergedInto = v
		}
		if v, ok := d["createdBy"].(string); ok {
			p.CreatedBy = v
		}
		if v, ok := d["createdAt"].(time.Time); ok {
			p.CreatedAt = v
		}
		out = append(out, p)
	}
	return out, nil
}

func (l leitorCatalogoFirestore) Membros(ctx context.Context) ([]MembroCatalogo, error) {
	snaps, err := l.fs.Collection(membros.Collection).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	out := make([]MembroCatalogo, 0, len(snaps))
	for _, snap := range snaps {
		d := snap.Data()
		m := MembroCatalogo{ID: snap.Ref.ID}
		if v, ok := d["pessoaId"].(string); ok {
			m.PessoaID = v
		}
		if v, ok := d["telefone"].(string); ok {
			m.Telefone = v
		}
		out = append(out, m)
	}
	return out, nil
}

func (l leitorCatalogoFirestore) Ator(ctx context.Context) (string, bool, error) {
	snap, err := l.fs.Collection(CollectionImportacaoControle).Doc("ator").Get(ctx)
	if status.Code(err) == codes.NotFound {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	id, _ := snap.Data()["pessoaId"].(string)
	return id, true, nil
}

// NovoLeitorDeCatalogoFirestore devolve o adaptador fino sobre
// *firestore.Client — dois GetAll + um Get (Architect.md §D4).
func NovoLeitorDeCatalogoFirestore(fs *firestore.Client) LeitorDeCatalogo {
	return leitorCatalogoFirestore{fs: fs}
}

// pessoaIndexada é o registro agregado de UMA pessoa canônica — o que a
// correspondência (Etapa B, Passo 9) precisa (Architect.md §D4).
type pessoaIndexada struct {
	ID           string
	Nomes        map[string]bool // nameFold dela + de cada tombstone da cadeia
	Fones        map[string]bool // phoneKey dela + tombstones + Membro.Telefone (evidência, nunca exibível)
	ContatoVazio bool
	NomeExibicao string // só para a conferência (Q4i)
}

// Catalogo é o índice, em memória, do estado atual de pessoas/membros —
// construído uma vez por execução (Architect.md §D4).
type Catalogo struct {
	pessoasRaw []PessoaCatalogo // TODOS os docs, inclusive tombstones — só para Digital()
	membrosRaw []MembroCatalogo // TODOS os docs — só para Digital()
	canonicas  map[string]*pessoaIndexada
	ids        []string // ordem estável (ordenação lexicográfica) das canônicas indexadas
	// porID é o mapa completo (inclusive tombstones e o ator) — usado só por
	// ResolverID, para resolver um id ARBITRÁRIO (ex.: da procedência de uma
	// carga anterior, Architect.md §D5) até a canônica atual, mesmo que esse
	// id não esteja em `canonicas` (que só indexa pessoas elegíveis à
	// correspondência).
	porID map[string]PessoaCatalogo
}

// resolverCadeia segue mergedInto em memória sobre o mapa `porID`, com o
// mesmo teto pessoas.MaxMergeHops — elo quebrado ou cadeia circular/longa
// demais são erro FATAL, nomeando o id (Architect.md §D4).
func resolverCadeiaEmMemoria(porID map[string]PessoaCatalogo, id string) (string, error) {
	visto := make(map[string]bool, pessoas.MaxMergeHops+1)
	cur := id
	for i := 0; i < pessoas.MaxMergeHops; i++ {
		if visto[cur] {
			return "", fmt.Errorf("cadeia de mesclagem circular a partir de %q (passando de novo por %q)", id, cur)
		}
		visto[cur] = true
		p, ok := porID[cur]
		if !ok {
			return "", fmt.Errorf("elo quebrado: %q aponta (direta ou indiretamente) para %q, que não existe no catálogo", id, cur)
		}
		if p.MergedInto == "" {
			return cur, nil
		}
		cur = p.MergedInto
	}
	return "", fmt.Errorf("cadeia de mesclagem mais longa que o permitido (%d saltos) a partir de %q", pessoas.MaxMergeHops, id)
}

// CarregarCatalogo lê pessoas/membros/ator e monta o índice de
// correspondência (Architect.md §D4). O ator sintético (§D11) fica fora do
// índice — nem pelo id de importacaoControle/ator, nem pelos legados
// ehNomeAtorSintetico(name) && createdBy=="" (harden R1-N3) — para não
// desalinhar o Plano entre o ensaio (onde o ator ainda não foi
// resolvido/criado) e a execução real.
func CarregarCatalogo(ctx context.Context, leitor LeitorDeCatalogo) (Catalogo, error) {
	pessoasRaw, err := leitor.Pessoas(ctx)
	if err != nil {
		return Catalogo{}, fmt.Errorf("importacao: lendo pessoas para o catálogo: %w", err)
	}
	membrosRaw, err := leitor.Membros(ctx)
	if err != nil {
		return Catalogo{}, fmt.Errorf("importacao: lendo membros para o catálogo: %w", err)
	}
	atorID, atorExiste, err := leitor.Ator(ctx)
	if err != nil {
		return Catalogo{}, fmt.Errorf("importacao: lendo o ator sintético para o catálogo: %w", err)
	}

	porID := make(map[string]PessoaCatalogo, len(pessoasRaw))
	for _, p := range pessoasRaw {
		porID[p.ID] = p
	}

	excluidos := map[string]bool{}
	if atorExiste && atorID != "" {
		excluidos[atorID] = true
	}
	for _, p := range pessoasRaw {
		if ehNomeAtorSintetico(p.Name) && p.CreatedBy == "" {
			excluidos[p.ID] = true
		}
	}

	canonicas := map[string]*pessoaIndexada{}
	var ordem []string
	obter := func(id string) *pessoaIndexada {
		pi, ok := canonicas[id]
		if !ok {
			pi = &pessoaIndexada{ID: id, Nomes: map[string]bool{}, Fones: map[string]bool{}}
			canonicas[id] = pi
			ordem = append(ordem, id)
		}
		return pi
	}

	for _, p := range pessoasRaw {
		if excluidos[p.ID] {
			continue
		}
		canonID, err := resolverCadeiaEmMemoria(porID, p.ID)
		if err != nil {
			return Catalogo{}, fmt.Errorf("importacao: %w", err)
		}
		if excluidos[canonID] {
			continue
		}
		pi := obter(canonID)
		if p.MergedInto == "" {
			// É a própria canônica — NomeExibicao/ContatoVazio vêm DELA, não
			// de um tombstone que aponte para ela.
			pi.NomeExibicao = p.Name
			pi.ContatoVazio = strings.TrimSpace(p.Contact) == ""
		}
		if p.NameFold != "" {
			pi.Nomes[p.NameFold] = true
		}
		if p.PhoneKey != "" {
			pi.Fones[p.PhoneKey] = true
		}
	}

	for _, m := range membrosRaw {
		if m.PessoaID == "" || excluidos[m.PessoaID] {
			continue
		}
		canonID, err := resolverCadeiaEmMemoria(porID, m.PessoaID)
		if err != nil {
			return Catalogo{}, fmt.Errorf("importacao: membro %q: %w", m.ID, err)
		}
		if excluidos[canonID] {
			continue
		}
		if key, ok := pessoas.CanonPhone(m.Telefone); ok {
			obter(canonID).Fones[key] = true
		}
	}

	sort.Strings(ordem)

	return Catalogo{pessoasRaw: pessoasRaw, membrosRaw: membrosRaw, canonicas: canonicas, ids: ordem, porID: porID}, nil
}

// ResolverID resolve um id ARBITRÁRIO de pessoa (por exemplo, um id gravado
// na procedência de uma carga anterior — Architect.md §D5) até a canônica
// ATUAL, atravessando a cadeia de mesclagem. Diferente de IDs()/Fones()/
// Nomes(), que só enxergam pessoas já no índice de correspondência, este
// método resolve qualquer id que ainda exista em `pessoas` (mesmo
// tombstone) — é o que permite ao desempate de procedência reconhecer uma
// pessoa que foi mesclada desde a carga anterior. ok=false (sem erro) para
// id vazio, inexistente ou cadeia corrompida — o chamador trata isso como
// "id ignorado" (Architect.md §D5: "ponteiro/registro ausente → lista
// vazia + aviso, sem erro"), nunca como falha fatal — diferente de
// resolverCadeiaEmMemoria durante CarregarCatalogo, que É fatal para as
// pessoas DE FATO usadas na correspondência.
func (c Catalogo) ResolverID(id string) (canonID string, ok bool) {
	if id == "" || c.porID == nil {
		return "", false
	}
	resolvido, err := resolverCadeiaEmMemoria(c.porID, id)
	if err != nil {
		return "", false
	}
	return resolvido, true
}

// IDs devolve os ids de toda pessoa CANÔNICA (viva) indexada, em ordem
// estável (ordenação lexicográfica do id) — usado pela correspondência
// (Passo 9) para varrer C1/C2.
func (c Catalogo) IDs() []string {
	return c.ids
}

// Fones devolve o conjunto de phoneKey de uma pessoa canônica — dela mesma,
// de cada tombstone da cadeia, e de cada Membro.Telefone cujo pessoaId
// resolve para ela (a evidência de FoneEvidencia, Architect.md §D4/§D5).
func (c Catalogo) Fones(id string) map[string]bool {
	pi, ok := c.canonicas[id]
	if !ok {
		return nil
	}
	return pi.Fones
}

// Nomes devolve o conjunto de nameFold de uma pessoa canônica — dela mesma e
// de cada tombstone da cadeia.
func (c Catalogo) Nomes(id string) map[string]bool {
	pi, ok := c.canonicas[id]
	if !ok {
		return nil
	}
	return pi.Nomes
}

// ContatoVazio devolve true se a Pessoa canônica não tem contact preenchido
// — usado por Q7c (preenchimento de contato).
func (c Catalogo) ContatoVazio(id string) bool {
	pi, ok := c.canonicas[id]
	if !ok {
		return false
	}
	return pi.ContatoVazio
}

// NomeExibicao devolve o nome da pessoa canônica — usado SÓ para a
// conferência (Q4i). Nunca entra no relatório final nem no registro de
// execução.
func (c Catalogo) NomeExibicao(id string) string {
	pi, ok := c.canonicas[id]
	if !ok {
		return ""
	}
	return pi.NomeExibicao
}

// Digital devolve o sha256 hex da impressão digital do catálogo
// (Architect.md §D4) — estável entre execuções (determinística), muda só
// com o que afeta a correspondência ou o preenchimento de contato: criar
// pessoa, mesclar, mudar nome/contato, criar membro. NÃO muda com
// updatedAt, apelidos ou papéis — esses campos simplesmente não entram nas
// linhas hasheadas.
func (c Catalogo) Digital() string {
	linhas := make([]string, 0, len(c.pessoasRaw)+len(c.membrosRaw))
	for _, p := range c.pessoasRaw {
		contatoVazio := "0"
		if strings.TrimSpace(p.Contact) == "" {
			contatoVazio = "1"
		}
		linhas = append(linhas, fmt.Sprintf("p|%s|%s|%s|%s|%s", p.ID, p.MergedInto, p.NameFold, p.PhoneKey, contatoVazio))
	}
	for _, m := range c.membrosRaw {
		key, _ := pessoas.CanonPhone(m.Telefone)
		linhas = append(linhas, fmt.Sprintf("m|%s|%s|%s", m.ID, m.PessoaID, key))
	}
	sort.Strings(linhas)

	h := sha256.New()
	for _, l := range linhas {
		h.Write([]byte(l))
		h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// --- Contagem do módulo (§D4) ---

// ContagemModulo é a contagem por coleção do módulo de uma fonte — o "o que
// será apagado" do Plano, e o componente que a Barreira 3b compara contra o
// gravado no ensaio (Architect.md §D4/§D7).
type ContagemModulo map[string]int

// ContadorDeModulo conta documentos por coleção — de TOPO ou por collection
// group, conforme o descritor. Mesmo seam de SondaDeAlvo/LeitorDeCatalogo:
// adaptador fino sobre Firestore (Count() via agregação), decisão testável
// com fake.
type ContadorDeModulo interface {
	Contar(ctx context.Context, colecao string, collectionGroup bool) (int, error)
}

type contadorFirestore struct{ fs *firestore.Client }

func (c contadorFirestore) Contar(ctx context.Context, colecao string, collectionGroup bool) (int, error) {
	var q firestore.Query
	if collectionGroup {
		q = c.fs.CollectionGroup(colecao).Query
	} else {
		q = c.fs.Collection(colecao).Query
	}
	res, err := q.NewAggregationQuery().WithCount("total").Get(ctx)
	if err != nil {
		return 0, err
	}
	valor, ok := res["total"].(*firestorepb.Value)
	if !ok {
		return 0, fmt.Errorf("importacao: contagem de %q: resultado de agregação em formato inesperado", colecao)
	}
	return int(valor.GetIntegerValue()), nil
}

// NovoContadorDeModuloFirestore devolve o adaptador fino sobre
// *firestore.Client.
func NovoContadorDeModuloFirestore(fs *firestore.Client) ContadorDeModulo {
	return contadorFirestore{fs: fs}
}

// CarregarContagemModulo soma, por descritor de `fonte`, a contagem
// (Count(), collection group quando o descritor pede) da coleção
// correspondente.
func CarregarContagemModulo(ctx context.Context, contador ContadorDeModulo, fonte Fonte) (ContagemModulo, error) {
	resultado := ContagemModulo{}
	for _, d := range DescritoresPorFonte[fonte] {
		n, err := contador.Contar(ctx, d.Colecao, d.CollectionGroup)
		if err != nil {
			return nil, fmt.Errorf("importacao: contando %q: %w", d.Colecao, err)
		}
		resultado[d.Colecao] = n
	}
	return resultado, nil
}
