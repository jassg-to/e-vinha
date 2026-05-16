# Tasks: harness-knowledge-trim (Fase D do LLM Harness)

> Phase 2 output — implementation checklist.
> Each step is atomic: one file (or coherent bucket) per step.
> Dependencies and parallelisation opportunities documented in `Architect.md`.
> **Revisado pós-Critic (2026-05-25):** Step 3 novo (migração backend simétrica à frontend); total 14 → 15 steps. Renumeração propagada. Notas adicionadas em Steps 5, 6, 9, 12, 13.

### Layer: Pre-flight (read-only)

- [ ] **Step 1 — Audit cross-refs CLAUDE.md em arquivos vivos.**
  - Rodar `Grep` por `CLAUDE\.md` em `c:\src\evinha`, excluindo `specs/archive/**`.
  - Confirmar que a lista bate com o inventário em `Architect.md` "Files to Modify" (17 arquivos pós-Critic: 6 conventions com `backend-go.md` + `frontend-svelte.md` ganhando edições estruturais antes do trim, 4 procedures, 2 READMEs auxiliares, 1 backend test comment, STATE.md). Se aparecer arquivo novo, parar e levantar para revisitar escopo.
  - Read-only. Done quando lista verificada e bate com Architect.

### Layer: Migrate orphan content (move before delete — paralelizáveis entre si)

- [ ] **Step 2 — Adicionar "Estrutura de rotas" em `conventions/frontend-svelte.md`.**
  - Inserir nova seção `## 1. Estrutura de rotas` antes da atual `## 1. SSR desabilitado...`
  - Conteúdo: árvore `src/lib/...` + `src/routes/...` exatamente como hoje no `CLAUDE.md` "Estrutura de rotas — Frontend" (linhas 44-63)
  - Renumerar seções existentes: §1 SSR → §2; §2 Guards → §3; §3 Logout → §4; §4 Defesa em profundidade → §5; §5 Fallback → §6; §6 Stores → §7
  - Verificar que não há refs internas `§N` quebradas pela renumeração (grep `§\d` no arquivo antes de salvar)
  - Cross-references no rodapé: manter como está; "Fonte canônica" será atualizada no Step 7

- [ ] **Step 3 — Adicionar "Estrutura de pacotes/módulos" e "Permissões antes de I/O" em `conventions/backend-go.md`. (NOVO PÓS-CRITIC)**
  - **Inserir `## 1. Estrutura de pacotes/módulos`** no topo do arquivo, antes da atual `## 1. Módulo e imports` (que vira `## 2`). Conteúdo migrado **literalmente** do `CLAUDE.md` "Estrutura de pacotes — Backend" (linhas 24-40 do CLAUDE.md atual):
    - Árvore `backend/cmd/server/main.go` (entrypoint: config, init firebase, rotas Chi, CORS, listen) + `internal/config/` (env vars; falha rápido se obrigatória faltar) + `internal/firebase/` (singleton do Admin SDK; expõe `TokenVerifier` interface) + `internal/middleware/` (auth middleware: injeta UID no context) + `internal/<domain>/` (cada módulo: types.go, service.go, handler.go + _test.go).
    - **Não** duplicar as 4 "Convenções de camada (obrigatórias)" do CLAUDE.md aqui — essas já vivem como prosa no atual §2 ("Camadas — handler / service / types"), que após renumeração vira §3.
  - **Inserir `## 4. Permissões — checagem antes de qualquer I/O`** (numeração final fica a critério do coder; sugestão: logo após `## 3. actorUID & callerRole` porque é tematicamente próximo). Conteúdo migrado **literalmente** do `CLAUDE.md` "Permissões — checagem antes de qualquer I/O" (linhas 79-80 do CLAUDE.md atual):
    - Regra: todo método de service que requer papel mínimo retorna `&HTTPError{Code: 403, ...}` **antes** de qualquer leitura/escrita Firestore.
    - Mencionar consequência testável: é o que permite testar permissão sem mock — cross-ref para `conventions/testing.md §1` para detalhes (não duplicar o exemplo de teste).
  - **Renumerar seções existentes** conforme inserção: §1 Módulo → §2; §2 Camadas → §3; §3 actorUID → §4; (nova: §5 Permissões); §4 Escritas atômicas → §6; §5 PATCH RawMessage → §7; §6 CORS → §8; §7 Config fail-fast → §9. (Ou alternativa equivalente — o invariante é "sem perda; numeração consistente; cross-refs internos não quebram".)
  - Verificar que não há refs `§\d` internas quebradas (grep antes de salvar).
  - Cross-references no rodapé: manter como está; "Fonte canônica" será atualizada no Step 7.

- [ ] **Step 4 — Flipar status canônico em `conventions/README.md`.**
  - Remover bullet "Se uma seção diverge do `CLAUDE.md`, o `CLAUDE.md` é canônico até trimming explícito (AD-017)" (linha 15)
  - Substituir por: "`conventions/X.md` é canônica para o domínio X. `CLAUDE.md` é canônico apenas para stack, índice de descoberta, invariantes que sangraram em incidente e convenções gerais cross-domain. Trim e inversão registrados em AD-020 (2026-05-25)."
  - Cross-references no rodapé: atualizar "CLAUDE.md — fonte canônica de convenções" para "CLAUDE.md — stack, índice, invariantes sangraram, convenções gerais (canônica nesses escopos apenas)"

### Layer: Rewrite CLAUDE.md

- [ ] **Step 5 — Rewrite `CLAUDE.md` para a forma trimada.**
  - Substituir o arquivo inteiro via `Write` (não `Edit` incremental).
  - Target: 60-100 linhas. Estrutura obrigatória das 5 partes:
    1. **Header bridge** (~5 linhas): título + uma frase de propósito + lista de cross-refs para `conventions/`, `procedures/`, `anti-patterns/`, `specs/STATE.md`
    2. **Stack e identidade** (~10-15 linhas): bullets de backend, frontend, persistência, auth, localização. Mantém o que está hoje (linhas 14-20 do CLAUDE.md original) sem expandir
    3. **Onde encontrar o quê** (~10-15 linhas): índice semântico em bullets, um por domínio:
       - "Backend Go (estrutura de pacotes, camadas, escritas Firestore, permissões, PATCH, CORS): `conventions/backend-go.md`"
       - "Frontend SvelteKit (estrutura de rotas, guards reativos, logout, stores): `conventions/frontend-svelte.md`"
       - "Firebase (Admin SDK, JS SDK, Auth, rules, região): `conventions/firebase.md`"
       - "Testes (Go + Vitest, emulator gate, mocks): `conventions/testing.md`"
       - "Tooling (mise, justfile, Vite env, prettier): `conventions/tooling.md`"
       - "CI/CD + git workflow: `conventions/git-workflow.md`"
       - "Runbooks one-time (Firestore bootstrap, Auth setup, branch protection, local dev): `.claude/procedures/`"
       - "Decisões (AD), blockers, lições: `specs/STATE.md`"
    4. **Invariantes que sangraram** (~20-30 linhas, 4 inline). Cada um com: header bold de 1 linha; 2-4 linhas de regra; última linha = referência AD. Os 4 confirmados (não adicionar 5º guards reativos):
       - **Admin SDK silenciosamente escreve em prod sem vars de emulator** — `FIRESTORE_EMULATOR_HOST=localhost:8080` e `FIREBASE_AUTH_EMULATOR_HOST=localhost:9099` precisam estar no env do backend; `just api` injeta. Sem elas, writes saem pra prod sem log nem erro. Detalhe em `conventions/firebase.md §2`. AD-011.
       - **`.env.development` ganha de `.env.local` no Vite** — usar `.env.development.local` para overrides locais; nunca `.env.local`. Foi a causa real do "login não funciona" em 05/2026. Detalhe em `conventions/tooling.md §3`. AD-009.
       - **Mutação + audit no mesmo batch/transaction** — separar = audit órfão se a segunda escrita falhar. Usar `WriteBatch` ou `RunTransaction`. Detalhe em `conventions/backend-go.md` (seção "Escritas atômicas" pós-renumeração). AD-002.
       - **`adapter-static` permanente, sem SSR** — não migrar para `adapter-node`. Firebase Auth + onSnapshot são client-side. **`if (browser)` em `goto()` dentro de `$:` continua necessário** porque `vite build` executa em Node — não dropar essa cláusula ao comprimir (material-design specs ativas dependem dela; ver `Architect.md` Risk #5). Detalhe em `conventions/frontend-svelte.md §2` + `§3`. AD-005.
    5. **Convenções gerais** (~10 linhas):
       - Pt-BR em UI e mensagens de erro da API; comentários técnicos en-CA ou pt-BR
       - Datas: ISO-8601 no wire, `dd/MM/yyyy` na UI, 24h, CAD
       - Papéis: três níveis `trabalhador < delegador < admin`; sem flags booleanos; módulos em `roles.almoco`, `roles.atendimento`, etc.
       - Spec divergence: se o coder diverge de `Architect.md` por motivo técnico (ex.: `json.RawMessage`), o tipo no código vale e fica documentado no comentário; não mudar `Architect.md` retroativamente sem aprovação
       - Camada canônica: `CLAUDE.md` para stack + invariantes sangraram + convenções gerais; `conventions/X.md` para detalhes do domínio X; `Architect.md` por-feature; quando regra de domínio diverge entre lugares, `conventions/X.md` vence (AD-020)
  - Total: contar linhas antes de salvar; target estrito 60-100. Se ficar > 100, cortar mais cross-refs do "Onde encontrar". Se < 60, verificar se cortou algum bullet das convenções gerais por engano.
  - Encoding: UTF-8 sem BOM, LF line endings

- [ ] **Step 6 — Diff audit (read-only). (Reforçado pós-Critic.)**
  - Comparar `CLAUDE.md` novo contra `CLAUDE.md` antigo (via git diff ou leitura side-by-side).
  - Para cada bloco removido, marcar onde foi parar: (a) sobrevive em `Invariantes sangraram`, (b) está em `conventions/X.md §Y` (citar com nome de seção exato), (c) é redundante (justificar).
  - **Pós-Critic — checklist explícita de "danger zones" (blocos onde a versão original do plano errou):**
    - [ ] "Estrutura de pacotes — Backend" (linhas 24-40 do CLAUDE.md original) → verificar que existe em `conventions/backend-go.md §1` (criada no Step 3). **Não aceitar "está em §2"** — §2 é responsabilidades de camada, não estrutura de pacotes.
    - [ ] "Permissões — checagem antes de qualquer I/O" → verificar que existe em `conventions/backend-go.md` (nova seção criada no Step 3). **Não aceitar "está em §3"** — §3 é UID provenance. **Não aceitar "está em testing.md §1 como consequência"** — isso quebra a regra "navegável em 1 hop" (Analyst Edge Cases).
    - [ ] `if (browser)` em `goto()` dentro de `$:` → verificar que sobrevive **inline** no bullet 4 das "Invariantes que sangraram" (adapter-static). Sem isso, refs ativas em material-design viram stale.
  - Done quando 100% do conteúdo removido tem destino documentado **e** os 3 checks de danger zone passaram. Se algum item não tem destino claro, voltar e (i) adicionar à `conventions/X.md` apropriada (novo step ad-hoc), ou (ii) reintroduzir no `CLAUDE.md`.

### Layer: Fix downstream cross-refs (paralelizáveis após Step 6)

- [ ] **Step 7 — Atualizar "Fonte canônica" em `conventions/*.md` (6 arquivos).**
  - Para cada arquivo (`backend-go.md`, `firebase.md`, `frontend-svelte.md`, `git-workflow.md`, `testing.md`, `tooling.md`):
    - Localizar linha "Fonte canônica: [CLAUDE.md](../../CLAUDE.md) seções..."
    - Substituir por: "Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável a este domínio) + convenções gerais. Histórico: AD-017 (criação com débito de duplicação) → AD-020 (trim e inversão de canônico)."
    - Se houver "ver `CLAUDE.md` seção X" no corpo (não no rodapé), revisar caso a caso: se a seção sobrevive em "Invariantes sangraram", manter ref; se foi migrada, apontar para o local atual em `conventions/`; se foi deletada por redundância, remover ref
  - **Atenção a locks:** `backend-go.md` foi editado no Step 3; `frontend-svelte.md` foi editado no Step 2. Step 7 é a segunda passada em ambos — não sobrescrever as seções adicionadas.

- [ ] **Step 8 — Atualizar cross-refs em `procedures/*.md` (4 arquivos).**
  - `procedures/README.md`: linha "CLAUDE.md seção 'CI/CD — invariantes > Bootstrap manual fora do workflow'" → apontar para `conventions/git-workflow.md` (deploy/preview) e `conventions/firebase.md §5` (rules) + `conventions/firebase.md §6` (região) + `conventions/firebase.md §4` (Auth)
  - `procedures/LOCAL_DEV.md`: rodapé cross-references, linha que cita 4 seções:
    - "Tooling do repositório" → `conventions/tooling.md`
    - "Variáveis de ambiente do frontend" → `CLAUDE.md` Invariantes sangraram (Vite env) + `conventions/tooling.md §3`
    - "Emuladores Firebase" → `CLAUDE.md` Invariantes sangraram (Admin SDK) + `conventions/firebase.md §2` + `conventions/tooling.md §1` (Java)
    - "Backend em dev local" → `CLAUDE.md` Invariantes sangraram (Admin SDK)
  - `procedures/FIRESTORE_BOOTSTRAP.md`: rodapé cross-references, "CLAUDE.md seção 'CI/CD — invariantes > Bootstrap manual fora do workflow > Cloud Firestore'" → `conventions/firebase.md §6` (Região) + `conventions/git-workflow.md`
  - `procedures/FIREBASE_AUTH_SETUP.md`: rodapé cross-references, "CLAUDE.md seção 'CI/CD — invariantes > Bootstrap manual fora do workflow > Firebase Authentication'" → `conventions/firebase.md §4`

- [ ] **Step 9 — Atualizar `anti-patterns/README.md` e `agents/README.md`. (Refinado pós-Critic.)**
  - **`anti-patterns/README.md`:**
    - Linha 5 (mencionada no Critic, originalmente não-listada): "Erros teóricos ('isso poderia dar errado') pertencem ao `CLAUDE.md` como convenção positiva — não aqui como anti-pattern." → **manter como está** (genérico, ainda válido — `CLAUDE.md` continua tendo "convenções gerais" e "invariantes sangraram" que cumprem esse papel). **Marcado explicitamente como intentional skip** para o coder não pensar que o audit perdeu algo.
    - Linha 22: "[CLAUDE.md](../../CLAUDE.md) — convenções positivas (o que fazer)" → atualizar para "convenções gerais + invariantes que sangraram. Convenções por domínio em `conventions/`"
  - **`agents/README.md`:**
    - Linha 27: "[CLAUDE.md](../../CLAUDE.md) — convenções do projeto" → atualizar para "stack + convenções gerais. Convenções por domínio em `conventions/`"

- [ ] **Step 10 — Atualizar comentário em `backend/internal/admin/service_integration_test.go`.**
  - Linha 19: `// See CLAUDE.md "Testes" — unit and integration tests must stay in separate`
  - Substituir por: `// See .claude/conventions/testing.md §1 (regra de ouro) — unit and integration tests must stay in separate`
  - Linha 20 segue inalterada
  - Apenas comentário; sem alteração de comportamento de teste

### Layer: STATE.md ledger (lock — serializado)

- [ ] **Step 11 — Fix `Onde:` em ADs existentes (`STATE.md`).**
  - Header line 5: `> CLAUDE.md é canônico para regras de convenção; este ledger registra decisões com data e contexto (quando, por quê, onde). Não há conflito — são camadas complementares.` → Substituir por: `> CLAUDE.md é canônico para stack, índice, invariantes que sangraram e convenções gerais; conventions/X.md é canônica para o domínio X; este ledger registra decisões com data e contexto. Inversão registrada em AD-020 (2026-05-25).`
  - Para cada AD com `CLAUDE.md seção...` no `Onde:`, atualizar segundo o mapa (numerações `§` são pós-renumeração dos Steps 2 e 3):
    - **AD-001** linha 25: "Estrutura de pacotes — Backend" → `conventions/backend-go.md §1` (nova seção criada no Step 3); "Convenções de camada" → `conventions/backend-go.md §3` (renumeração de §2 → §3 após inserção)
    - **AD-002** linha 33: "Escritas atômicas com auditoria" → `CLAUDE.md` "Invariantes que sangraram" + `conventions/backend-go.md` seção "Escritas atômicas" (numeração pós-renumeração)
    - **AD-003** linha 41: "Payloads PATCH com semântica de null" → `conventions/backend-go.md` seção "PATCH `json.RawMessage`" (numeração pós-renumeração)
    - **AD-004** linha 49: "CORS — hand-rolled..." → `conventions/backend-go.md` seção "CORS hand-rolled" (numeração pós-renumeração)
    - **AD-005** linha 57: "svelte.config.js — sem SSR..." → `CLAUDE.md` "Invariantes que sangraram" + `conventions/frontend-svelte.md §2`
    - **AD-006** linha 65: "Guards reativos..." → `conventions/frontend-svelte.md §3`
    - **AD-007** linha 73: "Logout — ordem é crítica" → `conventions/frontend-svelte.md §4`
    - **AD-008** linha 81: "Testes — regra de ouro" → `conventions/testing.md §1`
    - **AD-009** linha 89: "Variáveis de ambiente do frontend — precedência do Vite" → `CLAUDE.md` "Invariantes que sangraram" + `conventions/tooling.md §3`
    - **AD-010** linha 97: "Emuladores Firebase — Java é dependência obrigatória" → `conventions/tooling.md §1` + `conventions/firebase.md §2`
    - **AD-011** linha 105: "Backend em dev local — env vars do Admin SDK" → `CLAUDE.md` "Invariantes que sangraram" + `conventions/firebase.md §2`
    - **AD-012** linha 113: "CI/CD — invariantes" → `conventions/git-workflow.md` + `conventions/firebase.md §5,§6` (rules + região)
    - **AD-017** linha 153: "Por que NÃO trimar..." + "CLAUDE.md (arquivo canônico original)" → manter como está (contexto histórico da decisão; supersession marker do Step 12 esclarece estado atual)
  - Done quando todos os `Onde:` apontam para destinos válidos pós-trim

- [ ] **Step 12 — Registrar Fase D em `STATE.md`. (Format pós-Critic.)**
  - Header linha 7 ("> Próxima entrada disponível: AD-020, B-001, L-001."): atualizar para `> Próxima entrada disponível: AD-021, B-001, L-001.`
  - No bloco AD-017, adicionar nova linha logo após `**Onde:**`, **usando o formato exato documentado no header do STATE.md (linha 4): sem bold, sem colon após "Superseded by"**:
    ```
    Superseded by AD-020 em 2026-05-25
    ```
  - Após AD-019 (linha ~179) e antes da seção `## Blockers (B)`, inserir AD-020:
    ```
    ### AD-020: Fase D do harness — trim de `CLAUDE.md`; conventions/ canônica por domínio; harness completo (supersedes AD-017)

    **Data:** 2026-05-25
    **Razão:** AD-017 deferiu o trim de `CLAUDE.md` argumentando que `conventions/` ainda não tinha provado valor. Durante as Fases B (AD-018) e C (AD-019), `conventions/` foi consultada de fato — os cross-refs entre `backend-go.md`, `firebase.md`, `tooling.md` e os ADs do `STATE.md` foram seguidos pelo Claude e pelo coder em incidentes reais. A duplicação entre `CLAUDE.md` (~255 linhas) e `conventions/` virou puro custo (toda atualização exige editar dois arquivos; contexto inicial inchado em toda sessão). Esta AD fecha o débito:
    - `CLAUDE.md` reescrito para 60-100 linhas com 5 partes: header bridge, Stack e identidade, "Onde encontrar o quê" (índice semântico para conventions/), "Invariantes que sangraram" (4 regras inline — AD-002/AD-005/AD-009/AD-011 — escolhidas porque a ausência causa escrita silenciosa em prod, login quebrado, audit órfão ou migração impossível), Convenções gerais (pt-BR, datas, papéis, spec divergence, camada canônica).
    - "Estrutura de rotas — Frontend" migrada do `CLAUDE.md` para `conventions/frontend-svelte.md §1` (renumerou §1-6 atuais → §2-7).
    - "Estrutura de pacotes — Backend" e "Permissões — checagem antes de qualquer I/O" migradas para `conventions/backend-go.md` como novas seções (correção pós-Critic: alegação inicial de que estavam em §2/§3 era falsa — §2 cobre só responsabilidades de camada; §3 cobre só UID provenance).
    - `conventions/README.md` flipa status canônico: `conventions/X.md` é canônica para o domínio X; `CLAUDE.md` canônico apenas para os 5 escopos acima.
    - Cross-refs ativos atualizados em `procedures/*.md`, `anti-patterns/README.md`, `agents/README.md`, 12 ADs do `STATE.md`, 1 comentário em `service_integration_test.go`. Specs arquivadas (snapshots) e specs ativas com refs semânticas (material-design) não tocadas — retenção da cláusula `if (browser)` dentro do invariant adapter-static no `CLAUDE.md` novo é o que mantém as 4 refs ativas válidas.

    Esta é a **4ª e última fase** do harness (A=knowledge, B=automation, C=CI/gates, D=trim/canônico). Harness conforme `HARNESS_SETUP.md` está completo. Evoluções futuras viram features comuns.

    **Onde:** `CLAUDE.md` (rewrite), `.claude/conventions/` (frontend-svelte.md §1, backend-go.md §1 + Permissões, README.md), `.claude/procedures/` (refs), `specs/STATE.md` (esta AD + AD-017 superseded marker), `backend/internal/admin/service_integration_test.go` (linha 19); spec em `specs/archive/2026-05-25-harness-knowledge-trim/`
    ```
  - Em "Quick Tasks Completed" (final do arquivo), adicionar linha: `- 2026-05-25 — Fase D do harness concluída (specs/archive/2026-05-25-harness-knowledge-trim/, ver AD-020) — harness completo`

### Layer: Spec tracking

- [ ] **Step 13 — Verify/update `specs/harness-knowledge-trim/status.json`. (Reframed pós-Critic.)**
  - **Arquivo já existe** (criado no fim da Fase 2). Verificar shape atual:
    ```json
    {
      "feature": "harness-knowledge-trim",
      "status": "ready",
      "current_step": 0,
      "total_steps": 15,
      "completed_steps": [],
      "errors": []
    }
    ```
  - Confirmar `total_steps: 15` (bumpado de 14 na revisão pós-Critic). Se ainda estiver em 14, atualizar.
  - Atualizar `current_step`/`completed_steps` conforme o coder progride durante a execução (padrão da Fase A/B/C).
  - Antes do Step 15 (archive), marcar `status: "complete"` e `current_step: 15`.

### Layer: Verification (read-only)

- [ ] **Step 14 — Sanity check final. (Reforçado pós-Critic.)**
  - `wc -l CLAUDE.md` deve retornar valor entre 60 e 100. Fora desse range, voltar ao Step 5.
  - `Grep "CLAUDE\.md seção"` em `c:\src\evinha` (excluindo `specs/archive/`) — para cada hit, verificar que a seção citada existe no `CLAUDE.md` novo OU foi atualizada para apontar para `conventions/X.md`. Zero refs quebrados.
  - `Grep "Fonte canônica.*CLAUDE\.md"` em `c:\src\evinha\.claude\conventions\` — não deve haver nenhuma ocorrência (todas foram refraseadas no Step 7).
  - `Grep "AD-017"` em `STATE.md` — deve aparecer pelo menos: (a) no bloco AD-017 com `Superseded by AD-020 em 2026-05-25` (sem bold, sem colon — conforme header do STATE.md), (b) no bloco AD-020 com `supersedes AD-017`.
  - **Pós-Critic — danger zone checks finais:**
    - [ ] `Grep "## 1\. Estrutura de pacotes"` em `conventions/backend-go.md` — deve retornar match (Step 3 plantou).
    - [ ] `Grep "Permissões"` em `conventions/backend-go.md` — deve retornar match em seção própria (não dentro do §3 actorUID).
    - [ ] `Grep "if \(browser\)"` em `CLAUDE.md` novo — deve retornar match dentro do bullet 4 ("adapter-static"). Sem isso, material-design refs ficam stale.
    - [ ] `Grep "## 1\. Estrutura de rotas"` em `conventions/frontend-svelte.md` — deve retornar match (Step 2 plantou).
  - `status.json` tem `total_steps: 15`.
  - Done quando todos os checks passam.

### Layer: Archive

- [ ] **Step 15 — Arquivar a spec.**
  - Mover `specs/harness-knowledge-trim/` → `specs/archive/2026-05-25-harness-knowledge-trim/`
  - Usar `git mv` (preserva histórico) ou equivalente; em Windows/PowerShell: `git mv specs/harness-knowledge-trim specs/archive/2026-05-25-harness-knowledge-trim`
  - O hook da Fase B + lefthook da Fase C **vão validar** que `STATE.md` foi atualizado no mesmo range — Steps 11 e 12 cobrem isso. Se o gate disparar, é porque algum commit do range não inclui STATE.md (revisar staging).
  - Após archive, marcar `status.json` final (`status: "complete"`) — opcionalmente fora do range do archive se preferir commit separado.

---

### Cadência de commits (sugestão para o Coder)

Não é obrigatório, mas para facilitar revisão e bisect:
1. Commit A: Steps 2 + 3 + 4 (orphan migration frontend + backend + README flip) — **bloco "move before delete"**
2. Commit B: Step 5 (CLAUDE.md rewrite)
3. Commit C: Steps 7 + 8 + 9 + 10 (cross-refs downstream)
4. Commit D: Steps 11 + 12 (STATE.md update + AD-020) — **este commit precisa incluir o mv do Step 15** para o lefthook archive gate passar
5. Commit E (se separado): Step 13 (status.json) — pode estar no Commit D
6. Steps 1 (audit) e 6 + 14 (read-only verifications) não geram commit
