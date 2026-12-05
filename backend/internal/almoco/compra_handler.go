package almoco

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// GET /api/v1/almoco/eventos/{id}/compras
func (h *Handler) listCompras(w http.ResponseWriter, r *http.Request) {
	eventoID := chi.URLParam(r, "id")
	pr := pessoas.PrincipalFromContext(r.Context())
	compras, err := h.svc.ListCompras(r.Context(), pr.Roles, eventoID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, compras)
}

// POST /api/v1/almoco/eventos/{id}/compras
func (h *Handler) createCompra(w http.ResponseWriter, r *http.Request) {
	var payload CompraPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	eventoID := chi.URLParam(r, "id")
	pr := pessoas.PrincipalFromContext(r.Context())
	c, err := h.svc.CreateCompra(r.Context(), pr, eventoID, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

// PATCH /api/v1/almoco/eventos/{id}/compras/{compraId}
func (h *Handler) updateCompra(w http.ResponseWriter, r *http.Request) {
	var payload CompraPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	eventoID := chi.URLParam(r, "id")
	compraID := chi.URLParam(r, "compraId")
	pr := pessoas.PrincipalFromContext(r.Context())
	c, err := h.svc.UpdateCompra(r.Context(), pr, eventoID, compraID, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// DELETE /api/v1/almoco/eventos/{id}/compras/{compraId}
func (h *Handler) deleteCompra(w http.ResponseWriter, r *http.Request) {
	eventoID := chi.URLParam(r, "id")
	compraID := chi.URLParam(r, "compraId")
	pr := pessoas.PrincipalFromContext(r.Context())
	result, err := h.svc.DeleteCompra(r.Context(), pr, eventoID, compraID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
