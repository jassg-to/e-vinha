package almoco

import "time"

// Produto representa um documento eventos/{id}/produtos/{produtoId} no Firestore.
// Valores monetários em centavos de CAD (int). category é fixo após criação.
type Produto struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Category  string    `json:"category"`  // "bebida" | "sobremesa"
	Price     int       `json:"price"`     // centavos CAD, > 0
	Remaining int       `json:"remaining"` // -1 (ilimitado) ou >= 0
	CreatedAt time.Time `json:"createdAt"`
	CreatedBy string    `json:"createdBy"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// CreateProdutoPayload é o corpo de POST /almoco/eventos/{id}/produtos.
// Todos os campos são obrigatórios.
type CreateProdutoPayload struct {
	Name      string `json:"name"`
	Category  string `json:"category"`
	Price     *int   `json:"price"`
	Remaining *int   `json:"remaining"`
}

// UpdateProdutoPayload é o corpo de PATCH /almoco/eventos/{id}/produtos/{produtoId}.
// Todos os campos são opcionais (ausente → no-op). category não é editável.
type UpdateProdutoPayload struct {
	Name      *string `json:"name"`
	Price     *int    `json:"price"`
	Remaining *int    `json:"remaining"`
}

// DeleteProdutoResult é a resposta de DELETE /almoco/eventos/{id}/produtos/{produtoId}.
type DeleteProdutoResult struct {
	ProdutoID string `json:"produtoId"`
}
