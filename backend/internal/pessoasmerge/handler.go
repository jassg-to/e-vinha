package pessoasmerge

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Handler liga o service de mesclagem às rotas HTTP. Camada fina: parse →
// service → encode.
type Handler struct {
	svc *Service
}

// NewHandler cria um novo Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Router monta as rotas de /pessoas/merge. O auth middleware e o
// InjectPrincipal são aplicados pelo caller (main.go, D2). RequirePrincipal
// ocupa aqui o lugar onde antes estava InjectCallerRoles — mesmo precedente
// do restante do retrofit (D11/Step 13).
func (h *Handler) Router() chi.Router {
	r := chi.NewRouter()
	r.Use(pessoas.RequirePrincipal())
	r.Get("/preview", h.preview)
	r.Post("/", h.merge)
	return r
}

// GET /api/v1/pessoas/merge/preview?targetId=<id>&duplicateId=<id>
func (h *Handler) preview(w http.ResponseWriter, r *http.Request) {
	targetID := r.URL.Query().Get("targetId")
	duplicateID := r.URL.Query().Get("duplicateId")
	if targetID == "" || duplicateID == "" {
		writeError(w, http.StatusBadRequest, "informe targetId e duplicateId")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	preview, err := h.svc.Preview(r.Context(), pr, targetID, duplicateID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

// POST /api/v1/pessoas/merge
func (h *Handler) merge(w http.ResponseWriter, r *http.Request) {
	var payload MergePessoasPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	result, err := h.svc.Merge(r.Context(), pr, payload)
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
		writeError(w, he.Code, he.Message)
		return
	}
	writeError(w, http.StatusInternalServerError, "erro interno")
}
