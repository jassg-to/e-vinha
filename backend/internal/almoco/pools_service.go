package almoco

import (
	"context"
	"net/http"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// UpdatePoolsPayload é o corpo de PATCH /almoco/eventos/{id}/pools.
// Todos os campos são ponteiros: ausente → mantém o valor existente.
// float64 (não int) para suportar round-trip com pool fracionária — o stepper da cozinha
// pode enviar 3.5 se a pool foi deixada em 4.5 pelo caixa (AD-032).
type UpdatePoolsPayload struct {
	TradicionalWalkinRemaining *float64 `json:"tradicionalWalkinRemaining"`
	SimplesWalkinRemaining     *float64 `json:"simplesWalkinRemaining"`
	VeganWalkinRemaining       *float64 `json:"veganWalkinRemaining"`
}

// UpdatePools atualiza os pools de walk-in de um evento.
// Requer roles.almoco. Valida: pelo menos um campo informado, nenhum negativo.
// Persiste mutação + audit na mesma transação (AD-002).
func (s *Service) UpdatePools(ctx context.Context, pr pessoas.Principal, id string, p UpdatePoolsPayload) (*Evento, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}

	if p.TradicionalWalkinRemaining == nil && p.SimplesWalkinRemaining == nil && p.VeganWalkinRemaining == nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "nenhuma vaga de walk-in informada"}
	}

	for _, v := range []*float64{p.TradicionalWalkinRemaining, p.SimplesWalkinRemaining, p.VeganWalkinRemaining} {
		if v != nil && *v < 0 {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: "vaga de walk-in não pode ser negativa"}
		}
	}

	var updated *Evento
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ref := s.fs.Collection(collection).Doc(id)
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "evento não encontrado"}
		}
		if err != nil {
			return err
		}
		ev := snapToEvento(snap)

		if p.TradicionalWalkinRemaining != nil {
			ev.TradicionalWalkinRemaining = p.TradicionalWalkinRemaining
		}
		if p.SimplesWalkinRemaining != nil {
			ev.SimplesWalkinRemaining = p.SimplesWalkinRemaining
		}
		if p.VeganWalkinRemaining != nil {
			ev.VeganWalkinRemaining = p.VeganWalkinRemaining
		}
		ev.UpdatedAt = time.Now().UTC()

		if err := tx.Set(ref, eventoData(ev)); err != nil {
			return err
		}
		updated = ev
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "evento", id, "pools de walk-in atualizadas"))
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}
