# Architect: harness-knowledge (Fase A do LLM Harness)

> Phase 2 — Design decisions. Approved before coding begins.
> Implementation checklist is in [tasks.md](tasks.md).

> **Nota sobre o template:** o skill `sdd-arquiteto` foi escrito originalmente para features de aplicação (FastAPI + SQLAlchemy + Procrastinate). Esta feature é puramente documentação/infra (zero código de aplicação), então seções como "API Contract", "Data Model Changes" e "WebSocket NOTIFY" foram substituídas por equivalentes apropriados: "Content Layout", "Source Mapping" e "Cross-references". A separação design (este arquivo) vs execução (tasks.md), atomicidade dos passos e declaração de dependências/paralelismo continuam valendo.

---

## Approach

O entregável é 100% documentação organizada em quatro estruturas novas + 1 edição cirúrgica:

1. **`specs/STATE.md`** — ledger raiz do projeto, fonte canônica de decisões arquiteturais (AD), blockers (B), lições (L) e quick tasks. Numeração estável, append-only.
2. **`.claude/conventions/`** — biblioteca de convenções por domínio, 6 arquivos extraídos do `CLAUDE.md` atual + 1 README. Função: organizar o que hoje está aglomerado em `CLAUDE.md` num índice navegável por tópico.
3. **`.claude/procedures/`** — runbooks manuais one-time, 3 arquivos + 1 README. Função: documentar setup que `firebase deploy`/CI não cobre (Firestore bootstrap, Identity Platform, dev local).
4. **`.claude/anti-patterns/`** — pasta com apenas README. Função: estabelecer a estrutura agora pra que incidentes futuros tenham casa óbvia, sem pré-popular conteúdo teórico.
5. **`CLAUDE.md`** — adição cirúrgica de 4 linhas no blockquote do topo, apontando para os 3 novos locais. Zero deleção.

**Por que esta forma fita o projeto:**
- Não há código de aplicação para integrar — é overhead cognitivo, não overhead de runtime. Erro de sintaxe num convention markdown não quebra build.
- O `CLAUDE.md` atual já é tratado como canônico ("Este arquivo é a ponte"). Adicionamos satélites navegáveis sem deslocar o centro.
- A bootstrap memory `project_bootstrap_baseline.md` já marca o bootstrap arquivado como "**a** referência de padrão". O `STATE.md` formaliza essa referência em formato linkável (AD-NNN), e as conventions extraem o que CLAUDE.md já documenta.
- Anti-patterns vazio é deliberado e alinhado com guia do mentor — empty é o estado correto até um incidente real chegar.

**Por que NÃO trimar CLAUDE.md nesta fase:** trimar exige decidir o que move e o que fica em ~10 lugares simultâneos, multiplicando o blast radius da spec. Aceitar a duplicação como débito tecnológico documentado (AD-017) e voltar quando conventions/ tiver provado valor é mais seguro. CLAUDE.md hoje tem 250 linhas — abaixo do limiar "gigante" (~300) do guia.

---

## Content Layout

### `specs/STATE.md` — esqueleto definitivo

```markdown
# specs/STATE.md — Ledger do projeto e-vinha

> Append-mostly. Numeração estável (AD-001, B-002, L-003) — referenciável de qualquer lugar.
> Quando uma decisão é revisitada, NÃO renumera: adiciona um novo AD-NNN com `(supersedes AD-XXX)` e marca o antigo com `Superseded by AD-NNN em YYYY-MM-DD`.
> Phase B do harness (futura) adicionará um hook que bloqueia arquivamento de spec sem atualização aqui.

## Architectural Decisions (AD)

> Formato:
> ### AD-NNN: <título curto>
> **Data:** YYYY-MM-DD
> **Razão:** ...
> **Onde:** caminho de arquivo, PR ou commit

<entries AD-001..AD-017 — ver "Source Mapping" abaixo>

## Blockers (B)

> Formato:
> ### B-NNN: <título>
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

## Lessons (L)

> Formato:
> ### L-NNN: <título>
> **Data:** YYYY-MM-DD
> **Contexto:** o que aconteceu
> **Lição:** o que aprendemos
> **Aplicação futura:** quando essa lição se aplica de novo

<!-- Exemplo (remover quando primeiro real entrar):
### L-001: Exemplo de lição
**Data:** 2026-05-23
**Contexto:** ...
**Lição:** ...
**Aplicação futura:** ...
-->

## Quick Tasks Completed

> Changes pequenos sem spec (≤3 arquivos, 1 frase). Append-only, formato curto.

<!-- Exemplo:
- 2026-05-23 — Atualizado .prettierignore para excluir coverage/ (commit abc123)
-->
```

### `.claude/conventions/<file>.md` — esqueleto

Cada arquivo segue:

```markdown
# <Título do domínio>

> Convenção estável de <domínio>. Canonical: ver cross-refs no final.

## <Tópico 1>
...

## <Tópico 2>
...

## Cross-references
- Decisões aplicáveis: AD-NNN, AD-MMM em [specs/STATE.md](../../specs/STATE.md)
- Fonte canônica: [CLAUDE.md](../../CLAUDE.md) seções "<x>", "<y>"
- Runbooks relacionados: [.claude/procedures/<X>.md](../procedures/<X>.md)
```

Sub-seções específicas por arquivo no *Source Mapping* abaixo.

### `.claude/procedures/<FILE>.md` — esqueleto

```markdown
# <TÍTULO DO RUNBOOK>

> One-time setup para <objetivo>. Status: <PENDING | COMPLETED em YYYY-MM-DD>.

## Pré-requisitos
- ...

## Passos

### 1. <Ação>
```bash
# linux/macOS
<comando>
```
```powershell
# windows
<comando equivalente>
```

### 2. <Ação>
...

## Verificação
- Esperado: ...
- Como checar: `<comando ou caminho>`

## Sintomas de problemas comuns
- Erro X → ...
- Comportamento Y → ...

## Cross-references
- AD-NNN em [specs/STATE.md](../../specs/STATE.md)
```

### READMEs — esqueleto comum (≤30 linhas cada)

```markdown
# <Nome da pasta>

**Propósito:** <uma frase>.

**Quando adicionar um arquivo aqui:**
- <critério 1>
- <critério 2>

**Formato esperado:**
- <regra de naming>
- <regra de estrutura>
- <limites: tamanho/encoding/line endings>

**Cross-references:**
- [CLAUDE.md](../../CLAUDE.md) — convenções gerais
- [specs/STATE.md](../../specs/STATE.md) — registro de decisões
```

---

## Source Mapping

### ADs definitivos — ordem e fonte

A ordem cronológica/lógica abaixo é a definitiva para o seed inicial. **Bootstrap-era** (decisões já vivas no código a partir do bootstrap merged 2026-05-23, todas com fonte em `CLAUDE.md` ou no bootstrap arquivado); **Harness-era** (decisões desta spec e suas perguntas pré-resolvidas, todas datadas 2026-05-23).

> **Nota sobre desvio da DoD literal do Analyst.** O Analyst (`Definition of Done`) cita literalmente *"AD-007 (phasing do harness) e AD-008 (esta fase concluída)"*. O Architect escolhe **ordenação cronológica** (bootstrap-era → harness-era) em vez da ordem proposta na DoD por dois motivos: (1) um ledger lê melhor quando as entradas refletem a ordem histórica das decisões — bootstrap merged primeiro, depois harness; (2) *"esta fase concluída"* não é uma decisão arquitetural, é um **fato de status**, e seu lar natural é a seção `Quick Tasks Completed`, não Architectural Decisions. Resultado prático: o phasing do harness vira **AD-013** (não AD-007), e a marcação de "Fase A concluída em 2026-05-23" é appendada em `Quick Tasks Completed` por T16 ao fim da implementação. O *espírito* da DoD (registrar phasing + marcar conclusão) é atendido; só a numeração literal diverge.

| # | Título | Era | Fonte primária |
|---|---|---|---|
| AD-001 | Backend layered: handler/service/types; actorUID sempre do middleware | Bootstrap | CLAUDE.md "Estrutura de pacotes — Backend" + "Convenções de camada" |
| AD-002 | Escritas atômicas: mutação + audit no mesmo batch ou transaction | Bootstrap | CLAUDE.md "Escritas atômicas com auditoria" |
| AD-003 | PATCH payloads usam `json.RawMessage` (não `*string`) para semântica de null | Bootstrap | CLAUDE.md "Payloads PATCH com semântica de null" + `admin/types.go` |
| AD-004 | CORS hand-rolled em `cmd/server/main.go` (não `chi/cors`) — permanente | Bootstrap | CLAUDE.md "CORS — hand-rolled (decisão arquitetural permanente)" |
| AD-005 | SvelteKit `adapter-static`, sem SSR — permanente | Bootstrap | CLAUDE.md "svelte.config.js — sem SSR (decisão arquitetural permanente)" |
| AD-006 | Guards reativos exigem `if (browser)` E cobertura bidirecional | Bootstrap | CLAUDE.md "Guards reativos — bidirecionais e build-safe" |
| AD-007 | Logout segue ordem: `unsubscribeUserDoc()` → `signOut()` → `goto('/login')` | Bootstrap | CLAUDE.md "Logout — ordem é crítica" |
| AD-008 | Testes backend separam unit (sem emulator) e integration (com `t.Skip` em arquivo próprio) — sem `emulator-skip-everywhere` | Bootstrap | CLAUDE.md "Testes — regra de ouro" |
| AD-009 | Vite env precedence: `.env.development` sobrescreve `.env.local`; usar `.env.development.local` para overrides de dev | Bootstrap | CLAUDE.md "Variáveis de ambiente do frontend — precedência do Vite" |
| AD-010 | mise pinning runtimes (Java Temurin 21 obrigatório para Firestore emulator) | Bootstrap | CLAUDE.md "Emuladores Firebase — Java é dependência obrigatória" + `mise.toml` |
| AD-011 | Backend Admin SDK exige `FIRESTORE_EMULATOR_HOST` + `FIREBASE_AUTH_EMULATOR_HOST` em dev local ou escreve silenciosamente em prod | Bootstrap | CLAUDE.md "Backend em dev local — env vars do Admin SDK" |
| AD-012 | CI/CD per branch — `dev.yaml`/`prod.yaml`/`preview.yaml`; Cloud Run + Firebase Hosting; região `northamerica-northeast2` permanente | Bootstrap | CLAUDE.md "CI/CD — invariantes" + `.github/workflows/` |
| AD-013 | Harness LLM setup phased em 3 sub-features: `harness-knowledge` (Fase A, esta), `harness-automation` (Fase B), `harness-ci` (Fase C) | Harness | `specs/harness-knowledge/Analyst.md` |
| AD-014 | Hook scripts em Node `.mjs` quando a Fase B for implementada — Node já pinado, cross-platform | Harness | Analyst.md / pergunta resolvida com user |
| AD-015 | Lefthook como framework de git hooks locais quando a Fase C for implementada — sem dep Python | Harness | Analyst.md / pergunta resolvida com user |
| AD-016 | GitHub Actions com runners hospedados (`ubuntu-latest`) apenas — sem self-hosted runner. Permanente. | Harness | Analyst.md / restrição explícita do user |
| AD-017 | Conventions/ permite duplicação com `CLAUDE.md` como débito conhecido; trim de `CLAUDE.md` deferido para fase futura | Harness | Analyst.md "Rules & Constraints" |

### Convention files — sub-seções e fonte

| Arquivo | Sub-seções | Fontes |
|---|---|---|
| `backend-go.md` | (1) Módulo e imports — `github.com/jassg-to/evinha/backend` (gotcha do slash); (2) Camadas handler/service/types; (3) actorUID & callerRole flow; (4) Escritas atômicas com audit (batch + transaction); (5) PATCH com `json.RawMessage`; (6) CORS hand-rolled; (7) Config fail-fast | CLAUDE.md seções "Stack", "Estrutura de pacotes — Backend", "Padrões críticos > Backend"; `backend/internal/admin/` para exemplos reais |
| `frontend-svelte.md` | (1) SSR off (`adapter-static`); (2) Guards reativos `if (browser)` bidirecionais; (3) Ordem do logout; (4) Defesa em profundidade (UI espelha backend); (5) Fallback manual de listener (refresh button); (6) Stores pattern (writable + subscribe-only export) | CLAUDE.md seções "Estrutura de rotas — Frontend", "Padrões críticos > Frontend"; `frontend/src/lib/stores/` para exemplos reais |
| `firebase.md` | (1) Firestore atômico (batch/transaction); (2) Admin SDK env vars no backend; (3) JS SDK só `onSnapshot` em `users/{uid}`; (4) Auth Google + Identity Platform (link procedure); (5) Security rules deploy gate por env; (6) Region permanente Montreal | CLAUDE.md seções "Stack", "Padrões críticos > Backend (escritas atômicas)", "CI/CD" |
| `testing.md` | (1) Regra de ouro: services não dependem do emulator; (2) Mock `TokenVerifier` (interface em `internal/firebase`); (3) Integration tests em arquivo separado, `t.Skip` via `net.DialTimeout`; (4) Frontend vitest: jsdom + globals; (5) `vi.mock` vs `vi.hoisted`; (6) Coverage `src/lib/**` threshold 70 | CLAUDE.md seção "Testes"; bootstrap memory L-001 implicit |
| `tooling.md` | (1) mise para runtimes (Java 21, Go, Node); (2) justfile recipes (`emulators`/`api`/`dev`/`all`); (3) Vite env precedence trap; (4) `.prettierignore` obrigatório; (5) Emulator UI `localhost:4000` pra verificação; (6) Lint frontend = `prettier --check && eslint` | CLAUDE.md seções "Tooling do repositório", "Emuladores Firebase"; `user_tooling.md` memory |
| `git-workflow.md` | (1) Branches → environments map (dev→evinha-dev, main→prod, PR→preview); (2) URL pattern preview channels `{siteId}--{channelId}-{hash}.web.app`; (3) Deploy dual auth (Cloud Run SA + Firebase SA); (4) Workflows: dev.yaml / prod.yaml / preview.yaml — responsabilidades; (5) `CORS_PREVIEW_PREFIX` env var | CLAUDE.md seção "CI/CD — invariantes"; `.github/workflows/` |

### Procedure files — sub-seções e fonte

| Arquivo | Sub-seções | Fontes |
|---|---|---|
| `FIRESTORE_BOOTSTRAP.md` | Pré-req (gcloud auth, project selecionado); Passos (enable API, create DB em `northamerica-northeast2` modo Native); Verificação; Sintomas se faltar (500 em qualquer rota Firestore) | CLAUDE.md "Bootstrap manual fora do workflow > Cloud Firestore"; `prod.yaml` header |
| `FIREBASE_AUTH_SETUP.md` | Pré-req (acesso ao console); Passos numerados (Authentication → Get started → provider Google → support email → Settings → Authorized domains); Verificação; Sintomas (`auth/configuration-not-found`, `auth/unauthorized-domain`) | CLAUDE.md "Bootstrap manual fora do workflow > Firebase Authentication" |
| `LOCAL_DEV.md` | Pré-req (mise, git, gcloud, firebase-tools); `mise install`; configurar `frontend/.env.development.local` (gitignored); configurar `backend/.env`; `just emulators` / `just api` / `just dev` / `just all`; env vars críticas pro Admin SDK; verificação via emulator UI `localhost:4000`; gotchas (`auth/configuration-not-found` no browser = `.env.local` sobrescrevendo); variantes PowerShell quando comando difere | CLAUDE.md "Tooling do repositório", "Variáveis de ambiente", "Emuladores Firebase", "Backend em dev local"; `user_tooling.md` (mise) |

### CLAUDE.md cross-ref — texto exato

Inserir após o blockquote atual (linhas 3-5) **estendendo o próprio blockquote**, antes do `---` da linha 7. Texto novo (4 linhas adicionadas dentro do blockquote):

```markdown
> - Convenções estruturadas por domínio: [.claude/conventions/](.claude/conventions/)
> - Runbooks de setup one-time: [.claude/procedures/](.claude/procedures/)
> - Anti-patterns forjados em incidentes: [.claude/anti-patterns/](.claude/anti-patterns/)
> - Decisões (AD), blockers, lições, quick tasks: [specs/STATE.md](specs/STATE.md)
```

Resultado final do blockquote (linhas 3-10 do CLAUDE.md novo):

```markdown
> Regras estáveis que valem para qualquer feature deste repositório.
> Spec por feature: `specs/<feature>/Analyst.md` (o quê) e `Architect.md` (como).
> Este arquivo é a ponte: o que o spec não repete em cada feature porque já é convenção daqui.
>
> - Convenções estruturadas por domínio: [.claude/conventions/](.claude/conventions/)
> - Runbooks de setup one-time: [.claude/procedures/](.claude/procedures/)
> - Anti-patterns forjados em incidentes: [.claude/anti-patterns/](.claude/anti-patterns/)
> - Decisões (AD), blockers, lições, quick tasks: [specs/STATE.md](specs/STATE.md)
```

Nenhuma deleção. Adição de 5 linhas (incluindo a linha-vazia-blockquote `>` separadora). CLAUDE.md vai de 250 para 255 linhas.

---

## Files to Create

| Arquivo | Propósito |
|---|---|
| `specs/STATE.md` | Ledger raiz com 17 ADs seedados + seções B/L/Quick Tasks com exemplos comentados |
| `.claude/conventions/README.md` | Explica propósito da pasta e formato esperado |
| `.claude/conventions/backend-go.md` | Convenções de backend Go/Chi |
| `.claude/conventions/frontend-svelte.md` | Convenções de frontend SvelteKit |
| `.claude/conventions/firebase.md` | Convenções de Firestore + Auth (Admin SDK e JS SDK) |
| `.claude/conventions/testing.md` | Convenções de testes (Go test + Vitest) |
| `.claude/conventions/tooling.md` | Convenções de mise/just/vite/prettier |
| `.claude/conventions/git-workflow.md` | Branches → environments, preview channels, deploy SAs |
| `.claude/anti-patterns/README.md` | Explica filosofia (vazio até incidente real) e formato ❌→✅→Por quê |
| `.claude/procedures/README.md` | Explica quando criar runbook e formato |
| `.claude/procedures/FIRESTORE_BOOTSTRAP.md` | One-time gcloud commands pra Firestore num projeto novo |
| `.claude/procedures/FIREBASE_AUTH_SETUP.md` | Identity Platform console steps |
| `.claude/procedures/LOCAL_DEV.md` | Setup completo de dev local + Windows variants |

## Files to Modify

| Arquivo | Mudança |
|---|---|
| `CLAUDE.md` | Adicionar 5 linhas ao blockquote do topo (1 separadora + 4 com pointers). Zero deleção. |

## Files NOT Touched

Explícito pra futuro Critic não cobrar:

- `backend/**` — sem código de aplicação
- `frontend/**` — sem código de aplicação
- `.github/workflows/**` — Fase C (não Fase A)
- `.claude/hooks/`, `.claude/agents/`, `.claude/settings.json` — Fase B
- `.claude/commands/` — fora de escopo
- `lefthook.yaml`, `.pre-commit-config.yaml` — Fase C
- `MEMORY.md` ou outros arquivos de memória — política "memória cresce com uso"
- `specs/material-design/**` — feature paralela em andamento
- `specs/archive/**` — só leitura, fonte de extração

---

## Dependencies Between Steps

A maioria das tasks é trivialmente independente (arquivos distintos, sem compilação). As poucas dependências reais:

- **T14 (update CLAUDE.md)** depende de T01–T13 estarem feitas — os pointers só fazem sentido se os destinos existem (ainda que vazios). Se T14 rodasse primeiro, ferramentas/leitores que clicassem nos links levariam a 404.
- **T15 (validação de DoD)** depende de tudo acima — verifica completude.
- **T16 (status.json final)** depende de T15 — só marca completed depois de validação.

Dentro de T01–T13, não há ordering necessário. Tasks de cada layer (Foundations / Conventions / Procedures) são independentes entre si E entre layers.

**Ordering lógico (humano, não técnico):** T01 (STATE.md) primeiro porque ele é referenciado por todos os outros via cross-refs; T02–T04 (READMEs) antes do conteúdo da pasta correspondente porque o README define o formato esperado. Mas tecnicamente — coder pode escrever em qualquer ordem desde que tudo esteja pronto antes de T14.

## Parallelisation Opportunities

- **T05–T10** (6 convention files) — paralelas: arquivos diferentes, fontes diferentes, zero file lock
- **T11–T13** (3 procedure files) — paralelas: arquivos diferentes
- **T02, T03, T04** (3 READMEs) — paralelas
- **T01 (STATE.md)** — pode rodar em paralelo com qualquer um dos anteriores

**File locks declarados:**
- T14 toca `CLAUDE.md` (único toque a esse arquivo em toda a spec) — sem conflito
- T16 toca `specs/harness-knowledge/status.json` (criado por este Architect, atualizado por T16) — sem conflito

Nenhum par de tasks toca o mesmo arquivo. Paralelização completa de T01–T13 é segura se coder rodar com múltiplos agentes.

---

## Risks & Open Questions

Pontos para o Critic (Phase 3 - sdd-fortalecer) escrutinar:

1. **Risco de paráfrase ruim na extração** — coder pode "melhorar a redação" do que está em CLAUDE.md e introduzir nuance errada. **Mitigação:** cada convention file inclui cross-ref pra seção canônica em CLAUDE.md; quando em dúvida, redação fica idêntica ao CLAUDE.md.

2. **17 ADs é overkill ou subkill?** Alguns itens (AD-006 guards reativos, AD-007 ordem de logout) são mais "padrão técnico" do que "decisão arquitetural" stricto sensu. Critic deve julgar se vale agrupar ou cortar.

3. **Convention files ≤200 linhas** — meta do Analyst. Com 6 arquivos extraídos de um CLAUDE.md de 250 linhas, alguns podem inflar (especialmente `firebase.md` que toca várias seções). Critic deve verificar realismo do cap.

4. **CLAUDE.md edit minimal** — risco de coder querer "aproveitar" e reorganizar mais. Constraint explícito: 5 linhas adicionadas no blockquote, zero deleção. Qualquer outra edição requer aprovação fora desta spec.

5. **AD numbering collision em fases futuras** — Phases B/C vão adicionar mais ADs. Header do STATE.md deve deixar claro que numeração é contínua (próximo será AD-018). Critic deve verificar se header explica isso.

6. **Cross-refs quebradas** — links relativos `[.claude/conventions/](../../.claude/conventions/)` precisam funcionar do diretório de cada arquivo. Critic deve mentalmente verificar profundidade dos `../`.

7. **Conflito potencial entre bootstrap memory e STATE.md** — bootstrap memory diz "CLAUDE.md é canônico"; STATE.md agora também é canônico (pra decisões). Não é conflito real (CLAUDE.md descreve **regras**, STATE.md registra **decisões com data e contexto**), mas precisa ficar explícito no header do STATE.md.

8. **Anti-patterns/ README explicar timing do enforcement** — o STATE_MD_ARCHIVE_GATE (hook que bloqueia archive sem update no STATE) é Fase B, não Fase A. Os READMEs devem mencionar que o ritual existe **sem** prometer enforcement nesta fase.

9. **Procedures para Windows-only paths** — `LOCAL_DEV.md` cobre PowerShell, mas alguns comandos (e.g., `gcloud auth login`) são idênticos. Critic deve verificar se a duplicação PS/bash gerou ruído desnecessário ou se ficou útil.

10. **Status.json precisa update no fim** — T16 marca completed. Se coder pular T16, sdd-avaliador pode falhar checando status. Critic deve verificar que T16 está explícito como step (não assumido).

---

## Architect Checklist

- [x] Abordagem fita o existente (CLAUDE.md como ponte, satélites navegáveis ao redor)
- [x] Content layout definido antes de qualquer arquivo
- [x] Source mapping completo: 17 ADs com fonte, 6 conventions com sub-seções e fonte, 3 procedures com sub-seções e fonte
- [x] CLAUDE.md edit especificado em texto literal (não "adicionar referência")
- [x] Atomic steps — cada task = um arquivo (exceto T15/T16 que são validation/tracker)
- [x] Dependencies declaradas (T14 → T01–T13; T15 → T14; T16 → T15)
- [x] Parallelisation opportunities + file locks documentados
- [x] No-touch list explícita (previne scope creep no Coder)
- [x] Risks listados pro Critic com mitigações onde aplicável
- [x] Status.json tem step explícito de update (T16)
- [x] Nenhuma regra arquitetural nova inventada — só extração/restruturação
