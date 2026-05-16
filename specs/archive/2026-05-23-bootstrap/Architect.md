# Architect: Bootstrap do Sistema e-vinha

> Phase 2 — Design decisions. Approved before coding begins.
> Implementation checklist is in tasks.md.
>
> **Reconciliado pós-implementação em 2026-05-23** com base no [EvalReport.md](EvalReport.md). Seções marcadas com 🔧 sofreram revisão inline para refletir o código entregue; o motivo de cada divergência está em [Post-Implementation Amendments](#post-implementation-amendments) no final do documento.

## Approach

Projeto greenfield. Sem código existente — todos os padrões são estabelecidos aqui e valem como referência para os módulos futuros. **As convenções estáveis cross-feature (CORS hand-rolled, testes sem emulator, guards reativos, escritas atômicas com auditoria, sem SSR) estão consolidadas em [CLAUDE.md](../../CLAUDE.md).** Este Architect.md descreve apenas o que é específico do bootstrap.

**Monorepo layout:**
```
e-vinha/
├── backend/          Go + Chi API
├── frontend/         SvelteKit SPA (adapter-static, ssr=false)
├── firebase.json
├── .firebaserc
├── firestore.rules
├── firestore.indexes.json
├── .gitignore
└── .github/workflows/
```

**Backend (Go + Chi):** API REST stateless. O Firebase Admin SDK verifica tokens server-side e escreve no Firestore via Admin SDK (bypassa Security Rules). Toda lógica de negócio vive no pacote `internal/admin/service.go`. Handlers são finos — apenas parse/serialize + chamar o service. Middleware de auth injeta o UID verificado no `context.Context`; handlers nunca lidam com JWT diretamente.

**Frontend (SvelteKit SPA):** `adapter-static` com `fallback: 'index.html'` (SPA shell). SSR é desabilitado implicitamente pelo adapter — não precisa de `export const ssr = false` global no `svelte.config.js`. Ver CLAUDE.md "sem SSR" para razões e CLAUDE.md "Guards reativos — bidirecionais e build-safe" para o motivo pelo qual `if (browser)` ainda é obrigatório nos `$:` apesar de não termos SSR runtime. O Firebase JS SDK gerencia auth no cliente. Dois stores reativos: `auth` (estado do Firebase Auth) e `userDoc` (listener `onSnapshot` em `users/{uid}`). O layout `(app)/+layout.svelte` é a única barreira de guarda — faz o roteamento reativo baseado no estado combinado dos dois stores. Rotas específicas (admin, módulos) têm seus próprios layouts secundários de guarda.

**Por que layouts secundários em vez de um único guard:** SvelteKit não tem middleware de rota nativo. Layouts aninhados são o padrão idiomático — cada nível de guarda vive onde faz sentido e não mistura preocupações (auth global vs. role específico).

**Firestore como única fonte de verdade:** O SPA nunca lê de outros documentos Firestore além de `users/{uid}` (via listener). Todos os outros dados (lista de usuários, auditoria) chegam via API Go.

**ADC em produção (Cloud Run):** A API Go usa Application Default Credentials no Cloud Run — sem arquivo de chave, sem secret de service account no runtime. A service account do Cloud Run recebe IAM para Firestore + Firebase Auth Admin. Em desenvolvimento local, `GOOGLE_APPLICATION_CREDENTIALS` aponta para um arquivo de chave baixado.

---

## Modelo de Permissões

O sistema usa um único campo `role` com três níveis hierárquicos, em vez de flags booleanos separados:

| `role`        | Pode acessar painel admin | Pode atribuir papéis de módulo | Pode alterar `role` de outros |
|---------------|--------------------------|-------------------------------|-------------------------------|
| `"trabalhador"` | Não                      | Não                           | Não                           |
| `"delegador"`   | Sim (restrições de escopo) | Sim (apenas módulos próprios) | Não                           |
| `"admin"`       | Sim (completo)            | Sim (qualquer módulo)         | Sim (exceto rebaixar o último admin) |

**Regra de escopo do delegador:** Um delegador só pode atribuir a outros usuários módulos que ele próprio possui em `roles`. Por exemplo, se o delegador tem `roles.almoco = "membro"`, pode conceder `roles.almoco` a outros, mas não `roles.atendimento`.

**Proteção do último admin:** `PATCH /api/v1/users/{uid}/role` usa `RunTransaction` para verificar atomicamente se existe outro admin antes de rebaixar. Se o alvo for o único admin, a API rejeita com HTTP 409.

---

## Auth Context Propagation (🔧 pós-implementação)

O Architect.md original especificava `callerRole` e `callerRoles` como parâmetros do service, mas não dizia de onde vinham. O coder introduziu um middleware Chi `InjectCallerInfo(svc)` em `internal/admin/handler.go` que executa **depois** do auth middleware e **antes** de cada handler que exige papel: lê `uid` do contexto, busca `users/{uid}` via `Service.getUserDoc` (helper privado), injeta `callerRole` e `callerRoles` em chaves de contexto privadas (`ctxKey`). Os handlers extraem via `roleFromCtx`/`rolesFromCtx` e passam ao service como parâmetros — preservando a regra "service nunca lê do contexto". Falhas do `getUserDoc` são silenciosamente swallowed (caller fica com role vazio → 403 fail-closed no service). O `POST /auth/sync` fica fora desse grupo porque o doc ainda pode não existir. Detalhes em [Amendment A2](#a2-injectcallerinfo-middleware--service-getuserdoc-helper).

---

## API Contract

| Method | Route | Auth | Request body | Response | Notas |
|--------|-------|------|-------------|----------|-------|
| POST | `/api/v1/auth/sync` | Firebase token (qualquer usuário autenticado) | — | `UserDoc` | Cria ou atualiza `users/{uid}`; bootstrap do primeiro admin |
| GET | `/api/v1/users` | `role:"admin"` OU `role:"delegador"` | — | `[]UserDoc` | Delegador vê todos mas só opera no próprio escopo |
| PATCH | `/api/v1/users/{uid}/roles` | `role:"admin"` OU `role:"delegador"` | `RolesPayload` | `UserDoc` | Delegador limitado ao escopo de `roles` próprio; 403 para outros |
| PATCH | `/api/v1/users/{uid}/role` | `role:"admin"` | `RolePayload` | `UserDoc` | Altera nível de permissão; RunTransaction protege último admin |
| GET | `/api/v1/audit` | `role:"admin"` | query: `?actorUid=` / `?targetUid=` | `[]AuditEntry` | |

**Tipos Go:**

```go
// UserDoc — representação do documento users/{uid}
type UserDoc struct {
    UID         string            `json:"uid"`
    DisplayName string            `json:"displayName"`
    Email       string            `json:"email"`
    PhotoURL    string            `json:"photoURL"`
    Role        string            `json:"role"`        // "trabalhador" | "delegador" | "admin"
    Roles       map[string]string `json:"roles"`       // {"almoco":"membro"} ou vazio
    CreatedAt   time.Time         `json:"createdAt"`
    LastLoginAt time.Time         `json:"lastLoginAt"`
}

// RolesPayload — json.RawMessage distingue chave ausente (no-op) de null explícito (remover).
// Ver CLAUDE.md "Payloads PATCH com semântica de null".
type RolesPayload struct {
    Almoco      json.RawMessage `json:"almoco"`      // "membro" | null | absent
    Atendimento json.RawMessage `json:"atendimento"` // "membro" | "atendente" | null | absent
}

// RolePayload — atribui nível de permissão ao usuário
type RolePayload struct {
    Role string `json:"role"` // "trabalhador" | "delegador" | "admin"
}

// AuditEntry — documento na coleção audit/{autoId}
type AuditEntry struct {
    ID        string    `json:"id"`
    ActorUID  string    `json:"actorUid"`
    TargetUID string    `json:"targetUid"`
    Action    string    `json:"action"`    // ex.: "roles.almoco: null → membro"
    Timestamp time.Time `json:"timestamp"`
}
```

---

## Estrutura de Pacotes — Backend

**Módulo Go:** `github.com/jassg-to/evinha/backend`

```
backend/
├── cmd/server/main.go                     entrypoint: init, rotas Chi, CORS, listen $PORT
├── internal/
│   ├── config/config.go                   lê env vars; falha rápido se faltam obrigatórias
│   ├── firebase/client.go                 init Firebase Admin SDK (Auth + Firestore); detecta emuladores via env
│   ├── middleware/auth.go                 verifica token Firebase ID; injeta uid em context.Context
│   └── admin/
│       ├── types.go                       UserDoc, RolesPayload, RolePayload, AuditEntry
│       ├── service.go                     SyncUser, ListUsers, PatchRoles, PatchRole, GetAudit, writeAudit
│       └── handler.go                     5 handlers Chi + middleware InjectCallerInfo (🔧 ver Amendment A2)
├── internal/almoco/handler.go             Router stub: todas as rotas retornam 501
├── internal/atendimento/handler.go        Router stub: todas as rotas retornam 501
├── Dockerfile                             multi-stage; gcr.io/distroless/static para o binário final
└── .env.example                           documentação de todas as env vars, incluindo emuladores
```

**Env vars (backend):** 🔧 *Atualizado: `CORS_DEV_SUFFIX` foi substituído por `CORS_PREVIEW_PREFIX` durante a implementação — ver [Amendment A1](#a1-cors_dev_suffix--cors_preview_prefix-prefixsuffix-matcher).*
```
FIREBASE_PROJECT_ID=evinha-dev               # dev local e projeto dev; CI injeta evinha-6fc89 para prod
FRONTEND_ORIGINS=http://localhost:5173       # dev local; CI injeta domínio correto por ambiente
CORS_PREVIEW_PREFIX=https://evinha-dev--     # dev local e deploy-dev; ausente em prod (sem preview check)
PORT=8081                                    # opcional; default 8081 evita conflito com Firestore emulator (8080); Cloud Run define automaticamente

# Emuladores Firebase — dev local apenas (Firebase Admin SDK detecta automaticamente)
FIRESTORE_EMULATOR_HOST=localhost:8080
FIREBASE_AUTH_EMULATOR_HOST=localhost:9099

# Produção/staging (Cloud Run usa ADC; dev local usa arquivo de chave)
GOOGLE_APPLICATION_CREDENTIALS=/path/to/key.json
```

**CORS — middleware hand-rolled (decisão arquitetural permanente):** 🔧 O middleware CORS é a função `corsMiddleware` em `cmd/server/main.go`, **não uma biblioteca**. Ver CLAUDE.md "CORS — hand-rolled" para a justificativa (~30 linhas auditáveis, zero dependência, prefix+suffix anchor mais fácil de expressar à mão que via regex em libs prontas). Extrai o header `Origin` e o reflete em `Access-Control-Allow-Origin` apenas se corresponder a um padrão permitido. Nunca usa `*`.

```
origem permitida se:
  origin está em FRONTEND_ORIGINS (lista separada por vírgula)
  OR (CORS_PREVIEW_PREFIX != ""
      && strings.HasPrefix(origin, CORS_PREVIEW_PREFIX)
      && strings.HasSuffix(origin, ".web.app"))
```

`CORS_PREVIEW_PREFIX` é lido do config (env var opcional; string vazia desabilita o check). Em desenvolvimento local e no deploy-dev, `CORS_PREVIEW_PREFIX=https://evinha-dev--` cobre todos os preview channels do Firebase Hosting — o formato real das URLs é `{siteId}--{channelId}-{hash}.web.app` (ex.: `https://evinha-dev--pr-1-dg913n9j.web.app`), portanto **o prefix vem primeiro com `https://` e termina em `--`**. Ambas as âncoras (prefix + `.web.app`) são necessárias: prefix sozinho aceitaria `https://evinha-dev--mal.evil.com`; `.web.app` sozinho aceitaria qualquer site Firebase no mundo. No deploy-prod, `CORS_PREVIEW_PREFIX` está ausente — o preview check não executa e apenas `evinha.jassg.ca` é permitido. O mesmo binário Go serve dev e prod corretamente.

**Headers obrigatórios na resposta CORS** (quando a origem é aceita): `Access-Control-Allow-Origin` (reflete), `Access-Control-Allow-Credentials: true`, `Access-Control-Allow-Methods: GET, POST, PATCH, DELETE, OPTIONS`, `Access-Control-Allow-Headers: Authorization, Content-Type`, `Vary: Origin`, e **`Access-Control-Max-Age: 3600`** (cacheia preflight no navegador, evita OPTIONS antes de cada request).

---

## Estrutura de Rotas — Frontend

```
frontend/src/
├── app.html
├── app.d.ts
├── lib/
│   ├── firebase.ts              init Firebase JS SDK; exporta app, auth, db
│   ├── api.ts                   fetch wrapper: injeta token (com refresh <5min); trata 401
│   └── stores/
│       ├── auth.ts              store reativo: Firebase onAuthStateChanged + token refresh
│       └── userDoc.ts           store reativo: onSnapshot em users/{uid}; exporta unsubscribe
└── routes/
    ├── +layout.svelte           root: inicializa Firebase; nenhuma lógica de guarda
    ├── login/
    │   └── +page.svelte         botão "Entrar com Google"; redireciona para ?redirect após auth
    └── (app)/
        ├── +layout.svelte       guarda central: não-autenticado→login; trabalhador-sem-roles→espera; com-acesso→passa
        ├── +page.svelte         nav hub: cards condicionais por roles + link admin para admin/delegador + botão Sair
        ├── espera/
        │   └── +page.svelte     nome + data cadastro + tempo decorrido + botão atualizar
        ├── admin/
        │   ├── +layout.svelte   guarda: role !== "admin" && role !== "delegador" → hub
        │   ├── +page.svelte     tabela de usuários + filtro pendentes + controles de módulo + controles de nível (admin only)
        │   └── auditoria/
        │       └── +page.svelte lista de auditoria filtrada por actorUid ou targetUid
        ├── almoco/
        │   ├── +layout.svelte   guarda: roles.almoco required → hub
        │   └── +page.svelte     stub mínimo
        └── atendimento/
            ├── +layout.svelte   guarda: roles.atendimento required → hub
            └── +page.svelte     stub mínimo
```

**Env vars (frontend):**
```
VITE_FIREBASE_API_KEY=
VITE_FIREBASE_AUTH_DOMAIN=
VITE_FIREBASE_PROJECT_ID=
VITE_FIREBASE_STORAGE_BUCKET=
VITE_FIREBASE_MESSAGING_SENDER_ID=
VITE_FIREBASE_APP_ID=
VITE_API_BASE_URL=http://localhost:8081   # dev local; staging: URL do Cloud Run
VITE_USE_FIREBASE_EMULATOR=true           # dev local; staging/prod: false
```

---

## Desenvolvimento Local

**Pré-requisito de runtime (🔧 adicionado pós-implementação — ver [Amendment A4](#a4-misetoml--jdk-21-pr-requisito-do-emulator-firestore)):** o emulator de Firestore é um JAR e exige **JDK 17+** no PATH. O projeto padroniza Temurin 21 via [mise](https://mise.jdx.dev) — `mise.toml` na raiz declara `java = "temurin-21.0.11+10.0.LTS"`. Rodar `mise install` antes do primeiro `firebase emulators:start`. Sem JDK, o Firestore emulator falha com `Could not spawn 'java -version'`; o emulator de Auth não precisa de Java.

**Stack de emuladores:** Firebase Local Emulator Suite emula Auth (porta 9099) e Firestore (porta 8080). O desenvolvedor nunca precisa de conta Google real para trabalhar localmente — o emulator de Auth fornece uma UI simples para criar e autenticar usuários de teste.

**Workflow local (3 terminais):**
```bash
# Terminal 1 — emuladores Firebase
firebase emulators:start

# Terminal 2 — API Go (porta 8081 para não conflitar com Firestore emulator na 8080)
cd backend
# .env carregado por godotenv no main.go:
#   FIREBASE_PROJECT_ID=evinha-dev
#   FIRESTORE_EMULATOR_HOST=localhost:8080
#   FIREBASE_AUTH_EMULATOR_HOST=localhost:9099
#   FRONTEND_ORIGINS=http://localhost:5173
#   PORT=8081
go run ./cmd/server

# Terminal 3 — SvelteKit dev server
cd frontend
# .env.local:
#   VITE_USE_FIREBASE_EMULATOR=true
#   VITE_API_BASE_URL=http://localhost:8081
#   VITE_FIREBASE_PROJECT_ID=evinha-dev  (+ demais VITE_FIREBASE_*)
npm run dev
```

**`firebase.json` inclui configuração dos emuladores:**
```json
"emulators": {
  "auth": { "port": 9099 },
  "firestore": { "port": 8080 },
  "ui": { "enabled": true, "port": 4000 }
}
```

**Como o emulator de Auth trata o login Google:**  
Com `connectAuthEmulator` ativo no cliente, `signInWithPopup` abre a UI do emulator em vez do fluxo OAuth real. O desenvolvedor cria um usuário de teste diretamente no emulator (sem conta Google). O primeiro usuário criado aciona o bootstrap e recebe `role: "admin"` — idêntico ao comportamento de produção.

**`firebase/client.go` e emuladores:**  
O Firebase Admin SDK detecta `FIRESTORE_EMULATOR_HOST` e `FIREBASE_AUTH_EMULATOR_HOST` automaticamente via env vars — sem código condicional no cliente Go. Basta setar as vars no `.env` de dev.

**`firebase.ts` e emuladores:**  
`VITE_USE_FIREBASE_EMULATOR=true` faz o `firebase.ts` chamar `connectAuthEmulator(auth, 'http://localhost:9099')` e `connectFirestoreEmulator(db, 'localhost', 8080)`. Em staging/prod a var é `false` e as funções não são chamadas.

**`justfile` na raiz** (cross-platform — Windows via `winget install Casey.Just`, Mac/Linux via brew/cargo). 🔧 *Pós-implementação, a recipe `api` injeta as env vars dos emuladores no processo (sem isso o Admin SDK escreve em prod) e a recipe `all` orquestra os três via `concurrently` — ver [Amendment A5](#a5-justfile-recipes-api-e-all):*
```just
set windows-shell := ["pwsh.exe", "-NoLogo", "-NoProfile", "-Command"]

emulators:
    firebase emulators:start

api:
    $env:FIRESTORE_EMULATOR_HOST='localhost:8080'; $env:FIREBASE_AUTH_EMULATOR_HOST='localhost:9099'; cd backend; go run ./cmd/server

dev:
    cd frontend && npm run dev

all:
    npm --prefix frontend exec -- concurrently --names "emu,api,dev" --prefix-colors "magenta,cyan,green" --kill-others-on-fail "just emulators" "just api" "just dev"
```

---

## Firestore Collections e Indexes

**Coleções:**
- `users/{uid}` — estrutura conforme `UserDoc` acima
- `audit/{autoId}` — estrutura conforme `AuditEntry` acima

**Indexes compostos necessários** (em `firestore.indexes.json`):
- `audit`: `(actorUid ASC, timestamp DESC)` — para filtro por actor
- `audit`: `(targetUid ASC, timestamp DESC)` — para filtro por alvo

---

## Firestore Security Rules

```
rules_version = '2';
service cloud.firestore {
  match /databases/{database}/documents {

    // Usuário pode ler o próprio documento (necessário para onSnapshot no SPA)
    match /users/{uid} {
      allow read: if request.auth != null && request.auth.uid == uid;
      allow write: if false;
    }

    // Auditoria: somente backend (Admin SDK bypassa rules)
    match /audit/{docId} {
      allow read, write: if false;
    }

    // Negar tudo mais
    match /{document=**} {
      allow read, write: if false;
    }
  }
}
```

---

## Lógica de Guarda no Frontend

O `(app)/+layout.svelte` combina os dois stores em um derived store e decide a rota:

```
se auth.user == null → /login?redirect=<rota atual>
se userDoc.role == "trabalhador" && userDoc.roles == {} → /espera
caso contrário → renderiza slot (conteúdo da rota)
```

O layout reage a mudanças — quando o `onSnapshot` detecta que `roles` ou `role` foi atualizado, o derived store muda e o SvelteKit navega automaticamente sem reload.

Layouts secundários fazem guarda adicional simples:
```
se userDoc.role !== "admin" && userDoc.role !== "delegador" → goto('/') para admin
se !userDoc.roles?.almoco → goto('/') para almoco
se !userDoc.roles?.atendimento → goto('/') para atendimento
```

**Logout (nav hub):**  
O botão "Sair" no nav hub chama `logout()`, que deve executar na ordem exata:
1. `unsubscribeUserDoc()` — cancela o listener antes de qualquer outro passo
2. `signOut()` — invalida a sessão Firebase
3. Limpar estado local dos stores
4. `goto('/login')`

A inversão de ordem (signOut antes de unsubscribe) pode disparar o listener com documento null/deleted.

---

## CI/CD

🔧 **Atualizado pós-implementação:** o `deploy.yaml` único do plano original foi dividido em **`dev.yaml`** (push em `dev` → deploya em `evinha-dev`) e **`prod.yaml`** (push em `main` → deploya em `evinha-6fc89`). Cada branch passa a ser dona do seu environment. Cada deploy job autentica **duas vezes** (Cloud Run SA para build/deploy do container; Firebase SA para `firebase deploy`). Ver [Amendment A3](#a3-deployyml-dividido-em-devyml--prodyml-cada-branch-dona-do-environment).

**`preview.yaml`** — dispara em `pull_request: [opened, synchronize, reopened, closed]`

```
jobs:
  build (skip if closed):
    - setup Node
    - build SvelteKit com --mode development (VITE_API_BASE_URL baked via .env.development)
    - upload artefato de build
    - (sem build Go aqui — backend não é deployado por PR)

  preview (skip if closed, needs: build):
    - download artefato de build
    - firebase deploy --only firestore:rules,firestore:indexes --project evinha-dev
      (usando FIREBASE_SERVICE_ACCOUNT_DEV)
    - firebase hosting:channel:deploy via firebaseextended/action-hosting-deploy@v0
    - projeto: evinha-dev
    - channelId: pr-${{ github.event.number }}
    - posta URL do preview como comentário na PR

  cleanup (only if closed):
    - firebase hosting:channel:delete pr-${{ github.event.number }} no projeto evinha-dev
```

**`dev.yaml`** — dispara em `push: branches: [dev]`

```
jobs:
  backend (check):
    - go vet + go build + go test (Go 1.25)

  frontend (check):
    - npm ci + lint (prettier + eslint) + svelte-check + npm test

  deploy (needs: [backend, frontend]):
    - autenticar Cloud Run SA com GCP_SA_KEY_DEV (run.admin + artifactregistry.writer + iam.serviceAccountUser)
    - docker build + push para northamerica-northeast2-docker.pkg.dev/evinha-dev/evinha/api
    - gcloud run deploy evinha-api no projeto evinha-dev, região northamerica-northeast2
    - set-env-vars: FIREBASE_PROJECT_ID=evinha-dev, FRONTEND_ORIGINS=https://devinha.jassg.ca,
                    CORS_PREVIEW_PREFIX=https://evinha-dev--
    - **re-autenticar como Firebase SA** com FIREBASE_SERVICE_ACCOUNT_DEV (firebase.admin)
    - firebase deploy --only firestore:rules,firestore:indexes --project evinha-dev
    - npm ci + npx vite build --mode development com 6 vars DEV_VITE_FIREBASE_* injetadas
    - FirebaseExtended/action-hosting-deploy@v0 → projeto evinha-dev, channelId: live
```

**`prod.yaml`** — dispara em `push: branches: [main]`

```
jobs:
  check:
    - go vet + go build (Go 1.25)
    - npm ci + svelte-check
    (sem go test, lint ou npm test — esses gates rodam no dev.yaml antes do merge pra main)

  deploy (needs: check):
    - autenticar Cloud Run SA com GCP_SA_KEY_PROD
    - docker build + push para northamerica-northeast2-docker.pkg.dev/evinha-6fc89/evinha/api
    - gcloud run deploy evinha-api no projeto evinha-6fc89, região northamerica-northeast2
    - set-env-vars: FIREBASE_PROJECT_ID=evinha-6fc89, FRONTEND_ORIGINS=https://evinha.jassg.ca
      (sem CORS_PREVIEW_PREFIX — preview check desabilitado em prod)
    - **re-autenticar como Firebase SA** com FIREBASE_SERVICE_ACCOUNT_PROD
    - firebase deploy --only firestore:rules,firestore:indexes --project evinha-6fc89
    - npm ci + npm run build (mode=production default) com 6 vars PROD_VITE_FIREBASE_* injetadas
    - FirebaseExtended/action-hosting-deploy@v0 → projeto evinha-6fc89, channelId: live
```

**Por que dupla autenticação:** a Cloud Run SA (`evinha-cicd@`) não tem `serviceusage.services.use` no projeto Firebase, então `firebase deploy` falha 403 se o job inteiro rodar com essa credencial. Re-autenticar como `evinha-hosting@` (Firebase SA com `firebase.admin`) resolve. Documentado em CLAUDE.md "CI/CD — invariantes".

**Região:** `northamerica-northeast2` (Montreal) — mais próximo do JASSG (Toronto).

**GitHub Secrets necessários:**
- `GCP_SA_KEY_DEV` / `GCP_SA_KEY_PROD` — Cloud Run SA (`evinha-cicd@`) com `roles/run.admin`, `roles/artifactregistry.writer`, `roles/iam.serviceAccountUser`
- `FIREBASE_SERVICE_ACCOUNT_DEV` / `FIREBASE_SERVICE_ACCOUNT_PROD` — Firebase SA (`evinha-hosting@`) com `roles/firebase.admin`, `roles/firebasehosting.admin`, `roles/iam.serviceAccountTokenCreator`
- `DEV_VITE_FIREBASE_*` / `PROD_VITE_FIREBASE_*` — 6 vars cada (API_KEY, AUTH_DOMAIN, PROJECT_ID, STORAGE_BUCKET, MESSAGING_SENDER_ID, APP_ID)

**Pré-requisito de bootstrap (one-time):** 🔧 *Lista expandida pós-implementação* — antes do primeiro push para `dev`/`main`:
- Criar repositórios Artifact Registry (`evinha`) e service accounts em ambos os projetos GCP
- Habilitar Cloud Firestore API + criar database `(default)` em `northamerica-northeast2` (região permanente)
- Habilitar Identity Platform via console Firebase: Authentication → Get started → Google provider + Authorized domains (`devinha.jassg.ca`, `evinha.jassg.ca`)

Checklist completo de comandos no header de [`.github/workflows/prod.yaml`](../../.github/workflows/prod.yaml).

---

## Dependencies Between Steps

- Step 5 (almoco stub) depende de Step 4 (go.mod)
- Step 6 (atendimento stub) depende de Step 4 (go.mod)
- Step 7 (main.go) depende de Steps 4, 5 e 6 (go.mod + stubs já existentes para importar) e também de Steps 12, 13 e 14 (`internal/admin` deve existir como pacote compilável antes que main.go o importe)
- Step 10 (firebase/client.go) depende de Step 4 (go.mod com dependências declaradas)
- Step 11 (middleware/auth.go) depende de Step 10 (cliente Firebase inicializado)
- Step 12 (admin/types.go) depende de Step 4
- Step 13 (admin/service.go) depende de Steps 10 e 12
- Step 14 (admin/handler.go) depende de Steps 11, 12 e 13
- Steps 15, 16 e 16b (testes backend) dependem de Steps 11, 13 e 14 respectivamente
- Step 17b (types.ts) depende de Step 17 (scaffold)
- Steps 18-21 (lib frontend) dependem de Steps 17 e 17b
- Steps 22-33 (rotas) dependem de Steps 18-21
- Step 35b (api.test.ts) depende de Steps 19 e 21
- Step 36 (preview.yaml) depende de Step 17 (scaffold frontend) e Step 1 (firebase.json/.firebaserc)
- Step 37 (deploy.yaml) depende de Steps 4 e 17

---

## Parallelisation Opportunities

- **Steps 1-3** (Firebase config) || **Steps 4-6** (go.mod + stubs) || **Step 17** (frontend scaffold) — totalmente independentes entre si
- **Steps 5 e 6** (stubs almoco e atendimento) — independentes entre si após Step 4
- **Steps 8 e 9** (config.go e Dockerfile) — independentes entre si após Step 7
- **Steps 15, 16 e 16b** (testes backend) — independentes entre si após Steps 11, 13, 14
- **Steps 18 e 19** (firebase.ts e auth.ts) — independentes entre si após Steps 17 e 17b
- **Steps 34, 35 e 35b** (testes frontend) — independentes entre si após Steps 19 e 21
- **Steps 36 e 37** (workflows CI/CD) — independentes entre si

**File locks (NÃO paralelizar):**
- Nenhum par de steps toca o mesmo arquivo — cada step cria ou modifica exatamente um arquivo.

---

## Risks & Open Questions

- **CORS dinâmico no dev:** 🔧 *Atualizado pós-implementação.* A API reflete `Origin` apenas se ele estiver em `FRONTEND_ORIGINS` **ou** se satisfizer `strings.HasPrefix(origin, CORS_PREVIEW_PREFIX) && strings.HasSuffix(origin, ".web.app")`. O formato real de URLs de preview channel do Firebase Hosting é `{siteId}--{channelId}-{hash}.web.app` (ex.: `evinha-dev--pr-1-dg913n9j.web.app`), portanto o prefix começa com `https://` e termina em `--`. Ambas as âncoras são obrigatórias: prefix isolado aceitaria `https://evinha-dev--mal.evil.com`; `.web.app` isolado aceitaria qualquer site Firebase. Em prod `CORS_PREVIEW_PREFIX` está ausente — apenas `evinha.jassg.ca` é aceito.
- **CORS hand-rolled vs biblioteca:** A decisão de manter o middleware sem `github.com/go-chi/cors` é permanente (registrada em CLAUDE.md). O caso de uso é simples e o prefix+suffix-match dos preview channels é mais fácil de expressar à mão do que via regex sobre input de origin.
- **`VITE_API_BASE_URL` no primeiro deploy:** `frontend/.env.development` é commitado no repositório com um placeholder. Procedimento de bootstrap (one-time): executar o primeiro `gcloud run deploy` manualmente → copiar a URL gerada → atualizar `frontend/.env.development` com a URL real → commitar → deploys subsequentes de CI usam a URL do arquivo. Mitigação de longo prazo: domínio customizado no Cloud Run elimina o passo de atualização. **Documentar o procedimento no comentário de bootstrap do deploy.yaml.**
- **Race condition no bootstrap:** Coberta pela transação Firestore no service. O service usa `RunTransaction` e não uma operação de leitura + escrita separada.
- **Delegador scope check:** A lógica de verificar se o delegador possui o papel que está tentando atribuir vive inteiramente no `service.go`. O handler não repete essa lógica (não duplicar). O service faz o check antes de qualquer escrita. Usuários sem `role:"admin"` ou `role:"delegador"` recebem 403 imediatamente.
- **Proteção do último admin via transação:** `PatchRole` usa `RunTransaction` para verificar atomicamente a contagem de outros admins antes de rebaixar — evita a race condition onde dois admins se demovem simultaneamente.
- **Token refresh timing:** O `api.ts` verifica expiração antes de cada request. Se o token expirar durante uma chamada longa (improvável mas possível), a API retorna 401 e o SPA redireciona para login. Aceitável para o bootstrap.
- **`onSnapshot` e logout:** O unsubscribe do listener é chamado antes do `signOut()`. Ordem de operações no handler de logout: `unsubscribeUserDoc()` → `signOut()` → limpar estado → redirect.

---

## Architect Checklist

- [x] Approach estabelece padrões para módulos futuros (handlers finos, service para lógica, middleware para auth)
- [x] API contract definida antes de qualquer código
- [x] Nenhuma schema change — Firestore é schema-less; estruturas documentadas em types.go
- [x] Auth verificada em todo request (middleware obrigatório); UID nunca vem do body
- [x] Nenhum step modifica múltiplos arquivos não relacionados
- [x] Dependências e oportunidades de paralelização declaradas
- [x] Firestore Security Rules cobrem o caso do onSnapshot (leitura do próprio uid)
- [x] Logout cancela listener (unsubscribeUserDoc) antes de signOut — ordem documentada
- [x] Bootstrap first-admin usa transação atômica; primeiro usuário recebe `role:"admin"`
- [x] PatchRole usa RunTransaction para proteção do último admin (409)
- [x] Deploy prod ativo — pushes para main deployam em dev (`evinha-dev`) e prod (`evinha-6fc89`) de forma independente e em paralelo
- [x] Modelo de permissões de três níveis (trabalhador/delegador/admin) substitui flags isAdmin/isDelegador
- [x] Stubs de módulos criados antes de main.go (dependência de compilação resolvida)
- [x] Módulo Go `github.com/jassg-to/evinha/backend` (sem hífen) — consistente com nome do repositório
- [x] CORS hand-rolled (sem `github.com/go-chi/cors`) com `Access-Control-Max-Age: 3600` — decisão arquitetural permanente registrada em CLAUDE.md
- [x] `RolesPayload` usa `json.RawMessage` para distinguir chave ausente de null explícito — convenção registrada em CLAUDE.md
- [x] Sem SSR (apenas `adapter-static` + SPA shell) — decisão registrada em CLAUDE.md "sem SSR"

---

## Post-Implementation Amendments

> Registrado em 2026-05-23 após Phase 4b ([EvalReport.md](EvalReport.md)) e debug local da pipeline de dev.
> Cada amendment tem âncora `aN` referenciada inline acima.

### A1 — `CORS_DEV_SUFFIX` → `CORS_PREVIEW_PREFIX` (prefix+suffix matcher)

**Mudou:** o env var `CORS_DEV_SUFFIX` foi renomeado para `CORS_PREVIEW_PREFIX` e a regra mudou de `strings.HasSuffix(origin, "--evinha-dev.web.app")` para `strings.HasPrefix(origin, "https://evinha-dev--") && strings.HasSuffix(origin, ".web.app")`.

**Por quê:** o spec assumia formato `{channelId}--{siteId}.web.app`; o formato real do Firebase Hosting é `{siteId}--{channelId}-{hash}.web.app` (ex.: `https://evinha-dev--pr-1-dg913n9j.web.app`). O `{siteId}` vem primeiro, então um suffix sozinho não bate (`-hash` muda a cada deploy). Combinar prefix + `.web.app` ancora ambos os extremos e fecha as duas brechas óbvias (prefix sozinho → `evinha-dev--mal.evil.com`; suffix `.web.app` sozinho → qualquer site Firebase do mundo).

**Onde aparece no código:** `backend/internal/config/config.go:12,40`, `backend/cmd/server/main.go:41,63-73`, `backend/.env.example:28`, `.github/workflows/dev.yaml:97`.

---

### A2 — `InjectCallerInfo` middleware + `Service.getUserDoc` helper

**Mudou:** o Architect.md original especificou `callerRole` e `callerRoles` como parâmetros do service mas não definiu como chegariam ao handler. O coder introduziu:
- `InjectCallerInfo(svc) func(http.Handler) http.Handler` em `backend/internal/admin/handler.go:130-147`
- `Service.getUserDoc(ctx, uid) (*UserDoc, error)` helper privado em `backend/internal/admin/service.go:348`
- Aplicado via `r.Group(func(r chi.Router) { r.Use(InjectCallerInfo(h.svc)); ... })` ao grupo de rotas que requerem papel; `POST /auth/sync` fica fora porque o doc ainda pode não existir

**Por quê:** o handler precisa ler `users/{uid}` para passar role+roles ao service, mas é prática boa não duplicar essa leitura em cada handler. Middleware centraliza, helpers usam chaves de contexto privadas (`ctxKey`), e o service continua recebendo parâmetros explícitos — preservando "service nunca lê do contexto".

**Trade-off conhecido:** falhas de `getUserDoc` (Firestore offline, doc não existe) são silenciosamente swallowed — o caller fica com role/roles vazios e o service devolve 403. Fail-closed e aceitável; documentado aqui para ninguém se assustar com a falta de error log.

---

### A3 — `deploy.yaml` dividido em `dev.yaml` + `prod.yaml` (cada branch dona do environment)

**Mudou:** o spec original tinha `deploy.yaml` único em `push: branches: [main]` com dois jobs paralelos (`deploy-dev`, `deploy-prod`). A implementação dividiu em dois workflows independentes:
- `.github/workflows/dev.yaml` — `push: branches: [dev]` → deploya em `evinha-dev`. Roda o full gate (vet, build, test, lint, check, npm test).
- `.github/workflows/prod.yaml` — `push: branches: [main]` → deploya em `evinha-6fc89`. Roda apenas vet/build/svelte-check (o full gate já passou no `dev.yaml` antes do merge).

**Por quê:** o modelo "merge em main deploya ambos" misturava ciclos — uma regressão em dev congelava prod. Branches separadas dão a cada environment seu próprio gatilho e seu próprio rollback. Documentado em CLAUDE.md "CI/CD — invariantes".

**Mudança correlata — dupla autenticação:** cada deploy job autentica primeiro com Cloud Run SA (`GCP_SA_KEY_*`) para build/push da imagem e `gcloud run deploy`, depois re-autentica com Firebase SA (`FIREBASE_SERVICE_ACCOUNT_*`) antes do `firebase deploy`. A Cloud Run SA não tem `serviceusage` no projeto Firebase e o `firebase deploy` falhava 403.

**Preview cleanup:** `firebase hosting:channel:delete pr-N --project evinha-dev --force` é chamado direto em vez de usar `action-hosting-deploy@v0` com `expires: 0d` (workaround não-documentado).

---

### A4 — `mise.toml` + JDK 21 pré-requisito do emulator Firestore

**Mudou:** o spec não citava dependência de Java. Adicionado `mise.toml` na raiz declarando `java = "temurin-21.0.11+10.0.LTS"`. Documentado em "Desenvolvimento Local" acima e em CLAUDE.md "Emuladores Firebase — Java é dependência obrigatória".

**Por quê:** o emulator de Firestore é um JAR. Sem JDK 17+ no PATH, `firebase emulators:start --only firestore` falha com `Could not spawn 'java -version'`. O emulator de Auth é Node puro — sintoma só aparece ao subir Firestore.

**Efeito colateral nos testes:** sem emulator rodando, `go test ./...` produz `ok` enganoso — integration tests em `*_integration_test.go` pulam via `net.DialTimeout`. Cobertura aparente do pacote `internal/admin` cai de ~65% para 17.4% sem nenhum sinal de erro. EvalReport observação #3 documenta isso.

---

### A5 — `justfile` recipes `api` e `all`

**Mudou:** a recipe `api` injeta `FIRESTORE_EMULATOR_HOST` e `FIREBASE_AUTH_EMULATOR_HOST` no processo (sintaxe PowerShell `$env:`); foi adicionada uma recipe `all` que sobe os três processos (emulators, api, dev) via `npm exec concurrently`. Header `set windows-shell := ["pwsh.exe", ...]` permite cross-platform.

**Por quê:** sem as env vars dos emuladores, o Firebase Admin SDK conecta silenciosamente em Firestore/Auth de produção — zero log, zero erro, writes saem pra prod. Esse é o failure mode mais perigoso do dev local (documentado em CLAUDE.md). Injetar na recipe garante que `just api` nunca escreve em prod por acidente. A recipe `all` delega para as três recipes individuais para que a injeção de env do `api` se propague consistentemente em vez de duplicar lógica inline.

---

### A6 — `stores/userDoc.ts` exporta `refreshUserDoc()`

**Mudou:** Step 20 mencionava o store mas não nomeava o fallback manual. O código exporta `refreshUserDoc(): Promise<void>` que re-busca `users/{uid}` via `getDoc` quando o `onSnapshot` pode ter caído (background tab, network recovery). Usado em `(app)/espera/+page.svelte` no botão "Atualizar" junto com `refreshToken()`.

**Por quê:** `refreshToken()` sozinho renova o JWT mas não traz dados novos. CLAUDE.md "Fallback manual de listener" define a regra; o helper materializa.

---

### A7 — `vite.config.ts` coverage config (EvalReport warning #1)

**Mudou:** o EvalReport apontou que `include: ['src/lib/stores/**']` era mais estreito que o `src/lib/**` prescrito em CLAUDE.md (deixava `api.ts` e `firebase.ts` fora do report) e que `**/*.test.*` não estava em `exclude` (os tests apareciam como 100% noise). Corrigido em 2026-05-23 para `include: ['src/lib/**']` + `exclude: ['build/**', '.svelte-kit/**', '**/*.test.*', '**/*.config.*', 'src/lib/firebase.ts', 'src/lib/types.ts']`. Threshold permanece 70.

**Por que `firebase.ts` e `types.ts` entram no exclude:** `firebase.ts` é init-only (init do JS SDK + connect emulators) sem lógica testável de forma significativa; `types.ts` é só interfaces TypeScript (0/0 — testes sobre type-only files são sempre 0% pelo v8). Esses dois entram no exclude por convenção; **convém atualizar CLAUDE.md** para refletir essa exceção se ela virar padrão para módulos futuros.

**Test debt exposto pela ampliação do include — resolvido 2026-05-23:** com o include alargado, `test:coverage` inicialmente caiu para 62.29% (abaixo de 70%) porque `api.ts` (60.65%) tinha helpers tipados sem teste e `userDoc.ts` (52.5%) não cobria o branch "doc não existe" do `onSnapshot` nem o caminho de `refreshUserDoc`. Adicionados 11 testes (6 em `api.test.ts` — `patchRoles`, `patchRole`, `getAudit` com/sem filtros, non-401 error, fallback `statusText`; 5 em `userDoc.test.ts` — onSnapshot doc-exists/doc-missing, `refreshUserDoc` sem user/com doc/sem doc). Coverage final: **95.08%** (`api.ts` 100%, `userDoc.ts` 92.5%, `auth.ts` 85.71%). Threshold 70% confortável.

---

### A8 — `(app)/+layout.svelte` collapse de branches duplicados (EvalReport warning #2)

**Mudou:** as duas branches terminais (`{:else if role==trabalhador && roles=={}}` → `<slot/>` e `{:else}` → `<slot/>`) eram idênticas — a navegação para `/espera` já é feita no bloco `$:` acima via `goto`. Colapsado em um único `{:else} <slot/>` em 2026-05-23.

---

### A9 — Atualizações menores não listadas individualmente

- `backend/.env.example` reescrito com seções comentadas e CORS_PREVIEW_PREFIX
- Workflow CI usa Go 1.25 em vez de 1.22 (atualizado conforme runtime real do Cloud Run)
- `prod.yaml` traz comentário de bootstrap completo (Artifact Registry, service accounts, Firestore API, Identity Platform domains)
- `docs/` directory existe no repo (notas auxiliares fora do escopo do Architect.md)
