package almoco

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	mw "github.com/jassg-to/e-vinha/backend/internal/middleware"
)

// GET /api/v1/almoco/eventos/{id}/produtos
func (h *Handler) listProdutos(w http.ResponseWriter, r *http.Request) {
	eventoID := chi.URLParam(r, "id")
	produtos, err := h.svc.ListProdutos(r.Context(), rolesFromCtx(r.Context()), eventoID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, produtos)
}

// POST /api/v1/almoco/eventos/{id}/produtos
func (h *Handler) createProduto(w http.ResponseWriter, r *http.Request) {
	var payload CreateProdutoPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	eventoID := chi.URLParam(r, "id")
	actorUID := mw.UIDFromContext(r.Context())
	prod, err := h.svc.CreateProduto(r.Context(), actorUID, rolesFromCtx(r.Context()), eventoID, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, prod)
}

// PATCH /api/v1/almoco/eventos/{id}/produtos/{produtoId}
func (h *Handler) updateProduto(w http.ResponseWriter, r *http.Request) {
	var payload UpdateProdutoPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	eventoID := chi.URLParam(r, "id")
	produtoID := chi.URLParam(r, "produtoId")
	actorUID := mw.UIDFromContext(r.Context())
	prod, err := h.svc.UpdateProduto(r.Context(), actorUID, rolesFromCtx(r.Context()), eventoID, produtoID, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, prod)
}

// DELETE /api/v1/almoco/eventos/{id}/produtos/{produtoId}
func (h *Handler) deleteProduto(w http.ResponseWriter, r *http.Request) {
	eventoID := chi.URLParam(r, "id")
	produtoID := chi.URLParam(r, "produtoId")
	actorUID := mw.UIDFromContext(r.Context())
	result, err := h.svc.DeleteProduto(r.Context(), actorUID, rolesFromCtx(r.Context()), eventoID, produtoID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
