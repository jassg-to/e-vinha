package almoco

import "time"

// ReservaItem representa um item de prato dentro de uma Reserva.
// Divergência: categoria usa ASCII "takeout-completo" (sem acento, sem "a" final),
// consistente com a convenção ASCII adotada em todo o wire format.
type ReservaItem struct {
	Type       string `json:"type"`      // tradicional|simples|vegana
	Categoria  string `json:"categoria"` // adulto|infantil|pote|takeout-completo
	Quantidade int    `json:"quantidade"`
	Notes      string `json:"notes"`
}

// ProductItem representa um produto incluído em uma Reserva.
// name/price são snapshot preenchidos pelo servidor (PRD-008) — nunca do body.
type ProductItem struct {
	ProdutoID string `json:"produtoId"`
	Name      string `json:"name"`  // snapshot preenchido pelo servidor
	Price     int    `json:"price"` // centavos CAD, snapshot preenchido pelo servidor
	Quantity  int    `json:"quantity"`
}

// Payment fixa a forma do documento para estabilidade (RSV-011/012).
type Payment struct {
	Method string `json:"method"` // dinheiro|square|etransfer
	Amount int    `json:"amount"` // centavos CAD
}

// RegisterPaymentPayload é o corpo de POST .../pagamentos.
// Permite registrar um ou mais pares (method, amount) em uma única chamada.
type RegisterPaymentPayload struct {
	Payments []Payment `json:"payments"`
}

// RevokePaymentPayload é o corpo de DELETE .../pagamentos/{index}.
// Expected = valor que o cliente vê na posição {index}; ExpectedCount = len(payments) visto pelo cliente.
// Os dois são a detecção otimista de concorrência (409 se divergir).
type RevokePaymentPayload struct {
	Expected      Payment `json:"expected"`
	ExpectedCount int     `json:"expectedCount"`
}

// EditPaymentPayload é o corpo de PATCH .../pagamentos/{index}.
// Expected/ExpectedCount = estado atual visto pelo cliente (concorrência); Method/Amount = novo valor.
type EditPaymentPayload struct {
	Expected      Payment `json:"expected"`
	ExpectedCount int     `json:"expectedCount"`
	Method        string  `json:"method"`
	Amount        int     `json:"amount"`
}

// Reserva representa o documento eventos/{id}/reservas/{reservaId} no Firestore.
// Divergência: PATCH usa full-array replace (campos não-ponteiro) — campos mutáveis ausentes
// zeram no backend; o frontend reenvia o conjunto completo reconstruído do estado atual.
// APagar é derivado, não persistido (RSV-009).
type Reserva struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Contact      string        `json:"contact"` // sempre string; "" = sem contato; se preenchido, E.164
	Items        []ReservaItem `json:"items"`
	ProductItems []ProductItem `json:"productItems"`
	ExtraCharge  int           `json:"extraCharge"` // centavos CAD, >= 0
	Payments     []Payment     `json:"payments"`    // append-only via RegisterPayment; vazio até primeiro pagamento
	CheckedInAt  *time.Time    `json:"checkedInAt"` // null = não chegou; setável via SetCheckin/UnsetCheckin
	APagar       int           `json:"aPagar"`      // derivado, não persistido
	CreatedAt    time.Time     `json:"createdAt"`
	CreatedBy    string        `json:"createdBy"`
	UpdatedAt    time.Time     `json:"updatedAt"`
}

// ReservaItemPayload é o item de prato no corpo do POST/PATCH de reserva.
type ReservaItemPayload struct {
	Type       string `json:"type"`
	Categoria  string `json:"categoria"` // adulto|infantil|pote|takeout-completo
	Quantidade int    `json:"quantidade"`
	Notes      string `json:"notes"`
}

// ProductItemPayload é o item de produto no corpo do POST/PATCH de reserva.
// Carrega só produtoId e quantity — name/price são snapshot do servidor (PRD-008).
type ProductItemPayload struct {
	ProdutoID string `json:"produtoId"`
	Quantity  int    `json:"quantity"`
}

// ReservaPayload é o corpo de POST e PATCH /almoco/eventos/{id}/reservas[/{reservaId}].
// Full-array replace: representa o conjunto mutável completo (sem ponteiros).
type ReservaPayload struct {
	Name         string               `json:"name"`
	Contact      string               `json:"contact"`
	Items        []ReservaItemPayload `json:"items"`
	ProductItems []ProductItemPayload `json:"productItems"`
	ExtraCharge  int                  `json:"extraCharge"`
	Force        bool                 `json:"force"`
	// WalkIn: criação pelo Caixa de quem chega sem reserva prévia — já presente,
	// então a reserva nasce com checkedInAt = agora (RSV-016/AD-029). Só CreateReserva
	// o respeita; UpdateReserva ignora (check-in tem endpoint próprio).
	WalkIn bool `json:"walkIn"`
}

// DeleteReservaResult é a resposta de DELETE /almoco/eventos/{id}/reservas/{reservaId}.
type DeleteReservaResult struct {
	ReservaID string `json:"reservaId"`
	EventoID  string `json:"eventoId"`
}

// SplitSide representa um lado (esquerda = original; direita = nova) da divisão.
// Items/ProductItems/Payments com valor zero são aceitos no payload (a conservação fecha quando
// tudo de um item vai ao outro lado); o service filtra entradas-zero antes de persistir (R2-B-A).
type SplitSide struct {
	Name         string               `json:"name"`
	Contact      string               `json:"contact"`
	Items        []ReservaItemPayload `json:"items"`
	ProductItems []ProductItemPayload `json:"productItems"`
	ExtraCharge  int                  `json:"extraCharge"` // centavos CAD, >= 0
	Payments     []Payment            `json:"payments"`
}

// SplitReservaPayload é o corpo de POST .../divisao.
// Left = reserva original (mantém ID); Right = reserva nova (novo doc).
// O backend valida que a soma dos dois lados conserva os valores da original.
// CheckInNova=true: nova recebe checkedInAt = agora (BR-RSV-022, divisão pelo caixa).
// CheckInNova=false/ausente: nova herda checkedInAt da original (BR-RSV-026, divisão estrutural).
type SplitReservaPayload struct {
	Left        SplitSide `json:"left"`
	Right       SplitSide `json:"right"`
	CheckInNova bool      `json:"checkInNova"`
}

// SplitReservaResult é a resposta de POST .../divisao.
// Original = reserva com o ID pré-existente (lado esquerdo, atualizada).
// Nova = reserva recém-criada (lado direito, checkedInAt = agora se CheckInNova=true, caso contrário herda da original (BR-RSV-026)).
// Ambas com aPagar derivado.
type SplitReservaResult struct {
	Original *Reserva `json:"original"`
	Nova     *Reserva `json:"nova"`
}
