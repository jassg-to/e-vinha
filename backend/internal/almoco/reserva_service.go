package almoco

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"cloud.google.com/go/firestore"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
)

var (
	e164Re          = regexp.MustCompile(`^\+[1-9]\d{7,14}$`)
	validTypes      = map[string]bool{"tradicional": true, "simples": true, "vegana": true}
	validCategorias = map[string]bool{"adulto": true, "infantil": true, "pote": true, "takeout-completo": true}
)

// categoriaWeight retorna o peso de capacidade de cada categoria de item.
// adulto=1, pote=1, takeout-completo=1; infantil=0.5 (meia vaga — BR-ALM-EVT-009).
// Peso existe apenas em código — não é persistido nem editável por UI.
func categoriaWeight(cat string) float64 {
	if cat == "infantil" {
		return 0.5
	}
	return 1.0
}

// isDineIn classifica se uma categoria é presencial (dine-in) ou takeout.
// dine-in: adulto, infantil. takeout: pote, takeout-completo.
// Usado por telas consumidoras futuras (cozinha, check-in) — não persiste.
func isDineIn(cat string) bool {
	return cat == "adulto" || cat == "infantil"
}

// capacityDelta agrega quantidade×peso(categoria) por grupo de prato (meat=tradicional|simples, vegan=vegana).
// Retorna float64 pois infantil pesa 0.5 (torna remaining fracionário).
func capacityDelta(items []ReservaItem) (meat, vegan float64) {
	for _, item := range items {
		w := categoriaWeight(item.Categoria) * float64(item.Quantidade)
		switch item.Type {
		case "tradicional", "simples":
			meat += w
		case "vegana":
			vegan += w
		}
	}
	return
}

// dineInWeightByType agrega quantidade×peso(categoria) separado por tipo de prato,
// considerando apenas itens dine-in (isDineIn). Takeout (pote, takeout-completo) ignorado.
// Retorna (trad, simp, veg float64). infantil pesa 0.5 via categoriaWeight (BR-ALM-EVT-009).
func dineInWeightByType(items []ReservaItem) (trad, simp, veg float64) {
	for _, item := range items {
		if !isDineIn(item.Categoria) {
			continue
		}
		w := categoriaWeight(item.Categoria) * float64(item.Quantidade)
		switch item.Type {
		case "tradicional":
			trad += w
		case "simples":
			simp += w
		case "vegana":
			veg += w
		}
	}
	return
}

// walkinPoolUpdates emite []firestore.Update para as pools de walk-in cujo campo não seja nil
// (gate de modo dia — BR-ALM-CXA-003). Fórmula unificada:
//   - criação:     oldItems=nil  → consumo = novoPeso
//   - edição:      oldItems+newItems → consumo = Δ (novoPeso − velhoPeso)
//   - cancelamento: newItems=nil  → consumo = −velhoPeso (restaura)
//
// Pool pode ir a negativo (overbooking — BR-ALM-EVT-019); nunca bloqueia operação.
func walkinPoolUpdates(ev *Evento, oldItems, newItems []ReservaItem) []firestore.Update {
	oldTrad, oldSimp, oldVeg := dineInWeightByType(oldItems)
	newTrad, newSimp, newVeg := dineInWeightByType(newItems)

	var updates []firestore.Update
	if ev.TradicionalWalkinRemaining != nil {
		updates = append(updates, firestore.Update{
			Path:  "tradicionalWalkinRemaining",
			Value: *ev.TradicionalWalkinRemaining - (newTrad - oldTrad),
		})
	}
	if ev.SimplesWalkinRemaining != nil {
		updates = append(updates, firestore.Update{
			Path:  "simplesWalkinRemaining",
			Value: *ev.SimplesWalkinRemaining - (newSimp - oldSimp),
		})
	}
	if ev.VeganWalkinRemaining != nil {
		updates = append(updates, firestore.Update{
			Path:  "veganWalkinRemaining",
			Value: *ev.VeganWalkinRemaining - (newVeg - oldVeg),
		})
	}
	return updates
}

// aPagar calcula o valor a pagar da reserva (derivado, não persistido — RSV-009).
// Cada categoria lê diretamente seu campo homônimo no Evento (EVT-021, AD-028):
// adulto: quantidade×precoAdulto. infantil: quantidade×precoInfantil (independente, sem floor).
// pote: quantidade×precoPote. takeout-completo: quantidade×precoTakeoutCompleto.
// ProductItems: price×quantity; extraCharge somado; payments subtraídos.
func aPagar(r *Reserva, ev *Evento) int {
	total := 0
	for _, item := range r.Items {
		switch item.Categoria {
		case "adulto":
			total += item.Quantidade * ev.PrecoAdulto
		case "infantil":
			total += item.Quantidade * ev.PrecoInfantil
		case "pote":
			total += item.Quantidade * ev.PrecoPote
		case "takeout-completo":
			total += item.Quantidade * ev.PrecoTakeoutCompleto
		}
	}
	for _, pi := range r.ProductItems {
		total += pi.Price * pi.Quantity
	}
	total += r.ExtraCharge
	for _, p := range r.Payments {
		total -= p.Amount
	}
	return total
}

// normalizeIdentity canoniza um nome para comparação de unicidade (Q8.3):
// trim + casefold + remoção de diacríticos via NFD (golang.org/x/text).
func normalizeIdentity(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	result, _, _ := transform.String(t, strings.ToLower(strings.TrimSpace(s)))
	return result
}

// normalizeContact canoniza um contato para E.164 ou devolve erro 400 (decisão 11).
// Vazio → "". Preserva + inicial; strip de todo não-dígito (cobre NBSP, zero-width — R2-W4).
// Valida ^\+[1-9]\d{7,14}$; devolve forma canônica (+dígitos).
func normalizeContact(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	hasPlus := strings.HasPrefix(s, "+")
	onlyDigits := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
	canonical := onlyDigits
	if hasPlus {
		canonical = "+" + onlyDigits
	}
	if !e164Re.MatchString(canonical) {
		return "", &HTTPError{Code: http.StatusBadRequest, Message: "contato inválido: informe o número completo com código do país, ex.: +14165551234"}
	}
	return canonical, nil
}

// validateReservaPayload valida as invariantes estruturais do payload antes de qualquer I/O.
// Nunca dispensável por force — é integridade do dado, não gate de capacidade.
func validateReservaPayload(p ReservaPayload) error {
	if len(p.Items) == 0 && len(p.ProductItems) == 0 {
		return &HTTPError{Code: http.StatusBadRequest, Message: "a reserva deve ter ao menos um item de prato ou produto"}
	}
	if p.ExtraCharge < 0 {
		return &HTTPError{Code: http.StatusBadRequest, Message: "cobrança extra não pode ser negativa"}
	}
	typeCatSet := make(map[string]bool, len(p.Items))
	for _, item := range p.Items {
		if !validTypes[item.Type] {
			return &HTTPError{Code: http.StatusBadRequest, Message: "tipo de item inválido: use tradicional, simples ou vegana"}
		}
		if !validCategorias[item.Categoria] {
			return &HTTPError{Code: http.StatusBadRequest, Message: "categoria de item inválida: use adulto, infantil, pote ou takeout-completo"}
		}
		key := item.Type + "|" + item.Categoria
		if typeCatSet[key] {
			return &HTTPError{Code: http.StatusBadRequest, Message: "item duplicado: (tipo, categoria) deve ser único na reserva"}
		}
		typeCatSet[key] = true
		if item.Quantidade < 1 {
			return &HTTPError{Code: http.StatusBadRequest, Message: "quantidade deve ser pelo menos 1"}
		}
	}
	produtoIDSet := make(map[string]bool, len(p.ProductItems))
	for _, pi := range p.ProductItems {
		if pi.ProdutoID == "" {
			return &HTTPError{Code: http.StatusBadRequest, Message: "produtoId não pode ser vazio"}
		}
		if pi.Quantity < 1 {
			return &HTTPError{Code: http.StatusBadRequest, Message: "quantidade de produto deve ser pelo menos 1"}
		}
		if produtoIDSet[pi.ProdutoID] {
			return &HTTPError{Code: http.StatusBadRequest, Message: "produto duplicado: cada produto deve aparecer uma única vez na reserva"}
		}
		produtoIDSet[pi.ProdutoID] = true
	}
	return nil
}

// snapToReserva converte um DocumentSnapshot em *Reserva.
func snapToReserva(snap *firestore.DocumentSnapshot) *Reserva {
	r := &Reserva{ID: snap.Ref.ID}
	data := snap.Data()
	if v, ok := data["name"].(string); ok {
		r.Name = v
	}
	if v, ok := data["contact"].(string); ok {
		r.Contact = v
	}
	r.ExtraCharge = toInt(data["extraCharge"])
	if arr, ok := data["items"].([]interface{}); ok {
		for _, elem := range arr {
			if m, ok := elem.(map[string]interface{}); ok {
				item := ReservaItem{}
				if v, ok := m["type"].(string); ok {
					item.Type = v
				}
				if v, ok := m["categoria"].(string); ok {
					item.Categoria = v
				}
				item.Quantidade = toInt(m["quantidade"])
				if v, ok := m["notes"].(string); ok {
					item.Notes = v
				}
				r.Items = append(r.Items, item)
			}
		}
	}
	if arr, ok := data["productItems"].([]interface{}); ok {
		for _, elem := range arr {
			if m, ok := elem.(map[string]interface{}); ok {
				pi := ProductItem{}
				if v, ok := m["produtoId"].(string); ok {
					pi.ProdutoID = v
				}
				if v, ok := m["name"].(string); ok {
					pi.Name = v
				}
				pi.Price = toInt(m["price"])
				pi.Quantity = toInt(m["quantity"])
				r.ProductItems = append(r.ProductItems, pi)
			}
		}
	}
	if arr, ok := data["payments"].([]interface{}); ok {
		for _, elem := range arr {
			if m, ok := elem.(map[string]interface{}); ok {
				p := Payment{}
				if v, ok := m["method"].(string); ok {
					p.Method = v
				}
				p.Amount = toInt(m["amount"])
				r.Payments = append(r.Payments, p)
			}
		}
	}
	if v, ok := data["checkedInAt"].(time.Time); ok {
		r.CheckedInAt = &v
	}
	if v, ok := data["createdAt"].(time.Time); ok {
		r.CreatedAt = v
	}
	if v, ok := data["createdBy"].(string); ok {
		r.CreatedBy = v
	}
	if v, ok := data["updatedAt"].(time.Time); ok {
		r.UpdatedAt = v
	}
	// garantir slices não-nulos para JSON ([] em vez de null)
	if r.Items == nil {
		r.Items = []ReservaItem{}
	}
	if r.ProductItems == nil {
		r.ProductItems = []ProductItem{}
	}
	if r.Payments == nil {
		r.Payments = []Payment{}
	}
	return r
}

// validPaymentMethods contém os métodos de pagamento aceitos.
var validPaymentMethods = map[string]bool{"dinheiro": true, "square": true, "etransfer": true}

// validateSinglePayment valida um único pagamento (método válido + amount > 0).
// Reutilizada por validatePaymentPayload e EditPayment.
func validateSinglePayment(p Payment) error {
	if !validPaymentMethods[p.Method] {
		return &HTTPError{Code: http.StatusBadRequest, Message: "método de pagamento inválido"}
	}
	if p.Amount <= 0 {
		return &HTTPError{Code: http.StatusBadRequest, Message: "o valor do pagamento deve ser maior que zero"}
	}
	return nil
}

// validatePaymentPayload valida o payload de registro de pagamento.
// Deve ser chamado antes de qualquer I/O.
func validatePaymentPayload(p RegisterPaymentPayload) error {
	if len(p.Payments) == 0 {
		return &HTTPError{Code: http.StatusBadRequest, Message: "informe ao menos um valor de pagamento"}
	}
	for _, pay := range p.Payments {
		if err := validateSinglePayment(pay); err != nil {
			return err
		}
	}
	return nil
}

// RegisterPayment registra um ou mais pagamentos em append-only na reserva.
// RunTransaction: lê reserva + evento, append em payments[], reescreve via tx.Set(reservaData(r)) +
// audit. aPagar recomputado na resposta.
func (s *Service) RegisterPayment(ctx context.Context, actorUID string, callerRoles map[string]string, eventoID, reservaID string, p RegisterPaymentPayload) (*Reserva, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
	if err := validatePaymentPayload(p); err != nil {
		return nil, err
	}
	var result *Reserva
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
		r := snapToReserva(rSnap)

		// --- ESCRITAS ---
		r.Payments = append(r.Payments, p.Payments...)
		now := time.Now().UTC()
		r.UpdatedAt = now
		if err := tx.Set(reservaRef, reservaData(r)); err != nil {
			return err
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(actorUID, "reserva", reservaID,
				fmt.Sprintf("pagamento registrado em reserva %s (evento %s)", reservaID, eventoID))); err != nil {
			return err
		}
		r.APagar = aPagar(r, ev)
		result = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// RevokePayment remove um pagamento da reserva pela posição (identidade posicional).
// RunTransaction: requireAlmoco → getEvento/checkEditWindow → get reserva; guard de concorrência
// (len==expectedCount, index em range, payments[index]==expected) → 409 se divergir;
// remove a entrada; tx.Set(reservaData) + audit descritivo; aPagar recomputado na resposta.
func (s *Service) RevokePayment(ctx context.Context, actorUID string, callerRoles map[string]string,
	eventoID, reservaID string, index int, p RevokePaymentPayload) (*Reserva, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
	var result *Reserva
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
		r := snapToReserva(rSnap)

		// --- GUARD DE CONCORRÊNCIA ---
		if len(r.Payments) != p.ExpectedCount || index < 0 || index >= len(r.Payments) {
			return &HTTPError{Code: http.StatusConflict, Message: "os pagamentos mudaram desde que você abriu — recarregue e tente de novo"}
		}
		if r.Payments[index] != p.Expected {
			return &HTTPError{Code: http.StatusConflict, Message: "os pagamentos mudaram desde que você abriu — recarregue e tente de novo"}
		}

		// --- ESCRITAS ---
		exp := r.Payments[index]
		r.Payments = append(r.Payments[:index], r.Payments[index+1:]...)
		now := time.Now().UTC()
		r.UpdatedAt = now
		if err := tx.Set(reservaRef, reservaData(r)); err != nil {
			return err
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(actorUID, "reserva", reservaID,
				fmt.Sprintf("pagamento revogado (%s, %d centavos) em reserva %s (evento %s)", exp.Method, exp.Amount, reservaID, eventoID))); err != nil {
			return err
		}
		r.APagar = aPagar(r, ev)
		result = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// EditPayment substitui um pagamento da reserva pela posição (identidade posicional).
// requireAlmoco → validateSinglePayment (do novo valor, pré-I/O, 403 antes de 400) →
// RunTransaction: getEvento/checkEditWindow → get reserva; guard de concorrência idêntico ao
// RevokePayment; substitui payments[index]; tx.Set + audit antes→depois; aPagar recomputado.
func (s *Service) EditPayment(ctx context.Context, actorUID string, callerRoles map[string]string,
	eventoID, reservaID string, index int, p EditPaymentPayload) (*Reserva, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
	// Validação do novo valor antes de qualquer I/O (permite teste 400 com client nil).
	if err := validateSinglePayment(Payment{Method: p.Method, Amount: p.Amount}); err != nil {
		return nil, err
	}
	var result *Reserva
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
		r := snapToReserva(rSnap)

		// --- GUARD DE CONCORRÊNCIA ---
		if len(r.Payments) != p.ExpectedCount || index < 0 || index >= len(r.Payments) {
			return &HTTPError{Code: http.StatusConflict, Message: "os pagamentos mudaram desde que você abriu — recarregue e tente de novo"}
		}
		if r.Payments[index] != p.Expected {
			return &HTTPError{Code: http.StatusConflict, Message: "os pagamentos mudaram desde que você abriu — recarregue e tente de novo"}
		}

		// --- ESCRITAS ---
		old := r.Payments[index]
		novo := Payment{Method: p.Method, Amount: p.Amount}
		r.Payments[index] = novo
		now := time.Now().UTC()
		r.UpdatedAt = now
		if err := tx.Set(reservaRef, reservaData(r)); err != nil {
			return err
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(actorUID, "reserva", reservaID,
				fmt.Sprintf("pagamento editado (%s %d → %s %d centavos) em reserva %s (evento %s)", old.Method, old.Amount, novo.Method, novo.Amount, reservaID, eventoID))); err != nil {
			return err
		}
		r.APagar = aPagar(r, ev)
		result = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// SetCheckin marca a reserva como presente (checkedInAt = now).
// RunTransaction: lê reserva + evento, seta checkedInAt, reescreve via tx.Set(reservaData(r)) + audit.
func (s *Service) SetCheckin(ctx context.Context, actorUID string, callerRoles map[string]string, eventoID, reservaID string) (*Reserva, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
	var result *Reserva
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
		r := snapToReserva(rSnap)

		// --- ESCRITAS ---
		now := time.Now().UTC()
		r.CheckedInAt = &now
		r.UpdatedAt = now
		if err := tx.Set(reservaRef, reservaData(r)); err != nil {
			return err
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(actorUID, "reserva", reservaID,
				fmt.Sprintf("check-in em reserva %s (evento %s)", reservaID, eventoID))); err != nil {
			return err
		}
		r.APagar = aPagar(r, ev)
		result = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// UnsetCheckin desfaz o check-in da reserva (checkedInAt = nil).
// RunTransaction: lê reserva + evento, limpa checkedInAt, reescreve via tx.Set(reservaData(r)) + audit.
func (s *Service) UnsetCheckin(ctx context.Context, actorUID string, callerRoles map[string]string, eventoID, reservaID string) (*Reserva, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
	var result *Reserva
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
		r := snapToReserva(rSnap)

		// --- ESCRITAS ---
		now := time.Now().UTC()
		r.CheckedInAt = nil
		r.UpdatedAt = now
		if err := tx.Set(reservaRef, reservaData(r)); err != nil {
			return err
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(actorUID, "reserva", reservaID,
				fmt.Sprintf("check-in desfeito em reserva %s (evento %s)", reservaID, eventoID))); err != nil {
			return err
		}
		r.APagar = aPagar(r, ev)
		result = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// DeleteReserva cancela uma reserva (hard delete) restaurando capacidade e estoque.
// RSV-015: rejeita com 409 se a reserva já possui check-in (checkedInAt != nil).
func (s *Service) DeleteReserva(ctx context.Context, actorUID string, callerRoles map[string]string, eventoID, reservaID string) (*DeleteReservaResult, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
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
		reserva := snapToReserva(rSnap)
		// RSV-015: impede cancelamento de reserva com check-in.
		if reserva.CheckedInAt != nil {
			return &HTTPError{Code: http.StatusConflict, Message: "não é possível cancelar uma reserva com check-in"}
		}

		produtoSnaps := make(map[string]*firestore.DocumentSnapshot, len(reserva.ProductItems))
		for _, pi := range reserva.ProductItems {
			ref := eventoRef.Collection(produtosSub).Doc(pi.ProdutoID)
			snap, err := tx.Get(ref)
			if status.Code(err) == codes.NotFound {
				produtoSnaps[pi.ProdutoID] = nil // produto deletado-depois → pula restauração
				continue
			}
			if err != nil {
				return err
			}
			produtoSnaps[pi.ProdutoID] = snap
		}

		// --- ESCRITAS ---
		meatΔ, veganΔ := capacityDelta(reserva.Items)
		// Restaura meatRemaining/veganRemaining + pools walk-in em modo dia (AD-032).
		// newItems=nil → walkinPoolUpdates devolve o peso dine-in cancelado à pool.
		eventoUpdates := []firestore.Update{
			{Path: "meatRemaining", Value: ev.MeatRemaining + meatΔ},
			{Path: "veganRemaining", Value: ev.VeganRemaining + veganΔ},
		}
		eventoUpdates = append(eventoUpdates, walkinPoolUpdates(ev, reserva.Items, nil)...)
		if err := tx.Update(eventoRef, eventoUpdates); err != nil {
			return err
		}
		for _, pi := range reserva.ProductItems {
			snap := produtoSnaps[pi.ProdutoID]
			if snap == nil {
				continue
			}
			prod := snapToProduto(snap)
			if prod.Remaining == -1 {
				continue // ilimitado — não toca (PRD-005/007)
			}
			// restauração aditiva; devolução a prod em remaining==0 = reembolso de venda a descoberto (decisão 5/9)
			if err := tx.Update(snap.Ref, []firestore.Update{
				{Path: "remaining", Value: prod.Remaining + pi.Quantity},
			}); err != nil {
				return err
			}
		}
		if err := tx.Delete(reservaRef); err != nil {
			return err
		}
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(actorUID, "reserva", reservaID,
				fmt.Sprintf("reserva cancelada em evento %s: %s", eventoID, reserva.Name)))
	})
	if err != nil {
		return nil, err
	}
	return &DeleteReservaResult{ReservaID: reservaID, EventoID: eventoID}, nil
}

// ListReservas retorna todas as reservas do evento, ordenadas por createdAt, com aPagar derivado.
// Lê o evento uma vez para calcular aPagar de cada reserva.
func (s *Service) ListReservas(ctx context.Context, callerRoles map[string]string, eventoID string) ([]*Reserva, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
	eventoRef := s.fs.Collection(collection).Doc(eventoID)
	evSnap, err := eventoRef.Get(ctx)
	if status.Code(err) == codes.NotFound {
		return nil, &HTTPError{Code: http.StatusNotFound, Message: "evento não encontrado"}
	}
	if err != nil {
		return nil, err
	}
	ev := snapToEvento(evSnap)
	snaps, err := eventoRef.Collection(reservasSub).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	reservas := make([]*Reserva, 0, len(snaps))
	for _, snap := range snaps {
		r := snapToReserva(snap)
		r.APagar = aPagar(r, ev)
		reservas = append(reservas, r)
	}
	sort.Slice(reservas, func(i, j int) bool {
		return reservas[i].CreatedAt.Before(reservas[j].CreatedAt)
	})
	return reservas, nil
}

// payloadToItems converte []ReservaItemPayload em []ReservaItem.
func payloadToItems(items []ReservaItemPayload) []ReservaItem {
	result := make([]ReservaItem, len(items))
	for i, item := range items {
		result[i] = ReservaItem{
			Type:       item.Type,
			Categoria:  item.Categoria,
			Quantidade: item.Quantidade,
			Notes:      item.Notes,
		}
	}
	return result
}

// CreateReserva cria uma nova reserva sob o evento.
// Valida permissão e payload antes do I/O; toda lógica de capacidade/estoque dentro da transação.
// Sob force: prato vai negativo; produto com piso em 0 (Opção C, não vai negativo — AD-002).
func (s *Service) CreateReserva(ctx context.Context, actorUID string, callerRoles map[string]string, eventoID string, p ReservaPayload) (*Reserva, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
	contact, err := normalizeContact(p.Contact)
	if err != nil {
		return nil, err
	}
	p.Contact = contact
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "nome não pode ser vazio"}
	}
	if err := validateReservaPayload(p); err != nil {
		return nil, err
	}

	// coletar produtoIds distintos para leitura em transação
	var produtoIDs []string
	pidSeen := make(map[string]bool, len(p.ProductItems))
	for _, pi := range p.ProductItems {
		if !pidSeen[pi.ProdutoID] {
			produtoIDs = append(produtoIDs, pi.ProdutoID)
			pidSeen[pi.ProdutoID] = true
		}
	}

	var created *Reserva
	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		// --- LEITURAS (antes de qualquer escrita) ---
		ev, err := getEventoInTx(tx, s.fs, eventoID)
		if err != nil {
			return err
		}
		if err := checkEditWindow(ev); err != nil {
			return err
		}
		eventoRef := s.fs.Collection(collection).Doc(eventoID)
		reservaSnaps, err := tx.Documents(eventoRef.Collection(reservasSub)).GetAll()
		if err != nil {
			return err
		}
		produtoSnaps := make(map[string]*firestore.DocumentSnapshot, len(produtoIDs))
		for _, pid := range produtoIDs {
			ref := eventoRef.Collection(produtosSub).Doc(pid)
			snap, err := tx.Get(ref)
			if status.Code(err) == codes.NotFound {
				return &HTTPError{Code: http.StatusNotFound, Message: "produto não está mais disponível"}
			}
			if err != nil {
				return err
			}
			produtoSnaps[pid] = snap
		}

		// --- DECISÕES ---
		normName := normalizeIdentity(p.Name)
		if !p.Force {
			for _, rs := range reservaSnaps {
				ex := snapToReserva(rs)
				if normalizeIdentity(ex.Name) == normName {
					return &HTTPError{Code: http.StatusConflict, Message: "já existe uma reserva com este nome neste evento"}
				}
				if p.Contact != "" && ex.Contact == p.Contact {
					return &HTTPError{Code: http.StatusConflict, Message: "já existe uma reserva com este contato neste evento"}
				}
			}
		}
		meatΔ, veganΔ := capacityDelta(payloadToItems(p.Items))
		newMeat := ev.MeatRemaining - meatΔ
		newVegan := ev.VeganRemaining - veganΔ
		if !p.Force && newMeat < 0 {
			return &HTTPError{Code: http.StatusConflict, Message: "capacidade de carne insuficiente"}
		}
		if !p.Force && newVegan < 0 {
			return &HTTPError{Code: http.StatusConflict, Message: "capacidade de vegana insuficiente"}
		}

		type produtoUpdate struct {
			ref          *firestore.DocumentRef
			newRemaining int
		}
		var produtoUpdates []produtoUpdate
		productItems := make([]ProductItem, len(p.ProductItems))
		for i, pi := range p.ProductItems {
			snap := produtoSnaps[pi.ProdutoID]
			prod := snapToProduto(snap)
			productItems[i] = ProductItem{
				ProdutoID: pi.ProdutoID,
				Name:      prod.Name,
				Price:     prod.Price,
				Quantity:  pi.Quantity,
			}
			if prod.Remaining == -1 {
				continue
			}
			newR := prod.Remaining - pi.Quantity
			if !p.Force && newR < 0 {
				return &HTTPError{Code: http.StatusConflict, Message: fmt.Sprintf("estoque insuficiente para o produto '%s'", prod.Name)}
			}
			if p.Force && newR < 0 {
				newR = 0 // piso em 0, Opção C — produto nunca fica negativo
			}
			produtoUpdates = append(produtoUpdates, produtoUpdate{ref: snap.Ref, newRemaining: newR})
		}

		// --- ESCRITAS ---
		reservaRef := eventoRef.Collection(reservasSub).NewDoc()
		now := time.Now().UTC()
		// Walk-in: quem chega sem reserva já está presente → checkedInAt = agora (AD-029).
		// Reserva normal nasce não-presente (checkedInAt = nil).
		var checkedInAt *time.Time
		if p.WalkIn {
			checkedInAt = &now
		}
		reserva := &Reserva{
			ID:           reservaRef.ID,
			Name:         p.Name,
			Contact:      p.Contact,
			Items:        payloadToItems(p.Items),
			ProductItems: productItems,
			ExtraCharge:  p.ExtraCharge,
			Payments:     []Payment{},
			CheckedInAt:  checkedInAt,
			CreatedAt:    now,
			UpdatedAt:    now,
			CreatedBy:    actorUID,
		}
		if err := tx.Create(reservaRef, reservaData(reserva)); err != nil {
			return err
		}
		// evento: meatRemaining/veganRemaining + pools walk-in em modo dia (AD-032).
		// updatedAt não bumpa (R2-N1). Pool walk-in pode ir a negativo (BR-ALM-EVT-019).
		eventoUpdates := []firestore.Update{
			{Path: "meatRemaining", Value: newMeat},
			{Path: "veganRemaining", Value: newVegan},
		}
		eventoUpdates = append(eventoUpdates, walkinPoolUpdates(ev, nil, reserva.Items)...)
		if err := tx.Update(eventoRef, eventoUpdates); err != nil {
			return err
		}
		for _, pu := range produtoUpdates {
			if err := tx.Update(pu.ref, []firestore.Update{
				{Path: "remaining", Value: pu.newRemaining},
			}); err != nil {
				return err
			}
		}
		auditMsg := fmt.Sprintf("reserva criada em evento %s: %s", eventoID, reserva.Name)
		if p.WalkIn {
			auditMsg = fmt.Sprintf("reserva walk-in criada (já presente) em evento %s: %s", eventoID, reserva.Name)
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(actorUID, "reserva", reservaRef.ID, auditMsg)); err != nil {
			return err
		}
		reserva.APagar = aPagar(reserva, ev)
		created = reserva
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// UpdateReserva edita uma reserva via PATCH full-array replace.
// Gateamento de capacidade (force) vale tanto para criação quanto para edição.
// Preserva payments/checkedInAt/createdAt/createdBy; updatedAt = now; 1 audit.
// R3-W1: produtoId NOVO inexistente → 404 (nunca dispensado por force); produtoId
// só-antigo removido e deletado-depois → pula restauração, edição prossegue (200).
func (s *Service) UpdateReserva(ctx context.Context, actorUID string, callerRoles map[string]string, eventoID, reservaID string, p ReservaPayload) (*Reserva, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
	contact, err := normalizeContact(p.Contact)
	if err != nil {
		return nil, err
	}
	p.Contact = contact
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "nome não pode ser vazio"}
	}
	if err := validateReservaPayload(p); err != nil {
		return nil, err
	}

	// coletar todos os produtoIds distintos da união (antigos ∪ novos) — lidos na tx
	newPIDSet := make(map[string]bool, len(p.ProductItems))
	for _, pi := range p.ProductItems {
		newPIDSet[pi.ProdutoID] = true
	}

	var updated *Reserva
	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		// --- LEITURAS (todas antes das escritas) ---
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
		old := snapToReserva(rSnap)

		// ler todas as outras reservas para unicidade
		allReservaSnaps, err := tx.Documents(eventoRef.Collection(reservasSub)).GetAll()
		if err != nil {
			return err
		}

		// coletar union(antigos ∪ novos) de produtoIds
		oldPIDSet := make(map[string]bool, len(old.ProductItems))
		for _, pi := range old.ProductItems {
			oldPIDSet[pi.ProdutoID] = true
		}
		unionPIDs := make([]string, 0, len(oldPIDSet)+len(newPIDSet))
		seen := make(map[string]bool)
		for pid := range newPIDSet {
			if !seen[pid] {
				unionPIDs = append(unionPIDs, pid)
				seen[pid] = true
			}
		}
		for pid := range oldPIDSet {
			if !seen[pid] {
				unionPIDs = append(unionPIDs, pid)
				seen[pid] = true
			}
		}
		produtoSnaps := make(map[string]*firestore.DocumentSnapshot, len(unionPIDs))
		for _, pid := range unionPIDs {
			ref := eventoRef.Collection(produtosSub).Doc(pid)
			snap, err := tx.Get(ref)
			if status.Code(err) == codes.NotFound {
				// R3-W1: classificar existência
				// produto NOVO (no conjunto de entrada) inexistente → 404 (nunca dispensado)
				if newPIDSet[pid] {
					return &HTTPError{Code: http.StatusNotFound, Message: "produto não está mais disponível"}
				}
				// produto só-antigo (Δ<0, sendo removido) e deletado-depois → pula restauração
				produtoSnaps[pid] = nil
				continue
			}
			if err != nil {
				return err
			}
			produtoSnaps[pid] = snap
		}

		// --- DECISÕES ---
		normName := normalizeIdentity(p.Name)
		if !p.Force {
			for _, rs := range allReservaSnaps {
				if rs.Ref.ID == reservaID {
					continue // excluir a própria reserva da checagem
				}
				ex := snapToReserva(rs)
				if normalizeIdentity(ex.Name) == normName {
					return &HTTPError{Code: http.StatusConflict, Message: "já existe uma reserva com este nome neste evento"}
				}
				if p.Contact != "" && ex.Contact == p.Contact {
					return &HTTPError{Code: http.StatusConflict, Message: "já existe uma reserva com este contato neste evento"}
				}
			}
		}

		// delta de capacidade de prato
		newItems := payloadToItems(p.Items)
		newMeatΔ, newVeganΔ := capacityDelta(newItems)
		oldMeatΔ, oldVeganΔ := capacityDelta(old.Items)
		meatΔ := newMeatΔ - oldMeatΔ
		veganΔ := newVeganΔ - oldVeganΔ
		newMeat := ev.MeatRemaining - meatΔ
		newVegan := ev.VeganRemaining - veganΔ
		if !p.Force && newMeat < 0 {
			return &HTTPError{Code: http.StatusConflict, Message: "capacidade de carne insuficiente"}
		}
		if !p.Force && newVegan < 0 {
			return &HTTPError{Code: http.StatusConflict, Message: "capacidade de vegana insuficiente"}
		}

		// delta de estoque de produto + snapshot
		oldQtyMap := make(map[string]int, len(old.ProductItems))
		for _, pi := range old.ProductItems {
			oldQtyMap[pi.ProdutoID] = pi.Quantity
		}
		oldSnapshotMap := make(map[string]ProductItem, len(old.ProductItems))
		for _, pi := range old.ProductItems {
			oldSnapshotMap[pi.ProdutoID] = pi
		}
		newQtyMap := make(map[string]int, len(p.ProductItems))
		for _, pi := range p.ProductItems {
			newQtyMap[pi.ProdutoID] = pi.Quantity
		}

		type produtoUpdate struct {
			ref          *firestore.DocumentRef
			newRemaining int
		}
		var produtoUpdates []produtoUpdate
		productItems := make([]ProductItem, len(p.ProductItems))
		for i, pi := range p.ProductItems {
			snap := produtoSnaps[pi.ProdutoID] // garantido não-nil (novos validados acima)
			prod := snapToProduto(snap)
			// snapshot: preservar antigo se prod já estava na reserva; novo se é produto novo
			if old, exists := oldSnapshotMap[pi.ProdutoID]; exists {
				productItems[i] = ProductItem{
					ProdutoID: pi.ProdutoID,
					Name:      old.Name,
					Price:     old.Price,
					Quantity:  pi.Quantity,
				}
			} else {
				productItems[i] = ProductItem{
					ProdutoID: pi.ProdutoID,
					Name:      prod.Name,
					Price:     prod.Price,
					Quantity:  pi.Quantity,
				}
			}
			if prod.Remaining == -1 {
				continue
			}
			Δ := pi.Quantity - oldQtyMap[pi.ProdutoID] // positivo = mais consumo, negativo = devolução
			newR := prod.Remaining - Δ
			if !p.Force && newR < 0 {
				return &HTTPError{Code: http.StatusConflict, Message: fmt.Sprintf("estoque insuficiente para o produto '%s'", prod.Name)}
			}
			if p.Force && newR < 0 {
				newR = 0 // piso em 0, Opção C
			}
			produtoUpdates = append(produtoUpdates, produtoUpdate{ref: snap.Ref, newRemaining: newR})
		}
		// produtos só-antigos (sendo removidos): restaurar remaining se existente e não-ilimitado
		for _, oldPI := range old.ProductItems {
			if newQtyMap[oldPI.ProdutoID] > 0 {
				continue // ainda está no conjunto novo — já tratado acima
			}
			snap := produtoSnaps[oldPI.ProdutoID]
			if snap == nil {
				continue // produto deletado-depois — pula restauração (R3-W1 edge case Q4)
			}
			prod := snapToProduto(snap)
			if prod.Remaining == -1 {
				continue
			}
			// Δ < 0 (remoção completa): restaurar oldPI.Quantity
			newR := prod.Remaining + oldPI.Quantity
			produtoUpdates = append(produtoUpdates, produtoUpdate{ref: snap.Ref, newRemaining: newR})
		}

		// --- ESCRITAS ---
		now := time.Now().UTC()
		reserva := &Reserva{
			ID:           reservaID,
			Name:         p.Name,
			Contact:      p.Contact,
			Items:        newItems,
			ProductItems: productItems,
			ExtraCharge:  p.ExtraCharge,
			Payments:     old.Payments,
			CheckedInAt:  old.CheckedInAt,
			CreatedAt:    old.CreatedAt,
			CreatedBy:    old.CreatedBy,
			UpdatedAt:    now,
		}
		if err := tx.Set(reservaRef, reservaData(reserva)); err != nil {
			return err
		}
		// meatRemaining/veganRemaining + pools walk-in em modo dia (AD-032).
		// Delta = newItems − old.Items; pool pode ir a negativo (BR-ALM-EVT-019).
		eventoUpdates := []firestore.Update{
			{Path: "meatRemaining", Value: newMeat},
			{Path: "veganRemaining", Value: newVegan},
		}
		eventoUpdates = append(eventoUpdates, walkinPoolUpdates(ev, old.Items, newItems)...)
		if err := tx.Update(eventoRef, eventoUpdates); err != nil {
			return err
		}
		for _, pu := range produtoUpdates {
			if err := tx.Update(pu.ref, []firestore.Update{
				{Path: "remaining", Value: pu.newRemaining},
			}); err != nil {
				return err
			}
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(actorUID, "reserva", reservaID,
				fmt.Sprintf("reserva editada em evento %s: %s", eventoID, reserva.Name))); err != nil {
			return err
		}
		reserva.APagar = aPagar(reserva, ev)
		updated = reserva
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// reservaData monta o mapa persistido em reservas/{id} (camelCase).
// APagar não é incluído — derivado, não persistido (RSV-009).
func reservaData(r *Reserva) map[string]interface{} {
	items := make([]map[string]interface{}, len(r.Items))
	for i, item := range r.Items {
		items[i] = map[string]interface{}{
			"type":       item.Type,
			"categoria":  item.Categoria,
			"quantidade": item.Quantidade,
			"notes":      item.Notes,
		}
	}
	productItems := make([]map[string]interface{}, len(r.ProductItems))
	for i, pi := range r.ProductItems {
		productItems[i] = map[string]interface{}{
			"produtoId": pi.ProdutoID,
			"name":      pi.Name,
			"price":     pi.Price,
			"quantity":  pi.Quantity,
		}
	}
	payments := make([]map[string]interface{}, len(r.Payments))
	for i, p := range r.Payments {
		payments[i] = map[string]interface{}{
			"method": p.Method,
			"amount": p.Amount,
		}
	}
	return map[string]interface{}{
		"name":         r.Name,
		"contact":      r.Contact,
		"items":        items,
		"productItems": productItems,
		"extraCharge":  r.ExtraCharge,
		"payments":     payments,
		"checkedInAt":  r.CheckedInAt,
		"createdAt":    r.CreatedAt,
		"createdBy":    r.CreatedBy,
		"updatedAt":    r.UpdatedAt,
	}
}
