package almoco

import "time"

// EventosCollection e ReservasSubcollection são os nomes das coleções Firestore
// de eventos e da subcoleção de reservas. Exportadas para pessoasmerge
// referenciá-las ao re-apontar pessoaId (import uma via, sem ciclo).
const (
	EventosCollection     = "eventos"
	ReservasSubcollection = "reservas"
)

// ContaDenominacoes registra a contagem física de cédulas e moedas CAD por denominação.
// Cada campo é a quantidade de unidades (int ≥ 0) da respectiva cédula/moeda.
// Tabela canônica denominação→centavos (W1, espelhada em frontend/src/lib/fundoCaixa.ts):
//
//	c100=10000  c50=5000  c20=2000  c10=1000  c5=500
//	c2=200  c1=100  c025=25  c010=10  c005=5
//
// Não há penny ($0.01) — retirado de circulação no CAD.
type ContaDenominacoes struct {
	C100 int `json:"c100"` // $100 cédula = 10000 centavos
	C50  int `json:"c50"`  // $50  cédula = 5000  centavos
	C20  int `json:"c20"`  // $20  cédula = 2000  centavos
	C10  int `json:"c10"`  // $10  cédula = 1000  centavos
	C5   int `json:"c5"`   // $5   cédula = 500   centavos
	C2   int `json:"c2"`   // $2   toonie = 200   centavos
	C1   int `json:"c1"`   // $1   loonie = 100   centavos
	C025 int `json:"c025"` // $0.25 moeda  = 25    centavos
	C010 int `json:"c010"` // $0.10 moeda  = 10    centavos
	C005 int `json:"c005"` // $0.05 moeda  = 5     centavos
}

// Total retorna o valor total da contagem em centavos de CAD.
// Usa a tabela canônica W1 — BR-CXA-014.
func (c ContaDenominacoes) Total() int {
	return c.C100*10000 +
		c.C50*5000 +
		c.C20*2000 +
		c.C10*1000 +
		c.C5*500 +
		c.C2*200 +
		c.C1*100 +
		c.C025*25 +
		c.C010*10 +
		c.C005*5
}

// Evento representa o documento eventos/{autoId} no Firestore (camelCase no wire).
// Valores monetários em centavos de CAD (int). Campos de preço na convenção
// preco+CamelCase(categoria), na mesma ordem das categorias de reserva:
// adulto → infantil → pote → takeout-completo.
type Evento struct {
	ID                   string    `json:"id"`
	Date                 string    `json:"date"` // ISO YYYY-MM-DD (date-only)
	PrecoAdulto          int       `json:"precoAdulto"`
	PrecoInfantil        int       `json:"precoInfantil"`
	PrecoPote            int       `json:"precoPote"`
	PrecoTakeoutCompleto int       `json:"precoTakeoutCompleto"`
	MeatCapacity         int       `json:"meatCapacity"`
	VeganCapacity        int       `json:"veganCapacity"`
	MeatRemaining        float64   `json:"meatRemaining"`
	VeganRemaining       float64   `json:"veganRemaining"`
	CreatedAt            time.Time `json:"createdAt"`
	CreatedBy            string    `json:"createdBy"`
	UpdatedAt            time.Time `json:"updatedAt"`
	// Walk-in pools: nil = véspera (gate canônico de modo BR-ALM-CXA-003); ≥0 = modo dia.
	// float64 (não int) porque infantil pesa 0.5 → pode ser fracionário (ex.: 4.5).
	// Pode ir a negativo se o caixa cria reservas dine-in além da folga (overbooking — BR-ALM-EVT-019).
	// Ajuste automático pelo caixa em modo dia (CreateReserva/UpdateReserva/DeleteReserva).
	TradicionalWalkinRemaining *float64 `json:"tradicionalWalkinRemaining"`
	SimplesWalkinRemaining     *float64 `json:"simplesWalkinRemaining"`
	VeganWalkinRemaining       *float64 `json:"veganWalkinRemaining"`
	// Fundo de caixa: contagens físicas de dinheiro do dia (BR-CXA-012).
	// nil = não contado (≠ contagem com total $0,00 — BR-CXA-013).
	// NÃO entra em UpdateEventoPayload (estado intra-dia — AD-031); gravado via PATCH /fundo-caixa.
	FundoCaixaInicial *ContaDenominacoes `json:"fundoCaixaInicial"`
	FundoCaixaFinal   *ContaDenominacoes `json:"fundoCaixaFinal"`
	// FundoFinalIncluiInicial indica se o fundo final já inclui o fundo inicial na gaveta.
	// Ausente ⇒ false = "não inclui" (default). Sem backfill/migração; leitura trata ausente como false.
	// Gravado via PATCH /fundo-caixa junto das contagens (AD-031/AD-035).
	FundoFinalIncluiInicial bool `json:"fundoFinalIncluiInicial"`
}

// CreateEventoPayload é o corpo de POST /almoco/eventos.
// Campos de preço/capacidade são ponteiros: ausente → copia do evento mais
// recente; no primeiro evento do sistema, ausência → 400.
// Ordem de preços: adulto → infantil → pote → takeout-completo.
type CreateEventoPayload struct {
	Date                 string `json:"date"`
	PrecoAdulto          *int   `json:"precoAdulto"`
	PrecoInfantil        *int   `json:"precoInfantil"`
	PrecoPote            *int   `json:"precoPote"`
	PrecoTakeoutCompleto *int   `json:"precoTakeoutCompleto"`
	MeatCapacity         *int   `json:"meatCapacity"`
	VeganCapacity        *int   `json:"veganCapacity"`
}

// UpdateEventoPayload é o corpo de PATCH /almoco/eventos/{id}.
// Todos os campos são ponteiros: ausente → no-op (mantém o valor existente).
// date omitido → mantém a data existente (mesmo se passada); date fornecido →
// deve ser hoje-ou-futura.
// Ordem de preços: adulto → infantil → pote → takeout-completo.
type UpdateEventoPayload struct {
	Date                 *string `json:"date"`
	PrecoAdulto          *int    `json:"precoAdulto"`
	PrecoInfantil        *int    `json:"precoInfantil"`
	PrecoPote            *int    `json:"precoPote"`
	PrecoTakeoutCompleto *int    `json:"precoTakeoutCompleto"`
	MeatCapacity         *int    `json:"meatCapacity"`
	VeganCapacity        *int    `json:"veganCapacity"`
}

// DeleteEventoResult é a resposta de DELETE /almoco/eventos/{id}.
type DeleteEventoResult struct {
	EventoID          string `json:"eventoId"`
	ReservasRemovidas int    `json:"reservasRemovidas"`
	ProdutosRemovidos int    `json:"produtosRemovidos"`
	// ComprasRemovidas: cascata das compras de emergência (lancamento-almoco D5). Aditivo.
	ComprasRemovidas int `json:"comprasRemovidas"`
}
