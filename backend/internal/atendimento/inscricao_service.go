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

// msgEncaminhamentoInvalido é devolvida quando o agendamento não está
// `realizado` ou não tem voluntário efetivo — os dois casos são o mesmo
// texto (não distinguir de propósito: quem chama já devia ter verificado
// pela UI, que só oferece a ação em agendamento realizado com voluntário).
const msgEncaminhamentoInvalido = "encaminhamento só a partir de atendimento realizado"

// msgNaoEhVoluntarioEfetivo é a mensagem ÚNICA de 403 quando quem aciona o
// encaminhamento não é a Pessoa registrada como voluntário efetivo daquele
// agendamento (SVC-009, BR-AF-AGD-015) — mesmo idioma de
// GatePodePrescrever/prescricao_service.go, a regra irmã da spec #9 para o
// mesmo ponto de entrada.
const msgNaoEhVoluntarioEfetivo = "só quem atendeu pode encaminhar para serviço mensal neste agendamento"

// detalheCriacaoInscricao monta a mensagem de audit da inscrição. `nome` vem
// do join da transação, nunca de campo persistido.
func detalheCriacaoInscricao(ins *InscricaoServicoMensal, nome string) string {
	return fmt.Sprintf("inscrição criada: %s — %s (%s)", nome, ins.Tipo, ins.Periodo)
}

// detalheCancelamentoInscricao monta a mensagem de audit do cancelamento —
// é a ÚNICA memória do que foi removido (Q3), então carrega quem era a
// inscrição e de que mês, além de quem cancelou (já no audit.Data).
func detalheCancelamentoInscricao(ins *InscricaoServicoMensal, nome string) string {
	return fmt.Sprintf("inscrição cancelada: %s — %s (%s)", nome, ins.Tipo, ins.Periodo)
}

// CriarInscricao é a transação central da mordida (SVC-005/009/010, Q6,
// A6b). Uma única transação: agendamento → cadeia da Pessoa → mês (existe
// ou nasce aqui) → duplicata → herança de capacidade (só se o mês não
// existir) — TODAS as leituras antes de qualquer escrita (R4) — depois mês
// (Create ou Update) + inscrição (Create) + audit (Create), tudo atômico.
//
// Gate `atendente` ANTES de qualquer I/O (R1-B5): a procedência de SVC-009
// (ser o voluntário efetivo DAQUELE agendamento) é uma SEGUNDA checagem,
// depois de ler o agendamento — nunca a primeira.
func (s *Service) CriarInscricao(ctx context.Context, pr pessoas.Principal, p CreateInscricaoPayload) (*InscricaoView, error) {
	if err := requireAtendente(pr.Roles, "inscrever"); err != nil {
		return nil, err
	}

	appointmentID := strings.TrimSpace(p.AppointmentID)
	if appointmentID == "" {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "agendamento é obrigatório"}
	}
	if err := ValidarTipo(p.Tipo); err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(torontoTimezone)
	if err != nil {
		return nil, err
	}
	atual := PeriodoAtual(time.Now(), loc)
	if err := ValidarPeriodo(p.Periodo, atual); err != nil {
		return nil, err
	}

	servicoMensalID := DocIDServico(p.Tipo, p.Periodo)
	smRef := s.fs.Collection(CollectionServicos).Doc(servicoMensalID)

	var view *InscricaoView
	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		agSnap, err := tx.Get(s.fs.Collection(collection).Doc(appointmentID))
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "agendamento não encontrado"}
		}
		if err != nil {
			return err
		}
		ag := snapToAgendamento(agSnap)

		// Gate de estado — 409, agendamento não realizado ou sem voluntário
		// efetivo (independe de QUEM está chamando).
		if ag.Status != StatusRealizado || ag.ActualVolunteerPessoaID == "" {
			return &HTTPError{Code: http.StatusConflict, Message: msgEncaminhamentoInvalido}
		}
		// Gate de PROCEDÊNCIA — 403, só a própria Pessoa que consta como
		// voluntário efetivo pode inscrever (SVC-009). Comparação CANÔNICO
		// contra CANÔNICO (alinhado com o gate de trava irmão em
		// service.go:856 e com o gancho AGD-009, ~service.go:1044, e com
		// GatePodePrescrever/prescricao_service.go da #9 — decisão da dona,
		// 2026-08-25: canonicalizado sempre, não cru sempre): pr.PessoaID já
		// é canônico (ResolvePrincipal segue a cadeia), então só o lado do
		// agendamento precisa resolver. SOFT: cadeia irrecuperável degrada
		// para "" (ninguém é titular por aquele id), nunca vira erro.
		canonicalActualVolunteerID, _, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, ag.ActualVolunteerPessoaID)
		if err != nil {
			return err
		}
		if pr.PessoaID != canonicalActualVolunteerID {
			return &HTTPError{Code: http.StatusForbidden, Message: msgNaoEhVoluntarioEfetivo}
		}

		// pessoaId é gravado CANÔNICO, nunca cru do agendamento (A6b): sem
		// isto a recusa de duplicata (Q6) fura em silêncio quando o
		// agendamento guarda um id absorvido por mesclagem. SOFT: cadeia
		// irrecuperável degrada para o id gravado (nunca transforma o
		// encaminhamento num erro).
		canonicalPessoaID, pessoaSnap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, ag.PessoaID)
		if err != nil {
			return err
		}
		pessoaID := canonicalPessoaID
		if pessoaID == "" {
			pessoaID = ag.PessoaID
		}

		// Q6: mesma pessoa não pode ser inscrita duas vezes no mesmo (tipo,
		// periodo) — comparação CANÔNICO contra CANÔNICO.
		dupSnaps, err := tx.Documents(s.fs.Collection(CollectionInscricoes).
			Where("servicoMensalId", "==", servicoMensalID).
			Where("pessoaId", "==", pessoaID)).GetAll()
		if err != nil {
			return err
		}
		if len(dupSnaps) > 0 {
			return &HTTPError{Code: http.StatusConflict, Message: "esta pessoa já está inscrita neste mês"}
		}

		smSnap, err := tx.Get(smRef)
		mesExiste := true
		if status.Code(err) == codes.NotFound {
			mesExiste = false
		} else if err != nil {
			return err
		}

		var sm *ServicoMensal
		now := time.Now().UTC()
		if mesExiste {
			sm = snapToServicoMensal(smSnap)
		} else {
			// SVC-005/006: o mês nasce na MESMA transação da inscrição que o
			// descobriu, com capacidade herdada do mês REAL mais recente do
			// MESMO tipo (Q7) — consulta DENTRO da transação (A8): fora dela
			// uma criação concorrente gravaria capacidade de um estado já
			// vencido.
			hsnaps, err := tx.Documents(queryCapacidadeHerdada(s.fs, p.Tipo)).GetAll()
			if err != nil {
				return err
			}
			capacidade := capacidadeDeSnaps(hsnaps, p.Tipo)
			sm = &ServicoMensal{
				ID:                    servicoMensalID,
				Tipo:                  p.Tipo,
				Periodo:               p.Periodo,
				Capacidade:            capacidade,
				VagasRestantes:        capacidade,
				CreatedAt:             now,
				UpdatedAt:             now,
				CreatedBy:             pr.PessoaID,
				CriadoAutomaticamente: true,
			}
		}

		// Hard cap do AED (SVC-003): decide a partir do valor LIDO — é a
		// mesma leitura que serializa as inscrições concorrentes (A4), NUNCA
		// firestore.Increment (regressão silenciosa: uma escrita cega não
		// fecha nem o hard cap nem a recusa de duplicata sob concorrência).
		if p.Tipo == TipoAED && sm.VagasRestantes <= 0 {
			return &HTTPError{Code: http.StatusConflict, Message: "AED está lotado neste período"}
		}
		// Irradiação (SVC-002): sempre aceita, o contador pode ficar negativo.
		sm.VagasRestantes--
		sm.UpdatedAt = now

		if mesExiste {
			if err := tx.Update(smRef, []firestore.Update{
				{Path: "vagasRestantes", Value: sm.VagasRestantes},
				{Path: "updatedAt", Value: sm.UpdatedAt},
			}); err != nil {
				return err
			}
		} else {
			// tx.Create, NUNCA tx.Set (R2-F7) — segunda linha de defesa de
			// A3: se a premissa de contenção do tx.Get ausente (R1) não se
			// sustentar, Create ainda transforma uma corrida num erro
			// visível em vez de sobrescrever silenciosamente.
			if err := tx.Create(smRef, servicoMensalData(sm)); err != nil {
				return err
			}
		}

		insRef := s.fs.Collection(CollectionInscricoes).NewDoc()
		novaInscricao := &InscricaoServicoMensal{
			ID:              insRef.ID,
			ServicoMensalID: servicoMensalID,
			Tipo:            p.Tipo,
			Periodo:         p.Periodo,
			PessoaID:        pessoaID,
			AppointmentID:   appointmentID,
			CreatedAt:       now,
			CreatedBy:       pr.PessoaID,
			UpdatedAt:       now,
		}
		if err := tx.Create(insRef, inscricaoData(novaInscricao)); err != nil {
			return err
		}

		nome, contact := pessoaIdentity(pessoaSnap)
		view = &InscricaoView{
			ID:              novaInscricao.ID,
			ServicoMensalID: servicoMensalID,
			Tipo:            p.Tipo,
			Periodo:         p.Periodo,
			PessoaID:        pessoaID,
			Nome:            nome,
			Contact:         contact,
			AppointmentID:   appointmentID,
			CreatedAt:       now,
			CreatedBy:       pr.PessoaID,
		}

		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, entityTypeInscricao, insRef.ID, detalheCriacaoInscricao(novaInscricao, nome)))
	})
	if err != nil {
		// AlreadyExists só pode surgir AQUI (a precondição "documento não
		// existe" do tx.Create de auto-criação é checada pelo servidor no
		// commit, não dentro da closure) — segunda linha de defesa de A3/
		// R2-F7 se a premissa de contenção do tx.Get ausente (R1) não se
		// sustentar. Na prática quase inalcançável: a leitura prévia do mês
		// já teria disparado ABORTED-e-retry antes de chegar aqui.
		if status.Code(err) == codes.AlreadyExists {
			return nil, &HTTPError{Code: http.StatusConflict, Message: "conflito ao criar o mês automaticamente — tente novamente"}
		}
		return nil, err
	}
	return view, nil
}

// CancelarInscricao remove o registro (Q3), devolve a vaga ao mês e grava a
// auditoria — tudo na MESMA transação. A auditoria é a ÚNICA memória do que
// foi removido: carrega quem cancelou (audit.Data), quando, de quem era a
// inscrição e de que mês (detalheCancelamentoInscricao).
//
// Qualquer atendente pode cancelar — SEM gate de procedência (SVC-013,
// assimetria deliberada do BR em relação a SVC-009/inscrever).
func (s *Service) CancelarInscricao(ctx context.Context, pr pessoas.Principal, id string) error {
	if err := requireAtendente(pr.Roles, "cancelar inscrição"); err != nil {
		return err
	}

	return s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		insSnap, err := tx.Get(s.fs.Collection(CollectionInscricoes).Doc(id))
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "inscrição não encontrada"}
		}
		if err != nil {
			return err
		}
		ins := snapToInscricao(insSnap)

		smRef := s.fs.Collection(CollectionServicos).Doc(ins.ServicoMensalID)
		smSnap, err := tx.Get(smRef)
		if err != nil {
			// Invariante violado (mês referenciado por uma inscrição viva
			// deveria sempre existir) — sobe como erro de infraestrutura,
			// nunca degrada silenciosamente.
			return err
		}
		sm := snapToServicoMensal(smSnap)

		// Identidade para o audit — mesma disciplina de join vivo (Q1);
		// ResolveChainSoft nil-safe se a Pessoa não resolver.
		_, pessoaSnap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, ins.PessoaID)
		if err != nil {
			return err
		}
		nome, _ := pessoaIdentity(pessoaSnap)

		now := time.Now().UTC()
		// Devolve a vaga — SEM tratamento especial: um mês de Irradiação
		// excedido fica menos negativo, sem "perdão" (edge case do Analyst).
		if err := tx.Update(smRef, []firestore.Update{
			{Path: "vagasRestantes", Value: sm.VagasRestantes + 1},
			{Path: "updatedAt", Value: now},
		}); err != nil {
			return err
		}
		if err := tx.Delete(insSnap.Ref); err != nil {
			return err
		}
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, entityTypeInscricao, id, detalheCancelamentoInscricao(ins, nome)))
	})
}

// ListarInscricoesDoAgendamento devolve as inscrições vinculadas a um
// agendamento (a lista que o detalhe do agendamento exibe, e a mesma
// consulta que o gancho AGD-009 usa em service.go). Gate: qualquer
// roles.atendimento — leitura é do módulo, não do atendente.
func (s *Service) ListarInscricoesDoAgendamento(ctx context.Context, callerRoles map[string]string, appointmentID string) ([]*InscricaoView, error) {
	if err := requireAtendimento(callerRoles); err != nil {
		return nil, err
	}
	snaps, err := s.fs.Collection(CollectionInscricoes).
		Where("appointmentId", "==", appointmentID).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	return s.inscricaoViewsFromSnaps(ctx, snaps)
}
