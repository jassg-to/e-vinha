package almoco

import (
	"encoding/json"
	"time"
)

// ReservaItem representa um item de prato dentro de uma Reserva.
// Divergência: categoria usa ASCII "takeout-completo" (sem acento, sem "a" final),
// consistente com a convenção ASCII adotada em todo o wire format.
type ReservaItem struct {
	Type       string `json:"type"`      // tradicional|simples|vegana
	Categoria  string `json:"categoria"` // adulto|infantil|pote|takeout-completo
	Quantidade int    `json:"quantidade"`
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
	ID string `json:"id"`
	// Name/Contact são DERIVADOS por join com pessoas/{id} — nunca persistidos
	// no documento (P11). Preenchidos em toda resposta que carrega uma
	// Reserva (pessoaIdentity), exatamente como Agendamento.Name/.Contact
	// desde a P7. Um caminho de resposta que esqueça o join devolve nome
	// vazio (defeito visível), nunca um valor antigo plausível.
	Name string `json:"name"`
	// Contact é string livre, derivada de pessoas/{id}.contact — telefone,
	// username de WhatsApp ou texto livre (BR-AF-AGD-020, feature
	// contato-whatsapp-pessoa). NÃO é E.164 garantido: essa afirmação era
	// falsa mesmo antes desta feature (BR-AF-AGD-020 sempre permitiu
	// não-telefone) e ficaria ostensivamente falsa com username — corrigida
	// aqui (Analyst.md, achado 2 da Superfície de impacto).
	Contact      string        `json:"contact"` // sempre string; "" = sem contato
	Items        []ReservaItem `json:"items"`
	ProductItems []ProductItem `json:"productItems"`
	ExtraCharge  int           `json:"extraCharge"` // centavos CAD, >= 0
	Payments     []Payment     `json:"payments"`    // append-only via RegisterPayment; vazio até primeiro pagamento
	CheckedInAt  *time.Time    `json:"checkedInAt"` // null = não chegou; setável via SetCheckin/UnsetCheckin
	APagar       int           `json:"aPagar"`      // derivado, não persistido
	CreatedAt    time.Time     `json:"createdAt"`
	CreatedBy    string        `json:"createdBy"`
	UpdatedAt    time.Time     `json:"updatedAt"`
	// PessoaID: vínculo com o catálogo de Pessoas. Não-vazio em documento novo
	// (P11 — vínculo obrigatório na criação/divisão), exceto o walk-in anônimo
	// (Anonimo == true, lancamento-almoco D1), que nasce com ""; mutável
	// via PATCH de edição (P10, revoga D7), e o PATCH rejeita null/"" com 400
	// "pessoa é obrigatória" em reserva NÃO anônima (P11, revoga o desvínculo).
	PessoaID string `json:"pessoaId"`
	// Anonimo: walk-in registrado pelo Caixa sem escolher pessoa (lancamento-almoco D1).
	// Invariante: Anonimo == true ⇒ PessoaID == "". Ausente no documento = false
	// (toda reserva existente). Distingue o anônimo da órfã legada (pessoaId "" com
	// anonimo false, BR-ALM-RSV-027, mostrada como "(pessoa não encontrada)").
	Anonimo bool `json:"anonimo"`
	// Anotacao: texto livre opcional (até 500 runas depois do trim), mostrado no card,
	// no Caixa e na Folha de takeout. Reserva antiga sem o campo = "" (D1). Substitui
	// o antigo items[].notes, que deixou de ser lido e escrito (D5).
	Anotacao string `json:"anotacao"`
}

// ReservaItemPayload é o item de prato no corpo do POST/PATCH de reserva.
type ReservaItemPayload struct {
	Type       string `json:"type"`
	Categoria  string `json:"categoria"` // adulto|infantil|pote|takeout-completo
	Quantidade int    `json:"quantidade"`
}

// ProductItemPayload é o item de produto no corpo do POST/PATCH de reserva.
// Carrega só produtoId e quantity — name/price são snapshot do servidor (PRD-008).
type ProductItemPayload struct {
	ProdutoID string `json:"produtoId"`
	Quantity  int    `json:"quantity"`
}

// ReservaPayload é o corpo de POST e PATCH /almoco/eventos/{id}/reservas[/{reservaId}].
// Full-array replace: representa o conjunto mutável completo (sem ponteiros).
// Name/Contact SAÍRAM (P11) — identidade é derivada por join com pessoas/{id},
// nunca mais texto livre no payload.
type ReservaPayload struct {
	Items        []ReservaItemPayload `json:"items"`
	ProductItems []ProductItemPayload `json:"productItems"`
	ExtraCharge  int                  `json:"extraCharge"`
	Force        bool                 `json:"force"`
	// WalkIn: criação pelo Caixa de quem chega sem reserva prévia — já presente,
	// então a reserva nasce com checkedInAt = agora (RSV-016/AD-029). Só CreateReserva
	// o respeita; UpdateReserva ignora (check-in tem endpoint próprio). Com WalkIn,
	// pessoaId vazio é aceito e grava reserva anônima (D1); também é o sinal de "Caixa"
	// do gate (exceção E, D2): no período de reservas o Caixa não checa carne/vegana.
	WalkIn bool `json:"walkIn"`
	// PessoaID: vínculo com o catálogo de Pessoas, com semântica de três estados (AD-003).
	// Compartilhado entre POST e PATCH, mas a tabela pós-P11 diverge do POST antigo:
	//   - POST (CreateReserva): chave ausente/null/"" → 400 "pessoa é obrigatória" (vínculo
	//     obrigatório na criação), EXCETO com walkIn (anônimo, D1); "<id>" = valida + resolve
	//     cadeia (rejeita tombstone, D16) + grava.
	//   - PATCH (UpdateReserva): chave ausente = no-op, preserva o pessoaId atual;
	//     null/"" → 400 "pessoa é obrigatória" em reserva não anônima (P11 revoga o desvínculo
	//     que a P10 entregava); em reserva anônima, no-op (continua anônima);
	//     "<id>" = valida + resolve cadeia (tombstone → canônica) + grava.
	// json.RawMessage em vez de string para distinguir ausente de null — ver parseNullableField em reserva_service.go.
	PessoaID json.RawMessage `json:"pessoaId"`
	// Anotacao: full replace, como o resto do payload — chave ausente = "" = apaga
	// a anotação (D3). Quem edita reenvia sempre a anotação atual.
	Anotacao string `json:"anotacao"`
	// Payments: pagamentos registrados junto da operação (lancamento-almoco D3). Opcional;
	// cada entrada é validada por validateSinglePayment antes de I/O. POST grava como a lista
	// inicial; PATCH faz append à lista existente. Tudo na mesma tx do pedido e do audit.
	Payments []Payment `json:"payments"`
	// Caixa: só o PATCH lê (no POST o sinal é WalkIn). Quando true, a edição vem do Caixa:
	// no período de reservas (date > hoje) não há gate de carne/vegana (exceção E, D2).
	Caixa bool `json:"caixa"`
}

// Estouro descreve um motivo estruturado de confirmação do gate de 3 tipos (D2).
// Motivo ∈ {"vaga","estoque","pessoa-duplicada"}; Nome = tipo de vaga, nome do produto ou "".
type Estouro struct {
	Motivo string `json:"motivo"`
	Nome   string `json:"nome"`
}

// DeleteReservaResult é a resposta de DELETE /almoco/eventos/{id}/reservas/{reservaId}.
type DeleteReservaResult struct {
	ReservaID string `json:"reservaId"`
	EventoID  string `json:"eventoId"`
}

// SplitSide representa um lado (esquerda = original; direita = nova) da divisão.
// Items/ProductItems/Payments com valor zero são aceitos no payload (a conservação fecha quando
// tudo de um item vai ao outro lado); o service filtra entradas-zero antes de persistir (R2-B-A).
// Name/Contact SAÍRAM (P11) — identidade é derivada por join com pessoas/{id}.
type SplitSide struct {
	Items        []ReservaItemPayload `json:"items"`
	ProductItems []ProductItemPayload `json:"productItems"`
	ExtraCharge  int                  `json:"extraCharge"` // centavos CAD, >= 0
	Payments     []Payment            `json:"payments"`
	// PessoaID: vínculo com o catálogo de Pessoas para este lado. Ausente/""
	// = HERDA o pessoaId da reserva original (P11, revoga D7-split — nunca
	// mais desvincula); "<id>" = autoritativo, valida + resolve cadeia
	// (tombstone → canônica; D16 revogada SÓ para o split, diferente de
	// CreateReserva que continua rejeitando). Se o valor herdado for "" e a original
	// NÃO é anônima (documento pré-P11), o split responde 400 "pessoa é obrigatória"
	// para aquele lado — a herança nunca produz órfã. Com original anônima (D1), "" é
	// herdado e o lado nasce anônimo.
	PessoaID string `json:"pessoaId"`
	// Anotacao: autoritativa por lado, SEM herança no servidor — "" = lado sem
	// anotação (D3). A herança da anotação original mora na tela (os dois lados
	// nascem com o texto da original); se o servidor também herdasse, apagar a
	// anotação de um lado voltaria com o texto.
	Anotacao string `json:"anotacao"`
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
