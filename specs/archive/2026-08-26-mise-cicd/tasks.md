# Tasks: Mise em CI/CD

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências, paralelização e o porquê de cada decisão (D1–D6) em Architect.md.

### Camada: Guarda do Dockerfile (scripts)

- [x] Passo 1: Criar `scripts/check-dockerfile-go.mjs` conforme Architect D5 — funções puras exportadas `lerGoDoMise`, `lerGoDoDockerfile`, `compararMajorMinor`; `main` só quando executado direto; raiz por `import.meta.url` com `--raiz <dir>` opcional; mensagens pt-BR; exit 0/1. **Done:** `node scripts/check-dockerfile-go.mjs` no repo atual imprime a linha `ok: …` com 1.26.6 e 1.26 e sai 0.
- [x] Passo 2: Criar `scripts/check-dockerfile-go.test.mjs` (`node:test` + `node:assert`) com **todos** os casos listados em Architect D6, um `test()` nomeado por caso; os de CLI usam diretório temporário (`fs.mkdtemp`) e `--raiz`. **Done:** `node --test scripts/check-dockerfile-go.test.mjs` verde; mutação manual conferida — trocar a comparação para incluir patch (ou para sempre `true`) derruba pelo menos um teste; reverter.
- [x] Passo 3: `justfile` — recipe `check-go-docker` na seção "Backend checks", duas linhas (`node --test scripts/check-dockerfile-go.test.mjs` / `node scripts/check-dockerfile-go.mjs`) + comentário de uma linha. **Done:** `just check-go-docker` verde; `just --list` mostra a recipe.

### Camada: Composite action

- [x] Passo 4: Criar `.github/actions/mise-toolchain/action.yml` (composite) conforme Architect D1–D4: inputs `tools` (required), `go-cache`/`npm-cache` (default `'false'`); steps na ordem `jdx/mise-action@v5` (`install_args: ${{ inputs.tools }}`, sem `version`, demais inputs default) → [se `go-cache`] step `go env` → `$GITHUB_OUTPUT` + `actions/cache@v6` (path GOMODCACHE+GOCACHE, key `go-${{ runner.os }}-<GOVERSION>-${{ hashFiles('backend/go.sum') }}`, restore-keys) → [se `npm-cache`] `actions/cache@v6` em `~/.npm` (key `npm-${{ runner.os }}-${{ hashFiles('frontend/package-lock.json') }}`, restore-keys) → verificação de PATH: step `shell: bash`, `env: { TOOLS: ${{ inputs.tools }} }`, `run: bash "$GITHUB_ACTION_PATH/verify-path.sh"` (script do Passo 4b; nada de `${{ inputs.tools }}` dentro do `run:`) + `mise ls --current`. Antes de escrever: ler as notas de breaking do `actions/cache` v6 (v6.0.0 = migração para ESM; v6.1.0 = acesso read-only ao cache, segundo a página de releases em 2026-10-09) e anotar no comentário se algo afetar. Cabeçalho comentado (por que composite; por que a verificação; por que o script vive em arquivo). **Done:** arquivo existe; `actionlint` (Passo 10) sem erro **nos workflows que chamam a composite** (o actionlint valida os `with:` contra os `inputs` declarados; ele **não** linta os `run:` de dentro do `action.yml` — por isso a lógica fica no Passo 4b).
- [x] Passo 4b: Criar `.github/actions/mise-toolchain/verify-path.sh` conforme Architect D4: lê `TOOLS` do env (vazia/ausente → exit 1); `set -euo pipefail`; mapa fechado `go→go`, `node→node`, `java→java`, `npm:firebase-tools→firebase` (nome sem mapa → exit 1 dizendo que é preciso estender o mapa); para cada uma, `realpath "$(command -v <bin>)"` == `realpath "$(mise which <bin>)"`, senão exit 1 com mensagem pt-BR nomeando o binário, para onde o PATH aponta e onde o mise instalou. Comentário de cabeçalho. **Done** (cada item com a saída no relatório): (a) `mise x shellcheck@latest -- shellcheck .github/actions/mise-toolchain/verify-path.sh` limpo; (b) positivo: `TOOLS="go node java npm:firebase-tools" mise exec -- bash .github/actions/mise-toolchain/verify-path.sh` → exit 0; (c) nome sem mapa: `TOOLS="go lefthook" mise exec -- bash …` → exit 1; (d) `TOOLS` vazia → exit 1; (e) binário errado à frente do PATH: diretório temporário com um `go` falso (`#!/bin/sh`) e `TOOLS=go mise exec -- env PATH="<tmp>:$PATH" bash …` → exit 1 citando os dois caminhos. (`mise exec` porque ele prepende os dirs de instalação, como o mise-action faz no runner.)

### Camada: Workflows — preview.yaml (lock de arquivo: 5 → 6 sequenciais)

- [x] Passo 5: `.github/workflows/preview.yaml`, jobs só-Node e de publicação — `archive-gate` (`tools: node`), `frontend` (`node`, npm-cache), `build` (`node`, npm-cache), `preview` (`node npm:firebase-tools`; tirar o `npm install -g` de dentro do `run:` de rules), `cleanup` (idem). Remover `setup-node` e `npm install -g firebase-tools@…`; composite na posição do `setup-*` removido ou logo após o `checkout`. **Done:** nesses 5 jobs, zero `setup-`/`node-version`/`firebase-tools@`; `name:`, `if:`, `needs:`, `environment:` idênticos (conferir com `git diff`).
- [x] Passo 6: `.github/workflows/preview.yaml`, jobs `backend` e `e2e` — composite com `tools: go node java npm:firebase-tools`, `go-cache: 'true'` (ambos) e `npm-cache: 'true'` (só `e2e`); remover `setup-go`/`setup-node`/`setup-java`/`npm install -g`; mover o comentário "Firestore emulator exige JDK 17+" para junto da composite. Em `backend`, logo após a composite, step `Dockerfile × mise.toml (Go MAJOR.MINOR)` com `run: node --test scripts/check-dockerfile-go.test.mjs && node scripts/check-dockerfile-go.mjs`. Job `secrets`: **zero diff**. **Done:** `grep -nE "setup-(go|node|java)|go-version|node-version|java-version|firebase-tools@" .github/workflows/preview.yaml` vazio; bloco do gitleaks e job `secrets` idênticos no diff.

### Camada: Workflows — deploy.yaml (lock de arquivo: 7 → 8 → 9 sequenciais)

- [x] Passo 7: `.github/workflows/deploy.yaml`, job `validate` — composite (`go node java npm:firebase-tools`, go-cache + npm-cache) **depois** do `Scan tree for secrets` e antes do `Go fmt`; logo após, step `Dockerfile × mise.toml (Go MAJOR.MINOR)` com `run: node scripts/check-dockerfile-go.mjs` (só guarda). Remover os 3 `setup-*` e o `npm install -g`. **Done:** ordem dos steps = checkout → install gitleaks → scan → composite → guarda → Go fmt → …; gitleaks byte-idêntico no diff.
- [x] Passo 8: `.github/workflows/deploy.yaml`, job `e2e` — composite (`go node java npm:firebase-tools`, go-cache + npm-cache) no lugar do `setup-go`; remover os 3 `setup-*` e o `npm install -g`. **Done:** demais steps (`npm ci`, playwright, `Run E2E`, upload) idênticos.
- [x] Passo 9: `.github/workflows/deploy.yaml`, job `deploy` — composite (`node npm:firebase-tools`, npm-cache) logo após o `checkout`; remover o `setup-node` do meio e a linha `npm install -g` do step `Deploy Firestore rules and indexes`. **Done:** `grep -nE "setup-(go|node|java)|go-version|node-version|java-version|firebase-tools@" .github/workflows/deploy.yaml` vazio; `docker build` sem argumento novo; `environment:`/`permissions:`/`env:` idênticos.

### Camada: Verificação local

- [x] Passo 10: Verificação local completa, sem editar arquivo:
  (a) `mise x actionlint@latest -- actionlint` na raiz (ad-hoc, sem tocar o `mise.toml`) → sem erro nos 4 workflows, incluindo a validação dos `with:` contra os `inputs` da composite (a lógica interna da composite é coberta pelo Passo 4b, não por aqui);
  (b) `grep -rnE "1\.26|24\.13|temurin|15\.10\.0" .github/` → só o que for gitleaks/comentário explicado (esperado: zero versão de go/node/java/firebase);
  (c) `just check-go-docker` verde;
  (d) prova de falha fechada do guarda no repo real — pré-condição `git diff --quiet backend/Dockerfile` (se houver mudança não commitada ali, pular este item e registrar, para o `git checkout` não apagar trabalho alheio); então editar **temporariamente** `backend/Dockerfile` para `golang:1.27-alpine` → `node scripts/check-dockerfile-go.mjs` sai 1 com os dois valores; reverter com `git checkout backend/Dockerfile` e confirmar `git diff --stat backend/` vazio;
  (e) `git diff --stat` não lista `backend/Dockerfile`, `backend/go.mod`, `mise.toml`, `prod.yaml`, `test.yaml`;
  (f) os 5 checks do Passo 4b re-executados (mesmos comandos) contra o arquivo final.
  **Done:** os 6 itens registrados no relatório do coder com a saída.

### Camada: Docs / decisão

- [x] Passo 11: `.claude/conventions/tooling.md` §1 — reescrever os dois blocos ⚠️ conforme Architect §Arquivos a modificar (itens a–f). **Done:** nenhuma menção a `go-version`/`node-version` como sítio de bump; ritual de minor = 3 arquivos com o guarda citado; justificativa do patch atualizada.
- [x] Passo 12: `.claude/conventions/testing.md` §7 — trocar a cadeia `setup-go/node/java → firebase-tools` pela composite. **Done:** `grep -n "setup-go" .claude/conventions/testing.md` vazio.
- [x] Passo 13: `specs/STATE.md` — novo AD (próximo número livre) com os pontos listados em Architect §Arquivos a modificar. **Done:** AD presente com **Data**, **Razão**, **Onde**.

### Camada: Prova em runner (pendência pós-eval — fora do Coder e do Avaliador, R1)

- [ ] Passo 14: Prova de execução em runner real. **Decidido pela dona em 2026-10-09:** depois do PASS da Fase 5, **ela** autoriza e faz o push de `develop` para `test`, que roda `test.yaml` → `deploy.yaml` e publica em testinha. O Coder **não** executa este passo e o Avaliador **não** o conta para o veredito: nenhum dos dois faz push para `test`/`main` nem abre PR contra `main`. O EvalReport registra este passo como pendência pós-eval, com o que conferir. O que conferir no run (dona, ou sessão que ela pedir depois): `deploy.yaml` — `Validate`, `E2E` e `Deploy` verdes; o step do guarda imprimindo a linha `ok: …`; o step de verificação da composite mostrando os paths do mise em cada job; `E2E` com a contagem de testes conferida no log, não só o ✅ (L-011). `preview.yaml` — no próximo PR da dona contra `main`: os 5 checks verdes, mesmas conferências. **Done:** links dos runs anotados em `specs/STATE.md` (no AD do Passo 13 ou como Quick Task) quando a dona fizer o push.

## Rodada de correção 1 (Fase 5 FAIL, 2026-10-09)

- [x] E1: `lerGoDoDockerfile` falha fechado para todo `FROM` golang fora do formato estrito (continuação `\`, prefixo de registry, N flags); testes E1a/E1b/E1c em `scripts/check-dockerfile-go.test.mjs`. E2 (SC2086 pré-existentes) aceito, não tocado.
- [x] E3: `lerGoDoDockerfile` reescrito fail-closed (instruções lógicas com `# escape=`, comentário/linha vazia em continuação; todo FROM tem de casar `FROM [--flag…] IMAGEM [AS nome]`; imagem com `$` ou golang fora do formato estrito falha); testes E3a–E3d (falham contra o guarda anterior). E4: l.63 reformatada (prettier `--no-config --single-quote --print-width 100`; os dois scripts conformes).

## Rodada de correção 3 (Fase 5 FAIL, 2026-10-09)

- [x] E5: diretiva desconhecida antes de `# escape=` falha fechado (syntax/escape/check aceitas); testes E5/E5b.
- [x] E6: `\` seguido de NBSP/VT/FF no fim da linha falha fechado (só espaço/tab emenda); testes E6 (x3) e E6b.
