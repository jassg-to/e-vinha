package atendimento

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Handlers de af-passes-prescricoes — camada fina: parse → service → encode,
// zero if de negócio (Architect.md §Contrato de API). writeJSON/writeError/
// writeServiceError já existem em handler.go, mesmo pacote.

// GET /api/v1/atendimento/checkin?date=YYYY-MM-DD
// date ausente = hoje em America/Toronto (mesmo helper todayToronto() do
// pacote), mesmo idioma de listAgendamentos.
func (h *Handler) listCheckin(w http.ResponseWriter, r *http.Request) {
	date := r.URL.Query().Get("date")
	if date == "" {
		var err error
		date, err = todayToronto()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "erro interno")
			return
		}
	} else if err := validateDateFormat(date); err != nil {
		writeServiceError(w, err)
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	itens, err := h.svc.ListCheckin(r.Context(), pr.Roles, date)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, itens)
}

// POST /api/v1/atendimento/prescricoes
func (h *Handler) criarPrescricao(w http.ResponseWriter, r *http.Request) {
	var payload CreatePrescricaoPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	presc, err := h.svc.CriarPrescricao(r.Context(), pr, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, presc)
}

// GET /api/v1/atendimento/prescricoes/contexto?appointmentId=
func (h *Handler) contextoPrescricao(w http.ResponseWriter, r *http.Request) {
	appointmentID := r.URL.Query().Get("appointmentId")
	pr := pessoas.PrincipalFromContext(r.Context())
	resultado, err := h.svc.ContextoParaPrescrever(r.Context(), pr, appointmentID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resultado)
}

// PATCH /api/v1/atendimento/prescricoes/{id}
func (h *Handler) cancelarPrescricao(w http.ResponseWriter, r *http.Request) {
	var payload PatchPrescricaoPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	presc, err := h.svc.CancelarPrescricao(r.Context(), pr, id, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, presc)
}

// POST /api/v1/atendimento/passes
func (h *Handler) registrarPasse(w http.ResponseWriter, r *http.Request) {
	var payload CreatePassePayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	passe, err := h.svc.RegistrarPasse(r.Context(), pr, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, passe)
}

// DELETE /api/v1/atendimento/passes/{id}
// 200 com ResultadoExclusaoPasse no corpo — NÃO 204 (R1-B4, Architect.md A8).
func (h *Handler) excluirPasse(w http.ResponseWriter, r *http.Request) {
	pr := pessoas.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	resultado, err := h.svc.ExcluirPasse(r.Context(), pr, id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resultado)
}

// GET /api/v1/atendimento/historico/{pessoaId}
func (h *Handler) historico(w http.ResponseWriter, r *http.Request) {
	pr := pessoas.PrincipalFromContext(r.Context())
	pessoaID := chi.URLParam(r, "pessoaId")
	hist, err := h.svc.Historico(r.Context(), pr.Roles, pessoaID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, hist)
}
