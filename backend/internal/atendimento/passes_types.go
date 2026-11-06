package atendimento

import "time"

// CollectionPrescricoes e CollectionPasses são os nomes das coleções Firestore
// novas desta mordida (af-passes-prescricoes). Exportadas pelo mesmo motivo de
// Collection (agendamentos, types.go): pessoasmerge importa atendimento numa
// via só e precisa nomear as coleções ao re-apontar pessoaId (Architect.md §A2).
const (
	CollectionPrescricoes = "prescricoes"
	CollectionPasses      = "passes"
)

// Status de PrescricaoPasse — grafia FEMININA ("concluida", não "concluido"),
// concordando com "prescrição", como as BRs PSS-007/009/012/014 escrevem.
// design.md tinha "concluido" num bloco de modelo; é ele que se alinha, não
// o contrário (Analyst.md §Questões resolvidas).
const (
	PrescricaoStatusAtivo     = "ativo"
	PrescricaoStatusConcluida = "concluida"
	PrescricaoStatusCancelado = "cancelado"
)

// entityType do audit para as duas entidades novas — hoje o pacote só usa
// "agendamento" (literal, sem constante); estas duas ganham constante porque
// aparecem em quatro services diferentes (prescricao/passe) e divergir de
// letra criaria discriminador quebrado na tela de auditoria.
const (
	entityTypePrescricao = "prescricao"
	entityTypePasse      = "passe"
)

// Prescricao representa o documento prescricoes/{autoId} — série de passes
// prescrita a uma Pessoa a partir de um agendamento realizado (PSS-004/006).
//
// NÃO PERSISTIDOS (join vivo no momento da resposta, nunca snapshot):
// Name, Contact (join com pessoas/{pessoaId}) e PrescritoPorNome (join com
// pessoas/{createdBy}) — mesmo idioma de Agendamento.Name/Contact desde a P7 e
// dos *VolunteerName desde a #8b. O documento nunca grava identidade.
//
// MergedInto/MergedAt (A9, R2-BB): existem para o ramo de CONSOLIDAÇÃO da
// mesclagem — quando duas Pessoas com série ATIVA cada são mescladas, as duas
// séries viram uma só e a absorvida ganha MergedInto (id da série
// sobrevivente) + MergedAt, sem ser apagada (AD-041 D6: autoria é histórica,
// nada é reescrito). Mesmos nomes e semântica de Pessoa.MergedInto/MergedAt.
//
// ARMADILHA: filtrar por Status NÃO substitui filtrar MergedInto == "" — uma
// série absorvida mantém o status que tinha (normalmente "ativo", que é
// justamente o caso que dispara a consolidação). Toda consulta de "a série
// ativa desta pessoa" (RegistrarPasse, ExcluirPasse, fonte 2 do checkin) tem
// de filtrar as duas condições. O histórico (Historico) é a exceção
// deliberada: mostra também a absorvida, sinalizada.
type Prescricao struct {
	ID              string `json:"id"`
	AppointmentID   string `json:"appointmentId"`  // agendamento de origem; sempre preenchido (PSS-004)
	PessoaID        string `json:"pessoaId"`       // obrigatório, canônico — classe de referência da mesclagem
	Name            string `json:"name"`           // DERIVADO: join com pessoas/{pessoaId}
	Contact         string `json:"contact"`        // DERIVADO: join com pessoas/{pessoaId}
	TotalPrescrito  int    `json:"totalPrescrito"` // ≥ 1, imutável (não-objetivo: sem edição)
	PassesRecebidos int    `json:"passesRecebidos"`
	// UltimoPasseEm é "" (nenhum passe) ou "YYYY-MM-DD" — a DATA DA SESSÃO do
	// último passe vinculado, não o instante da escrita (A4, divergência
	// deliberada de BR-AF-PSS-012, que fala em "timestamp atual"; design.md
	// tipa timestamp). Um passe retroativo (PSS-011 aceita até 15 dias no
	// passado) tem de contar a partir da data em que a pessoa de fato
	// compareceu, não do dia em que alguém digitou o registro — senão a
	// janela de 28 dias (PSS-003) mediria comparecimento errado. CreatedAt
	// continua sendo o instante real da escrita, para auditoria — os dois
	// campos respondem perguntas diferentes.
	UltimoPasseEm string `json:"ultimoPasseEm"`
	Status        string `json:"status"` // ativo | concluida | cancelado
	// MergedInto/MergedAt: ver comentário do tipo acima (A9/R2-BB).
	MergedInto string     `json:"mergedInto"`
	MergedAt   *time.Time `json:"mergedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
	CreatedBy  string     `json:"createdBy"` // pr.PessoaID de quem prescreveu (AD-041) — é também "prescrito por" (A5)
	// PrescritoPorNome é DERIVADO: join com pessoas/{createdBy} no momento da
	// resposta. Não existe campo separado de "prescrito por" — CreatedBy já
	// identifica quem prescreveu por construção (PSS-004), e autoria não é
	// re-apontada pela mesclagem (AD-041 D6): este join usa createdBy tal
	// como gravado, podendo apontar para um registro absorvido — o nome
	// exibido reflete a Pessoa histórica, não a canônica (A5).
	PrescritoPorNome string    `json:"prescritoPorNome"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

// Passe representa o documento passes/{autoId} — uma ocorrência individual de
// passe numa data de sessão, avulsa ou vinculada a uma prescrição.
//
// NÃO PERSISTIDOS: Name, Contact (join com pessoas/{pessoaId}, mesma disciplina
// de Prescricao acima).
type Passe struct {
	ID       string `json:"id"`
	PessoaID string `json:"pessoaId"` // obrigatório, canônico — classe de referência da mesclagem
	Name     string `json:"name"`     // DERIVADO
	Contact  string `json:"contact"`  // DERIVADO
	// SessionDate é "YYYY-MM-DD" da sessão em que o passe foi recebido —
	// janela [hoje-15d, hoje] validada na escrita (PSS-011), mesma janela do
	// walk-in (BR-AF-AGD-004).
	SessionDate   string    `json:"sessionDate"`
	PrescricaoID  string    `json:"prescricaoId"`  // "" = avulso
	AppointmentID string    `json:"appointmentId"` // "" = nenhum; usado pela exclusão cruzada da fonte 3 (PSS-001)
	CreatedAt     time.Time `json:"createdAt"`
	CreatedBy     string    `json:"createdBy"`
	// UpdatedAt: um Passe nunca é editado in-place — existe só para o
	// documento caber na família UNIFORME da tabela de descritores do
	// pessoasmerge (A9/R8), que carimba updatedAt ao re-apontar pessoaId. Foi
	// a AUSÊNCIA de updatedAt que tirou `logins` do descritor na spec paralela
	// (R2-W2 dela) — aqui o campo nasce igual a CreatedAt e só a mesclagem o
	// move. NÃO REMOVER por parecer campo morto: sem esta nota é exatamente o
	// tipo de campo que alguém "limpa" numa passada de refactor, e a quebra só
	// aparece meses depois na varredura de reconciliação, sem nada vermelho.
	UpdatedAt time.Time `json:"updatedAt"`
}

// CheckinItem é uma entrada da lista de check-in unificada (GET /checkin) —
// discriminador Tipo + bloco de identidade comum + payload do tipo. Campos de
// tipo não-aplicável saem nil (Architect.md §Contrato de API).
type CheckinItem struct {
	Tipo     string `json:"tipo"` // "agendamento" | "prescricao" | "passeAvulso"
	PessoaID string `json:"pessoaId"`
	Name     string `json:"name"`    // identidade resolvida por join; placeholder se órfã
	Contact  string `json:"contact"` // identidade resolvida por join
	// RecebeuPasseHoje: a pessoa tem algum passe com sessionDate == data da
	// lista — derivado sobre as três fontes (Analyst.md, decisão do bônus).
	RecebeuPasseHoje bool `json:"recebeuPasseHoje"`
	// PasseHojeID é "" se RecebeuPasseHoje == false; senão o id do passe do
	// dia (alvo do "desfazer"). Com dois passes do dia para a mesma pessoa,
	// usa o mais recente por CreatedAt (R1-W1) — duplicata fica visível só no
	// histórico.
	PasseHojeID string       `json:"passeHojeId"`
	Agendamento *Agendamento `json:"agendamento,omitempty"` // preenchido só em tipo="agendamento"
	Prescricao  *Prescricao  `json:"prescricao,omitempty"`  // preenchido só em tipo="prescricao"
	Passe       *Passe       `json:"passe,omitempty"`       // preenchido só em tipo="passeAvulso"
}

// ContextoPrescricao alimenta o formulário de prescrição ANTES do submit
// (GET /prescricoes/contexto), para que os dois avisos de BR sejam possíveis
// sem inventar semântica de 409: PrescricaoAtiva preenchida avisa que ela
// será concluída ao prescrever (PSS-007, jornada J03); PasseAvulsoHoje
// preenchido oferece a vinculação (PSS-015/016).
//
// Nome de tipo distinto do método de service que a monta (ContextoParaPrescrever,
// não ContextoPrescricao) — R1-B3, os dois vivem no mesmo pacote e disputam o
// mesmo namespace.
type ContextoPrescricao struct {
	PessoaID        string      `json:"pessoaId"`
	Name            string      `json:"name"`
	Contact         string      `json:"contact"`
	PodePrescrever  bool        `json:"podePrescrever"`
	Motivo          string      `json:"motivo"` // "" quando PodePrescrever == true
	PrescricaoAtiva *Prescricao `json:"prescricaoAtiva"`
	PasseAvulsoHoje *Passe      `json:"passeAvulsoHoje"`
}

// ResultadoExclusaoPasse é o corpo de DELETE /passes/{id} — 200 com corpo, não
// 204 (R1-B4): quando a reversão de PSS-014 é SUPRIMIDA pela precedência de
// PSS-007 (A8 — já existe outra série ativa), Motivo explica por que a série
// não voltou a "ativo". Sem este canal a operadora veria a exclusão "não
// funcionar" e concluiria erro do sistema.
type ResultadoExclusaoPasse struct {
	PrescricaoID       string `json:"prescricaoId"`       // "" se o passe excluído era avulso
	RevertidaParaAtiva bool   `json:"revertidaParaAtiva"` // true só quando a exclusão reverteu concluida→ativo
	Motivo             string `json:"motivo"`             // preenchido só quando a reversão foi SUPRIMIDA
}

// HistoricoPessoa é o corpo de GET /historico/{pessoaId} — leitura completa,
// SEM janela de 28 dias e SEM filtro de status/mergedInto: é o único lugar do
// sistema onde uma prescrição oculta pela janela ou uma série absorvida pela
// consolidação da mesclagem aparecem (R2-BB).
type HistoricoPessoa struct {
	PessoaID    string        `json:"pessoaId"`
	Name        string        `json:"name"`
	Contact     string        `json:"contact"`
	Prescricoes []*Prescricao `json:"prescricoes"` // mais recente primeiro
	Passes      []*Passe      `json:"passes"`      // mais recente primeiro
}

// CreatePrescricaoPayload é o corpo de POST /prescricoes. AppointmentID é a
// ÚNICA origem possível de identidade (PSS-004): pessoaId, name/contact e o
// voluntário efetivo saem dele, nunca do corpo — não há campo pessoaId aqui
// de propósito.
type CreatePrescricaoPayload struct {
	AppointmentID  string `json:"appointmentId"`
	TotalPrescrito int    `json:"totalPrescrito"`
	// VincularPasseID: "" (ausente) = não vincular; presente = confirmação
	// EXPLÍCITA de PSS-016 de que o passe avulso do dia conta como o primeiro
	// da série nova. Revalidado no servidor: o passe tem de ser avulso, da
	// mesma pessoa e da mesma data (nunca confiar cegamente no id que veio).
	VincularPasseID string `json:"vincularPasseId"`
}

// PatchPrescricaoPayload é o corpo de PATCH /prescricoes/{id}. Único patch
// aceito é {"status":"cancelado"} (PSS-018) — qualquer outra chave/valor é 400.
//
// Usa *string, NÃO json.RawMessage (R1-N3): a semântica de três estados do
// AD-003 (RawMessage) existe para distinguir "campo ausente" (no-op) de "null
// explícito que limpa" — e aqui não há campo a limpar. O único patch válido é
// um valor presente ("cancelado"); "status ausente" e "status null" são os
// dois igualmente 400 ("nenhum campo válido"), não dois no-ops diferentes.
// Não "corrigir" para RawMessage por analogia com UpdateAgendamentoPayload —
// a semântica de três estados não se aplica aqui.
type PatchPrescricaoPayload struct {
	Status *string `json:"status"`
}

// CreatePassePayload é o corpo de POST /passes — três formas de chamada,
// distinguidas pelo que vem preenchido (Architect.md §Contrato de API):
//
//   - PessoaID + SessionDate         → "Nova pessoa para passe": pessoaId vem
//     do PessoaPicker, tombstone REJEITADO (A7)
//   - PrescricaoID + SessionDate     → "Recebeu passe" numa entrada de
//     prescrição: pessoaId sai da série, ignorado se enviado
//   - AppointmentID + SessionDate    → "Recebeu passe" numa entrada de
//     agendamento: pessoaId sai do agendamento, tombstone RESOLVIDO (A7)
//
// Corpo sem nenhum dos três discriminadores → 400.
type CreatePassePayload struct {
	PessoaID      string `json:"pessoaId"`
	PrescricaoID  string `json:"prescricaoId"`
	AppointmentID string `json:"appointmentId"`
	SessionDate   string `json:"sessionDate"`
}
