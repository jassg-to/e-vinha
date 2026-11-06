# Architect: Mise em CI/CD

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Dois mecanismos, como o Analyst fixou: **eliminar** as 23 versões dos workflows (CI passa a
ler o `mise.toml` via `jdx/mise-action`) e **guardar** a 24ª (o `FROM` do
`backend/Dockerfile`, que fica intocado) com um script de drift MAJOR.MINOR que roda dentro
de jobs já existentes.

### Reconciliação com o repo (spec escrita em 2026-08-25/26, lida de novo em 2026-10-09)

Conferido contra o estado atual antes de desenhar:

| Item do Analyst/Delta | Estado em 2026-10-09 | Efeito no design |
|---|---|---|
| 23 sítios nos workflows (go 4, node 8, java 4, firebase-tools 7) | **Batem exatamente**, nos mesmos 10 jobs. `setup-go@v7`, `setup-node@v7`, `setup-java@v5` | Nenhum |
| `backend/Dockerfile` com `FROM golang:1.26-alpine` | Igual | Nenhum |
| Versões efetivas Go 1.26.6 / Node 24.13.1 / Temurin 21 / firebase-tools 15.10.0 | Iguais (`java = "temurin-21.0.11+10.0.LTS"`) | Nenhum |
| `mise.toml` declara `lefthook`, `govulncheck`, `gitleaks` que o CI não usa | **Agora também `just = "latest"`** (AD-073, Windows nativo) | Reforça D2 (instalação por subconjunto); `latest` nunca é resolvido no CI |
| `prod.yaml` / `test.yaml` | Existem; são *callers* finos de `deploy.yaml` (`workflow_call`), sem nenhuma ferramenta | Intocados. Push em `test`/`main` passa pelo `validate` do `deploy.yaml`, onde o guarda roda (D5) |
| `jdx/mise-action` "v4, `cache: true` default" (Q5) | **Major corrente é v5** (v5.0.0 em 2026-09-28; v5.1.1 em 2026-10-04). Breaking do v5: sem `version`, instala o mise mais novo com ≥24h de idade (`minimum_release_age: 24h`) | Usar `@v5` (D1). O atraso de 24h é bom para nós (D1) |
| Corrigir a nota do ROADMAP sobre o cache do mise-action (Delta §MODIFICADO) | **Moot.** O item saiu do ROADMAP no commit `3612a11` ("remove items graduados a specs próprias") — não há mais nota a corrigir | Sem passo para ROADMAP |
| tooling.md §1 descreve o ritual de 5 arquivos | Igual | Reescrever (passo de docs) |
| — | **Achado novo:** `testing.md` §7 (l.171) descreve o job e2e como `checkout → setup-go/node/java → firebase-tools → …` | Atualizar a frase (passo de docs) |

### D1 — `jdx/mise-action@v5`, dentro de uma composite action local

Cada job que hoje tem `setup-*` + `npm install -g firebase-tools` passa a ter **um** step
`uses: ./.github/actions/mise-toolchain` com a lista de ferramentas que aquele job usa.

Por que composite e não `jdx/mise-action` direto em cada job:

- O pin do action (`@v5`) e a lógica de cache de dependências (D3) e de verificação (D4)
  ficariam repetidos em 10 jobs. Seria trocar 23 sítios de versão de runtime por ~10 sítios de
  versão de action + 6 blocos de cache copiados — o mesmo problema um nível acima.
- **Composite não muda o nome do check.** É um step, não um job: o context continua sendo o
  `name:` do job (`Backend`, `E2E`…). A restrição de git-workflow.md §5 é sobre *reusable
  workflow* (`caller / job`), que aqui não se usa. Os 5 contexts de BRANCH_PROTECTION.md ficam
  intactos.
- Exige `actions/checkout` antes (a action é local). Todos os 10 jobs já fazem checkout como
  primeiro step.

Versão do **binário** do mise: **não pinar** (`version:` omitido). Justificativa: o mise local
de quem desenvolve também não é pinado no repo; pinar no CI criaria um sítio de versão novo
para uma ferramenta que nem o `mise.toml` declara. O v5 já amortece o risco de release
quebrada com o atraso de 24h (`minimum_release_age`). **Confirmado pela dona em 2026-10-09
(Critic R1, item herdado — R4 fechado):** não pinar. Risco residual em §Riscos.

Conferido no `action.yml`/`src/index.ts` do mise-action v5 (Critic R1, 2026-10-09): defaults
relevantes `add_shims_to_path: true`, `export_path: true`, `env: true`, `cache: true`,
`reshim: false`, `minimum_release_age: 24h`; o action exporta `MISE_TRUSTED_CONFIG_PATHS` =
workspace (o `[env]` do `mise.toml` não trava em prompt de trust) e `MISE_YES=1`. Não há
`mise.lock` no repo, então o `--locked` automático do action não se aplica. Nenhum desses
inputs é sobrescrito pela composite.

`env: true` (default) fica: exporta o `[env]` do `mise.toml` (`CGO_ENABLED = 0`) para os
steps seguintes. **Mudança observável deliberada:** o CI hoje compila e testa o backend com o
CGO default do runner (`1`); passa a usar `0`, o mesmo valor da máquina local e do
`Dockerfile` (`CGO_ENABLED=0 go build`). Nada no backend usa cgo nem `-race`. É convergência,
não regressão, e fica registrada no AD.

### D2 — Instalação por subconjunto via `install_args`

A composite recebe `tools` (string separada por espaço, nomes de chave do `mise.toml`) e repassa
como `install_args` ao mise-action, que roda `mise install <tools>`. Ferramentas declaradas e não
pedidas (`lefthook`, `gitleaks`, `govulncheck`, `just`) não são instaladas.

Conferido no código do mise-action (`src/index.ts`, 2026-10-09): a chave de cache default já é
`{{cache_key_prefix}}-{{platform}}-…-{{install_args_hash}}-{{file_hash}}`, onde
`install_args_hash` é o sha256 dos nomes de ferramenta ordenados e `file_hash` cobre
`mise.toml`/`mise.lock`. Logo cada subconjunto tem cache próprio e qualquer bump no `mise.toml`
invalida — **sem configurar `cache_key`**. Cache frio = download + instalação, nunca falha.

Matriz por job (é o que o Coder escreve, exatamente):

| Workflow | Job (`name:`) | `tools` | `go-cache` | `npm-cache` | Hoje |
|---|---|---|---|---|---|
| preview | `Archive gate` | `node` | — | — | setup-node sem cache |
| preview | `Secrets` | **não tocado** | | | só gitleaks |
| preview | `Backend` | `go node java npm:firebase-tools` | ✓ | — | setup-go (cache) + setup-node sem cache |
| preview | `Frontend` | `node` | — | ✓ | setup-node (cache npm) |
| preview | `E2E` | `go node java npm:firebase-tools` | ✓ | ✓ | ambos com cache |
| preview | `Build frontend (dev)` | `node` | — | ✓ | setup-node (cache npm) |
| preview | `Deploy preview channel` | `node npm:firebase-tools` | — | — | Node ambiente do runner |
| preview | `Remove preview channel` | `node npm:firebase-tools` | — | — | Node ambiente do runner |
| deploy | `Validate` | `go node java npm:firebase-tools` | ✓ | ✓ | ambos com cache |
| deploy | `E2E` | `go node java npm:firebase-tools` | ✓ | ✓ | ambos com cache |
| deploy | `Deploy` | `node npm:firebase-tools` | — | ✓ | Node ambiente p/ rules; setup-node (cache) p/ build |

Os flags de cache reproduzem **exatamente** o que existe hoje — nenhum cache novo, nenhum
removido (Analyst §Comportamento: "eficácia equivalente").

`npm:firebase-tools` depende de `node`: listar os dois no mesmo `install_args` deixa o mise
resolver a ordem (Analyst §Edge cases). `node` é sempre pedido explicitamente junto, não
herdado do runner — fecha a dependência implícita do Node ambiente nos jobs `preview`,
`cleanup` e no passo de rules do `deploy`.

**Posição do step no job `Deploy`:** logo depois do `checkout`, antes do auth. Hoje o Node
explícito só aparece depois do deploy de rules; trazê-lo para o topo satisfaz o edge case "o
provisionamento tem de estar disponível no ponto em que a ferramenta é usada" e não altera a
ordem dos passos de publicação.

**Posição no `Validate`:** **depois** do `Scan tree for secrets` — a varredura de segredos
continua sendo o primeiro passo após o checkout (Analyst §Regras).

### D3 — Cache de dependências por `actions/cache@v6`, dentro da composite

O mise-action cacheia **ferramentas**, nunca dependências (Analyst Q6). Para repor o que
`setup-go`/`setup-node` davam de brinde, a composite tem dois blocos opcionais:

- **`go-cache: 'true'`** — um step lê `go env GOMODCACHE GOCACHE GOVERSION` (com o Go do mise já
  no PATH; não presumir `~/go`, porque a localização depende das settings do mise) e os grava
  em `$GITHUB_OUTPUT`; depois `actions/cache@v6` com
  `path` = os dois diretórios,
  `key` = `go-${{ runner.os }}-<GOVERSION>-${{ hashFiles('backend/go.sum') }}`,
  `restore-keys` = `go-${{ runner.os }}-<GOVERSION>-`.
  Mesma granularidade do `setup-go` (que chaveia por versão de Go + `go.sum`).
- **`npm-cache: 'true'`** — `actions/cache@v6` em `~/.npm`,
  `key` = `npm-${{ runner.os }}-${{ hashFiles('frontend/package-lock.json') }}`,
  `restore-keys` = `npm-${{ runner.os }}-`. Mesmo diretório e mesma chave-base do
  `setup-node` com `cache: 'npm'`.

Os dois steps de cache vêm **depois** do mise-action (o de Go precisa do `go env`).
Nenhuma versão de ferramenta é escrita na chave à mão — `GOVERSION` sai do próprio Go
instalado a partir do `mise.toml` (Analyst §Regras: sem terceiro sítio "só para o cache").

`actions/cache@v6` é o major corrente em 2026-10-09 (v6.1.0). O repo usa sempre o major mais
novo de cada action (Quick Task de 2026-08-16); o Coder confere as notas de breaking do v6
antes de escrever e anota qualquer surpresa.

### D4 — Falha fechada: verificação de que o PATH aponta para o mise

O risco real de "verde com a ferramenta errada" não é o mise-action falhar em silêncio — ele
falha ruidoso se o `mise install` falhar. É o **runner `ubuntu-latest` já trazer Go, Node e Java
pré-instalados**: se por qualquer motivo o PATH exportado pelo mise não ganhar precedência, o
job roda verde com o Go/Node/Java do runner, em outra versão. É o mesmo failure mode do `gofmt`
ausente (Analyst §Edge cases, último).

**Onde vive o script (Critic R1-W1):** em arquivo próprio,
`.github/actions/mise-toolchain/verify-path.sh`, não inline no `action.yml`. Motivo: o
`actionlint` **não** linta os `run:` de dentro do `action.yml` de uma composite (só valida os
`with:` de quem a chama — conferido em `docs/checks.md` do actionlint, 2026-10-09); inline, a
única lógica de falha fechada desta mordida ficaria sem shellcheck e sem teste local até o
primeiro runner. Em arquivo, ela é verificável localmente (tasks.md Passo 4b). O step da
composite é `shell: bash`, `run: bash "$GITHUB_ACTION_PATH/verify-path.sh"`, com a lista de
ferramentas passada por `env: { TOOLS: ${{ inputs.tools }} }` — nunca interpolada com
`${{ }}` dentro do `run:` (padrão de script injection, mesmo com input estático). Invocado via
`bash <arquivo>`, sem depender de bit de execução; `.gitattributes` (`eol=lf`, AD-073) já
garante LF.

Lógica do script, `set -euo pipefail`: para cada ferramenta pedida, mapeia
o nome do `mise.toml` para o binário (`go→go`, `node→node`, `java→java`,
`npm:firebase-tools→firebase`; nome sem mapeamento → **falha**, para que adicionar ferramenta
nova à matriz obrigue a estender o mapa) e exige que
`realpath "$(command -v <bin>)"` == `realpath "$(mise which <bin>)"`. Divergência ou binário
ausente → `exit 1` com mensagem dizendo qual binário, onde o PATH aponta e onde o mise o
instalou. `TOOLS` vazia ou ausente → **falha** (verificar zero ferramentas seria o verde vazio).
No fim, `mise ls --current` para o log mostrar as versões efetivas do job.

**Por que a comparação de `realpath` funciona no runner (Critic R1, resolve R2):** o mise-action
v5 adiciona o dir de **shims** ao PATH cedo (`setEnvVars`, `add_shims_to_path: true`) e só no fim
(`exportMiseEnv` → `exportMisePath`, `export_path: true`) prepende os diretórios de
**instalação** que o `mise env` calcula. Como `core.addPath` prepende, os dirs de instalação
ficam **à frente** dos shims, e `command -v go` aponta para `installs/go/1.26.6/bin/go` — o mesmo
que `mise which go`. Se em alguma versão futura do action o shim vencer, `realpath(shim)` é o
binário do `mise`, a comparação diverge e o step fica **vermelho** (falso-negativo ruidoso, nunca
falso-verde). `GITHUB_PATH` escrito por um step de composite vale para os steps seguintes da
própria composite e do job (comportamento documentado do runner).

### D5 — Guarda do Dockerfile: `scripts/check-dockerfile-go.mjs`

**Linguagem:** Node sem dependências, como `scripts/e2e-ci.mjs` e `no-planilhas.mjs` (AD-073:
roda igual em Linux e Windows nativo; nada de bash).

**Estrutura:** funções puras exportadas (`lerGoDoMise(texto)`, `lerGoDoDockerfile(texto)`,
`compararMajorMinor(a, b)`) + um `main` que só roda quando o arquivo é executado direto
(comparar `import.meta.url` com `pathToFileURL(process.argv[1]).href`, não strings de path cru
— no Windows nativo, AD-073, os separadores e a letra de drive divergem; Critic R1-N1). A raiz
do repo é resolvida a partir de `import.meta.url` (não do cwd); `--raiz <dir>` sobrescreve, para
os testes de CLI.

**Leitura do `mise.toml`** (parser de linha, sem dependência de TOML): só dentro da seção
`[tools]` (até o próximo cabeçalho `[`), a chave **exatamente** `go` (com ou sem aspas) — a
chave `"go:golang.org/x/vuln/cmd/govulncheck"` **não** pode casar. Valor tem de casar
`^\d+\.\d+(\.\d+)?$`. Ausente, `latest`, `prefix:`, `ref:` ou qualquer outra coisa → **falha**
("não consegui ler a versão de Go do mise.toml").

**Leitura do `Dockerfile`:** todo `FROM` (aceitando `--platform=…` antes da imagem) cuja imagem
seja `golang`. A instrução casa **sem distinção de caixa** (`FROM`/`from`/`From` — o Docker aceita
as três; um `from golang:1.27-alpine` num segundo estágio, se ignorado por regex só-maiúscula,
passaria verde. Critic R1-W3). Exigências, todas fail-closed:

- pelo menos um `FROM golang…`; zero → falha;
- cada um casa `golang:(\d+)\.(\d+)(\.\d+)?-alpine` **ancorado no fim da tag**: depois de
  `-alpine` só pode vir `@sha256:…`, espaço + `AS nome`, ou fim de linha. Sem a âncora o regex
  aceitaria `golang:1.26-alpine3.20` ou `-alpinefoo` por casamento parcial, contrariando a
  decisão da dona de aceitar só `-alpine` literal (Critic R1-W2, decisão herdada R9). Qualquer outro formato — `${ARG}`, `latest`, `alpine` sem versão, digest sem tag,
  variante diferente de `-alpine` como `-bookworm` — → falha "formato do FROM não reconhecido;
  ajuste o Dockerfile ou estenda o guarda em scripts/check-dockerfile-go.mjs". Isso honra o
  edge case do Analyst literalmente (`-bookworm` falha); estender o padrão quando a imagem
  mudar de base é decisão consciente, não silenciosa. **Decidido pela dona em 2026-10-09
  (R9 fechado):** só `-alpine`; falha sempre que não conseguir ler a versão;
- havendo mais de um `FROM golang`, todos têm de concordar entre si e com o `mise.toml`.

**Comparação:** só MAJOR.MINOR, simétrica (Analyst Q11). Patch diferente ou ausente no
Dockerfile → passa.

**Saída** (pt-BR): sucesso imprime uma linha com os dois valores
(`ok: mise.toml go 1.26.6 ~ Dockerfile golang:1.26-alpine (1.26)`). Divergência imprime os dois
valores e o que fazer: "bumpe `backend/Dockerfile` (FROM) **ou** `mise.toml` para o mesmo
MAJOR.MINOR — o guarda não presume qual dos dois está certo". Exit `0` sucesso, `1` qualquer
falha (divergência ou leitura impossível). Não é hook do Claude, então a convenção de exit 2 dos
`.claude/hooks/*.mjs` não se aplica.

**Onde roda** (Analyst §Regras: "rodar onde protege", sem 6º status check):

- `preview.yaml` → job **`Backend`**, step logo após a composite: feedback no PR.
- `deploy.yaml` → job **`Validate`**, step logo após a composite (portanto depois da varredura
  de segredos e antes de qualquer `go`). `Deploy` tem `needs: [validate, e2e]`, então o
  `docker build` nunca roda com drift — inclusive em push direto em `test`/`main` (callers
  `test.yaml`/`prod.yaml`).

Ambos usam o `node` do mise (pedido na matriz de D2), não o do runner.

**Recipe `just check-go-docker`** (`node scripts/check-dockerfile-go.mjs`): para quem faz o bump
conferir local antes do push. Não entra no lefthook (fora de escopo; o CI já cobre o caminho).

### D6 — Testes do guarda: `node:test`, sem dependência

`scripts/check-dockerfile-go.test.mjs` com o runner nativo do Node (`node --test`). Não há harness
de teste para `scripts/` hoje; `node:test` é o caminho sem dependência nova e sem `package.json`
na raiz. Roda:

- localmente via `just check-go-docker` (que roda teste + guarda) e
- no CI, no **mesmo step** do guarda no job `Backend` (PR): `node --test … && node …`. No
  `Validate` do deploy roda só o guarda — o teste já passou no PR e o caminho de deploy precisa
  da proteção, não da regressão do próprio script.

Casos mínimos (cada um uma asserção nomeada): igual MAJOR.MINOR com patch diferente → ok;
Dockerfile sem patch → ok; mise 1.27 × Docker 1.26 → falha; Docker 1.27 × mise 1.26 → falha
(simetria); chave `go` ausente → falha; `go = "latest"` → falha; a chave
`"go:golang.org/x/vuln/…"` sozinha **não** satisfaz `go` → falha; `go` fora de `[tools]` não conta;
`FROM golang:${GO_VERSION}-alpine` → falha; `golang:1.26-bookworm` → falha;
`golang@sha256:…` → falha; zero `FROM golang` → falha; `--platform=… golang:1.26-alpine AS b` → ok;
dois `FROM golang` divergentes entre si → falha; CLI com `--raiz` num diretório temporário → exit
code 0 e 1 nos dois casos; e o repo real (`--raiz` default) → exit 0. **Acrescidos no Critic R1
(W2/W3):** `golang:1.26-alpine3.20` → falha (âncora); `golang:1.26-alpine@sha256:<hex>` → ok;
segundo estágio `from golang:1.27-alpine` em minúsculas, com o primeiro em 1.26 → falha
(caixa); a mensagem de divergência contém os dois valores (asserção sobre o texto, não só o
exit code — Analyst §Comportamento: "dizendo qual é cada valor e qual arquivo ajustar").

### O que não muda (verificável no diff)

gitleaks (`curl` + sha256) nos dois workflows; job `Secrets` inteiro; `backend/Dockerfile`;
`backend/go.mod`; nomes de job, `needs:`, `if:`, `timeout-minutes`, `concurrency`; `secrets:`,
`vars:`, `environment:`, `permissions:`; `EVINHA_REQUIRE_EMULATOR`, `-p 1`, `emulators:exec`;
`npx playwright install --with-deps chromium`; `ubuntu-latest`; `prod.yaml`, `test.yaml`;
`mise.toml` (nenhuma versão muda).

## Contrato de API

Sem mudança. Nenhuma rota, handler, service ou papel é tocado (Analyst Q7).

## Modelo de dados Firestore

Sem mudança no schema. `firestore.rules` e `firestore.indexes.json` intocados — o deploy de
rules/indexes continua idêntico, só muda de onde vem o `firebase` que o executa.

## Smoke end-to-end (Playwright)

**Aplica?** Não — config de CI pura, sem superfície de browser nem comportamento observável no
app.

Sem smoke e2e — não toca fluxo de browser. (Os jobs `E2E` existentes continuam rodando a suíte
inteira; eles são **objeto** desta mudança, não um teste novo dela: um run verde com a contagem
de testes esperada no log é parte da evidência de D4.)

## Arquivos a criar

| Arquivo | Propósito |
|---|---|
| `.github/actions/mise-toolchain/action.yml` | Composite (D1–D4): inputs `tools` (obrigatório), `go-cache`, `npm-cache` (default `'false'`). Steps: `jdx/mise-action@v5` com `install_args: ${{ inputs.tools }}` → cache Go (condicional) → cache npm (condicional) → verificação de PATH (`bash "$GITHUB_ACTION_PATH/verify-path.sh"`, `TOOLS` via `env:`) + `mise ls --current`. Comentário de cabeçalho explica por que composite (contexts preservados) e por que a verificação existe (runner com Go/Node/Java ambiente) |
| `.github/actions/mise-toolchain/verify-path.sh` | Verificação fail-closed de PATH (D4), chamada pela composite; em arquivo próprio para ser lintável e testável localmente (Critic R1-W1) |
| `scripts/check-dockerfile-go.mjs` | Guarda MAJOR.MINOR Dockerfile × `mise.toml` (D5) |
| `scripts/check-dockerfile-go.test.mjs` | Testes `node:test` do guarda (D6) |

## Arquivos a modificar

| Arquivo | Mudança |
|---|---|
| `.github/workflows/preview.yaml` | Nos 7 jobs da matriz D2: remove `setup-go`/`setup-node`/`setup-java` e os `npm install -g firebase-tools@15.10.0` (no `preview`/`cleanup` a linha sai de dentro do `run:` multi-linha, que fica só com o comando `firebase`); insere o step da composite na posição do primeiro `setup-*` removido (ou logo após o `checkout` onde não havia). Job `Backend`: + step "Dockerfile × mise.toml (Go MAJOR.MINOR)" com teste + guarda (D5/D6), logo após a composite. Comentários "Firestore emulator exige JDK 17+" migram para junto do `tools` que contém `java`. Job `Secrets`: zero diff |
| `.github/workflows/deploy.yaml` | Idem nos 3 jobs. `Validate`: composite **depois** do `Scan tree for secrets`, seguida do step do guarda (só guarda, sem teste). `Deploy`: composite logo após o `checkout`; some o `setup-node` do meio e o `npm install -g` do step de rules. gitleaks intocado |
| `justfile` | + recipe `check-go-docker` (seção "Backend checks"): duas linhas, `node --test scripts/check-dockerfile-go.test.mjs` e `node scripts/check-dockerfile-go.mjs`. Comentário de uma linha |
| `.claude/conventions/tooling.md` §1 | Reescrever os dois blocos ⚠️: (a) **bump minor de Go** = `mise.toml` + `backend/go.mod` + `backend/Dockerfile` (3 arquivos), e esquecer o Dockerfile agora **falha o CI** (guarda D5, `just check-go-docker` para conferir local); (b) **patch de Go** = `mise.toml` + `go.mod`; workflows não flutuam mais, **leem o `mise.toml`** (justificativa nova, conclusão igual — Delta §MODIFICADO); Dockerfile segue flutuando e pegando patch de segurança na imagem; (c) **Node/Java/firebase-tools** = só `mise.toml`; (d) **gitleaks** continua `mise.toml` + 2 workflows (curl+sha256, fora desta mordida); (e) nota: patch de segurança de Go/Node **no CI** agora exige editar o `mise.toml` (Q2); (f) parágrafo curto: o CI lê o `mise.toml` via `.github/actions/mise-toolchain` instalando só o subconjunto do job — ferramenta nova no `mise.toml` não entra no CI até alguém pô-la no `tools` de um job e no mapa de binários da verificação |
| `.claude/conventions/testing.md` §7 (l.171) | Trocar `checkout → setup-go/node/java → firebase-tools → npm ci …` por `checkout → mise-toolchain (go node java npm:firebase-tools) → npm ci …` |
| `specs/STATE.md` | + AD (próximo número livre no momento da Fase 4; hoje seria AD-076) registrando: CI lê `mise.toml` via composite + mise-action v5; perda deliberada do patch flutuante no CI (Q2); Dockerfile mantém tag flutuante, guardado por MAJOR.MINOR (Q10/Q11); `CGO_ENABLED=0` passa a valer no CI (D1); mise binário não pinado (D1). **Onde:** os arquivos desta tabela |

## Dependências entre passos

(Números de passo de tasks.md.)

- Passo 2 (testes) depende do Passo 1 (guarda) — importa as funções exportadas.
- Passo 3 (recipe) depende de 1 e 2.
- Passo 4b (`verify-path.sh`) é chamado pela composite do Passo 4; os dois andam juntos (mesmo
  diretório), mas 4b é testável sozinho.
- Passos 5–6 (preview.yaml) e 7–9 (deploy.yaml) dependem do Passo 4 (composite) e, nos jobs
  `Backend`/`Validate`, do Passo 1 (o step do guarda chama o script).
- Passo 10 (verificação local) depende de 1–9.
- Passos 11–13 (docs/STATE) dependem do desenho final estar implementado (descrevem o que
  existe, não o planejado) — fazer depois do 10.
- Passo 14 (prova em runner) depende de tudo e **não é do Coder** (ver §Riscos R1).

## Paralelização

- **Trilha A** (guarda): 1 → 2 → 3. **Trilha B** (composite): 4 → 4b. A e B são independentes.
- Depois de 4: **preview.yaml (5→6)** e **deploy.yaml (7→8→9)** são independentes entre si.
  Dentro de cada arquivo, sequencial — **lock de arquivo**: 5/6 tocam o mesmo
  `preview.yaml`; 7/8/9 tocam o mesmo `deploy.yaml`.
- 11 (`tooling.md`), 12 (`testing.md`), 13 (`STATE.md`) são arquivos distintos e paralelizáveis.
- Escopo Medium, ~14 passos curtos: um único coder sequencial é o recomendado; a
  paralelização acima é só para o caso de dois agentes (com worktree, conforme CLAUDE.md).

## Riscos e questões em aberto

Para o Critic escrutinar:

- **R1 — Prova de execução real, especialmente do `deploy.yaml`.** Nada aqui é testável fora de
  um runner. `preview.yaml` se prova num PR contra `main` (os 5 checks + `Build`/`Deploy preview
  channel`). `deploy.yaml` **só roda em push para `test`/`main`** — e o Quick Task de 2026-08-16
  já registra que ele foi alterado "às cegas" uma vez. Push e deploy são ações outward-facing
  que nem o Coder nem o Eval decidem sozinhos: o Eval só faz push fora de `test`/`main`.
  **Decidido pela dona em 2026-10-09 (Critic R1, herdado):** depois do PASS da Fase 5, a própria
  dona autoriza e faz o push de `develop` para `test`, que roda o `deploy.yaml` e publica em
  testinha. É **pendência pós-eval**, fora do alcance do Coder e do Avaliador (tasks.md Passo
  14): o PASS da Fase 5 não depende dela, e nenhum dos dois faz push para `test`/`main` nem abre
  PR contra `main`. A prova do `preview.yaml` vem do mesmo jeito, no próximo PR da dona contra
  `main` (precedente: PR #4, Quick Task de 2026-08-16). Até lá, o máximo local é `actionlint` +
  os testes do `verify-path.sh` e do guarda (Passos 4b e 10) — sintaxe, expressões e a lógica
  de falha fechada, não o comportamento num runner.
- **R2 — Precedência de PATH (motivo de D4).** O mise-action v4.2.3+ exporta só os diretórios
  que o mise *prepende* via `GITHUB_PATH`, e o runner traz Go/Node/Java ambiente. Se a
  precedência falhar, D4 transforma isso em vermelho. **Conferido no Critic R1:** ordem de
  `addPath` no mise-action v5 deixa os dirs de instalação à frente dos shims (ver D4, "Por que a
  comparação de `realpath` funciona"); `GITHUB_PATH` de step de composite vale para os steps
  seguintes. Residual: só a execução real confirma.
- **R3 — `java` instalado pelo mise vs `JAVA_HOME`.** O `firebase emulators:exec` acha o Java
  pelo PATH (`java -version`), então D4 cobre. Se alguma ferramenta exigir `JAVA_HOME`, o
  `env: true` do mise-action deveria exportá-lo; não verificado em runner.
- **R4 — Binário do mise não pinado (D1).** Uma release ruim do mise pode quebrar o CI de um dia
  para o outro sem commit nosso. Mitigação: o atraso de 24h do v5. Alternativa rejeitada:
  `version:` na composite (sítio de versão novo, fora do `mise.toml`). **Fechado pela dona em
  2026-10-09: não pinar.** Também não há `sha256:` do binário — mesmo nível de confiança que o
  `npm install -g firebase-tools` de hoje, não o do gitleaks (curl + sha256, que fica como está).
- **R5 — `just = "latest"` no `mise.toml`.** Não é instalado no CI (subconjunto), mas o `mise`
  pode emitir aviso de ferramenta ausente ao calcular o env. Esperado: só aviso. Se virar erro
  ou chamada de rede que falha, é achado de execução.
- **R6 — Cache Go compartilhado entre jobs.** `Backend`, `Validate` e os dois `E2E` gravam a
  mesma chave com conteúdos diferentes (test binaries × só o server); o primeiro a salvar vence.
  É **status quo** — o `setup-go` faz exatamente isso hoje com a chave por `go.sum`.
- **R7 — `CGO_ENABLED=0` no CI (D1).** Mudança observável; convergência com local e imagem.
  Risco só se algum teste depender de cgo (não há `import "C"` nem `-race` no backend).
- **R8 — Primeiro run depois do merge é frio** em todos os jobs (chave nova de cache de
  ferramenta e de Go, que agora inclui `GOVERSION`). Java Temurin é o download maior. Mais lento,
  nunca falha (Analyst §Edge cases).
- **R9 — Guarda estrito em `-alpine`.** Seguindo o edge case do Analyst, `-bookworm` falha. Se a
  base da imagem mudar, alguém estende o regex num commit consciente. **Fechado pela dona em
  2026-10-09:** só `-alpine`, literal ao Analyst; falha sempre que não conseguir ler a versão.
  O Critic R1 ancorou o regex (W2) para o "literal" valer de fato.

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente — scripts Node sem dependência em `scripts/` (AD-073), steps em jobs existentes, sem reusable workflow (git-workflow.md §5)
- [x] Contrato de API definido antes de qualquer código — N/A, sem API
- [x] Mudança de Firestore identificada — nenhuma
- [x] Auth + checagem de role antes de I/O — N/A
- [x] Mutação com audit usa batch/transaction — N/A
- [x] CORS considerado — N/A, sem mudança de origin
- [x] Plano de teste cobre a lógica nova — guarda com `node:test` (D6); composite/workflows por `actionlint` local + run real (R1)
- [x] Smoke e2e decidido explicitamente — "Sem smoke e2e", justificado
- [x] Nenhum passo modifica vários arquivos não relacionados — um arquivo por passo
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend — N/A
- [x] pt-BR nas mensagens do guarda (D5)
- [x] Os 5 contexts de branch protection preservados (composite ≠ reusable; nenhum `name:` de job muda)
- [x] Nenhum sítio de versão novo — chaves de cache derivam de `go env GOVERSION` e hashes de lockfile
