package almoco

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
)

const produtosSub = "produtos"

// ListProdutos retorna todos os produtos do evento, ordenados por category depois name.
// Não exige janela de edição (somente-leitura permitida em eventos fora da janela).
func (s *Service) ListProdutos(ctx context.Context, callerRoles map[string]string, eventoID string) ([]*Produto, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
	snaps, err := s.fs.Collection(collection).Doc(eventoID).Collection(produtosSub).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	produtos := make([]*Produto, 0, len(snaps))
	for _, snap := range snaps {
		produtos = append(produtos, snapToProduto(snap))
	}
	sort.Slice(produtos, func(i, j int) bool {
		if produtos[i].Category != produtos[j].Category {
			return produtos[i].Category < produtos[j].Category
		}
		return produtos[i].Name < produtos[j].Name
	})
	return produtos, nil
}

// CreateProduto cria um produto sob o evento. Valida permissão e payload antes do I/O;
// checa janela de edição e existência do evento dentro da transação. Audit atômico.
func (s *Service) CreateProduto(ctx context.Context, actorUID string, callerRoles map[string]string, eventoID string, p CreateProdutoPayload) (*Produto, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
	if err := validateProdutoCreate(p); err != nil {
		return nil, err
	}

	novo := &Produto{
		Name:      strings.TrimSpace(p.Name),
		Category:  p.Category,
		Price:     *p.Price,
		Remaining: *p.Remaining,
		CreatedBy: actorUID,
	}

	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ev, err := getEventoInTx(tx, s.fs, eventoID)
		if err != nil {
			return err
		}
		if err := checkEditWindow(ev); err != nil {
			return err
		}

		ref := s.fs.Collection(collection).Doc(eventoID).Collection(produtosSub).NewDoc()
		novo.ID = ref.ID
		now := time.Now().UTC()
		novo.CreatedAt = now
		novo.UpdatedAt = now
		if err := tx.Create(ref, produtoData(novo)); err != nil {
			return err
		}
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(actorUID, "produto", ref.ID, fmt.Sprintf("produto criado em evento %s: %s", eventoID, novo.Name)))
	})
	if err != nil {
		return nil, err
	}
	return novo, nil
}

// UpdateProduto edita nome/preço/estoque de um produto. Valida permissão e campos
// presentes antes do I/O; checa janela de edição dentro da transação. Audit atômico.
func (s *Service) UpdateProduto(ctx context.Context, actorUID string, callerRoles map[string]string, eventoID, produtoID string, p UpdateProdutoPayload) (*Produto, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
	if err := validateProdutoUpdate(p); err != nil {
		return nil, err
	}

	var updated *Produto
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ev, err := getEventoInTx(tx, s.fs, eventoID)
		if err != nil {
			return err
		}
		if err := checkEditWindow(ev); err != nil {
			return err
		}

		pRef := s.fs.Collection(collection).Doc(eventoID).Collection(produtosSub).Doc(produtoID)
		pSnap, err := tx.Get(pRef)
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "produto não encontrado"}
		}
		if err != nil {
			return err
		}
		prod := snapToProduto(pSnap)

		if p.Name != nil {
			prod.Name = strings.TrimSpace(*p.Name)
		}
		if p.Price != nil {
			prod.Price = *p.Price
		}
		if p.Remaining != nil {
			prod.Remaining = *p.Remaining
		}
		prod.UpdatedAt = time.Now().UTC()

		if err := tx.Set(pRef, produtoData(prod)); err != nil {
			return err
		}
		updated = prod
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(actorUID, "produto", produtoID, fmt.Sprintf("produto editado em evento %s: %s", eventoID, prod.Name)))
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// DeleteProduto remove um produto do evento. Checa permissão antes do I/O;
// checa janela de edição e existência dentro da transação. Audit atômico.
func (s *Service) DeleteProduto(ctx context.Context, actorUID string, callerRoles map[string]string, eventoID, produtoID string) (*DeleteProdutoResult, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}

	var nome string
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ev, err := getEventoInTx(tx, s.fs, eventoID)
		if err != nil {
			return err
		}
		if err := checkEditWindow(ev); err != nil {
			return err
		}

		pRef := s.fs.Collection(collection).Doc(eventoID).Collection(produtosSub).Doc(produtoID)
		pSnap, err := tx.Get(pRef)
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "produto não encontrado"}
		}
		if err != nil {
			return err
		}
		prod := snapToProduto(pSnap)
		nome = prod.Name

		if err := tx.Delete(pRef); err != nil {
			return err
		}
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(actorUID, "produto", produtoID, fmt.Sprintf("produto excluído em evento %s: %s", eventoID, nome)))
	})
	if err != nil {
		return nil, err
	}
	return &DeleteProdutoResult{ProdutoID: produtoID}, nil
}

// --- helpers internos ---

// snapToProduto converte um DocumentSnapshot em *Produto.
func snapToProduto(snap *firestore.DocumentSnapshot) *Produto {
	p := &Produto{ID: snap.Ref.ID}
	data := snap.Data()
	if v, ok := data["name"].(string); ok {
		p.Name = v
	}
	if v, ok := data["category"].(string); ok {
		p.Category = v
	}
	p.Price = toInt(data["price"])
	p.Remaining = toInt(data["remaining"])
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

// produtoData monta o mapa persistido em produtos/{id} (camelCase).
func produtoData(p *Produto) map[string]interface{} {
	return map[string]interface{}{
		"name":      p.Name,
		"category":  p.Category,
		"price":     p.Price,
		"remaining": p.Remaining,
		"createdAt": p.CreatedAt,
		"createdBy": p.CreatedBy,
		"updatedAt": p.UpdatedAt,
	}
}

// validateProdutoCreate valida payload de criação antes de qualquer I/O.
func validateProdutoCreate(p CreateProdutoPayload) error {
	if p.Category != "bebida" && p.Category != "sobremesa" {
		return &HTTPError{Code: http.StatusBadRequest, Message: "categoria inválida: use bebida ou sobremesa"}
	}
	if strings.TrimSpace(p.Name) == "" {
		return &HTTPError{Code: http.StatusBadRequest, Message: "nome do produto não pode ser vazio"}
	}
	if p.Price == nil || *p.Price <= 0 {
		return &HTTPError{Code: http.StatusBadRequest, Message: "preço deve ser maior que zero"}
	}
	if p.Remaining == nil || *p.Remaining < -1 {
		return &HTTPError{Code: http.StatusBadRequest, Message: "estoque inválido: informe -1 (ilimitado) ou um valor >= 0"}
	}
	return nil
}

// validateProdutoUpdate valida os campos presentes no payload de atualização antes do I/O.
func validateProdutoUpdate(p UpdateProdutoPayload) error {
	if p.Name != nil && strings.TrimSpace(*p.Name) == "" {
		return &HTTPError{Code: http.StatusBadRequest, Message: "nome do produto não pode ser vazio"}
	}
	if p.Price != nil && *p.Price <= 0 {
		return &HTTPError{Code: http.StatusBadRequest, Message: "preço deve ser maior que zero"}
	}
	if p.Remaining != nil && *p.Remaining < -1 {
		return &HTTPError{Code: http.StatusBadRequest, Message: "estoque inválido: informe -1 (ilimitado) ou um valor >= 0"}
	}
	return nil
}

// getEventoInTx lê o doc do evento dentro de uma transação, retornando HTTPError em caso de 404.
func getEventoInTx(tx *firestore.Transaction, fs *firestore.Client, eventoID string) (*Evento, error) {
	ref := fs.Collection(collection).Doc(eventoID)
	snap, err := tx.Get(ref)
	if status.Code(err) == codes.NotFound {
		return nil, &HTTPError{Code: http.StatusNotFound, Message: "evento não encontrado"}
	}
	if err != nil {
		return nil, err
	}
	return snapToEvento(snap), nil
}

// checkEditWindow retorna 409 se o evento estiver fora da janela de 90 dias.
func checkEditWindow(ev *Evento) error {
	floor, err := editWindowFloor()
	if err != nil {
		return err
	}
	if ev.Date < floor {
		return &HTTPError{Code: http.StatusConflict, Message: "evento fora da janela de edição de 90 dias"}
	}
	return nil
}
