package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	mw "github.com/jassg-to/e-vinha/backend/internal/middleware"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Handler wires the admin service to HTTP routes.
type Handler struct {
	svc    *Service
	stream UsuariosStreamer
}

// NewHandler creates a new Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// ComStream monta o streamer de /users/stream (Passo 8/10). Sem chamar
// ComStream, a rota responde 503 — usado nos testes que não precisam do
// stream (as ~95 chamadas existentes de NewHandler não mudam).
func (h *Handler) ComStream(s UsuariosStreamer) *Handler {
	h.stream = s
	return h
}

// Router mounts all admin routes. O auth middleware e o InjectPrincipal são
// aplicados pelo caller (main.go, montado uma vez em /api/v1 — D2).
// RequirePrincipal ocupa aqui o lugar onde antes estava InjectCallerInfo,
// deixando /auth/sync fora do Group (D11/R2-B1) — a rota que cria a Pessoa no
// primeiro login não pode exigir uma Pessoa já existente.
//
// PATCH de papéis NÃO é registrado aqui: RolesHandler() exporta o
// http.HandlerFunc, montado como folha pelo pessoas.Router em
// /pessoas/{pessoaId}/roles (Step 14) — mesmo precedente do /merge.
func (h *Handler) Router() chi.Router {
	r := chi.NewRouter()
	r.Post("/auth/sync", h.syncUser)
	r.Post("/auth/reresolve", h.reresolveSessao)
	r.Group(func(r chi.Router) {
		r.Use(pessoas.RequirePrincipal())
		r.Get("/users", h.listUsers)
		r.Get("/users/stream", h.streamUsers)
		r.Post("/users/{uid}/vinculo", h.vincularLogin)
		r.Delete("/users/{uid}/vinculo", h.desvincularLogin)
		r.Get("/audit", h.getAudit)
	})
	return r
}

// RolesHandler devolve o http.HandlerFunc de PATCH .../roles. Uma folha, não
// um sub-router (Mount trunca o prefixo casado e deixa chi.URLParam(r,
// "pessoaId") frágil, R1-W8) — pessoas.Router monta isto em
// /pessoas/{pessoaId}/roles (Step 14), fora do Group de requireCatalogo; o
// gate já rodou no RequirePrincipal de /api/v1.
func (h *Handler) RolesHandler() http.HandlerFunc {
	return h.patchRoles
}

// POST /api/v1/auth/sync
//
// Nome, e-mail e foto vêm do ID token verificado, nunca do corpo: o corpo é
// controlado pelo cliente e deixava um login se apresentar ao admin (lista de
// logins, vínculo) com o e-mail de outra pessoa. Corpo é ignorado.
func (h *Handler) syncUser(w http.ResponseWriter, r *http.Request) {
	uid := mw.UIDFromContext(r.Context())
	p := mw.ProfileFromContext(r.Context())
	doc, err := h.svc.SyncUser(r.Context(), uid, p.DisplayName, p.Email, p.PhotoURL)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

// POST /api/v1/auth/reresolve — fora do Group de RequirePrincipal (D6): o
// chamador é exatamente quem não tem Principal resolvível. Corpo vazio, não
// decodifica JSON.
func (h *Handler) reresolveSessao(w http.ResponseWriter, r *http.Request) {
	uid := mw.UIDFromContext(r.Context())
	doc, err := h.svc.ReresolveSessao(r.Context(), uid)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

// GET /api/v1/users
func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	pr := pessoas.PrincipalFromContext(r.Context())
	users, err := h.svc.ListUsers(r.Context(), pr.Roles)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

// GET /api/v1/users/stream (Passo 8/10, D4/D5). Handler fino: gate + headers
// SSE + delega tudo pro StreamService. nil (ComStream nunca chamado) → 503,
// porque a rota está montada, mas sem streamer configurado (main.go sempre
// chama ComStream em produção — o 503 é só para testes/composições
// intencionais sem stream).
func (h *Handler) streamUsers(w http.ResponseWriter, r *http.Request) {
	if h.stream == nil {
		writeError(w, http.StatusServiceUnavailable, "atualização em tempo real indisponível")
		return
	}

	pr := pessoas.PrincipalFromContext(r.Context())
	if err := h.stream.Abrir(r.Context(), pr); err != nil {
		writeServiceError(w, err)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_ = http.NewResponseController(w).Flush()

	tokenExp := mw.TokenExpiresFromContext(r.Context())
	_ = h.stream.Sessao(r.Context(), pr, tokenExp, sseSink{w: w})
}

// sseSink implementa EventoSink escrevendo o enquadramento text/event-stream
// (D5, "Prazo de escrita"): SetWriteDeadline(10s) ANTES de cada escrita —
// sem WriteTimeout global, uma escrita para um cliente travado bloquearia o
// goroutine da sessão inteiro sem isso — e Flush() depois, via
// http.NewResponseController (atravessa o wrapper do chimw.Logger, que
// implementa Unwrap, conferido em chi v5.0.12). Só o goroutine da sessão
// escreve no sink.
type sseSink struct {
	w http.ResponseWriter
}

func (s sseSink) Evento(nome string, data any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return s.escrever(fmt.Sprintf("event: %s\ndata: %s\n\n", nome, payload))
}

func (s sseSink) Ping() error {
	return s.escrever(": ping\n\n")
}

func (s sseSink) escrever(frame string) error {
	rc := http.NewResponseController(s.w)
	if err := rc.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	if _, err := s.w.Write([]byte(frame)); err != nil {
		return err
	}
	return rc.Flush()
}

// PATCH /api/v1/pessoas/{pessoaId}/roles
func (h *Handler) patchRoles(w http.ResponseWriter, r *http.Request) {
	var payload RolesPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}

	pr := pessoas.PrincipalFromContext(r.Context())
	pessoaID := chi.URLParam(r, "pessoaId")

	doc, err := h.svc.PatchRoles(r.Context(), pr, pessoaID, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

// POST /api/v1/users/{uid}/vinculo
func (h *Handler) vincularLogin(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		PessoaID string `json:"pessoaId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := pessoas.PrincipalFromContext(r.Context())
	uid := chi.URLParam(r, "uid")

	doc, err := h.svc.VincularLogin(r.Context(), pr, uid, payload.PessoaID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

// DELETE /api/v1/users/{uid}/vinculo
func (h *Handler) desvincularLogin(w http.ResponseWriter, r *http.Request) {
	pr := pessoas.PrincipalFromContext(r.Context())
	uid := chi.URLParam(r, "uid")

	doc, err := h.svc.DesvincularLogin(r.Context(), pr, uid)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

// GET /api/v1/audit
func (h *Handler) getAudit(w http.ResponseWriter, r *http.Request) {
	pr := pessoas.PrincipalFromContext(r.Context())
	actorPessoaID := r.URL.Query().Get("actorPessoaId")
	targetID := r.URL.Query().Get("targetId")

	entries, err := h.svc.GetAudit(r.Context(), pr.Roles, actorPessoaID, targetID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entries)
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
