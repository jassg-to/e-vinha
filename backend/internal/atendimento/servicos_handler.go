package atendimento

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Handlers de af-servicos-mensais — camada fina: parse → service → encode,
// zero if de negócio (Architect.md §Contrato de API). writeJSON/writeError/
// writeServiceError já existem em handler.go, mesmo pacote.

// GET /api/v1/atendimento/servicos-mensais
func (h *Handler) listarJanela(w http.ResponseWriter, r *http.Request) {
	pr := pessoas.PrincipalFromContext(r.Context())
	janela, err := h.svc.ListarJanela(r.Context(), pr.Roles)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, janela)
}

// POST /api/v1/atendimento/servicos-mensais
func (h *Handler) criarServicoMensal(w http.ResponseWriter, r *http.Request) {
	var payload CreateServicoMensalPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	sm, err := h.svc.CriarServicoMensal(r.Context(), pr, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sm)
}

// PATCH /api/v1/atendimento/servicos-mensais/{id}
func (h *Handler) ajustarCapacidade(w http.ResponseWriter, r *http.Request) {
	var payload PatchServicoMensalPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	sm, err := h.svc.AjustarCapacidade(r.Context(), pr, id, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sm)
}

// GET /api/v1/atendimento/servicos-mensais/{id}/inscricoes
func (h *Handler) listarInscritosDoServico(w http.ResponseWriter, r *http.Request) {
	pr := pessoas.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	inscricoes, err := h.svc.ListarInscritosDoServico(r.Context(), pr.Roles, id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inscricoes)
}

// POST /api/v1/atendimento/inscricoes
func (h *Handler) criarInscricao(w http.ResponseWriter, r *http.Request) {
	var payload CreateInscricaoPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	view, err := h.svc.CriarInscricao(r.Context(), pr, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

// DELETE /api/v1/atendimento/inscricoes/{id}
func (h *Handler) cancelarInscricao(w http.ResponseWriter, r *http.Request) {
	pr := pessoas.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	if err := h.svc.CancelarInscricao(r.Context(), pr, id); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/v1/atendimento/agendamentos/{id}/inscricoes
func (h *Handler) listarInscricoesDoAgendamento(w http.ResponseWriter, r *http.Request) {
	pr := pessoas.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	inscricoes, err := h.svc.ListarInscricoesDoAgendamento(r.Context(), pr.Roles, id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inscricoes)
}
