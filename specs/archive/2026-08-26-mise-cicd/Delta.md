# Delta: Mise em CI/CD

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.

Brownfield: altera dois workflows de CI já em produção (`deploy.yaml`, `preview.yaml`) e uma
convenção canônica (`tooling.md` §1). **Nenhuma mudança de comportamento de runtime da
aplicação e nenhuma mudança no artefato de produção** — o `backend/Dockerfile` não é editado;
ganha um check que o vigia.

## ADICIONADO

- **`mise.toml` passa a ser lido pelo CI.** Hoje ele governa apenas a máquina local; nenhum
  workflow o consulta. Depois desta mordida, é ele que determina as versões de Go, Node,
  Java e firebase-tools usadas nos runners.
- **Check de CI que compara o `backend/Dockerfile` com o `mise.toml`.** Não existe hoje —
  nenhum check olha para o `Dockerfile`. Passa a falhar quando o MAJOR.MINOR do
  `FROM golang:X.Y-alpine` diverge do MAJOR.MINOR de `go` no `mise.toml`. Compara só
  MAJOR.MINOR: a tag da imagem é flutuante por decisão, então patch diverge de propósito
  (Analyst Q11).
- **Requisito explícito de provisionamento seletivo por job.** Não existe hoje: cada job
  declara individualmente as ferramentas que quer. Passa a existir a exigência de que um job
  não pague pelo download de ferramentas que não usa (§Comportamento, §Edge cases).
- **Requisito explícito de preservação do cache de dependências.** Hoje isso é implícito e
  gratuito (vem de brinde no `setup-go`/`setup-node`). Ao remover essas actions, o requisito
  precisa ser declarado para não se perder por omissão.

## MODIFICADO

- **Fonte da versão de Go no CI:** `go-version: '1.26'` escrito em 4 lugares nos workflows →
  lido do `mise.toml`.
- **Fonte da versão de Node no CI:** `node-version: '24'` escrito em 8 lugares →
  lido do `mise.toml`.
- **Fonte da versão de Java no CI:** `distribution: temurin` + `java-version: '21'` escritos
  em 4 lugares → lido do `mise.toml`.
- **Fonte da versão de firebase-tools no CI:** `npm install -g firebase-tools@15.10.0`
  escrito em 7 lugares → lido do `mise.toml`.
- **Resolução de patch de Go e Node no CI:** patch **flutuante** (o `'1.26'`/`'24'` dos
  workflows resolve para o patch mais novo disponível no runner) → patch **exato** do
  `mise.toml` (`1.26.6` / `24.13.1`). Consequência aceita (Analyst Q2): CI e máquina local
  passam a compilar com o mesmo patch — hoje o CI usa um mais novo que o local — e patch de
  segurança deixa de ser adotado sozinho.
- **Ritual de bump de _minor_ do Go** (tooling.md §1): de **5 arquivos**
  (`mise.toml`, `backend/go.mod`, `deploy.yaml`, `preview.yaml`, `backend/Dockerfile`) para
  **3** (`mise.toml`, `backend/go.mod`, `backend/Dockerfile`) — e o 3º deixa de depender de
  memória: esquecê-lo passa a falhar o CI antes do merge, em vez de quebrar o deploy. Para
  Node: de **3** (`mise.toml` + os 2 workflows) para **1** (`mise.toml`).
- **Ritual de bump de _patch_ do Go** (tooling.md §1): continua **2 arquivos**
  (`mise.toml`, `backend/go.mod`), mas **por outra razão** nos workflows. Hoje eles se
  atualizam sozinhos porque usam tag flutuante; depois, porque leem o `mise.toml`. O
  `Dockerfile` continua se atualizando sozinho pela tag flutuante, como hoje.
- **Distinção patch vs. minor no ritual de bump** (tooling.md §1): a nota atual — "num bump
  de *patch* só 2 arquivos mudam, porque Dockerfile e workflows usam tag flutuante e
  resolvem sozinhos" — continua **verdadeira na conclusão, errada na justificativa** para os
  workflows, que deixam de flutuar e passam a ler o `mise.toml`. Reescrever a justificativa,
  não apagar a nota. Para o `Dockerfile` ela segue correta como está.
- **Verificação do `backend/Dockerfile`:** nenhuma → check de CI comparando MAJOR.MINOR com o
  `mise.toml`. O arquivo em si não muda.
- **Nota do ROADMAP sobre o trade-off de cache:** a afirmação "o mise-action suporta cache via
  `actions/cache`, mas exige configurar explicitamente" está desatualizada — o action está no
  v4 (não v2) e `cache: true` é o default. Corrigir ao fechar a mordida.

## REMOVIDO

- **`actions/setup-go@v7`** dos workflows (4 usos) — junto com o cache de módulos/build do Go
  que ele fornecia implicitamente via `cache-dependency-path: backend/go.sum`. O cache em si
  **não** é um requisito removido: continua exigido (§ADICIONADO), só deixa de vir desta
  fonte.
- **`actions/setup-node@v7`** dos workflows (8 usos) — junto com o `cache: 'npm'` +
  `cache-dependency-path: frontend/package-lock.json` de 6 deles (3 em cada workflow). Mesma
  ressalva do Go.
- **`actions/setup-java@v5`** dos workflows (4 usos).
- **Os passos `npm install -g firebase-tools@15.10.0`** (7 usos).
- **A duplicação de versão como classe de bug nos workflows.** Deixa de ser possível um
  workflow discordar do `mise.toml` sobre Go, Node, Java ou firebase-tools — não há mais onde
  escrever a versão divergente.
- **O silêncio do drift de minor no `Dockerfile`.** A duplicação em si **não** é removida (a
  versão continua escrita lá, ver §NÃO MUDA); o que é removido é a possibilidade de ela
  divergir sem ninguém ver. É a classe de bug do incidente de 2026-06-14.

## NÃO MUDA (fronteiras que o Critic/Coder deve verificar como intocadas)

Listado explicitamente porque são as vizinhanças mais tentadoras de "já que estamos aqui":

- Instalação do gitleaks por `curl` + checksum sha256, nos dois workflows. Continua idêntica.
- Job `secrets` do `preview.yaml` — não é tocado por esta mordida.
- `backend/go.mod` (`go 1.26.6`) — contrato do módulo, bumpado à mão como hoje.
- **`backend/Dockerfile` inteiro** — `FROM golang:1.26-alpine` (tag flutuante preservada de
  propósito), estrutura multi-stage e estágio final `gcr.io/distroless/static:nonroot`. O
  arquivo não é editado; só passa a ser verificado.
- **O artefato de produção.** A imagem do Cloud Run continua sendo construída do mesmo jeito e
  continua recebendo patch de segurança do Go a cada rebuild. Foi a razão de a Q10 escolher o
  guarda em vez da fonte única.
- O `docker build` do job `deploy` — segue sem argumentos novos.
- **A ausência de `docker build` em qualquer check de PR.** Continua não havendo — é o P2,
  explicitamente fora de escopo. Não adicionar "de brinde".
- Os 5 nomes de check (`Archive gate`, `Secrets`, `Backend`, `Frontend`, `E2E`), a topologia
  de jobs e as relações `needs:`.
- `secrets:`, `vars:`, `environment:`, `permissions:`; auth único de deploy (AD-025).
- `EVINHA_REQUIRE_EMULATOR: '1'`, `-p 1`, `firebase emulators:exec --project test-evinha`.
- `npx playwright install --with-deps chromium` e a ausência de cache de browsers.
- `ubuntu-latest` (AD-016).
- Versões efetivas: Go 1.26.6, Node 24.13.1, Java Temurin 21, firebase-tools 15.10.0.
