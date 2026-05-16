# Tasks: harness-ci (Fase C do LLM Harness)

> Phase 2 output — implementation checklist.
> Cada step é atômico: um arquivo criado ou uma modificação coerente em um arquivo.
> Dependências e oportunidades de paralelização estão em [Architect.md](Architect.md).

### Layer: Shared scripts (Node, .claude/hooks/)

- [x] **Step 1** — Criar `.claude/hooks/spec-archive-gate-range.mjs`. Duas formas de invocação:
  - **Modo argv (lefthook):** `node spec-archive-gate-range.mjs <path1> <path2> ...` — recebe lista de arquivos modificados nos argv. Lista vazia → exit 0.
  - **Modo CLI base/head (CI):** `node spec-archive-gate-range.mjs --base <sha> --head <sha>` — executa internamente `git diff --name-only $BASE $HEAD` para obter a lista.

  Decisão pura: se algum path bate em `/^specs\/archive\//` E `specs/STATE.md` **não** está na lista, escreve mensagem de erro em pt-BR (estilo idêntico ao `spec-archive-gate.mjs` da Fase B — apontar o que fazer) e exit 1. Caso contrário exit 0. Tratar `git diff` falhando (base ou head não existem) com exit 0 + warning em stderr ("base não determinável — gate skipped"; não bloquear por erro de infra).

- [x] **Step 2** — Criar `.claude/hooks/lefthook-prepush-archive-gate.mjs`. Thin wrapper: lê `process.argv.slice(2)` (lista de paths vinda do template `{push_files}` do lefthook), invoca `spec-archive-gate-range.mjs` passando os mesmos argv via `child_process.spawnSync` com `stdio: 'inherit'`. Propaga exit code. Sem leitura de stdin do git, sem cálculo de range, sem lógica de branch nova/tag/delete — o lefthook em modo `{push_files}` já entrega só arquivos relevantes (não dispara em delete-only push porque não há arquivos).

  Por que o wrapper existe se é tão fino: isola o ponto de entrada lefthook do contrato do gate. Se um dia trocarmos lefthook por outro framework (ex.: Husky), só este arquivo muda.

- [x] **Step 3** — Criar `.claude/hooks/lefthook-gofmt-check.mjs`. Executa `gofmt -l backend/` via `execSync` em working dir raiz. Se output (trim) não-vazio: imprimir mensagem pt-BR listando arquivos + comando para arrumar (`gofmt -w <files>`) e exit 1. Senão exit 0. Tratar `gofmt` ausente (não instalado) com mensagem clara — `mise install` o cobre, mas se faltar, instruir.

### Layer: Tooling pin

- [x] **Step 4** — Modificar `mise.toml` para adicionar `lefthook = "2.1.8"` na seção `[tools]`. Verificar previamente se mise reconhece o plugin (`mise plugin list --available | findstr lefthook` ou equivalente). Se não estiver no registry mainstream, voltar à Open Question e usar npm como fallback (atualizar este step + Step 7 LOCAL_DEV.md). Versão 2.1.x escolhida porque o mecanismo `{push_files}` é estável a partir de 1.6.x; pinar major 2 evita surpresas.

### Layer: Lefthook configuration

- [x] **Step 5** — Criar `lefthook.yaml` na raiz. Estrutura:
  ```yaml
  pre-push:
    parallel: true
    commands:
      archive-gate-mirror:
        run: node .claude/hooks/lefthook-prepush-archive-gate.mjs {push_files}
      gofmt:
        run: node .claude/hooks/lefthook-gofmt-check.mjs
      go-vet:
        root: "backend/"
        run: go vet ./...
      frontend-lint:
        root: "frontend/"
        run: npm run lint
      frontend-check:
        root: "frontend/"
        run: npm run check
  ```
  Notas:
  - `{push_files}` é template built-in do lefthook (não confundir com `{staged_files}` que é de pre-commit). Expande para arquivos commitados-mas-não-pushados. Lista vazia (delete-only push, tag push, push sem novos commits) → script recebe argv vazio → exit 0. **Não setar `use_stdin: true`** — script nunca lê stdin do git.
  - `parallel: true` é seguro nesta config porque nenhum comando consome stdin do git. PR #732 do lefthook (race no `cachedReader`) só afeta múltiplos `use_stdin: true`, que não temos.
  - Validar com `lefthook run pre-push --all-files` localmente antes de commitar a config.

### Layer: CI workflow

- [x] **Step 6** — Modificar `.github/workflows/preview.yaml`:
  - **Top-level**: adicionar `concurrency: { group: preview-pr-${{ github.event.number }}, cancel-in-progress: true }`.
  - **Novo job `archive-gate`** (antes de `build`): `name: Archive gate`, `runs-on: ubuntu-latest`, `if: github.event.action != 'closed'`, steps: checkout (com `fetch-depth: 0` para ter o range completo), setup-node@v4 (node 20), **step prévio** `MERGE_BASE=$(git merge-base ${{ github.event.pull_request.base.sha }} ${{ github.event.pull_request.head.sha }}) && echo "MERGE_BASE=$MERGE_BASE" >> $GITHUB_ENV`, então `node .claude/hooks/spec-archive-gate-range.mjs --base $MERGE_BASE --head ${{ github.event.pull_request.head.sha }}`. **Por que merge-base e não `base.sha` direto:** se o base branch (`dev` ou `main`) avança depois do PR ser aberto, `git diff base..head` inclui arquivos do base — induz red check falso. `merge-base` retorna o ponto real de divergência, isolando só as mudanças do PR.
  - **Novo job `backend`** (paralelo a archive-gate): `name: Backend`, `if: github.event.action != 'closed'`, steps idênticos ao job `backend` de `dev.yaml` (setup-go@v5 1.25, `go vet`, `go build`, `go test ./...`, working-directory `backend`).
  - **Novo job `frontend`** (paralelo): `name: Frontend`, `if: github.event.action != 'closed'`, steps espelhando o `frontend` de `dev.yaml` (setup-node 20, `npm ci`, `npm run lint`, `npm run check`, `npm test`, working-directory `frontend`).
  - **Job `build` existente**: adicionar `needs: [archive-gate, backend, frontend]`. Resto inalterado.
  - **Job `preview` existente**: já tem `needs: build`. Inalterado (já fica gated transitivamente).
  - **Job `cleanup` existente**: **não** modificar (continua independente, roda só em `closed`).

### Layer: Procedures

- [x] **Step 7** — Modificar `.claude/procedures/LOCAL_DEV.md`:
  - Após o passo "1. Instalar runtimes via mise" (linha 20), inserir passo **"1.5 — Ativar lefthook"** com:
    - `mise install` (já feito no passo 1, lembra que pina o lefthook agora também)
    - `lefthook install` (cria scripts em `.git/hooks/`)
    - Verificação: `cat .git/hooks/pre-push` (Unix) / `Get-Content .git/hooks/pre-push` (PowerShell) deve mencionar `lefthook`
    - Sintoma se pulado: push para `dev` ou `main` cai no CI sem ter passado lint/check local → vermelho remoto
    - Bypass de emergência (hotfix): `git push --no-verify`; CI ainda enforça (defesa em profundidade)
  - Acrescentar linha na tabela "Sintomas de problemas comuns": `| 'lefthook: command not found' | Lefthook não instalado | mise install (re-roda) ou ver mise.toml |`

- [x] **Step 8** — Criar `.claude/procedures/BRANCH_PROTECTION.md` com **proteção assimétrica** (decisão da Liz):
  - **Status:** PENDING (atualizar para COMPLETED em YYYY-MM-DD quando Liz aplicar)
  - **Filosofia:** `main` é PR-only com 3 required checks; `dev` fica intencionalmente livre (push direto, force-push, deleção; CI roda como visibilidade, sem bloquear). Espaço de experimentação > segurança em `dev`.
  - **Pré-requisitos:** `gh auth login` com escopo `repo` e `admin:repo_hook`; verificar com `gh auth status`. Se faltar escopo: `gh auth refresh -s admin:repo`.
  - **Capturar nomes de status checks atuais** (importante porque GitHub deriva nomes do workflow):
    1. Abrir um PR de teste **contra `main`** (qualquer branch → `main`)
    2. Aguardar runs do `preview.yaml` completarem (mesmo que falhem — só queremos os nomes)
    3. `gh pr checks <pr-number>` → copiar nomes exatos das colunas "NAME"
    4. Esperar ver pelo menos: `Archive gate`, `Backend`, `Frontend`
  - **Backup da config atual** (idempotência):
    ```bash
    gh api /repos/jassg-to/evinha/branches/main/protection > main-protection-backup.json 2>/dev/null || echo "Sem proteção atual em main"
    ```
  - **Aplicar proteção em `main` (PR-only + 3 required checks)**: `gh api -X PUT /repos/jassg-to/evinha/branches/main/protection` com body JSON via heredoc/here-string:
    ```json
    {
      "required_status_checks": {
        "strict": true,
        "contexts": ["Archive gate", "Backend", "Frontend"]
      },
      "required_pull_request_reviews": {
        "required_approving_review_count": 0,
        "dismiss_stale_reviews": false,
        "require_code_owner_reviews": false
      },
      "enforce_admins": false,
      "restrictions": null,
      "required_linear_history": true,
      "allow_force_pushes": false,
      "allow_deletions": false
    }
    ```
    **Observação crítica:** `required_pull_request_reviews` é um **objeto presente** (não `null`) com `required_approving_review_count: 0`. Isso ativa "Require a pull request before merging" no GitHub, bloqueando push direto a `main`. Com `null`, o GitHub permitiria push direto mesmo com required checks.
  - **`dev`: NÃO aplicar proteção.** Documentar explicitamente que `dev` é intencionalmente desprotegido — não rodar `gh api PUT` nessa branch. Se houver proteção legada em `dev`, remover com:
    ```bash
    gh api -X DELETE /repos/jassg-to/evinha/branches/dev/protection
    ```
  - **Variantes Windows/PowerShell**: heredoc bash (`<< 'EOF'`) vira here-string `@'...'@` em PowerShell; `gh api -X PUT ... --input -` em ambos.
  - **Verificação pós-aplicação**: `gh api /repos/jassg-to/evinha/branches/main/protection` deve mostrar os 3 contexts + `required_pull_request_reviews` objeto presente. `gh api /repos/jassg-to/evinha/branches/dev/protection` deve retornar 404 (sem proteção).
  - **Como desabilitar `main` temporariamente** (e.g., emergência): `gh api -X DELETE /repos/jassg-to/evinha/branches/main/protection`. Re-aplicar com o comando original quando voltar.
  - **Hotfix path**: `enforce_admins: false` permite Liz mergear PR pra `main` mesmo com checks vermelhos via UI ("Merge without waiting for requirements to be met"). Use com parcimônia.

### Layer: Ledger

- [x] **Step 9** — Modificar `specs/STATE.md`:
  - Adicionar **AD-019**: "Fase C do harness — lefthook (pre-push) + CI quality gates (preview.yaml) + branch protection assimétrica". Razão: defesa em profundidade contra `--no-verify`, push via UI, e PR sem validação. Onde: `lefthook.yaml`, `.claude/hooks/spec-archive-gate-range.mjs`, `.claude/hooks/lefthook-*.mjs`, `.github/workflows/preview.yaml`, `.claude/procedures/BRANCH_PROTECTION.md`.

    **Itens explícitos que o texto da AD-019 deve cobrir** (sem isso, ledger fica incompleto):
    - (a) **Concurrency strategy** — `cancel-in-progress: true` no `preview.yaml` cancela runs em curso; `preview.yaml` não toca Cloud Run (só Firebase Hosting channel), então não há serviço órfão por cancelamento. Comportamento desejado: economiza minutos GitHub-hosted.
    - (b) **PR-from-fork** — secrets indisponíveis; jobs gate passam, deploy preview falha. Aceitável (projeto privado). Se um dia houver contribuidor externo, ligar fork-PR approval nativo em Settings → Actions + Environments com required reviewers (sem `pull_request_target`, sem código custom).
    - (c) **Branch protection assimétrica** — `main` PR-only com 3 required checks (`Archive gate`, `Backend`, `Frontend`); `dev` deliberadamente desprotegido para experimentação livre. Decisão da Liz baseada em padrão de uso (testes prolongados, ciclos semanais do JASSG).
    - (d) **Débito estrutural — Cloud Run sem preview por PR.** `preview.yaml` cria channel só de frontend; backend continua sendo o serviço único em `evinha-dev`. PR que mexe no backend só é testável isoladamente pushando para `dev` (sobrescreve a revisão). Solução futura: revisões nomeadas com tag-based traffic routing nativo do Cloud Run, ou serviço Cloud Run efêmero por PR com cleanup no `closed`. Spec própria quando virar dor real.
    - (e) **Débito menor — Artifact Registry sem GC.** Cada push pra `dev`/`main` cria nova imagem `evinha-api:<github.sha>`. Storage cresce devagar (~50MB/revisão). Endereçar quando incomodar (lifecycle policy do Artifact Registry).
    - (f) **Sem testes unitários para `spec-archive-gate-range.mjs`** — consistência com Fase B (hooks também não testados); defesa em profundidade Phase B + lefthook + CI captura regressões. Suíte vira spec separada se bug real aparecer.

  - Atualizar header: "Próxima entrada disponível: AD-020, B-001, L-001".
  - Atualizar a nota de Phase B no header para mencionar Phase C ("Phase C do harness (AD-019) adicionou enforcement local (lefthook) + CI gates em PR + branch protection assimétrica...").
  - Adicionar a Quick Tasks Completed: `- 2026-05-24 — Fase C do harness concluída (`specs/harness-ci/`, ver AD-019)`.
  - **Importante:** este step deve ser executado **antes** da spec ser movida para `specs/archive/2026-05-24-harness-ci/` — caso contrário o hook `spec-archive-gate.mjs` (Fase B) bloqueia o movimento.

### Layer: Verification (manual, executada por Liz após Coder terminar)

- [ ] **Step 10** — Verificação manual (não executada por Coder; Liz roda):
  - **10a**: Localmente, com lefthook instalado, criar branch teste `harness-ci-verify`. Mover arquivo qualquer para `specs/archive/teste/` (sem mexer em STATE.md) e tentar `git push origin harness-ci-verify` → deve bloquear com mensagem do archive gate. Reverter teste.
  - **10b**: Editar arquivo Go com gofmt issue intencional (espaço extra), tentar push → deve bloquear no `gofmt` hook. Reverter.
  - **10c**: Editar `.svelte` ou `.ts` introduzindo erro de lint, push → deve bloquear em `frontend-lint`. Reverter.
  - **10d**: Abrir PR de teste contra **`main`** arquivando spec sem STATE.md → job `Archive gate` no CI deve falhar (red check). Fechar PR.
  - **10e**: ~~Aplicar `BRANCH_PROTECTION.md` em `main`~~ — **DEFERRED em 2026-05-25:** repo é privado em conta free, branch protection não enforça (ver AD-019 item c e nota no topo de `BRANCH_PROTECTION.md`). Procedure fica como referência para quando o tier subir/repo virar público. Substituto humano: revisar os 3 status checks no PR antes de clicar "Merge".
  - **10f**: Marcar `LOCAL_DEV.md` com `## Status: COMPLETED em YYYY-MM-DD` após verificação passar. `BRANCH_PROTECTION.md` permanece DEFERRED.
  - **10g**: Atualizar `specs/harness-ci/status.json` para `"status": "completed"`. (Manual nesta fase por escolha consciente da Liz; padrão futuro pode automatizar via último step do Coder.)
