package almoco

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
)

// aggregatePaymentsByMethod agrega pagamentos por método, somando os amounts.
// Retorna map[método]totalCentavos. Entradas com amount==0 contribuem como zero (não são filtradas aqui).
func aggregatePaymentsByMethod(payments []Payment) map[string]int {
	agg := make(map[string]int, len(payments))
	for _, p := range payments {
		agg[p.Method] += p.Amount
	}
	return agg
}

// validateSplitStructural valida as invariantes estruturais do payload de divisão
// que não dependem da reserva original (puras, sem I/O). Chamada antes da transação.
//
// Validações por lado:
//   - name após TrimSpace ≠ "" (cada lado)
//   - contact via normalizeContact (E.164 ou vazio)
//   - quantidade/quantity ≥ 0 (divisão permite lado com zero — conservação fecha assim)
//   - extraCharge ≥ 0 (centavos)
//   - (type|categoria) duplicado dentro do mesmo lado → rejeitado (R1-W2)
//   - produtoId duplicado dentro do mesmo lado → rejeitado (R1-W2)
//   - type ∈ validTypes; categoria ∈ validCategorias
//   - method ∈ validPaymentMethods; amount ≥ 0 (R1-W2 — método inválido escapa da agregação)
func validateSplitStructural(p SplitReservaPayload) error {
	for i, side := range []SplitSide{p.Left, p.Right} {
		label := "esquerdo"
		if i == 1 {
			label = "direito"
		}
		if strings.TrimSpace(side.Name) == "" {
			return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("nome do lado %s não pode ser vazio", label)}
		}
		if _, err := normalizeContact(side.Contact); err != nil {
			return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("contato do lado %s inválido: %s", label, err.Error())}
		}
		if side.ExtraCharge < 0 {
			return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("cobrança extra do lado %s não pode ser negativa", label)}
		}
		typeCatSet := make(map[string]bool, len(side.Items))
		for _, item := range side.Items {
			if !validTypes[item.Type] {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("tipo de item inválido no lado %s: use tradicional, simples ou vegana", label)}
			}
			if !validCategorias[item.Categoria] {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("categoria de item inválida no lado %s: use adulto, infantil, pote ou takeout-completo", label)}
			}
			key := item.Type + "|" + item.Categoria
			if typeCatSet[key] {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("item duplicado no lado %s: (tipo, categoria) deve ser único", label)}
			}
			typeCatSet[key] = true
			if item.Quantidade < 0 {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("quantidade não pode ser negativa no lado %s", label)}
			}
		}
		prodIDSet := make(map[string]bool, len(side.ProductItems))
		for _, pi := range side.ProductItems {
			if pi.ProdutoID == "" {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("produtoId não pode ser vazio no lado %s", label)}
			}
			if pi.Quantity < 0 {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("quantidade de produto não pode ser negativa no lado %s", label)}
			}
			if prodIDSet[pi.ProdutoID] {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("produto duplicado no lado %s: cada produto deve aparecer uma única vez", label)}
			}
			prodIDSet[pi.ProdutoID] = true
		}
		for _, pay := range side.Payments {
			if !validPaymentMethods[pay.Method] {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("método de pagamento inválido no lado %s", label)}
			}
			if pay.Amount < 0 {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("valor de pagamento não pode ser negativo no lado %s", label)}
			}
		}
	}
	return nil
}

// SplitReserva divide a reserva original em duas (esquerda = original, direita = nova),
// validando conservação por item/product/extraCharge/pagamento-por-método e efetividade RSV-020.
// Operação atômica: tx.Set(original) + tx.Create(nova) + 2 audits na mesma transação.
func (s *Service) SplitReserva(ctx context.Context, actorUID string, callerRoles map[string]string, eventoID, reservaID string, p SplitReservaPayload) (*SplitReservaResult, error) {
	// --- permissão antes de qualquer I/O ---
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
	// --- validação estrutural pura (sem I/O) ---
	if err := validateSplitStructural(p); err != nil {
		return nil, err
	}
	// normalizar contacts (normalizeContact já foi chamado internamente pela validação estrutural,
	// mas precisamos dos valores normalizados para persistir)
	leftContact, _ := normalizeContact(p.Left.Contact)
	rightContact, _ := normalizeContact(p.Right.Contact)
	leftName := strings.TrimSpace(p.Left.Name)
	rightName := strings.TrimSpace(p.Right.Name)

	var result *SplitReservaResult
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		// --- LEITURAS ---
		ev, err := getEventoInTx(tx, s.fs, eventoID)
		if err != nil {
			return err
		}
		if err := checkEditWindow(ev); err != nil {
			return err
		}
		eventoRef := s.fs.Collection(collection).Doc(eventoID)
		reservaRef := eventoRef.Collection(reservasSub).Doc(reservaID)
		rSnap, err := tx.Get(reservaRef)
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "reserva não encontrada"}
		}
		if err != nil {
			return err
		}
		orig := snapToReserva(rSnap)

		// --- VALIDAÇÃO DE CONSERVAÇÃO (usa orig — dentro da tx) ---
		// 1. Itens de prato: indexar por (type|categoria)
		origItemMap := make(map[string]int, len(orig.Items))
		for _, item := range orig.Items {
			origItemMap[item.Type+"|"+item.Categoria] = item.Quantidade
		}
		// mapas dos lados
		leftItemMap := make(map[string]int, len(p.Left.Items))
		for _, item := range p.Left.Items {
			leftItemMap[item.Type+"|"+item.Categoria] += item.Quantidade
		}
		rightItemMap := make(map[string]int, len(p.Right.Items))
		for _, item := range p.Right.Items {
			rightItemMap[item.Type+"|"+item.Categoria] += item.Quantidade
		}
		// verificar que cada chave da original é conservada; rejeitar chaves fora do conjunto
		for key, origQty := range origItemMap {
			l := leftItemMap[key]
			r := rightItemMap[key]
			if l+r != origQty {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("conservação de item quebrada para (%s): %d + %d ≠ %d", key, l, r, origQty)}
			}
		}
		// rejeitar chaves nos lados que não estão na original
		for key := range leftItemMap {
			if _, ok := origItemMap[key]; !ok {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("item (%s) do lado esquerdo não existe na reserva original", key)}
			}
		}
		for key := range rightItemMap {
			if _, ok := origItemMap[key]; !ok {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("item (%s) do lado direito não existe na reserva original", key)}
			}
		}

		// 2. Product items: indexar por produtoId
		origProdMap := make(map[string]ProductItem, len(orig.ProductItems))
		for _, pi := range orig.ProductItems {
			origProdMap[pi.ProdutoID] = pi
		}
		leftProdMap := make(map[string]int, len(p.Left.ProductItems))
		for _, pi := range p.Left.ProductItems {
			leftProdMap[pi.ProdutoID] += pi.Quantity
		}
		rightProdMap := make(map[string]int, len(p.Right.ProductItems))
		for _, pi := range p.Right.ProductItems {
			rightProdMap[pi.ProdutoID] += pi.Quantity
		}
		for pid, origPI := range origProdMap {
			l := leftProdMap[pid]
			r := rightProdMap[pid]
			if l+r != origPI.Quantity {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("conservação de produto quebrada para %s: %d + %d ≠ %d", pid, l, r, origPI.Quantity)}
			}
		}
		for pid := range leftProdMap {
			if _, ok := origProdMap[pid]; !ok {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("produto %s do lado esquerdo não existe na reserva original", pid)}
			}
		}
		for pid := range rightProdMap {
			if _, ok := origProdMap[pid]; !ok {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("produto %s do lado direito não existe na reserva original", pid)}
			}
		}

		// 3. extraCharge
		if p.Left.ExtraCharge+p.Right.ExtraCharge != orig.ExtraCharge {
			return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("conservação de cobrança extra quebrada: %d + %d ≠ %d", p.Left.ExtraCharge, p.Right.ExtraCharge, orig.ExtraCharge)}
		}

		// 4. Pagamentos por método (união de todas as chaves — R1-W3)
		origPayAgg := aggregatePaymentsByMethod(orig.Payments)
		leftPayAgg := aggregatePaymentsByMethod(p.Left.Payments)
		rightPayAgg := aggregatePaymentsByMethod(p.Right.Payments)
		// coletar a união de todos os métodos presentes nos três mapas
		allMethods := make(map[string]bool)
		for m := range origPayAgg {
			allMethods[m] = true
		}
		for m := range leftPayAgg {
			allMethods[m] = true
		}
		for m := range rightPayAgg {
			allMethods[m] = true
		}
		for method := range allMethods {
			l := leftPayAgg[method]
			r := rightPayAgg[method]
			o := origPayAgg[method]
			if l+r != o {
				return &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("conservação de pagamento quebrada para método %s: %d + %d ≠ %d", method, l, r, o)}
			}
		}

		// 5. Efetividade (RSV-020): cada lado precisa de ao menos um valor não-zero
		effectiveLeft := false
		for _, item := range p.Left.Items {
			if item.Quantidade > 0 {
				effectiveLeft = true
				break
			}
		}
		if !effectiveLeft {
			for _, pi := range p.Left.ProductItems {
				if pi.Quantity > 0 {
					effectiveLeft = true
					break
				}
			}
		}
		if !effectiveLeft && p.Left.ExtraCharge > 0 {
			effectiveLeft = true
		}
		if !effectiveLeft {
			return &HTTPError{Code: http.StatusBadRequest, Message: "lado esquerdo precisa de ao menos um valor efetivo (item, produto ou cobrança extra)"}
		}

		effectiveRight := false
		for _, item := range p.Right.Items {
			if item.Quantidade > 0 {
				effectiveRight = true
				break
			}
		}
		if !effectiveRight {
			for _, pi := range p.Right.ProductItems {
				if pi.Quantity > 0 {
					effectiveRight = true
					break
				}
			}
		}
		if !effectiveRight && p.Right.ExtraCharge > 0 {
			effectiveRight = true
		}
		if !effectiveRight {
			return &HTTPError{Code: http.StatusBadRequest, Message: "lado direito precisa de ao menos um valor efetivo (item, produto ou cobrança extra)"}
		}

		// --- MONTAR RESERVAS (filtrando zeros antes de persistir — R2-B-A) ---
		now := time.Now().UTC()

		// Lado esquerdo (original): preserva checkedInAt/createdAt/createdBy
		leftItems := make([]ReservaItem, 0, len(p.Left.Items))
		for _, item := range p.Left.Items {
			if item.Quantidade > 0 {
				leftItems = append(leftItems, ReservaItem{
					Type:       item.Type,
					Categoria:  item.Categoria,
					Quantidade: item.Quantidade,
					Notes:      item.Notes,
				})
			}
		}
		leftProductItems := make([]ProductItem, 0, len(p.Left.ProductItems))
		for _, pi := range p.Left.ProductItems {
			if pi.Quantity > 0 {
				// name/price copiados do snapshot da original por produtoId
				origPI := origProdMap[pi.ProdutoID]
				leftProductItems = append(leftProductItems, ProductItem{
					ProdutoID: pi.ProdutoID,
					Name:      origPI.Name,
					Price:     origPI.Price,
					Quantity:  pi.Quantity,
				})
			}
		}
		leftPayments := make([]Payment, 0, len(leftPayAgg))
		// forma agregada-e-repartida: uma entrada por método (≤1 por método por lado); ordem estável
		for _, method := range []string{"dinheiro", "square", "etransfer"} {
			if amt, ok := leftPayAgg[method]; ok && amt > 0 {
				leftPayments = append(leftPayments, Payment{Method: method, Amount: amt})
			}
		}
		// métodos além dos três padrão (lista pode crescer)
		for method, amt := range leftPayAgg {
			if method != "dinheiro" && method != "square" && method != "etransfer" && amt > 0 {
				leftPayments = append(leftPayments, Payment{Method: method, Amount: amt})
			}
		}

		leftReserva := &Reserva{
			ID:           reservaID,
			Name:         leftName,
			Contact:      leftContact,
			Items:        leftItems,
			ProductItems: leftProductItems,
			ExtraCharge:  p.Left.ExtraCharge,
			Payments:     leftPayments,
			CheckedInAt:  orig.CheckedInAt, // preservado (inclusive null)
			CreatedAt:    orig.CreatedAt,
			CreatedBy:    orig.CreatedBy,
			UpdatedAt:    now,
		}
		if leftReserva.Items == nil {
			leftReserva.Items = []ReservaItem{}
		}
		if leftReserva.ProductItems == nil {
			leftReserva.ProductItems = []ProductItem{}
		}
		if leftReserva.Payments == nil {
			leftReserva.Payments = []Payment{}
		}

		// Lado direito (nova): herda checkedInAt da original (divisão não gera check-in — BR-RSV-026)
		rightItems := make([]ReservaItem, 0, len(p.Right.Items))
		for _, item := range p.Right.Items {
			if item.Quantidade > 0 {
				rightItems = append(rightItems, ReservaItem{
					Type:       item.Type,
					Categoria:  item.Categoria,
					Quantidade: item.Quantidade,
					Notes:      item.Notes,
				})
			}
		}
		rightProductItems := make([]ProductItem, 0, len(p.Right.ProductItems))
		for _, pi := range p.Right.ProductItems {
			if pi.Quantity > 0 {
				origPI := origProdMap[pi.ProdutoID]
				rightProductItems = append(rightProductItems, ProductItem{
					ProdutoID: pi.ProdutoID,
					Name:      origPI.Name,
					Price:     origPI.Price,
					Quantity:  pi.Quantity,
				})
			}
		}
		rightPayments := make([]Payment, 0, len(rightPayAgg))
		for _, method := range []string{"dinheiro", "square", "etransfer"} {
			if amt, ok := rightPayAgg[method]; ok && amt > 0 {
				rightPayments = append(rightPayments, Payment{Method: method, Amount: amt})
			}
		}
		for method, amt := range rightPayAgg {
			if method != "dinheiro" && method != "square" && method != "etransfer" && amt > 0 {
				rightPayments = append(rightPayments, Payment{Method: method, Amount: amt})
			}
		}

		novaRef := eventoRef.Collection(reservasSub).NewDoc()
		rightReserva := &Reserva{
			ID:           novaRef.ID,
			Name:         rightName,
			Contact:      rightContact,
			Items:        rightItems,
			ProductItems: rightProductItems,
			ExtraCharge:  p.Right.ExtraCharge,
			Payments:     rightPayments,
			CheckedInAt: func() *time.Time {
				if p.CheckInNova {
					return &now // check-in da divisão pelo caixa: agora (BR-RSV-022)
				}
				return orig.CheckedInAt // herda da original — divisão estrutural não gera check-in (BR-RSV-026)
			}(), // checkedInAt da nova: agora (BR-RSV-022, checkInNova=true) ou herdado (BR-RSV-026, checkInNova=false)
			CreatedAt: now,
			CreatedBy: actorUID,
			UpdatedAt: now,
		}
		if rightReserva.Items == nil {
			rightReserva.Items = []ReservaItem{}
		}
		if rightReserva.ProductItems == nil {
			rightReserva.ProductItems = []ProductItem{}
		}
		if rightReserva.Payments == nil {
			rightReserva.Payments = []Payment{}
		}

		// --- ESCRITAS (atômicas — AD-002) ---
		if err := tx.Set(reservaRef, reservaData(leftReserva)); err != nil {
			return err
		}
		if err := tx.Create(novaRef, reservaData(rightReserva)); err != nil {
			return err
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(actorUID, "reserva", reservaID,
				fmt.Sprintf("reserva dividida (original) em evento %s: %s", eventoID, leftReserva.Name))); err != nil {
			return err
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(actorUID, "reserva", novaRef.ID,
				fmt.Sprintf("reserva criada por divisão em evento %s: %s", eventoID, rightReserva.Name))); err != nil {
			return err
		}

		// recomputa aPagar de ambas na resposta
		leftReserva.APagar = aPagar(leftReserva, ev)
		rightReserva.APagar = aPagar(rightReserva, ev)
		result = &SplitReservaResult{Original: leftReserva, Nova: rightReserva}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
