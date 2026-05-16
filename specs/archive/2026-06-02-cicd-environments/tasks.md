# Tasks: CI/CD — branches `develop`/`test`, projeto `test-evinha` e ambientes GitHub

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo / uma ação / uma verificação.
> Dependências e paralelização em Architect.md.
> `[MANUAL]` = executado pela dona do domínio (console Firebase, DNS, settings do GitHub). `[Coder]` = mudança de arquivo no repo.
> A cadeia de infra externa (provisionar → secrets → deploy → validar → cutover) é **serial**.

### Camada: Workflows + runbook (Coder — pode ser revisado antes de qualquer infra)
- [x] Passo 1 [Coder]: criar `.github/workflows/deploy.yaml` reusable (`on: workflow_call`, input `environment`): job `validate` (backend vet/build/test + frontend lint/check/test) → job `deploy` (`needs: validate`, `environment: ${{ inputs.environment }}`) com single-auth via `DEPLOY_SA_KEY`, build/push Docker, `gcloud run deploy` com `--set-env-vars FIREBASE_PROJECT_ID/FRONTEND_ORIGINS/CORS_PREVIEW_PREFIX` (todos de `vars`), `firebase deploy --only firestore:rules,indexes`, build do frontend com as **8** `VITE_*` do `env:` block (6× `VITE_FIREBASE_*` de secrets + `VITE_API_BASE_URL` de vars + `VITE_USE_FIREBASE_EMULATOR: 'false'` constante — todas obrigatórias porque `vite build` cai em `--mode production` e carregaria `.env.production`/prod como base), e `action-hosting-deploy` (`firebaseServiceAccount: DEPLOY_SA_KEY`, channel `live`). O `firebase deploy` usa `--project ${{ vars.FIREBASE_PROJECT_ID }}` (literal, não alias do `.firebaserc`). **Done:** `actionlint`/sintaxe ok; nenhum secret sufixado; um único passo de auth; as 8 `VITE_*` presentes no `env:`.
- [x] Passo 2 [Coder]: criar `.github/workflows/test.yaml` (`on: push: branches:[test]`) chamando `deploy.yaml` com `environment: test` + `secrets: inherit`. **Done:** arquivo válido; referencia o reusable por path relativo.
- [x] Passo 3 [Coder]: criar `.claude/procedures/GITHUB_ENVIRONMENTS.md` — runbook one-time guiando os passos manuais 4–12, 16–17, 22–23 (criar environments sem protection rules, SA única, migrar secrets, cutover). **Done:** runbook cobre test-evinha e prod, com comandos `gcloud`/`gh` e checklist.

### Camada: Provisionamento de `test-evinha` (MANUAL — segue o runbook do Passo 3)
- [x] Passo 4 [MANUAL]: criar projeto Firebase `test-evinha` no console; anotar o **ID efetivo** (pode ganhar sufixo) e o **projectNumber**. **Done:** projeto visível no console.
  - 🐦 Criado `test-evinha`
- [x] Passo 5 [MANUAL]: Firestore — habilitar API + criar database `(default)` em `northamerica-northeast2` (FIRESTORE_BOOTSTRAP). **Done:** `gcloud firestore databases describe` mostra `locationId: northamerica-northeast2`, `FIRESTORE_NATIVE`.
  - 🐦 Criada `-default-`
  - ✅ (Claude) FIRESTORE_BOOTSTRAP só habilitou `firestore.googleapis.com`. O deploy precisava também de **`run.googleapis.com`**, que NÃO estava habilitada — e a SA de deploy (`run.admin`, sem `serviceusage.serviceUsageAdmin`) não consegue auto-habilitar. **Resolvido**: `gcloud services enable run.googleapis.com` com a conta owner em 2026-06-02. Já estavam on: artifactregistry, firebasehosting, firebaserules, firestore. **Lição p/ o runbook: FIRESTORE_BOOTSTRAP/GITHUB_ENVIRONMENTS deve habilitar `run.googleapis.com` no provisionamento.**
- [x] Passo 6 [MANUAL]: Firebase Auth — habilitar Identity Platform + Google provider (public name "e-Vinha", support email) + authorized domain `testinha.jassg.ca` (FIREBASE_AUTH_SETUP). **Done:** provider Google ativo; domínio listado.
  - 🐦 Criado, com `testinha.jassg.ca`
- [x] Passo 7 [MANUAL]: Artifact Registry — criar repo `evinha` (docker) em `northamerica-northeast2` no projeto test-evinha. **Done:** `gcloud artifacts repositories describe evinha` ok.
  - 🐦 Criado: https://console.cloud.google.com/artifacts/docker/test-evinha/northamerica-northeast2/evinha?authuser=1&project=test-evinha
- [x] Passo 8 [MANUAL]: criar SA `evinha-deploy@test-evinha` com papéis `run.admin`, `artifactregistry.writer`, `iam.serviceAccountUser`, `firebase.admin`, `firebasehosting.admin`, `iam.serviceAccountTokenCreator`; gerar JSON key. **Done:** key baixada; papéis confirmados em `gcloud projects get-iam-policy`.
  - 🐦 Criado: deploy@test-evinha.iam.gserviceaccount.com chave está em tmp/test-evinha-d954d9c69e3d.json
- [x] Passo 9 [MANUAL]: Hosting + DNS — criar hosting site, mapear custom domain `testinha.jassg.ca`, adicionar registros DNS; **anotar o `siteId` real** (entra no CORS prefix). **Done:** `testinha.jassg.ca` resolve para o site; siteId conhecido.
  - 🐦 Criado com test-evinha.web.app
  - ✅ (Claude) Hosting site OK, mas **faltava o Web App registrado** (fonte dos 6 VITE_*). Criado via Management API: appId `1:966421180512:web:2a09a399611b9dcb1b5305`, projectNumber `966421180512`, siteId `test-evinha`.

### Camada: GitHub Environment `test` (MANUAL)
- [x] Passo 10 [MANUAL]: criar environment `test` **sem deployment protection rules**. **Done:** environment existe; sem required reviewers.
  - 🐦 Criado.
- [x] Passo 11 [MANUAL]: secrets do env `test`: `DEPLOY_SA_KEY` (JSON do Passo 8) + 6× `VITE_FIREBASE_*` do test-evinha. **Done:** 7 secrets no env.
  - ✅ (Claude) 7 secrets setados via `gh secret set --env test` em 2026-06-02. DEPLOY_SA_KEY da chave em `tmp/`; VITE_* da config do Web App.
- [x] Passo 12 [MANUAL]: variables do env `test`: `FIREBASE_PROJECT_ID=<id efetivo>`, `FRONTEND_ORIGINS=https://testinha.jassg.ca`, `CORS_PREVIEW_PREFIX=https://<siteId>--`. (`VITE_API_BASE_URL` fica para o Passo 14.) **Done:** 3 variables no env.
  - ✅ (Claude) `FIREBASE_PROJECT_ID=test-evinha`, `FRONTEND_ORIGINS=https://testinha.jassg.ca`, `CORS_PREVIEW_PREFIX=https://test-evinha--`.

### Camada: Primeiro deploy de staging + URL (MANUAL + CI)
- [x] Passo 13 [MANUAL]: criar a branch `test` **a partir de um ref que já contém `test.yaml` + `deploy.yaml`** (Passos 1–2 mergeados) — senão o `push` não dispara o workflow — e dar push → roda `test.yaml`/`deploy.yaml`. Captar a **URL do Cloud Run** gerada (`evinha-api-<projectNumber>...run.app`). **Done:** deploy de backend conclui; URL anotada.
  - ✅ (Claude) Pushado `dev` + `dev:test` em 2026-06-02 → run `26795910314`. 1ª tentativa falhou no deploy (`run.googleapis.com` off — ver Passo 5); após habilitar a API, re-run **success**. Backend no Cloud Run, Firestore rules/indexes, frontend no Hosting deployados. **URL do Cloud Run: `https://evinha-api-kshtvr4gjq-pd.a.run.app`.**
- [x] Passo 14 [MANUAL]: setar variable `VITE_API_BASE_URL` (env `test`) com a URL do Passo 13; re-disparar o workflow para rebuild do frontend apontando a API certa. **Done:** frontend servido em testinha.jassg.ca fala com a API de test-evinha.
  - ✅ (Claude) `VITE_API_BASE_URL=https://evinha-api-kshtvr4gjq-pd.a.run.app` setado; re-run **success** (1ª tentativa teve flake transitório de pull do Docker Hub `golang:1.25-alpine` — re-rodou limpo). Frontend rebuildou apontando a API certa. **Falta o gate humano (Passo 15) pra confirmar ponta-a-ponta.**

### Camada: Gate de validação de `test-evinha` (MANUAL — bloqueia o cutover)
- [x] Passo 15 [MANUAL]: validar ponta-a-ponta — `testinha.jassg.ca` carrega, Google sign-in completa, uma mutação (criar evento de almoço) persiste, rules/indexes deployados. **Done:** todos os checks verdes; libera os passos 22–24 (cutover).
  - ✅ Gate validado pela dona do domínio em 2026-06-02 — testinha.jassg.ca carrega, login Google completa, mutação persiste. Libera o cutover (22–24).

### Camada: Migração do caminho de produção (MANUAL + Coder)
- [x] Passo 16 [MANUAL]: criar SA `evinha-deploy@evinha-6fc89` (mesma união de papéis); gerar JSON key. **Done:** key + papéis confirmados.
  - ✅ (Claude) SA `evinha-deploy@evinha-6fc89` criada com os 6 papéis; chave em `tmp/evinha-deploy-prod.json`. 2026-06-02.
- [x] Passo 17 [MANUAL]: criar environment `prod` (sem protection rules) + secrets (`DEPLOY_SA_KEY` da nova SA + 6× `VITE_FIREBASE_*` de prod) + variables (`FIREBASE_PROJECT_ID=evinha-6fc89`, `FRONTEND_ORIGINS=https://evinha.jassg.ca`, `VITE_API_BASE_URL=<URL prod atual>`; `CORS_PREVIEW_PREFIX` **não** setado). **Done:** env `prod` completo.
  - ✅ (Claude) env `prod` sem protection rules; 7 secrets (DEPLOY_SA_KEY + 6 VITE_* da config do Web App de prod) + 3 variables (`FIREBASE_PROJECT_ID=evinha-6fc89`, `FRONTEND_ORIGINS=https://evinha.jassg.ca`, `VITE_API_BASE_URL=https://evinha-api-h6f4rki5ka-pd.a.run.app`). `CORS_PREVIEW_PREFIX` ausente (correto). 2026-06-02.
- [x] Passo 18 [Coder]: refatorar `.github/workflows/prod.yaml` para caller fino de `deploy.yaml` (`environment: prod`, `secrets: inherit`); mover o header de bootstrap para `GITHUB_ENVIRONMENTS.md`/procedures. **Done:** prod.yaml é só o caller; sem literais de ambiente embutidos.
- [x] Passo 19 [MANUAL]: mergear em `main` e confirmar que o deploy de prod (`evinha-6fc89`) roda verde com o novo caminho. **Done:** evinha.jassg.ca segue no ar pela pipeline nova. (Ordenar **após** Passos 16–17.)
  - ✅ (Claude) PR #2 mergeado (merge commit, sem deletar `develop`) em 2026-06-02 → workflow `Prod` run `26797673923` **success** (backend Cloud Run + Firestore rules/indexes + frontend Hosting, via deploy.yaml/env prod). Smoke: `evinha.jassg.ca` 200.

### Camada: Preview channels (Coder + MANUAL)
- [x] Passo 20 [Coder]: modificar `.github/workflows/preview.yaml` (tem **6 jobs**: `archive-gate`, `backend`, `frontend`, `build`, `preview`, `cleanup`):
  - Trigger → `pull_request: branches:[main]` (restringir a base `main`).
  - `archive-gate`/`backend`/`frontend` permanecem **inline e com nome inalterado** (`Archive gate`/`Backend`/`Frontend` são os contexts protegidos — não mover para reusable).
  - `build` (hoje `npx vite build --mode development`): mantém `--mode development`, que passa a ler `.env.development` repointado para `test-evinha` (Passo 27) — garantir que `.env.development` traga `VITE_USE_FIREBASE_EMULATOR=false` e a `VITE_API_BASE_URL` de test-evinha, senão o preview channel aponta a API errada.
  - `preview` e `cleanup`: adicionar `environment: test`; trocar `secrets.FIREBASE_SERVICE_ACCOUNT_DEV` → `secrets.DEPLOY_SA_KEY`; trocar os literais `--project evinha-dev` / `projectId: evinha-dev` → `${{ vars.FIREBASE_PROJECT_ID }}`; `firebaseServiceAccount: ${{ secrets.DEPLOY_SA_KEY }}`.
  **Done:** sintaxe ok; contexts `Archive gate`/`Backend`/`Frontend` preservados; nenhuma referência residual a `evinha-dev`/`FIREBASE_SERVICE_ACCOUNT_DEV` no arquivo; preview/cleanup resolvem credencial via env `test`.
- [x] Passo 21 [MANUAL]: validar — abrir PR de teste contra `main`: checks aparecem + preview channel `pr-N` sobe em test-evinha; fechar o PR → cleanup remove o channel. **Done:** ciclo open→preview→close→cleanup verde.
  - ✅ (Claude) Ciclo completo validado: PR #2 aberto→preview no ar (login funcionou com dados de teste, confirmado pela dona)→merge→`cleanup` (closed event) run `26797673767` success, channel `pr-2` agora 404.
  - ✅ (Claude) PR #2 `develop`→`main` aberto em 2026-06-02. Contexts `Archive gate`/`Backend`/`Frontend` rodaram; preview channel subiu: `https://test-evinha--pr-2-aewvug5j.web.app` (HTTP 200; prefixo `test-evinha--` casa com `CORS_PREVIEW_PREFIX`). **Falta validar o close→cleanup** (quando o PR fechar/mergear). PR aberto serve também de veículo do release (Passo 19).
  - ⚠️→✅ (Claude) 1º build do preview deu "400 API key not valid" no login: o job `build` (preview.yaml L105-107) roda `vite build --mode development` **sem `env:` block**, então a config Firebase vem 100% do `.env.development` **commitado** — e o repoint do Passo 27 estava só no working tree. Fix: commit 2107ee4 (Passo 27 commitado) → `synchronize` rebuildou o channel com a apiKey do test-evinha (confirmado no bundle). **Lição: o `.env.development` é dependência de build do preview; tem que estar commitado em `develop`, não só local.**

### Camada: Cutover (MANUAL — só após Passo 15)
- [x] Passo 22 [MANUAL]: apagar o projeto `evinha-dev` e o DNS de `devinha.jassg.ca`. **Ordenar após** os Passos 20 (preview já aponta `test-evinha`), 25–26 (sem branch `dev`/`dev.yaml` apontando para o projeto deletado) e 15 (gate). **Done:** projeto removido; URL não resolve; nenhum workflow restante referencia evinha-dev.
  - ✅ (Claude) `gcloud projects delete evinha-dev` em 2026-06-02 → `lifecycleState: DELETE_REQUESTED` (recuperável por 30 dias). Workflows vivos: grep limpo de `evinha-dev`. DNS de `devinha.jassg.ca` removido pela dona no registrar em 2026-06-02. **Passo 22 totalmente concluído.**
- [x] Passo 23 [MANUAL]: remover SAs antigas `evinha-cicd@`/`evinha-hosting@` (prod) e os secrets sufixados do repo (`GCP_SA_KEY_*`, `FIREBASE_SERVICE_ACCOUNT_*`, `DEV_*`/`PROD_*` VITE). **Done:** secrets e SAs legados ausentes; pipelines seguem verdes.
  - ✅ (Claude) 2026-06-02: SAs `evinha-cicd@`/`evinha-hosting@evinha-6fc89` deletadas; 16 secrets legados do repo removidos (`GCP_SA_KEY_*`, `FIREBASE_SERVICE_ACCOUNT_*`, 6× `DEV_VITE_*`, 6× `PROD_VITE_*`). Estado final: 0 secrets no nível do repo; environments só `test`/`prod`. Pré-validado: grep limpo nos workflows antes de apagar.
- [x] Passo 24 [Coder]: `.firebaserc` — adicionar alias `test: test-evinha`, remover `dev`. (Cosmético/conveniência de CLI local — o CI passa `--project ${{ vars.FIREBASE_PROJECT_ID }}` literal, não lê o alias.) **Done:** aliases refletem o estado final.

### Camada: Rename de branch (MANUAL + Coder)
- [x] Passo 25 [MANUAL]: renomear a branch `dev`→`develop` (git + default branch/refs no GitHub). **Done:** `dev` não existe; `develop` é a branch de trabalho.
  - ✅ Feito pela dona em 2026-06-02 (rename + default branch no GitHub). Confirmado: branches `develop`/`main`/`test`, default `develop`.
- [x] Passo 26 [Coder]: deletar `.github/workflows/dev.yaml`. **Done:** arquivo removido; push em `develop` não dispara workflow.

### Camada: Env files + config (Coder)
- [x] Passo 27 [Coder]: `frontend/.env.development` — repointar valores `VITE_FIREBASE_*` para `test-evinha`; garantir `VITE_USE_FIREBASE_EMULATOR=false` e `VITE_API_BASE_URL` apontando a API de test-evinha (este arquivo é lido no `build` do `preview.yaml` — Passo 20 — além do dev local). **Done:** valores batem com test-evinha; `.env.development.local` (emulator local) intacto.
  - ✅ (Claude) Repointado p/ test-evinha (6 VITE_FIREBASE_* + `VITE_API_BASE_URL=https://evinha-api-kshtvr4gjq-pd.a.run.app` + `VITE_USE_FIREBASE_EMULATOR=false`). Validado: `vite build --mode development` builda limpo lendo os novos valores. `.env.development.local` intacto.
- [x] Passo 28 [Coder]: `frontend/.env.example` + `backend/.env.example` — atualizar exemplos/comentários (`CORS_PREVIEW_PREFIX=https://test-evinha--`, FRONTEND_ORIGINS dev remoto → testinha). **Done:** exemplos coerentes.

### Camada: Docs + STATE (Coder)
- [x] Passo 29 [Coder]: reescrever `.claude/conventions/git-workflow.md` §1–§5 — develop/test/main, GitHub Environments, SA única, novo projeto/subdomínio, preview em PRs para main. **Done:** doc reflete o estado final; cross-refs corretas.
- [x] Passo 30 [Coder]: atualizar `.claude/conventions/firebase.md` §4/§5 — envs de deploy `test`/`prod`, exemplos testinha. **Done:** sem referência a evinha-dev como alvo de deploy.
- [x] Passo 31 [Coder]: atualizar `.claude/procedures/BRANCH_PROTECTION.md` — filosofia develop/test (livres) + main (PR-only); contexts inalterados. **Done:** doc cita develop, não dev.
- [x] Passo 32 [Coder]: atualizar `FIRESTORE_BOOTSTRAP.md` + `FIREBASE_AUTH_SETUP.md` — seção/status para test-evinha + testinha.jassg.ca. **Done:** runbooks cobrem o projeto novo.
- [x] Passo 33 [Coder]: **verificar** `CLAUDE.md` (raiz) — Round 2 confirmou **zero** referências a dual-auth ou branch `dev`/`develop` no corpo (só dentro do *link* para git-workflow.md no índice). Provável no-op; editar apenas se um grep `-iE "dual.auth|\bdev\b|evinha-dev"` em `CLAUDE.md` retornar match real. **Done:** confirmado sem referência obsoleta (ou corrigido se houver).
- [x] Passo 33b [Coder]: atualizar docs com referências residuais a `evinha-dev`/branch `dev`/secrets `*_DEV` que tasks.md não cobria (Round 2 RW1):
  - `.claude/conventions/tooling.md` — §`.env.development` diz "evinha-dev Cloud Run + Firebase real" e "o CI usa esse arquivo"; repointar para test-evinha e corrigir (o CI de deploy deixa de depender de `.env.development` — Architect §env-files; só o `build` do preview o usa).
  - `.claude/procedures/LOCAL_DEV.md` — trocar `evinha-dev`/push em `dev`/secrets `DEV_*` por `test-evinha`/`develop`/secrets de environment.
  - `.claude/conventions/testing.md` — emulator URL hardcoda `projects/evinha-dev`; trocar por `test-evinha`.
  - `.claude/memory/baseline.md` — "dois ambientes (`evinha-dev` + `evinha-6fc89`)" → develop/test/main + test-evinha/evinha-6fc89.
  - Validação: `grep -rn -iE "evinha-dev|devinha\.jassg|FIREBASE_SERVICE_ACCOUNT_DEV|GCP_SA_KEY" .claude/ CLAUDE.md` retorna só `specs/archive/` (histórico) — nada vivo.
- [x] Passo 34 [Coder]: `specs/STATE.md` — nova AD (supersede parcial de AD-012: single SA, environments, develop/test/main, test-evinha) + entrada em Quick Tasks/Lições. **Done:** AD numerada e datada (AD-025).
