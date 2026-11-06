# Architect: Importador com fonte Google Sheets

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em `tasks.md`.
>
> Estende `specs/archive/2026-09-05-importacao-dados-reais-2026/` — não a substitui. Entrada: `Analyst.md` (Fase 1,
> aprovada) + as respostas da dona às 5 questões em aberto, incorporadas como decisão fechada
> (§Decisões da dona que entram fechadas nesta fase).
>
> ⚠️ **Almoço: §D15 (AD-071, 2026-09-27) supera §D14 em parte** — só a primeira aba é lida; a
> validação A1/T4 continua e falhar nela é erro fatal. Ler §D15 antes de §D5/§D14.

## Abordagem

**Escopo:** Complex (herdado do `Analyst.md`). Estende `specs/archive/2026-09-05-importacao-dados-reais-2026/` — toda
regra daquela spec continua valendo, salvo onde este documento diga o contrário, explicitamente.

O `Analyst.md` mediu a superfície e chegou à melhor notícia desta feature: **toda a dependência do
importador no formato do arquivo cabe em três primitivas de leitura** — valor cru de uma célula,
linhas de uma aba, lista de abas. Nada mais em `almoco.go`/`atendimento.go`/`membros.go` sabe o que é
um `.xlsx`. O desenho inteiro decorre disso:

1. **Uma interface de três métodos** (`importacao.Planilha`, §D1) fica no lugar de `*excelize.File`
   nas assinaturas dos parsers. Os parsers **não mudam de corpo** — mudam de tipo de parâmetro.
2. **Um pacote genérico novo, `backend/internal/googlesheets`** (§D2), implementa essa forma sobre a
   Sheets API: baixa a planilha inteira em **poucas requisições de faixa ampla**, guarda a matriz em
   memória, e serve célula a célula a partir dela. Nenhuma requisição HTTP por célula (§D4).
   O pacote **não importa `internal/importacao`** e não conhece Almoço, Atendimento nem Membros — é
   peça de projeto, disponível para o próximo módulo que precisar da própria planilha (decisão da
   dona, §Decisões fechadas item 4a; AD-059 proposto).
3. **A busca inteira acontece antes de qualquer contato com o destino** (§D9). `Executar` deixa de
   fazer I/O de planilha: recebe os três snapshots já em memória. Falha de rede passa a ser
   estruturalmente impossível dentro da janela de escrita.
4. **A âncora de conteúdo da Barreira 3 e do id determinístico passa a ser o `sha256` do snapshot
   lido**, canônico e normalizado (§D8), no lugar do `sha256` dos bytes do arquivo. Isto reconstrói
   de fato a propriedade "você leu **estes** dados antes de escrever"; o que ele **não** reconstrói
   está nomeado, medido e aceito em §D8 ("o que fica descoberto").
5. **O modo `.xlsx` sai por completo** do caminho de produção e de teste (decisão da dona, item 4).
   `excelize` **permanece no `go.mod`** — mas só por três funções puras, sem I/O (§D1, "o que sobra
   de excelize"), e isso é registrado para que ninguém "termine a migração" removendo o módulo.

**O que encaixa em quê, na arquitetura existente:**

| Peça nova | Padrão existente que ela segue |
|---|---|
| `internal/googlesheets` como pacote de infraestrutura sem regra de negócio | `internal/carga` — conexão ao destino, sem saber o que se escreve |
| Credencial por env var apontando arquivo fora do repo | `EVINHA_CREDENCIAL_PRODUCAO` + `option.WithCredentialsFile` (`carga/producao.go:121,192`) |
| Falha dura nomeando o que faltou, sem default silencioso | Barreira 2 (`producao.go:122-136`), `ResolverColunas` (`planilha.go:84-90`) |
| Config da fonte num arquivo dentro da área gitignorada | `dados-reais/` — onde os três `.xlsx` moravam, e onde `relatorios/` continua morando |
| Decisão de dado hardcoded, carga futura exige recompilar | AD-053 (`anoCarga2026`, `capacidadePadrao2026`) — mesmo idioma para a lista de abas esperadas (§D5) |
| Invariante com mecanismo, nunca só declarado | L-015 — daí a guarda de credencial repetida de §D7, e não só uma frase no runbook |

**O que este documento deliberadamente não faz:** não toca parsing, validação, guardas de data,
resolução de identidade, relatório, services de API, frontend, `firestore.rules`, índices, nem
nenhuma das seis barreiras de escrita (§D11). A fronteira fechada por evidência em `Analyst.md` §Q3
é respeitada à risca.

## Decisões da dona que entram fechadas nesta fase

As cinco questões em aberto da Fase 1 foram respondidas pela dona antes desta fase. Ficam aqui como
**entrada fechada** — não são reabertas, e onde uma delas reverte a recomendação da Fase 1, a
reversão é registrada como tal (mesmo padrão de AD-052, que reverteu a postura cautelosa da Fase 1 da
spec-mãe com justificativa por escrito).

| # | Questão da Fase 1 | Resposta da dona | Onde vira desenho |
|---|---|---|---|
| **Q1** | Service account ou OAuth de usuário? | **Service account dedicada**, em **projeto GCP novo** — não reusa `EVINHA_CREDENCIAL_PRODUCAO`, não reusa `test-evinha`/`evinha-6fc89`. Chave JSON fora do repositório | §D7 |
| **Q4** | Carga pontual ou reconciliação repetida? | **Pontual.** Segue invocada à mão (`just importar` / `go run ./cmd/importar`), sem daemon, webhook ou cron. A diferença é que cada invocação lê o estado **atual** da planilha — some o passo de re-exportar | §Contrato de CLI, §D9 |
| **Q5** | Como a fonte é configurada? | **Por link/URL** da planilha. O mecanismo concreto era decisão de arquitetura e está tomado: arquivo `dados-reais/fontes.json`, com o link colado inteiro; o Sheet ID é extraído dele | §D6 |
| **Q7** | Os dois modos convivem? | **Migração TOTAL** — o `.xlsx` é substituído por completo, não convive. **Reverte a recomendação (a) da Fase 1**, que sugeria manter `.xlsx` obrigatório em produção | §D8, §D11, `Delta.md` |
| **Q8** | Qual a âncora da Barreira 3, se a fonte viva valer em produção? | Decorre de Q7 = (c): existe e é obrigatória. Desenhada em §D8 | §D8 |

**As duas razões da dona para a migração total, registradas literalmente:**

> **(a) O esqueleto do importador é peça reutilizável do projeto.** Módulos futuros vão precisar das
> próprias planilhas novas, e _"sempre será Google Sheets"_ a partir de agora. Por isso a camada de
> leitura é desenhada como **componente genérico** (`internal/googlesheets`, §D2), não como um hack
> pontual dentro de `internal/importacao`.

> **(b) Sobre o achado bloqueante da Fase 1** — a Barreira 3 e o id determinístico ficarem sem âncora
> com fonte viva — a dona disse explicitamente que **não está preocupada**: _"não estamos numa
> realidade que race conditions sejam preocupação"_. Ela abre mão, conscientemente, da garantia de
> integridade bit-a-bit entre a conferência e a execução.

**Como esta fase honra (b) sem mentir sobre o que sobrou.** A resposta da dona autoriza aceitar o
risco; ela não autoriza fingir que ele não existe, e a instrução desta fase foi explícita: _não
inventar uma proteção equivalente falsa_. O que §D8 mostra é que **parte** da garantia é
genuinamente reconstruível (o hash do que foi lido responde à mesma pergunta que o hash do arquivo
respondia), e **parte** não é (atomicidade entre as três fontes, e o artefato imutável arquivável).
A parte reconstruível é reconstruída; a parte perdida é nomeada, medida e registrada como risco
aceito no AD-058 proposto — não é maquiada.

**Nada aqui é decisão de quem programa.** A migração total é da dona; este documento a executa e
registra o preço.

## D1 · A interface `Planilha` — a fronteira exata da substituição

`Analyst.md` §Q3 mediu a superfície inteira. Confirmado de novo no código de `develop` (3c9e9f4),
sítio a sítio:

| Primitiva excelize | Sítios de produção | Quem chama |
|---|---|---|
| `GetCellValue(..., RawCellValue: true)` via `celulaCrua` | ~30 | os três parsers |
| `GetRows(aba)` | **7** | `ResolverColunas` (`planilha.go:55`), `atendimento.go:87,261`, `membros.go:151,212,327`, `almoco.go:156` |
| `GetSheetList()` | 1 | `almoco.go:114` (dentro de `ParseAlmoco`, `:113`) |
| `GetCellFormula` via `ehFormula` | **0** | só `planilha_test.go:177,183` — morto em produção |
| `OpenFile` | 1 | `planilha.go:14`, usada 3× em `executar.go:289-297` |

> **Números corrigidos no Round 2 da Fase 3 (F7).** A tabela da Fase 2 dizia "6" sítios de `GetRows`
> com linhas erradas (`atendimento.go:75,247`, `membros.go:93,154,226`); são **7**, nas linhas acima.
> O `Analyst.md` §Q3 já tinha o número certo — foi §D1 que regrediu ao recontar. Idem `GetSheetList`,
> em `:114` e não `:112`. Não muda decisão nenhuma, mas um inventário que serve de checklist de
> migração **precisa** bater com o arquivo, ou o Passo 24 valida contra o número errado.

> Nota de verificação (Fase 3): `excelize.GetCellType` aparece num grep de `planilha.go:108`, mas o
> match é **dentro do comentário** de `normalizarData`, não código — a tabela acima está completa.
> Esse comentário (e o de `celulaCrua`, `planilha.go:21-26`) descreve o mecanismo `RawCellValue`, que
> deixa de existir: o Passo 6 atualiza os dois para falar de `UNFORMATTED_VALUE` (§D3), senão o
> arquivo passa a documentar um mecanismo que saiu.

Logo, a interface tem **dois métodos**, e é tudo:

```go
// Planilha é a fonte de célula CRUA que todo parser do importador consome.
// Dois métodos, porque dois é toda a dependência que os parsers têm do
// formato da fonte depois de §D5 (Analyst.md §Q3) — trocar .xlsx por Google
// Sheets é trocar a implementação desta interface, e mais nada.
type Planilha interface {
    // Celula devolve o valor CRU de uma célula por eixo A1 ("B14") — nunca o
    // formatado. Célula vazia ou fora da área preenchida devolve "" sem erro;
    // aba inexistente é erro nomeando a aba.
    Celula(aba, eixo string) (string, error)

    // Linhas devolve as linhas da aba, sem as linhas e colunas vazias de
    // cauda — é o que os parsers usam para contar linhas e para ler a linha
    // de cabeçalho. Linhas podem ter comprimentos diferentes entre si.
    Linhas(aba string) ([][]string, error)
}
```

> **Por que NÃO existe `Abas()` nesta interface — corrigido na Fase 3 (R1-W2).** A Fase 2 desenhou
> três métodos, derivando o terceiro do único sítio de `GetSheetList()` (`almoco.go:112`). Mas §D5
> **elimina esse sítio**: `ParseAlmoco` passa a receber a lista de abas declarada, e a descoberta de
> abas da planilha viva é feita por `Cliente.ListarAbas` **antes** do `batchGet` (não dá para baixar
> uma aba cujo nome não se conhece). Depois de §D5, `Abas()` fica com **zero chamadores de
> produção**. Não é só código morto: um método `Abas()` no tipo que os parsers enxergam é o convite
> para alguém reescrever `for _, aba := range p.Abas()` — que é **exatamente o laço que §D5 existe
> para matar**. Tirá-lo da interface do consumidor torna esse bug impossível de escrever por ali
> (mecanismo, não disciplina — L-015).
>
> `googlesheets.Snapshot` **continua** expondo `Abas()` (§D2): lá ele é parte da superfície genérica
> do pacote e é usado pelo `Hash()` (§D8). O que muda é só o que o *consumidor* declara precisar.

**Onde ela mora:** `backend/internal/importacao/planilha.go`, junto de `celulaCrua`. O consumidor
define a interface, não o provedor — é o idioma Go, e é o que mantém `internal/googlesheets`
ignorante de `internal/importacao` (§D2). `googlesheets.Snapshot` satisfaz a interface
**estruturalmente**, sem nunca a citar.

**Mudanças de assinatura — mecânicas, sem mudança de corpo:**

| Antes | Depois |
|---|---|
| `celulaCrua(f *excelize.File, aba, eixo string)` | `celulaCrua(p Planilha, aba, eixo string)` |
| `ResolverColunas(f *excelize.File, arquivo, aba string, linha int, esperado []string)` | `ResolverColunas(p Planilha, arquivo, aba string, linha int, esperado []string)` |
| `ParseAlmoco(f *excelize.File, arquivo string)` | `ParseAlmoco(p Planilha, arquivo string, abas []string)` — ver §D5 |
| `ParseAtendimentoAF(f *excelize.File, arquivo, aba string)` | `ParseAtendimentoAF(p Planilha, arquivo, aba string)` |
| `ParseAtendimentoPasse(f *excelize.File, arquivo, aba string)` | `ParseAtendimentoPasse(p Planilha, arquivo, aba string)` |
| `ParseMembros(f *excelize.File, arquivo string)` | `ParseMembros(p Planilha, arquivo string)` |
| `colunasDaAba(f *excelize.File, aba string)` | `colunasDaAba(p Planilha, aba string)` |
| `lerPrecoLinha2`, `parseLinhaAlmoco`, `lerQuantidade`, `lerProdutosAlmoco`, `lerPagamentosAlmoco` | idem — trocam `*excelize.File` por `Planilha` |

`AbrirPlanilha(caminho string) (*excelize.File, error)` **é removida** — nada mais abre arquivo
(§Arquivos a modificar).

**`ehFormula` é removida junto.** Já era código morto em produção (zero chamadores fora do teste), e
a Sheets API não devolve valor e fórmula na mesma chamada (`ValueRenderOption` é `UNFORMATTED_VALUE`
**ou** `FORMULA`, nunca os dois — confirmado em `sheets/v4`, §D3). Mantê-la exigiria uma segunda
busca da planilha inteira para servir uma função que ninguém chama. Some, com o teste dela.
Reconhecimento de linha de template não depende dela (`Analyst.md` §Edge cases já registrou isso).

**O que sobra de `excelize`, e por que o módulo continua no `go.mod`.** Três funções **puras, sem
I/O**, que não têm relação com o formato do arquivo e continuam corretas para serial de Sheets:

- `excelize.ExcelDateToTime(serial, false)` — `planilha.go:125`. O Sheets conta dias desde
  1899-12-30 (confirmado no doc do `DateTimeRenderOption` em `sheets/v4`: _"counts the days since
  December 30th 1899 … This correctly treats the year 1900 as not a leap year"_), que é exatamente a
  época que esta função implementa. Continua sendo a conversão certa.
- `excelize.ColumnNumberToName` — `planilha.go:75`, `atendimento.go:259,302`.
- `excelize.ColumnNameToNumber` — `atendimento.go:336`.

> ⚠️ **Não "terminar a migração" removendo `excelize` do `go.mod`.** O módulo fica, e fica de
> propósito. O que a migração remove é **abrir arquivo e ler célula de arquivo** — `OpenFile`,
> `GetCellValue`, `GetRows`, `GetSheetList`, `GetCellFormula`. As três funções puras acima não tocam
> disco, não conhecem `.xlsx`, e reescrevê-las à mão trocaria código testado por código novo sem
> ganho nenhum. Um comentário no topo de `planilha.go` registra isto para o próximo leitor.

## D2 · `internal/googlesheets` — o pacote genérico e reutilizável

Decisão da dona (item 4a): a camada de leitura é **peça de projeto**, não hack dentro do importador.
Módulos futuros terão suas próprias planilhas, e _"sempre será Google Sheets"_.

**Localização:** `backend/internal/googlesheets/` — irmão de `internal/carga`, e pelo mesmo motivo:
infraestrutura de conexão, sem regra de negócio. Vale o teste de reuso: **nada neste pacote menciona
Almoço, Atendimento, Membros, importação, carga, `dados-reais/` ou as seis barreiras.** Se um dia
mencionar, o pacote deixou de ser a peça que a dona pediu.

**Dependências permitidas:** `google.golang.org/api/sheets/v4`, `google.golang.org/api/option`,
`google.golang.org/api/googleapi`, e stdlib. **Proibidas:** `internal/importacao`, `internal/carga`,
`excelize` (um pacote genérico de Google Sheets que arrasta uma biblioteca de `.xlsx` é um cheiro —
a conversão de eixo A1 é ~25 linhas de stdlib, §D3).

### Superfície pública

```go
package googlesheets

// Cliente é a conexão autenticada com a Sheets API. Read-only por
// construção: o único escopo pedido é SpreadsheetsReadonlyScope.
type Cliente struct{ /* *sheets.Service */ }

// NovoCliente abre a conexão com a credencial de service account apontada por
// caminhoCredencial. Sem fallback para Application Default Credentials —
// mesmo idioma da Barreira 2 (carga/producao.go), pelo mesmo motivo: "eu
// estava logada no gcloud" não deve ser suficiente para ler dado pessoal.
func NovoCliente(ctx context.Context, caminhoCredencial string) (*Cliente, error)

// EmailDaCredencial devolve o client_email do JSON da service account — e
// SÓ ele. Serve para a mensagem de 403 dizer com QUEM a planilha precisa ser
// compartilhada (§D10). Nunca lê nem devolve a chave privada.
func EmailDaCredencial(caminhoCredencial string) (string, error)

// ExtrairID extrai o Sheet ID de um link de Google Sheets. Aceita a URL
// inteira colada do browser; aceita também um ID nu. Qualquer outra coisa é
// erro — nunca adivinha (§D6).
func ExtrairID(link string) (string, error)

// ListarAbas devolve os nomes de TODAS as abas da planilha, na ordem em que
// existem nela. Uma requisição (spreadsheets.get com fields restrito a
// sheets.properties.title — nenhum valor de célula trafega).
func (c *Cliente) ListarAbas(ctx context.Context, planilhaID string) ([]string, error)

// Baixar busca as faixas pedidas de uma vez (spreadsheets.values.batchGet) e
// devolve o snapshot em memória. UMA requisição, qualquer que seja o número
// de faixas (§D4).
func (c *Cliente) Baixar(ctx context.Context, planilhaID string, faixas []Faixa) (*Snapshot, error)

// Faixa é uma aba a buscar. LinhasIniciais > 0 limita a busca às N primeiras
// linhas da aba — para quando só o cabeçalho interessa (o caso de
// "Form Responses 1", §D4). Zero = aba inteira.
type Faixa struct {
    Aba            string
    LinhasIniciais int
}

// Snapshot é a planilha em memória, no instante em que foi lida. Imutável
// depois de construído; todas as leituras são lookups locais, sem rede.
type Snapshot struct{ /* matriz por aba, ordem das abas, instante da leitura */ }

// Abas devolve os nomes das abas do snapshot NA ORDEM EM QUE FORAM PEDIDAS
// (a ordem das Faixas passadas a Baixar, ou a ordem do slice passado a
// DeMatriz) — nunca a ordem alfabética, nunca a de um mapa. Hash() depende
// disso (§D8). Não faz parte de importacao.Planilha (§D1).
func (s *Snapshot) Abas() []string
func (s *Snapshot) Celula(aba, eixo string) (string, error) // satisfaz importacao.Planilha
func (s *Snapshot) Linhas(aba string) ([][]string, error)   // idem
func (s *Snapshot) LidoEm() time.Time
func (s *Snapshot) Hash() string // sha256 canônico do conteúdo lido (§D8)

// DeMatriz constrói um Snapshot a partir de uma matriz literal — o
// construtor que os testes usam para montar fixture à mão, sem rede e sem
// arquivo (Analyst.md §Privacidade: fixture nunca derivada do dado real).
// A ordem de `abas` é preservada tal como recebida (ver Abas/Hash).
func DeMatriz(abas []string, celulas map[string][][]string) *Snapshot
```

**`DeMatriz` não é um detalhe de teste — é o que torna a migração testável.** Hoje as quatro
fixtures de teste (`planilha_test.go:15`, `almoco_test.go:13`, `atendimento_test.go:9,158`,
`membros_test.go:9`) constroem um `*excelize.File` em memória. Com `DeMatriz` elas passam a construir
um `*Snapshot` com a mesma matriz literal — mesma disciplina de "fixture construída à mão", sem
nenhuma rede no `go test` (§Plano de testes).

### Contrato de leitura — o que o Snapshot promete

Estas três promessas são o contrato que os parsers já dependem hoje do excelize. Elas precisam ser
**afirmadas por teste** (§Plano de testes), não presumidas:

1. **Célula vazia ou fora da área preenchida → `""`, sem erro.** Os parsers varrem
   `linha := primeiro; linha <= len(linhas)` e leem várias colunas por linha; colunas curtas são
   normais (a API omite células vazias de cauda). Erro aqui quebraria a varredura inteira.
2. **Aba inexistente → erro nomeando a aba.** É o mesmo idioma de `ResolverColunas` recusando a aba
   inteira quando um cabeçalho esperado sumiu: uma aba que mudou de nome não deve produzir dado no
   lugar errado, nem zero em silêncio.
3. **`Linhas` devolve linhas raggadas, sem cauda vazia.** É literalmente o que a API já entrega —
   `ValueRange.Values`: _"For output, empty trailing rows and columns will not be included"_
   (confirmado em `sheets/v4`) — e é também o que `GetRows` do excelize entrega hoje. O adaptador
   **não** preenche as linhas até um comprimento comum: fazer isso mudaria `len(linhas[i])`, que
   `atendimento.go:301` usa para varrer as colunas de sessão da matriz do Passe.

### Por que não uma biblioteca de terceiro

Não existe dependência nova a adotar: `google.golang.org/api v0.280.0` já é dependência **direta** do
backend (`go.mod:11`), e `sheets/v4` + `googleapi` vivem dentro dele — verificado no módulo baixado,
não presumido (`$GOMODCACHE/google.golang.org/api@v0.280.0/sheets/v4/` existe). Um wrapper de
terceiro (`gsheets`, `spreadsheet`, etc.) acrescentaria um módulo, uma cadeia de auth própria e uma
camada a mais entre nós e as opções de render que §D3 depende de controlar exatamente.

## D3 · Conversão de valor — `interface{}` da API vira string crua

**Este é o ponto mais perigoso do desenho inteiro, e é silencioso se errado.**

O excelize com `RawCellValue: true` devolve **a string exatamente como o arquivo a guardou**:
`"46047"` para uma data, `"12.5"` para um número. A Sheets API devolve
`ValueRange.Values [][]interface{}` — confirmado na fonte do módulo pinado —, ou seja, valor **JSON
decodificado**: número vira `float64`, texto vira `string`, booleano vira `bool`, célula vazia vem
como `nil` ou simplesmente não vem.

`normalizarData` e `paraCentavos` recebem **string** e são sensíveis ao formato dela
(`strconv.ParseFloat`, contagem de casas decimais). Converter `float64` para string de forma
displicente quebra as duas em silêncio.

### As opções de render — não são default, precisam ser pedidas

```go
call.ValueRenderOption("UNFORMATTED_VALUE")   // default da API é FORMATTED_VALUE
call.DateTimeRenderOption("SERIAL_NUMBER")    // já é o default, mas explícito
call.MajorDimension("ROWS")
```

- **`UNFORMATTED_VALUE` é obrigatório.** O default da API é `FORMATTED_VALUE`, que aplica o formato
  de exibição **com o locale da planilha**: `1.23` numa célula com formato de moeda volta `"$1.23"`.
  Isso é exatamente o modo de falha que o comentário de `celulaCrua` (`planilha.go:21-26`) existe
  para impedir, e o `Analyst.md` marcou como _"deve ser impossível por construção"_. Pedir o default
  por omissão é o bug mais fácil de cometer nesta feature.
- **`SERIAL_NUMBER`** mantém data como serial numérico — mesma época que `ExcelDateToTime` usa (§D1).
  `FORMATTED_STRING` faria `normalizarData` depender do locale da planilha.
- **`FORMULA` nunca é usado.** Devolveria a fórmula em vez do valor calculado; nenhum parser de
  produção lê fórmula (§D1).

### A tabela de conversão — contrato fechado

| Vem da API | Vira | Por quê |
|---|---|---|
| `string` | ela mesma, **sem trim** | Os parsers fazem o próprio `TrimSpace`; aparar aqui mudaria a semântica de célula com espaço |
| `float64` | `strconv.FormatFloat(v, 'f', -1, 64)` | `'f'` nunca usa notação científica; `-1` dá a representação **mais curta que faz round-trip**. `46047` → `"46047"`, `12.5` → `"12.5"` |
| `bool` | `"TRUE"` / `"FALSE"` | Explícito, para não cair em `"true"` minúsculo nem em `"1"` (ver a armadilha abaixo) |
| `nil`, ausente, linha curta | `""` | Célula vazia — contrato §D2 |
| qualquer outro tipo | erro nomeando a **coordenada**, nunca o valor | Não deveria acontecer; se acontecer, falha ruidosa e sem vazar conteúdo |

> **Sobre "qualquer outro tipo": a tabela está completa, e isto foi verificado (Fase 3, R1-N1).**
> `ValueRange.Values` é `[][]interface{}` preenchido pelo `encoding/json` padrão do
> `google-api-go-client` — sem `UseNumber()`. Os únicos tipos que um valor de célula pode assumir são
> portanto `string`, `float64`, `bool` e `nil`; objeto e array não ocorrem para célula. A linha
> "qualquer outro tipo" fica como rede de segurança, não como caso esperado.
>
> **O que a tabela NÃO cobre é uma classe de valor, não de tipo: célula em erro.** Uma célula com
> `#REF!`, `#N/A` ou `#DIV/0!` volta de `UNFORMATTED_VALUE` como **`string`** com esse texto. Ela
> atravessa a conversão intacta e morre no parser de valor: `normalizarData` e `paraCentavos` a
> recusam, com coordenada e sem conteúdo, que é o comportamento certo. **Não tratar esses valores de
> forma especial** — e em particular não os converter para `""`, que transformaria uma recusa visível
> em linha silenciosamente vazia. Idêntico ao `.xlsx` (o valor cacheado da fórmula em erro é o mesmo
> texto), logo **não é regressão**; fica escrito porque é a primeira coisa que alguém "conserta".

> **Proibido `fmt.Sprintf("%v", ...)`, `fmt.Sprint` ou `%g` para o caso `float64`.** `%v` de um
> `float64` usa o formato `%g`: um serial grande ou um id numérico longo sairia como
> `"1.234567890123e+12"`, e `strconv.ParseFloat` até leria de volta — mas `paraCentavos`, que faz
> `SplitN(valor, ".", 2)` e `strconv.Atoi` da parte inteira, receberia `"1"` e `"234567890123e+12"`.
> Recusa silenciosa de linha boa, ou pior, valor errado. `FormatFloat(v, 'f', -1, 64)` é obrigatório,
> e tem teste próprio (§Plano de testes).

### Armadilha nomeada: o marcador `"1"` do Passe

`atendimento.go:324` é a **única** comparação de valor cru contra literal em todo o importador:
`if strings.TrimSpace(marcador) == "1"`. Cada `"1"` na matriz de presença vira um Passe.

- Se a célula guarda o **número** 1 → `float64(1)` → `FormatFloat` → `"1"` → casa. ✔
- Se a célula guarda o **texto** `"1"` → `string` → `"1"` → casa. ✔
- Se a célula for um **checkbox** (booleano `true`) → `"TRUE"` → **não casa**, e o Passe some **sem
  recusa e sem aviso**. ✘

Não há como decidir isto sem olhar a planilha, e a planilha não entra neste documento. Duas coisas
seguram o caso, e nenhuma delas é inventar que booleano vira `"1"` (isso seria adivinhar dado):

1. **A conversão é explícita e testada** — booleano vira `"TRUE"`, e existe teste que fixa isso. Se
   um dia a planilha virar checkbox, o comportamento é conhecido, não emergente.
2. **A contagem de passes é conferida por humano**, contra os números medidos que o runbook §5 já
   lista como "conferir que a carga parece certa". Uma queda de centenas de passes para zero é
   exatamente o que essa conferência pega — e é o mesmo mecanismo que já existe, não um novo.

> **V2 resolvida (2026-09-12) — verificado ao vivo, só metadata.** Checado contra a planilha real via
> Sheets API (`dataValidation`/`effectiveValue` de célula — nunca nome nem conteúdo de pessoa): o
> marcador de `Passe 2026` **é** um checkbox nativo (`dataValidation.condition.type == "BOOLEAN"`),
> mas configurado com **valor customizado numérico** em vez do par padrão `TRUE`/`FALSE`. Marcado →
> `effectiveValue.numberValue == 1` (**nunca** `.boolValue`); desmarcado → `effectiveValue` fica
> **ausente por completo** (não é `numberValue: 0`). Nenhuma célula testada tinha `numberFormat` — a
> aparência de checkbox vem inteira da `dataValidation`, não de formatação de número.
>
> **Isto muda o veredito do risco, não o desenho.** Por ser valor customizado numérico, e não
> booleano puro, o par que `values.batchGet` + `UNFORMATTED_VALUE` de fato entrega é
> (`float64(1)`, ausente) — a coluna "número" da tabela de conversão acima, **nunca** a coluna `bool`.
> Passado por `FormatFloat`, marcado vira `"1"` e casa com `atendimento.go:324` **sem nenhuma mudança
> de código**; desmarcado vira `""` pelo contrato de célula vazia (§D2) e não casa, corretamente. R1
> deixa de ser um risco em aberto: o cenário que descrevia (checkbox booleano puro virando `"TRUE"` e
> o Passe sumir em silêncio, sem recusa e sem aviso) **não é o formato da planilha real**.
>
> **Achado colateral, vira ponto de atenção para o Passo 8 (não é código novo, é verificação).** Numa
> varredura de linha completa, a **última coluna da matriz não tinha `dataValidation` do tipo
> `BOOLEAN`** — sugere coluna de borda (provável total/resumo), não marcador de presença. A leitura
> de sessão hoje (`atendimento.go:269-296`) já deriva `sessaoData` do cabeçalho de dia/mês daquela
> coluna e pula quando o dia não resolve (`sessaoData == ""`), o que **já** deveria excluir uma coluna
> de borda sem dia válido no cabeçalho — mas isso depende do cabeçalho estar vazio ali, não de checar
> `dataValidation`. Não filtrar por `dataValidation.condition.type == BOOLEAN` (ou por faixa
> explícita) continua sendo uma suposição — "toda coluna dentro da área lida é marcador" — que a
> planilha real já mostra ser falsa na borda. Fica registrado para o Passo 8/21 confirmarem qual das
> duas guardas (cabeçalho vazio ou `dataValidation`) realmente segura esse caso na prática, em vez de
> presumir que uma cobre a outra.

### Precisão de ponto flutuante em dinheiro

Uma célula de dinheiro calculada por fórmula pode carregar ruído binário (`0.30000000000000004`).
`FormatFloat(-1)` reproduz o ruído fielmente, e `paraCentavos` **recusa** (ele só aceita centavos
exatos — `planilha.go:155`, _"arredondar dinheiro em silêncio é o pior default possível aqui"_). O
resultado é uma recusa visível com coordenada no relatório, nunca um valor errado escrito. O risco
existe igual no `.xlsx` (o valor cacheado da fórmula tem o mesmo ruído), então **não é regressão** —
mas está registrado porque a primeira importação real com fonte viva é o momento em que apareceria.

### Eixo A1 → índice de matriz

`Celula(aba, "AB14")` precisa virar `celulas[aba][13][27]`. O pacote implementa o par
letras↔índice em ~25 linhas de stdlib (base-26 bijetiva, `A`=1 … `Z`=26, `AA`=27), com teste para
`Z`/`AA`/`AB`. **Colunas de duas letras não são hipótese:** a matriz `Passe 2026` tem ~50 colunas de
sessão, então passa de `Z` na vida real.

> **Invariante do índice:** toda faixa buscada **começa na linha 1 e na coluna A**. Por isso índice
> de matriz `i` = linha `i+1` e índice `j` = coluna `j+1`, sempre, sem offset guardado. É por isso
> que `Faixa` só oferece `LinhasIniciais` (primeiras N linhas) e **não** uma faixa arbitrária tipo
> `A5:Z99` ou `C1:Z99`: uma faixa com início deslocado quebraria essa aritmética em silêncio, e o
> ganho seria zero.
>
> **A metade da coluna faltava, e é tão load-bearing quanto a da linha (R2-F6).** `ResolverColunas`
> deriva a **letra** da coluna de `excelize.ColumnNumberToName(i + 1)` sobre o índice do slice
> (`planilha.go:75`), e `atendimento.go:273,316` fazem o mesmo para varrer as colunas de sessão do
> Passe. Se uma faixa começasse em `C`, todo mapa cabeçalho→letra sairia deslocado em duas colunas —
> e o sintoma não seria erro, seria **ler a coluna errada**. Hoje o tipo `Faixa` torna isso
> impossível de exprimir; o invariante fica escrito porque o que impede alguém de "otimizar" a
> busca mais tarde é a frase, não o tipo.

## D4 · Leitura em bloco e orçamento de quota

O `Analyst.md` fixou o requisito: a leitura por célula continua existindo, mas é servida de um
snapshot em memória, buscado em bloco. Traduzir `celulaCrua` para uma chamada HTTP por célula levaria
a matriz `Passe 2026` sozinha (246 nomes × ~50 colunas) a mais de dez mil requisições, contra uma
quota de **300 leituras/min por projeto**.

**Orçamento por invocação do importador — 6 requisições, fixas:**

| Etapa | Chamada | Requisições |
|---|---|---|
| Descobrir as abas de cada fonte (guarda de §D5; no Almoço, qual é a primeira — §D15) | `spreadsheets.get`, `fields=sheets.properties.title` (Atendimento/Membros, `ListarAbas`); `fields=sheets.properties(title,hidden)` (Almoço, `ListarAbasVisiveis`, §D15, R2-N1) | 3 (uma por planilha) |
| Baixar o conteúdo de cada fonte | `spreadsheets.values.batchGet` com **todas** as faixas daquela planilha | 3 (uma por planilha) |
| **Total** | | **6** |

`batchGet` aceita `Ranges(ranges ...string)` repetível e devolve `ValueRanges` **na mesma ordem das
faixas pedidas** (confirmado na fonte do módulo). Cinco abas de Almoço = cinco faixas numa
requisição, não cinco requisições.

**Faixas por fonte:**

| Fonte | Faixas | Observação |
|---|---|---|
| `almoco` | **só a primeira aba visível** (`ListarAbasVisiveis`), inteira (§D15) | AD-071 — sem guarda de nome; validação A1/T4 depois do download, erro se falhar. ~~Todas as abas listadas (§D14, AD-064)~~ |
| `atendimento` | `AF 2026`, `Passe 2026`, inteiras | |
| `membros` | `Master member list`, `Payment  History` inteiras; **`Form Responses 1` só a linha 1** | `colunasDaAba` (`membros.go:326`) lê **apenas o cabeçalho** dessa aba — buscar as linhas de dado seria trafegar dado pessoal que ninguém usa. `Faixa{Aba: "Form Responses 1", LinhasIniciais: 1}` |

**Notação A1 e a armadilha do nome com espaço.** Uma faixa que é a aba inteira é só o nome da aba;
nome com espaço **precisa de aspas simples**, e aspa simples dentro do nome dobra:

- `'Master member list'` · `'Payment  History'` (**dois espaços**, literal — `membros.go:14`) ·
  `'AF 2026'` · `'Passe 2026'` · `'Form Responses 1'!1:1`

O pacote tem um helper de citação (`citarFaixa`) com teste para nome com espaço, nome com aspa e nome
simples. Citar errado devolve `400 Unable to parse range`, que §D10 traduz para "aba não encontrada".

**Memória.** O maior snapshot é o Passe (~12 mil células) — alguns MB de `string` no pior caso. Não
há razão para streaming nem para paginação; o snapshot inteiro em memória é o desenho.

**Quota, na prática.** 6 requisições por invocação, contra 300/min por projeto (e 60/min por usuário).
Uma operadora rodando o ensaio dez vezes seguidas gasta 60. A frase do runbook §4 — _"Não existe
custo em rodar de novo"_ — passa a ser "há um custo, e ele é irrelevante nesta ordem de grandeza";
o runbook é ajustado (§Runbook) em vez de manter uma frase que deixou de ser literalmente verdadeira.

## D5 · Abas esperadas — a guarda contra aba nova

> **Superada para o Almoço em 2026-09-23 (AD-064) — ver §D14, por sua vez superada em parte por
> §D15 (AD-071, 2026-09-27).** Atendimento e Membros continuam exatamente como abaixo.

**O edge case mais perigoso do modo vivo**, e ele é de corrupção silenciosa, não de erro.
`ParseAlmoco` (`almoco.go:112-123`) itera `GetSheetList()` e trata **toda** aba como evento,
carimbando `anoCarga2026` em todas (`almoco.go:135`). Um `.xlsx` exportado é um retrato fechado; uma
planilha viva cresce. Uma aba de um evento de 2027 importaria com data **2026**, sem uma linha de
aviso.

**Desenho: conjunto declarado, comparação exata, recusa nomeada.** Cada fonte declara duas listas —
e a distinção entre elas é necessária, não decorativa:

| Lista | Significado | Almoço | Atendimento | Membros |
|---|---|---|---|---|
| **Abas lidas** | buscadas e parseadas | `Maio`, `Abril`, `Março`, `Fevereiro`, `Janeiro` (verificadas ao vivo, 2026-09-12) | `AF 2026`, `Passe 2026` | `Master member list`, `Payment  History` (**dois espaços, confirmado ao vivo**), `Form Responses 1` (só cabeçalho) |
| **Abas toleradas** | sabidamente existem, deliberadamente não lidas | _(nenhuma)_ | `AF 2025`, `Passe 2025` | _(nenhuma)_ |

> Nota: `Form Responses 1` é **lida** (só a linha de cabeçalho, para o relatório de colunas sem
> destino — `membros.go:314`), então ela é aba lida, não tolerada. A lista "toleradas" nasce vazia
> para Almoço e Membros, e existe porque a alternativa — tratar toda aba conhecida como aba a
> parsear — é o que produz o bug que esta guarda existe para impedir.

> **`AF 2025` e `Passe 2025` — toleradas do Atendimento, achado ao verificar a planilha viva
> (2026-09-12).** A verificação da planilha real via Google Sheets API, com o acesso já concedido,
> encontrou quatro abas, não duas: além de `AF 2026`/`Passe 2026` (lidas), a planilha carrega
> `AF 2025` e `Passe 2025` — o ano anterior, na mesma planilha. Decisão da dona: entram como
> **toleradas**, não lidas. A guarda sabe que existem e não recusa a carga por causa delas, mas nada
> de dentro delas é lido ou parseado — mesmo tratamento dado a uma coluna sem destino: reportado/
> ignorado, não é erro.

**A regra, antes de qualquer `batchGet`:**

```
encontradas := cliente.ListarAbas(planilhaID)
esperadas   := lidas ∪ toleradas

encontrada ∉ esperadas  →  RECUSA, nomeando a aba e a fonte
esperada   ∉ encontradas →  RECUSA, nomeando a aba e a fonte
```

**Recusa, não aviso, e não pulo em silêncio.** É o mesmo idioma de `ResolverColunas`, que recusa a
**aba inteira** quando um cabeçalho esperado sumiu (`planilha.go:44-53`): _"cabeçalho é contrato de
integração; uma planilha reorganizada em silêncio não deve produzir dado no lugar errado"_. A lista
de abas é o mesmo tipo de contrato, um nível acima. Pular a aba desconhecida com um aviso seria pior
do que parece: o aviso apareceria no fim de um relatório longo, depois de a carga inteira já ter
rodado, e a operadora leria "importou" antes de ler "e ignorei uma aba".

A mensagem carrega os dois consertos possíveis, porque só a dona sabe qual vale:

```
importacao: fonte "almoco": a planilha tem a aba "12 de abril", que não está na lista de abas
esperadas desta carga. Ou a aba é legítima e a lista precisa ser atualizada (abasLidasAlmoco2026,
em backend/internal/importacao/almoco.go — exige recompilar, como o ano da carga), ou a aba não
deveria ser importada. O importador não decide isto sozinho.
```

**Onde a lista do Almoço mora: constante em código, não em `fontes.json`.**

- **Segue AD-053 à risca.** Capacidade e ano do Almoço já são hardcoded por decisão da dona, com a
  consequência aceita de que _"uma carga futura com valores diferentes exige editar essas constantes
  e recompilar"_. O conjunto de abas é dado da mesma natureza — ele decide **quais eventos existem** e
  com que ano são carimbados. Deixá-lo num arquivo de config enquanto o ano que o acompanha é
  constante de compilação seria incoerente e perigoso: alguém acrescenta a aba de 2027 ao arquivo, o
  importador aceita, e `anoCarga2026` carimba 2026. É literalmente o bug que a guarda impede,
  reintroduzido por outra porta.
- **`fontes.json` fica fora do git** (§D6). Uma lista que decide o que é importado e com que ano
  precisa passar por revisão de diff, não por edição de arquivo não versionado.

Para `atendimento` e `membros` os nomes de aba **já são literais em código** (`membros.go:13-15`,
e `executar.go:313,319` passa `"AF 2026"`/`"Passe 2026"`) — a guarda só formaliza o que já existe.

> **Assimetria a não confundir com incoerência (Fase 3, R1-N6):** o Atendimento **deriva o ano do
> nome da aba** (`anoDoNomeDaAba`, `atendimento.go:341-350`, regexp `\d{4}`), então uma aba
> `Passe 2027` que fosse lida se carimbaria sozinha com 2027. O Almoço **não tem ano no nome da aba**
> (`Maio`, `Abril`, …): a data sai do cabeçalho `B1` (dia+mês) mais a constante `anoCarga2026`
> (`almoco.go:135`). É exatamente por isso que a guarda de abas é **mais crítica no Almoço** do que
> nas outras duas fontes — lá, e só lá, uma aba nova importaria com o ano errado em silêncio.

> **Os cinco nomes, verificados na planilha viva (2026-09-12) — fecha V1.** A Fase 2 deixou
> `abasLidasAlmoco2026` como `TODO` porque os nomes eram dado que o documento não tinha. A
> verificação via API, com o acesso já concedido, devolveu-os, e eles entram aqui pelo **mesmo
> critério que já pôs `AF 2025`/`Passe 2025` neste documento**: nome de aba é contrato de integração,
> não dado pessoal — são cinco nomes de mês, sem uma linha de conteúdo:
>
> ```go
> // Ordem = ordem das Faixas = ordem do Hash (§D8). Não reordenar sem motivo.
> var abasLidasAlmoco2026 = []string{"Maio", "Abril", "Março", "Fevereiro", "Janeiro"}
> ```
>
> O coder **continua não inventando** nome de aba: confere contra `ListarAbas` no primeiro
> `--simular` (Passo 23) e, se divergir, a guarda recusa — que é o comportamento certo.

> ⚠️ **`Março` e a comparação exata — armadilha nomeada na Fase 3 (R1-W6).** A guarda compara strings
> **byte a byte**, e `ç` tem duas representações Unicode válidas: NFC (`U+00E7`, um code point) e NFD
> (`c` + `U+0327`, dois). As duas são **visualmente idênticas** no terminal e no editor. Se a
> constante for **digitada à mão** num editor que normaliza diferente do que o Sheets devolve, a
> guarda recusa a carga com uma mensagem dizendo que a aba `"Março"` não é a aba `"Março"` — e a
> operadora perde a tarde. Duas defesas, as duas baratas:
> 1. **A constante é preenchida copiando a saída de `ListarAbas`** (ou o `Aba` de um relatório
>    anterior), **nunca redigitada**. É a mesma disciplina de "não inventar dado", por outro motivo.
> 2. A mensagem de recusa imprime os nomes com **`%+q`** (que escapa não-ASCII para `ç`) junto
>    do `%q` legível, **só quando** os conjuntos divergem apenas em normalização. Sem isso o erro é
>    literalmente indepurável a olho nu.
>
> Normalizar (`golang.org/x/text/unicode/norm`) foi considerado e **recusado**: `x/text` já é
> dependência direta (`go.mod:10`), mas normalizar na comparação afrouxa o contrato "nome exato" para
> resolver um caso que a defesa 1 elimina na origem.

## D6 · Configuração da fonte — o link vira `fontes.json`

A dona respondeu **por link/URL da planilha** (Q5). O mecanismo concreto era decisão desta fase.

**Decisão: um arquivo JSON em `dados-reais/fontes.json`**, com o link colado inteiro, uma chave por
nome lógico. Caminho default `<--dados>/fontes.json`, sobrescrevível por `--fontes` (resolvida contra
`--raiz`, como todo caminho — `Architect.md` §D1 da spec-mãe, R1-B5).

```json
{
  "almoco":      "https://docs.google.com/spreadsheets/d/<ID>/edit#gid=0",
  "atendimento": "https://docs.google.com/spreadsheets/d/<ID>/edit",
  "membros":     "https://docs.google.com/spreadsheets/d/<ID>/edit"
}
```

**Por que arquivo, e não flag de CLI nem env var:**

| Candidato | Por que não |
|---|---|
| **3 flags de CLI** (`--planilha-almoco=...`) | Uma URL de Sheets tem ~90 caracteres. Três delas em toda invocação, num comando que a operadora repete dezenas de vezes no ciclo "corrige a planilha → roda de novo", é hostil. A invocação de produção (runbook §7.5) já tem cinco linhas de `env -u` + flags |
| **3 env vars** | Mesmo problema de digitação, mais dois agravantes: `cmd/importar` **não carrega `.env` de propósito** (`main.go:7-11`, §R13 da spec-mãe — carregá-lo faria todo `--producao` morrer na Barreira 1), então as vars teriam de ser digitadas ou exportadas à mão a cada shell; e env var aparece em `ps`, em histórico de shell e em transcrição de sessão mais facilmente que um arquivo |
| **Versionado no repositório** | É a sub-pergunta que o `Analyst.md` §Q5 levantou. O ID **não é credencial** — mas **é** um ponteiro para um documento privado com dado pessoal real, e a postura do repositório é "nada sobre o dado real entra no git". Versionar seria a única das opções que muda essa postura, e não há ganho que pague |

**A favor do arquivo, além da eliminação acima:** ele mora exatamente onde os três `.xlsx` moravam.
O passo "preparar a pasta" do runbook §3 não desaparece — ele encolhe de três arquivos binários de
dado pessoal para **um arquivo de texto com três links**. É a mesma forma mental, com muito menos
risco, e `dados-reais/` continua necessária de qualquer jeito (é onde `relatorios/` mora).

**Regras de leitura — falha dura, nunca default silencioso** (`Analyst.md` §Comportamento):

| Situação | Comportamento |
|---|---|
| Arquivo não existe | Recusa nomeando o caminho procurado e o que ele deve conter |
| JSON inválido | Recusa dizendo que o arquivo não é um JSON de fontes válido — **sem ecoar o conteúdo** |
| Chave ausente ou valor vazio | Recusa **nomeando qual das três** faltou. Nunca importa parcialmente |
| Chave desconhecida | Recusa nomeando-a — protege contra `"almoço"` com cedilha e contra typo silencioso |
| Valor não é link nem ID reconhecível | Recusa nomeando a chave, **sem ecoar o valor** |

**`ExtrairID` — o que é aceito:**

- URL completa: casa `/spreadsheets/d/<ID>` e pega o `<ID>` (`[A-Za-z0-9-_]+`). Funciona com
  `/edit`, `#gid=...`, `?usp=sharing` e o que mais o browser pendurar no fim.
- ID nu (a string inteira casa `[A-Za-z0-9-_]{20,}` e não contém `/`), porque colar o ID em vez do
  link é o engano simpático, e aceitá-lo não é adivinhar nada.
- **Qualquer outra coisa é erro.** Um link de Google Docs, de Drive, ou uma URL encurtada não é
  aceita — não há como resolver sem chutar.

> **`#gid=` é ignorado, deliberadamente.** O `gid` aponta para a aba que estava aberta quando a dona
> copiou o link — é acidente de navegação, não configuração. A identidade de aba neste importador é
> **por nome**, sempre (§D5), pelo mesmo motivo que a identidade de coluna é por texto de cabeçalho e
> nunca por posição (`planilha.go:44-53`).

**`.gitignore` — uma linha nova, nomeada e justificada.** `/dados-reais/` (camada 1) já cobre o
arquivo no lugar certo, e a camada 2 (extensões de planilha) **não cobre `.json`**. Fica proposta uma
camada 3 curta, no idioma que o próprio `.gitignore` exige (_"exceção NOMEADA aqui, com
justificativa"_), cobrindo o vetor "salvei na raiz do repo por um segundo":

```gitignore
# Camada 3 — o apontador das fontes vivas (specs/archive/2026-09-27-importador-fonte-google-sheets).
# Não é credencial nem dado pessoal: é o LINK das três planilhas reais. Fica
# fora do git pela mesma postura de "nada sobre o dado real entra no git", e
# porque a camada 2 (extensões de planilha) não alcança .json.
fontes.json
```

> **O `fontes.json` no lugar certo já tem duas proteções, não zero (R2-F10).** Além da camada 1
> (`/dados-reais/`), o gate de commit `scripts/no-planilhas.mjs --area` **já recusa qualquer arquivo**
> sob um segmento `dados-reais/`, _"em qualquer profundidade e QUALQUER extensão — inclusive .md,
> .json"_ (o próprio script diz isso em `:19-24`). A camada 3 proposta aqui, portanto, **não** é o que
> protege o arquivo no lugar certo: ela cobre o vetor "salvei o `fontes.json` fora de
> `dados-reais/` por um segundo" — que é o mesmo vetor da camada 2, para uma extensão que a camada 2
> não alcança. Continua valendo a pena; só não é a primeira linha de defesa, e dizer o contrário
> subestimaria a proteção existente.

> **Nenhuma regra de negação (`!`) dentro de `/dados-reais/`.** O `.gitignore` proíbe isso
> explicitamente (_"uma exceção mal escrita é como um arquivo de dado pessoal escapa"_). Consequência
> prática: **não existe `fontes.exemplo.json` versionado**. O modelo do arquivo vive no runbook, em
> bloco de código — texto, não arquivo.

## D7 · Credencial de leitura — `EVINHA_CREDENCIAL_GOOGLE_SHEETS`

**Nome da variável: `EVINHA_CREDENCIAL_GOOGLE_SHEETS`.** Confirmado contra o padrão existente
(`EVINHA_CREDENCIAL_PRODUCAO`, `carga/producao.go:37`), que é `EVINHA_CREDENCIAL_<papel>`.

A simetria estrita pediria `EVINHA_CREDENCIAL_PLANILHAS` — e é justamente por isso que ela é
recusada. As duas credenciais **não podem ser confundidas uma com a outra**: é a restrição dura do
`Analyst.md` §Regras, e confundi-las esvazia a Barreira 2. `EVINHA_CREDENCIAL_PRODUCAO` e
`EVINHA_CREDENCIAL_PLANILHAS` compartilham prefixo longo e divergem só no fim — o pior formato
possível para duas coisas que precisam ser visualmente distintas num comando de cinco linhas.
`GOOGLE_SHEETS` diz o que é e **não pode ser lido como "produção"** em leitura rápida. Distinção
vence simetria quando o custo do engano é escrever no banco da associação.

**A credencial:** service account dedicada, em **projeto GCP novo**, criada fora desta spec
(decisão da dona, Q1). Sheets API + Drive API habilitadas no projeto; chave JSON **fora do
repositório e fora de `dados-reais/`** — mesma regra do runbook §7.2 e do `.gitignore`
(`service-account*.json`).

### Escopo — o default da biblioteca é perigoso e precisa ser sobrescrito

> ⚠️ **Achado verificado na fonte do módulo pinado, não presumido.**
> `sheets.NewService` aplica, **por default**, cinco escopos:
> `drive`, `drive.file`, `drive.readonly`, `spreadsheets` e `spreadsheets.readonly`
> (`sheets-gen.go:124-133`) — isto é, **leitura e escrita** de todo o Drive e de todas as planilhas.
> O código comenta que os defaults são *prepended* justamente para que escopo explícito do chamador
> vença. Portanto:

```go
sheets.NewService(ctx,
    option.WithCredentialsFile(caminhoCredencial),
    option.WithScopes(sheets.SpreadsheetsReadonlyScope), // OBRIGATÓRIO — sem isto, o token nasce read-write
)
```

Sem `WithScopes`, o token é mintado com poder de **escrita** sobre a planilha, contrariando
frontalmente o `Analyst.md` §Regras (_"a credencial não deve ter permissão de escrita na planilha,
mesmo que o código nunca escreva — defesa em profundidade, não confiança no código"_). Esta linha
tem teste próprio (§Plano de testes) porque a ausência dela **não produz nenhum sintoma observável**
no caminho feliz.

**Drive API não é usada por este desenho.** Só `spreadsheets.readonly`. A `modifiedTime` do Drive foi
considerada como âncora e recusada em §D8; pedir `drive.readonly` daria à service account leitura de
**todo** arquivo compartilhado com ela, para servir metadado que não decide nada. A API estar
habilitada no projeto é inofensivo — o escopo é que governa.

### As duas credenciais são eixos ortogonais — e há mecanismo, não só promessa

| | Credencial de **leitura** | Credencial de **escrita** |
|---|---|---|
| Var | `EVINHA_CREDENCIAL_GOOGLE_SHEETS` | `EVINHA_CREDENCIAL_PRODUCAO` |
| Projeto | projeto GCP novo, dedicado | `evinha-6fc89` |
| Poder | ler as planilhas compartilhadas com ela | escrever no Firestore de produção |
| Quando é exigida | **sempre** — inclusive `--simular` contra o emulador | só `--producao` (Barreira 2) |

**A defesa estrutural, e é a mais forte:** a credencial de leitura vive num **projeto GCP
diferente** de `evinha-6fc89` e de `test-evinha`. Ela não tem, e não pode adquirir por engano de
configuração, nenhum acesso ao Firestore de lugar nenhum. Mesmo que alguém a aponte na variável
errada, ela não escreve em banco nenhum — falha ruidosa na conexão, não escrita silenciosa.

**A defesa por mecanismo (L-015 — _invariante declarado sem mecanismo é dívida invisível_):** se as
duas variáveis estiverem setadas e apontarem para **o mesmo arquivo** (comparação por caminho
absoluto, com symlinks resolvidos), o importador **recusa antes de qualquer leitura**:

```
importar: EVINHA_CREDENCIAL_GOOGLE_SHEETS e EVINHA_CREDENCIAL_PRODUCAO apontam para o mesmo
arquivo. A credencial de leitura das planilhas tem de ser uma service account própria, separada
da credencial de escrita em produção — se as duas forem a mesma, a Barreira 2 deixa de significar
alguma coisa, porque a credencial de produção passaria a estar presente em toda execução de
ensaio. Ver o runbook, seção de pré-requisitos.
```

A restrição do `Analyst.md` deixa de ser uma frase num documento e passa a ser uma recusa.

### Falhas de credencial — o que cada uma diz

| Situação | Mensagem (resumo — texto completo em §D10) |
|---|---|
| Var ausente | Nomeia a var, diz que ela aponta para o JSON da service account de leitura, e que não há fallback para ADC |
| Aponta para caminho que não é arquivo legível | Mesmo idioma da Barreira 2 (`producao.go:131-136`) |
| Arquivo não é JSON de service account | Recusa dizendo isso — **nunca ecoa o conteúdo do arquivo** (é uma chave privada) |
| Mesma da credencial de produção | A recusa acima |

**Sem fallback para Application Default Credentials**, pelo mesmo motivo da Barreira 2: _"eu estava
logada como owner no gcloud"_ não deve ser suficiente para ler dado pessoal real. Se a credencial
não foi apontada deliberadamente, o importador não lê.

## D8 · Âncora de conteúdo — hash do snapshot lido

O achado central da Fase 1: a **Barreira 3** (conferência revalidada) e o **id determinístico** do
doc de `importacoes` (AD-048) são construídos sobre o `sha256` dos bytes dos três `.xlsx`. Com Q7 =
migração total, não há bytes de arquivo. Esta seção diz o que fica no lugar — e, com igual cuidado,
**o que não fica**.

### A âncora: `sha256` canônico do snapshot

Não é o hash do arquivo; é o hash **do que foi lido**. Sobre o snapshot em memória
(`googlesheets.Snapshot.Hash()`), com codificação injetiva:

```
h := sha256()
para cada aba, em s.Abas() — a ordem em que as Faixas foram PEDIDAS:
    h ← uint32(len(nomeAba)) ‖ nomeAba
    h ← uint32(qtdLinhas)
    para cada linha:
        h ← uint32(qtdCelulas)
        para cada célula:
            h ← uint32(len(valor)) ‖ valor       // valor já convertido por §D3
```

**Todo campo é prefixado por comprimento.** Sem isso, `["ab","c"]` e `["a","bc"]` produziriam o
mesmo fluxo de bytes e o mesmo hash — uma colisão trivial que tornaria a barreira decorativa.

> ⚠️ **A ordem de iteração é parte do contrato, não detalhe — corrigido na Fase 3 (R1-B4).** A Fase 2
> escreveu _"na ordem declarada (a lista de §D5)"_, o que é impossível de honrar dentro de
> `googlesheets`: o pacote é genérico e **não conhece §D5** (§D2, AD-059). A formulação correta, e a
> única implementável: o `Hash()` itera **`s.Abas()`**, que é a ordem em que as `Faixa`s foram
> pedidas a `Baixar` — e quem pede é o chamador, a partir da lista declarada de §D5. O efeito é o
> mesmo que a Fase 2 queria (reordenar abas no browser não invalida a conferência, porque
> `ListarAbas` não decide ordem nenhuma aqui), mas agora está dito de forma que o pacote consegue
> cumprir.
>
> **Três proibições explícitas, porque cada uma é um bug silencioso ou catastrófico:**
> 1. **Nunca iterar um `map[string][][]string` diretamente.** A ordem de iteração de mapa em Go é
>    **aleatorizada por execução**: o hash mudaria a cada invocação, a Barreira 3 recusaria **toda**
>    execução real e o id determinístico deixaria de ser determinístico. É o modo de falha mais
>    destrutivo desta seção, e o mais fácil de escrever sem perceber.
> 2. **Nunca ordenar (`sort.Strings`) as abas.** Ordenar esconde a proibição 1 em vez de resolvê-la e
>    desacopla o hash da ordem realmente lida.
> 3. **`LidoEm` NÃO entra no hash.** É campo do `Snapshot` e um hash montado sobre a struct inteira
>    (`%v`, `gob`, reflexão) o incluiria — e aí duas leituras do mesmo conteúdo nunca mais batem.
>    Só nome de aba, contagens e valores de célula entram. O teste G8 afirma as três.

**Propriedades, afirmadas por teste (§Plano de testes):**

| Propriedade | Vale? |
|---|---|
| Mesmos valores lidos → mesmo hash, em invocações diferentes | **Sim** — é o que torna a Barreira 3 possível |
| Qualquer alteração num valor lido → hash diferente | **Sim** |
| Mudança cosmética (formato, largura de coluna, comentário, ordem de abas) → hash igual | **Sim, deliberado** — ver abaixo. ⚠️ *Almoço (R2-N1): a "ordem de abas" deixou de ser cosmética desde §D14 e continua não sendo com §D15. Reordenar de forma que outra aba vire a primeira visível muda o hash, porque outra aba passa a ser lida. Mudar a ordem das abas 2+ ou editá-las não muda o hash.* |
| Alteração em faixa **não lida** (ex.: linha 2+ de `Form Responses 1`) → hash igual | **Sim** — o hash cobre o que foi lido |
| O hash contém conteúdo de célula | **Não** — é digest, como o `sha256` de hoje. Pode ir para relatório e Firestore |

> **"Impressão digital do que foi lido, não do recipiente" é uma mudança de semântica, e é para
> melhor.** O `sha256` do `.xlsx` mudava se alguém só mexesse na largura de uma coluna — barulho que
> invalidaria a conferência sem nenhum dado ter mudado. O hash do snapshot muda exatamente quando
> muda algo que o importador leria. É mais preciso, e é mais frouxo: os dois, de propósito.

### Como a Barreira 3 continua funcionando, passo a passo

| | Hoje (`.xlsx`) | Com fonte viva |
|---|---|---|
| Conferência (`--producao --simular`) | `HashArquivo` dos 3 arquivos → `conferencia.json` | busca os 3 snapshots → `Hash()` de cada → `conferencia.json` |
| Execução real | recalcula o hash dos arquivos de agora → `AbrirProducao` compara | busca os 3 snapshots **de agora** → `Hash()` de cada → `AbrirProducao` compara, **sem nenhuma mudança de lógica** |
| Planilha editada entre as duas | hashes divergem → **recusa** | hashes divergem → **recusa** |
| Janela de 60 min, destino, política | inalteradas | inalteradas |

**A pergunta que a Barreira 3 existe para responder — _"você leu ESTES dados antes de escrever?"_ —
continua respondida.** A decisão de aceitar ou recusar segue inteira em `carga.AbrirProducao`
(`producao.go:177-183`), testada sem tocar disco; só muda de onde os hashes vêm.

**E há um ganho real, não previsto na Fase 1.** Hoje existe uma janela minúscula entre
`HashArquivo` (`conferencia.go:176`) e `AbrirPlanilha` (`executar.go:289`): o arquivo é hasheado e
**depois** aberto, e nada impede que mude entre as duas. Com o snapshot, **o que é hasheado é
exatamente o que é parseado** — a mesma matriz em memória, já buscada. Essa janela fecha.

### O id determinístico (AD-048)

`idDeterministicoImportacao` passa a ser `sha256` dos três hashes de snapshot (nomeados, em ordem
fixa) + destino. A trava continua sendo `tx.Create` colidindo com `AlreadyExists` na mesma
transação que verifica o alvo vazio — **nenhuma mudança de mecanismo**, só de insumo. As chaves
passam de `almoco.xlsx`/`atendimento.xlsx`/`membros.xlsx` para `almoco`/`atendimento`/`membros`
(§Modelo de dados).

Honestidade sobre o que essa trava sempre protegeu: ela impede **a mesma carga, sobre os mesmos
dados, duas vezes**. Ela nunca impediu "rodar de novo depois de corrigir um typo" — hoje isso muda o
`.xlsx`, muda o hash, muda o id, e a segunda execução não colide. Com fonte viva é idêntico. Quem
segura o caso geral é a **Barreira 5** (alvo vazio), que é estrutural e continua intacta.

### O que fica descoberto — risco aceito, nomeado

A dona aceitou explicitamente abrir mão de garantia de integridade bit-a-bit: _"não estamos numa
realidade que race conditions sejam preocupação"_. O que exatamente foi aceito:

| # | O que se perde | Detecção | Por que não invento substituto |
|---|---|---|---|
| **P1** | **Atomicidade entre as três fontes.** As três buscas são três requisições, em instantes diferentes. Se a dona editar durante os segundos da leitura, o snapshot pode misturar estados, e a resolução de identidade opera sobre um par que nunca existiu junto | **Nenhuma.** Não há mecanismo, e não vou fingir que há | Sheets **não documenta** isolamento de snapshot entre requisições — nem, estritamente, entre as faixas de um mesmo `batchGet`. Afirmar consistência aqui seria inventar garantia |
| **P2** | **O artefato imutável arquivável.** Um `.xlsx` podia ser reaberto um ano depois para provar o que foi importado | Sobram o hash e o relatório de coordenadas | Guardar uma cópia do snapshot em disco **recriaria** o vetor de dado pessoal em arquivo que esta feature elimina, e o `Analyst.md` §Privacidade proíbe dump de resposta |
| **P3** | **O caminho offline.** Sem rede ou com a API fora do ar no dia do lançamento, não existe plano B — era o principal argumento da recomendação (a) da Fase 1, que Q7 reverteu | A falha é ruidosa e antes de qualquer escrita (§D9) | Um modo `.xlsx` de emergência é exatamente a convivência de dois modos que a dona recusou. Fica em §Riscos, visível, não escondido |

**P1 é o risco aceito propriamente dito**, e é a frase da dona aplicada. **P2 e P3 são consequências
da migração total** que valem estar escritas para que ninguém as descubra no pior dia.

Mitigação barata que **não** é uma garantia e está registrada como tal: a leitura leva segundos, e a
operadora é a mesma pessoa que edita as planilhas. O runbook ganha uma linha — _não editar as
planilhas durante a execução do importador_ — que é disciplina, não mecanismo, e está marcada assim.

## D9 · Ordem de execução — buscar tudo antes de abrir o destino

O `Delta.md` já exigia que a busca acontecesse antes de travar o alvo (uma falha de rede na posição
atual deixa um doc `em-andamento` órfão, e em produção interromper no meio custa um reset completo —
runbook §7, spec-mãe §R6). Com a âncora de §D8 a exigência fica **mais forte**: os hashes vêm do
snapshot, e `AbrirProducao` precisa deles para a Barreira 3. Logo a busca precisa acontecer **antes
até de abrir o client de produção**.

**Nova ordem, em `cmd/importar`:**

```
0. pré-checagens LOCAIS, sem rede e sem dado                    (§D9, R1-W1 + R2-F2)
   · guarda de credencial compartilhada (§D7)
   · se --producao: FIRESTORE_EMULATOR_HOST ausente? credencial de produção legível?
   · se --producao: --guardas-de-data coletiva RECUSADA  ← R2-F2
   · se --nuvem: a frase de confirmação digitada
   · se --producao sem --simular: --conferido e --backup presentes
1. ler fontes.json                     → 3 links → 3 Sheet IDs        (§D6)
2. abrir o cliente Sheets              → credencial, escopo read-only (§D7)
3. guarda de abas, por fonte           → ListarAbas × 3               (§D5)
4. baixar                              → batchGet × 3 → 3 snapshots   (§D4)
5. hashes dos snapshots                                               (§D8)
   ───────── a partir daqui, nenhuma leitura de planilha acontece ─────────
6. abrir o destino                     → carga.Abrir / AbrirProducao (Barreiras 1,2,3)
7. Executar(ctx, client, token, opts, fontes)  → Barreiras 5,6 → 4 → escrita
```

> **O passo 0 é correção da Fase 3 (R1-W1), e o motivo é uma regressão real que a Fase 2 não viu.**
> Hoje a sequência de `--producao` é o inverso: `main.go:139` chama `AbrirProducaoParaSimular`
> (Barreiras 1 e 2) **antes** de qualquer leitura, e `main.go:102-104` pede a frase de confirmação do
> `--nuvem` **antes** de `carga.Abrir`. Com a ordem nova sem o passo 0, uma invocação de `--producao`
> num shell que ainda tem `FIRESTORE_EMULATOR_HOST` setada — que é **o engano que a Barreira 1
> existe para pegar**, e o runbook §7.5 monta o ambiente à mão justamente por isso — passaria a
> **baixar as três planilhas vivas de dado pessoal real antes de falhar**. Idem para o `--nuvem`: a
> operadora perderia a chance de abortar antes de o dado atravessar a rede, porque a pergunta viria
> depois da leitura. Isso contraria §D12 (_"rede em toda execução"_ é consequência aceita; **rede
> numa execução que já se sabia condenada não é**).
>
> **A lista tem de ser a lista inteira — completada no Round 2 (F2).** A primeira versão do passo 0
> esqueceu a recusa de `--guardas-de-data` na forma coletiva, que hoje vale **incondicionalmente em
> `--producao`**, e nos **dois** caminhos: `AbrirProducao:140-145` e `AbrirProducaoParaSimular:256-261`
> (a duplicação é deliberada naquele arquivo). Hoje ela aborta antes de qualquer leitura; sem ela no
> passo 0, um `--producao --guardas-de-data=suspender` voltaria a **baixar as três planilhas de dado
> pessoal real antes de falhar** — exatamente a regressão que o passo 0 existe para impedir, deixada
> pela metade. Uma pré-checagem incompleta é pior que nenhuma: dá a impressão de que o problema foi
> resolvido. **Regra para o Passo 15:** toda recusa incondicional de `--producao` que não dependa de
> ler planilha tem de estar no passo 0.
>
> **O passo 0 não é barreira e não substitui nenhuma.** As Barreiras 1, 2 e 3 continuam onde estão,
> dentro de `carga.AbrirProducao`/`AbrirProducaoParaSimular`, com a mesma lógica e a mesma ordem
> (§D11) — o passo 0 é uma **pré-checagem local e barata** que falha cedo pelos mesmos motivos, sem
> ler planilha nenhuma. Duplicação deliberada, no mesmo idioma com que `AbrirProducaoParaSimular` já
> duplica as Barreiras 1-2 de `AbrirProducao` em vez de extrair um helper. Se as duas divergirem, a
> que decide é sempre a de `carga/producao.go`: o passo 0 só pode **recusar antes**, nunca autorizar.

**`Executar` deixa de fazer I/O de planilha.** Some dela: `resolverContraRaiz` para os três
caminhos, as três chamadas a `AbrirPlanilha` (`executar.go:289-300`) e a chamada a
`HashesDosTresArquivos` (`executar.go:260`). Entra um parâmetro com o que já foi lido:

```go
// FonteLida é uma fonte já buscada: o snapshot em memória, atrás da interface
// (Executar não faz I/O), mais a proveniência que o doc de importacoes grava.
type FonteLida struct {
    Planilha   Planilha  // o snapshot; só Celula/Linhas são visíveis daqui (§D1)
    PlanilhaID string    // Sheet ID — proveniência (§Modelo de dados)
    Hash       string    // sha256 do snapshot (§D8)
    LidoEm     time.Time // instante da leitura, UTC
}

// FontesLidas são as três fontes já buscadas — montadas por cmd/importar
// ANTES de qualquer contato com o destino (§D9). Executar não faz I/O de
// planilha: recebe dado em memória.
type FontesLidas struct {
    Almoco      FonteLida
    Atendimento FonteLida
    Membros     FonteLida
}

// Hashes devolve o mapa "almoco"|"atendimento"|"membros" → sha256 que a
// Barreira 3 (via MontarOpcoesProducao) e o id determinístico consomem. Os
// dois consumidores leem por chave nomeada, nunca por iteração — ordem de
// mapa não decide nada aqui (ao contrário de §D8).
func (f FontesLidas) Hashes() map[string]string

func Executar(ctx context.Context, client *firestore.Client, token carga.Autorizacao,
              opts OpcoesExecucao, fontes FontesLidas) (*Relatorio, error)
```

> **Por que `FonteLida` e não três `Planilha` + um mapa de hashes — corrigido na Fase 3 (R1-B1).** A
> Fase 2 desenhou `FontesLidas` com `Planilha` + `Hashes map[string]string`, e com isso o campo
> `fontes` de `importacoes/{id}` (§Modelo de dados) **era impossível de montar**: ele exige `hash`,
> `planilhaId` e `lidoEm` **por fonte**, e nem `planilhaId` nem `lidoEm` chegavam a `Executar` —
> `LidoEm()` é método do `Snapshot`, que os campos tipados como `Planilha` não expõem (e não devem
> expor, §D1). O coder bateria nisso no Passo 12 e teria de improvisar um contrato no meio da
> implementação. `FonteLida` carrega a proveniência junto com o dado, que é onde ela pertence.

**Três ganhos que não são estéticos:**

1. **Falha de rede dentro da janela de escrita vira impossível por construção**, não por cuidado.
   Nas Fases 4 e 5 de `Executar` não existe mais nada que possa falhar por rede de planilha.
2. **`Executar` fica testável sem rede nenhuma** — recebe `Planilha`, e o teste passa um
   `googlesheets.DeMatriz`. É o mesmo ganho que `SondaDeAlvo` deu às Barreiras 5/6 (R2-F3).
3. **A ordem "buscar → conferir → conectar → escrever" fica legível em `main.go`**, que é onde a
   operadora e o revisor procuram a sequência.

`--raiz` e `--dados` **continuam existindo e continuam necessárias**: `relatorios/` mora em
`<dados>/relatorios/`, `conferencia-<ts>.json` também, e `fontes.json` é resolvida contra elas por
default. Elas deixam de localizar **dado bruto**, e só isso (fecha o `[condicionado a Q5]` do
`Delta.md`).

> **Mas os campos `Raiz`/`Dados` saem de `OpcoesExecucao` (Fase 3, R1-N2).** Verificado: dentro de
> `Executar` eles têm **um único uso** — `dadosDir := resolverContraRaiz(opts.Raiz, opts.Dados)`
> (`executar.go:236`), que existe só para montar os três caminhos `.xlsx`. Removido o I/O de
> planilha, os dois campos ficam **mortos na struct** de uma função cuja tese é justamente "não faço
> I/O". `cmd/importar` não perde nada: já tem o seu próprio `resolverContraRaizCLI` (`main.go:236`) e
> é ele quem resolve `relatorios/`, `conferencia-*.json` e `fontes.json`. `resolverContraRaiz` e o
> teste `TestResolverContraRaiz_NaoResolveContraCWD` (`executar_test.go:121`) **ficam** — a função
> continua correta e o teste continua valendo; só deixa de ter chamador em `Executar`. (Se ao fim do
> Passo 12 ela ficar sem nenhum chamador no pacote, o Passo 12 decide entre mantê-la com comentário
> ou movê-la — o que não pode é ficar dívida silenciosa.)

## D10 · Falha de rede e de API — taxonomia e mensagens em pt-BR

Hoje o importador é offline depois que o `.xlsx` está na pasta. Esta é a classe de falha nova. Toda
mensagem é **pt-BR**, nomeia **qual fonte** e **qual classe**, e diz o conserto.

> ⚠️ **Achado verificado, e é uma regra de privacidade com mecanismo.**
> `googleapi.Error.Error()` imprime **o corpo cru da resposta** quando `Message` e `Errors` vêm
> vazios: `"googleapi: got HTTP response code %d with body: %v"` (`googleapi.go:94-97`; o campo
> `Body string` é _"the raw response returned by the server"_). Ou seja, **`fmt.Errorf("...: %w",
> err)` sobre um erro da Sheets API pode imprimir corpo de resposta no terminal e no log.**
>
> **Regra, checável em revisão:** nenhum erro da Sheets API é envolvido com `%w`/`%v` em nada que
> chegue à operadora. O adaptador faz `errors.As(&googleapi.Error{})`, lê **apenas `.Code`**, e
> devolve um erro de **conjunto fechado**. `.Body`, `.Message`, `.Details` e `.Errors` **nunca**
> entram na saída. É a mesma disciplina de `normalizarData`/`paraCentavos`, que nunca interpolam o
> valor cru (§D8 da spec-mãe), aplicada à nova fronteira — e é a resposta concreta ao agravamento do
> vetor 8 que o `Analyst.md` §Riscos apontou.

| Classe | Gatilho | Mensagem (pt-BR, resumida) | Transitória? |
|---|---|---|---|
| **Configuração** | `fontes.json` ausente/inválida/incompleta | §D6 | não |
| **Credencial ausente** | var não setada | `EVINHA_CREDENCIAL_GOOGLE_SHEETS ausente — o importador lê as planilhas por uma service account apontada explicitamente e NUNCA cai em Application Default Credentials. Ver o runbook, pré-requisitos.` | não |
| **Autenticação** | 401; chave revogada, SA desabilitada, relógio fora | `não foi possível autenticar na API do Google Sheets com a credencial de EVINHA_CREDENCIAL_GOOGLE_SHEETS (HTTP 401) — a chave pode ter sido revogada ou a service account desabilitada. Isto é falha de AUTENTICAÇÃO, não de acesso à planilha.` | não |
| **Permissão** | 403 | `a credencial autenticou, mas não tem acesso à planilha da fonte "membros" (HTTP 403). Compartilhe a planilha, como leitor, com <client_email da SA>. Isto é diferente de falha de autenticação.` | não |
| **Não encontrada** | 404 | `a planilha da fonte "almoco" não foi encontrada (HTTP 404) — o link em fontes.json pode estar errado, ou a planilha foi movida para o lixo.` | não |
| **Aba inexistente** | 400 `Unable to parse range` | `a fonte "atendimento" não tem a aba "Passe 2026" (ou o nome mudou).` + a guarda de §D5 | não |
| **Quota** | 429 | `a API do Google Sheets recusou por limite de requisições (HTTP 429). Nada foi escrito. Espere um minuto e rode de novo.` | **sim** |
| **Transporte** | timeout, DNS, TLS, 5xx | `falha de rede ao ler a fonte "almoco" — a fonte do importador é a planilha viva no Google Sheets, então ele exige rede. Nada foi escrito.` | **sim** |

**A distinção 401 × 403 é requisito, não capricho** (`Analyst.md` §Comportamento): são consertos
diferentes — "a chave está quebrada" versus "a planilha não foi compartilhada com o robô". A
mensagem de 403 carrega o `client_email` da própria credencial (`EmailDaCredencial`, §D2), porque
sem ele a operadora não sabe **com quem** compartilhar.

**Sem retry automático.** Nem para 429, nem para 5xx. Razões: a ferramenta é interativa e de
invocação manual; toda falha acontece **antes** de qualquer escrita, então repetir é literalmente
rodar o comando de novo, sem custo nem estado parcial; e um retry silencioso esconderia justamente o
sinal de quota que a operadora precisa ver. **Timeout explícito** no `context` da busca (60s por
fonte) para que uma rede pendurada falhe em vez de travar sem sinal.

**Nada de importação parcial, em nenhuma classe.** As três fontes são buscadas antes de qualquer
escrita (§D9); qualquer falha aborta com a mensagem e exit code 1, com o banco intocado.

## D11 · As seis barreiras de escrita — o que explicitamente NÃO muda

**Trocar a fonte de leitura não afeta, não afrouxa e não dispensa nenhuma das seis barreiras.** Elas
governam **escrita**; a fonte governa **leitura**; são eixos ortogonais. Registrado item a item
porque "eu mexi no importador" é exatamente o tipo de diff em que uma barreira se perde sem ninguém
notar:

| # | Barreira | Onde | Muda? |
|---|---|---|---|
| 1 | Ambiente coerente (`FIRESTORE_EMULATOR_HOST` ausente em `--producao`) | `producao.go:110-118` | **Não.** A credencial de Sheets não é var de emulador e não entra nesta checagem |
| 2 | Credencial deliberada `EVINHA_CREDENCIAL_PRODUCAO`, sem fallback para ADC | `producao.go:120-136` | **Não** — e §D7 a **reforça** com a recusa de credencial compartilhada |
| 3 | Conferência revalidada (destino, 60 min, hashes, política) | `producao.go:154-190` | **A lógica não muda.** Só a origem dos hashes: snapshot em vez de arquivo (§D8) |
| 4 | Desafio digitado, último ato antes da escrita | `producao.go:273`, `executar.go:371-375` | **Não.** Texto e momento idênticos |
| 5 | Alvo vazio + allowlist de topo, na mesma transação do `tx.Create` | `executar.go:90-170` | **Não.** Nenhuma linha |
| 6 | `estadoAntes` registrado por contagem | `executar.go:145-152` | **Não** |

**Ordem de execução preservada: 1 → 2 → 3 → 5 → 6 → 4.** A busca das planilhas entra **antes da
Barreira 1**, fora da sequência — ela não é barreira, é pré-condição de ter o que conferir, e
falhar ali significa que nenhuma barreira chegou a ser avaliada e nada foi tocado.

**O que muda em `carga/producao.go`, e só isto** — arquivo cujo cabeçalho exige que todo diff seja
visivelmente uma revisão de produção:

1. `Conferencia.HashesArquivos` → `Conferencia.HashesFontes` (renomeação; comentários acompanham).
2. Texto de **uma** mensagem de erro — a que diz **"quatro arquivos"** *e* **"o CSV"** na mesma
   frase (`producao.go:178-182`) — já desatualizada (são três entradas desde AD-053), que passa a
   falar de **fontes**, com o conserto certo: _"rode `importar --producao --simular` de novo sobre as
   planilhas atuais"_.
3. Dois **comentários de doc** no mesmo arquivo, que são a outra metade da desatualização
   (R2-F5): `HashesArquivos` (`:54`, _"sha256 das 3 planilhas de entrada"_) e `HashesAtuais`
   (`:74`, _"sha256 dos quatro arquivos de entrada"_ — este contradiz o de cima em cinco linhas de
   distância). Comentário que mente sobre produção é dívida do mesmo tipo que mensagem que mente.

> A Fase 2 falava em "duas mensagens de erro"; são **uma mensagem e dois comentários** (R2-F5). A
> contagem importa porque o Passo 14 é um passo de revisão de produção cujo critério de pronto é
> _"o diff cabe numa tela"_ — e um diff que mexe em três pontos quando o passo previa dois é
> exatamente o tipo de surpresa que esse critério existe para evitar.

> **A mensagem não pode mais afirmar que alguém editou a planilha — correção da Fase 3 (R1-W3).** O
> texto atual diz _"alguém editou a planilha ou o CSV depois da simulação"_. Com o hash do arquivo
> isso era quase sempre verdade. Com o hash do **snapshot**, o hash passa a depender também do
> **código que leu**: recompilar entre a conferência e a execução com uma `abasLidasAlmoco2026`
> diferente (§D5), ou com qualquer mudança na conversão de valor (§D3), muda o hash **sem que
> ninguém tenha tocado na planilha**. Acusar a operadora de ter editado a planilha nesse caso a manda
> procurar no lugar errado, na pior hora possível. A formulação correta é factual e não presume
> causa: _"o conteúdo lido de ao menos uma das três fontes está diferente do que foi conferido"_,
> seguida dos dois consertos plausíveis (a planilha mudou; ou o importador foi recompilado desde a
> conferência) e do comando de sempre. **Continua sendo só texto: zero mudança de condição.**

**Zero mudança de lógica, zero mudança de decisão, zero barreira nova ou removida.** `hashesIguais`,
`politicaIgual`, a janela de 60 minutos e `ConferirDesafio` ficam byte por byte como estão.

## D12 · Privacidade — o mecanismo, não a declaração

O `Analyst.md` §Riscos concluiu que a feature **não** é melhoria líquida de privacidade: troca um
risco bem mitigado (arquivo no disco) por um novo (credencial de acesso a dado vivo). O desenho não
contradiz isso — implementa as mitigações que faltavam.

| Vetor | O que este desenho faz |
|---|---|
| **Vetores 1-3 da spec-mãe** (`.xlsx` no lugar errado, commitado, artefato intermediário) | **Somem do fluxo principal.** O importador nunca escreve planilha em disco. `dados-reais/` passa a conter `relatorios/` + `fontes.json` (texto, links) |
| **`.gitignore` duas camadas + `scripts/no-planilhas.mjs`** | **Mantidos integralmente**, e o `Delta.md` já os marcou como "nunca removidos". Continuam cobrindo download acidental. Removê-los seria trocar proteção testada por confiança num fluxo novo — L-015 |
| **Vetor 8 — resposta crua de API em log** (o que **piora**) | Endereçado por mecanismo em §D10: `.Code` e nada mais; `%w` sobre erro de API é proibido na saída. Sem isso, `googleapi.Error` imprime o corpo |
| **Credencial de acesso a dado vivo** (vetor novo) | Escopo `spreadsheets.readonly` **explícito** (§D7 — o default da biblioteca é read-write); projeto GCP isolado; arquivo fora do repo; recusa se for a mesma da de produção |
| **Rede em toda execução** | Verdade, e não há como evitar com fonte viva. O aviso do runbook §6 (_"a partir daqui, dado pessoal real sai da máquina"_) **sobe** para o topo do runbook (§Runbook) — hoje está no lugar errado |
| **Relatório, conferência e doc de `importacoes`** | Inalterados: coordenada, nunca conteúdo. Hash é digest, não conteúdo (§D8) |
| **Fixtures de teste** | Construídas à mão via `googlesheets.DeMatriz` (§D2). **Nenhuma fixture derivada de resposta real de API**, nem "só para ver o shape" |

**Um dump de resposta HTTP é uma linha de planilha em outra roupa.** Vale para log de debug, para
mensagem de erro, para teste e para prompt de agente. Não existe nível de log em que ligar o dump
seja aceitável nesta ferramenta — por isso ele não é configurável: **não existe**.

## D13 · Divergência aceita (2026-09-23) — aba com cabeçalho e zero linhas de dado vira evento vazio, em silêncio

> **Spec divergence, registrada aqui por decisão explícita da dona — não é bug, não muda código.**

O `Analyst.md` §Edge cases pede: _"Planilha vazia, ou aba existente sem nenhuma linha de dado → recusa
clara nomeando a aba. Não importar zero em silêncio."_ Esta Fase 2 (`Architect.md`) **não desenhou**
essa validação, e o comportamento de hoje diverge do requisito original:

- `ResolverColunas` (§D1, `planilha.go:65-90`) recusa a ABA INTEIRA quando a linha de cabeçalho **não
  existe** (`linha > len(linhas)`) — cobre "planilha totalmente vazia, sem cabeçalho nenhum".
- Mas quando o cabeçalho **existe** e o laço de dados que vem depois dele simplesmente não tem
  nenhuma linha para iterar (`for linha := linhaPrimeiroDado; linha <= len(linhas); linha++` nunca
  executa o corpo), nada recusa. O parser devolve um evento/registro vazio, sem aviso — exatamente o
  "importar zero em silêncio" que o Analyst pediu para nunca acontecer.

**Achado da Fase 5 (`sdd-avaliador`, `EvalReport.md`, F4, commit `2d31118`):** uma aba de Almoço com
cabeçalho e zero linhas de dado vira `EventoAlmoco` vazio sem nenhuma `Ocorrencia`/recusa no relatório.
Mais: **o próprio fixture de integração já depende deste comportamento** —
`importacao_integration_test.go:64-90` monta cinco abas "vazias" (só cabeçalho) de propósito, e o teste
passa porque elas viram eventos vazios em silêncio, não recusa.

**Decisão da dona (2026-09-23):** aceitar o comportamento atual como está. **Não implementar** a
validação que o Analyst pedia — nem nesta rodada, nem como follow-up automático. Motivos, registrados
literalmente: (1) o custo de desenhar "zero linhas de dado" corretamente para as três fontes (Almoço,
Atendimento, Membros — cada uma com sua própria noção de "linha de dado" e sua própria aba tolerada
versus lida, §D5) não se pagou contra o risco real observado nas planilhas vivas; (2) mudar isso agora
quebraria o fixture de integração acima, que passaria a exigir recusa onde hoje espera evento vazio —
troca que ninguém pediu por si só; (3) uma aba viva do Google Sheets com cabeçalho e zero linhas é, na
prática, o estado normal de um mês futuro ainda não preenchido, não um sinal de erro de configuração —
diferente do cenário que motivou o requisito original do Analyst (planilha `.xlsx` corrompida/truncada).

**O que isso significa, concretamente, se acontecer numa carga real:** um evento do Almoço (ou
equivalente nas outras fontes) sem nenhuma reserva/agendamento/registro é criado no destino sem
aparecer como recusa no relatório — só como "0 documentos" para aquele evento, indistinguível de uma
aba que genuinamente não tem nada para importar ainda. Quem revisa o relatório de uma carga precisa
saber que essa lacuna existe; ela não é uma nova classe de bug a caçar.

**Onde:** `backend/internal/importacao/planilha.go` (`ResolverColunas`, sem mudança);
`backend/internal/importacao/importacao_integration_test.go:64-90` (fixture que depende do
comportamento atual, sem mudança).

## D14 · Almoço: validação de abas por conteúdo (A1 com data + "Notas" em T4)

> ⚠️ **Superada em parte por §D15 (AD-071, 2026-09-27).** **Continua valendo:** a regra de A1
> (serial de data do ano da carga, texto legado removido) e de T4 (`== "Notas"` exato), a validação
> antes de ler linha de dado, e o Almoço fora de `GuardaDeAbas`. **Cai:** iterar todas as abas, "pular
> e reportar", os três motivos de `Ocorrencia`, a checagem de 15 dias, a de zero abas aceitas, "baixar
> tudo, decidir depois" e o hash cobrindo todas as abas. O texto abaixo fica como registro histórico
> da decisão de 2026-09-23/24.

**AD-064 (2026-09-23), decisão da dona, supera §D5 SÓ para o Almoço** — Atendimento e Membros
continuam usando `GuardaDeAbas` com lista fixa de nomes, sem nenhuma mudança.

**Motivo.** A verificação ao vivo contra a planilha real (Fase 5, sessão de 2026-09-23) descobriu que
a planilha do Almoço às vezes tem abas **duplicadas**, usadas só para impressão física do cronograma
— cópias de uma aba de evento, com o mesmo conteúdo de reservas, criadas para colar na parede da
cozinha. `GuardaDeAbas` (nome exato, lista fechada) não tem como distinguir "Maio" de "Maio
(impressão)" — as duas seriam tratadas como aba desconhecida e abortariam a carga inteira, ou, se a
lista fosse expandida ingenuamente para tolerá-las, as duas virariam DOIS eventos idênticos. A dona
decidiu que a distinção certa é por **conteúdo**, não por nome.

**A regra.** Uma aba do Almoço é válida como evento se, e só se, as duas condições valerem:

1. **A1 tem uma data SERIAL válida do ano da carga** (`anoCarga2026`) — o formato de texto legado
   "\<dia\> de \<mês\>" foi **removido** (ver abaixo, "A1 só aceita serial").
2. **T4 contém exatamente "Notas"** — `strings.TrimSpace(T4) == "Notas"`, comparação EXATA e sensível
   a maiúsculas, nunca substring. É o marcador que só a aba de evento "de verdade" carrega; a cópia
   de impressão não tem esta célula preenchida (ou tem outra coisa, ex. "Observações").

O primeiro motivo que falhar decide o `Motivo` da `Ocorrencia`:
`MotivoAbaAlmocoSemData` (A1 não é serial válido), `MotivoAbaAlmocoDataForaDoAno` (A1 é serial válido,
mas de outro ano) e `MotivoAbaAlmocoSemMarcadorNotas` (A1 passou, T4 não é "Notas") — três motivos
novos no conjunto fechado de `coordenada.go`, nenhum interpola valor de célula (§D8).

`validarAbaEventoAlmoco` (`almoco.go`) implementa a checagem, célula a célula, ANTES de qualquer
linha de dado ser lida — uma aba pulada nunca chega em `parseAbaAlmoco`/`parseLinhaAlmoco`, então lixo
nas linhas 4+ de uma cópia de impressão (formatação para colar na parede, texto solto, o que for)
nunca quebra o parser.

**Pular e reportar, nunca abortar a carga inteira por causa de UMA aba.** Uma aba que falha na
validação é pulada (não vira evento) e a falha entra em `Relatorio.Recusas` como qualquer outra
`Ocorrencia` — a carga continua para as demais abas. Isto é uma mudança de postura em relação a §D5
(que aborta a carga inteira numa aba desconhecida): lá, "aba não reconhecida" é sinal de que a lista
ficou desatualizada e precisa de decisão humana antes de prosseguir; aqui, "aba sem o conteúdo de
evento" é o resultado ESPERADO de uma cópia de impressão, então pular é o comportamento correto, não
um fallback degradado.

**A1 só aceita SERIAL de data daqui pra frente — fecha um risco novo.** Antes de AD-064,
`parseCabecalhoDataAlmoco` aceitava tanto o serial (canônico desde 2026-09-23) quanto o texto legado
"\<dia\> de \<mês\>" (sem ano). A dona decidiu remover o texto: uma aba de 2027 escrita nesse formato
não carrega ano nenhum, e teria entrado como `anoCarga2026` em silêncio — exatamente o tipo de
corrupção silenciosa que §D5 existia para impedir, reaberto pela porta do formato de data. Com só
serial aceito, `errCabecalhoForaDoAnoDaCarga` distingue "não é uma data" (`MotivoAbaAlmocoSemData`) de
"é uma data, mas de outro ano" (`MotivoAbaAlmocoDataForaDoAno`) — dois motivos diferentes, para que o
relatório diga qual dos dois aconteceu. Verificado ao vivo (Fase 5 desta sessão): as 6 abas reais de
hoje (Setembro, Maio, Abril, Março, Fevereiro, Janeiro) já usam serial — nenhuma dependia do formato
de texto.

**Contagem dinâmica de eventos.** `rel.Contagens["eventos"]` já era `len(eventos)` (dinâmico, não
mudou); o que muda é que `len(eventos)` agora reflete quantas abas passaram na validação, não quantas
estão numa lista fixa. Cada evento aceito gera uma linha em `Relatorio.Avisos`
(`almoco: aba %q aceita como evento de %s`, nome de aba + data — nenhum dos dois é dado pessoal).

**Checagem de datas próximas — por que mora no PARSE, não em `Executar`.** Duas abas que passam na
validação de conteúdo mas têm datas a menos de 15 dias uma da outra são um sinal forte de que uma
delas é uma cópia com "Notas" preenchida por engano (ou um evento genuinamente cancelado/reagendado
que ninguém limpou) — erro FATAL, citando os dois nomes de aba, sem valor de célula. Esta checagem
roda dentro de `ParseAlmoco`, DEPOIS do laço de validação de todas as abas e ANTES de qualquer
escrita — nunca em `Executar`/`escreverAlmoco`, porque `--simular` nunca chega em `CreateEvento`
(retorna logo depois da Fase 3, identidade resolvida) e a checagem precisa valer também no ensaio.
**Zero abas aceitas é FATAL também** — nunca uma carga silenciosa com `eventos: 0`.

**O hash do Almoço agora cobre TODAS as abas, na ordem de `ListarAbas`.** Antes de AD-064, o hash
(§D8) cobria só as 5-6 abas da lista fixa, buscadas na ordem declarada. Agora `planejarBusca`
(`fontes.go`) baixa TODA aba que `ListarAbas` devolver para o Almoço — incluindo cópias de impressão
que serão descartadas depois — então o hash muda se alguém reordenar, renomear ou editar QUALQUER
aba do Almoço, mesmo uma que nunca vira evento. **Comportamento aceito**: a Barreira 3 (conferência
vs. hash atual) é mais sensível do que antes para esta fonte, e isso é factualmente correto — o
conteúdo que o importador LEU mudou, mesmo que o conteúdo que ele IMPORTA não tenha mudado.

**Baixar tudo, decidir depois — sem sondagem extra.** `planejarBusca` não faz uma requisição de
pré-checagem para decidir quais abas "valem a pena" baixar: toda aba encontrada por `ListarAbas` vira
uma `Faixa` inteira em `Baixar` (§D4), inclusive as que serão descartadas pela validação de conteúdo.
Decisão aceita da dona: o custo de baixar uma aba de impressão a mais é irrelevante frente ao custo de
uma segunda chamada de API por aba candidata (que multiplicaria o orçamento de quota de §D4).

**Isolamento — Atendimento e Membros não mudam.** `especificacaoFonte` ganhou o campo
`abasPorConteudo` (`true` só para `"almoco"`); `planejarBusca` (`fontes.go`) é o único ponto de
ramificação: com `abasPorConteudo`, baixa toda aba encontrada sem guarda de nome; sem ele, o
comportamento de sempre — `GuardaDeAbas` contra `lidas`/`toleradas`, depois `esp.faixas` fixas.
`fontes_test.go` prova as duas metades: abas extras no Almoço são aceitas sem erro; a mesma aba extra
no Atendimento (ou uma aba faltando nos Membros) continua sendo recusada por `GuardaDeAbas`,
exatamente como antes.

**Onde:** `backend/internal/importacao/coordenada.go` (três motivos novos);
`backend/internal/importacao/almoco.go` (`validarAbaEventoAlmoco`, `parseCabecalhoDataAlmoco` sem
texto legado, `ParseAlmoco` reescrita, `abasLidasAlmoco2026` removida);
`backend/internal/importacao/fontes.go` (`especificacaoFonte.abasPorConteudo`, `planejarBusca`);
`backend/internal/importacao/executar.go` (`FonteLida.Abas`, encaixe em `Executar`);
`backend/internal/importacao/planilha.go` (comentário sobre `Abas()` atualizado).

## D15 · Almoço: só a primeira aba, validação A1/T4 com erro fatal

**AD-071 (2026-09-27), decisão da dona.** Supera §D14 no que diz respeito a **quais** abas do Almoço
são lidas e ao que acontece quando a validação falha. Atendimento e Membros: sem mudança.

**A regra.** O importador lê **só a primeira aba visível** da planilha do Almoço — `visiveis[0]`,
onde `visiveis` é a saída de `Cliente.ListarAbasVisiveis` (ordem das abas na planilha, **sem as
ocultas** — QA1, decidida pela dona em 2026-09-27). Essa aba passa pela mesma validação de §D14,
**sem afrouxar nada**:

1. A1 é serial de data válido do ano da carga (`anoCarga2026`). Texto legado continua recusado.
2. `strings.TrimSpace(T4) == "Notas"`, exato e sensível a maiúsculas.

**Falhou → erro fatal.** Nenhuma `Ocorrencia`, nenhum pular: a execução aborta antes de qualquer
escrita no módulo e em `pessoas`, inclusive em `--simular`, com exit code `1` (§Contrato de CLI;
`finalizarErro` em `cmd/importar/main.go`). *(Precisão da Fase 3, R1-N3: na execução real
`Parsear` roda depois do Passo 4, que já gravou a trava em `importacaoControle/trava`. O `defer`
do Passo 4 em `executar.go` libera a trava em falha antes da escrita, então o erro não deixa trava
presa nem exit 2.)* Três mensagens distintas,
porque os consertos são distintos — e nenhuma interpola valor de célula (§D8/§D10):

| Falha | Mensagem (pt-BR) |
|---|---|
| A1 não é serial de data | `importacao: almoco: a primeira aba da planilha (%q) não tem uma data válida em A1 — o importador lê só a primeira aba do Almoço (AD-071). Mova a aba do evento para a primeira posição ou corrija A1.` |
| A1 é data, de outro ano | `importacao: almoco: a primeira aba da planilha (%q) tem em A1 uma data fora do ano da carga (%d) — o importador lê só a primeira aba do Almoço (AD-071).` |
| T4 ≠ "Notas" | `importacao: almoco: a primeira aba da planilha (%q) não tem "Notas" em T4 (possível cópia para impressão) — o importador lê só a primeira aba do Almoço (AD-071). Mova a aba do evento para a primeira posição.` |
| Nenhuma aba visível | `importacao: almoco: a planilha não tem nenhuma aba visível — o importador lê só a primeira aba visível do Almoço (AD-071) e ignora abas ocultas.` |

O `%q` é o **nome da aba** (contrato de integração, não dado pessoal — mesmo critério de §D5/§D14);
o `%d` é `anoCarga2026`, constante de código.

**Por que erro, e não "procurar a próxima aba válida".** A dona decidiu que a primeira aba **é** o
evento a importar. Se ela não passa, o estado da planilha diverge do combinado e quem conserta é a
operadora (reordenando as abas ou corrigindo A1/T4) — mesmo idioma de §D5 ("aba não reconhecida
precisa de decisão humana antes de prosseguir"). Procurar outra aba reintroduziria em silêncio
exatamente a decisão que AD-071 tira do importador.

**O que muda no desenho de §D14:**

| Peça | §D14 (AD-064) | §D15 (AD-071) |
|---|---|---|
| Descoberta de abas do Almoço | `ListarAbas` (todas, inclusive ocultas) | `ListarAbasVisiveis` (só não ocultas). Atendimento/Membros continuam em `ListarAbas` + `GuardaDeAbas`, sem mudança |
| `planejarBusca` com `abasPorConteudo` | uma `Faixa` por aba de `encontradas` | `[]Faixa{{Aba: visiveis[0]}}`; `len(visiveis) == 0` → erro "nenhuma aba visível". Renomear o campo para `soPrimeiraAba` (o nome antigo mente) |
| `FonteLida.Abas` do Almoço | todas as abas de `ListarAbas` | só `[visiveis[0]]` — o Almoço nunca vê o nome das outras abas |
| `ParseAlmoco` | `(p, arquivo string, abas []string) ([]EventoAlmoco, []Ocorrencia, error)` | `(p Planilha, arquivo, aba string) ([]EventoAlmoco, error)` — devolve slice de **um** evento, para que `executor_almoco.go` e a escrita não mudem de forma |
| `validarAbaEventoAlmoco` | devolve `*Ocorrencia` quando falha | devolve `error` com as mensagens acima. A distinção serial-inválido vs. fora-do-ano (`errCabecalhoForaDoAnoDaCarga`) continua |
| `MotivoAbaAlmoco*` (`coordenada.go`) | três motivos de recusa | **removidos** do conjunto fechado — viraram mensagem de erro |
| Checagem de 15 dias, `diasEntreDatasISO` | fatal | **removidas** — um evento só, nada a comparar |
| Checagem de zero abas aceitas | fatal | **removida** — subsumida pelo erro da primeira aba |
| Aviso `almoco: aba %q aceita como evento de %s` | um por aba aceita | **mantido**, uma vez |
| Hash do Almoço (§D8) | todas as abas | só a primeira. Editar outra aba **não** invalida a conferência; reordenar de forma que outra vire a primeira **invalida** (é outra aba sendo lida — correto) |

**Privacidade melhora de graça.** As outras abas (eventos antigos, cópias de impressão) deixam de
atravessar a rede — só a aba importada é baixada. Mesmo espírito do `LinhasIniciais: 1` de `Form
Responses 1` (§D4): não trafegar dado pessoal que ninguém usa.

**Orçamento de quota (§D4):** inalterado — 1 `spreadsheets.get` + 1 `batchGet` para o Almoço, agora
com uma faixa em vez de seis.

**Consequência aceita — e que precisa estar no runbook.** Hoje (verificado em 2026-09-24) a
planilha tem Setembro na primeira posição, seguido de Maio, Abril, Março, Fevereiro, Janeiro. Uma
carga com AD-071 cria **um** evento (Setembro); Janeiro–Maio e suas reservas não entram.
Registrado como R13. ⚠️ **Corrigido na Fase 3 (R1-B3):** a frase original ("com a Barreira 5
exigindo destino vazio, não há carga posterior que os traga") ficou velha com AD-066
(`import-modular-por-fonte`, 2026-09-24): toda carga do Almoço **reseta o módulo**
(`eventos`/`reservas`/`produtos`, `modulo.go:66-69`, `executar.go` Passo 10) e reescreve. Então o
destino **nunca guarda mais de um evento vindo do importador**, e cada recarga apaga o evento da
carga anterior. Não existe "importar os meses antigos um a um reordenando as abas". **Pendente de
confirmação da dona** (pré-condição do Passo 24b).

**Aba oculta — ignorada (QA1, decisão da dona, 2026-09-27).** `spreadsheets.get` devolve abas
ocultas na posição em que estão, então a primeira da API pode ser uma aba que a operadora não vê — e,
se fosse um evento antigo válido, seria importada no lugar do evento corrente, sem erro. A dona
decidiu: a primeira aba é a primeira **visível**.

Mecanismo, no pacote genérico (§D2), porque "aba visível" é conceito do Sheets e não regra do
importador:

```go
// ListarAbasVisiveis devolve os nomes das abas NÃO ocultas, na ordem em que
// existem na planilha. Uma requisição (spreadsheets.get com fields restrito a
// sheets.properties(title,hidden) — nenhum valor de célula trafega).
func (c *Cliente) ListarAbasVisiveis(ctx context.Context, planilhaID string) ([]string, error)
```

`SheetProperties.Hidden` (`sheets/v4`, _"True if the sheet is hidden in the UI"_) — verificado no
módulo baixado (`google.golang.org/api@v0.280.0`), não presumido. **Método novo, não parâmetro em
`ListarAbas`**: Atendimento e Membros continuam chamando `ListarAbas` e comparando **todas** as abas
na `GuardaDeAbas` — ocultar uma aba lá não deve fazê-la sumir da guarda, e mexer no método que eles
usam seria mudança fora do escopo de AD-071. O orçamento de quota não muda (continua uma requisição de
metadado para o Almoço).

**Testes (substituem os de §D14 no `almoco_test.go`):**

- Primeira aba válida → um evento, com a data de A1.
- **Validar antes de ler linha de dado (R2-W3)**: primeira aba com A1 inválido **e** lixo
  monetário em E2/E4 → o erro devolvido é o de A1, não o de `paraCentavos`. Substitui
  `…AbaPulada_NaoLeLinhasDeDado`, único teste que provava essa ordem (o Delta mantém a regra
  explicitamente).
- **"As outras abas não são lidas"** *(corrigido na Fase 3, R1-N1)*: com a assinatura nova
  `ParseAlmoco` recebe **um** nome de aba, então um teste de "lixo nas abas 2+" no nível de
  `ParseAlmoco` passaria sem provar nada. A garantia real está em dois lugares, e os dois são
  testados: (a) `planejarBusca` devolve uma `Faixa` só (`fontes_test.go`), e (b)
  `executorAlmoco.Parsear` usa só `fonte.Abas[0]`. Para (b), `executor_almoco_test.go` recebe
  `Abas` com duas abas, a segunda com lixo que quebraria o parser, e afirma um evento só.
- Primeira aba sem "Notas" em T4 → erro fatal com a mensagem de T4; zero eventos.
- Primeira aba com A1 texto / A1 de 2027 → dois erros fatais **distintos**.
- `planejarBusca` do Almoço com 3 abas → exatamente uma `Faixa`, a primeira; com zero abas → erro
  "nenhuma aba visível".
- `ListarAbasVisiveis` (`cliente_test.go`, `http.RoundTripper` falso como os testes de `Baixar`):
  resposta com `[oculta, Setembro, Maio]` → `[Setembro, Maio]`; a requisição capturada pede
  `sheets.properties(title,hidden)`; todas ocultas → slice vazio (o erro é do importador, não do
  pacote genérico).
  O JSON falso **omite** `hidden` nas abas visíveis, como a API real faz (`omitempty`: o campo só
  vem quando é `true`). Assim o teste prova que ausente = visível *(Fase 3, R1-N2)*.
- `fontes_test.go`: os testes de isolamento (Atendimento/Membros continuam em `GuardaDeAbas`) ficam.
- `redacao_test.go` *(detalhado na Fase 3, R1-W2 + R2-N3)*: as mensagens novas não contêm valor
  de célula. Para T4 e A1-texto, a sentinela vai na célula. Para A1-fora-do-ano, a sentinela é
  impossível (A1 tem de ser serial numérico), então o teste afirma que o serial usado (`46388`)
  não aparece em `err.Error()`. O bloco de sanidade "aba pulada por falta de Notas"
  (`redacao_test.go:145-152`) vira "erro fatal com a mensagem de T4", e a sentinela é procurada em
  `err.Error()`. O `rel.Recusas = append(rel.Recusas, abasPuladasAlmoco...)` (`:315`) sai, porque
  não existe mais `Ocorrencia` de aba. A primeira chamada (`:115`) passa a usar a assinatura de dois
  retornos.
- `executor_almoco_test.go` *(Fase 3, R1-B4 — não estava listado)*:
  `TestExecutorAlmoco_Parsear_IndicePorReservaNaOrdem` monta **duas** abas (Setembro + Janeiro) e
  afirma 2 eventos e `idxReserva = {{0,1},{2}}`, e isso quebra com AD-071. Reescrever com **um**
  evento de ≥3 reservas: `idxReserva = {{0,1,2}}`, a ordem dos nomes preservada, e `Abas` com uma
  segunda aba que **não** pode ser lida (ver (b) acima).
- Integração *(corrigido na Fase 3, R1-W1)*: **não há asserção de 6 datas para reduzir**. A
  `import-modular-por-fonte` reescreveu `importacao_integration_test.go`, e o Almoço passou a usar
  `fonteAlmocoSimples` (`:63-75`): uma aba `"Setembro"`, A1 `46292`, `Abas: []string{aba}`. Isso já
  é compatível com AD-071. O Passo 27 só confirma que a suíte de integração continua verde; não há
  fixture a mudar.
- **Removidos:** `..._DuasAbasAceitasPertoDemais_ErroFatal`, `..._ZeroAbasValidas_ErroFatal`,
  `..._OrdemDosEventosSegueOrdemDasAbas`, e os `..._PuladaEReportada` (reescritos como erro fatal).

**Onde:** `backend/internal/googlesheets/cliente.go` (`ListarAbasVisiveis`, novo);
`backend/internal/importacao/fontes.go` (`planejarBusca`, campo renomeado, Almoço chama
`ListarAbasVisiveis`);
`almoco.go` (`ParseAlmoco`, `validarAbaEventoAlmoco`, remoção de `diasEntreDatasISO`);
`coordenada.go` (remoção dos três motivos); `executor_almoco.go` (chamada nova);
`planilha.go`/`executar.go` (comentários que citam §D14); testes listados acima, **incluindo
`executor_almoco_test.go`** (R1-B4); `.claude/procedures/IMPORTACAO_DADOS_REAIS.md` (§3, a tabela
de erros e os números esperados, reescritos; a recarga apaga os eventos anteriores, R13);
`specs/STATE.md` (AD-071 renumerada e tirada de dentro do AD-064, R1-B1/R1-B2).

**Rollback (Fase 3, R2-N5).** `git revert` dos commits de AD-071, sem migração de dado. Depois
do revert, a próxima recarga do Almoço volta a trazer todas as abas que passam em A1/T4 (Jan–Maio
incluídos). O hash volta a cobrir todas as abas, então uma conferência feita com o binário de
AD-071 é recusada. É preciso reensaiar. Em `STATE.md`, a AD-071 é marcada como revertida, e não
apagada.

**Risco residual não tratado (R2-N4).** Se a primeira aba visível for uma aba de gráfico
(`SheetType` `OBJECT`), o `batchGet` devolve 400, e a mensagem sai como "aba não encontrada", sem
dica. É raro na planilha do Almoço. Não se filtra por `sheetType` porque a decisão da dona é "a
primeira visível", e pular aba de gráfico seria uma segunda regra que ela não pediu. Fica para
revisitar se acontecer.

**Um interruptor só (Fase 3, R1-W4).** `especificacaoFonte.soPrimeiraAba` decide **as duas**
coisas: qual listagem `BuscarFonte` chama (`ListarAbasVisiveis` vs `ListarAbas`) e o que
`planejarBusca` devolve. Com `soPrimeiraAba`, `FonteLida.Abas` é montada a partir das **faixas**
planejadas, não de `encontradas`. Hoje `fontes.go:331` põe `Abas: encontradas`, e aí `Parsear`
veria todas as abas visíveis. Atendimento/Membros continuam com `encontradas` (nenhum executor
deles lê `Abas`, conferido por grep).

## Contrato de CLI

**Sem rota HTTP, sem endpoint, sem tela** — herdado da spec-mãe e do `Analyst.md` §Escopo. A
"API" desta feature é a linha de comando.

| Flag | Muda? | Semântica |
|---|---|---|
| `--raiz` | não | Raiz contra a qual caminhos relativos são resolvidos |
| `--dados` | **sentido encolhe** | Continua sendo a pasta de `relatorios/`, de `conferencia-<ts>.json` e o default de `fontes.json`. Deixa de localizar dado bruto |
| `--fontes` | **nova** | Caminho do JSON de fontes. Default `<--dados>/fontes.json`, resolvida contra `--raiz` |
| `--simular`, `--nuvem`, `--producao` | não | Destinos e ensaio, idênticos |
| `--guardas-de-data`, `--guarda-de-data` | não | Política de guardas, idêntica (AD-051) |
| `--conferido`, `--backup` | não | Barreira 3 e registro de backup, idênticos |

**Exit codes inalterados** (spec-mãe §Contrato de CLI): `0` sucesso, inclusive com recusas (recusa é
achado, não falha) · `1` erro fatal antes de escrever — **toda falha de rede, credencial, fonte e
guarda de aba cai aqui** · `2` interrompida no meio.

**Variáveis de ambiente:**

| Var | Quando | Novo? |
|---|---|---|
| `EVINHA_CREDENCIAL_GOOGLE_SHEETS` | **sempre** — sem ela não há leitura | **sim** (§D7) |
| `EVINHA_CREDENCIAL_PRODUCAO` | só `--producao` (Barreira 2) | não |
| `FIRESTORE_EMULATOR_HOST` / `FIREBASE_AUTH_EMULATOR_HOST` | presentes no dev, **ausentes** em `--producao`/`--nuvem` | não |

**`backend/.env.example`** ganha um **bloco só de comentário**, sem nenhuma linha `VAR=` — corrigido
na Fase 3 (R1-W5). A Fase 2 pedia a var "comentada", o que parecia inofensivo e não é:

- **O precedente é misto, e a parte que importa é a assimetria.** `EVINHA_CREDENCIAL_PRODUCAO`
  **não está** no `.env.example` — mas existe, sim, precedente de caminho de credencial comentado:
  `# GOOGLE_APPLICATION_CREDENTIALS=/path/to/service-account-key.json` (`:44`), além das vars de
  emulador (`:36-37`). _(Correção do Round 2, F3: a primeira redação desta seção afirmava que o
  arquivo só continha vars do servidor, e isso é falso — o argumento foi refeito sobre o fato
  verificado.)_ O que decide, então, não é "credencial nunca aparece aqui", e sim: a credencial de
  leitura é **irmã da de produção**, e listar uma sem a outra cria a assimetria "uma aparece, a outra
  não" bem onde §D7 trabalha para manter as duas visualmente distintas. O bloco só-comentário resolve
  as duas coisas: documenta **ambas** e não oferece linha nenhuma para descomentar.
- **`.env` é carregado pelo `cmd/server` (godotenv) e não pelo `cmd/importar`** (`main.go:7-11`, de
  propósito). Uma linha `#EVINHA_CREDENCIAL_GOOGLE_SHEETS=...` num arquivo de exemplo é um convite a
  descomentá-la no `.env` — onde ela **não tem efeito nenhum** para o importador e, pior, passa a
  fazer parte do ambiente do **servidor**, que não tem o que fazer com uma credencial de planilha.

O bloco, então, **nomeia as duas e diz que nenhuma das duas mora aqui**:

```
# ==============================================================
# NÃO vão neste arquivo, de propósito: EVINHA_CREDENCIAL_PRODUCAO
# e EVINHA_CREDENCIAL_GOOGLE_SHEETS. As duas são do `cmd/importar`,
# que NÃO carrega .env (cmd/importar/main.go) — elas têm de estar no
# ambiente da invocação. Ver .claude/procedures/IMPORTACAO_DADOS_REAIS.md.
# ==============================================================
```

**Nada é acrescentado a `internal/config`.** `config.Load()` é fail-fast (`FIREBASE_PROJECT_ID` e
`FRONTEND_ORIGINS` são obrigatórias) e governa o **servidor**; pôr a credencial de planilha lá faria
o `cmd/server` exigir, para subir, um segredo que ele nunca usa. Pelo mesmo motivo, **nenhuma
variable ou secret nova nos GitHub Environments `test`/`prod`**: o importador roda na máquina da
operadora, nunca no deploy.

**`just importar`** não muda de forma (`justfile:110-111`): repassa `*ARGS` e `--raiz`. A operadora
exporta a credencial de leitura uma vez no shell e roda `just importar --simular` quantas vezes
quiser — que é exatamente o atrito que a feature existe para remover.

## Modelo de dados Firestore

**Sem coleção nova. Sem índice secundário novo. Sem mudança em `firestore.rules`.** O importador não
passa pelo SPA e escreve nas coleções que já existem — herdado da spec-mãe, e nada nesta mordida
mexe em leitura de cliente.

**Uma mudança de campo, em `importacoes/{id}`:**

| Antes | Depois |
|---|---|
| `arquivos: { "almoco.xlsx": "<sha256>", "atendimento.xlsx": …, "membros.xlsx": … }` | `fontes: { "almoco": { hash, planilhaId, lidoEm }, "atendimento": {…}, "membros": {…} }` |

- `hash` — `sha256` do snapshot (§D8), string hex. Mesma natureza do valor de hoje: **digest, nunca
  conteúdo**.
- `planilhaId` — o Sheet ID. **Decisão consciente de guardá-lo:** é proveniência real ("esta carga
  veio *daquela* planilha"), não é segredo, e quem lê `importacoes` em produção é admin que já pode
  ler o dado pessoal em si. Guardar o link inteiro seria pior sem ser mais útil; guardar nada
  tornaria o documento incapaz de responder de onde a carga veio.
- `lidoEm` — instante da leitura, UTC. Substitui parcialmente o que a data de modificação do arquivo
  dava. **Não é âncora de nada** (§D8) — é registro, e **não entra no hash** (§D8, proibição 3).

Os três campos chegam a `Executar` dentro de `FonteLida` (§D9) — foi para conseguir montar este
documento que a struct precisou carregar proveniência, e não só o snapshot (R1-B1).

### O rótulo `arquivo` das coordenadas segue as chaves — decisão do Round 2 (F4)

A Fase 2 renomeou as chaves de `fontes` e dos hashes (`almoco.xlsx` → `almoco`) e disse que o
relatório fica **inalterado**. As duas coisas juntas não fecham: o rótulo que aparece no relatório
não vem do mapa de hashes, vem do argumento `arquivo` que `Executar` passa aos parsers —
`"almoco.xlsx"`, `"atendimento.xlsx"`, `"membros.xlsx"` (`executar.go:302,313,319,324`). Ele vira
`Coordenada.Arquivo`, e é o que a operadora lê em cada recusa do relatório (`relatorio.go:211,256`) e
em toda mensagem de `ResolverColunas`. Sem decisão, o resultado é: **Firestore diz `almoco`, o
relatório diz `almoco.xlsx`, e `almoco.xlsx` não existe mais em lugar nenhum.**

**Decisão: o rótulo acompanha as chaves.** `Executar` passa `"almoco"`, `"atendimento"` e
`"membros"`. Razões: (1) as coordenadas do relatório e as chaves do documento passam a ser o **mesmo
vocabulário**, que é o que permite cruzar um com o outro; (2) apontar para um arquivo inexistente
manda a operadora procurar o que não existe, no exato momento em que ela está depurando uma recusa;
(3) os nomes lógicos `almoco`/`atendimento`/`membros` já eram o vocabulário canônico do runbook
inteiro (`Analyst.md` §Q5), e a extensão só sobrevivia como acidente do modo antigo.

> ⚠️ **Isto muda expectativas de teste, e é legítimo — não confundir com R8/I1.** Todo teste que
> afirma `"almoco.xlsx"` numa coordenada ou numa mensagem passa a afirmar `"almoco"`. A regra de I1
> ("expectativa de **parsing** que precisou mudar = regressão") continua valendo tal como está: o que
> muda aqui é **rótulo**, não resultado de parse. Um teste cuja *contagem*, *recusa* ou *valor*
> mudou continua sendo sinal de regressão; um teste cujo **nome da fonte** mudou é esta renomeação.

Nada disso toca `ResolverColunas`, `Coordenada` ou o formato do relatório: só o valor da string.

O id do documento continua determinístico (§D8) e continua criado por `tx.Create` dentro da mesma
transação que verifica o alvo vazio. `status`, `iniciadoEm`, `terminadoEm`, `destino`,
`politicaGuardas`, `contagens`, `guardasSuspensas`, `colunasIgnoradas`,
`estadoAntesCincoColecoes`, `estadoAntesColecoesDeTopo`: **inalterados**.

**`conferencia-<ts>.json`:** a tag JSON `hashes` já é genérica e **fica**; mudam só as **chaves** do
mapa (`almoco.xlsx` → `almoco`). Uma conferência gerada pelo importador antigo não valida contra o
novo — as chaves não batem, `hashesIguais` devolve `false`, e a execução **recusa**. Falha na
direção segura, e é irrelevante na prática: a janela da Barreira 3 é de 60 minutos.

## Smoke end-to-end (Playwright)

**Aplica? Não.** — `cmd/importar` é ferramenta de linha de comando; esta mordida não cria nem altera
rota, guard, navegação ou fluxo de browser (`Analyst.md` §Escopo: nenhuma mudança no frontend,
nenhum endpoint).

**Sem smoke e2e — não toca fluxo de browser.**

## Plano de testes

Todo teste roda **sem rede e sem emulador**, salvo o de integração já existente. **Nenhuma fixture
derivada de resposta real da API** — todas construídas à mão (`googlesheets.DeMatriz`).

> ⚠️ **"Sem rede" e "sem emulador" são duas coisas, e a Fase 2 as colapsou numa (R1-B3).** Esta
> feature elimina a rede **de planilha** de dentro do `go test` — não o Firestore. `Executar`
> continua chamando `verificarAlvo(ctx, sondaFirestore{fs: client}, destino)` **inclusive com
> `Simular: true`** (`executar.go:265-270`): a simulação não cria o doc de `importacoes`, mas **lê o
> alvo**, e para isso precisa de um `*firestore.Client` de verdade. Logo, todo teste que chama
> `Executar` é **teste de integração** e vai para `importacao_integration_test.go` via
> `testsupport.NewClient(t)`, nunca para um arquivo de unitários — `testing.md` §1 e §3, e o
> anti-padrão `emulator-skip-everywhere` que "apareceu em 4 rounds de eval" e derruba a coverage
> aparente de ~65% para ~17% **sem nenhum sinal de erro**. Os demais testes desta tabela (I1-I6, I8)
> são genuinamente unitários: nenhum deles chama `Executar`.

### `internal/googlesheets` (pacote novo)

| # | Teste | Afirma |
|---|---|---|
| G1 | `ExtrairID` com URL `/edit#gid=0`, `?usp=sharing`, ID nu, link de Docs, string vazia | Extrai nos 3 primeiros, **recusa** nos 2 últimos; `gid` ignorado |
| G2 | Conversão de valor: `float64(46047)`, `float64(12.5)`, `float64(1)`, `string`, `bool(true)`, `nil`, tipo inesperado | Tabela de §D3 exatamente: `"46047"`, `"12.5"`, `"1"`, cru, `"TRUE"`, `""`, erro |
| G3 | **`float64` grande e com muitas casas** (ex.: `1.234567890123e12`) | Sai em notação decimal completa, **nunca** científica — é o teste que pega `%v`/`%g` |
| G4 | Eixo A1 → índice: `A1`, `Z9`, `AA1`, `AB14`, `ZZ1`; eixo malformado | Base-26 bijetiva correta; malformado é erro |
| G5 | `Celula` em linha curta, além do fim, em aba inexistente | `""`,`""` sem erro; erro nomeando a aba (contrato §D2) |
| G6 | `Linhas` preserva linhas de comprimentos diferentes | Não preenche até comprimento comum (o Passe depende disso) |
| G7 | `citarFaixa` com nome simples, com espaço, com dois espaços, com aspa simples | Citação A1 correta em todos |
| G8 | `Hash` — determinismo, sensibilidade, injetividade e **estabilidade entre execuções** | Mesma matriz → mesmo hash; mudar 1 célula → muda; **`["ab","c"]` e `["a","bc"]` → hashes diferentes** (prefixo de comprimento); dois `Snapshot` com o mesmo conteúdo mas **`LidoEm` diferentes → hash igual**; **o mesmo snapshot hasheado N vezes no mesmo processo → sempre igual** (pega iteração de mapa, §D8 proibição 1 — rodar com `-count=10` e/ou várias abas para que a aleatoriedade de mapa apareça) |
| G9 | `EmailDaCredencial` sobre JSON de SA sintético | Devolve `client_email`; **nunca** devolve nem loga `private_key` |
| G10 | Mapeamento de erro: `googleapi.Error` com Code 401/403/404/429/400-range e sentinela plantada em **`.Body`, `.Message`, `.Details` e `.Errors`** | Mensagem pt-BR da classe certa **e nenhuma das quatro sentinelas aparece** na saída — é o teste de privacidade de §D10. **As quatro, não só `.Body`** (Fase 3, R1-W4): `Error()` tem **dois** ramos — com `Errors`/`Message` vazios imprime `.Body`; caso contrário imprime `.Message` **e** `.Details` serializados em JSON (`googleapi.go:94-110`, verificado no módulo pinado). Testar só `.Body` deixaria o segundo ramo descoberto |

### `internal/importacao` (adaptação)

| # | Teste | Afirma |
|---|---|---|
| I1 | Os testes existentes de `almoco`/`atendimento`/`membros`/`planilha`, com fixtures migradas para `DeMatriz` | **Comportamento de parsing idêntico** — é a prova central de que a migração não mudou regra nenhuma |
| I2 | Guarda de abas: aba a mais, aba a menos, nomes exatos | Recusa nos dois primeiros nomeando aba e fonte; passa no terceiro (§D5) |
| I3 | `lerFontes` com arquivo ausente, JSON inválido, chave faltando, chave desconhecida, valor não-link | Recusa nomeando a chave; **nunca ecoa valor** |
| I4 | `idDeterministicoImportacao` com as chaves novas | Mesmos hashes+destino → mesmo id; um hash diferente → id diferente |
| I5 | `MontarOpcoesProducao` a partir de hashes de snapshot | Monta `carga.OpcoesProducao` sem tocar disco de planilha |
| I5b | ⚠️ **Reposição de cobertura da Barreira 3 (R2-F1).** Snapshot lido → `FontesLidas.Hashes()` → `MontarOpcoesProducao`; então **muda uma célula** do snapshot e refaz | O `HashesAtuais` entregue a `carga.AbrirProducao` reflete **o conteúdo lido agora**, e diverge assim que o conteúdo diverge. É a propriedade que `TestMontarOpcoesProducao_RecalculaHashesDosArquivosDeAgora` provava sobre arquivos e que some com eles — **I5 não a cobre**: "não toca disco" não é "captura o estado atual" |
| I6 | Guarda de credencial compartilhada (§D7), com dois caminhos iguais e dois diferentes | Recusa / passa |
| I7 | ⚠️ **Teste de INTEGRAÇÃO — mora em `importacao_integration_test.go`, com `testsupport.NewClient(t)`.** `Executar` com `FontesLidas` de `DeMatriz`, `Simular: true` | Roda fim a fim **sem nenhuma rede de planilha** e sem abrir arquivo. **Exige o emulador** e por isso NÃO pode morar num arquivo de unitários (Fase 3, R1-B3 — ver a nota abaixo). É o mesmo teste do Passo 16 |
| I8 | `redacao_test.go`: fixtures migradas para `DeMatriz` **e** estendido às mensagens novas | As asserções existentes passam **sem nenhuma alteração** (o pipeline não mudou); e nenhuma mensagem nova de fonte/rede/credencial/aba contém valor de célula. ⚠️ O arquivo monta 3 `excelize.NewFile` e **para de compilar** no Passo 6 — a migração dele não é opcional nem adiável (R1-B2) |

### `internal/carga`

| # | Teste | Afirma |
|---|---|---|
| C1 | Os testes existentes de `producao_test.go` | **Passam sem alteração de lógica** — só o nome do campo e o texto de duas mensagens mudaram (§D11) |

### O que **não** é testado automaticamente, e é decisão

- **Chamada real à Sheets API.** Nenhum teste fala com a rede: exigiria credencial e planilha reais
  no CI, o que é exatamente o que não pode existir. A fronteira testada é o **adaptador**
  (`ValueRange` → `Snapshot`), com `ValueRange` construído à mão.
- **O escopo read-only efetivo do token** (§D7) não é observável em teste unitário. Fica como item de
  revisão de código **e** como verificação manual no runbook: tentar uma escrita com a credencial
  deve falhar do lado do Google.

**Coverage:** o pacote novo é lógica pura (conversão, hash, A1, mapeamento de erro) e deve ficar
alto; a parte não coberta é o transporte HTTP, que é fino de propósito.

## Runbook — o que muda

`.claude/procedures/IMPORTACAO_DADOS_REAIS.md`, seção a seção. O runbook é **canônico para a
operação** e sai desta feature desatualizado se não for editado junto.

| Seção | Mudança |
|---|---|
| **Topo** | **Sobe o aviso hoje em §6:** _"dado pessoal real sai da máquina"_. Com fonte viva isso vale em **toda** execução, inclusive `--simular` contra o emulador. Deixá-lo no §6 passa a ser informação errada no lugar errado |
| **§2 Pré-requisitos** | Some "os três `.xlsx` prontos". Entram: credencial de leitura em `EVINHA_CREDENCIAL_GOOGLE_SHEETS` (fora do repo), as três planilhas **compartilhadas como leitor** com o `client_email` da SA, e rede |
| **§3 Preparar a pasta** | Vira **preparar `fontes.json`**: o bloco de exemplo (§D6) com os três links, dentro de `dados-reais/`. Registrar que não existe arquivo de exemplo versionado, e por quê (`.gitignore` proíbe negação dentro de `/dados-reais/`) |
| **§3 (nota de abas)** | Nova: a lista de abas do Almoço é **constante de compilação** (§D5), como o ano e a capacidade (AD-053). Aba nova na planilha = recusa nomeada, e o conserto é editar a constante e recompilar — deliberadamente |
| **§4 Ensaiar** | _"Não existe custo em rodar de novo"_ passa a _"o custo é de quota e é irrelevante: 6 requisições por rodada, contra 300/min"_ (§D4). Ganha a frase que importa: **cada rodada lê a planilha de agora** — corrigiu, rodou, pronto; não há mais re-exportar |
| **§5 / §6 / §7** | Comandos idênticos. Acrescentar `EVINHA_CREDENCIAL_GOOGLE_SHEETS=...` às invocações `env -u ...` de §6 e §7 (elas montam o ambiente à mão) |
| **§7.2** | Acrescentar: as duas credenciais são **arquivos diferentes, de projetos diferentes**; apontar as duas para o mesmo arquivo é **recusado** pelo importador (§D7) |
| **§7.3** | A conferência passa a registrar `sha256` **do conteúdo lido** de cada fonte, não de arquivo. O que a operadora faz com isso é idêntico |
| **§7.6 (tabela das barreiras)** | Barreira 3: conserto vira _"rode `--producao --simular` de novo sobre as planilhas atuais"_. As outras cinco, sem alteração |
| **Nova seção — falhas de leitura** | Tabela de §D10: 401 × 403 × 404 × 429 × rede, com o conserto de cada. É a classe de falha que a operadora nunca viu antes |
| **§10 Higiene** | Acrescentar: **nunca colar corpo de resposta da API** em lugar nenhum — é linha de planilha em outra roupa |
| **§11 O que esta ferramenta não é** | Acrescentar: **não sincroniza.** Continua sendo carga pontual, invocada à mão (Q4). Ler o dado vivo não torna o importador um sync, e "rodar de novo para pegar as linhas novas" continua **fora** — Barreira 5 exige alvo vazio |
| **Nova linha, marcada como disciplina** | _Não editar as planilhas enquanto o importador roda._ É disciplina, **não mecanismo** — §D8/P1 |

## Arquivos a criar

| Arquivo | Propósito |
|---|---|
| `backend/internal/googlesheets/cliente.go` | `Cliente`, `NovoCliente` (escopo read-only explícito), `ListarAbas`, `Baixar`, `citarFaixa`, `Faixa` |
| `backend/internal/googlesheets/snapshot.go` | `Snapshot`, `Abas`/`Celula`/`Linhas`/`LidoEm`, `DeMatriz`, `Hash` |
| `backend/internal/googlesheets/valor.go` | Conversão `interface{}`→string (§D3) e eixo A1↔índice |
| `backend/internal/googlesheets/credencial.go` | `EmailDaCredencial`, `ExtrairID` |
| `backend/internal/googlesheets/erros.go` | Mapeamento `googleapi.Error` → erro de conjunto fechado em pt-BR (§D10) |
| `backend/internal/googlesheets/*_test.go` | G1-G10 |
| `backend/internal/importacao/fontes.go` | `lerFontes` (§D6), guarda de abas (§D5), montagem de `FontesLidas` + hashes, guarda de credencial compartilhada (§D7) |
| `backend/internal/importacao/fontes_test.go` | I2, I3, I6 |

## Arquivos a modificar

| Arquivo | Mudança |
|---|---|
| `backend/internal/importacao/planilha.go` | Define `Planilha` (§D1); `celulaCrua`/`ResolverColunas` passam a recebê-la; **remove** `AbrirPlanilha` e `ehFormula`; comentário registrando por que `excelize` fica no `go.mod` |
| `backend/internal/importacao/almoco.go` | Assinaturas → `Planilha`; `ParseAlmoco` recebe a lista de abas em vez de `GetSheetList()`; constante `abasLidasAlmoco2026` |
| `backend/internal/importacao/atendimento.go` | Assinaturas → `Planilha` |
| `backend/internal/importacao/membros.go` | Assinaturas → `Planilha` |
| `backend/internal/importacao/executar.go` | `FontesLidas`; remove I/O de planilha e `HashesDosTresArquivos`; `idDeterministicoImportacao` com chaves novas; doc `fontes` (§Modelo de dados) |
| `backend/internal/importacao/conferencia.go` | **Remove** `HashArquivo`/`HashesDosTresArquivos`; `MontarOpcoesProducao` recebe hashes de snapshot; comentários |
| `backend/internal/carga/producao.go` | ⚠️ **arquivo de produção** — só renomeação de campo + texto de 2 mensagens (§D11). Zero lógica |
| `backend/cmd/importar/main.go` | Flag `--fontes`; nova ordem (§D9); credencial de leitura; mapeamento de erro para stderr |
| `backend/internal/importacao/{planilha,almoco,atendimento,membros,executar,conferencia}_test.go` | Fixtures → `DeMatriz`; remove teste de `ehFormula` |
| `backend/internal/importacao/conferencia_test.go` | ⚠️ **Nenhum passo da Fase 2 o nomeava (R2-F1).** Chama `HashArquivo` (`:27,31,35`), `HashesDosTresArquivos` (`:134`) e `MontarOpcoesProducao` com `caminhosAtuais map[string]string` (`:160`) — as três removidas ou reassinadas no Passo 13: **não compila**. Saem os testes de hash de arquivo; entra **I5b**, que repõe a propriedade da Barreira 3 (R12) |
| `backend/internal/importacao/redacao_test.go` | ⚠️ **Faltava nas duas listas da Fase 2 (R1-B2).** Constrói **três** `excelize.NewFile` (linhas 40, 69, 116) — uma por fonte — e chama os três parsers: **não compila** depois do Passo 6. Fixtures → `DeMatriz`, mais I8. É o teste marcado no próprio arquivo como _"NÃO PODE SER AFROUXADO: se falhar, o vazamento é real"_ — migrar as fixtures dele **sem alterar uma única asserção** |
| `backend/internal/importacao/importacao_integration_test.go` | Monta `FontesLidas` de `DeMatriz` |
| `backend/internal/carga/producao_test.go` | Acompanha a renomeação (C1) |
| `backend/.env.example` | `EVINHA_CREDENCIAL_GOOGLE_SHEETS` comentada + nota de que `cmd/importar` não lê `.env` |
| `.gitignore` | Camada 3 nomeada e justificada: `fontes.json` (§D6) |
| `.claude/procedures/IMPORTACAO_DADOS_REAIS.md` | §Runbook acima |
| `specs/STATE.md` | AD-058 e AD-059 (§ADs propostos) |
| `specs/archive/2026-09-27-importador-fonte-google-sheets/Delta.md` | Fechar os `[condicionado]` — feito nesta fase |

| `justfile` | ⚠️ **Só comentário, zero receita (R2-F11).** O bloco de `:104-109` justifica `--raiz` dizendo que sem ele _"a ferramenta procuraria as planilhas em `backend/dados-reais/`"_ — o que deixa de ser verdade: ela procura `fontes.json` e os **relatórios**. A recipe `importar` em si **não muda** (repassa `*ARGS` e `--raiz`, e `just` herda o ambiente, então `EVINHA_CREDENCIAL_GOOGLE_SHEETS` atravessa: o `export` do topo é só das duas vars de emulador) |

**Não tocados, e é afirmação:** `internal/almoco`, `internal/atendimento`, `internal/membros`,
`internal/pessoas`, todo o `frontend/`, `firestore.rules`, `firestore.indexes.json`,
`cmd/server/main.go`, `lefthook.yaml`, `scripts/no-planilhas.mjs`.

> `justfile` **saiu** desta lista no Round 2 (F11): a recipe não muda, mas um comentário dela passa a
> descrever um comportamento que não existe mais. Comentário obsoleto em arquivo de operação é a
> mesma classe de dívida que mensagem de erro obsoleta (R2-F5) — as duas foram tratadas.

## Arquivos a remover

Nenhum arquivo inteiro. Removidas **funções**: `AbrirPlanilha`, `ehFormula` (+ seu teste),
`HashArquivo`, `HashesDosTresArquivos`.

`excelize` **permanece** no `go.mod` — §D1, e está dito em dois lugares de propósito.

> **Um detalhe do `go.mod` que vai confundir quem olhar o diff (Fase 3, R1-N4).** Hoje
> `github.com/xuri/excelize/v2 v2.11.0` está no bloco **`// indirect`** (`go.mod:50`), embora
> `internal/importacao` o importe diretamente — o `go.mod` simplesmente não foi tidado desde que ele
> entrou. Depois desta migração ele continua sendo import direto (as três funções puras), então um
> `go mod tidy` **move a linha para o bloco direto e tira o `// indirect`**. Esse diff é **esperado e
> correto**, não um erro a "consertar" de volta. Nenhum gate de CI roda `go mod tidy` (os workflows
> rodam `go vet ./...` e `go test -p 1 ./...`), então isso não quebra build nenhum — mas o Passo 24
> não deve tratar a mudança de bloco como regressão.

## Dependências entre passos

- **`internal/googlesheets` inteiro vem primeiro.** Nada de `internal/importacao` compila contra ele
  antes de `Snapshot` e `DeMatriz` existirem — `DeMatriz` é o que destrava as fixtures.
- **`Planilha` (§D1) antes dos parsers.** A interface é o tipo que as quatro assinaturas passam a
  usar.
- **Parsers antes de `executar.go`**, que os chama.
- **`conferencia.go` antes de `carga/producao.go`**, que consome os hashes; e os dois antes de
  `cmd/importar/main.go`, que orquestra a ordem nova.
- **`fontes.go` antes de `main.go`.**
- **Todos os testes de um passo fazem parte do passo.** Migrar fixture não é passo separado de
  mudar assinatura: o pacote não compila no meio.
- **Runbook e `.env.example` por último**, quando o contrato já parou de se mexer.
- **`STATE.md` (ADs) pode ir a qualquer momento** — não tem dependência de código.

## Paralelização

| Podem correr juntos | Por quê |
|---|---|
| `valor.go` + `credencial.go` + `erros.go` | Arquivos distintos, sem dependência mútua, todos dentro do pacote novo |
| `almoco.go`, `atendimento.go`, `membros.go` | Três arquivos independentes, mesma troca mecânica de tipo — **depois** que `Planilha` existe |
| `STATE.md` (ADs) e qualquer passo de código | Nenhum toque comum |

| **NÃO** podem correr juntos | Lock |
|---|---|
| Qualquer par de passos que toque `executar.go` | Arquivo único e central |
| `planilha.go` × qualquer parser | Os parsers não compilam antes da interface |
| `conferencia.go` × `carga/producao.go` | Renomeação atravessa os dois; meio-caminho não compila |
| Qualquer coisa × `cmd/importar/main.go` | É o último a fechar |

> ⚠️ **`carga/producao.go` nunca entra num passo compartilhado com outro arquivo.** O cabeçalho do
> arquivo exige que todo diff que o toque seja **visivelmente uma revisão de produção**. Passo
> próprio, diff pequeno, revisão isolada.

## ADs propostos

Texto pronto para `specs/STATE.md`. **Transcritos na Fase 4**, não agora — a Fase 3 (Critic) ainda
pode mexer no desenho, e AD gravado antes do stress-test vira AD corrigido depois. Numeração a
partir da última existente (AD-057).

---

### AD-058: Google Sheets vivo substitui o `.xlsx` por completo no importador; a âncora de conteúdo passa a ser o hash do snapshot lido, e a atomicidade entre as fontes é risco aceito (`importador-fonte-google-sheets`)

**Data:** 2026-09-12
**Decisão revertida, citada literalmente:** a Fase 1 desta spec recomendou, em `Analyst.md` §Q7, que
_"os dois convivem, assimetricamente — Sheets para ensaio, `.xlsx` obrigatório para `--producao`"_,
com o argumento de que isso _"resolve o §Achado central sem inventar âncora nova"_ e _"preserva um
caminho offline"_. A dona escolheu **(c): substituição completa**. O texto revertido fica onde está,
com a data desta reversão — mesmo procedimento de AD-052.
**Razão da dona, registrada literalmente:** (a) ela quer manter o esqueleto do importador como **peça
reutilizável do projeto**, porque módulos futuros terão suas próprias planilhas e _"sempre será
Google Sheets"_ a partir de agora; (b) sobre o achado bloqueante — Barreira 3 e id determinístico sem
âncora com fonte viva — _"não estamos numa realidade que race conditions sejam preocupação"_.
**O que substitui a garantia perdida:** o `sha256` **do snapshot lido**, canônico e prefixado por
comprimento (`Architect.md` §D8), no lugar do `sha256` dos bytes do arquivo. Isso **de fato**
reconstrói a Barreira 3 e o id determinístico: a conferência hasheia o que leu, a execução rehasheia
o que leu, e divergência recusa — com um ganho, porque o que é hasheado passa a ser exatamente o que
é parseado (hoje há uma janela entre `HashArquivo` e `AbrirPlanilha`).
**O que NÃO é substituído, e é o risco aceito:** (P1) **atomicidade entre as três fontes** — são três
requisições em instantes diferentes, e uma edição durante a leitura pode misturar estados, **sem
nenhuma detecção**; o Sheets não documenta isolamento de snapshot, e afirmar que documenta seria
inventar garantia. (P2) o **artefato imutável arquivável** some — guardar cópia recriaria o vetor de
dado pessoal em disco que a feature elimina. (P3) o **caminho offline** some: sem rede, não há carga.
Os três são consequência aceita da migração total, não descuido.
**A garantia que sobrevive, e é a que importa:** as **seis barreiras de escrita seguem intactas**, sem
uma linha de lógica alterada (§D11) — inclusive a Barreira 5 (alvo vazio), que é a estrutural.
Trocar a fonte de **leitura** não afrouxa nenhuma barreira de **escrita**.
**Onde:** `backend/internal/googlesheets/` (novo); `backend/internal/importacao/{planilha,fontes,
executar,conferencia,almoco,atendimento,membros}.go`; `backend/internal/carga/producao.go` (só
renomeação + texto); `backend/cmd/importar/main.go`; `.claude/procedures/IMPORTACAO_DADOS_REAIS.md`.

---

### AD-059: A leitura de planilha é pacote genérico do projeto (`internal/googlesheets`), não detalhe do importador (`importador-fonte-google-sheets`)

**Data:** 2026-09-12
**Decisão:** a camada que fala com o Google Sheets vive em `backend/internal/googlesheets`, não dentro
de `internal/importacao`. Ela não conhece Almoço, Atendimento, Membros, carga, barreiras nem
`dados-reais/`; expõe cliente autenticado read-only, busca em bloco, snapshot em memória com leitura
por célula/linha/aba, hash canônico do conteúdo e construtor de fixture (`DeMatriz`).
**Razão da dona, registrada:** módulos futuros vão precisar das próprias planilhas novas, e _"sempre
será Google Sheets"_ — logo vale desenhar como componente reaproveitável em vez de hack pontual.
**Consequências aceitas:** (1) o consumidor define a interface de três métodos
(`importacao.Planilha`), que o pacote satisfaz **estruturalmente**, sem citá-la — é o que mantém a
dependência numa direção só; (2) o pacote **não importa `excelize`**, implementando o eixo A1 em
stdlib, para não arrastar uma biblioteca de `.xlsx` para dentro de uma peça genérica de Google
Sheets; (3) o escopo OAuth é `spreadsheets.readonly` **explícito**, porque `sheets.NewService`
default-a cinco escopos, dois deles de **escrita** — verificado na fonte do módulo pinado.
**Teste de que continua sendo a peça pedida:** nada em `internal/googlesheets` menciona domínio do
e-vinha. Se mencionar, deixou de ser reutilizável.
**Onde:** `backend/internal/googlesheets/`.

---

## Riscos e questões em aberto

Para o Critic (Fase 3) atacar.

### Riscos de desenho

| # | Risco | Severidade | Postura |
|---|---|---|---|
| R1 | ~~**Marcador do Passe pode ser checkbox.**~~ `atendimento.go:324` casa `== "1"`; célula booleana vira `"TRUE"` (§D3) e o Passe some **sem recusa e sem aviso** | ~~**Alta**~~ — perda silenciosa | ✅ **Resolvida (2026-09-12, V2 abaixo).** O checkbox real usa valor customizado numérico (`1`/ausente), não `TRUE`/`FALSE` — o cenário de perda silenciosa não é a planilha real. Conversão continua explícita e testada + conferência humana das contagens (runbook §5) como rede de segurança, não como único mecanismo |
| R2 | **Sem caminho offline** (P3 de §D8). API fora do ar ou credencial revogada no dia do lançamento = sem carga | Média | Consequência aceita de Q7=(c). Registrada, não mitigada — mitigar seria reintroduzir os dois modos que a dona recusou |
| R3 | **Leitura não atômica entre as três fontes** (P1) | Média | **Risco aceito pela dona**, AD-058. Sem detecção, e sem fingir que há |
| R4 | **`%w` sobre erro da API vaza corpo de resposta** — `googleapi.Error.Error()` imprime `.Body` | **Alta** se escapar | Mecanismo em §D10 + teste G10 com sentinela. Item de revisão de código |
| R5 | **Escopo read-write por omissão** — esquecer `WithScopes` dá token com poder de escrita, **sem sintoma** | **Alta** se escapar | §D7 + teste. Verificação manual no runbook |
| R6 | **`FormatFloat` errado** (`%v`/`%g`) quebra data e dinheiro em silêncio | Alta | §D3 + teste G3 com número grande |
| R7 | **Guarda de abas pode ser chata demais** — aba nova legítima derruba até o ensaio | Baixa | Deliberado (§D5). Recusa nomeada com o conserto explícito; alternativa "pular com aviso" foi considerada e recusada |
| R8 | **Migração de ~40 assinaturas + 13 fixtures** de uma vez; se um parser mudar de comportamento sem querer, some no meio do diff | Média | I1 é a prova: os testes de parsing existentes passam **sem alteração de expectativa** (salvo o rótulo de fonte, §Modelo de dados/F4 — rótulo não é parse). **São 13 sítios de `excelize.NewFile` em 6 arquivos**, não 4 fixtures (R2-F8): `planilha_test.go:17,173` · `almoco_test.go:15` · `atendimento_test.go:11,152,170` · `membros_test.go:12` · `redacao_test.go:40,69,116` · `importacao_integration_test.go:66,91,147` |
| R12 | **A migração apaga o único teste da revalidação da Barreira 3.** `TestMontarOpcoesProducao_RecalculaHashesDosArquivosDeAgora` (`conferencia_test.go:121-176`) prova que a montagem captura o estado **de agora**, não o gravado na conferência. Com hashes de snapshot, `MontarOpcoesProducao` deixa de recalcular — quem captura "agora" vira `cmd/importar`, **que não tem teste** | **Alta** — perda de cobertura numa barreira, e silenciosa | Achado do Round 2 (F1). I5 (**"monta sem tocar disco"**) NÃO substitui essa propriedade. Reposta por **I5b** no nível onde ainda é testável: mudar uma célula do snapshot muda o hash que chega a `MontarOpcoesProducao`. O elo restante (a ordem "buscar → hashear → `AbrirProducao`") fica em revisão de código do Passo 15, nomeado aqui em vez de esquecido |
| R9 | **Hash não determinístico** — iterar mapa (ordem aleatorizada em Go) ou incluir `LidoEm` no digest. O sintoma não é sutil, é total: a Barreira 3 recusa **toda** execução real e o id determinístico deixa de ser determinístico | **Alta** se escapar | Três proibições explícitas em §D8 + teste G8 ampliado (hash estável com `LidoEm` diferente; estável em N repetições). Achado da Fase 3 (R1-B4) |
| R10 | **`Março` em NFC vs NFD** — a guarda de abas recusa comparando duas strings visualmente idênticas | Média | §D5: constante **copiada** da saída de `ListarAbas`, nunca redigitada; `%+q` no diagnóstico quando a divergência é só de normalização. Achado da Fase 3 (R1-W6) |
| R13 | **Só a primeira aba do Almoço entra (AD-071).** Eventos anteriores na planilha (hoje Jan–Maio) e suas reservas não são importados. Como toda carga reseta o módulo Almoço (AD-066, `modulo.go:66-69`), o destino **nunca** tem mais de um evento vindo do importador, e cada recarga apaga o da carga anterior. *(Texto original citava a Barreira 5 como "destino vazio", o que ficou velho com AD-066. Corrigido em R1-B3.)* | Média — perda **deliberada**, não silenciosa | Decisão da dona (§D15). O relatório nomeia a aba importada; o runbook diz que só a primeira aba entra e que a recarga apaga os eventos anteriores. **Confirmação da dona sobre a versão corrigida é pré-condição do Passo 24b.** Se o histórico for necessário, a decisão tem de ser revista **antes** da Fase 4 |
| R14 | ~~**Primeira aba oculta**~~ — a primeira da API pode não ser o que a operadora vê como primeira | ~~Baixa~~ | ✅ **Resolvida (2026-09-27, QA1):** abas ocultas são ignoradas via `ListarAbasVisiveis` (§D15) |
| R11 | **`redacao_test.go` afrouxado durante a migração de fixture.** É o teste que prova "coordenada, nunca conteúdo"; migrar fixture é exatamente o momento em que uma asserção "quebrada" tenta virar asserção "ajustada" | **Alta** — é a garantia de privacidade inteira | O arquivo diz de si mesmo que **não pode ser afrouxado**. Regra do Passo 10b: sentinela que aparece = vazamento real, **nunca** expectativa a atualizar |

### Verificações que só a planilha real responde — Fase 4, não agora

Nenhuma bloqueia a escrita deste documento; todas bloqueiam a **primeira carga real**.

| # | A verificar | Por quê |
|---|---|---|
| ~~V1~~ | ✅ **RESOLVIDA na Fase 3 (2026-09-12).** Os nomes das 5 abas do Almoço vieram da planilha viva via API: `Maio`, `Abril`, `Março`, `Fevereiro`, `Janeiro` — estão em §D5 e vão direto para `abasLidasAlmoco2026`. **Copiar, não redigitar** (armadilha NFC/NFD, §D5) | Deixa de bloquear o Passo 7 |
| ~~V2~~ | ✅ **RESOLVIDA (2026-09-12).** `Passe 2026`: o marcador é um checkbox nativo com **valor customizado numérico** (`1`/ausente), não o par booleano padrão `TRUE`/`FALSE` — detalhe completo e implicação de desenho em §D3, "Armadilha nomeada". R1 deixa de ser risco em aberto | O cenário de perda silenciosa (checkbox → `"TRUE"`) não é a planilha real. **Resta** confirmar a contagem de passes via `--simular` contra o runbook §5 (Passo 23) — essa parte é operacional, não mais dúvida de tipo |
| ~~V3~~ | ✅ **RESOLVIDA na Fase 3 (2026-09-12).** `Payment  History` tem mesmo **dois espaços** na planilha viva — a hipótese do `Analyst.md` de ser artefato do export `.xlsx` está **descartada**, e o literal de `membros.go:14` está certo | O "primeiro tropeço esperado" não vai acontecer |
| ~~V4~~ | ✅ **RESOLVIDA na Fase 3 (2026-09-12).** `Form Responses 1` e `Master member list` existem com esses nomes na planilha viva | idem |
| V5 | **As três planilhas estão compartilhadas com o `client_email` da SA, como leitor** | Sem isso, 403 na primeira leitura. A dona já concedeu o acesso às três; o Passo 22 confirma que é **como leitor** |
| V6 | **A credencial não consegue escrever** na planilha | Confirma §D7 na prática |

> **De onde vieram V1, V3 e V4 (Fase 3).** Da planilha real, por chamada de API com o acesso já
> concedido — não de suposição e não de um `.xlsx`. A verificação também encontrou `AF 2025`/
> `Passe 2025` no Atendimento, que já entraram em §D5 como **toleradas**. Nada de conteúdo de célula
> foi lido, transcrito ou trazido para este documento: só nomes de aba, que são contrato de
> integração (`Analyst.md` §Privacidade continua valendo à risca).

> **De onde veio V2 (2026-09-12).** Também da planilha real, por chamada de API — mas de metadata de
> célula (`dataValidation`, `effectiveValue`), nunca de valor de negócio: nenhum nome, e-mail ou
> conteúdo de presença foi lido, só o *tipo* de validação e o *tipo* do valor efetivo de células de
> exemplo. A mesma disciplina de "nunca conteúdo" de V1/V3/V4 vale aqui — o que mudou é a camada
> (estrutura de validação de célula, não nome de aba), não a régua de privacidade.

### Questão genuinamente nova, não coberta pelas respostas da dona

**Nenhuma que bloqueie este documento.** Uma vale registro, e é decisão de produto, não de
arquitetura:

> **Os `--simular` agora dependem de rede — isso muda o que "rodar o ensaio" custa no dia a dia?**
> Não é blocker: a dona pediu explicitamente a fonte viva sabendo que o dado passa a atravessar a
> rede, e o `Delta.md` já registrou que `--simular` deixa de ser offline. Fica anotado porque a
> consequência prática — **não dá mais para ensaiar a importação sem internet** — só aparece na
> primeira vez que alguém tenta. Se isso incomodar, a conversa é sobre reintroduzir um modo offline,
> que é exatamente o que Q7=(c) fechou; então a resposta já está dada, e esta nota existe para que
> a pergunta não seja refeita como se fosse nova.

### Decisão mantida (2026-09-12): `heuristicaDataAmbigua` (AD-054) continua ativa na Fase 4

**Não é achado desta feature — é confirmação de que a migração não deve mexer nisto.** A dona corrigiu
manualmente as datas problemáticas na planilha viva de Membros, na esperança de que isso eliminasse a
necessidade de `heuristicaDataAmbigua` (`backend/internal/importacao/membros.go`, AD-054 em
`specs/STATE.md`) — a heurística que troca dia/mês em datas de renovação futuras da coluna
"Data do pagamento" de `Payment  History`. Verificação: a coluna está hoje 100% como tipo `Date` real
no Sheets, sem texto livre e sem mistura de tipo.

**Isso não prova o que precisaria provar.** O próprio AD-054 já registrava que o bug nunca foi
ambiguidade de *tipo* ou de texto — mesmo no `.xlsx` original a célula já era um serial de data
válido; o erro aconteceu no momento da digitação (locale dd/mm vs mm/dd gravando o serial já errado).
A coluna ser `Date` agora confirma que a *representação* está limpa, não que os *valores* estão
semanticamente corretos — só a correção manual de conteúdo (já feita pela dona) e uma importação real
contra o dado atual provam isso, e nenhuma das duas é uma verificação de tipo que este documento possa
fechar.

**Decisão, com a concordância da dona: manter a heurística ativa na Fase 4, não dropar
preventivamente.** É uma rede de segurança barata de manter — reverte para a data original sempre que
a troca não resolveria o sintoma (§AD-054: dia `<=12` e a troca deixa de cair no futuro), e todo
disparo vira `Aviso` nomeado por coordenada, nunca silencioso. Revisar/considerar remoção só depois de
rodar o importador de Sheets contra o dado real e confirmar que a guarda de "data futura" não dispara
mais nas coordenadas já conhecidas (`membros.xlsx`/"Payment  History"/coluna E, linhas 13, 16, 37, 43,
50 — coordenadas do AD-054 original).

**Efeito prático no checklist desta feature:** o Passo 9 (`membros.go` → `Planilha`) é troca mecânica
de tipo (§D1) — `heuristicaDataAmbigua`, `hojeToronto` e o campo `MembrosParseados.Avisos` **não** são
tocados por esta migração, e não devem ser removidos ou simplificados como "limpeza" durante o passo.
Continua valendo I1: teste de parsing existente passa sem alteração de expectativa.

### Pontos que peço ao Critic para atacar primeiro — **respondidos na Fase 3**

Os quatro foram atacados. Veredito de cada um, com a evidência; o audit trail completo está em
`CriticReview.md`.

1. **A afirmação central de §D8 — o hash do snapshot reconstrói a Barreira 3?** ✅ **A afirmação
   se sustenta**, e a parte mais consequente do desenho fica de pé. A pergunta que a barreira
   responde — _"você leu ESTES dados antes de escrever?"_ — continua respondida, e o ganho que §D8
   reivindica é **maior** do que o documento dizia: hoje, na conferência, o hash é calculado em
   `main.go:155` **depois** de `Executar` ter aberto e parseado os arquivos, então a janela entre "o
   que foi hasheado" e "o que foi parseado" existe nas **duas** pontas, não só numa. Com o snapshot,
   hasheia-se a matriz que foi parseada. **Mas o ataque achou dois furos reais na
   especificação do hash, não na tese** — a ordem de iteração indefinida (que com iteração de mapa
   em Go tornaria o hash **não determinístico entre execuções** e faria a Barreira 3 recusar *toda*
   execução real) e `LidoEm` podendo entrar no digest. Os dois estão corrigidos em §D8 como
   proibições explícitas, com teste G8 ampliado. **Furo de especificação, não de desenho.**
2. **A tabela de conversão de §D3 está completa?** ✅ **Sim, quanto a tipos** — `string`, `float64`,
   `bool`, `nil` é tudo que o `encoding/json` padrão produz para célula (sem `UseNumber()`), e objeto
   ou array não ocorrem. **Faltava uma classe de valor**, não de tipo: **célula em erro**
   (`#REF!`, `#N/A`) volta como `string` com esse texto. Acrescentada a §D3 junto com a instrução de
   **não** tratá-la de forma especial.
3. **A lista de abas como constante de compilação (§D5) — coerente com AD-053 ou rigidez demais?**
   ✅ **Coerente, e o argumento fica mais forte depois de olhar o código.** O Almoço é a única das
   três fontes que **não** tem ano no nome da aba: a data vem de `B1` + `anoCarga2026`, enquanto o
   Atendimento deriva o ano do próprio nome (`anoDoNomeDaAba`). Ou seja, é precisamente no Almoço que
   uma aba nova importaria com ano errado em silêncio — a rigidez está no lugar certo. A assimetria
   ficou registrada em §D5 para não parecer descuido. A rigidez que sobra é a de R7, deliberada.
4. **A interface de §D1 é suficiente para os ~40 sítios?** ✅ **Suficiente — e era grande demais.**
   Verificados os sítios: `Celula` e `Linhas` cobrem tudo, inclusive os dois usos não óbvios de
   `GetRows` (contagem de linhas em `almoco.go:156`, e `numColunas := len(cabecalho[2])` em
   `atendimento.go:272`, que depende de as linhas virem **raggadas** — a API entrega assim, §D2
   promessa 3). O achado foi o inverso do temido: **`Abas()` não tem chamador de produção** depois de
   §D5, e mantê-lo na interface do consumidor seria deixar aberta a porta do laço que §D5 existe para
   matar. A interface caiu para **dois métodos** (§D1). Nenhum parser depende de comportamento do
   excelize que §D2 não prometa.

## Checklist do Architect

- [x] Abordagem encaixa nos padrões existentes — pacote de infraestrutura no molde de `internal/carga`; credencial por env var no molde da Barreira 2; falha dura nomeada no molde de `ResolverColunas`
- [x] Contrato definido antes de qualquer código — §Contrato de CLI (não há API HTTP: a superfície é a linha de comando, herdado da spec-mãe)
- [x] Mudança de Firestore identificada — sem coleção, índice ou rule nova; **uma** troca de campo (`arquivos` → `fontes`) em `importacoes/{id}`, documentada
- [x] Auth + checagem antes de I/O — credencial e escopo resolvidos antes da primeira leitura; guarda de abas antes do `batchGet`; guarda de credencial compartilhada antes de tudo
- [x] Mutação com audit em batch/transaction — **inalterado**: nenhuma escrita nova; `tx.Create` do doc de execução continua na mesma transação da Barreira 5
- [x] CORS — não se aplica (sem superfície HTTP)
- [x] Plano de teste cobre pacote novo (G1-G10), adaptação (I1-I8) e regressão de produção (C1); tudo sem emulador e **sem rede**
- [x] Smoke e2e decidido explicitamente — **não aplica**, ferramenta de linha de comando, justificado
- [x] Nenhum passo modifica vários arquivos não relacionados — `carga/producao.go` isolado em passo próprio, por exigência do cabeçalho do arquivo
- [x] Paralelização e file locks declarados — §Paralelização
- [x] Frontend — não aplicável, nenhum arquivo de `frontend/` tocado
- [x] pt-BR em todas as mensagens novas — §D10, §D6, §D7
- [x] **Invariantes que sangraram** verificadas: vars de emulador intocadas (AD-011) e ortogonais à credencial de leitura; `.env.local` não se aplica (sem frontend); mutação+audit inalterados; `if (browser)` não se aplica
- [x] **Decisões da dona incorporadas como fechadas**, não reabertas — §Decisões da dona; Q7 registrada como reversão explícita no molde de AD-052
- [x] **Risco aceito nomeado e não maquiado** — §D8 "o que fica descoberto" + AD-058, distinguindo o que é genuinamente reconstruído do que é perdido
- [x] `Delta.md` fechado — todos os `[condicionado a Qn]` resolvidos
