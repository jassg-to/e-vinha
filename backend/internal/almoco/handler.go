package almoco

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	mw "github.com/jassg-to/e-vinha/backend/internal/middleware"
)

type ctxKey string

const callerRolesKey ctxKey = "callerRoles"

// Handler liga o service de eventos às rotas HTTP. Camada fina: parse → service → encode.
type Handler struct {
	svc *Service
}

// NewHandler cria um novo Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Router monta as rotas de /almoco. O auth middleware é aplicado pelo caller.
func (h *Handler) Router() chi.Router {
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(InjectCallerRoles(h.svc))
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
	eventos, err := h.svc.ListEventos(r.Context(), rolesFromCtx(r.Context()))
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
	actorUID := mw.UIDFromContext(r.Context())
	ev, err := h.svc.CreateEvento(r.Context(), actorUID, rolesFromCtx(r.Context()), payload)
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
	actorUID := mw.UIDFromContext(r.Context())
	id := chi.URLParam(r, "id")
	ev, err := h.svc.UpdateEvento(r.Context(), actorUID, rolesFromCtx(r.Context()), id, payload)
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
	actorUID := mw.UIDFromContext(r.Context())
	id := chi.URLParam(r, "id")
	ev, err := h.svc.UpdatePools(r.Context(), actorUID, rolesFromCtx(r.Context()), id, payload)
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
	actorUID := mw.UIDFromContext(r.Context())
	id := chi.URLParam(r, "id")
	ev, err := h.svc.UpdateFundoCaixa(r.Context(), actorUID, rolesFromCtx(r.Context()), id, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

// DELETE /api/v1/almoco/eventos/{id}
func (h *Handler) deleteEvento(w http.ResponseWriter, r *http.Request) {
	actorUID := mw.UIDFromContext(r.Context())
	id := chi.URLParam(r, "id")
	result, err := h.svc.DeleteEvento(r.Context(), actorUID, rolesFromCtx(r.Context()), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// InjectCallerRoles carrega os roles do chamador de users/{uid} e injeta no
// context. Deve rodar após o auth middleware. Espelha admin.InjectCallerInfo.
func InjectCallerRoles(svc *Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			uid := mw.UIDFromContext(r.Context())
			if uid != "" {
				roles, err := svc.CallerRoles(r.Context(), uid)
				if err == nil && roles != nil {
					ctx := context.WithValue(r.Context(), callerRolesKey, roles)
					r = r.WithContext(ctx)
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func rolesFromCtx(ctx context.Context) map[string]string {
	v, _ := ctx.Value(callerRolesKey).(map[string]string)
	if v == nil {
		return map[string]string{}
	}
	return v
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
		writeError(w, he.Code, he.Message)
		return
	}
	writeError(w, http.StatusInternalServerError, "erro interno")
}
