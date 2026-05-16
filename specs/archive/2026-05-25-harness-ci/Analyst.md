# Analyst: harness-ci (Fase C do LLM Harness)

> Phase 1 — Problem definition. Approved before architecture begins.
> Esta é a **Fase C de 4** do setup do LLM Harness Engineering (plano original AD-013 era 3 fases; Fase D adicionada quando o débito do AD-017 foi promovido a spec própria).
> Guia de referência: `HARNESS_SETUP.md` (filosofia "local-first, CI catches the rest" do projeto-irmão).

## Goal / Outcome

**Scope classification:** Large

Fechar a **camada de enforcement compartilhado** do LLM Harness — quality gates que rodam fora da sessão de Claude (no laptop antes do push e no GitHub Actions antes do merge), garantindo que `--no-verify` ou pushes diretos não burlem os rituais que a Fase B enforça localmente.

Hoje, três lacunas concretas existem:

1. **Hooks de Claude Code (Fase B) não cobrem `git push`.** Liz pode pushar uma branch que arquiva spec sem atualizar `STATE.md` se editar via VSCode/CLI fora de uma sessão Claude. Não há mirror local em git hooks.
2. **CI roda só em push (`dev`/`main`).** PRs entram no merge sem validação prévia de `go test`, `go vet`, `npm run lint`, `npm test`, `npm run check`. `preview.yaml` dispara em PR mas só deploya frontend preview — não valida nada.
3. **Sem branch protection.** Mesmo se houvesse CI gate em PR, nada impede `git push origin main --force` ou merge sem checks. A guia avisa: "sem `only_allow_merge_if_pipeline_succeeds`, CI vira decorativo".

**User need:** Liz quer que:
1. O ritual de arquivamento de spec (destilar em STATE.md antes de mover) seja **espelhado em pre-push local** (lefthook) — defesa em profundidade quando edita fora do Claude Code.
2. Todo PR para `dev` ou `main` rode validação completa (go vet/build/test + frontend lint/check/test) antes de poder fazer merge.
3. As branches `dev` e `main` tenham regras de proteção documentadas em procedure executável — para Liz aplicar uma vez via `gh api` com seu token de admin.

### O plano em 4 fases (contexto)

| Fase | Spec | Status |
|---|---|---|
| **A** | `specs/archive/2026-05-23-harness-knowledge/` | Concluída (AD-013, AD-017) |
| **B** | `specs/archive/2026-05-24-harness-automation/` | Concluída (AD-018) |
| **C** | `specs/harness-ci/` (este) | **Em planejamento** |
| **D** | `specs/harness-knowledge-trim/` (futuro) | Backlog — consolida débito do AD-017 (trim de `CLAUDE.md` agora que `conventions/` está em uso) |

O plano original (AD-013) era de 3 fases; a Fase D foi adicionada quando o débito do AD-017 maturou e virou spec própria. Depois da Fase D, o harness está completo; evoluções viram features comuns.

---

## Scope

### Included

**Arquivos a criar/modificar:**

1. **`lefthook.yaml`** (novo, raiz do repo, versionado) com configuração de hooks `pre-push`:
   - **STATE.md archive gate mirror** — se o range de commits sendo pushado adiciona arquivos em `specs/archive/` e não modifica `specs/STATE.md`, bloqueia o push
   - **gofmt check** — `gofmt -l backend/` ; se há arquivos não-formatados, bloqueia
   - **go vet** — `go vet ./...` no backend
   - **npm run lint** — `prettier --check . && eslint .` no frontend
   - **npm run check** — `svelte-check` (TypeScript + Svelte validation)
   - Pre-commit fica **vazio/ausente** (decisão: minimizar fricção de cada commit; pre-push é o gate único local).

2. **`.github/workflows/preview.yaml`** (modificação) — adicionar 3 jobs novos antes do build/preview existente, todos com `needs: gate` no(s) próximo(s):
   - **`archive-gate`** — mirror em CI do hook do lefthook: se o PR adiciona arquivos em `specs/archive/` e não modifica `specs/STATE.md`, falha
   - **`backend`** — `go vet` + `go build` + `go test ./...` (cópia do que `dev.yaml` já faz, mas rodando em PR)
   - **`frontend`** — `npm ci` + `npm run lint` + `npm run check` + `npm test` (cópia do que `dev.yaml` já faz, mas rodando em PR)
   - Os jobs `build` (frontend preview) e `preview` (deploy) existentes ganham `needs: [archive-gate, backend, frontend]` para só rodar se gates passarem
   - O job `cleanup` (PR closed) **não** depende dos gates — sempre roda

3. **`.claude/procedures/BRANCH_PROTECTION.md`** (novo) — runbook com:
   - Pré-requisitos (`gh auth login`, escopo `repo` e `admin:repo_hook`)
   - Comandos `gh api` para criar regras de proteção em `dev` e `main`:
     - Required status checks: jobs `archive-gate`, `backend`, `frontend` do preview.yaml
     - Strict mode (branch deve estar up-to-date antes de merge)
     - Require linear history (sem merge commits acidentais)
     - Block force pushes
     - Bloqueia push direto (merge só via PR aprovado)
   - Verificação pós-aplicação (`gh api ...protection` show)
   - Como remover/desabilitar se necessário
   - Variantes Windows/PowerShell e bash/macOS quando o comando difere

4. **`.claude/procedures/LOCAL_DEV.md`** (modificação) — adicionar seção curta "Lefthook (Fase C)" com:
   - `mise install` (lefthook já no `mise.toml` se Architect optar) ou `npm install -g lefthook` se via npm
   - `lefthook install` (cria scripts em `.git/hooks/`)
   - Sintoma se faltar (push de `main` quebra a build remota porque os gates não rodaram localmente)
   - Como bypass de emergência: `git push --no-verify` + sair com CI ainda pegando

5. **`mise.toml`** (modificação) — adicionar pinning de `lefthook` se o Architect optar por mise como mecanismo de instalação (decisão de implementação que fica para Fase 2).

6. **`specs/STATE.md`** (modificação) — adicionar AD-019 (esta fase concluída, com lista de decisões de implementação) + atualizar "Próxima entrada disponível" para AD-020.

### Excluded (non-goals)

- **Coverage gate (% line coverage)** — guia explicitamente classifica como "overengineering trap" para projeto solo. Reconsiderar quando houver onboarding de devs externos.
- **`claude-code-review.sh` advisory hook** — alto consumo de tokens, ROI incerto em projeto solo. AD adiado registrável; reconsiderar em fase futura se uso real mostrar valor.
- **Scheduled jobs (doc-freshness, quality-grades, gc-scan)** — guia menciona; aqui são overkill. Reconsiderar quando houver superfície de API instável.
- **Playwright E2E smoke tests no CI** — feature separada, fora do harness (per Fase A non-goals).
- **Image hash guard / determinismo de imagem backend** — Cloud Run faz seu próprio matching de imagem por SHA; o gate do mentor (`image-hash-guard`) resolvia um problema MailHive-specific de runner self-hosted. Aqui não aplica.
- **Container scan (Trivy/etc.)** — guia: "útil em prod, ruído em dev".
- **Self-hosted runners** — AD-016 já decidiu: `ubuntu-latest` apenas.
- **Pre-commit hooks** — fricção de cada commit > valor; pre-push é suficiente.
- **Workflow novo separado** (`ci.yaml`) — decisão: estender `preview.yaml` existente (que já roda em PR) em vez de criar novo arquivo.
- **Modificar `dev.yaml` / `prod.yaml`** — eles continuam validando em push como hoje (segunda camada caso PR tenha sido mergeado com merge admin override). Não duplicar lógica nem mover validação pra lá.
- **Aplicar branch protection automaticamente em CI** — branch protection é configuração one-time com token de admin; fica como procedure manual.
- **Codegen drift gate** — projeto não tem codegen (Firebase JS SDK é dep externa, não regenerada).
- **Backend tests com Firestore real (integration tests)** — emulator precisa de JDK em CI; complexidade alta vs ganho (testes de unit + permission já cobrem o crítico). Reconsiderar se houver regressões reais de integração.
- **Trim do `CLAUDE.md`** (mover conteúdo duplicado para `conventions/` + reduzir CLAUDE.md a stack/identidade/cross-refs) — fica para **Fase D** (`specs/harness-knowledge-trim/`), spec própria depois desta Fase C. O argumento original do AD-017 ("conventions/ ainda não provou valor") está mais fraco agora que conventions/ está em uso, mas o trim merece sua própria análise de blast radius. Esta fase apenas registra que vem a seguir.

---

## Behaviour

Declarações do que o sistema deve fazer, sem prescrever implementação.

- **Quando** Liz roda `git push` em qualquer branch, o lefthook **deve** verificar (em ordem): (1) se há commits novos adicionando arquivos em `specs/archive/` sem modificar `specs/STATE.md` no mesmo range — bloqueia; (2) `gofmt -l` no backend — bloqueia se houver output; (3) `go vet ./...` — bloqueia em failure; (4) `npm run lint` no frontend — bloqueia; (5) `npm run check` no frontend — bloqueia. Mensagem de erro **deve** apontar para o que fazer (comando para arrumar, ou `--no-verify` se Liz aceitar o risco).

- **Quando** um PR é aberto/atualizado para `dev` ou `main`, o workflow `preview.yaml` **deve** rodar três jobs gate antes do build/deploy do preview: `archive-gate` (mirror do hook lefthook), `backend` (vet+build+test) e `frontend` (lint+check+test). Se qualquer um falhar, o status check do PR fica vermelho e bloqueia merge (quando branch protection estiver aplicada).

- **Quando** um PR é fechado (merged ou closed), apenas o job `cleanup` **deve** rodar (independente dos gates), preservando o comportamento atual de remover o preview channel.

- **Quando** Liz precisa aplicar branch protection pela primeira vez (one-time por projeto), a procedure `BRANCH_PROTECTION.md` **deve** dar os comandos `gh api` exatos para configurar regras em `dev` e `main` que exigem os 3 status checks novos passarem.

- **Quando** um novo dev (humano ou IA) clona o repo, a procedure `LOCAL_DEV.md` **deve** instruir `lefthook install` como parte do setup local — sem isso, o hook não dispara, mesmo com `lefthook.yaml` presente.

- **Quando** o range do `git push` é vazio (push de tag, push sem commits novos), o archive gate **deve** passar sem erro (ausência de mudança ≠ mudança ilegal).

- **Quando** o lefthook está rodando hooks lentos (lint/check), a saída **deve** indicar progresso (qual hook está rodando) para Liz não pensar que o terminal travou.

---

## Rules & Constraints

- **Hooks lefthook são bloqueantes (exit ≠ 0).** Filosofia "bloquear o irreversível, avisar o resto" não se aplica aqui: pre-push é o último checkpoint local antes do CI; se passar e o CI pegar, é constrangimento + waste de minute Actions. Bypass explícito via `--no-verify` permanece disponível.

- **CI archive gate é mirror exato do lefthook archive gate.** Mesma lógica, mesma mensagem. Catch `--no-verify` ou pushes via UI/web do GitHub. Não vale ter divergência sutil entre os dois.

- **Workflow `preview.yaml` continua dono do PR pipeline.** Jobs novos `archive-gate`/`backend`/`frontend` entram no mesmo arquivo. Não criar `ci.yaml` separado.

- **`dev.yaml`/`prod.yaml` não mudam**. Eles validam em push (segunda camada de defesa) e deployam. Não duplicar gate logic neles — o objetivo é PR-time validation, e quando merge acontece eles já validam de novo.

- **GitHub-hosted runners apenas** (`ubuntu-latest`) — AD-016 reafirmado.

- **Lefthook é o framework escolhido** — AD-015 reafirmado. Não trocar por Husky (Node-only) ou pre-commit (Python).

- **Sem novas dependências em produção.** Lefthook é dev-only (não vai em `package.json` de produção do frontend; vai em mise ou doc de instalação).

- **Branch protection é manual e documentado.** Aplicação automatizada via CI exigiria GitHub App ou PAT com escopo admin armazenado como secret — risco de superfície de ataque sem ganho operacional (one-time setup).

- **Encoding e formato:** UTF-8 sem BOM, LF line endings. YAML do GitHub Actions e do lefthook seguem indentação 2 espaços. Filename `lefthook.yaml` (não `.yaml`, não `.lefthook.yaml`) — padrão do projeto lefthook.

- **Idioma:** pt-BR para mensagens de erro de hook (consistente com `CLAUDE.md`), pt-BR para procedure. Nomes de jobs CI em inglês (consistente com `dev.yaml`/`prod.yaml`).

---

## Edge Cases

| Cenário | Comportamento esperado |
|---|---|
| Liz roda `git push` e o range inclui commit que arquivou spec **e** outro commit que atualizou STATE.md | Archive gate passa — ambos arquivos modificados no range total |
| Liz roda `git push --no-verify` para pular lefthook | Lefthook não dispara; CI archive gate (mirror) ainda pega no PR. Defesa em profundidade |
| PR é atualizado várias vezes em sequência rápida | Cada push dispara nova execução do `preview.yaml`; cancelar runs anteriores fica a critério do Architect (via `concurrency:`) |
| PR adiciona arquivo em `specs/archive/feat/` mas **não** modifica `STATE.md` | `archive-gate` job falha; PR fica com red check; merge bloqueado quando branch protection ativa |
| Liz pusha branch nova que não vai virar PR (ex: experimento descartável) | Lefthook **ainda dispara** (push é o trigger). Para experimentos puros, usar `--no-verify` é aceitável |
| `lefthook install` não foi executado após clone | Hooks não disparam silenciosamente; CI ainda pega. `LOCAL_DEV.md` lista isso como sintoma; verificação rápida: `cat .git/hooks/pre-push` deve mencionar lefthook |
| `gofmt -l` retorna arquivo não-formatado mas commit anterior do range estava limpo | Lefthook bloqueia — pre-push verifica estado atual da working tree do HEAD do push; Liz deve commitar `gofmt -w` antes |
| Backend ou frontend mudou mas a outra área não | Lefthook roda **ambos** os blocos (não tenta detectar paths para skip seletivo nesta fase — simplicidade > performance microsegmental) |
| `gh api` no procedure de branch protection retorna 403 | Procedure documenta: token sem escopo `admin:repo`; instrui `gh auth refresh -s admin:repo` |
| Branch protection já existe e procedure é re-aplicada | `gh api PUT` é idempotente; sobrescreve com a config nova. Procedure documenta isso explicitamente |
| Liz quer fazer hotfix urgente direto em `main` | Branch protection bloqueia push direto; procedure documenta o caminho "PR de hotfix + admin override" (admin pode mergear bypassing checks se necessário) |
| CI roda em PR de fork (contributor externo) | Improvável neste projeto (privado/interno), mas: secrets não são expostos por padrão; build passa, deploy preview falha sem secret. Aceitável — Liz revisa antes |
| `concurrency` cancelará a job de `cleanup` em rapid PR open/close | Architect deve garantir que cleanup roda mesmo se gates do PR foram cancelados (sem `concurrency` no job cleanup, ou regra explícita) |

---

## Open Questions

Todas resolvidas via diálogo pré-spec; registradas aqui para auditoria.

| Pergunta | Resposta |
|---|---|
| Escopo do lefthook (pre-commit + pre-push, ou só pre-push, ou pesado com tests)? | **Mínimo: pre-push só.** Pre-commit fica vazio. Pre-push roda archive-gate-mirror + gofmt + go vet + npm lint + npm check. Tests ficam em CI (mais lentos). Confirmado por Liz. |
| Como estruturar quality gates no GitHub Actions? | **Adicionar jobs ao `preview.yaml` existente** (que já roda em PR). Não criar `ci.yaml` novo; não modificar `dev.yaml`/`prod.yaml`. Confirmado por Liz. |
| Incluir `claude-code-review.sh` advisory hook? | **Não nesta fase.** Alto consumo de tokens, ROI incerto em projeto solo. Registrar como AD adiado (não como decisão final negativa). Confirmado por Liz. |
| Como tratar branch protection no GitHub? | **Procedure doc com `gh api` commands** em `.claude/procedures/BRANCH_PROTECTION.md`. Aplicação manual one-time por Liz com token admin. Confirmado por Liz. |
| Mecanismo de instalação do lefthook (mise / npm / homebrew / standalone)? | **Aberto para o Architect.** Mise é consistente com o resto do tooling do projeto (AD-010); npm é alternativa cross-platform sem dep extra; Architect escolhe. |
| Concorrência de runs do preview.yaml (cancelar push anterior em PR rapid-iterate)? | **Aberto para o Architect.** `concurrency: { group: ..., cancel-in-progress: true }` é o padrão GitHub Actions; trade-off vs garantia de cleanup independente. |
| O lefthook deve rodar testes também (`go test`, `npm test`)? | **Não.** Trade-off escolhido: pre-push rápido (~5-15s) > garantia de tests verdes localmente. Testes ficam para CI. Confirmado pela escolha "mínimo: pre-push só". |
| Backend integration tests com Firestore emulator no CI? | **Não nesta fase.** Setup JDK + emulator em CI custa minute e complexidade; benefício marginal vs unit tests + permission tests existentes. Registrar como non-goal explícito. |

---

## Definition of Done

- [ ] `lefthook.yaml` existe na raiz, versionado, com bloco `pre-push` contendo 5 hooks (archive-gate-mirror, gofmt, go vet, npm lint, npm check)
- [ ] `preview.yaml` modificado: 3 jobs novos (`archive-gate`, `backend`, `frontend`) executados antes do `build`/`preview`; `cleanup` permanece independente
- [ ] `.claude/procedures/BRANCH_PROTECTION.md` existe com comandos `gh api` para `dev` e `main` exigindo os 3 status checks novos, com variantes Windows/macOS quando o comando difere
- [ ] `.claude/procedures/LOCAL_DEV.md` atualizado com seção "Lefthook (Fase C)" cobrindo instalação + `lefthook install` + sintoma se pulado
- [ ] `mise.toml` atualizado **se** o Architect optar por mise como mecanismo de pinning do lefthook
- [ ] `specs/STATE.md` atualizado com AD-019 (decisões de implementação desta fase) e "Próxima entrada disponível" → AD-020
- [ ] Hooks testados manualmente: archive gate bloqueia quando STATE.md não foi modificado no range e permite quando foi; gofmt/vet/lint/check bloqueiam em failure
- [ ] CI testado: push de branch quebrada (lint failure) em PR resulta em red check no `frontend` job; PR adicionando spec em archive sem STATE.md resulta em red check no `archive-gate` job
- [ ] `specs/harness-ci/status.json` existe (não completado — marcado quando implementação terminar)
- [ ] Liz aplicou manualmente a procedure de branch protection e verificou que merge é bloqueado quando algum status check falha (este step é fora da spec de implementação — é gating do "definition of harness done")

---

## Analyst Checklist

- [x] Goal está atado a 3 necessidades específicas do user (mirror pre-push, PR validation, branch protection documentada)
- [x] Scope boundaries são explícitas (6 entregáveis; 12 non-goals listados)
- [x] Todas as ambiguidades de decisão de usuário resolvidas (4 perguntas confirmadas; 4 abertas para o Architect)
- [x] Behaviour é declarativo (When X, must Y) — zero prescrição de implementação além das decisões já fixadas em ADs anteriores
- [x] Edge cases identificados (12 cenários cobertos, incluindo bypass `--no-verify`, fork PRs, idempotência de gh api, hotfix em main)
- [x] Non-goals previnem scope creep (coverage gate, scheduled jobs, claude-code-review, Playwright E2E, image hash guard, container scan, self-hosted runners, pre-commit hooks, ci.yaml separado, modificar dev/prod.yaml, integration tests com emulator, branch protection automatizada — todos explícitos)
