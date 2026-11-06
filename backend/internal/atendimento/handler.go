package atendimento

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Handler liga o service de agendamentos às rotas HTTP. Camada fina: parse → service → encode.
type Handler struct {
	svc *Service
}

// NewHandler cria um novo Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Router monta as rotas de /atendimento. O auth middleware e o InjectPrincipal
// são aplicados pelo caller (main.go, D2). RequirePrincipal ocupa aqui o
// lugar onde antes estava InjectCallerRoles.
func (h *Handler) Router() chi.Router {
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(pessoas.RequirePrincipal())
		r.Get("/agendamentos", h.listAgendamentos)
		r.Post("/agendamentos", h.createAgendamento)
		r.Patch("/agendamentos/{id}", h.updateAgendamento)
		r.Get("/atendentes", h.listAtendentes)

		// af-passes-prescricoes: check-in unificado, prescrições e passes.
		r.Get("/checkin", h.listCheckin)
		r.Post("/prescricoes", h.criarPrescricao)
		// A rota estática (/contexto) entra ANTES da paramétrica
		// (/{id}) — sem ambiguidade no chi, mas é a ordem convencional.
		r.Get("/prescricoes/contexto", h.contextoPrescricao)
		r.Patch("/prescricoes/{id}", h.cancelarPrescricao)
		r.Post("/passes", h.registrarPasse)
		r.Delete("/passes/{id}", h.excluirPasse)
		r.Get("/historico/{pessoaId}", h.historico)

		// af-servicos-mensais: Irradiação e AED — meses, inscrições e o
		// gancho de leitura do agendamento.
		r.Get("/servicos-mensais", h.listarJanela)
		r.Post("/servicos-mensais", h.criarServicoMensal)
		r.Patch("/servicos-mensais/{id}", h.ajustarCapacidade)
		r.Get("/servicos-mensais/{id}/inscricoes", h.listarInscritosDoServico)
		r.Post("/inscricoes", h.criarInscricao)
		r.Delete("/inscricoes/{id}", h.cancelarInscricao)
		r.Get("/agendamentos/{id}/inscricoes", h.listarInscricoesDoAgendamento)
	})
	return r
}

// GET /api/v1/atendimento/agendamentos?date=YYYY-MM-DD
// Sem `date`: tela principal da recepção — hoje em diante (hoje + futuros).
// Com `date`: apenas aquela data exata.
func (h *Handler) listAgendamentos(w http.ResponseWriter, r *http.Request) {
	date := r.URL.Query().Get("date")
	fromOnward := false
	if date == "" {
		var err error
		date, err = todayToronto()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "erro interno")
			return
		}
		fromOnward = true
	} else if err := validateDateFormat(date); err != nil {
		writeServiceError(w, err)
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	agendamentos, err := h.svc.ListAgendamentos(r.Context(), pr.Roles, date, fromOnward)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, agendamentos)
}

// POST /api/v1/atendimento/agendamentos
func (h *Handler) createAgendamento(w http.ResponseWriter, r *http.Request) {
	var payload CreateAgendamentoPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	ag, err := h.svc.CreateAgendamento(r.Context(), pr, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ag)
}

// PATCH /api/v1/atendimento/agendamentos/{id}
func (h *Handler) updateAgendamento(w http.ResponseWriter, r *http.Request) {
	var payload UpdateAgendamentoPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	ag, err := h.svc.UpdateAgendamento(r.Context(), pr, id, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ag)
}

// GET /api/v1/atendimento/atendentes
// Lista as Pessoas com roles.atendimento == "atendente", por nome — alimenta os
// selects de voluntário planejado/efetivo.
func (h *Handler) listAtendentes(w http.ResponseWriter, r *http.Request) {
	pr := pessoas.PrincipalFromContext(r.Context())
	atendentes, err := h.svc.ListAtendentes(r.Context(), pr)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, atendentes)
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
