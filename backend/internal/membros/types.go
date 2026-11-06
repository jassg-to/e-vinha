package membros

import (
	"encoding/json"
	"fmt"
	"time"
)

// Collection é o nome da coleção Firestore do módulo Membros.
const Collection = "membros"

// HTTPError carrega um status HTTP junto da mensagem de erro (pt-BR).
// Cópia local do padrão handler/service/types (mesmo precedente de duplicação
// entre módulos: atendimento.HTTPError, pessoas.HTTPError).
type HTTPError struct {
	Code    int
	Message string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("%d: %s", e.Code, e.Message)
}

// Renovacao registra o fato de uma renovação anual — nunca valor/forma de
// pagamento (BR-MBR-003). Embutida no doc do Membro (Architect decisão 2).
type Renovacao struct {
	Ano           int    `json:"ano"`
	Data          string `json:"data"` // ISO YYYY-MM-DD
	RegistradaPor string `json:"registradaPor"`
}

// Membro representa o documento membros/{autoId} no Firestore (camelCase no
// wire). Identidade OPERACIONAL (nome, contato de WhatsApp, apelidos) NÃO é
// espelhada aqui — vive só na Pessoa vinculada (Architect decisão 3); este
// doc guarda apenas dado de domínio do módulo.
//
// Telefone É espelhado aqui, e de propósito (feature contato-whatsapp-pessoa,
// D4): não é a identidade operacional acima — é o telefone REAL de filiação/
// registro ONCA, dado de Membros que nasce restrito a secretario (BR-MBR-009,
// mesma mecânica de Endereco), sem relação com o que a Pessoa expõe no
// WhatsApp. Sem fallback para Pessoa.Contact quando vazio: "" é "não
// informado", nunca herdado por baixo (Analyst.md — o fallback recriaria o
// vazamento que a restrição evita).
type Membro struct {
	ID             string      `json:"id"`
	PessoaID       string      `json:"pessoaId"`
	Endereco       string      `json:"endereco"` // "" = não informado. Campo restrito (só secretario na resposta).
	Telefone       string      `json:"telefone"` // "" = não informado. Campo restrito (só secretario na resposta). Sem fallback para o contato da Pessoa.
	DataRegistro   string      `json:"dataRegistro"`
	Renovacoes     []Renovacao `json:"renovacoes"`
	AutorizaImagem bool        `json:"autorizaImagem"`
	CreatedAt      time.Time   `json:"createdAt"`
	CreatedBy      string      `json:"createdBy"`
	UpdatedAt      time.Time   `json:"updatedAt"`
}

// MembroView é o shape exposto pela API — filtrado por papel (BR-MBR-009).
// contact é incondicional (contato da Pessoa, operacional, P8); endereco/
// telefone são *string com omitempty: nil quando o caller é voluntario,
// preenchidos quando secretario (Architect decisão 5). Uniforme em todos os
// caminhos de resposta (list, get, create, renovação). Contact vs Telefone é
// o par que D1 nomeou de propósito para não confundir: contato aberto da
// Pessoa (qualquer papel vê) × telefone restrito de filiação (só secretario).
type MembroView struct {
	ID             string      `json:"id"`
	PessoaID       string      `json:"pessoaId"`
	Name           string      `json:"name"`
	Nicknames      []string    `json:"nicknames"`
	Contact        *string     `json:"contact,omitempty"`
	Endereco       *string     `json:"endereco,omitempty"`
	Telefone       *string     `json:"telefone,omitempty"`
	DataRegistro   string      `json:"dataRegistro"`
	Renovacoes     []Renovacao `json:"renovacoes"`
	EmDia          bool        `json:"emDia"`
	AutorizaImagem bool        `json:"autorizaImagem"`
	CreatedAt      time.Time   `json:"createdAt"`
	CreatedBy      string      `json:"createdBy"`
	UpdatedAt      time.Time   `json:"updatedAt"`
}

// CreateMembroPayload é o corpo de POST /membros. Telefone é aceito de
// qualquer papel com roles.membros (BR-MBR-007 já estabelece essa assimetria
// para Endereco: o voluntario cadastra preenchendo todos os campos e depois
// não os vê de volta — não é exceção nova, é o mesmo padrão estendido).
type CreateMembroPayload struct {
	PessoaID       string  `json:"pessoaId"`
	Endereco       *string `json:"endereco"`
	Telefone       *string `json:"telefone"`
	DataRegistro   *string `json:"dataRegistro"`
	AutorizaImagem *bool   `json:"autorizaImagem"`
}

// RenovacaoPayload é o corpo de POST /membros/{id}/renovacoes.
type RenovacaoPayload struct {
	Ano  int     `json:"ano"`
	Data *string `json:"data"`
}

// UpdateMembroPayload é o corpo de PATCH /membros/{id}. Atualização parcial;
// campos ausentes = no-op. pessoaId, dataRegistro e renovacoes não são
// editáveis por PATCH (Architect: vínculo e registro imutáveis nesta fatia).
//
// endereco/telefone usam json.RawMessage (AD-003) para distinguir ausente
// (no-op) de null explícito (limpa o campo, vira ""). Escrita restrita a
// secretario, mesma porta de Endereco (requireSecretario).
type UpdateMembroPayload struct {
	Endereco       json.RawMessage `json:"endereco"`
	Telefone       json.RawMessage `json:"telefone"`
	AutorizaImagem *bool           `json:"autorizaImagem"`
}
