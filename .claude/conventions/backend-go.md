# Backend Go — Convenções

> Convenções estáveis de backend Go + Chi. Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável) + convenções gerais. Histórico: AD-017 → AD-020.

## 1. Estrutura de pacotes/módulos

```
backend/
├── cmd/server/main.go            entrypoint: config, init firebase, rotas Chi, CORS, listen
├── internal/
│   ├── config/                   env vars; falha rápido se obrigatória faltar
│   ├── firebase/                 singleton do Admin SDK; expõe TokenVerifier interface
│   ├── middleware/               auth middleware: injeta UID no context
│   └── <domain>/                 cada módulo: types.go, service.go, handler.go (+ _test.go)
```

As responsabilidades de cada camada (`handler.go`, `service.go`, `types.go`) estão detalhadas em §3 — esta seção cobre apenas a árvore de pacotes.

## 2. Módulo e imports

Módulo Go: `github.com/jassg-to/e-vinha/backend` — atenção ao **slash** entre `evinha` e `backend`. Falha de import (`cannot find module`) é o sintoma típico quando o path usa barra invertida ou está truncado.

## 3. Camadas — handler / service / types

```
handler.go   → parse body → chama service → encode response. Zero lógica de negócio.
service.go   → dona de toda regra (validação, permissão, escrita atômica). Recebe actorUID e callerRole como parâmetros.
types.go     → structs com tags JSON. Sem métodos além de (Error) para tipos de erro HTTP.
```

- `handler.go` é fino por design. Qualquer `if` de negócio que aparecer aqui pertence ao `service.go`.
- `types.go` sem lógica — se precisar de validação complexa, fica em `service.go`.

## 4. actorUID & callerRole

`actorUID` vem **sempre** de `middleware.UIDFromContext(ctx)`. Nunca do body da requisição.

```go
// ✅ correto
uid := middleware.UIDFromContext(ctx)
result, err := svc.DoThing(ctx, uid, payload)

// ❌ errado — spoofing possível
uid := payload.UserID
```

`callerRole` é lido do Firestore pelo service após confirmar o UID — nunca passado pelo cliente.

## 5. Permissões — checagem antes de qualquer I/O

Todo método de service que requer papel mínimo retorna `&HTTPError{Code: 403, ...}` **antes** de qualquer leitura ou escrita Firestore.

```go
// ✅ correto — permissão antes de I/O
func (s *Service) DeleteUser(ctx context.Context, actorUID, targetUID string) error {
    if s.callerRole(ctx, actorUID) != "admin" {
        return &HTTPError{Code: 403, Message: "apenas admin pode remover usuário"}
    }
    // ... Firestore I/O só depois ...
}

// ❌ errado — I/O antes da checagem
func (s *Service) DeleteUser(ctx context.Context, actorUID, targetUID string) error {
    target, _ := s.client.Doc(targetUID).Get(ctx)  // I/O antes da permissão
    if s.callerRole(ctx, actorUID) != "admin" {
        return &HTTPError{Code: 403, Message: "..."}
    }
}
```

É essa ordem que permite testar permissão sem mock do Firestore — o test passa `nil` como cliente e o método retorna 403 antes de tocar I/O. Ver exemplo em [.claude/conventions/testing.md](testing.md) §1.

## 6. Escritas atômicas com audit

Toda mutação que precisa de log de auditoria deve commitar mutação + audit no **mesmo** batch ou transação:

```go
// ✅ batch (mutações simples + audit)
batch := client.Batch()
batch.Update(userRef, updates)
batch.Create(auditRef, auditData(actor, target, action))
_, err = batch.Commit(ctx)

// ✅ transaction (quando há leitura-decisão-escrita, ex.: proteção do último admin)
err = client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
    doc, _ := tx.Get(ref)
    // ... decisão ...
    tx.Update(ref, updates)
    tx.Create(auditRef, auditData(...))
    return nil
})

// ❌ duas escritas independentes
userRef.Update(ctx, ...)  // se a próxima falhar → audit órfão
writeAudit(ctx, ...)
```

## 7. PATCH com `json.RawMessage` para semântica de null

Para distinguir "chave ausente" (no-op) de "null explícito" (remover valor), usar `json.RawMessage` — não `*string`:

```go
type RolesPayload struct {
    // json.RawMessage: nil = ausente (no-op), "null" = remover, `"admin"` = setar
    Almoco     json.RawMessage `json:"almoco"`
    Atendimento json.RawMessage `json:"atendimento"`
}
```

O Architect.md de cada feature pode usar `*string` por brevidade — o tipo real no código é `RawMessage`.

## 8. CORS hand-rolled — permanente

O `corsMiddleware` em `cmd/server/main.go` é a única camada CORS. **Não adicionar** `github.com/go-chi/cors` ou qualquer outra lib.

- Reflete `Origin` apenas se bater em `FRONTEND_ORIGINS` (lista exata) **ou** preview channels (`strings.HasPrefix(origin, cfg.CORSPreviewPrefix) && strings.HasSuffix(origin, ".web.app")`)
- Ambas as âncoras (prefix + `.web.app`) são necessárias: prefix sozinho aceitaria domínios maliciosos; `.web.app` sozinho aceitaria qualquer site Firebase
- **Sempre incluir** `Access-Control-Max-Age: 3600` para cachear preflight

## 9. Config fail-fast

`config.Load()` retorna erro se `FIREBASE_PROJECT_ID` ou `FRONTEND_ORIGINS` estão vazios. Serviço não sobe com config inválida. Todo env var deve estar em `backend/.env.example` com comentário de ambiente.

## Cross-references

- Decisões aplicáveis: AD-001, AD-002, AD-003, AD-004, AD-008, AD-011 em [specs/STATE.md](../../specs/STATE.md)
- Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável a este domínio) + convenções gerais. Histórico: AD-017 (criação com débito de duplicação) → AD-020 (trim e inversão de canônico).
- Runbook relacionado: [.claude/procedures/LOCAL_DEV.md](../procedures/LOCAL_DEV.md)
