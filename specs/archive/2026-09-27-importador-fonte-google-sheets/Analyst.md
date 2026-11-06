# Analyst: Importador com fonte Google Sheets — ler o dado vivo em vez do `.xlsx` exportado

> Fase 1 — Definição do problema. **NÃO aprovada ainda**: este documento fecha o que a evidência
> do repositório fecha e deixa **5 questões em aberto** (§Questões em aberto) que só a dona pode
> decidir. A Fase 2 (Architect) não deve começar antes das respostas.
>
> Estende `specs/archive/2026-09-05-importacao-dados-reais-2026/` — não a substitui. Toda regra daquela spec continua
> valendo, salvo onde este documento diga o contrário, explicitamente.
>
> ⚠️ **Mudança de requisito em 2026-09-27 (AD-071) — Almoço importa SÓ A PRIMEIRA ABA.** Ver
> §Mudança de requisito 2026-09-27. Supera, para o Almoço, o edge case "aba nova" abaixo e a
> validação por conteúdo de todas as abas (AD-064): a checagem de A1/T4 continua, mas vale só para a
> primeira aba, e falhar nela é **erro** — não pula-e-reporta.

## Objetivo

**Escopo:** Complex

Hoje, para rodar o importador, a dona precisa **exportar manualmente** três planilhas do Google
Sheets/Drive para `.xlsx` e depositá-las em `dados-reais/` com nomes exatos (`almoco.xlsx`,
`atendimento.xlsx`, `membros.xlsx` — runbook §3). Só então `just importar` funciona. O passo de
exportar/baixar é manual, repetitivo, e produz um artefato de dado pessoal real no disco.

A dona quer saber se dá para **ler o dado vivo direto do Google Sheets/Drive**, eliminando o passo
manual de exportação.

**O que motiva:** o ensaio (`--simular`) é feito para ser rodado muitas vezes — o runbook §4 diz
literalmente _"Não existe custo em rodar de novo"_. Cada rodada útil depois de uma correção na
planilha exige hoje re-exportar os três arquivos à mão. O atrito não é a importação; é o ciclo de
correção.

**Por que isto é Complex, e não Medium:**

1. **Domínio novo no repositório.** Não existe cliente HTTP de serviço de terceiro em lugar nenhum
   do backend — tudo que fala com a rede fala com Firestore/Firebase pelo Admin SDK. Autenticação
   contra uma API do Google que **não** é o Firebase é padrão inédito aqui.
2. **Cross-cutting sobre a superfície mais cara do repositório.** Mexe em credencial, na política
   de privacidade da spec-mãe, e — o ponto central — em **duas das seis barreiras de produção**,
   que são ancoradas em bytes de arquivo (§Achado central).
3. **Ambiguidade real.** Cinco decisões de produto seguem abertas, incluindo se o modo `.xlsx`
   sobrevive. Por CLAUDE.md §Auto-Sizing, _"quando em dúvida, sobe"_.

## Escopo

**Incluído:**

- **Uma segunda origem para o dado bruto** do importador de linha de comando (`cmd/importar`):
  ler células diretamente da planilha viva no Google Sheets/Drive, em vez de abrir um `.xlsx` do
  disco.
- **Mecanismo de identificação da fonte** — como o importador sabe *qual* planilha é o Almoço,
  qual é o Atendimento, qual é Membros, quando a identidade deixa de ser um nome de arquivo
  (§Q5).
- **Modelo de autenticação e autorização de leitura** contra a API do Google (§Q1).
- **Reancoragem das duas garantias que hoje dependem de bytes de arquivo** — Barreira 3
  (conferência revalidada por `sha256`) e o id determinístico do documento de `importacoes`
  (AD-048). Ver §Achado central.
- **Atualização da superfície de risco de privacidade** da spec-mãe — o `.xlsx` local e efêmero
  some ou passa a conviver com uma credencial de acesso permanente a dado vivo (§Riscos).
- **Nomeação da nova classe de falha** introduzida pela dependência de rede (§Falha de rede).
- **Atualização do runbook** `.claude/procedures/IMPORTACAO_DADOS_REAIS.md` — §2 (pré-requisitos),
  §3 (preparar a pasta) e, se a resposta de §Q7 assim exigir, §6 e §7.

**Excluído (não-objetivos):**

Todos confirmados pela dona no pedido, e repetidos aqui para barrar scope creep:

- **Sync contínuo, daemon, webhook, polling, Cloud Scheduler, push do Drive.** A ferramenta
  continua sendo invocada **à mão pela operadora**, uma vez, e termina. Nada roda fora de uma
  invocação manual.
- **Qualquer mudança em `backend/internal/almoco`, `atendimento`, `membros`** — os services da
  API não sabem que o Google Sheets existe.
- **Qualquer mudança no frontend.** Nenhuma tela, nenhum botão "importar do Drive", nenhum
  seletor de planilha.
- **Endpoint HTTP.** Continua valendo o não-objetivo da spec-mãe: nenhuma rota nova no backend.
- **Escrita de volta na planilha.** A leitura é read-only, em toda dimensão: escopo da
  credencial, capacidade do código, e intenção. O importador nunca corrige planilha (runbook §11).
- **Mudança na lógica de parsing, validação, guardas de data, resolução de identidade ou
  relatório.** Tudo isso fica **idêntico** — ver §Q3, que fecha exatamente esta fronteira.
- **Mudança nas seis barreiras de produção como *política*.** A Barreira 3 pode precisar de uma
  âncora nova (§Achado central), mas nenhuma barreira é removida, enfraquecida ou dispensada.
- **Reconciliação / re-execução para pegar atualização da planilha** — a menos que §Q4 seja
  respondida em contrário. O default deste documento é **não**.
- **`email` em `Pessoa`, mesclagem automática, atribuição de papéis, anonimização** — continuam
  fora, como na spec-mãe.

## Achado central — duas garantias de produção estão ancoradas em bytes de arquivo

Este é o achado que reorganiza a feature, e ele não estava no pedido. **Duas coisas distintas no
importador são construídas sobre o `sha256` dos três `.xlsx` em disco**, e as duas perdem a âncora
se a fonte virar um documento vivo:

| Mecanismo | Onde | O que faz | O que quebra com fonte viva |
|---|---|---|---|
| **Barreira 3** — conferência revalidada | `conferencia.go:37` `HashArquivo`, `:53` `HashesDosTresArquivos`, `:176` revalidação | A execução real em produção recalcula o hash dos três arquivos e **recusa** se divergir da simulação (dentro de 60 min). Garante: _"você leu **estes** dados antes de escrever"_ | Não há fluxo de bytes para hashear. Pior: **a fonte é mutável entre a conferência e a execução** — que é exatamente a falha que a Barreira 3 existe para pegar |
| **Id determinístico** (AD-048, R2-F2) | `executar.go:128` `idDeterministicoImportacao` | O doc de `importacoes` tem id = `sha256(3 hashes + destino)`; `tx.Create` colide com `AlreadyExists` na segunda execução sobre as mesmas entradas — é o que impede importação dupla em silêncio | Mesma âncora, mesmo problema. Sem ela, duas execuções sobre "a planilha" geram ids diferentes e **não colidem** |

**E não existe substituto direto do lado do Google.** Verificado na documentação oficial, não
presumido: o campo `md5Checksum` do Drive API v3 é _"only applicable to files with binary content"_
— um Google Sheets nativo **não tem** checksum. O que existe é a Drive Revisions API, que para
Sheets devolve `id` e `modifiedTime` por revisão. **Se isso é âncora suficiente é decisão da Fase
2**; a Fase 1 fixa apenas o requisito:

> **Nenhuma das seis barreiras pode ser removida ou enfraquecida por falta de âncora.** Se a Fase 2
> não encontrar uma âncora de conteúdo tão forte quanto o `sha256` para a fonte viva, a saída
> correta é **`--producao` continuar exigindo `.xlsx`** (§Q7), não relaxar a Barreira 3.

Isso liga §Q7 (convivência dos dois modos) diretamente a §Q3 e §Q6: a resposta de Q7 pode
**dissolver** o problema em vez de resolvê-lo.

## Comportamento

Declarativo. O "como" é Fase 2.

- **Quando** a operadora dispara o importador com a fonte Google Sheets configurada, o sistema deve
  buscar o dado bruto das planilhas vivas e seguir **exatamente o mesmo fluxo** de parsing,
  validação, guardas de data, resolução de identidade, barreiras e relatório que segue hoje.
- **Quando** a fonte é o Google Sheets, o sistema deve **buscar todo o dado bruto ANTES** de travar
  o alvo e criar o documento de `importacoes`. Hoje a leitura acontece depois
  (`executar.go` — `travarAlvoECriarDoc` na Fase 1, `AbrirPlanilha` na Fase 2), e uma falha de rede
  nessa posição deixaria um documento `status: "em-andamento"` órfão. Em produção, interromper no
  meio **custa um reset completo** (runbook §7, `Architect.md` §R6) — uma dependência de rede
  dentro da janela de escrita é risco novo e evitável.
- **Quando** a leitura de qualquer uma das planilhas falha (rede, permissão, quota, planilha
  ausente), o sistema deve **abortar antes de escrever qualquer documento**, com mensagem em pt-BR
  que nomeia **qual** planilha e **qual classe** de falha — e nunca conteúdo de célula.
- **Quando** a fonte não está configurada (identificador de planilha ausente ou incompleto), o
  sistema deve **falhar duro**, nomeando o que faltou. Nunca um default silencioso, nunca cair no
  `.xlsx` por acidente — é o mesmo idioma da recusa de alvo perigoso, pelo mesmo motivo.
- **Quando** a credencial de leitura está ausente, inválida ou sem permissão sobre a planilha, o
  sistema deve recusar com mensagem que distingue **"não autenticou"** de **"autenticou e não tem
  acesso a esta planilha"** — são consertos diferentes para a operadora.
- **Quando** a planilha viva ganhou uma aba que não existia no `.xlsx` exportado, o sistema **não
  deve** importá-la como se fosse do ano da carga. Ver §Edge cases — hoje `ParseAlmoco` itera
  `GetSheetList()` sobre **todas** as abas e carimba `anoCarga2026` em todas.
- **Quando** o dado bruto é obtido, ele deve chegar ao parser no **mesmo formato cru** que o
  `.xlsx` entrega hoje: serial numérico para data, número sem formatação para dinheiro. Valor
  **formatado** (dependente de locale) é recusado como forma de leitura — é a inversão do
  invariante que `celulaCrua` já documenta (`planilha.go:21-26`).
- **Quando** a operadora roda duas vezes sobre a mesma fonte e o mesmo destino, o sistema **não
  deve** duplicar o dado — a garantia da spec-mãe continua valendo, com a âncora que §Achado
  central exigir.

## Regras e restrições

**O que NÃO muda — a fronteira exata da substituição** _(fechado por evidência, §Q3)_

A troca é **só de aquisição de célula crua**. Tudo abaixo dessa linha fica intocado:
`normalizarData`, `paraCentavos`, `ResolverColunas` (que já localiza coluna **por texto de
cabeçalho, nunca por posição** — `planilha.go:54`), toda validação de BR, a política de guardas de
data (`Architect.md` §D4), a resolução de identidade, `pessoas.FoldName`/`CanonPhone`, o relatório,
as seis barreiras, e o `dados-reais/relatorios/` como destino dos artefatos.

**Privacidade — o que continua inviolável**

Sem exceção, herdado da spec-mãe e **reforçado** pela mudança de fonte:

- **Coordenada, nunca conteúdo.** Nenhuma mensagem de erro, log, relatório ou artefato reproduz
  valor de célula. **Isto passa a incluir resposta crua da API**: um corpo JSON de `values.get` é
  uma linha de planilha em outra roupa. Nenhum dump de resposta HTTP, nem "só para ver o shape",
  nem em log de debug.
- **Todo artefato gerado fica dentro da área ignorada pelo git.**
- **Fixtures de teste construídas à mão**, nunca derivadas do dado real — inclusive fixtures de
  resposta de API.
- **Nada de amostra, print ou transcrição** em PR, issue, mensagem de commit ou prompt de IA.

**Credencial**

- **Nunca dentro do repositório, nem em `dados-reais/`** — mesma regra do runbook §7.2 e do
  `.gitignore` (`service-account*.json`, `*-service-account*.json`).
- **A credencial de leitura NÃO pode ser a mesma de `EVINHA_CREDENCIAL_PRODUCAO`.** Restrição
  dura, e a razão é a Barreira 2: aquela credencial existe para um único propósito perigoso, e a
  Barreira 2 (`producao.go:120`, _"credencial deliberada, sem fallback para ADC"_) só significa
  algo porque ela **não** está no ambiente das execuções rotineiras. Se a mesma credencial virar a
  chave de leitura do dia a dia, ela passa a estar presente em todo `--simular` contra o emulador —
  e a Barreira 2 vira decorativa.
- **Escopo de leitura apenas.** A credencial não deve ter permissão de escrita na planilha, mesmo
  que o código nunca escreva. Defesa em profundidade, não confiança no código.

**Ambiente e destino**

- Nada aqui mexe nas vars de emulador (AD-011). A fonte do dado e o destino da escrita são eixos
  **independentes**: ler do Google Sheets não diz nada sobre para onde se escreve, e os três
  destinos (emulador / `test-evinha` / produção) continuam decididos por **qual função foi
  chamada**, nunca por variável de ambiente.
- **Consequência a não esquecer:** hoje `--simular` contra o emulador é **100% offline**. Com fonte
  viva, ele deixa de ser — dado pessoal real atravessa a rede em **toda** execução, não só nas de
  `--nuvem`/`--producao`. O runbook §6 avisa _"a partir daqui, dado pessoal real sai da máquina"_ no
  ponto do `--nuvem`; esse aviso passa a estar no lugar errado.

**Convenções do projeto**

- Mensagens do processo em **pt-BR**; datas ISO-8601 no wire.
- **Mobile vs desktop: não se aplica** — ferramenta de linha de comando, sem UI. Registrado para
  que a Fase 2 não invente tela.
- `anoCarga2026` e a capacidade `(80, 10)` continuam hardcoded (AD-053). Não é escopo desta
  mordida mexer nisso — mas ver §Edge cases sobre aba nova.

## Riscos de privacidade — como a superfície muda

A spec-mãe mapeou 10 vetores (`Analyst.md` §Riscos de privacidade). Esta mudança **não acrescenta
um vetor à lista: ela troca a natureza do artefato de risco.** Endereçamento explícito, como o
pedido exige.

**Hoje:** o dado pessoal real vive num `.xlsx` **local, efêmero, congelado e apagável**, numa pasta
gitignorada, protegido por duas camadas de `.gitignore` mais um gate de commit
(`scripts/no-planilhas.mjs`). O risco é de **vazamento por cópia** — o arquivo ir parar onde não
devia.

**Com fonte viva:** o arquivo pode deixar de existir, e no lugar dele aparece uma **credencial de
acesso permanente a dado vivo**. O risco deixa de ser de cópia e passa a ser de **chave**.

| Mudança | Direção | Detalhe |
|---|---|---|
| Vetores 1, 2, 3 da spec-mãe (`.xlsx` commitado; `.xlsx` fora da pasta certa; artefato intermediário) | **MELHORA** — possivelmente eliminados | Se o `.xlsx` nunca toca o disco, o vetor mais provável de todos (vetor 2, "Downloads → raiz do repo") deixa de ter o que vazar. É o ganho de privacidade real desta feature, e vale registrar como tal |
| **Credencial de leitura de dado vivo** | **PIORA — vetor novo e qualitativamente diferente** | Um `.xlsx` vazado expõe um retrato congelado de 2026, e pode ser apagado. Uma credencial vazada lê a planilha **de hoje, e a de amanhã**, até ser revogada. Não tem prazo de validade natural |
| **Rede em toda execução** | **PIORA** | `--simular` contra o emulador, hoje offline, passa a transmitir nome/telefone/e-mail de gente real pela rede toda vez que roda. O ensaio era o modo seguro por construção; deixa de ser |
| **Acesso permanente concedido a um principal não-humano** | **PIORA, e é decisão de produto** | Uma service account exige a planilha **compartilhada com ela**, de forma persistente. Hoje ninguém além da dona tem acesso contínuo ao dado vivo. Isso alimenta §Q1 diretamente |
| **Resposta crua de API em log de debug** | **PIORA** — agravamento do vetor 8 | Vetor 8 (transcrição de sessão de agente) já não era mitigável por `.gitignore`. Ele **piora**: depurar HTTP convida a imprimir o corpo da resposta, e o corpo de um `values.get` é literalmente as linhas da planilha. Com `.xlsx`, a disciplina do `celulaCrua` continha isso naturalmente |
| **Trilha de auditoria do lado do Google** | **NEUTRO a MELHORA** | Cada leitura passa a aparecer nos logs de acesso do Google. É mais visibilidade sobre quem leu o quê — não é mitigação, mas não é perda |
| `.gitignore` duas camadas + gate `no-planilhas.mjs` | **MANTER INTEGRALMENTE** | Mesmo que o `.xlsx` suma do fluxo. Eles continuam cobrindo download acidental e o modo manual (§Q7). Remover seria trocar uma proteção existente por confiança num fluxo novo — exatamente o que L-015 proíbe |

**A leitura honesta:** esta feature **não** é uma melhoria de privacidade líquida, e não deve ser
vendida como tal. Ela **troca** um risco bem compreendido e bem mitigado (arquivo no disco, com
duas camadas de defesa já testadas) por um risco novo, de classe diferente, cuja mitigação ainda
não existe neste repositório. O ganho real é de **atrito operacional**, não de segurança. Se a
resposta de §Q1 for OAuth de usuário, o risco de "chave permanente" cai bastante; se for service
account, ele é o preço a pagar.

## Falha de rede e de API — a nova classe de falha

Hoje o importador é **100% offline depois que o `.xlsx` está na pasta**: a leitura não pode falhar
por rede, e o arquivo é um snapshot consistente por construção. A Fase 1 nomeia as classes; o "como"
é Fase 2.

| Classe | Exemplos | Observação |
|---|---|---|
| **Transporte** | timeout, DNS, TLS, 5xx | Transitória, retentável. Nunca deve acontecer dentro da janela de escrita (§Comportamento) |
| **Quota / rate limit** | HTTP 429 | **A mais provável, e a mais subestimada** — ver o alerta abaixo |
| **Permissão** | 403 (compartilhamento revogado, SA removida), 404 (planilha no lixo, ID trocado) | Não é transitória. A mensagem precisa distinguir de falha de autenticação |
| **Autenticação** | chave revogada/expirada, SA desabilitada, refresh token de OAuth expirado | O modo de falha depende inteiramente da resposta de §Q1 |
| **Inconsistência de leitura** | a planilha é **editada durante** a importação | Ver o alerta abaixo. Estruturalmente impossível com `.xlsx` |

> **Alerta de quota — requisito, não sugestão.** A API do Sheets permite **300 requisições de
> leitura por minuto por projeto** (documentação oficial). O parser atual lê **célula por célula**:
> `celulaCrua` aparece em ~30 sítios de chamada e é invocada **por célula, por linha**. Hoje isso é
> um lookup em memória e custa zero. Traduzido ingenuamente para uma chamada HTTP por célula, a
> matriz `Passe 2026` sozinha (246 nomes × ~50 colunas de sessão) passa de **dez mil requisições** —
> ordens de grandeza acima da quota, e horas de execução.
>
> **A Fase 1 fixa o requisito:** a interface de leitura por célula deve continuar existindo e ser
> servida a partir de um **snapshot em memória buscado em bloco** (poucas requisições de faixa
> ampla), nunca por requisição HTTP por célula. A Fase 2 desenha.

> **Alerta de consistência.** Um `.xlsx` é um blob imutável: ler as três planilhas dá,
> necessariamente, um retrato de um único instante. Uma planilha viva pode ser editada **enquanto**
> o importador lê. Se uma linha mudar entre a busca do `almoco` e a do `membros`, a resolução de
> identidade opera sobre um par que nunca existiu junto. Isso não é hipotético: a dona é quem
> edita as planilhas, e o ciclo natural é "corrige a planilha → roda de novo". Esta é a
> **regressão de corretude** mais séria da mudança, e ela é a mesma raiz do §Achado central.

## Mudança de requisito 2026-09-27 — Almoço: só a primeira aba (AD-071)

**Decisão da dona (2026-09-27).** Para o Almoço Fraterno, o importador importa **apenas a primeira
aba** da planilha. As demais abas não são importadas — nem avaliadas como candidatas a evento. A
validação de conteúdo que AD-064 introduziu (A1 + T4) é **mantida**, agora aplicada só a essa aba, e
uma falha nela é **erro**, não aba pulada.

Supera, **só para o Almoço**, o comportamento de AD-064 (iterar todas as abas, decidir por conteúdo
quais viram evento, pular e reportar as que falham). Atendimento e Membros **não mudam**.

### Requisitos (EARS)

- **Quando** a fonte `almoco` é lida, o sistema deve considerar **só a primeira aba visível** da
  planilha — a primeira na ordem das abas da planilha viva (a mais à esquerda na barra de abas),
  **ignorando abas ocultas** (QA1, resolvida). Nenhuma outra aba vira evento, e nenhuma outra aba
  precisa ser lida.
- **Quando** a primeira aba é lida, o sistema deve validar que **A1 contém uma data** (serial de
  data, do ano da carga) **e** que **T4 contém exatamente "Notas"** — as mesmas duas condições de
  AD-064, sem afrouxar nenhuma.
- **Se** qualquer uma das duas condições falhar, **então** o sistema deve abortar com **erro fatal**,
  antes de qualquer escrita (inclusive em `--simular`), em pt-BR, nomeando a fonte, a aba e **qual**
  condição falhou (A1 sem data / A1 com data de outro ano / T4 sem "Notas") — nunca o valor da célula.
  Nada é importado do Almoço nessa execução.
- **Se** a planilha do Almoço não tiver nenhuma aba visível, **então** o sistema deve abortar com erro
  fatal nomeando a fonte.
- **Quando** a validação passa, o sistema importa **exatamente um** evento do Almoço, com a data de
  A1, e o relatório diz qual aba foi importada.

### Edge cases desta mudança

| Cenário | Comportamento esperado |
|---|---|
| Primeira aba é uma cópia de impressão (sem "Notas" em T4) | **Erro fatal**, nomeando a aba e dizendo que T4 não tem "Notas". Não procura outra aba "boa" — reordenar as abas é o conserto, e é da operadora |
| Primeira aba tem A1 de outro ano (ex.: evento de 2027 à esquerda) | **Erro fatal** distinto de "A1 sem data" — o conserto é outro (atualizar o ano da carga, ou mover a aba) |
| Primeira aba válida, mas as abas seguintes são eventos anteriores (Jan–Maio) | **Não são importados.** Consequência direta da decisão — ver a nota abaixo |
| Duas abas com datas próximas (antiga checagem de 15 dias) | **Deixa de existir.** Com um só evento lido, não há par a comparar |
| Primeira aba oculta na planilha | **Ignorada** (QA1). A primeira aba **visível** é a importada — o que a operadora vê à esquerda é o que entra |
| Todas as abas ocultas | Erro fatal: a planilha não tem nenhuma aba visível |
| Mudança em qualquer aba que não seja a primeira | Não afeta a leitura nem a conferência (Barreira 3) — só a primeira aba é baixada |

> **Consequência que a dona precisa ter em mente.** Hoje a planilha tem 6 abas de evento (Setembro,
> Maio, Abril, Março, Fevereiro, Janeiro — verificado ao vivo em 2026-09-24), com Setembro primeiro.
> Com esta mudança, uma carga importa **só Setembro**; os eventos de Janeiro a Maio e as suas reservas
> **não entram** no destino.
>
> ⚠️ **Corrigido na Fase 3 (R1-B3, 2026-09-27) — a consequência é maior do que "não entram".** O
> texto original dizia que a Barreira 5 exige destino vazio e por isso não há segunda carga. Isso
> deixou de ser verdade em 2026-09-24 (AD-066, `import-modular-por-fonte`, implementada): toda
> carga do Almoço **apaga o módulo inteiro** (`eventos` + `reservas` + `produtos`,
> `backend/internal/importacao/modulo.go:66-69`) e reescreve a partir da planilha. Com AD-071 isso
> quer dizer:
>
> - O destino **nunca tem mais de um evento do Almoço vindo do importador**. Não dá para trazer os
>   eventos antigos "um de cada vez" reordenando as abas: cada carga apaga o evento da carga anterior.
> - **Uma recarga depois que o módulo estiver em uso apaga todos os eventos passados**, inclusive os
>   importados antes, e deixa só o da primeira aba. (Apagar o que o app registrou desde a última
>   carga já era a consequência aceita em AD-066; o que AD-071 acrescenta é que o **histórico que a
>   planilha ainda tem** também deixa de chegar ao destino.)
>
> Se a intenção é essa (só o evento corrente interessa, e o histórico fica na planilha), nada a
> fazer. Se não, esta decisão precisa ser revista **antes da Fase 4**. **Pendente de confirmação
> da dona**: é pré-condição do Passo 24b (`tasks.md`).

### Questões desta mudança

- **QA1 — Aba oculta. ✅ Resolvida (2026-09-27, decisão da dona): ignorar aba oculta.** A API
  devolve também abas ocultas, na posição em que estão. A dona decidiu que "primeira aba" é a
  primeira **visível** — o que a operadora vê à esquerda na barra de abas. Abas ocultas não são
  lidas nem contam para a posição.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| **A planilha viva ganhou uma aba nova desde o último export** (ex.: um evento de Almoço de junho/2026 ou de 2027) | **Achado novo, específico do modo vivo.** `ParseAlmoco` (`almoco.go:113-123`) itera `GetSheetList()` e trata **toda** aba como evento, carimbando `anoCarga2026` (`almoco.go:135`). Um `.xlsx` exportado é um retrato fechado de 5 abas; uma planilha viva cresce. Uma aba de 2027 importaria com data **2026** — corrupção silenciosa. A Fase 2 precisa de uma aba esperada explícita, ou de recusa nomeando a aba inesperada. **Nunca importar aba desconhecida em silêncio**. ⚠️ **Almoço: superado em 2026-09-27 (AD-071)** — só a primeira aba é lida, validada por A1/T4, erro se falhar (§Mudança de requisito 2026-09-27) |
| Aba esperada renomeada na planilha viva | Recusa, nomeando a aba. Nomes são literais no código: `"Master member list"`, `"Payment  History"` (**dois espaços**), `"Form Responses 1"`, `"AF 2026"`, `"Passe 2026"`. O de dois espaços merece verificação de uma vez: pode ser artefato do export |
| Coluna renomeada ou movida na planilha viva | **Já coberto, sem mudança.** `ResolverColunas` casa por **texto de cabeçalho, nunca por posição** (`planilha.go:54`, com comentário sobre `"ID Membro"` ter mudado de lugar em 2026-09-06). Coluna movida continua funcionando; coluna renomeada recusa a aba inteira |
| Data volta como texto formatado em vez de serial | **Deve ser impossível por construção.** Se a busca pedir valor formatado, `normalizarData` passa a depender do locale da planilha e `paraCentavos` recebe símbolo de moeda — os dois falham em silêncio ou recusam linha boa. A Fase 2 deve pedir valor **não formatado** e serial de data explicitamente |
| Serial de data do Sheets vs do Excel | **Compatível, verificado.** O Sheets conta _"days since December 30th 1899"_ (doc oficial) — mesma época que `excelize.ExcelDateToTime(serial, false)` usa hoje (`planilha.go:125`). `normalizarData` não muda |
| Célula com fórmula (ex.: `A pagar`, `B1` do Almoço) | **Sem obstáculo — achado.** A API do Sheets não devolve valor e fórmula na mesma chamada. Isso **não importa**: `ehFormula` (`planilha.go:39`) é chamado **apenas por `planilha_test.go`**; nenhum parser de produção lê fórmula. Só o **valor calculado** é usado, e é isso que a API entrega |
| Planilha vazia, ou aba existente sem nenhuma linha de dado | Recusa clara nomeando a aba. Não importar zero em silêncio — importar nada é indistinguível de ler errado |
| A operadora roda o importador sem rede | Falha clara em pt-BR dizendo que a fonte viva exige rede, **antes** de travar alvo. Se o modo `.xlsx` sobreviver (§Q7), a mensagem deve apontá-lo |
| Credencial válida, planilha não compartilhada com ela | 403 — mensagem distinta de "não autenticou". O conserto é compartilhar a planilha, e a mensagem deve dizer isso |
| Planilha movida para o lixo ou ID trocado | 404 — nomear qual das três fontes, e que o identificador configurado não resolve |
| 429 no meio da leitura | Abortar com mensagem nomeando quota, **nunca** com importação parcial. Como toda a leitura acontece antes da janela de escrita, não há estado parcial no banco |
| Planilha editada durante a leitura | Ver §Falha de rede, alerta de consistência. **Questão em aberto de desenho** — a Fase 2 precisa de uma posição, nem que seja "detectar e recusar" |
| Reexecução sobre banco já importado, fonte viva | Garantia da spec-mãe mantida — mas a âncora do id determinístico precisa ser reestabelecida (§Achado central) |
| Execução em produção com fonte viva | **Depende inteiramente de §Q7 e do §Achado central.** Se a Barreira 3 não puder ser reancorada com força equivalente, `--producao` continua exigindo `.xlsx` |

## Questões em aberto — a dona decide antes da Fase 2

**Nenhuma destas deve ser adivinhada pelo Architect.** Cada uma traz a recomendação e o porquê.

---

### Q1 · Modelo de autenticação: service account ou OAuth de usuário? — **ABERTA**

**Recomendação: service account com escopo read-only.** Razões, com evidência:

- **É o padrão que o repositório já tem.** `carga/producao.go:192` e `:263` já usam
  `option.WithCredentialsFile(credPath)`, com o caminho vindo da env var
  `EVINHA_CREDENCIAL_PRODUCAO` e o arquivo morando **fora do repositório** (runbook §7.2). O
  `.gitignore` já bloqueia `service-account*.json`.
- **Não precisa de dependência nova.** `google.golang.org/api v0.280.0` já é dependência **direta**
  do backend (`go.mod:11`) — é o módulo onde vivem `sheets/v4` e `drive/v3`. Não há módulo novo a
  adotar, só caminho de import.
- **OAuth de usuário exige um artefato pior.** O fluxo de browser não é rodável sem interação, e a
  alternativa prática é cachear um **refresh token** em disco — que é um segredo de longa duração,
  com o mesmo poder da service account, mas **sem** a disciplina de "arquivo apontado por env var,
  fora do repo" que o runbook já estabeleceu. Trocaria um segredo governado por um segredo
  informal.

**O contra-argumento honesto, que é por que isto é pergunta e não decisão:** uma service account
exige a planilha **compartilhada com ela de forma persistente**. Isso concede acesso contínuo a
dado pessoal vivo a um principal não-humano, que ninguém "desloga". O OAuth de usuário tem a
propriedade de que **a dona autoriza, e é a identidade dela que lê** — mais próximo do modelo
mental de "eu abri minha planilha".

**Sub-decisão que vem junto, se for service account:** **qual projeto Google a hospeda?** Ver
§Regras — **não pode ser a credencial de `EVINHA_CREDENCIAL_PRODUCAO`**, sob pena de esvaziar a
Barreira 2. Provavelmente exige uma service account nova, dedicada, só de leitura.

**Pergunta para a Liz:** service account dedicada (recomendado) ou OAuth com a sua conta? E, se
service account, tudo bem compartilhar as três planilhas com um e-mail de robô em caráter
permanente?

---

### Q4 · Carga histórica pontual ou reconciliação repetida? — **ABERTA**

**Recomendação: continua sendo carga pontual. Reconciliação é mordida própria, e provavelmente um
produto diferente.** Razões estruturais, não de gosto:

- **A Barreira 5 exige alvo vazio**, e o runbook §1 chama isso de _"a garantia que a operadora
  precisa carregar na cabeça"_: a ferramenta popula um banco vazio e **nunca** sobrescreve um banco
  vivo. Reconciliação significa escrever num banco **não vazio** — que é literalmente a coisa que a
  Barreira 5 existe para impedir.
- **O id determinístico (AD-048) é anti-reexecução por desenho.** `tx.Create` colidindo com
  `AlreadyExists` é o mecanismo; reconciliação pediria o oposto.
- **Reconciliação exigiria semântica que não existe**: update/merge por documento, resolução de
  conflito contra dado editado no app desde a carga, e audit por mutação (AD-002). Isso não é um
  ajuste do importador; é uma feature nova, maior que esta.

**O risco real, e por isso a pergunta:** ler o dado vivo **não exige** reconciliação, mas a torna
tentadora. O pedido "deixa eu rodar de novo só pra pegar as linhas novas" vai aparecer, e é muito
mais barato dizer "não, por estas razões" agora do que depois de o desenho ter assumido que sim.

**Pergunta para a Liz:** confirma que o importador continua sendo ferramenta de carga de uma vez
(ou raras vezes, sempre em banco vazio), e que "atualizar o que já foi importado" está fora?

---

### Q5 · Como a fonte é configurada, sem hardcode nem credencial no repo? — **ABERTA (mecanismo)**

O que está **fechado** por evidência, e a Fase 2 é obrigada a honrar:

- **Os nomes lógicos `almoco` / `atendimento` / `membros` sobrevivem.** Não são só nomes de
  arquivo: são chaves do mapa de hashes (`conferencia.go:53`), do campo `arquivos` no documento de
  `importacoes` (`executar.go`), das coordenadas do relatório e do runbook inteiro. A identidade da
  *fonte* muda; a identidade *lógica* não.
- **Ausente ou incompleto = falha dura**, nomeando o que faltou. Nunca default silencioso.
- **Nada de credencial no repositório**, em nenhum dos mecanismos candidatos.

O que está **aberto**: o mecanismo concreto — arquivo de config em `dados-reais/` (que já é
gitignorada), env vars, ou flags de CLI. A Fase 2 escolhe, **mas** uma decisão de produto vem
antes:

**O identificador da planilha pode ficar versionado no repositório?** Ele **não é credencial** — é
visível na URL para qualquer um que já possa abrir a planilha, e sozinho não dá acesso a nada. Mas
**é** um ponteiro para um documento privado com dado pessoal real, e a postura do repositório até
aqui foi "nada sobre o dado real entra no git". Versionar seria conveniente (a operadora não
configura nada); não versionar é coerente com a postura existente.

**Pergunta para a Liz:** tudo bem os três IDs de planilha ficarem num arquivo versionado, ou eles
também ficam fora do git junto com a credencial?

*(Nota menor para a Fase 2: as flags `--raiz` e `--dados` perdem o sentido para a busca do dado,
mas `dados-reais/` continua necessária — é onde `relatorios/` mora.)*

---

### Q7 · Os dois modos convivem, ou o `.xlsx` desaparece? — **ABERTA, e é a mais consequente**

**Recomendação: os dois convivem, assimetricamente — Sheets para ensaio, `.xlsx` obrigatório para
`--producao`.**

Razões:

- **Resolve o §Achado central sem inventar âncora nova.** A Barreira 3 e o id determinístico
  continuam funcionando exatamente como hoje no único caminho onde são obrigatórios. Nenhuma
  barreira enfraquece, nada precisa ser reprojetado sob pressão.
- **Casa com o gradiente de risco que a spec-mãe já construiu.** O ensaio é feito para rodar muitas
  vezes e é onde o atrito dói — é exatamente ali que a fonte viva paga. A carga de produção acontece
  **uma vez, no lançamento**, e ali um export congelado e revisado é uma *vantagem*, não um
  incômodo: exportar é um ato deliberado que produz um artefato imutável e auditável, no momento
  exato em que se quer que tudo seja deliberado.
- **Preserva um caminho offline.** Se a API estiver fora do ar, ou a credencial revogada, no dia do
  lançamento, existe um caminho que funciona.

**O contra-argumento, e é forte — é o argumento da própria dona.** Em §Reversão de escopo da
spec-mãe, ela recusou ter duas ferramentas justamente porque _"duas cópias divergem; esta divergiria
justamente no dia em que ninguém pode conferir"_. Dois modos de fonte reintroduzem uma versão menor
desse risco.

**A defesa, e por que acho que não é o mesmo caso:** o que divergiria lá eram **dois parsers**. Aqui
a divergência fica confinada à aquisição da célula crua — tudo abaixo de `celulaCrua` é **um só
caminho, compartilhado** (§Q3). É uma superfície pequena e testável, não uma cópia do parser.
**Mas isso é julgamento, e a decisão é dela.**

**Pergunta para a Liz:** (a) os dois modos convivem com `.xlsx` obrigatório em produção
[recomendado]; (b) os dois convivem e os dois valem em produção — o que obriga a Fase 2 a reancorar
a Barreira 3; ou (c) Sheets substitui o `.xlsx` completamente, com a mesma obrigação de (b) mais a
perda do caminho offline?

---

### Q8 · *(derivada — não estava no pedido)* Se a fonte viva valer em produção, qual é a âncora da Barreira 3? — **ABERTA, condicionada a Q7**

**Só existe se a resposta de Q7 for (b) ou (c).** Ver §Achado central: o `md5Checksum` do Drive não
serve para Sheets nativo (confirmado na documentação), e a fonte é mutável entre a conferência e a
execução. Uma revisão do Drive (`revisions.list` devolve `id` e `modifiedTime` para Sheets) é
candidata, mas escolher e validar é Fase 2 — e só vale a pena investigar depois da resposta de Q7.

**Se Q7 = (a), esta questão desaparece.** É por isso que ela vem por último.

## Questões fechadas — com evidência do repositório

| Pergunta | Resposta | Evidência |
|---|---|---|
| **Q2 — a superfície de risco de privacidade muda?** | **Sim, e não para melhor.** Troca "arquivo no disco, bem mitigado" por "credencial de acesso a dado vivo, sem mitigação existente". Ganha-se atrito, não segurança. Endereçado item a item | §Riscos de privacidade |
| **Q3 — o que exatamente é substituído?** | **Só a aquisição de célula crua.** A presunção do pedido está **confirmada e é segura**: abas e colunas continuam as mesmas; parsing, validação, guardas, identidade e relatório ficam idênticos | §Q3 detalhado abaixo |
| **Q6 — a nova classe de falha está nomeada?** | **Sim:** transporte, quota (300 req/min — com o alerta de leitura célula-a-célula), permissão, autenticação e inconsistência de leitura. O "como" é Fase 2 | §Falha de rede |
| Precisa de dependência/módulo novo? | **Não.** `google.golang.org/api v0.280.0` já é dependência direta | `backend/go.mod:11` |
| Fórmulas são obstáculo? | **Não.** `ehFormula` só é chamado por `planilha_test.go`; nenhum parser de produção lê fórmula | `planilha.go:39`, grep de chamadores |
| Serial de data do Sheets é compatível? | **Sim.** Ambos contam dias desde 1899-12-30 | Doc oficial + `planilha.go:125` |
| Coluna movida na planilha quebra? | **Não.** `ResolverColunas` casa por texto de cabeçalho, nunca por posição | `planilha.go:54` |
| Isto mexe nos services da API ou no frontend? | **Não.** Confirmado pela dona no pedido | §Escopo |
| Isto vira sync contínuo / daemon / webhook? | **Não.** Confirmado pela dona no pedido | §Escopo |
| Alguma das seis barreiras pode ser removida? | **Não.** Nenhuma. A Barreira 3 pode precisar de âncora nova, o que é diferente de enfraquecer | §Achado central |
| Muda `firestore.rules`, índice, ou `onSnapshot`? | **Não.** O importador não passa pelo SPA e escreve nas coleções que já existem | herdado da spec-mãe |
| É mobile ou desktop? | **Nenhum dos dois** — linha de comando, sem UI | §Regras |

### Q3 detalhado — a superfície de leitura inteira, medida

Toda a dependência do importador em `excelize` cabe em **cinco primitivas de I/O**, e nada mais do
código conhece o formato do arquivo:

| Primitiva | Sítios de chamada | Para quê |
|---|---|---|
| `excelize.OpenFile` | 1 (`planilha.go:14`), usada 3× em `executar.go:289-297` | Abrir o arquivo |
| `GetCellValue(..., RawCellValue: true)` | 1 (`planilha.go:28`, via `celulaCrua`), **~30 sítios de chamada** nos parsers | Ler o valor cru de uma célula. **É esta que vira chamada de API** |
| `GetRows(aba)` | 7 (`planilha.go:55`, `atendimento.go:87,261`, `membros.go:151,212,327`, `almoco.go:156`) | Texto da linha de cabeçalho e **contagem de linhas** |
| `GetSheetList()` | 1 (`almoco.go:114`) | Descobrir as abas do Almoço — uma por evento |
| `GetCellFormula` | 1 (`planilha.go:40`, via `ehFormula`) — **chamada só por teste** | Nada, no caminho de produção |

Mais três helpers **puros, sem I/O**, que não mudam: `ColumnNumberToName`, `ColumnNameToNumber`,
`ExcelDateToTime`.

**Conclusão:** a fronteira da substituição é exatamente `planilha.go`. Se a Fase 2 introduzir uma
abstração de fonte por trás de `celulaCrua` / `GetRows` / `GetSheetList`, **nenhum parser precisa
mudar** — `almoco.go`, `atendimento.go` e `membros.go` só falam com essas três. É a melhor notícia
desta análise, e é o que torna a feature viável sem tocar na lógica que a spec-mãe levou quatro
fases para acertar.

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica — a dona (`gestao: admin`), operadora
      única do importador; a dor é o atrito do ciclo exportar → corrigir → re-exportar
- [x] Fronteiras de escopo explícitas — só `cmd/importar`/`internal/importacao`; services, frontend,
      sync contínuo, endpoint e reconciliação explicitamente fora
- [ ] **Todas as ambiguidades resolvidas — NÃO.** 5 questões abertas (Q1, Q4, Q5, Q7, Q8),
      todas com recomendação e razão. **Gate: a Fase 2 não começa sem as respostas.** Q2, Q3 e Q6
      foram fechadas com evidência do repositório e da documentação oficial
- [x] Comportamento declarativo, não prescritivo — nenhum tipo, pacote, biblioteca ou arquivo novo
      prescrito; as duas exigências duras (buscar antes da janela de escrita; snapshot em bloco em
      vez de HTTP por célula) são requisitos de comportamento, não desenho
- [x] Edge cases identificados — 13, dos quais **3 são achados novos** do modo vivo (aba nova
      carimbada com `anoCarga2026`; edição durante a leitura; quota estourada por leitura
      célula-a-célula)
- [x] Não-objetivos previnem scope creep — escopo confirmado pela dona e repetido literalmente
- [x] Decisão mobile vs desktop registrada — não se aplica, linha de comando
- [ ] `Delta.md` — **adiado de propósito.** O delta depende inteiramente de Q7 (se o `.xlsx`
      sobrevive, é `ADICIONADO`; se não, é `MODIFICADO` + `REMOVIDO`). Escrevê-lo agora seria
      especulação. Ver `Delta.md` nesta pasta, que registra o que já é certo e o que está
      condicionado

---

## Cross-references

- `specs/archive/2026-09-05-importacao-dados-reais-2026/Analyst.md` — a spec-mãe: §Riscos de privacidade (os 10
  vetores que esta mudança rearranja), §Reversão de escopo (o argumento "duas cópias divergem",
  que §Q7 tem de enfrentar)
- `specs/archive/2026-09-05-importacao-dados-reais-2026/Architect.md` — §D2 (leitura de célula crua), §D3 (as seis
  barreiras), §D7 (hash como impressão digital), §D8 (redação), §R6 (interrupção em produção)
- `.claude/procedures/IMPORTACAO_DADOS_REAIS.md` — §3 (nomes exatos de arquivo, que §Q5 substitui),
  §4 (_"não existe custo em rodar de novo"_, que a quota relativiza), §6 (o aviso de "dado sai da
  máquina", que passa a estar no lugar errado), §7.2 (credencial fora do repositório — o precedente
  de §Q1), §7.6 (a tabela das seis barreiras)
- `backend/internal/importacao/planilha.go` — a fronteira exata da substituição (§Q3)
- `backend/internal/importacao/conferencia.go:37,53,176` — `HashArquivo` e a revalidação da
  Barreira 3 (§Achado central)
- `backend/internal/importacao/executar.go:128` — `idDeterministicoImportacao`, AD-048
- `backend/internal/importacao/almoco.go:113,135` — `GetSheetList` + `anoCarga2026`, a origem do
  edge case de aba nova
- `specs/STATE.md` AD-064 (validação por conteúdo, 2026-09-24) e AD-071 (só a primeira aba,
  2026-09-27) — as duas mudanças de requisito do Almoço depois da Fase 5
- `backend/internal/carga/producao.go:37,120,192` — `EVINHA_CREDENCIAL_PRODUCAO`,
  `option.WithCredentialsFile`, Barreira 2 sem fallback para ADC (o precedente e a restrição de §Q1)
- `backend/go.mod:11` — `google.golang.org/api` já é dependência direta
- `specs/STATE.md` — AD-011 (vars de emulador), AD-048 (id determinístico), AD-053 (capacidade/ano
  hardcoded), L-015 (invariante declarado sem mecanismo é dívida invisível)
- Documentação oficial consultada (2026-09-12): [Sheets API — usage
  limits](https://developers.google.com/workspace/sheets/api/limits) (300 leituras/min por
  projeto) · [DateTimeRenderOption](https://developers.google.com/sheets/api/reference/rest/v4/DateTimeRenderOption)
  (serial conta dias desde 1899-12-30) · [Drive API v3 —
  files](https://developers.google.com/workspace/drive/api/reference/rest/v3/files) e
  [revisions](https://developers.google.com/workspace/drive/api/reference/rest/v3/revisions)
  (`md5Checksum` só para conteúdo binário; revisões de Sheets expõem `id` e `modifiedTime`)
