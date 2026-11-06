package atendimento

import (
	"context"
	"errors"
	"net/http"
	"sort"

	"cloud.google.com/go/firestore"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Historico devolve GET /historico/{pessoaId} — leitura completa, SEM janela
// de 28 dias e SEM filtro de status/mergedInto (é a EXCEÇÃO deliberada ao
// filtro que RegistrarPasse/ExcluirPasse/a fonte 2 do checkin aplicam):
// mostra também a prescrição oculta pelos 28 dias e a série absorvida por
// consolidação — é o único registro visível de que a consolidação aconteceu.
//
// Resolve a cadeia de mesclagem do pessoaId pedido e responde pelo CANÔNICO
// (404 se não existe), mesmo comportamento de GET /pessoas/{id} (AD-043 D2).
func (s *Service) Historico(ctx context.Context, callerRoles map[string]string, pessoaID string) (*HistoricoPessoa, error) {
	if err := requireAtendimento(callerRoles); err != nil {
		return nil, err
	}

	// NÃO usa resolveVinculoChain (service.go) aqui de propósito: aquele
	// helper mapeia "não encontrada" para 400 (id vem de um documento já
	// existente — agendamento, prescrição). Aqui o id vem direto do
	// chamador, como GET /pessoas/{id} (AD-043 D2) — mesmo mapeamento de
	// erro que pessoas.Service.Get usa: 404 para não encontrada/elo
	// quebrado, 500 só para cadeia realmente corrompida (MaxMergeHops).
	canonicalPessoaID, pessoaSnap, err := pessoas.ResolveChain(func(cur string) (*firestore.DocumentSnapshot, error) {
		return s.fs.Collection(pessoas.Collection).Doc(cur).Get(ctx)
	}, pessoaID)
	if err != nil {
		if errors.Is(err, pessoas.ErrPessoaNaoEncontrada) {
			return nil, &HTTPError{Code: http.StatusNotFound, Message: "pessoa não encontrada"}
		}
		if errors.Is(err, pessoas.ErrCadeiaCorrompida) {
			return nil, &HTTPError{Code: http.StatusInternalServerError, Message: "cadeia de mesclagem corrompida"}
		}
		return nil, err
	}
	name, contact := pessoaIdentity(pessoaSnap)

	prescSnaps, err := s.fs.Collection(CollectionPrescricoes).
		Where("pessoaId", "==", canonicalPessoaID).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	prescricoes := make([]*Prescricao, 0, len(prescSnaps))
	for _, snap := range prescSnaps {
		p := SnapToPrescricao(snap)
		p.Name, p.Contact = name, contact
		prescricoes = append(prescricoes, p)
	}
	sort.Slice(prescricoes, func(i, j int) bool {
		return prescricoes[i].CreatedAt.After(prescricoes[j].CreatedAt)
	})

	passeSnaps, err := s.fs.Collection(CollectionPasses).
		Where("pessoaId", "==", canonicalPessoaID).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	passes := make([]*Passe, 0, len(passeSnaps))
	for _, snap := range passeSnaps {
		p := SnapToPasse(snap)
		p.Name, p.Contact = name, contact
		passes = append(passes, p)
	}
	sort.Slice(passes, func(i, j int) bool {
		return passes[i].CreatedAt.After(passes[j].CreatedAt)
	})

	return &HistoricoPessoa{
		PessoaID:    canonicalPessoaID,
		Name:        name,
		Contact:     contact,
		Prescricoes: prescricoes,
		Passes:      passes,
	}, nil
}
