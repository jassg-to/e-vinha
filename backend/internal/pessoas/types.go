package pessoas

import (
	"encoding/json"
	"fmt"
	"time"
)

// Collection é o nome da coleção Firestore do catálogo de pessoas.
// Exportada para o pacote atendimento referenciá-la ao validar o vínculo
// pessoaId dentro da transação de criação do Agendamento (import uma via, sem ciclo).
const Collection = "pessoas"

// HTTPError carrega um status HTTP junto da mensagem de erro (pt-BR).
// Cópia local do padrão handler/service/types (mesmo precedente de duplicação
// entre módulos: atendimento.HTTPError, almoco.HTTPError).
type HTTPError struct {
	Code    int
	Message string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("%d: %s", e.Code, e.Message)
}

// Pessoa representa o documento pessoas/{autoId} no Firestore (camelCase no wire).
// Registro de identidade compartilhada entre módulos: só dado de contato, nunca
// dado sensível de módulo (passes clínicos, reservas, pagamentos ficam siloados).
type Pessoa struct {
	ID string `json:"id"`
	// Name é o nome como cadastrado (trim). Exibição humana primeiro.
	Name string `json:"name"`
	// NameFold é derivado de Name: lowercase + accent-fold (NFD + drop Mn).
	// Chave de busca por prefixo. Persistido, não exposto como entrada.
	NameFold string `json:"nameFold"`
	// Contact é o contato cru como informado: telefone OU username de
	// WhatsApp (com ou sem "@") OU marcador de Instagram (ig:<handle>) OU
	// texto livre. "" = sem contato. String livre, nunca validada pela API
	// (BR-AF-AGD-020) — a classificação (ClassificarContato, contato.go) é
	// derivada na leitura e na escrita, nunca persistida como discriminador.
	Contact string `json:"contact"`
	// PhoneKey é derivado de Contact: E.164 canônico quando Contact
	// classifica como telefone, ou "" caso contrário (não-canonizável, ou
	// Contact classifica como outra coisa). Chave de busca por igualdade.
	PhoneKey string `json:"phoneKey"`
	// PhoneKeyRev são os dígitos de PhoneKey invertidos, sem "+" (ex.:
	// +14165551234 → 43215556141); "" quando PhoneKey == "". Chave de busca
	// pelo FINAL do número: o final D vira prefixo reverse(D) (telefone-
	// padrao-busca-final D4). Derivada, nunca exposta na API (json:"-").
	PhoneKeyRev string `json:"-"`
	// UsernameKey é derivado de Contact: username normalizado (sem "@",
	// caixa baixa) quando Contact classifica como username de WhatsApp, ou
	// "" caso contrário. Irmã de PhoneKey (mesma família de nameFold) —
	// mutuamente exclusiva com ela por construção (contato.go). Chave de
	// busca por igualdade.
	UsernameKey string `json:"usernameKey"`
	// Nicknames são apelidos/nomes alternativos. [] = nenhum.
	// Armazenado, não pesquisado nesta fatia (busca é sobre NameFold).
	Nicknames []string `json:"nicknames"`
	// UIDs são os UIDs Firebase vinculados. Nasce []; sem write path nesta fatia (P5).
	UIDs      []string  `json:"uids"`
	CreatedAt time.Time `json:"createdAt"`
	CreatedBy string    `json:"createdBy"`
	UpdatedAt time.Time `json:"updatedAt"`
	// MergedInto: "" = registro vivo; senão, ID da Pessoa canônica que absorveu
	// este registro (tombstone). Sem backfill — ausente no doc = zero value.
	MergedInto string `json:"mergedInto"`
	// MergedAt é nil quando o registro está vivo.
	MergedAt *time.Time `json:"mergedAt"`
	// Roles são os papéis de acesso da pessoa (P5). Nasce {}. NÃO serializado:
	// GET /pessoas é aberto a atendimento/membros/almoco (BR-ACL-018) e vazaria
	// quem é admin. Quem precisa dos papéis lê PessoaUsuario (admin, gate gestao).
	Roles map[string]string `json:"-"`
}

// Principal é a identidade resolvida do chamador autenticado: o login (UID) e a
// Pessoa canônica a que ele está vinculado, com o mapa de papéis DA PESSOA.
// Substitui o par (actorUID, callerRoles) em toda assinatura de service — a
// autoria de registros e audit passa a apontar PessoaID, não UID.
type Principal struct {
	UID      string
	PessoaID string
	Nome     string
	Roles    map[string]string
}

// Empty devolve true quando o Principal não resolveu a nenhuma Pessoa (pessoaId
// ausente ou órfão) — caso em que RequirePrincipal nega o acesso.
func (p Principal) Empty() bool {
	return p.PessoaID == ""
}

// CreatePessoaPayload é o corpo de POST /pessoas.
// uids não é aceito no payload desta fatia (nasce []).
type CreatePessoaPayload struct {
	Name      string   `json:"name"`
	Contact   *string  `json:"contact"`
	Nicknames []string `json:"nicknames"`
}

// UpdatePessoaPayload é o corpo de PATCH /pessoas/{pessoaId} (P9).
// json.RawMessage por campo (AD-003) para distinguir os TRÊS estados que
// *string não distingue: ausente (no-op), null explícito (limpar) e valor.
//   - name: ausente = no-op; null = 400 (nome é obrigatório); "valor" = seta + recalcula nameFold
//   - contact: ausente = no-op; null = limpa contact E phoneKey; "valor" = seta + recalcula phoneKey
//
// Nenhum outro campo tem caminho de escrita nesta fatia — nicknames, uids,
// roles, createdAt/createdBy e os campos de tombstone ficam fora. Chave
// desconhecida no corpo é ignorada pelo encoding/json, comportamento já
// aceito nos outros PATCH do repo (membros, atendimento, admin).
type UpdatePessoaPayload struct {
	Name    json.RawMessage `json:"name"`
	Contact json.RawMessage `json:"contact"`
}

// ResultadoPreenchimento é o desfecho de PreencherContatoSeVazio — conjunto
// fechado (Architect.md §D11). Nenhum dos três é erro: JaTinhaContato e
// Tombstone são desfechos esperados que o importador conta no relatório
// (contatosNaoPreenchidos), nunca abortam a carga.
type ResultadoPreenchimento string

const (
	// Preenchido: contact estava vazio e foi gravado, com audit no mesmo commit.
	Preenchido ResultadoPreenchimento = "preenchido"
	// JaTinhaContato: contact já não estava vazio — nada foi escrito.
	JaTinhaContato ResultadoPreenchimento = "ja-tinha-contato"
	// Tombstone: o id aponta para uma Pessoa mesclada — nada foi escrito.
	Tombstone ResultadoPreenchimento = "tombstone"
)

// PessoaDetail é a resposta de GET/PATCH /pessoas/{pessoaId}: a Pessoa mais o
// sinal de redirecionamento da cadeia de mesclagem.
//
// *Pessoa é EMBUTIDO de propósito — os campos inlinam no JSON, e com isso
// Roles continua `json:"-"` (types.go:56) e não vaza. Isso importa porque o
// gate destas rotas é o requireCatalogo, amplo (atendimento OU membros OU
// almoco OU gestao): expor papéis aqui diria a qualquer voluntária quem é
// admin. Quem precisa de papéis lê pela superfície do admin, gate de gestao.
type PessoaDetail struct {
	*Pessoa
	// RedirectedFrom é "" na leitura direta. Preenchido com o id PEDIDO quando
	// ele era tombstone e a cadeia resolveu para outra Pessoa — a tela precisa
	// dizer "essa pessoa foi mesclada", não trocar o registro em silêncio.
	RedirectedFrom string `json:"redirectedFrom"`
}
