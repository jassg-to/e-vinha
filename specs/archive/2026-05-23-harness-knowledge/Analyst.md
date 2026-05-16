# Analyst: harness-knowledge (Fase A do LLM Harness)

> Phase 1 — Problem definition. Approved before architecture begins.
> Esta é a **Fase A de 3** do setup do LLM Harness Engineering (ver `## Goal / Outcome`).

## Goal / Outcome

**Scope classification:** Large

Construir a **camada de conhecimento estável** do LLM Harness — a documentação de baixa volatilidade que toda sessão futura do Claude lê primeiro para entender o projeto. Hoje, novas sessões recebem o `CLAUDE.md` da raiz e 4 entradas de memória; o que falta é:

1. Um **ledger de decisões** (`specs/STATE.md`) numerado e referenciável de qualquer lugar (AD-NNN, B-NNN, L-NNN).
2. Uma **biblioteca de convenções estruturada** por domínio (`.claude/conventions/`) que reorganiza o que hoje está aglomerado no `CLAUDE.md`.
3. Um **lugar canônico para anti-patterns** (`.claude/anti-patterns/`), forjados em batalha conforme bugs aparecem.
4. **Runbooks manuais** (`.claude/procedures/`) para coisas one-time que `firebase deploy`/CI não cobre (bootstrap de Firestore, setup de Auth, dev local).

**User need:** Liz (e cada sessão futura do Claude) quer que toda sessão comece com uma visão consistente do que já foi decidido, do que já falhou, e de quais runbooks existem — sem precisar re-ler o repositório inteiro ou repetir as mesmas instruções.

### O plano em 3 fases

O guia `HARNESS_SETUP.md` propõe construir "camada por camada, do estável pro volátil". Aplicado aqui:

| Fase | Spec | O que entrega | Status |
|---|---|---|---|
| **A** | `specs/harness-knowledge/` (este) | `.claude/conventions/` + `.claude/anti-patterns/` + `.claude/procedures/` + `specs/STATE.md` + cross-refs no `CLAUDE.md` | **Em planejamento** |
| **B** | `specs/harness-automation/` (futuro) | `.claude/hooks/` (Node `.mjs`) + `.claude/agents/` customizados + `.claude/settings.json` versionado | Backlog (AD no STATE.md) |
| **C** | `specs/harness-ci/` (futuro) | Lefthook (`lefthook.yaml`) + GitHub Actions quality gates (gate/test/harness) + branch protection procedure | Backlog (AD no STATE.md) |

Esta spec cobre **apenas a Fase A**. Fases B e C ficam registradas como decisões arquiteturais no `STATE.md` recém-criado (AD-007 e AD-008), com pontos de gatilho claros para serem iniciadas depois.

---

## Scope

### Included

**Diretórios e arquivos a criar:**

1. **`.claude/conventions/`** com 6 arquivos + README, cada um extraído/reorganizado do `CLAUDE.md` atual:
   - `backend-go.md` — convenções de camada (handler/service/types), `json.RawMessage` para PATCH com null, batch atômico + audit, CORS hand-rolled, permissão antes de I/O, config fail-fast
   - `frontend-svelte.md` — `adapter-static` (sem SSR), guards reativos `if (browser)` bidirecionais, ordem de logout, defesa em profundidade UI↔backend, fallback manual de listener, padrão de stores
   - `firebase.md` — Firestore atômico (batch/transaction), vars de env do Admin SDK (`FIRESTORE_EMULATOR_HOST` etc.), Identity Platform/Auth, security rules deploy gate
   - `testing.md` — backend: sem `emulator-skip-everywhere`, mock `TokenVerifier`, separação unit vs integration; frontend: vitest config (jsdom, mocks com `vi.mock`/`vi.hoisted`)
   - `tooling.md` — mise para runtimes (Java/Go/Node), justfile recipes, `.prettierignore` obrigatório, precedência de env do Vite (.env.development sobrescreve .env.local)
   - `git-workflow.md` — branches → environments (`dev` → evinha-dev, `main` → prod), PR preview channels, commit/PR style observado nos commits recentes

2. **`.claude/anti-patterns/`** com **apenas o README.md** explicando quando adicionar arquivos (filosofia: só registrar o que **realmente machucou**, não erros teóricos). Sem arquivos de conteúdo inicial.

3. **`.claude/procedures/`** com 3 runbooks + README:
   - `FIRESTORE_BOOTSTRAP.md` — comandos `gcloud` one-time (habilitar API, criar DB em `northamerica-northeast2`, modo Native), sintomas se faltar
   - `FIREBASE_AUTH_SETUP.md` — passos no console do Identity Platform (provider Google, support email, authorized domains)
   - `LOCAL_DEV.md` — `mise install`, `just emulators`/`just api`/`just dev`, env vars críticas (FIRESTORE_EMULATOR_HOST, FIREBASE_AUTH_EMULATOR_HOST), Java/JDK obrigatório, verificação rápida via emulator UI em `localhost:4000`

4. **`specs/STATE.md`** com:
   - Header explicando formato e regras (numeração estável, append-mostly)
   - Seção **Architectural Decisions** pré-populada com AD-001..AD-010 (aproximado, número final definido pelo Architect), extraídos do `CLAUDE.md` e desta spec
   - Seções **Blockers**, **Lessons**, **Quick Tasks Completed** com header e exemplo comentado, mas **conteúdo inicial vazio**

5. **`CLAUDE.md` (modificação aditiva)**: adicionar uma seção curta "See also" no topo (~5 linhas) apontando para `.claude/conventions/`, `.claude/procedures/`, e `specs/STATE.md`. **Nenhuma remoção** de conteúdo existente — a duplicação com `conventions/` é aceita como débito técnico documentado.

### Excluded (non-goals)

- **Fase B (harness-automation):** `.claude/hooks/`, `.claude/agents/`, `.claude/settings.json` — spec própria depois
- **Fase C (harness-ci):** Lefthook, GitHub Actions quality gates, mirror do STATE-archive-gate no CI, branch protection — spec própria depois
- **Playwright E2E smoke tests** — feature separada, não faz parte do harness
- **`claude-code-review.sh` pre-push hook** (advisory Claude review) — adiar até Fase C estar estável; pode nem entrar (depende de uso real)
- **Branch protection rules no GitHub** — depende de Fase C ter gates pra exigir; vira procedure quando Fase C entrar
- **`.claude/commands/` (slash commands customizados)** — não necessário inicialmente
- **`AGENTS.md` (baseline cross-tool)** — Claude Code é o único alvo hoje; reconsiderar se outras ferramentas de IA entrarem no workflow
- **Reescrita do `CLAUDE.md`** — ele é maduro e estável; só ganha cross-refs aditivas
- **Inventar convenções novas** — apenas extrair/reorganizar o que já está no `CLAUDE.md`, na memória bootstrap, e nas specs arquivadas
- **Conventions para outras stacks** (Python/Rust/etc.) — só Go e Svelte, que é o que temos
- **Trimming/redução de `CLAUDE.md`** após mover conteúdo pra conventions/ — fica como débito reconhecido para uma fase futura (talvez Phase D)
- **Memory seeding** — já existem 4 entradas; deixar crescer organicamente, não pré-popular nesta fase

---

## Behaviour

Declarações do que o sistema deve fazer, sem prescrever implementação.

- **Quando** uma nova sessão do Claude Code abre neste repo, o agente **deve** encontrar `.claude/conventions/`, `.claude/procedures/` e `specs/STATE.md` referenciados a partir do `CLAUDE.md`, de modo que o passo 2 da Knowledge Verification Chain ("project docs") localize-os sem precisar de grep especulativo.

- **Quando** um desenvolvedor (humano ou IA) lê `CLAUDE.md`, a seção "See also" próximo ao topo **deve** listar os 3 novos locais (`.claude/conventions/`, `.claude/procedures/`, `specs/STATE.md`) com uma frase descritiva de cada.

- **Quando** uma decisão arquitetural é tomada ou revisada, `specs/STATE.md` (seção Architectural Decisions) **deve** ser o registro canônico, com formato `AD-NNN: <título curto>` + data ISO-8601 + razão + referência (caminho de arquivo, PR, ou commit) ao local onde a decisão se manifesta no código.

- **Quando** um bug é resolvido e a causa-raiz era um mal-entendido de convenção, a lição **deve poder** ser adicionada em `.claude/anti-patterns/<area>.md` com a estrutura ❌ (errado) → ✅ (certo) → **Por quê** (razão técnica). O README da pasta documenta esse formato; arquivos de conteúdo só nascem com incidentes reais.

- **Quando** uma sequência manual de setup é necessária (bootstrap de Firestore, configuração de Identity Platform, dev local pela primeira vez), o passo-a-passo **deve** estar em `.claude/procedures/` em arquivo nomeado em SCREAMING_SNAKE_CASE, com sintoma + comando + verificação.

- Os arquivos de `conventions/` **devem** ser derivados de fontes existentes (`CLAUDE.md`, MEMORY bootstrap, specs arquivadas). Nenhuma regra nova é inventada nesta fase.

- O `STATE.md` inicial **deve** conter pelo menos AD-001..AD-005 cobrindo: phasing do harness (esta meta-decisão), CORS hand-rolled, `adapter-static` (sem SSR), escolha de Node `.mjs` para hooks (Fase B), escolha de Lefthook (Fase C), escolha de GitHub-hosted runners (Fase C), precedência de env do Vite, Java/JDK obrigatório pro Firestore emulator, env vars do Admin SDK pro emulador local. Número final e ordenamento ficam a critério do Architect.

- Cada README em `conventions/`, `anti-patterns/` e `procedures/` **deve** explicar (1) propósito da pasta, (2) quando adicionar arquivo, (3) formato esperado, em ≤30 linhas.

---

## Rules & Constraints

- **Sem regras novas inventadas nesta fase.** Conventions e ADs são extração/restruturação do que já existe. O propósito de Fase A é *organizar* conhecimento, não criar política nova. Qualquer dúvida sobre regra → consultar `CLAUDE.md`/bootstrap memory, não improvisar.

- **Sem deleção** do `CLAUDE.md`. Cross-refs são puramente aditivos. A duplicação resultante entre `CLAUDE.md` e `conventions/` é reconhecida como débito (registrar no STATE.md como Lesson ou Blocker quando relevante), e tratada em fase futura.

- **CLAUDE.md continua canônico até trimming explícito.** Se houver conflito entre `CLAUDE.md` e `conventions/<x>.md`, `CLAUDE.md` vence — a reconciliação fica como tarefa explícita.

- **Encoding e formato:** UTF-8 sem BOM, line endings LF, markdown estilo `CLAUDE.md` existente (h1 título, h2 seções, code fences com língua, tabelas para matrizes). Filenames em kebab-case (exceto procedures em SCREAMING_SNAKE_CASE, seguindo guia do mentor).

- **Idioma:** pt-BR para prosa (procedures e conventions são lidos por humanos JASSG quando útil); en-CA aceitável em comentários técnicos dentro de exemplos de código — segue estilo do `CLAUDE.md` atual.

- **Tooling cross-platform:** Procedures que mostram comandos devem cobrir Windows/PowerShell **e** macOS/Linux/bash quando o comando difere (ex.: `set` vs `export`). `mise` e `just` são cross-platform e cobrem a maioria dos casos.

- **Numeração AD/B/L:** append-only, globalmente única dentro do arquivo, padding de 3 dígitos (`AD-001`, não `AD-1`). Sem renumeração quando entradas são revisadas — usa "Superseded by AD-NNN" no item antigo.

---

## Edge Cases

| Cenário | Comportamento esperado |
|---|---|
| `conventions/<x>.md` diverge do `CLAUDE.md` após update futuro | `CLAUDE.md` é canônico; divergência vira Blocker B-NNN para reconciliação manual |
| Novo dev/IA não sabe da existência de `.claude/` | Seção "See also" no topo do `CLAUDE.md` resolve; sem isso a descoberta depende de `ls .claude/` aleatório |
| `anti-patterns/` fica vazio por meses | Comportamento aceito e esperado. README explica: "só conteúdo forjado em batalha". Vazio ≠ quebrado |
| Procedure se torna obsoleta (e.g., Firestore bootstrap já feito uma vez e nunca mais) | Marcar `## Status: COMPLETED em YYYY-MM-DD` no topo; manter para referência histórica (não deletar) |
| AD recebe revisão após meses | Não renumera. Adiciona novo `AD-NNN: <título> (supersedes AD-XXX)` e marca o antigo como "Superseded by AD-NNN em YYYY-MM-DD" |
| Spec é arquivada em `specs/archive/` mas tinha decisões valiosas | Per guia: destilar decisões pra STATE.md ANTES de arquivar. Em Fase A documentamos o ritual no README de `procedures/`; o enforcement via hook entra na Fase B |
| Liz roda harness em Windows mas procedure assume bash | Procedures incluem variante PowerShell quando o comando difere. `mise install`, `just <recipe>`, `firebase ...`, `gcloud ...` são iguais nos dois |
| `CLAUDE.md` cresce além de ~300 linhas com a adição da seção "See also" | Aceito nesta fase (a adição é ~5 linhas). Trimming sério fica para Phase D futura |
| Architect cria mais de 6 conventions ou menos de 3 procedures | Aceitável se justificado; o número listado em Scope é mínimo/esperado, não rígido |

---

## Open Questions

Todas resolvidas via diálogo pré-spec; registradas aqui para auditoria.

| Pergunta | Resposta |
|---|---|
| Spec única ou dividida em fases? | **Dividida em 3.** Fase A = esta spec. Fases B e C como ADs no STATE.md, viram specs próprias quando chegar a hora. |
| Linguagem dos scripts em `.claude/hooks/`? | **Node (`.mjs`)** — Node já pinado, cross-platform, sem dep nova. (Aplica em Fase B; AD pré-registrado já em Fase A.) |
| Framework de hooks locais git (pre-commit/pre-push)? | **Lefthook** — binário Go único, cross-platform, sem Python. (Aplica em Fase C; AD pré-registrado.) |
| Seed do STATE.md e anti-patterns? | **STATE.md seedado** com ADs extraídos do `CLAUDE.md`. **anti-patterns/ inicia vazio** (só README), per filosofia do guia. |
| Runner do GitHub Actions? | **GitHub-hosted (`ubuntu-latest`)** em todos os jobs. Self-hosted explicitamente excluído pelo user. (Aplica em Fase C; AD pré-registrado.) |
| Trimar `CLAUDE.md` ao mover conteúdo pra `conventions/`? | **Não nesta fase.** Aceita duplicação como débito; trimming fica para fase futura quando conventions/ provar valor. |
| Criar `AGENTS.md` (baseline cross-tool mencionado no guia)? | **Não.** Claude Code é o único alvo. Reconsiderar se outras ferramentas de IA entrarem no workflow. |
| Mexer em `.claude/commands/` (slash commands customizados)? | **Não nesta fase.** Sem necessidade clara hoje. |
| Pré-popular mais memórias? | **Não.** 4 entradas atuais bastam; memória cresce com uso conforme guia. |
| Habilitar `claude-code-review.sh` advisory na Fase C? | **Decisão adiada** para o Analyst da Fase C. Provavelmente não inicialmente — alto consumo de tokens, ROI incerto em projeto solo. |

---

## Definition of Done

Para o Architect e Coder terem critério objetivo de pronto:

- [ ] `.claude/conventions/` existe com README + 6 arquivos (backend-go, frontend-svelte, firebase, testing, tooling, git-workflow), cada um ≤200 linhas, conteúdo extraído de fontes existentes
- [ ] `.claude/anti-patterns/` existe com **apenas** README
- [ ] `.claude/procedures/` existe com README + 3 runbooks (FIRESTORE_BOOTSTRAP, FIREBASE_AUTH_SETUP, LOCAL_DEV)
- [ ] `specs/STATE.md` existe com 4 seções (Architectural Decisions, Blockers, Lessons, Quick Tasks Completed); seção ADs com no mínimo 10 entradas cobrindo as decisões listadas em *Behaviour*; outras seções vazias com header e exemplo comentado
- [ ] `CLAUDE.md` ganha seção "See also" no topo (~5 linhas) com pointers para os 3 novos locais; nenhuma deleção
- [ ] Todos os filenames seguem convenção (kebab-case para conventions/, SCREAMING_SNAKE_CASE para procedures/, `STATE.md` no singular)
- [ ] Todos os arquivos UTF-8 sem BOM, LF line endings, validados via `git diff --check` ou similar
- [ ] `specs/harness-knowledge/status.json` marcado como completado (formato seguindo padrão da feature `material-design`)
- [ ] AD-007 (phasing do harness) e AD-008 (esta fase concluída) presentes no STATE.md, abrindo caminho para Fases B e C

---

## Analyst Checklist

- [x] Goal está atado a necessidade específica do user (sessões coerentes para Liz; baseline de descoberta para Claude futuros)
- [x] Scope boundaries são explícitas (5 entregáveis listados; 11 não-goals listados)
- [x] Todas as ambiguidades resolvidas (10 perguntas com respostas confirmadas)
- [x] Behaviour é declarativo (When X, must Y) — zero prescrição de "use FastAPI/use lib Z"
- [x] Edge cases identificados (9 cenários cobertos)
- [x] Non-goals previnem scope creep (Fases B/C, Playwright, claude-code-review, branch protection, AGENTS.md, slash commands, trimming de CLAUDE.md, memória nova, conventions de outras stacks — todos explícitos)
