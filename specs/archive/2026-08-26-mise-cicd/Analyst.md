# Analyst: Mise em CI/CD

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Medium

O `mise.toml` da raiz já é a fonte da verdade declarada do projeto para runtimes e CLIs de
infra ([tooling.md](../../.claude/conventions/tooling.md) §1, AD-010). O CI **não o lê**: os
dois workflows redeclaram as mesmas versões à mão, e o `backend/Dockerfile` redeclara a do Go
mais uma vez. São **24 sítios** de duplicação. Toda versão existe em sítios independentes que
nada obriga a concordar, e a divergência é silenciosa — só aparece quando um build quebra.
(O "22" citado ao aprovar o escopo inicial saiu de uma contagem minha que perdeu um
`node-version` no job `e2e` do deploy.yaml; com o Dockerfile incluído depois, são 24.)

A mordida trata os 24 sítios por **dois mecanismos diferentes**, e a distinção é o eixo do
escopo:

- **23 sítios são eliminados** (os dos workflows). A versão deixa de existir ali; passa a ser
  lida do `mise.toml`. Não há mais o que divergir.
- **1 sítio é guardado, não eliminado** (o `backend/Dockerfile`). A versão continua escrita
  lá, de propósito — mas passa a existir um check de CI que falha se ela divergir do
  `mise.toml` no nível de MAJOR.MINOR. Continua sendo uma segunda cópia; deixa de ser uma
  segunda cópia *silenciosa*.

Não é uma jornada de usuário: nenhum papel (`gestao`, `almoco`, `atendimento`, `membros`) é
afetado, nenhum comportamento de runtime muda, e **nenhum artefato de produção muda**. Quem é
servido é a **mantenedora do repo**, no ritual de bump de versão: hoje ele exige lembrar de 5
arquivos e é validado por `grep` manual e disciplina. A mordida troca disciplina por
estrutura — nos workflows, removendo a versão; no Dockerfile, pondo um alarme nela.

Sobre a motivação declarada no [ROADMAP](../ROADMAP.md) — o build-breaker de 2026-06-14 —
duas precisões que valem ficar registradas:

1. Aquele incidente foi drift do **`backend/Dockerfile`** (Go 1.25 no `FROM` contra `go.mod`
   já em 1.26), não dos workflows (tooling.md §1). Foi divergência de **minor**, e é
   exatamente essa que o guarda passa a pegar — antes do merge, em vez de no deploy. **A
   mordida cobre a causa do incidente citado** (Q9/P1).
2. Ela **não** cura o problema vizinho, maior, descoberto durante a Fase 1: nenhum check de PR
   constrói a imagem. O único `docker build` do repo vive no job `deploy` do `deploy.yaml`,
   que só roda **depois** do merge. Uma quebra do Dockerfile que não seja de versão continua
   invisível até o deploy. Isso é outra mordida (Q9/P2, §Excluído).

## Escopo

**Incluído:**

- `.github/workflows/deploy.yaml` e `.github/workflows/preview.yaml` passam a obter
  **go, node, java e firebase-tools** a partir do `mise.toml`, deixando de declarar versões
  próprias. São os 23 sítios de duplicação **nos workflows** (o 24º, o Dockerfile, vem
  logo abaixo):

  | Ferramenta | deploy.yaml | preview.yaml | Total |
  |---|---|---|---|
  | `go-version` (`actions/setup-go`) | 2 | 2 | 4 |
  | `node-version` (`actions/setup-node`) | 3 | 5 | 8 |
  | `java-version` + `distribution` (`actions/setup-java`) | 2 | 2 | 4 |
  | `firebase-tools@15.10.0` (`npm install -g`) | 3 | 4 | 7 |
  | | | | **23** |

- **`backend/Dockerfile` (24º sítio) — guardado, não eliminado.** O `FROM golang:1.26-alpine`
  **fica exatamente como está**, tag flutuante inclusive. O que entra é um **check de CI** que
  falha quando o MAJOR.MINOR do `FROM` diverge do MAJOR.MINOR declarado no `mise.toml`.
  Decisão da dona de 2026-08-25 (Q10). O arquivo em si não é editado por esta mordida — o
  escopo aqui é o check, não o Dockerfile.
- Os **10 jobs** que consomem alguma dessas ferramentas: `validate`, `e2e`, `deploy`
  (deploy.yaml); `archive-gate`, `backend`, `frontend`, `e2e`, `build`, `preview`, `cleanup`
  (preview.yaml). O 11º job, `secrets` (preview.yaml), só usa gitleaks e fica intocado.
- Preservação do desempenho de CI: as dependências de projeto (módulos Go, pacotes npm)
  continuam sendo reaproveitadas entre runs, como hoje.
- Atualização de [tooling.md](../../.claude/conventions/tooling.md) §1, que é **canônica**
  para o domínio (AD-020) e hoje descreve um ritual de bump que esta mordida torna falso.
- Registro da decisão em [STATE.md](../STATE.md) como AD, incluindo a perda deliberada do
  patch flutuante **no CI** (Q2) e a decisão de **preservá-lo na imagem de produção** via
  guarda em vez de fonte única (Q10).

**Excluído (não-objetivos):**

- **gitleaks.** Continua instalado por `curl` com checksum sha256 pinado nos dois workflows,
  exatamente como está. Decisão da dona (2026-08-25): é gate de segredos deliberado, e a
  verificação de checksum não se troca por conveniência de configuração. O job `secrets` do
  preview.yaml — que não usa nenhuma outra ferramenta — **não é tocado por esta mordida**.
- **Construir a imagem do backend num check de PR (o "P2").** Hoje nenhum check de PR roda
  `docker build`; o único do repo está no job `deploy`, pós-merge. Portanto uma quebra do
  Dockerfile que **não** seja divergência de versão (dependência de sistema faltando, camada
  mal ordenada, `COPY` errado) continua invisível até o deploy. Esta mordida alarma o drift
  de minor (P1) mas **não** fecha isso. É mordida própria, de outra natureza — profundidade
  de teste, não fonte única de configuração —, e por isso fica fora.
- **Eliminar a duplicação da versão de Go no `Dockerfile`.** Considerada e **descartada**
  (Q10): exigiria injetar a versão de fora no build, o que congelaria o patch do binário de
  produção. A versão continua escrita em dois lugares por decisão — o que a mordida entrega
  ali é detecção, não unificação.
- **Guardar o *patch* do `Dockerfile`.** O guarda compara só MAJOR.MINOR. A tag continua
  flutuante de propósito, então divergir no patch é o comportamento desejado, não um defeito.
- **`backend/go.mod`.** A diretiva `go` é contrato do módulo, não configuração de CI. Não
  pode ser derivada do `mise.toml`: é ela que declara com qual versão da linguagem o módulo
  se compromete, e é lida por quem consome o módulo fora deste repo. Continua a ser bumpada
  à mão junto com o `mise.toml`, como hoje.
- **Estrutura dos workflows.** Nenhum job criado, removido, renomeado, fundido ou movido para
  workflow reusable. A topologia de jobs e `needs` fica idêntica.
- **Cobertura de cache nova.** O cache de browsers do Playwright (`~/.cache/ms-playwright`)
  hoje não existe e continua não existindo — não é regressão, é status quo.
- **Runners self-hosted.** `ubuntu-latest` permanece (AD-016, permanente).
- **`just` no CI.** O CI continua chamando `go`/`npm` direto; o justfile segue sendo
  conveniência de dev local (AD-022).
- **Bump de qualquer versão.** Esta mordida muda *de onde* as versões são lidas, não *quais*
  são: Go 1.26.6, Node 24.13.1, Java Temurin 21, firebase-tools 15.10.0.
- **Qualquer mudança no artefato de produção.** A imagem do Cloud Run continua sendo
  construída exatamente como hoje, a partir de `golang:1.26-alpine`, e continua recebendo
  patch de segurança do Go a cada rebuild. Foi o que decidiu a Q10 a favor do guarda.

## Comportamento

- Quando um job de CI precisa de Go, Node, Java ou firebase-tools, o sistema deve obtê-los
  nas versões declaradas no `mise.toml`, sem que o workflow repita a versão.
- Quando alguém bumpa Go, Node, Java ou firebase-tools no `mise.toml`, o CI deve passar a
  usar a versão nova no run seguinte, sem que nenhum outro arquivo do repositório precise ser
  editado para isso.
- Quando o MAJOR.MINOR da versão de Go do `backend/Dockerfile` diverge do MAJOR.MINOR
  declarado no `mise.toml`, o CI deve falhar, dizendo qual é cada valor e qual arquivo
  ajustar.
- Quando os dois concordam no MAJOR.MINOR mas diferem no patch — ou quando o `Dockerfile` nem
  declara patch, que é o caso hoje —, o CI deve passar. A tag da imagem é flutuante por
  decisão; divergência de patch é o comportamento pretendido.
- Quando a divergência existe, ela deve ser detectada **antes** de a imagem ser construída —
  nunca depois, quando a falha já custou um deploy.
- Quando o formato do `FROM` do `Dockerfile` muda a ponto de a versão não poder mais ser
  extraída, o CI deve falhar dizendo que não conseguiu ler a versão — nunca passar em
  silêncio por não ter achado o que comparar.
- Quando um job precisa apenas de um subconjunto das ferramentas, o sistema deve provisionar
  apenas o que aquele job usa — instalar a toolchain inteira num job que só roda um script
  Node é custo sem contrapartida.
- Quando um job instala dependências de projeto (`npm ci`, `go test`, `go build`), o sistema
  deve reaproveitar as dependências já baixadas em runs anteriores, num nível de eficácia
  equivalente ao de hoje.
- Quando o cache de ferramentas está frio (primeiro run após um bump do `mise.toml`), o
  sistema deve baixar e instalar as ferramentas e prosseguir normalmente — mais lento, nunca
  com falha.
- Quando o `mise.toml` declara uma ferramenta que o CI não usa, o sistema não deve obrigar
  nenhum job a instalá-la.
- Quando as versões instaladas divergirem do esperado, a falha deve ser visível no log do job
  que instalou — não deve haver caminho em que um job siga verde tendo instalado a versão
  errada ou nenhuma.

## Regras e restrições

- **Os 5 nomes de check são contrato externo.** `Archive gate`, `Secrets`, `Backend`,
  `Frontend`, `E2E` são os `contexts` de required status check registrados em
  [BRANCH_PROTECTION.md](../../.claude/procedures/BRANCH_PROTECTION.md). Renomear qualquer
  job quebra a branch protection de `main` silenciosamente (a regra passa a exigir um check
  que nunca reporta). Os nomes não mudam.
- **Os jobs de `preview.yaml` ficam inline.** Extraí-los para workflow reusable faz o GitHub
  renomear o context para `caller / job` e quebra a branch protection pelo mesmo mecanismo
  ([git-workflow.md](../../.claude/conventions/git-workflow.md) §5). Qualquer fatoração de
  passos repetidos tem de preservar os contexts.
- **Nenhum segredo novo, nenhuma permissão nova.** A mordida não toca em `secrets:`,
  `vars:`, `environment:`, `permissions:` nem no auth único de deploy (AD-025).
- **A ordem dos gates não muda.** No `validate` do deploy.yaml, a varredura de segredos
  continua sendo o primeiro passo depois do checkout: se algo vazou, o deploy morre antes de
  qualquer build.
- **`EVINHA_REQUIRE_EMULATOR=1` e `-p 1` permanecem** nos passos de teste com emulador. Sem o
  primeiro, ~41% da suíte dá `t.Skip` e o job passa verde vazio; sem o segundo, os pacotes
  limpam as coleções uns dos outros ([testing.md](../../.claude/conventions/testing.md)).
- **Java é pré-requisito duro do emulador de Firestore** (JDK 17+, AD-010). Todo job que roda
  `firebase emulators:exec` precisa de Java disponível; a ausência só se manifesta ao subir o
  Firestore, não o Auth.
- **firebase-tools precisa existir antes de `npm ci`** — é a razão de ele viver no
  `mise.toml` e não no `package.json` (tooling.md §1). Jobs que hoje o instalam sem ter
  `setup-node` (`preview`, `cleanup`, e o passo de rules/indexes do `deploy`) dependem hoje
  do Node ambiente do runner; essa dependência implícita não pode virar quebra.
- **`ubuntu-latest` apenas** (AD-016, permanente).
- **`mise.toml` continua sendo a fonte única** — a mordida não pode introduzir um terceiro
  sítio de versão (ex.: uma versão de ferramenta escrita no workflow "só para o cache").
- **O `backend/Dockerfile` não é editado por esta mordida.** Tag flutuante
  `golang:1.26-alpine`, estrutura multi-stage e estágio final
  `gcr.io/distroless/static:nonroot` ficam como estão. O entregável ali é o check, não uma
  mudança no arquivo.
- **O guarda compara MAJOR.MINOR, nunca patch.** Comparar patch faria o check falhar sempre
  (o `Dockerfile` não declara patch) ou forçaria pinar patch na imagem — que é justamente o
  que a Q10 rejeitou. Um guarda que obrigue a pinar patch é a opção A por outro caminho.
- **O guarda falha fechada.** Não achar o `FROM`, não conseguir extrair a versão, ou o
  `mise.toml` não declarar `go` são todos motivos de **falha**, não de passagem silenciosa. É
  o mesmo failure mode do `gofmt` ausente (incidente 2026-08-15): um check que não consegue
  verificar tem de gritar, não passar verde.
- **O guarda tem de rodar onde protege.** Precisa estar no caminho que leva à construção da
  imagem — o job `deploy` do `deploy.yaml` — e não só no PR, senão um push direto em `test`
  fura o gate. Cobrir o PR (feedback cedo) **e** o caminho de deploy (proteção real) é
  requisito; em quais jobs exatamente é decisão da Fase 2.
- **O guarda não pode virar um 6º status check** sem atualizar
  [BRANCH_PROTECTION.md](../../.claude/procedures/BRANCH_PROTECTION.md) e reprovisionar os
  `contexts`. Embutir num job existente evita isso inteiramente.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Cache de ferramentas frio (1º run após bump do `mise.toml`) | Run mais lento, verde. Nunca falha por cache ausente. |
| Job que só precisa de Node (`archive-gate`, `frontend`, `build`) | Provisiona só Node. Não paga o download do JDK nem do Go. |
| `mise.toml` declara `lefthook` e `govulncheck`, que o CI nunca usa | Nenhum job é obrigado a instalá-los. |
| Jobs `preview` e `cleanup` (hoje sem `setup-node`, usam o Node ambiente do runner) | Continuam obtendo firebase-tools funcional. A dependência implícita do Node do runner não pode virar falha. |
| Passo "Deploy Firestore rules and indexes" do job `deploy` (roda **antes** do `setup-node` do mesmo job) | Ordem preservada: o provisionamento tem de estar disponível no ponto em que a ferramenta é usada. |
| firebase-tools é instalado pelo backend `npm:` do mise, que depende de Node | A ordem de instalação é resolvida pelo próprio mise; se falhar, falha ruidosa no log do job. |
| Versão pinada no `mise.toml` sumiu do upstream | Job falha no passo de instalação, com log. Mesma classe de falha de hoje — não é regressão. |
| Bump de patch do Go no `mise.toml` (ex. 1.26.6 → 1.26.7) | CI usa 1.26.7 no run seguinte. `Dockerfile` fica em `golang:1.26-alpine` e **não precisa ser tocado**; o guarda passa, porque MAJOR.MINOR continua batendo. |
| Bump de **minor** do Go (ex. 1.26 → 1.27) | Exige editar `mise.toml` + `backend/go.mod` + `backend/Dockerfile`. O ritual cai de 5 arquivos para **3** — e esquecer o `Dockerfile`, que foi o incidente de 2026-06-14, agora falha o CI antes do merge em vez de quebrar o deploy. |
| Patch de segurança do Go sai upstream, ninguém edita o `mise.toml` | CI **não** o adota sozinho (Q2). **A imagem de produção adota**, como hoje — a tag flutuante foi preservada exatamente para isso (Q10). |
| `mise.toml` em 1.27 e `Dockerfile` ainda em `golang:1.26-alpine` | Guarda falha, apontando os dois valores e o arquivo a corrigir. É o caso central da mordida. |
| `Dockerfile` em 1.27 e `mise.toml` ainda em 1.26 (drift na direção oposta) | Guarda falha igual. A comparação é simétrica; não presume quem está certo. |
| `FROM` reescrito num formato que o guarda não sabe ler (multi-stage novo, tag `-bookworm`, digest `@sha256:`) | Guarda **falha**, dizendo que não conseguiu extrair a versão. Nunca passa verde por não ter achado o que comparar. |
| Push direto em `test` (sem PR) com o `Dockerfile` divergente | Tem de ser barrado antes do `docker build`. Guarda só no check de PR deixaria esse caminho aberto (§Regras). |
| Quebra do Dockerfile que não seja de versão (dep de sistema, `COPY`, ordem de camada) | **Continua invisível até o deploy.** Nenhum check de PR constrói a imagem. Fora de escopo (P2). |
| Divergência de minor entre `mise.toml` e `backend/go.mod` | Fora do escopo do guarda, que compara `Dockerfile` × `mise.toml`. Continua coberta só por disciplina — e pelo `go build`, que falha se o toolchain for velho demais para a diretiva `go`. |
| Job `secrets` do preview.yaml (só gitleaks) | Não é tocado por esta mordida. |
| Um job passa verde sem ter instalado ferramenta nenhuma | Inaceitável. É o mesmo failure mode do `gofmt` ausente (incidente 2026-08-15) e da ausência de `EVINHA_REQUIRE_EMULATOR`: verde vazio. A instalação tem de falhar fechada. |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| **Q1.** Migrar só `go`/`node` (letra do ROADMAP) ou toda a superfície de duplicação? | **Toda a superfície dos workflows**: go, node, java, firebase-tools — 23 sítios. Decisão da dona, 2026-08-25. Parar em go/node deixaria 11 sítios de drift de pé, incluindo o firebase-tools, que é o mais repetido (7×). Escopo sobe de Small para **Medium**. (O `Dockerfile`, 24º sítio, foi decidido em separado depois — Q10.) |
| **Q2.** O CI hoje usa patch flutuante (`go-version: '1.26'`) e o `mise.toml` pina exato (`1.26.6`). Migrar inverte: CI passa a compilar com o patch exato. Aceita a perda do pickup automático de patch? | **Sim, aceita.** Decisão da dona, 2026-08-25. É o preço da fonte única e torna CI e máquina local idênticos — hoje o CI compila com patch **mais novo** que o local (tooling.md §1). Contrapartida registrada: patch de segurança passa a exigir edição do `mise.toml`. |
| **Q3.** Migrar de fato, ou só adicionar um guarda de drift que falha o CI quando workflow e `mise.toml` divergem (mais barato, e alcançaria o Dockerfile)? | **Migrar de fato.** Decisão da dona, 2026-08-25. O guarda manteria a versão escrita em dois lugares, só que com alarme; a migração elimina o segundo lugar. **Vale só para os workflows** — o `Dockerfile` acabou ficando com o guarda (Q10), e não é incoerência: nos workflows a migração é possível e sem custo, então eliminar ganha; no `Dockerfile` eliminar exigiria congelar o patch do binário de produção, e aí o alarme sai mais barato que a fonte única. |
| **Q4.** gitleaks entra? Hoje é `curl` + checksum sha256 pinado, escolha deliberada (a gitleaks-action exige chave de licença, e `jassg-to` é org). | **Fica fora.** Decisão da dona, 2026-08-25: é gate de segredos, não se troca a verificação de checksum por conveniência de configuração. Permanece duplicado entre `mise.toml` e os 2 workflows, com o ritual de bump-nos-três que os comentários dos workflows já documentam. |
| **Q5.** O ROADMAP diz que o cache do mise-action "exige configurar explicitamente" — isso é verdade? | **Não, está desatualizado.** O `jdx/mise-action` está no **v4** (o ROADMAP cita `@v2`) e `cache: true` é o **default**: o download das ferramentas já vem cacheado sem configuração. O trade-off real é outro (Q6). Corrigir a nota do ROADMAP faz parte da mordida. |
| **Q6.** Então qual é o risco real de desempenho? | Os caches de **dependência**, que hoje vêm de brinde: `setup-go` cacheia o module cache + build cache do Go (chaveado por `backend/go.sum`) e `setup-node` cacheia o `~/.npm` (chaveado por `package-lock.json`). O mise-action cacheia **ferramentas**, nunca dependências. Requisito explícito em §Comportamento: a eficácia de reaproveitamento tem de ficar equivalente à de hoje. *Como* garantir isso é Fase 2. |
| **Q7.** Qual papel de usuário é afetado? | **Nenhum.** Mudança de infraestrutura de CI; nenhum comportamento de runtime, endpoint, coleção Firestore, `firestore.rules` ou tela muda. Sem impacto em `roles`, sem audit, sem CORS. |
| **Q8.** Mobile ou desktop? | **Não se aplica** — não há superfície de UI. Nenhuma tela é criada ou alterada. |
| **Q9.** A mordida cura o incidente de 2026-06-14 que o ROADMAP cita como justificativa? | **Cobre a causa, no nível em que ela ocorreu — por detecção, não por eliminação.** Em três partes. **P1 (drift de versão no Dockerfile):** o incidente foi divergência de **minor** (1.25 × 1.26), e é isso que o guarda passa a pegar, antes do merge em vez de no deploy. A versão continua escrita em dois lugares — a mordida não elimina a duplicação ali, alarma. **Patch:** continua podendo divergir, **por design** — a tag da imagem é flutuante de propósito (Q10). **P2 (a imagem nunca é exercitada antes do merge):** descoberto na Fase 1 e **não coberto**. O único `docker build` do repo está no job `deploy`, pós-merge; `preview.yaml` não tem nenhum. Qualquer quebra do Dockerfile que não seja de versão segue chegando ao deploy sem aviso. Registrado para não gerar falsa sensação de cobertura. |
| **Q10.** O `backend/Dockerfile` entra, e por qual mecanismo? | **Entra, pela opção B: guarda de CI.** Um check compara o MAJOR.MINOR do `FROM golang:X.Y-alpine` com o do `mise.toml` e falha se divergirem. O arquivo não é editado. **A decisão passou por A antes de pousar em B** e o percurso fica registrado de propósito: em 2026-08-25 a dona escolheu primeiro a **opção A** (`ARG GO_VERSION` alimentado do `mise.toml` — fonte única de verdade também na imagem), e depois voltou atrás ao repesar o custo. O que virou o voto: A congelaria o patch de Go do **binário de produção**, que hoje recebe patch de segurança de graça a cada rebuild pela tag flutuante; passaria a depender de alguém lembrar de editar o `mise.toml`. Frescura de patch de segurança em produção pesou mais que a elegância de eliminar a duplicação. B mantém a duplicação, mas ela deixa de ser silenciosa — e preserva o comportamento de produção intacto. Também descartadas: construir a imagem num check de PR (resolve P2, não P1 — virou candidata a mordida própria) e manter o Dockerfile inteiramente fora. |
| **Q11.** Por que o guarda compara só MAJOR.MINOR e não a versão inteira? | Porque a tag do `Dockerfile` é **flutuante por decisão** (`golang:1.26-alpine`, sem patch). Comparar patch teria dois desfechos, ambos ruins: falhar sempre (não há patch no `Dockerfile` para comparar), ou obrigar a pinar patch na imagem — que é exatamente o efeito da opção A que a Q10 rejeitou. Um guarda de patch seria a opção A entrando pela janela. Divergência de patch entre `mise.toml` e imagem é o comportamento pretendido, não um defeito tolerado. |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica — mantenedora do repo; ausência de papel de runtime declarada explicitamente (Q7)
- [x] Fronteiras de escopo explícitas — 24 sítios dentro, por **dois** mecanismos: 23 eliminados (workflows) + 1 guardado (Dockerfile); gitleaks, `go.mod`, topologia de jobs e o P2 fora
- [x] Todas as ambiguidades resolvidas — Q1..Q11, nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo — nenhuma menção a `uses:`, inputs de action, forma do script de guarda ou estratégia de cache na seção Comportamento
- [x] Edge cases identificados — 18, incluindo drift nas duas direções, `FROM` ilegível, push direto em `test` e o residual P2
- [x] Não-objetivos previnem scope creep — gitleaks, `go.mod`, o P2, a eliminação da duplicação no Dockerfile e o guarda de patch explicitamente barrados, com a razão de cada um
- [x] Decisão mobile vs desktop registrada — não se aplica (Q8)
