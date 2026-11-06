# Architect: Importação de dados reais 2026

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em `tasks.md`.
> **Sem pendências.** Duas decisões da dona chegaram durante esta fase (2026-09-04) e estão
> incorporadas: guardas de data viram **configuração explícita** (§D4) e **produção passa a ser
> destino legítimo** (§D3), esta última revertendo escopo da Fase 1 — registro datado em
> `Analyst.md` §Reversão de escopo.
> **A Fase 3 tem foco obrigatório**: a superfície de escrita em produção (§Riscos, primeiro bloco).

## Achado que precede o design — a quarta guarda de data

> **Status: RESOLVIDO em 2026-09-04, e a resposta foi melhor que as opções que eu ofereci.**
> Perguntado à dona antes de qualquer outra decisão desta fase. Ela não escolheu (A) nem (B):
> pediu _"uma configuração de manipulação de data pra importação do Almoço"_ — isto é, nem
> suspender sempre, nem não suspender, mas **tornar a decisão configurável, explícita e
> registrada**. `BR-ACL-014` entra na tabela de guardas configuráveis junto com as outras três,
> e nenhuma delas é suspensa por default. Desenho em §D4.
>
> A mesma resposta trouxe uma segunda decisão, muito maior, que **reverteu escopo da Fase 1**:
> produção passa a ser destino legítimo do importador. Registro datado em `Analyst.md` §Reversão
> de escopo e em `Delta.md` §MODIFICADO; desenho em §D3.

O `Analyst.md` §Regras declara **fechada** a lista de guardas de data a suspender:
`BR-ALM-EVT-002`, `BR-AF-AGD-004`, `BR-AF-PSS-011` — e diz, literalmente, que qualquer
outra regra que a Fase 2 queira suspender é mudança de escopo que volta para a dona.
A leitura do código encontrou uma quarta, e ela zera 100% das reservas do Almoço:

**`BR-ACL-014`** (`docs/business-rules/controle-de-acesso.md:103`) — voluntário com
`roles.almoco` pode criar/editar/cancelar registro de evento cuja `date` esteja dentro dos
**últimos 90 dias**; anteriores a isso são somente leitura.
No código: `checkEditWindow()` (`backend/internal/almoco/produto_service.go:266`), chamado
em **12 sítios** (contados por grep em 2026-09-04: `reserva_service.go` ×8 — linhas 402, 470,
551, 626, 691, 755, 956, 1159 — `produto_service.go` ×3 — 67, 104, 155 — e `split_service.go`
×1 — 115), entre eles `CreateReserva` (`reserva_service.go:956`), `RegisterPayment`,
`SetCheckin`, `SplitReserva` e os três writes de produto.

Por que morde: hoje é 2026-09-04, então o piso da janela é 2026-06-06. Os cinco eventos são
de 25/01 a 31/05 de 2026 — **todos anteriores ao piso**. `CreateEvento` passa (a `EVT-002`
já está suspensa); toda `CreateReserva` dentro deles devolve `409 evento fora da janela de
edição de 90 dias`. As 278 linhas com nome viram zero reservas, zero pagamentos, zero
check-ins.

Isto vale para **os dois desenhos possíveis** do importador: entrando pelos services, a
regra recusa; escrevendo documento direto, o importador estaria ignorando a regra em
silêncio — que é exatamente o que o `Analyst.md` proibiu sem aprovação.

**Resolução:** `BR-ACL-014` é da **mesma natureza** das outras três — não é invariante de modelo
(nenhum documento fica inconsistente por existir reserva num evento de janeiro), é trava
operacional para ninguém mexer em evento velho por engano. E a janela é **móvel**: mesmo que a
importação rodasse "em dia", o evento de 25/01 já estaria fora dela desde abril — não é acidente
de cronograma, é estrutural para qualquer carga histórica. Entra na tabela do §D4 com as outras
três, **configurável e aplicada por default**.

**A lição que fica, e que o §R2 transformou em passo de `tasks.md`:** a Fase 1 declarou uma lista
"fechada" de três guardas depois de uma leitura cuidadosa das regras de negócio, e o código tinha
quatro. Regra dependente de `time.Now()` não se encontra lendo BR — encontra-se lendo código.
Daí duas consequências no desenho: o passo 5 é um grep exaustivo antes de qualquer edição, e a
`Politica` do §D4 tem **default seguro por ausência**, de modo que uma quinta guarda que apareça
amanhã nasça aplicada em vez de suspensa por acidente.

## Abordagem

Ferramenta de linha de comando em Go, no mesmo módulo do backend, que **entra pela camada de
services existente** — não por escrita direta de documento. Três decisões carregam o desenho
inteiro; tudo o mais decorre delas.

**1. A escrita passa pelos services, não pelo repositório.**
O `Analyst.md` deixou a escolha em aberto ("repositório, service com modo de carga, outra
coisa") e listou a consequência do audit. O que decide não é o audit: é o **objetivo 1 da
feature**. A dona quer ver como o sistema real reage ao dado real — e o número que ela vai
ler ("45 de 185 atendimentos são recusados por `BR-AF-AGD-002`") só significa alguma coisa se
quem recusou foi a **regra de produção**, não uma cópia dela dentro do importador. Um
importador com validação própria produz um relatório sobre as regras do importador. Isso
esvaziaria o exercício sem que ninguém percebesse.

Ganhos que vêm de graça pelo mesmo caminho, e que uma escrita direta teria de reimplementar
(cada reimplementação sendo uma chance de divergir em silêncio):

- **Forma do documento.** `eventoData`/`reservaData`/`agendamentoData`/`MembroData`/`PessoaData`
  continuam sendo a única fonte da verdade. Nenhuma segunda cópia do shape.
- **Contadores derivados.** `CreateReserva` decrementa `meatRemaining`/`veganRemaining` dentro
  da transação. O estado final previsto pelo `Analyst.md` §R4 (fevereiro em **−16**, abril em
  **−3.5**) é literalmente o que esse decremento produz. Escrita direta obrigaria a recalcular
  isso à mão e a acertar por coincidência.
- **Audit atômico (AD-002).** Cada linha importada grava mutação + audit no mesmo
  batch/transaction, porque é o que os services já fazem. Vale a segunda saída que o
  `Analyst.md` §Auditoria previu: **o audit por linha vem de graça e a regra do AD-002
  substitui a de "um registro por execução"** — que continua existindo além dele, em §D7.
- **Motivo da recusa em pt-BR.** Os `*HTTPError.Message` dos services são exatamente o texto
  que a operadora veria na tela. O relatório reusa esse texto como motivo, sem inventar
  vocabulário paralelo.

**2. A suspensão das guardas é configuração digitada, entregue por um token de destino.**
Duas metades, e as duas vêm de pedidos da dona:

- **Configuração, não modo implícito** (pedido dela, 2026-09-04): cada guarda de data é
  configurável por BR, o default é **aplicar** — comportamento idêntico ao de produção — e
  suspender exige nomear a regra. A política efetiva vai para o relatório e para o documento de
  execução, sempre. Detalhe em §D4.
- **Só o caminho de carga pode configurar**: a política só é instalável entregando um
  `carga.Autorizacao`, token de interface **selada** cujos únicos construtores são as funções que
  abrem a conexão, depois de provar o destino. O binário do servidor nunca obtém um — e, mesmo
  que obtivesse, o zero value do `Service` já é "tudo aplicado". Esquecer só endurece.

Segurança de destino e política de guardas ficam **acopladas de propósito**: não existe suspender
regra sem ter provado a que banco se está falando. Detalhe em §D3 e §D4.

**3. Reexecução exige alvo vazio.** Das duas saídas que o `Analyst.md` §Comportamento aceita
("reconhece o que já importou" ou "exige alvo vazio"), a segunda é a que não carrega estado.
Reconhecer o já importado exigiria chave de idempotência por linha — que, para linha de
planilha sem id estável, teria de ser derivada do conteúdo, isto é, de dado pessoal. A
verificação de alvo vazio custa cinco queries de um documento e não guarda nada. Detalhe em §D7.

**Fluxo da execução, em cinco fases estritamente ordenadas:**

```
0. autorizar destino  → carga.Abrir(): verifica alvo, abre client, emite Autorizacao
1. verificar vazio    → 5 coleções; qualquer uma não-vazia = aborta (nada foi lido ainda)
2. ler                → parse das 3 planilhas + do arquivo de capacidades → linhas com coordenada
3. resolver identidade→ escada de matching em memória → conjunto de Pessoas + candidatos a mesclagem
4. escrever           → pessoas → eventos → produtos → reservas → agendamentos → passes → membros
5. relatar            → sumário agregado em stdout + arquivo na área ignorada + doc importacoes/
```

A fase 0 acontece **antes de abrir qualquer arquivo** — é a exigência literal do
`Analyst.md` §Comportamento ("abortar antes de abrir qualquer arquivo"). A fase 3 acontece
inteira em memória antes da fase 4, porque `pessoaId` é obrigatório em reserva e agendamento:
não dá para escrever um registro de módulo antes de saber qual `Pessoa` ele referencia.

## D1 · Onde a ferramenta vive

**Investigação da convenção existente**, antes de propor:

| Lugar | O que tem hoje | Serve? |
|---|---|---|
| `backend/cmd/` | um único binário, `cmd/server/main.go` | **Sim** — é a convenção Go do repo para binário. `cmd/<nome>/main.go` |
| `scripts/` (raiz) | `e2e-ci.sh` (bash), `stack-status.mjs` (node) | Não — é a pasta de utilitário de **toolchain/CI**, não de código de domínio. Um importador em Go ali ficaria fora do `go vet ./...`, do `go test ./...` e do `govulncheck` |
| `backend/internal/<domínio>/` | 10 pacotes de domínio, padrão `handler.go`/`service.go`/`types.go` | **Sim** para a lógica; o importador é um domínio novo, não uma extensão de nenhum dos dez |

**Decisão:**

```
backend/cmd/importar/main.go        binário fino: flags, confirmação, exit code, impressão
backend/internal/carga/             destino seguro + token de autorização (§D3)
backend/internal/importacao/        toda a lógica: parse, identidade, orquestração, relatório
```

Nome do binário: **`importar`** (verbo, pt-BR, consistente com o `justfile`, que usa verbo em
`emulators`/`dev`/`build`).

**O que acontece com o binário do servidor** _(R2-F4 — a primeira redação afirmava
"byte-idêntico", e não é)_. `cmd/importar` não é importado por `cmd/server`, e nenhum símbolo
de `excelize` nem de `carga/producao.go` é alcançável a partir do servidor. Mas seis arquivos
de `almoco`/`atendimento` mudam, e `carga.Politica`/`De`/`Suspensa` passam a ser **alcançáveis**
de `cmd/server` — o binário muda, e tem de mudar. O que continua valendo, e é a afirmação que
importa:

> O binário do servidor **não ganha capacidade de produção**: `projetoProducao`,
> `CredencialEnv` e `AbrirProducao` vivem em `carga/producao.go` e nenhum caminho a partir de
> `cmd/server` os alcança.

Isso é verificável em vez de assumível, e vira uma linha do gate final (passo 41):
`strings bin/server | grep -c evinha-6fc89` tem de dar **0**. É a resposta empírica à pergunta
4 do §Riscos — e é o tipo de afirmação que só o linker resolve, não a leitura.

O `Dockerfile` (`go build ./cmd/server`) e o `deploy.yaml` **não mudam** por causa de
`excelize`: a dependência entra no `go.sum`, o cache do CI já é por `backend/go.sum`, e o
build do servidor não a linka.

O `main.go` é deliberadamente fino (parse de flag, leitura da confirmação digitada, chamada de
`importacao.Executar`, `os.Exit`). Toda decisão testável mora em `internal/importacao`, porque
`package main` não é importável por teste de outro pacote e o repo inteiro testa em
`package X_test`.

**Superfície de comando** (`justfile`, fechando o item pendente do `Delta.md` §MODIFICADO):

```just
# Importa as 3 planilhas de dados-reais/ para o EMULADOR. Nuvem e produção não têm recipe — ver Architect.md §D1.
importar *ARGS:
    cd backend && go run ./cmd/importar --raiz {{justfile_directory()}} {{ARGS}}
```

**Por que `--raiz` explícito, e não o default relativo** _(R1-B5 — a primeira redação desta
recipe era `cd backend && go run ./cmd/importar {{ARGS}}` e teria quebrado de um jeito
particularmente ruim)_. **Todas** as recipes de backend do `justfile` fazem `cd backend &&`,
então o processo nasce com CWD em `backend/`, não na raiz. Um default de `--dados dados-reais`
resolvido contra o CWD viraria `backend/dados-reais/`, e daí saem duas consequências, a
segunda pior que a primeira:

1. A ferramenta não acha as planilhas — a dona as pôs em `/dados-reais/` na raiz, que é onde o
   `LEIA-ME.md` e o `Analyst.md` §Área de trabalho mandam pôr.
2. **A camada 1 do `.gitignore` é `/dados-reais/` — ancorada na raiz.** `backend/dados-reais/`
   **não** cai nela. A camada 2 cobre `*.xlsx`/`*.csv`, mas **não** cobre `.md` nem `.json` —
   ou seja, o relatório (`.md`) e o JSON de conferência nasceriam **versionáveis**, violando
   a exigência do `Analyst.md` §Comportamento de que todo artefato em disco fique dentro da
   área ignorada, e reabrindo o vetor 3 do §Riscos de privacidade.

**Regra de código que fecha isso, e que vale independentemente da recipe:**

- `--raiz <dir>` default `.`; a ferramenta resolve **`--dados`, `--capacidades` e o diretório
  de relatórios contra `--raiz`**, nunca contra o CWD.
- O diretório de relatórios é derivado de **`--dados`** (`<dados>/relatorios/`), nunca um
  caminho fixo. Assim, apontar `--dados` para outro lugar leva os artefatos junto, em vez de
  espalhá-los entre duas pastas.
- A ferramenta **recusa** escrever relatório fora da árvore de `--dados` — a checagem é em
  caminho absoluto resolvido, não em prefixo de string.
- O gate de commit do §D9 recusa qualquer caminho que contenha um segmento `dados-reais/`,
  em qualquer profundidade — não só o ancorado na raiz.

O `export` global do `justfile` injeta `FIRESTORE_EMULATOR_HOST`/`FIREBASE_AUTH_EMULATOR_HOST`
(AD-011), que é exatamente o que o caminho default da ferramenta exige. **Nem `--nuvem` nem
`--producao` ganham recipe** — e a omissão é deliberada, não esquecimento: o `export` do
`justfile` é de arquivo inteiro, então qualquer recipe herdaria `FIRESTORE_EMULATOR_HOST` setada
e um `just importar --producao` falaria com o emulador enquanto a operadora acredita estar
escrevendo no banco real. A ferramenta **recusa** essa combinação com mensagem explícita (§D3,
Barreira 1), e os comandos crus vivem no runbook, onde operação rara e deliberada deve viver.
Uma operação que escreve no banco da associação **não** deve caber num atalho de conveniência.

## D2 · Leitura de `.xlsx` — biblioteca

**Não existe nenhuma biblioteca de planilha no `go.mod`** (verificado: as 8 dependências
diretas são firestore, firebase, chi, godotenv, x/text, google api, grpc, protobuf). É
dependência nova.

**Escolha: `github.com/xuri/excelize/v2`, pinada em `v2.11.0`.**

| Critério | `xuri/excelize/v2` | `tealeg/xlsx/v3` |
|---|---|---|
| Manutenção | ativa, release corrente `v2.11.0` | muito menos ativa |
| Lê valor **cacheado** de célula com fórmula | sim (`GetCellValue` devolve o cache do último cálculo) | parcial |
| Distingue tipo de célula | sim (`GetCellType`) | limitado |
| Lê a **fórmula** em si | sim (`GetCellFormula`) | não confiável |
| Serial de data do Excel | `ExcelDateToTime` | manual |
| Streaming de linhas | `Rows()` (iterador, não carrega tudo) | carrega tudo |

Os dois requisitos que eliminam a alternativa são específicos destas planilhas:

1. **Valor cacheado de fórmula.** A coluna `A pagar` do Almoço e a célula `B1` são fórmulas.
   O importador não precisa recalcular nada (nenhuma delas tem destino no modelo), mas
   precisa **reconhecê-las como fórmula** para não tratar uma linha de template como linha de
   dado — a definição de "linha de template" do `Analyst.md` §Correções é exatamente "não-vazia
   só por `D = here` e pela fórmula de `A pagar`". Sem `GetCellFormula`, essa distinção teria
   de ser adivinhada.
2. **Tipo de célula.** As colunas de data vêm **misturadas** (metade serial numérico do Excel,
   metade texto `dd/MM/yyyy`, ao menos um sem zero à esquerda — `Analyst.md` §Esquema). A
   normalização só é honesta se souber, por célula, se o valor guardado é número ou texto;
   caso contrário `03/04/2026` é adivinhação, e o `Analyst.md` §Edge cases manda **recusar** o
   ambíguo, nunca adivinhar.

**Armadilha da biblioteca, a registrar antes de o Coder cair nela:** `GetCellValue` aplica o
**formato de exibição** da célula. Uma data guardada como serial `46047` volta como a string
que o Excel mostraria, e um número com formato de moeda volta com símbolo. Toda leitura do
importador usa `f.GetCellValue(aba, eixo, excelize.Options{RawCellValue: true})` — valor
**cru**, interpretado pelo nosso próprio código (§D8, `normalizarData`/`paraCentavos`). Isto
é uma regra de código, não um conselho: uma leitura formatada torna a normalização de data
dependente do locale da máquina de quem rodou.

**Licença:** BSD-3-Clause. Sem restrição para uso interno.
**`govulncheck`:** passa a cobrir a nova dependência automaticamente (`just vuln-api` roda
`./...`). Nenhuma mudança no comando.

## D3 · Conexão segura ao destino (`internal/carga`)

> **Redesenhada em 2026-09-04, depois da reversão de escopo da dona** (`Analyst.md` §Reversão).
> A primeira versão desta seção tinha dois destinos e uma propriedade da qual eu me orgulhava:
> o identificador de produção não aparecia em lugar nenhum do pacote — não era recusado, era
> **indizível**. Essa propriedade morreu com a reversão, e não adianta fingir que uma equivalente
> sobreviveu. O que substitui não é uma barreira só; são **seis**, e o desenho abaixo é honesto
> sobre qual delas realmente segura o peso (é a 5).

Pacote novo, e o coração de segurança da feature. Duas responsabilidades: **abrir a conexão com
um destino provado** e **emitir o token** que habilita o caminho de carga (§D4).

### O princípio: caminhos separados, tipos separados

**Não existe uma função que escolha entre teste e produção.** São duas funções, em dois
arquivos, devolvendo dois tipos incompatíveis. Trocar de destino não é trocar o valor de um
argumento — é chamar outra função, escrita em outro arquivo, com outros pré-requisitos. Um erro
de digitação em flag não atravessa essa fronteira.

```go
package carga            // carga.go — TESTE

// Autorizacao é interface SELADA: o método é unexported, então só este pacote
// pode implementá-la. Serve para os services aceitarem um token sem saber qual.
type Autorizacao interface{ destinoInterno() destino }

// DestinoDe expõe, em texto, o destino que o token já carrega: "emulador",
// "test-evinha" ou "producao". Existe por duas razões (R1-W7, fechando a
// pergunta 3 de §Riscos):
//
//  1. §D7 obriga o documento de `importacoes` a gravar `destino`. Sem este
//     acessor, o orquestrador teria de RE-DERIVAR o destino das flags — que é
//     o padrão "o ambiente vota" que o Analyst.md §Regras proíbe. O dado já
//     existe dentro do token; só faltava um jeito de lê-lo.
//  2. Permite a `importacao.Executar` afirmar a COERÊNCIA entre o client que
//     recebeu e o token que recebeu, antes da fase 4. Um token de teste
//     chegando junto com um client de produção (ou o inverso) é a falha
//     silenciosa mais cara concebível aqui, e ela passa a ser um erro fatal
//     em vez de uma esperança.
//
// Não é escape hatch: DestinoDe LÊ, nunca decide. O destino continua sendo
// fixado por qual função foi chamada.
func DestinoDe(a Autorizacao) string

const projetoTeste = "test-evinha"

type Opcoes struct {
    Nuvem       bool
    Confirmacao string
}
const FraseConfirmacao = "subir dados reais para test-evinha"

// Abrir NUNCA alcança produção. O identificador de produção não aparece neste
// arquivo, em nenhuma forma. Esta função continua sendo o que a Fase 1 desenhou.
func Abrir(ctx context.Context, o Opcoes) (*firestore.Client, Autorizacao, error)
```

```go
package carga            // producao.go — PRODUÇÃO, arquivo separado de propósito

// ⚠️ ESTE ARQUIVO ESCREVE NO BANCO REAL DA ASSOCIAÇÃO. Ver Architect.md §D3.
// A separação em arquivo próprio não é organização: é para que toda revisão de
// diff que toque produção seja visivelmente uma revisão de produção.
const projetoProducao = "evinha-6fc89"

// CredencialEnv é a ÚNICA origem de credencial aceita aqui. Sem fallback para
// Application Default Credentials — ver "Barreira 2".
const CredencialEnv = "EVINHA_CREDENCIAL_PRODUCAO"

type OpcoesProducao struct {
    Conferencia   Conferencia // relatório da simulação obrigatória (Barreira 3)
    RespostaDesafio string    // o que a operadora digitou de volta (Barreira 4)
}

func AbrirProducao(ctx context.Context, o OpcoesProducao) (*firestore.Client, Autorizacao, error)
```

### As seis barreiras do caminho de produção

Ordenadas como executam. Cada uma falha **antes** da seguinte, e nenhuma escreve nada.

**Onde cada uma mora** _(R1-B4 — a primeira redação atribuía as seis a `carga/producao.go`, e
§D7 punha a mais importante delas em `importacao/executar.go`; a barreira que segura o peso
estava em dois arquivos ao mesmo tempo e sem teste próprio em nenhum)_:

| Barreira | Arquivo | Compartilhada com os destinos de teste? |
|---|---|---|
| 1 · flag + ambiente coerente | `carga/producao.go` (`AbrirProducao`) | não — é o inverso da checagem do emulador |
| 2 · credencial deliberada | `carga/producao.go` | não |
| 3 · conferência revalidada | `carga/producao.go`, com a revalidação em `importacao/conferencia.go` | não |
| **5 · alvo vazio** | **`importacao/executar.go`, fase 1** | **sim — vale nos três destinos (§D7)** |
| **6 · `estadoAntes` registrado** | **`importacao/executar.go`, fase 1** | **sim — vale nos três destinos (§D7)** |
| 4 · desafio digitado | `cmd/importar/main.go`, verificado em `carga/producao.go` | não |

E a **ordem de execução muda por causa disso** _(R1-W5)_: 1 → 2 → 3 → **5 → 6** → 4. A
digitação do desafio passa a ser o **último** ato antes da fase de escrita, e não um ritual
que a operadora cumpre para só então descobrir que o alvo não estava vazio. Isso não
enfraquece nada — nenhuma das seis escreve — e mantém a propriedade que dá sentido à
Barreira 4: quando ela é digitada, tudo o mais já passou, e a próxima coisa que acontece é a
escrita.

O nome "as seis barreiras" fica, porque é assim que o runbook e a dona falam delas. Mas
`producao.go` implementa **quatro**; as duas estruturais são do orquestrador e por isso valem
para o emulador e para `test-evinha` também.

**Barreira 1 · Flag própria, e o ambiente tem de estar coerente.**
`--producao`, nunca `--nuvem`. `FIRESTORE_EMULATOR_HOST` precisa estar **ausente** — se estiver
setada, a operadora acha que está escrevendo em prod e está falando com o emulador; erro fatal
com mensagem explicando o `export` global do `justfile` (§D1). E não há recipe de `just` para
este caminho, pelo mesmo motivo.

**Barreira 2 · Credencial deliberada, sem fallback — a resposta direta ao AD-011.**
`AbrirProducao` exige `EVINHA_CREDENCIAL_PRODUCAO` apontando para um arquivo de credencial
legível, e passa `option.WithCredentialsFile(...)`. **Recusa** explicitamente cair na
Application Default Credentials. O modo de falha do AD-011 é "o Admin SDK acha uma credencial
ambiente e escreve em prod com zero log e zero erro" — aqui, não achar credencial é erro fatal,
e achar a errada (a do ambiente) não é sequer tentado. "Eu estava logada como owner no gcloud"
deixa de ser suficiente para escrever no banco da associação.

**Barreira 3 · Ensaio obrigatório, verificado pela ferramenta.**
Revisar antes de escrever deixa de ser conselho de runbook e vira pré-condição técnica:

1. `importar --producao --simular` conecta, confere alvo vazio, lê as planilhas, resolve
   identidade e **não escreve nada**. Emite `dados-reais/relatorios/conferencia-<ts>.json` (+ o
   `.md` legível ao lado), contendo: destino, projeto, `sha256` **dos quatro arquivos de
   entrada** (as 3 planilhas + `capacidades.csv`), contagens previstas por coleção, política de
   guardas efetiva, recusas previstas por motivo, e o desafio da Barreira 4.
2. A execução real exige `--conferido <caminho>` e **revalida**: o arquivo existe e é do destino
   produção · foi gerado há no máximo **60 minutos** **e há mais de zero** _(R1-W4: idade
   negativa — timestamp no futuro — é recusa, não "recém-gerado". Cobre relógio ajustado e
   arquivo copiado de outra máquina, que são os casos não-adversariais da pergunta 1 de
   §Riscos)_ · os quatro `sha256` batem com os arquivos **de agora** · a política de guardas
   pedida agora é **idêntica** à da simulação.

A checagem de `sha256` é a que importa: se alguém corrigiu uma planilha entre a conferência e a
execução, o relatório revisado não descreve mais o que vai ser escrito, e a ferramenta recusa.

**Barreira 4 · Confirmação que exige ter lido, não ter decorado.**
Não uma frase fixa. A ferramenta imprime o resumo e pede de volta um **desafio derivado daquela
carga**, no formato:

```
escrever <N> documentos em evinha-6fc89 · ultimo evento <YYYY-MM-DD>
```

`N` é o total previsto de documentos e a data vem do dado lido. Os dois só existem depois da
simulação, então **não há o que memorizar de antemão** — e uma operadora que digite o desafio
certo necessariamente leu o resumo daquela execução. Comparação exata, sem normalização
generosa. Não existe flag que substitua a digitação.

**Barreira 5 · Alvo vazio — e é esta que segura o peso.**
As cinco coleções (`pessoas`, `eventos`, `agendamentos`, `passes`, `membros`) têm de estar
vazias, verificado por query `Limit(1)` em cada, **antes de qualquer leitura de arquivo**.
Consequência que vale dizer em voz alta, porque é a única garantia realmente estrutural que
sobrou depois da reversão:

> **A ferramenta consegue popular um banco de produção vazio e NUNCA consegue sobrescrever um
> banco de produção vivo.** No pior caso concebível — flag errada, credencial certa, desafio
> digitado por reflexo — o que acontece é uma recusa, porque o banco de produção do dia seguinte
> ao lançamento não está vazio.

As barreiras 1-4 protegem contra descuido. **Esta protege contra o pior dia de todos**, e é por
isso que ela não tem escape hatch: não existe `--forçar`, não existe `--sobrescrever`, e um
pedido futuro para acrescentar um volta para a dona como mudança de escopo.

**A Barreira 5 é consulta-e-decide, e por isso não fechava a corrida** _(R2-F2 — era
literalmente a pergunta que a Round 1 deixou aberta, e a resposta é "não fechava")_. Dois
processos que rodem a carga ao mesmo tempo consultam as cinco coleções, ambos as encontram
vazias, e ambos escrevem: o `--conferido` vale 60 minutos e **não é consumido**, então nada
impede a segunda invocação. `specs/STATE.md` **AD-048 já registra a lição exata**:
_"consultar-e-criar dentro da transação não fecha a corrida — a transação trava o que a
consulta devolveu, nunca a ausência"_. O remédio canonizado lá é id determinístico.

**Decisão: a verificação de alvo vazio e a criação do documento de execução viram a MESMA
transação, e o documento é criado com `tx.Create` e id determinístico.**

- O id é `sha256` das quatro entradas **mais** o destino — o mesmo material que a Barreira 3
  já hasheia. Duas execuções sobre os mesmos arquivos e o mesmo destino disputam o **mesmo**
  id, e `Create` falha para a segunda com `AlreadyExists`.
- A transação lê as cinco coleções (`tx.Documents` com `Limit(1)`) e cria o documento no
  mesmo commit. Não é "consultar e depois criar": é o `Create` que arbitra, e a consulta que
  informa o `estadoAntes`.
- **Isto substitui, não acrescenta**, a escrita de início que §D7 já exigia. O custo é trocar
  `Set` por `Create` e um id auto por um id derivado.
- Consequência operacional que vai para o runbook: uma execução interrompida deixa o
  documento `em-andamento` no lugar, e uma reexecução sobre os **mesmos** arquivos bate no id.
  Isso é o comportamento certo — §R6 já diz que o caminho de volta em produção é o reset
  completo, e o reset limpa `importacoes` junto.

**O "quase" que a Barreira 5 deixava aberto, e que agora fecha** _(R1-W6, respondendo à
pergunta 5 de §Riscos e ao "item para a Fase 3 avaliar" do bloco de backup)_. As cinco
coleções não são o banco inteiro. Um banco de produção **vivo** cujas cinco tivessem sido
esvaziadas — por um reset parcial, por uma limpeza manual, por um `DATA_RESET_P5` interrompido
— ainda teria `prescricoes`, `inscricoesServicoMensal`, `servicosMensais`, `audit`, `users`.
A Barreira 5, sozinha, deixaria a carga entrar nesse banco.

**Decisão: em `--producao`, a Barreira 5 é sobre o banco inteiro, não sobre cinco coleções.**
A ferramenta lista as coleções de topo (que a Barreira 6 já lista de qualquer jeito) e aborta
se encontrar **qualquer coleção de topo não-vazia fora da allowlist**:

| Coleção de topo | Em produção |
|---|---|
| `pessoas`, `eventos`, `agendamentos`, `passes`, `membros` | têm de estar **vazias** (a checagem que já existia) |
| `users` | pode ter conteúdo — a dona precisa ter logado para atribuir papéis depois |
| `audit` | pode ter conteúdo — é append-only e o login dela já gera |
| `importacoes` | pode ter conteúdo — é a contabilidade da própria ferramenta |
| **qualquer outra** | **não-vazia = aborta**, nomeando a coleção |

A allowlist é **constante de compilação**, na mesma linha de raciocínio dos identificadores de
projeto: o conjunto é fechado e o ambiente não vota. Nos dois destinos de teste a checagem
continua sendo só a das cinco coleções — lá o custo de errar é derrubar o emulador.

Efeito colateral que vale registrar: isto torna `--backup` honestamente redundante em vez de
teatro. A justificativa que restava para ele ("para o caso de outras coleções existirem") era
exatamente este caso, e ele agora é uma **recusa**, não um backup. `--backup` fica, pelas
razões de registro de responsabilidade abaixo, mas deixou de ser a única coisa entre a carga e
um banco vivo.

**Barreira 6 · O estado "antes" fica registrado, por contagem, não por promessa.**
Antes de escrever, a ferramenta grava no documento de `importacoes` (§D7) o que encontrou: a
contagem de cada uma das cinco coleções (que é `0`, por construção) **e** a lista de coleções
de topo existentes no banco, com a contagem de cada uma. É o retrato factual do "antes",
produzido pela própria ferramenta, sem depender de ninguém lembrar de olhar — e é a mesma
varredura que alimenta a allowlist da Barreira 5, feita uma vez só.

### Backup prévio — o que a ferramenta pode e o que não pode

A ferramenta **não** consegue verificar um export do Firestore: isso exigiria `gcloud`, que não
está instalado nesta máquina, e "rodar o backup por dentro" transformaria o importador num
orquestrador de infraestrutura. Prefiro ser honesto sobre o limite a fingir uma checagem:

- **Pré-condição de runbook, registrada na ferramenta:** `--producao` exige `--backup <uri>`, e a
  URI vai para o documento de `importacoes`. A ferramenta **não valida** que o backup existe, e a
  mensagem de ajuda diz isso com todas as letras — um campo obrigatório que finge verificar é
  pior que um campo obrigatório honesto, porque produz confiança sem lastro.
- **Por que isso não é grave:** a Barreira 5 já garante que só um banco vazio é alvo. Um backup
  de banco vazio não protege nada que se perderia. A URI existe como registro de
  responsabilidade — de quem autorizou, e sobre qual estado.
- ~~**Item para a Fase 3 avaliar:** se vale a pena a ferramenta abortar quando encontra
  **qualquer** coleção de topo inesperada, e não só quando as cinco não estão vazias.~~
  **RESPONDIDO pela Fase 3 (R1-W6): sim, e virou parte da Barreira 5** — em `--producao`,
  coleção de topo não-vazia fora da allowlist aborta. Ver o bloco "O 'quase' que a Barreira 5
  deixava aberto" acima. Com isso, `--backup` deixa de ser a última linha de defesa contra um
  banco vivo e vira o que sempre deveria ter sido: um campo de registro, honesto sobre não ser
  verificado.

### Divergência registrada na Fase 4 — `AbrirProducaoParaSimular`

> **Nota adicionada pós-`EvalReport.md` F6 (2026-09-05).** Esta seção não previu função própria
> para `--producao --simular`: o desenho original assumia que `AbrirProducao` (que exige
> `--conferido`) bastaria. Na implementação isso não fecha — a **primeira** `--producao --simular`
> de uma carga não tem conferência anterior para revalidar. `internal/carga/producao.go` acrescenta
> `AbrirProducaoParaSimular`, que aplica só as Barreiras 1-2 (ambiente coerente, credencial
> deliberada) — a 3 (conferência revalidada) não se aplica por não existir conferência ainda — e
> nunca escreve: `Executar` retorna antes da Fase 4 quando `Simular: true`. Duplica deliberadamente
> as Barreiras 1-2 de `AbrirProducao` em vez de extrair um helper, pelo mesmo motivo de
> `producao.go` viver em arquivo separado — cada função de conexão a produção lê-se inteira, sem
> indireção. Detalhe completo no comentário do tipo em `producao.go:209`.

### O caminho de teste — inalterado

Continua exatamente como a Fase 1 desenhou, e o `Analyst.md` §Reversão preserva isso:

| # | **Emulador** (default, sem flag) | **`test-evinha` na nuvem** (`--nuvem`) |
|---|---|---|
| 1 | `FIRESTORE_EMULATOR_HOST` **setada** — vazia é erro fatal, nunca default | `FIRESTORE_EMULATOR_HOST` **ausente** — setada é erro fatal (§D1) |
| 2 | disca TCP com timeout de 2s; emulador de pé é pré-condição | — |
| 3 | `NewClient(projetoTeste, WithEndpoint(host), WithoutAuthentication())` | `Confirmacao == FraseConfirmacao`, exata |
| 4 | — | `NewClient(projetoTeste)` — ADC |

**`FIREBASE_PROJECT_ID` continua nunca sendo lido, em nenhum dos três caminhos.** É a variável
que, numa máquina configurada para produção, aponta para produção. Os dois projetos são
constantes de compilação, e qual deles vale é decidido por **qual função foi chamada**, nunca
por dado de ambiente. O conjunto de destinos continua fechado; o que mudou é que agora tem três
membros em vez de dois, e o terceiro custa seis barreiras.

Todas as mensagens de erro em pt-BR, dizendo **o que faltou** e **o que fazer** — mesmo idioma do
`.claude/hooks/emulator-guard.mjs`, precedente do repositório para recusa dura por ausência de
configuração de emulador.

**Camada extra, barata:** estender `.claude/hooks/emulator-guard.mjs` de `cmd/server` para
`cmd/(server|importar)`, com exceção para comandos que contenham `--nuvem` **ou** `--producao`
(que exigem a var ausente, por construção). A guarda da própria ferramenta é mais forte que a do
hook; o hook existe para dar a mensagem certa **antes** de o comando rodar.

## D4 · Política de guardas de data — configuração explícita, não modo escondido

> **Redesenhada em 2026-09-04, a pedido da dona.** A primeira versão desta seção tinha um
> `HabilitarCargaHistorica(token)` binário que suspendia as quatro guardas **sempre**, por ser
> a ferramenta que é. A dona pediu outra coisa, com estas palavras: _"Será que dá pra incluir uma
> configuração de manipulação de data pra importação do Almoço?"_ — e ela está certa. Um modo
> que suspende regra por identidade do binário é invisível: quem lê o relatório seis meses
> depois não sabe se aquele evento de janeiro entrou porque alguém decidiu ou porque a
> ferramenta sempre decidiu. **Suspensão de regra vira configuração digitada, por regra, com
> default de produção.**

Dois pacotes de domínio ganham a política: `almoco` e `atendimento`. `membros` e `pessoas`
**não mudam** — nenhuma regra deles recusa data passada (`membros.resolveData` recusa só data
**futura**, verificado em `service.go:134`).

**O default é `aplicar`, e isso é a decisão principal desta seção.** Sem flag nenhuma, a
importação se comporta **exatamente como o sistema em produção**: as quatro guardas recusam, e
o relatório mostra quanta coisa não entrou. Suspender exige a operadora digitar qual regra
suspender. Três consequências, todas boas:

1. **O objetivo 1 da feature fica exercitável de graça.** `--simular` com a política default
   responde, sem escrever nada, à pergunta que motivou a feature inteira: *quantas linhas do
   dado real de 2026 o sistema como ele é hoje recusaria, e por qual regra?*
2. **A suspensão fica no registro.** A política efetiva das quatro guardas é impressa no
   relatório e gravada no documento de `importacoes` (§D7), sempre — inclusive quando é a
   default. Ninguém precisa deduzir depois.
3. **Não existe "a ferramenta relaxa regra".** Existe "a operadora suspendeu `BR-ACL-014` nesta
   execução, e aqui está o número do que ela teria recusado".

**Mecanismo:**

```go
package carga

// Regra é a política para UMA guarda de data.
type Regra string
const (
    Aplicar   Regra = "aplicar"   // comportamento de produção — recusa a linha
    Suspender Regra = "suspender" // não recusa, mas CONTA o que teria recusado
)

// Politica mapeia BR → Regra. O default de toda BR ausente do mapa é Aplicar:
// zero value seguro, e uma guarda nova que apareça no código nasce aplicada.
type Politica struct {
    porBR map[string]Regra
    obs   Observador
}

func (p Politica) De(br string) Regra { /* Aplicar se ausente */ }

// Suspensa é consultada SÓ DEPOIS de a condição da guarda ter sido avaliada
// como verdadeira — ver "Forma canônica do desvio" abaixo. Contrato:
//   - De(br) == Aplicar  → devolve false SEM tocar o Observador (é o caminho
//     do binário do servidor, onde obs é nil: tocar aqui entraria em panic);
//   - De(br) == Suspender → avisa o Observador se ele não for nil, e devolve
//     true. Uma notificação por linha que a guarda TERIA recusado.
func (p Politica) Suspensa(br string) bool

// Observador recebe o aviso de que uma guarda suspensa TERIA recusado.
// Interface mínima de propósito: o pacote de domínio não conhece o relatório.
type Observador interface{ GuardaSuspensa(br string) }
```

**Forma canônica do desvio — a ordem dos operandos é correção, não estilo**
_(R1-B1: a primeira redação desta seção estava errada e teria apagado em silêncio a
compensação que o `Analyst.md` §Regras declara obrigatória.)_

**Duas regras, não uma. A segunda foi acrescentada pela Round 2** _(R2-F1: a primeira redação
desta seção consertou o contador e, ao consertá-lo, abriu um buraco maior — suspender uma
guarda passava a engolir erro de **formato** e de **infraestrutura** junto com a recusa de
data)_:

> **Regra 1 — ordem.** A condição da guarda vem **primeiro**; `Suspensa` é consultada só
> quando ela é verdadeira.
>
> **Regra 2 — alcance.** O que `Suspensa` envolve é **a comparação de data com o piso do
> passado**, e só ela. Nunca um `err != nil` genérico. Erro de formato, erro de infra e o
> **limite futuro** ficam de fora, sempre, em todos os destinos.

```go
// CERTO — Suspensa é chamada exatamente nas linhas que a guarda recusaria,
// e envolve só a comparação de data.
if <comparação com o piso do passado> && !s.politica.Suspensa("BR-XXX-NNN") {
    return nil, &HTTPError{ /* … a recusa existente, intacta … */ }
}
```

```go
// ERRADO — engole o que não é a guarda (R2-F1). checkEditWindow devolve o erro de
// editWindowFloor() (falha de LoadLocation) ANTES de comparar a data
// (almoco/produto_service.go:266-274); ValidateSessionDate devolve erro de
// validateDateFormat e de walkinWindowFloor/todayToronto antes da janela
// (atendimento/passe_service.go:30-46). Com a guarda suspensa, um sessionDate
// ilegível viraria um Passe gravado com data inválida.
if err := s.checkEditWindow(ev); err != nil && !s.politica.Suspensa("BR-ACL-014") { … }
```

```go
// ERRADO — Go curto-circuita o &&: com a guarda suspensa, !Suspensa é false e
// <condição> NUNCA é avaliada. O contador contaria zero, e o relatório afirmaria
// que a suspensão não custou nada.
if !s.politica.Suspensa("BR-XXX-NNN") && <condição> { … }

// ERRADO por outro motivo — conta uma vez por linha PROCESSADA, não por linha
// que a guarda teria recusado. O número vira volume de carga, não achado.
if !s.politica.Suspensa("BR-XXX-NNN") { <condição existente> }
```

**A forma exata em cada um dos quatro sítios**, porque as duas regras acima se materializam
diferente em cada um (R2-F1, R2-F6):

| Sítio | Forma |
|---|---|
| `BR-ALM-EVT-002` — `almoco/service.go:184-186` | Condição já é pura e inline; sem limite futuro. `if p.Date < today && !s.politica.Suspensa("BR-ALM-EVT-002") { …recusa… }` |
| `BR-ACL-014` — `checkEditWindow` | Desvio **dentro** do helper, **depois** do `if err != nil` de `editWindowFloor()`, envolvendo só `ev.Date < floor`. Os 12 sítios de chamada ficam **inalterados** além da troca de função para método |
| `BR-AF-AGD-004` — `atendimento/service.go:499-509` | Infra já sai antes. Desvio **só no ramo do passado**: `if (p.Date < floor && !s.politica.Suspensa("BR-AF-AGD-004")) \|\| p.Date > today { …recusa… }` |
| `BR-AF-PSS-011` — `RegistrarPasse:142` | `ValidateSessionDate` **fica exportada, intacta e byte-equivalente**; passa a delegar para uma versão com política (abaixo) |

```go
// atendimento — ValidateSessionDate mantém assinatura, texto e comportamento;
// é a fachada que os testes de fora do pacote exercitam. Politica{} é o zero
// value = tudo aplicado, então a delegação não muda nada para quem já a usa.
func ValidateSessionDate(sessionDate string) error {
    return validarSessionDate(sessionDate, carga.Politica{})
}

func validarSessionDate(sessionDate string, pol carga.Politica) error {
    if err := validateDateFormat(sessionDate); err != nil { return err } // formato: NUNCA suspensível
    floor, err := walkinWindowFloor(); if err != nil { return err }      // infra:   NUNCA suspensível
    today, err := todayToronto();      if err != nil { return err }      // infra:   NUNCA suspensível
    if sessionDate > today {                                             // futuro:  NUNCA suspensível
        return &HTTPError{Code: http.StatusBadRequest, Message: /* texto existente */}
    }
    if sessionDate < floor && !pol.Suspensa("BR-AF-PSS-011") {           // passado: suspensível
        return &HTTPError{Code: http.StatusBadRequest, Message: /* mesmo texto */}
    }
    return nil
}
```

**Por que o limite futuro nunca é suspensível** _(R2-F6)_: `BR-AF-AGD-004` e `BR-AF-PSS-011`
recusam `Date > today` **no mesmo `if`** que recusa o passado. Suspender o `if` inteiro faria
a política de carga histórica passar a aceitar data **futura** — inclusive em produção, e a
carga só precisa do passado. Separar os dois ramos custa uma linha e fecha isso.

Três propriedades caem da **regra 1**, e nenhuma delas é acidental:

1. **O contador significa o que o relatório diz que significa** — "quantas linhas
   `BR-ACL-014` teria recusado", não "quantas linhas passaram por ela".
2. **O binário do servidor nunca notifica.** Com política zerada, `De` devolve `Aplicar`,
   `Suspensa` devolve `false` antes de olhar para `obs`, e o `obs == nil` do zero value
   nunca é desreferenciado.
3. **A recusa existente fica byte-idêntica.** O desvio acrescenta um operando à direita
   de um `&&`; não reescreve a checagem, não muda a mensagem, não muda o código HTTP.

```go
// em almoco/service.go e atendimento/service.go, no struct Service:
    politica carga.Politica // zero value = tudo aplicado = comportamento de produção

// DefinirPoliticaDeData instala a política de guardas de data. O BINÁRIO DO
// SERVIDOR nunca chega aqui: cmd/server/main.go não chama (e o zero value do
// Service já é "tudo aplicado", então nem chamar seria seguro). O único argumento
// aceito é uma carga.Autorizacao — interface selada, emitida SÓ por carga.Abrir
// (emulador/test-evinha) ou carga.AbrirProducao (produção, atrás das seis
// barreiras do §D3), depois de o destino estar provado. Chamar com nil é bug de
// programação, não estado alcançável.
//
// Nota pós-reversão: a política vale nos TRÊS destinos, inclusive produção — ver
// §R3b. O token CARREGA o destino e `carga.DestinoDe` o expõe (R1-W7, fechando a
// pergunta 3 de §Riscos).
//
// O parâmetro é carga.Autorizacao (interface), NÃO *carga.Autorizacao (R1-B3):
// é exatamente o que Abrir/AbrirProducao devolvem, e uma interface nil já é
// comparável a nil sem ponteiro por cima.
func (s *Service) DefinirPoliticaDeData(a carga.Autorizacao, p carga.Politica) {
    if a == nil {
        panic("almoco: política de data exige autorização de destino")
    }
    s.politica = p
}
```

Duas propriedades que o desenho compra e que um booleano não compraria:

- **O zero value do `Service` é o comportamento de produção.** Um `Service` construído por
  `NewService(fs)` — que é o que `cmd/server/main.go` faz — tem `politica` zerada, e
  `Politica.De` devolve `Aplicar` para qualquer BR. Não existe estado em que esquecer de
  configurar algo afrouxe uma regra. Esquecer só pode endurecer.
- **Guarda nova nasce aplicada.** Se alguém acrescentar uma quinta guarda de data ao sistema
  amanhã, ela não é suspensa por acidente — precisa ser nomeada. Isso é a resposta estrutural
  para o §R2 (a Fase 1 declarou fechada uma lista de 3 e o código tinha 4).

O `panic` em `a == nil` é deliberado: só é alcançável por código escrito à mão contra a
assinatura, e falhar alto no primeiro instante é preferível a uma política instalada sem
destino verificado.

**Sítios afetados — a lista completa.** Cada um vira a **forma canônica** acima
(condição primeiro, `&& !s.politica.Suspensa(<BR>)` depois), com comentário nomeando a BR e
apontando para este documento. `Suspensa` avisa o `Observador` no caminho suspenso, o que
implementa a compensação obrigatória sem espalhar chamada de contador pelo código de domínio:

| BR | Arquivo:linha | O que recusa | Política |
|---|---|---|---|
| `BR-ALM-EVT-002` | `almoco/service.go:184-186` (`CreateEvento`) | os 5 eventos | **configurável** — se suspensa, entram e a contagem vai ao relatório |
| **`BR-ACL-014`** | `almoco/produto_service.go:266` (`checkEditWindow`), 12 sítios de chamada | **as 278 reservas, os pagamentos, os check-ins e os produtos** | **configurável** |
| `BR-AF-AGD-004` | `atendimento/service.go:499-509` (ramo `Walkin`) | os walk-ins de meses anteriores | **configurável** |
| `BR-AF-PSS-011` | `atendimento/passe_service.go:142` (`RegistrarPasse`) | a matriz de passes inteira | **configurável** |

**As duas ocorrências que ficam de fora, e por quê** _(R1-W1 — a primeira redação desta
tabela dizia "lista completa" e não era; a mesma classe de erro do §Achado, encontrada pelo
mesmo método: lendo código, não BR)_. `UpdateEvento` (`almoco/service.go`) **não** chama
`checkEditWindow`: ele repete as duas checagens **inline**, e por isso o grep por
`checkEditWindow` não as encontra.

| Ocorrência | Arquivo:linha | Decisão |
|---|---|---|
| `BR-ALM-EVT-002` repetida inline | `almoco/service.go:318-320` (`UpdateEvento`) | **Fica sempre aplicada.** Não recebe desvio |
| `BR-ACL-014` repetida inline | `almoco/service.go:336-341` (`UpdateEvento`) | **Fica sempre aplicada.** Não recebe desvio |
| guarda de data de `DeleteEvento` | `almoco/service.go:412` | **Fica sempre aplicada.** Não recebe desvio |

Razão da decisão: a ordem de escrita do §Modelo de dados **não chama `UpdateEvento` nem
`DeleteEvento`** — o importador cria evento, cria produto que falte e cria reserva. Dar
desvio a um caminho que a carga não percorre alargaria a superfície de suspensão sem
comprar nada.

**Consequência que precisa estar escrita, porque é surpreendente:** durante uma execução com
`BR-ACL-014` suspensa, a *mesma* BR fica suspensa em `checkEditWindow` e **aplicada** em
`UpdateEvento`. Isso é correto (o importador não usa o segundo caminho) e é invisível na
carga — mas quem for estender o importador amanhã para editar evento vai bater nisso. O passo
5 registra as três ocorrências; o comentário de cada uma diz "sem desvio: fora do caminho de
carga".

Como a política é **por BR**, o recorte por módulo que a dona mencionou ("pra importação do
Almoço") sai de graça: suspender só `BR-ALM-EVT-002` e `BR-ACL-014` deixa o Almoço entrar
inteiro e mantém o Atendimento sob a regra de produção. Não precisa de um eixo separado de
configuração por módulo — as BRs já são nomeadas por módulo.

`checkEditWindow` é função de pacote, não método — vira método `(s *Service) checkEditWindow`;
**12 sítios de chamada** em `almoco` (`reserva_service.go` ×8, `produto_service.go` ×3,
`split_service.go` ×1). É a alteração mecânica mais larga desta feature e tem passo próprio em
`tasks.md`.
`ValidateSessionDate` é **exportada** e usada por teste de fora do pacote: fica **intacta**. O
que ganha o desvio é o sítio de chamada em `RegistrarPasse:142`.

**Onde a operadora digita** (detalhe em §Contrato de CLI):

```
--guardas-de-data=suspender                     as quatro de uma vez
--guarda-de-data BR-ACL-014=suspender           uma por vez, repetível, vence o anterior
(nada)                                          aplicar — comportamento de produção
```

Nome de BR desconhecido na flag é **erro fatal**, não aviso: um `BR-ACL-041` digitado errado
que fosse ignorado em silêncio produziria uma importação com a guarda ainda ligada e uma
operadora convencida do contrário.

**Compensação obrigatória — o mecanismo, não a promessa.** O `Analyst.md` §Regras exige que o
relatório conte, por regra suspensa, quantas linhas ela **teria** recusado. Por isso a
condição continua sendo **avaliada** mesmo quando suspensa; só não aborta a linha — e é a
**ordem dos operandos** da forma canônica acima que garante isso, não a boa vontade de quem
escreve. Invertê-la (`!Suspensa && <condição>`) faz o Go curto-circuitar, a condição nunca
rodar e o contador ficar em zero: o relatório afirmaria que a suspensão não custou nada.

`Politica.Suspensa(br)` é o **único** ponto que consulta a política, e é ele que avisa o
`Observador` — o código de domínio não ganha chamada de contador espalhada, só ganha um
operando à direita do `&&`. É a diferença entre invariante declarado e invariante com
mecanismo (L-015).

**O `Observador` conta por coordenada, não por notificação** _(R2-F5)_. Um `map[string]int`
incrementado a cada aviso **infla**: em 9 dos 12 sítios, `checkEditWindow` roda **dentro** do
closure de `RunTransaction` (ex.: `SetCheckin`, `reserva_service.go:620-626`), e o closure
reexecuta sob contenção. Duas tentativas da mesma reserva contariam duas linhas — e o
relatório publica esse número como "quantas linhas a guarda teria recusado", que é a
afirmação que o `Analyst.md` §Regras exige que seja verdadeira.

Mecanismo: o orquestrador informa ao `Observador` qual **coordenada** está em voo antes de
cada chamada de service, e o acumulador é `map[string]map[Coordenada]struct{}` — avisos
repetidos para o mesmo par `(BR, coordenada)` colapsam. O relatório imprime a cardinalidade
do conjunto, não a contagem de notificações. O mesmo mecanismo torna o número **idempotente
sob retry**, que é a única forma de ele significar linhas.

**Extensão além das guardas — `checkedInAt` na data do evento.**
O `Analyst.md` §R12 exige `checkedInAt` = **a data do evento** para as 251 linhas com `ok`
(a planilha não guarda hora). `SetCheckin` grava `time.Now()` — correto para uso interativo,
onde "agora" *é* o dia do evento, e errado para carga retroativa. Isto **não é suspensão de
regra de negócio** (nenhuma BR diz que check-in é "agora"; é um valor que a API deriva porque
não tem por que perguntar), então **não** é uma quinta entrada na tabela de guardas e **não**
é configurável — não há o que configurar. Mas é extensão de código de produção e fica
registrada aqui:

```go
// SetCheckinEm é SetCheckin com o instante fornecido. Existe apenas no caminho de
// carga: o mesmo DefinirPoliticaDeData que instala a política marca s.cargaAutorizada
// (o token de destino já foi verificado). Fora dele, devolve 409 ANTES de qualquer
// I/O. Não depende da política: um check-in retroativo não é regra suspensa, é o
// único valor honesto quando a planilha só guarda o dia.
func (s *Service) SetCheckinEm(ctx context.Context, pr pessoas.Principal,
    eventoID, reservaID string, quando time.Time) (*Reserva, error)
```

Valor gravado: **meio-dia (12:00) de `America/Toronto` da data do evento, convertido para
UTC**. Meio-dia, e não meia-noite, para que nenhuma renderização em fuso vizinho faça o
check-in cair no dia anterior — o dia é a única informação que a planilha tem, e a hora é
arbitrária por construção. Registrado no runbook para que ninguém leia "12:00" como dado.

**Ator sintético — papel na memória, nunca no banco.**
Os services exigem `pessoas.Principal`. O importador constrói um em memória:

```go
pessoas.Principal{
    UID:      "",                       // não há login; a ferramenta não passa por Auth
    PessoaID: <id da Pessoa criada abaixo>,
    Nome:     "Importação de dados reais",
    Roles: map[string]string{           // SÓ EM MEMÓRIA
        "gestao": "admin", "almoco": "voluntario",
        "atendimento": "voluntario", "membros": "secretario",
    },
}
```

E cria, como **primeiro** documento da carga, uma `Pessoa` de nome
`Importação de dados reais (carga histórica)` com **`roles = {}`**, como toda pessoa
importada. A separação é o ponto: o mapa de papéis vive no parâmetro em memória, atravessa os
gates dos services e morre com o processo; **nenhum papel é gravado em lugar nenhum**. Isso
honra "o importador não concede papel" ao pé da letra e ao mesmo tempo dá a `createdBy` de
todo documento importado um alvo real, em vez de um id órfão que a tela renderizaria como
placeholder.

**A ordem do bootstrap, porque ela é circular e o passo 30 não pode improvisá-la** _(R1-W3)_.
`PessoaID` acima é "o id da Pessoa criada abaixo" — mas criar essa Pessoa exige um
`Principal`, e `pessoas.CreatePessoa` grava `CreatedBy: pr.PessoaID`. A sequência é:

1. Montar o `Principal` sintético com `PessoaID: ""` e os quatro papéis em memória.
   Verificado que isso basta: `pessoas.requireCatalogo` aceita a presença de **qualquer** um
   dos quatro papéis (`pessoas/service.go:84-96`) e nenhum dos gates de criação exige
   `PessoaID` não-vazio — `Principal.Empty()` é usado pelo middleware, não pelos services.
2. `CreatePessoa` com esse `Principal`. A Pessoa do ator nasce, inevitavelmente, com
   `createdBy: ""` — **é o único documento da carga assim**, e é honesto: nada a criou.
3. **Reatribuir** `pr.PessoaID` ao id devolvido, antes de qualquer outra escrita.
4. Todo o resto da carga usa o `Principal` já preenchido, e todo `createdBy` subsequente
   aponta para a Pessoa do ator.

O teste de integração (§Plano de testes, ponto 2) afirma `roles == {}` nessa Pessoa; some a
ele a asserção de que **todo** documento importado exceto ela tem `createdBy` igual ao id
dela.

*Verificação obrigatória do Coder (passo próprio em `tasks.md`):* nenhum service relê os
papéis do chamador a partir do Firestore — todos recebem `Roles` pelo `Principal`
(`ResolvePrincipal` é do middleware, não dos services). Se algum reler, o desenho acima cai e
o achado volta para esta seção.

## D5 · Capacidade dos eventos — mecanismo de input

O **valor** está fechado pelo `Analyst.md` §R4 (`80`/`10` nas cinco datas, estimativa da dona).
O que a Fase 2 decide é o **mecanismo**. As três opções que o Analyst deixou na mesa:

| Opção | Por que não |
|---|---|
| Tabela no código do importador | Acopla a ferramenta a este dataset de 2026 e mata o objetivo "ensaio reexecutável da carga futura" (`Analyst.md` §Q3). Uma carga com números reais por mês exigiria recompilar |
| Flag de CLI repetida (`--capacidade 2026-01-25=80/10` ×5) | Cinco flags redigitadas a cada execução, para o **único** insumo que não tem fonte de verdade contra a qual conferir um erro de digitação. Convite ao typo silencioso |
| **Arquivo na área ignorada** ✅ | É dado, não código. Sobrevive à reexecução sem redigitação. Já cai nas duas camadas do `.gitignore` (pasta `/dados-reais/` **e** `*.csv`). Escala para valores reais por mês sem refactor |

**Decisão: `dados-reais/capacidades.csv`**, com `--capacidades <caminho>` para apontar outro
arquivo (uma flag, só caminho).

```csv
data,meatCapacity,veganCapacity
2026-01-25,80,10
2026-02-22,80,10
2026-03-29,80,10
2026-04-26,80,10
2026-05-31,80,10
```

Parse com `encoding/csv` da stdlib, **estrito**:

- `data` casa `^\d{4}-\d{2}-\d{2}$` e é data válida. Qualquer outra coisa é **erro fatal** com
  a linha nomeada. Isso é proteção concreta: se a operadora abrir o arquivo no Excel e salvar,
  as datas viram `25/01/2026` — e a ferramenta **quebra alto** em vez de importar cinco eventos
  com data errada. O runbook avisa para editar em editor de texto.
- capacidades são inteiros `> 0` (`BR-ALM-EVT-004` recusa zero).
- data repetida = erro fatal (qual das duas linhas vale não é adivinhável).

**Casamento com os eventos, conforme `Analyst.md` §Comportamento:**

| Situação | Comportamento |
|---|---|
| Alguma data de evento da planilha **sem** linha no CSV | **Recusa a importação do Almoço inteiro**, nomeando as datas sem capacidade, em pt-BR. Membros e Atendimento seguem normalmente. Nunca default, nunca cair no realizado |
| Arquivo ausente | Idem — a mensagem nomeia as 5 datas encontradas na planilha e mostra o CSV a criar |
| Linha no CSV para data que não é evento nenhum | **Aviso** no relatório (provável erro de digitação da data). Não impede a importação |
| Capacidade **menor** que o realizado | **Importa e avisa.** Acontece em 2 dos 5 eventos por construção (§R4). `meatRemaining` fica negativo — `BR-ALM-EVT-010` aceita |

A estrutura permanece **por evento** mesmo com os cinco valores iguais, como o `Analyst.md`
exigiu: `map[string]Capacidade` chaveado por `YYYY-MM-DD`, nunca uma constante global. A
uniformidade é circunstância desta carga, não propriedade do modelo.

A verificação é "existe par para esta data?", não "existe arquivo?" — a distinção importa
porque um CSV com quatro das cinco datas tem de falhar tão duro quanto um CSV ausente.

## D6 · Resolução de identidade e deduplicação

Roda **inteira em memória**, na fase 3, antes de qualquer escrita. Duas razões: `pessoaId` é
obrigatório em reserva (`BR-ALM-RSV-027`/AD-046) e em agendamento (P7), então nada de módulo
pode ser escrito antes; e agrupar antes de escrever é o que impede a mesma pessoa de virar
três documentos por aparecer em três arquivos.

**Derivadas — reuso obrigatório, terceira cópia proibida.**
`pessoas.FoldName` e `pessoas.CanonPhone` são **exportadas** (`pessoas/service.go:156` e `:166`)
e são as únicas fontes de `nameFold`/`phoneKey`. O repositório já tem uma segunda cópia no
`frontend/e2e/global-setup.ts`, com comentário explicando a armadilha; o importador **não cria
a terceira**. Derivada divergente não quebra nada visivelmente — só faz a busca por nome ou
telefone não encontrar a pessoa importada, que é o pior modo de falha possível num exercício
cujo objetivo é *olhar* para o dado.

**Escada de correspondência**, avaliada nesta ordem sobre todas as ocorrências dos três
arquivos (cada ocorrência carrega nome cru, telefone cru, origem e coordenada):

| # | Condição | Resultado |
|---|---|---|
| 1 | `CanonPhone` iguais e não-vazias | **Mesma Pessoa.** Inequívoco — telefone canônico igual é a evidência mais forte que estes arquivos oferecem |
| 2 | `FoldName` iguais **e** no máximo uma das ocorrências tem `phoneKey` não-vazia | **Mesma Pessoa.** O telefone da ocorrência que o tem vira o telefone da Pessoa |
| 3 | `FoldName` iguais **e** duas ou mais `phoneKey` distintas e não-vazias | **Pessoas separadas**, uma por `phoneKey`; as ocorrências sem telefone desse mesmo `FoldName` formam **uma** Pessoa adicional sem telefone. Todo o grupo entra no relatório como **candidato a mesclagem** |
| 4 | nenhuma das acima | Pessoa própria |

A regra 3 é a decisão que merece defesa: telefone diferente é **evidência contra** a
identidade, não a favor. E a assimetria de custo é clara — separar duas pessoas que eram uma
se conserta na ferramenta de mesclagem que já existe (`/pessoas/merge`, `BR-ACL-019`); fundir
duas pessoas que não eram é destrutivo e não tem desfazer. O `Analyst.md` §Excluídos é
explícito: o importador **sinaliza** candidatos, não decide.

**Precedência quando as origens divergem** (fecha o edge case do `Analyst.md` que a Fase 1
deixou para a Fase 2):

> **`membros.xlsx` > `atendimento.xlsx` > `almoco.xlsx`**, para `name` e para `phone` cru.

Razão, do mais cuidado para o menos: `membros` é o registro oficial da associação (ONCA),
mantido pela secretaria e o único com 100% de e-mail preenchido; `atendimento` é digitado
durante a sessão, com calma relativa; `almoco` é o mais improvisado dos três, e a própria
cobertura de telefone dele prova (`0` linhas em fevereiro, `3` em janeiro, 38-43 nos outros —
`Analyst.md` §Correções). A precedência é **declarada e fixa** — não alterna por execução — e
toda divergência entra no relatório **por coordenada**, nunca por conteúdo.

`nicknames` nasce `[]`. O importador não deriva apelido de grafia divergente: fazer isso seria
gravar como fato uma hipótese de matching que a própria escada acabou de classificar como
não-inequívoca.

**Candidatos a mesclagem — o que é reportado sem ser fundido:**

- todo grupo formado pela regra 3;
- pares de Pessoas distintas em que um `nameFold` é **prefixo** do outro (cobre `maria s` /
  `maria silva`, o exemplo do `Analyst.md`);
- pares de Pessoas distintas com **primeiro e último token** iguais no `nameFold` (cobre nome
  do meio presente de um lado só).

Heurística deliberadamente burra e explicável. O relatório traz o par de `pessoaId` recém-
criados e as coordenadas de origem — a dona decide na ferramenta que já existe.

**Determinismo:** os grupos são ordenados por `(nameFold, phoneKey)` antes da escrita, para que
duas execuções sobre um banco limpo produzam a mesma ordem de criação e os relatórios sejam
diffáveis. Os `pessoaId` continuam sendo auto-id do Firestore (mudam entre execuções); o que é
estável é a **ordem** e as contagens.

## D7 · Alvo vazio, registro de execução e reexecução

**Reexecução: exige alvo vazio.** Logo depois de `carga.Abrir` e **antes de abrir qualquer
arquivo**, a ferramenta faz uma query `Limit(1)` em cada uma das cinco coleções que escreve —
`pessoas`, `eventos`, `agendamentos`, `passes`, `membros`. Qualquer uma não-vazia aborta, com
mensagem pt-BR nomeando **quais** estão populadas e apontando para a seção de reset do runbook.

Por que esta saída e não "reconhecer o que já importou": reconhecer exigiria chave de
idempotência por linha, e linha de planilha não tem id estável — a chave teria de ser derivada
do **conteúdo** (nome + telefone + data), isto é, de dado pessoal, gravado num índice que
precisaria viver em algum lugar. A verificação de alvo vazio custa cinco leituras e não guarda
nada. Sem escape hatch: não existe `--forçar`, porque a terceira saída ("duplicar em silêncio")
é a única que o `Analyst.md` §Comportamento proíbe, e uma flag de força é o caminho até ela.

Consequência prática, que o runbook precisa dizer em voz alta: o seed sintético do
`frontend/e2e/global-setup.ts` popula `pessoas`. **Importar e rodar o e2e não convivem no mesmo
banco** — derrubar o emulador é o reset.

**Registro de execução** — coleção nova `importacoes`, um documento por execução, escrito em
**dois momentos**:

**Nunca em `--simular`** (R2-F7): uma simulação não escreve documento nenhum, em nenhum
destino. O rastro de uma simulação é o arquivo de conferência em `<dados>/relatorios/`.

| Momento | Campos |
|---|---|
| Início — **`tx.Create` com id determinístico, na mesma transação da verificação de alvo vazio** (§D3, R2-F2) | `status: "em-andamento"`, `iniciadoEm`, `destino` (`"emulador"` \| `"test-evinha"` \| `"producao"`), `versaoFerramenta` (SHA de `runtime/debug.ReadBuildInfo`), `arquivos: [{nome, tamanhoBytes, sha256}]`, `politicaGuardas` (as **quatro** BRs e a política efetiva de cada — sempre, inclusive quando é a default), `estadoAntes` (§D3 Barreira 6: contagem das 5 coleções + lista de coleções de topo), e, só em produção, `conferencia` (caminho + `sha256` do JSON de conferência) e `backup` (a URI declarada) |
| Fim | `status: "concluida"` \| `"interrompida"`, `terminadoEm`, `contagens` (por coleção), `recusas` (por motivo), `guardasSuspensas` (por BR), `candidatosMesclagem`, `colunasIgnoradas` (nomes) |

`politicaGuardas` é gravada **sempre**, e não só quando alguma guarda foi suspensa. É a diferença
entre um registro que responde "o que foi decidido nesta carga" e um que só responde quando
alguém se lembrou de decidir. Foi o pedido da dona traduzido em dado (§D4).

Escrever no início é o que faz a exigência do `Analyst.md` valer também quando o emulador cai
no meio: um banco em estado parcial fica com um documento `em-andamento` explicando de onde
aquilo veio. Um doc `em-andamento` órfão é, ele próprio, o sinal de que a carga não terminou.

`sha256` do arquivo é impressão digital, não conteúdo: não é reversível, e responde a pergunta
operacional "foi esta mesma planilha?" sem transcrever uma célula. `nome` é nome de arquivo,
não dado pessoal.

Estas duas escritas **não** são mutação de usuário e não geram audit próprio — são a
contabilidade da própria carga. O audit por linha continua vindo dos services (§Abordagem 1).

## D8 · Relatório — mecanismo de "coordenada, nunca conteúdo"

O `Analyst.md` §Privacidade declara a regra; esta seção é o **mecanismo**, porque invariante
declarado sem mecanismo é dívida invisível (L-015).

**Tipo único de ocorrência, construtor único:**

```go
// Coordenada localiza uma linha SEM descrever o que há nela.
type Coordenada struct {
    Arquivo string // "almoco.xlsx"
    Aba     string // "31 de maio"
    Linha   int    // 1-based, como o Excel mostra
    Coluna  string // "D" ou "" — letra, nunca cabeçalho traduzido, nunca valor
}

// Ocorrencia é a ÚNICA forma de o importador dizer que algo deu errado. Não tem
// campo para valor de célula, e é por isso que ele não vaza: não há onde pôr.
type Ocorrencia struct {
    Coord  Coordenada
    Motivo string // texto pt-BR de conjunto FECHADO (ver abaixo)
    BR     string // "BR-AF-AGD-002" ou ""
}
```

**Motivo vem de conjunto fechado.** Duas origens, as duas seguras:

1. Constantes `motivoX` do próprio pacote `importacao` (ex.: `"quantidade fracionária não
   decompõe em adulto e infantil"`).
2. `*HTTPError.Message` dos services — que são strings **estáticas** em pt-BR, exatamente o que
   a operadora veria na tela. *Verificação obrigatória do Coder (passo em `tasks.md`):* grep em
   `almoco`/`atendimento`/`membros`/`pessoas` confirmando que nenhum `HTTPError.Message`
   interpola valor vindo do payload. Se algum interpolar, aquele erro é mapeado por uma tabela
   de motivos e o texto do service não é ecoado.

**O teste que fecha o buraco** (`redacao_test.go`, sem emulador): monta uma planilha de fixture
em que **todo** valor textual é uma sentinela única (`ZZSENTINELA-0001`…), roda o pipeline
inteiro de parse + resolução de identidade + renderização de relatório, e afirma que **zero**
sentinelas aparecem no relatório renderizado, em qualquer `err.Error()` devolvido, e no
documento de `importacoes`. É o único teste da suíte que prova uma regra de privacidade em vez
de descrevê-la.

**Onde o relatório sai:** stdout (sumário agregado) **e**
`<dados>/relatorios/importacao-<YYYY-MM-DDTHH-MM-SS>.md`, onde `<dados>` é o valor efetivo de
`--dados` **resolvido contra `--raiz`** (§D1, R1-B5) — nunca um caminho relativo ao CWD, e
nunca um caminho fixo independente de `--dados`. Dentro da área ignorada, como o `Analyst.md`
§Comportamento exige de todo artefato em disco — e coberto pela camada 1 do `.gitignore`
(`/dados-reais/`, **ancorada na raiz**: é justamente por isso que o caminho tem de sair da
raiz, e não do CWD). A ferramenta **cria** o diretório `relatorios/` se não existir, e recusa
escrever qualquer artefato fora da árvore de `<dados>` — checado em caminho absoluto
resolvido, não por prefixo de string. O JSON de conferência (§D3, Barreira 3) segue a mesma
regra e o mesmo diretório.

**Seções do relatório:** contagens por coleção · recusas por (arquivo, aba, motivo) com a lista
de números de linha · guardas suspensas e quantas linhas cada uma **teria** recusado ·
candidatos a mesclagem (pares de `pessoaId` + coordenadas) · colunas sem destino, **por nome de
cabeçalho** (cabeçalho é contrato de integração, `Analyst.md` §R11) · linhas de template
puladas, contadas como "não-linha", nunca como recusa · avisos (capacidade abaixo do
realizado; data de capacidade sem evento; divergência de telefone entre origens).

Nenhuma listagem nominal em lugar nenhum. `Agendamento.Notes` é importado para o documento e
**nunca** aparece no relatório, no log ou em mensagem de erro — nem truncado (`Analyst.md`
§R14). Regra de código: o campo `notes` não tem caminho até `Ocorrencia`, porque `Ocorrencia`
não tem onde recebê-lo.

## D9 · Gate de commit de planilha (lefthook)

Fecha o item `pendente` do `Delta.md` §MODIFICADO e a mitigação 2 do `Analyst.md` §Riscos.
O `.gitignore` de duas camadas já está instalado e testado, mas é **silencioso** e `git add -f`
o atravessa sem avisar.

**Dois comandos, não um** _(R1-B6 — a primeira redação tinha um comando só, com glob de
planilha, e ao mesmo tempo exigia que o script recusasse **qualquer** arquivo sob
`dados-reais/`. As duas coisas não cabem no mesmo comando: o lefthook filtra `{staged_files}`
pelo `glob` **antes** de invocar o script, e pula o comando inteiro quando nada casa. Um
`credencial.json`, um `LEIA-ME.md` ou um relatório `.md` forçado com `git add -f` de dentro de
`dados-reais/` nunca chegaria ao script — que é exatamente o buraco que §R11 levanta para a
credencial de produção)_:

```yaml
# lefthook.yaml, pre-commit — falha barata primeiro
    planilhas:
      glob: "*.{xlsx,xlsm,xls,xlsb,csv,tsv,ods}"
      run: node scripts/no-planilhas.mjs --extensao {staged_files}

    area-de-dados:
      # SEM glob, de propósito: recebe TODOS os staged e recusa os que estão sob
      # qualquer segmento dados-reais/, em qualquer profundidade, qualquer extensão.
      run: node scripts/no-planilhas.mjs --area {staged_files}
```

`scripts/no-planilhas.mjs` (mesmo idioma dos três hooks `.mjs` que já existem em
`.claude/hooks/`): recebe os arquivos staged, imprime mensagem pt-BR explicando **por que**
(dado pessoal, `gitleaks` não cobre, `.xlsx` é ZIP binário) e sai com código 2. O modo
`--area` recusa **qualquer** arquivo cujo caminho contenha um segmento `dados-reais/`,
independentemente de extensão e de profundidade — a pasta inteira é área de dado real, esteja
ela na raiz ou não (§D1, R1-B5).

**Ordem dos comandos:** o `lefthook.yaml` atual não usa `parallel` no `pre-commit` e o
comentário do topo diz que a sequência é deliberada. A posição no YAML **não** é garantia de
ordem em toda versão do lefthook; se a ordem importar de fato (falhar barato antes de
`gofmt` reescrever arquivo), usar `priority:` explícito em vez de confiar na posição. Se não
importar, não afirmar que importa.

O gate alcança o `git add -f` porque o arquivo forçado **está** staged, e é sobre os staged que
o lefthook opera. Se um `.csv` legítimo precisar existir um dia, ele vira exceção **nomeada**
no script, com justificativa, exatamente como o `.gitignore` já pede.

**Buraco residual, declarado e não fechado:** o hook só existe em clone que rodou
`lefthook install`, e o incidente de 2026-08-15 (`L-013`) prova que um clone sem isso é
indistinguível de um com. O `lefthook install` vive no `just setup`; o gate herda essa garantia
e o mesmo buraco. Registrado no runbook, não bloqueia a feature.

## Contrato de CLI

**Não há contrato de API.** Nenhuma rota Chi nova, nenhum handler, nenhuma mudança em
`cmd/server/main.go`, nenhum CORS afetado, nenhuma env var nova em `backend/.env.example`.
O `Analyst.md` §Excluídos é explícito: endpoint HTTP de importação é não-objetivo (uma rota que
aceita arquivo e escreve em massa é superfície de ataque permanente para um problema de uma vez
só). O contrato desta feature é de **linha de comando**:

**Destino — exatamente uma das três, e nunca por dado de ambiente:**

| Flag | Destino | Pré-requisitos |
|---|---|---|
| _(nenhuma)_ | **Emulador** (default) | `FIRESTORE_EMULATOR_HOST` setada; ausente = erro fatal |
| `--nuvem` | **`test-evinha` na nuvem** | var de emulador **ausente** + frase digitada (§D3) |
| `--producao` | **`evinha-6fc89`** | as **seis barreiras** do §D3 |

`--nuvem` e `--producao` juntas = erro fatal. Nenhuma das duas tem recipe no `justfile` (§D1).

**Demais flags:**

| Flag | Default | Efeito |
|---|---|---|
| `--raiz <dir>` | `.` | Raiz contra a qual `--dados` e `--capacidades` são resolvidos. A recipe do `justfile` passa `{{justfile_directory()}}` porque roda com CWD em `backend/` (§D1, R1-B5) |
| `--dados <dir>` | `dados-reais` | Pasta das planilhas, **resolvida contra `--raiz`**. É também a raiz de todo artefato de saída: `<dados>/relatorios/` (§D8) |
| `--capacidades <arq>` | `<dados>/capacidades.csv` | Capacidade por evento (§D5) |
| `--simular` | `false` | Lê, resolve identidade e **emite o relatório sem escrever nada**. Não dispensa verificação de destino nem de alvo vazio. **"Nada" inclui o documento de `importacoes`** _(R2-F7: §D7 mandava gravá-lo "logo após a verificação de alvo vazio", sem ressalva, e o §Contrato dizia que `--simular` não escreve — em `--producao --simular` isso decidia se a conferência deixa rastro no banco real. Decisão: não deixa. A conferência é um arquivo em `<dados>/relatorios/`, e o único vestígio de uma simulação é ele)_ |
| `--guardas-de-data <politica>` | `aplicar` | `aplicar` \| `suspender` para as quatro de uma vez (§D4). **Recusado com `--producao`** — ver abaixo |
| `--guarda-de-data <BR>=<politica>` | — | Repetível, por regra; vence o anterior. BR desconhecida = erro fatal |
| `--conferido <arq>` | — | **Obrigatória** com `--producao` sem `--simular`: o JSON da simulação (§D3, Barreira 3) |
| `--backup <uri>` | — | **Obrigatória** com `--producao` sem `--simular`. Registrada, **não verificada** — a ajuda diz isso com todas as letras (§D3) |

**Em produção, `--guardas-de-data` (a forma coletiva) é recusada.** Suspender uma guarda no banco
real exige nomeá-la, uma a uma, com `--guarda-de-data BR-XXX=suspender`. Cada regra suspensa é
uma decisão, e uma decisão de cada vez é o que a operadora tem de conseguir defender depois. A
forma coletiva continua disponível nos dois destinos de teste, onde o custo de errar é um reset.

`--simular` não estava no `Analyst.md` e é acréscimo desta fase. Justificativa: o objetivo 1 da
feature é *descobrir* quantas linhas cada regra recusa, e descobrir isso custaria uma carga
inteira mais um reset. Com `--simular` a operadora vê o relatório antes de escrever. Não relaxa
nenhuma proteção — é estritamente menos poderoso que a execução normal, e com `--producao`
deixou de ser conveniência: é **pré-condição** (§D3, Barreira 3).

**Confirmação, por destino:**

- `--nuvem`: a ferramenta imprime o que vai acontecer e lê de `stdin` a frase exata
  `subir dados reais para test-evinha`.
- `--producao`: **não** é frase fixa. É o desafio derivado daquela carga (§D3, Barreira 4):
  `escrever <N> documentos em evinha-6fc89 · ultimo evento <YYYY-MM-DD>`.

Não há flag que substitua a digitação em nenhum dos dois. Flag é intenção, digitação é atenção.

**Exit codes:** `0` sucesso (mesmo com recusas — recusa é achado, não falha) · `1` erro fatal
antes de escrever (destino, credencial, conferência inválida ou vencida, alvo não-vazio,
capacidade faltando, cabeçalho divergente, desafio errado) · `2` interrompida no meio (estado
parcial; o doc `importacoes` fica `interrompida`).

**Um exit code `1` nunca deixou nada escrito.** É invariante do desenho, não coincidência: todas
as verificações caras acontecem antes da fase 4 do fluxo (§Abordagem), e a fase 4 é a primeira
que escreve.

## Modelo de dados Firestore

**Nenhuma coleção existente muda de shape.** O importador escreve exatamente os documentos que
os services já escrevem, pelas mesmas funções (`PessoaData`, `eventoData`, `reservaData`,
`agendamentoData`, `passeData`, `MembroData`).

**Uma coleção nova: `importacoes`** (§D7). Sem índice composto — a ferramenta nunca a consulta
com filtro; o SPA nunca a lê.

**`firestore.rules`: sem mudança.** O arquivo casa caminhos específicos e não tem `match
/{document=**}` permissivo; `importacoes` cai no deny-all default, que é o correto — o SPA não
lê essa coleção e toda escrita vem do Admin SDK, que ignora rules. *Passo de verificação em
`tasks.md`:* confirmar a ausência de catch-all antes de declarar "sem mudança".

**`firestore.indexes.json`: sem mudança.** Nenhuma query nova com filtro composto.

**Mapeamento planilha → coleção** (cabeçalhos e enums estruturais apenas — nenhum valor de
célula de dado pessoal; ver `Analyst.md` §Esquema descoberto para a evidência de cada linha):

| Origem | Destino | Notas |
|---|---|---|
| `membros.xlsx` · `Master member list` | `pessoas` + `membros` | `Data membro desde` só tem ano → `dataRegistro = YYYY-01-01` (R6: só o ano é lido pelo sistema). `Endereço Completo` está 0% preenchida. `Email` é chave de junção **em memória**, descartada ao fim (R2) |
| `membros.xlsx` · `Payment  History` | `membros/{id}.renovacoes[]` | Casada com a aba anterior **pelo e-mail**. `BR-MBR-004` continua valendo: renovar o ano de registro é duplicata → recusa contada |
| `membros.xlsx` · `Form Responses 1` | — | Aba inteira fora de escopo. As 25 colunas de consentimento entram no relatório como "colunas ignoradas", por nome |
| `almoco.xlsx` (5 abas) | `eventos` + `eventos/{id}/produtos` + `eventos/{id}/reservas` | Data do evento vem do **cabeçalho da coluna A**; preços da **linha 2**; a linha 3 é meio cabeçalho, meio rodapé de totais e é pulada |
| `atendimento.xlsx` · `AF 2026` | `pessoas` + `agendamentos` | **Cabeçalho real na linha 2.** `Atendente` é herdado da linha de cima até trocar; a `Pessoa` dele é criada, mas `actualVolunteerPessoaId` fica **vazio** (R8) |
| `atendimento.xlsx` · `Passe 2026` | `pessoas` + `passes` | Matriz de presença, **cabeçalho real na linha 3**; cada `1` vira um `Passe` avulso (`prescricaoId=""`, `appointmentId=""` — `BR-AF-PSS-010`). **Nenhuma `Prescricao` é criada** |

**Detalhe do Almoço que o Coder precisa antes de escrever a primeira reserva:** `CreateReserva`
lê `eventos/{id}/produtos/{produtoId}` e devolve 404 se o produto não existir. As colunas I-M
(`Doce`, `Other`, `Agua`, `Refri`, `Guaraná`) são `ProductItem`s. Então, por evento, **depois**
de `CreateEvento` e **antes** das reservas: listar os produtos do evento (o `CreateEvento` já
copia as bebidas do evento mais recente — `BR-ALM-EVT-006` — então o 2º ao 5º evento herdam
com **ids próprios**), montar o mapa `nome → produtoId` **daquele evento**, e criar via
`CreateProduto` só os que faltarem. Nunca reusar id de produto entre eventos.

Mapeamento de coluna para o modelo de reserva, conforme `Analyst.md` §Correções:

| Coluna | Destino |
|---|---|
| A `Contato` | `pessoas/{id}.phone` (cru; `phoneKey` por `CanonPhone`, `""` se não canonizar) |
| B `Nome` | `pessoas/{id}.name` |
| C (sem rótulo) | `ok` → `checkedInAt` = data do evento 12:00 Toronto (§D4) · `NAO` → nulo · `Canc` → **recusa** |
| D `Nota` | `here` → categoria `adulto` · `to go` + prato → categoria `takeout-completo` (`BR-ALM-EVT-023`) |
| E/F/G `Trad`/`Veg`/`Simples` | `ReservaItem.Type` = `tradicional`/`vegana`/`simples`; quantidade fracionária → **recusa** (R13) |
| H `Pote` | categoria `pote` |
| I-M produtos | `ProductItem` (`produtoId` do mapa do evento; `name`/`price` são snapshot do servidor) |
| N `Extra /` | `ExtraCharge`, em centavos |
| O `A pagar` | **não importado** — derivado (`RSV-009`), e é a fórmula que identifica linha de template |
| P/Q/R | `Payments` via `RegisterPayment`, métodos `dinheiro`/`square`/`etransfer` (`BR-ALM-RSV-011`) |
| T..X | **fora de escopo** (R7) — só totais; `FundoCaixa*` exige contagem por denominação |

## Smoke end-to-end (Playwright)

**Aplica? Não.** Sem smoke e2e — a feature não toca fluxo de browser: é binário de linha de
comando, sem rota SvelteKit, sem guard de papel novo, sem mudança de navegação do hub. O
`Analyst.md` §Regras registra explicitamente "mobile vs desktop: não se aplica — o processo não
tem superfície de UI", justamente para a Fase 2 não inventar tela.

Contrapartida, e é ela que dá a cobertura de fluxo real: o teste de integração contra o
emulador (§Plano de testes) percorre o pipeline inteiro fim-a-fim e afirma o estado resultante
no Firestore. É o análogo do smoke para uma ferramenta sem browser.

**Nota operacional para o runbook, não para o teste:** importar e rodar o e2e **não convivem no
mesmo banco** (§D7 — o `global-setup.ts` popula `pessoas`, e a carga exige alvo vazio).

## Plano de testes

Segue `.claude/conventions/testing.md`: unidade **nunca** depende do emulador; integração em
`*_integration_test.go` com cliente de `testsupport.NewClient(t)`.

**Fixtures — construídas em código, nunca commitadas.**
Os testes do parser **geram** os `.xlsx` de fixture com `excelize`, em `t.TempDir()`, com nomes
obviamente inventados (`Fulana de Tal`, `Beltrano Testes`) e telefones de faixa de teste. Não
existe um único arquivo binário de fixture no repositório. Isto não é preferência de estilo: é
o que fecha estruturalmente o vetor 5 do `Analyst.md` §Riscos ("copiei três linhas pra testar o
parser"). Não há onde colar três linhas reais, porque não há arquivo de fixture para editar.
Como efeito colateral, as fixtures reproduzem o **layout de grade** (data no cabeçalho da
coluna A, preços na linha 2, linha 3 híbrida, linhas de template) — o que torna o teste uma
descrição executável do formato, ao lado da prosa do runbook.

**O seam que torna as Barreiras 5 e 6 testáveis sem emulador** _(R2-F3 — a Round 1 criou o
passo de teste e não disse **como**, o que devolveria a barreira estrutural ao estado de não
ter teste, que é a recorrência literal de R1-B4)_. `verificarAlvo` precisaria de um
`*firestore.Client` concreto, `Limit(1)` e `Collections(ctx)` — nada disso é mockável.
Então a decisão de estado do alvo é separada da leitura dele:

```go
// em internal/importacao — interface MÍNIMA, com as duas perguntas que as
// Barreiras 5 e 6 fazem, e nada mais.
type SondaDeAlvo interface {
    ColecaoVazia(ctx context.Context, nome string) (bool, error)
    ColecoesDeTopo(ctx context.Context) (map[string]int, error)
}
```

- `sondaFirestore` é o adaptador fino sobre `*firestore.Client` — sem decisão, só as duas
  queries. Exercitado pelo teste de **integração** (§Plano de testes, ponto 10).
- `verificarAlvo(ctx, SondaDeAlvo, destino) (estadoAntes, error)` carrega **toda** a decisão:
  quais coleções têm de estar vazias, a allowlist de produção, a ordem das mensagens. É pura
  em relação a I/O e o teste do passo 31b usa um fake de struct — **sem emulador, sem
  bufconn**, seguindo `testing.md` §1 (unidade nunca depende do emulador).
- Precedente alternativo, se algum dia o adaptador precisar de teste próprio:
  `backend/internal/pessoas/chain_test.go` monta um servidor Firestore falso sobre bufconn.
  Não é necessário aqui, e é caro — o fake de interface cobre o que importa.

**Unidade (sem emulador, `nil` client onde couber):**

| Alvo | O que prova |
|---|---|
| `carga.Abrir` (teste) | recusa sem `FIRESTORE_EMULATOR_HOST`; recusa `--nuvem` **com** a var setada; recusa `--nuvem` sem a frase exata; nunca lê `FIREBASE_PROJECT_ID` (o teste seta a var para um valor bobo e afirma que o destino não muda); **`Abrir` nunca devolve destino de produção**, com nenhuma combinação de `Opcoes` |
| **`carga.AbrirProducao`** — **o bloco de teste mais importante da suíte** | recusa com var de emulador setada (B1) · recusa sem `EVINHA_CREDENCIAL_PRODUCAO` e **não cai em ADC** (B2) · recusa sem `--conferido` · recusa conferência de destino de teste · recusa conferência com mais de 60 min · **recusa conferência com idade negativa** (R1-W4) · recusa quando um dos 4 `sha256` diverge · recusa quando a política de guardas difere da conferida (B3) · recusa desafio errado, inclusive por espaço a mais (B4) · recusa `--guardas-de-data` coletiva · recusa sem `--backup` |
| **Barreiras 5 e 6 — `importacao.verificarAlvo`** (R1-B4: vivem no orquestrador, não em `producao.go`, e não tinham teste próprio em lugar nenhum) | **uma coleção por teste**: cada uma das cinco não-vazia aborta, nomeando **aquela** coleção · as cinco vazias passam · **em `--producao`**, coleção de topo não-vazia fora da allowlist aborta nomeando-a (R1-W6) · `users`/`audit`/`importacoes` não-vazias **não** abortam · nos dois destinos de teste a allowlist não se aplica · `estadoAntes` registra contagem das cinco **e** a lista de coleções de topo com contagem · **nada foi escrito** em nenhum caminho de aborto |
| **coerência token × client** (R1-W7) | `Executar` com um `Autorizacao` de teste e um client de produção (e o inverso) é **erro fatal antes da fase 4**; `destino` gravado no doc de `importacoes` vem de `carga.DestinoDe`, nunca das flags |
| **resolução de caminho** (R1-B5) | `--dados` e `--capacidades` resolvem contra `--raiz`, não contra o CWD (teste roda com `os.Chdir` para um diretório qualquer e afirma que o alvo não muda) · o relatório sai em `<dados>/relatorios/` · tentativa de escrever artefato fora da árvore de `<dados>` é recusada |
| `Politica` | zero value devolve `Aplicar` para qualquer BR (**default seguro por ausência**); BR desconhecida na flag = erro fatal; **`Politica{}.Suspensa(qualquer)` devolve `false` sem entrar em panic com `obs` nil** (R1-B2 — é o caminho do binário do servidor, e com a forma canônica do §D4 ele passa a ser exercitado em toda recusa de produção); `Suspensa` avisa o `Observador` exatamente uma vez por chamada, e **só quando a regra está suspensa** |
| **ordem dos operandos do desvio** (R1-B1) | teste de mesa por BR: com a guarda **suspensa** e a condição verdadeira, o contador do `Observador` incrementa **1**; com a guarda suspensa e a condição **falsa**, incrementa **0**. É o teste que prova que a condição continua sendo avaliada — o `&&` invertido faria os dois casos darem 0 e o teste passaria despercebido sem o segundo caso |
| `Autorizacao` | interface selada — nenhum tipo de fora do pacote a implementa; `DefinirPoliticaDeData(nil, …)` entra em panic; **`carga.DestinoDe` devolve `"emulador"`/`"test-evinha"`/`"producao"` conforme a função que emitiu o token** (R1-W7) |
| parser de cada planilha | cabeçalho na linha certa (1 / 2 / 3, por arquivo); coluna ausente ou renomeada → **recusa da aba inteira antes de qualquer escrita**, nomeando a coluna; linha de template reconhecida como **não-linha**, não como recusa; linha de totais pulada |
| `normalizarData` | serial do Excel · texto `dd/MM/yyyy` · texto sem zero à esquerda · data-hora com fuso → todos para ISO `YYYY-MM-DD`; **ambíguo → recusa**, nunca adivinhação |
| `paraCentavos` | decimal exato → int; o que não converte exato → **recusa** (arredondar dinheiro em silêncio é o pior default) |
| capacidades CSV (§D5) | data fora do formato → fatal; capacidade ≤ 0 → fatal; data repetida → fatal; evento sem par → recusa do Almoço nomeando as datas; par sem evento → aviso |
| escada de identidade (§D6) | as 4 regras, uma a uma; precedência `membros > atendimento > almoco`; grupo da regra 3 vira candidato a mesclagem, não fusão; determinismo da ordem |
| **`redacao_test.go`** | **o teste das sentinelas** (§D8): zero valor de célula no relatório, em `err.Error()` ou no doc de `importacoes` |
| observador de guarda suspensa | contador incrementa uma vez por linha que a guarda **teria** recusado |
| **regressão de produção** | um `Service` construído por `NewService(fs)` — sem política instalada, que é o que `cmd/server/main.go` faz — **continua recusando** as quatro situações: evento com data passada, escrita em evento fora dos 90 dias, walk-in antigo, passe fora da janela. É o teste que prova que a feature não afrouxou o sistema para ninguém |

**Integração (emulador, `importacao_integration_test.go`):** uma execução completa do pipeline
sobre as fixtures sintéticas, afirmando no Firestore:

1. mesma pessoa nas três planilhas → **um** doc em `pessoas`, três referências por `pessoaId`;
2. `pessoas.roles == {}` em **toda** pessoa importada, inclusive na Pessoa do ator sintético e
   nas dos atendentes;
3. reserva e agendamento **sem** `name`/`contact`/`phone` persistidos (o invariante do catálogo
   central — AD-046, `BR-MBR-009`, `BR-ALM-RSV-027`) e **com** `pessoaId` não-vazio;
4. evento com data no passado **existe** (guarda suspensa) e `meatRemaining` reflete
   `capacidade − realizado`, inclusive **negativo** quando a fixture força overbooking;
5. `checkedInAt` = data do evento, não a data de execução do teste;
6. agendamento sem horário e não walk-in é **recusado** (`BR-AF-AGD-002`) e **contado**;
7. passe avulso com `prescricaoId == ""` e `appointmentId == ""`; nenhuma `Prescricao` criada;
8. um doc de `audit` por linha importada (AD-002 pelo caminho dos services);
9. um doc em `importacoes` com `status: "concluida"` e as contagens batendo com o relatório;
10. **segunda execução sobre o mesmo banco aborta** por alvo não-vazio, sem escrever nada.

O ponto 10 é o que prova a decisão §D7 em vez de descrevê-la.

**Comandos:** `just be` (vet + test) para a suíte rápida; `just test-emu` para a integração com
o emulador de pé. O CI já roda com `EVINHA_REQUIRE_EMULATOR=1`, então um teste de integração
que pule vira falha — não há verde falso.

## Runbook

**`.claude/procedures/IMPORTACAO_DADOS_REAIS.md`**, no formato de `DATA_RESET_P5.md`
(cabeçalho `> Runbook [MANUAL]` + spec de origem + seções). Conteúdo:

1. **Por que a ferramenta existe** e os **três destinos**, com a assimetria explicada: emulador é
   o dia a dia; `test-evinha` é raro; **produção acontece uma vez, no lançamento**, e custa seis
   barreiras (§D3). Dizer aqui, em voz alta, que a ferramenta popula banco de produção **vazio** e
   nunca sobrescreve banco vivo — é a garantia que a operadora precisa carregar na cabeça.
2. **Pré-requisitos** — `mise install`, `just setup` (o `lefthook install` é o que instala o
   gate de commit; sem ele o gate não existe e o clone é indistinguível de um com — `L-013`),
   emulador de pé (`just emulators`).
3. **Preparar a pasta** — os três `.xlsx` em `dados-reais/`, com os nomes esperados; o
   `LEIA-ME.md` que já está lá.
4. **Preparar `capacidades.csv`** — o CSV literal a colar (§D5), com o aviso de **editar em
   editor de texto, não no Excel** (salvar no Excel vira `25/01/2026` e a ferramenta quebra
   alto, de propósito).
5. **Ensaiar** — `just importar --simular`. Ler o relatório antes de escrever.
6. **Rodar contra o emulador** — `just importar`. O que esperar no sumário, com os números que
   a Fase 1 já mediu: 45 recusas de `BR-AF-AGD-002` (24% dos atendimentos), 2 eventos com
   `meatRemaining` negativo, 4 linhas com `Canc`/fracionária, 128+88 linhas de template.
   **Recusa não é falha** — é o achado que a feature existe para produzir.
7. **Rodar contra `test-evinha` na nuvem** — comando cru (**não** `just`, e a seção explica por
   quê: o `export` do `justfile` apontaria para o emulador), com a variável de emulador
   removida do ambiente e a frase de confirmação transcrita. Avisar que a partir daqui **dado
   pessoal real sai da máquina** (`Analyst.md` §Riscos, vetor 10).
8. **Rodar contra PRODUÇÃO — seção própria, no formato de `DATA_RESET_P5.md`**, que é o runbook
   do repositório para operação destrutiva em prod. Deve conter, nesta ordem:
   - **Pré-requisitos de autorização:** decisão da dona no momento, nunca por inferência de que
     "já é hora"; confirmação de que ninguém está usando o sistema.
   - **Pré-requisitos técnicos:** credencial em `EVINHA_CREDENCIAL_PRODUCAO` (arquivo de service
     account, fora do repositório e fora de `dados-reais/`); `FIRESTORE_EMULATOR_HOST` removida
     do ambiente; export do Firestore feito, com a URI em mãos.
   - **Passo 1 — conferência:** `--producao --simular`. O comando cru, e o que ler no relatório.
   - **Passo 2 — leitura do relatório, por uma pessoa, antes de qualquer escrita.** As perguntas
     a fazer: as contagens fazem sentido? as recusas são as esperadas? alguma guarda foi
     suspensa e por quê? os candidatos a mesclagem foram olhados?
   - **Passo 3 — execução:** `--producao --conferido <json> --backup <uri>`, dentro dos **60
     minutos** da conferência, e o desafio a digitar de volta.
   - **O que fazer se abortar** em cada uma das seis barreiras, com a mensagem de erro de cada
     uma e o conserto. Uma barreira que aborta é a ferramenta funcionando.
   - **Depois:** conferir o documento de `importacoes`, atribuir papéis pelo painel de admin
     (nenhuma pessoa importada tem papel), olhar os candidatos a mesclagem.
9. **Reset** — como esvaziar o banco **de teste** para reexecutar; e o aviso de que importar e
   rodar o e2e não convivem no mesmo banco (§D7). **Não há procedimento de reset para
   produção neste runbook**, e a omissão é deliberada: apagar dado de produção é a operação de
   `DATA_RESET_P5.md`, com autorização própria.
10. **Ler o relatório** — onde ele fica (`dados-reais/relatorios/`), o que cada seção significa,
    e o que fazer com os candidatos a mesclagem (`/pessoas/merge`) e com os atendentes que
    precisam de papel (painel de admin, por gente, com audit).
11. **Higiene** — nunca colar trecho do relatório em PR, issue, mensagem de commit ou prompt;
    coordenada sim, conteúdo nunca. O que fazer se um `.xlsx` for commitado por engano. E a
    credencial de produção **nunca** dentro do repositório, nem em `dados-reais/`.
12. **O que esta ferramenta não é** — não apaga dado (`DATA_RESET_P5.md`), não mescla duplicatas
    (`/pessoas/merge`), não concede papel (painel de admin), não corrige planilha (a correção
    acontece na planilha, pela dona).

## Arquivos a criar

| Arquivo | Propósito |
|---|---|
| `backend/internal/carga/carga.go` | `Autorizacao` (interface selada), `Opcoes`, `FraseConfirmacao`, `Abrir` (teste), `Politica`, `Regra`, `Observador` (§D3/§D4). **O identificador de produção não aparece neste arquivo** |
| `backend/internal/carga/producao.go` | `projetoProducao`, `CredencialEnv`, `OpcoesProducao`, `Conferencia`, `AbrirProducao` — as seis barreiras (§D3). Arquivo separado para que todo diff que toque produção seja visivelmente um diff de produção |
| `backend/internal/carga/carga_test.go` | Recusas do caminho de teste; `FIREBASE_PROJECT_ID` ignorada; `Abrir` nunca devolve produção; `Politica` com default seguro |
| `backend/internal/carga/producao_test.go` | As seis barreiras, uma a uma — o bloco de teste mais importante da suíte (§Plano de testes) |
| `backend/internal/importacao/coordenada.go` | `Coordenada`, `Ocorrencia`, constantes de motivo — o tipo que não tem onde guardar conteúdo (§D8) |
| `backend/internal/importacao/planilha.go` | Abertura de `.xlsx` (excelize, `RawCellValue`), `normalizarData`, `paraCentavos`, leitura de cabeçalho contratual |
| `backend/internal/importacao/planilha_test.go` | Datas mistas, dinheiro que não converte exato, cabeçalho divergente |
| `backend/internal/importacao/capacidades.go` | Parse estrito do CSV, casamento com as datas de evento (§D5) |
| `backend/internal/importacao/capacidades_test.go` | Os 5 modos de falha da tabela do §D5 |
| `backend/internal/importacao/almoco.go` | Parser das 5 abas → eventos, produtos, reservas, pagamentos, check-ins |
| `backend/internal/importacao/almoco_test.go` | Grade → modelo; template como não-linha; `Canc`/`NAO`; fracionária |
| `backend/internal/importacao/atendimento.go` | Parser de `AF 2026` (cabeçalho na linha 2, atendente herdado) e de `Passe 2026` (matriz, cabeçalho na linha 3) |
| `backend/internal/importacao/atendimento_test.go` | Faixas de horário 12h → 4 slots; status na coluna errada; matriz → passes avulsos |
| `backend/internal/importacao/membros.go` | Parser das 3 abas; junção por e-mail em memória; `dataRegistro = YYYY-01-01` |
| `backend/internal/importacao/membros_test.go` | Junção por e-mail; pagante sem membro; renovação do ano de registro |
| `backend/internal/importacao/identidade.go` | Escada de correspondência, precedência de origem, candidatos a mesclagem (§D6) |
| `backend/internal/importacao/identidade_test.go` | As 4 regras + precedência + determinismo |
| `backend/internal/importacao/relatorio.go` | Agregação, renderização em pt-BR, escrita em `dados-reais/relatorios/` |
| `backend/internal/importacao/redacao_test.go` | **O teste das sentinelas** (§D8) |
| `backend/internal/importacao/conferencia.go` | Emissão e revalidação do JSON de conferência: `sha256` das 4 entradas, idade, destino, política, geração do desafio (§D3, Barreiras 3-4) |
| `backend/internal/importacao/conferencia_test.go` | Cada motivo de recusa da revalidação, isolado |
| `backend/internal/importacao/executar.go` | Orquestração das 5 fases; alvo vazio; `estadoAntes`; ator sintético; doc `importacoes` |
| `backend/internal/importacao/importacao_integration_test.go` | Os 10 pontos do §Plano de testes, contra o emulador |
| `backend/cmd/importar/main.go` | Flags, confirmação digitada, exit codes |
| `scripts/no-planilhas.mjs` | Gate de pre-commit contra arquivo de planilha (§D9) |
| `.claude/procedures/IMPORTACAO_DADOS_REAIS.md` | Runbook de operação (§Runbook) |

## Arquivos a modificar

| Arquivo | Mudança |
|---|---|
| `backend/go.mod` / `go.sum` | `github.com/xuri/excelize/v2 v2.11.0` (§D2) |
| `backend/internal/almoco/service.go` | Campo `politica carga.Politica` + `DefinirPoliticaDeData`; desvio de `BR-ALM-EVT-002` em `CreateEvento:185` |
| `backend/internal/almoco/produto_service.go` | `checkEditWindow` vira método do `Service`; desvio de `BR-ACL-014` |
| `backend/internal/almoco/reserva_service.go` | **8 sítios** de `checkEditWindow` acompanham a mudança de assinatura; `SetCheckinEm` (§D4) |
| `backend/internal/almoco/split_service.go` | 1 sítio de `checkEditWindow` |
| `backend/internal/atendimento/service.go` | Campo `politica` + `DefinirPoliticaDeData`; desvio de `BR-AF-AGD-004` no ramo `Walkin` (`:498-507`) |
| `backend/internal/atendimento/passe_service.go` | Desvio de `BR-AF-PSS-011` no sítio de chamada `RegistrarPasse:142` — `ValidateSessionDate` **fica intacta** |
| `lefthook.yaml` | Comando `planilhas` no `pre-commit`, antes de `gofmt` (§D9) |
| `justfile` | Recipe `importar` (§D1) |
| `.claude/hooks/emulator-guard.mjs` | `cmd/(server\|importar)`, com exceção para `--nuvem` **ou `--producao`** — as duas exigem a var **ausente**, por construção (§D3) |
| `.claude/conventions/testing.md` | Uma linha: importar e rodar e2e não convivem no mesmo banco |
| `docs/business-rules/almoco-fraterno/eventos.md` (`EVT-002`), `.../controle-de-acesso.md` (`ACL-014`), `.../atendimento-fraterno/agendamentos.md` (`AGD-004`), `.../passes-e-prescricoes.md` (`PSS-011`) | **Uma nota por BR** dizendo que existe um caminho de carga em que ela é suspendível por configuração nomeada, com default `aplicar`, apontando para a AD nova. Hoje as quatro estão escritas como absolutas ("são rejeitadas pela API") e `CLAUDE.md` §Camada canônica faz de `docs/business-rules/` a fonte para regra de negócio — deixá-las sem nota é invariante sem mecanismo do lado da documentação (L-015). **R1-W2** |
| `specs/STATE.md` | **Duas ADs novas:** (1) política de guardas de data configurável por BR, com default `aplicar` e token de destino; (2) produção como destino do importador, com as seis barreiras — esta segunda **reverte** a postura da Fase 1 e tem de citar a decisão revertida. Mais a lição do §Achado: "guarda dependente de `time.Now()` não se encontra lendo BR, encontra-se lendo código" |
| `.claude/procedures/README.md` | Índice do runbook novo |

**Nenhum construtor de documento é exportado, e isso é a consequência mais forte de §Abordagem
1:** como toda escrita passa por um método de service, `eventoData`/`reservaData`/
`agendamentoData`/`passeData` continuam **unexported** e continuam sendo a única fonte da verdade
do shape. O importador não tem acesso a eles porque não precisa. A única escrita direta da
ferramenta é o documento de `importacoes`, que é contabilidade própria dela.

## Dependências entre passos

A numeração é a de `tasks.md`.

- **Passos 1-2 (gate de commit) são independentes de todo o resto** — e há argumento para que
  entrem primeiro: fecham a mitigação 2 do `Analyst.md` §Riscos, que hoje está **aberta** com os
  três arquivos reais já dentro da pasta.
- **Passos 3-4 (`internal/carga`) antes de tudo que é Go de domínio.** O token é o parâmetro de
  `DefinirPoliticaDeData`; sem o tipo, os passos 6-12 não compilam.
- **Passo 5 (o grep exaustivo por guarda dependente de `time.Now()`) antes dos passos 7, 8b, 11
  e 12.** É a verificação que existe porque a Fase 1 declarou fechada uma lista de 3 e o código
  tinha 4 (§R2). Se aparecer uma quinta, os passos seguintes mudam antes de serem escritos.
- **Passo 8 (`checkEditWindow` vira método) antes de 8b e de 9.** Mudança de assinatura em 12
  sítios de `almoco`; qualquer edição concorrente naquele pacote conflita.
- **Passos 6-13 (modo carga nos dois domínios) antes do passo 30 (orquestração).**
- **Passo 13 (as duas verificações de service) antes do passo 30** — se qualquer uma falhar, o
  desenho do ator sintético cai e a Fase 2 é reaberta, não contornada.
- **Passo 14 (`excelize`) antes de qualquer parser.**
- **Passos 15-16 (`coordenada.go`, `planilha.go`) antes dos parsers (20-25) e de 18.** Todos
  emitem `Ocorrencia` e usam `normalizarData`/`paraCentavos`.
- **Passo 26 (identidade) antes do passo 30.** A orquestração escreve `pessoas` a partir da
  escada.
- **Passo 28 (relatório) antes do passo 29 (teste das sentinelas).** O teste renderiza.
- **Passos 30-31 (orquestração) antes de 32 (integração) e de 33 (`cmd/importar`).**
- **Passos 37-40 (docs) por último**, quando nomes de flag e caminhos estão fixos.

## Paralelização

| Podem rodar juntos | Por quê |
|---|---|
| Passos 1-2 com qualquer coisa | Não tocam Go |
| Passos 6-9 (Almoço) com 10-12 (Atendimento) | Pacotes disjuntos, ambos dependendo só de 3-5 |
| Passos 20-21, 22-23, 24-25 (os três parsers) entre si | Arquivos disjuntos, todos dependendo só de 15-16 |
| Passos 18-19 (capacidade) com os parsers | `capacidades.go` não é tocado por eles |
| Passo 26 (identidade) com os parsers | `identidade.go` não é tocado por eles |

**Locks de arquivo a respeitar — dois passos no mesmo arquivo nunca em paralelo:**

- `almoco/service.go`: passos **6** (campos do `Service`) e **7** (`BR-ALM-EVT-002`). Sequenciais.
- `almoco/produto_service.go`: passos **8** (assinatura) e **8b** (`BR-ACL-014`). Sequenciais.
- `almoco/reserva_service.go`: passos **8** (8 sítios de `checkEditWindow`) e **9**
  (`SetCheckinEm`). Sequenciais, nesta ordem.
- `atendimento/service.go`: passos **10** (campos) e **11** (`BR-AF-AGD-004`). Sequenciais.
- `importacao/executar.go`: passos **30** e **31**. Sequenciais.
- `backend/go.mod`: só o passo **14**.

## Candidato a reuso com `specs/dump-producao-teste/`

A feature irmã (Fase 1 concluída, Fase 2 pendente — dump de **produção** para teste, com
remapeamento de UID de login) tem um problema diferente, e as specs **não se fundem**. Mas há um
utilitário com cara de extração futura, e ele fica registrado aqui sem bloquear nada:

**`internal/carga` é a metade de *destino* de um problema que a irmã tem inteiro** — e, depois da
reversão de escopo, o reuso ficou **maior e mais delicado ao mesmo tempo**. A irmã precisa de duas
conexões: uma **origem** em produção (somente leitura) e um **destino** de teste. O destino dela é
exatamente `carga.Abrir` desta feature, pronto para reuso.

Recomendação para quando a Fase 2 da irmã acontecer:

1. **Reusar `carga.Abrir` como está** para o destino de teste. Não reescrever, não copiar.
2. Acrescentar uma função de **origem** somente-leitura em arquivo próprio
   (`carga/origem_producao.go`), devolvendo um tipo **`Origem`, não `Autorizacao`**.
3. **A invariante que a extração não pode perder, e que ficou mais cara agora:** origem e destino
   têm de continuar sendo tipos **incompatíveis**. Antes, um vazamento de tipo entre eles seria
   grave porque produção não era destino de ninguém. Agora, `AbrirProducao` **existe** e devolve
   uma `Autorizacao` de escrita legítima — então um refactor descuidado que unifique "conexão com
   produção" numa função só transformaria a leitura de prod da irmã numa autorização de escrita em
   prod. Este é o cenário concreto a evitar, e vale escrever no `Architect.md` da irmã com estas
   palavras.
4. **Um teste que a irmã deve herdar:** o caminho de origem nunca devolve um valor que satisfaça
   `carga.Autorizacao`. Compila-e-falha é melhor que revisão atenta.

Fazer essa generalização **agora** seria desenhar para um requisito ainda não especificado (a
Fase 2 da irmã não rodou). O tamanho de `carga` — dois arquivos pequenos — torna a extração
posterior barata. Registrado como item para a Fase 2 da irmã, não como dependência desta.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar. Ordenados por gravidade.

> ### ⚠️ Foco obrigatório da Fase 3: a superfície de escrita em produção
>
> A reversão de escopo de 2026-09-04 (`Analyst.md` §Reversão) fez desta a decisão mais cara da
> spec, e ela foi desenhada na mesma sessão em que foi pedida. **As cinco perguntas abaixo
> foram atacadas na Round 1 da Fase 3 (2026-09-04); o estado de cada uma está marcado.**
> O audit trail está em `CriticReview.md`.
>
> 1. **Alguma sequência de flags, env vars ou estado de arquivo produz escrita em produção sem
>    passar pelas seis barreiras?** Em particular: `--producao --simular` seguido de um segundo
>    processo; conferência reaproveitada; relógio da máquina alterado (a janela de 60 min é
>    baseada em `time.Now()` local); arquivo de conferência editado à mão (o JSON **não** é
>    assinado — é um buraco conhecido; a mitigação é o `sha256` das entradas, mas quem edita o
>    JSON pode editar os hashes também).
>    → **Round 1: parcialmente fechada.** A janela ganhou recusa de idade **negativa** (R1-W4).
>    A não-assinatura do JSON fica como risco aceito e declarado (§R12): o modelo de ameaça é o
>    descuido da operadora autorizada, não um adversário com acesso ao disco dela. **Aberta
>    para a Round 2:** reaproveitamento entre dois processos concorrentes.
> 2. **A Barreira 5 (alvo vazio) é mesmo inviolável?** Ela é a única barreira estrutural; as
>    outras cinco são procedimentais. Se ela cair, o desenho inteiro cai com ela.
>    → **Round 1: encontrou o furo e fechou** (R1-W6). Cinco coleções não são o banco: um banco
>    vivo com as cinco esvaziadas passava. Em `--producao`, a barreira passou a ser sobre o
>    banco inteiro, com allowlist constante. E R1-B4 achou que ela estava atribuída a dois
>    arquivos ao mesmo tempo e **sem teste próprio em nenhum**.
> 3. **A interface selada `Autorizacao` segura?** Um token de teste chegando a um `Service` que
>    fala com produção seria a falha silenciosa mais cara possível. Vale considerar se o token
>    deveria carregar o projeto e o `Service` verificar coerência com o client que recebeu.
>    → **Round 1: sim, deveria — e o dado já estava lá.** `carga.DestinoDe` expõe o destino que
>    o token sempre carregou, `Executar` afirma coerência com o client, e §D7 passa a ter uma
>    fonte legítima para o campo `destino` em vez de reler as flags (R1-W7).
> 4. **Existe caminho em que o binário do servidor ganha capacidade de produção?**
>    `cmd/server/main.go` nunca chama `DefinirPoliticaDeData`, e o zero value é seguro — mas o
>    pacote `carga` **é** linkado no servidor (via `almoco`/`atendimento`). Isso importa?
>    → **Round 1: pior do que "não importa" — o zero value ia entrar em panic.** Com a forma
>    canônica corrigida (R1-B1), `Suspensa` passa a ser chamada no servidor em toda recusa de
>    guarda, e o `Observador` nil do zero value seria desreferenciado (R1-B2). O contrato de
>    `Suspensa` foi reescrito para devolver `false` sem tocar `obs`. **Aberta para a Round 2:**
>    o linker realmente não alcança `projetoProducao` a partir de `cmd/server`?
> 5. **`--backup` é campo obrigatório não verificado.** Aceitável, ou teatro que produz confiança
>    sem lastro? Assumi que a Barreira 5 o torna quase irrelevante; testar esse "quase".
>    → **Round 1: o "quase" era o furo da pergunta 2, e virou recusa.** Com a allowlist de
>    coleções de topo, `--backup` deixa de ser a última linha de defesa e fica sendo o que é:
>    registro de responsabilidade, honesto sobre não ser verificado.

**R1 · A ferramenta pode escrever no banco de produção, e isso é novo no repositório.** Até
2026-09-04 o único caminho de escrita em prod era o backend rodando no Cloud Run, atrás de Auth e
de papel. Agora existe um binário local capaz disso. As seis barreiras do §D3 são a resposta, e
a Barreira 5 (alvo vazio) é a única **estrutural** entre elas — as outras cinco protegem contra
descuido, ela protege contra o pior dia. Se a Fase 3 encontrar como furar a 5, o desenho volta
para a prancheta, não para um remendo.

**R2 · A lista de guardas suspensas pode ainda estar incompleta.** A Fase 1 declarou fechada uma
lista de 3 e a leitura do código encontrou uma 4ª. Isso é evidência de que a busca por
"regra dependente de `time.Now()`" precisa ser exaustiva, não amostral. O que verifiquei:
`almoco` (`EVT-002`, janela de 90 dias, `hasNearbyEvento` — esta **não** morde, os 5 eventos
estão a 28+ dias um do outro), `atendimento` (`AGD-004` walk-in, `PSS-011` passe; o agendamento
regular só exige quarta-feira + slot, sem guarda de passado), `membros`
(`resolveData` recusa só data **futura**; `validarAnoRenovacao` é `BR-MBR-004`, que **fica**).
**Passo explícito em `tasks.md`:** grep por `todayToronto`/`time.Now()` nos quatro pacotes e
conferir cada ocorrência contra esta lista antes de codar.

> **A Round 1 da Fase 3 rodou esse grep e a lista estava incompleta de novo** _(R1-W1)_.
> `UpdateEvento` (`almoco/service.go`) repete **inline** as checagens de `BR-ALM-EVT-002`
> (`:318-320`) e `BR-ACL-014` (`:336-341`) sem chamar `checkEditWindow` — então o grep por
> `checkEditWindow` não as via, e o grep por `todayToronto` as via mas ninguém tinha
> conferido. `DeleteEvento` (`:412`) tem uma terceira. Nenhuma delas morde nesta carga (a
> ordem de escrita não chama `UpdateEvento` nem `DeleteEvento`), e as três ficam **sempre
> aplicadas** — tabela e razão em §D4. O que isto confirma é o método, não a lista: **o grep
> tem de ser por `time.Now()`/`todayToronto()`/`*WindowFloor()`, nunca pelo nome do helper**,
> porque o helper é justamente o que a duplicata inline não usa.

**R3 · `SetCheckinEm` é extensão de código de produção fora da tabela de guardas.** Argumentei em
§D4 que não é suspensão de regra de negócio, e sim um valor que a API deriva por não ter por que
perguntar. O Critic deve testar esse argumento — se ele cair, `checkedInAt` vira pergunta para a
dona, e o fallback é importar as 251 reservas com `checkedInAt` nulo e reportar a perda.

**R3b · A política de guardas vale em produção, e a carga de lançamento vai precisar dela.** Os
registros de `Membros` têm `dataRegistro` desde 2005 e os eventos do Almoço são passados: a carga
real de lançamento vai suspender guardas **no banco de produção**. O desenho cobre (nomeação
individual obrigatória, política gravada no doc de execução), mas o Critic deve confirmar que
suspender `BR-ACL-014` em produção não deixa nenhum resíduo — a política vive num `Service` em
memória, o processo morre, e o sistema em produção volta a aplicar tudo no próximo request.
Convém um teste que prove essa ausência de resíduo, não só o raciocínio.

**R4 · O ator sintético depende de os services não relerem os papéis do Firestore.** Verifiquei
que `ResolvePrincipal` é do middleware e que os services recebem `Roles` pelo `Principal`, mas a
verificação foi por inspeção, não exaustiva. Se algum service reler, o desenho do ator cai.
Passo de verificação em `tasks.md`.

**R5 · Volume de transações.** Uma execução completa faz ~2.100 chamadas de service, cada uma
sendo sua própria transação com audit: ~600 `CreatePessoa`, 5 `CreateEvento`, ~25
`CreateProduto`, 278 `CreateReserva`, ~250 `RegisterPayment`, ~250 `SetCheckinEm`, 185
`CreateAgendamento`, ~150 `UpdateAgendamento`, 246 `RegistrarPasse`, 52 `CreateMembro`, ~50
`RegistrarRenovacao`. Contra o emulador local, minutos. Contra `test-evinha` na nuvem,
consideravelmente mais. Duas consequências: (a) linha de progresso a cada N registros, ou a
operadora não distingue lento de travado; (b) o teto de 500 operações por batch que o
`Analyst.md` §Edge cases teme **não morde** aqui — cada chamada é uma transação pequena. É o
preço explícito da decisão §Abordagem 1, e eu o pagaria de novo.

**R6 · Estado parcial não tem rollback — e em produção isso deixou de ser barato.** O
`Analyst.md` aceitou estado parcial porque o alvo era banco de teste: resetar custa derrubar o
emulador. **Em produção, uma execução interrompida na metade deixa o banco do lançamento com
metade dos dados e sem caminho de volta dentro desta ferramenta** — a saída é `DATA_RESET_P5.md`
(apagar) e recomeçar. Item que a Fase 3 precisa avaliar, e para o qual não tenho boa resposta:
vale a pena a carga de produção ser retomável (registrando o progresso por coleção no doc
`importacoes` e permitindo continuar), ou retomabilidade introduz mais risco do que remove?
Minha inclinação é **não** implementar retomada agora — ela reabriria a questão de
idempotência que a Barreira 5 fechou —, mas o runbook tem de dizer, na mesma página do comando,
que interromper custa um reset completo de produção.

**R7 · `UpdateAgendamento` para aplicar o status pode ter regra própria.** _(**Metade
verificada na Round 1 da Fase 3:** o gate de trava de `UpdateAgendamento`
(`atendimento/service.go:856`) chama `IsLockedAt`, e `IsLockedAt` devolve `false` de saída
quando `ActualVolunteerPessoaID == ""` (`service.go:114-117`). Como o importador **nunca**
grava `actualVolunteerPessoaId` (R8), a trava não dispara em nenhuma das ~150 chamadas. O que
**continua por verificar** é a outra metade: `realizado` sem voluntário efetivo é aceito pelo
resto de `UpdateAgendamento`?)_ O agendamento nasce
`agendado` (regular) ou `walk-in`, e o status da planilha (`atendido`→`realizado`,
`ausente`→`no-show`, `confirmado`, `remarcado`) é aplicado depois. `BR-AF-AGD-008` diz que
transições são livres, e `actualVolunteerPessoaId` vazio significa não-travado
(`BR-AF-AGD-013`/`014`) — mas a interação de `realizado` **sem** voluntário efetivo precisa ser
confirmada no código antes de virar 150 chamadas que falham. Passo de verificação.

**R8 · `excelize` é dependência nova num módulo que hoje tem 8 diretas.** Não entra no binário
do servidor (nenhum símbolo alcançável), mas entra no `go.sum` e na superfície do
`govulncheck`. Trade-off aceito: a alternativa é escrever um leitor de OOXML, que é
inequivocamente pior.

**R9 · A precedência de origem (`membros > atendimento > almoco`) é julgamento meu**, ancorado
na qualidade medida de preenchimento de cada arquivo (§D6), não numa declaração da dona. É
reversível (uma constante) e o relatório expõe cada divergência, então o custo de estar errado é
baixo — mas é o tipo de decisão que a dona pode querer inverter ao ver o primeiro relatório.

**R10 · `--simular` deixou de ser opcional.** Nasceu como conveniência desta fase e virou
pré-condição do caminho de produção (§D3, Barreira 3). Não dá mais para cortá-lo sem redesenhar
a Barreira 3.

**R11 · A credencial de produção é um arquivo no disco da operadora.** `EVINHA_CREDENCIAL_PRODUCAO`
aponta para uma chave de service account com poder de escrita no banco da associação.
_(**Corrigido pela Round 2, R2-F11:** a redação original dizia que o `.gitignore` "não cobre um
`.json` de credencial solto no repositório". **Cobre** — `.gitignore:49-50` já tem
`*-service-account*.json` e `service-account*.json`.)_ Somando a isso, o `gitleaks` do
pre-commit pega chave de service account por assinatura (diferente de PII), e o gate
`area-de-dados` do §D9 recusa qualquer arquivo sob `dados-reais/`. **Decisão da Fase 3: não
acrescentar `*.json` genérico ao gate** — o buraco residual é só uma credencial salva com nome
fora do padrão E fora de `dados-reais/`, e para esse caso o `gitleaks` é a camada certa.
O runbook manda guardá-la fora do repositório, e isso continua sendo o principal.

**R13 · Dois detalhes de ambiente que fazem o caminho de produção falhar por motivo errado**
_(R2-F9 e R2-F10, ambos encontrados pela Round 2)_:

- **`godotenv` não entra em `cmd/importar`.** `cmd/server/main.go` chama `godotenv.Load()`, e
  `backend/.env.example` distribui `FIRESTORE_EMULATOR_HOST=localhost:8080`. Se o importador
  espelhar o irmão, um `--producao` rodado de dentro de `backend/` carregaria `backend/.env`
  e morreria **sempre** na Barreira 1. Falha segura, mas inexplicável para quem opera.
  Decisão: **`cmd/importar` não carrega `.env`.** O ambiente do importador é o que a operadora
  digitou, e o runbook diz isso.
- **Os testes de `carga` rodam com a var de emulador exportada.** `justfile:7-8` exporta
  `FIRESTORE_EMULATOR_HOST` e `FIREBASE_AUTH_EMULATOR_HOST` para **toda** recipe, `just test`
  incluída. Sem `t.Setenv`/`os.Unsetenv` explícito, o teste "recusa sem `FIRESTORE_EMULATOR_HOST`"
  nunca exercita a ausência, e o teste da Barreira 1 passaria **pelo motivo errado** (a var
  está setada porque o `just` a setou, não porque o teste a setou). Todo teste de `carga` que
  depende da var manipula-a explicitamente, nos dois sentidos.

**R14 · Subcoleção órfã escapa da Barreira 5** _(R2-F14)_. `Collections(ctx)` lista só a raiz,
e `Limit(1)` em `eventos` não enxerga `eventos/{id}/reservas` cujo documento-pai tenha sido
apagado. Aceito e declarado: no Firestore o documento-pai apagado não remove subcoleção, mas
esse estado só é alcançável por deleção manual parcial, e a carga escreve subcoleção sempre
sob um evento que ela mesma acabou de criar. Registrado para não virar surpresa; não vale o
custo de varrer subcoleção órfã.

**R12 · O JSON de conferência não é assinado.** Quem consegue editar o arquivo consegue editar os
hashes dentro dele. A Barreira 3 protege contra a planilha ter mudado **por acidente** entre a
conferência e a execução, não contra alguém determinado a burlar. Considerei um HMAC com chave
derivada da credencial e descartei por complexidade desproporcional: o modelo de ameaça desta
ferramenta é o descuido da operadora autorizada, não um adversário com acesso ao disco dela —
quem tem esse acesso tem a credencial de produção e não precisa do importador. Registrado para
a Fase 3 discordar se quiser.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente — **entra pelos services**, sem
      inventar caminho de escrita paralelo (§Abordagem 1)
- [x] Contrato definido antes de qualquer código — **não é API**, é CLI; tabela de flags,
      confirmação e exit codes em §Contrato de CLI
- [x] Mudança de Firestore identificada — uma coleção nova (`importacoes`), **sem** mudança de
      `firestore.rules` (deny-all default) e **sem** índice novo, com passo de verificação
- [x] Auth + checagem de papel antes de I/O incluídas no plano — ator sintético com papéis **só
      em memória**; nenhum papel gravado; verificação de destino **antes** de abrir arquivo
- [x] Mutação com audit usa batch/transaction — herdado dos services (AD-002); a segunda saída
      que o `Analyst.md` §Auditoria previu, registrada como escolhida
- [x] CORS considerado — sem mudança de origem; nenhuma rota nova
- [x] Plano de teste cobre unidade sem emulador, integração com emulador, e um teste de
      privacidade com mecanismo (§Plano de testes)
- [x] Smoke e2e decidido explicitamente — **não aplica**, justificado (§Smoke)
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Paralelização e locks de arquivo declarados (§Paralelização)
- [ ] Frontend — **não se aplica**, a feature não toca o SPA
- [x] pt-BR em mensagens de erro, no relatório e no runbook
- [x] Invariantes que sangraram verificadas: vars de emulador (§D3, recusa dura invertendo o
      default do Admin SDK — AD-011, e a Barreira 2 fecha o modo de falha exato dele) ·
      mutação + audit no mesmo batch (§Abordagem 1, AD-002) · `.env.development.local` e
      `if (browser)` não se aplicam (sem frontend)
- [x] `BR-ACL-014` resolvida — vira guarda configurável, aplicada por default (§Achado, §D4)
- [x] Reversão de escopo da dona registrada com data e citação da decisão revertida, em
      `Analyst.md` §Reversão e `Delta.md` §MODIFICADO — nada apagado
- [x] Produção como destino desenhada com proteção **mais forte** que a de teste, não a mesma
      (§D3, seis barreiras), com honestidade sobre qual delas é estrutural
- [x] Fase 3 direcionada: §Riscos abre com o foco obrigatório na superfície de produção
