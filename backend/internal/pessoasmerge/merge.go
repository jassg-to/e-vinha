package pessoasmerge

import (
	"net/http"
	"sort"

	"github.com/jassg-to/e-vinha/backend/internal/membros"
)

// operacaoTeto é o máximo de escritas aceitas por uma transaction do
// Firestore ("Maximum number of writes that can be passed to a Commit
// operation or performed in a transaction"). Leituras não entram na conta
// (D7/R1-N4).
const operacaoTeto = 500

// validOrigem checa se o seletor é um dos dois valores aceitos, sem precisar
// dos valores de target/duplicate — permite validar o payload antes de
// qualquer I/O (Name/Contact chegam sempre; Endereco/AutorizaImagem só são
// exigidos quando a operação consolida, então não passam por aqui — R1-W5).
func validOrigem(sel Origem) bool {
	return sel == OrigemTarget || sel == OrigemDuplicate
}

// resolveOrigem lê o valor do lado escolhido pelo seletor. É o que torna
// estruturalmente impossível gravar um valor que não seja um dos dois
// originais (D2) — o payload carrega só "target"/"duplicate", nunca o valor
// literal.
func resolveOrigem(sel Origem, targetVal, duplicateVal string) (string, error) {
	switch sel {
	case OrigemTarget:
		return targetVal, nil
	case OrigemDuplicate:
		return duplicateVal, nil
	default:
		return "", &HTTPError{Code: http.StatusBadRequest, Message: "seletor de origem inválido — use \"target\" ou \"duplicate\""}
	}
}

// resolveOrigemBool é o análogo de resolveOrigem para campos bool (AutorizaImagem).
func resolveOrigemBool(sel Origem, targetVal, duplicateVal bool) (bool, error) {
	switch sel {
	case OrigemTarget:
		return targetVal, nil
	case OrigemDuplicate:
		return duplicateVal, nil
	default:
		return false, &HTTPError{Code: http.StatusBadRequest, Message: "seletor de origem inválido — use \"target\" ou \"duplicate\""}
	}
}

// unionDedupStrings devolve a união deduplicada de dois slices, preservando a
// primeira ocorrência (a de target antes da de duplicate). Usado para
// Nicknames e UIDs (Analyst: "união deduplicada dos dois conjuntos").
func unionDedupStrings(a, b []string) []string {
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, s := range append(append([]string{}, a...), b...) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// dataMaisAntiga escolhe a menor das duas datas ISO YYYY-MM-DD por comparação
// LEXICAL de string (formato fixo garante ordem cronológica — R1-W7, sem
// time.Parse). Estrutural, não estético (R1-W8): validarAnoRenovacao rejeita
// renovação de ano anterior ao de registro, então o dataRegistro consolidado
// TEM que ser o mais antigo, senão a união de renovacoes conteria um estado
// que a própria API do módulo Membros recusaria.
func dataMaisAntiga(target, duplicate string) string {
	if duplicate < target {
		return duplicate
	}
	return target
}

// dedupRenovacoes une as duas listas de renovações, deduplicando por Ano
// (BR-MBR-004 — no máximo uma por ano). Em empate no mesmo ano, prevalece a
// de Data mais antiga; em empate duplo (mesmo Ano E mesma Data), prevalece a
// do target, deterministicamente (Architect Riscos §7). Resultado ordenado
// por Ano.
func dedupRenovacoes(target, duplicate []membros.Renovacao) []membros.Renovacao {
	byAno := make(map[int]membros.Renovacao, len(target)+len(duplicate))
	// target primeiro: no empate duplo, a checagem "só substitui se ESTRITAMENTE
	// mais antiga" preserva a entrada de target já inserida.
	for _, r := range target {
		byAno[r.Ano] = r
	}
	for _, r := range duplicate {
		existing, ok := byAno[r.Ano]
		if !ok || r.Data < existing.Data {
			byAno[r.Ano] = r
		}
	}
	out := make([]membros.Renovacao, 0, len(byAno))
	for _, r := range byAno {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ano < out[j].Ano })
	return out
}

// contarOperacoes soma as escritas que a transaction principal vai commitar:
// as duas Pessoas + as escritas DEDUPLICADAS das classes UNIFORMES
// (reservas/agendamentos/voluntários planejado+efetivo/mesclagens anteriores
// — service.go, classesUniformes, F2/F10) + logins (users, R1-W2 — 5º write
// path do vínculo, D4) + escritas de Membro (0 sem vínculo tocado, 1
// re-apontamento simples, 2 consolidação — Set do sobrevivente + Delete do
// absorvido) + audits (1 sem Membro tocado, 2 quando Membro foi tocado —
// D10).
//
// documentosDistintos vem do PLANO de planejarReapontamento (service.go) —
// um documento em várias classes uniformes (ex.: um agendamento atendido E
// voluntário efetivo da mesma Pessoa) conta UMA escrita aqui, nunca uma por
// classe. Isso é o OPOSTO de Referencias, que conta por classe (R4) — os
// dois números divergem de propósito, e é isso, não um bug, o que a
// divergência de valor entre `Referencias.Reservas+Agendamentos+...` e
// `documentosDistintos` significa quando um documento cai em duas classes.
//
// Arity NÃO nomeia classes (R3-B1, lugar 8 do Round 3): a versão anterior
// desta função tinha um parâmetro por classe, e uma classe nova (a #9+P3
// acrescenta duas) simplesmente não entraria no total, subestimando o teto
// silenciosamente. Contar DOCUMENTOS em vez de campos nomeados é o que torna
// esta assinatura estável quando classesUniformes cresce.
func contarOperacoes(documentosDistintos, nUsers, membroWrites, nAudit int) int {
	return 2 + documentosDistintos + nUsers + membroWrites + nAudit
}

// checkOperacaoTeto rejeita a operação inteira, sem escrita parcial, quando o
// total de operações excede o teto de 500 escritas de uma transaction (D7/D8)
// — vale tanto para a transaction principal quanto para uma rodada da
// varredura.
func checkOperacaoTeto(total int) error {
	if total > operacaoTeto {
		return &HTTPError{Code: http.StatusConflict, Message: "volume de referências a re-apontar excede o limite de uma operação — mescla rejeitada, nenhuma escrita realizada"}
	}
	return nil
}

// contarOperacoesRodada soma as escritas que uma rodada de reconcileRound
// commitaria: as escritas DEDUPLICADAS das classes UNIFORMES
// (documentosDistintos — mesmo raciocínio de contarOperacoes acima, e mesma
// razão de arity: R3-B1 lugar 8, uma classe nova nunca exige mexer nesta
// assinatura) + login + no máximo um membro + a união de uids em
// pessoas/{target} (0 ou 1 escrita) + audit (D8). Mesmo teto de 500 da
// transaction principal, reusando checkOperacaoTeto.
func contarOperacoesRodada(documentosDistintos, nUsers, nMembro, uidsUpdate, nAudit int) int {
	return documentosDistintos + nUsers + nMembro + uidsUpdate + nAudit
}

// podeConcluir isola a regra "consolida ⇒ exige secretario" (D15/R1-B3) numa
// função pura, testável sem cliente Firestore: decidir SE a operação
// consolida exige ler membros, o que um teste com client nil não consegue
// fazer antes do assert. A regra em si não depende de I/O.
func podeConcluir(consolida bool, callerRoles map[string]string) error {
	if consolida && callerRoles["membros"] != membros.PapelSecretario {
		return &HTTPError{
			Code:    http.StatusForbidden,
			Message: "Ambas as pessoas possuem registro de membro. Concluir esta mesclagem exige papel de secretário no módulo Membros.",
		}
	}
	return nil
}

// membroResumoFromMembro monta o recorte exposto pela comparação a partir de
// um *membros.Membro, preenchendo Endereco só quando mostrarCamposRestritos (BR-MBR-009
// — só secretario). NUNCA serializar membros.Membro direto (R1-B1).
func membroResumoFromMembro(m *membros.Membro, mostrarCamposRestritos bool) *MembroResumo {
	if m == nil {
		return nil
	}
	resumo := &MembroResumo{
		ID:             m.ID,
		DataRegistro:   m.DataRegistro,
		Renovacoes:     m.Renovacoes,
		AutorizaImagem: m.AutorizaImagem,
	}
	if mostrarCamposRestritos {
		endereco := m.Endereco
		resumo.Endereco = &endereco
		telefone := m.Telefone
		resumo.Telefone = &telefone
	}
	return resumo
}
