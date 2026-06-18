# specs/STATE.md — Ledger do projeto e-vinha (passado)

> **Este ledger é o registro do que já aconteceu:** decisões (AD), blockers (B), lições (L), o **mapa de mordidas concluídas** e o log de **Quick Tasks**. O trabalho **restante** vive em [specs/ROADMAP.md](ROADMAP.md) (futuro) — os dois são complementares: **STATE = passado, ROADMAP = futuro.** Quando uma mordida fecha, ela sai do ROADMAP e entra aqui.
> Append-mostly. Numeração estável (AD-001, B-002, L-003) — referenciável de qualquer lugar.
> Quando uma decisão é revisitada, NÃO renumera: adiciona um novo AD-NNN com `(supersedes AD-XXX)` e marca o antigo com `Superseded by AD-NNN em YYYY-MM-DD`.
> `CLAUDE.md` é canônico para stack, índice, invariantes que sangraram e convenções gerais; `conventions/X.md` é canônica para o domínio X; este ledger registra decisões com data e contexto. Inversão registrada em AD-020 (2026-05-25).
> Phase B do harness (AD-018) adicionou hooks Node .mjs que bloqueiam arquivamento de spec sem atualização aqui. O ritual agora é enforçado automaticamente. Phase C do harness (AD-019) adicionou enforcement local (lefthook) + CI gates em PR + branch protection assimétrica.
> Próxima entrada disponível: AD-037, B-001, L-007.

---

## Architectural Decisions (AD)

> Formato:
> ### AD-NNN: \<título curto\>
> **Data:** YYYY-MM-DD
> **Razão:** ...
> **Onde:** caminho de arquivo, PR ou commit

---

### AD-001: Backend layered — handler/service/types; actorUID sempre do middleware

**Data:** 2026-05-23
**Razão:** Separação de responsabilidades: handler fino (parse → service → encode), service dona de toda regra de negócio, types.go só structs. `actorUID` vem exclusivamente do `middleware.UIDFromContext(ctx)` — nunca do body — para evitar spoofing.
**Onde:** `backend/internal/` (todo domínio); `.claude/conventions/backend-go.md` §1 (Estrutura de pacotes/módulos) + §3 (Camadas — handler / service / types)

---

### AD-002: Escritas atômicas — mutação + audit no mesmo batch ou transaction

**Data:** 2026-05-23
**Razão:** Garantia de consistência: se o audit falhar, a mutação deve reverter. Duas escritas independentes criam audit órfão se a segunda falhar.
**Onde:** `backend/internal/admin/service.go`; `CLAUDE.md` "Invariantes que sangraram" (Mutação + audit no mesmo batch/transaction) + `.claude/conventions/backend-go.md` §6 (Escritas atômicas com audit)

---

### AD-003: PATCH payloads usam `json.RawMessage` (não `*string`) para semântica de null

**Data:** 2026-05-23
**Razão:** Necessário distinguir "chave ausente" (no-op) de "null explícito" (remover valor). `*string` não faz essa distinção; `json.RawMessage` permite checar `len(field) == 0` vs `string(field) == "null"`.
**Onde:** `backend/internal/admin/types.go: RolesPayload`; `.claude/conventions/backend-go.md` §7 (PATCH com `json.RawMessage`)

---

### AD-004: CORS hand-rolled em `cmd/server/main.go` (não `chi/cors`) — permanente

**Data:** 2026-05-23
**Razão:** O padrão `{siteId}--{channelId}-{hash}.web.app` dos preview channels é difícil de expressar em libs prontas sem regex sobre origin (risco de injeção). ~30 linhas auditáveis, zero dependência, zero surpresa de upgrade. `Access-Control-Max-Age: 3600` obrigatório.
**Onde:** `backend/cmd/server/main.go: corsMiddleware`; `.claude/conventions/backend-go.md` §8 (CORS hand-rolled)

---

### AD-005: SvelteKit `adapter-static`, sem SSR — permanente

**Data:** 2026-05-23
**Razão:** Firebase Auth + `onSnapshot` são inerentemente client-side. SSR exigiria session cookies + Admin SDK no servidor de frontend. Audiência interna (~5-50 usuários); SEO não importa. Firebase Hosting + estáticos é free tier; Cloud Run extra custaria US$5-30/mês sem ganho funcional.
**Onde:** `frontend/svelte.config.js`; `CLAUDE.md` "Invariantes que sangraram" (`adapter-static` permanente, sem SSR) + `.claude/conventions/frontend-svelte.md` §2 (SSR desabilitado — permanente)

---

### AD-006: Guards reativos exigem `if (browser)` E cobertura bidirecional

**Data:** 2026-05-23
**Razão:** `vite build` executa componentes em Node para gerar o shell estático — `goto()` server-side lança erro. Cobertura bidirecional evita usuário preso em tela de espera após receber acesso (o `onSnapshot` update precisa disparar redirecionamento de volta).
**Onde:** `frontend/src/routes/(app)/+layout.svelte`; `.claude/conventions/frontend-svelte.md` §3 (Guards reativos — `if (browser)` E cobertura bidirecional)

---

### AD-007: Logout segue ordem: `unsubscribeUserDoc()` → `signOut()` → `goto('/login')`

**Data:** 2026-05-23
**Razão:** Inverter a ordem dispara o `onSnapshot` com documento deletado — bug confuso de reproduzir. Cancelar listener primeiro previne estado inválido no store.
**Onde:** `frontend/src/routes/(app)/+layout.svelte`; `.claude/conventions/frontend-svelte.md` §4 (Ordem do logout — crítica)

---

### AD-008: Testes backend: unit sem emulator + integration em arquivo separado com `t.Skip`

**Data:** 2026-05-23
**Razão:** `emulator-skip-everywhere` custou ciclos repetidos em 4 rounds de eval. Tests de permissão/validação retornam antes de qualquer I/O — não precisam do emulator e não devem pular quando ele está offline.
**Onde:** `backend/internal/*/` — convenção de arquivo `*_integration_test.go` para tests com emulator; `.claude/conventions/testing.md` §1 (Regra de ouro — services nunca dependem do emulator)

---

### AD-009: Vite env precedence — `.env.development` sobrescreve `.env.local`; usar `.env.development.local` para overrides

**Data:** 2026-05-23
**Razão:** Comportamento contraintuitivo do Vite: `.env.development` (mode-específico) ganha de `.env.local` (genérico). Usar `.env.local` para overrides de dev causa comportamento inesperado no modo `development`. Foi a causa real do "login não funciona" em maio/2026.
**Onde:** `frontend/.env.development`, `frontend/.env.development.local` (gitignored); `CLAUDE.md` "Invariantes que sangraram" (`.env.development` ganha de `.env.local` no Vite) + `.claude/conventions/tooling.md` §3 (Vite env precedence — armadilha conhecida)

---

### AD-010: `mise` para pinning de runtimes; Java Temurin 21 obrigatório para Firestore emulator

**Data:** 2026-05-23
**Razão:** Emulator de Firestore é um JAR — exige JDK 17+ no PATH. Padronizar Temurin 21 via `mise` garante consistência entre devs e CI. Emulator de Auth é Node puro, não precisa de Java.
**Onde:** `mise.toml` (raiz); `.claude/conventions/tooling.md` §1 (mise para pinning de runtimes) + `.claude/conventions/firebase.md` §2 (Admin SDK — vars de env obrigatórias em dev local)

---

### AD-011: Backend Admin SDK exige vars de emulator em dev ou escreve silenciosamente em prod

**Data:** 2026-05-23
**Razão:** Sem `FIRESTORE_EMULATOR_HOST=localhost:8080` e `FIREBASE_AUTH_EMULATOR_HOST=localhost:9099`, o Admin SDK conecta no projeto real configurado em `FIREBASE_PROJECT_ID` — zero log, zero erro, writes saem para prod. `just api` injeta as duas vars automaticamente.
**Onde:** `justfile` recipe `api`; `CLAUDE.md` "Invariantes que sangraram" (Admin SDK silenciosamente escreve em prod sem vars de emulator) + `.claude/conventions/firebase.md` §2 (Admin SDK — vars de env obrigatórias em dev local)

---

### AD-012: CI/CD per branch — `dev.yaml`/`prod.yaml`/`preview.yaml`; região `northamerica-northeast2` permanente

**Data:** 2026-05-23
**Razão:** Cada branch é dono do seu environment. Região de Firestore é permanente (sem migração in-place) — escolha Montreal por compliance (dados CAD). Deploy job autentica duas vezes: Cloud Run SA primeiro (build/push/deploy), Firebase SA depois (firestore:rules/indexes).
**Onde:** `.github/workflows/dev.yaml`, `.github/workflows/prod.yaml`, `.github/workflows/preview.yaml`; `.claude/conventions/git-workflow.md` (branches → environments, deploy dual auth) + `.claude/conventions/firebase.md` §5 (security rules) + §6 (Região permanente)

---

### AD-013: Harness LLM setup phased em 3 sub-features

**Data:** 2026-05-23
**Razão:** Construir "camada por camada, do estável pro volátil". Fase A (esta) = conhecimento estável. Fase B = automação (hooks + agents). Fase C = CI quality gates. Dividir evita big-bang e permite validar cada camada antes da próxima.
**Onde:** `specs/harness-knowledge/Analyst.md` (Fase A), `specs/harness-automation/` (Fase B — backlog), `specs/harness-ci/` (Fase C — backlog)

---

### AD-014: Hook scripts em Node `.mjs` quando Fase B for implementada

**Data:** 2026-05-23
**Razão:** Node já está pinado via `mise.toml`. Cross-platform sem dependência nova. `.mjs` (ESM nativo) evita transpilação.
**Onde:** `.claude/hooks/` (a criar em Fase B); `specs/harness-knowledge/Analyst.md` "Open Questions"

---

### AD-015: Lefthook como framework de git hooks locais quando Fase C for implementada

**Data:** 2026-05-23
**Razão:** Binário Go único, cross-platform, sem dependência Python. Alternativas (Husky, pre-commit) exigem Node/Python respectivamente.
**Onde:** `lefthook.yaml` (a criar em Fase C); `specs/harness-knowledge/Analyst.md` "Open Questions"

---

### AD-016: GitHub Actions com runners hospedados (`ubuntu-latest`) apenas — permanente

**Data:** 2026-05-23
**Razão:** Self-hosted runners exigem infra, manutenção e são exclusão explícita do usuário. `ubuntu-latest` é suficiente para build+deploy deste projeto.
**Onde:** `.github/workflows/*.yaml`; `specs/harness-knowledge/Analyst.md` "Open Questions"

---

### AD-017: `conventions/` permite duplicação com `CLAUDE.md` como débito conhecido; trim deferido

**Data:** 2026-05-23
**Razão:** Trimar `CLAUDE.md` simultaneamente com a criação de `conventions/` multiplica o blast radius da spec (decidir o que move e o que fica em 10 lugares simultâneos). `CLAUDE.md` tem ~250 linhas — abaixo do limiar "gigante". Aceitar débito e voltar quando `conventions/` provar valor.
**Onde:** `specs/harness-knowledge/Architect.md` "Por que NÃO trimar CLAUDE.md nesta fase"; `CLAUDE.md` (arquivo canônico original)
Superseded by AD-020 em 2026-05-25

---

### AD-018: Fase B do harness — hooks Node .mjs + settings.json versionado

**Data:** 2026-05-24
**Razão:** DA-4 (archive gate detecta `mv`/`cp`/`mkdir` e Write para `specs/archive/` e verifica STATE.md via `git status --porcelain` + `git log --since=12h` antes de permitir), DA-5 (emulator guard bloqueia `go run ./cmd/server` sem `FIRESTORE_EMULATOR_HOST`), DA-7 (permissions baseline migradas de `settings.local.json` para `settings.json` versionado + consolidação de globs). Enforça rituais de conhecimento e proteção de prod automaticamente em vez de depender de instrução textual.
**Onde:** `.claude/hooks/spec-archive-gate.mjs`, `.claude/hooks/emulator-guard.mjs`, `.claude/settings.json`, `.claude/agents/README.md`

---

### AD-019: Fase C do harness — lefthook (pre-push) + CI quality gates (preview.yaml) + branch protection assimétrica

**Data:** 2026-05-24
**Razão:** Defesa em profundidade contra `--no-verify`, push via UI/web do GitHub e PR mergeado sem validação. Três pontos de enforcement: (i) hooks Claude Code (Fase B, AD-018) dentro da sessão; (ii) lefthook `pre-push` em qualquer `git push` — 5 hooks rodando em paralelo (archive-gate-mirror, gofmt, go vet, npm run lint, npm run check); (iii) GitHub Actions PR gate — 3 jobs novos (`Archive gate`, `Backend`, `Frontend`) executados antes de `build`/`preview` no `preview.yaml`. Pinning do lefthook via `mise.toml` (2.1.8). Lógica do archive gate extraída em `spec-archive-gate-range.mjs` compartilhado entre lefthook (paths via template `{push_files}` — sem stdin do git, 100% parallel-safe) e CI (paths via `git diff --name-only $MERGE_BASE..$HEAD` — `merge-base` evita falso-positivo quando o base branch avança independente).

Itens cobertos por esta AD:

- **(a) Concurrency strategy.** Top-level `concurrency: { group: preview-pr-${{ github.event.number }}, cancel-in-progress: true }` em `preview.yaml`. Runs em curso são cancelados quando o mesmo PR é re-pushado; economiza minutos GitHub-hosted. `preview.yaml` não toca Cloud Run (só Firebase Hosting channel), então não há serviço órfão por cancelamento. Comportamento desejado.
- **(b) PR-from-fork.** Secrets indisponíveis no evento `pull_request` de fork; jobs `archive-gate`/`backend`/`frontend` passam (não dependem de secrets), `build`/`preview` falham. Aceitável (projeto privado). Se aparecer contribuidor externo, solução nativa: Settings → Actions + Environments com required reviewers para fork PRs. Sem `pull_request_target`, sem código custom.
- **(c) Branch protection assimétrica — DEFERRED.** Plano original: `main` PR-only com 3 required checks; `dev` deliberadamente desprotegido. **Restrição descoberta no fechamento (2026-05-25):** repo é privado em conta GitHub free — branch protection rules só são enforçadas em repos públicos ou em planos Pro/Team/Enterprise. A API aceita o `gh api PUT`, mas a regra fica decorativa (não bloqueia merge nem push). Procedure `BRANCH_PROTECTION.md` preservada como referência para quando o tier subir ou o repo virar público. Defesa em profundidade efetiva no tier atual: lefthook pre-push (local) + status checks do `preview.yaml` (visíveis no PR, mas sem block automático de merge) + ritual humano de revisar checks antes do "Merge".
- **(d) Débito estrutural — Cloud Run sem preview por PR.** `preview.yaml` cria channel só para frontend (Firebase Hosting); backend continua sendo o serviço único `evinha-api` em `evinha-dev`. PR que mexe no backend só é testável isoladamente pushando para `dev` (sobrescreve a revisão única). Solução futura: revisões nomeadas com tag-based traffic routing nativo do Cloud Run, ou serviço Cloud Run efêmero por PR com cleanup no `closed`. Spec própria quando virar dor real.
- **(e) Débito menor — Artifact Registry sem GC.** Cada push para `dev`/`main` cria nova imagem `evinha-api:<github.sha>`. Storage cresce devagar (~50MB/revisão). Endereçar quando incomodar (lifecycle policy do Artifact Registry).
- **(f) Sem testes unitários para `spec-archive-gate-range.mjs`.** Consistência com Fase B (hooks também não testados); defesa em profundidade Phase B + lefthook + CI captura regressões. Suíte vira spec separada se bug real aparecer no gate.

**Onde:** `lefthook.yaml`, `.claude/hooks/spec-archive-gate-range.mjs`, `.claude/hooks/lefthook-prepush-archive-gate.mjs`, `.claude/hooks/lefthook-gofmt-check.mjs`, `.github/workflows/preview.yaml`, `.claude/procedures/BRANCH_PROTECTION.md`, `.claude/procedures/LOCAL_DEV.md`, `mise.toml`

---

### AD-020: Fase D do harness — trim de `CLAUDE.md`; conventions/ canônica por domínio; harness completo (supersedes AD-017)

**Data:** 2026-05-25
**Razão:** AD-017 deferiu o trim de `CLAUDE.md` argumentando que `conventions/` ainda não tinha provado valor. Durante as Fases B (AD-018) e C (AD-019), `conventions/` foi consultada de fato — os cross-refs entre `backend-go.md`, `firebase.md`, `tooling.md` e os ADs do `STATE.md` foram seguidos pelo Claude e pelo coder em incidentes reais. A duplicação entre `CLAUDE.md` (~255 linhas) e `conventions/` virou puro custo (toda atualização exige editar dois arquivos; contexto inicial inchado em toda sessão). Esta AD fecha o débito:
- `CLAUDE.md` reescrito para 60-100 linhas com 5 partes: header bridge, Stack e identidade, "Onde encontrar o quê" (índice semântico para conventions/), "Invariantes que sangraram" (4 regras inline — AD-002/AD-005/AD-009/AD-011 — escolhidas porque a ausência causa escrita silenciosa em prod, login quebrado, audit órfão ou migração impossível), Convenções gerais (pt-BR, datas, papéis, spec divergence, camada canônica).
- "Estrutura de rotas — Frontend" migrada do `CLAUDE.md` para `conventions/frontend-svelte.md` §1 (renumerou §1-6 atuais → §2-7).
- "Estrutura de pacotes — Backend" e "Permissões — checagem antes de qualquer I/O" migradas para `conventions/backend-go.md` como novas seções (correção pós-Critic: alegação inicial de que estavam em §2/§3 era falsa — §2 cobre só responsabilidades de camada; §3 cobre só UID provenance).
- `conventions/README.md` flipa status canônico: `conventions/X.md` é canônica para o domínio X; `CLAUDE.md` canônico apenas para os 5 escopos acima.
- Cross-refs ativos atualizados em `procedures/*.md`, `anti-patterns/README.md`, `agents/README.md`, 12 ADs do `STATE.md`, 1 comentário em `service_integration_test.go`. Specs arquivadas (snapshots) e specs ativas com refs semânticas (material-design) não tocadas — retenção da cláusula `if (browser)` dentro do invariant adapter-static no `CLAUDE.md` novo é o que mantém as 4 refs ativas válidas.

Esta é a **4ª e última fase** do harness (A=knowledge, B=automation, C=CI/gates, D=trim/canônico). Harness conforme `HARNESS_SETUP.md` está completo. Evoluções futuras viram features comuns.

**Onde:** `CLAUDE.md` (rewrite), `.claude/conventions/` (frontend-svelte.md §1, backend-go.md §1 + Permissões, README.md), `.claude/procedures/` (refs), `specs/STATE.md` (esta AD + AD-017 superseded marker), `backend/internal/admin/service_integration_test.go` (linha 19); spec em `specs/archive/2026-05-25-harness-knowledge-trim/`

---

### AD-021: m3-svelte fixado em v5 (`^5.15.5`), não v6 — para ficar no Vite 6

**Data:** 2026-05-27
**Razão:** O stylesheet base do m3-svelte (`misc/styles.css`) nunca tinha sido importado — só `tokens.css` (cores `--m3c-*`) entrava. Sem ele, os tokens de tipografia/shape/density (`--m3-font-*`, `--m3-util-density-term`) ficavam indefinidos e os componentes renderizavam com CSS quebrado; o sintoma visível era o `Select` do Painel Admin colapsando de altura e o label sobrepondo o valor. A v6 (instalada como `^6.0.4`) gera `styles.css` com `@function`/`@mixin`/`@apply`, que só compilam via o plugin `vite-plugin-functions-mixins` — e **todas** as versões publicadas desse plugin fazem peer em `vite@^7.2.4`. Adotar v6 corretamente exigiria upgrade major Vite 6→7 + `@sveltejs/vite-plugin-svelte` 5→6, tocando build/CI/dev/test. A v5.15.5 entrega o mesmo design com `styles.css` em **CSS puro** (variáveis comuns, zero `@mixin`), sem plugin novo e sem mexer no Vite; API dos 7 componentes usados (`Button`/`Card`/`Select`/`Checkbox`/`TextField`/`LoadingIndicator`/`SnackbarItem`) é compatível. Reavaliar quando o projeto subir para Vite 7 por outro motivo.

**Pegadinha de cor (token duality):** v5 e v6 nomeiam as cores diferente — **v6** lê `var(--m3c-<role>)` (hex), **v5** lê `rgb(var(--m3-scheme-<role>))` (triplet RGB). O `tokens.css` foi escrito para v6 (`--m3c-*`), e os componentes próprios do projeto também usam `--m3c-*` — então `tokens.css` **fica**. Mas os componentes do m3-svelte v5 precisam de `--m3-scheme-*`, que estavam ausentes → `rgb()` inválido → fundo transparente (sintoma: opções do `Select` aparecendo sem fundo/elevação ao abrir o popup). Fix: `scheme.css` gerado deriva todo `--m3c-*` (hex) em `--m3-scheme-*` (triplet) sob os mesmos seletores `[data-theme]` (toggle de tema preservado). Fonte única de verdade = hex no `tokens.css`; regenerar com `node scripts/gen-scheme.mjs` após editar cores. As 58 roles que a v5 lê estão 100% cobertas pelas 60 do `tokens.css` (cross-check no próprio script).
**Onde:** `frontend/package.json` (`m3-svelte: ^5.15.5`); `frontend/src/routes/+layout.svelte` (imports de `m3-svelte/misc/styles.css` + `recommended-styles.css` + `$lib/styles/scheme.css` via JS, não CSS @import — ver nota em `global.css`); `frontend/src/lib/styles/scheme.css` (GERADO — não editar à mão) + `frontend/scripts/gen-scheme.mjs` (gerador); comentário em `frontend/src/lib/styles/tokens.css` corrigido

---

### AD-022: justfile portável via `export` do just; vars de emulator globais por segurança

**Data:** 2026-05-29
**Razão:** O `justfile` prometia cross-platform (`set windows-shell` escolhe pwsh no Windows, `sh` fora), mas três recipes (`api`, `test`, `cover`) setavam env via `$env:VAR='...'` — sintaxe pwsh-only que quebra em `sh`. O CI não usa `just` (chama `go`/`npm` direto), então o justfile é só conveniência de dev local; ainda assim a portabilidade era furada. Fix: as vars de emulator viraram `export FIRESTORE_EMULATOR_HOST` / `export FIREBASE_AUTH_EMULATOR_HOST` no topo — o `export` é resolvido pelo próprio just, shell-agnóstico. Efeito colateral desejado: as vars passam a estar setadas em **todos** os recipes (inclusive `emulators`/`dev`, onde são inócuas — firebase CLI lê `firebase.json`, Vite ignora), reforçando AD-011 (impossível rodar `just api` sem elas e vazar pra prod). Separadores padronizados em `&&` (curto-circuita; evita rodar comando em diretório errado se `cd` falhar). Único pedaço Windows-específico que resta é o `set windows-shell`, que é o mecanismo de adaptação, não uma amarra.
**Onde:** `justfile`; reforça AD-011

---

### AD-023: Smoke e2e Playwright obrigatório para feature de browser; doutrina canônica em testing.md §7

**Data:** 2026-05-30
**Razão:** A feature `almoco-evento` passou por harden E eval (todos os sensores estáticos verdes: `go test`, svelte-check, build, unit Vitest) com o formulário de criação **100% quebrado** — nenhum teste renderizava o form nem disparava o submit, então a coerção `type="number" bind:value` → `number` (que faz `optionalInt`/`.trim()` estourar) ficou invisível. O smoke Playwright de submit pegou de primeira (ver L-001). Decisão: feature que toca fluxo de browser (rota/form/mutação via UI) exige um smoke e2e que exercita o **caminho feliz de mutação** (preenche → submete → asserta persistência), idempotente (cleanup da coleção no emulador via `Bearer owner`), com role semeado em `e2e/users.ts`. Smoke só-navegação/guard não conta como cobertura de mutação. A doutrina foi tecida nas 5 skills do SDD (architect decide aplica+escopo no Passo 2; critic/harden checam no plano; coder executa via `just e2e`; eval roda como sensor + critério 9) e canonizada em `testing.md` §7.
**Onde:** `.claude/conventions/testing.md` §7 (E2E Playwright — canônica); `.claude/skills/sdd-{architect,critic,harden,coder,eval}/SKILL.md`; smoke `frontend/e2e/almoco-eventos.test.ts`; lição L-001

---

### AD-024: Entidade de posse como subcoleção sem index; cópias de cascade não geram audit individual

**Data:** 2026-05-31
**Razão:** A mordida `almoco-produtos` modelou `Produto` (bebidas/sobremesas) como **subcoleção** `eventos/{id}/produtos/{produtoId}` em vez de coleção raiz com `eventoId` denormalizado — de-risca o mesmo padrão para Reservas e Cozinha, e mantém a cascade de exclusão trivial (deletar a subcoleção dentro da transação que deleta o evento). Duas decisões não-óbvias ficam registradas:

- **Sem index secundário.** `ListProdutos` faz `GetAll()` da subcoleção e ordena por `category`/`name` **em Go** (coleção pequena, dezenas de itens) — evita index composto `(category ASC, name ASC)`. A cópia de bebidas na criação do evento usa `Where("category","==","bebida")` (filtro de **igualdade em campo único**, sem index; não é collection-group query). `firestore.rules` permanece deny-all — subcoleção é Admin SDK only, o SPA refetch após mutação (sem `onSnapshot`).
- **Cópias de bebidas no `CreateEvento` NÃO geram audit individual** — exceção deliberada à granularidade usual do AD-002. As cópias são efeito colateral atômico do `"evento criado"` (já auditado); N audits de produto para uma ação que o usuário percebe como "criar evento" seria ruído. A atomicidade do AD-002 é preservada (cópias + audit do evento na **mesma** transação); o que se dispensa é a *entrada* de audit por cópia. Mutações diretas de produto (create/update/delete via API) seguem AD-002 normalmente: 1 mutação = 1 audit `entityType="produto"` na mesma tx.

**Onde:** `backend/internal/almoco/produto_service.go`, `produto_types.go`; `backend/internal/almoco/service.go` (`CreateEvento` cópia ~L197-228, `DeleteEvento` cascade ~L394-410); spec em `specs/archive/2026-05-31-almoco-produtos/` (Architect.md §Decisões 1-2 + Modelo de dados); reforça/ajusta AD-002

---

### AD-026: Comportamento assimétrico de estoque de produto vs capacidade de prato sob override (`force`) — Opção C

**Data:** 2026-06-05
**Razão:** A feature `reservas-base` introduz dois contadores distintos que se comportam de forma **diferente** sob `force: true` — não por descuido, mas porque têm semânticas distintas de sentinel:

- **Capacidade de prato** (`meatRemaining` / `veganRemaining`): pode ir **negativa** sob `force`. Negativo sinaliza excesso de venda; não há sentinel em negativo (−1 não tem significado especial aqui). Espelha EVT-019 (walk-in pools). Fórmula: `remaining -= Δ` (sem piso).

- **Estoque de produto** (`remaining`): tem o sentinel `−1 = ilimitado`. Sob `force`, aplica **piso em 0**: `remaining = max(0, remaining − Δ)`. Nunca fica negativo. Motivo: se `remaining` fosse a −1 por venda a descoberto (ex.: `remaining=0`, `force=true`, `quantity=1` → `−1`), o produto viraria *indistinguível* do estado "ilimitado" — bug silencioso no caso mais comum.

**Consequência operacional ("reembolso de venda a descoberto"):** ao cancelar ou editar-remover uma reserva que foi criada via `force` quando o produto estava em 0, a restauração é aditiva (`remaining += quantity`). O produto que estava em 0 sobe para, ex., +2. Isso é aceito como "reembolso de venda a descoberto" — reconciliação suave que o Caixa gerencia fisicamente. Não é dado errado; é o saldo real de unidades que foram prometidas a descoberto. Contabilidade precisa de venda a descoberto (contador dedicado por produto) fica para mordida futura.

**Implementação:** `reserva_service.go` — `CreateReserva` / `UpdateReserva` usam `max(0, remaining-Δ)` para produto `!= −1`; `DeleteReserva` restaura aditivo só para produto que existe E `remaining != −1`. `remaining = −1` nunca é tocado em nenhuma operação (PRD-005/007 preservados intactos).

**Onde:** `backend/internal/almoco/reserva_service.go` (Create/Update/Delete); `docs/business-rules/almoco-fraterno/reservas.md` (BR-ALM-RSV-002, 008, 017, 026 atualizados com Opção C); `specs/reservas-base/Architect.md` decisões 5 e 9.

---

### AD-025: Três estágios `develop`/`test`/`main`; deploy reusable + GitHub Environments; SA única por ambiente; `test-evinha` substitui `evinha-dev` (supersede parcial de AD-012)

**Data:** 2026-06-01
**Razão:** A mordida `cicd-environments` atacou dois problemas do CI/CD bootstrap (AD-012): duplicação ~90% entre `dev.yaml`/`prod.yaml`, e a branch de trabalho disparando deploy a cada push (atrita com o ritmo semanal do JASSG, mudanças em teste por períodos longos). Cinco mudanças, registradas porque divergem do AD-012:

- **Três estágios de branch.** `dev` renomeada para `develop` (playground puro — nenhum workflow dispara); nova branch `test` (gate de staging, push deploya); `main` (prod). Promoção canônica linear `develop → test → main`, convenção não-travada (`test` aceita push direto). `main` segue o único PR-gated (enforcement DEFERRED, tier free).
- **Deploy reusable parametrizado por ambiente.** A sequência única (validate → build/push Docker → Cloud Run → firestore rules/indexes → Hosting) vive em `deploy.yaml` (`on: workflow_call`, input `environment`). `test.yaml`/`prod.yaml` são callers finos (`secrets: inherit`). Os 3 checks de branch protection (`Archive gate`/`Backend`/`Frontend`) ficam **inline** em `preview.yaml` — extrair para reusable renomearia o context para `caller / job` e quebraria a regra.
- **GitHub Environments `test`/`prod` como fonte única dos valores por-ambiente.** Mesmos *nomes* de secret/variable, valores distintos; o job `deploy` declara `environment: ${{ inputs.environment }}` e o GitHub resolve. As 8 `VITE_*` do build são **todas obrigatórias** no bloco `env:` (vite build sem `--mode` cai em `production` e carregaria `.env.production`/prod como base).
- **SA única de deploy por ambiente** (`evinha-deploy@<project>`, união dos papéis) substitui o par `evinha-cicd@`/`evinha-hosting@` + o passo de re-auth (supersede do dual-auth do AD-012/git-workflow §3). As duas SAs já coexistiam na mesma fronteira de confiança.
- **`test-evinha` (testinha.jassg.ca) substitui `evinha-dev` (devinha.jassg.ca)**, provisionado do zero (sem migração de dados), mesma região permanente `northamerica-northeast2`. Cutover ordenado: `evinha-dev` só apagado após gate de validação manual. **Posse exclusiva branch→ambiente e região permanente (AD-012) preservadas.**

**Onde:** `.github/workflows/deploy.yaml` (novo), `test.yaml` (novo), `prod.yaml` (caller), `preview.yaml` (retarget test-evinha + trigger `branches:[main]`); `dev.yaml` deletado. `.firebaserc` (alias `test`). `.claude/conventions/git-workflow.md` §1-§5 (reescrito) + `firebase.md` §5; `.claude/procedures/GITHUB_ENVIRONMENTS.md` (novo runbook), `BRANCH_PROTECTION.md`, `FIRESTORE_BOOTSTRAP.md`, `FIREBASE_AUTH_SETUP.md`. Spec em `specs/cicd-environments/`. Supersede parcial de AD-012 (dedup + dual→single auth + dev→develop/test); preserva posse branch→ambiente e região permanente.

### AD-027: `reservas-modos` — classificação dine-in/takeout por estrutura; `float64` para capacidade; `infantil` pesa 0.5

**Data:** 2026-06-06
**Razão:** A feature `reservas-modos` substituiu a representação `(type, mode, adults, children)` por `(type, categoria, quantidade)`, onde `categoria ∈ {adulto, infantil, pote, takeout-completo}`. Três decisões não-óbvias registradas:

- **Dine-in/takeout é estrutural, não validação.** `isDineIn(cat) bool` classifica `{adulto, infantil}` como dine-in e `{pote, takeout-completo}` como takeout. Não existe categoria `infantil` em takeout — a regra anterior "infantil proibido em takeout" virou impossibilidade estrutural do modelo. Nenhuma validação necessária; a própria enum garante.
- **`meatRemaining`/`veganRemaining` viram `float64` (Firestore `double`).** `infantil` pesa 0.5 por unidade (`categoriaWeight("infantil") == 0.5`, demais `== 1.0`), então o delta de capacidade pode ser fracionário (ex.: 1 prato infantil tradicional consome 0.5 de `meatRemaining`). Os campos eram `int64` — migrados para `double` no Firestore. `toFloat64(v interface{})` no backend trata ambos (`float64` + `int64` legado) para backward compat durante reset do emulador.
- **`infantil` pricing: `precoPresencial / 2` (divisão inteira, floor).** _(superseded por AD-028)_ Preço 1501 → meia-entrada = 750 (não 750.5). Testado em `TestAPagar_InfantilFloor` (regressão R2-B2).

**Onde:** `backend/internal/almoco/reserva_service.go` (`categoriaWeight`, `isDineIn`, `capacityDelta`, `aPagar`, `validateReservaPayload`); `backend/internal/almoco/reserva_types.go` (`ReservaItem.Categoria`/`Quantidade`); `backend/internal/almoco/types.go` (`MeatRemaining`/`VeganRemaining float64`); `backend/internal/almoco/service.go` (`toFloat64`, `CreateEvento`/`UpdateEvento`); `frontend/src/lib/types.ts` + `api.ts` + `ReservaItemsEditor.svelte`; `docs/business-rules/almoco-fraterno/reservas.md` + `eventos.md` + `caixa.md`; spec em `specs/reservas-modos/`.

---

### AD-028: `preco-infantil` — pricing infantil independente; renomeação de vocabulário de preços

**Data:** 2026-06-07
**Razão:** A feature `preco-infantil` eliminou o vínculo matemático entre `precoInfantil` e `precoAdulto` introduzido em AD-027, e renomeou os três campos de preço existentes para alinhar com o vocabulário de categorias. Duas decisões registradas:

- **`precoInfantil` é campo independente, sem floor/derivação.** O AD-027 havia definido `infantil pricing = precoPresencial / 2` (divisão inteira). Essa regra é **removida**: `precoInfantil` passa a ser configurado explicitamente pelo coordenador no documento do evento, exatamente como os demais preços. `aPagar("infantil") = quantidade × evento.precoInfantil` — sem floor, sem divisão, sem qualquer vínculo numérico com `precoAdulto`. `TestAPagar_InfantilFloor` removido; `TestAPagar_InfantilIndependente` adicionado (prova: `precoAdulto=2500`, `precoInfantil=1000` → aPagar 1 infantil = 1000, não 1250). Supersede **apenas** o terceiro bullet do AD-027 (pricing infantil); os outros dois bullets (dine-in/takeout estrutural; `float64`/peso 0.5) permanecem válidos.
- **Renomeação de vocabulário de preços (3 campos).** Os campos antigos do evento usavam nomes inconsistentes com as categorias de item; os novos nomes são homônimos exatos: `precoPresencial → precoAdulto`, `precoTakeoutSoPote → precoPote`, `precoTakeoutCompleta → precoTakeoutCompleto`. Chaves Firestore, structs Go, payloads, types TypeScript, labels de UI e seeds de e2e foram todos atualizados de forma sincronizada — dessincronia entre `eventoData()` / `snapToEvento()` / seeds e2e causaria preço=0 silencioso em runtime.

**Onde:** `backend/internal/almoco/types.go` (structs + payloads); `backend/internal/almoco/service.go` (`eventoData`, `snapToEvento`, loops de validação, `pickInt` de cópia, bloco PATCH); `backend/internal/almoco/reserva_service.go` (`aPagar` — `case "infantil"` sem `/2`); todos os `*_test.go` do pacote `almoco`; `frontend/src/lib/types.ts` + `api.ts`; `frontend/src/routes/(app)/almoco/eventos/` (3 páginas); `frontend/e2e/` (4 arquivos de smoke); `docs/business-rules/almoco-fraterno/eventos.md` (EVT-003, EVT-021, EVT-022); `docs/business-rules/almoco-fraterno/reservas.md` (RSV-009). Spec em `specs/preco-infantil/`.

---

### AD-029: Endpoint de divisão serve dois contextos com semântica de check-in distinta; `divisao` atual é estrutural (tela de reserva); fluxo do caixa (#5) adiado

**Data:** 2026-06-08
**Razão:** A correção `caixa-divisao` (2026-06-08) descobriu que o **mesmo** endpoint de divisão (`POST /eventos/{id}/reservas/{reservaId}/divisao`) atende dois contextos de produto com semântica de `checkedInAt` **diferente** — e a implementação original (`divisão 1..3`) cravou o comportamento errado no único contexto ligado hoje:

- **Tela de reserva** (planejamento — único contexto ligado hoje): a divisão é **estrutural** (reparte itens/produtos/`extraCharge`/pagamentos) e **não gera nem altera check-in**. A nova reserva **herda o `checkedInAt` da original** (inclusive `null`); a original mantém o seu inalterado. Codificado como `BR-ALM-RSV-026`.
- **Tela de caixa** (dia do evento — mordida #5, ainda **não existe**): a divisão acontece *durante o check-in da onda que chega*, então a nova recebe `checkedInAt = agora`. Permanece descrito por `BR-ALM-RSV-022` e `J14` (`journeys-caixa-feijoada.yaml`) — **não tocados** por esta correção.

A correção foi cirúrgica: `split_service.go` lado direito (nova) trocou `CheckedInAt: &now` por `CheckedInAt: orig.CheckedInAt`; `now` segue em `CreatedAt`/`UpdatedAt` (criação ≠ check-in). 2 integration tests de `checkedInAt` invertidos (nova herda, não recebe `now`) → `--- PASS`. BR-ALM-RSV-026 adicionada como contraponto explícito de BR-ALM-RSV-022.

**Decisão de design adiada para a #5 — RESOLVIDA por `caixa-split` (2026-06-14):** a dualidade latente foi resolvida com a flag `checkInNova bool` no `SplitReservaPayload`. Quando `true` (acionado pelo caixa via `?de=caixa`), a nova reserva recebe `checkedInAt = agora`; quando `false`/ausente (contexto de planejamento), herda da original (BR-RSV-026). O endpoint agora tem comportamento explícito para ambos os contextos. AD-029 fechada — sem ambiguidade residual.

**Onde:** `backend/internal/almoco/split_service.go` (lado direito da nova, ~L386); `backend/internal/almoco/split_integration_test.go` (`TestIntegration_SplitReserva_CheckedInAt{Null,}OriginalPreserved`); `docs/business-rules/almoco-fraterno/reservas.md` (BR-ALM-RSV-026 + nota de contexto após BR-ALM-RSV-022; BR-019..022 e J14 intocados). Spec em `specs/archive/2026-06-08-caixa-divisao/`. Reforça AD-002 (2 audits na mesma tx, inalterado).

---

### AD-032: Ajuste automático das pools de walk-in nas transações de reserva + migração `*int`→`*float64`

**Data:** 2026-06-12
**Razão:** Feature `caixa-walkin-decremento` fecha o laço entre as operações do caixa (criar/editar/cancelar reserva) e as pools de walk-in da cozinha. Motivações da decisão: (1) `infantil = 0.5` (peso de capacidade — BR-ALM-EVT-009) torna as pools fracionárias, exigindo `*float64` em vez de `*int`; (2) o ajuste acontece na **mesma transação** que já atualiza `meatRemaining`/`veganRemaining` e grava o audit (AD-002) — sem escrita separada, sem risco de audit órfão; (3) a pool nunca bloqueia a operação (BR-ALM-EVT-019), pode ir a negativo (overbooking) — contador informativo, não gate; (4) o stepper da cozinha passa a saltar para o próximo inteiro na direção do clique com piso em zero, normalizando pools fracionárias/negativas vindas do caixa num clique. Alternativa descartada: endpoint dedicado de decremento/incremento de pool — duplicaria a lógica de capacidade já nas transações de reserva.
**Onde:** `backend/internal/almoco/types.go` (3 pools `*float64`); `backend/internal/almoco/service.go` (`toFloat64Ptr` + `snapToEvento`, removido `toIntPtr`); `backend/internal/almoco/pools_service.go` (`UpdatePoolsPayload` `*float64`); `backend/internal/almoco/reserva_service.go` (helpers `dineInWeightByType`/`walkinPoolUpdates` + fio em `CreateReserva`/`UpdateReserva`/`DeleteReserva`); `frontend/src/routes/(app)/almoco/cozinha/+page.svelte` (stepper snap); `frontend/src/routes/(app)/almoco/caixa/+page.svelte` (chips pool-chip--over/--fechado). Testes: `walkin_pool_test.go` (unit puro) + `reserva_walkin_integration_test.go` (integração emulador). Descarte de dados: `eventos` no `test-evinha` (`firebase firestore:delete eventos -r --force --project test`). Spec em `specs/archive/2026-06-12-caixa-walkin-decremento/`.

---

### AD-033: `pagamentos-lista-edicao` — lista visível + revogar/editar com concorrência otimista (posicional + 2 tokens)

**Data:** 2026-06-12
**Razão:** Feature `pagamentos-lista-edicao` fecha o `payments[]` append-only tornando cada pagamento visível e corrigível. Três decisões não-óbvias:

- **`Payment` permanece `{method, amount}` sem ID.** Who/when vive no audit; adicionar ID mudaria o shape persistido sem ganho operacional. A lista exibe apenas o par método + valor.
- **Identidade posicional (`{index}` na URL) + dois tokens de concorrência.** Como `Payment` não tem ID, o alvo é identificado por posição. Para detectar a race "dois operadores editando os pagamentos da mesma reserva" (requisito explícito), cada operação carrega no body: `expected: {method, amount}` (valor esperado na posição) e `expectedCount` (tamanho esperado do array). Dentro da `RunTransaction`, backend verifica três condições em série: `len(payments) == expectedCount`, `index` em range, `payments[index] == expected`. Qualquer divergência → **409** sem mutar. Os dois tokens são complementares: `expectedCount` pega add/remove concorrente (inclusive dois value-idênticos onde um foi removido e a contagem encolheu); `expected[index]` pega edição in-place ou deslocamento posicional com contagem preservada.
- **`PaymentList.svelte` componente burro.** Emite `onrevoke(index, expected, expectedCount)` e `onedit(index, expected, expectedCount, novo)`; as páginas (`caixa` e `reservas`) fazem a chamada de API + snackbar + atualização de estado. Presente nas duas superfícies: no caixa dentro da área expandida (acima do `PaymentForm`, realtime `onSnapshot`); nas reservas dentro do `.item-pagamento` quando `pagandoReservaId === r.id`.

Fase 5 (`sdd-eval`): PARTIAL PASS — 4 ⚠️ de cobertura de teste (sem blockers funcionais); núcleo de contrato/comportamento/segurança/padrões ✅.

**Onde:** `backend/internal/almoco/reserva_types.go` (`RevokePaymentPayload`/`EditPaymentPayload`); `backend/internal/almoco/reserva_service.go` (`RevokePayment`/`EditPayment`); `backend/internal/almoco/handler.go` (DELETE/PATCH `…/pagamentos/{index}`); `frontend/src/lib/components/PaymentList.svelte`; `frontend/src/lib/api.ts` (`revokePayment`/`editPayment`); `frontend/src/routes/(app)/almoco/caixa/+page.svelte` + `reservas/+page.svelte`. Spec em `specs/archive/2026-06-12-pagamentos-lista-edicao/`.

---

### AD-031: Endpoint dedicado `PATCH /almoco/eventos/{id}/pools` separado do PATCH de evento

**Data:** 2026-06-10
**Razão:** Feature `cozinha-walkin` precisa editar os 3 walk-in pools (`tradicionalWalkinRemaining`, `simplesWalkinRemaining`, `veganWalkinRemaining`) sem exigir o payload completo de `UpdateEvento`. Endpoint separado mantém contratos menores, auditoria específica ("pools de walk-in atualizadas") e permite validação própria (≥0, pelo menos 1 campo). Alternativa descartada: adicionar os campos ao `UpdateEventoPayload` existente — misturaria semânticas distintas e poluiria o payload de edição de preço/data com campos de estado intra-dia.
**Onde:** `backend/internal/almoco/pools_service.go` (`UpdatePools`); `backend/internal/almoco/handler.go` (rota + handler); `backend/internal/almoco/service.go` (`eventoData` + `snapToEvento` + helper `toIntPtr`); `backend/internal/almoco/types.go` (3 campos `*int` em `Evento`). Testes em `pools_service_test.go`, `pools_handler_test.go`, `pools_integration_test.go`.

---

### AD-030: Primeira leitura realtime via JS SDK além de `users/{uid}` — `onSnapshot` em `eventos/{id}/reservas`

**Data:** 2026-06-08
**Razão:** Feature `caixa-tabela` (mordida #5) requer atualização em tempo real das reservas na tabela do Caixa. `firestore.rules` (até então deny-all exceto `users/{uid}`) ganhou um novo `match /eventos/{eventoId}/reservas/{reservaId}` com **read** para usuário autenticado com `roles.almoco != null`; **write permanece negada** (toda mutação passa pelo Admin SDK via backend, que ignora rules). O padrão de listener espelha `userDoc.ts` mas diverge no `onError`: não força `signOut` (a subcoleção de reservas ≠ autoridade de validade de sessão; o `userDoc.ts` listener é quem desloga em caso de token revogado). Extração do helper `toIso`/`toIsoOrNull` para `frontend/src/lib/firestoreTime.ts` (terceira coleção a usar o padrão — N2, CriticReview).
**Onde:** `firestore.rules` (match eventos/reservas); `frontend/src/lib/realtime/reservas.ts` (`subscribeReservas`); `frontend/src/lib/firestoreTime.ts` (toIso compartilhado); `.claude/conventions/firebase.md` §3 + §5 + §7 (atualizado). Spec em `specs/caixa-tabela/`.

---

### AD-035: Flag `fundoFinalIncluiInicial` + acordeon no painel de Fundo de Caixa

**Data:** 2026-06-15
**Razão:** A operadora do caixa reportou dois problemas na feature `fundo-caixa` (concluída 2026-06-14): (1) o painel ocupa espaço mesmo quando não está conciliando — pediu poder recolhê-lo; (2) a fórmula original da Diferença (`final−inicial−Σdinheiro`) estava **errada para o fluxo real da casa**: o troco vem de outro caixa e é devolvido em notas grandes antes da contagem final, então na contagem final o fundo inicial **já não está** na gaveta. Nesse caso a fórmula correta é `final − Σ dinheiro`. A escolha é por-evento porque depende de como a gaveta foi operada no dia.

**Decisão:**
1. **Acordeon no `FundoCaixaPanel`** — `$state<boolean>` local (`expandido = true` default), sem persistência (estado efêmero de UI, não gera audit, não vai ao Firestore). Cabeçalho vira `<button aria-expanded={expandido}>` que alterna. Recolher não descarta rascunho de contagem (draft vive em `$state` independente do `{#if}` de visibilidade). Sem `localStorage` — sem complexidade de SSR build (AD-005) sem ganho para audiência interna.
2. **Campo `fundoFinalIncluiInicial bool`** no doc `eventos/{id}` — zero-value `false` = "não inclui" (default exato pedido pela dona). Leitura: `bool` Go coalesce ausente→false; `Boolean()` TS idem. Sem migração — eventos antigos sem o campo são lidos como false, o que corrige a exibição (estado atual do emulador passa a "confere" sob a nova fórmula). Campo em `eventoData` e `snapToEvento` garante R2 (UpdateEvento não apaga).
3. **`FundoCaixaPayload` ganha `FundoFinalIncluiInicial *bool`** — guard "≥1 campo" relaxado para exigir os **três** nil, não dois. Payload viaja no mesmo endpoint `PATCH /fundo-caixa` (AD-031); herda a transação + audit `"fundo de caixa contado"` (AD-002). Save imediato no toggle (sem draft/dirty-guard para a flag — booleano único, sem risco de clobber diferente das contagens com 10 campos).
4. **`calcularDiferenca` ganha `incluiInicial: boolean`** obrigatório — dois ramos:
   - `false` (default): `esperado = totalConta(final)`, `completo = final !== null` (inicial opcional)
   - `true` (inclui): `esperado = totalConta(final) − totalConta(inicial)`, `completo = inicial !== null && final !== null`
5. **Rótulos condicionais na UI** — "Variação física (final − inicial)" (inclui) vs "Fundo final" (não inclui); mensagem de parcial contextual ao modo.

BRs tocadas: modifica BR-ALM-CXA-015 (fórmula condicional); adiciona BR-ALM-CXA-018 (flag de inclusão, default não inclui).
**Onde:** `backend/internal/almoco/types.go` + `service.go` + `fundo_caixa_service.go` + testes; `frontend/src/lib/types.ts` + `api.ts` + `realtime/evento.ts` + `fundoCaixa.ts` + `FundoCaixaPanel.svelte` + `fundoCaixa.test.ts` + `e2e/fundo-caixa.test.ts`; `docs/business-rules/almoco-fraterno/caixa.md`.

---

### AD-036: Remoção de `reservationsOpen` + modelo de fechamento derivado + surfacer de vagas

**Data:** 2026-06-16
**Razão:** `reservationsOpen` nascia `true` na criação e era imutável — nenhum payload o alterava, nenhuma tela o ligava. O gate `!ev.ReservationsOpen → 409 "reservas encerradas"` em `CreateReserva` era código morto. Manter um campo paralelo à contagem (`remaining`) criava risco de inconsistência sem benefício de produto.

**Decisão:**
1. **Campo `reservationsOpen` removido** de toda a stack: struct Go `Evento`, `snapToEvento`, `CreateEvento`, `eventoData`, type TS `Evento`, `normalizeEvento`, fixtures de teste unitário (`apagar.test.ts`, `split.test.ts`) e todos os seeds e2e (10 arquivos).
2. **Gate morto removido** — `if !p.Force && !ev.ReservationsOpen { 409 }` em `CreateReserva`. O motivo de conflito "reservas encerradas para este evento" deixa de existir. Rota `POST /almoco/eventos/{id}/reservas` continua retornando 409 só para capacidade esgotada e duplicidade.
3. **Fechamento é sempre derivado de `remaining == 0`** (EVT-008), não de campo persistido. Carne e vegana fecham independentemente. Override do caixa (`force`) permanece para capacidade esgotada (EVT-012/013).
4. **Surfacer de vagas para o Reservador** — novo componente compartilhado `VagasRestantes.svelte` (read-only, mobile-first): recebe `meatRemaining`/`veganRemaining`, renderiza par de chips com estado "esgotada" (`≤ 0`), exibe valor real inclusive negativo, formatação canadense (ponto decimal). Usado em dois lugares: header da lista de reservas (`reservas/+page.svelte`) e topo do form de nova reserva (`reservas/novo/+page.svelte`).
5. **Migração: nenhuma.** Documentos de evento já gravados com `reservationsOpen` continuam válidos — `snapToEvento` para de ler o campo (campo órfão inócuo). Prod nunca teve `reservationsOpen: false`.
6. **Jornada:** EVT-011 e EVT-014 marcados como descartados em `docs/business-rules/almoco-fraterno/eventos.md`.

**Onde:** `backend/internal/almoco/types.go` + `service.go` + `reserva_service.go` + `reserva_integration_test.go` + `reserva_walkin_integration_test.go` + `service_integration_test.go`; `frontend/src/lib/types.ts` + `realtime/evento.ts` + `apagar.test.ts` + `split.test.ts` + `components/VagasRestantes.svelte` + `components/VagasRestantes.test.ts` + `routes/.../reservas/+page.svelte` + `routes/.../reservas/novo/+page.svelte` + `e2e/reservas.test.ts` (+ 9 outros seeds e2e); `docs/business-rules/almoco-fraterno/eventos.md`.

---

### AD-037: Biblioteca de primitivas UX mobile-first — identidade visual JASSG + 10 componentes

**Data:** 2026-06-17
**Razão:** A app nasceu sem sistema de design consistente (cores hardcoded, sem primitivas reutilizáveis, targets touch sub-44px, sem estados vazios padronizados). A feature `ux-ui-mobile-first` estabelece a fundação visual e de interação.

**Decisão:**
1. **Identidade visual JASSG** — paleta hand-authored ancorada em `primary #1B6584` (azul corporativo), `primary-container #BDD4E8`, `tertiary #E8C040` (dourado acento). Token system completo (122 roles `--m3c-*` em `tokens.css`). Zero hex literal nas folhas de estilo dos componentes.
2. **10 primitivas reutilizáveis** em `src/lib/components/`: `EmptyState`, `LoadingFeedback`, `StatusBadge`, `NavBack`, `TouchTarget`, `PaymentBadge`, `ReservaCard`, `UserRoleControl`, `AuditFilter`, `WalkinControl`. Todas cobertas por Vitest.
3. **Alvo tocável mínimo:** 44px geral; 48px para controles de incremento/decremento. `TouchTarget.svelte` como wrapper canônico.
4. **Material Symbols subset** declarado em `app.html &text=` — ligature nova exige atualização no mesmo passo (falha visual, não de build).
5. **Split-panel no login** — painel esquerdo de identidade JASSG + painel direito de autenticação.
6. **Splash screen inline** — `logo-mandala.svg` + animação CSS puro, sem dependência de componente de loading.
7. **Aplicação por tela:** todas as rotas de `(app)/almoco/*` e `(app)/admin/*` atualizadas com `NavBack`, `EmptyState`, `LoadingFeedback`, `PaymentBadge` (caixa), `UserRoleControl` + `StatusBadge` (admin), `AuditFilter` + carga default (auditoria).

**Cross-ref:** AD-005 (adapter-static permanente), AD-006 (logout order), AD-020 (convenção canônica), docs/ux/component-inventory.md.

---

### AD-034: Route group `(print)` para páginas standalone print-focused — guard de auth próprio, sem AppBar

**Data:** 2026-06-14
**Razão:** A feature `folha-takeout` (mordida #6) precisa de uma folha de impressão sem o chrome do app (AppBar/navegação). O `(app)/+layout.svelte` renderiza a AppBar para todos os filhos, então uma página print-focused não pode viver dentro de `(app)`. Criado o grupo irmão **`(print)`** — primeiro route group lado-a-lado com `(app)` — com seu próprio `+layout.svelte` que faz **só** o gate de auth (render gateado até `userDoc !== null`; `if (browser)` no `goto` reativo — AD-005/AD-006), sem AppBar, sem escape-hatch, sem redirect de `/espera`; e `(print)/almoco/+layout.svelte` que espelha o guard de papel `roles.almoco` do `(app)/almoco/+layout.svelte` (defesa em profundidade sobre a regra de leitura de AD-030). Três fatos não-óbvios que tornam o padrão viável:

- **Stores são singletons module-level.** `authStore` (`auth.ts`) e `userDocStore` (`userDoc.ts`) iniciam os listeners no import (top-level), não em `(app)/+layout`. O grupo `(print)` herda a subscription só por importar as stores — sem reconfiguração, sem janela em que a folha aparece antes do perfil resolver.
- **Route groups coexistem por leaf path.** `(print)/almoco/folha-takeout` resolve para `/almoco/folha-takeout` (grupos não aparecem na URL) e não colide com `(app)/almoco/*` porque o leaf path difere — confirmado no `npm run build` (sem rota ambígua/duplicada). Mantém `adapter-static` permanente (AD-005); o fallback SPA torna a rota alcançável sem `+layout.ts` extra.
- **Nova aba via âncora, não `goto`.** Pontos de entrada (card no hub do Almoço + link no cabeçalho do Caixa) abrem a folha com `<a target="_blank" rel="noopener">` — clique direto não é bloqueado por popup blocker e é SSR-safe (sem `goto` reativo nas entradas).

Leitura pura: nenhuma escrita Firestore, nenhum endpoint novo, nenhuma mudança de `firestore.rules`/indexes — reusa a regra de leitura de `eventos/{id}/reservas` (AD-030) e o helper de normalização. `fetchReservasOnce` (carga única via `getDocs`) em vez de `onSnapshot`: a folha é instantâneo de início de dia (botão Atualizar é o refresh). Padrão reusável para futuras folhas de impressão.
**Onde:** `frontend/src/routes/(print)/+layout.svelte` + `(print)/almoco/+layout.svelte` + `(print)/almoco/folha-takeout/+page.svelte`; `frontend/src/lib/folhaTakeout.ts` (derivação pura CXA-007..011) + `fetchReservasOnce` em `realtime/reservas.ts`; entradas em `(app)/almoco/+page.svelte` + `caixa/+page.svelte`; ligature `print` no subset de `app.html`. Smoke `frontend/e2e/folha-takeout.test.ts`. Spec em `specs/archive/2026-06-14-folha-takeout/`. Reusa AD-005/AD-006/AD-030. Padrão canonizado em `.claude/conventions/frontend-svelte.md` §1.

---

## Blockers (B)

> Formato:
> ### B-NNN: \<título\>
> **Data:** YYYY-MM-DD
> **O que trava:** ...
> **Por quê:** ...
> **Tentativas:** ...
> **Status:** open | resolved em YYYY-MM-DD

<!-- Exemplo (remover quando primeiro real entrar):
### B-001: Exemplo de blocker
**Data:** 2026-05-23
**O que trava:** ...
**Por quê:** ...
**Tentativas:** ...
**Status:** open
-->

---

## Lessons (L)

> Formato:
> ### L-NNN: \<título\>
> **Data:** YYYY-MM-DD
> **Contexto:** o que aconteceu
> **Lição:** o que aprendemos
> **Aplicação futura:** quando essa lição se aplica de novo

### L-001: Checks estáticos não provam UI funcional — form submit precisa de e2e

**Data:** 2026-05-30
**Contexto:** A feature `almoco-evento` foi marcada complete e passou por harden e eval com todos os sensores estáticos verdes (`go test`, svelte-check, build, unit Vitest). Mesmo assim, criar evento pelo formulário "Novo evento" quebrava sempre: `<TextField type="number" bind:value>` faz o Svelte coagir o valor para `number`, e o helper `optionalInt` chamava `.trim()` numa string que virava número (`str.trim is not a function`). Nenhum teste renderizava o form nem submetia, então o bug ficou invisível até o smoke Playwright de submit (escrito depois) pegá-lo de primeira.
**Lição:** `unit + svelte-check + build` verificam tipos, compilação e lógica pura — não renderizam o form nem disparam o submit. Para feature de UI com mutação, só um e2e que **submete e asserta persistência** prova que funciona; e2e só-navegação/guard dá falso conforto. Caso particular recorrente: inputs numéricos no Svelte (`type="number" bind:value`) entregam `number`, não string — quebra silenciosa em helpers string-based, invisível a check estático.
**Aplicação futura:** Toda feature que toca fluxo de browser. Operacionalizado em AD-023 (doutrina nas 5 skills do SDD + `testing.md` §7). Ao revisar/implementar form, conferir o tipo que cada `bind:value` entrega antes de tratá-lo como string.

---

### L-002: Provisionar projeto Firebase novo p/ a pipeline tem 3 gaps que o runbook não previa

**Data:** 2026-06-02
**Contexto:** No cutover da AD-025 (provisionar `test-evinha` + migrar prod), três coisas que pareciam feitas pelos 🐦 da dona travaram o 1º deploy / o login do preview, todas resolvíveis por CLI:
1. **`run.googleapis.com` não habilitada.** `FIRESTORE_BOOTSTRAP` só liga `firestore.googleapis.com`. O `gcloud run deploy` tentou auto-habilitar a API do Cloud Run e morreu com `AUTH_PERMISSION_DENIED` — a SA de deploy tem `run.admin` mas **não** `serviceusage.serviceUsageAdmin`, então não auto-habilita. Precisou `gcloud services enable run.googleapis.com` com a conta owner.
2. **Web App não registrado.** O Passo 9 criou o *site de Hosting* (`<proj>.web.app`), mas os 6 `VITE_FIREBASE_*` vêm de um **Web App registrado** (Firebase Management API `projects/<p>/webApps`), que é outra entidade. Sem ele, `webApps` retorna `{}` e não há config de SDK. Criado via API (`POST .../webApps` → poll LRO → GET `/config`).
3. **`.env.development` é dependência de build do preview.** O job `build` do `preview.yaml` roda `vite build --mode development` **sem `env:` block** → a config Firebase vem 100% do `.env.development` **commitado**. Repoint só no working tree não basta: o preview channel (hospedado em test-evinha) bakeava a apiKey do evinha-dev e dava `400 API key not valid` no login (referrer restriction da chave browser).
**Lição:** Provisionar um projeto Firebase novo para esta pipeline = Firestore **+ `run.googleapis.com`** + **Web App registrado** (não só Hosting site) + `.env.development` **commitado** com os valores do projeto-alvo. A SA de deploy não habilita APIs; isso é trabalho da conta owner no bootstrap. "API key not valid" num preview channel ≠ chave errada no secret — é a config bakeada no bundle apontando pro projeto errado (checar `git show HEAD:frontend/.env.development` e a apiKey no bundle servido).
**Aplicação futura:** Qualquer novo ambiente/projeto Firebase atrás de `deploy.yaml`/`preview.yaml`. Operacionalizado nos runbooks `FIRESTORE_BOOTSTRAP.md` (passo run.googleapis.com) e `GITHUB_ENVIRONMENTS.md` (Passo 9 Web App + nota .env.development). AD-025.

---

### L-003: e2e de navegação "próximo/soonest" exige isolar a coleção inteira, não só o seed

**Data:** 2026-06-07
**Contexto:** Na feature `caixa-checkin-pagamentos`, `/almoco/caixa` redireciona para a lista de reservas do **próximo evento** (menor `date >= hoje`). O smoke `caixa.test.ts` semeava um evento em hoje+7 e assertava o redirect cair nele, limpando só o próprio seed (padrão estreito de `reservas.test.ts`). Mas o emulador tinha um evento pré-existente datado de **hoje** (dado de seed local), mais próximo que o seed → o redirect foi corretamente para o evento de hoje e o teste falhou. A lógica do app estava certa; o teste é que assumia que o seed era o mais próximo. Só apareceu ao rodar o e2e ao vivo (o gate estático do eval não roda Playwright).
**Lição:** Quando o e2e exercita navegação que escolhe "o próximo/menor/maior/primeiro" de uma coleção, limpar só o doc semeado não garante determinismo — qualquer doc pré-existente que vença o critério de seleção quebra a asserção. Esses testes precisam **isolar a coleção inteira** no `beforeAll` (limpar todos os docs + subcoleções antes de semear), não só o próprio seed. O cleanup estreito de `reservas.test.ts` só é seguro porque ele navega direto pra URL do seed, sem seleção relativa.
**Aplicação futura:** Qualquer smoke que dependa de seleção relativa (próximo evento, item mais recente, primeiro da lista ordenada). Helper `clearAllEventos()` em `frontend/e2e/caixa.test.ts` é o exemplo. Complementa L-001 / AD-023 (doutrina e2e).

---

### L-004: Login manual via Google OAuth com e-mail de usuário de teste converte a conta e quebra o harness password

**Data:** 2026-06-07
**Contexto:** O `sdd-coder` passou a deixar `just all` (emulator + api + dev) de pé ao terminar, para a dona testar manualmente no browser. As contas semeadas pelo `globalSetup` (`gestao@e2e.test`, `almoco@e2e.test`, `sem-role@e2e.test`) são provider **`password`** — servem só ao harness (`__testSignIn` → `signInWithEmailAndPassword`). Mas o login real do app é **Google OAuth** (`signInWithPopup` + `GoogleAuthProvider`), então nenhuma delas aparece no popup. Ao tentar logar, a dona clicou "Entrar com Google" e digitou `gestao@e2e.test`: o Auth emulator é **one-account-per-email**, então **converteu** a conta de `password` para `google.com`, descartando o `passwordHash`. Dois danos: (1) o login caiu no ramo "usuário novo" do `SyncUser` → papéis `{}` → preso em `/espera` (o "não entrou"); (2) o próximo `just e2e` falhou em 4 testes do papel `gestao` com `auth/wrong-password`, porque o harness não consegue mais fazer password sign-in numa conta que virou google.com.
**Lição:** Contas de teste (`password`) e login manual (Google OAuth) **compartilham o namespace de e-mail** no emulador. Logar via Google com o e-mail de um usuário de teste o converte para `google.com` e quebra o harness — silenciosamente até o e2e seguinte. A solução é uma conta **dedicada** `google.com` para uso manual, com e-mail próprio (`adm@in` — `in` é TLD válido, escolhido por ser fácil de digitar), semeada pelo `globalSetup` via `accounts:signInWithIdp` com `sub` estável (idempotente entre re-runs) e doc Firestore com todos os papéis. Como o doc passa a existir com papéis, logins seguintes caem no ramo "returning user" do `SyncUser` (preserva papéis — não zera). Regra operacional: **para teste manual no browser, usar só `adm@in`; nunca logar via Google com e-mail de usuário `password` do harness.**
**Aplicação futura:** Qualquer sessão que deixe os serviços de pé para verificação manual no browser (workflow do `sdd-coder`). Helper `getOrCreateGoogleUser()` + export `MANUAL_ADMIN` em `frontend/e2e/`. Operacionalizado na skill `sdd-coder` (§ smoke/manual). Complementa L-001 / L-003 / AD-023 (doutrina e2e).

---

### L-005: `go test` contra o emulador de dev vivo apaga `users`/`eventos`/`audit` — porta 8080 ocupada ≠ instância órfã

**Data:** 2026-06-10
**Contexto:** No eval de `cozinha-walkin`, o `firebase emulators:exec` falhou com "Port 8080 is not open" e o agente assumiu instância **órfã** segurando a porta. Em vez de investigar quem era, apontou `FIRESTORE_EMULATOR_HOST=localhost:8080` para o emulador vivo e rodou `go test ./...` — mas a porta era o **`just emulators` da dona** (dev local em uso). Os handler tests chamam `clearCollection("users")` (além de `eventos` e `audit`) entre casos: a suíte varreu a coleção `users/` inteira, incluindo o doc do `MANUAL_ADMIN` (`adm@in`). No login seguinte da dona, o `SyncUser` caiu no ramo "usuário novo" → `roles {}` → presa em `/espera` ("admin teste sem acesso"). Eventos de teste manuais também se foram. O dano só apareceu horas depois, desconectado da causa.
**Lição:** Porta 8080 ocupada durante eval/test **provavelmente é o emulador de dev da dona, não órfão** — `just emulators`/`just all` ficam de pé entre sessões por design (L-004 manda deixar). A suíte de testes do backend é **destrutiva** para o estado do emulador (limpa `users`, `eventos`, `audit`). **Política (decisão da dona, 2026-06-10): reusar a instância viva é permitido** — apontar `FIRESTORE_EMULATOR_HOST=localhost:8080` e rodar — **desde que o re-seed do admin manual `adm@in` aconteça no final**, como passo obrigatório do run, não como reparo depois que o login quebrar. O dano de pular o re-seed aparece horas depois, desconectado da causa (admin preso em `/espera`).
**Aplicação futura:** Qualquer `sdd-eval`/`sdd-coder` que rode backend tests com a stack de dev de pé. Re-seed: PATCH REST com `Bearer owner` em `users/{uid}` com os roles do `MANUAL_ADMIN` (uid via `accounts:query`; conta google `sub=e2e-admin-stable-uid`; shape do doc em `frontend/e2e/global-setup.ts`), ou re-rodar o `globalSetup` do Playwright (idempotente, re-semeia os 4 users). Eventos manuais perdidos não têm restauro — avisar a dona se ela estava no meio de teste manual. Operacionalizado na skill `sdd-eval` (§ sensores, bullet L-005). Complementa L-004 (conta manual).

---

### L-006: Locator ambíguo num smoke de mutação se mascara de bug de produto — strict-mode rouba o retry

**Data:** 2026-06-12
**Contexto:** No eval de `reservas-tela-correcoes`, o smoke "cancelar na lista" falhava determinístico. Investiguei o trace do Playwright e concluí (errado) por um bug de produto: o `DELETE` voltava 200 (backend apagava a reserva) mas a UI "congelava" — o último frame do screencast e o snapshot DOM da falha mostravam o item ainda presente + o card de confirmação aberto + o snackbar "Reserva criada". Dei **FAIL** (F-1: "a continuação de `onCancelar` não roda após o 200"). O Coder refutou por instrumentação (`console.log` em cada ramo + `page.on("console")`): a sequência rodava completa (`await` resolve → array filtrado → ramo de sucesso → `finally`). A asserção é que era furada: `expect(page.getByText("Cancelar E2E")).not.toBeVisible()` casa **2 nós** enquanto o card está aberto (`span.item-nome` + `<strong>` do card "Cancelar reserva de **X**?"). Locator com 2 matches dispara **strict-mode violation imediata, sem retry** → o `expect` falha no 1º tick, **antes** do flush de re-render que remove o `<li>`, e o teste **aborta** ali. Prova decisiva: mudar **só o teste** para `expect(item).toHaveCount(0)` escopado ao `<li>` fez passar, com `onCancelar` byte-a-byte intacto.
**Lição:** Um locator ambíguo numa asserção de remoção (`getByText` global que também casa o card de confirmação) **não dá falha limpa** — dá strict-mode violation que **abrange o retry** e **congela um snapshot enganoso** no tick inicial. Ao ler trace de e2e: "último frame do screencast = estado congelado" e "timeout 5000ms na mensagem" **não provam** que a UI ficou parada 5s — significam que o teste abortou cedo (sem mais frames) e que o timeout é só boilerplate da mensagem, não espera real. Assertar remoção de item keyed = `toHaveCount(0)` no container `<li>` (retry limpo até sumir), **nunca** `getByText` global. É o reverso do "falso verde de submit" (L-001/AD-023): aqui foi **falso vermelho** — o smoke real, a inferência causal a partir dele furada.
**Aplicação futura:** Todo smoke que asserta remoção/desaparecimento após mutação. Antes de declarar bug de produto a partir de trace, confirmar com instrumentação que o handler **não** rodou (não inferir do screencast). Operacionalizar na skill `sdd-eval` (§ armadilhas): strict-mode violation num `not.toBeVisible()` é sinal de locator ambíguo, não de UI congelada — desambiguar e re-rodar antes de dar FAIL. Smoke `frontend/e2e/reservas.test.ts:272`. Complementa L-001 / L-003 / AD-023 (doutrina e2e).

---

## Mordidas concluídas — mapa de jornadas

> Rollup das mordidas já entregues (migrado do ROADMAP em 2026-06-15, quando o ROADMAP passou a ser future-only).
> Visão por-jornada do que existe; o detalhe granular de cada uma está no log de Quick Tasks abaixo e nos AD citados.
> **Estado em 2026-06-16:** Painel admin · Auth/ACL · CI/CD três estágios · Almoço de operação **completo** (eventos → produtos → reservas → check-in/pagamentos → divisão → caixa → cozinha → folha-takeout → fundo-caixa + ajustes → reservas-fechamento → almoco-bugs). Atendimento: ainda stub (501) — mordidas #8–#11 no ROADMAP.

### Plataforma / fundação

| Mordida | Concluído | AD / resultado |
|---|---|---|
| Painel admin · Auth/ACL · CI/CD três estágios | — | Fundação: papéis por módulo, Google OAuth, três ambientes (AD-025). |
| harness (Fases A–D) | 2026-05-25 | Knowledge chain, CI gates, branch protection (AD-013/018/019/020). |
| cicd-environments | 2026-06-02 | `test`/`prod` provisionados, pipeline reusable, cutover destrutivo do legado (AD-025, L-002). |

### Almoço Fraterno — todas as mordidas de operação

| Mordida | Concluído | AD / resultado |
|---|---|---|
| almoco-evento | — | Entidade `Evento`, CRUD, janela de edição. |
| almoco-produtos | 2026-05-31 | `Produto` como subcoleção `eventos/{id}/produtos`, CRUD bebidas/sobremesas, cópia automática (AD-024). |
| reservas-base | — | Entidade `Reserva`, motor de capacidade em transação, cancelamento. Subcoleção `eventos/{id}/reservas` (AD-024). |
| reservas-modos | 2026-06-06 | Modelo `(type, categoria, quantidade)`, `infantil` peso 0.5, `float64` (AD-027). |
| preco-infantil | 2026-06-07 | `precoInfantil` configurável; rename `precoPresencial→precoAdulto/precoPote/precoTakeoutCompleto` (AD-028). |
| caixa-checkin-pagamentos | 2026-06-07 | `payments[]`, check-in/desfazer, trava de cancelamento pós-check-in (L-003). |
| caixa-divisao | 2026-06-08 | Split estrutural na tela de reserva; nova herda `checkedInAt` (AD-029). |
| caixa-tabela | 2026-06-09 | Tabela rica, 3 modos, realtime `onSnapshot` nasce aqui (AD-030). |
| caixa-produtos-inline | 2026-06-09 | Editor inline + menu de produtos 1-clique (frontend-only). |
| cozinha-walkin + caixa-walkin-decremento + cozinha-produtos | 2026-06-10/12/13 | Pools walk-in, tela cozinha, realtime cozinha↔caixa produtos (AD-032). **Fecha #4.** |
| almoco-excluir-evento-lista | 2026-06-12 | Excluir evento direto da lista, confirmação inline (frontend-only). |
| pagamentos-lista-edicao | 2026-06-12 | Lista visível + revogar/editar, concorrência otimista posicional (AD-033). |
| caixa-split | 2026-06-14 | Split-pelo-caixa: `/dividir?de=caixa` → `checkInNova:true` → nova com `checkedInAt = agora` (RSV-022). **Fecha a dualidade do AD-029.** |
| folha-takeout | 2026-06-14 | Folha de impressão standalone do takeout; route group `(print)` sem AppBar, leitura pura (AD-034). **Fecha #6.** |
| fundo-caixa | 2026-06-14 | Conciliação de fechamento: `fundoCaixaInicial/Final` (`ContaDenominacoes`) via endpoint dedicado `PATCH /fundo-caixa` (AD-031); Diferença derivada realtime (CXA-012..017, EVT-024). **Fecha #7.** |
| fundo-caixa-ajustes | 2026-06-15 | Brownfield: acordeon do painel + flag por-evento `fundoFinalIncluiInicial` (fórmula da Diferença condicional; BR-ALM-CXA-015 revista + CXA-018 nova). AD-035. |
| reservas-fechamento | 2026-06-16 | Remoção de `reservationsOpen` (campo morto + gate órfão); fechamento sempre derivado de `remaining == 0` (EVT-008); surfacer `VagasRestantes.svelte` na lista + form de reserva (AD-036). EVT-011/014 descartados. **Fecha ex-G1.** |
| almoco-bugs | 2026-06-16 | 7 bugs residuais (G2), frontend-only, sem AD novo: refetch de totais ao cancelar reserva; telefone na folha-takeout + na lista de reservas (link WhatsApp irmão do botão); default de prato `simples` + ordem fixa em `ReservaItemsEditor`; walk-in do Caixa nasce vazio; tela de divisão volta à origem (`?de=caixa`). Bug do modo escuro do `FundoCaixaPanel` (`--md-sys-color-*` → `--m3c-*`) virou armadilha em [`.claude/anti-patterns/css-theming.md`](../.claude/anti-patterns/css-theming.md). **Fecha ex-G2 — Almoço de operação 100% fechado.** |

---

## Quick Tasks Completed

> Changes pequenos sem spec (≤3 arquivos, 1 frase). Append-only, formato curto.

<!-- Exemplo:
- 2026-05-23 — Atualizado .prettierignore para excluir coverage/ (commit abc123)
-->

- 2026-05-23 — Fase A do harness concluída (`specs/harness-knowledge/`, ver AD-013 para plano completo das 3 fases)
- 2026-05-24 — Fase C do harness concluída (`specs/harness-ci/`, ver AD-019)
- 2026-05-25 — Fase D do harness concluída (specs/archive/2026-05-25-harness-knowledge-trim/, ver AD-020) — harness completo
- 2026-05-25 — CLAUDE.md ganha seção "Workflow do agente" (Knowledge Verification Chain, Auto-Sizing, Anti-Loop Protocol, Model Routing) — adaptado de HARNESS_SETUP.md §2.2-2.5; extensão pós-Fase D, dentro do cap de 100 linhas
- 2026-05-25 — BRANCH_PROTECTION.md §3 bloco PowerShell corrigido (`$body | gh api ... --input -` em vez de `<<<` que é sintaxe bash) — atende warning do EvalReport.md da Fase C
- 2026-05-26 — Feature `unificacao-controle-acesso`: passos manuais executados pela dona do domínio — Step 25 (reset manual da coleção `users/`) e Step 22b (validação manual do painel admin no browser, cenários a–f)
- 2026-05-31 — Feature `almoco-produtos` concluída (`specs/archive/2026-05-31-almoco-produtos/`, ver AD-024) — entidade `Produto` como subcoleção `eventos/{id}/produtos`, CRUD completo de bebidas/sobremesas na edição de evento, cópia automática de bebidas na criação (fecha BR-ALM-EVT-006), cascade na exclusão. Fase 5 (sdd-eval): PARTIAL PASS, 9/9 critérios ✅, e2e de submit rodado ao vivo
- 2026-05-31 — Bugfix: trava eterna em "Carregando perfil…". Dois caminhos: (a) sessão inválida do cache (token revogado/conta removida) → `onSnapshot` sem `onError` engolia o `permission-denied`; fix: handler `onError` chama `signOut()` (espelha 401 do api.ts; BR-AUTH-006/007). (b) doc do usuário deletado com token ainda válido → `onSnapshot` reporta `exists()===false` → store `null` sem AppBar/escape; não dá pra deslogar automático (no 1º login o `onSnapshot` também dispara null até o `/auth/sync` criar o doc), então o `(app)/+layout.svelte` revela um botão "Sair" manual após 4s preso. +1 teste em `userDoc.test.ts`
- 2026-06-01 — Feature `cicd-environments` (ver AD-025): passos de arquivo do Coder concluídos — `deploy.yaml` reusable + `test.yaml` caller + `prod.yaml` refatorado + `preview.yaml` retargetado, `dev.yaml` deletado, `.firebaserc`/`.env.example`/docs/skills atualizados, runbook `GITHUB_ENVIRONMENTS.md`. **Pendente:** cadeia serial [MANUAL] da dona do domínio (provisionar `test-evinha` + `testinha.jassg.ca`, GitHub Environments, 1º deploy, gate de validação, cutover de `evinha-dev`) e o Passo 27 (`.env.development` repoint) que depende dos valores reais do `test-evinha` pós-provisionamento
- 2026-06-02 — Feature `cicd-environments` **completa** (todos os 35 passos): cadeia [MANUAL] executada via CLI (gcloud/gh/Firebase Management API) — `test-evinha` provisionado + Web App + envs `test`/`prod`, 1º deploy de staging + gate de login validado pela dona, release de prod via merge do PR #2 (pipeline nova verde em evinha.jassg.ca), preview channel ciclo completo, rename `dev`→`develop`, cutover destrutivo (`evinha-dev` em `DELETE_REQUESTED` + DNS removido + SAs `evinha-cicd@`/`evinha-hosting@` e 16 secrets legados apagados). 3 gaps de provisionamento achados e corrigidos → L-002. **Pendente:** Fase 5 (`sdd-eval`) antes de arquivar
- 2026-06-06 — Feature `reservas-modos` **completa** (ver AD-027): `(type, mode, adults, children)` → `(type, categoria, quantidade)`; `infantil` pesa 0.5 vaga; `meatRemaining`/`veganRemaining` viram `float64`; `isDineIn`/`categoriaWeight` só em código. Fase 5 (`sdd-eval`): inicial **FAIL** (1 sensor — prettier no e2e), corrigido junto com os 4 ⚠️ (testes de `formatCapacity` e `vegana+infantil`, `seedEventoOpen` em float64, asserção do 2º item no e2e, comentários órfãos "adults") → re-veredito **PASS**. Sensores verdes: backend 82.5% sob emulador, vitest 86, e2e 11/11. Nota: hint `isDineIn unused` é intencional (API para mordidas futuras cozinha/caixa — AD-027), não dead code. Pronto para arquivar
- 2026-06-07 — Feature `caixa-checkin-pagamentos` **completa**: ativadas as trilhas `payments[]` (RegisterPayment append-only via RunTransaction + audit) e `checkedInAt` (SetCheckin/UnsetCheckin), trava RSV-015 (cancelar reserva com check-in → 409 + botão escondido na UI), rota dedicada `/almoco/caixa`, lista de reservas vira ponto de operação do caixa (aPagar dinâmico devendo/quitado/doação + check-in inline + `PaymentForm`). Reusa AD-001/AD-002/AD-023; sem schema/index/rules novos (campos já existiam, nascidos vazio/null na #1). Forma de escrita `tx.Set(reservaData(r))` (não `tx.Update` por path) porque `Payment` não tem tag `firestore:` (R1-B1). Fase 5 (`sdd-eval`): inicial **PARTIAL PASS** (6 ✅, 3 ⚠️ só lacunas de teste) → Coder follow-up fechou as 5 findings (+6 testes backend, e2e reforçado com 2 pagamentos + undo após pagamento) → **PASS**. Sensores verdes: backend 83.3% sob emulador, vitest 89, e2e 13/13 (rodado ao vivo). → L-003
- 2026-06-07 — UI tweak: botão de voltar na lista de reservas (`almoco/eventos/[id]/reservas/+page.svelte`) agora vai pro hub do almoço (`/almoco`, rótulo "← Almoço") em vez do detalhe do evento (lint + svelte-check limpos)
- 2026-06-08 — Feature `caixa-divisao` **completa**, incl. correção 2026-06-08 (ver AD-029): divisão de reserva em duas (interface de duas colunas, alocação por quantidade, conservação item/produto/extraCharge/pagamento-por-método, sugestão "encaixa tudo se couber" editável, audit duplo na mesma tx). Correção pós-implementação: split na **tela de reserva** é estrutural — nova **herda `checkedInAt` da original** (era `agora`, comportamento do caixa aplicado por engano); BR-ALM-RSV-026 adicionada; BR-019..022 e J14 (fluxo do caixa #5) intocados. Fase 5 (`sdd-eval`) da correção: **PASS** (9/9 critérios ✅). Sensores verdes: `go vet` limpo, 11/11 `TestIntegration_SplitReserva_*` `--- PASS` sob emulador, pacote `almoco` 82.7%. Frontend/e2e não tocam `checkedInAt` (diff = 0 arquivos frontend). Pronto para arquivar
- 2026-06-08 — CLAUDE.md §Convenções gerais: linha de "Papéis" corrigida (estava `trabalhador < delegador < admin`, stale desde a unificação de 2026-05-27). Agora reflete o modelo real: `roles.almoco: "membro"` sem subdivisão (BR-ACL-005), Caixa/Cozinha/Reservador são personas ≠ papéis. Surgiu ao escopar `caixa-tabela` (#5), onde a dona perguntou sobre criar papel de caixa
- 2026-06-07 — Feature `preco-infantil` **completa** (ver AD-028): `precoInfantil` vira campo independente do evento (sem floor/derivação de `precoAdulto`) + renomeação de vocabulário de preços (`precoPresencial→precoAdulto`, `precoTakeoutSoPote→precoPote`, `precoTakeoutCompleta→precoTakeoutCompleto`) em código/wire/Firestore/UI/seeds e2e, sincronizada. Fase 5 (`sdd-eval`): inicial **PARTIAL PASS** (8 ✅, 1 ⚠️ — faltava caso isolado de 1º-evento-sem-`precoInfantil`) → Coder follow-up adicionou `TestIntegration_FirstEventWithoutPrecoInfantil` → **PASS**. Sensores verdes: backend 83.4% sob emulador (TestIntegration_* `--- PASS`, não SKIP), vitest 89/89, e2e 14/14 ao vivo (incl. reserva infantil → A pagar $10.00, não $12.50/floor). Pronto para arquivar
- 2026-06-09 — Feature `caixa-tabela` (#5) **completa e arquivada** (ver AD-030): view própria do Caixa em `/almoco/caixa` — tabela compacta uma-linha-por-reserva (nome · Chegou? · itens · A pagar · métodos), três modos mutuamente exclusivos busca↔filtro↔ordenação (CXA-005/006). **Realtime `onSnapshot` nasce aqui** (primeira leitura via JS SDK além de `users/{uid}`; `firestore.rules` ganha read em `eventos/{id}/reservas`, write permanece negada; listener espelha `userDoc.ts` mas sem `signOut` no `onError` + escape "Recarregar"; helper `toIso` extraído p/ `firestoreTime.ts`). `aPagar` derivado client-side (`apagar.ts` fiel branch-a-branch ao `reserva_service.go`). Fase 5 (`sdd-eval`): **PASS** (9/9 ✅). Sensores verdes: vitest 162, e2e 7/7 ao vivo (incl. mutação externa via REST refletindo sem reload — prova `onSnapshot` + regra de leitura). Arquivada em `specs/archive/2026-06-09-caixa-tabela/`
- 2026-06-09 — Feature `caixa-produtos-inline` **completa e arquivada** (brownfield sobre #5, sem AD novo — 100% frontend, reusa AD-002/AD-023/AD-030): editor inline completo (nome/contato/pratos/produtos/cobrança extra) em qualquer linha da tabela do Caixa via **máquina de expansão única** `tentarAbrir` (edição/pagamento/walk-in, uma por vez) com guard sensível a rascunho sujo — pristina fecha sozinha (misclick), suja recusa + `scrollIntoView` + destaque transitório. Detecção de sujo por **diff de valor** (`reservaDraft.ts: reservaDraftDirty`, sem trim). **Menu de produtos sempre-visível 1-clique** (botão por produto, badge ×N, `−` remove em 0; `reservaProdutos.ts`) substitui o dropdown no `ReservaItemsEditor` compartilhado → Caixa + Reservador herdam de graça. Salvar → único PATCH `updateReserva`; walk-in mantém `createReserva`. `PaymentForm` ganha `dirty=$bindable` via `$effect`. Ligature `edit` no subset Material Symbols. Fase 5 (`sdd-eval`): **PARTIAL PASS** — 8/9 ✅, 1 ⚠️ (smoke de exclusividade-suja não asserta o snackbar pt-BR de recusa; comportamento está implementado em `+page.svelte`). F1 alegado pelo avaliador (`pagamentoSujo` preso em `true`) investigado e **descartado como falso positivo**: o guard só lê `pagamentoSujo` quando a expansão corrente é pagamento (form montado, valor vivo); o valor stale persiste só com `expansao===null`, estado em que nunca é consultado. Sensores verdes: lint+check+build limpos, vitest 182/182, e2e 3/3 ao vivo (incl. submit edição→produto→Salvar→snapshot). Arquivada em `specs/archive/2026-06-09-caixa-produtos-inline/`
- 2026-06-10 — **Retração de BR-ALM-EVT-020** pela dona do domínio (erro de spec): a cozinha **PODE** editar `veganRemaining` diretamente, como as demais modalidades. Regra revisada em `docs/business-rules/almoco-fraterno/eventos.md`; ecos corrigidos em `specs/cozinha-walkin/` (Analyst + Delta) e `docs/journeys-cozinha-feijoada.yaml`. Escopo da mordida `cozinha-walkin` inalterado: o caminho de escrita segue cobrindo só os três walk-in pools; superfície de edição do contador fica para mordida futura
- 2026-06-10 — **Clarificação de BR-ALM-CXA-003/004** pela dona do domínio: a véspera da cozinha conta **todas** as reservas (dine-in + takeout) — `Σ quantidade × peso(categoria)` por combinação tipo × categoria + total geral por tipo, com o mesmo peso da capacidade (infantil = 0.5, EVT-009; contagens podem ser fracionárias); a separação dine-in/takeout acontece no **modo dia**: a folha de takeout (mordida #6) separa as quantidades de takeout no início do dia e o que sobra nas panelas serve o dine-in incl. walk-in. Regras revisadas em `caixa.md`; ecos corrigidos em `specs/cozinha-walkin/` (Analyst + Delta), `docs/journeys-cozinha-feijoada.yaml` (J01), `specs/ROADMAP.md` (#4) e `docs/design.md`
- 2026-06-10 — Fixes pós-eval de `cozinha-walkin` (F-1/F-2 do EvalReport, PARTIAL PASS → PASS): caixa ganha snackbar no `onError` do `subscribeEvento` (espelha o listener de reservas na mesma página); cozinha ganha guard contra pool negativa em `atualizarPool` + `disabled` no botão "−" quando pool ≤ 0 (backend já rejeitava com 400; agora a UI não dispara o round-trip). Lint + svelte-check limpos
- 2026-06-12 — Feature `almoco-excluir-evento-lista` **completa e arquivada** (Medium, 100% frontend, sem AD novo — reusa AD-005/AD-023): botão "Excluir" da lista de eventos do almoço passa a excluir ali mesmo (confirmação inline `<Card>` ancorada por `confirmingId === ev.id`, só total de reservas em cascata; snackbar de resultado segue reportando reservas+produtos por Analyst.md) em vez de navegar p/ edição; botão "Excluir" + fluxo removidos da tela de edição `[id]`. Sem mudança de backend/contrato/Firestore. `confirmingId` único = uma confirmação por vez; `deleting` trava duplo-disparo. Fase 5 (`sdd-eval`): **PASS** (9/9 ✅). Sensores verdes: lint+check+build limpos, vitest 196/196, e2e 2/2 ao vivo (incl. novo smoke cria→Excluir→confirma→estado vazio). 2 ⚠️ do avaliador dissolvidos (F-1: "snackbar menciona produtos" não é divergência — Analyst.md:79 prescreve reservas+produtos no snackbar de resultado; F-2: Confirmar clicável durante fetch de contagem é explicitamente permitido). Arquivada em `specs/archive/2026-06-12-almoco-excluir-evento-lista/`
- 2026-06-12 — Feature `pagamentos-lista-edicao` **completa e arquivada** (ver AD-033): `PaymentList.svelte` exibe pagamentos de uma reserva (método + valor) com revogar (confirmação inline) e editar (campos inline); concorrência otimista via identidade posicional + dois tokens (`expected` + `expectedCount`) → 409 em race. Presente nas duas telas (caixa + lista de reservas). Fase 5 (`sdd-eval`): PARTIAL PASS — 4 ⚠️ de cobertura de teste (sem bug funcional). Sensores: backend 83.0% sob emulador, vitest 205/205, e2e 31/32 (1 falha pré-existente em `divisao.test.ts:188`, arquivo não tocado). Arquivada em `specs/archive/2026-06-12-pagamentos-lista-edicao/`
- 2026-06-13 — Feature `cozinha-produtos` **completa e arquivada** (Large, frontend-only + 1 regra `firestore.rules`, sem AD novo — **fecha mordida #4 do ROADMAP**): gestão de produtos (criar/editar/fechar/reabrir/excluir) direto da tela da cozinha, reusando endpoints existentes (AD-024); `ProdutosManager` virou componente controlado-opcional (prop `produtos?` — modo não controlado preserva tela de edição de evento byte-idêntica); `subscribeProdutos` como 4ª coleção realtime do SPA (padrão AD-030/AD-031, sem `signOut` no `onError`); `firestore.rules` ganha regra-irmã `eventos/{id}/produtos` (read p/ `roles.almoco`, write false, AD-031); realtime cozinha↔caixa fechado nos dois lados nos produtos (produto criado/fechado por um aparece no outro sem reload — CXA-001/002). Fase 5 (`sdd-eval`): **PASS** (9/9 ✅). Sensores verdes: lint+check+build limpos, vitest 223/223, e2e 2/2 ao vivo (submit cria sobremesa + PATCH externo via REST reflete sem reload — prova nova regra de `firestore.rules` + `subscribeProdutos`). Arquivada em `specs/archive/2026-06-13-cozinha-produtos/`
- 2026-06-14 — Feature `caixa-split` **completa** (Medium/Complex, sem AD novo — **fecha AD-029**): dualidade latente do endpoint de divisão resolvida com `checkInNova bool` no `SplitReservaPayload`. Botão "Dividir" (`call_split`) na tabela do caixa navega para `/dividir?de=caixa`; tela `/dividir` detecta `?de=caixa` → envia `checkInNova:true` → redireciona para `/almoco/caixa`; backend cria a nova reserva com `checkedInAt=agora` atomicamente na mesma transação (BR-RSV-022, AD-002). Comportamento estrutural (sem `?de=caixa`, `checkInNova false/ausente`) inalterado: nova herda `checkedInAt` da original (BR-RSV-026). Ligature `call_split` adicionada ao subset Material Symbols. Fase 5 (`sdd-eval`): inicial **FAIL** (1 sensor — prettier print-width em `e2e/caixa-split.test.ts`; gate `npm run lint` não fora observado na Fase 4) → Coder follow-up `prettier --write` (só reformatação, sem lógica) → re-veredito **PASS** (semântica 9/9 ✅ desde o início). Sensores verdes: `go vet` limpo, 2 novos `TestIntegration_SplitReserva_CheckInNova_*` `--- PASS` sob emulador (total 13/13 `split_integration_test.go`, coverage `almoco` 83.1%), `npm run lint`+`check`+`build` limpos, vitest 223, e2e 2/2 do `caixa-split.test.ts` ao vivo (1 falha pré-existente `divisao.test.ts:188` STATE.md:465 não tocada). 2 ⚠️ do eval dissolvidas (Cancelar/"← Reservas" → `/reservas` mesmo com `?de=caixa` é gap de UX deliberadamente fora de escopo, Architect.md:114). Pronta para arquivar.
- 2026-06-14 — Feature `folha-takeout` **completa e arquivada** (Medium, frontend-only, ver AD-034 — **fecha mordida #6 do ROADMAP**): folha de impressão standalone das quantidades de takeout do próximo evento (cozinha/caixa imprimem no início do dia). Novo route group `(print)` (primeiro irmão de `(app)`) com guard de auth próprio sem AppBar + guard de papel `roles.almoco`; derivação pura `folhaTakeout.ts` (CXA-007 omite presencial-only; CXA-008 totais de marmita pote+takeout-completo; CXA-009 ordenação pt-BR; CXA-010 vocabulário de célula com colchetes literais `N [nota]`; CXA-011 5 linhas em branco + folha vazia ainda imprime); `fetchReservasOnce` (carga única via `getDocs`, reusa normalização de AD-030, sem `onSnapshot`); entradas em nova aba (card no hub + link no cabeçalho do Caixa, âncora `target="_blank"`). Leitura pura — zero escrita/endpoint/mudança de `firestore.rules`. Harden 2 rodadas (R1 0B+3W, R2 fresh-eyes 1B+2W — B1: smoke precisava semear evento `date ≥ hoje`, senão "Nenhum evento próximo" e cabeçalho não renderiza). Fase 5 (`sdd-eval`, contexto fresco via sub-agente): **PASS** (9/9 ✅, 0 findings). Sensores verdes: lint+check+build limpos (build confirma `(app)`/`(print)` sem colisão), vitest 15/15 do módulo, e2e 4/4 (matriz de acesso + happy-path sem AppBar) ao vivo. Falha pré-existente `divisao.test.ts:188` confirmada com mudanças stashed (não é regressão). Arquivada em `specs/archive/2026-06-14-folha-takeout/`
- 2026-06-14 — Consolidação de padrão: AD-034 (route group `(print)`) promovido para `.claude/conventions/frontend-svelte.md` §1 — diagrama da árvore de rotas ganha o grupo irmão `(print)` + nota dos 3 fatos (stores singletons module-level, coexistência por leaf path, nova aba via âncora). AD-034 fica como o "porquê/quando" no ledger; a convenção é canônica para a estrutura. Cross-ref AD-034 adicionado ao §Cross-references da convenção
- 2026-06-15 — Feature `fundo-caixa` (#7) **completa e arquivada** (Medium, sem AD novo — reusa AD-031/AD-002/AD-030, **fecha mordida #7 do ROADMAP**): conciliação de fechamento do caixa. `fundoCaixaInicial`/`fundoCaixaFinal` (`ContaDenominacoes`, 10 denominações CAD c100..c005, CXA-012..014) adicionados ao `Evento` via endpoint dedicado `PATCH /almoco/eventos/{id}/fundo-caixa` (`fundo_caixa_service.go` + `FundoCaixaPayload`, reusa AD-031; audit `"fundo de caixa contado"` na mesma `RunTransaction`, AD-002); guard pré-I/O ≥1 campo, denominação ≥0; `tx.Set(eventoData)` full-replace para não zerar a contagem-irmã. `FundoCaixaPanel.svelte` com Diferença derivada (CXA-015 `(final−inicial)−Σdinheiro`, indicador zero×não-zero CXA-016) reativa do store realtime da #5 (EVT-024 — Diferença nunca persistida). `fundoCaixa.ts` puro (totais W1, `somaDinheiro` só `method=dinheiro`). Fase 5 (`sdd-eval`): **PASS** (9/9 ✅, T3 resolvido com round-trip Firestore real do caso todos-zero). Sensores verdes: `go vet` limpo, 7/7 `TestIntegration_UpdateFundoCaixa_*` `--- PASS` sob emulador, cover `almoco` 83.5%, vitest 266/266, e2e de submit 1/1 ao vivo. Arquivada em `specs/archive/2026-06-14-fundo-caixa/`
- 2026-06-15 — Feature `fundo-caixa-ajustes` **completa e arquivada** (Large brownfield sobre `fundo-caixa`, ver AD-035): (1) acordeon local no `FundoCaixaPanel` (`$state` `expandido=true` default, sem persistência/audit, recolher não descarta draft); (2) flag por-evento `fundoFinalIncluiInicial` (`bool` no `Evento`, ausente/zero-value `false` = "não inclui" → Diferença `final − Σ dinheiro`, só o final exigido; `true` = fórmula original `(final−inicial)−Σdinheiro`). Flag viaja no mesmo `PATCH /fundo-caixa` (guard "≥1 campo" relaxado p/ os **três** nil; herda tx+audit, AD-002); save imediato no toggle (sem draft/dirty-guard — booleano único); `eventoData`+`snapToEvento` carregam o campo (R2/full-replace). `calcularDiferenca` ganha `incluiInicial` obrigatório. BR-ALM-CXA-015 revista (fórmula condicional) + BR-ALM-CXA-018 nova. Sem coleção/rule/index novo (AD-030). Fase 5 (`sdd-eval`, contexto fresco): **PARTIAL PASS** — 9/9 critérios semânticos ✅; sensores backend (vet limpo, integration `--- PASS` incl. FlagRoundTrip/FlagPreservadaPorUpdateEvento/DefaultFalseQuandoAusente, cover 83.6%), svelte-check/build limpos, vitest 273/273, e2e **2/2 PASS** re-rodado ao vivo (recalc da flag sem reload + persistência pós-reload + acordeon). Único gap: `npm run lint` quebra por débito de `prettier` **pré-existente** em 16 arquivos **não tocados** pela feature (inclui `almoco/caixa/+page.svelte`, que o Architect declara imutável) — não é regressão; corrigir via `prettier --write .` repo-wide em follow-up. Arquivada em `specs/archive/2026-06-15-fundo-caixa-ajustes/`
- 2026-06-16 — Feature `reservas-fechamento` (ex-G1) **completa e arquivada** (Small/Medium, ver AD-036 — **fecha ex-G1 do ROADMAP**): remoção de `reservationsOpen` de toda a stack (struct Go, `snapToEvento`/`CreateEvento`/`eventoData`, type TS, `normalizeEvento`, fixtures unit + 10 seeds e2e) + gate morto `!ev.ReservationsOpen → 409 "reservas encerradas"` em `CreateReserva` (o 409 de capacidade esgotada + `force` override permanecem; EVT-012/013); fechamento sempre derivado de `remaining == 0` (EVT-008), carne/vegana independentes; novo `VagasRestantes.svelte` (read-only, par de chips, estado "esgotada" `≤0`, exibe negativo, ponto decimal CAD) no header da lista + topo do form de nova reserva. Sem migração (docs com `reservationsOpen` viram campo órfão inócuo; prod nunca teve `false`). EVT-011/014 marcados descartados em `eventos.md`. Fase 5 (`sdd-eval`): **PARTIAL PASS** — 8/9 critérios ✅, E2E ⚠️ por 2 testes vermelhos **fora do escopo** (F1: regressão de prettier repo-wide re-quebrou `Revogar {método} {valor}?` em `PaymentList.svelte`; F2: `divisao.test.ts` stale pós-`31d3445`). **Ambos resolvidos pós-eval** → e2e **43/43 PASS** ao vivo sob `just all`: F1 virou template-literal única (prettier-estável); F2 migrado pro fluxo do Caixa (`/almoco/caixa` → "Dividir reserva" → `?de=caixa`). Sensores verdes: `go vet` limpo, 90 `TestIntegration_*` PASS (0 SKIP, incl. `Gate_CapacidadeEsgotada` preservado), cover `almoco` 83.5%, svelte-check 0 erros, build ok, vitest 280/280 (7 novos de `VagasRestantes`). `grep [Rr]eservationsOpen` volta vazio em backend + frontend. Arquivos da resolução (`PaymentList.svelte`, `divisao.test.ts`) são fallout/dívida pré-existente fora do escopo original. Arquivada em `specs/archive/2026-06-16-reservas-fechamento/`
- 2026-06-16 — Feature `almoco-bugs` (ex-G2) **completa e arquivada** (Medium, frontend-only, sem AD novo — **fecha ex-G2 do ROADMAP, encerrando o Almoço de operação**): 7 bugs residuais independentes. (1) cancelar reserva refaz `api.listEventos()` e reatribui `eventoAtual` → totais Carne/Vegana do topo ressincronizam sem reload (página segue não-realtime); (2) `contact` propagado em `FolhaReserva`/`LinhaFolha` + coluna "Telefone" (texto simples) na folha-takeout; (3) telefone na lista de reservas como **irmão** do botão de navegação (nunca `<a>` em `<button>`), link WhatsApp via `waMeUrl` com fallback texto, espelhando o Caixa; (4) `FundoCaixaPanel` trocou todos os `--md-sys-color-*` (namespace inexistente, fallback hex claro sempre vencia → ilegível no escuro) por `--m3c-*` → vira armadilha registrada em [`.claude/anti-patterns/css-theming.md`](../.claude/anti-patterns/css-theming.md) (invariante "UI sempre respeita o tema do usuário"); (5) walk-in do Caixa nasce sem pratos (`SEED_WALKIN_VAZIO.items=[]`, `wiItems=[]`, `resetWalkIn→[]`) + "Adicionar" desabilitado sem pratos/produtos — não aplicado a "Nova reserva" (mantém 1 prato); (6) default de prato `simples` (era `tradicional`) + ordem fixa `tradicional, simples, vegana`, centralizado em `ReservaItemsEditor.addItem` (cobre os 3 fluxos) e no seed de `/novo` — grep confirma zero seed de produção `type:"tradicional"`; (7) botões Voltar/Cancelar da tela de divisão derivam destino+rótulo de `deCaixa` (`?de=caixa` → Caixa, senão Reservas). Sem mudança de backend/contrato/Firestore/rules. Fase 5 (`sdd-eval`, contexto fresco via sub-agente): **PASS** (9/9 ✅, 0 findings bloqueantes; única nota: nomenclatura `ITEM_PADRAO` do Architect virou `SEED_WALKIN_VAZIO`+default em `addItem`, equivalente). Sensores verdes: lint+check+build limpos, vitest 284/284 (novos: `ReservaItemsEditor.test.ts` ordem/default, `folhaTakeout.test.ts` contact), e2e 9/9 ao vivo (incl. smoke G2-1 total Carne volta sem reload + 2 smokes G2-7 origem de navegação). Arquivada em `specs/archive/2026-06-16-almoco-bugs/`
