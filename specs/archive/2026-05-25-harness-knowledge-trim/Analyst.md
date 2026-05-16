# Analyst: harness-knowledge-trim (Fase D do LLM Harness)

> Phase 1 — Problem definition. Approved before architecture begins.
> Esta é a **Fase D de 4** do setup do LLM Harness Engineering — a última. Fecha o débito do AD-017 ("trim de `CLAUDE.md` deferido") agora que `conventions/` provou valor durante as Fases B e C.
> Guia de referência: `HARNESS_SETUP.md` (filosofia "CLAUDE.md gigante = Claude esquece o meio; mantém root enxuto, conventions/ por domínio").

## Goal / Outcome

**Scope classification:** Large

Eliminar a **duplicação efetiva** entre `CLAUDE.md` e `.claude/conventions/`. Hoje as mesmas regras críticas (escritas atômicas, CORS hand-rolled, guards reativos, Vite env precedence, emulator vars, testes sem emulator, CI/CD invariantes) vivem em ambos os lugares — `CLAUDE.md` declara-se canônico ("se diverge, CLAUDE.md ganha") e `conventions/` é "extrato organizado por domínio". Esse arranjo foi consciente em AD-017 ("blast radius de trim simultâneo com criação de conventions/ é alto"), mas teve dois efeitos colaterais:

1. **Toda atualização de regra exige editar dois arquivos** (ou aceitar drift silencioso entre eles)
2. **Claude lê 255 linhas de CLAUDE.md em toda sessão** sem precisar — porque os detalhes que ele invoca de fato estão em `conventions/` quando ele precisa de profundidade

`conventions/` cumpriu o critério "provar valor" definido em AD-017: durante a Fase B (hooks `.mjs`) e Fase C (lefthook + CI gates), foi consultado de fato — os cross-refs entre `backend-go.md`, `firebase.md`, `tooling.md` e os ADs de STATE.md foram seguidos pelo Claude e pelo coder. A duplicação agora é puro custo sem ganho.

**User need:** Liz quer que:

1. `CLAUDE.md` fique **~80-100 linhas** com: (a) stack/identidade, (b) índice de onde encontrar cada domínio, (c) os 3-4 invariantes que sangraram em incidente (e que justificam estar no topo da memória do Claude), (d) convenções gerais cross-domain (pt-BR, papéis, spec divergence, meta-regra `CLAUDE.md vs Architect.md`).
2. Cada seção restante no `CLAUDE.md` aponte semanticamente para `conventions/X.md §Y` quando há detalhe — Claude descobre lazy quando precisa, não infla contexto inicial.
3. O conteúdo órfão hoje só no `CLAUDE.md` ("Estrutura de rotas — Frontend") seja migrado para `conventions/frontend-svelte.md` como nova seção.
4. `conventions/README.md` perca a frase "se uma seção diverge do `CLAUDE.md`, o `CLAUDE.md` é canônico até trimming explícito (AD-017)" — porque o trim aconteceu e o status de fonte canônica passa para `conventions/` no domínio respectivo.
5. STATE.md ganhe AD-020 marcando: trim concluído, supersedes AD-017, harness completo (Fases A-D), próxima entrada AD-021.
6. A spec seja arquivada em `specs/archive/2026-05-25-harness-knowledge-trim/` ao fim (conforme ritual já enforçado pelo hook da Fase B + lefthook da Fase C).

### O plano em 4 fases (contexto final)

| Fase | Spec | Status |
|---|---|---|
| **A** | `specs/archive/2026-05-23-harness-knowledge/` | Concluída (AD-013, AD-017) |
| **B** | `specs/archive/2026-05-24-harness-automation/` | Concluída (AD-018) |
| **C** | `specs/archive/2026-05-25-harness-ci/` | Concluída (AD-019) |
| **D** | `specs/harness-knowledge-trim/` (este) | **Em planejamento — fecha o harness** |

Depois desta fase o harness está completo conforme intenção original; evoluções viram features comuns.

---

## Scope

### Included

**Arquivos a criar/modificar:**

1. **`CLAUDE.md`** (rewrite ~255 → ~80-100 linhas) com a estrutura híbrida:
   - **Header** (já existente, ajustar): lista de cross-refs para `conventions/`, `procedures/`, `anti-patterns/`, `specs/STATE.md` — uma linha cada
   - **Stack e identidade** (mantém quase como está, ~15 linhas): backend Go+Chi, frontend SvelteKit, Firestore, Firebase Auth, pt-BR/CAD
   - **Onde encontrar o quê** (NOVO, ~10 linhas): índice semântico "padrão de backend → `conventions/backend-go.md`", "guards reativos → `frontend-svelte.md §2`", etc. — um bullet por domínio
   - **Invariantes que sangraram** (~25 linhas, 3-4 regras): manter inline porque o custo de Claude não saber disso é alto e o incidente já aconteceu. Os candidatos confirmados:
     - Admin SDK silenciosamente escreve em prod sem `FIRESTORE_EMULATOR_HOST` / `FIREBASE_AUTH_EMULATOR_HOST` (referência: AD-011)
     - `.env.development` ganha de `.env.local` na precedência do Vite (referência: AD-009; causa real do "login não funciona" em maio/2026)
     - Mutação + audit no **mesmo** batch/transaction — separar = audit órfão (referência: AD-002)
     - `adapter-static` permanente, sem SSR — não migrar (referência: AD-005)
   - **Convenções gerais** (~15 linhas, mantém): pt-BR para UI/erros API, ISO-8601 + dd/MM/yyyy + 24h + CAD, papéis `trabalhador < delegador < admin` sem flags, spec divergence rule, meta-regra `CLAUDE.md vs Architect.md`
   - Cada seção que sobrevive ganha `> Detalhe em conventions/X.md §Y` no início se há aprofundamento disponível

2. **`.claude/conventions/frontend-svelte.md`** (modificação) — adicionar nova `## 1. Estrutura de rotas` (antes de `## 1. SSR desabilitado...` que vira `## 2`) com a árvore de diretórios `src/lib/` + `src/routes/` que hoje vive só no `CLAUDE.md`. Renumerar §1-6 atuais → §2-7. Sem perda de informação na migração.

3. **`.claude/conventions/backend-go.md`** (modificação — **adicionado por revisão pós-Critic**) — adicionar duas seções novas migradas do `CLAUDE.md` antes do trim:
   - `## 1. Estrutura de pacotes/módulos` (renumerar atual §1 "Módulo e imports" → §2, §2 "Camadas" → §3, etc.): árvore `backend/cmd/server/main.go` + `internal/{config,firebase,middleware,<domain>}` com a linha de papel de cada um (entrypoint Chi/CORS; env vars fail-fast; Admin SDK singleton + `TokenVerifier` interface; injeção de UID no context).
   - `## 4. Permissões — checagem antes de qualquer I/O` (numeração final fica a critério do Architect dentro do bloco; sugestão: logo após "actorUID & callerRole" porque é tematicamente próximo): regra de que todo método de service que requer papel mínimo retorna `&HTTPError{Code: 403, ...}` **antes** de qualquer leitura/escrita Firestore — é o que viabiliza tests de permissão sem mock (consequência testável já vive em `testing.md §1`, mas o padrão backend precisa de casa própria em backend-go.md).
   Sem perda de informação na migração.

4. **`.claude/conventions/README.md`** (modificação) — remover/atualizar a linha "se uma seção diverge do `CLAUDE.md`, o `CLAUDE.md` é canônico até trimming explícito (AD-017)" para refletir o novo arranjo: `conventions/X.md` é canônico para o domínio X; `CLAUDE.md` é canônico apenas para stack, índice, invariantes que sangraram e convenções gerais cross-domain.

5. **`specs/STATE.md`** (modificação):
   - Adicionar **AD-020** ("Fase D do harness — trim de `CLAUDE.md`; conventions/ promovida a canônica por domínio; harness completo"; explicita supersession de AD-017)
   - Marcar AD-017 com `Superseded by AD-020 em 2026-05-25` (no campo de origem, formato já em uso em outras superseções do ledger)
   - Atualizar "Próxima entrada disponível" para AD-021
   - Adicionar linha em "Quick Tasks Completed": `2026-05-25 — Fase D do harness concluída (specs/archive/2026-05-25-harness-knowledge-trim/, ver AD-020) — harness completo`

6. **`specs/harness-knowledge-trim/status.json`** (existir, mas não completado — marcado quando implementação terminar) — mesma convenção das fases anteriores. **Nota pós-Critic:** arquivo já foi criado no fim da Fase 2 com `total_steps: 14`; revisão pós-Critic bumpa para `total_steps: 15` (inserção do step de migração backend).

7. **Archive ritual** (ao fim): mover `specs/harness-knowledge-trim/` → `specs/archive/2026-05-25-harness-knowledge-trim/`. Os hooks da Fase B + lefthook da Fase C validam que STATE.md foi atualizado no mesmo range de commits.

### Excluded (non-goals)

- **Criar `conventions/general.md`** para pt-BR + papéis + spec divergence — esse conteúdo é meta (cruza todos os domínios) e perde contexto se sair do `CLAUDE.md`. Confirmado por Liz: "Gerais ficam no CLAUDE.md".
- **Deletar "Estrutura de pacotes — Backend" e "Estrutura de rotas — Frontend" sem migração** ("derivar do código") — argumento do mentor sobre derivabilidade tem mérito, mas remove o ponto de entrada para um novo Claude que ainda não leu o código. **Ambas são migradas (não deletadas):** estrutura de pacotes Backend para nova seção `## 1. Estrutura de pacotes/módulos` em `conventions/backend-go.md` (simetria com a migração frontend; a assertiva inicial "já está em `backend-go.md §2`" foi falsificada pela Critic — `§2` cobre só responsabilidades de camada handler/service/types, **não** a árvore `cmd/server/main.go` + `internal/{config,firebase,middleware}`); estrutura de rotas Frontend migra para `conventions/frontend-svelte.md §1`. Mesmo tratamento se aplica a "Permissões — checagem antes de qualquer I/O": padrão também migrado para `conventions/backend-go.md` como nova seção (rule não existia explícita lá — `§3` cobre apenas UID provenance, não a regra "service retorna 403 **antes** de qualquer I/O Firestore").
- **`@import` (auto-load eager) de `conventions/`** no header do `CLAUDE.md` — inflaria o contexto inicial de toda sessão em ~500 linhas. Trade-off rejeitado: prefere-se discovery lazy via cross-refs semânticos. Confirmado por Liz.
- **Trim do header do `CLAUDE.md`** (a ponte de cross-refs hoje no top) — fica como está (4 linhas). É exatamente o "índice" que esta fase quer preservar.
- **Reorganizar arquivos de `conventions/`** (ex.: dividir `tooling.md` em `vite.md` + `mise.md` + `just.md`) — out of scope; cada arquivo está sob 100 linhas e coeso. Reconsiderar se algum passar de 200 linhas (limite definido em `conventions/README.md`).
- **Criar novos arquivos em `anti-patterns/`** — pasta intencionalmente vazia conforme regra "anti-pattern só entra depois de incidente real". Trim do CLAUDE.md não dispara nenhum anti-pattern novo.
- **Modificar `procedures/`** — runbooks já estão na forma final desejada. Sem mudança.
- **Modificar `mise.toml`, `lefthook.yaml`, `.github/workflows/`** — esta fase é doc-only. Não toca tooling nem CI.
- **Adicionar/remover `agents/`, `hooks/`, `skills/`** — comportamento automatizado fica como está (configurado em Fase B/C).
- **Migrar `CLAUDE.md` para `AGENTS.md`** (padrão cross-tool mencionado no mapa do mentor) — não pedido; aumentaria blast radius sem ganho claro para este projeto solo + Claude Code-only.
- **Atualizar memórias em `~/.claude/projects/c--src-evinha/memory/`** — memórias persistem entre sessões e refletem estado pessoal de Liz, não convenção de projeto. Não tocar.
- **Mudar a localização do `CLAUDE.md`** (raiz do repo) — convenção do Claude Code é raiz; manter.
- **Adicionar testes para o trim** — change é doc-only; o "teste" é leitura humana e o eval da Fase 4b confirmando que nenhuma informação crítica sumiu.

---

## Behaviour

Declarações do que o sistema deve fazer, sem prescrever implementação.

- **Quando** um novo Claude (ou Liz após hiato) abre uma sessão no projeto e o sistema carrega `CLAUDE.md`, o arquivo **deve** ter ≤100 linhas e cobrir: (a) stack, (b) onde encontrar profundidade de cada domínio, (c) os invariantes que sangraram em incidente, (d) convenções gerais cross-domain.

- **Quando** Claude precisa de detalhe sobre um padrão de backend, frontend, firebase, testes, tooling ou CI/CD, ele **deve** encontrar uma referência semântica no `CLAUDE.md` apontando para o arquivo de `conventions/` correto (com seção se aplicável), e a regra detalhada **deve** existir lá sem duplicação no `CLAUDE.md`.

- **Quando** um padrão tem rationale que **sangrou em incidente real** (Admin SDK silencioso em prod, Vite env precedence, escritas atômicas, SSR off), a regra **deve** continuar no `CLAUDE.md` com o nível de detalhe mínimo para ação correta — porque o custo de Claude não saber é alto e o incidente provou a relevância.

- **Quando** Liz (ou um futuro colaborador) lê `conventions/frontend-svelte.md`, **deve** encontrar a estrutura de rotas/lib do SPA como `## 0. Estrutura de rotas` — a árvore de diretórios não pode estar perdida nem só no `CLAUDE.md` após o trim.

- **Quando** alguém abre `conventions/README.md` para entender o papel da pasta, **deve** ler que `conventions/X.md` é canônica para o domínio X — sem a antiga ressalva "CLAUDE.md é canônico até trim explícito".

- **Quando** o coder for arquivar esta spec, o hook da Fase B + lefthook da Fase C **devem** validar que `STATE.md` foi atualizado no mesmo range de commits (AD-020 + supersession de AD-017 + Quick Tasks). Se faltar update, archive é bloqueado — comportamento já enforçado, não muda nesta fase.

- **Quando** o ledger é lido após esta fase, AD-017 **deve** aparecer marcado `Superseded by AD-020 em 2026-05-25`, e AD-020 **deve** referenciar AD-017 explicitamente no texto (formato `supersedes AD-017`).

---

## Rules & Constraints

- **Conteúdo não pode ser perdido.** O trim é movimentação + condensação, não exclusão. Toda regra do `CLAUDE.md` atual ou (a) sobrevive no `CLAUDE.md` (se faz parte dos 3-4 invariantes / convenções gerais / stack), ou (b) já está em `conventions/X.md`, ou (c) é movida para `conventions/X.md` antes do delete. Auditável diff a diff.

- **Cross-refs no `CLAUDE.md` devem ser específicos.** Não "ver conventions/", e sim "ver `conventions/backend-go.md §4` para detalhes". A referência sem número de seção é ruído; com número, é navegável.

- **Sem `@import` no `CLAUDE.md`.** Confirmado: discovery é lazy. O header lista os diretórios uma vez; cada seção remanescente aponta para seu arquivo de profundidade.

- **`conventions/X.md` torna-se canônico para o domínio X após esta fase.** Se há divergência entre `CLAUDE.md` e `conventions/backend-go.md` em algum ponto após o trim, `conventions/backend-go.md` vence — e o `CLAUDE.md` deve ser corrigido ou perder o ponto de duplicação remanescente. O `README.md` de `conventions/` deve refletir essa inversão.

- **AD-020 é uma supersession explícita de AD-017**, não apenas uma decisão paralela. O formato deve seguir o padrão já documentado em `STATE.md` (`supersedes AD-XXX` no novo, `Superseded by AD-NNN em YYYY-MM-DD` no antigo).

- **Encoding e formato:** UTF-8 sem BOM, LF line endings. `CLAUDE.md` mantém Markdown GFM com tabela/code fences existentes onde sobreviverem. Idioma: pt-BR para todo texto novo (consistente com convenção atual).

- **Sem alteração de comportamento de tooling, CI, hooks ou código.** Doc-only. Nenhum job CI roda diferente; nenhum hook dispara diferente; nenhum teste roda diferente. Se a Eval da Fase 4b detectar mudança de comportamento, é regressão.

- **Archive ritual obrigatório ao fim.** Mover spec para `specs/archive/2026-05-25-harness-knowledge-trim/` no mesmo commit (ou range) em que `STATE.md` ganha AD-020. O lefthook da Fase C bloqueia push se essa condição não bater.

---

## Edge Cases

| Cenário | Comportamento esperado |
|---|---|
| Durante o trim, Liz encontra uma regra no `CLAUDE.md` que **não está** em `conventions/` nem cabe em "invariantes que sangraram" | Mover para a seção apropriada de `conventions/X.md` antes de deletar do `CLAUDE.md`. Se não há arquivo de domínio correspondente, parar e revisitar Scope (caso de criar `conventions/Y.md` novo deve ser explícito) |
| Após trim, uma regra do `CLAUDE.md` está duplicada literal em `conventions/X.md` | Deletar do `CLAUDE.md` e deixar só o cross-ref semântico. A versão de `conventions/` é a canônica daqui em diante |
| Após trim, uma regra do `CLAUDE.md` está semanticamente equivalente mas redigida diferente em `conventions/X.md` | Aceitar a versão de `conventions/X.md` como canônica; deletar do `CLAUDE.md`. Se a redação de `conventions/X.md` está pior, primeiro melhorar lá, depois deletar do `CLAUDE.md` |
| Após trim, `CLAUDE.md` passa de 100 linhas (e.g. 120) | Revisitar quais "invariantes que sangraram" podem virar cross-ref em vez de inline. Limite-alvo é firme: o ponto do trim é descer de ~255 para ≤100 |
| Após trim, `CLAUDE.md` fica abaixo de 60 linhas | Investigar: provavelmente algum invariante crítico ou convenção geral foi cortado demais. Comparar com a lista mínima desta spec |
| Coder esquece de marcar AD-017 como superseded | `STATE.md` fica inconsistente (AD-020 referencia supersession mas AD-017 não aponta de volta). Eval da Fase 4b deve detectar. Reabrir spec até consistência |
| `conventions/frontend-svelte.md` ganha `## 0. Estrutura de rotas` mas a numeração das seções existentes precisa ser ajustada | Renumerar `## 1`, `## 2`, ... para `## 1`, `## 2`, ... ficando "Estrutura de rotas" como `## 0` ou mover para `## 1` e reordenar — decisão do Architect; o invariante é "sem perda de informação e sem cross-ref quebrado" |
| Cross-refs externos para `CLAUDE.md` (ex.: em specs arquivadas, em `conventions/X.md` que diz "ver CLAUDE.md seção Y") quebram porque seção Y foi deletada | Aceitar quebra histórica em specs arquivadas (são snapshots imutáveis). Atualizar cross-refs em arquivos vivos (`conventions/*.md`, `procedures/*.md`) durante o trim |
| Após trim, alguém pergunta "onde está a regra X que estava no `CLAUDE.md`?" | Resposta deve ser navegável em 1 hop: ler `CLAUDE.md` "Onde encontrar o quê" → abrir `conventions/X.md`. Se exigir mais de 1 hop, índice está vago demais |
| Hook da Fase B reclama de archive sem update STATE.md mesmo com AD-020 commitado | Verificar se o range que o hook analisa cobre o commit do AD-020 (e.g. squash merge vs. fast-forward muda o range). Comportamento já testado na Fase C — não esperado regredir |

---

## Open Questions

Todas resolvidas via diálogo pré-spec; registradas aqui para auditoria.

| Pergunta | Resposta |
|---|---|
| Quão fundo deve ir o trim? | **Híbrido (~80-100 linhas).** Stack + índice + 3-4 invariantes que sangraram + convenções gerais. Confirmado por Liz. |
| Como o `CLAUDE.md` aponta para `conventions/` depois do trim? | **Lista no header + cross-refs semânticos inline** (`ver conventions/X.md §Y`). Discovery lazy. Sem `@import`. Confirmado por Liz. |
| Onde vai "Estrutura de rotas — Frontend" (hoje só no `CLAUDE.md`)? | **Para `conventions/frontend-svelte.md`** como nova `## 0. Estrutura de rotas`. Confirmado por Liz. |
| Onde vão "Convenções gerais" (pt-BR, papéis, spec divergence, meta-regra)? | **Ficam no `CLAUDE.md`.** São meta, cruzam todos os domínios, perdem contexto se saírem. Confirmado por Liz. |
| Esta fase fecha o harness? | **Sim.** AD-020 registra "Fase D concluída; harness completo". Spec arquivada em `specs/archive/2026-05-25-harness-knowledge-trim/`. Confirmado por Liz. |
| Quais são os 3-4 invariantes que ficam no `CLAUDE.md`? | **Os 4 que sangraram em incidente:** (1) Admin SDK + emulator vars (AD-011), (2) Vite env precedence (AD-009), (3) mut+audit no mesmo batch/tx (AD-002), (4) adapter-static permanente (AD-005). Critério: regra cuja ausência causaria escrita silenciosa em prod, login quebrado, audit órfão, ou migração impossível. Confirmado pela lista preview da pergunta de profundidade. |
| `conventions/general.md` (novo arquivo)? | **Não.** Confirmado por Liz: "Gerais ficam no CLAUDE.md". |
| `@import` auto-load? | **Não.** Confirmado por Liz: contexto inicial não infla. |
| Deletar estruturas de pacote/rota sem migração? | **Não.** Estrutura de pacotes Backend já está em `backend-go.md §2`; Estrutura de rotas Frontend migra para `frontend-svelte.md §0`. Sem deletar. |

---

## Definition of Done

- [ ] `CLAUDE.md` tem entre 60-100 linhas, com as 5 partes definidas (header, stack, índice, invariantes que sangraram, convenções gerais)
- [ ] Toda regra removida do `CLAUDE.md` está presente em `conventions/X.md` (auditável diff a diff)
- [ ] `conventions/frontend-svelte.md` tem `## 0. Estrutura de rotas` (ou equivalente como `## 1` renumerado) com a árvore `src/lib/` + `src/routes/`
- [ ] `conventions/README.md` não tem mais a frase "CLAUDE.md é canônico até trimming explícito (AD-017)"; em seu lugar, declara `conventions/X.md` como canônica para o domínio X
- [ ] `specs/STATE.md` tem AD-020 referenciando supersession de AD-017; AD-017 marcado `Superseded by AD-020 em 2026-05-25`; "Próxima entrada disponível" = AD-021; entrada em "Quick Tasks Completed" registrando a conclusão da Fase D e do harness completo
- [ ] `CLAUDE.md` não tem nenhum cross-ref quebrado (toda referência `conventions/X.md §Y` resolve para uma seção existente)
- [ ] `conventions/*.md` e `procedures/*.md` não têm cross-refs apontando para seções do `CLAUDE.md` que deixaram de existir (foram atualizados para apontar para `conventions/` ou removidos)
- [ ] Cross-refs em `STATE.md` (ADs apontam para "CLAUDE.md seção Y") foram revisados: se a seção sobreviveu, mantém; se foi migrada, ajusta para `conventions/X.md §Y`; se foi deletada porque era redundante, ajusta para o novo local canônico
- [ ] `specs/harness-knowledge-trim/status.json` existe (não completado — marcado quando implementação terminar)
- [ ] Após implementação e validação humana, spec é arquivada em `specs/archive/2026-05-25-harness-knowledge-trim/` no mesmo range de commits que atualiza `STATE.md` (lefthook da Fase C valida)
- [ ] Eval da Fase 4b (contexto limpo) confirma: nenhuma informação crítica sumiu; `CLAUDE.md` é navegável; cross-refs funcionam; nenhuma duplicação remanescente entre `CLAUDE.md` e `conventions/`

---

## Analyst Checklist

- [x] Goal está atado a 6 necessidades específicas do user (trim para ≤100 linhas, cross-refs semânticos, migrar estrutura de rotas, atualizar README de conventions/, AD-020 + supersession, archive ritual)
- [x] Scope boundaries são explícitas (6 entregáveis; 12 non-goals listados)
- [x] Todas as ambiguidades de decisão de usuário resolvidas (9 perguntas; 9 confirmadas, 0 abertas para o Architect)
- [x] Behaviour é declarativo (When X, must Y) — zero prescrição de implementação além das decisões já fixadas
- [x] Edge cases identificados (10 cenários cobertos, incluindo regra órfã, duplicação literal vs equivalente, linhas fora do alvo, supersession esquecida, renumeração de seções, cross-refs quebrados)
- [x] Non-goals previnem scope creep (12 itens explícitos: sem `conventions/general.md`, sem `@import`, sem reorganizar conventions/, sem novos anti-patterns, sem mudar tooling/CI/hooks, sem AGENTS.md, sem tocar memórias, sem mudar localização do CLAUDE.md, sem testes para doc change)
- [x] Brownfield identificado — `Delta.md` complementa esta spec mostrando ADDED/MODIFIED/REMOVED relativo ao CLAUDE.md atual
