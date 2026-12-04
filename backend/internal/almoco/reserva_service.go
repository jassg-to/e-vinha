package almoco

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

var (
	validTypes      = map[string]bool{"tradicional": true, "simples": true, "vegana": true}
	validCategorias = map[string]bool{"adulto": true, "infantil": true, "pote": true, "takeout-completo": true}
)

// parseNullableField interpreta um json.RawMessage com semântica de PATCH (AD-003):
//   - ausente (chave não enviada) → present=false, no-op
//   - "null" (JSON null explícito) → present=true, value=nil (limpar)
//   - `"valor"` → present=true, value=&string (setar)
//
// Cópia local do padrão de atendimento/pessoas/membros — quinto clone do helper,
// duplicação aceita (mesmo precedente de pessoaIdentity/orfaoPlaceholder).
func parseNullableField(raw json.RawMessage) (present bool, value *string, err error) {
	if len(raw) == 0 {
		return false, nil, nil
	}
	if string(raw) == "null" {
		return true, nil, nil
	}
	var s string
	if err = json.Unmarshal(raw, &s); err != nil {
		return true, nil, err
	}
	return true, &s, nil
}

// resolveVinculoChain delega a pessoas.ResolveChain (D1 — dono único da cadeia
// de mesclagem) e mapeia os sentinelas para o HTTPError do almoco. Mesmo padrão
// de pessoasmerge.resolveTombstoneChain — copiado dali em vez de reinventado
// (CriticReview R1-A1): pessoas.ResolveChain espera get func(id string)
// (*firestore.DocumentSnapshot, error), não tx.Get(*firestore.DocumentRef) cru.
func resolveVinculoChain(get func(id string) (*firestore.DocumentSnapshot, error), id string) (canonicalID string, snap *firestore.DocumentSnapshot, err error) {
	canonicalID, snap, err = pessoas.ResolveChain(get, id)
	if err != nil {
		if errors.Is(err, pessoas.ErrPessoaNaoEncontrada) {
			return "", nil, &HTTPError{Code: http.StatusBadRequest, Message: "pessoa não encontrada"}
		}
		if errors.Is(err, pessoas.ErrCadeiaCorrompida) {
			return "", nil, &HTTPError{Code: http.StatusInternalServerError, Message: "cadeia de mesclagem corrompida"}
		}
		return "", nil, err
	}
	return canonicalID, snap, nil
}

// orfaoPlaceholder é exibido quando a Pessoa vinculada não é encontrada
// (tombstone irrecuperável ou pessoaId vazio) — quarto clone entre módulos
// (atendimento, membros, pessoas), duplicação aceita com o mesmo precedente
// que a P10 usou para o quinto clone de parseNullableField (AD-003).
const orfaoPlaceholder = "(pessoa não encontrada)"

// pessoaIdentity extrai name/contact de um snapshot de pessoas/{id}. Nil-safe:
// snap == nil devolve o placeholder em vez de propagar erro — é o resultado
// de ResolveChainSoft/ResolveChainBatch degradando (pessoaId vazio,
// tombstone irrecuperável, cadeia estourada — F1/F3, A2). !snap.Exists()
// cobre só o caso em que a Pessoa foi APAGADA de verdade (console, restore,
// runbook de reset) — NÃO é o mesmo caso que tombstone: um tombstone EXISTE
// (mergedInto preenchido, name/contact preservados por desenho); "documento
// inexistente" é outra coisa. Confundir os dois foi exatamente o que a
// auditoria de origem pegou nos comentários deste módulo (F1). Mesmo idioma
// de atendimento.pessoaIdentity/membros.pessoaInfoFromSnap.
func pessoaIdentity(snap *firestore.DocumentSnapshot) (name, contact string) {
	if snap == nil || !snap.Exists() {
		return orfaoPlaceholder, ""
	}
	data := snap.Data()
	if v, ok := data["name"].(string); ok {
		name = v
	}
	if v, ok := data["contact"].(string); ok {
		contact = v
	}
	return name, contact
}

// identidadeDaReserva devolve name/contact para a resposta de uma reserva
// (lancamento-almoco D1). Reserva anônima devolve "", "" (o SPA mostra o rótulo próprio);
// qualquer outra delega a pessoaIdentity, inclusive o placeholder da órfã legada
// (pessoaId "" com anonimo false, BR-ALM-RSV-027), que NÃO vira anônima em silêncio.
func identidadeDaReserva(r *Reserva, snap *firestore.DocumentSnapshot) (name, contact string) {
	if r.Anonimo {
		return "", ""
	}
	return pessoaIdentity(snap)
}

// curarVinculo regrava r.PessoaID para o id canônico de carona (F1, A4) —
// SÓ quando canonicalID é não-vazio e difere do que já está persistido.
// Cadeia irrecuperável devolve "" de ResolveChainSoft; curar sem exigir
// não-vazio gravaria pessoaId: "" num vínculo OBRIGATÓRIO desde a P11
// (AD-046) — a mordida que existe para consertar a consistência do vínculo
// passaria a destruí-lo, silenciosamente, no caso degenerado (R1-B1 do
// Architect.md). Comparar contra o valor atual evita sufixo de audit falso
// quando o documento já estava canônico. Devolve se curou, para o chamador
// decidir se anexa pessoas.SufixoCuraVinculo à mensagem de audit — nunca um
// registro de audit próprio (R7): a cura é carona na mutação que já ia
// acontecer, nunca uma segunda escrita.
func curarVinculo(r *Reserva, canonicalID string) (curou bool) {
	if canonicalID == "" || canonicalID == r.PessoaID {
		return false
	}
	r.PessoaID = canonicalID
	return true
}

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
// Pool pode ir a negativo (overbooking — BR-ALM-EVT-019). Esta função continua sem
// bloquear nada: quem pede confirmação é estourosVagas, no gate de 3 tipos (D2 da
// spec lancamento-almoco), que usa a vaga como gatilho a partir do dia do evento.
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

// validateReservaPayload valida as invariantes estruturais do payload antes de qualquer I/O.
// Nunca dispensável por force — é integridade do dado, não gate de capacidade.
func validateReservaPayload(p ReservaPayload) error {
	if len(p.Items) == 0 && len(p.ProductItems) == 0 {
		return &HTTPError{Code: http.StatusBadRequest, Message: MsgReservaSemItem}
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
	// name/contact NÃO são lidos aqui (P11) — deixaram de ser persistidos no
	// documento. Ausência deliberada: um caminho de resposta que esqueça o
	// join com pessoas/{id} devolve nome vazio (defeito visível) em vez de um
	// valor antigo plausível (defeito silencioso). Quem preenche
	// r.Name/r.Contact é sempre pessoaIdentity, depois desta função.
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
	if v, ok := data["pessoaId"].(string); ok {
		r.PessoaID = v
	}
	// Ausente = false (toda reserva anterior ao lancamento-almoco, D1).
	if v, ok := data["anonimo"].(bool); ok {
		r.Anonimo = v
	}
	// Reserva antiga sem o campo = anotação vazia (D1). items[].notes legado é ignorado (D5).
	if v, ok := data["anotacao"].(string); ok {
		r.Anotacao = v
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
func (s *Service) RegisterPayment(ctx context.Context, pr pessoas.Principal, eventoID, reservaID string, p RegisterPaymentPayload) (*Reserva, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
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
		if err := s.checkEditWindow(ev); err != nil {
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
		// ResolveChainSoft trata PessoaID vazio (sem leitura nenhuma),
		// tombstone irrecuperável e cadeia estourada com o mesmo par vazio
		// → placeholder (F1/F3, A2). Erro de infraestrutura ainda propaga.
		canonID, pessoaSnap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, r.PessoaID)
		if err != nil {
			return err
		}
		r.Name, r.Contact = identidadeDaReserva(r, pessoaSnap)

		// --- ESCRITAS ---
		r.Payments = append(r.Payments, p.Payments...)
		now := time.Now().UTC()
		r.UpdatedAt = now
		// Cura de carona (F1/A4): tx.Set do documento inteiro já acontece por
		// outro motivo — zero escrita adicional.
		curou := curarVinculo(r, canonID)
		if err := tx.Set(reservaRef, reservaData(r)); err != nil {
			return err
		}
		msg := fmt.Sprintf("pagamento registrado em reserva %s (evento %s)", reservaID, eventoID)
		if curou {
			msg += pessoas.SufixoCuraVinculo
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "reserva", reservaID, msg)); err != nil {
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
func (s *Service) RevokePayment(ctx context.Context, pr pessoas.Principal,
	eventoID, reservaID string, index int, p RevokePaymentPayload) (*Reserva, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}
	var result *Reserva
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		// --- LEITURAS ---
		ev, err := getEventoInTx(tx, s.fs, eventoID)
		if err != nil {
			return err
		}
		if err := s.checkEditWindow(ev); err != nil {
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
		// ResolveChainSoft trata PessoaID vazio, tombstone irrecuperável e
		// cadeia estourada com o mesmo par vazio → placeholder (F1/F3, A2).
		// Erro de infraestrutura ainda propaga.
		canonID, pessoaSnap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, r.PessoaID)
		if err != nil {
			return err
		}
		r.Name, r.Contact = identidadeDaReserva(r, pessoaSnap)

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
		// Cura de carona (F1/A4): tx.Set do documento inteiro já acontece por
		// outro motivo — zero escrita adicional.
		curou := curarVinculo(r, canonID)
		if err := tx.Set(reservaRef, reservaData(r)); err != nil {
			return err
		}
		msg := fmt.Sprintf("pagamento revogado (%s, %d centavos) em reserva %s (evento %s)", exp.Method, exp.Amount, reservaID, eventoID)
		if curou {
			msg += pessoas.SufixoCuraVinculo
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "reserva", reservaID, msg)); err != nil {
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
func (s *Service) EditPayment(ctx context.Context, pr pessoas.Principal,
	eventoID, reservaID string, index int, p EditPaymentPayload) (*Reserva, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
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
		if err := s.checkEditWindow(ev); err != nil {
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
		// ResolveChainSoft trata PessoaID vazio, tombstone irrecuperável e
		// cadeia estourada com o mesmo par vazio → placeholder (F1/F3, A2).
		// Erro de infraestrutura ainda propaga.
		canonID, pessoaSnap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, r.PessoaID)
		if err != nil {
			return err
		}
		r.Name, r.Contact = identidadeDaReserva(r, pessoaSnap)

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
		// Cura de carona (F1/A4): tx.Set do documento inteiro já acontece por
		// outro motivo — zero escrita adicional.
		curou := curarVinculo(r, canonID)
		if err := tx.Set(reservaRef, reservaData(r)); err != nil {
			return err
		}
		msg := fmt.Sprintf("pagamento editado (%s %d → %s %d centavos) em reserva %s (evento %s)", old.Method, old.Amount, novo.Method, novo.Amount, reservaID, eventoID)
		if curou {
			msg += pessoas.SufixoCuraVinculo
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "reserva", reservaID, msg)); err != nil {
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
func (s *Service) SetCheckin(ctx context.Context, pr pessoas.Principal, eventoID, reservaID string) (*Reserva, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}
	var result *Reserva
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		// --- LEITURAS ---
		ev, err := getEventoInTx(tx, s.fs, eventoID)
		if err != nil {
			return err
		}
		if err := s.checkEditWindow(ev); err != nil {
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
		// ResolveChainSoft trata PessoaID vazio, tombstone irrecuperável e
		// cadeia estourada com o mesmo par vazio → placeholder (F1/F3, A2).
		// Erro de infraestrutura ainda propaga.
		canonID, pessoaSnap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, r.PessoaID)
		if err != nil {
			return err
		}
		r.Name, r.Contact = identidadeDaReserva(r, pessoaSnap)

		// --- ESCRITAS ---
		now := time.Now().UTC()
		r.CheckedInAt = &now
		r.UpdatedAt = now
		// Cura de carona (F1/A4): tx.Set do documento inteiro já acontece por
		// outro motivo — zero escrita adicional.
		curou := curarVinculo(r, canonID)
		if err := tx.Set(reservaRef, reservaData(r)); err != nil {
			return err
		}
		msg := fmt.Sprintf("check-in em reserva %s (evento %s)", reservaID, eventoID)
		if curou {
			msg += pessoas.SufixoCuraVinculo
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "reserva", reservaID, msg)); err != nil {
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

// SetCheckinEm é SetCheckin com o instante fornecido, em vez de time.Now().
// Existe SÓ no caminho de carga histórica (specs/archive/2026-09-05-importacao-dados-reais-2026,
// Architect.md §D4): a mesma chamada de DefinirPoliticaDeData que instala a
// política de guardas marca s.cargaAutorizada, provando que um destino já foi
// verificado (carga.Abrir/AbrirProducao). Fora do caminho de carga, devolve
// 409 ANTES de qualquer I/O — não depende da política de guardas de data:
// um check-in retroativo não é regra suspensa, é o único valor honesto
// quando a planilha só guarda o dia, não a hora.
func (s *Service) SetCheckinEm(ctx context.Context, pr pessoas.Principal, eventoID, reservaID string, quando time.Time) (*Reserva, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}
	if !s.cargaAutorizada {
		return nil, &HTTPError{Code: http.StatusConflict, Message: "check-in com instante explícito só é permitido no caminho de carga histórica"}
	}
	var result *Reserva
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		// --- LEITURAS ---
		ev, err := getEventoInTx(tx, s.fs, eventoID)
		if err != nil {
			return err
		}
		if err := s.checkEditWindow(ev); err != nil {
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
		canonID, pessoaSnap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, r.PessoaID)
		if err != nil {
			return err
		}
		r.Name, r.Contact = identidadeDaReserva(r, pessoaSnap)

		// --- ESCRITAS ---
		checkin := quando
		r.CheckedInAt = &checkin
		r.UpdatedAt = time.Now().UTC()
		curou := curarVinculo(r, canonID)
		if err := tx.Set(reservaRef, reservaData(r)); err != nil {
			return err
		}
		msg := fmt.Sprintf("check-in (carga histórica) em reserva %s (evento %s)", reservaID, eventoID)
		if curou {
			msg += pessoas.SufixoCuraVinculo
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "reserva", reservaID, msg)); err != nil {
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
func (s *Service) UnsetCheckin(ctx context.Context, pr pessoas.Principal, eventoID, reservaID string) (*Reserva, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}
	var result *Reserva
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		// --- LEITURAS ---
		ev, err := getEventoInTx(tx, s.fs, eventoID)
		if err != nil {
			return err
		}
		if err := s.checkEditWindow(ev); err != nil {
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
		// ResolveChainSoft trata PessoaID vazio, tombstone irrecuperável e
		// cadeia estourada com o mesmo par vazio → placeholder (F1/F3, A2).
		// Erro de infraestrutura ainda propaga.
		canonID, pessoaSnap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, r.PessoaID)
		if err != nil {
			return err
		}
		r.Name, r.Contact = identidadeDaReserva(r, pessoaSnap)

		// --- ESCRITAS ---
		now := time.Now().UTC()
		r.CheckedInAt = nil
		r.UpdatedAt = now
		// Cura de carona (F1/A4): tx.Set do documento inteiro já acontece por
		// outro motivo — zero escrita adicional.
		curou := curarVinculo(r, canonID)
		if err := tx.Set(reservaRef, reservaData(r)); err != nil {
			return err
		}
		msg := fmt.Sprintf("check-in desfeito em reserva %s (evento %s)", reservaID, eventoID)
		if curou {
			msg += pessoas.SufixoCuraVinculo
		}
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "reserva", reservaID, msg)); err != nil {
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

// DeleteReserva remove uma reserva (hard delete) restaurando capacidade, pools e estoque,
// inclusive com check-in e pagamentos (D4); o audit registra os dois.
func (s *Service) DeleteReserva(ctx context.Context, pr pessoas.Principal, eventoID, reservaID string) (*DeleteReservaResult, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}
	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		// --- LEITURAS ---
		ev, err := getEventoInTx(tx, s.fs, eventoID)
		if err != nil {
			return err
		}
		if err := s.checkEditWindow(ev); err != nil {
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
		// RSV-015 (409 por check-in) REVOGADA (lancamento-almoco D4, AD-080): remover é
		// sempre permitido; o check-in e os pagamentos entram no audit (detalheRemocao).
		// P11 (R2-B2): o audit de cancelamento interpola reserva.Name — sem
		// isto seria degradação silenciosa (compila, vet limpo, nenhum teste
		// vermelho). ResolveChainSoft trata PessoaID vazio, tombstone irrecuperável e
		// cadeia estourada com o mesmo par vazio → placeholder (F1/F3, A2).
		_, pessoaSnap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
			return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
		}, reserva.PessoaID)
		if err != nil {
			return err
		}
		reserva.Name, reserva.Contact = identidadeDaReserva(reserva, pessoaSnap)

		produtoSnaps := make(map[string]*firestore.DocumentSnapshot, len(reserva.ProductItems))
		for _, pi := range reserva.ProductItems {
			ref := eventoRef.Collection(ProdutosSubcollection).Doc(pi.ProdutoID)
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
		rotulo := reserva.Name
		if reserva.Anonimo {
			rotulo = "walk-in anônimo"
		}
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "reserva", reservaID,
				fmt.Sprintf("reserva removida em evento %s: %s", eventoID, rotulo)+detalheRemocao(reserva)))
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
	// Join em lote com pessoas ATRAVESSANDO A CADEIA de mesclagem (F1/F5, A3):
	// ResolveChainBatch resolve por RODADAS — uma leitura em lote por nível de
	// cadeia presente no conjunto, nunca uma leitura por reserva. Conjunto sem
	// nenhum tombstone (o caso normal) custa exatamente uma rodada, igual ao
	// join de hoje. ids distintos e não-vazios; vazio nunca entra no lote e
	// resolved[""] simplesmente não existe — pessoaIdentity(nil) já cobre.
	ids := map[string]bool{}
	for _, r := range reservas {
		if r.PessoaID != "" {
			ids[r.PessoaID] = true
		}
	}
	idList := make([]string, 0, len(ids))
	for id := range ids {
		idList = append(idList, id)
	}
	resolved, err := pessoas.ResolveChainBatch(func(batchIDs []string) ([]*firestore.DocumentSnapshot, error) {
		refs := make([]*firestore.DocumentRef, len(batchIDs))
		for i, id := range batchIDs {
			refs[i] = s.fs.Collection(pessoas.Collection).Doc(id)
		}
		return s.fs.GetAll(ctx, refs)
	}, idList)
	if err != nil {
		return nil, err
	}
	for _, r := range reservas {
		r.Name, r.Contact = identidadeDaReserva(r, resolved[r.PessoaID].Snap)
	}
	sort.Slice(reservas, func(i, j int) bool {
		return reservas[i].CreatedAt.Before(reservas[j].CreatedAt)
	})
	return reservas, nil
}

// maxAnotacaoRunas é o limite da anotação da reserva, contado em runas depois do trim (D2).
const maxAnotacaoRunas = 500

// normalizarAnotacao corta os espaços das pontas e recusa (400) mais de 500
// runas depois do corte. Função pura e idempotente: o valor devolvido é o que
// vai para Reserva.Anotacao (D2).
func normalizarAnotacao(s string) (string, error) {
	t := strings.TrimSpace(s)
	if utf8.RuneCountInString(t) > maxAnotacaoRunas {
		return "", &HTTPError{Code: http.StatusBadRequest, Message: MsgAnotacaoLonga}
	}
	return t, nil
}

// payloadToItems converte []ReservaItemPayload em []ReservaItem.
func payloadToItems(items []ReservaItemPayload) []ReservaItem {
	result := make([]ReservaItem, len(items))
	for i, item := range items {
		result[i] = ReservaItem{
			Type:       item.Type,
			Categoria:  item.Categoria,
			Quantidade: item.Quantidade,
		}
	}
	return result
}

// CreateReserva cria uma nova reserva sob o evento.
// Valida permissão e payload antes do I/O; toda lógica de capacidade/estoque dentro da transação.
// Sob force: prato vai negativo; produto com piso em 0 (Opção C, não vai negativo — AD-002).
func (s *Service) CreateReserva(ctx context.Context, pr pessoas.Principal, eventoID string, p ReservaPayload) (*Reserva, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}
	// pessoaId é obrigatório na criação (P11): ausente, null ou "" (após
	// TrimSpace) → 400 "pessoa é obrigatória", antes de qualquer I/O
	// (Architect §1), EXCETO no walk-in (lancamento-almoco D1): vazio com walkIn
	// grava reserva anônima. JSON inválido (ex.: número) → 400 explícito em vez de
	// reserva órfã em silêncio (R1-C3, preservado).
	_, pessoaIDVal, err := parseNullableField(p.PessoaID)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para pessoaId"}
	}
	pessoaID := ""
	if pessoaIDVal != nil {
		pessoaID = strings.TrimSpace(*pessoaIDVal)
	}
	if pessoaID == "" && !p.WalkIn {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "pessoa é obrigatória"}
	}
	anonimo := pessoaID == ""
	if err := validateReservaPayload(p); err != nil {
		return nil, err
	}
	if err := validarPagamentosPayload(p.Payments); err != nil {
		return nil, err
	}
	anotacao, err := normalizarAnotacao(p.Anotacao)
	if err != nil {
		return nil, err
	}
	// "Hoje" em Toronto lido antes da tx, erro propagado (nunca default silencioso, D2).
	hoje, err := todayToronto()
	if err != nil {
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
		if err := s.checkEditWindow(ev); err != nil {
			return err
		}
		eventoRef := s.fs.Collection(collection).Doc(eventoID)
		reservaSnaps, err := tx.Documents(eventoRef.Collection(reservasSub)).GetAll()
		if err != nil {
			return err
		}
		produtoSnaps := make(map[string]*firestore.DocumentSnapshot, len(produtoIDs))
		for _, pid := range produtoIDs {
			ref := eventoRef.Collection(ProdutosSubcollection).Doc(pid)
			snap, err := tx.Get(ref)
			if status.Code(err) == codes.NotFound {
				return &HTTPError{Code: http.StatusNotFound, Message: "produto não está mais disponível"}
			}
			if err != nil {
				return err
			}
			produtoSnaps[pid] = snap
		}
		// Anônimo (D1) não lê pessoas: não há vínculo a validar.
		var pessoaSnap *firestore.DocumentSnapshot
		if !anonimo {
			pessoaSnap, err = tx.Get(s.fs.Collection(pessoas.Collection).Doc(pessoaID))
			if status.Code(err) == codes.NotFound {
				return &HTTPError{Code: http.StatusBadRequest, Message: "pessoa não encontrada"}
			}
			if err != nil {
				return err
			}
			// Assimetria intencional com UpdateReserva (~L1044): aqui na criação o
			// id vem de um picker que acabou de buscar, então tombstone é sinal de
			// corrida — rejeitar e pedir nova busca é a resposta certa. Na edição
			// o id vem de um registro antigo e rejeitar viraria beco sem saída
			// (CriticReview Fase 3, Risco §1, opção (a) — condição: as duas
			// metades se citam).
			if pessoas.MergedIntoFromSnap(pessoaSnap) != "" {
				return &HTTPError{Code: http.StatusBadRequest, Message: "esta pessoa foi mesclada com outra; busque novamente"}
			}
		}

		// --- DECISÕES ---
		// Checagem de pessoaId duplicado (P11: passou a ser a única — a
		// checagem por nome/contato saiu, superada por esta, já que o
		// documento não carrega mais nome/contato próprios).
		//
		// Janela aceita (F6/A8): a comparação é por pessoaId CRU, não pela
		// identidade canônica — uma reserva existente cujo pessoaId ainda
		// aponta para um tombstone não é reconhecida como a mesma pessoa que
		// pessoaID (já canônico, porque CreateReserva rejeita tombstone acima).
		// Deliberado: o aviso é *soft* e dispensável por force desde a P2, e
		// pagar uma resolução de cadeia por reserva existente no caminho mais
		// quente de criação do balcão não se justifica para fechar uma janela
		// que a cura (A4) já fecha com o uso. Não "consertar" isto pagando as
		// leituras extras — ver Analyst.md §Regras e restrições.
		//
		// Gate por fase (D2, §Esquema de contadores): gate de 3 tipos (dia do evento em
		// diante, ou Caixa = walk-in) coleta TODOS os estouros e devolve um único 409 com
		// `estouros`; gate de 2 grupos (período de reservas, fora do Caixa) mantém as
		// mensagens de hoje, primeiro erro vence. O anônimo nunca dispara pessoa duplicada
		// (BR-ALM-RSV-027 não se aplica a ele).
		tresTipos := usaGateTresTipos(ev, hoje, p.WalkIn)
		var estouros []Estouro
		if !p.Force && !anonimo {
			for _, rs := range reservaSnaps {
				ex := snapToReserva(rs)
				if ex.PessoaID == pessoaID {
					if !tresTipos {
						return &HTTPError{Code: http.StatusConflict, Message: MsgPessoaDuplicadaNoEvento}
					}
					estouros = append(estouros, Estouro{Motivo: "pessoa-duplicada"})
					break
				}
			}
		}
		meatΔ, veganΔ := capacityDelta(payloadToItems(p.Items))
		newMeat := ev.MeatRemaining - meatΔ
		newVegan := ev.VeganRemaining - veganΔ
		if tresTipos {
			if !p.Force {
				estouros = append(estouros, estourosVagas(ev, nil, payloadToItems(p.Items))...)
			}
		} else {
			// Q6 (b): só pede confirmação quando a operação aumenta o grupo.
			if !p.Force && meatΔ > 0 && newMeat < 0 {
				return &HTTPError{Code: http.StatusConflict, Message: "capacidade de carne insuficiente"}
			}
			if !p.Force && veganΔ > 0 && newVegan < 0 {
				return &HTTPError{Code: http.StatusConflict, Message: "capacidade de vegana insuficiente"}
			}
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
				if !tresTipos {
					return &HTTPError{Code: http.StatusConflict, Message: fmt.Sprintf("estoque insuficiente para o produto '%s'", prod.Name)}
				}
				estouros = append(estouros, Estouro{Motivo: "estoque", Nome: prod.Name})
				continue
			}
			if p.Force && newR < 0 {
				newR = 0 // piso em 0, Opção C — produto nunca fica negativo
			}
			produtoUpdates = append(produtoUpdates, produtoUpdate{ref: snap.Ref, newRemaining: newR})
		}
		if len(estouros) > 0 {
			return &HTTPError{Code: http.StatusConflict, Message: mensagemEstouros(estouros), Estouros: estouros}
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
		payments := append([]Payment{}, p.Payments...) // nil → [] (D3)
		reserva := &Reserva{
			ID:           reservaRef.ID,
			Items:        payloadToItems(p.Items),
			ProductItems: productItems,
			ExtraCharge:  p.ExtraCharge,
			Payments:     payments,
			CheckedInAt:  checkedInAt,
			CreatedAt:    now,
			UpdatedAt:    now,
			CreatedBy:    pr.PessoaID,
			PessoaID:     pessoaID,
			Anonimo:      anonimo,
			Anotacao:     anotacao,
		}
		reserva.Name, reserva.Contact = identidadeDaReserva(reserva, pessoaSnap)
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
		if anonimo {
			auditMsg = fmt.Sprintf("reserva walk-in anônima criada (já presente) em evento %s", eventoID)
		}
		auditMsg += sufixoPagamentoJunto(p.Payments)
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "reserva", reservaRef.ID, auditMsg)); err != nil {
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
func (s *Service) UpdateReserva(ctx context.Context, pr pessoas.Principal, eventoID, reservaID string, p ReservaPayload) (*Reserva, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}
	if err := validateReservaPayload(p); err != nil {
		return nil, err
	}
	if err := validarPagamentosPayload(p.Payments); err != nil {
		return nil, err
	}
	anotacao, err := normalizarAnotacao(p.Anotacao)
	if err != nil {
		return nil, err
	}
	// pessoaId no PATCH (P11, revoga o desvínculo da P10/D7): ausente
	// preserva old.PessoaID (resolvido dentro da tx), "<id>" resolve a cadeia
	// e grava a canônica; null/"" é 400 "pessoa é obrigatória" em reserva NÃO
	// anônima — não há caminho de desvínculo. Desde lancamento-almoco (D1) essa
	// recusa depende do estado atual (a anônima segue anônima), então é decidida
	// DENTRO da tx, depois de ler old. JSON inválido → 400 antes de qualquer I/O,
	// mesma mensagem do POST.
	pessoaPresent, pessoaVal, err := parseNullableField(p.PessoaID)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para pessoaId"}
	}
	pessoaTrimmed := ""
	if pessoaVal != nil {
		pessoaTrimmed = strings.TrimSpace(*pessoaVal)
	}
	// "Hoje" em Toronto lido antes da tx, erro propagado (D2).
	hoje, err := todayToronto()
	if err != nil {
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
		if err := s.checkEditWindow(ev); err != nil {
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

		// pessoaId presente mas vazio/null: não anônima → 400 (P11); anônima → segue o
		// ramo no-op de vínculo (o `else` abaixo), nunca o ramo de vincular: com null,
		// pessoaVal é nil (panic) e com "" chamaria resolveVinculoChain("") (Critic R4-W1).
		if pessoaPresent && pessoaTrimmed == "" && !old.Anonimo {
			return &HTTPError{Code: http.StatusBadRequest, Message: "pessoa é obrigatória"}
		}
		vincular := pessoaPresent && pessoaTrimmed != ""

		// resolução do vínculo (P10, revoga D7): ausente preserva old.PessoaID;
		// null/"" desvincula; "<id>" resolve a cadeia de mesclagem e grava a canônica,
		// nunca o tombstone. tx.Get explícito dentro do bloco de leituras — nunca fora
		// da tx (R2-W3): sem isso a leitura sai do read-set e a corrida "mesclagem
		// concorrente durante a troca → tx falha" (Analyst edge case) para de valer
		// sem nada ficar vermelho.
		//
		// Assimetria intencional com CreateReserva (~L860): lá um pessoaId
		// mesclado é REJEITADO (400) — aqui é ABSORVIDO (resolve pra canônica).
		// CriticReview Fase 3, Risco §1, opção (a): na criação o id vem de um
		// picker que acabou de buscar, tombstone é corrida; na edição o id vem
		// de um registro antigo, e rejeitar transformaria "consertar o vínculo"
		// em beco sem saída — o objetivo declarado desta mordida.
		newPessoaID := old.PessoaID
		// identSnap alimenta a identidade da resposta (Architect §Abordagem 4):
		// quando o campo veio com valor, é o snap devolvido por
		// resolveVinculoChain (HARD — rejeita cadeia irrecuperável, D16); quando
		// ausente (no-op de vínculo), é ResolveChainSoft sobre old.PessoaID —
		// vazio, tombstone irrecuperável e cadeia estourada degradam para o
		// placeholder em vez de mostrar o nome congelado do tombstone ou 500ar
		// (F1/F3, A2).
		var identSnap *firestore.DocumentSnapshot
		// pessoaCurada é setada só dentro do ramo else (no-op) abaixo — cura
		// nunca acontece no ramo pessoaPresent, que já é a troca explícita
		// pedida pela operadora (A4).
		pessoaCurada := false
		if vincular {
			// vazio/null já foi tratado acima (400 ou no-op) — aqui o valor é não-vazio.
			canonicalID, snap, err := resolveVinculoChain(func(id string) (*firestore.DocumentSnapshot, error) {
				return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
			}, pessoaTrimmed)
			if err != nil {
				return err
			}
			newPessoaID = canonicalID
			identSnap = snap
		} else {
			canonID, snap, err := pessoas.ResolveChainSoft(func(id string) (*firestore.DocumentSnapshot, error) {
				return tx.Get(s.fs.Collection(pessoas.Collection).Doc(id))
			}, old.PessoaID)
			if err != nil {
				return err
			}
			identSnap = snap
			// Cura de carona (F1/A4): o ramo sem pessoaId no corpo (no-op de
			// vínculo) grava o documento de qualquer forma via tx.Set abaixo —
			// regrava o canônico só quando resolveu para algo diferente do
			// persistido. curarVinculo já garante não-vazio (R1-B1); aqui é
			// inline porque `reserva` ainda não existe neste ponto da função.
			if canonID != "" && canonID != old.PessoaID {
				newPessoaID = canonID
				pessoaCurada = true
			}
		}
		// pessoaTrocada governa só a menção no audit — calculado antes da atribuição
		// a reserva.PessoaID, mesmo predicado do Passo 7 (atendimento): "editei itens de
		// uma reserva vinculada" não é "troquei a pessoa" em módulo nenhum (CriticReview R2).
		// pessoaCurada é DISTINTA (R7): true só quando o ramo no-op regravou o
		// vínculo de carona, nunca quando a operadora pediu a troca (pessoaTrocada)
		// — os dois viram frases separadas no mesmo audit, nunca uma no lugar da outra.
		pessoaTrocada := vincular && newPessoaID != old.PessoaID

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
			ref := eventoRef.Collection(ProdutosSubcollection).Doc(pid)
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
		// Gate por fase (D2): ver CreateReserva. `caixa` vem do corpo do PATCH (exceção E).
		tresTipos := usaGateTresTipos(ev, hoje, p.Caixa)
		var estouros []Estouro
		if !p.Force {
			// 409 soft de pessoa duplicada no evento: só dispara quando o vínculo de
			// fato MUDA (Q3) — reeditar itens de uma reserva já vinculada não pode
			// pedir confirmação. P11: passou a ser a única checagem de duplicidade —
			// a de nome/contato saiu, superada, já que o documento não carrega mais
			// nome/contato próprios.
			//
			// Janela aceita (F6/A8), mesma dos dois pontos de checagem: a
			// comparação é por pessoaId CRU (newPessoaID já é canônico aqui —
			// resolveVinculoChain HARD acima —, mas ex.PessoaID de uma reserva
			// já existente pode ainda ser um tombstone não curado). Aceito e
			// documentado: o aviso é soft/dispensável por force, e a cura (A4)
			// fecha a janela com o uso — não pagar leituras extras aqui.
			if newPessoaID != "" && newPessoaID != old.PessoaID {
				for _, rs := range allReservaSnaps {
					if rs.Ref.ID == reservaID {
						continue // excluir a própria reserva da checagem
					}
					ex := snapToReserva(rs)
					if ex.PessoaID == newPessoaID {
						if !tresTipos {
							return &HTTPError{Code: http.StatusConflict, Message: MsgPessoaDuplicadaNoEvento}
						}
						estouros = append(estouros, Estouro{Motivo: "pessoa-duplicada"})
						break
					}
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
		if tresTipos {
			if !p.Force {
				estouros = append(estouros, estourosVagas(ev, old.Items, newItems)...)
			}
		} else {
			// Q6 (b): só pede confirmação quando a edição aumenta o grupo.
			if !p.Force && meatΔ > 0 && newMeat < 0 {
				return &HTTPError{Code: http.StatusConflict, Message: "capacidade de carne insuficiente"}
			}
			if !p.Force && veganΔ > 0 && newVegan < 0 {
				return &HTTPError{Code: http.StatusConflict, Message: "capacidade de vegana insuficiente"}
			}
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
				if !tresTipos {
					return &HTTPError{Code: http.StatusConflict, Message: fmt.Sprintf("estoque insuficiente para o produto '%s'", prod.Name)}
				}
				estouros = append(estouros, Estouro{Motivo: "estoque", Nome: prod.Name})
				continue
			}
			if p.Force && newR < 0 {
				newR = 0 // piso em 0, Opção C
			}
			produtoUpdates = append(produtoUpdates, produtoUpdate{ref: snap.Ref, newRemaining: newR})
		}
		if len(estouros) > 0 {
			return &HTTPError{Code: http.StatusConflict, Message: mensagemEstouros(estouros), Estouros: estouros}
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
		// Payments: append dos pagamentos que vieram junto (D3); a validação foi pré-I/O.
		pagamentos := append(append([]Payment{}, old.Payments...), p.Payments...)
		reserva := &Reserva{
			ID:           reservaID,
			Items:        newItems,
			ProductItems: productItems,
			ExtraCharge:  p.ExtraCharge,
			Payments:     pagamentos,
			CheckedInAt:  old.CheckedInAt,
			CreatedAt:    old.CreatedAt,
			CreatedBy:    old.CreatedBy,
			UpdatedAt:    now,
			PessoaID:     newPessoaID, // mutável via PATCH (P10, revoga D7) — três estados via parseNullableField acima
			Anotacao:     anotacao,    // full replace (D3); montado campo a campo, não a partir de old
			// Montado campo a campo (Critic R1-W6): sem isto o tx.Set grava anonimo=false e a
			// anônima vira órfã legada na primeira edição. Vincular a uma pessoa limpa o flag.
			Anonimo: old.Anonimo && newPessoaID == "",
		}
		reserva.Name, reserva.Contact = identidadeDaReserva(reserva, identSnap)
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
		rotulo := reserva.Name
		if reserva.Anonimo {
			rotulo = "walk-in anônimo"
		}
		detalhe := fmt.Sprintf("reserva editada em evento %s: %s", eventoID, rotulo)
		if pessoaTrocada {
			switch {
			case old.PessoaID == "":
				detalhe += fmt.Sprintf("; vínculo adicionado para pessoa %s", newPessoaID)
			default:
				detalhe += fmt.Sprintf("; vínculo trocado de pessoa %s para %s", old.PessoaID, newPessoaID)
			}
		}
		if anotacao != old.Anotacao {
			// Só o fato, nunca o texto: anotação é texto livre que pode ter dado pessoal (D4).
			detalhe += "; anotação alterada"
		}
		if pessoaCurada {
			detalhe += pessoas.SufixoCuraVinculo
		}
		detalhe += sufixoPagamentoJunto(p.Payments)
		if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "reserva", reservaID, detalhe)); err != nil {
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
// ATENÇÃO (Risco 2): todo campo persistido novo precisa entrar aqui E em
// snapToReserva; toda mutação regrava o documento inteiro por este par, e um
// campo que só um dos lados conhece se perde em silêncio no próximo pagamento
// ou check-in.
func reservaData(r *Reserva) map[string]interface{} {
	items := make([]map[string]interface{}, len(r.Items))
	for i, item := range r.Items {
		items[i] = map[string]interface{}{
			"type":       item.Type,
			"categoria":  item.Categoria,
			"quantidade": item.Quantidade,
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
		"items":        items,
		"productItems": productItems,
		"extraCharge":  r.ExtraCharge,
		"payments":     payments,
		"checkedInAt":  r.CheckedInAt,
		"createdAt":    r.CreatedAt,
		"createdBy":    r.CreatedBy,
		"updatedAt":    r.UpdatedAt,
		"pessoaId":     r.PessoaID,
		"anonimo":      r.Anonimo,
		"anotacao":     r.Anotacao,
	}
}

// estourosVagas devolve os tipos de vaga de walk-in que a operação estoura (D2):
// pool do tipo não nil, Δt > 0 (a operação consome mais vaga do tipo) e pool − Δt < 0.
// Ordem fixa: tradicional, simples, vegana. Pool nil (sem vagas abertas) nunca dispara
// (Q7 (a)); edição que só tira itens numa pool já negativa também não (Δt <= 0).
func estourosVagas(ev *Evento, oldItems, newItems []ReservaItem) []Estouro {
	oldTrad, oldSimp, oldVeg := dineInWeightByType(oldItems)
	newTrad, newSimp, newVeg := dineInWeightByType(newItems)
	var out []Estouro
	check := func(nome string, pool *float64, delta float64) {
		if pool != nil && delta > 0 && *pool-delta < 0 {
			out = append(out, Estouro{Motivo: "vaga", Nome: nome})
		}
	}
	check("tradicional", ev.TradicionalWalkinRemaining, newTrad-oldTrad)
	check("simples", ev.SimplesWalkinRemaining, newSimp-oldSimp)
	check("vegana", ev.VeganWalkinRemaining, newVeg-oldVeg)
	return out
}

// mensagemEstouros compõe a mensagem pt-BR do 409 de estouro: pessoa duplicada, vagas
// (na ordem recebida), estoque (na ordem recebida). Cada motivo é uma frase com inicial
// maiúscula terminada em ponto, separadas por espaço. A frase de pessoa é
// MsgPessoaDuplicadaNoEvento com a inicial maiúscula (a constante não muda).
func mensagemEstouros(estouros []Estouro) string {
	var vagas, produtos []string
	pessoa := false
	for _, e := range estouros {
		switch e.Motivo {
		case "pessoa-duplicada":
			pessoa = true
		case "vaga":
			vagas = append(vagas, e.Nome)
		case "estoque":
			produtos = append(produtos, e.Nome)
		}
	}
	var frases []string
	if pessoa {
		m := MsgPessoaDuplicadaNoEvento
		frases = append(frases, strings.ToUpper(m[:1])+m[1:]+".")
	}
	if len(vagas) > 0 {
		frases = append(frases, "Sem vaga de walk-in: "+strings.Join(vagas, ", ")+".")
	}
	if len(produtos) > 0 {
		frases = append(frases, "Estoque esgotado: "+strings.Join(produtos, ", ")+".")
	}
	return strings.Join(frases, " ")
}

// detalheRemocao monta o sufixo do audit de remoção (D4): "; tinha check-in" e
// "; pagamentos removidos: total N centavos (dinheiro A, square B, etransfer C)", só com
// os métodos de valor > 0. Reserva sem check-in nem pagamento → "".
func detalheRemocao(r *Reserva) string {
	out := ""
	if r.CheckedInAt != nil {
		out += "; tinha check-in"
	}
	total := 0
	por := map[string]int{}
	for _, p := range r.Payments {
		total += p.Amount
		por[p.Method] += p.Amount
	}
	if total > 0 {
		var partes []string
		for _, m := range []string{"dinheiro", "square", "etransfer"} {
			if por[m] > 0 {
				partes = append(partes, fmt.Sprintf("%s %d", m, por[m]))
			}
		}
		out += fmt.Sprintf("; pagamentos removidos: total %d centavos (%s)", total, strings.Join(partes, ", "))
	}
	return out
}

// usaGateTresTipos decide a fase do gate (D2, §Esquema de contadores): o gate de 2 grupos
// (carne/vegana) só vale no período de reservas (ev.Date > hoje, comparação de strings ISO
// date-only) e fora do Caixa; do dia do evento em diante (datas passadas na janela de 90
// dias incluídas, Q8 (a)) ou pelo Caixa (exceção E) vale o de 3 tipos, que só gera "vaga"
// quando as vagas estão abertas (Q7 (a)).
func usaGateTresTipos(ev *Evento, hoje string, caixa bool) bool {
	return !(ev.Date > hoje && !caixa)
}

// validarPagamentosPayload valida, antes de qualquer I/O, os pagamentos que vêm junto do
// pedido (D3). Lista vazia ou ausente = sem pagamento.
func validarPagamentosPayload(pagamentos []Payment) error {
	for _, pay := range pagamentos {
		if err := validateSinglePayment(pay); err != nil {
			return err
		}
	}
	return nil
}

// sufixoPagamentoJunto é o sufixo de audit de create/update com pagamento junto (D3):
// "; pagamento registrado (dinheiro 2500, square 1000 centavos)". Sem pagamento → "".
func sufixoPagamentoJunto(pagamentos []Payment) string {
	if len(pagamentos) == 0 {
		return ""
	}
	partes := make([]string, len(pagamentos))
	for i, p := range pagamentos {
		partes[i] = fmt.Sprintf("%s %d", p.Method, p.Amount)
	}
	return "; pagamento registrado (" + strings.Join(partes, ", ") + " centavos)"
}

// rotuloAudit é o nome da reserva nas mensagens de audit: "walk-in anônimo" no lugar do
// nome vazio da reserva anônima (D1).
func rotuloAudit(r *Reserva) string {
	if r.Anonimo {
		return "walk-in anônimo"
	}
	return r.Name
}
