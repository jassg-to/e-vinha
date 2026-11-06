package membros

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Handler liga o service do módulo Membros às rotas HTTP. Camada fina: parse → service → encode.
type Handler struct {
	svc *Service
}

// NewHandler cria um novo Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Router monta as rotas de /membros. O auth middleware é aplicado pelo caller.
func (h *Handler) Router() chi.Router {
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(pessoas.RequirePrincipal())
		r.Get("/", h.listMembros)
		r.Post("/", h.createMembro)
		r.Get("/{id}", h.getMembro)
		r.Post("/{id}/renovacoes", h.registrarRenovacao)
		r.Patch("/{id}", h.updateMembro)
		r.Delete("/{id}", h.deleteMembro)
	})
	return r
}

// GET /api/v1/membros
func (h *Handler) listMembros(w http.ResponseWriter, r *http.Request) {
	pr := pessoas.PrincipalFromContext(r.Context())
	membros, err := h.svc.ListMembros(r.Context(), pr.Roles)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, membros)
}

// GET /api/v1/membros/{id}
func (h *Handler) getMembro(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	pr := pessoas.PrincipalFromContext(r.Context())
	m, err := h.svc.GetMembro(r.Context(), pr.Roles, id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// POST /api/v1/membros
func (h *Handler) createMembro(w http.ResponseWriter, r *http.Request) {
	var payload CreateMembroPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	m, err := h.svc.CreateMembro(r.Context(), pr, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

// POST /api/v1/membros/{id}/renovacoes
func (h *Handler) registrarRenovacao(w http.ResponseWriter, r *http.Request) {
	var payload RenovacaoPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	m, err := h.svc.RegistrarRenovacao(r.Context(), pr, id, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// PATCH /api/v1/membros/{id}
func (h *Handler) updateMembro(w http.ResponseWriter, r *http.Request) {
	var payload UpdateMembroPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	m, err := h.svc.UpdateMembro(r.Context(), pr, id, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// DELETE /api/v1/membros/{id}
func (h *Handler) deleteMembro(w http.ResponseWriter, r *http.Request) {
	pr := pessoas.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	if err := h.svc.DeleteMembro(r.Context(), pr, id); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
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
