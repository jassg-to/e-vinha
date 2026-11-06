---
name: debugging
description: Workflow sistemático de debugging para erros, bugs e comportamento inesperado. Usar ao encontrar qualquer mensagem de erro, teste falhando ou "não está funcionando". PREVINE loops de tentativa-e-erro.
allowed-tools: Read, Grep, Glob, Bash
---

# Debugging sistemático

**NUNCA chutar soluções. SEMPRE seguir este workflow.** Reforça o *Anti-Loop Protocol* do `CLAUDE.md` (parar após 2 falhas) e a *Knowledge Verification Chain* (esgotar codebase → docs → memory → web antes de declarar não saber).

## 6 passos

### 1. REPRODUZIR

```
□ Reproduzir 3+ vezes consistente
□ Identificar EXATAMENTE quando acontece (gatilho, env, papel do usuário)
□ Capturar mensagem COMPLETA de erro
```

Se não reproduzir → pode ser intermitente: race condition, cache, listener `onSnapshot` desatualizado, env var faltando.

### 2. LER O ERRO INTEIRO

```
□ Ler stack trace COMPLETO (não só a primeira linha)
□ Identificar arquivo + linha exatos
□ Copiar o erro para referência
```

Perguntas:
- Qual o tipo? (panic, 4xx/5xx, validation, `permission-denied`...)
- Onde originou? (qual pacote, qual função)
- O que estava tentando fazer quando falhou?

### 3. ISOLAR

```
□ Binary search: comente metade do código
□ Funciona? → problema está na metade comentada
□ Não funciona? → problema está na metade restante
□ Repetir até a linha exata
```

Técnicas:
- `log.Printf`/`console.log` estratégicos
- Checar valores de variáveis no ponto de falha
- Testar com dados hardcoded para isolar input vs lógica
- Para Firestore: abrir Emulator UI em `http://localhost:4000` e ver se a operação esperada aparece

### 4. ROOT CAUSE — 5 Whys

```
Pergunta: "Por que isso aconteceu?"
Resposta: [X]

Pergunta: "Por que [X]?"
... até chegar na causa raiz (~5 níveis)
```

Exemplo real do projeto:

```
Why "login não funciona"? → SPA caiu em Firebase real, não emulator
Why caiu em real? → VITE_USE_FIREBASE_EMULATOR não estava true em runtime
Why não estava true? → override em .env.local foi ignorado
Why ignorado? → .env.development tem precedência maior que .env.local no Vite
Why? → ordem documentada do Vite: .env → .env.local → .env.[mode] → .env.[mode].local
→ ROOT CAUSE: arquivo errado. Mover override para .env.development.local (AD-009).
```

### 5. CONSERTAR A CAUSA RAIZ

```
□ Consertar a CAUSA, não o sintoma
□ Mudança mínima necessária
□ NÃO "melhorar" o código junto com o fix
```

**ERRADO:** "Vou aproveitar para refatorar essa função"
**CERTO:** "Vou APENAS consertar o bug; refactor vira spec separado"

### 6. VERIFICAR

```
□ Erro original parou de acontecer?
□ Edge cases relacionados testados?
□ Outros fluxos ainda funcionam? (smoke test)
□ Tests passam? (`go test ./...` + `npm run check && npm run build`)
```

---

## Anti-patterns

### ❌ Trial-and-error

> "Deixa eu tentar isso..."
> "Talvez se eu mudar pra..."
> "Vamos ver se funciona agora..."

**→ STOP. Voltar para o passo 1.**

### ❌ Consertar sem entender

> "Não sei por que, mas funcionou"

**→ STOP. O mesmo bug vai voltar.**

### ❌ Mudar várias coisas ao mesmo tempo

> "Mudei A, B e C e agora funciona"

**→ Qual delas consertou? Desfazer e testar uma por vez.**

### ❌ Ignorar stack trace

> "Deu erro" (sem dizer qual)

**→ LER. A resposta normalmente está lá.**

### ❌ Bypassar safety checks como atalho

> `--no-verify`, `git push --force`, deletar arquivo "desconhecido" sem investigar

**→ Investigar o root cause; safety checks existem por motivo.**

---

## Debug por categoria de erro

### Backend Go + Chi

| Erro | Causa comum | Onde olhar |
|------|-------------|------------|
| 401 em rota privada | Token expirado ou rota fora de `/api/v1` (sem `authmw.Authenticator`) | `cmd/server/main.go` (registro de rotas) |
| 403 em ação aparentemente válida | Service checa role antes de I/O — pode estar lendo role errado | `service.go` da feature; ver [backend-go.md §5](../../conventions/backend-go.md) |
| `cannot find module github.com/jassg-to/...` | Path do módulo errado (provável `\` em vez de `/`) | `go.mod` + import — slash entre `evinha` e `backend` ([backend-go.md §2](../../conventions/backend-go.md)) |
| Erro de CORS no browser | Origin não bate em `FRONTEND_ORIGINS` ou preview prefix | `corsMiddleware` em `cmd/server/main.go`; checar `.env` do backend |
| Panic `nil pointer` em service | Firestore client é `nil` mas o método tentou I/O antes da checagem de role | Mover `if role := ...` para o topo da função |
| Audit órfão (mutação aconteceu, audit não) | Duas escritas independentes em vez de batch/transaction | Refatorar para `WriteBatch` ou `RunTransaction` ([backend-go.md §6](../../conventions/backend-go.md)) |

### Firestore / Firebase Admin

| Erro | Causa comum | Onde olhar |
|------|-------------|------------|
| Writes saem pra prod no dev local | `FIRESTORE_EMULATOR_HOST` / `FIREBASE_AUTH_EMULATOR_HOST` não no env do processo | Rodar via `just api`, ou exportar manualmente ([firebase.md §2](../../conventions/firebase.md)) |
| `permission-denied` no `onSnapshot` do SPA | Security rules deny-all (default) | Rodar `firebase deploy --only firestore:rules` ([firebase.md §5](../../conventions/firebase.md)) |
| `auth/configuration-not-found` | Provider Google não habilitado no Firebase Console | [.claude/procedures/FIREBASE_AUTH_SETUP.md](../../procedures/FIREBASE_AUTH_SETUP.md) |
| `auth/unauthorized-domain` | Custom domain não cadastrado em Authorized domains | Mesmo runbook acima |
| `Error: Could not spawn 'java -version'` ao subir emulator | Java não no PATH; emulator Firestore exige JDK 17+ | `mise install` ([tooling.md §1](../../conventions/tooling.md)) |

### Frontend SvelteKit

| Erro | Causa comum | Onde olhar |
|------|-------------|------------|
| `Cannot call goto on the server` em `vite build` | `goto()` dentro de `$:` sem `if (browser)` | Adicionar guard ([frontend-svelte.md §3](../../conventions/frontend-svelte.md)) |
| Login redireciona para `/login` em loop | Logout fora de ordem: `signOut` antes de `unsubscribeUserDoc` → snapshot dispara com doc null | Inverter ordem ([frontend-svelte.md §4](../../conventions/frontend-svelte.md)) |
| "Login não funciona" — cai em Firebase real | Override em `.env.local` em vez de `.env.development.local` | Mover para `.env.development.local` ([tooling.md §3](../../conventions/tooling.md)) |
| Usuário preso em `/espera` após admin liberar acesso | Guard reativo unidirecional | Adicionar contraparte que tira o usuário quando `hasRoles` virar true |
| `prettier --check` flagga 100+ arquivos | `.prettierignore` faltando | Criar com `build/`, `.svelte-kit/`, etc ([tooling.md §4](../../conventions/tooling.md)) |
| `svelte-check` reclama de tipo que existe no backend | `src/lib/types.ts` desatualizado em relação a `types.go` | Sincronizar manualmente |

### Deploy / Cloud Run / CI

| Erro | Causa comum | Onde olhar |
|------|-------------|------------|
| `firebase deploy` falha com 403 no CI | SA de deploy sem `firebase.admin`/`firebasehosting.admin` (a SA única `evinha-deploy@` precisa da união dos papéis) | Confirmar papéis da SA ([git-workflow.md §3](../../conventions/git-workflow.md)) |
| Preview channel não carrega | URL pattern `{siteId}--{channelId}-{hash}.web.app` — `CORS_PREVIEW_PREFIX` deve ter `https://test-evinha--` (siteId real) | `cmd/server/main.go` + var do env `test` |
| Push em `test` não deploya | `deploy.yaml` (via `test.yaml`) precisa de validation passando antes do deploy job | `.github/workflows/test.yaml` + `deploy.yaml` |

---

## Comandos úteis

### Backend

```bash
cd backend
go vet ./...                       # static checks
go test ./...                      # tests
go test -run TestX -v ./...        # filtro + verbose
go run ./cmd/server                # local (lembrar das vars de emulator!)
just api                           # local com vars injetadas
```

### Frontend

```bash
cd frontend
npm run check                      # svelte-check (tipos)
npm run build                      # erros de build (portável: PowerShell e bash; `| head` não existe em PowerShell)
npm run lint                       # prettier + eslint
npm run test                       # vitest
```

### Firestore emulator UI

`http://localhost:4000` — se a operação esperada não aparecer, o backend está falando com prod (env var de emulator não setada).

### Logs Cloud Run

```bash
gcloud run services logs read evinha-api --project test-evinha --limit 100
gcloud run revisions list --service evinha-api --project test-evinha
```

---

## Quando escalar

**Depois de 2 tentativas falhas** (regra do *Anti-Loop Protocol*):

```
🛑 PARAR

📋 Documentar:
- O que está acontecendo (erro exato)
- O que já tentei (tentativa 1, 2)
- Onde isolei o problema
- Hipótese de causa raiz

❓ Perguntar ao user:
- "Erro X está acontecendo em Y"
- "Já tentei A e B, ambos falharam"
- "Acredito que a causa é Z"
- "Opções: [1] tentar W, [2] investigar mais, [3] abordagem diferente"
```

---

**Filosofia:** "Debugging não é adivinhação. É investigação sistemática."
