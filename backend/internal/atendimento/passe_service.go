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
	"github.com/jassg-to/e-vinha/backend/internal/carga"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// SPEC DIVERGENCE (Passo 13, mesmo precedente de LockBoundary/IsLockedAt em
// service.go ~L75 e de GatePodePrescrever/SerieAtivaDaPessoa em
// prescricao_service.go): ValidateSessionDate, FormaPasse (+ discriminador)
// e RecalcularUltimoPasseEm são EXPORTADOS para que Passo 13 alcance a janela
// de datas, as três formas de payload e o recálculo sem emulator — todo teste
// do repo vive em `package atendimento_test`. Nenhum caller fora do pacote
// os usa.

// ValidateSessionDate valida o formato e a janela [hoje-15d, hoje] de
// sessionDate (PSS-011) — reusa walkinWindowFloor/todayToronto (service.go),
// mesma janela do walk-in (BR-AF-AGD-004), texto-espelho (Architect.md
// §Contrato de API).
//
// Mantida EXPORTADA, intacta em assinatura, texto e comportamento — é a
// fachada que os testes de fora do pacote exercitam (TestValidateSessionDate_*
// em passe_service_test.go). Delega para validarSessionDate com
// carga.Politica{} (zero value = tudo aplicado), então a delegação não muda
// nada para quem já a usa (specs/archive/2026-09-05-importacao-dados-reais-2026, Architect.md §D4).
func ValidateSessionDate(sessionDate string) error {
	return validarSessionDate(sessionDate, carga.Politica{})
}

// validarSessionDate é ValidateSessionDate com a política de guardas de data
// do caminho de carga histórica. BR-AF-PSS-011 é suspendível SÓ no ramo do
// passado (R2-F1/R2-F6, mesma forma canônica do Passo 11): formato e infra
// (walkinWindowFloor/todayToronto) nunca são suspensíveis — propagam ANTES da
// comparação de janela — e o limite futuro (sessionDate > today) também
// nunca é, para que a carga histórica não passe a aceitar data futura.
func validarSessionDate(sessionDate string, pol carga.Politica) error {
	if err := validateDateFormat(sessionDate); err != nil {
		return err // formato: NUNCA suspensível
	}
	floor, err := walkinWindowFloor()
	if err != nil {
		return err // infra: NUNCA suspensível
	}
	today, err := todayToronto()
	if err != nil {
		return err // infra: NUNCA suspensível
	}
	if sessionDate > today { // futuro: NUNCA suspensível
		return &HTTPError{Code: http.StatusBadRequest, Message: "a data da sessão aceita até 15 dias atrás até hoje"}
	}
	if sessionDate < floor && !pol.Suspensa("BR-AF-PSS-011") { // passado: suspensível
		return &HTTPError{Code: http.StatusBadRequest, Message: "a data da sessão aceita até 15 dias atrás até hoje"}
	}
	return nil
}

// FormaPasse discrimina qual das três formas de POST /passes o payload
// representa (Architect.md §Contrato de API).
type FormaPasse int

const (
	FormaInvalida    FormaPasse = iota
	FormaPessoa                 // "Nova pessoa para passe": pessoaId + sessionDate
	FormaPrescricao             // "Recebeu passe" em prescrição: prescricaoId + sessionDate
	FormaAgendamento            // "Recebeu passe" em agendamento: appointmentId + sessionDate
)

// DiscriminarFormaPasse decide a forma pelo que vem preenchido. Precedência
// quando mais de um discriminador vem preenchido (não deveria acontecer pela
// UI, que só manda um por vez): prescricaoId > appointmentId > pessoaId —
// nomear uma série é o sinal mais específico que a chamada pode dar.
func DiscriminarFormaPasse(p CreatePassePayload) FormaPasse {
	switch {
	case strings.TrimSpace(p.PrescricaoID) != "":
		return FormaPrescricao
	case strings.TrimSpace(p.AppointmentID) != "":
		return FormaAgendamento
	case strings.TrimSpace(p.PessoaID) != "":
		return FormaPessoa
	default:
		return FormaInvalida
	}
}

// RecalcularUltimoPasseEm devolve a MAIOR sessionDate entre os passes dados,
// desempate por createdAt (A4) — "" se a lista é vazia. Usado por
// ExcluirPasse (recalcula sobre os passes restantes da série) e por
// RegistrarPasse (compara o novo passe contra o valor já persistido).
func RecalcularUltimoPasseEm(passes []*Passe) string {
	var melhor *Passe
	for _, p := range passes {
		if melhor == nil ||
			p.SessionDate > melhor.SessionDate ||
			(p.SessionDate == melhor.SessionDate && p.CreatedAt.After(melhor.CreatedAt)) {
			melhor = p
		}
	}
	if melhor == nil {
		return ""
	}
	return melhor.SessionDate
}

// PrescricaoFoiSobrepostaPorMaisRecente reporta se existe, entre todas as
// prescrições da MESMA pessoa, alguma com CreatedAt DEPOIS da de alvo —
// "mais recente" por criação, não por status (uma sucessora já cancelada
// ainda conta). Usado por ExcluirPasse (F2, achado residual da Fase 5,
// BR-AF-PSS-014): só a prescrição vigente (a mais recente da pessoa) pode
// reabrir ao se excluir um dos seus passes.
func PrescricaoFoiSobrepostaPorMaisRecente(alvo *Prescricao, todasDaPessoa []*Prescricao) bool {
	for _, p := range todasDaPessoa {
		if p.ID == alvo.ID {
			continue
		}
		if p.CreatedAt.After(alvo.CreatedAt) {
			return true
		}
	}
	return false
}

// SnapToPasse, passeData: ver prescricao_service.go (Passo 2 já as define —
// ContextoParaPrescrever precisa delas antes deste arquivo existir, na ordem
// do tasks.md). Não redefinir aqui.

func detalheCriacaoPasse(p *Passe) string {
	origem := "avulso"
	if p.PrescricaoID != "" {
		origem = "vinculado à série " + p.PrescricaoID
	}
	return fmt.Sprintf("passe registrado: %s — sessão %s (%s)", p.Name, p.SessionDate, origem)
}

func detalheExclusaoPasse(p *Passe) string {
	return fmt.Sprintf("passe excluído: %s — sessão %s", p.Name, p.SessionDate)
}

// RegistrarPasse cria um Passe nas três formas do contrato (A6/A7), aplicando
// a regra de vinculação UNIFORME por pessoa (R1-B5, correção do harden):
// sempre que a chamada não nomeia uma série (pessoaId OU appointmentId — não
// só o caminho do agendamento, como PSS-019 enunciava sozinho), a transação
// procura a série `ativo` daquela pessoa e vincula se existir; só nasce
// avulso quando ela não tem nenhuma. Sem isso, a pessoa com série ativa
// OCULTA pela janela de 28 dias (PSS-003) que aparece na porta receberia
// passe avulso e a série ficaria parada para sempre — a janela de
// visibilidade viraria cancelamento silencioso.
func (s *Service) RegistrarPasse(ctx context.Context, pr pessoas.Principal, p CreatePassePayload) (*Passe, error) {
	if err := requireAtendimento(pr.Roles); err != nil {
		return nil, err
	}
	if err := validarSessionDate(p.SessionDate, s.politica); err != nil {
		return nil, err
	}
	forma := DiscriminarFormaPasse(p)
	if forma == FormaInvalida {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "informe pessoaId, prescricaoId ou appointmentId"}
	}

	var novo *Passe
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		var canonicalPessoaID string
		var pessoaSnap *firestore.DocumentSnapshot
		var appointmentID string
		var prescricaoRef *firestore.DocumentRef
		var prescricaoAtual *Prescricao

		switch forma {
		case FormaPessoa:
			// "Nova pessoa para passe": pessoaId vem do PessoaPicker que
			// acabou de buscar — tombstone é corrida, REJEITA (A7), mesmo
			// texto e mesma política de CreateAgendamento/CreateReserva/
			// CreateMembro.
			id := strings.TrimSpace(p.PessoaID)
			snap, err := tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
			if status.Code(err) == codes.NotFound {
				return &HTTPError{Code: http.StatusBadRequest, Message: "pessoa não encontrada"}
			}
			if err != nil {
				return err
			}
			if pessoas.MergedIntoFromSnap(snap) != "" {
				return &HTTPError{Code: http.StatusBadRequest, Message: "esta pessoa foi mesclada com outra; busque novamente"}
			}
			canonicalPessoaID = id
			pessoaSnap = snap

		case FormaAgendamento:
			// "Recebeu passe" num item de agendamento (PSS-019): registro
			// antigo, cuja Pessoa pode ter sido mesclada depois — RESOLVE (A7).
			appointmentID = strings.TrimSpace(p.AppointmentID)
			agSnap, err := tx.Get(s.fs.Collection(collection).Doc(appointmentID))
			if status.Code(err) == codes.NotFound {
				return &HTTPError{Code: http.StatusBadRequest, Message: "agendamento não encontrado"}
			}
			if err != nil {
				return err
			}
			ag := snapToAgendamento(agSnap)
			canonicalPessoaID, pessoaSnap, err = resolveVinculoChain(func(id string) (*firestore.DocumentSnapshot, error) {
				return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
			}, ag.PessoaID)
			if err != nil {
				return err
			}

		case FormaPrescricao:
			// "Recebeu passe" numa entrada de prescrição: pessoaId sai da
			// série (ignorado se enviado no corpo).
			prescricaoID := strings.TrimSpace(p.PrescricaoID)
			prescSnap, err := tx.Get(s.fs.Collection(CollectionPrescricoes).Doc(prescricaoID))
			if status.Code(err) == codes.NotFound {
				return &HTTPError{Code: http.StatusBadRequest, Message: "prescrição não encontrada"}
			}
			if err != nil {
				return err
			}
			presc := SnapToPrescricao(prescSnap)
			if presc.Status != PrescricaoStatusAtivo || presc.MergedInto != "" {
				return &HTTPError{Code: http.StatusConflict, Message: "só uma prescrição ativa pode receber passe"}
			}
			prescricaoRef = prescSnap.Ref
			prescricaoAtual = presc
			canonicalPessoaID = presc.PessoaID
			// Leitura defensiva/soft: a Pessoa da série já foi validada na
			// criação da prescrição; se sumiu depois, degrada para
			// placeholder em vez de falhar a transação (mesmo idioma de
			// ResolveChainSoft já usado em UpdateAgendamento).
			_, pessoaSnap, err = pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
				return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
			}, canonicalPessoaID)
			if err != nil {
				return err
			}
		}

		name, contact := pessoaIdentity(pessoaSnap)

		// Regra de vinculação UNIFORME por pessoa (R1-B5): só entra quando a
		// chamada NÃO nomeou uma série (FormaPessoa ou FormaAgendamento).
		// Helper ÚNICO de "série ativa desta pessoa" (R2-BB) — mesmo de
		// CriarPrescricao e ExcluirPasse.
		if prescricaoRef == nil {
			snaps, err := tx.Documents(s.fs.Collection(CollectionPrescricoes).
				Where("pessoaId", "==", canonicalPessoaID)).GetAll()
			if err != nil {
				return err
			}
			prescricoes := make([]*Prescricao, 0, len(snaps))
			refsByID := map[string]*firestore.DocumentRef{}
			for _, snap := range snaps {
				prescricoes = append(prescricoes, SnapToPrescricao(snap))
				refsByID[snap.Ref.ID] = snap.Ref
			}
			if ativa := SerieAtivaDaPessoa(prescricoes); ativa != nil {
				prescricaoAtual = ativa
				prescricaoRef = refsByID[ativa.ID]
			}
		}

		now := time.Now().UTC()
		ref := s.fs.Collection(CollectionPasses).NewDoc()
		novo = &Passe{
			ID:            ref.ID,
			PessoaID:      canonicalPessoaID,
			Name:          name,
			Contact:       contact,
			SessionDate:   p.SessionDate,
			AppointmentID: appointmentID,
			CreatedAt:     now,
			CreatedBy:     pr.PessoaID,
			UpdatedAt:     now,
		}
		if prescricaoRef != nil {
			novo.PrescricaoID = prescricaoAtual.ID
		}

		if err := tx.Create(ref, passeData(novo)); err != nil {
			return err
		}

		if prescricaoRef != nil {
			// Contador LIDO-E-ESCRITO (lido + 1), NUNCA firestore.Increment
			// (A6): a decisão de concluir depende do valor resultante nesta
			// mesma operação.
			recebidos := prescricaoAtual.PassesRecebidos + 1
			novoStatus := prescricaoAtual.Status
			if recebidos >= prescricaoAtual.TotalPrescrito {
				// PSS-009: conclui automaticamente na mesma transação que
				// criou o passe que atingiu o total.
				novoStatus = PrescricaoStatusConcluida
			}
			ultimoPasseEm := prescricaoAtual.UltimoPasseEm
			if novo.SessionDate > ultimoPasseEm {
				// PSS-012/A4: maior sessionDate — um passe retroativo não
				// "atrasa" ultimoPasseEm se já existe um mais recente.
				ultimoPasseEm = novo.SessionDate
			}
			if err := tx.Update(prescricaoRef, []firestore.Update{
				{Path: "passesRecebidos", Value: recebidos},
				{Path: "ultimoPasseEm", Value: ultimoPasseEm},
				{Path: "status", Value: novoStatus},
				{Path: "updatedAt", Value: now},
			}); err != nil {
				return err
			}
		}

		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, entityTypePasse, ref.ID, detalheCriacaoPasse(novo)))
	})
	if err != nil {
		return nil, err
	}
	return novo, nil
}

// ExcluirPasse apaga um Passe (PSS-013) e, se ele estava vinculado a uma
// prescrição, decrementa o contador, recalcula ultimoPasseEm e reverte
// concluida→ativo (PSS-014) — MAS só quando a reversão não criar uma segunda
// série ativa para a mesma pessoa (A8: PSS-007 vence). A supressão é DITA,
// nunca silenciosa: por isso o retorno é 200 com corpo, não 204 (R1-B4).
func (s *Service) ExcluirPasse(ctx context.Context, pr pessoas.Principal, id string) (*ResultadoExclusaoPasse, error) {
	if err := requireAtendimento(pr.Roles); err != nil {
		return nil, err
	}

	var resultado *ResultadoExclusaoPasse
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		passeSnap, err := tx.Get(s.fs.Collection(CollectionPasses).Doc(id))
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "passe não encontrado"}
		}
		if err != nil {
			return err
		}
		passe := SnapToPasse(passeSnap)
		resultado = &ResultadoExclusaoPasse{PrescricaoID: passe.PrescricaoID}

		if passe.PrescricaoID == "" {
			// Avulso: só apaga. Nenhum contador, nenhuma série a recalcular.
			if err := tx.Delete(passeSnap.Ref); err != nil {
				return err
			}
			return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
				audit.Data(pr.PessoaID, pr.Nome, entityTypePasse, id, detalheExclusaoPasse(passe)))
		}

		prescSnap, err := tx.Get(s.fs.Collection(CollectionPrescricoes).Doc(passe.PrescricaoID))
		notFound := status.Code(err) == codes.NotFound
		if err != nil && !notFound {
			return err
		}
		if notFound {
			// Defensivo: a prescrição referenciada não existe mais (não
			// deveria acontecer com dado consistente). Apaga como se fosse
			// avulso — não há contador nem série a tocar.
			if err := tx.Delete(passeSnap.Ref); err != nil {
				return err
			}
			return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
				audit.Data(pr.PessoaID, pr.Nome, entityTypePasse, id, detalheExclusaoPasse(passe)))
		}
		presc := SnapToPrescricao(prescSnap)

		// As DUAS queries desta transação são de campo único em pessoaId
		// (A3) — filtradas em Go, nunca uma quinta forma de consulta:
		// passes da MESMA série (para recalcular ultimoPasseEm) e
		// prescrições da MESMA pessoa (para a checagem do A8).
		passesSnaps, err := tx.Documents(s.fs.Collection(CollectionPasses).
			Where("pessoaId", "==", presc.PessoaID)).GetAll()
		if err != nil {
			return err
		}
		prescricoesSnaps, err := tx.Documents(s.fs.Collection(CollectionPrescricoes).
			Where("pessoaId", "==", presc.PessoaID)).GetAll()
		if err != nil {
			return err
		}

		restantes := make([]*Passe, 0, len(passesSnaps))
		for _, snap := range passesSnaps {
			if snap.Ref.ID == id {
				continue
			}
			pp := SnapToPasse(snap)
			if pp.PrescricaoID == passe.PrescricaoID {
				restantes = append(restantes, pp)
			}
		}
		ultimoPasseEm := RecalcularUltimoPasseEm(restantes)

		recebidos := presc.PassesRecebidos - 1
		if recebidos < 0 {
			recebidos = 0 // defensivo — dado consistente nunca deveria zerar aqui
		}

		novoStatus := presc.Status
		revertida := false
		motivo := ""
		if presc.Status == PrescricaoStatusConcluida {
			todasDaPessoa := make([]*Prescricao, 0, len(prescricoesSnaps))
			for _, snap := range prescricoesSnaps {
				todasDaPessoa = append(todasDaPessoa, SnapToPrescricao(snap))
			}

			// A8: só reverte se NÃO existir outra série ativo para a mesma
			// pessoa — PSS-007 (nunca duas ativas) vence a leitura literal
			// de PSS-014.
			outraAtiva := false
			for _, outra := range todasDaPessoa {
				if outra.ID == presc.ID {
					continue
				}
				if outra.Status == PrescricaoStatusAtivo && outra.MergedInto == "" {
					outraAtiva = true
					break
				}
			}
			switch {
			case outraAtiva:
				motivo = "a série permanece concluída porque esta pessoa já tem outra série ativa"
			case PrescricaoFoiSobrepostaPorMaisRecente(presc, todasDaPessoa):
				// F2 (Fase 5, achado residual, BR-AF-PSS-014): só a
				// prescrição MAIS RECENTE da pessoa (a vigente) é elegível
				// para reabrir. Se existe qualquer prescrição criada DEPOIS
				// desta — mesmo já cancelada — esta prescrição pode ter
				// sido encerrada só porque a sucessora nasceu (PSS-007), não
				// porque o total foi batido; reabri-la reviveria uma série
				// que a pessoa já deixou para trás. outraAtiva (acima) não
				// cobre este caso porque a sucessora pode já não estar mais
				// ativo (foi cancelada) quando este passe é excluído.
				motivo = "a série permanece concluída porque existe uma prescrição mais recente desta pessoa"
			default:
				novoStatus = PrescricaoStatusAtivo
				revertida = true
			}
		}

		now := time.Now().UTC()
		if err := tx.Update(prescSnap.Ref, []firestore.Update{
			{Path: "passesRecebidos", Value: recebidos},
			{Path: "ultimoPasseEm", Value: ultimoPasseEm},
			{Path: "status", Value: novoStatus},
			{Path: "updatedAt", Value: now},
		}); err != nil {
			return err
		}
		if err := tx.Delete(passeSnap.Ref); err != nil {
			return err
		}

		resultado.RevertidaParaAtiva = revertida
		resultado.Motivo = motivo

		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, entityTypePasse, id, detalheExclusaoPasse(passe)))
	})
	if err != nil {
		return nil, err
	}
	return resultado, nil
}
