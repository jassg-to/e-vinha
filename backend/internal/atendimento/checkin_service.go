package atendimento

import (
	"context"
	"sort"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// SPEC DIVERGENCE (Passo 14, mesmo precedente de LockBoundary/IsLockedAt em
// service.go ~L75): Janela28Floor, ReferenciaVisibilidadeJanela,
// PrescricaoVisivelNaJanela, AvulsosDaFonte3, MaisRecentePorPessoa e as duas
// funções de ordenação são EXPORTADAS e extraídas de ListCheckin para que
// Passo 14 alcance a janela de 28 dias (nas duas variantes), a exclusão
// cruzada da fonte 3, a marcação de recebeuPasseHoje e a ordenação com
// fixtures em memória — todo teste do repo vive em `package atendimento_test`.
// Nenhum caller fora do pacote as usa.

// Janela28Floor devolve a data-piso da janela de visibilidade de PSS-003:
// dataLista − 28 dias, no fuso America/Toronto (mesma disciplina de
// walkinWindowFloor, mas relativa à data DA LISTA — não a "hoje" — porque
// Architect.md A4/A3 define a janela como `ultimoPasseEm ≥ D − 28 dias`).
func Janela28Floor(dataLista string) (string, error) {
	loc, err := time.LoadLocation(torontoTimezone)
	if err != nil {
		return "", err
	}
	d, err := time.ParseInLocation(dateLayout, dataLista, loc)
	if err != nil {
		return "", err
	}
	return d.AddDate(0, 0, -janela28Dias).Format(dateLayout), nil
}

const janela28Dias = 28

// ReferenciaVisibilidadeJanela devolve a data de referência da janela de
// PSS-003 para uma prescrição ativa: UltimoPasseEm se preenchido; senão a
// data (America/Toronto) de CreatedAt — "se nunca houve passe, a criação"
// (Analyst.md, tabela de edge cases).
func ReferenciaVisibilidadeJanela(p *Prescricao) (string, error) {
	if p.UltimoPasseEm != "" {
		return p.UltimoPasseEm, nil
	}
	loc, err := time.LoadLocation(torontoTimezone)
	if err != nil {
		return "", err
	}
	return p.CreatedAt.In(loc).Format(dateLayout), nil
}

// PrescricaoVisivelNaJanela combina as duas funções acima: true se a
// prescrição está dentro da janela de 28 dias (comparação LEXICAL entre
// strings YYYY-MM-DD, AD-040 — nunca parse de time.Time em outro fuso).
func PrescricaoVisivelNaJanela(p *Prescricao, janela28Floor string) (bool, error) {
	referencia, err := ReferenciaVisibilidadeJanela(p)
	if err != nil {
		return false, err
	}
	return referencia >= janela28Floor, nil
}

// AvulsosDaFonte3 aplica a exclusão cruzada com a fonte 1 (PSS-001: um passe
// avulso cujo appointmentId é de um agendamento JÁ listado sai daqui — nasceu
// do caminho do agendamento, sem série ativa a vincular) e o dedupe por
// pessoaId (R1-W1: duas entradas da mesma pessoa não aparecem duas vezes; o
// mais recente por CreatedAt vence, a duplicata fica visível só no
// histórico). Devolve um avulso representante por pessoa.
func AvulsosDaFonte3(passesHoje []*Passe, agendamentoIDs map[string]bool) []*Passe {
	avulsoPorPessoa := map[string]*Passe{}
	for _, passe := range passesHoje {
		if passe.PrescricaoID != "" {
			continue
		}
		if passe.AppointmentID != "" && agendamentoIDs[passe.AppointmentID] {
			continue
		}
		if atual, ok := avulsoPorPessoa[passe.PessoaID]; !ok || passe.CreatedAt.After(atual.CreatedAt) {
			avulsoPorPessoa[passe.PessoaID] = passe
		}
	}
	avulsos := make([]*Passe, 0, len(avulsoPorPessoa))
	for _, passe := range avulsoPorPessoa {
		avulsos = append(avulsos, passe)
	}
	return avulsos
}

// MaisRecentePorPessoa devolve, por pessoaId, o passe mais recente (por
// CreatedAt) entre os passes de hoje — usado para recebeuPasseHoje/
// passeHojeId nas TRÊS fontes (decisão do bônus; R1-W1 no desempate).
func MaisRecentePorPessoa(passesHoje []*Passe) map[string]*Passe {
	maisRecente := map[string]*Passe{}
	for _, passe := range passesHoje {
		if atual, ok := maisRecente[passe.PessoaID]; !ok || passe.CreatedAt.After(atual.CreatedAt) {
			maisRecente[passe.PessoaID] = passe
		}
	}
	return maisRecente
}

// OrdenarItensAgendamento ordena in-place: por slot (slotOrder), depois
// createdAt — mesmo critério de ListAgendamentos.
func OrdenarItensAgendamento(itens []*CheckinItem) {
	sort.Slice(itens, func(i, j int) bool {
		ai, aj := itens[i].Agendamento, itens[j].Agendamento
		oi, oj := slotOrder(ai.Slot), slotOrder(aj.Slot)
		if oi != oj {
			return oi < oj
		}
		return ai.CreatedAt.Before(aj.CreatedAt)
	})
}

// OrdenarItensPorNome ordena in-place por Name — usado para o grupo
// prescrições+avulsos (agendamentos por slot, "depois prescrições e avulsos
// por nome", tasks.md Passo 8).
func OrdenarItensPorNome(itens []*CheckinItem) {
	sort.Slice(itens, func(i, j int) bool {
		return itens[i].Name < itens[j].Name
	})
}

// ListCheckin monta a lista de check-in unificada de GET /checkin?date=D
// (A10) — três fontes numa resposta só, join de identidade em lote e
// ordenação (agendamentos por slot, depois prescrições e avulsos por nome).
//
// As QUATRO consultas desta mordida (A3, todas campo único, zero índice
// composto): agendamentos where date==D (fonte 1); prescricoes where
// status==ativo (base da fonte 2 — a janela de 28 dias de PSS-003 é filtrada
// em Go, não na query); passes where sessionDate==D (fonte 3 +
// recebeuPasseHoje + os ids de série concluída-hoje). A quinta "consulta" da
// fonte 2 (a série concluída na própria data D) NÃO é um Where novo — é um
// GetAll por referência de documento sobre os prescricaoId encontrados nos
// passes de hoje, o mesmo idioma de RegistrarPasse ao ler a série alvo.
func (s *Service) ListCheckin(ctx context.Context, callerRoles map[string]string, date string) ([]*CheckinItem, error) {
	if err := requireAtendimento(callerRoles); err != nil {
		return nil, err
	}

	// Fonte 1: TODOS os agendamentos da data D, SEM filtro de status
	// (R2-BA). PSS-001 nomeia agendado/confirmado/walk-in como quem é
	// ESPERADO, não o que a tela mostra — filtrar aqui apagaria o
	// emergencial (nasce realizado), o desfazer de "não compareceu" e o
	// atalho de remarcação.
	agSnaps, err := s.fs.Collection(collection).Where("date", "==", date).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	agendamentos := make([]*Agendamento, 0, len(agSnaps))
	agendamentoIDs := map[string]bool{}
	for _, snap := range agSnaps {
		ag := snapToAgendamento(snap)
		agendamentos = append(agendamentos, ag)
		agendamentoIDs[ag.ID] = true
	}

	// Base da fonte 2: prescrições ativo, em qualquer data — a janela de 28
	// dias (PSS-003) é filtrada em Go abaixo, não na query.
	prescAtivasSnaps, err := s.fs.Collection(CollectionPrescricoes).
		Where("status", "==", PrescricaoStatusAtivo).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}

	// Fonte 3 + recebeuPasseHoje + a extensão da fonte 2 (R1-B2): todos os
	// passes com sessionDate==D.
	passesHojeSnaps, err := s.fs.Collection(CollectionPasses).
		Where("sessionDate", "==", date).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	passesHoje := make([]*Passe, 0, len(passesHojeSnaps))
	for _, snap := range passesHojeSnaps {
		passesHoje = append(passesHoje, SnapToPasse(snap))
	}

	// PSS-003: janela de 28 dias sobre a data da LISTA (D), não "hoje" —
	// filtra as ativas ANTES de decidir a extensão do R1-B2 abaixo. Status
	// NUNCA muda por isto (PSS-003 é explícito): só a visibilidade.
	janelaFloor, err := Janela28Floor(date)
	if err != nil {
		return nil, err
	}
	prescricoesPorID := map[string]*Prescricao{}
	for _, snap := range prescAtivasSnaps {
		p := SnapToPrescricao(snap)
		visivel, err := PrescricaoVisivelNaJanela(p, janelaFloor)
		if err != nil {
			return nil, err
		}
		if !visivel {
			continue
		}
		prescricoesPorID[p.ID] = p
	}

	// R1-B2: a série concluída NA PRÓPRIA DATA D também entra na fonte 2,
	// AINDA QUE a janela de 28 dias já a tivesse excluído (ela acabou de
	// concluir HOJE, então está sempre dentro da janela na prática — mas a
	// via de entrada é esta, não a checagem acima). Sem isso ela some da
	// tela no instante em que o passe que a completa é registrado, levando
	// junto o único caminho de desfazer (o passe está vinculado, não
	// avulso, então não reaparece pela fonte 3). GetAll por referência de
	// documento sobre os prescricaoId vistos hoje — não uma quinta forma de
	// Where.
	concluidasHojeIDs := map[string]bool{}
	for _, passe := range passesHoje {
		if passe.PrescricaoID == "" {
			continue
		}
		if _, jaTem := prescricoesPorID[passe.PrescricaoID]; jaTem {
			continue
		}
		concluidasHojeIDs[passe.PrescricaoID] = true
	}
	if len(concluidasHojeIDs) > 0 {
		refs := make([]*firestore.DocumentRef, 0, len(concluidasHojeIDs))
		for id := range concluidasHojeIDs {
			refs = append(refs, s.fs.Collection(CollectionPrescricoes).Doc(id))
		}
		snaps, err := s.fs.GetAll(ctx, refs)
		if err != nil {
			return nil, err
		}
		for _, snap := range snaps {
			if !snap.Exists() {
				continue
			}
			p := SnapToPrescricao(snap)
			if p.Status != PrescricaoStatusConcluida {
				// Defensivo: só concluida entra por esta via (cancelado não
				// é fonte de vinculação nova e não é reexibido aqui).
				continue
			}
			prescricoesPorID[p.ID] = p
		}
	}

	// mergedInto == "" filtra a fonte 2 inteira (R2-BB) — série absorvida
	// por consolidação não aparece na porta, mesmo com status == ativo.
	prescricoesFonte2 := make([]*Prescricao, 0, len(prescricoesPorID))
	for _, p := range prescricoesPorID {
		if p.MergedInto != "" {
			continue
		}
		prescricoesFonte2 = append(prescricoesFonte2, p)
	}

	// Fonte 3: exclusão cruzada + dedupe por pessoa (PSS-001, R1-W1) — ver
	// AvulsosDaFonte3.
	passesAvulsos := AvulsosDaFonte3(passesHoje, agendamentoIDs)

	// Join de identidade em lote, ATRAVESSANDO A CADEIA de mesclagem (mesmo
	// padrão de ListAgendamentos) — reúne os pessoaId das três fontes num
	// conjunto só antes de resolver. Agendamentos também trazem os dois ids
	// de voluntário (join vivo, não persistido — mesmo motivo de
	// ListAgendamentos): sem isso, "Realizado por"/"Voluntário previsto" e a
	// checagem de trava (que lê ActualVolunteerName) ficam vazios na
	// Recepção, mesmo com o id presente.
	idSet := map[string]bool{}
	for _, a := range agendamentos {
		if a.PessoaID != "" {
			idSet[a.PessoaID] = true
		}
		if a.PlannedVolunteerPessoaID != "" {
			idSet[a.PlannedVolunteerPessoaID] = true
		}
		if a.ActualVolunteerPessoaID != "" {
			idSet[a.ActualVolunteerPessoaID] = true
		}
	}
	for _, p := range prescricoesFonte2 {
		idSet[p.PessoaID] = true
	}
	for _, passe := range passesAvulsos {
		idSet[passe.PessoaID] = true
	}
	idList := make([]string, 0, len(idSet))
	for id := range idSet {
		idList = append(idList, id)
	}
	resolved, err := pessoas.ResolveChainBatch(func(batchIDs []string) ([]*firestore.DocumentSnapshot, error) {
		refs := make([]*firestore.DocumentRef, len(batchIDs))
		for i, id := range batchIDs {
			refs[i] = s.fs.Collection(pessoas.Collection).Doc(id)
		}
		return s.fs.GetAll(ctx, refs)
	}, idList)
	if err != nil {
		return nil, err
	}
	identidade := func(pessoaID string) (name, contact string) {
		return pessoaIdentity(resolved[pessoaID].Snap)
	}
	// nomeVoluntario devolve "" para id vazio (sem voluntário) — mesmo
	// guard de ListAgendamentos (R2-N2): sem ele, "sem voluntário" e
	// "voluntário irrecuperável" colapsariam no mesmo par vazio.
	nomeVoluntario := func(id string) string {
		if id == "" {
			return ""
		}
		nome, _ := pessoaIdentity(resolved[id].Snap)
		return nome
	}

	// recebeuPasseHoje/passeHojeId (decisão do bônus): por pessoaId
	// canônico, sobre as TRÊS fontes.
	maisRecentePorPessoa := MaisRecentePorPessoa(passesHoje)

	agora := time.Now()
	itensAgendamento := make([]*CheckinItem, 0, len(agendamentos))
	for _, ag := range agendamentos {
		ag.Name, ag.Contact = identidade(ag.PessoaID)
		ag.PlannedVolunteerName = nomeVoluntario(ag.PlannedVolunteerPessoaID)
		ag.ActualVolunteerName = nomeVoluntario(ag.ActualVolunteerPessoaID)
		ag.Locked = IsLockedAt(ag, agora)
		item := &CheckinItem{
			Tipo:        "agendamento",
			PessoaID:    ag.PessoaID,
			Name:        ag.Name,
			Contact:     ag.Contact,
			Agendamento: ag,
		}
		if passe, ok := maisRecentePorPessoa[ag.PessoaID]; ok {
			item.RecebeuPasseHoje = true
			item.PasseHojeID = passe.ID
		}
		itensAgendamento = append(itensAgendamento, item)
	}
	OrdenarItensAgendamento(itensAgendamento)

	itensNomeados := make([]*CheckinItem, 0, len(prescricoesFonte2)+len(passesAvulsos))
	for _, presc := range prescricoesFonte2 {
		presc.Name, presc.Contact = identidade(presc.PessoaID)
		item := &CheckinItem{
			Tipo:       "prescricao",
			PessoaID:   presc.PessoaID,
			Name:       presc.Name,
			Contact:    presc.Contact,
			Prescricao: presc,
		}
		if passe, ok := maisRecentePorPessoa[presc.PessoaID]; ok {
			item.RecebeuPasseHoje = true
			item.PasseHojeID = passe.ID
		}
		itensNomeados = append(itensNomeados, item)
	}
	for _, passe := range passesAvulsos {
		passe.Name, passe.Contact = identidade(passe.PessoaID)
		item := &CheckinItem{
			Tipo:     "passeAvulso",
			PessoaID: passe.PessoaID,
			Name:     passe.Name,
			Contact:  passe.Contact,
			Passe:    passe,
			// RecebeuPasseHoje é sempre true aqui (o item É um passe de
			// hoje), mas PasseHojeID segue o mesmo mais-recente-vence de
			// maisRecentePorPessoa (R1-W1) — pode divergir do id deste
			// item quando a pessoa tem mais de um passe hoje.
			RecebeuPasseHoje: true,
		}
		if maisRecente, ok := maisRecentePorPessoa[passe.PessoaID]; ok {
			item.PasseHojeID = maisRecente.ID
		} else {
			item.PasseHojeID = passe.ID
		}
		itensNomeados = append(itensNomeados, item)
	}
	OrdenarItensPorNome(itensNomeados)

	itens := make([]*CheckinItem, 0, len(itensAgendamento)+len(itensNomeados))
	itens = append(itens, itensAgendamento...)
	itens = append(itens, itensNomeados...)
	return itens, nil
}
