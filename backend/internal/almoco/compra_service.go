package almoco

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// maxDescricaoCompraRunas é o limite da descrição da compra, em runas depois do trim (D5).
const maxDescricaoCompraRunas = 200

// validateCompraPayload valida e normaliza o corpo de POST/PATCH de compra, antes de
// qualquer I/O: descrição com trim e 1 a 200 runas, valor > 0 (centavos CAD). Devolve a
// descrição normalizada.
func validateCompraPayload(p CompraPayload) (string, error) {
	desc := strings.TrimSpace(p.Descricao)
	if desc == "" {
		return "", &HTTPError{Code: http.StatusBadRequest, Message: "informe o que foi comprado"}
	}
	if utf8.RuneCountInString(desc) > maxDescricaoCompraRunas {
		return "", &HTTPError{Code: http.StatusBadRequest, Message: "a descrição da compra pode ter no máximo 200 caracteres"}
	}
	if p.Valor <= 0 {
		return "", &HTTPError{Code: http.StatusBadRequest, Message: "o valor da compra deve ser maior que zero"}
	}
	return desc, nil
}

func snapToCompra(snap *firestore.DocumentSnapshot) *Compra {
	c := &Compra{ID: snap.Ref.ID}
	data := snap.Data()
	if v, ok := data["descricao"].(string); ok {
		c.Descricao = v
	}
	c.Valor = toInt(data["valor"])
	if v, ok := data["createdAt"].(time.Time); ok {
		c.CreatedAt = v
	}
	if v, ok := data["createdBy"].(string); ok {
		c.CreatedBy = v
	}
	if v, ok := data["updatedAt"].(time.Time); ok {
		c.UpdatedAt = v
	}
	return c
}

func compraData(c *Compra) map[string]interface{} {
	return map[string]interface{}{
		"descricao": c.Descricao,
		"valor":     c.Valor,
		"createdAt": c.CreatedAt,
		"createdBy": c.CreatedBy,
		"updatedAt": c.UpdatedAt,
	}
}

// ListCompras retorna as compras de emergência do evento, ordenadas por createdAt.
// Somente leitura: não exige janela de edição. Evento inexistente → 404.
func (s *Service) ListCompras(ctx context.Context, callerRoles map[string]string, eventoID string) ([]*Compra, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
	eventoRef := s.fs.Collection(collection).Doc(eventoID)
	if _, err := eventoRef.Get(ctx); status.Code(err) == codes.NotFound {
		return nil, &HTTPError{Code: http.StatusNotFound, Message: "evento não encontrado"}
	} else if err != nil {
		return nil, err
	}
	snaps, err := eventoRef.Collection(ComprasSubcollection).OrderBy("createdAt", firestore.Asc).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	compras := make([]*Compra, 0, len(snaps))
	for _, snap := range snaps {
		compras = append(compras, snapToCompra(snap))
	}
	return compras, nil
}

// CreateCompra registra uma compra de emergência. Permissão e validação antes de I/O;
// janela de edição (BR-ACL-014), escrita e audit na mesma transação (AD-002).
func (s *Service) CreateCompra(ctx context.Context, pr pessoas.Principal, eventoID string, p CompraPayload) (*Compra, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}
	desc, err := validateCompraPayload(p)
	if err != nil {
		return nil, err
	}
	nova := &Compra{Descricao: desc, Valor: p.Valor, CreatedBy: pr.PessoaID}
	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ev, err := getEventoInTx(tx, s.fs, eventoID)
		if err != nil {
			return err
		}
		if err := s.checkEditWindow(ev); err != nil {
			return err
		}
		ref := s.fs.Collection(collection).Doc(eventoID).Collection(ComprasSubcollection).NewDoc()
		nova.ID = ref.ID
		now := time.Now().UTC()
		nova.CreatedAt = now
		nova.UpdatedAt = now
		if err := tx.Create(ref, compraData(nova)); err != nil {
			return err
		}
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "evento", eventoID,
				fmt.Sprintf("compra de emergência registrada em evento %s: %s, '%s', %d centavos", eventoID, ref.ID, desc, p.Valor)))
	})
	if err != nil {
		return nil, err
	}
	return nova, nil
}

// UpdateCompra substitui descrição e valor de uma compra (PATCH = substituição completa).
func (s *Service) UpdateCompra(ctx context.Context, pr pessoas.Principal, eventoID, compraID string, p CompraPayload) (*Compra, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}
	desc, err := validateCompraPayload(p)
	if err != nil {
		return nil, err
	}
	var updated *Compra
	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ev, err := getEventoInTx(tx, s.fs, eventoID)
		if err != nil {
			return err
		}
		if err := s.checkEditWindow(ev); err != nil {
			return err
		}
		ref := s.fs.Collection(collection).Doc(eventoID).Collection(ComprasSubcollection).Doc(compraID)
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "compra não encontrada"}
		}
		if err != nil {
			return err
		}
		antes := snapToCompra(snap)
		c := *antes
		c.Descricao = desc
		c.Valor = p.Valor
		c.UpdatedAt = time.Now().UTC()
		if err := tx.Set(ref, compraData(&c)); err != nil {
			return err
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "evento", eventoID,
				fmt.Sprintf("compra de emergência editada em evento %s: %s, '%s' %d centavos → '%s' %d centavos",
					eventoID, compraID, antes.Descricao, antes.Valor, desc, p.Valor))); err != nil {
			return err
		}
		updated = &c
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// DeleteCompra remove uma compra de emergência.
func (s *Service) DeleteCompra(ctx context.Context, pr pessoas.Principal, eventoID, compraID string) (*DeleteCompraResult, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ev, err := getEventoInTx(tx, s.fs, eventoID)
		if err != nil {
			return err
		}
		if err := s.checkEditWindow(ev); err != nil {
			return err
		}
		ref := s.fs.Collection(collection).Doc(eventoID).Collection(ComprasSubcollection).Doc(compraID)
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "compra não encontrada"}
		}
		if err != nil {
			return err
		}
		c := snapToCompra(snap)
		if err := tx.Delete(ref); err != nil {
			return err
		}
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "evento", eventoID,
				fmt.Sprintf("compra de emergência removida em evento %s: %s, '%s', %d centavos", eventoID, compraID, c.Descricao, c.Valor)))
	})
	if err != nil {
		return nil, err
	}
	return &DeleteCompraResult{CompraID: compraID, EventoID: eventoID}, nil
}
