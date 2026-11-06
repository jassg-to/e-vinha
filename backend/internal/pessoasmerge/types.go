package pessoasmerge

import (
	"fmt"

	"github.com/jassg-to/e-vinha/backend/internal/membros"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// HTTPError carrega um status HTTP junto da mensagem de erro (pt-BR).
// Cópia local do padrão handler/service/types (mesmo precedente de duplicação
// entre módulos: atendimento.HTTPError, pessoas.HTTPError, membros.HTTPError).
type HTTPError struct {
	Code    int
	Message string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("%d: %s", e.Code, e.Message)
}

// Origem é o seletor de fonte para um campo em conflito entre target e
// duplicate — o único vocabulário aceito (D2). Nunca um valor literal digitado
// no momento do merge: o service lê o valor CORRENTE do lado escolhido dentro
// da própria transaction.
type Origem string

const (
	OrigemTarget    Origem = "target"
	OrigemDuplicate Origem = "duplicate"
)

// MergePessoasPayload é o corpo de POST /pessoas/merge.
type MergePessoasPayload struct {
	TargetID    string `json:"targetId"`
	DuplicateID string `json:"duplicateId"`
	Name        Origem `json:"name"`
	Contact     Origem `json:"contact"`
	// Endereco/AutorizaImagem/TelefoneMembro só são lidos quando a operação
	// consolida Membro; ignorados caso contrário (R1-W5).
	//
	// TelefoneMembro (feature contato-whatsapp-pessoa, harden R1-B2) é
	// NOMEADO distinto de Contact de propósito: Contact é o contato ABERTO
	// da Pessoa (qualquer papel lê via GET /pessoas); TelefoneMembro é o
	// telefone RESTRITO de filiação (membros.Membro.Telefone, só
	// secretario). Confundir os dois no payload seria o mesmo erro de
	// nomenclatura que D1 eliminou no resto do wire. TODO construtor deste
	// payload precisa preenchê-lo quando ambos os lados têm Membro — senão
	// resolveOrigem devolve 400 "seletor de origem inválido" em runtime
	// (compila limpo, só falha quando alguém de fato tem os dois Membros).
	Endereco       Origem `json:"endereco"`
	TelefoneMembro Origem `json:"telefoneMembro"`
	AutorizaImagem Origem `json:"autorizaImagem"`
}

// Referencias conta vínculos apontando para uma Pessoa, com o mesmo shape
// servindo três papéis (D7): o que existe antes de mesclar
// (MergePreview.Referencias), o que foi efetivamente movido
// (MergeResult.Reapontadas) e o que sobrou depois da varredura
// (MergeResult.Residuo). Um tipo só, sem tradução entre os três usos.
//
// VoluntariosPrevistos/VoluntariosEfetivos (F2), MesclagensAnteriores (F10,
// catalogo-pessoas-consistencia) e Prescricoes/Passes (af-passes-prescricoes,
// A9) são ACRÉSCIMOS — nenhum campo renomeado ou removido, cliente antigo
// continua lendo o que lia (Architect.md §Contrato de API). MesclagensAnteriores
// conta os tombstones que já apontavam para a duplicata absorvida e passam a
// apontar para o alvo (A5c); numa mesclagem de duas Pessoas que nunca
// absorveram ninguém — o caso normal — vale 0 nas três exibições. O nome
// evita a palavra "tombstone": os quatro campos anteriores já são
// substantivos de domínio em pt-BR expostos direto à operadora de gestao (o
// descritor interno pode continuar chamando a classe de tombstone; o wire e
// o rótulo não vazam o jargão).
//
// Passes e InscricoesServicoMensal (af-servicos-mensais) são famílias
// UNIFORMES (uma entrada em classesUniformes cada, service.go) — vínculo
// simples por pessoaId. Prescricoes NÃO é uniforme e não tem entrada na
// tabela: PrescricaoPasse com status=ativo tem unicidade por pessoa
// (PSS-007 do módulo atendimento), então mesclar duas Pessoas com série ativa
// cada exige um ramo de CONSOLIDAÇÃO próprio (Merge, service.go — mesmo
// padrão do ramo de membros), não um re-apontamento cego. Mesmo assim conta
// aqui, na mesma via de Referencias, porque a operadora precisa ver "quantas
// prescrições existiam/foram tocadas/sobraram" como qualquer outra classe —
// só o COMO chega ao número é diferente.
type Referencias struct {
	Reservas                int `json:"reservas"`
	Agendamentos            int `json:"agendamentos"`
	Membros                 int `json:"membros"`
	Logins                  int `json:"logins"`
	VoluntariosPrevistos    int `json:"voluntariosPrevistos"`
	VoluntariosEfetivos     int `json:"voluntariosEfetivos"`
	MesclagensAnteriores    int `json:"mesclagensAnteriores"`
	Prescricoes             int `json:"prescricoes"`
	Passes                  int `json:"passes"`
	InscricoesServicoMensal int `json:"inscricoesServicoMensal"`
}

// MembroResumo é o recorte de Membro que a comparação expõe. Endereco/
// Telefone são *string com omitempty — preenchidos só quando o chamador é
// secretario (BR-MBR-009); nil para qualquer outro papel, e a chave nem
// aparece no JSON. NUNCA serializar membros.Membro direto: seus Endereco/
// Telefone são string sem omitempty e vazariam os campos restritos (R1-B1).
type MembroResumo struct {
	ID             string              `json:"id"`
	DataRegistro   string              `json:"dataRegistro"` // ISO YYYY-MM-DD
	Renovacoes     []membros.Renovacao `json:"renovacoes"`
	AutorizaImagem bool                `json:"autorizaImagem"`
	Endereco       *string             `json:"endereco,omitempty"`
	Telefone       *string             `json:"telefone,omitempty"`
}

// MergePreview é a resposta de GET /pessoas/merge/preview — a comparação
// informativa que precede a escolha campo a campo. O gate real continua no
// POST (defesa em profundidade, D6).
type MergePreview struct {
	Target              *pessoas.Pessoa `json:"target"`
	Duplicate           *pessoas.Pessoa `json:"duplicate"`
	ResolvedTargetID    string          `json:"resolvedTargetId"`
	ResolvedDuplicateID string          `json:"resolvedDuplicateId"`
	ConsolidaMembro     bool            `json:"consolidaMembro"`
	PodeConcluir        bool            `json:"podeConcluir"`
	MotivoBloqueio      string          `json:"motivoBloqueio"` // "" quando PodeConcluir
	Referencias         Referencias     `json:"referencias"`
	// nil quando o lado não tem Membro.
	MembroTarget    *MembroResumo `json:"membroTarget,omitempty"`
	MembroDuplicate *MembroResumo `json:"membroDuplicate,omitempty"`
}

// MergeResult é o corpo do POST. NÃO é pessoas.Pessoa (R2-B3): o Analyst
// exige informar qual registro foi de fato usado quando um dos IDs era
// tombstone, e o D13 exige reportar honestamente o resíduo que a varredura
// não conseguiu convergir. Nenhum dos dois cabe numa Pessoa.
type MergeResult struct {
	Target              *pessoas.Pessoa `json:"target"`
	ResolvedTargetID    string          `json:"resolvedTargetId"`
	ResolvedDuplicateID string          `json:"resolvedDuplicateId"`
	// Referências efetivamente re-apontadas (transaction principal + varredura).
	Reapontadas      Referencias `json:"reapontadas"`
	ConsolidouMembro bool        `json:"consolidouMembro"`
	// Discriminado por tipo (D7) — medido pelo estado real após a varredura,
	// nunca deduzido, independentemente de por que ela parou (convergência,
	// teto de rodadas ou erro).
	Residuo Referencias `json:"residuo"`
}
