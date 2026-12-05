package almoco

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Handler liga o service de eventos às rotas HTTP. Camada fina: parse → service → encode.
type Handler struct {
	svc *Service
}

// NewHandler cria um novo Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Router monta as rotas de /almoco. O auth middleware e o InjectPrincipal são
// aplicados pelo caller (main.go, D2). RequirePrincipal ocupa aqui o lugar
// onde antes estava InjectCallerRoles.
func (h *Handler) Router() chi.Router {
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(pessoas.RequirePrincipal())
		r.Get("/eventos", h.listEventos)
		r.Post("/eventos", h.createEvento)
		r.Patch("/eventos/{id}", h.updateEvento)
		r.Patch("/eventos/{id}/pools", h.updatePools)
		r.Patch("/eventos/{id}/fundo-caixa", h.updateFundoCaixa)
		r.Delete("/eventos/{id}", h.deleteEvento)
		r.Get("/eventos/{id}/produtos", h.listProdutos)
		r.Post("/eventos/{id}/produtos", h.createProduto)
		r.Patch("/eventos/{id}/produtos/{produtoId}", h.updateProduto)
		r.Delete("/eventos/{id}/produtos/{produtoId}", h.deleteProduto)
		r.Get("/eventos/{id}/compras", h.listCompras)
		r.Post("/eventos/{id}/compras", h.createCompra)
		r.Patch("/eventos/{id}/compras/{compraId}", h.updateCompra)
		r.Delete("/eventos/{id}/compras/{compraId}", h.deleteCompra)
		r.Get("/eventos/{id}/reservas", h.listReservas)
		r.Post("/eventos/{id}/reservas", h.createReserva)
		r.Patch("/eventos/{id}/reservas/{reservaId}", h.updateReserva)
		r.Delete("/eventos/{id}/reservas/{reservaId}", h.deleteReserva)
		r.Post("/eventos/{id}/reservas/{reservaId}/pagamentos", h.registerPayment)
		r.Delete("/eventos/{id}/reservas/{reservaId}/pagamentos/{index}", h.revokePayment)
		r.Patch("/eventos/{id}/reservas/{reservaId}/pagamentos/{index}", h.editPayment)
		r.Post("/eventos/{id}/reservas/{reservaId}/checkin", h.checkIn)
		r.Delete("/eventos/{id}/reservas/{reservaId}/checkin", h.undoCheckIn)
		r.Post("/eventos/{id}/reservas/{reservaId}/divisao", h.splitReserva)
	})
	return r
}

// GET /api/v1/almoco/eventos
func (h *Handler) listEventos(w http.ResponseWriter, r *http.Request) {
	pr := pessoas.PrincipalFromContext(r.Context())
	eventos, err := h.svc.ListEventos(r.Context(), pr.Roles)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, eventos)
}

// POST /api/v1/almoco/eventos
func (h *Handler) createEvento(w http.ResponseWriter, r *http.Request) {
	var payload CreateEventoPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	ev, err := h.svc.CreateEvento(r.Context(), pr, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ev)
}

// PATCH /api/v1/almoco/eventos/{id}
func (h *Handler) updateEvento(w http.ResponseWriter, r *http.Request) {
	var payload UpdateEventoPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	ev, err := h.svc.UpdateEvento(r.Context(), pr, id, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

// PATCH /api/v1/almoco/eventos/{id}/pools
func (h *Handler) updatePools(w http.ResponseWriter, r *http.Request) {
	var payload UpdatePoolsPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	ev, err := h.svc.UpdatePools(r.Context(), pr, id, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

// PATCH /api/v1/almoco/eventos/{id}/fundo-caixa
func (h *Handler) updateFundoCaixa(w http.ResponseWriter, r *http.Request) {
	var payload FundoCaixaPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	ev, err := h.svc.UpdateFundoCaixa(r.Context(), pr, id, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

// DELETE /api/v1/almoco/eventos/{id}
func (h *Handler) deleteEvento(w http.ResponseWriter, r *http.Request) {
	pr := pessoas.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	result, err := h.svc.DeleteEvento(r.Context(), pr, id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeServiceError(w http.ResponseWriter, err error) {
	if he, ok := err.(*HTTPError); ok {
		if len(he.Estouros) > 0 {
			writeJSON(w, he.Code, map[string]interface{}{"error": he.Message, "estouros": he.Estouros}) // any: corpo heterogêneo (string + lista)
			return
		}
		writeError(w, he.Code, he.Message)
		return
	}
	writeError(w, http.StatusInternalServerError, "erro interno")
}
