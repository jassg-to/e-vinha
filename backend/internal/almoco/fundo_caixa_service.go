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

// FundoCaixaPayload é o corpo de PATCH /almoco/eventos/{id}/fundo-caixa.
// Todos os campos são ponteiros: ausente → no-op (mantém o valor existente — AD-031).
// Pelo menos um campo deve ser informado; todos os inteiros ≥ 0.
// FundoFinalIncluiInicial: *bool, ausente = no-op; true = inclui inicial no cálculo (AD-035).
type FundoCaixaPayload struct {
	FundoCaixaInicial       *ContaDenominacoes `json:"fundoCaixaInicial"`
	FundoCaixaFinal         *ContaDenominacoes `json:"fundoCaixaFinal"`
	FundoFinalIncluiInicial *bool              `json:"fundoFinalIncluiInicial"`
}

// UpdateFundoCaixa grava as contagens físicas de dinheiro do evento (BR-CXA-012..013).
// Requer roles.almoco. Validação pré-I/O: ≥1 campo informado; nenhuma denominação < 0.
// Persiste mutação + audit na mesma transação (AD-002).
func (s *Service) UpdateFundoCaixa(ctx context.Context, pr pessoas.Principal, id string, p FundoCaixaPayload) (*Evento, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}

	if p.FundoCaixaInicial == nil && p.FundoCaixaFinal == nil && p.FundoFinalIncluiInicial == nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "nenhuma contagem de fundo de caixa informada"}
	}

	// Validação pré-I/O: nenhuma denominação pode ser negativa (BR-CXA-013).
	for _, conta := range []*ContaDenominacoes{p.FundoCaixaInicial, p.FundoCaixaFinal} {
		if conta == nil {
			continue
		}
		for _, qtd := range []int{conta.C100, conta.C50, conta.C20, conta.C10, conta.C5,
			conta.C2, conta.C1, conta.C025, conta.C010, conta.C005} {
			if qtd < 0 {
				return nil, &HTTPError{Code: http.StatusBadRequest, Message: "quantidade de denominação não pode ser negativa"}
			}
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

		// Aplica apenas os campos presentes no payload (ponteiro nil = no-op).
		if p.FundoCaixaInicial != nil {
			ev.FundoCaixaInicial = p.FundoCaixaInicial
		}
		if p.FundoCaixaFinal != nil {
			ev.FundoCaixaFinal = p.FundoCaixaFinal
		}
		if p.FundoFinalIncluiInicial != nil {
			ev.FundoFinalIncluiInicial = *p.FundoFinalIncluiInicial
		}
		ev.UpdatedAt = time.Now().UTC()

		if err := tx.Set(ref, eventoData(ev)); err != nil {
			return err
		}
		updated = ev
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "evento", id, "fundo de caixa contado"))
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}
