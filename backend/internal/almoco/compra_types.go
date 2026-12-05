package almoco

import "time"

// ComprasSubcollection é o nome da subcoleção compras sob eventos/{id} (lancamento-almoco
// D5) — exportada para o inventário de módulos do importador
// (backend/internal/importacao/modulo.go) enumerar por constante, nunca por literal.
const ComprasSubcollection = "compras"

// Compra representa um documento eventos/{id}/compras/{compraId}: compra de emergência
// feita com dinheiro do fundo de caixa durante o evento. Entra na Diferença do fundo
// (valor = esperado − somaDinheiro + somaCompras).
type Compra struct {
	ID        string    `json:"id"`
	Descricao string    `json:"descricao"`
	Valor     int       `json:"valor"` // centavos CAD, > 0
	CreatedAt time.Time `json:"createdAt"`
	CreatedBy string    `json:"createdBy"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// CompraPayload é o corpo de POST e PATCH /almoco/eventos/{id}/compras[/{compraId}].
// PATCH é substituição completa: descrição e valor obrigatórios.
type CompraPayload struct {
	Descricao string `json:"descricao"`
	Valor     int    `json:"valor"`
}

// DeleteCompraResult é a resposta de DELETE /almoco/eventos/{id}/compras/{compraId}.
type DeleteCompraResult struct {
	CompraID string `json:"compraId"`
	EventoID string `json:"eventoId"`
}
