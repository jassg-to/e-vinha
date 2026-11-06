package atendimento

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// validateTotalPrescrito garante totalPrescrito ≥ 1 (PSS-006). Não checa
// "inteiro" separadamente — o campo já é int no Go; um valor fracionário no
// JSON de entrada falha no próprio json.Decode antes de chegar aqui.
func validateTotalPrescrito(total int) error {
	if total < 1 {
		return &HTTPError{Code: http.StatusBadRequest, Message: "total prescrito deve ser pelo menos 1"}
	}
	return nil
}

// SPEC DIVERGENCE (Passo 12, mesmo precedente de LockBoundary/IsLockedAt em
// service.go ~L75): SerieAtivaDaPessoa, GatePodePrescrever e PrescricaoData
// são EXPORTADAS, não porque tasks.md/Architect.md pedissem maiúscula, mas
// porque todo teste do repo vive em `package atendimento_test` (pacote
// externo) — sem exportar, os casos que Passo 12 pede ("seleção da ativa",
// "403 para quem não é o actualVolunteer", "400 para agendamento não
// realizado ou sem voluntário efetivo") ficariam inalcançáveis sem emulator.
// Nenhum caller fora do pacote as usa; PrescricaoData ganhou o mesmo
// tratamento por simetria (testar a montagem do mapa sem tocar Firestore).

// SerieAtivaDaPessoa é o helper ÚNICO de "série ativa desta pessoa" (R2-BB) —
// chamado por CriarPrescricao (este arquivo), RegistrarPasse, ExcluirPasse
// (passe_service.go) e a fonte 2 do checkin (checkin_service.go). Filtra
// status == "ativo" && mergedInto == "" — duplicar esta condição em quatro
// lugares é como um deles esquece o filtro de tombstone e a ambiguidade que a
// consolidação da mesclagem existe para resolver volta (Prescricao.MergedInto,
// ver comentário do tipo em passes_types.go).
//
// Recebe []*Prescricao já convertidas (não snapshots crus): é o que torna a
// função testável sem emulator (nil client) — construir um
// *firestore.DocumentSnapshot em teste de unidade não é viável sem I/O real.
func SerieAtivaDaPessoa(prescricoes []*Prescricao) *Prescricao {
	for _, p := range prescricoes {
		if p.Status == PrescricaoStatusAtivo && p.MergedInto == "" {
			return p
		}
	}
	return nil
}

// SnapToPrescricao converte um DocumentSnapshot em *Prescricao. Name/Contact/
// PrescritoPorNome NÃO são lidos aqui — são join vivo, populados no momento
// da resposta (mesma disciplina de snapToAgendamento).
func SnapToPrescricao(snap *firestore.DocumentSnapshot) *Prescricao {
	p := &Prescricao{ID: snap.Ref.ID}
	data := snap.Data()
	if v, ok := data["appointmentId"].(string); ok {
		p.AppointmentID = v
	}
	if v, ok := data["pessoaId"].(string); ok {
		p.PessoaID = v
	}
	if v, ok := data["totalPrescrito"].(int64); ok {
		p.TotalPrescrito = int(v)
	}
	if v, ok := data["passesRecebidos"].(int64); ok {
		p.PassesRecebidos = int(v)
	}
	if v, ok := data["ultimoPasseEm"].(string); ok {
		p.UltimoPasseEm = v
	}
	if v, ok := data["status"].(string); ok {
		p.Status = v
	}
	if v, ok := data["mergedInto"].(string); ok {
		p.MergedInto = v
	}
	if v, ok := data["mergedAt"].(time.Time); ok {
		mergedAt := v
		p.MergedAt = &mergedAt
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
	return p
}

// PrescricaoData monta o mapa persistido em prescricoes/{id} (camelCase).
// Fonte da verdade do que é persistido — NÃO estão aqui, de propósito:
// name/contact/prescritoPorNome (join vivo, nunca snapshot).
func PrescricaoData(p *Prescricao) map[string]interface{} {
	data := map[string]interface{}{
		"appointmentId":   p.AppointmentID,
		"pessoaId":        p.PessoaID,
		"totalPrescrito":  p.TotalPrescrito,
		"passesRecebidos": p.PassesRecebidos,
		"ultimoPasseEm":   p.UltimoPasseEm,
		"status":          p.Status,
		"mergedInto":      p.MergedInto,
		"createdAt":       p.CreatedAt,
		"createdBy":       p.CreatedBy,
		"updatedAt":       p.UpdatedAt,
	}
	if p.MergedAt != nil {
		data["mergedAt"] = *p.MergedAt
	} else {
		data["mergedAt"] = nil
	}
	return data
}

// SnapToPasse converte um DocumentSnapshot em *Passe. Name/Contact NÃO são
// lidos aqui — join vivo, populados no momento da resposta.
//
// Vive NESTE arquivo (não em passe_service.go, Passo 5) porque
// ContextoParaPrescrever (abaixo) precisa dele para achar o passe avulso do
// dia — Passo 2 vem antes de Passo 5 na ordem de tasks.md. passe_service.go
// consome esta função pelo nome (mesmo pacote); não redefinir lá.
func SnapToPasse(snap *firestore.DocumentSnapshot) *Passe {
	p := &Passe{ID: snap.Ref.ID}
	data := snap.Data()
	if v, ok := data["pessoaId"].(string); ok {
		p.PessoaID = v
	}
	if v, ok := data["sessionDate"].(string); ok {
		p.SessionDate = v
	}
	if v, ok := data["prescricaoId"].(string); ok {
		p.PrescricaoID = v
	}
	if v, ok := data["appointmentId"].(string); ok {
		p.AppointmentID = v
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
	return p
}

// passeData monta o mapa persistido em passes/{id} (camelCase). NÃO estão
// aqui, de propósito: name/contact (join vivo, nunca snapshot).
func passeData(p *Passe) map[string]interface{} {
	return map[string]interface{}{
		"pessoaId":      p.PessoaID,
		"sessionDate":   p.SessionDate,
		"prescricaoId":  p.PrescricaoID,
		"appointmentId": p.AppointmentID,
		"createdAt":     p.CreatedAt,
		"createdBy":     p.CreatedBy,
		"updatedAt":     p.UpdatedAt,
	}
}

// GatePodePrescrever é o gate ÚNICO de identidade/estado para prescrever
// (PSS-004), pura e testável sem emulator — compartilhada por
// ContextoParaPrescrever (informativa: vira Motivo, nunca erro) e
// CriarPrescricao (bloqueante: o erro devolvido é o 400/403 da API). Duplicar
// esta condição nos dois lugares foi exatamente o tipo de divergência de
// texto que o eval da P10 pegou (AD-045) — motivo == err.Message sempre.
//
// PERMANECE PURA de propósito (sem leitura à Firestore aqui dentro): o
// chamador é responsável por já ter CANONICALIZADO ag.ActualVolunteerPessoaID
// antes de passar `ag` — decisão da dona, 2026-08-25, alinhando este gate com
// o gate irmão de SVC-009 (inscricao_service.go:97), o gate de trava
// (service.go:856) e o gancho AGD-009 (service.go ~L1044): os quatro
// comparam CANÔNICO contra CANÔNICO, nunca cru. Ver ContextoParaPrescrever e
// CriarPrescricao abaixo pela resolução via pessoas.ResolveChainSoft.
func GatePodePrescrever(ag *Agendamento, atorPessoaID string) (podePrescrever bool, motivo string, err error) {
	switch {
	case ag.Status != StatusRealizado:
		motivo = "o agendamento ainda não foi realizado"
		return false, motivo, &HTTPError{Code: http.StatusBadRequest, Message: motivo}
	case ag.ActualVolunteerPessoaID == "":
		motivo = "o agendamento não tem voluntário efetivo definido"
		return false, motivo, &HTTPError{Code: http.StatusBadRequest, Message: motivo}
	case atorPessoaID != ag.ActualVolunteerPessoaID:
		motivo = "só quem atendeu pode prescrever passes para este agendamento"
		return false, motivo, &HTTPError{Code: http.StatusForbidden, Message: motivo}
	default:
		return true, "", nil
	}
}

// ContextoParaPrescrever alimenta o formulário ANTES do submit
// (GET /prescricoes/contexto?appointmentId=) — leitura pura, mas recebe
// pr pessoas.Principal (não callerRoles) porque PodePrescrever compara
// pr.PessoaID com o actualVolunteerPessoaId do agendamento, e id de ator
// nunca vem por parâmetro solto fora do Principal (backend-go.md §4, A11c).
//
// Nome de método distinto do tipo de resposta (ContextoPrescricao) — R1-B3,
// mesmo pacote, mesmo namespace.
func (s *Service) ContextoParaPrescrever(ctx context.Context, pr pessoas.Principal, appointmentID string) (*ContextoPrescricao, error) {
	if err := requireAtendimento(pr.Roles); err != nil {
		return nil, err
	}

	agSnap, err := s.fs.Collection(collection).Doc(appointmentID).Get(ctx)
	if status.Code(err) == codes.NotFound {
		return nil, &HTTPError{Code: http.StatusNotFound, Message: "agendamento não encontrado"}
	}
	if err != nil {
		return nil, err
	}
	ag := snapToAgendamento(agSnap)

	// Herda do agendamento: RESOLVE a cadeia de mesclagem (A7) — o pessoaId
	// do agendamento pode apontar para um registro absorvido depois.
	canonicalPessoaID, pessoaSnap, err := resolveVinculoChain(func(id string) (*firestore.DocumentSnapshot, error) {
		return s.fs.Collection(pessoas.Collection).Doc(id).Get(ctx)
	}, ag.PessoaID)
	if err != nil {
		return nil, err
	}
	name, contact := pessoaIdentity(pessoaSnap)

	resultado := &ContextoPrescricao{
		PessoaID: canonicalPessoaID,
		Name:     name,
		Contact:  contact,
	}

	// Canonicaliza ActualVolunteerPessoaID ANTES do gate (mesma decisão do
	// comentário em GatePodePrescrever acima) — SOFT, cadeia irrecuperável
	// degrada para "" (ninguém é titular por aquele id), nunca vira erro
	// desta leitura informativa.
	canonicalActualVolunteerID, _, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
		return s.fs.Collection(pessoas.Collection).Doc(id).Get(ctx)
	}, ag.ActualVolunteerPessoaID)
	if err != nil {
		return nil, err
	}
	agGate := *ag
	agGate.ActualVolunteerPessoaID = canonicalActualVolunteerID
	resultado.PodePrescrever, resultado.Motivo, _ = GatePodePrescrever(&agGate, pr.PessoaID)

	prescricoesSnaps, err := s.fs.Collection(CollectionPrescricoes).
		Where("pessoaId", "==", canonicalPessoaID).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	prescricoes := make([]*Prescricao, 0, len(prescricoesSnaps))
	for _, snap := range prescricoesSnaps {
		prescricoes = append(prescricoes, SnapToPrescricao(snap))
	}
	if ativa := SerieAtivaDaPessoa(prescricoes); ativa != nil {
		ativa.Name, ativa.Contact = name, contact
		resultado.PrescricaoAtiva = ativa
	}

	today, err := todayToronto()
	if err != nil {
		return nil, err
	}
	passesSnaps, err := s.fs.Collection(CollectionPasses).
		Where("pessoaId", "==", canonicalPessoaID).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	for _, snap := range passesSnaps {
		passe := SnapToPasse(snap)
		if passe.SessionDate == today && passe.PrescricaoID == "" {
			passe.Name, passe.Contact = name, contact
			resultado.PasseAvulsoHoje = passe
			break
		}
	}

	return resultado, nil
}

// detalheCriacaoPrescricao monta a mensagem de audit da criação — mesmo
// idioma de detalheCriacao (service.go): nome vem do join da transação,
// nunca de campo persistido.
func detalheCriacaoPrescricao(p *Prescricao) string {
	return fmt.Sprintf("prescrição criada: %s — %d passe(s) prescrito(s)", p.Name, p.TotalPrescrito)
}

// detalheCancelamentoPrescricao monta a mensagem de audit do cancelamento.
func detalheCancelamentoPrescricao(p *Prescricao) string {
	return fmt.Sprintf("prescrição cancelada: %s (%d de %d passes recebidos)", p.Name, p.PassesRecebidos, p.TotalPrescrito)
}

// CriarPrescricao cria uma PrescricaoPasse a partir de um agendamento
// realizado (PSS-004/005/006). Uma transação só (A6): lê o agendamento,
// resolve a cadeia de mesclagem do pessoaId dele (A7 — resolve, não rejeita,
// ao contrário de RegistrarPasse via picker), lê as prescrições da pessoa
// para achar a série ativa anterior e, se pedido, o passe avulso do dia a
// vincular; escreve a prescrição nova, conclui a anterior ativa (PSS-007) e
// vincula o passe (PSS-015/016/017), tudo com audit no mesmo commit (AD-002).
//
// Comentário cruzado com CreateAgendamento (service.go ~L540) sobre a
// assimetria de tombstone: lá a criação REJEITA (id vem de picker que acabou
// de buscar, tombstone é corrida); aqui a criação RESOLVE (id vem do
// agendamento, um registro antigo cuja Pessoa pode ter sido mesclada depois)
// — foi Finding do eval da P10 (AD-045) exigir que os dois lados se citem.
func (s *Service) CriarPrescricao(ctx context.Context, pr pessoas.Principal, p CreatePrescricaoPayload) (*Prescricao, error) {
	if err := requireAtendimento(pr.Roles); err != nil {
		return nil, err
	}
	if err := validateTotalPrescrito(p.TotalPrescrito); err != nil {
		return nil, err
	}
	appointmentID := strings.TrimSpace(p.AppointmentID)
	if appointmentID == "" {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "agendamento é obrigatório"}
	}

	var novo *Prescricao
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		agSnap, err := tx.Get(s.fs.Collection(collection).Doc(appointmentID))
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "agendamento não encontrado"}
		}
		if err != nil {
			return err
		}
		ag := snapToAgendamento(agSnap)

		// Canonicaliza ActualVolunteerPessoaID ANTES do gate — segunda
		// leitura, mínima e parte do próprio gate (decisão da dona,
		// 2026-08-25: GatePodePrescrever compara sempre CANÔNICO contra
		// CANÔNICO, alinhado com o gate irmão de SVC-009 e com o gate de
		// trava/gancho AGD-009 em service.go). SOFT: cadeia irrecuperável
		// degrada para "" (ninguém é titular por aquele id), nunca vira erro.
		canonicalActualVolunteerID, _, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, ag.ActualVolunteerPessoaID)
		if err != nil {
			return err
		}
		agGate := *ag
		agGate.ActualVolunteerPessoaID = canonicalActualVolunteerID

		// Gate de identidade (PSS-004), logo após as leituras mínimas para
		// avaliá-lo corretamente. GatePodePrescrever é o MESMO gate (pura,
		// testável sem emulator) que ContextoParaPrescrever usa para montar
		// Motivo — aqui o erro é bloqueante.
		if _, _, err := GatePodePrescrever(&agGate, pr.PessoaID); err != nil {
			return err
		}

		// Herda do agendamento: RESOLVE a cadeia de mesclagem (A7) — o
		// pessoaId do agendamento pode apontar para um registro absorvido
		// depois de criado.
		canonicalPessoaID, pessoaSnap, err := resolveVinculoChain(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, ag.PessoaID)
		if err != nil {
			return err
		}
		name, contact := pessoaIdentity(pessoaSnap)

		prescricoesSnaps, err := tx.Documents(s.fs.Collection(CollectionPrescricoes).
			Where("pessoaId", "==", canonicalPessoaID)).GetAll()
		if err != nil {
			return err
		}
		prescricoes := make([]*Prescricao, 0, len(prescricoesSnaps))
		refsByID := map[string]*firestore.DocumentRef{}
		for _, snap := range prescricoesSnaps {
			prescricoes = append(prescricoes, SnapToPrescricao(snap))
			refsByID[snap.Ref.ID] = snap.Ref
		}
		// Helper ÚNICO de "série ativa desta pessoa" (R2-BB) — filtra
		// status == "ativo" && mergedInto == "".
		anteriorAtiva := SerieAtivaDaPessoa(prescricoes)

		// Passe avulso do dia a vincular (PSS-015/016/017) — REVALIDADO no
		// servidor: tem de ser avulso, da mesma pessoa canônica e de hoje.
		// Nunca confiar cegamente no id que veio do cliente (A9 nota de
		// dedupe não se aplica aqui — este passe ainda não tem prescricaoId).
		var passeSnap *firestore.DocumentSnapshot
		var passe *Passe
		vincularPasseID := strings.TrimSpace(p.VincularPasseID)
		if vincularPasseID != "" {
			passeSnap, err = tx.Get(s.fs.Collection(CollectionPasses).Doc(vincularPasseID))
			if status.Code(err) == codes.NotFound {
				return &HTTPError{Code: http.StatusBadRequest, Message: "passe a vincular não encontrado"}
			}
			if err != nil {
				return err
			}
			passe = SnapToPasse(passeSnap)
			today, err := todayToronto()
			if err != nil {
				return err
			}
			if passe.PrescricaoID != "" || passe.PessoaID != canonicalPessoaID || passe.SessionDate != today {
				return &HTTPError{Code: http.StatusBadRequest, Message: "o passe indicado não é elegível para vincular a esta prescrição"}
			}
		}

		now := time.Now().UTC()

		// PSS-007: conclui a série ativa anterior na MESMA transação, antes
		// de criar a nova — nunca duas ativas para a mesma pessoa.
		if anteriorAtiva != nil {
			if err := tx.Update(refsByID[anteriorAtiva.ID], []firestore.Update{
				{Path: "status", Value: PrescricaoStatusConcluida},
				{Path: "updatedAt", Value: now},
			}); err != nil {
				return err
			}
		}

		ref := s.fs.Collection(CollectionPrescricoes).NewDoc()
		novo = &Prescricao{
			ID:             ref.ID,
			AppointmentID:  appointmentID,
			PessoaID:       canonicalPessoaID,
			Name:           name,
			Contact:        contact,
			TotalPrescrito: p.TotalPrescrito,
			Status:         PrescricaoStatusAtivo,
			CreatedAt:      now,
			CreatedBy:      pr.PessoaID,
			UpdatedAt:      now,
		}

		// PSS-005/017: vinculação confirmada nasce com 1 recebido e a data
		// do passe como ultimoPasseEm; ausente/recusada nasce com 0 e "".
		if passe != nil {
			novo.PassesRecebidos = 1
			novo.UltimoPasseEm = passe.SessionDate
			// PSS-009: se o total já é 1, o próprio passe vinculado completa
			// a série na mesma transação que a criou — sem exceção para
			// esta porta de entrada.
			if novo.PassesRecebidos >= novo.TotalPrescrito {
				novo.Status = PrescricaoStatusConcluida
			}
		}

		if err := tx.Create(ref, PrescricaoData(novo)); err != nil {
			return err
		}

		if passe != nil {
			// Edita o passe avulso já existente para apontá-lo à série nova
			// (PSS-017) — único caminho fora da mesclagem em que um Passe é
			// editado in-place depois de criado.
			if err := tx.Update(passeSnap.Ref, []firestore.Update{
				{Path: "prescricaoId", Value: novo.ID},
			}); err != nil {
				return err
			}
		}

		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, entityTypePrescricao, ref.ID, detalheCriacaoPrescricao(novo)))
	})
	if err != nil {
		return nil, err
	}
	return novo, nil
}

// CancelarPrescricao cancela uma PrescricaoPasse ativa (PSS-018). Único patch
// aceito é {"status":"cancelado"} — validado ANTES da transação, mesmo padrão
// de UpdateAgendamento (service.go): status ausente e status null são os dois
// igualmente 400 (payload usa *string, não json.RawMessage — R1-N3, ver
// comentário do tipo em passes_types.go). Só a partir de status "ativo" —
// senão 409. Qualquer voluntário AF pode cancelar (sem gate de identidade, ao
// contrário de CriarPrescricao — A11c/A12).
func (s *Service) CancelarPrescricao(ctx context.Context, pr pessoas.Principal, id string, p PatchPrescricaoPayload) (*Prescricao, error) {
	if err := requireAtendimento(pr.Roles); err != nil {
		return nil, err
	}
	if p.Status == nil || *p.Status != PrescricaoStatusCancelado {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "único patch aceito é {\"status\":\"cancelado\"}"}
	}

	var atualizada *Prescricao
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(s.fs.Collection(CollectionPrescricoes).Doc(id))
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "prescrição não encontrada"}
		}
		if err != nil {
			return err
		}
		presc := SnapToPrescricao(snap)
		if presc.Status != PrescricaoStatusAtivo {
			return &HTTPError{Code: http.StatusConflict, Message: "só uma prescrição ativa pode ser cancelada"}
		}

		pessoaSnap, err := tx.Get(s.fs.Collection(pessoas.Collection).Doc(presc.PessoaID))
		if err != nil && status.Code(err) != codes.NotFound {
			return err
		}
		presc.Name, presc.Contact = pessoaIdentity(pessoaSnap)

		now := time.Now().UTC()
		presc.Status = PrescricaoStatusCancelado
		presc.UpdatedAt = now

		if err := tx.Update(snap.Ref, []firestore.Update{
			{Path: "status", Value: PrescricaoStatusCancelado},
			{Path: "updatedAt", Value: now},
		}); err != nil {
			return err
		}

		atualizada = presc
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, entityTypePrescricao, id, detalheCancelamentoPrescricao(presc)))
	})
	if err != nil {
		return nil, err
	}
	return atualizada, nil
}
