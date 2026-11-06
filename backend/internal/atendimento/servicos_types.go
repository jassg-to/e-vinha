package atendimento

import "time"

// CollectionServicos e CollectionInscricoes são os nomes das coleções
// Firestore novas desta mordida (af-servicos-mensais). Exportadas pelo mesmo
// motivo de Collection/CollectionPrescricoes/CollectionPasses: pessoasmerge
// importa atendimento numa via só e precisa nomear as coleções ao
// re-apontar pessoaId, sem ciclo de import (Architect.md §A2/A11).
const (
	CollectionServicos   = "servicosMensais"
	CollectionInscricoes = "inscricoesServicoMensal"
)

// Tipos de serviço mensal — conjunto fechado, MINÚSCULO e sem acento (A3):
// o valor entra no id determinístico do documento (`{tipo}_{periodo}`), e
// maiúsculo tornaria o id sensível a caixa e quebraria o cálculo que o
// picker faz sem consultar o Firestore.
const (
	TipoIrradiacao = "irradiacao"
	TipoAED        = "aed"
)

// tiposValidos é o set de tipos aceitos — mesmo idioma de validStatus/validSlots.
var tiposValidos = map[string]bool{
	TipoIrradiacao: true,
	TipoAED:        true,
}

// Capacidade padrão do mês auto-criado (SVC-006) quando nenhum mês real do
// mesmo tipo existe ainda.
const (
	capacidadePadraoIrradiacao = 3
	capacidadePadraoAED        = 2
)

// entityType do audit — constantes, não literais (R1-W5). As duas aparecem
// nos QUATRO caminhos de escrita (criar mês, ajustar capacidade, inscrever,
// cancelar), espalhados por dois arquivos de service; divergir de letra
// entre eles cria discriminador quebrado na tela de auditoria sem nada
// quebrar no build. Mesmo motivo de entityTypePrescricao/entityTypePasse
// (passes_types.go, af-passes-prescricoes).
const (
	entityTypeServicoMensal = "servicoMensal"
	entityTypeInscricao     = "inscricaoServicoMensal"
)

// MsgInscricaoVinculada é a mensagem ÚNICA do gancho BR-AF-AGD-009 (A9) —
// devolvida tanto quando o PATCH tenta tirar o agendamento de `realizado`
// quanto quando tenta trocar/remover o voluntário efetivo, havendo inscrição
// viva vinculada. Constante EXPORTADA porque o teste de integração (Go) e o
// e2e/Vitest do frontend ancoram nela — mesma disciplina de
// MsgPessoaDuplicadaNoEvento (P10, almoco).
const MsgInscricaoVinculada = "existe inscrição em serviço mensal vinculada a este atendimento — cancele a(s) inscrição(ões) antes de continuar"

// ServicoMensal representa o documento servicosMensais/{tipo}_{periodo} — id
// DETERMINÍSTICO (A3): a unicidade de (tipo, periodo) é o próprio path do
// documento, não uma regra checada à parte. tipo/periodo continuam também
// como campos do documento — o id é conveniência de escrita e trava de
// unicidade, não desculpa para o documento não se descrever sozinho.
//
// Inscritos/Lotado/Excedido são DERIVADOS na resposta (A5: inscritos =
// capacidade − vagasRestantes) — nunca persistidos, nunca lidos por
// snapToServicoMensal.
type ServicoMensal struct {
	ID      string `json:"id"`
	Tipo    string `json:"tipo"`
	Periodo string `json:"periodo"` // YYYY-MM, zero-padded (ordenação lexicográfica = cronológica)
	// Capacidade é sempre > 0.
	Capacidade int `json:"capacidade"`
	// VagasRestantes pode ser NEGATIVO em Irradiação (soft cap, SVC-002);
	// nunca negativo em AED (hard cap, SVC-003).
	VagasRestantes int       `json:"vagasRestantes"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
	// CreatedBy é pr.PessoaID (AD-041), nunca uid de login.
	CreatedBy string `json:"createdBy"`
	// CriadoAutomaticamente é true quando o mês nasceu de uma inscrição
	// (SVC-005) — não é regra de negócio, é rastro para a auditoria e para
	// responder "de onde veio este mês com esta capacidade?".
	CriadoAutomaticamente bool `json:"criadoAutomaticamente"`

	// --- DERIVADOS, nunca persistidos ---
	Inscritos int  `json:"inscritos"`
	Lotado    bool `json:"lotado"`   // só true para AED (vagasRestantes <= 0)
	Excedido  bool `json:"excedido"` // só true para Irradiação (vagasRestantes < 0)
}

// ServicoMensalCelula é o item do picker de encaminhamento e da tela de
// administração — pode ou não ter documento por trás.
//
// ID é "" quando Virtual == true: não há documento (R1-W3). Os derivados
// (Inscritos/Lotado/Excedido) são calculados no BACKEND, nunca em
// TypeScript — são regra de negócio (SVC-002/003), e duplicá-los no
// frontend é como uma política de limite passa a divergir entre as duas
// pontas sem nada ficar vermelho.
type ServicoMensalCelula struct {
	ID             string `json:"id"`
	Tipo           string `json:"tipo"`
	Periodo        string `json:"periodo"`
	Capacidade     int    `json:"capacidade"`
	VagasRestantes int    `json:"vagasRestantes"`
	Inscritos      int    `json:"inscritos"`
	Virtual        bool   `json:"virtual"`
	Lotado         bool   `json:"lotado"`
	Excedido       bool   `json:"excedido"`
}

// PeriodoJanela agrupa as duas células (Irradiação + AED) de um mesmo
// período — o picker único de SVC-011, os dois tipos lado a lado.
type PeriodoJanela struct {
	Periodo string                `json:"periodo"`
	Celulas []ServicoMensalCelula `json:"celulas"`
}

// JanelaServicosMensais é o corpo de GET /atendimento/servicos-mensais.
type JanelaServicosMensais struct {
	Periodos []PeriodoJanela `json:"periodos"`
}

// InscricaoServicoMensal representa o documento
// inscricoesServicoMensal/{autoId} — id AUTOMÁTICO, não determinístico
// (diferente de ServicoMensal): pessoaId MUDA quando a mesclagem re-aponta,
// e um id que codificasse a chave de unicidade ficaria mentindo depois da
// primeira mesclagem.
//
// Nunca persistidos: nome, telefone (join vivo com o catálogo, Q1).
type InscricaoServicoMensal struct {
	ID              string `json:"id"`
	ServicoMensalID string `json:"servicoMensalId"`
	// Tipo/Periodo são DENORMALIZADOS (A6) — imutáveis por regra: mudar tipo
	// ou período de um ServicoMensal existente é não-objetivo declarado, e o
	// id determinístico do mês os congela de qualquer forma.
	Tipo    string `json:"tipo"`
	Periodo string `json:"periodo"`
	// PessoaID é herdado do agendamento de origem, JÁ RESOLVIDO PARA A
	// CANÔNICA (A6b) — nunca o valor cru do agendamento, que pode ser
	// tombstone. Re-apontado pela mesclagem (A10).
	PessoaID string `json:"pessoaId"`
	// AppointmentID é sempre preenchido nesta mordida (Q5) — nome fixado em
	// A2 (R1-B1): uma consulta Where("appointmentId", ...) contra um
	// documento gravado com o nome errado (a grafia com "agendamento" em vez
	// de "appointment") devolve vazio, sem erro, e o gancho AGD-009 nunca
	// dispara.
	AppointmentID string    `json:"appointmentId"`
	CreatedAt     time.Time `json:"createdAt"`
	// CreatedBy é pr.PessoaID — é o voluntário efetivo, por SVC-009.
	CreatedBy string `json:"createdBy"`
	// UpdatedAt NÃO É CAMPO MORTO — NÃO REMOVER (R1-B2). A inscrição nunca é
	// editada in-place (não há edição de inscrição — não-objetivo
	// declarado), mas pessoasmerge/service.go acrescenta
	// firestore.Update{Path: "updatedAt", ...} a TODO documento re-apontado
	// por uma classe UNIFORME de classesUniformes — sem o campo declarado
	// aqui, o tx.Update cria um campo fantasma que nenhuma leitura enxerga,
	// e a quebra só aparece meses depois na varredura de reconciliação, sem
	// nada vermelho. Mesma nota "NÃO REMOVER" de Passe.UpdatedAt
	// (passes_types.go). Nasce igual a CreatedAt; só a mesclagem o move.
	UpdatedAt time.Time `json:"updatedAt"`
}

// InscricaoView é a forma de LEITURA da inscrição — Nome/Contact são JOIN
// VIVO com pessoas/{pessoaId} no momento da resposta (Q1), nunca lidos do
// documento da inscrição, que não os tem. Contact é o contato da Pessoa
// (telefone ou username de WhatsApp) — renomeado junto do resto do wire
// (D1, contato-whatsapp-pessoa, R2-W2): antes desta feature o campo já era
// pt-BR ("telefone") e escapava do rename mecânico por não conter "phone".
type InscricaoView struct {
	ID              string    `json:"id"`
	ServicoMensalID string    `json:"servicoMensalId"`
	Tipo            string    `json:"tipo"`
	Periodo         string    `json:"periodo"`
	PessoaID        string    `json:"pessoaId"`
	Nome            string    `json:"nome"`
	Contact         string    `json:"contact"`
	AppointmentID   string    `json:"appointmentId"`
	CreatedAt       time.Time `json:"createdAt"`
	CreatedBy       string    `json:"createdBy"`
}

// CreateServicoMensalPayload é o corpo de POST /atendimento/servicos-mensais
// (criação manual, SVC-015/016).
type CreateServicoMensalPayload struct {
	Tipo       string `json:"tipo"`
	Periodo    string `json:"periodo"`
	Capacidade int    `json:"capacidade"`
}

// PatchServicoMensalPayload é o corpo de PATCH
// /atendimento/servicos-mensais/{id} — só a capacidade é ajustável (SVC-014,
// não-objetivo: tipo/período de um mês existente não mudam).
type PatchServicoMensalPayload struct {
	Capacidade int `json:"capacidade"`
}

// CreateInscricaoPayload é o corpo de POST /atendimento/inscricoes. A
// inscrição é criada por (Tipo, Periodo), NUNCA por servicoMensalId (A3/
// §Contrato de API "A inscrição é criada por (tipo, periodo)") — é o que
// torna o mês virtual implementável sem o cliente decidir entre "inscrever"
// e "criar mês e inscrever".
type CreateInscricaoPayload struct {
	AppointmentID string `json:"appointmentId"`
	Tipo          string `json:"tipo"`
	Periodo       string `json:"periodo"`
}
