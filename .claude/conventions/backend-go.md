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
service.go   → dona de toda regra (validação, permissão, escrita atômica). Recebe `pr pessoas.Principal` como parâmetro (ver §4).
types.go     → structs com tags JSON. Sem métodos além de (Error) para tipos de erro HTTP.
```

- `handler.go` é fino por design. Qualquer `if` de negócio que aparecer aqui pertence ao `service.go`.
- `types.go` sem lógica — se precisar de validação complexa, fica em `service.go`.

## 4. `Principal` — quem está agindo (AD-001, reancorada pela P5)

_(catalogo-pessoas-autorizacao)_ O par `(actorUID string, callerRoles map[string]string)` foi substituído por um único `pessoas.Principal{UID, PessoaID, Nome, Roles}` em toda assinatura de service que precisa saber quem é o ator. O `Principal` é resolvido uma vez por requisição pelo middleware `pessoas.InjectPrincipal` (montado em `/api/v1`, D2) e lido do context via `pessoas.PrincipalFromContext(ctx)` no handler — nunca recalculado a partir do body.

```go
// ✅ correto — handler lê o Principal já resolvido pelo middleware
pr := pessoas.PrincipalFromContext(r.Context())
result, err := svc.DoThing(r.Context(), pr, payload)

// ❌ errado — spoofing possível
pr := pessoas.Principal{PessoaID: payload.ActorID}
```

O que muda na prática, em relação ao modelo pré-P5:

- **Ator gravado é `pr.PessoaID`, não o uid do login.** `createdBy`, `actorPessoaId` de audit (`audit.Data`) e qualquer outro campo de autoria gravam `pr.PessoaID`. `pr.UID` existe (é o login autenticado) mas não é o que fica persistido como autor de um registro.
- **`pr.Roles` é o mapa de papéis** — mesmo vocabulário e mesmo uso que `callerRole`/`callerRoles` tinha antes; só a fonte mudou (vem de `pessoas/{id}.roles`, não de `users/{uid}.roles`).
- **`pr.Nome`** é o nome corrente da `Pessoa`, usado como snapshot em `actorNome` do audit — a tela de auditoria mostra gente, não UID.
- **`Principal` vazio (`pr.Empty()`) é negado, nunca curado**, no caminho de autorização — o middleware `pessoas.RequirePrincipal()` devolve 403 antes do handler rodar. Só o caminho de login (`admin.SyncUser`) cura `pessoaId` ausente/órfão criando uma `Pessoa` nova.
- Funções somente-leitura que só precisam do mapa de papéis (sem gravar autoria) continuam recebendo `callerRoles map[string]string` puro, não o `Principal` inteiro — não infle a assinatura de algo que não grava autor.

## 5. Permissões — checagem antes de qualquer I/O

Todo método de service que requer papel mínimo retorna `&HTTPError{Code: 403, ...}` **antes** de qualquer leitura ou escrita Firestore.

```go
// ✅ correto — permissão antes de I/O
func (s *Service) DeleteUser(ctx context.Context, pr pessoas.Principal, targetID string) error {
    if pr.Roles["gestao"] != "admin" {
        return &HTTPError{Code: 403, Message: "apenas admin pode remover usuário"}
    }
    // ... Firestore I/O só depois ...
}

// ❌ errado — I/O antes da checagem
func (s *Service) DeleteUser(ctx context.Context, pr pessoas.Principal, targetID string) error {
    target, _ := s.client.Doc(targetID).Get(ctx)  // I/O antes da permissão
    if pr.Roles["gestao"] != "admin" {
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

## 10. Canal de longa duração (SSE) — AD-065

_(realtime-painel-admin)_ Um endpoint que empurra atualizações em tempo real (ex.: `GET /api/v1/users/stream`) usa **SSE via `fetch`** (`text/event-stream`), nunca `EventSource` nativo — ele não manda header customizado, e o token **nunca** vai em query string (vazaria pro log de request do Cloud Run/Cloud Logging, e um ID token vale 1h de acesso à API inteira). O cliente usa `fetch` + `response.body.getReader()` com `Authorization: Bearer` normal.

- **Hub com contagem de referências, amarrado a requests.** No Cloud Run, CPU só é alocada durante um request aberto (billing padrão). Um listener do Admin SDK (`Collection(...).Snapshots(ctx)`) só pode viver enquanto houver ≥1 stream aberto — nunca como goroutine de fundo solto. `assinar()`/`cancelar()` com contador: o primeiro assinante inicia o listener (ctx derivado de `context.Background()`, nunca do request — o listener é compartilhado), o último para. Zero assinantes = zero listener, sem *linger*.
  ```go
  // ✅ vida do listener amarrada ao request via contagem de referências
  sub, cancelar := hub.assinar()
  defer cancelar()

  // ❌ goroutine de fundo iniciada uma vez no boot — cobrada mesmo sem viewer
  go func() { for { client.Collection("users").Snapshots(ctx) ... } }()
  ```
- **`QuerySnapshotIterator.Stop`/`DocumentSnapshotIterator.Stop` não são seguros em concorrência com `Next()`** (`cloud.google.com/go/firestore`, conferido em v1.22). Parar um listener é **cancelar o ctx**, nunca chamar `Stop()` de outro goroutine; só o goroutine que roda `Next()` chama `Stop()` (via `defer`). Ao voltar de `Next()` com erro, checar **primeiro** `ctx.Err() != nil` (cancelamento, sai em silêncio) — só senão é falha real (fail-loud: sinaliza todos os assinantes e zera o hub).
- **Revalidação de autorização por evento + rede de segurança.** Abertura: gate (`pr.Roles[...]`) antes de qualquer I/O (§5). Depois de aberto, cada evento relevante (ex.: snapshot de `users/{uid}` ou `pessoas/{pessoaId}` do viewer) dispara `ResolvePrincipal` de novo — é a mesma função do middleware, não um caminho paralelo. Um ticker de rede de segurança (ex.: 60s) cobre o caso de um listener travar em silêncio, sem erro nem evento.
- **Rotação do servidor abaixo do timeout de request do Cloud Run** (padrão 300s). O servidor encerra a conexão com um evento de "fim esperado" antes do timeout de infraestrutura cortar a conexão sem aviso — o cliente distingue os dois casos (reconecta na hora sem backoff vs. entra em backoff).
- **Proibido `http.Server.WriteTimeout` global.** Um `WriteTimeout` no servidor HTTP cortaria qualquer stream de longa duração no meio, não só as rotas normais. `http.ListenAndServe` continua sem timeouts globais; a rotação de cada stream é responsabilidade do próprio handler/service.
- **Prazo de escrita por mensagem.** Sem `WriteTimeout` global, uma escrita para um cliente travado (janela TCP cheia, rede meio-aberta) pode bloquear o goroutine da sessão inteiro. Antes de **cada** escrita no sink SSE: `http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10*time.Second))`; depois, `.Flush()`. O `chimw.Logger` (e qualquer outro middleware que embrulhe o `ResponseWriter`) precisa implementar `Unwrap()` para o `ResponseController` alcançar o writer real — conferido em chi v5.0.12.
- **Testes:** unit com fakes das interfaces do listener/hub/sessão (sem emulador, `-race`); integração à parte contra o emulador real (`package <domain>`, não `<domain>_test>`, se precisar de símbolos não exportados do hub/config); handler test com um streamer fake via `httptest.NewServer` provando que o flush atravessa os middlewares.

## Cross-references

- Decisões aplicáveis: AD-001, AD-002, AD-003, AD-004, AD-008, AD-011, AD-065 em [specs/STATE.md](../../specs/STATE.md)
- Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável a este domínio) + convenções gerais. Histórico: AD-017 (criação com débito de duplicação) → AD-020 (trim e inversão de canônico).
- Runbook relacionado: [.claude/procedures/LOCAL_DEV.md](../procedures/LOCAL_DEV.md)
