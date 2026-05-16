package almoco

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	mw "github.com/jassg-to/e-vinha/backend/internal/middleware"
)

// GET /api/v1/almoco/eventos/{id}/reservas
func (h *Handler) listReservas(w http.ResponseWriter, r *http.Request) {
	eventoID := chi.URLParam(r, "id")
	reservas, err := h.svc.ListReservas(r.Context(), rolesFromCtx(r.Context()), eventoID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, reservas)
}

// POST /api/v1/almoco/eventos/{id}/reservas
func (h *Handler) createReserva(w http.ResponseWriter, r *http.Request) {
	var payload ReservaPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	eventoID := chi.URLParam(r, "id")
	actorUID := mw.UIDFromContext(r.Context())
	reserva, err := h.svc.CreateReserva(r.Context(), actorUID, rolesFromCtx(r.Context()), eventoID, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, reserva)
}

// PATCH /api/v1/almoco/eventos/{id}/reservas/{reservaId}
func (h *Handler) updateReserva(w http.ResponseWriter, r *http.Request) {
	var payload ReservaPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	eventoID := chi.URLParam(r, "id")
	reservaID := chi.URLParam(r, "reservaId")
	actorUID := mw.UIDFromContext(r.Context())
	reserva, err := h.svc.UpdateReserva(r.Context(), actorUID, rolesFromCtx(r.Context()), eventoID, reservaID, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, reserva)
}

// DELETE /api/v1/almoco/eventos/{id}/reservas/{reservaId}
func (h *Handler) deleteReserva(w http.ResponseWriter, r *http.Request) {
	eventoID := chi.URLParam(r, "id")
	reservaID := chi.URLParam(r, "reservaId")
	actorUID := mw.UIDFromContext(r.Context())
	result, err := h.svc.DeleteReserva(r.Context(), actorUID, rolesFromCtx(r.Context()), eventoID, reservaID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// POST /api/v1/almoco/eventos/{id}/reservas/{reservaId}/pagamentos
func (h *Handler) registerPayment(w http.ResponseWriter, r *http.Request) {
	var payload RegisterPaymentPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	eventoID := chi.URLParam(r, "id")
	reservaID := chi.URLParam(r, "reservaId")
	actorUID := mw.UIDFromContext(r.Context())
	reserva, err := h.svc.RegisterPayment(r.Context(), actorUID, rolesFromCtx(r.Context()), eventoID, reservaID, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, reserva)
}

// POST /api/v1/almoco/eventos/{id}/reservas/{reservaId}/checkin
func (h *Handler) checkIn(w http.ResponseWriter, r *http.Request) {
	eventoID := chi.URLParam(r, "id")
	reservaID := chi.URLParam(r, "reservaId")
	actorUID := mw.UIDFromContext(r.Context())
	reserva, err := h.svc.SetCheckin(r.Context(), actorUID, rolesFromCtx(r.Context()), eventoID, reservaID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, reserva)
}

// POST /api/v1/almoco/eventos/{id}/reservas/{reservaId}/divisao
func (h *Handler) splitReserva(w http.ResponseWriter, r *http.Request) {
	var payload SplitReservaPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	eventoID := chi.URLParam(r, "id")
	reservaID := chi.URLParam(r, "reservaId")
	actorUID := mw.UIDFromContext(r.Context())
	result, err := h.svc.SplitReserva(r.Context(), actorUID, rolesFromCtx(r.Context()), eventoID, reservaID, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// DELETE /api/v1/almoco/eventos/{id}/reservas/{reservaId}/pagamentos/{index}
func (h *Handler) revokePayment(w http.ResponseWriter, r *http.Request) {
	index, err := strconv.Atoi(chi.URLParam(r, "index"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "índice de pagamento inválido")
		return
	}
	var payload RevokePaymentPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	eventoID := chi.URLParam(r, "id")
	reservaID := chi.URLParam(r, "reservaId")
	actorUID := mw.UIDFromContext(r.Context())
	reserva, err := h.svc.RevokePayment(r.Context(), actorUID, rolesFromCtx(r.Context()), eventoID, reservaID, index, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, reserva)
}

// PATCH /api/v1/almoco/eventos/{id}/reservas/{reservaId}/pagamentos/{index}
func (h *Handler) editPayment(w http.ResponseWriter, r *http.Request) {
	index, err := strconv.Atoi(chi.URLParam(r, "index"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "índice de pagamento inválido")
		return
	}
	var payload EditPaymentPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	eventoID := chi.URLParam(r, "id")
	reservaID := chi.URLParam(r, "reservaId")
	actorUID := mw.UIDFromContext(r.Context())
	reserva, err := h.svc.EditPayment(r.Context(), actorUID, rolesFromCtx(r.Context()), eventoID, reservaID, index, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, reserva)
}

// DELETE /api/v1/almoco/eventos/{id}/reservas/{reservaId}/checkin
func (h *Handler) undoCheckIn(w http.ResponseWriter, r *http.Request) {
	eventoID := chi.URLParam(r, "id")
	reservaID := chi.URLParam(r, "reservaId")
	actorUID := mw.UIDFromContext(r.Context())
	reserva, err := h.svc.UnsetCheckin(r.Context(), actorUID, rolesFromCtx(r.Context()), eventoID, reservaID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, reserva)
}
