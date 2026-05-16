# Analyst: harness-automation (Fase B do LLM Harness)

> Phase 1 — Problem definition. Approved before architecture begins.
> Esta é a **Fase B de 3** do setup do LLM Harness Engineering (ver `specs/STATE.md` AD-013).
> Guia de referência: `HARNESS_SETUP.md` (filosofia de outro projeto com a mesma arquitetura).

## Goal / Outcome

**Scope classification:** Large

Construir a **camada de automação** do LLM Harness — hooks de Claude Code que enforçam rituais de conhecimento sem depender de instruções que o agente pode ignorar, e uma baseline de permissões versionada que todo collaborador herda automaticamente.

Hoje, o único mecanismo de guarda é textual: `CLAUDE.md` e `specs/STATE.md` documentam o que fazer, mas nada bloqueia Claude de arquivar uma spec sem atualizar STATE.md, nem de rodar o backend apontando silenciosamente para prod. Fase B fecha essas lacunas com enforcement automático.

**User need:** Liz quer que:
1. O ritual de arquivamento de specs (destillar em STATE.md antes de mover) seja enforçado por hook, não só documentado — evitando perda de conhecimento quando specs são arquivadas.
2. O failure mode mais perigoso do dev local (backend conecta silenciosamente em prod sem vars de emulador) seja bloqueado automaticamente antes que aconteça.
3. Qualquer sessão futura de Claude Code neste repo receba automaticamente as permissões de ferramentas padrão do projeto, sem precisar aprovar uma a uma.

### O plano em 3 fases (contexto)

| Fase | Spec | Status |
|---|---|---|
| **A** | `specs/archive/2026-05-23-harness-knowledge/` | Concluída (AD-013) |
| **B** | `specs/harness-automation/` (este) | **Em planejamento** |
| **C** | `specs/harness-ci/` (futuro) | Backlog (AD-015, AD-016) |

---

## Scope

### Included

**Diretórios e arquivos a criar/modificar:**

1. **`.claude/settings.json`** (novo, versionado e commitado no repo):
   - Seção `permissions.allow` com permissões de ferramentas padrão do projeto (extraídas de `settings.local.json` — npm, firebase, gcloud, just, mise, gh, java, etc.)
   - Seção `hooks` configurando os dois hook scripts abaixo como PreToolUse em Bash

2. **`.claude/hooks/spec-archive-gate.mjs`** — script Node ESM. Hook PreToolUse bloqueante: detecta comandos Bash que criam ou movem arquivos para `specs/archive/` e verifica se `specs/STATE.md` foi modificado na sessão atual antes de permitir a operação.

3. **`.claude/hooks/emulator-guard.mjs`** — script Node ESM. Hook PreToolUse bloqueante: detecta comandos Bash contendo `go run` apontando para o entrypoint do backend e verifica se `FIRESTORE_EMULATOR_HOST` está definida no ambiente; bloqueia com aviso sobre risco de writes silenciosos em prod se a var estiver ausente.

4. **`.claude/agents/README.md`** — placeholder explicando propósito da pasta, quando adicionar um agent, e formato esperado (≤30 linhas). Sem agents concretos nesta fase.

5. **`.claude/settings.local.json` (modificação)** — remoção das entradas que migraram para `settings.json`; entradas genuinamente machine-specific (caminhos de arquivo locais, comandos com paths hardcoded) permanecem.

6. **`specs/STATE.md` (modificação)** — adicionar AD-018 documentando as decisões de implementação desta fase e atualizar "Próxima entrada disponível".

### Excluded (non-goals)

- **Fase C (harness-ci):** Lefthook, GitHub Actions quality gates, mirror do archive gate no CI, branch protection — spec própria depois (AD-015, AD-016)
- **Destructive guard** (`rm -rf`, `git push --force`, `git reset --hard`) — CLAUDE.md já instrui contra essas ações via Git Safety Protocol; hook de enforcement entra quando/se incidente real mostrar que a instrução não é suficiente (filosofia do guia: hook novo entra advisory e vira blocker quando estabiliza)
- **Hook de model reminder** (`pre_skill_model_reminder`) — overhead sem payoff claro demonstrado; reconsiderar em Fase C se uso mostrar necessidade
- **Hook de linter pós-edição** (eslint/ruff após Edit/Write) — CI já cobre; não duplicar nesta fase
- **Agents concretos** (code-reviewer, tester, etc.) — nenhuma necessidade identificada hoje; agents nascem com uso confirmado
- **`AGENTS.md` na raiz** — Claude Code é o único agente hoje; não-goal da Fase A, reafirmado aqui
- **Reescrita profunda de `settings.local.json`** — apenas remoção das entradas que migraram; cleanup mais amplo não é objetivo desta fase

---

## Behaviour

- **Quando** Claude tenta executar um comando Bash que resulta em criação ou movimentação de arquivo para `specs/archive/`, o sistema **deve** verificar se `specs/STATE.md` foi modificado na sessão atual. Se não foi, a operação **deve** ser bloqueada com mensagem explicando o ritual obrigatório e o que fazer.

- **Quando** Claude tenta executar um comando Bash que invoca o entrypoint do backend via `go run` diretamente (em vez de via `just api`), o sistema **deve** verificar se `FIRESTORE_EMULATOR_HOST` está definida no ambiente do processo. Se não está, a operação **deve** ser bloqueada com aviso sobre o risco de writes silenciosos em prod e instruções para usar `just api` ou setar a var manualmente.

- **Quando** um novo colaborador (humano ou IA) abre este projeto no Claude Code, `settings.json` **deve** fornecer as permissões de ferramentas padrão do projeto sem exigir aprovação manual na primeira sessão.

- **Quando** `settings.json` é carregado pelo Claude Code, os hooks de archive gate e emulator guard **devem** ser registrados automaticamente para todas as sessões neste repositório.

- Os scripts de hook **devem** funcionar em Windows e macOS/Linux sem alteração — usam apenas APIs do Node.js (`fs`, `path`, `process`) e não assumem shell Bash.

---

## Rules & Constraints

- **Hook scripts em Node `.mjs`** (ESM nativo, sem transpilação) — AD-014. Não usar Python nem shell script.
- **`settings.json` é versionado** (commitado no repo); `settings.local.json` permanece gitignored.
- **Hook bloqueante usa exit code 2** (semanticamente: "blocked by hook"). Advisory usaria exit 0 + stderr. Os dois hooks desta fase são bloqueantes.
- **`settings.json` e `settings.local.json` coexistem** — o Claude Code faz union das listas de `allow`. Não há conflito; entradas projeto-wide migram para `settings.json` e podem ser removidas do `settings.local.json` para clareza.
- **Sem lógica de negócio complexa nos hooks** — hook que faz muito vira obstáculo e o usuário começa a usar workarounds, invalidando o enforcement.
- **CLAUDE.md permanece canônico** — hooks não substituem documentação de convenção; enforçam o ritual mais crítico.

---

## Edge Cases

| Cenário | Comportamento esperado |
|---|---|
| Claude roda `mv specs/feat/ specs/archive/feat/` e STATE.md **já foi** atualizado nesta sessão | Hook detecta que STATE.md foi modificado; operação permitida |
| Claude roda `just api` (que injeta `FIRESTORE_EMULATOR_HOST`) | Emulator guard vê a variável no ambiente; operação permitida |
| Claude roda `go test ./...` sem emulador | Emulator guard **não** bloqueia — só monitora `go run ./cmd/server`. Tests têm gate próprio via `t.Skip` |
| Hook de archive gate dispara em `mv` de arquivo não-spec (ex: mover um `.md` avulso pra `specs/archive/`) | Hook verifica se o destino corresponde ao padrão `specs/archive/<feature>/`; sem falso positivo para arquivos avulsos |
| `settings.local.json` tem entrada duplicada com `settings.json` | Inofensivo — Claude Code faz union. Pode remover do local para clareza, mas não quebra |
| Dev Windows não tem `FIRESTORE_EMULATOR_HOST` no PowerShell profile ao tentar rodar backend direto | Hook bloqueia com mensagem clara; `LOCAL_DEV.md` tem o comando para setar; `just api` é o caminho recomendado |
| Hook é invocado em ambiente CI (GitHub Actions) | CI não executa `go run ./cmd/server` diretamente — usa imagem Docker. Emulator guard não é ativado nesse contexto |
| Claude tenta arquivar spec via Write (criando arquivo em `specs/archive/`) em vez de Bash `mv` | Questão arquitetural: se o hook cobre apenas Bash, Write não é interceptado. A ser decidido pelo Architect (adicionar PreToolUse em Write também, ou aceitar que o caminho principal é via Bash) |

---

## Open Questions

Todas resolvidas via diálogo pré-spec; registradas aqui para auditoria.

| Pergunta | Resposta |
|---|---|
| Agents customizados na Fase B: quais? | **Apenas README.md (placeholder).** Agents concretos nascem quando houver necessidade identificada; filosofia igual ao `anti-patterns/`. Confirmado por Liz. |
| Hook de archive gate: bloqueante ou advisory? | **Bloqueante (PreToolUse, exit 2).** Advisory seria ignorado com facilidade. Confirmado por Liz. |
| Hooks adicionais além do archive gate? | **Emulator guard incluído.** Previne o failure mode mais perigoso do dev local. Destructive guard e outros ficam para quando houver incidente que justifique. Confirmado por Liz. |
| Como o archive gate verifica que STATE.md foi atualizado "nesta sessão"? | **Aberto para o Architect.** Opções: (a) verificar git status (arquivo staged ou modified); (b) verificar mtime em relação ao início estimado da sessão. Ambas têm trade-offs; escolha fica para Fase 2. |
| Hook cobre apenas Bash ou também Edit/Write para o archive gate? | **Aberto para o Architect.** Bash cobre o caminho principal (`mv`/`cp`). Se necessário cobrir Write/Edit também, o Architect define ambos os matchers. |

---

## Definition of Done

- [ ] `.claude/settings.json` existe, versionado, com `permissions.allow` (ferramentas padrão) e `hooks` (archive gate + emulator guard)
- [ ] `.claude/hooks/spec-archive-gate.mjs` existe e bloqueia (exit 2) archive de spec sem STATE.md atualizado na sessão
- [ ] `.claude/hooks/emulator-guard.mjs` existe e bloqueia (exit 2) `go run ./cmd/server` sem `FIRESTORE_EMULATOR_HOST`
- [ ] `.claude/agents/README.md` existe com ≤30 linhas (propósito, quando adicionar, formato)
- [ ] `.claude/settings.local.json` tem as entradas migradas removidas; entradas machine-specific permanecem
- [ ] `specs/STATE.md` atualizado com AD-018
- [ ] Hooks testados manualmente: archive gate bloqueia quando STATE.md não foi modificado e permite quando foi; emulator guard bloqueia sem var e permite com var
- [ ] `specs/harness-automation/status.json` existe com status inicial da spec (não completado — será marcado quando a implementação terminar)

---

## Analyst Checklist

- [x] Goal está atado a necessidade específica do user (enforcement do ritual de arquivamento; prevenção de writes em prod; baseline de permissões automática)
- [x] Scope boundaries são explícitas (6 entregáveis; 7 non-goals explícitos)
- [x] Todas as ambiguidades de decisão de usuário resolvidas (agents = README; gate = bloqueante; hooks = archive gate + emulator guard; destructive guard = excluído)
- [x] Ambiguidades arquiteturais residuais sinalizadas como "Aberto para o Architect" (verificação de STATE.md; cobertura de Write/Edit)
- [x] Behaviour é declarativo (When X, must Y) — zero prescrição de implementação
- [x] Edge cases identificados (8 cenários cobertos)
- [x] Non-goals previnem scope creep (Fase C, destructive guard, agents concretos, linter hook, model reminder — todos explícitos)
