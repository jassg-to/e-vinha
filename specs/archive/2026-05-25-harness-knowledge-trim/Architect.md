# Architect: harness-knowledge-trim (Fase D do LLM Harness)

> Phase 2 — Design decisions. Approved before coding begins.
> Implementation checklist is in `tasks.md`.

## Approach

Esta é uma feature **doc-only** com **blast radius alto numa direção e nulo em outra**:

- **Alto** porque `CLAUDE.md` é auto-carregado em toda sessão de Claude — qualquer regressão na clareza ou completude afeta o comportamento futuro do assistente em todas as features.
- **Nulo** porque não há mudança de código, tooling, CI, hooks, agents, skills ou comportamento runtime. Se a Eval da Fase 4b apontar que o sistema "se comporta diferente", é regressão de doc, não de código.

A estratégia de execução tira proveito dessa assimetria — minimiza risco de coordenação ao adotar a regra **"mover antes de deletar"** em todos os passos:

1. **Pre-flight read-only audit** (Step 1): enumera todos os cross-refs `CLAUDE.md`/seção-X em arquivos vivos (não-arquivados). Isso fixa o universo de coisas que podem quebrar pela edição e dá ao Critic um inventário para verificar.
2. **Migrar conteúdo órfão primeiro — frontend + backend simétricos** (Steps 2-4): "Estrutura de rotas — Frontend" hoje vive **só** no `CLAUDE.md` → migrada para `conventions/frontend-svelte.md §1` (Step 2). **Pós-Critic:** "Estrutura de pacotes — Backend" e "Permissões — checagem antes de qualquer I/O" também vivem **só** no `CLAUDE.md` (a alegação inicial de que estrutura de pacotes "já estava em `backend-go.md §2`" foi falsificada pela Critic — §2 cobre só responsabilidades de camada; permissões antes de I/O foi mapeada erroneamente para §3 que é UID provenance). Ambas migradas para `conventions/backend-go.md` (Step 3). `conventions/README.md` é flipado em paralelo (Step 4) porque é o "contrato" do novo arranjo canônico. Transformar essas migrações em pré-requisito faz a edição do `CLAUDE.md` virar pura subtração, não coordenação de mover-e-deletar simultaneamente.
3. **Rewrite atômico do `CLAUDE.md`** (Step 5): um único `Write` end-to-end com o novo arquivo, não uma sequência de `Edit`s incrementais. A forma final fica auditável em uma só passada. Crítico: o bullet 4 das "Invariantes que sangraram" (adapter-static) **deve** preservar a cláusula sobre `if (browser)` em `goto()` dentro de `$:` — material-design specs ativas (4 refs verificadas, ver Risk #5) dependem dessa cláusula sobreviver inline.
4. **Diff audit pós-rewrite** (Step 6): read-only, confirma que toda regra removida tem casa em `conventions/`. Defesa contra perda silenciosa de informação. **Pós-Critic:** checklist deve incluir verificação explícita de que estrutura de pacotes backend foi migrada (não apenas declarada) e que permissões-antes-I/O tem destino single-hop.
5. **Fix downstream cross-refs em paralelo** (Steps 7-10): com o novo `CLAUDE.md` em pé, atualizar refs em `conventions/*.md`, `procedures/*.md`, `anti-patterns/README`, `agents/README`, e um comentário em código (`service_integration_test.go`). Cada arquivo é um lock distinto — paralelizável. `backend-go.md` e `frontend-svelte.md` já foram tocados em Steps 2 e 3 — Step 7 (Fonte canônica) entra serial com eles.
6. **STATE.md em dois passos serializados** (Steps 11-12): primeiro consertar `Onde:` em ADs existentes que apontam para seções deletadas (preserva ledger navegável), depois registrar AD-020 + supersession de AD-017 + bump da próxima entrada + Quick Task de harness completo. Formato do supersession marker em AD-017 segue o convencionado no header do `STATE.md` (linha 4): `Superseded by AD-NNN em YYYY-MM-DD` (sem colon, sem bold).
7. **Status + verificação + archive** (Steps 13-15): tracking (status.json já existe — Step 13 é "verify + maintain progress" e final mark-as-complete), sanity check final, archive.

**Os 4 "invariantes que sangraram" inline no `CLAUDE.md`** (decisão de Architect): AD-011 (Admin SDK + emulator vars), AD-009 (Vite env precedence), AD-002 (mut+audit no mesmo batch/tx), AD-005 (adapter-static permanente — **inclui** a cláusula sobre `if (browser)` em `goto()` dentro de `$:`, porque ela é a metade build-safe do invariant e material-design specs ativas dependem dela). Critério aplicado: regra cuja ausência causa **escrita silenciosa em prod**, **login quebrado**, **audit órfão**, ou **migração impossível** — não apenas "boa prática". Guards reativos (AD-006) — especificamente a parte sobre **cobertura bidirecional** (usuário preso /espera) — foi avaliado como 5º candidato e descartado: o custo de Claude não saber é menor (vite build falha rápido com mensagem clara para a metade build-safe, que sobrevive em adapter-static; bidirectional coverage é descoberto em UI testing). Vira cross-ref para `conventions/frontend-svelte.md §3`. Reabrir se o trim final ficar significativamente abaixo de 80 linhas (sobrar budget).

## API Contract

Não aplicável — feature doc-only. Sem endpoints, sem schemas de request/response.

## Data Model Changes

Não aplicável — feature doc-only. Sem schema, sem migrations, sem código que toca persistência.

## Files to Create

| File | Purpose |
|------|---------|
| ~~`specs/harness-knowledge-trim/status.json`~~ | Já existe (criado no fim da Fase 2 com `total_steps: 14`). **Pós-Critic:** revisão bumpa para `total_steps: 15` (Step 3 novo para migração backend). Step 13 dos tasks vira "verify shape + maintain progress + mark complete" em vez de "Create". |

## Files to Modify

| File | Change |
|------|--------|
| `CLAUDE.md` | Rewrite ~255 → 60-100 linhas: header + Stack + "Onde encontrar o quê" (índice) + "Invariantes que sangraram" (4 inline com AD ref, incluindo `if (browser)` clause dentro do adapter-static invariant) + "Convenções gerais" |
| `.claude/conventions/frontend-svelte.md` | Adicionar `## 1. Estrutura de rotas` (árvore `src/lib/` + `src/routes/`) migrada do `CLAUDE.md`; renumerar §1-6 atuais → §2-7; atualizar "Fonte canônica" no rodapé |
| `.claude/conventions/README.md` | Flipar status canônico: remover ressalva "CLAUDE.md é canônico até trimming explícito (AD-017)"; declarar "`conventions/X.md` é canônica para o domínio X; `CLAUDE.md` é canônico apenas para stack/índice/invariantes sangraram/gerais"; referenciar AD-020 |
| `.claude/conventions/backend-go.md` | **(Expandido pós-Critic)** Adicionar `## 1. Estrutura de pacotes/módulos` (árvore `backend/cmd/server/main.go` + `internal/{config,firebase,middleware,<domain>}` migrada do `CLAUDE.md`); adicionar `## 4. Permissões — checagem antes de qualquer I/O` (rule pattern migrado do `CLAUDE.md`; numeração indicativa, Architect pode posicionar dentro do bloco "actorUID & callerRole" como subseção); renumerar seções existentes conforme necessário; atualizar linha "Fonte canônica: CLAUDE.md..." no rodapé |
| `.claude/conventions/firebase.md` | Idem |
| `.claude/conventions/git-workflow.md` | Idem |
| `.claude/conventions/testing.md` | Idem |
| `.claude/conventions/tooling.md` | Idem |
| `.claude/procedures/README.md` | Atualizar ref "CLAUDE.md seção 'CI/CD — invariantes > Bootstrap manual fora do workflow'" → `conventions/git-workflow.md` ou `conventions/firebase.md` (onde o bootstrap manual passar a viver após trim) |
| `.claude/procedures/LOCAL_DEV.md` | Atualizar 4 section refs do CLAUDE.md: "Tooling do repositório" → `conventions/tooling.md`; "Variáveis de ambiente do frontend" → invariantes sangraram do `CLAUDE.md` (sobrevive) + `conventions/tooling.md §3`; "Emuladores Firebase" → invariantes sangraram (Admin SDK) + `conventions/firebase.md §2`; "Backend em dev local" → invariantes sangraram (sobrevive) |
| `.claude/procedures/FIRESTORE_BOOTSTRAP.md` | Atualizar ref "CLAUDE.md seção 'CI/CD — invariantes > Bootstrap manual fora do workflow > Cloud Firestore'" → `conventions/firebase.md §6` (Região) + `conventions/git-workflow.md` |
| `.claude/procedures/FIREBASE_AUTH_SETUP.md` | Atualizar ref "CLAUDE.md seção 'CI/CD — invariantes > Bootstrap manual fora do workflow > Firebase Authentication'" → `conventions/firebase.md §4` (Auth Google) |
| `.claude/anti-patterns/README.md` | Verificar cross-ref "CLAUDE.md — convenções positivas (o que fazer)" — provavelmente sobrevive sem mudança (genérico, não aponta seção); se for o caso, deixar como está |
| `.claude/agents/README.md` | Verificar cross-ref "CLAUDE.md — convenções do projeto" — genérico, provavelmente sobrevive sem mudança |
| `backend/internal/admin/service_integration_test.go` | Linha 19 do comentário: `// See CLAUDE.md "Testes"` → `// See .claude/conventions/testing.md §1 (regra de ouro)` |
| `specs/STATE.md` (existing ADs) | Atualizar `Onde:` em AD-001 (Estrutura de pacotes → backend-go.md §1; Convenções de camada → backend-go.md §3, pós-renumeração do Step 3), AD-003 (PATCH → backend-go.md seção "PATCH `json.RawMessage`", pós-renumeração), AD-004 (CORS → backend-go.md seção "CORS hand-rolled", pós-renumeração), AD-006 (Guards reativos → frontend-svelte.md §3), AD-007 (Logout → frontend-svelte.md §4), AD-008 (Testes → testing.md §1), AD-010 (Emuladores Java → tooling.md §1), AD-012 (CI/CD → git-workflow.md). ADs cujas seções sobrevivem inline (AD-002, AD-005, AD-009, AD-011) ficam apontando para `CLAUDE.md` "Invariantes que sangraram" (refraseado). Header line 5 ("CLAUDE.md é canônico para regras de convenção") refraseado para refletir novo arranjo. **Numeração `§` autoritativa: `tasks.md` Step 11** (AD-003/AD-004 mapeados por nome de seção para sobreviver à renumeração) |
| `specs/STATE.md` (Fase D entries) | Append AD-020 (Fase D concluída; supersedes AD-017; harness completo); mark AD-017 com `Superseded by AD-020 em 2026-05-25` no campo de origem; bump "Próxima entrada disponível: AD-020" → "AD-021"; append Quick Task `2026-05-25 — Fase D do harness concluída (...) — harness completo` |

**Files NOT modified** (declared para evitar scope creep): `mise.toml`, `lefthook.yaml`, `.github/workflows/*.yaml`, `package.json`, `go.mod`, qualquer código de backend ou frontend além do comentário em `service_integration_test.go`, `~/.claude/projects/.../memory/*.md`, arquivos em `specs/archive/*` (snapshots imutáveis), `specs/material-design/*` (refs são semânticas, apontam para invariantes que sobrevivem — pt-BR, adapter-static, guard pattern).

## Dependencies Between Steps

> Numeração atualizada pós-Critic (15 steps; novo Step 3 inserido entre o frontend migration e o README flip).

- **Step 5 (CLAUDE.md rewrite) depende de Step 2 + Step 3** — o `CLAUDE.md` reescrito vai apontar para `conventions/frontend-svelte.md §1` (Estrutura de rotas) e `conventions/backend-go.md §1` (Estrutura de pacotes/módulos) + nova seção "Permissões antes de I/O". Essas seções precisam existir antes.
- **Step 6 (diff audit) depende de Step 5** — precisa do novo `CLAUDE.md` para comparar.
- **Steps 7, 8, 9, 10 dependem de Steps 5 + 6** — só atualizam cross-refs após o `CLAUDE.md` novo estar em pé e validado.
- **Step 7 (Fonte canônica em `frontend-svelte.md`) depende de Step 2** — mesma file (lock).
- **Step 7 (Fonte canônica em `backend-go.md`) depende de Step 3** — mesma file (lock). **Adicionado pós-Critic.**
- **Step 12 depende de Step 11** — ambos editam `STATE.md` (lock); fix dos `Onde:` antigos antes de append de AD-020.
- **Step 14 depende de Steps 5, 7, 8, 9, 10, 11, 12** — verificação final precisa de tudo já aplicado.
- **Step 15 (archive) depende de Steps 13 + 14** — só move spec após status.json marcado complete e verificação OK; o lefthook da Fase C bloqueia push se `STATE.md` não foi atualizado no mesmo range (Steps 11-12 cobrem isso).

## Parallelisation Opportunities

- **Steps 2 + 3 + 4** podem rodar em paralelo (arquivos distintos: `frontend-svelte.md`, `backend-go.md`, `README.md` de conventions/; nenhum depende do CLAUDE.md trimado). **Step 3 adicionado pós-Critic.**
- **Steps 7 + 8 + 9 + 10** podem rodar em paralelo após Steps 5 e 6 — cada um toca arquivos distintos (Step 7 = 6 arquivos em `conventions/`; Step 8 = 4 em `procedures/`; Step 9 = 2 READMEs; Step 10 = 1 arquivo `.go`).
- **Step 13** (verify/update `status.json`) pode rodar em paralelo com Steps 7-12 — arquivo distinto, sem dependência (exceto a marcação final `status: complete` que vem antes do archive).

**File locks declarados:**
- `conventions/frontend-svelte.md`: Steps 2 e 7 — serial (Step 2 antes de Step 7)
- `conventions/backend-go.md`: Steps 3 e 7 — serial (Step 3 antes de Step 7) **— adicionado pós-Critic**
- `specs/STATE.md`: Steps 11 e 12 — serial (Step 11 antes de Step 12)
- `CLAUDE.md`: Step 5 só (single writer)

## Risks & Open Questions

Conhecidos para Phase 3 (Critic) escrutinizar:

1. **(Médio) Risco de perda de regra sutil.** O `CLAUDE.md` atual tem ~255 linhas; o trim alvo é 60-100. Reduzir 60% de doc com a regra "mover antes de deletar" depende do julgamento humano/Critic de que (a) toda regra está mapeada para destino em `conventions/`, ou (b) está nos 4 invariantes sangraram, ou (c) é genuinamente redundante. Step 5 (diff audit) é a defesa, mas é manual — Critic deve revisar especificamente.

2. **(Médio) Decisão de Architect: guards reativos = cross-ref, não 5º invariant.** Justificativa documentada acima ("custo de Claude não saber é menor; vite build falha rápido"). Critic deve avaliar se essa avaliação se sustenta — se discordar, fácil promover para 5º (não muda nenhum outro step, só amplia "Invariantes que sangraram" no Step 4).

3. **(Baixo) Cross-refs em código.** Apenas 1 arquivo `.go` encontrado com ref CLAUDE.md (`service_integration_test.go` linha 19 — comentário). Audit pode ter perdido refs em outros formatos (e.g. `# CLAUDE` sem `.md`). Step 1 deve confirmar exaustividade via grep mais amplo se a Critic levantar.

4. **(Baixo) AD-017 status pós-supersession.** AD-017 fica com `Superseded by AD-020 em 2026-05-25` mas o ledger nunca teve uma supersession real antes (header instrui o formato mas não há exemplos vivos). Coder pode hesitar sobre onde exatamente colocar a linha. Decisão fixada aqui: **logo após `**Onde:**`** no AD-017, em linha própria. Mantém o formato dos campos e fica visualmente óbvio.

5. **(Baixo, refinado pós-Critic) Material-design specs não-modificadas.** **4 refs** (não 3) a `CLAUDE.md` em `specs/material-design/*`: `Analyst.md:121` (pt-BR), `Analyst.md:125` (adapter-static), `Architect.md:18` (`if (browser)` guard rule), `Architect.md:219` (`if (browser)` guard rule). As 2 primeiras apontam para regras que sobrevivem (pt-BR em Convenções gerais; adapter-static em Invariantes sangraram). **As 2 últimas dependem criticamente da retenção da cláusula `if (browser)` dentro do invariant adapter-static no Step 5.** Se o coder dropar essa cláusula ao comprimir, as 2 refs ativas viram stale. Architect decide **não** modificar material-design, mas torna explícita a dependência: bullet 4 das "Invariantes que sangraram" no `CLAUDE.md` novo **deve** mencionar `if (browser)` em `goto()` dentro de `$:` blocks (já especificado no Step 5 dos tasks).

6. **(Baixo) `conventions/frontend-svelte.md` cross-refs internos.** Adicionar `## 1. Estrutura de rotas` e renumerar §1-6 → §2-7 pode quebrar referências internas (ex.: "ver §3"). Audit no Step 2 deve confirmar que não há refs `§N` numerados dentro do arquivo apontando para o que vai ser renumerado.

7. **(Baixo) Nomes de seção no `CLAUDE.md` novo.** Architect pré-define 5 partes: "Stack e identidade", "Onde encontrar o quê", "Invariantes que sangraram", "Convenções gerais", + header. Critic deve verificar se esses nomes são claros (especialmente "Invariantes que sangraram" — linguagem expressiva, mas confirma intenção: regras forjadas em incidente). Alternativas: "Invariantes críticos do projeto", "Regras forjadas em incidente". Architect mantém "sangraram" — alinha com vocabulário do mentor (`HARNESS_SETUP.md`: "anti-pattern forjado em batalha"; `anti-patterns/README.md`: "forjados em batalha").

## Architect Checklist

> Adaptado de FastAPI/Angular para Go/SvelteKit + doc-only.

- [x] Approach fits existing structure (`CLAUDE.md` + `conventions/` + `procedures/` + `STATE.md`) — sem novo padrão arquitetural
- [x] "API contract" e "schema changes" declarados explicitamente N/A (doc-only)
- [x] Sem código novo de runtime — apenas 1 linha de comentário em test file
- [x] Auth/ownership: N/A (doc-only)
- [x] Cada step toca uma única responsabilidade lógica (mover orphan; rewrite CLAUDE.md; fix cross-refs por bucket; atualizar STATE.md)
- [x] Parallelisation opportunities e file locks declarados (Steps 2+3+4 paralelo; 7+8+9+10 paralelo; locks em frontend-svelte.md, backend-go.md e STATE.md serializados)
- [x] WebSocket NOTIFY: N/A (sem mudança de estado)
- [x] Cross-cutting concerns identificados: blast radius alto no `CLAUDE.md` mitigado por "mover antes de deletar" + diff audit (Step 6) + verificação final (Step 14)
- [x] Riscos para Critic enumerados (7 itens, com mitigação ou decisão fixada)
- [x] Spec divergence rule (CLAUDE.md): se Architect decidir mover algo do `CLAUDE.md` que Analyst classificou como "sobrevive inline", refletir na supersession ou registrar AD futuro
