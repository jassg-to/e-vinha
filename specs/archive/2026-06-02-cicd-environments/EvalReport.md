# Eval Report: CI/CD — `develop`/`test`/`main`, projeto `test-evinha`, GitHub Environments

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Feature de infra/CI-CD: quase não toca código de aplicação (workflows, environments, IAM, projeto Firebase novo, DNS, docs). Os 35 passos da spec estão `[x]` e `status.json` = `"complete"`.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (`firebase emulators:exec` + `go test -p 1 -count=1`) | ✅ admin, almoco, middleware — todos `ok` |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ almoco `TestIntegration_*` `--- PASS`; admin com I/O real (cov 78.5%) |
| Backend coverage (com emulador, por pacote tocado) | ✅ admin 78.5%, almoco 84.0%, middleware 100% (todos ≥70%) |
| Frontend lint (`npm run lint`) | ✅ Prettier + ESLint limpos |
| Frontend svelte-check (`npm run check`) | ✅ 477 files, 0 erros / 0 warnings |
| Frontend build (`npm run build`) | ✅ limpo, adapter-static escreveu `build/` |
| Frontend tests (vitest) | ✅ 8 files, 71 testes passaram |
| E2E Playwright (smoke de submit) | ⚠️ N/A por spec (config/deploy puro) — **mas** suite e2e existente latentemente quebrada (ver F1) |
| Firestore rules (carregam no emulator) | ✅ emulador subiu com `firestore.rules`; sem mudança de schema/rule nesta feature |

> **Nota metodológica (false-red evitado):** o 1º run com `go test ./...` (sem `-p 1`) deu `FAIL` — admin e almoco rodam integration contra **o mesmo** emulador e colidem em paralelo. O canônico do repo é `go test -p 1 ./...` (justfile), que serializa os pacotes. Sob `-p 1 -count=1` (sem cache, sob emulador) tudo passa. Cache do `go test` **não** invalida por env de emulador → resultados `(cached)` foram descartados e refeitos com `-count=1`.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos do Architect existem e implementam o descrito: `deploy.yaml` (reusable validate→deploy, `environment: ${{ inputs.environment }}`), `test.yaml`/`prod.yaml` (callers finos, `secrets: inherit`), `preview.yaml` (PR base `main`, env `test`), `dev.yaml` deletado, `.firebaserc` (`test`/`prod`), env files, docs, `GITHUB_ENVIRONMENTS.md`, `STATE.md` AD-025. |
| COMPORTAMENTO | ✅ | Nenhum workflow dispara em push para `develop`; `test`→env test; `main`→env prod; PR→`main` roda checks + preview; PR closed→cleanup; sequência única parametrizada; valores via GitHub Environment (sem literais). |
| EDGE CASES | ⚠️ | `CORS_PREVIEW_PREFIX` só em test (prod omite, var vazia; guard em `main.go:73`) ✅; siteId `test-evinha` casa o prefixo ✅. **Mas:** referência residual a `evinha-dev` em código vivo (F1/F2/F3) — o edge case do Analyst ("referência residual tratada como bug") só foi totalmente fechado em `.claude/`+`CLAUDE.md`. |
| TESTS | ✅ | Sem método de service novo (feature de config). Suite existente passa integralmente sob emulador. |
| PADRÕES | ✅ | Single-auth (`DEPLOY_SA_KEY` alimenta gcloud auth + `firebaseServiceAccount` + ADC do `firebase deploy`); nomes de check `Archive gate`/`Backend`/`Frontend` inline e estáveis; reusable só no caminho de deploy (não nos contexts protegidos). |
| SEGURANÇA | ✅ | `preview`/`cleanup` dentro de `environment: test`; sem secret sufixado; sem credencial em log; rules inalteradas (sem coleção nova). |
| CONFIG | ✅ | `backend/.env.example` (`CORS_PREVIEW_PREFIX=https://test-evinha--`, FRONTEND_ORIGINS→testinha) e `frontend/.env.example`/`.env.development` repointados; secrets/variables dos environments documentados em `GITHUB_ENVIRONMENTS.md`; `FIRESTORE_EMULATOR_HOST`/`FIREBASE_AUTH_EMULATOR_HOST` cobertos pelo justfile. |
| NO EXTRAS | ✅ | Extensão de escopo (build de CI deixa de depender de `.env.[mode]` commitado; 8 `VITE_*` no `env:`) foi explicitamente sinalizada ao Critic e aprovada. Sem scope creep oculto. |
| E2E | ⚠️ | Spec declara N/A (sem superfície de browser nova) — gate manual da dona substituiu (Passo 15, validado). Porém o repoint do Passo 27 quebrou latentemente a suite e2e existente (F1). |

## Findings

### ⚠️ F1 — Suite e2e existente latentemente quebrada pelo repoint (Passo 27)
- **Onde:** `frontend/e2e/users.ts:7` → `export const PROJECT_ID = "evinha-dev";`
- **Consumido por:** `frontend/e2e/global-setup.ts:47`, `frontend/e2e/almoco-eventos.test.ts:19`, `frontend/e2e/almoco-produtos.test.ts:18` — todos montam URLs REST do emulador como `.../v1/projects/evinha-dev/...` para semear Auth/Firestore.
- **Problema:** o Passo 27 repontou `frontend/.env.development` para `VITE_FIREBASE_PROJECT_ID=test-evinha`. O app sob teste conecta o emulador com esse projectId (`firebase.ts:12` + `connectFirestoreEmulator`), namespace **`test-evinha`**. O seeding e2e escreve no namespace **`evinha-dev`**. Os emuladores Firestore/Auth particionam dados por projectId → os usuários/docs semeados ficam invisíveis para o app → login e guards por role falham. Regressão real, embora a feature não rode e2e.
- **Escopo:** fora do que o Passo 33b declarou (a validação dele cobria só `.claude/`+`CLAUDE.md`), mas é consequência direta do rename. Fix de uma linha: `PROJECT_ID = "test-evinha"`.

### ⚠️ F2 — Integration tests de backend com projectId de emulador `evinha-dev`
- **Onde:** `backend/internal/admin/service_integration_test.go:31`, `backend/internal/almoco/service_integration_test.go:30` → `firestore.NewClient(ctx, "evinha-dev", ...)`.
- **Problema:** referência ao projeto aposentado. **Funcionalmente inócuo** — cada teste semeia e lê no mesmo namespace `evinha-dev`, então passam sob emulador (confirmado nos sensores). Porém o Passo 33b atualizou `.claude/conventions/testing.md` para `test-evinha`, criando drift doc↔código.

### ℹ️ F3 — Comentário com URL de exemplo `evinha-dev` (cosmético)
- **Onde:** `backend/cmd/server/main.go:63` → comentário `// ... e.g. https://evinha-dev--pr-1-abc.web.app`.
- **Problema:** exemplo ilustrativo desatualizado num comentário. Zero impacto funcional.

> Observação: o grep de validação do Passo 33b (`-iE "evinha-dev|devinha\.jassg|..."` escopado a `.claude/`+`CLAUDE.md`) passou por construção — não cobria `backend/` nem `frontend/`. Por isso F1–F3 não foram pegos pela própria validação da task.

## Veredito

- [x] **PASS** — todos os critérios ✅, pronto para arquivar (após follow-up — ver abaixo)
- [ ] **PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados
- [ ] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder

> **Veredito original: PARTIAL PASS** (3 ⚠️/ℹ️ residuais). **Upgraded para PASS** após o follow-up de 2026-06-02 fechar F1–F3 e re-verificação independente confirmar.

**Resumo:** Os deliverables centrais da feature — deploy reusable parametrizado, GitHub Environments `test`/`prod`, SA única por ambiente, provisionamento de `test-evinha`, cutover ordenado de `evinha-dev`, rename `dev`→`develop`, preview retargeted — estão entregues e verificados em produção (status.json: deploy de prod verde, preview cycle verde, cutover concluído). Todos os sensores computacionais verdes sob emulador. Os 2 ⚠️ (+1 ℹ️) são **referências residuais a `evinha-dev`** em código de teste/comentário que escaparam do escopo declarado do Passo 33b; o único com impacto real é **F1** (quebra latente da suite e2e local). Nenhum ❌ nos deliverables da feature.

**Recomendação:** arquivar agora e tratar F1 como follow-up curto (uma linha em `users.ts`), opcionalmente junto F2/F3. F1 só morde quem rodar `just e2e` localmente — não afeta o CI de deploy nem prod.

---

## Follow-up aplicado (2026-06-02)

Os 3 findings foram corrigidos (referências residuais a `evinha-dev` → `test-evinha`):

- **F1** — `frontend/e2e/users.ts:7` `PROJECT_ID = "test-evinha"`. Alinha o namespace de seeding do e2e com o `VITE_FIREBASE_PROJECT_ID` do app (test-evinha) → seed e app voltam ao mesmo namespace do emulador.
- **F2** — `backend/internal/admin/service_integration_test.go:31` e `backend/internal/almoco/service_integration_test.go:30` → `firestore.NewClient(ctx, "test-evinha", …)`. Fecha o drift doc↔código com `testing.md`; inerte por construção (seed+leitura no mesmo namespace).
- **F3** — `backend/cmd/server/main.go:63` comentário de exemplo → `test-evinha--pr-1-abc.web.app`.

As referências a `evinha-dev` que **permanecem** (em `.claude/conventions/git-workflow.md`, `procedures/*.md`, `memory/baseline.md`) são **intencionais** — descrevem o projeto aposentado no contexto do cutover.

**Verificação:** `go vet ./...` ✅ + `go build ./...` ✅ (backend); `npm run lint` ✅ + `npm run check` (477 files, 0 erros) ✅ (frontend). Suite e2e local não rodada ao vivo nesta sessão (exige stack completa via `just all`); o fix de F1 é exatamente o prescrito pelo eval e casa com o projectId do app. **Gaps fechados → equivalente a PASS.**

### Re-verificação independente do avaliador (2026-06-02)

Contexto fresco, arquivos reais relidos (não a alegação do Coder):
- **F1** — `frontend/e2e/users.ts:7` = `test-evinha` ✅. Namespace de seeding alinhado com `VITE_FIREBASE_PROJECT_ID` do app.
- **F2** — grep `evinha-dev` em `backend/` retorna **zero** matches; ambos integration tests usam `firestore.NewClient(ctx, "test-evinha", …)` ✅.
- **F3** — `main.go:63` comentário = `test-evinha--pr-1-abc.web.app` ✅.
- **Sensor backend re-rodado sob emulador** (`firebase emulators:exec` + `go vet ./... && go test -p 1 -count=1 ./...`): admin `ok`, almoco `ok`, middleware `ok`, vet limpo — os integration self-contained passam com o novo namespace `test-evinha` (não só compilam).

Veredito confirmado: **PASS**. Pronto para arquivar.
