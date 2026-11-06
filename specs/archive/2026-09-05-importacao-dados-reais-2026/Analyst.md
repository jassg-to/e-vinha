# Analyst: Importação de dados reais 2026 (Almoço · Atendimento Fraterno · Membros)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
>
> ⚠️ **Este documento foi corrigido em 2026-09-04, durante a Fase 2, por duas decisões da dona.**
> Nada foi apagado: o texto revertido está **riscado no lugar onde estava**, com ponteiro para a
> entrada nova. Quem lê esta spec precisa ver as duas decisões e a razão da troca.
>
> 1. **Reversão de escopo — produção vira destino legítimo** (§Reversão de escopo, no fim deste
>    documento). Reverte "o processo deve ser **incapaz** de alvejar prod" de §Excluídos.
>    Marcas: §Excluídos · §Regras (segurança do alvo) · §Questões resolvidas (Q1, Q3 e mais duas
>    linhas) · §Checklist. Desenho: `Architect.md` §D3.
> 2. **As guardas de data são quatro, não três, e viram configuração por BR com default
>    `aplicar`** (§Regras, bloco "Decisão"). A quarta é `BR-ACL-014`. Marcas: §Comportamento ·
>    §Regras · §Questões resolvidas · §Rodada de inspeção. Desenho: `Architect.md` §D4.

## Objetivo

**Escopo:** Complex

A dona do produto tem três planilhas `.xlsx` com dados **reais** de 2026 — Almoço Fraterno,
Atendimento Fraterno e Membros — mantidas fora do sistema durante todo o desenvolvimento. Hoje o
único dado que existe no banco de teste é o seed sintético do `frontend/e2e/global-setup.ts`:
punhado de registros desenhados para asserção de teste, não para ver o sistema sob dado real.
Duas necessidades distintas, ambas da dona (papel `gestao: admin` + `membros: secretario`):

1. **Ver o sistema com dado de verdade antes de confiar nele** — volume real, grafias reais,
   telefones reais, casos que ninguém inventaria (nome com apelido, membro sem telefone, data
   histórica que viola a regra atual). É o único jeito de descobrir que uma regra de negócio
   está errada *antes* que ela recuse a operação de uma quarta-feira à noite.
2. **Ensaiar a carga que o lançamento vai exigir.** A memória de projeto registra que o banco de
   produção será limpo antes do lançamento e que a migração para o catálogo central de pessoas é
   **pré-condição do lançamento** — não uma feature entre outras. Essas planilhas (Membros
   principalmente) são plausivelmente o dado que precisa entrar em prod no dia do lançamento.
   Fazer a carga primeiro contra o banco de teste é o ensaio, não o evento.

O que torna isto **Complex** e não Medium: domínio novo no repositório (não existe importador,
seeder de produção nem parser de arquivo em lugar nenhum), cross-cutting (higiene de git +
toolchain + hooks + escrita em quatro coleções + o modelo unificado do catálogo de pessoas), e
uma superfície de risco que o repositório inteiro nunca teve — **dado pessoal real dentro da
árvore de trabalho de um repositório git**.

_(confirmado após a inspeção, 2026-09-04)_ **Complex era a classificação certa, e por um motivo
que eu não tinha antes de abrir os arquivos:** as três planilhas são grade visual, não tabela —
data de evento no cabeçalho de coluna, preço numa linha, totais misturados com rótulos, atendente
herdado da linha de cima, matriz de presença em vez de registro. O trabalho não é mapear coluna
para campo; é **reconstruir um modelo relacional a partir de um layout**, e depois descobrir que
ele não encaixa inteiro no modelo que o sistema tem. A §Segunda rodada é o registro desse
desencaixe, item a item — e a segunda passada sobre os arquivos mostrou que a maior parte dele
era leitura errada da grade, não incompatibilidade real: o dado encaixa melhor do que parecia,
e o que não encaixa vira recusa contada, não pergunta.

## Escopo

**Incluído:**

- **Pasta gitignorada** dentro do repositório onde a dona coloca os três `.xlsx`, com caminho
  fixo e conhecido, para que o processo os encontre sem ela precisar passar caminho absoluto.
  **Já criada e verificada** — `/home/liz/evinha/dados-reais/`, ver §Área de trabalho.
- **Todo o conteúdo das três planilhas** (Q2), sem recorte prévio por camada: o que estiver lá
  tem destino no modelo, ou é reportado como coluna sem destino. O mapeamento concreto sai da
  inspeção dos arquivos, não de suposição sobre o que eles "devem" conter.
- **Processo de importação reexecutável** que lê as três planilhas e popula o banco de teste
  com o dado que elas contêm, mapeado para o modelo atual do sistema.
- **Um segundo input, humano, além das planilhas: a capacidade dos cinco eventos de Almoço**
  (R4). Não existe nos arquivos e não é derivável deles. A dona informou: **`meatCapacity = 80`,
  `veganCapacity = 10`, iguais nos cinco eventos** — estimativa dela, não dado histórico. Sem
  esse par a importação de Almoço não roda; é insumo, não configuração opcional.
- **Modelagem a partir dos arquivos reais** — o mapeamento coluna→campo é derivado da inspeção
  dos arquivos, não de um formato genérico presumido. **A inspeção já aconteceu na Fase 1**
  (§Esquema descoberto); a Fase 4 confere contra os arquivos em vez de descobrir do zero.
- **Resolução de identidade contra o catálogo central**: a mesma pessoa que aparece em mais de
  uma planilha vira **um** registro em `pessoas`, e os registros de módulo apontam para ele por
  `pessoaId`.
- **Relatório de execução**: o que entrou, o que foi recusado e por quê, o que ficou pendente de
  decisão humana — em contagens e coordenadas (planilha + linha), **nunca em conteúdo de célula**.
- **Recusa dura de alvo perigoso**: o processo aborta antes de qualquer leitura se o ambiente não
  provar que o alvo é o banco de teste.
- **Dois alvos, assimétricos por construção** (Q1): o **emulador local é o default** — dado nunca
  sai da máquina; o projeto **`test-evinha` na nuvem** é alcançável, mas só por intenção explícita
  **mais confirmação digitada**, porque nesse caminho dado pessoal real de 2026 sai da máquina e
  vira visível a quem tem acesso ao ambiente de teste. **Produção continua estruturalmente
  inalcançável** — não é uma terceira opção com mais confirmações; é um caminho que não existe.
- **Defesa em profundidade contra vazamento para o git** — `.gitignore` mais o mínimo de camada
  adicional que de fato resolve (avaliado em §Riscos de privacidade).
- **Documentação do formato esperado** de cada planilha: nomes de coluna, tipos, obrigatoriedade.
  Cabeçalho é contrato de integração, não dado pessoal. **Valor de célula nunca aparece na
  documentação, em exemplo, em teste ou em mensagem de commit.**

**Escopo final por arquivo** _(fechado 2026-09-04, depois da inspeção — antes disso o escopo era
"tudo o que constar nas planilhas", sem saber o que constava)_

| Arquivo | Entra | Não entra |
|---|---|---|
| `membros.xlsx` · `Master member list` (52) | `Pessoa` (nome, telefone) + `Membro` (`dataRegistro`, `endereco` quando houver) | `Endereço Completo` está 0% preenchida; `ID Membro`, `Status atual` |
| `membros.xlsx` · `Payment  History` (54) | `Renovacao` (`ano`, `data`) no `Membro` correspondente | `ID_Transação`; e-mail (só junção em memória) |
| `membros.xlsx` · `Form Responses 1` (1) | Nada | Aba inteira — 25 colunas de consentimento, 6 administrativas vazias, 1 linha |
| `almoco.xlsx` (5 abas) | `Evento` (data, 4 preços) + `Reserva` (itens por categoria, produtos, `extraCharge`, `payments` por método, `checkedInAt`) | Bloco financeiro T..X; linhas de template. Capacidade **não sai do arquivo** — vem da dona, `(80, 10)` nos cinco (R4) |
| `atendimento.xlsx` · `AF 2026` (185 reais) | `Pessoa` + `Agendamento` (`date`, `slot`, `status`, `notes`) | `actualVolunteerPessoaId` (R8); linhas de template |
| `atendimento.xlsx` · `Passe 2026` (246) | `Pessoa` + `PasseSessao` avulso por marca de presença | Linha de totais; nenhuma `Prescricao` é criada |

**Excluído (não-objetivos):**

- ~~**Importação para produção (`evinha-6fc89`) — não-objetivo duro desta feature.** Não é
  "desencorajado": o processo deve ser incapaz de alvejar prod, não meramente relutante. O risco
  do AD-011 (Admin SDK sem as vars de emulador escreve em prod com zero log e zero erro) é a
  razão. A carga de produção do lançamento, se acontecer, é mordida separada, com runbook próprio
  no estilo de `.claude/procedures/DATA_RESET_P5.md` e autorização explícita no momento.~~
  > **REVERTIDO em 2026-09-04, pela dona, durante a Fase 2 — ver §Reversão de escopo, no fim
  > deste documento.** Produção passa a ser destino legítimo. O texto acima fica riscado, não
  > apagado: ele é o registro de por que a proteção de destino é cara, e a Fase 2 é obrigada a
  > entregar para prod uma proteção **mais forte** que a de teste, não a mesma.
- *(deixou de ser não-objetivo — Q1 respondida)* A importação para o projeto **`test-evinha` na
  nuvem** está **incluída**, mas nunca como default: exige intenção explícita **e** confirmação
  digitada pela operadora. Ver §Escopo incluído e §Regras.
- **Interface no SPA.** Nenhuma tela de importação, nenhum upload de arquivo pelo browser.
- **Endpoint HTTP de importação.** Nenhuma rota nova no backend. Uma rota que aceita arquivo e
  escreve em massa é superfície de ataque permanente para resolver um problema de uma vez só.
- **Anonimização ou geração de fixtures sintéticas a partir dos dados reais.** Derivar dado
  "fake" de dado real é o vetor de vazamento mais sedutor e o mais difícil de auditar depois.
  Os testes do importador usam planilhas construídas à mão, com nomes obviamente inventados.
- **Migração de dado legado já existente no Firestore.** Não existe: a memória de projeto
  (`project_lancamento_banco_limpo`) registra que não há dado pré-lançamento a preservar.
- **Correção, normalização ou edição das planilhas.** O processo lê o que está lá. Linha ruim é
  recusada e reportada; a correção acontece na planilha, pela dona.
- **Desfazer/reverter uma importação.** O reset do banco de teste é derrubar o emulador ou
  limpar as coleções — mecanismo que já existe.
- **Mesclagem automática de duplicatas.** Já existe ferramenta humana (`/pessoas/merge`,
  `BR-ACL-019`) e mesclagem errada é destrutiva. O importador *sinaliza* candidatos; não decide.
- **Atribuição de papéis.** Nenhuma pessoa importada ganha `roles`. Ver §Regras.

## Comportamento

- **Quando** o operador dispara a importação **e** o ambiente não prova que o alvo é o banco de
  teste, o sistema deve **abortar antes de abrir qualquer arquivo**, com mensagem em pt-BR
  dizendo o que faltou. Ausência da configuração de emulador é **falha dura**, nunca default
  silencioso — é a inversão deliberada do comportamento do Admin SDK que o AD-011 documenta.
- **Quando** o operador dispara a importação com o ambiente correto, o sistema deve ler as
  planilhas presentes na pasta esperada, resolver identidades, escrever no banco alvo e emitir um
  relatório de execução.
- **Quando** uma planilha esperada não está na pasta, o sistema deve importar as que estão e
  reportar a ausência — não falhar a execução inteira.
- **Quando** o operador dispara a importação do Almoço **sem** a capacidade informada para alguma
  das datas de evento, o sistema deve **recusar a importação do Almoço**, nomeando as datas sem
  capacidade, e seguir com os outros dois arquivos. Nunca assumir um default, nunca cair no total
  realizado (R4).
- **Quando** a capacidade informada para um evento é **menor** que o realizado daquele evento, o
  sistema deve **importar mesmo assim e avisar** — overbooking real acontece, e recusar apagaria
  o fato. O aviso existe para a dona detectar erro de digitação.
- **Quando** uma planilha está presente mas o cabeçalho não corresponde ao formato documentado
  (coluna esperada ausente, renomeada), o sistema deve **recusar aquela planilha inteira antes de
  escrever qualquer documento dela**, nomeando a coluna que faltou.
- **Quando** a mesma pessoa aparece em mais de uma planilha e a correspondência é **inequívoca**,
  o sistema deve produzir **um** registro em `pessoas` e apontar todos os registros de módulo
  para ele.
- **Quando** a correspondência é **provável mas não inequívoca** (grafias diferentes, apelido,
  telefone ausente de um lado), o sistema deve criar registros separados e **reportar o par como
  candidato a mesclagem** — a decisão fica com a dona, na ferramenta de mesclagem que já existe.
- **Quando** uma linha viola uma regra de negócio vigente do módulo, o sistema deve **recusar
  aquela linha, continuar a importação e reportá-la**. O importador não relaxa regra de negócio
  para caber dado histórico — com a **única** exceção das ~~três~~ **quatro** _(corrigido
  2026-09-04 — §Regras)_ guardas de data nomeadas em §Regras, que recusam o passado e por isso são
  incompatíveis com carga histórica por construção. **E mesmo essas quatro só são suspensas se a
  operadora nomear cada uma**: o default é aplicá-las (§Regras, correção de 2026-09-04).
  Um volume alto de recusas do mesmo tipo é informação de produto — significa que a regra ou o
  mapeamento está errado, e é justamente o que este exercício existe para descobrir. Medido nos
  arquivos reais, o maior bloco é `BR-AF-AGD-002`: 45 de 185 atendimentos não registram horário.
- **Quando** o sistema reporta qualquer recusa, o relatório deve identificar a linha por
  **coordenada** (arquivo + número da linha + coluna) e pelo **motivo**, e **nunca** pelo
  conteúdo da célula.
- **Quando** a importação termina, o sistema deve imprimir um sumário **agregado** — contagens
  por coleção, por tipo de recusa, por candidato a duplicata. Nunca uma listagem nominal.
- **Quando** a importação é executada de novo sobre um banco que já a recebeu, o sistema **não
  deve duplicar** o dado: ou reconhece o que já importou, ou exige alvo vazio e recusa
  explicitamente. As duas são aceitáveis; a terceira (duplicar em silêncio) não é.
- **Quando** o operador tenta versionar um arquivo de planilha, o commit deve ser **recusado**,
  independentemente da pasta em que o arquivo esteja.
- **Quando** o processo precisa gravar qualquer artefato em disco (relatório, mapeamento de ids,
  arquivo intermediário), ele deve gravá-lo **dentro da área ignorada pelo git**, nunca fora.

## Regras e restrições

**Segurança do alvo (o invariante que sangra)**

> **PARCIALMENTE REVERTIDO em 2026-09-04 — ver §Reversão de escopo.** Produção deixou de ser
> inalcançável e virou um terceiro destino, com proteção própria e mais forte. O que **continua
> valendo integralmente** deste bloco: o alvo vem de um conjunto fechado de destinos nomeados no
> código, nunca de variável de ambiente; a verificação acontece antes de qualquer I/O; e
> "confirmação digitada" é proteção contra descuido, **não** suficiente para produção.

- ~~O processo escreve **somente** em banco de teste — emulador local (default) ou `test-evinha` na
  nuvem (explícito + confirmação digitada).~~ O alvo é verificado por mais de um sinal, e a
  verificação acontece **antes** de qualquer I/O — de arquivo ou de rede. _(a primeira metade caiu
  em 2026-09-04: são **três** destinos, não dois. O resto do bullet continua valendo para os três.)_
- ~~**O identificador de produção (`evinha-6fc89`) não é um valor recusado por comparação: é um
  valor que o processo não tem como assumir.**~~ _(**REVERTIDO 2026-09-04** — §Reversão de escopo.
  O identificador de produção passa a existir no código, isolado num arquivo próprio.)_ O que
  **sobrevive** desta exigência, e o `Architect.md` §D3 é obrigado a honrar: o alvo continua vindo
  de um **conjunto fechado de constantes de compilação**, e qual delas vale é decidido por **qual
  função foi chamada** — nunca por variável de ambiente, nunca por um `if projeto == prod → aborta`
  que alguém remove, inverte ou contorna. O que morreu foi "prod não é membro do conjunto"; o que
  ficou foi "o conjunto é fechado e o ambiente não vota". A confirmação digitada da nuvem é
  proteção contra descuido; produção exige mais que isso (§Reversão, requisitos 1-6).
- Ausência de configuração de emulador é erro fatal, não default. Precedentes no repositório que
  o processo deve seguir e não contradizer: `justfile` (exporta as vars globalmente),
  `internal/testsupport` (preenche as vars e converte skip em falha sob
  `EVINHA_REQUIRE_EMULATOR`), `.claude/hooks/emulator-guard.mjs` (bloqueia `go run ./cmd/server`
  sem as vars).

**Modelo de dados — catálogo central, não modelo por módulo**

- Identidade vive **só** em `pessoas`: `name`, `phone`, `nicknames`. Registros de módulo
  (`membros`, `eventos/{id}/reservas`, `agendamentos`, `prescricoes`, `passes`,
  `inscricoesServicoMensal`) referenciam por `pessoaId` e **nunca** guardam cópia do nome ou do
  telefone. Nome e contato são join vivo na leitura — AD-039/AD-041/AD-046, `BR-MBR-009`,
  `BR-ALM-RSV-027`. Um importador que grave `name` dentro da reserva quebra o invariante mais
  caro que o projeto construiu em doze mordidas.
- Campos **derivados** (`nameFold`, `phoneKey`) têm de ser produzidos pela **mesma** função do
  backend (`pessoas.FoldName`, `pessoas.CanonPhone`, ambas exportadas). Derivada divergente não
  quebra nada visivelmente: só faz a busca por nome ou por telefone não encontrar a pessoa. O
  repositório já tem uma cópia dessa função no `global-setup.ts` do e2e, com comentário
  explicando exatamente essa armadilha — o importador não deve criar a terceira cópia.
- `pessoaId` é **obrigatório** em reserva de almoço (AD-046/P11) e em agendamento (P7). Linha sem
  pessoa identificável é recusada, não importada com vínculo vazio.
- `pessoas.roles` de toda pessoa importada nasce **`{}`**. A importação não concede acesso a
  ninguém. Papel é atribuído pelo painel de admin, por gente, com audit. Um importador que
  conceda `roles` a partir de coluna de planilha é escalação de privilégio por CSV.
- Um `Membro` por `Pessoa` (`BR-MBR-001`). Segunda linha para a mesma pessoa é recusada com
  motivo, não consolidada em silêncio.
- Valores monetários em **centavos de CAD (int)**; a planilha quase certamente traz decimal. A
  conversão precisa ser explícita e a linha cujo valor não converta exatamente é reportada.

**Duas classes de regra, e só uma vale para carga histórica** _(decidido 2026-09-04, depois da
inspeção; é a única flexibilização de regra desta spec e a Fase 2 deve auditar a lista)_

A regra "o importador não relaxa regra de negócio para caber dado histórico" continua valendo —
mas a inspeção mostrou que ela, tomada ao pé da letra, faria a importação produzir **zero**
registros de Almoço e **zero** passes. Não por conflito de modelo: por conflito de **calendário**.
Os cinco almoços são de janeiro a maio de 2026 e as sessões de AF vão até setembro; hoje é
04/09/2026. As regras abaixo recusam data passada:

| Regra | O que recusa | O que bloquearia |
|---|---|---|
| `BR-ALM-EVT-002` | data de evento que não seja hoje ou futura | **os 5 eventos**, e com eles todas as reservas |
| `BR-AF-AGD-004` | walk-in com mais de 15 dias | os atendimentos `walk-in` de meses anteriores |
| `BR-AF-PSS-011` | `sessionDate` fora de `[hoje−15d, hoje]` | **a matriz de passes inteira** |

Essas três são **guardas de digitação**: existem para impedir que alguém erre a data num
formulário no calor da quarta-feira à noite. Não são invariantes do documento — nada no modelo
fica inconsistente por existir um evento com data passada; o próprio `BR-ALM-EVT-024` diz que
evento não tem estado terminal, e `BR-AF-AGD-013` já pressupõe registros com data no passado.
Uma carga histórica é retroativa por definição: aplicar a elas uma guarda contra retroatividade
é uma contradição nos termos.

**Decisão:** a importação escreve registros com data no passado. ~~As três regras da tabela **não
se aplicam** à carga, e a lista é fechada~~ — qualquer outra regra que a Fase 2 queira suspender
é mudança de escopo e volta para a dona.

> **CORRIGIDO em 2026-09-04, durante a Fase 2, e a cláusula acima funcionou exatamente como
> desenhada.** A leitura do código encontrou uma **quarta** guarda que esta lista "fechada" não
> tinha: **`BR-ACL-014`** (janela móvel de edição de 90 dias, `checkEditWindow` em
> `almoco/produto_service.go`, 12 sítios de chamada), que sozinha zeraria as 278 reservas do
> Almoço — os cinco eventos de 2026 estão todos fora da janela a partir de hoje, e estariam fora
> de qualquer janela móvel, porque carga histórica é retroativa por construção. Voltou para a
> dona, como esta cláusula manda.
>
> **A resposta dela mudou a forma da decisão, não só a lista.** Em vez de "quatro regras não se
> aplicam", ela pediu _"uma configuração de manipulação de data"_: cada uma das **quatro** guardas
> (`BR-ALM-EVT-002`, `BR-ACL-014`, `BR-AF-AGD-004`, `BR-AF-PSS-011`) vira **configurável por BR**,
> o **default é aplicar** — comportamento idêntico ao de produção — e suspender exige a operadora
> nomear a regra, execução por execução. A política efetiva vai para o relatório e para o
> documento de execução, **sempre**. Uma quinta guarda que apareça amanhã nasce **aplicada**, por
> ausência, em vez de suspensa por acidente. Desenho em `Architect.md` §D4; entrada em
> `Delta.md` §MODIFICADO.
>
> Bônus que a forma nova comprou de graça: rodando com a política default e `--simular`, a
> ferramenta responde **sem escrever nada** à pergunta que motivou o objetivo 1 desta feature —
> quantas linhas do dado real de 2026 o sistema **como ele é hoje** recusaria, e por qual regra.

Tudo o mais continua valendo sem exceção, incluindo as
que produzem as recusas grandes deste exercício: `BR-AF-AGD-002` (slot obrigatório),
`BR-AF-AGD-003` (máx. 2 por slot), `BR-ALM-RSV-027` (`pessoaId` obrigatório), `BR-MBR-001`
(um Membro por Pessoa), `BR-MBR-004` (ano de renovação).

**Compensação obrigatória, para o relaxamento não virar cegueira:** o relatório conta, por
regra suspensa, quantas linhas ela **teria** recusado. É a informação de produto que a suspensão
apagaria — e é barata, porque a checagem continua sendo feita, só não aborta a linha.

_Consequência para a Fase 2:_ a importação **não pode** entrar pela porta de criação dos services
existentes para eventos de Almoço, walk-ins de AF e passes — essas validações vivem lá. Isso não
decide por onde ela entra (repositório, service com modo de carga, outra coisa): decide só que a
porta ingênua não existe. A escolha, e o efeito dela sobre o audit, ficam para o `Architect.md`.

**Auditoria**

- A importação é **carga de banco**, não ação de usuário: não gera um documento de `audit` por
  linha. Ela grava **um registro por execução**, com contagens e horário, para que o banco de
  teste nunca fique num estado cuja origem ninguém sabe explicar. Isto **não** é exceção ao
  AD-002 — o AD-002 governa mutação por ação de usuário através do backend, e esta não é uma.
  Se a Fase 2 concluir que o processo deve entrar pela camada de service existente (que já grava
  audit atomicamente), o audit por linha vem de graça e a regra acima é substituída pela do
  AD-002. Registrar a escolha no `Architect.md`. **Ressalva da inspeção:** essa segunda saída não
  é a porta de criação dos services como ela existe hoje — as guardas de data moram lá (bloco
  acima). Seria um service com modo de carga, não o caminho normal.

**Privacidade — regras invioláveis**

- **Coordenada, nunca conteúdo.** Nenhuma mensagem de erro, log, relatório, `println` de debug ou
  mensagem de commit reproduz valor de célula. Diagnóstico é `Membros.xlsx linha 42, coluna
  "telefone": não canonizável`.
- **Nenhuma fixture de teste é derivada dos arquivos reais.** Nem copiada, nem embaralhada, nem
  "só o cabeçalho e três linhas". As fixtures são planilhas montadas à mão com nomes inventados.
- **Todo artefato que o processo gera fica dentro da área ignorada.**
- **A documentação de esquema registra o cabeçalho, nunca a linha.**

**Convenções do projeto**

- Mensagens do processo em **pt-BR**; datas ISO-8601 no wire e `dd/MM/yyyy` na exibição; 24h; CAD.
- Descoberta de esquema (Fase 4) acontece **na máquina da dona**, sobre os arquivos reais.
  Nenhuma amostra, print, transcrição de célula ou captura de tela desses arquivos é commitada,
  colada em PR, em issue, ou em qualquer artefato de spec.
- **Mobile vs desktop: não se aplica.** O processo não tem superfície de UI — é ferramenta de
  linha de comando operada pela dona na própria máquina. Registrado explicitamente para que a
  Fase 2 não invente tela.

## Riscos de privacidade e vetores de vazamento

Nenhum dado pessoal real jamais esteve na árvore de trabalho deste repositório. Esta feature põe
lá. Os vetores abaixo estão em ordem aproximada de probabilidade, não de gravidade — os
improváveis não são os menos graves.

| # | Vetor | Coberto por |
|---|---|---|
| 1 | O `.xlsx` commitado direto, da pasta certa | `.gitignore` da pasta |
| 2 | O `.xlsx` salvo **fora** da pasta certa (Downloads → raiz do repo, "só um segundo") e commitado | ignore por **extensão em qualquer caminho** + gate de commit |
| 3 | Arquivo intermediário do importador (CSV convertido, JSON de mapeamento id→pessoa, cache de parse) nascendo fora da área ignorada | regra "todo artefato dentro da área ignorada" + ignore por extensão |
| 4 | Relatório de erro com conteúdo de célula, colado numa issue, num PR, numa mensagem de commit ou num prompt | regra "coordenada, nunca conteúdo", aplicada **no código que gera a mensagem** |
| 5 | Fixture de teste derivada dos arquivos reais ("copiei três linhas pra testar o parser") | não-objetivo explícito + fixtures sintéticas obrigatórias |
| 6 | Snapshot exportado do emulador com o dado já dentro (`emulator-data/`) | já ignorado no `.gitignore` — **verificar que continua e que o caminho bate** |
| 7 | Artefato de teste do Playwright com dado real na tela (`test-results/`, trace, screenshot) | já ignorados — só vira risco se alguém rodar e2e contra o banco importado |
| 8 | **Transcrição de sessão de agente.** Os arquivos reais foram abertos na Fase 1 e podem ser reabertos nas Fases 2-4; o conteúdo entra no contexto do modelo e potencialmente em logs de sessão fora do repositório | **Não é mitigável por `.gitignore`.** Só por disciplina: ler para *derivar formato*, imprimir **cabeçalho, fórmula, cardinalidade e contagem**, nunca despejar linhas. Seguido na Fase 1 — as medições saíram todas agregadas. Ver §Instrução para as Fases 2-4 |
| 9 | Exemplo de dado real citado dentro de um `Analyst.md`/`Architect.md`/`tasks.md` | regra "cabeçalho sim, linha não" vale para os artefatos de spec |
| 10 | O dado subindo para o `test-evinha` da nuvem, onde qualquer pessoa com acesso ao ambiente de teste o vê | **Vetor aceito, não eliminado** (Q1): o caminho existe porque a dona o quer. Mitigado por não ser default e por exigir confirmação digitada — é decisão consciente dela a cada execução, nunca efeito colateral de rodar o comando errado. Continua sendo o único vetor em que o dado sai da máquina |

**`gitleaks` não cobre nada disto, e é importante não se enganar a respeito.** O `gitleaks` do
pre-commit caça **segredo por assinatura** — chave de API, token, credencial — por regex sobre
conteúdo de texto. Dado pessoal (nome, telefone, endereço) não tem assinatura: um nome próprio é
indistinguível de qualquer outra string. E `.xlsx` é um contêiner **ZIP binário**: o conteúdo das
células nem chega ao scanner como texto. Um `Membros.xlsx` com trezentos nomes, endereços e
telefones passa pelo `gitleaks` **verde**, hoje, sem nenhuma mudança. A camada de proteção tem de
ser própria — e a lição L-015 do `STATE.md` ("invariante declarado sem mecanismo é dívida
invisível com juros compostos") é exatamente sobre não confiar na regra escrita.

**Mínimo que resolve** (a Fase 2 desenha; a Fase 1 fixa o requisito):

1. **`.gitignore` em duas camadas** — a pasta de dados inteira, **e** as extensões de planilha em
   qualquer caminho do repositório. A camada 2 é a que cobre o vetor 2, que é o mais provável de
   todos: gitignore por pasta protege quem já acertou a pasta.
2. **Um gate de commit que recusa arquivo de planilha**, mesmo forçado com `git add -f`. É o
   mecanismo que a L-015 pede: o `.gitignore` sozinho é silencioso e `git add -f` o atravessa sem
   avisar. O repositório já tem o formato pronto para isso — `lefthook.yaml` pre-commit com
   comandos por-arquivo, e três hooks `.mjs` próprios em `.claude/hooks/`. Custo pequeno,
   precedente estabelecido. **Ressalva honesta:** o hook do lefthook só existe num clone que
   rodou `lefthook install`, e o incidente de 2026-08-15 (`L-013`) prova que um clone sem isso é
   indistinguível de um com. Como o `lefthook install` hoje vive no `just setup`, o gate herda
   essa garantia — e herda o mesmo buraco. Vale registrar, não vale bloquear a feature.
3. **Nada além disso.** Um scanner de PII, uma regra custom de `gitleaks` sobre binário, ou um
   hook de pre-push varrendo histórico seriam ruído: as camadas 1 e 2 fecham os vetores 1-3, e os
   vetores 4-9 são de disciplina, não de ferramenta — nenhum gate de git os detecta.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Uma das três planilhas não está na pasta | Importa as presentes; reporta a ausente; não falha |
| Cabeçalho divergente do documentado (coluna ausente/renomeada) | Recusa **aquela planilha inteira**, antes de escrever, nomeando a coluna |
| Mesma pessoa nas três planilhas, grafia idêntica ou telefone igual | Um único registro em `pessoas`; três referências por `pessoaId` |
| Mesma pessoa com grafias diferentes ("Maria S." / "Maria Silva"), sem telefone que confirme | Dois registros + par reportado como **candidato a mesclagem**. Não mescla por heurística |
| Telefone não canonizável para E.164 | Grava `phone` cru, `phoneKey` vazia — comportamento que o modelo já tem, não erro |
| Pessoa só na planilha de Membros | Cria a `Pessoa` a partir dessa planilha |
| Duas linhas de Membro para a mesma Pessoa | Recusa a segunda (`BR-MBR-001`), reporta |
| Renovação de ano anterior ao `dataRegistro` | Recusa a renovação (`BR-MBR-004`), mantém o Membro, reporta |
| Agendamento em data que não é quarta e não é walk-in/emergencial | Recusa (`BR-AF-AGD-001`), reporta. Se recusar muito, é achado de produto |
| Terceiro agendamento no mesmo `(date, slot)` | Recusa (`BR-AF-AGD-003`), reporta — **revertido em 2026-10-06 (AD-072): grava e conta, sem Recusa nem Aviso** |
| Reserva ou agendamento sem pessoa identificável | Recusa — `pessoaId` é obrigatório (AD-046, P7) |
| Data como serial numérico do Excel vs texto vs data-hora com fuso | Normaliza para ISO `YYYY-MM-DD`; ambíguo (`03/04/2026`) é recusado com motivo, nunca adivinhado |
| Valor monetário decimal que não converte exato para centavos | Recusa a linha, reporta. Arredondar dinheiro em silêncio é o pior default possível |
| Célula vazia em coluna opcional vs obrigatória | Opcional → zero value do modelo. Obrigatória → recusa a linha |
| Espaço à esquerda/direita, espaço duplo, caixa inconsistente no nome | Trim e normalização como o backend já faz; caixa é preservada em `name`, dobrada em `nameFold` |
| `.xlsx` protegido por senha, corrompido, ou com macro | Falha clara nomeando o arquivo, sem stack trace com conteúdo |
| Planilha com centenas/milhares de linhas | Escrita em lotes; o limite de 500 operações por batch/transação do Firestore é real e já mordeu o projeto (P12, teto de mesclagem) |
| Reexecução sobre banco já importado | Não duplica: reconhece o já importado ou recusa alvo não-vazio |
| Emulador cai no meio da importação | Estado parcial é aceitável no banco de teste; o relatório diz onde parou. Não há rollback |
| Duas planilhas discordam do telefone da mesma pessoa | Reporta o conflito por coordenada; escolhe uma origem declarada como precedência (Fase 2 fixa qual) e não fica alternando |

_Acrescentados depois da inspeção (2026-09-04) — todos observados nos arquivos reais:_

| Cenário | Comportamento esperado |
|---|---|
| Capacidade não informada para alguma das 5 datas de evento | Recusa a importação **do Almoço**, nomeando as datas; Membros e Atendimento seguem. Nunca default, nunca cair no realizado (R4) |
| Capacidade **menor** que o realizado do mês | Importa e **avisa**; `remaining` fica negativo (`BR-ALM-EVT-010`). **Ocorre de fato em 2 dos 5 eventos** com os `(80, 10)` informados — 22/02 e 26/04. Não é erro: overbooking real acontece, e recusar apagaria o fato |
| Capacidade informada para uma data que não é evento nenhum | Aviso no relatório — provável erro de digitação da data. Não impede a importação |
| Linha de template do Almoço (sem nome, sem prato; só `Nota` e a fórmula de `A pagar`) | **Não é linha.** Pulada, contada no relatório como "linhas de template ignoradas" — nunca como recusa |
| Linha de template do AF (só a data preenchida) | Idem — 88 linhas |
| Linha do Almoço só com nome (sem prato, produto ou extra) | `Pessoa` criada; reserva vazia se o modelo aceitar, senão recusa reportada |
| Coluna `Nota` = `to go` com prato de `Trad`/`Veg`/`Simples` | Categoria `takeout-completo` (`BR-ALM-EVT-023`), não `adulto` |
| Coluna C do Almoço = `Canc` | Recusa reportada — o modelo não tem reserva cancelada |
| Coluna C do Almoço = `NAO` | `checkedInAt` nulo. Não é recusa: é ausência registrada |
| Quantidade de prato fracionária (`2.5`) | Recusa reportada — a decomposição adulto/infantil é ambígua |
| Atendimento com nome e data mas sem horário, e que não é `walk-in` | Recusa reportada (`BR-AF-AGD-002`). 45 linhas — o maior bloco de recusa do exercício |
| Atendimento sem `Status` | `agendado` |
| Valor da enum de `Status` digitado na coluna `Anotação` | Tratado como `Status`; `notes` fica vazio |
| Coluna `Atendente` preenchida | `Pessoa` criada e reportada; `actualVolunteerPessoaId` **não** é gravado (o importador não concede `roles.atendimento`) |
| Renovação de 2026 para membro cujo `Data membro desde` também é 2026 | Recusa reportada — renovar o ano de registro é duplicata (`BR-MBR-004`) |
| Pagante em `Payment History` sem linha correspondente em `Master member list` | Recusa reportada — renovação sem `Membro` |
| `Anotação` com texto livre de atendimento | Importada em `Agendamento.Notes`; **nunca** ecoada em relatório, log ou mensagem de erro, nem truncada |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| A importação pode escrever em produção? | ~~**Não.** Não-objetivo duro, e estruturalmente impedido — não só desencorajado. AD-011~~ · **REVERTIDO 2026-09-04:** **Sim**, com proteção própria e mais forte que a de teste. §Reversão de escopo |
| **Q1 —** "banco de teste" é o emulador ou o `test-evinha` da nuvem? | **Os dois**, assimétricos: emulador é o default; a nuvem exige intenção explícita + confirmação digitada; ~~prod é inalcançável~~ · **REVERTIDO 2026-09-04:** prod é o **terceiro** destino, atrás de seis barreiras (§Reversão). _(dona, 2026-09-04)_ |
| **Q3 —** ensaio da carga de lançamento ou descartável? | **Ensaio** — reexecutável e auditável. ~~A execução em prod continua fora do escopo, em mordida separada com runbook próprio.~~ · **REVERTIDO 2026-09-04:** a **mesma** ferramenta faz o ensaio e a carga de lançamento; a razão de não haver duas é justamente não ter dois parsers divergindo (§Reversão). _(dona, 2026-09-04)_ |
| **Q2 —** que fatia das planilhas entra? | **Tudo o que constar nelas** — sem restrição artificial por camadas. _(dona, 2026-09-04)_ O detalhe do mapeamento sai da inspeção dos arquivos reais, não de suposição — ver §Rodada de inspeção |
| A importação concede papéis a partir da planilha? | **Não.** Toda pessoa nasce `roles = {}` |
| O importador relaxa regra de negócio para caber dado histórico? | **Não.** Recusa a linha e reporta. As recusas são o achado |
| O importador mescla duplicatas automaticamente? | **Não.** Sinaliza candidatos; a mesclagem é humana, na ferramenta que já existe |
| Identidade é copiada para os registros de módulo? | **Não.** Só `pessoaId`. Nome/telefone são join vivo (AD-046, `BR-MBR-009`) |
| Precisa de `onSnapshot` / mudança em `firestore.rules` / índice novo? | **Não.** O processo não passa pelo SPA e escreve nas coleções que já existem |
| É mobile ou desktop? | **Nenhum dos dois** — ferramenta de linha de comando, sem UI |
| Isto é a migração do lançamento mencionada na memória de projeto? | ~~**É o ensaio dela**, não ela. A carga de produção é mordida separada, com runbook próprio~~ · **REVERTIDO 2026-09-04:** **é o ensaio *e* ela** — a mesma ferramenta, com o runbook próprio virando uma **seção** do runbook dela (§Reversão; `Architect.md` §Runbook, seção 8) |
| `gitleaks` protege as planilhas? | **Não.** Caça segredo por assinatura em texto; PII não tem assinatura e `.xlsx` é ZIP binário |
| Precisa de backfill / compatibilidade com dado legado do Firestore? | **Não.** Não existe dado legado (memória `project_lancamento_banco_limpo`) |
| O e-mail dos membros é persistido? | **Não.** Chave de junção em memória, descartada ao fim (R2) |
| Os passes da matriz `Passe 2026` entram? | **Sim**, como `PasseSessao` avulso — estado legítimo (`BR-AF-PSS-010`), sem prescrição sintetizada (R3) |
| A importação grava `actualVolunteerPessoaId`? | **Não.** Exigiria `roles.atendimento = "atendente"`, e o importador não concede papel (R8) |
| A importação escreve registros com data no passado? | **Sim, se a operadora pedir.** ~~Três guardas~~ **Quatro** guardas de digitação nomeadas (`BR-ALM-EVT-002`, `BR-ACL-014`, `BR-AF-AGD-004`, `BR-AF-PSS-011`) são **configuráveis por BR, com default `aplicar`** — suspender exige nomear a regra. O relatório conta o que cada suspensa teria recusado. _(corrigido 2026-09-04 — §Regras)_ |
| **R4 —** de onde vem a capacidade dos eventos de Almoço? | **Da dona: `meatCapacity = 80`, `veganCapacity = 10`, iguais nos cinco eventos.** Não existe nos arquivos (`B1` é fórmula de total realizado). Derivar do realizado e usar placeholder foram **recusados** por ela. _(dona, 2026-09-04)_ |
| Os 80/10 são dado histórico? | **Não — é estimativa dela.** A capacidade nunca foi registrada; 80/10 é a faixa que ela reconhece. É por isso que os cinco eventos têm o mesmo valor |
| Algum evento importa esgotado ou negativo? | **Sim, dois:** 22/02 (`meatRemaining = −16`) e 26/04 (`−3.5`), porque serviram mais que 80. `BR-ALM-EVT-010` aceita; o relatório avisa |

### Rodada de inspeção — o Analyst fecha depois dela

A dona recusou, com razão, escopar o dado às cegas: _"Tudo o que constar nas planilhas. Me fala
onde colocar elas, e eu coloco, e depois vc me faz mais perguntas baseado no que ver."_

Isso é o próprio objetivo da feature aplicado à sua própria especificação — **modelado pelos
dados reais**. Perguntar "o Almoço tem histórico de reservas?" antes de abrir o arquivo produz
uma resposta hipotética que o arquivo depois contradiz. Então a Fase 1 acontece em duas partes:

1. **Proteção primeiro, arquivos depois** — a pasta ignorada e as duas camadas de `.gitignore`
   existem e foram verificadas **antes** de qualquer arquivo real tocar o disco. Feito
   (§Área de trabalho).
2. **Inspeção e segunda rodada de perguntas** — com os arquivos na pasta, levantar esquema,
   volume e natureza do dado, e só então perguntar o que ainda for genuinamente ambíguo
   (correspondência de identidade entre planilhas, o que fazer com linha que viola BR vigente,
   precedência quando duas planilhas discordam, colunas sem destino no modelo atual).

**Status: inspeção feita em 2026-09-04, em duas passadas.** A primeira levantou o layout e
produziu doze perguntas. A segunda foi atrás da evidência de cada uma — fórmula da célula,
cardinalidade da coluna, cruzamento entre colunas, e a regra de negócio ou o tipo Go
correspondente — e **respondeu onze delas**, corrigindo de passagem quatro leituras erradas da
primeira passada (§Correções). A décima segunda (R4, capacidade dos eventos de Almoço) foi para a
dona e **voltou respondida no mesmo dia, com valor** — `(80, 10)` nos cinco eventos, por
estimativa dela (§R4). **A rodada está fechada: nenhuma pergunta e nenhum insumo em aberto.**
Esquema abaixo; decisões em §Segunda rodada.

### Esquema descoberto (2026-09-04)

> Só **cabeçalho, tipo, contagem e enumeração de domínio**. Nenhum valor de célula de dado
> pessoal foi transcrito para cá, para nenhum artefato, nem para o relato ao operador.

**O achado que reorganiza a feature: nenhuma das três planilhas é uma tabela.** As três são
**grade visual** — planilha como interface, não como banco. Isso não é defeito delas: elas foram
feitas para pessoas operarem numa quarta-feira à noite, e funcionaram. Mas invalida a suposição
implícita de "ler linhas e mapear colunas", e é exatamente por isso que a dona recusou escopar
antes de eu olhar.

**`membros.xlsx`** — a mais próxima de uma tabela. Três abas:

| Aba | Linhas | Natureza |
|---|---|---|
| `Form Responses 1` | **1** | Respostas de um Google Form de adesão, 25 colunas (consentimentos CASL, política de privacidade, uso de imagem, assinatura digital, tipo de aplicação, código postal). Praticamente vazia — 6 colunas administrativas (`MEMBER_ID`, `PAYMENT_STATUS`, `BANK_REF_NUM`, `PAYMENT DATE`, `VOTING_ELIGIBILITY_DATE`, `SECRETARY_SIGN_OFF`) **sem nenhum valor** |
| `Master member list` | **52** | O registro real de associados: `ID Membro`, `Nome completo`, `Email`, `Telefone`, `Endereço Completo`, `Data membro desde`, `Status atual`, `Data do último pagamento` |
| `Payment  History` | **54** | `ID_Transação`, `Nome do membro`, `E-mail do membro`, `Data do pagamento`, `Ano Referência` (2026 em 100% das linhas) |

- `Email` preenchido em **100%** das linhas nas duas abas — e é a **única chave confiável** que
  liga `Master member list` a `Payment History`. O modelo `Pessoa` **não tem campo de e-mail**.
- `Endereço Completo` na `Master member list`: **0% preenchida**. Endereço só existe na aba de
  formulário, que tem uma linha.
- `Data membro desde`: **só o ano** (numérico, 2005..2026). O modelo quer `dataRegistro` ISO.
- `Status atual`: enum `Active` (51) / `Pending` (1). O modelo **deriva** `emDia`, não armazena
  status — `Pending` não tem representação.
- Datas de pagamento vêm **misturadas**: ~metade data real do Excel, ~metade texto
  `dd/MM/yyyy`, com pelo menos um caso sem zero à esquerda. Duas colunas, mesmo defeito.
- `Payment History` tem **54 nomes distintos** para 52 membros — há pagante que não está na
  lista de membros.

**`almoco.xlsx`** — **uma aba por evento**, cinco eventos: 25/01, 22/02, 29/03, 26/04, 31/05
de 2026. Layout idêntico:

- **Linha 1** — a **data do evento vive no cabeçalho da coluna A** (`"31 de maio"`). A coluna B
  aparenta ser capacidade (`"Tradicional + Simples = 75"`) e **não é** — ver §Correções abaixo.
- **Linha 2** — **tabela de preços**: `Trad`/`Veg`/`Simples` = 25.00, `Pote` = 18.00,
  `Doce` 2.50, `Other` 2.00, `Agua` 1.00, `Refri` 1.50, `Guaraná` 2.50. Também os rótulos de
  forma de pagamento: `Doação`, `Dinheiro`, `Square`, `Etransfer`. **Idênticas nos cinco meses.**
- **Linha 3** — híbrida: carrega os rótulos das colunas A/B/D (`Contato`, `Nome`, `Nota`) **e**
  os totais das colunas E..R. Uma linha que é meio cabeçalho, meio rodapé.
- **Linha 4 em diante** — 79-86 linhas não-vazias por aba, das quais **só parte são reservas**
  (ver §Correções).
- Colunas: A `Contato` (telefone), B `Nome`, C sem rótulo, D `Nota`, E-H pratos
  (`Trad`/`Veg`/`Simples`/`Pote`), I-M produtos (`Doce`/`Other`/`Agua`/`Refri`/`Guaraná`),
  N `Extra /`, O `A pagar` (fórmula), **P/Q/R = pagamento por método**
  (`Dinheiro`/`Square`/`Etransfer`).
- **Bloco lateral T..X** — fechamento financeiro do dia: `Dinheiro Inicial`, `Dinheiro Final`,
  `Diferença`, `Cash`, `Etransfer`, `Tap`, `Fiado`, `Subtotal`, `Total Bruto`, `Despesas Pagas`,
  `Despesas Doadas`, `Total Líquido`, `Doado Volnt`.

**Correções da segunda passada (2026-09-04)** — a primeira leitura tratou a grade como tabela e
errou em quatro pontos. Cada correção abaixo foi verificada contra a fórmula ou a cardinalidade
da própria célula, não inferida da aparência:

1. **A coluna B não é capacidade — é total realizado.** `B1` é uma **fórmula**:
   `CONCAT("Tradicional + Simples = ", E3+G3)`, e `E3`/`G3` são as somas das colunas de prato.
   Confere exatamente nos cinco meses (53 / 96 / 66 / 83.5 / 75 = soma de Trad + Simples).
   **Não existe nenhum dado de capacidade — nem de carne, nem de vegana — em lugar nenhum do
   arquivo.** Isso mudou a pergunta R4 inteira — e a resposta foi que a capacidade vira input
   manual da dona (§R4), não algo extraído do arquivo.
2. **As linhas sem nome não são reservas anônimas — são linhas de template.** Das ~406 linhas
   não-vazias, **128 não têm nome e também não têm nenhum prato**: são não-vazias apenas por
   `D = "here"` (valor único, repetido) e pela fórmula de `A pagar`. **Linhas sem nome e com
   prato: zero, nos cinco meses.** Não existe reserva anônima no arquivo — o que dissolve a
   pergunta R1.
3. **A coluna D não é nota livre — é dine-in vs takeout.** Enum de **dois** valores:
   `here` (164) e `to go` (114) nas linhas com nome. Cruzando com os pratos: `to go` + prato de
   `Trad`/`Veg`/`Simples` (102 linhas) é exatamente o `takeout-completo` do modelo; `here` +
   prato é `adulto`; a coluna H (`Pote`) é a categoria `pote`.
4. **A coluna C não é marcador único de check-in.** Enum de **três** valores: `ok` (251),
   `Canc` (2), `NAO` (2) — todos em linhas com nome.

Outros números agregados, medidos:

- Linhas com nome por aba: 51-64 (total 278). Telefone (`Contato`) presente em 124 delas, e a
  cobertura é **irregular por mês** — `0` em Fevereiro, `3` em Janeiro, 38-43 nos outros três.
  Nome sem telefone é caso normal, não erro: `BR-ALM-RSV-027` exige uma `Pessoa`, não um telefone.
- Linhas com nome mas **sem prato e sem pote**: 47 — das quais 21 têm só produto, 10 só
  `Extra /`, 10 produto + extra, e **6 têm apenas o nome**.
- **Quantidades fracionárias: uma única célula no arquivo inteiro** (coluna `Simples`, parte
  fracionária `0.5`). O peso 0,5 do infantil existe, mas afeta **1 linha** — não é o fenômeno
  difuso que a primeira leitura sugeriu.
- `A pagar` (coluna O) é `SUMPRODUCT(E$2:M$2, E<n>:M<n>) + N<n> − SUM(P<n>:R<n>)` — ou seja, a
  planilha cobra **o mesmo preço de coluna** para `here` e para `to go`, e cobra a meia-porção a
  **metade** do preço de adulto. Isso resolve R5 sem perguntar (ver §Decisões).
- Pagamentos por método, em linhas com nome: `Square` 198, `Dinheiro` 51, `Etransfer` 30. Os três
  rótulos batem **exatamente** com o enum `dinheiro|square|etransfer` de `BR-ALM-RSV-011`.

**`atendimento.xlsx`** — duas abas, as duas em layout visual:

- **`AF 2026`** — **o cabeçalho real está na linha 2**, não na 1 (linha 1 é um título).
  Colunas: `Atendente`, `NOME ATENDIDO`, `WHATSAPP`, `Data`, `Horário`, `Status`, `Anotação`.
  **273 linhas não-vazias — mas o mesmo padrão de template do Almoço se repete aqui:** 88 delas
  têm **só a data**, sem nome, sem horário e sem status (grade da sessão pré-impressa, nunca
  preenchida). **Atendimentos reais: 185** (184 com nome + 1 sem nome mas com horário e status,
  que é registro genuinamente incompleto e vira recusa de uma linha).
  - `Horário` são **faixas em 12h** (`"6:10 PM - 6:35 PM"` etc.), e as quatro faixas existentes
    correspondem **exatamente** aos quatro slots fixos do modelo (18:10 / 18:35 / 19:00 / 19:30).
    Preenchido em **138 das 185 linhas reais** — **47 atendimentos reais não registram horário**,
    dos quais 2 são `walk-in` (que não exige slot) e **45 exigiriam um slot que a planilha não
    tem**.
  - `Status` é enum de 5 valores — `atendido` (62), `ausente` (35), `confirmado` (20),
    `remarcado` (17), `walk-in` (16) — preenchido em **150 das 185 reais** (35 sem status).
    Mapeia para o modelo com duas traduções (`atendido`→`realizado`, `ausente`→`no-show`);
    `agendado` e `cancelado` do modelo não aparecem na planilha.
  - `Atendente` preenchido em 128 linhas: o nome é escrito uma vez e **vale para as linhas
    seguintes** por agrupamento visual. Quatro atendentes recorrentes.
  - `Anotação` preenchida em **29 linhas, 22 valores distintos** — é texto livre, e é o único
    campo destes arquivos que pode conter dado sensível de saúde/vida pessoal em prosa. Dessas
    29, **exatamente 4** contêm um valor da enum de `Status` digitado na coluna errada.
- **`Passe 2026`** — **matriz de presença**, não tabela. Linha 1 = meses; linha 2 = totais
  (`Total Atendimentos`); **linha 3 = cabeçalho real** (`NOME ATENDIDO`, `PASSES`) mais, de C a
  BB, **o dia do mês de cada sessão semanal**; linha 4+ = uma pessoa por linha, com `1` na coluna
  de cada sessão em que recebeu passe, e total na última coluna. **246 nomes.**

**Consequências para o mapeamento** — a coluna da direita separa o que **encaixa**, o que **é
recusa esperada** e o que **falta e ninguém pode derivar**. Só a última classe vira pergunta.

| Achado | Situação |
|---|---|
| Almoço: **nenhum dado de capacidade existe** (`B1` é fórmula de total realizado) | **INPUT EXTERNO, resolvido** — `BR-ALM-EVT-003`/`005` exigem e o arquivo não tem. A dona estimou `(80, 10)` para os cinco (R4); dois eventos ficam com `meatRemaining` negativo, o que `BR-ALM-EVT-010` aceita |
| Almoço: linhas sem nome | **ENCAIXA** — são template (0 delas têm prato). Puladas como não-linha |
| Almoço: `here`/`to go` (coluna D) | **ENCAIXA** — é a separação dine-in/takeout de `BR-ALM-EVT-023`: `to go` + prato = `takeout-completo` |
| Almoço: preços de adulto, pote, takeout e infantil | **ENCAIXA** — a fórmula de `A pagar` dá os quatro (ver R5 em §Decisões) |
| Almoço: `Canc`/`NAO` na coluna C (2 + 2 linhas) | **RECUSA ESPERADA** — o modelo não tem reserva cancelada (cancelar apaga) |
| Almoço: 1 célula fracionária | **RECUSA ESPERADA** — `2.5` não decompõe em adulto+infantil sem adivinhar (`2 adultos + 1 infantil` e `1 adulto + 3 infantis` dão o mesmo número) |
| Almoço: bloco de fechamento T..X tem só totais | **FORA DE ESCOPO** — `FundoCaixa*` exige contagem por denominação; `Fiado`/`Despesas`/`Doado Volnt` não têm campo |
| Almoço/AF/Passe: **todos os eventos e sessões são passados** | **CHOQUE ESTRUTURAL** — `BR-ALM-EVT-002`, `BR-AF-AGD-004` e `BR-AF-PSS-011` recusam data passada. Resolvido em §Regras (classe de regra), não é pergunta. _(2026-09-04: a Fase 2 achou uma **quarta**, `BR-ACL-014`, e a resolução virou configuração por BR — §Regras)_ |
| AF: 45 atendimentos reais sem horário e sem ser walk-in | **RECUSA ESPERADA** — `BR-AF-AGD-002` exige um dos 4 slots. 24% das linhas reais: é o achado de produto, não um defeito do importador |
| AF: `Atendente` exige `roles.atendimento = "atendente"` na `Pessoa` referenciada | **CHOQUE** — o importador nunca concede papel. Resolvido em §Decisões (R8) |
| Passe: matriz de presença, sem prescrição | **ENCAIXA** — `PasseSessao` avulso (`prescricaoId = ""`, `appointmentId = ""`) é estado legítimo por `BR-AF-PSS-010`. A leitura anterior citava `PSS-004`, que governa a criação de **prescrição**, não de passe |
| Membros: e-mail em 100%, melhor chave de identidade dos três arquivos | **SEM DESTINO** — `Pessoa` não tem campo de e-mail. Resolvido em §Decisões (R2) |
| Membros: `Data membro desde` só tem ano | **ENCAIXA** — só o **ano** de `dataRegistro` é lido pelo sistema (`anoDaData`). Ver R6 |
| Membros: `Payment History` com `Ano Referência` = 2026 em 100% | **RECUSA ESPERADA** para quem se filiou em 2026 — renovar o próprio ano de registro é duplicata (`BR-MBR-004`) |
| Membros: 54 nomes de pagante para 52 membros | **RECUSA ESPERADA** — renovação sem `Membro` correspondente |
| Datas em coluna mista (data real + texto, formatos variados) | Normalização obrigatória; ambíguo é recusa, não adivinhação |
| Linha 3 do Almoço e linha 2 do Passe são **totais** | Importar como registro seria dado fantasma — reconhecidas e puladas |

### Segunda rodada — decisões fechadas (2026-09-04)

A primeira redação desta seção listava doze perguntas e afirmava que **nenhuma** era respondível
sem a dona. A segunda passada sobre os arquivos derrubou essa afirmação: **onze das doze foram
respondidas pelo próprio dado ou pela regra de negócio já escrita**, e as respostas mudaram em
relação às propostas originais em três casos (R1, R3, R5), porque as propostas partiam de
premissas erradas sobre os arquivos. Cada decisão abaixo traz a evidência que a sustenta.

**R1 · Reserva de almoço sem pessoa — DISSOLVIDA, não decidida.**
A pergunta pressupunha reservas anônimas. **Elas não existem:** nos cinco meses, o número de
linhas sem nome e com prato é **zero**. As 128 linhas sem nome são template (`Nota = "here"` e a
fórmula de `A pagar`, nada mais) e são puladas como não-linha, com a contagem no relatório. Nome
sem telefone é caso normal e importável — `BR-ALM-RSV-027` exige uma `Pessoa`, não um telefone,
e `phone` fica `""`.
_Consequência menor:_ as 6 linhas que têm **só** o nome (sem prato, produto ou extra) não
descrevem nenhuma transação; entram como reserva vazia se o modelo aceitar, e viram recusa
reportada se não aceitar. A `Pessoa` é criada nos dois casos — é o registro que importa.

**R2 · E-mail — opção (c): chave de junção em memória, nunca persistida.**
`Pessoa` não tem campo de e-mail, e acrescentar um é mudança de modelo que esta feature declarou
fora de escopo. O e-mail é usado **durante a execução** para casar `Master member list` com
`Payment History` (é a única chave 100% preenchida que liga as duas abas) e é **descartado ao
final** — não vai para nenhum documento, nenhum relatório e nenhum artefato em disco. Esta é
também a escolha mais conservadora de privacidade: menos dado pessoal atravessa a fronteira.
_Item de roadmap, fora desta mordida:_ `email` em `Pessoa` é provavelmente a chave de identidade
correta para o catálogo central a longo prazo — os três arquivos concordam nisso. Vale uma
mordida própria, não um puxadinho desta.

**R3 · Passes — REFORMULADA: a aba entra inteira, como passe avulso.**
A pergunta afirmava que "o modelo exige que todo passe pertença a uma prescrição ancorada num
agendamento real", citando `PSS-004`. **A citação estava errada:** `BR-AF-PSS-004` governa a
criação de uma **`PrescricaoPasse`**, não de um `PasseSessao`. `BR-AF-PSS-010` diz o contrário —
`PasseSessao` com `prescricaoId = null` é o **passe avulso**, estado de primeira classe do
modelo, com fonte própria na lista de check-in (`BR-AF-PSS-001`, fonte 3), e o tipo Go confirma
(`Passe.PrescricaoID` e `Passe.AppointmentID`, ambos `""` = ausente). A matriz `Passe 2026` mapeia
**um-para-um**: cada `1` vira um `Passe{pessoaId, sessionDate, prescricaoId: "", appointmentId:
""}`. **Nenhuma prescrição é sintetizada e nenhum `appointmentId` é inventado** — a opção (b),
que era o risco real, continua proibida e agora é desnecessária.

**R4 · Capacidade — `(80, 10)` para os cinco eventos, por estimativa da dona.** Era a única
pergunta que dependia dela; respondida em 2026-09-04. **Não é dado histórico** — a capacidade
nunca foi registrada, e 80/10 é a faixa que ela reconhece como real. Consequência a saber de
antemão: fevereiro e abril importam com `meatRemaining` negativo (−16 e −3.5), o que
`BR-ALM-EVT-010` aceita. Ver §R4.

**R5 · Preços — RESPONDIDOS PELA PLANILHA, os quatro.**
A pergunta supunha que faltavam dois preços. A fórmula de `A pagar` mostra que não falta nenhum:
`SUMPRODUCT(E$2:M$2, E<n>:M<n>) + Extra − pagamentos` cobra **o preço da coluna vezes a
quantidade**, sem distinguir `here` de `to go` e sem tabela separada de meia-porção.

| Campo do modelo | Valor | De onde veio |
|---|---|---|
| `precoAdulto` | **2500** | linha 2, colunas `Trad`/`Veg`/`Simples` |
| `precoPote` | **1800** | linha 2, coluna `Pote` |
| `precoTakeoutCompleto` | **2500** | mesma coluna de prato; a planilha cobra `to go` pelo preço de prato. **Sim, existia em 2026** — 102 linhas `to go` com prato |
| `precoInfantil` | **1250** | a única quantidade fracionária do arquivo (`0.5`) é multiplicada por 25.00 pela fórmula: a meia-porção **foi de fato cobrada** a 12.50 |

`precoInfantil = 1250` não contradiz `AD-028`/`BR-ALM-EVT-022` (o preço infantil é independente do
adulto **no modelo**): aqui não estou derivando por regra, estou lendo o que a planilha cobrou.
Vale confirmar com a dona por ser um valor monetário, mas o impacto é **1 linha em cinco eventos**
— e essa linha é recusada de todo jeito (ver R13). O campo precisa de um valor mesmo sem nenhuma
linha usá-lo: `BR-ALM-EVT-003` o exige na criação do evento e `BR-ALM-EVT-004` recusa zero.

**R6 · Data de filiação — `YYYY-01-01`, sem consequência funcional.**
Verificado no código, não presumido: `dataRegistro` é consumido **exclusivamente** por
`anoDaData()` (`backend/internal/membros/service.go:96`), que devolve só o ano, nos dois únicos
lugares que o leem — o cálculo de `emDia` (`service.go:315`) e `validarAnoRenovacao`
(`service.go:108`). **Nenhuma regra do sistema lê o dia ou o mês de `dataRegistro`.** Então
`YYYY-01-01` não é uma aproximação com efeito colateral: é a representação ISO de um dado que
só tem ano, e qualquer outro dia produziria comportamento idêntico. `resolveData` só recusa data
**futura**, o que não ocorre aqui.

**R7 · Fundo de caixa e despesas — fora, como proposto.** O bloco T..X traz totais; `FundoCaixa*`
quer contagem por denominação, e `Fiado`/`Despesas Pagas`/`Despesas Doadas`/`Doado Volnt` não têm
campo. **Os pagamentos por método entram:** `Dinheiro`/`Square`/`Etransfer` das colunas P/Q/R
batem exatamente com o enum `dinheiro|square|etransfer` de `BR-ALM-RSV-011`.

**R8 · Atendente — herdado por preenchimento para baixo, mas NÃO gravado no agendamento.**
Duas decisões, e a segunda é nova (o conflito não tinha sido visto):
- O nome do atendente é lido da linha de cima até trocar, como a grade indica.
- **`actualVolunteerPessoaId` fica vazio em todo agendamento importado.** `BR-AF-AGD-012` exige
  que a `Pessoa` referenciada tenha `roles.atendimento = "atendente"`, e esta feature proíbe o
  importador de conceder papel ("escalação de privilégio por CSV"). Gravar o vínculo mesmo assim
  produziria um agendamento travado por `BR-AF-AGD-013` para uma pessoa que não tem acesso ao
  módulo — ninguém poderia editá-lo. Sem o vínculo, `BR-AF-AGD-014` mantém o registro editável
  por qualquer voluntário do AF, que é justamente o estado desejável num banco de teste.
  As `Pessoa`s dos quatro atendentes **são criadas** (o catálogo é o ponto do exercício) e seus
  ids saem no relatório como candidatas a receber o papel pelo painel de admin — por gente, com
  audit, como a regra manda.

**R9 · Atendimento sem status ou sem horário — recusa a linha, e o volume é o achado.**
Linha real sem `Status` vira `agendado` (o status default do modelo, sem informação inventada).
Linha real sem `Horário` que não seja `walk-in` é **recusada e reportada**: `BR-AF-AGD-002` exige
um dos quatro slots fixos, e escolher um seria fabricar. São **45 linhas de 185 (24%)** — é o
maior bloco de recusa do exercício inteiro e é exatamente o tipo de número que esta feature existe
para produzir: diz que a planilha não registra o horário de um quarto dos atendimentos.

**R10 · Status na coluna errada — aceitar, são 4 linhas.** Valor exato da enum encontrado em
`Anotação` é tratado como `Status`, e `notes` fica vazio nessas linhas. Medido: 29 anotações
preenchidas, 4 delas são valor de enum.

**R11 · Colunas sem destino — descartadas e reportadas.** `Status atual = Pending` (1 linha),
`ID Membro`, `ID_Transação`, `BANK_REF_NUM`, `PAYMENT_STATUS`, `VOTING_ELIGIBILITY_DATE`,
`SECRETARY_SIGN_OFF` e as 25 colunas de consentimento do Google Form. O relatório lista **os
nomes das colunas** ignoradas por arquivo — cabeçalho é contrato, não dado pessoal.

**R12 · Coluna C do Almoço — REFORMULADA: é enum de três valores, não marcador único.**
- `ok` (251) → `checkedInAt` = a data do evento (a planilha não guarda hora).
- `NAO` (2) → `checkedInAt` nulo. Não é erro: é registro explícito de que a pessoa não veio.
- `Canc` (2) → **recusa reportada.** O modelo não tem reserva cancelada — cancelar apaga o
  documento (`BR-ALM-RSV-017`). Importar como reserva viva mentiria; importar como nada perderia
  o registro. Recusar e reportar é a única leitura honesta das duas linhas.

**R13 (nova) · Célula fracionária — recusa a linha.** `2.5` numa coluna de prato não decompõe em
adulto + infantil sem adivinhar: `2 adultos + 1 infantil` e `1 adulto + 3 infantis` dão o mesmo
2.5. É **uma única célula no arquivo inteiro**, então a regra "ambíguo é recusa, nunca
adivinhação" custa uma linha e mantém a disciplina intacta.

**R14 (nova) · `Anotação` é o campo mais sensível dos três arquivos.** 29 linhas, 22 valores
distintos, texto livre escrito durante atendimento — pode conter informação de saúde ou de vida
pessoal em prosa. Tem destino no modelo (`Agendamento.Notes`) e entra na importação como qualquer
outro campo. O que muda é a disciplina do relatório: `notes` **nunca** aparece em mensagem de
erro, log ou sumário, nem truncado, nem "só para conferir o encoding". Vale para toda linha,
inclusive as recusadas — a recusa cita coordenada e motivo, como todas as outras.

### R4 · Capacidade dos eventos de Almoço — FECHADA COM VALOR _(dona, 2026-09-04)_

**`meatCapacity = 80` e `veganCapacity = 10` para os cinco eventos.**

**É estimativa da dona, não número histórico.** A frase dela: _"Usa 80 meat e 10 vegan pra tudo.
Não é uma informação que costumamos guardar, mas os valores são nessa faixa."_ Registrado
literalmente porque a explicação importa mais que o número: **quem ler isto depois vai estranhar
que cinco eventos tenham exatamente a mesma capacidade, e a resposta é que a capacidade nunca foi
registrada em lugar nenhum.** Os 80/10 são a faixa que ela reconhece como real, não uma leitura de
registro. Não tratar como dado histórico, não citar como evidência de nada, e não "corrigir" para
variar por mês — a uniformidade é a informação honesta aqui.

O problema que levou a isso: a primeira leitura registrou que "a capacidade vive no cabeçalho da
coluna B".
**Está errado, e a prova é a fórmula da própria célula:** `B1 = CONCAT("Tradicional + Simples = ",
E3+G3)`, onde `E3` e `G3` são as somas das colunas de prato. O número é o **total realizado**, não
uma meta — confere exatamente nos cinco meses. Ou seja: **`almoco.xlsx` não contém nenhum dado de
capacidade**, nem de carne, nem de vegana, e `meatCapacity`/`veganCapacity` são obrigatórios em
todo evento (`BR-ALM-EVT-003`/`005`, sem default hardcoded, por decisão explícita de 2026-05-28).

As duas alternativas foram **recusadas pela dona**, e vale registrar por quê, para que ninguém as
reintroduza como conveniência: usar o realizado faria todo evento importar exatamente **esgotado**
(`remaining = 0`), afirmando uma lotação que talvez nunca tenha existido e deixando a tela de
capacidade sem folga nenhuma para observar; um placeholder fixo seria honesto sobre ser arbitrário
e inútil justamente para a única coisa que a capacidade serve neste ensaio, que é ver a tela sob
dado real.

**Consequência medida: dois dos cinco eventos importam com `meatRemaining` NEGATIVO.** Não é
defeito nem erro de digitação — cai direto da estimativa uniforme cruzada com o realizado que a
inspeção mediu, e é melhor a Fase 2 saber disso antes de bater nele:

| Evento | Realizado `meat` | `meatCapacity` | `meatRemaining` na importação | Realizado `vegan` | `veganRemaining` |
|---|---|---|---|---|---|
| 25/01 | 53 | 80 | 27 | 3 | 7 |
| **22/02** | **96** | 80 | **−16** | 7 | 3 |
| 29/03 | 66 | 80 | 14 | 7 | 3 |
| **26/04** | **83.5** | 80 | **−3.5** | 5 | 5 |
| 31/05 | 75 | 80 | 5 | 8 | 2 |

`BR-ALM-EVT-010` aceita `remaining` negativo explicitamente (a API permite editar capacidade para
baixo do já reservado; a UI avisa). Então o estado é **legítimo, não corrompido** — e é aliás um
achado gratuito do ensaio: fevereiro e abril de 2026 serviram mais pratos de carne do que a faixa
que a dona reconhece como capacidade. Isso ou aconteceu de fato, ou a faixa é maior do que ela
lembra. As duas leituras são úteis; nenhuma é motivo para mexer no número.

Vale a regra de comportamento já escrita em §Comportamento: capacidade abaixo do realizado
**importa e avisa**, nunca recusa. Aqui ela dispara duas vezes, por construção.

**Forma do input** — o **valor** está fechado; o **mecanismo** não, e continua sendo decisão da
Fase 2:

- **Um par `(meatCapacity, veganCapacity)` por evento**, chaveado pela data do evento
  (`YYYY-MM-DD`) — as cinco datas são `2026-01-25`, `2026-02-22`, `2026-03-29`, `2026-04-26`,
  `2026-05-31`, todas com `(80, 10)`.
- **A estrutura continua sendo por-evento, mesmo com os cinco valores iguais.** Não colapsar para
  uma constante global: o valor uniforme é uma circunstância desta carga (a dona não tinha o
  histórico), não uma propriedade do modelo — `BR-ALM-EVT-003`/`005` tratam capacidade como
  atributo do evento, e uma carga futura com números reais por mês não deve exigir refactor.
- **A Fase 2 decide o formato concreto** — arquivo na pasta `dados-reais/`, flag do comando,
  tabela no código do importador. O Analyst fixa só que é dado fornecido por humano, por evento,
  e que o artefato, se for arquivo, vive na área ignorada pelo git (§Regras).
- **Ausente ou incompleto = falha dura**, com mensagem em pt-BR nomeando as datas sem capacidade.
  Nunca um default silencioso, nunca cair no realizado — é o mesmo idioma da recusa de alvo
  perigoso, pelo mesmo motivo: o default silencioso é o que produz dado que ninguém sabe explicar.
  Vale mesmo com o valor já conhecido: se a Fase 2 escolher tabela no código, a checagem continua
  sendo "existe par para esta data?", não "existe arquivo?".

**Nada mais está em aberto.** Esta era a última pergunta da segunda rodada, e ela está fechada com
valor, não só com forma.

### Área de trabalho — criada e verificada (2026-09-04)

```
/home/liz/evinha/dados-reais/
```

Nomes esperados: `almoco.xlsx`, `atendimento.xlsx`, `membros.xlsx` (renomear ao copiar é ok; se
preferir manter o nome original, dizer qual é qual). Um `LEIA-ME.md` — também ignorado — está lá
dentro com estas mesmas instruções, para quem abrir a pasta sem o contexto desta spec.

Proteção instalada no `.gitignore`, **verificada por teste real** (arquivos-isca criados,
`git check-ignore` conferido, `git status` limpo, iscas removidas):

| Vetor testado | Resultado |
|---|---|
| `.xlsx` dentro de `dados-reais/` | ignorado — camada 1 (`/dados-reais/`) |
| qualquer arquivo dentro de `dados-reais/` (inclusive o `LEIA-ME.md`) | ignorado — camada 1, sem exceções |
| `.xlsx` solto na raiz do repositório | ignorado — camada 2 (`*.xlsx`) |
| `.csv` fundo dentro de `backend/` | ignorado — camada 2 (`*.csv`) |

Nenhum arquivo de planilha estava versionado antes desta mudança (verificado por
`git ls-files`), então a camada 2 não escondeu nada que já existisse.

**Buraco residual, declarado:** `git add -f` ainda atravessa as duas camadas — o `.gitignore` é
silencioso por natureza. O gate de commit que fecha isso (§Riscos, mitigação 2) é parte da
implementação e ainda não existe. Até ele existir, a proteção cobre `git add .`, `git add -A` e
`git commit -a`, que são os vetores acidentais reais; o `-f` exige intenção deliberada. Registrado
para não virar dívida invisível (L-015).

## Instrução para as Fases 2-4 — disciplina ao reabrir os arquivos reais

**A inspeção descobridora já foi feita (Fase 1, 2026-09-04)** — §Esquema descoberto e §Correções
são o resultado, e são suficientes para desenhar. Reabrir os arquivos continua legítimo para
**conferir** um ponto específico (uma fórmula, a cardinalidade de uma coluna), nunca para
"dar uma olhada geral". Vale a mesma disciplina que valeu na Fase 1, e ela foi seguida à risca:
toda medição saiu por contagem agregada, e nenhum valor de célula de dado pessoal foi impresso —
os únicos valores literais que aparecem nesta spec são cabeçalhos, fórmulas, rótulos de enum
estrutural (`here`/`to go`, `ok`/`Canc`/`NAO`) e totais.

Ao reabrir:

- Extrair e registrar: **nome das colunas, tipo aparente, obrigatoriedade, cardinalidade**
  (quantas linhas, quantos vazios, quantos distintos). Tudo isso é **metadado**, não dado pessoal.
- **Nunca** despejar linhas, nem "as primeiras cinco para ver o formato" num artefato que
  sobreviva à sessão. Formato se descobre pelo cabeçalho e pelo tipo; casos difíceis se descrevem
  em prosa ("há telefones em três formatos diferentes, um deles sem DDD"), não por transcrição.
- Nenhuma amostra, print, captura de tela ou trecho commitado, colado em PR/issue, ou incluído em
  `Architect.md`/`tasks.md`.
- As fixtures de teste do parser são **construídas à mão**, com nomes inventados que ninguém
  confundiria com gente real.
- Antes de qualquer escrita, confirmar que a proteção de git (`.gitignore` + gate de commit) já
  está no lugar. Os arquivos entram na pasta **depois** da proteção existir, nunca antes.

## Reversão de escopo — produção vira destino legítimo _(2026-09-04, durante a Fase 2)_

> Entrada datada, acrescentada **depois** de o Analyst estar aprovado. Nada acima foi apagado:
> o texto revertido está riscado no lugar onde estava, com ponteiro para cá. Quem ler esta spec
> daqui a um ano precisa ver as duas decisões e a razão da troca — a segunda só faz sentido
> tendo a primeira à vista.

**O que muda.** A Fase 1 fechou "produção é não-objetivo duro, e o processo deve ser **incapaz**
de alvejá-la". Durante a Fase 2, ao ser perguntada sobre a quarta guarda de data, a dona
respondeu, em palavras dela: _"Esse importador tem função dupla de inicializar o banco de
produção com dados reais e o banco de teste com dados usáveis."_ Confrontada com o preço
explícito (isso reabre a decisão de segurança mais cara desta spec) e com a alternativa de
manter a ferramenta só para teste, ela confirmou: _"Precisa mesmo escrever em produção."_

**Por que ela está certa, e não é só preferência.** A memória de projeto
(`project_lancamento_banco_limpo`) já registrava que o banco de produção nasce limpo e que a
migração para o catálogo central é **pré-condição do lançamento**. Essas planilhas são
plausivelmente o dado que precisa entrar em prod no dia. A Fase 1 tratou isso como "mordida
separada com runbook próprio" — mas uma segunda ferramenta que lê as mesmas três planilhas,
reconstrói o mesmo modelo relacional a partir da mesma grade visual e resolve a mesma identidade
seria uma **cópia** do parser mais delicado que este repositório vai ter. Duas cópias divergem;
esta divergiria justamente no dia em que ninguém pode conferir. **Uma ferramenta que serve aos
dois usos é mais segura que duas ferramentas com um uso cada** — e é por isso que a resposta certa
foi acrescentar um terceiro destino a esta, não escrever uma segunda.

**O que a Fase 2 fica obrigada a entregar em troca.** A reversão **não** rebaixa a proteção: ela
troca "prod é impossível" por "prod exige mais que teste". O padrão de teste
(flag + frase digitada) foi desenhado para um risco menor — dado pessoal saindo da máquina para
uma nuvem de teste. Escrever no banco real da associação é outra classe. Requisitos que passam a
valer, e que o `Architect.md` §D3 detalha:

1. **Caminho de código separado, tipos separados.** Nunca a mesma função podendo alvejar teste e
   produção. Errar de flag não pode ser suficiente para trocar de destino.
2. **Credencial deliberada, sem fallback.** O caminho de produção exige uma credencial fornecida
   explicitamente e **recusa** cair na credencial ambiente. É a resposta direta ao AD-011: "eu
   estava logado como owner" não pode virar uma escrita em prod.
3. **Ensaio obrigatório, verificado pela ferramenta.** Uma execução real em produção só é aceita
   apresentando o relatório de uma simulação recente **sobre os mesmos arquivos** (conferido por
   hash). Revisar antes de escrever deixa de ser conselho de runbook e vira pré-condição técnica.
4. **Confirmação que exige ter lido.** Não uma frase fixa — um desafio derivado **daquela**
   carga (contagens, projeto, data), que não dá para memorizar de antemão.
5. **Alvo vazio continua obrigatório, e em produção é a salvaguarda principal:** a ferramenta
   consegue popular um banco vazio e **nunca** sobrescrever um banco vivo.
6. **O estado "antes" fica registrado** no documento de execução, por contagem, não por promessa.

**O que NÃO muda.** Tudo o mais da Fase 1 continua valendo sem exceção: identidade só em
`pessoas`; `roles = {}` para toda pessoa importada; coordenada nunca conteúdo; fixtures
sintéticas; nenhuma mesclagem automática; nenhuma tela; nenhum endpoint HTTP. E a política de
guardas de data (`Architect.md` §D4) vale nos **três** destinos, com o mesmo default de
`aplicar`.

**Risco que esta reversão cria e que a Fase 3 tem de atacar de frente:** a partir de agora existe
um binário no repositório capaz de escrever no banco de produção. Não existia antes. O
`Critic`/`Harden` deve focar especificamente nessa superfície — é a decisão mais cara desta spec.

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica — a dona (`gestao: admin` +
      `membros: secretario`), validação pré-lançamento e ensaio da carga
- [x] Fronteiras de escopo explícitas — ~~prod é não-objetivo duro~~ **(revertido 2026-09-04 pela
      dona, durante a Fase 2: prod é o terceiro destino, com proteção mais forte que a de teste —
      §Reversão de escopo)**; SPA, endpoint HTTP, anonimização e mesclagem automática ficam fora,
      sem alteração
- [x] **Todas as ambiguidades resolvidas** — Q1, Q2 e Q3 respondidas pela dona (2026-09-04).
      Segunda rodada fechada no mesmo dia: **11 de 12 perguntas respondidas pela evidência dos
      arquivos ou pela regra de negócio já escrita** (§Segunda rodada), mais 2 questões novas
      (R13/R14) que a inspeção levantou e fechou, mais **R4 respondida pela dona no mesmo dia,
      com valor**: `meatCapacity = 80` e `veganCapacity = 10` nos cinco eventos (§R4).
      **Nenhuma pergunta e nenhum insumo em aberto** — a Fase 2 recebe o escopo fechado e todos os
      números que precisa. _(**Ressalva honesta, 2026-09-04:** a Fase 2 reabriu duas coisas, e as
      duas voltaram para a dona em vez de serem decididas pelo arquiteto — que é o comportamento
      que esta spec pedia. A primeira foi achado de código que a leitura de BR não pega
      (`BR-ACL-014`); a segunda foi a dona corrigindo o escopo por conta própria, ao explicar a
      função dupla da ferramenta. Ver o aviso no topo deste documento.)_
- [x] Comportamento declarativo, não prescritivo — nenhum arquivo, pacote, biblioteca ou coleção
      nova prescrita
- [x] Edge cases identificados — 18 do desenho inicial + **14 observados nos arquivos reais**,
      todos com contagem medida
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada — não se aplica, ferramenta de linha de comando

---

## Cross-references

- `CLAUDE.md` §Invariantes que sangraram — AD-011 (vars de emulador), AD-002 (mutação + audit)
- `specs/STATE.md` — AD-039/AD-041/AD-046 (catálogo central), AD-002, L-013 (gate não instalado
  é indistinguível de gate que passou), L-015 (invariante sem mecanismo)
- `.claude/procedures/DATA_RESET_P5.md` — o formato de runbook que a carga de produção usaria
- `docs/business-rules/membros.md` (`BR-MBR-001`..`011`),
  `docs/business-rules/atendimento-fraterno/agendamentos.md` (`BR-AF-AGD-001`..`013`),
  `docs/business-rules/controle-de-acesso.md` (`BR-ACL-005`/`018`/`019`)
- Regras que a inspeção trouxe para o centro da spec:
  `docs/business-rules/almoco-fraterno/eventos.md` — `BR-ALM-EVT-002` (data futura, suspensa para
  carga), `EVT-003`/`005` (capacidade sem default — origem de R4), `EVT-009` (`meat` = tradicional
  + simples), `EVT-021`..`023` (preços por categoria, dine-in vs takeout);
  `docs/business-rules/almoco-fraterno/reservas.md` — `BR-ALM-RSV-011` (métodos de pagamento),
  `RSV-027` (`pessoaId` obrigatório, telefone não);
  `docs/business-rules/atendimento-fraterno/passes-e-prescricoes.md` — `BR-AF-PSS-010` (passe
  avulso é estado legítimo — a regra que reverteu R3), `PSS-011` (janela de 15 dias, suspensa)
- `backend/internal/atendimento/passes_types.go` — `Passe.PrescricaoID`/`AppointmentID`, ambos
  `""` = ausente (confirma R3)
- `backend/internal/membros/service.go:96` — `anoDaData`, prova de que só o **ano** de
  `dataRegistro` é lido (fecha R6)
- `backend/internal/pessoas/service.go` — `FoldName`, `CanonPhone` (derivadas canônicas)
- `backend/internal/testsupport/emulator.go` e `.claude/hooks/emulator-guard.mjs` — precedentes
  de recusa dura por ausência de configuração de emulador
- `.gitleaks.toml` — por que o scanner de segredos não cobre este caso
