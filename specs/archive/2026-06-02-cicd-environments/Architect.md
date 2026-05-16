# Architect: CI/CD — branches `develop`/`test`, projeto `test-evinha` e ambientes GitHub

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Feature de **infra/CI-CD**, não de aplicação. Quase não toca código Go/Svelte — toca workflows do GitHub Actions, GitHub Environments, IAM/service accounts, um projeto Firebase novo, DNS e documentação. O design tem cinco eixos:

**1. Reusable workflow para o deploy (mata a duplicação).**
A sequência de publicação (validar → build/push Docker → Cloud Run → Firestore rules/indexes → build/deploy Hosting) vira um único `deploy.yaml` com `on: workflow_call` e um input `environment`. Dois callers finos disparam por push:
- `test.yaml` (`push` em `test`) → chama `deploy.yaml` com `environment: test`
- `prod.yaml` (`push` em `main`) → chama `deploy.yaml` com `environment: prod`

`dev.yaml` é deletado. O job de deploy do reusable declara `environment: ${{ inputs.environment }}`, e é isso que faz o GitHub resolver os secrets/variables corretos do ambiente. Os callers passam `secrets: inherit`.

**2. GitHub Environments `test` e `prod` como fonte única dos valores por-ambiente.**
Cada ambiente guarda os mesmos *nomes* de secret/variable, com valores distintos. O workflow referencia `${{ secrets.NOME }}` / `${{ vars.NOME }}` sem sufixo — o ambiente selecionado resolve. É o mecanismo que permite a definição única.

**3. Uma SA de deploy por ambiente (`evinha-deploy@<project>`).**
Substitui o par `evinha-cicd@`/`evinha-hosting@`. A mesma chave (`DEPLOY_SA_KEY`) alimenta o `google-github-actions/auth` **e** o input `firebaseServiceAccount` do `action-hosting-deploy`; o `firebase deploy` de rules/indexes usa a ADC dessa auth. Remove o passo "Re-authenticate as Firebase SA". Papéis (união dos dois antigos): `run.admin`, `artifactregistry.writer`, `iam.serviceAccountUser`, `firebase.admin`, `firebasehosting.admin`, `iam.serviceAccountTokenCreator`. **Não** é a SA de runtime do Cloud Run (Compute Engine default, fora de escopo).

**4. Projeto `test-evinha` + subdomínio `testinha.jassg.ca`, do zero.**
Bootstrap espelha os runbooks existentes ([FIRESTORE_BOOTSTRAP.md](../../.claude/procedures/FIRESTORE_BOOTSTRAP.md), [FIREBASE_AUTH_SETUP.md](../../.claude/procedures/FIREBASE_AUTH_SETUP.md)) + Artifact Registry + a SA única. Região `northamerica-northeast2` (permanente — AD-012/firebase.md §6). Nasce vazio; `firestore.rules`/indexes deployados no primeiro deploy. Cutover ordenado: `evinha-dev` só é apagado depois do gate de validação.

**5. `develop` como playground; `main` o único PR-gated.**
`dev` é renomeada para `develop`; nenhum workflow dispara em push para `develop`. `preview.yaml` passa a disparar só em PRs com base `main` e publica preview channel em `test-evinha`.

Encaixa nos padrões existentes: dual-auth vira single-auth mas mantém a ordem de passos (AD-012); CORS hand-rolled intacto (AD-004); região permanente respeitada (AD-012); deny-all rules deployadas no primeiro deploy (firebase.md §5).

## Contrato de API

**N/A — sem superfície de API nova.** Nenhuma rota Chi adicionada ou alterada. O backend muda apenas em *configuração de runtime* (vars `FIREBASE_PROJECT_ID`/`FRONTEND_ORIGINS`/`CORS_PREVIEW_PREFIX` passadas pelo Cloud Run), não em código.

## Workflows — arquitetura alvo

| Arquivo | Trigger | Papel |
|---|---|---|
| `deploy.yaml` | `workflow_call` (input `environment`) | **Novo.** `validate` (vet/build/test + lint/check/test) → `deploy` (sequência única, `environment: ${{ inputs.environment }}`) |
| `test.yaml` | `push: [test]` | **Novo.** Chama `deploy.yaml` com `environment: test`, `secrets: inherit` |
| `prod.yaml` | `push: [main]` | **Refatorado.** Chama `deploy.yaml` com `environment: prod`, `secrets: inherit`. Header de bootstrap migra para os runbooks/procedures |
| `preview.yaml` | `pull_request: branches:[main]` | **Modificado.** Trigger restrito a base `main`; deploy/cleanup do preview channel apontam `test-evinha` via `environment: test`. Jobs `Archive gate`/`Backend`/`Frontend` ficam **inline e com nome inalterado** |
| `dev.yaml` | — | **Deletado.** |

**Constraint de nome de check (crítico):** os contexts de branch protection (`Archive gate`, `Backend`, `Frontend`) vêm dos jobs do `preview.yaml` em PRs para `main`. Reusable workflow renomeia o check para `caller / job`. Por isso **NÃO** extrair esses três para reusable — ficam top-level inline no `preview.yaml`. Só o caminho de deploy (post-merge, não é context protegido) usa o reusable. Mantém a regra do Analyst ("nomes de status check estáveis") e [BRANCH_PROTECTION.md](../../.claude/procedures/BRANCH_PROTECTION.md) §1.

## GitHub Environments — config

Dois ambientes, **sem deployment protection rules** (required reviewers travariam preview e deploy — ver Riscos).

**Secrets (mesmo nome nos dois ambientes):**
- `DEPLOY_SA_KEY` — JSON da SA única `evinha-deploy@<project>`
- `VITE_FIREBASE_API_KEY`, `VITE_FIREBASE_AUTH_DOMAIN`, `VITE_FIREBASE_PROJECT_ID`, `VITE_FIREBASE_STORAGE_BUCKET`, `VITE_FIREBASE_MESSAGING_SENDER_ID`, `VITE_FIREBASE_APP_ID`

**Variables (mesmo nome, valor por ambiente):**

| Variable | `test` | `prod` |
|---|---|---|
| `FIREBASE_PROJECT_ID` | `test-evinha` (ou ID com sufixo) | `evinha-6fc89` |
| `FRONTEND_ORIGINS` | `https://testinha.jassg.ca` | `https://evinha.jassg.ca` |
| `VITE_API_BASE_URL` | URL do Cloud Run de test-evinha (gerada no 1º deploy) | URL atual de prod |
| `CORS_PREVIEW_PREFIX` | `https://test-evinha--` (siteId real) | *(não setado → vazio)* |

`REGION` (`northamerica-northeast2`), `SERVICE` (`evinha-api`) e o caminho do registry são constantes no `deploy.yaml`; `REGISTRY` deriva de `${REGION}-docker.pkg.dev/${{ vars.FIREBASE_PROJECT_ID }}/evinha/api`.

**`CORS_PREVIEW_PREFIX` passado incondicionalmente é seguro:** o middleware guarda `previewPrefix != ""` ([backend/cmd/server/main.go:73](../../backend/cmd/server/main.go#L73)). Em prod a variable é vazia → matching de preview desligado. Não precisa de lógica condicional no `--set-env-vars`.

## Estratégia de env-files do frontend (decisão de design)

Hoje o build de CI usa `--mode development|production` + secrets `*_VITE_*`, e `VITE_API_BASE_URL`/`VITE_USE_FIREBASE_EMULATOR` saem do `.env.[mode]` commitado (git-workflow.md §4). **Decisão: o build de CI deixa de depender dos `.env.[mode]` commitados.** Todos os valores `VITE_*` de deploy passam pelo bloco `env:` do job, sourçados do GitHub Environment.

**A lista é de 8 vars `VITE_*`** (grep `import.meta.env.VITE_` em `frontend/src` — Round 2 confirmou: `firebase.ts` lê as 6 `VITE_FIREBASE_*` + `VITE_USE_FIREBASE_EMULATOR`; `api.ts` lê `VITE_API_BASE_URL`):
- 6× `VITE_FIREBASE_*` de `secrets`
- `VITE_API_BASE_URL` de `vars`
- `VITE_USE_FIREBASE_EMULATOR: 'false'` constante

**Todas as 8 são obrigatórias no bloco `env:` — não há fallback seguro.** `package.json` define `"build": "vite build"`, e `vite build` **sem `--mode` cai no default `production` → carrega `.env.production` como base** (que aponta `evinha-6fc89`/prod). Cada `VITE_*` não injetado vaza o valor de prod para o build de `test`. O `env:` block vence o arquivo base, então injetar as 8 fecha o vazamento; omitir uma reabre. (Este é exatamente o risco que o Architect lista em Riscos — Round 2 confirmou que é concreto, não teórico.)

**Por quê:** a URL do Cloud Run de `test-evinha` só é conhecida **após o 1º deploy** (formato `evinha-api-<projectNumber>.run.app`). Commitar isso num `.env.test` força chicken-and-egg; como `vars.VITE_API_BASE_URL` resolve em runtime do workflow, evita o commit de valor gerado. Também elimina o cheiro de `.env.development` "pertencer" à branch `test`.

`.env.development` + `.env.development.local` permanecem **só para dev local** (mode `development`, AD-009). `.env.development` tem seus valores Firebase repointados para `test-evinha` (evinha-dev será aposentado); `.env.development.local` segue com `localhost:8081` + emulator. `.env.production` fica para smoke local em mode production (opcional), não é mais fonte de CI.

> Esta decisão estende levemente o escopo do Analyst (que citava "modo de build do Vite" como valor de ambiente). Sinalizada para o Critic.

## Modelo de dados Firestore

**Sem mudança de schema.** `test-evinha` recebe os mesmos `firestore.rules` + `firestore.indexes.json` do repo, deployados no 1º deploy. Sem coleções novas, sem index novo, sem regra alterada. `.firebaserc` ganha um alias `test → test-evinha` (e perde `dev` no cutover).

## IAM / Service Accounts

| SA | Projeto | Papéis | Uso |
|---|---|---|---|
| `evinha-deploy@test-evinha` | test-evinha | união (ver Abordagem §3) | deploy de staging; secret `DEPLOY_SA_KEY` no env `test` |
| `evinha-deploy@evinha-6fc89` | evinha-6fc89 | união | deploy de prod; secret `DEPLOY_SA_KEY` no env `prod` |

SAs antigas (`evinha-cicd@`, `evinha-hosting@`) de prod: removidas no cutover, após `prod.yaml` refatorado validar. As de evinha-dev somem com o projeto.

## Smoke end-to-end (Playwright)

**Aplica?** **Não** — mudança de infra/CI/deploy pura, sem superfície SPA nova (sem rota, guard ou navegação novos). Critério do Passo 2: "Não aplica se ... config/deploy puro."

Sem smoke e2e automatizado. **Há um gate de validação manual** (não-Playwright) no runbook, executado pela dona do domínio, como precondição do cutover: deploy de `test` verde + `testinha.jassg.ca` carrega + Google sign-in completa + uma mutação (ex.: criar evento de almoço) persiste. Espelha o precedente de passos manuais da dona do domínio (STATE.md, 2026-05-26).

## Arquivos a criar

| Arquivo | Propósito |
|---|---|
| `.github/workflows/deploy.yaml` | Reusable: `validate` + `deploy` parametrizado por `environment` |
| `.github/workflows/test.yaml` | Caller de push em `test` → environment `test` |

## Arquivos a modificar

| Arquivo | Mudança |
|---|---|
| `.github/workflows/prod.yaml` | Vira caller fino de `deploy.yaml` (environment `prod`); header de bootstrap migra para procedures |
| `.github/workflows/preview.yaml` | Trigger `pull_request: branches:[main]`; preview/cleanup apontam `test-evinha` via `environment: test`; `Archive gate`/`Backend`/`Frontend` inline e com nome inalterado |
| `.github/workflows/dev.yaml` | **Deletar** |
| `.firebaserc` | Adicionar alias `test: test-evinha`; remover `dev` no cutover |
| `frontend/.env.development` | Repointar valores Firebase para `test-evinha` (uso só local) |
| `frontend/.env.example` | Atualizar comentários de exemplo (testinha, prefix) |
| `backend/.env.example` | `CORS_PREVIEW_PREFIX` exemplo → `https://test-evinha--`; comentário FRONTEND_ORIGINS → testinha |
| `.claude/conventions/git-workflow.md` | Reescrever §1-§5: develop/test/main, environments, single SA, novo projeto/subdomínio |
| `.claude/conventions/firebase.md` | §5: lista de envs de deploy (test/prod); §4 exemplos |
| `.claude/procedures/BRANCH_PROTECTION.md` | Filosofia develop/test (livres) + main (PR-only); contexts inalterados |
| `.claude/procedures/FIRESTORE_BOOTSTRAP.md` | Status/seção para `test-evinha` |
| `.claude/procedures/FIREBASE_AUTH_SETUP.md` | Status/seção para `test-evinha` + `testinha.jassg.ca` |
| `.claude/procedures/GITHUB_ENVIRONMENTS.md` | **Novo runbook** one-time: criar environments, SA única, migrar secrets, cutover |
| `specs/STATE.md` | Nova AD (supersede parcial de AD-012) + quick task/lição |
| `CLAUDE.md` | Se a invariante de dual-auth/branch for citada — atualizar referências |

## Dependências entre passos

- Provisionar `test-evinha` (projeto + Firestore + Auth + Artifact Registry + SA) **antes** de qualquer deploy de `test`.
- Criar GitHub Environment `test` + secrets/variables **antes** do 1º push em `test` (senão `deploy.yaml` falha resolvendo `secrets`/`vars`).
- `VITE_API_BASE_URL` (test) só é setável **após** o 1º deploy gerar a URL do Cloud Run → 1º deploy roda com a var ainda vazia (frontend aponta API errada), corrige a var, redeploya. Alternativa: deploy só-backend primeiro para descobrir a URL. (Ver Riscos.)
- `deploy.yaml` + `test.yaml` existem **antes** de validar `test-evinha`.
- Environment `prod` + SA `evinha-deploy@evinha-6fc89` + migração de secrets de prod **antes** de mergear `prod.yaml` refatorado em `main` (senão o deploy de prod quebra).
- Validação de `test-evinha` (gate manual) **antes** do cutover (apagar `evinha-dev`, remover SAs antigas).
- `preview.yaml` retarget depende de `test-evinha` existir para o preview funcionar (mas a edição do arquivo é independente).
- Rename `dev`→`develop` + delete `dev.yaml`: depois que `test` estiver validado e assumindo o papel de staging.

## Paralelização

- **Independentes:** edição de `deploy.yaml`/`test.yaml` (arquivos novos) ‖ edição de docs (`git-workflow.md`, `firebase.md`, procedures). Locks de arquivo distintos.
- **Serial obrigatório:** provisionamento de infra → environment/secrets → 1º deploy → ajuste de `VITE_API_BASE_URL` → validação → cutover. É uma cadeia de estado externo, não paralelizável.
- **Lock de arquivo:** `prod.yaml` é tocado só uma vez (refactor). `preview.yaml` idem. Sem dois passos concorrentes no mesmo arquivo.
- O runbook de infra é executado pela **dona do domínio** (manual: console Firebase, DNS, settings do GitHub); os passos de arquivo são do Coder.

## Riscos e questões em aberto

- **Semântica de GitHub Environments + reusable workflow:** confirmar que o job do reusable com `environment: ${{ inputs.environment }}` resolve *environment secrets/variables* (não só repo-level) e que `secrets: inherit` é suficiente/necessário. Ponto nº1 para o Critic — é a peça que pode silenciosamente cair em secret vazio e publicar errado.
- **Deployment protection rules:** se o env `test` tiver required reviewers, todo preview channel e todo deploy de `test` ficam *pending approval*. Garantir ambientes sem protection rules (ou aceitar o gate, mas aí não é "livre").
- **Chicken-and-egg do `VITE_API_BASE_URL` de test-evinha:** URL do Cloud Run só existe pós-deploy. Decidir entre (a) deploy backend-first para captar a URL e então setar a var, ou (b) primeiro deploy com frontend apontando errado + segundo deploy. Critic/Coder fixam.
- **siteId de Hosting ≠ `test-evinha`:** se o projeto ganhar sufixo, `CORS_PREVIEW_PREFIX` e a URL de preview mudam. Conferir o siteId real no provisionamento antes de setar a var.
- **Override de `.env` no build:** se algum `VITE_*` faltar no bloco `env:`, o valor base de `.env.production` (evinha-6fc89) vaza para o build de test. Mitigação: passar os 7 valores explicitamente; Critic confere a lista completa.
- **Janela de quebra no prod:** entre refatorar `prod.yaml` e ter o env `prod`+SA prontos, um merge em `main` quebraria o deploy. Ordenar: infra de prod primeiro, merge depois.
- **Branch protection é DEFERRED no tier free:** o rename `dev`→`develop` não tem enforcement; é convenção + doc. Sem risco técnico, mas a doc precisa refletir.
- **Custo de manter o reusable vs duplicação:** se o Critic julgar o reusable workflow caro demais para 2 ambientes, a alternativa é um único `deploy.yaml` com `on: push: [test, main]` + step que mapeia branch→environment. Mais simples, menos idiomático. Decidir no Critic.

## Checklist do Architect

- [x] Abordagem encaixa nos padrões existentes (dual-auth→single mantendo ordem; CORS intacto; região permanente; rules no 1º deploy)
- [x] Contrato de API definido — N/A explicitado (sem rota nova)
- [x] Mudança de Firestore identificada — explicitamente nenhuma (test-evinha replica rules/indexes)
- [x] Auth + checagem de role antes de I/O — N/A (sem código de aplicação novo)
- [x] Mutação com audit — N/A (sem mutação nova)
- [x] CORS considerado — prefix por ambiente; empty-safe em prod confirmado
- [x] Plano de teste — gate de validação manual definido; sem teste de unidade novo (sem código)
- [x] Smoke e2e decidido — **Não aplica** (config/deploy puro), justificado; gate manual no runbook
- [x] Nenhum passo modifica vários arquivos não relacionados — passos atômicos por arquivo em tasks.md
- [x] Paralelização e file locks declarados
- [x] Frontend — N/A (sem componente/guard novo; só valores de `.env.development` local)
- [x] pt-BR em mensagens de erro — N/A (sem mensagem nova; docs em pt-BR)
