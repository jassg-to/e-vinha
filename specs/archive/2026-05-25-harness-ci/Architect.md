# Architect: harness-ci (Fase C do LLM Harness)

> Phase 2 — Design decisions. Approved before coding begins.
> Implementation checklist is in [tasks.md](tasks.md).
> Esta fase é infraestrutura/harness (não há router/model/feature backend ou frontend). As "camadas" do checklist são adaptadas: scripts compartilhados → lefthook → CI workflow → procedures → ledger → verificação manual.

## Approach

A defesa em profundidade é a invariante central: três pontos onde o ritual de arquivamento de spec e a qualidade de código podem ser violados, três pontos onde são pegos.

1. **Hook Claude Code (Fase B)** — pega dentro de uma sessão Claude (já existe: `.claude/hooks/spec-archive-gate.mjs`).
2. **Lefthook pre-push (Fase C, novo)** — pega em qualquer `git push`, mesmo de editor/CLI fora do Claude.
3. **GitHub Actions PR gate (Fase C, novo)** — pega `--no-verify` e push via UI/web do GitHub.

Para garantir que a regra de arquivamento é **identicamente** enforçada nos pontos 2 e 3 (sem deriva sutil), extraio a lógica de gate em um **script Node compartilhado** que recebe `--base <sha> --head <sha>` e retorna 0/1 + mensagem. O lefthook chama via wrapper de stdin; o CI chama via step que passa os SHAs do PR.

Lefthook é instalado via **mise** — consistente com AD-010 (`mise` é o gerenciador de runtimes do projeto). Adiciona uma linha em `mise.toml` e `mise install` cuida do resto. Cross-platform sem dependência nova: Java/Go/Node + Lefthook ficam todos sob o mesmo gerenciador.

O workflow `preview.yaml` ganha três jobs **gate** novos (`archive-gate`, `backend`, `frontend`) executados em paralelo, todos como pré-requisito (`needs:`) para os jobs `build` e `preview` existentes. O job `cleanup` permanece independente (roda só em `closed`, evento distinto). Top-level `concurrency:` cancela runs anteriores quando o mesmo PR é re-pushado rapidamente.

Branch protection é **assimétrica**: `main` é PR-only com 3 required checks; `dev` fica deliberadamente desprotegida para experimentação livre (push direto, force-push, deleção todos permitidos — CI ainda roda em PRs pra `dev` como visibilidade, sem bloquear). Procedure manual com `gh api PUT`, idempotente, com variantes Windows/Unix documentadas.

## Decisões de implementação (resolvendo Open Questions do Analyst)

**Lefthook install via mise.** Consistência com Java/Go/Node já pinados. Alternativa npm (`devDependency` no `frontend/package.json`) foi rejeitada: lefthook não é dep de frontend, e expor no `package.json` polui o manifesto frontend com ferramenta de repo. Brew/scoop foram rejeitados: dependentes de OS.

**Concurrency: top-level com `cancel-in-progress: true`, group por PR.** `concurrency.group: preview-pr-${{ github.event.number }}`. Quando PR é re-pushado, run em andamento é cancelado (não desperdiça minutos do GitHub-hosted runner). Evento `closed` cria um novo run no mesmo grupo, cancelando qualquer build em andamento e rodando só o `cleanup` — comportamento desejado: PR fechado nunca precisa de build, só de cleanup.

**Status check names explícitos via `name:` no job.** Status checks que branch protection vai exigir são `Archive gate`, `Backend`, `Frontend` (display names dos jobs). Sem `name:`, o check name seria o job id e mudaria se renomeássemos — `name:` fixa o contrato com branch protection.

**Branch protection assimétrica — `main` PR-only, `dev` desprotegida** (decisão da Liz, sessão de Critic review). `main` recebe `required_pull_request_reviews` como objeto presente (não `null`) para forçar PR-only — sem isso, GitHub permite push direto à branch mesmo com required checks. `dev` fica intencionalmente sem regra alguma: Liz quer push direto livre, force-push, deleção — espaço de experimentação. O `Archive gate` (que só roda em PR) cobre `main` integralmente (todo merge passa por PR); em `dev`, archive ritual fica enforçado apenas pelo lefthook local + Phase B hook (defesa em profundidade local, sem gate remoto).

**CI archive-gate usa `merge-base` em vez de `pull_request.base.sha` cru.** `git diff base..head` inclui mudanças que o **base branch** acumulou desde a divergência (não só do PR). Para o gate "PR arquivou spec sem mexer em STATE.md" isso induz red check falso quando `dev` avança independente. Step prévio computa `MERGE_BASE=$(git merge-base $BASE $HEAD)` e passa para o script.

**Sem testes unitários para `spec-archive-gate-range.mjs`.** Verificado: Fase B (`.claude/hooks/spec-archive-gate.mjs`, `emulator-guard.mjs`) também não tem testes. Mantemos consistência. Justificativa: lógica do gate é ~20 linhas (regex de path + verificação de presença), defesa em profundidade Phase B + lefthook + CI captura regressões. Se algum dia bug real aparecer no gate, criar suite vira spec separada (estabelecendo padrão de testes pra hooks como um todo).

**Script range-based separado do Phase B existente.** `spec-archive-gate.mjs` (Fase B) usa `git status --porcelain` + `git log --since=12h` — semântica de "sessão atual do Claude". O novo `spec-archive-gate-range.mjs` (Fase C) opera sobre `git diff $BASE..$HEAD --name-only` — semântica de "este push/PR". Lógicas diferentes; nomes que comunicam isso.

**Lefthook usa template `{push_files}` em vez de parsear stdin.** O lefthook tem um template built-in `{push_files}` que expande para a lista de arquivos commitados-mas-não-pushados — exatamente o que o archive gate precisa. O script wrapper **não toca stdin do git**, recebe os paths como argv. Vantagens vs. a alternativa (parse de stdin + `use_stdin: true` + obrigatoriamente serial): (1) 100% parallel-safe — `parallel: true` corrompe stdin em libs do mantenedor (PR #732 do lefthook documenta race no `cachedReader`); com `{push_files}` o problema desaparece; (2) sem `use_stdin: true`, o lefthook injeta `NullReader` (stdin vazio) e o gate fail-opena silencioso — usar `{push_files}` evita esse modo de falha; (3) o script de decisão fica trivialmente compartilhável entre lefthook (lista vinda de `{push_files}`) e CI (lista vinda de `git diff --name-only $MERGE_BASE..$HEAD`).

**Gofmt wrapper em Node.** `gofmt -l backend/` lista arquivos não-formatados; precisamos transformar "output não-vazio" em exit code 1. `grep -q` não é cross-platform (Windows não tem nativo). Wrapper Node de ~15 linhas resolve. Alternativa shell-by-shell em `lefthook.yaml` foi rejeitada — manutenção dobrada.

**`go vet`, `npm run lint`, `npm run check` chamados direto em `lefthook.yaml`** (sem wrapper). Esses comandos já saem com exit code não-zero em failure; sem necessidade de wrapping. Lefthook executa em `working_dir: backend` ou `working_dir: frontend` conforme o caso.

## Files to Create

| File | Purpose |
|------|---------|
| `lefthook.yaml` (raiz) | Configuração de hooks pre-push (5 hooks: archive-gate-mirror, gofmt, go vet, npm lint, npm check) |
| `.claude/hooks/spec-archive-gate-range.mjs` | Script Node compartilhado: recebe lista de paths modificados em **argv** (ou via `--base/--head` quando chamado pelo CI). Decisão pura: se algum path bate em `/^specs\/archive\//` E `specs/STATE.md` não está na lista → exit 1 + mensagem. Usado por lefthook (paths vindos de `{push_files}`) E por CI step (paths vindos de `git diff --name-only $MERGE_BASE..$HEAD`) |
| `.claude/hooks/lefthook-prepush-archive-gate.mjs` | Thin wrapper invocado pelo lefthook com `{push_files}` expandido nos argv: passa adiante para `spec-archive-gate-range.mjs`. Não toca stdin do git. Existe para isolar o ponto de entrada lefthook do contrato do gate (se um dia migrar de lefthook para outro framework, só este arquivo muda) |
| `.claude/hooks/lefthook-gofmt-check.mjs` | Wrapper cross-platform de `gofmt -l backend/`: exit 1 se output não-vazio |
| `.claude/procedures/BRANCH_PROTECTION.md` | Runbook one-time com `gh api PUT` para `dev` e `main`, exigindo os 3 status checks novos. Inclui variantes Windows/PowerShell e verificação pós-aplicação |

## Files to Modify

| File | Change |
|------|--------|
| `.github/workflows/preview.yaml` | Adicionar top-level `concurrency:`; adicionar 3 jobs novos (`archive-gate`, `backend`, `frontend`) com `name:` explícito; adicionar `needs: [archive-gate, backend, frontend]` nos jobs `build` e `preview` (cleanup intocado) |
| `.claude/procedures/LOCAL_DEV.md` | Inserir passo "1.5 — Instalar Lefthook" depois do `mise install`: `lefthook install` (cria scripts em `.git/hooks/`); sintoma se pulado; bypass de emergência via `--no-verify` |
| `mise.toml` | Adicionar `lefthook = "2.1.8"` (estável atual; o mecanismo de `{push_files}` existe desde 1.6.x mas pinar 2.1.x evita surpresa) |
| `specs/STATE.md` | Adicionar AD-019 com decisões de implementação desta fase; atualizar "Próxima entrada disponível" para AD-020; adicionar entrada em Quick Tasks Completed |

## Dependencies Between Steps

- Step 2 (lefthook prepush wrapper) **depends on** Step 1 (range gate script) — wrapper invoca o script
- Step 4 (`lefthook.yaml`) **depends on** Steps 1, 2, 3 — referencia os 3 scripts
- Step 5 (mise.toml lefthook pin) é independente, mas:
- Step 6 (LOCAL_DEV.md update) **depends on** Steps 4 e 5 — documenta `mise install` + `lefthook install`
- Step 7 (preview.yaml update) **depends on** Step 1 — CI usa o range gate script
- Step 8 (BRANCH_PROTECTION.md) **depends on** Step 7 — os nomes de status checks vêm dos `name:` dos jobs em preview.yaml
- Step 9 (STATE.md AD-019) **depende de tudo** — registra o que foi feito; ordem final
- Step 10 (verificação manual) é o último passo; executado por Liz, não pelo Coder

## Parallelisation Opportunities

- Steps 1, 3, 5 podem rodar em paralelo (criam arquivos independentes; sem file locks)
- Step 2 deve seguir Step 1 sequencialmente (mesmo módulo conceitual)
- Step 7 (preview.yaml) pode rodar em paralelo com Step 4 (lefthook.yaml) — arquivos distintos
- Step 8 (BRANCH_PROTECTION.md) deve seguir Step 7 — depende dos nomes finais de status checks decididos em preview.yaml
- Para coder solo (sem multi-agente), ordem sequencial é suficiente — o sequenciamento abaixo respeita as deps

**File locks:**
- `preview.yaml` modificado por apenas Step 7 (toda a mod em uma só edição)
- `LOCAL_DEV.md` modificado por apenas Step 6
- `mise.toml` modificado por apenas Step 5
- `STATE.md` modificado por apenas Step 9 (e pela ação de `git status` que Phase B vai detectar no momento de arquivar esta spec)

## Risks & Open Questions (para o Critic / Harden stress-testar)

1. **Lefthook no mise registry.** Não verifiquei em tempo de spec se `mise plugin install lefthook` funciona com a versão atual de mise (mise.jdx.dev) — o plugin existe via aqua backend; se Coder achar que não, fallback é `npm install -g lefthook` documentado em LOCAL_DEV.md como alternativa. **Risco: baixo, fallback claro.**

2. **Status check names em branch protection.** Empiricamente o display name vem de `jobs.<id>.name:` na workflow. Se o GitHub usar uma string composta (`PR Preview / Archive gate`), o `gh api` precisa do nome composto. **Mitigação:** BRANCH_PROTECTION.md instrui Liz a abrir um PR de teste **contra `main`** primeiro e capturar os nomes exatos via `gh pr checks` antes de aplicar a regra. Documentado como passo na procedure.

3. **`gh api` PATCH vs PUT em branch protection.** `gh api -X PUT /repos/.../branches/.../protection` sobrescreve completamente. Se Liz já tiver alguma regra mínima ativa, ela é substituída. **Mitigação:** procedure mostra `gh api GET` antes do PUT para capturar config atual e diffar.

4. **Range vazio em push de tag, branch sem commits, ou push parcial.** Com `{push_files}` (decisão revisada acima), o lefthook passa lista vazia quando não há arquivos a pushar — script recebe argv vazio e exit 0 naturalmente. Push de múltiplas refs (`git push origin branchA branchB`) também resolvido: lefthook coleta `{push_files}` por execução, não por ref. **Risco eliminado pela mudança de design.**

5. **Concurrency cancelando build em curso quando PR é re-pushado mid-test.** Comportamento desejado — cancelar build velho economiza minutos. Mas se Liz pushar 3 vezes em 10 segundos, vê 3 runs "cancelled" no histórico — ruído visual aceitável. **Importante:** `preview.yaml` não toca Cloud Run, só Firebase Hosting channel — então não há Cloud Run órfão por cancelamento. Registrar em AD-019.

6. **PR-from-fork**: secrets indisponíveis no `pull_request` event de fork. Jobs `archive-gate`, `backend`, `frontend` não dependem de secrets — devem passar. Jobs `build`/`preview` dependem de `FIREBASE_SERVICE_ACCOUNT_DEV` — vão falhar para forks. Aceitável (projeto privado/interno); **se um dia houver contribuidor externo, solução nativa do GitHub:** ligar fork-PR approval em Settings → Actions + Environments com required reviewers. Sem `pull_request_target`, sem código custom. Registrar em AD-019.

7. **Débito estrutural — Cloud Run sem preview por PR.** O `preview.yaml` cria preview channel só para frontend (Firebase Hosting); o backend continua sendo o serviço `evinha-api` único em `evinha-dev`. PR que mexe no backend só dá pra testar isoladamente se Liz pushar para `dev` (sobrescrevendo a única revisão). **Fora desta fase**, mas anotar em AD-019 como débito conhecido. Solução futura: revisões Cloud Run nomeadas com tag-based traffic routing, ou serviço efêmero por PR com cleanup. Spec própria quando virar dor real.

8. **Débito menor — Artifact Registry acumulando imagens.** Cada push para `dev`/`main` cria nova imagem `evinha-api:<github.sha>` sem GC. Storage cresce devagar (~50MB por revisão). Sem urgência; anotar em AD-019 e endereçar quando incomodar.

## Architect Checklist

- [x] Approach fits existing harness phasing (Phase A/B already established conventions: Node `.mjs` scripts in `.claude/hooks/`, decisions in `specs/STATE.md` AD-NNN)
- [x] Sem nova framework/dep adicionada além do já decidido (lefthook via mise; nenhum runtime novo)
- [x] Lógica de archive gate **compartilhada** entre lefthook e CI (não duplicada) — invariante "defesa em profundidade sem deriva"
- [x] Schema changes: N/A (não há banco)
- [x] Cross-platform validado: Node scripts + comandos de CLI (`gofmt`, `go vet`, `npm run lint/check`) são cross-platform; `gh api` cross-platform; lefthook é binário Go cross-platform
- [x] Concurrency strategy decidida (top-level, group por PR) — Open Question 2 do Analyst resolvida
- [x] Install mechanism decidido (mise) — Open Question 1 do Analyst resolvida
- [x] Step decomposition atômica (10 steps; cada um toca 1-2 arquivos relacionados)
- [x] File locks declarados (cada arquivo modificado tocado por exatamente 1 step)
- [x] Verification manual planejada como step explícito (10) — não delegada à boa vontade do Coder
- [x] Risks identificados (8 itens) para Critic stress-testar
