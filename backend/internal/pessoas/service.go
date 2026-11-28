package pessoas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"cloud.google.com/go/firestore"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
)

// ErrPessoaNaoEncontrada e ErrCadeiaCorrompida são erros sentinela devolvidos
// por ResolveChain (D1). Sentinelas, não *HTTPError: o pacote pessoas não
// pode impor o status HTTP que cada consumidor precisa —
// pessoasmerge mapeia para 400/500, pessoas.ResolvePrincipal mapeia para
// Principal{} (nega), admin mapeia para o caminho de cura.
var (
	ErrPessoaNaoEncontrada = errors.New("pessoa não encontrada")
	ErrCadeiaCorrompida    = errors.New("cadeia de mesclagem corrompida")
)

// MaxMergeHops é o teto defensivo de saltos que ResolveChain (e os
// resolvedores de leitura ResolveChainSoft/ResolveChainBatch) seguem antes
// de declarar a cadeia corrompida.
//
// A profundidade da cadeia CONVERGE para 1, não é 1 em todo instante (F10,
// catalogo-pessoas-consistencia). A mesclagem (pessoasmerge.Merge) reaponta
// os tombstones que já apontavam para a duplicata absorvida — a cadeia de
// um registro re-apontado assim volta a ter um salto só. Mas essa
// prevenção não é atômica em relação a mesclagens concorrentes, e as
// cadeias mais profundas que já existiam no banco antes desta mordida não
// são varridas (banco pré-lançamento — a leitura já mostra a verdade, e a
// próxima mesclagem de qualquer elo da cadeia a encurta de carona). O teto
// continua existindo por três motivos que a convergência não elimina: a
// janela de leitura fantasma da própria mesclagem, as cadeias
// pré-existentes não varridas, e defesa contra dado corrompido/laço (A → B
// → A esgota os hops tão bem quanto uma cadeia genuinamente longa demais).
// Nenhum caminho de leitura pode assumir profundidade 1 como garantia
// instantânea — ver ResolveChainSoft/ResolveChainBatch abaixo, que
// continuam atravessando a cadeia inteira.
const MaxMergeHops = 5

// SufixoCuraVinculo é o sufixo pt-BR anexado à ação de audit já existente de
// uma operação quando ela curou de carona um pessoaId que apontava para um
// registro absorvido (F1, catalogo-pessoas-consistencia — Analyst.md §Cura
// na escrita). Dono é o pacote pessoas porque pessoas já é dono da cadeia
// (D1); os três módulos que curam (almoco, atendimento, membros) importam
// esta ÚNICA constante em vez de clonar a string. Clonar aqui repetiria em
// miniatura o próprio achado F1 desta mordida: três cópias de uma frase
// sobre mesclagem divergindo com o tempo. Nunca é um registro de audit
// próprio — a cura é carona na mutação que já ia acontecer, nunca uma
// segunda escrita (AD-002).
const SufixoCuraVinculo = " · vínculo de pessoa atualizado para o registro canônico após mesclagem"

// e164Re valida telefone em forma E.164 canônica. Duplicado de almoco.e164Re
// (mesmo precedente de duplicação aceita entre módulos — AD-017/Architect Riscos §10).
// Diferença de semântica: CanonPhone aqui é soft (aceita não-canonizável),
// almoco.normalizeContact é hard (retorna erro). Extrair pacote contact compartilhado
// tocaria almoco — fora de escopo desta fatia.
var e164Re = regexp.MustCompile(`^\+[1-9]\d{7,14}$`)

// requireCatalogo garante roles.atendimento OU roles.membros OU roles.almoco OU
// roles.gestao presente (qualquer valor) antes de qualquer I/O. `gestao` entrou
// em D12: o PessoaPicker do vínculo (admin) chama esta mesma busca, e um admin de
// `gestao` puro não tinha nenhum dos três papéis de módulo — 403 no próprio dialog
// de vínculo. Mesmo buraco já existia na tela de mesclagem.
//
// ESCOPO-DE-FATIA, não regra permanente do catálogo: a Pessoa é entidade de
// plataforma, mas as superfícies de escrita ligadas até agora são Atendimento,
// Membros, Almoço (catalogo-pessoas-almoco — P2 ligada) e Gestão (vínculo — P5).
// O nome sinaliza o escopo atual, não a regra final.
func requireCatalogo(callerRoles map[string]string) error {
	if _, ok := callerRoles["atendimento"]; ok {
		return nil
	}
	if _, ok := callerRoles["membros"]; ok {
		return nil
	}
	if _, ok := callerRoles["almoco"]; ok {
		return nil
	}
	if _, ok := callerRoles["gestao"]; ok {
		return nil
	}
	return &HTTPError{Code: http.StatusForbidden, Message: "acesso negado"}
}

// roleRank ordena os valores de cada módulo por permissividade (D5). Valor fora
// do vocabulário de BR-ACL-001 (ex.: dado sujo de seed antigo) não entra no mapa
// e cai no rank 0 em UnionRoles — nunca vence um valor conhecido (R2-N17).
var roleRank = map[string]map[string]int{
	"gestao":      {"admin": 2, "delegador": 1},
	"atendimento": {"atendente": 2, "voluntario": 1},
	"membros":     {"secretario": 2, "voluntario": 1},
	"almoco":      {"voluntario": 1},
}

// UnionRoles combina os papéis de duas pessoas mantendo, por módulo, o valor mais
// permissivo (D5). Função pura, sem I/O — serve tanto o vínculo (VincularLogin)
// quanto a mesclagem (pessoasmerge). Em empate de rank (inclusive dois valores
// desconhecidos, ambos rank 0) o valor de a vence — desempate determinístico.
func UnionRoles(a, b map[string]string) map[string]string {
	result := map[string]string{}
	modules := map[string]bool{}
	for k := range a {
		modules[k] = true
	}
	for k := range b {
		modules[k] = true
	}
	for module := range modules {
		va, oka := a[module]
		vb, okb := b[module]
		switch {
		case oka && !okb:
			result[module] = va
		case okb && !oka:
			result[module] = vb
		default:
			ranks := roleRank[module]
			if ranks[va] >= ranks[vb] {
				result[module] = va
			} else {
				result[module] = vb
			}
		}
	}
	return result
}

// Service detém o cliente Firestore e implementa a regra de negócio do catálogo de pessoas.
type Service struct {
	fs *firestore.Client
}

// NewService cria um novo Service.
func NewService(fs *firestore.Client) *Service {
	return &Service{fs: fs}
}

// FoldName canoniza um nome para busca por prefixo: trim + lowercase + remoção de
// diacríticos via NFD (drop de runas Mn). Espelha almoco.normalizeIdentity —
// accent-fold porque pt-BR digita acento de forma inconsistente ("jose" casa "José").
func FoldName(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	result, _, _ := transform.String(t, strings.ToLower(strings.TrimSpace(s)))
	return result
}

// caExceptions: códigos de área canadenses cujo 3º dígito é 8 ou 9 (seriam
// mal-lidos como celular BR sem esta exceção). Cópia VERBATIM de CA_EXCEPTIONS
// em frontend/src/lib/contato.ts — as duas listas precisam andar juntas, senão
// a chave gravada aqui diverge da que o PessoaPicker manda na busca.
var caExceptions = map[string]bool{
	"368": true, "568": true, "778": true, "428": true, "879": true, "249": true,
	"289": true, "519": true, "548": true, "418": true, "438": true, "468": true,
	"579": true, "819": true, "639": true, "709": true,
}

// CanonPhone canoniza um telefone para E.164 de forma SOFT: canonizável → (key, true);
// não-canonizável (vazio, parcial, formato estranho) → ("", false). Strip de todo
// não-dígito preservando o + líder. Diferente de almoco.normalizeContact (que retorna
// erro): o catálogo aceita telefone não-E.164 e apenas não o usa como chave determinística.
//
// Sem "+", infere o país com a MESMA heurística de guessE164 (frontend/src/lib/contato.ts):
// 11 dígitos → +55, salvo começando com 1 e 3º dígito ≠ 9 → +1 (US/CA com o 1 do país);
// 10 dígitos → +1, salvo 3º dígito 8/9 fora de caExceptions → +55.
// Quick fix de 2026-09-23 (decisão da Liz): a importação real mostrou 117 de 152
// contatos gravados sem "+", todos com phoneKey vazia e portanto invisíveis à busca
// por telefone — o PessoaPicker já manda guessE164(entrada), então a chave precisa
// sair da mesma inferência. Espelha inclusive o caso degenerado de guessE164
// (11 dígitos começando com 1 vira +55…): o que importa aqui é a busca casar com
// a UI, não acertar o país. Também afeta a Regra 1 de identidade do importador —
// o mesmo número com e sem "+" passa a ser a mesma Pessoa.
func CanonPhone(raw string) (key string, ok bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	hasPlus := strings.HasPrefix(s, "+")
	onlyDigits := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
	var canonical string
	switch {
	case hasPlus:
		canonical = "+" + onlyDigits
	case len(onlyDigits) == 11 && onlyDigits[0] == '1' && onlyDigits[2] != '9':
		canonical = "+" + onlyDigits
	case len(onlyDigits) == 11:
		canonical = "+55" + onlyDigits
	case len(onlyDigits) == 10:
		d3 := onlyDigits[2]
		if !caExceptions[onlyDigits[:3]] && (d3 == '8' || d3 == '9') {
			canonical = "+55" + onlyDigits
		} else {
			canonical = "+1" + onlyDigits
		}
	default:
		return "", false
	}
	if !e164Re.MatchString(canonical) {
		return "", false
	}
	return canonical, true
}

// snapToPessoa converte um DocumentSnapshot em *Pessoa.
func snapToPessoa(snap *firestore.DocumentSnapshot) *Pessoa {
	p := &Pessoa{ID: snap.Ref.ID, Nicknames: []string{}, UIDs: []string{}, Roles: map[string]string{}}
	data := snap.Data()
	if v, ok := data["name"].(string); ok {
		p.Name = v
	}
	if v, ok := data["nameFold"].(string); ok {
		p.NameFold = v
	}
	if v, ok := data["contact"].(string); ok {
		p.Contact = v
	}
	if v, ok := data["phoneKey"].(string); ok {
		p.PhoneKey = v
	}
	if v, ok := data["phoneKeyRev"].(string); ok {
		p.PhoneKeyRev = v
	}
	if v, ok := data["usernameKey"].(string); ok {
		p.UsernameKey = v
	}
	if v, ok := data["nicknames"].([]interface{}); ok {
		for _, n := range v {
			if s, ok := n.(string); ok {
				p.Nicknames = append(p.Nicknames, s)
			}
		}
	}
	if v, ok := data["uids"].([]interface{}); ok {
		for _, u := range v {
			if s, ok := u.(string); ok {
				p.UIDs = append(p.UIDs, s)
			}
		}
	}
	if v, ok := data["createdAt"].(time.Time); ok {
		p.CreatedAt = v
	}
	if v, ok := data["createdBy"].(string); ok {
		p.CreatedBy = v
	}
	if v, ok := data["updatedAt"].(time.Time); ok {
		p.UpdatedAt = v
	}
	if v, ok := data["mergedInto"].(string); ok {
		p.MergedInto = v
	}
	if v, ok := data["mergedAt"].(time.Time); ok {
		p.MergedAt = &v
	}
	if v, ok := data["roles"].(map[string]interface{}); ok {
		for k, val := range v {
			if str, ok := val.(string); ok {
				p.Roles[k] = str
			}
		}
	}
	return p
}

// MergedIntoFromSnap devolve o ID canônico se o snapshot é um tombstone
// (mergedInto preenchido), ou "" caso contrário. Consumida por atendimento,
// almoco e membros para rejeitar vínculo novo com Pessoa mesclada nos quatro
// write paths que validam pessoaId com um mero tx.Get de existência (D16).
func MergedIntoFromSnap(snap *firestore.DocumentSnapshot) string {
	if v, ok := snap.Data()["mergedInto"].(string); ok {
		return v
	}
	return ""
}

// PessoaData monta o mapa persistido em pessoas/{id} (camelCase).
func PessoaData(p *Pessoa) map[string]interface{} {
	roles := p.Roles
	if roles == nil {
		roles = map[string]string{}
	}
	return map[string]interface{}{
		"name":        p.Name,
		"nameFold":    p.NameFold,
		"contact":     p.Contact,
		"phoneKey":    p.PhoneKey,
		"phoneKeyRev": p.PhoneKeyRev,
		"usernameKey": p.UsernameKey,
		"nicknames":   p.Nicknames,
		"uids":        p.UIDs,
		"createdAt":   p.CreatedAt,
		"createdBy":   p.CreatedBy,
		"updatedAt":   p.UpdatedAt,
		"mergedInto":  p.MergedInto,
		"mergedAt":    p.MergedAt,
		"roles":       roles,
	}
}

// CreatePessoa cria uma nova Pessoa no catálogo. Valida antes de qualquer I/O;
// mutação + audit no mesmo WriteBatch (AD-002). Criação simples sem
// leitura-decisão → batch basta (sem transação). Sem checagem de unicidade —
// duplicata em race é aceita nesta fatia (Analyst; merge é P4). createdBy grava
// pr.PessoaID (autoria pertence à pessoa, não ao login — D8).
func (s *Service) CreatePessoa(ctx context.Context, pr Principal, p CreatePessoaPayload) (*Pessoa, error) {
	if err := requireCatalogo(pr.Roles); err != nil {
		return nil, err
	}

	name := strings.TrimSpace(p.Name)
	if name == "" {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "nome é obrigatório"}
	}

	novo := &Pessoa{
		Name:      name,
		NameFold:  FoldName(name),
		Nicknames: []string{},
		UIDs:      []string{},
		Roles:     map[string]string{},
		CreatedBy: pr.PessoaID,
	}
	if p.Contact != nil {
		// DerivarContato decide o valor gravado (E.164 se telefone canonizável)
		// e as três chaves de busca (telefone-padrao-busca-final D1/D2).
		d := DerivarContato(*p.Contact)
		novo.Contact = d.Contato
		novo.PhoneKey, novo.PhoneKeyRev, novo.UsernameKey = d.PhoneKey, d.PhoneKeyRev, d.UsernameKey
	}
	for _, n := range p.Nicknames {
		if t := strings.TrimSpace(n); t != "" {
			novo.Nicknames = append(novo.Nicknames, t)
		}
	}

	ref := s.fs.Collection(Collection).NewDoc()
	novo.ID = ref.ID
	now := time.Now().UTC()
	novo.CreatedAt = now
	novo.UpdatedAt = now

	batch := s.fs.Batch()
	batch.Create(ref, PessoaData(novo))
	batch.Create(s.fs.Collection(audit.Collection).NewDoc(),
		audit.Data(pr.PessoaID, pr.Nome, "pessoa", ref.ID, "pessoa criada: "+novo.Name))
	if _, err := batch.Commit(ctx); err != nil {
		return nil, err
	}
	return novo, nil
}

// sentinelaPrefixo é um code point alto da Área de Uso Privado (U+F8FF) —
// limite superior de uma busca por prefixo: campo >= q && campo < q+sentinela.
const sentinelaPrefixo = "\uf8ff"

// minCaracteresNome é o menor fold de nome que o omnibar manda para a busca por
// prefixo de nome (uma letra só casaria quase o catálogo inteiro).
const minCaracteresNome = 2

// minDigitosFinal é o menor número de dígitos que o omnibar trata como "final
// do telefone" (telefone-padrao-busca-final D4).
const minDigitosFinal = 4

// vivasOrdenadas converte snapshots em Pessoas, descarta tombstones
// (mergedInto != "") e ordena por Name em Go (pt-BR) — não confia na ordem do
// Firestore.
func vivasOrdenadas(snaps []*firestore.DocumentSnapshot) []*Pessoa {
	out := make([]*Pessoa, 0, len(snaps))
	for _, snap := range snaps {
		if p := snapToPessoa(snap); p.MergedInto == "" {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// buscarPorIgual: igualdade em um campo derivado. Nunca chamar com value ""
// (casaria todas as Pessoas sem aquela chave) — os chamadores curto-circuitam.
func (s *Service) buscarPorIgual(ctx context.Context, field, value string) ([]*Pessoa, error) {
	snaps, err := s.fs.Collection(Collection).Where(field, "==", value).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	return vivasOrdenadas(snaps), nil
}

// buscarPorPrefixo: range de dois bounds no MESMO campo (campo >= q &&
// campo < q+sentinela) = índice single-field automático, sem composite
// (mesma lógica de AD-038). Serve nameFold e phoneKeyRev.
func (s *Service) buscarPorPrefixo(ctx context.Context, field, prefix string) ([]*Pessoa, error) {
	snaps, err := s.fs.Collection(Collection).
		Where(field, ">=", prefix).
		Where(field, "<", prefix+sentinelaPrefixo).
		Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	return vivasOrdenadas(snaps), nil
}

// buscarPorNome busca pessoas cujo nameFold começa com o prefixo da entrada.
// Entrada vazia após fold → 400 (não varre a coleção inteira).
func (s *Service) buscarPorNome(ctx context.Context, nome string) ([]*Pessoa, error) {
	q := FoldName(nome)
	if q == "" {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "informe um nome para buscar"}
	}
	return s.buscarPorPrefixo(ctx, "nameFold", q)
}

// soDigitos devolve só os dígitos ASCII de s.
func soDigitos(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// buscarContato é a regra ÚNICA de busca por contato (Architect D4), usada por
// SearchOmnibar. `lowered` já vem aparado e em
// minúsculas (a busca é consulta: "Maria.Silva", "@Maria.Silva" e
// "maria.silva" acham a mesma Pessoa gravada como username "maria.silva").
//
//   - telefone que canoniza → igualdade em phoneKey;
//   - telefone que não canoniza, SEM "+" e com ≥ 4 dígitos → FINAL do número:
//     prefixo do reverso dos dígitos em phoneKeyRev;
//   - username → igualdade em usernameKey;
//   - qualquer outro caso (instagram, livre, "+" incompleto, < 4 dígitos) → []
//     SEM emitir query — nunca Where(campo, "==", "") (proteção histórica:
//     casaria todas as Pessoas cujo contato é de outro tipo).
func (s *Service) buscarContato(ctx context.Context, lowered string) ([]*Pessoa, error) {
	vazio := []*Pessoa{}
	switch ClassificarContato(lowered) {
	case ContatoTelefone:
		if key, ok := CanonPhone(lowered); ok {
			return s.buscarPorIgual(ctx, "phoneKey", key)
		}
		if strings.HasPrefix(lowered, "+") {
			return vazio, nil
		}
		digitos := soDigitos(lowered)
		if len(digitos) < minDigitosFinal {
			return vazio, nil
		}
		return s.buscarPorPrefixo(ctx, "phoneKeyRev", reverterDigitos(digitos))
	case ContatoUsername:
		return s.buscarPorIgual(ctx, "usernameKey", normalizeUsernameKey(lowered))
	default:
		return vazio, nil
	}
}

// SearchOmnibar é a busca única do PessoaPicker (`GET /pessoas?q=`): o
// SERVIDOR decide a estratégia a partir do que foi digitado (Architect D5) —
// uma fonte de verdade em Go, uma ida e volta.
//
//   - vazio → 400;
//   - telefone ou @username → só buscarContato;
//   - username PELADO (ex.: "maria") → união de buscarContato com o prefixo de
//     nome (se o fold tem ≥ 2 caracteres), deduplicada por id;
//   - texto livre com fold ≥ 2 → prefixo de nome; Instagram e entrada curta → [].
//
// A entrada é classificada já em minúsculas (R1-N1), então "Maria" e "maria"
// caem no mesmo ramo. Ordenado por Name; tombstones nunca aparecem.
func (s *Service) SearchOmnibar(ctx context.Context, callerRoles map[string]string, q string) ([]*Pessoa, error) {
	if err := requireCatalogo(callerRoles); err != nil {
		return nil, err
	}
	lowered := strings.ToLower(strings.TrimSpace(q))
	if lowered == "" {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "informe um texto para buscar"}
	}
	fold := FoldName(q)
	nomeValido := len([]rune(fold)) >= minCaracteresNome

	switch ClassificarContato(lowered) {
	case ContatoTelefone, ContatoInstagram:
		return s.buscarContato(ctx, lowered)
	case ContatoUsername:
		porContato, err := s.buscarContato(ctx, lowered)
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(lowered, "@") || !nomeValido {
			return porContato, nil
		}
		porNome, err := s.buscarPorPrefixo(ctx, "nameFold", fold)
		if err != nil {
			return nil, err
		}
		return unirPorID(porContato, porNome), nil
	default:
		if !nomeValido {
			return []*Pessoa{}, nil
		}
		return s.buscarPorPrefixo(ctx, "nameFold", fold)
	}
}

// unirPorID junta duas listas sem repetir id e reordena por Name.
func unirPorID(a, b []*Pessoa) []*Pessoa {
	vistos := make(map[string]bool, len(a)+len(b))
	out := make([]*Pessoa, 0, len(a)+len(b))
	for _, lista := range [][]*Pessoa{a, b} {
		for _, p := range lista {
			if !vistos[p.ID] {
				vistos[p.ID] = true
				out = append(out, p)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// parseNullableField interpreta um json.RawMessage com semântica de PATCH (AD-003):
//   - ausente (chave não enviada) → present=false, no-op
//   - "null" (JSON null explícito) → present=true, value=nil (limpar)
//   - `"valor"` → present=true, value=&string (setar)
//
// Cópia local do padrão de membros.parseNullableField/atendimento.parseNullableField/
// admin.parseRoleValue. O helper é não-exportado nos três, então importar
// cross-package não compila — duplicar é o padrão declarado do repo aqui, não
// acidente.
func parseNullableField(raw json.RawMessage) (present bool, value *string, err error) {
	if len(raw) == 0 {
		return false, nil, nil
	}
	if string(raw) == "null" {
		return true, nil, nil
	}
	var s string
	if err = json.Unmarshal(raw, &s); err != nil {
		return true, nil, err
	}
	return true, &s, nil
}

// GetPessoaByID lê uma Pessoa por id, atravessando a cadeia de mesclagem quando
// o id pedido é um tombstone (D2). Devolve PessoaDetail com RedirectedFrom
// preenchido só quando o id canônico difere do pedido — a tela precisa dizer
// "essa pessoa foi mesclada", não trocar o registro em silêncio. Devolver o
// tombstone cru seria pior que 404: a tela mostraria um registro morto como vivo.
//
// Assinatura recebe callerRoles, não Principal: leitura não grava autoria. O
// precedente é LOCAL, não a convenção — backend-go.md §4 diz que o par
// (actorUID, callerRoles) foi substituído por Principal em toda assinatura, sem
// carve-out para leitura. Quem sustenta callerRoles aqui são as duas irmãs deste
// mesmo pacote, BuscaPorNome (:306) e SearchByTelefone (:340).
//
// Sem transação: leitura única, sem decisão dependente de escrita.
func (s *Service) GetPessoaByID(ctx context.Context, callerRoles map[string]string, id string) (*PessoaDetail, error) {
	if err := requireCatalogo(callerRoles); err != nil {
		return nil, err
	}
	// Guard de contrato do service. Via HTTP o chi manda /pessoas/ para
	// r.Get("/") (a busca), então id vazio é inalcançável pela rota — mas
	// /pessoas/%20 chega como espaço e não pode virar Doc(" ").
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "informe o id da pessoa"}
	}

	canonicalID, snap, err := ResolveChain(func(cur string) (*firestore.DocumentSnapshot, error) {
		return s.fs.Collection(Collection).Doc(cur).Get(ctx)
	}, id)
	if err != nil {
		// Elo quebrado (tombstone cujo mergedInto aponta para doc inexistente) sai
		// pelo MESMO sentinela de "id nunca existiu" — o ResolveChain não os
		// distingue, e igualar exigiria mudar uma função com outros três
		// consumidores. Os dois viram 404, que é honesto em ambos os casos.
		if errors.Is(err, ErrPessoaNaoEncontrada) {
			return nil, &HTTPError{Code: http.StatusNotFound, Message: "pessoa não encontrada"}
		}
		// Só o esgotamento de MaxMergeHops (cadeia circular ou longa demais)
		// chega aqui: dado corrompido é falha de servidor, não do chamador.
		if errors.Is(err, ErrCadeiaCorrompida) {
			return nil, &HTTPError{Code: http.StatusInternalServerError, Message: "cadeia de mesclagem corrompida"}
		}
		return nil, err
	}

	detail := &PessoaDetail{Pessoa: snapToPessoa(snap)}
	if canonicalID != id {
		detail.RedirectedFrom = id
	}
	return detail, nil
}

// UpdatePessoa corrige a identidade de uma Pessoa: name e contact, com as chaves
// derivadas recanonizadas na MESMA escrita (D5). Gravar name sem recalcular
// nameFold deixa a Pessoa inencontrável pela busca — o documento fica correto e
// a operadora conclui que "sumiu". É o modo de falha central desta mordida.
//
// RunTransaction, não Get + Update (D3/AD-002): entre ler a Pessoa e gravar a
// edição, uma mesclagem concorrente pode transformá-la em tombstone. É o formato
// ler-decidir-escrever, mesmo motivo da proteção do último admin.
//
// NÃO usa PessoaData() (Risco 3). Aquele serializador monta o documento INTEIRO
// — roles, uids, mergedInto, createdBy. É o certo para criação e para a
// mesclagem (que de fato reescreve o doc todo) e é veneno aqui: uma edição de
// nome concorrente com uma atribuição de papel ou um vínculo de login
// sobrescreveria o outro em silêncio. O PATCH grava caminhos explícitos.
func (s *Service) UpdatePessoa(ctx context.Context, pr Principal, id string, p UpdatePessoaPayload) (*PessoaDetail, error) {
	if err := requireCatalogo(pr.Roles); err != nil {
		return nil, err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "informe o id da pessoa"}
	}

	namePresent, nameValue, err := parseNullableField(p.Name)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para name"}
	}
	phonePresent, phoneValue, err := parseNullableField(p.Contact)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para contact"}
	}

	// name: null é apagar o nome, e nome é obrigatório — como já é na criação.
	var nome string
	if namePresent {
		if nameValue == nil {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: "nome é obrigatório"}
		}
		nome = strings.TrimSpace(*nameValue)
		if nome == "" {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: "nome é obrigatório"}
		}
	}

	// Nenhum campo presente → devolve o estado atual sem abrir transação e SEM
	// gravar audit (D4). Precedente direto: UpdateMembro faz o early-return por
	// essa razão, e foi um finding de eval (Finding 3 da membros-anuais).
	// Delega ao GET para não devolver tombstone cru — a leitura por id resolve a
	// cadeia, e devolver um registro morto como se fosse vivo seria pior que 404.
	if !namePresent && !phonePresent {
		return s.GetPessoaByID(ctx, pr.Roles, id)
	}

	// Não há detecção de no-op POR VALOR: enviar o mesmo nome que já está lá é
	// mutação normal e gera audit. Comparar valores para suprimir audit
	// esconderia tentativa de edição do histórico.
	ref := s.fs.Collection(Collection).Doc(id)
	var atualizada *Pessoa
	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "pessoa não encontrada"}
		}
		if err != nil {
			return err
		}
		if MergedIntoFromSnap(snap) != "" {
			// Mesma mensagem que CreateReserva/SplitReserva/CreateMembro já usam
			// para tombstone — a operadora vê o mesmo problema. Só o status
			// difere (409, não 400): lá o id vem do corpo, aqui do path param.
			return &HTTPError{Code: http.StatusConflict, Message: "esta pessoa foi mesclada com outra; busque novamente"}
		}

		pessoa := snapToPessoa(snap)
		now := time.Now().UTC()
		updates := []firestore.Update{{Path: "updatedAt", Value: now}}
		if namePresent {
			pessoa.Name = nome
			pessoa.NameFold = FoldName(nome)
			updates = append(updates,
				firestore.Update{Path: "name", Value: pessoa.Name},
				firestore.Update{Path: "nameFold", Value: pessoa.NameFold})
		}
		if phonePresent {
			raw := ""
			if phoneValue != nil {
				raw = *phoneValue
			}
			// O valor gravado e as TRÊS chaves saem juntos de DerivarContato —
			// inclusive no caminho de LIMPEZA (raw == ""), que precisa zerar
			// tudo (Architect §Modelo de dados). Esquecer usernameKey/
			// phoneKeyRev deixaria uma Pessoa cujo contato virou outra coisa
			// (ou foi apagado) ainda achável pela busca antiga.
			d := DerivarContato(raw)
			pessoa.Contact = d.Contato
			pessoa.PhoneKey, pessoa.PhoneKeyRev, pessoa.UsernameKey = d.PhoneKey, d.PhoneKeyRev, d.UsernameKey
			updates = append(updates,
				firestore.Update{Path: "contact", Value: pessoa.Contact},
				firestore.Update{Path: "phoneKey", Value: pessoa.PhoneKey},
				firestore.Update{Path: "phoneKeyRev", Value: pessoa.PhoneKeyRev},
				firestore.Update{Path: "usernameKey", Value: pessoa.UsernameKey})
		}
		pessoa.UpdatedAt = now

		if err := tx.Update(ref, updates); err != nil {
			return err
		}
		atualizada = pessoa
		// Audit no MESMO commit da mutação (AD-002) — precedente membros/service.go:419.
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "pessoa", id, "pessoa atualizada: "+pessoa.Name))
	})
	if err != nil {
		return nil, err
	}
	// RedirectedFrom "" sempre: o PATCH nunca segue cadeia — tombstone é 409.
	return &PessoaDetail{Pessoa: atualizada}, nil
}

// PreencherContatoSeVazio grava contact normalizado (+ phoneKey/phoneKeyRev/usernameKey) SÓ
// SE o contact atual for "" (Architect.md §D11, Q7c). Transação
// ler-decidir-escrever com audit no mesmo commit (AD-002) — a condição "só se
// vazio" tem de ser decidida DENTRO da transação: entre o Plano e a escrita, o
// app pode ter preenchido o contato, e ele não pode ser sobrescrito (por isso
// não é UpdatePessoa, que sobrescreve sem condição).
//
// O importador é o único chamador previsto (executor_almoco.go/
// executor_atendimento.go), nunca executor_membros.go — a fonte do valor
// preenchido é sempre Almoço/Atendimento (AD-062, confirmado no Analyst.md
// §Confirmação residual).
//
// fonte e execucaoID entram no texto do audit (§D11):
// "contato preenchido pela importação <fonte> (<execucaoId>)".
func (s *Service) PreencherContatoSeVazio(ctx context.Context, pr Principal, id, contato, fonte, execucaoID string) (ResultadoPreenchimento, error) {
	if err := requireCatalogo(pr.Roles); err != nil {
		return "", err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return "", &HTTPError{Code: http.StatusBadRequest, Message: "informe o id da pessoa"}
	}
	contato = strings.TrimSpace(contato)
	if contato == "" {
		return "", &HTTPError{Code: http.StatusBadRequest, Message: "contato é obrigatório"}
	}

	ref := s.fs.Collection(Collection).Doc(id)
	var resultado ResultadoPreenchimento
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "pessoa não encontrada"}
		}
		if err != nil {
			return err
		}
		if MergedIntoFromSnap(snap) != "" {
			resultado = Tombstone
			return nil
		}
		pessoa := snapToPessoa(snap)
		if strings.TrimSpace(pessoa.Contact) != "" {
			resultado = JaTinhaContato
			return nil
		}

		d := DerivarContato(contato)
		now := time.Now().UTC()
		updates := []firestore.Update{
			{Path: "contact", Value: d.Contato},
			{Path: "phoneKey", Value: d.PhoneKey},
			{Path: "phoneKeyRev", Value: d.PhoneKeyRev},
			{Path: "usernameKey", Value: d.UsernameKey},
			{Path: "updatedAt", Value: now},
		}
		if err := tx.Update(ref, updates); err != nil {
			return err
		}
		resultado = Preenchido
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "pessoa", id, fmt.Sprintf("contato preenchido pela importação %s (%s)", fonte, execucaoID)))
	})
	if err != nil {
		return "", err
	}
	return resultado, nil
}

// ResolveChain segue mergedInto a partir de id até achar um registro vivo,
// com um único dono para os três consumidores (pessoasmerge, ResolvePrincipal,
// admin.resolverECurar) que precisam atravessar a cadeia de mesclagem (D1).
// get abstrai o modo de leitura: client.Doc().Get() fora de tx, tx.Get()
// dentro — mantendo esta função agnóstica ao modo.
func ResolveChain(get func(id string) (*firestore.DocumentSnapshot, error), id string) (
	canonicalID string, snap *firestore.DocumentSnapshot, err error) {
	currentID := id
	for i := 0; i < MaxMergeHops; i++ {
		s, err := get(currentID)
		if status.Code(err) == codes.NotFound {
			return "", nil, ErrPessoaNaoEncontrada
		}
		if err != nil {
			return "", nil, err
		}
		next := MergedIntoFromSnap(s)
		if next == "" {
			return currentID, s, nil
		}
		currentID = next
	}
	return "", nil, ErrCadeiaCorrompida
}

// ResolveChainSoft é a forma de LEITURA de ResolveChain — mesma travessia,
// mesmo teto MaxMergeHops, mas DEGRADA em vez de recusar (A1,
// catalogo-pessoas-consistencia). ResolveChain devolve erro sentinela
// quando a cadeia não termina em registro vivo, e isso é exatamente certo
// para os três consumidores atuais (pessoasmerge, ResolvePrincipal,
// admin.resolverECurar) — são todos caminhos de escrita ou de autorização,
// onde não resolver é motivo para recusar. Nenhum caminho de LEITURA pode
// adotar isso: uma listagem não pode morrer porque uma Pessoa sumiu.
//
// Contrato: id == "" devolve ("", nil, nil) — dado anterior à
// obrigatoriedade do vínculo, comportamento preservado sem leitura nenhuma.
// ErrPessoaNaoEncontrada e ErrCadeiaCorrompida também degradam para
// ("", nil, nil) — o chamador trata como o placeholder de identidade
// ausente (pessoaIdentity de cada módulo já é nil-safe para snap == nil).
// Erro de INFRAESTRUTURA continua subindo sem degradar: a distinção entre
// "registro não existe/cadeia corrompida" (dado) e "Firestore indisponível"
// (falha real) é central — ver Analyst.md §Regras e restrições, R4.
//
// Devolve o id canônico junto com o snapshot porque quem cura (A4) precisa
// do id; quem só exibe ignora o primeiro valor de retorno.
//
// Por que não é a mesma função com um switch no chamador: ResolveChain
// continua com três consumidores de escrita que depositam nela a garantia
// de que "não resolveu" vira recusa (D1) — mudar essa semântica destravaria
// caminhos que hoje corretamente rejeitam tombstone. ResolveChainSoft é o
// segundo dono da MESMA travessia (mesmo laço, mesmo teto), não substituto.
func ResolveChainSoft(get func(id string) (*firestore.DocumentSnapshot, error), id string) (
	canonicalID string, snap *firestore.DocumentSnapshot, err error) {
	if id == "" {
		return "", nil, nil
	}
	canonicalID, snap, err = ResolveChain(get, id)
	if err != nil {
		if errors.Is(err, ErrPessoaNaoEncontrada) || errors.Is(err, ErrCadeiaCorrompida) {
			return "", nil, nil
		}
		return "", nil, err
	}
	return canonicalID, snap, nil
}

// ChainResolution é o par (id canônico, snapshot vivo) que ResolveChainBatch
// devolve para cada id PEDIDO — nunca um id intermediário da cadeia. Snap
// == nil (zero-value) sinaliza degradação: id vazio, registro apagado, elo
// quebrado ou cadeia mais longa que MaxMergeHops. O chamador trata o
// zero-value exatamente como trata o par vazio de ResolveChainSoft.
type ChainResolution struct {
	CanonicalID string
	Snap        *firestore.DocumentSnapshot
}

// ResolveChainBatch é a forma EM LOTE de ResolveChainSoft, para as três
// listagens que hoje montam refs → GetAll → mapa por id (ListReservas,
// ListAgendamentos, ListMembros — A3). Resolve por RODADAS: uma leitura em
// lote por NÍVEL de cadeia presente no conjunto, nunca uma leitura por id.
// Um conjunto sem nenhum tombstone (o caso normal) custa exatamente uma
// rodada, igual ao join de hoje.
//
// getAll é injetado, simétrico ao get de ResolveChainSoft/ResolveChain —
// quem monta as referências (Collection(...).Doc(id)) continua sendo o
// CHAMADOR; a assinatura recebe ids, nunca refs (R1-W1: vazaria a coleção
// para dentro do resolvedor). getAll deve devolver um snapshot por id
// pedido, na semântica de tx.GetAll/client.GetAll — snapshot com
// Exists() == false para id sem documento, nunca erro NotFound por item.
//
// A degradação é POR ID, nunca do lote inteiro (R1-B2): um único id com
// cadeia corrompida não pode fazer o lote inteiro degradar — a listagem do
// Caixa não pode morrer por causa de uma Pessoa ruim. Só erro de
// infraestrutura de getAll sobe (atinge a leitura toda de qualquer forma).
// O orçamento de saltos é o mesmo MaxMergeHops, contado em RODADAS: um id
// que ainda não chegou a registro vivo depois da última rodada degrada, e
// os outros seguem resolvidos.
func ResolveChainBatch(
	getAll func(ids []string) ([]*firestore.DocumentSnapshot, error),
	ids []string,
) (map[string]ChainResolution, error) {
	result := make(map[string]ChainResolution, len(ids))
	// current mapeia id-pedido → id-corrente-na-cadeia; avança a cada rodada
	// até resolver, degradar, ou esgotar MaxMergeHops.
	current := make(map[string]string, len(ids))
	for _, id := range ids {
		if id == "" {
			continue // fica ausente de `result` — chamador trata como par vazio
		}
		current[id] = id
	}

	for hop := 0; hop < MaxMergeHops && len(current) > 0; hop++ {
		// ids a buscar nesta rodada: valores ÚNICOS de current — é isso que
		// mantém a rodada em uma leitura em lote, não uma por id pedido.
		seen := make(map[string]bool, len(current))
		toFetch := make([]string, 0, len(current))
		for _, cur := range current {
			if !seen[cur] {
				seen[cur] = true
				toFetch = append(toFetch, cur)
			}
		}
		snaps, err := getAll(toFetch)
		if err != nil {
			return nil, err
		}
		snapByID := make(map[string]*firestore.DocumentSnapshot, len(snaps))
		for _, s := range snaps {
			snapByID[s.Ref.ID] = s
		}

		next := make(map[string]string, len(current))
		for requested, cur := range current {
			s, ok := snapByID[cur]
			if !ok || !s.Exists() {
				// Registro não existe: degrada. Removido de `current`, nunca
				// entra em `result` — chamador trata como par vazio.
				continue
			}
			mergedInto := MergedIntoFromSnap(s)
			if mergedInto == "" {
				result[requested] = ChainResolution{CanonicalID: cur, Snap: s}
				continue
			}
			next[requested] = mergedInto
		}
		current = next
	}
	// Sobras em `current` depois do teto de rodadas: cadeia mais longa que
	// MaxMergeHops — degrada, mesma semântica de ErrCadeiaCorrompida em
	// ResolveChainSoft. Nada a fazer: ids não resolvidos simplesmente não
	// entram em `result`.
	return result, nil
}

// ResolvePrincipal lê users/{uid} → pessoaId → pessoas/{id} e monta o Principal do
// chamador, atravessando a cadeia de mesclagem até o registro vivo quando o
// ponteiro leva a um tombstone (D2). pessoaId ausente, cadeia que não termina
// em registro vivo (não encontrada ou corrompida) devolvem Principal{} vazio:
// o caminho de autorização NEGA, nunca grava (Architect Riscos §3) — curar
// mascararia bug. Quem cura pessoaId obsoleto é o login (admin.SyncUser) ou a
// re-resolução sob demanda (admin.ReresolveSessao). Principal.PessoaID
// resultante é sempre o CANÔNICO, nunca o do ponteiro — é ele que vira
// createdBy e actorPessoaId de audit.
func (s *Service) ResolvePrincipal(ctx context.Context, uid string) (Principal, error) {
	userSnap, err := s.fs.Collection("users").Doc(uid).Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return Principal{}, nil
		}
		return Principal{}, err
	}
	pessoaID, _ := userSnap.Data()["pessoaId"].(string)
	if pessoaID == "" {
		return Principal{}, nil
	}
	canonicalID, pessoaSnap, err := ResolveChain(func(id string) (*firestore.DocumentSnapshot, error) {
		return s.fs.Collection(Collection).Doc(id).Get(ctx)
	}, pessoaID)
	if err != nil {
		if errors.Is(err, ErrPessoaNaoEncontrada) || errors.Is(err, ErrCadeiaCorrompida) {
			return Principal{}, nil
		}
		return Principal{}, err
	}
	p := snapToPessoa(pessoaSnap)
	return Principal{UID: uid, PessoaID: canonicalID, Nome: p.Name, Roles: p.Roles}, nil
}
