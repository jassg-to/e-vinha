# Critic Review: CI/CD — branches `develop`/`test`, projeto `test-evinha` e ambientes GitHub

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica.
> Round 2 = fresh-eyes adversarial por agente independente.

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco (agente independente, opus) achou 3 blockers e 2 warnings que Round 1 perdeu — todos verification errors contra o código real, mais a resolução das 3 pendências que Round 1 deferiu. Todos aplicados.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| RB1 | `preview.yaml` tem **6 jobs** (`archive-gate`, `backend`, `frontend`, `build`, `preview`, `cleanup`), não 3. Passo 20 só endereçava os 3 checks e ignorava `build`/`preview`/`cleanup` — que são o retarget real (auth `FIREBASE_SERVICE_ACCOUNT_DEV`→env `test`, `--project evinha-dev`→`test-evinha`, deploy de rules + hosting channel). | tasks.md Passo 20 (reescrito cobrindo os 6 jobs, `environment: test` em preview/cleanup, `DEPLOY_SA_KEY`, `vars.FIREBASE_PROJECT_ID`) |
| RB2 | `package.json` define `"build": "vite build"` → `vite build` sem `--mode` cai no default `production` e carrega `.env.production` (evinha-6fc89/prod) como base. A decisão "build sem `--mode`" colide com isso: cada `VITE_*` não injetado vaza prod no build de `test`. | Architect.md §env-files (esclarecido: 8 vars obrigatórias, default `production` carrega `.env.production`); tasks.md Passo 1 |
| RB3 | A lista de `VITE_*` é **8**, não 7 — falta `VITE_USE_FIREBASE_EMULATOR` (consumido em `firebase.ts`). tasks.md Passo 1 dizia "os 7 `VITE_*`". | Architect.md §env-files (enumera 8); tasks.md Passo 1 ("as 8 `VITE_*`") |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| RW1 | Referências vivas a `evinha-dev`/branch `dev`/secrets `*_DEV` em 4 docs fora do escopo de tasks.md: `tooling.md`, `LOCAL_DEV.md`, `testing.md`, `.claude/memory/baseline.md`. Viola o edge case do próprio Analyst ("referência residual a `dev` = bug"). | tasks.md Passo 33b (novo, template Safety com validação por grep) |
| RW2 | `.firebaserc` alias `test` é cosmético — o CI passa `--project` literal, não lê alias. Passo 24 implicava que o alias importa para deploy. | tasks.md Passo 1 (deploy usa `vars.FIREBASE_PROJECT_ID`) + Passo 24 (nota) |

### Round 2 sobrescreveu Round 1
- **N1 (`secrets: inherit`):** Round 1 anotou "pode ser desnecessário". Round 2 corrigiu: é **necessário, não desnecessário** — reusable não recebe secrets do caller automaticamente; `secrets: inherit` os passa, e os environment secrets resolvem porque o job declara `environment: ${{ inputs.environment }}`. O spec já acerta a combinação (Architect §1). Estado final: manter `secrets: inherit`.
- **N2 (`CLAUDE.md`):** Round 1 anotou "pode ser no-op". Round 2 **confirmou no-op** (zero referências a dual-auth/`dev` no corpo do `CLAUDE.md`). Estado final: Passo 33 rebaixado a "verificar, provavelmente no-op".
- **W3 (lista VITE_):** Round 1 deferiu a contagem. Round 2 resolveu: **8 vars** (ver RB3).

### Round 2 Notes reconhecidas
- RN2 — `prod.yaml` tem job `check` (name "Check"), não "Backend"/"Frontend"; some no refactor do Passo 18. Irrelevante para branch protection (só PR-para-main conta); confirmar que nenhuma doc referencia o context "Check" — coberto pela validação por grep do Passo 33b.

### Round 2 Riscos residuais (não verificáveis offline)
- **siteId real de Hosting de `test-evinha`** — só conhecido no provisionamento (Passo 9); já sinalizado como aberto. Entra no `CORS_PREVIEW_PREFIX`.
- **Environment-resolution em `pull_request`-triggered `preview.yaml`** — environment secrets são acessíveis em PRs do mesmo repo, mas não de forks. Audiência interna (sem forks) ok; validar no Passo 21.

---

## Round 1 (autocrítica) — findings

Lentes: lógica, consistência entre arquivos do spec, edge cases, convenções do projeto, gaps estruturais, segurança/permissões (N/A — sem código de aplicação novo).

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| B1 | Referências de gate apontavam para passos errados: Passo 15 dizia "libera 24–25" e Passo 3 listava "manuais 4–12, 16–18, 24–25", mas os passos destrutivos do cutover (apagar evinha-dev, remover SAs) são **22–23**, e 18/24 são `[Coder]`. Risco de apagar `evinha-dev` sem clareza de gate. | tasks.md Passo 3 ("4–12, 16–17, 22–23") e Passo 15 ("libera 22–24 (cutover)") |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W1 | Janela de quebra no cutover: Passo 22 (apagar `evinha-dev`) ordenado antes do rename `dev`→`develop` (25) e delete de `dev.yaml` (26) — push em `dev` falharia contra projeto deletado. | tasks.md Passo 22 (nota "Ordenar após 20, 25–26, 15") |
| W2 | `test.yaml`/`deploy.yaml` precisam existir na branch `test` para o `push` disparar o workflow; Passo 13 não tornava explícito que a branch nasce de um ref que já contém os arquivos. | tasks.md Passo 13 (nota de pré-condição) |

### Round 1 Notes reconhecidas (deferidas a Round 2 para verificação contra o código)
- W3 — Lista completa de `VITE_*` no bloco `env:` precisa ser verificada contra o source do frontend (risco de vazamento de `.env.production`). Round 2 grepa `import.meta.env.VITE_`.
- N1 — `secrets: inherit` pode ser desnecessário se todos os secrets forem environment-scoped. Round 2 confirma semântica.
- N2 — Passo 33 (editar `CLAUDE.md`) pode ser no-op se `CLAUDE.md` não citar dual-auth/branch `dev`. Round 2 verifica.

### Veredito Round 1
Precisa revisão — 1 blocker + 2 warnings aplicados. Estrutura sólida; design encaixa nos ADs existentes (AD-004 CORS, AD-012 região/posse branch→ambiente). Pendências de verificação contra o código repassadas a Round 2.
