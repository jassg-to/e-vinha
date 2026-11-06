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
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// ProdutosSubcollection é o nome da subcoleção produtos sob eventos/{id} —
// exportada para o inventário de módulos do importador
// (backend/internal/importacao/modulo.go, Architect.md §D2) enumerar por
// constante, nunca por literal.
const ProdutosSubcollection = "produtos"

// ListProdutos retorna todos os produtos do evento, ordenados por category depois name.
// Não exige janela de edição (somente-leitura permitida em eventos fora da janela).
func (s *Service) ListProdutos(ctx context.Context, callerRoles map[string]string, eventoID string) ([]*Produto, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
	snaps, err := s.fs.Collection(collection).Doc(eventoID).Collection(ProdutosSubcollection).Documents(ctx).GetAll()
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
func (s *Service) CreateProduto(ctx context.Context, pr pessoas.Principal, eventoID string, p CreateProdutoPayload) (*Produto, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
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
		CreatedBy: pr.PessoaID,
	}

	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ev, err := getEventoInTx(tx, s.fs, eventoID)
		if err != nil {
			return err
		}
		if err := s.checkEditWindow(ev); err != nil {
			return err
		}

		ref := s.fs.Collection(collection).Doc(eventoID).Collection(ProdutosSubcollection).NewDoc()
		novo.ID = ref.ID
		now := time.Now().UTC()
		novo.CreatedAt = now
		novo.UpdatedAt = now
		if err := tx.Create(ref, produtoData(novo)); err != nil {
			return err
		}
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "produto", ref.ID, fmt.Sprintf("produto criado em evento %s: %s", eventoID, novo.Name)))
	})
	if err != nil {
		return nil, err
	}
	return novo, nil
}

// UpdateProduto edita nome/preço/estoque de um produto. Valida permissão e campos
// presentes antes do I/O; checa janela de edição dentro da transação. Audit atômico.
func (s *Service) UpdateProduto(ctx context.Context, pr pessoas.Principal, eventoID, produtoID string, p UpdateProdutoPayload) (*Produto, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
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
		if err := s.checkEditWindow(ev); err != nil {
			return err
		}

		pRef := s.fs.Collection(collection).Doc(eventoID).Collection(ProdutosSubcollection).Doc(produtoID)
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
			audit.Data(pr.PessoaID, pr.Nome, "produto", produtoID, fmt.Sprintf("produto editado em evento %s: %s", eventoID, prod.Name)))
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// DeleteProduto remove um produto do evento. Checa permissão antes do I/O;
// checa janela de edição e existência dentro da transação. Audit atômico.
func (s *Service) DeleteProduto(ctx context.Context, pr pessoas.Principal, eventoID, produtoID string) (*DeleteProdutoResult, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}

	var nome string
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ev, err := getEventoInTx(tx, s.fs, eventoID)
		if err != nil {
			return err
		}
		if err := s.checkEditWindow(ev); err != nil {
			return err
		}

		pRef := s.fs.Collection(collection).Doc(eventoID).Collection(ProdutosSubcollection).Doc(produtoID)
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
			audit.Data(pr.PessoaID, pr.Nome, "produto", produtoID, fmt.Sprintf("produto excluído em evento %s: %s", eventoID, nome)))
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

// checkEditWindow retorna 409 se o evento estiver fora da janela de 90 dias
// (BR-ACL-014). Método do Service (não mais função de pacote) desde
// specs/archive/2026-09-05-importacao-dados-reais-2026: o desvio de BR-ACL-014 precisa da
// política instalada em s.politica. Os 12 sítios de chamada (reserva_service.go
// ×8, produto_service.go ×3, split_service.go ×1) ficam inalterados além da
// troca de função para método (Architect.md §D4).
func (s *Service) checkEditWindow(ev *Evento) error {
	// erro de infra (LoadLocation) — NUNCA suspensível (R2-F1): propaga ANTES
	// de chegar à comparação de data, então a guarda suspensa nunca engole
	// falha de infraestrutura. Divergência de tasks.md Passo 8b registrada
	// aqui: o Done clause pede um teste que force editWindowFloor a errar,
	// mas o import _ "time/tzdata" (topo de service.go) embute o zoneinfo no
	// binário, então time.LoadLocation("America/Toronto") não tem como
	// falhar em runtime neste processo — não há como construir esse cenário
	// sem mudar editWindowFloor para aceitar injeção de falha, o que essa
	// spec não pede. A garantia fica estrutural: floor/err são resolvidos e
	// verificados ANTES de qualquer referência a s.politica nesta função, o
	// que este teste de leitura de código confirma sem precisar forçar o erro.
	floor, err := editWindowFloor()
	if err != nil {
		return err
	}
	// BR-ACL-014 — suspendível pelo caminho de carga histórica. Condição
	// PRIMEIRO, Suspensa depois: mesma forma canônica do Passo 7.
	if ev.Date < floor && !s.politica.Suspensa("BR-ACL-014") {
		return &HTTPError{Code: http.StatusConflict, Message: "evento fora da janela de edição de 90 dias"}
	}
	return nil
}
