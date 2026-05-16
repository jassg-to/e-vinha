---
name: backend-endpoint
description: Criar endpoint Go + Chi com handler/service/types, auth via middleware, escrita atômica Firestore e tests sem emulator. Usar ao adicionar rotas, services ou escritas Firestore no backend.
allowed-tools: Read, Write, Edit, Glob, Grep
---

# Backend — Endpoint Go + Chi + Firestore

> Para regras canônicas: [.claude/conventions/backend-go.md](../../conventions/backend-go.md), [.claude/conventions/firebase.md](../../conventions/firebase.md). Este skill traz só os templates e o checklist.

## Antes de criar QUALQUER endpoint

1. **Existe um domínio próximo em `backend/internal/<domain>/`?** Se sim, estende o `handler.go` e `service.go` dele em vez de criar pacote novo.
2. **A rota precisa de auth?** Toda rota privada vai dentro de `r.Group(func(r chi.Router) { r.Use(authMW) ... })` em `cmd/server/main.go`.
3. **A mutação precisa de audit?** Se sim, mutação + audit no **mesmo `WriteBatch`** ou `RunTransaction` ([backend-go.md §6](../../conventions/backend-go.md)). Audit órfão é um padrão proibido.

## Estrutura por domínio

```
backend/internal/<domain>/
├── types.go        — structs com tags JSON; nenhum método além de (Error) para erros HTTP
├── service.go      — toda a regra de negócio; recebe actorUID + callerRole
├── handler.go      — parse body → service → encode response; zero lógica de negócio
└── service_test.go — tests sem emulator (nil client) + integration (build tag opcional)
```

## Template — `types.go`

```go
package atendimento

import "encoding/json"

type Atendimento struct {
	ID        string    `firestore:"-" json:"id"`
	UID       string    `firestore:"uid" json:"uid"`
	Notas     string    `firestore:"notas" json:"notas"`
	CriadoEm  int64     `firestore:"criadoEm,serverTimestamp" json:"criadoEm"`
}

// PATCH semântico de null: usar json.RawMessage, NÃO *string.
// nil      → chave ausente, no-op
// "null"   → remover valor
// `"X"`    → setar valor
type AtendimentoPatch struct {
	Notas json.RawMessage `json:"notas"`
}

type HTTPError struct {
	Code    int    `json:"-"`
	Message string `json:"erro"` // mensagens pt-BR para a UI
}

func (e *HTTPError) Error() string { return e.Message }
```

## Template — `service.go`

```go
package atendimento

import (
	"context"

	"cloud.google.com/go/firestore"
)

type Service struct {
	client      *firestore.Client
	callerRole  func(ctx context.Context, uid string) string // injetado para teste
}

func NewService(c *firestore.Client, callerRole func(context.Context, string) string) *Service {
	return &Service{client: c, callerRole: callerRole}
}

// Permissão SEMPRE antes de qualquer I/O. Test usa NewService(nil, ...) e
// confirma 403 sem nunca tocar Firestore.
func (s *Service) Criar(ctx context.Context, actorUID string, p Atendimento) (*Atendimento, error) {
	if role := s.callerRole(ctx, actorUID); role != "atendente" && role != "admin" {
		return nil, &HTTPError{Code: 403, Message: "apenas atendentes podem criar"}
	}

	doc := s.client.Collection("atendimentos").NewDoc()
	auditRef := s.client.Collection("audit").NewDoc()

	batch := s.client.Batch()
	batch.Create(doc, p)
	batch.Create(auditRef, map[string]any{
		"actor":  actorUID,
		"target": doc.ID,
		"action": "atendimento.criar",
		"em":     firestore.ServerTimestamp,
	})
	if _, err := batch.Commit(ctx); err != nil {
		return nil, &HTTPError{Code: 500, Message: "falha ao criar atendimento"}
	}

	p.ID = doc.ID
	return &p, nil
}
```

## Template — `handler.go`

```go
package atendimento

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jassg-to/e-vinha/backend/internal/middleware"
)

type Handler struct{ svc *Service }

func NewHandler(s *Service) *Handler { return &Handler{svc: s} }

func (h *Handler) Criar(w http.ResponseWriter, r *http.Request) {
	uid := middleware.UIDFromContext(r.Context()) // nunca do body
	if uid == "" {
		writeErr(w, &HTTPError{Code: 401, Message: "não autenticado"})
		return
	}

	var body Atendimento
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, &HTTPError{Code: 400, Message: "payload inválido"})
		return
	}

	out, err := h.svc.Criar(r.Context(), uid, body)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(out)
}

func writeErr(w http.ResponseWriter, err error) {
	var he *HTTPError
	if !errors.As(err, &he) {
		he = &HTTPError{Code: 500, Message: "erro interno"}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(he.Code)
	_ = json.NewEncoder(w).Encode(he)
}
```

## Registro de rotas (em `cmd/server/main.go`)

```go
r := chi.NewRouter()
r.Use(corsMiddleware) // hand-rolled, ver backend-go.md §8 — NÃO adicionar go-chi/cors

r.Group(func(r chi.Router) {
    r.Use(authMW) // injeta UID no ctx via middleware.UIDFromContext
    h := atendimento.NewHandler(atendimento.NewService(fs, roleFn))
    r.Post("/atendimentos", h.Criar)
    r.Patch("/atendimentos/{id}", h.Atualizar)
})
```

`chi.URLParam(r, "id")` recupera o `{id}` da rota. Sem regex inline em paths — validação fica no `service.go`.

## Regras obrigatórias

1. **`actorUID` vem de `middleware.UIDFromContext`, nunca do body** — spoofing direto.
2. **Permissão antes de I/O** — `service` checa role e retorna `&HTTPError{Code: 403, ...}` antes de tocar Firestore. Permite teste com `nil` client.
3. **Mutação + audit no mesmo batch/transaction** — `WriteBatch` para escrita simples; `RunTransaction` quando a decisão depende de leitura (ex.: proteção do último admin).
4. **CORS via `corsMiddleware` hand-rolled** — não adicionar `github.com/go-chi/cors`.
5. **Erros pt-BR no JSON de saída** — `{"erro": "..."}`. Mensagens internas em log podem ser en/pt.
6. **`json.RawMessage` para PATCH** — `*string` não distingue ausente vs null.
7. **Config fail-fast** — toda env var nova vai em `backend/.env.example` + `config.Load()` retorna erro se obrigatória faltar.

## Checklist de segurança

- [ ] Rota privada está dentro de `r.Group` com `authMW`?
- [ ] `service` checa role/ownership **antes** de I/O Firestore?
- [ ] Mutação que precisa de audit usa `Batch` ou `RunTransaction` no mesmo commit?
- [ ] `actorUID` vem de `middleware.UIDFromContext(ctx)` (nunca do payload)?
- [ ] Nenhum token/credencial em log?
- [ ] Mensagens de erro pt-BR no JSON de saída?
- [ ] `FIRESTORE_EMULATOR_HOST` e `FIREBASE_AUTH_EMULATOR_HOST` no env quando rodar `go run ./cmd/server` direto? (`just api` injeta)

## Referências oficiais

- [chi router v5 — pkg.go.dev](https://pkg.go.dev/github.com/go-chi/chi/v5)
- [chi middleware](https://pkg.go.dev/github.com/go-chi/chi/v5/middleware)
- [cloud.google.com/go/firestore — pkg.go.dev](https://pkg.go.dev/cloud.google.com/go/firestore) (Batch, RunTransaction, NewDoc, ServerTimestamp)
- [firebase.google.com/go/v4/auth — VerifyIDToken](https://pkg.go.dev/firebase.google.com/go/v4/auth)
- [net/http/httptest — pkg.go.dev](https://pkg.go.dev/net/http/httptest) (para tests em [testing-specialist](../testing-specialist/SKILL.md))
