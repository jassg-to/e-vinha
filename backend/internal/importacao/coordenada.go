// Package importacao implementa o importador de dados reais 2026: parse das
// três planilhas (almoco.xlsx, atendimento.xlsx, membros.xlsx), resolução de
// identidade, orquestração da escrita pelos services de domínio existentes e
// relatório. specs/archive/2026-09-05-importacao-dados-reais-2026.
package importacao

// Coordenada localiza uma linha de planilha SEM descrever o que há nela
// (Architect.md §D8 — "coordenada, nunca conteúdo"). Coluna é a letra do
// Excel ("D"), nunca o nome do cabeçalho traduzido e nunca um valor de célula.
type Coordenada struct {
	Arquivo string // "almoco.xlsx"
	Aba     string // "31 de maio"
	Linha   int    // 1-based, como o Excel mostra
	Coluna  string // "D" ou "" — letra, nunca cabeçalho traduzido, nunca valor
}

// Motivos de recusa — conjunto FECHADO (Architect.md §D8). Toda Ocorrencia
// criada pelo pacote importacao usa uma destas constantes; motivos vindos de
// *HTTPError.Message dos services são strings estáticas em pt-BR, verificadas
// na Fase 4 (grep) para não interpolarem valor de payload.
const (
	MotivoQuantidadeFracionaria   = "quantidade fracionária não decompõe em adulto e infantil"
	MotivoDinheiroNaoConverte     = "valor monetário não converte em centavos exatos"
	MotivoDataAmbigua             = "data ambígua — não é possível normalizar sem adivinhar"
	MotivoCabecalhoAusente        = "coluna de cabeçalho ausente ou renomeada — aba inteira recusada"
	MotivoCancelada               = "reserva marcada como cancelada na planilha"
	MotivoReservaSemItem          = "linha do Almoço sem prato, produto ou extra — reserva vazia recusada"
	MotivoColunaSemDestino        = "coluna sem destino no modelo de dados — ignorada"
	MotivoLinhaDeTemplate         = "linha de template (não é dado) — pulada, não é recusa"
	MotivoPagamentoSemColuna      = "método de pagamento não reconhecido"
	MotivoRenovacaoAnoRegistro    = "renovação com ano igual ao ano de registro — recusada (BR-MBR-004)"
	MotivoSegundaLinhaMesmoMembro = "segunda linha para a mesma pessoa na lista de membros (BR-MBR-001)"
	MotivoNotaDesconhecida        = "nota da coluna D desconhecida — nem \"here\" nem \"to go\""
	MotivoPratoSemNota            = "quantidade de prato sem nota here/to go para determinar a categoria"
	MotivoMembroSemEmail          = "linha da lista de membros com nome mas sem e-mail — sem chave de junção, recusada"
	MotivoMesNaoReconhecido       = "mês não reconhecido (ou ausente) na coluna — não foi possível datar o passe"
	MotivoMembroSemAnoEntrada     = "linha da lista de membros sem \"Data membro desde\" — recusada"

	// Colisões de unicidade provocadas pela ligação a pessoa existente
	// (Architect.md §D13, import-modular-por-fonte): duas ocorrências desta
	// carga terminaram na MESMA pessoa final num lugar onde o domínio exige
	// unicidade. Mesmo padrão de MotivoReservaSemItem —
	// texto local, distinto da mensagem crua do service
	// (almoco.MsgPessoaDuplicadaNoEvento/membros.MsgMembroDuplicado), que é
	// o que o executor compara para decidir que isto é recusa e não aborto.
	MotivoPessoaDuplicadaNoEvento = "duas linhas desta carga resolveram para a mesma pessoa, já com reserva neste evento — recusada, não abortou a carga"
	MotivoMembroDuplicado         = "duas linhas desta carga resolveram para a mesma pessoa, que já tem registro de membro — recusada, não abortou a carga"
)

// Ocorrencia é a ÚNICA forma de o importador dizer que algo deu errado. Não
// tem campo para valor de célula — é por isso que ela não vaza dado pessoal:
// não há onde pôr.
type Ocorrencia struct {
	Coord  Coordenada
	Motivo string // texto pt-BR de conjunto fechado (constantes acima ou *HTTPError.Message)
	BR     string // "BR-AF-AGD-002" ou "" quando o motivo não vem de uma BR nomeada
}

// NovaOcorrencia é o construtor único de Ocorrencia — mantém o tipo como
// ponto de estrangulamento único para "algo deu errado" no pacote.
func NovaOcorrencia(coord Coordenada, motivo, br string) Ocorrencia {
	return Ocorrencia{Coord: coord, Motivo: motivo, BR: br}
}
