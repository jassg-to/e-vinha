package pessoas

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	mw "github.com/jassg-to/e-vinha/backend/internal/middleware"
)

type ctxKey string

const principalKey ctxKey = "principal"

// Handler liga o service do catálogo às rotas HTTP. Camada fina: parse → service → encode.
type Handler struct {
	svc *Service
}

// NewHandler cria um novo Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Router monta as rotas de /pessoas. O auth middleware e o InjectPrincipal são
// aplicados pelo caller (main.go), montado uma vez em /api/v1 (D2). RequirePrincipal
// é o gate local — mesma posição onde antes estava InjectCallerRoles.
// mergeRoutes é montado em /merge FORA do Group — o merge injeta o seu próprio gate
// (pessoasmerge), mais restrito que requireCatalogo (D8).
//
// rolesHandler é o PATCH /pessoas/{pessoaId}/roles do admin (Step 13),
// registrado como FOLHA — r.Patch com um http.HandlerFunc, não um sub-router
// via Mount (trunca o prefixo casado e deixa chi.URLParam(r,"pessoaId")
// frágil, R1-W8) nem Method com sub-router (mesma dúvida de propagação do
// RouteContext, R2 não conseguiu verificar offline). Fica fora do Group de
// requireCatalogo, mesmo precedente do /merge — o gate já rodou no
// RequirePrincipal de /api/v1.
func (h *Handler) Router(mergeRoutes http.Handler, rolesHandler http.HandlerFunc) chi.Router {
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(RequirePrincipal())
		r.Get("/", h.searchPessoas)
		r.Post("/", h.createPessoa)
		// P9: leitura e edição por id. TÊM de ficar DENTRO deste Group — fora
		// dele o handler leria Principal{} vazio e devolveria 403 em toda
		// requisição, falha que teste unit sem router não pega.
		//
		// Não mover nada de lugar para "ordenar" o registro em relação ao
		// Mount("/merge") abaixo: o chi resolve por prioridade de nó na trie
		// (estático > regexp > parâmetro), não por ordem de registro, então
		// GET /pessoas/merge/preview continua casando o nó estático `merge`
		// mesmo com /{pessoaId} registrado antes.
		r.Get("/{pessoaId}", h.getPessoa)
		r.Patch("/{pessoaId}", h.updatePessoa)
	})
	r.Mount("/merge", mergeRoutes)
	r.Patch("/{pessoaId}/roles", rolesHandler)
	return r
}

// GET /api/v1/pessoas?nome=<q>  |  ?contato=<q>
// Exatamente um dos dois parâmetros deve vir preenchido; senão 400.
//
// `?telefone=` foi RENOMEADO para `?contato=` (breaking, deliberado — D1/
// Architect §Mudanças de contrato 1). Sem alias: o SPA é o único consumidor
// desta API e faz deploy junto com o backend, então não existe janela de
// incompatibilidade a proteger — manter `?telefone=` eternizaria o
// vocabulário que esta feature veio corrigir.
func (h *Handler) searchPessoas(w http.ResponseWriter, r *http.Request) {
	nome := r.URL.Query().Get("nome")
	contato := r.URL.Query().Get("contato")
	roles := PrincipalFromContext(r.Context()).Roles

	hasNome := nome != ""
	hasContato := contato != ""
	if hasNome == hasContato {
		// ambos vazios ou ambos preenchidos.
		writeError(w, http.StatusBadRequest, "informe nome ou contato para buscar")
		return
	}

	var (
		pessoas []*Pessoa
		err     error
	)
	if hasNome {
		pessoas, err = h.svc.SearchByNome(r.Context(), roles, nome)
	} else {
		pessoas, err = h.svc.SearchByContato(r.Context(), roles, contato)
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pessoas)
}

// POST /api/v1/pessoas
func (h *Handler) createPessoa(w http.ResponseWriter, r *http.Request) {
	var payload CreatePessoaPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := PrincipalFromContext(r.Context())
	p, err := h.svc.CreatePessoa(r.Context(), pr, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

// GET /api/v1/pessoas/{pessoaId}
func (h *Handler) getPessoa(w http.ResponseWriter, r *http.Request) {
	roles := PrincipalFromContext(r.Context()).Roles
	detail, err := h.svc.GetPessoaByID(r.Context(), roles, chi.URLParam(r, "pessoaId"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// PATCH /api/v1/pessoas/{pessoaId}
func (h *Handler) updatePessoa(w http.ResponseWriter, r *http.Request) {
	var payload UpdatePessoaPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	pr := PrincipalFromContext(r.Context())
	detail, err := h.svc.UpdatePessoa(r.Context(), pr, chi.URLParam(r, "pessoaId"), payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// InjectPrincipal resolve o Principal do chamador (uid → pessoaId → roles) e
// injeta no context. Deve rodar após o auth middleware. Só INJETA, nunca barra
// (D11) — mesmo em Principal vazio segue adiante, porque /auth/sync roda sem
// Pessoa existente ainda. Montado uma vez em /api/v1 (main.go, Step 15).
func InjectPrincipal(svc *Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			uid := mw.UIDFromContext(r.Context())
			pr := Principal{}
			if uid != "" {
				if resolved, err := svc.ResolvePrincipal(r.Context(), uid); err == nil {
					pr = resolved
				}
			}
			ctx := context.WithValue(r.Context(), principalKey, pr)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequirePrincipal barra a requisição com 403 quando o Principal do context está
// vazio (D11) — separado de InjectPrincipal para que /auth/sync, que roda antes
// de existir Pessoa, fique isento (montado fora deste Group pelo Router do pacote
// que expõe a rota).
func RequirePrincipal() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if PrincipalFromContext(r.Context()).Empty() {
				writeError(w, http.StatusForbidden, "acesso negado")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// PrincipalFromContext lê o Principal injetado por InjectPrincipal. Devolve
// Principal{} vazio se o middleware não rodou ou não resolveu ninguém.
func PrincipalFromContext(ctx context.Context) Principal {
	pr, _ := ctx.Value(principalKey).(Principal)
	return pr
}

// WithPrincipal injeta um Principal já resolvido no context — para testes de
// outros pacotes simularem o resultado de InjectPrincipal sem depender do
// Firestore (RequirePrincipal só enxerga o context, não como ele foi
// populado). Não usado em produção — lá quem popula é InjectPrincipal.
func WithPrincipal(ctx context.Context, pr Principal) context.Context {
	return context.WithValue(ctx, principalKey, pr)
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
