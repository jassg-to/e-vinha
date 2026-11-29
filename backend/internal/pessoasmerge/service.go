package pessoasmerge

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/audit"
	"github.com/jassg-to/e-vinha/backend/internal/membros"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Service detém o cliente Firestore e implementa a regra de negócio da
// mesclagem de duplicatas do catálogo de Pessoas.
type Service struct {
	fs *firestore.Client
}

// NewService cria um novo Service.
func NewService(fs *firestore.Client) *Service {
	return &Service{fs: fs}
}

// requireGestao garante roles.gestao presente (qualquer valor — "admin" ou
// "delegador") antes de qualquer I/O. Gate mais restrito que requireCatalogo
// do pacote pessoas (decisão do usuário — Analyst.md).
func requireGestao(callerRoles map[string]string) error {
	if _, ok := callerRoles["gestao"]; !ok {
		return &HTTPError{Code: http.StatusForbidden, Message: "acesso negado"}
	}
	return nil
}

// requireIDs rejeita ID ausente antes de qualquer I/O. Sem isto, um ID vazio
// vira Doc("") e o Firestore devolve InvalidArgument ("invalid trailing /"),
// que não é *HTTPError e sai como 500 — o POST respondia diferente do GET, que
// já validava os params no handler. Os dois vazios também escapavam da
// checagem de IDs iguais, que era guardada por `TargetID != ""`.
// Mesma mensagem do handler do GET, para os dois endpoints responderem igual.
func requireIDs(targetID, duplicateID string) error {
	if targetID == "" || duplicateID == "" {
		return &HTTPError{Code: http.StatusBadRequest, Message: "informe targetId e duplicateId"}
	}
	return nil
}

// snapToPessoa converte um DocumentSnapshot de pessoas/{id} em *pessoas.Pessoa.
// Cópia local do reader de pessoas.snapToPessoa (não exportado — mesmo
// precedente de duplicação de membros.pessoaInfoFromSnap): D3 exporta só
// FoldName/CanonPhone/PessoaData/MergedIntoFromSnap, não um reader completo.
func snapToPessoa(snap *firestore.DocumentSnapshot) *pessoas.Pessoa {
	p := &pessoas.Pessoa{ID: snap.Ref.ID, Nicknames: []string{}, UIDs: []string{}, Roles: map[string]string{}}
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
	// phoneKeyRev: o tombstone da duplicata é gravado com PessoaData inteiro
	// (tx.Set abaixo); sem ler o campo aqui, toda mesclagem o zeraria em
	// silêncio (mesmo modo de falha do harden R1-B1 com usernameKey).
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
			if s, ok := val.(string); ok {
				p.Roles[k] = s
			}
		}
	}
	return p
}

// resolveTombstoneChain delega a pessoas.ResolveChain (D1 — dono único da
// cadeia) e mapeia os erros sentinela para os *HTTPError que Preview e Merge
// já respondiam: mensagens e status idênticos aos de antes da P6.
func resolveTombstoneChain(get func(id string) (*firestore.DocumentSnapshot, error), id string) (canonicalID string, snap *firestore.DocumentSnapshot, err error) {
	canonicalID, snap, err = pessoas.ResolveChain(get, id)
	if err != nil {
		if errors.Is(err, pessoas.ErrPessoaNaoEncontrada) {
			return "", nil, &HTTPError{Code: http.StatusBadRequest, Message: "pessoa não encontrada"}
		}
		if errors.Is(err, pessoas.ErrCadeiaCorrompida) {
			return "", nil, &HTTPError{Code: http.StatusInternalServerError, Message: "cadeia de mesclagem corrompida"}
		}
		return "", nil, err
	}
	return canonicalID, snap, nil
}

// classeReferencia é um descritor de uma classe de vínculo SIMPLES
// re-apontada pela mesclagem — reservas, os três campos de agendamentos, o
// mergedInto de pessoas (F2/F10, catalogo-pessoas-consistencia, A5/A5c) e,
// desde af-passes-prescricoes (A9), passes (pessoaId). Acrescentar uma
// classe nova é acrescentar uma ENTRADA em classesUniformes — nunca tocar os
// OITO lugares que a tabela dirige (R9): contagem do Preview, re-apontamento
// da transação principal, reconcileRound, medirResiduo, o curto-circuito de
// rodada vazia, a arity de contarOperacoes/contarOperacoesRodada (merge.go),
// e Referencias.somar/fraseClasses abaixo.
//
// membros, logins e prescricoes NÃO cabem aqui e continuam tratados à parte
// (R2-W2): membros tem duas consultas + ramo de consolidação + regra de
// papel própria (D5); logins não tem updatedAt e alimenta a união de uids no
// target; prescricoes tem unicidade da série ATIVO por pessoa (PSS-007 do
// atendimento) e ganha ramo de CONSOLIDAÇÃO próprio em Merge, ao lado do de
// membros (af-passes-prescricoes, A9) — mesclar duas Pessoas com série ativa
// cada não pode virar duas ativas para a canônica. Os três entram na
// estrutura de CONTAGEM e na SOMA pela mesma via (Referencias.somar,
// fraseClasses) — só não têm entrada na tabela de re-apontamento.
type classeReferencia struct {
	// nome é o rótulo pt-BR usado nas frases de auditoria.
	nome string
	// campo é o dot-path do Update que reescreve esta classe.
	campo string
	// consulta monta a query desta classe contra duplicateID. Parametrizável
	// pelo EXECUTOR (R1-W2): Preview e medirResiduo leem FORA de transação
	// (q.Documents(ctx)); a transação principal e reconcileRound leem DENTRO
	// (tx.Documents(q)) — o descritor devolve só a *firestore.Query, quem
	// decide o modo de leitura é o chamador via lerClasses.
	consulta func(fs *firestore.Client, duplicateID string) firestore.Query
	// contador projeta o ponteiro do campo correspondente em Referencias —
	// usado tanto para LER quanto para ESCREVER a contagem por classe (nunca
	// por documento — R4: um documento em duas classes conta 1 em cada).
	contador func(*Referencias) *int
}

// classesUniformes é a TABELA central desta mordida. Ver classeReferencia
// acima para o que cada campo significa e por que membros/logins ficam fora.
var classesUniformes = []classeReferencia{
	{
		nome:  "reserva(s)",
		campo: "pessoaId",
		consulta: func(fs *firestore.Client, duplicateID string) firestore.Query {
			return fs.CollectionGroup(almoco.ReservasSubcollection).Where("pessoaId", "==", duplicateID)
		},
		contador: func(r *Referencias) *int { return &r.Reservas },
	},
	{
		nome:  "agendamento(s)",
		campo: "pessoaId",
		consulta: func(fs *firestore.Client, duplicateID string) firestore.Query {
			return fs.Collection(atendimento.Collection).Where("pessoaId", "==", duplicateID)
		},
		contador: func(r *Referencias) *int { return &r.Agendamentos },
	},
	{
		nome:  "voluntário(s) planejado(s)",
		campo: "plannedVolunteerPessoaId",
		consulta: func(fs *firestore.Client, duplicateID string) firestore.Query {
			return fs.Collection(atendimento.Collection).Where("plannedVolunteerPessoaId", "==", duplicateID)
		},
		contador: func(r *Referencias) *int { return &r.VoluntariosPrevistos },
	},
	{
		nome:  "voluntário(s) efetivo(s)",
		campo: "actualVolunteerPessoaId",
		consulta: func(fs *firestore.Client, duplicateID string) firestore.Query {
			return fs.Collection(atendimento.Collection).Where("actualVolunteerPessoaId", "==", duplicateID)
		},
		contador: func(r *Referencias) *int { return &r.VoluntariosEfetivos },
	},
	{
		// F10 (A5c): mergedInto == duplicateID — tombstones que já apontavam
		// para a duplicata absorvida, e passam a apontar para o alvo.
		//
		// NÃO COLIDE com os dois tx.Set(pessoas/{target|duplicate}) que a
		// transação principal já faz com o documento INTEIRO: a consulta
		// nunca devolve nem o target nem a duplicata. A prova CERTA (R3-W1 —
		// a versão anterior desta nota estava errada, e é a justificativa
		// que vira comentário permanente): pós-commit a duplicata tem
		// mergedInto == resolvedTargetID, e resolvedTargetID !=
		// resolvedDuplicateID é IMPOSTO em Merge (auto-mesclagem rejeitada
		// com 400 antes de qualquer leitura destas classes) — logo a
		// duplicata nunca casa com o próprio predicado mergedInto ==
		// duplicateID. O target é vivo (mergedInto == "") e também não casa.
		// O invariante real é "nenhum documento aponta para si mesmo, e
		// auto-mesclagem é rejeitada" — NÃO "os dois estão vivos no momento
		// da leitura" (isso só valeria na transação principal;
		// reconcileRound e medirResiduo rodam PÓS-COMMIT, com a duplicata JÁ
		// tombstone, e a mesma consulta é percorrida lá).
		//
		// Se a resolução prévia de tombstone antes de decidir (D11) saísse
		// um dia, o cenário de colisão não seria "os dois deixariam de estar
		// vivos" — seria um alvo CRU sendo um tombstone que aponta para a
		// duplicata (T.mergedInto == duplicateID, com tx.Set(T) na mesma
		// transação), que a rejeição de auto-mesclagem de hoje converte em
		// 400 antes de chegar aqui.
		//
		// Ciclo é impossível de nascer: o re-apontamento leva X.mergedInto
		// de duplicate para target; target é vivo por construção (cadeia de
		// comprimento 0) e X é tombstone, logo X != target.
		//
		// A consulta PODE legitimamente devolver o id de ENTRADA que a
		// operadora digitou: resolveTombstoneChain faz tx.Get em cada elo
		// intermediário, então duplicateId=A com A→B resolve para B, e
		// mergedInto==B devolve A — o próprio id digitado (R3-W3).
		// Read-then-Update é legal no Firestore (RunTransaction zera as
		// escritas bufferizadas antes de cada retry — nenhuma tentativa vê o
		// tombstone produzido por uma anterior); a dedup por referência de
		// documento (planejarReapontamento, abaixo) garante que A não seja
		// escrito duas vezes.
		//
		// mergedAt NÃO entra no campo a reescrever — é a data em que AQUELE
		// registro foi absorvido (histórico da mesclagem que o CRIOU), não
		// da que o re-aponta agora. Só mergedInto e updatedAt mudam, como as
		// outras classes.
		nome:  "mesclagem(ns) anterior(es)",
		campo: "mergedInto",
		consulta: func(fs *firestore.Client, duplicateID string) firestore.Query {
			return fs.Collection(pessoas.Collection).Where("mergedInto", "==", duplicateID)
		},
		contador: func(r *Referencias) *int { return &r.MesclagensAnteriores },
	},
	{
		// af-passes-prescricoes, A9: `passes` É família uniforme — vínculo
		// simples por pessoaId, sem unicidade, sem ramo. `prescricoes` NÃO
		// entra aqui (unicidade da série ATIVO por pessoa, PSS-007) — tem
		// ramo de CONSOLIDAÇÃO próprio em Merge, ao lado do de membros. Ver o
		// comentário de Referencias.Prescricoes/Passes em types.go.
		nome:  "passe(s)",
		campo: "pessoaId",
		consulta: func(fs *firestore.Client, duplicateID string) firestore.Query {
			return fs.Collection(atendimento.CollectionPasses).Where("pessoaId", "==", duplicateID)
		},
		contador: func(r *Referencias) *int { return &r.Passes },
	},
	{
		// af-servicos-mensais, A10: inscrição em serviço mensal É família
		// uniforme — coleção top-level, campo pessoaId, sem consolidação
		// (diferente de prescrições: não há unicidade de "série ativa" a
		// proteger, então re-apontamento cego é seguro). Nenhuma vaga é
		// recalculada pela mesclagem — re-apontar pessoaId não muda quantas
		// inscrições existem nem em que mês (Analyst.md, edge case).
		nome:  "inscrição(ões) em serviço mensal",
		campo: "pessoaId",
		consulta: func(fs *firestore.Client, duplicateID string) firestore.Query {
			return fs.Collection(atendimento.CollectionInscricoes).Where("pessoaId", "==", duplicateID)
		},
		contador: func(r *Referencias) *int { return &r.InscricoesServicoMensal },
	},
}

// lerClasses executa a consulta de cada classe da tabela contra duplicateID,
// usando o `docsFn` injetado pelo chamador — não-tx: func(q) { return
// q.Documents(ctx) }; tx: func(q) { return tx.Documents(q) } (R1-W2). Devolve
// os snapshots por classe, na MESMA ordem de classesUniformes.
func lerClasses(fs *firestore.Client, duplicateID string, docsFn func(firestore.Query) *firestore.DocumentIterator) ([][]*firestore.DocumentSnapshot, error) {
	out := make([][]*firestore.DocumentSnapshot, len(classesUniformes))
	for i, c := range classesUniformes {
		snaps, err := docsFn(c.consulta(fs, duplicateID)).GetAll()
		if err != nil {
			return nil, err
		}
		out[i] = snaps
	}
	return out, nil
}

// contarClasses preenche uma Referencias a partir dos snapshots já lidos por
// classe (mesma ordem de classesUniformes) — usado por Preview e
// medirResiduo, que só CONTAM, nunca escrevem.
func contarClasses(porClasse [][]*firestore.DocumentSnapshot) Referencias {
	var r Referencias
	for i, c := range classesUniformes {
		*c.contador(&r) = len(porClasse[i])
	}
	return r
}

// docUpdate acumula os campos a escrever num único documento, coletados de
// TODAS as classes em que ele caiu — a dedup por referência de documento que
// A5/Passo 16 exige: um agendamento pode cair em até três classes
// (atendido/planejado/efetivo), e a classe do F10 pode devolver o id de
// entrada já lido por resolveTombstoneChain (R3-W3). Sem dedup, o mesmo
// documento consumiria duas escritas do teto e updatedAt seria escrito duas
// vezes.
type docUpdate struct {
	ref     *firestore.DocumentRef
	updates []firestore.Update
}

// planejarReapontamento cruza os snapshots lidos por classe (mesma ordem de
// classesUniformes) e devolve DOIS números com propósitos DIFERENTES de
// propósito (R4): a contagem POR CLASSE (Referencias — o mesmo documento
// conta 1 em CADA classe que ele casa, porque é isso que a operadora precisa
// ver) e o PLANO de escrita deduplicado POR DOCUMENTO (um só tx.Update
// multi-campo por documento, nunca dois — contarOperacoes/
// contarOperacoesRodada em merge.go contam len(plano), não a soma das
// classes). A função NÃO escreve nada — plano é dado puro, para que o
// chamador possa checar checkOperacaoTeto ANTES de qualquer escrita (D7).
func planejarReapontamento(porClasse [][]*firestore.DocumentSnapshot, targetID string, now time.Time) (porClasseCount Referencias, plano []docUpdate) {
	byPath := map[string]int{}
	for i, c := range classesUniformes {
		snaps := porClasse[i]
		*c.contador(&porClasseCount) = len(snaps)
		for _, snap := range snaps {
			path := snap.Ref.Path
			idx, ok := byPath[path]
			if !ok {
				idx = len(plano)
				byPath[path] = idx
				plano = append(plano, docUpdate{ref: snap.Ref})
			}
			plano[idx].updates = append(plano[idx].updates, firestore.Update{Path: c.campo, Value: targetID})
		}
	}
	for i := range plano {
		plano[i].updates = append(plano[i].updates, firestore.Update{Path: "updatedAt", Value: now})
	}
	return porClasseCount, plano
}

// aplicarReapontamento escreve o plano DENTRO da transação — só depois de
// checkOperacaoTeto sobre len(plano) (documentos distintos, não soma de
// classes).
func aplicarReapontamento(tx *firestore.Transaction, plano []docUpdate) error {
	for _, du := range plano {
		if err := tx.Update(du.ref, du.updates); err != nil {
			return err
		}
	}
	return nil
}

// mesclarPlano funde `extra` no `plano` já existente, pela MESMA dedup por
// referência de documento de planejarReapontamento — usado pelo ramo de
// CONSOLIDAÇÃO de prescrições (A9, af-passes-prescricoes) para acrescentar a
// reescrita de `prescricaoId` nos `passes` da série absorvida sem duplicar o
// `tx.Update` de um documento que TAMBÉM está sendo re-apontado por
// `pessoaId` pela entrada uniforme `passes` de classesUniformes. Sem isto um
// passe cairia em dois `tx.Update`s — consumindo duas escritas do teto e
// gravando `updatedAt` duas vezes (Architect.md §A5, nota pós-R2-BB).
func mesclarPlano(plano []docUpdate, extra []docUpdate) []docUpdate {
	byPath := map[string]int{}
	for i, du := range plano {
		byPath[du.ref.Path] = i
	}
	for _, e := range extra {
		if idx, ok := byPath[e.ref.Path]; ok {
			plano[idx].updates = append(plano[idx].updates, e.updates...)
			continue
		}
		byPath[e.ref.Path] = len(plano)
		plano = append(plano, e)
	}
	return plano
}

// substituirOuAcrescentar troca a entrada de `ref` em `updates` pelos campos
// mais completos de `fields` (a série CONSOLIDADA já carrega
// status/total/recebidos, não só pessoaId/updatedAt do reapontamento simples
// que consolidarPrescricoes monta primeiro para TODAS as prescrições de
// duplicate) — ou acrescenta, se `ref` ainda não estava lá (caso do lado
// TARGET, que nunca entra no reapontamento simples porque já pertence a ele).
func substituirOuAcrescentar(updates []docUpdate, ref *firestore.DocumentRef, fields []firestore.Update) []docUpdate {
	for i, du := range updates {
		if du.ref.Path == ref.Path {
			updates[i] = docUpdate{ref: ref, updates: fields}
			return updates
		}
	}
	return append(updates, docUpdate{ref: ref, updates: fields})
}

// consolidarPrescricoes é o ramo de CONSOLIDAÇÃO de prescrições
// (af-passes-prescricoes, Architect.md §A9) — fora de classesUniformes pelo
// MESMO motivo que membros (service.go, classeReferencia doc): PrescricaoPasse
// com status=ativo tem unicidade por pessoa (PSS-007 do módulo atendimento),
// então mesclar duas Pessoas que tenham uma série ativa cada não pode virar
// um re-apontamento cego — produziria duas ativas para a canônica, o estado
// que PSS-007 declara impossível.
//
// Lê TODAS as prescrições de target e de duplicate DENTRO da transação (dois
// Where de campo único em pessoaId — mesma disciplina de A3 do atendimento).
// Toda prescrição de duplicate é re-apontada para target (pessoaId). SE
// ambos os lados têm série ativa (SerieAtivaDaPessoa, exportada do
// atendimento pela mesma razão de LockBoundary/GatePodePrescrever — testável
// sem emulator), as duas são CONSOLIDADAS numa só, campo a campo derivado de
// PSS-008/PSS-009 (não escolha livre — ver Architect.md §A9):
//
//   - sobrevive a de criação MAIS RECENTE (determinístico, sem empate prático)
//   - totalPrescrito e passesRecebidos SOMAM
//   - ultimoPasseEm é a MAIOR das duas (mesma regra de A4/ExcluirPasse)
//   - conclui automaticamente se a soma completa (PSS-009, sem exceção)
//   - a absorvida ganha mergedInto+mergedAt, NUNCA é apagada (AD-041 D6)
//
// Os Passe vinculados à absorvida são re-apontados (prescricaoId) — PSS-008:
// passesRecebidos é EXCLUSIVAMENTE a denormalização dos passes vinculados,
// deixá-los apontando pra uma série absorvida quebraria a única fonte de
// verdade do contador. Devolvidos em `passesExtra`, SEPARADOS do plano de
// prescrições — o chamador funde os dois no plano principal via mesclarPlano
// (um passe pode precisar de pessoaId E prescricaoId no MESMO tx.Update).
//
// NÃO escreve nada — só lê e decide, como planejarReapontamento (D7: o
// chamador confere checkOperacaoTeto ANTES de qualquer escrita).
func (s *Service) consolidarPrescricoes(tx *firestore.Transaction, targetID, duplicateID string, now time.Time) (
	tocadas int, updates []docUpdate, passesExtra []docUpdate, auditAction string, auditTarget string, err error,
) {
	targetSnaps, err := tx.Documents(s.fs.Collection(atendimento.CollectionPrescricoes).
		Where("pessoaId", "==", targetID)).GetAll()
	if err != nil {
		return 0, nil, nil, "", "", err
	}
	duplicateSnaps, err := tx.Documents(s.fs.Collection(atendimento.CollectionPrescricoes).
		Where("pessoaId", "==", duplicateID)).GetAll()
	if err != nil {
		return 0, nil, nil, "", "", err
	}
	if len(duplicateSnaps) == 0 {
		return 0, nil, nil, "", "", nil
	}

	targetPrescricoes := make([]*atendimento.Prescricao, 0, len(targetSnaps))
	targetRefByID := map[string]*firestore.DocumentRef{}
	for _, snap := range targetSnaps {
		p := atendimento.SnapToPrescricao(snap)
		targetPrescricoes = append(targetPrescricoes, p)
		targetRefByID[p.ID] = snap.Ref
	}
	duplicatePrescricoes := make([]*atendimento.Prescricao, 0, len(duplicateSnaps))
	duplicateRefByID := map[string]*firestore.DocumentRef{}
	for _, snap := range duplicateSnaps {
		p := atendimento.SnapToPrescricao(snap)
		duplicatePrescricoes = append(duplicatePrescricoes, p)
		duplicateRefByID[p.ID] = snap.Ref
	}

	// Reapontamento SIMPLES de toda prescrição de duplicate — inclusive a
	// série ativa dela, SE não houver colisão (aí ela é substituída abaixo
	// pela versão completa de sobrevivente/absorvida).
	updates = make([]docUpdate, 0, len(duplicateSnaps))
	for _, p := range duplicatePrescricoes {
		updates = append(updates, docUpdate{ref: duplicateRefByID[p.ID], updates: []firestore.Update{
			{Path: "pessoaId", Value: targetID},
			{Path: "updatedAt", Value: now},
		}})
	}

	targetAtiva := atendimento.SerieAtivaDaPessoa(targetPrescricoes)
	duplicateAtiva := atendimento.SerieAtivaDaPessoa(duplicatePrescricoes)
	if targetAtiva == nil || duplicateAtiva == nil {
		// Sem colisão: no máximo um lado tem série ativa, e o reapontamento
		// simples já a faz virar a série ativa (única) da canônica.
		auditAction = fmt.Sprintf("mesclagem: %d prescrição(ões) re-apontada(s)", len(duplicateSnaps))
		return len(duplicateSnaps), updates, nil, auditAction, targetID, nil
	}

	// CONSOLIDAÇÃO: as duas séries ativas colidem — viram uma só.
	var sobrevivente, absorvida *atendimento.Prescricao
	var sobreviventeRef, absorvidaRef *firestore.DocumentRef
	if duplicateAtiva.CreatedAt.After(targetAtiva.CreatedAt) {
		sobrevivente, sobreviventeRef = duplicateAtiva, duplicateRefByID[duplicateAtiva.ID]
		absorvida, absorvidaRef = targetAtiva, targetRefByID[targetAtiva.ID]
	} else {
		sobrevivente, sobreviventeRef = targetAtiva, targetRefByID[targetAtiva.ID]
		absorvida, absorvidaRef = duplicateAtiva, duplicateRefByID[duplicateAtiva.ID]
	}

	totalPrescrito := sobrevivente.TotalPrescrito + absorvida.TotalPrescrito
	passesRecebidos := sobrevivente.PassesRecebidos + absorvida.PassesRecebidos
	ultimoPasseEm := sobrevivente.UltimoPasseEm
	if absorvida.UltimoPasseEm > ultimoPasseEm {
		ultimoPasseEm = absorvida.UltimoPasseEm // string lexical, AD-040 — YYYY-MM-DD
	}
	novoStatus := atendimento.PrescricaoStatusAtivo
	if passesRecebidos >= totalPrescrito {
		novoStatus = atendimento.PrescricaoStatusConcluida // PSS-009, sem exceção
	}

	sobreviventeUpdates := []firestore.Update{
		{Path: "totalPrescrito", Value: totalPrescrito},
		{Path: "passesRecebidos", Value: passesRecebidos},
		{Path: "ultimoPasseEm", Value: ultimoPasseEm},
		{Path: "status", Value: novoStatus},
		{Path: "updatedAt", Value: now},
	}
	if sobrevivente.PessoaID != targetID {
		sobreviventeUpdates = append(sobreviventeUpdates, firestore.Update{Path: "pessoaId", Value: targetID})
	}
	absorvidaUpdates := []firestore.Update{
		{Path: "mergedInto", Value: sobrevivente.ID},
		{Path: "mergedAt", Value: now},
		{Path: "updatedAt", Value: now},
	}
	if absorvida.PessoaID != targetID {
		absorvidaUpdates = append(absorvidaUpdates, firestore.Update{Path: "pessoaId", Value: targetID})
	}
	updates = substituirOuAcrescentar(updates, sobreviventeRef, sobreviventeUpdates)
	updates = substituirOuAcrescentar(updates, absorvidaRef, absorvidaUpdates)

	// Passes da ABSORVIDA: prescricaoId reescrito para o sobrevivente.
	// pessoaId desses passes já é coberto pela entrada uniforme `passes`
	// (classesUniformes) SE eles apontavam para duplicateID — mas se a
	// absorvida era a série do TARGET, esses passes já têm pessoaId==targetID
	// e não aparecem em classesUniformes nenhuma; ainda assim precisam do
	// prescricaoId. mesclarPlano (chamador) resolve os dois casos.
	passeSnaps, err := tx.Documents(s.fs.Collection(atendimento.CollectionPasses).
		Where("prescricaoId", "==", absorvida.ID)).GetAll()
	if err != nil {
		return 0, nil, nil, "", "", err
	}
	passesExtra = make([]docUpdate, 0, len(passeSnaps))
	for _, snap := range passeSnaps {
		passesExtra = append(passesExtra, docUpdate{ref: snap.Ref, updates: []firestore.Update{
			{Path: "prescricaoId", Value: sobrevivente.ID},
		}})
	}

	auditAction = fmt.Sprintf(
		"mesclagem: séries de passes consolidadas — %s absorvida em %s (total %d, %d recebido(s), %d passe(s) re-apontado(s))",
		absorvidaRef.ID, sobreviventeRef.ID, totalPrescrito, passesRecebidos, len(passesExtra))
	return len(duplicateSnaps), updates, passesExtra, auditAction, sobreviventeRef.ID, nil
}

// somar soma os campos de `outra` nos campos desta Referencias, dirigida
// pela MESMA tabela de classesUniformes — mais membros e logins, que entram
// na soma pela mesma via ainda que não caibam no descritor (A5). Método em
// vez de "+=" hardcoded por campo (R2-W1+R3-B1): acrescentar uma classe na
// tabela nunca exige achar um "+=" perdido nos dois lugares que somam
// Referencias — Merge agregando a varredura ao resultado da transação
// principal, e reconcileSweep acumulando as rodadas.
func (r *Referencias) somar(outra Referencias) {
	for _, c := range classesUniformes {
		*c.contador(r) += *c.contador(&outra)
	}
	r.Membros += outra.Membros
	r.Logins += outra.Logins
	// Prescricoes soma pela mesma via manual de Membros/Logins (A9) — não
	// está em classesUniformes (ramo de consolidação próprio, não vínculo
	// simples).
	r.Prescricoes += outra.Prescricoes
}

// fraseClasses monta a enumeração pt-BR "N classe, M classe2, ..." a partir
// da MESMA tabela — dirigida por ela para que uma classe nova nunca exija
// achar um Sprintf perdido (mesma razão de somar acima). incluirLogins/
// incluirMembros deixam cada chamador compor a própria frase: a transação
// principal audita membros num audit SEPARADO (D10) e não os repete aqui; a
// rodada de reconciliação audita tudo num único audit. Prescrições (A9)
// seguem a MESMA disciplina de membros — audit "prescricao" SEPARADO em
// Merge e em reconcileRound (auditAction/auditTarget de
// consolidarPrescricoes) — nunca entram nesta enumeração.
func fraseClasses(r Referencias, incluirLogins, incluirMembros bool) string {
	partes := make([]string, 0, len(classesUniformes)+2)
	for _, c := range classesUniformes {
		if n := *c.contador(&r); n > 0 {
			partes = append(partes, fmt.Sprintf("%d %s", n, c.nome))
		}
	}
	if incluirLogins && r.Logins > 0 {
		partes = append(partes, fmt.Sprintf("%d login(s)", r.Logins))
	}
	if incluirMembros && r.Membros > 0 {
		partes = append(partes, fmt.Sprintf("%d membro(s) retardatário(s)", r.Membros))
	}
	if len(partes) == 0 {
		return "nada"
	}
	return strings.Join(partes, ", ")
}

// Preview monta a comparação lado a lado que precede a escolha de campos
// (GET /pessoas/merge/preview). É informativa — o gate real roda no POST
// (defesa em profundidade, D6). O bloqueio por falta de secretario já aparece
// aqui, com o motivo explícito, para o operador não perder trabalho ao
// confirmar (Analyst.md §Behaviour).
func (s *Service) Preview(ctx context.Context, pr pessoas.Principal, targetID, duplicateID string) (*MergePreview, error) {
	if err := requireGestao(pr.Roles); err != nil {
		return nil, err
	}
	if err := requireIDs(targetID, duplicateID); err != nil {
		return nil, err
	}
	// Atalho pré-I/O: IDs crus (não resolvidos) idênticos já bastam para
	// rejeitar sem tocar Firestore — subcaso trivial da checagem pós-resolução
	// abaixo (D11), que continua cobrindo o caso onde os dois resolvem ao
	// mesmo canônico por caminhos de tombstone diferentes.
	if targetID == duplicateID {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "as duas pessoas já são o mesmo registro — nada a mesclar"}
	}

	resolvedTargetID, targetSnap, err := resolveTombstoneChain(func(id string) (*firestore.DocumentSnapshot, error) {
		return s.fs.Collection(pessoas.Collection).Doc(id).Get(ctx)
	}, targetID)
	if err != nil {
		return nil, err
	}
	resolvedDuplicateID, duplicateSnap, err := resolveTombstoneChain(func(id string) (*firestore.DocumentSnapshot, error) {
		return s.fs.Collection(pessoas.Collection).Doc(id).Get(ctx)
	}, duplicateID)
	if err != nil {
		return nil, err
	}
	if resolvedTargetID == resolvedDuplicateID {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "as duas pessoas já são o mesmo registro — nada a mesclar"}
	}

	// Classes UNIFORMES (reservas, agendamentos, voluntários, mesclagens
	// anteriores — A5/A5c/Passo 15): uma consulta por classe, fora de
	// transação (leitura pura) — a mesma tabela que a transação principal,
	// reconcileRound e medirResiduo percorrem.
	porClasse, err := lerClasses(s.fs, resolvedDuplicateID, func(q firestore.Query) *firestore.DocumentIterator {
		return q.Documents(ctx)
	})
	if err != nil {
		return nil, err
	}
	referencias := contarClasses(porClasse)

	membroTargetSnaps, err := s.fs.Collection(membros.Collection).
		Where("pessoaId", "==", resolvedTargetID).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	membroDuplicateSnaps, err := s.fs.Collection(membros.Collection).
		Where("pessoaId", "==", resolvedDuplicateID).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	// D7: a operadora nunca teve visibilidade de quantos logins ficariam
	// presos — informação legítima antes de confirmar.
	userSnaps, err := s.fs.Collection("users").
		Where("pessoaId", "==", resolvedDuplicateID).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	// Prescrições (A9): fora de classesUniformes (ramo de consolidação
	// próprio, Passo 18b), então o Preview conta pela MESMA via manual de
	// membros/logins — uma leitura extra, campo único em pessoaId.
	prescDuplicateSnaps, err := s.fs.Collection(atendimento.CollectionPrescricoes).
		Where("pessoaId", "==", resolvedDuplicateID).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}

	var membroTarget, membroDuplicate *membros.Membro
	if len(membroTargetSnaps) > 0 {
		membroTarget = membros.SnapToMembro(membroTargetSnaps[0])
	}
	if len(membroDuplicateSnaps) > 0 {
		membroDuplicate = membros.SnapToMembro(membroDuplicateSnaps[0])
	}

	consolida := membroTarget != nil && membroDuplicate != nil
	podeConcluirBool := true
	motivo := ""
	if err := podeConcluir(consolida, pr.Roles); err != nil {
		podeConcluirBool = false
		motivo = err.(*HTTPError).Message
	}

	mostrarCamposRestritos := pr.Roles["membros"] == membros.PapelSecretario
	if membroDuplicate != nil {
		referencias.Membros = 1
	}
	referencias.Logins = len(userSnaps)
	referencias.Prescricoes = len(prescDuplicateSnaps)

	return &MergePreview{
		Target:              snapToPessoa(targetSnap),
		Duplicate:           snapToPessoa(duplicateSnap),
		ResolvedTargetID:    resolvedTargetID,
		ResolvedDuplicateID: resolvedDuplicateID,
		ConsolidaMembro:     consolida,
		PodeConcluir:        podeConcluirBool,
		MotivoBloqueio:      motivo,
		Referencias:         referencias,
		MembroTarget:        membroResumoFromMembro(membroTarget, mostrarCamposRestritos),
		MembroDuplicate:     membroResumoFromMembro(membroDuplicate, mostrarCamposRestritos),
	}, nil
}

// Merge executa a mesclagem (POST /pessoas/merge). roles.gestao é checado
// ANTES de qualquer I/O; roles.membros == secretario só pode ser checado
// DENTRO da transaction, depois de ler os dois Membros — decidir se consolida
// exige a leitura (D15/R1-W4). Toda leitura acontece antes de qualquer
// escrita (exigência do client Go); erro retornado do closure aborta o
// RunTransaction sem commit, então "nenhuma escrita, nem parcial" sai de
// graça tanto para o 403 de consolidação quanto para o 409 do teto (D7).
func (s *Service) Merge(ctx context.Context, pr pessoas.Principal, p MergePessoasPayload) (*MergeResult, error) {
	if err := requireGestao(pr.Roles); err != nil {
		return nil, err
	}
	// Atalhos pré-I/O (testáveis com cliente nil, R1-B3/Step 17): ID ausente,
	// IDs crus idênticos e seletor de Name/Contact malformado não precisam de
	// leitura nenhuma para serem rejeitados. Endereco/AutorizaImagem NÃO entram
	// aqui — só são exigidos quando a operação consolida, o que só se sabe
	// depois de ler os dois Membros dentro da transaction (R1-W5).
	if err := requireIDs(p.TargetID, p.DuplicateID); err != nil {
		return nil, err
	}
	if p.TargetID == p.DuplicateID {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "as duas pessoas já são o mesmo registro — nada a mesclar"}
	}
	if !validOrigem(p.Name) {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "seletor de origem inválido para name — use \"target\" ou \"duplicate\""}
	}
	if !validOrigem(p.Contact) {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "seletor de origem inválido para contact — use \"target\" ou \"duplicate\""}
	}

	var result *MergeResult
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		// --- LEITURAS (todas antes de qualquer escrita) ---
		resolvedTargetID, targetSnap, err := resolveTombstoneChain(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, p.TargetID)
		if err != nil {
			return err
		}
		resolvedDuplicateID, duplicateSnap, err := resolveTombstoneChain(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, p.DuplicateID)
		if err != nil {
			return err
		}
		if resolvedTargetID == resolvedDuplicateID {
			return &HTTPError{Code: http.StatusBadRequest, Message: "as duas pessoas já são o mesmo registro — nada a mesclar"}
		}

		// Classes UNIFORMES, lidas DENTRO da transação — mesma tabela do
		// Preview/reconcileRound/medirResiduo (A5/A5c/Passo 15).
		porClasse, err := lerClasses(s.fs, resolvedDuplicateID, func(q firestore.Query) *firestore.DocumentIterator {
			return tx.Documents(q)
		})
		if err != nil {
			return err
		}
		membroTargetSnaps, err := tx.Documents(s.fs.Collection(membros.Collection).
			Where("pessoaId", "==", resolvedTargetID)).GetAll()
		if err != nil {
			return err
		}
		membroDuplicateSnaps, err := tx.Documents(s.fs.Collection(membros.Collection).
			Where("pessoaId", "==", resolvedDuplicateID)).GetAll()
		if err != nil {
			return err
		}
		// 5º write path (D4/Step 18): logins vinculados à duplicata precisam
		// reapontar para o target — mesclar duas Pessoas que ambas têm login
		// não pode deixar um uid órfão apontando pro tombstone.
		userSnaps, err := tx.Documents(s.fs.Collection("users").
			Where("pessoaId", "==", resolvedDuplicateID)).GetAll()
		if err != nil {
			return err
		}
		// now É ÚNICO para toda a transação (movido para cima do ponto
		// original, R2-W5: dois time.Now().UTC() no mesmo commit gravariam
		// updatedAt com instantes ligeiramente diferentes entre a
		// consolidação de prescrições e o resto).
		now := time.Now().UTC()

		// Ramo de consolidação de prescrições (A9, af-passes-prescricoes) —
		// fora de classesUniformes, mesmo motivo de membros (PSS-007:
		// unicidade da série ativo por pessoa). Faz as PRÓPRIAS leituras
		// (duas Where de campo único) porque não cabe no formato da tabela.
		prescTocadas, prescUpdates, passesExtra, prescAuditAction, prescAuditTarget, err :=
			s.consolidarPrescricoes(tx, resolvedTargetID, resolvedDuplicateID, now)
		if err != nil {
			return err
		}

		// --- DECISÕES (nenhuma escrita ainda) ---
		target := snapToPessoa(targetSnap)
		duplicate := snapToPessoa(duplicateSnap)

		var membroTarget, membroDuplicate *membros.Membro
		if len(membroTargetSnaps) > 0 {
			membroTarget = membros.SnapToMembro(membroTargetSnaps[0])
		}
		if len(membroDuplicateSnaps) > 0 {
			membroDuplicate = membros.SnapToMembro(membroDuplicateSnaps[0])
		}
		consolida := membroTarget != nil && membroDuplicate != nil

		if err := podeConcluir(consolida, pr.Roles); err != nil {
			return err
		}

		resolvedName, err := resolveOrigem(p.Name, target.Name, duplicate.Name)
		if err != nil {
			return err
		}
		resolvedPhone, err := resolveOrigem(p.Contact, target.Contact, duplicate.Contact)
		if err != nil {
			return err
		}

		// Plano de re-apontamento das classes UNIFORMES: dado puro,
		// deduplicado por documento (A5/Passo 16) — ainda não escreve nada.
		reapontadasTx, plano := planejarReapontamento(porClasse, resolvedTargetID, now)
		// Funde o plano do ramo de consolidação de prescrições (A9) — os
		// updates de prescricoes/{id} e os updates EXTRA de passes/{id}
		// (prescricaoId) via mesclarPlano, que dedupla por documento contra o
		// que planejarReapontamento já montou para `passes` (classesUniformes).
		plano = mesclarPlano(plano, prescUpdates)
		plano = mesclarPlano(plano, passesExtra)
		reapontadasTx.Prescricoes = prescTocadas

		membroWrites := 0
		if consolida {
			membroWrites = 2 // tx.Set do consolidado + tx.Delete do absorvido
		} else if membroDuplicate != nil {
			membroWrites = 1 // re-apontamento simples
		}
		nAudit := 1
		if membroWrites > 0 {
			nAudit = 2 // D10: audit "membro" sempre que o Membro foi tocado
		}
		if prescAuditAction != "" {
			nAudit++ // audit "prescricao" separado, mesmo idioma de D10 para membro
		}
		// contarOperacoes conta DOCUMENTOS DISTINTOS do plano (len(plano)) —
		// já inclui o ramo de consolidação de prescrições, fundido acima.
		// Não a soma das classes — Referencias conta por classe (R4), o teto
		// de operações conta por documento. Ver merge.go.
		total := contarOperacoes(len(plano), len(userSnaps), membroWrites, nAudit)
		if err := checkOperacaoTeto(total); err != nil {
			return err
		}

		// --- ESCRITAS ---
		target.Name = resolvedName
		target.NameFold = pessoas.FoldName(resolvedName)
		// DerivarContato é a ÚNICA fonte do valor gravado e das três chaves
		// (telefone-padrao-busca-final D1/D2; sucede a antiga função de duas chaves,
		// Architect D3 / harden R1-B1 de contato-whatsapp-pessoa): o contato
		// escolhido vai normalizado (E.164 se telefone canonizável) e
		// phoneKey/phoneKeyRev/usernameKey saem do mesmo ponto — esquecer uma
		// apagaria a chave do alvo em silêncio e o tornaria inencontrável.
		contatoDerivado := pessoas.DerivarContato(resolvedPhone)
		target.Contact = contatoDerivado.Contato
		target.PhoneKey = contatoDerivado.PhoneKey
		target.PhoneKeyRev = contatoDerivado.PhoneKeyRev
		target.UsernameKey = contatoDerivado.UsernameKey
		// D9: une também os uids dos userSnaps re-apontados abaixo — se um
		// users/{uid} apontava pra duplicata SEM que o uid estivesse em
		// duplicate.uids (drift já possível hoje), o merge não pode deixá-lo
		// órfão de toda Pessoa. target já está sendo escrito, então isto não
		// custa escrita adicional.
		userUIDs := make([]string, 0, len(userSnaps))
		for _, snap := range userSnaps {
			userUIDs = append(userUIDs, snap.Ref.ID)
		}
		target.Nicknames = unionDedupStrings(target.Nicknames, duplicate.Nicknames)
		target.UIDs = unionDedupStrings(unionDedupStrings(target.UIDs, duplicate.UIDs), userUIDs)
		target.Roles = pessoas.UnionRoles(target.Roles, duplicate.Roles)
		target.UpdatedAt = now
		if err := tx.Set(targetSnap.Ref, pessoas.PessoaData(target)); err != nil {
			return err
		}

		// Tombstone nasce com roles:{} e uids:[] explicitamente (R1-W3 +
		// R2-W10) — senão gestao:"admin" sobreviveria num registro morto, e o
		// uid ficaria vivo em dois documentos pessoas ao mesmo tempo, dando ao
		// usuário leitura do tombstone pela regra `uid in resource.data.uids`.
		duplicate.MergedInto = resolvedTargetID
		duplicate.MergedAt = &now
		duplicate.UpdatedAt = now
		duplicate.Roles = map[string]string{}
		duplicate.UIDs = []string{}
		if err := tx.Set(duplicateSnap.Ref, pessoas.PessoaData(duplicate)); err != nil {
			return err
		}

		// Re-apontamento das classes UNIFORMES — DEPOIS dos dois tx.Set acima.
		// Os conjuntos são disjuntos (ver a nota de não-colisão na entrada do
		// F10 em classesUniformes); a ordem aqui não decide o resultado, mas
		// escrever depois é o hábito mais seguro para o próximo leitor.
		if err := aplicarReapontamento(tx, plano); err != nil {
			return err
		}
		for _, snap := range userSnaps {
			if err := tx.Update(snap.Ref, []firestore.Update{
				{Path: "pessoaId", Value: resolvedTargetID},
			}); err != nil {
				return err
			}
		}

		var membroAuditAction, membroAuditTarget string
		switch {
		case consolida:
			consolidado := &membros.Membro{
				ID:           membroTarget.ID,
				PessoaID:     resolvedTargetID,
				DataRegistro: dataMaisAntiga(membroTarget.DataRegistro, membroDuplicate.DataRegistro),
				Renovacoes:   dedupRenovacoes(membroTarget.Renovacoes, membroDuplicate.Renovacoes),
				CreatedAt:    membroTarget.CreatedAt,
				CreatedBy:    membroTarget.CreatedBy,
				UpdatedAt:    now,
			}
			endereco, err := resolveOrigem(p.Endereco, membroTarget.Endereco, membroDuplicate.Endereco)
			if err != nil {
				return err
			}
			consolidado.Endereco = endereco
			telefoneMembro, err := resolveOrigem(p.TelefoneMembro, membroTarget.Telefone, membroDuplicate.Telefone)
			if err != nil {
				return err
			}
			consolidado.Telefone = pessoas.NormalizarContato(telefoneMembro)
			autorizaImagem, err := resolveOrigemBool(p.AutorizaImagem, membroTarget.AutorizaImagem, membroDuplicate.AutorizaImagem)
			if err != nil {
				return err
			}
			consolidado.AutorizaImagem = autorizaImagem

			if err := tx.Set(membroTargetSnaps[0].Ref, membros.MembroData(consolidado)); err != nil {
				return err
			}
			if err := tx.Delete(membroDuplicateSnaps[0].Ref); err != nil {
				return err
			}
			membroAuditAction = fmt.Sprintf("mesclagem: membro %s absorvido em %s (consolidação — dataRegistro %s, %d renovações)",
				membroDuplicateSnaps[0].Ref.ID, membroTarget.ID, consolidado.DataRegistro, len(consolidado.Renovacoes))
			membroAuditTarget = membroTarget.ID
		case membroDuplicate != nil:
			if err := tx.Update(membroDuplicateSnaps[0].Ref, []firestore.Update{
				{Path: "pessoaId", Value: resolvedTargetID},
				{Path: "updatedAt", Value: now},
			}); err != nil {
				return err
			}
			membroAuditAction = fmt.Sprintf("mesclagem: membro re-apontado de %q para %q", duplicate.Name, target.Name)
			membroAuditTarget = membroDuplicateSnaps[0].Ref.ID
		}

		// reapontadasTx.Logins vem de fora da tabela (classe à parte, R2-W2);
		// a frase de auditoria enumera as classes uniformes + logins a
		// partir da MESMA tabela que a rodada de reconciliação usa —
		// membros e prescrições NÃO entram aqui porque têm audit separado
		// cada (D10, estendido pela A9).
		reapontadasTx.Logins = len(userSnaps)
		pessoaAuditAction := fmt.Sprintf("mesclagem: %q (id %s) absorvida em %q — %s re-apontado(s)",
			duplicate.Name, resolvedDuplicateID, target.Name, fraseClasses(reapontadasTx, true, false))
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "pessoa", resolvedTargetID, pessoaAuditAction)); err != nil {
			return err
		}
		if membroWrites > 0 {
			if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
				audit.Data(pr.PessoaID, pr.Nome, "membro", membroAuditTarget, membroAuditAction)); err != nil {
				return err
			}
		}
		// Audit "prescricao" separado (mesmo idioma de D10 para membro) —
		// só quando o ramo de consolidação tocou alguma coisa (A9).
		if prescAuditAction != "" {
			if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
				audit.Data(pr.PessoaID, pr.Nome, "prescricao", prescAuditTarget, prescAuditAction)); err != nil {
				return err
			}
		}

		if membroDuplicate != nil {
			reapontadasTx.Membros = 1
		}
		result = &MergeResult{
			Target:              target,
			ResolvedTargetID:    resolvedTargetID,
			ResolvedDuplicateID: resolvedDuplicateID,
			Reapontadas:         reapontadasTx,
			ConsolidouMembro:    consolida,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	reapontadasSweep, residuo := s.reconcileSweep(
		ctx, pr, result.ResolvedTargetID, result.ResolvedDuplicateID)
	// somar é dirigida pela MESMA tabela de classesUniformes (Passo 15/16) —
	// acrescentar uma classe nunca exige achar um += perdido aqui.
	result.Reapontadas.somar(reapontadasSweep)
	result.Residuo = residuo
	return result, nil
}

// reconcileSweep fecha o phantom read do commit principal (D13/Risks §1): a
// transaction do Firestore trava os documentos LIDOS, não o predicado da
// query, então uma referência criada para a duplicata entre a leitura e o
// commit escapa do re-apontamento. Roda FORA da transaction principal, de
// propósito — é convergência eventual sobre um resíduo raro, não parte da
// atomicidade da mesclagem em si. Teto de 3 rodadas; o que não convergir é
// reportado como resíduo, nunca escondido. Erro de rodada é LOGADO antes do
// break (R2-W3/Analyst "erro não vira silêncio") — sem isso a única
// superfície seria um resíduo indistinguível de não-convergência normal.
func (s *Service) reconcileSweep(ctx context.Context, pr pessoas.Principal, targetID, duplicateID string) (reapontadas Referencias, residuo Referencias) {
	const maxRodadas = 3
	for rodada := 1; rodada <= maxRodadas; rodada++ {
		r, err := s.reconcileRound(ctx, pr, targetID, duplicateID, rodada)
		if err != nil {
			log.Printf("reconcileSweep: rodada %d falhou para target=%s duplicate=%s: %v", rodada, targetID, duplicateID, err)
			break
		}
		// somar é dirigida pela MESMA tabela de classesUniformes (Passo
		// 15/16) — acrescentar uma classe nunca exige achar um += perdido.
		reapontadas.somar(r)
		if r == (Referencias{}) {
			break // convergiu
		}
	}

	// Resíduo é a verdade-terreno após o loop, independente de por que ele
	// parou (convergência, teto de rodadas ou erro) — nunca inferido. Mede as
	// classes UNIFORMES a partir da MESMA tabela (Passo 15) — mais membros e
	// logins, que continuam tratados à parte (A5/R2-W2).
	for _, c := range classesUniformes {
		*c.contador(&residuo) = s.medirResiduo(ctx, c.consulta(s.fs, duplicateID), c.nome, targetID, duplicateID)
	}
	residuo.Logins = s.medirResiduo(ctx, s.fs.Collection("users").
		Where("pessoaId", "==", duplicateID), "logins", targetID, duplicateID)
	residuo.Membros = s.medirResiduo(ctx, s.fs.Collection(membros.Collection).
		Where("pessoaId", "==", duplicateID), "membros", targetID, duplicateID)
	// Prescrições (A9): resíduo é medido do mesmo jeito simples de
	// membros/logins — quantas prescrições AINDA apontam para duplicateID,
	// independente de status. Não precisa de consolidarPrescricoes aqui: a
	// pergunta é só "sobrou alguma?", não "qual é a série ativa?".
	residuo.Prescricoes = s.medirResiduo(ctx, s.fs.Collection(atendimento.CollectionPrescricoes).
		Where("pessoaId", "==", duplicateID), "prescricoes", targetID, duplicateID)
	return
}

// medirResiduo conta uma classe de referência que ainda aponta para a
// duplicata depois da varredura. Falha de query é LOGADA, nunca engolida.
//
// Antes deste conserto (achado da Fase 5) a medição era `if err == nil { … }`:
// query falhada deixava o campo no zero-value, e "resíduo zero por erro de
// medição" é indistinguível de "resíduo zero por convergência". Isso
// contrariava duas linhas do Analyst — "o resíduo é medido, não deduzido" e
// "erro não vira silêncio" — e era grave justamente no tipo `logins`, onde
// reportar zero indevidamente significa dizer "tudo certo" enquanto uma
// voluntária pode estar trancada fora do app: o silêncio indistinguível de
// sucesso que a P6 existe para acabar.
//
// LIMITAÇÃO CONSCIENTE, não descuido: o retorno continua 0 em erro, porque
// `MergeResult.Residuo` é `Referencias` (7 ints, F2/F10 acrescentaram três) —
// não há como dizer
// "desconhecido" no wire sem quebrar o contrato aprovado no Architect
// §API Contract. O remédio aqui é o mesmo padrão que a falha de RODADA já
// usa acima (log + segue): a mesclagem continua válida, e o operador de
// infra tem no log o sinal de que a contagem pode subestimar o real. Elevar
// isso a estado no wire é mudança de contrato — spec própria, não carona.
func (s *Service) medirResiduo(ctx context.Context, q firestore.Query, tipo, targetID, duplicateID string) int {
	snaps, err := q.Documents(ctx).GetAll()
	if err != nil {
		log.Printf("reconcileSweep: medição do resíduo de %s falhou para target=%s duplicate=%s: %v — a contagem reportada pode SUBESTIMAR o resíduo real",
			tipo, targetID, duplicateID, err)
		return 0
	}
	return len(snaps)
}

// reconcileRound roda uma única rodada da varredura: re-executa as queries de
// referência da duplicata — as cinco classes UNIFORMES de classesUniformes
// (reservas, agendamentos, os dois voluntários, mesclagens anteriores —
// F2/F10) mais logins e membro, tratados à parte — e re-aponta o que sobrou,
// tudo numa transaction que carrega o SEU PRÓPRIO doc de audit (R1-W1 —
// AD-002 não abre exceção para escrita de convergência). Rodada sem
// retardatária não escreve e não audita. Contadores são atribuídos DENTRO do
// closure (D18/R2-W5): o client re-executa o closure em contenção, e um
// contador de fora acumularia entre tentativas.
//
// Membro segue regra própria (D5): re-aponta no máximo UM, e só quando o
// target ainda não tem nenhum — re-apontar com o target já tendo membro
// criaria dois registros de filiação para a mesma pessoa (o mesmo estado que
// CreateMembro rejeita com 409). Membro retardatário bloqueado vira resíduo,
// não erro.
//
// Login re-apontado também precisa entrar em pessoas/{target}.uids — um
// login retardatário nunca esteve em pessoas/{dup}.uids (chegou depois da
// leitura da tx principal), então a união que ela fez não o alcança. Ler
// pessoas/{target} é leitura, então vem ANTES de qualquer escrita (regra do
// client Go) — só quando há login retardatário para unir.
func (s *Service) reconcileRound(ctx context.Context, pr pessoas.Principal, targetID, duplicateID string, rodada int) (reapontadas Referencias, err error) {
	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		// Classes UNIFORMES, lidas DENTRO da transação da rodada — mesma
		// tabela do Preview/transação principal/medirResiduo (A5/A5c/Passo 15).
		porClasse, err := lerClasses(s.fs, duplicateID, func(q firestore.Query) *firestore.DocumentIterator {
			return tx.Documents(q)
		})
		if err != nil {
			return err
		}
		userSnaps, err := tx.Documents(s.fs.Collection("users").
			Where("pessoaId", "==", duplicateID)).GetAll()
		if err != nil {
			return err
		}
		membroTargetSnaps, err := tx.Documents(s.fs.Collection(membros.Collection).
			Where("pessoaId", "==", targetID)).GetAll()
		if err != nil {
			return err
		}
		membroDuplicateSnaps, err := tx.Documents(s.fs.Collection(membros.Collection).
			Where("pessoaId", "==", duplicateID)).GetAll()
		if err != nil {
			return err
		}
		podeReapontarMembro := len(membroTargetSnaps) == 0 && len(membroDuplicateSnaps) > 0

		// now MOVIDO para cima (R2-W5, mesma razão do ajuste em Merge):
		// consolidarPrescricoes precisa de `now` para suas leituras/decisões
		// ANTES do curto-circuito de rodada vazia poder decidir corretamente
		// (linha abaixo depende de prescTocadas).
		now := time.Now().UTC()

		// Ramo de consolidação de prescrições (A9) — MESMA leitura e MESMA
		// lógica de Merge (consolidarPrescricoes faz as próprias leituras,
		// campo único em pessoaId). Precisa rodar aqui, e não só na
		// transação principal, pelo mesmo motivo que login/voluntário
		// precisam: uma prescrição criada para duplicateID DEPOIS do
		// read-set da tx principal ter sido capturado (phantom read, D13)
		// escapa do re-apontamento de lá.
		prescTocadas, prescUpdates, passesExtra, prescAuditAction, prescAuditTarget, err :=
			s.consolidarPrescricoes(tx, targetID, duplicateID, now)
		if err != nil {
			return err
		}

		// Curto-circuito de rodada vazia (R3-B1, lugar 7) — TABELA-DIRIGIDO:
		// toda classe uniforme deu zero E nada de membro/login/prescrição a
		// fazer. Sem isto, uma rodada cujo ÚNICO retardatário é uma classe
		// da tabela (ex.: um tombstone do F10, ou um voluntário do F2) OU
		// uma prescrição retardatária (A9) devolveria Referencias{} →
		// reconcileSweep leria isso como CONVERGÊNCIA e daria break → o
		// retardatário nunca seria re-apontado e viraria resíduo
		// PERMANENTE. Antes do F10 o guard enumerava reservaSnaps/
		// agendamentoSnaps/userSnaps manualmente; agora percorre porClasse,
		// que já cobre as classes da tabela sem precisar nomear cada uma
		// aqui — prescTocadas entra pela mesma razão que podeReapontarMembro.
		todasClassesZero := true
		for _, snaps := range porClasse {
			if len(snaps) > 0 {
				todasClassesZero = false
				break
			}
		}
		if todasClassesZero && len(userSnaps) == 0 && !podeReapontarMembro && prescTocadas == 0 {
			return nil
		}

		// Leitura de pessoas/{target} só quando há login a unir — leitura
		// antes de qualquer escrita, como a tx principal já respeita.
		var targetSnap *firestore.DocumentSnapshot
		if len(userSnaps) > 0 {
			targetSnap, err = tx.Get(s.fs.Collection(pessoas.Collection).Doc(targetID))
			if err != nil {
				return err
			}
		}

		// Plano de re-apontamento das classes UNIFORMES: dado puro,
		// deduplicado por documento (A5/Passo 16) — ainda não escreve nada.
		// `reapontadas` é o NAMED RETURN da função — atribuído DENTRO do
		// closure (D18/R2-W5): o client re-executa o closure em contenção, e
		// um contador de fora acumularia entre tentativas.
		var plano []docUpdate
		reapontadas, plano = planejarReapontamento(porClasse, targetID, now)
		// Funde o plano do ramo de consolidação de prescrições (A9) — mesma
		// dedup de Merge (mesclarPlano), pela mesma razão: um passe pode
		// precisar de pessoaId E prescricaoId no MESMO tx.Update.
		plano = mesclarPlano(plano, prescUpdates)
		plano = mesclarPlano(plano, passesExtra)
		reapontadas.Prescricoes = prescTocadas

		membroWrites := 0
		if podeReapontarMembro {
			membroWrites = 1
		}
		uidsUpdate := 0
		if len(userSnaps) > 0 {
			uidsUpdate = 1
		}
		nAudit := 1
		if prescAuditAction != "" {
			nAudit++ // audit "prescricao" separado, mesmo idioma de Merge (A9)
		}
		// contarOperacoesRodada conta DOCUMENTOS DISTINTOS do plano
		// (len(plano)) — já inclui o ramo de consolidação de prescrições,
		// fundido acima. Não a soma das classes — mesmo raciocínio de
		// contarOperacoes na transação principal (R4, merge.go).
		total := contarOperacoesRodada(len(plano), len(userSnaps), membroWrites, uidsUpdate, nAudit)
		if err := checkOperacaoTeto(total); err != nil {
			return err
		}

		if err := aplicarReapontamento(tx, plano); err != nil {
			return err
		}
		for _, snap := range userSnaps {
			if err := tx.Update(snap.Ref, []firestore.Update{
				{Path: "pessoaId", Value: targetID},
			}); err != nil {
				return err
			}
		}
		if len(userSnaps) > 0 {
			target := snapToPessoa(targetSnap)
			userUIDs := make([]string, 0, len(userSnaps))
			for _, snap := range userSnaps {
				userUIDs = append(userUIDs, snap.Ref.ID)
			}
			target.UIDs = unionDedupStrings(target.UIDs, userUIDs)
			target.UpdatedAt = now
			if err := tx.Update(targetSnap.Ref, []firestore.Update{
				{Path: "uids", Value: target.UIDs},
				{Path: "updatedAt", Value: now},
			}); err != nil {
				return err
			}
		}
		if podeReapontarMembro {
			if err := tx.Update(membroDuplicateSnaps[0].Ref, []firestore.Update{
				{Path: "pessoaId", Value: targetID},
				{Path: "updatedAt", Value: now},
			}); err != nil {
				return err
			}
		}

		reapontadas.Logins = len(userSnaps)
		reapontadas.Membros = membroWrites
		action := fmt.Sprintf("mesclagem: reconciliação rodada %d — %s re-apontado(s)",
			rodada, fraseClasses(reapontadas, true, true))
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(), audit.Data(pr.PessoaID, pr.Nome, "pessoa", targetID, action)); err != nil {
			return err
		}
		// Audit "prescricao" separado (mesma disciplina de Merge, A9) — só
		// quando o ramo de consolidação tocou alguma coisa nesta rodada.
		if prescAuditAction != "" {
			return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
				audit.Data(pr.PessoaID, pr.Nome, "prescricao", prescAuditTarget, prescAuditAction))
		}
		return nil
	})
	return
}
