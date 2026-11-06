package atendimento

import (
	"encoding/json"
	"fmt"
	"time"
)

// HTTPError carrega um status HTTP junto da mensagem de erro (pt-BR).
type HTTPError struct {
	Code    int
	Message string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("%d: %s", e.Code, e.Message)
}

// Collection é o nome da coleção Firestore de agendamentos. Exportada para
// pessoasmerge referenciá-la ao re-apontar pessoaId (import uma via, sem ciclo).
const Collection = "agendamentos"

// Slots fixos de sessão regular (quarta-feira) — BR-AF-AGD-002.
const (
	Slot1810 = "18:10"
	Slot1835 = "18:35"
	Slot1900 = "19:00"
	Slot1930 = "19:30"
)

// validSlots é o set de slots aceitos para agendamento regular.
var validSlots = map[string]bool{
	Slot1810: true,
	Slot1835: true,
	Slot1900: true,
	Slot1930: true,
}

// Status possíveis de um agendamento — BR-AF-AGD-007. Transições livres (BR-AF-AGD-008).
const (
	StatusAgendado   = "agendado"
	StatusConfirmado = "confirmado"
	StatusWalkin     = "walk-in"
	StatusRealizado  = "realizado"
	StatusCancelado  = "cancelado"
	StatusRemarcado  = "remarcado"
	StatusNoShow     = "no-show"
)

// validStatus é o set de status aceitos.
var validStatus = map[string]bool{
	StatusAgendado:   true,
	StatusConfirmado: true,
	StatusWalkin:     true,
	StatusRealizado:  true,
	StatusCancelado:  true,
	StatusRemarcado:  true,
	StatusNoShow:     true,
}

// Agendamento representa o documento agendamentos/{autoId} no Firestore (camelCase no wire).
//
// ARMADILHA DESTE ARQUIVO: nem todo campo do struct é persistido. Só os que
// aparecem em agendamentoData() vão para o documento. Name/Contact (P7) e, desde
// a #8b, PlannedVolunteerName/ActualVolunteerName/Locked são DERIVADOS —
// preenchidos no momento da resposta por join com pessoas/{id} (nomes) ou por
// cálculo puro sobre date/isEmergency/actualVolunteerPessoaId (locked). Nunca
// gravar nenhum deles: o nome do voluntário é join vivo, não snapshot, para
// herdar as correções do catálogo de Pessoas (P9) — Architect.md §Abordagem 3.
type Agendamento struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`    // DERIVADO: join com pessoas/{pessoaId} na leitura
	Contact   string    `json:"contact"` // DERIVADO: join com pessoas/{pessoaId} na leitura
	Date      string    `json:"date"`    // ISO YYYY-MM-DD
	Slot      string    `json:"slot"`    // "" para walk-in e para emergencial; senão um dos 4 fixos
	Status    string    `json:"status"`
	Notes     string    `json:"notes"`    // "" = vazio
	PessoaID  string    `json:"pessoaId"` // "" = sem vínculo; referência à Pessoa do catálogo (catalogo-pessoas)
	CreatedAt time.Time `json:"createdAt"`
	CreatedBy string    `json:"createdBy"`
	UpdatedAt time.Time `json:"updatedAt"`

	// --- #8b: emergencial + voluntários (PERSISTIDOS) ---

	// IsEmergency marca o atendimento emergencial (BR-AF-AGD-005): qualquer
	// data, nunca com slot, nasce realizado, fora da capacidade de slot.
	// Imutável pós-criação — não existe no payload de PATCH.
	IsEmergency bool `json:"isEmergency"`
	// PlannedVolunteerPessoaID referencia pessoas/{id} com roles.atendimento ==
	// "atendente" (BR-AF-AGD-011). "" = sem preferência. Sem efeito de trava.
	// Ciclo de vida da referência (F2, catalogo-pessoas-consistencia): quando a
	// Pessoa apontada é absorvida numa mesclagem, o campo é RE-APONTADO pela
	// própria mesclagem (pessoasmerge, classe uniforme da tabela) e também
	// CURADO de carona por UpdateAgendamento sempre que o documento é
	// regravado por outro motivo e o campo não é o tocado pelo patch (A4). As
	// duas vias convergem para o mesmo estado: nunca fica preso num registro
	// morto.
	PlannedVolunteerPessoaID string `json:"plannedVolunteerPessoaId"`
	// ActualVolunteerPessoaID referencia pessoas/{id} com roles.atendimento ==
	// "atendente" (BR-AF-AGD-012). "" = sem voluntário efetivo. Só existe com
	// status == realizado; é a origem da trava (BR-AF-AGD-013). Mesmo ciclo de
	// vida do PlannedVolunteerPessoaID acima (F2, A4): a titularidade da trava
	// (gate em UpdateAgendamento) compara contra o id CANÔNICO — uma atendente
	// cujo registro foi absorvido continua sendo a mesma pessoa e continua
	// destravando o próprio atendimento, mesmo antes de a cura ou a mesclagem
	// re-apontarem o campo persistido.
	ActualVolunteerPessoaID string `json:"actualVolunteerPessoaId"`

	// --- #8b: DERIVADOS, nunca persistidos ---

	// PlannedVolunteerName/ActualVolunteerName vêm do join com pessoas/{id} no
	// momento da resposta, como Name/Contact desde a P7. Tombstone/inexistente
	// cai no mesmo orfaoPlaceholder.
	PlannedVolunteerName string `json:"plannedVolunteerName"`
	ActualVolunteerName  string `json:"actualVolunteerName"`
	// Locked é calculado por IsLockedAt() sobre o documento corrente. A UI o usa
	// só para ocultar ações (defesa em profundidade); a API é a autoridade.
	Locked bool `json:"locked"`
}

// Atendente é o item da lista de GET /atendimento/atendentes — as Pessoas com
// roles.atendimento == "atendente", para os pickers de voluntário.
type Atendente struct {
	PessoaID string `json:"pessoaId"`
	Nome     string `json:"nome"`
}

// CreateAgendamentoPayload é o corpo de POST /atendimento/agendamentos.
type CreateAgendamentoPayload struct {
	Date   string  `json:"date"`
	Slot   *string `json:"slot"`
	Walkin bool    `json:"walkin"`
	Notes  *string `json:"notes"`
	// PessoaID obrigatório: valida a existência da Pessoa no catálogo e grava
	// o vínculo (catalogo-pessoas). Todo agendamento nasce vinculado.
	// Vale também para o emergencial — não há exceção (P7).
	PessoaID string `json:"pessoaId"`
	// Emergency espelha o nome de `walkin` (payload), enquanto o documento e a
	// resposta usam `isEmergency` — assimetria deliberada, Architect.md §Risco 8.
	// Mutuamente exclusivo com Walkin.
	Emergency bool `json:"emergency"`
	// PlannedVolunteerPessoaID é aceito em qualquer criação. nil = ausente.
	PlannedVolunteerPessoaID *string `json:"plannedVolunteerPessoaId"`
	// ActualVolunteerPessoaID só é aceito com Emergency=true (é o único ramo que
	// nasce status=realizado); em criação regular/walk-in → 400. nil = ausente.
	ActualVolunteerPessoaID *string `json:"actualVolunteerPessoaId"`
}

// UpdateAgendamentoPayload é o corpo de PATCH /atendimento/agendamentos/{id}.
// Atualização parcial; campos ausentes = no-op.
//
// slot/notes usam json.RawMessage (AD-003) para distinguir ausente (no-op)
// de null explícito (limpa o campo) — necessário porque o caminho regular→walk-in
// precisa zerar slot, e a recepção precisa apagar observação.
// date/status usam *string: ausente=no-op; não há caso de "apagar" data/status.
//
// Os dois campos de voluntário usam RawMessage pelo mesmo motivo: limpar o
// voluntário (null) precisa ser distinguível de não mexer nele (ausente) —
// e a distinção é semântica, não cosmética: sair de `realizado` com o campo
// AUSENTE auto-limpa actualVolunteerPessoaId, enquanto setá-lo explicitamente
// no mesmo patch é 400 (Architect.md §Regras do PATCH 3).
//
// isEmergency não aparece aqui de propósito: é imutável pós-criação.
type UpdateAgendamentoPayload struct {
	Slot                     json.RawMessage `json:"slot"`
	Date                     *string         `json:"date"`
	Status                   *string         `json:"status"`
	Notes                    json.RawMessage `json:"notes"`
	PlannedVolunteerPessoaID json.RawMessage `json:"plannedVolunteerPessoaId"`
	ActualVolunteerPessoaID  json.RawMessage `json:"actualVolunteerPessoaId"`
	// PessoaID (P10): a EXCEÇÃO entre os RawMessage deste struct — ausente=no-op
	// (troca de Pessoa), mas null/"" NÃO limpa. pessoaId é obrigatório desde a P7
	// (todo agendamento nasce vinculado), então remover o vínculo aqui é 400
	// "pessoa é obrigatória", nunca uma limpeza silenciosa. "<id>" resolve a
	// cadeia de mesclagem e grava a canônica, nunca o tombstone.
	PessoaID json.RawMessage `json:"pessoaId"`
}
