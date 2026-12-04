package almoco

import (
	"context"
	"fmt"
	"net/http"
	"time"
	_ "time/tzdata" // embute zoneinfo: LoadLocation("America/Toronto") falha em container distroless sem isto

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
	"github.com/jassg-to/e-vinha/backend/internal/carga"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

const (
	collection      = EventosCollection
	reservasSub     = ReservasSubcollection
	dateLayout      = "2006-01-02"
	proximityDays   = 14 // janela inclusiva [date-14d, date+14d] → conflito se distância ≤14d (regra: ≥15 dias)
	editWindowDays  = 90 // edição permitida se date >= hoje-90d
	torontoTimezone = "America/Toronto"
)

// HTTPError carrega um status HTTP junto da mensagem de erro (pt-BR).
type HTTPError struct {
	Code    int
	Message string
	// Estouros: presente só no 409 de estouro do gate de 3 tipos (lancamento-almoco D2).
	// É o discriminador de "confirmável": 409 com Estouros abre a confirmação no Caixa;
	// qualquer outro 409 (ex.: janela de 90 dias) vai para o snackbar.
	Estouros []Estouro
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("%d: %s", e.Code, e.Message)
}

// MsgPessoaDuplicadaNoEvento é a mensagem do 409 *soft* de pessoa já vinculada
// a outra reserva no mesmo evento, dispensável por force. Constante exportada
// única (P10, CriticReview R1-T2/§Risco 7): produtores CreateReserva e
// UpdateReserva; consumidores o backend (gate de 2 grupos, importador, testes) e o
// espelho MOTIVO_PESSOA_DUPLICADA do frontend (vinculoMensagens.test.ts). Desde
// lancamento-almoco (D2) o Caixa NÃO decide o override por igualdade deste texto:
// decide pela presença de `estouros` no 409 (motivo "pessoa-duplicada"). Mudar este
// texto sem atualizar o espelho do Vitest quebra o teste de ancoragem.
const MsgPessoaDuplicadaNoEvento = "já existe uma reserva vinculada a esta pessoa neste evento"

// MsgReservaSemItem é a mensagem do 400 de reserva sem nenhum item de prato
// ou produto — invariante estrutural, nunca dispensável por Force. Constante
// exportada porque o importador de dados reais 2026 (internal/importacao)
// precisa distinguir esta recusa esperada (Analyst.md §Comportamento: "linha
// só com nome" vira recusa reportada, não aborta a carga) de qualquer outro
// erro de CreateReserva, que continua fatal.
const MsgReservaSemItem = "a reserva deve ter ao menos um item de prato ou produto"

// MsgAnotacaoLonga é a mensagem do 400 de anotação da reserva com mais de 500
// caracteres (runas) depois do trim. Vale para POST, PATCH e cada lado da
// divisão; a tela já limita por maxlength, então o 400 só aparece para cliente
// que fala direto com a API.
const MsgAnotacaoLonga = "A anotação pode ter no máximo 500 caracteres."

// Service detém o cliente Firestore e implementa a regra de negócio de eventos.
type Service struct {
	fs *firestore.Client

	// politica é a política de suspensão das guardas de data configuráveis
	// (BR-ALM-EVT-002, BR-ACL-014 — Architect.md §D4, specs/archive/2026-09-05-importacao-dados-reais-2026).
	// Zero value = tudo aplicado = comportamento de produção. O binário do
	// servidor (cmd/server/main.go) nunca chama DefinirPoliticaDeData, e o
	// zero value já é seguro: esquecer só pode endurecer, nunca afrouxar.
	politica carga.Politica

	// cargaAutorizada é setada pela MESMA chamada que instala a política —
	// prova de que um destino de carga foi verificado (carga.Autorizacao não
	// é nil). Habilita SetCheckinEm (§D4): fora do caminho de carga, esse
	// método devolve 409 antes de qualquer I/O.
	cargaAutorizada bool
}

// NewService cria um novo Service.
func NewService(fs *firestore.Client) *Service {
	return &Service{fs: fs}
}

// DefinirPoliticaDeData instala a política de guardas de data (BR-ALM-EVT-002,
// BR-ACL-014) para o caminho de carga histórica. O parâmetro é
// carga.Autorizacao (interface), NÃO *carga.Autorizacao (R1-B3) — é exatamente
// o que carga.Abrir/AbrirProducao devolvem, depois de o destino estar
// provado. O BINÁRIO DO SERVIDOR nunca chega aqui: cmd/server/main.go não
// chama, e o zero value do Service já é "tudo aplicado" — nem chamar seria
// seguro sem uma Autorizacao de verdade.
//
// Chamar com a == nil é bug de programação, não estado alcançável a partir de
// código externo (a interface é selada): panic é a resposta certa.
func (s *Service) DefinirPoliticaDeData(a carga.Autorizacao, p carga.Politica) {
	if a == nil {
		panic("almoco: política de data exige autorização de destino")
	}
	s.politica = p
	s.cargaAutorizada = true
}

// requireAlmoco garante roles.almoco presente (qualquer valor) antes de qualquer I/O.
func requireAlmoco(callerRoles map[string]string) error {
	if _, ok := callerRoles["almoco"]; !ok {
		return &HTTPError{Code: http.StatusForbidden, Message: "acesso negado"}
	}
	return nil
}

// todayToronto retorna a data de hoje (YYYY-MM-DD) no fuso America/Toronto.
func todayToronto() (string, error) {
	loc, err := time.LoadLocation(torontoTimezone)
	if err != nil {
		return "", err
	}
	return time.Now().In(loc).Format(dateLayout), nil
}

// proximityWindow devolve os limites inclusivos [date-14d, date+14d] como strings ISO.
// Usa AddDate (calendário), não duração — TZ-independente porque opera sobre date-only.
func proximityWindow(date string) (lo, hi string, err error) {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return "", "", err
	}
	lo = t.AddDate(0, 0, -proximityDays).Format(dateLayout)
	hi = t.AddDate(0, 0, proximityDays).Format(dateLayout)
	return lo, hi, nil
}

// snapToEvento converte um DocumentSnapshot em *Evento.
func snapToEvento(snap *firestore.DocumentSnapshot) *Evento {
	e := &Evento{ID: snap.Ref.ID}
	data := snap.Data()
	if v, ok := data["date"].(string); ok {
		e.Date = v
	}
	e.PrecoAdulto = toInt(data["precoAdulto"])
	e.PrecoInfantil = toInt(data["precoInfantil"])
	e.PrecoPote = toInt(data["precoPote"])
	e.PrecoTakeoutCompleto = toInt(data["precoTakeoutCompleto"])
	e.MeatCapacity = toInt(data["meatCapacity"])
	e.VeganCapacity = toInt(data["veganCapacity"])
	e.MeatRemaining = toFloat64(data["meatRemaining"])
	e.VeganRemaining = toFloat64(data["veganRemaining"])
	if v, ok := data["createdAt"].(time.Time); ok {
		e.CreatedAt = v
	}
	if v, ok := data["createdBy"].(string); ok {
		e.CreatedBy = v
	}
	if v, ok := data["updatedAt"].(time.Time); ok {
		e.UpdatedAt = v
	}
	e.TradicionalWalkinRemaining = toFloat64Ptr(data["tradicionalWalkinRemaining"])
	e.SimplesWalkinRemaining = toFloat64Ptr(data["simplesWalkinRemaining"])
	e.VeganWalkinRemaining = toFloat64Ptr(data["veganWalkinRemaining"])
	// Fundo de caixa: nil se ausente/null (não contado ≠ contagem zerada — R1/BR-CXA-013).
	e.FundoCaixaInicial = toDenomPtr(data["fundoCaixaInicial"])
	e.FundoCaixaFinal = toDenomPtr(data["fundoCaixaFinal"])
	// FundoFinalIncluiInicial: coerção bool — ausente/nil → false (default "não inclui", AD-035).
	if v, ok := data["fundoFinalIncluiInicial"].(bool); ok {
		e.FundoFinalIncluiInicial = v
	}
	return e
}

// toInt normaliza valores numéricos do Firestore (int64) para int.
func toInt(v interface{}) int {
	switch n := v.(type) {
	case int64:
		return int(n)
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}

// toFloat64 normaliza valores numéricos do Firestore para float64.
// Trata int64 (valores antigos) e float64 (valores novos com peso 0.5 de infantil).
func toFloat64(v interface{}) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int64:
		return float64(n)
	}
	return 0
}

// toFloat64Ptr normaliza valores numéricos do Firestore para *float64; nil se ausente/null.
// Trata apenas float64 — todos os caminhos de escrita gravaram double após a migração
// (int→double sem migração de dados, descarte total — ver Architect §Firestore, AD-032).
func toFloat64Ptr(v interface{}) *float64 {
	if n, ok := v.(float64); ok {
		return &n
	}
	return nil
}

// validateDateFormat garante que a string é uma data YYYY-MM-DD parseável.
func validateDateFormat(date string) error {
	if _, err := time.Parse(dateLayout, date); err != nil {
		return &HTTPError{Code: http.StatusBadRequest, Message: "data inválida: use o formato AAAA-MM-DD"}
	}
	return nil
}

// CreateEvento cria um novo evento. Valida formato/futuro/preços antes do I/O;
// copia campos ausentes do evento mais recente (primeiro evento exige tudo);
// checa proximidade ±14d dentro da transação e grava evento + audit atomicamente.
func (s *Service) CreateEvento(ctx context.Context, pr pessoas.Principal, p CreateEventoPayload) (*Evento, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}

	// --- validações pré-I/O ---
	if err := validateDateFormat(p.Date); err != nil {
		return nil, err
	}
	today, err := todayToronto()
	if err != nil {
		return nil, err
	}
	// BR-ALM-EVT-002 — suspendível pelo caminho de carga histórica
	// (specs/archive/2026-09-05-importacao-dados-reais-2026, Architect.md §D4). Condição
	// PRIMEIRO, Suspensa depois: é a ordem que garante que o contador do
	// Observador conta "linhas que a guarda teria recusado", não "linhas
	// processadas" (invertê-la faria o && curto-circuitar e o contador
	// zeraria em silêncio).
	if p.Date < today && !s.politica.Suspensa("BR-ALM-EVT-002") {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "a data do evento não pode estar no passado"}
	}
	for _, preco := range []*int{p.PrecoAdulto, p.PrecoInfantil, p.PrecoPote, p.PrecoTakeoutCompleto} {
		if preco != nil && *preco <= 0 {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: "preço deve ser maior que zero"}
		}
	}

	// --- copia campos ausentes do evento mais recente ---
	latest, err := s.latestEvento(ctx)
	if err != nil {
		return nil, err
	}
	novo := &Evento{
		Date:      p.Date,
		CreatedBy: pr.PessoaID,
	}
	if latest == nil {
		// Primeiro evento do sistema: todos os campos configuráveis são obrigatórios.
		if p.PrecoAdulto == nil || p.PrecoInfantil == nil || p.PrecoPote == nil || p.PrecoTakeoutCompleto == nil ||
			p.MeatCapacity == nil || p.VeganCapacity == nil {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: "o primeiro evento exige todos os preços e capacidades"}
		}
	}
	novo.PrecoAdulto = pickInt(p.PrecoAdulto, latest, func(e *Evento) int { return e.PrecoAdulto })
	novo.PrecoInfantil = pickInt(p.PrecoInfantil, latest, func(e *Evento) int { return e.PrecoInfantil })
	novo.PrecoPote = pickInt(p.PrecoPote, latest, func(e *Evento) int { return e.PrecoPote })
	novo.PrecoTakeoutCompleto = pickInt(p.PrecoTakeoutCompleto, latest, func(e *Evento) int { return e.PrecoTakeoutCompleto })
	novo.MeatCapacity = pickInt(p.MeatCapacity, latest, func(e *Evento) int { return e.MeatCapacity })
	novo.VeganCapacity = pickInt(p.VeganCapacity, latest, func(e *Evento) int { return e.VeganCapacity })
	novo.MeatRemaining = float64(novo.MeatCapacity)
	novo.VeganRemaining = float64(novo.VeganCapacity)

	lo, hi, err := proximityWindow(p.Date)
	if err != nil {
		return nil, err
	}

	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		conflict, err := s.hasNearbyEvento(tx, lo, hi, "")
		if err != nil {
			return err
		}
		if conflict {
			return &HTTPError{Code: http.StatusConflict, Message: "já existe um evento a menos de 15 dias desta data"}
		}

		ref := s.fs.Collection(collection).NewDoc()
		novo.ID = ref.ID
		now := time.Now().UTC()
		novo.CreatedAt = now
		novo.UpdatedAt = now

		// Lê bebidas do evento mais recente ANTES de qualquer write (BR-ALM-EVT-006).
		var bebidasSnaps []*firestore.DocumentSnapshot
		if latest != nil {
			bebidasSnaps, err = tx.Documents(
				s.fs.Collection(collection).Doc(latest.ID).Collection(ProdutosSubcollection).Where("category", "==", "bebida"),
			).GetAll()
			if err != nil {
				return err
			}
		}

		if err := tx.Create(ref, eventoData(novo)); err != nil {
			return err
		}

		// Cria cópias das bebidas sob o novo evento (remaining sempre -1).
		for _, snap := range bebidasSnaps {
			src := snapToProduto(snap)
			copia := &Produto{
				Name:      src.Name,
				Category:  "bebida",
				Price:     src.Price,
				Remaining: -1,
				CreatedBy: pr.PessoaID,
				CreatedAt: now,
				UpdatedAt: now,
			}
			copiaRef := s.fs.Collection(collection).Doc(ref.ID).Collection(ProdutosSubcollection).NewDoc()
			copia.ID = copiaRef.ID
			if err := tx.Create(copiaRef, produtoData(copia)); err != nil {
				return err
			}
		}

		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "evento", ref.ID, "evento criado: "+novo.Date))
	})
	if err != nil {
		return nil, err
	}
	return novo, nil
}

// ListEventos retorna todos os eventos ordenados por date decrescente.
func (s *Service) ListEventos(ctx context.Context, callerRoles map[string]string) ([]*Evento, error) {
	if err := requireAlmoco(callerRoles); err != nil {
		return nil, err
	}
	snaps, err := s.fs.Collection(collection).OrderBy("date", firestore.Desc).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	eventos := make([]*Evento, 0, len(snaps))
	for _, snap := range snaps {
		eventos = append(eventos, snapToEvento(snap))
	}
	return eventos, nil
}

// UpdateEvento edita um evento dentro da janela de 90 dias. date omitido mantém
// a data existente (mesmo passada); date fornecido deve ser hoje-ou-futura.
// Ajusta remaining pelo delta de capacidade. Audit na mesma transação.
func (s *Service) UpdateEvento(ctx context.Context, pr pessoas.Principal, id string, p UpdateEventoPayload) (*Evento, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}

	// --- validações pré-I/O dos campos fornecidos ---
	for _, preco := range []*int{p.PrecoAdulto, p.PrecoInfantil, p.PrecoPote, p.PrecoTakeoutCompleto} {
		if preco != nil && *preco <= 0 {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: "preço deve ser maior que zero"}
		}
	}
	today, err := todayToronto()
	if err != nil {
		return nil, err
	}
	if p.Date != nil {
		if err := validateDateFormat(*p.Date); err != nil {
			return nil, err
		}
		// sem desvio: fora do caminho de carga (Architect.md §D4, R1-W1) — duplicata
		// inline de BR-ALM-EVT-002 que NÃO é suspendível: editar um evento para uma
		// data passada não é uma operação da carga histórica.
		if *p.Date < today {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: "a data do evento não pode estar no passado"}
		}
	}

	var updated *Evento
	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ref := s.fs.Collection(collection).Doc(id)
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "evento não encontrado"}
		}
		if err != nil {
			return err
		}
		ev := snapToEvento(snap)

		// Janela de edição: date >= hoje-90d (TZ Toronto).
		// sem desvio: fora do caminho de carga (Architect.md §D4, R1-W1) — duplicata
		// inline de BR-ACL-014 que NÃO é suspendível aqui: é o próprio evento sendo
		// editado, não um produto sob carga histórica.
		editFloor, err := editWindowFloor()
		if err != nil {
			return err
		}
		if ev.Date < editFloor {
			return &HTTPError{Code: http.StatusConflict, Message: "evento fora da janela de edição de 90 dias"}
		}

		// Semântica de data.
		novaData := ev.Date
		if p.Date != nil {
			novaData = *p.Date
		}
		// Se a data muda, re-checa proximidade ±14d excluindo o próprio id.
		if novaData != ev.Date {
			lo, hi, err := proximityWindow(novaData)
			if err != nil {
				return err
			}
			conflict, err := s.hasNearbyEvento(tx, lo, hi, id)
			if err != nil {
				return err
			}
			if conflict {
				return &HTTPError{Code: http.StatusConflict, Message: "já existe um evento a menos de 15 dias desta data"}
			}
		}

		// Aplica mudanças.
		ev.Date = novaData
		if p.PrecoAdulto != nil {
			ev.PrecoAdulto = *p.PrecoAdulto
		}
		if p.PrecoInfantil != nil {
			ev.PrecoInfantil = *p.PrecoInfantil
		}
		if p.PrecoPote != nil {
			ev.PrecoPote = *p.PrecoPote
		}
		if p.PrecoTakeoutCompleto != nil {
			ev.PrecoTakeoutCompleto = *p.PrecoTakeoutCompleto
		}
		// remaining ajusta pelo delta: novoRemaining = novaCapacidade - (capAntiga - remainingAntigo).
		// MeatRemaining/VeganRemaining são float64 (peso 0.5 do infantil torna remaining fracionário).
		if p.MeatCapacity != nil {
			consumo := float64(ev.MeatCapacity) - ev.MeatRemaining
			ev.MeatCapacity = *p.MeatCapacity
			ev.MeatRemaining = float64(*p.MeatCapacity) - consumo
		}
		if p.VeganCapacity != nil {
			consumo := float64(ev.VeganCapacity) - ev.VeganRemaining
			ev.VeganCapacity = *p.VeganCapacity
			ev.VeganRemaining = float64(*p.VeganCapacity) - consumo
		}
		ev.UpdatedAt = time.Now().UTC()

		if err := tx.Set(ref, eventoData(ev)); err != nil {
			return err
		}
		updated = ev
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "evento", id, "evento editado: "+ev.Date))
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// DeleteEvento remove um evento estritamente futuro (date > hoje) e, em cascata
// atômica, suas reservas (vazio nesta mordida). Audit na mesma transação.
func (s *Service) DeleteEvento(ctx context.Context, pr pessoas.Principal, id string) (*DeleteEventoResult, error) {
	if err := requireAlmoco(pr.Roles); err != nil {
		return nil, err
	}
	today, err := todayToronto()
	if err != nil {
		return nil, err
	}

	reservasRemovidas := 0
	produtosRemovidos := 0
	comprasRemovidas := 0
	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		reservasRemovidas = 0 // reset por tentativa de transação
		produtosRemovidos = 0
		comprasRemovidas = 0
		ref := s.fs.Collection(collection).Doc(id)
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return &HTTPError{Code: http.StatusNotFound, Message: "evento não encontrado"}
		}
		if err != nil {
			return err
		}
		ev := snapToEvento(snap)
		// sem desvio: fora do caminho de carga (Architect.md §D4, R1-W1) — duplicata
		// inline de BR-ALM-EVT-002 que NÃO é suspendível: excluir um evento passado
		// não é uma operação da carga histórica.
		if ev.Date <= today {
			return &HTTPError{Code: http.StatusConflict, Message: "apenas eventos futuros podem ser excluídos"}
		}

		// Cascade: lê subcoleções (antes das escritas) — reservas e produtos.
		reservaSnaps, err := tx.Documents(ref.Collection(reservasSub)).GetAll()
		if err != nil {
			return err
		}
		produtoSnaps, err := tx.Documents(ref.Collection(ProdutosSubcollection)).GetAll()
		if err != nil {
			return err
		}
		compraSnaps, err := tx.Documents(ref.Collection(ComprasSubcollection)).GetAll()
		if err != nil {
			return err
		}

		for _, rs := range reservaSnaps {
			if err := tx.Delete(rs.Ref); err != nil {
				return err
			}
			reservasRemovidas++
		}
		for _, ps := range produtoSnaps {
			if err := tx.Delete(ps.Ref); err != nil {
				return err
			}
			produtosRemovidos++
		}
		for _, cs := range compraSnaps {
			if err := tx.Delete(cs.Ref); err != nil {
				return err
			}
			comprasRemovidas++
		}

		if err := tx.Delete(ref); err != nil {
			return err
		}
		return tx.Create(s.fs.Collection(audit.Collection).NewDoc(),
			audit.Data(pr.PessoaID, pr.Nome, "evento", id, "evento excluído: "+ev.Date))
	})
	if err != nil {
		return nil, err
	}
	return &DeleteEventoResult{EventoID: id, ReservasRemovidas: reservasRemovidas, ProdutosRemovidos: produtosRemovidos, ComprasRemovidas: comprasRemovidas}, nil
}

// --- helpers internos ---

// latestEvento devolve o evento mais recente (maior date), ou nil se não há nenhum.
func (s *Service) latestEvento(ctx context.Context) (*Evento, error) {
	iter := s.fs.Collection(collection).OrderBy("date", firestore.Desc).Limit(1).Documents(ctx)
	snap, err := iter.Next()
	if err == iterator.Done {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return snapToEvento(snap), nil
}

// hasNearbyEvento checa, dentro da transação, se há algum evento na janela
// [lo, hi] (inclusiva), excluindo excludeID. Range query sobre o campo único date.
func (s *Service) hasNearbyEvento(tx *firestore.Transaction, lo, hi, excludeID string) (bool, error) {
	q := s.fs.Collection(collection).Where("date", ">=", lo).Where("date", "<=", hi)
	snaps, err := tx.Documents(q).GetAll()
	if err != nil {
		return false, err
	}
	for _, snap := range snaps {
		if snap.Ref.ID != excludeID {
			return true, nil
		}
	}
	return false, nil
}

// editWindowFloor devolve a data-piso da janela de edição (hoje-90d, TZ Toronto).
func editWindowFloor() (string, error) {
	loc, err := time.LoadLocation(torontoTimezone)
	if err != nil {
		return "", err
	}
	return time.Now().In(loc).AddDate(0, 0, -editWindowDays).Format(dateLayout), nil
}

// pickInt resolve um campo opcional: usa o ponteiro se fornecido, senão copia do
// evento mais recente (latest pode ser nil apenas no primeiro evento, já validado).
func pickInt(provided *int, latest *Evento, get func(*Evento) int) int {
	if provided != nil {
		return *provided
	}
	if latest != nil {
		return get(latest)
	}
	return 0
}

// denomData serializa *ContaDenominacoes para o mapa Firestore.
// nil → nil (Firestore grava null → distingue "não contado" de contagem zerada — R1/BR-CXA-013).
func denomData(c *ContaDenominacoes) interface{} {
	if c == nil {
		return nil
	}
	return map[string]interface{}{
		"c100": c.C100,
		"c50":  c.C50,
		"c20":  c.C20,
		"c10":  c.C10,
		"c5":   c.C5,
		"c2":   c.C2,
		"c1":   c.C1,
		"c025": c.C025,
		"c010": c.C010,
		"c005": c.C005,
	}
}

// toDenomPtr parseia o mapa Firestore de ContaDenominacoes.
// Ausente/null → nil (não contado); mapa presente → *ContaDenominacoes (inclusive se todos-zero).
// Usa toInt por chave para suportar int64 do SDK (R1 — nunca coalesce nil para zeros).
func toDenomPtr(v interface{}) *ContaDenominacoes {
	m, ok := v.(map[string]interface{})
	if !ok || m == nil {
		return nil
	}
	return &ContaDenominacoes{
		C100: toInt(m["c100"]),
		C50:  toInt(m["c50"]),
		C20:  toInt(m["c20"]),
		C10:  toInt(m["c10"]),
		C5:   toInt(m["c5"]),
		C2:   toInt(m["c2"]),
		C1:   toInt(m["c1"]),
		C025: toInt(m["c025"]),
		C010: toInt(m["c010"]),
		C005: toInt(m["c005"]),
	}
}

// eventoData monta o mapa persistido em eventos/{id} (camelCase).
// Chaves de preço na convenção preco+CamelCase(categoria):
// precoAdulto · precoInfantil · precoPote · precoTakeoutCompleto.
// Inclui fundoCaixaInicial/fundoCaixaFinal para que UpdateEvento (full-replace via tx.Set)
// não apague contagens existentes (R2).
func eventoData(e *Evento) map[string]interface{} {
	return map[string]interface{}{
		"date":                       e.Date,
		"precoAdulto":                e.PrecoAdulto,
		"precoInfantil":              e.PrecoInfantil,
		"precoPote":                  e.PrecoPote,
		"precoTakeoutCompleto":       e.PrecoTakeoutCompleto,
		"meatCapacity":               e.MeatCapacity,
		"veganCapacity":              e.VeganCapacity,
		"meatRemaining":              e.MeatRemaining,
		"veganRemaining":             e.VeganRemaining,
		"createdAt":                  e.CreatedAt,
		"createdBy":                  e.CreatedBy,
		"updatedAt":                  e.UpdatedAt,
		"tradicionalWalkinRemaining": e.TradicionalWalkinRemaining,
		"simplesWalkinRemaining":     e.SimplesWalkinRemaining,
		"veganWalkinRemaining":       e.VeganWalkinRemaining,
		"fundoCaixaInicial":          denomData(e.FundoCaixaInicial),
		"fundoCaixaFinal":            denomData(e.FundoCaixaFinal),
		"fundoFinalIncluiInicial":    e.FundoFinalIncluiInicial,
	}
}
