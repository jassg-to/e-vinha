# Delta: Importador com fonte Google Sheets

> Delta de especificação — o que muda em relação ao sistema atual.
> Brownfield: altera o comportamento do importador já implementado
> (`specs/archive/2026-09-05-importacao-dados-reais-2026/`, Fases 1-5 completas).
>
> ✅ **Delta FECHADO na Fase 2 (2026-09-12).** A Fase 1 deixou este documento parcial de propósito,
> porque a forma final dependia de **Q7** (o `.xlsx` sobrevive ou não). A dona respondeu:
> **migração TOTAL — o `.xlsx` é substituído por completo** (AD-058 proposto, `Architect.md`
> §Decisões da dona). Todos os `[condicionado a Qn]` abaixo estão resolvidos; onde a resposta mudou
> o que a Fase 1 antecipava, a mudança está marcada **[resolvido Q7]**.

> ⚠️ **Mudança de requisito 2026-09-27 (AD-071)** — ver §Mudança 2026-09-27 no fim deste
> documento. Altera, para o Almoço, a "Recusa de aba inesperada" abaixo e o que AD-064 tinha posto no
> lugar dela.

## ADICIONADO

- **Segunda origem — na verdade, origem ÚNICA — de dado bruto para `cmd/importar`**: leitura de
  células direto da planilha viva no Google Sheets. Mesmo fluxo pontual de linha de comando, mesma
  operadora, mesma invocação manual (Q4 confirmada: nada de daemon, webhook, polling ou cron).
- **Pacote genérico `backend/internal/googlesheets`** — cliente read-only, busca em bloco, snapshot
  em memória, hash canônico e construtor de fixture. **[resolvido Q7 / decisão da dona 4a]** Não é
  detalhe interno do importador: é peça reutilizável do projeto, porque módulos futuros terão suas
  próprias planilhas. AD-059 proposto.
- **Interface `importacao.Planilha`, de três métodos** (`Abas`, `Celula`, `Linhas`) — a fronteira
  exata da substituição, no lugar de `*excelize.File` nas assinaturas dos parsers.
- **Modelo de autenticação de leitura**: service account dedicada em **projeto GCP novo** (Q1),
  apontada por **`EVINHA_CREDENCIAL_GOOGLE_SHEETS`**, com escopo `spreadsheets.readonly`
  **explícito**, credencial fora do repositório — e a restrição dura de que **não** pode ser a
  credencial de `EVINHA_CREDENCIAL_PRODUCAO`, agora com **mecanismo**: o importador recusa se as
  duas variáveis apontarem para o mesmo arquivo (L-015).
- **Mecanismo de identificação da fonte** (Q5): `dados-reais/fontes.json`, uma chave por nome lógico
  (`almoco`/`atendimento`/`membros`), com o **link** da planilha colado inteiro; o Sheet ID é
  extraído dele. Flag `--fontes` sobrescreve o caminho. Os nomes lógicos sobrevivem; o que muda é
  para que eles resolvem.
- **Nova classe de falha nomeada e tratada**: transporte, quota (429), permissão (403), autenticação
  (401), fonte inexistente (404) e aba inexistente. Toda falha aborta **antes** de qualquer escrita,
  em pt-BR, nomeando fonte e classe.
- **Regra de privacidade com mecanismo para resposta de API**: erro da Sheets API nunca é envolvido
  com `%w`/`%v` na saída — `googleapi.Error.Error()` imprime o corpo cru da resposta. Só `.Code`
  atravessa, mapeado para um conjunto fechado de mensagens.
- **Exigência de busca em bloco**: 6 requisições por invocação (3 de metadado + 3 de `batchGet`),
  contra uma quota de 300 leituras/min. Requisição HTTP por célula é proibida.
- **Recusa de aba inesperada**, em todas as três fontes: conjunto de abas declarado, comparação
  exata, recusa nomeando aba e fonte nos dois sentidos (aba a mais **e** aba a menos). A lista do
  Almoço é **constante de compilação**, como o ano e a capacidade (AD-053).
  ⚠️ **Almoço: superado** — primeiro por AD-064 (validação por conteúdo, 2026-09-24), depois por
  AD-071 (só a primeira aba, 2026-09-27). Atendimento e Membros continuam exatamente assim.
- **[resolvido Q7/Q8] Âncora de conteúdo substituta do `sha256` de arquivo**: o `sha256` **do
  snapshot lido**, canônico e prefixado por comprimento. A Fase 1 deixou isto condicionado; Q7=(c)
  o tornou obrigatório, e ele existe.

## MODIFICADO

- **Ordem de execução — leitura antes da janela de escrita, e agora antes do próprio destino.**
  *Antes:* `travarAlvoECriarDoc` cria o doc `em-andamento` e **depois** `AbrirPlanilha` lê os três
  arquivos.
  *Depois:* toda a busca acontece antes de **abrir o client do destino** — mais forte do que a Fase 1
  pedia, porque a Barreira 3 agora precisa dos hashes do snapshot antes de `AbrirProducao`.
  `Executar` deixa de fazer I/O de planilha e passa a receber `FontesLidas` em memória.

- **[resolvido Q7] Barreira 3 (conferência revalidada) e id determinístico (AD-048).**
  *Antes:* ambos ancorados no `sha256` dos arquivos em disco.
  *Depois:* ambos ancorados no `sha256` do **snapshot lido**. A **lógica de decisão não muda** —
  `carga.AbrirProducao` compara os mesmos mapas, com a mesma janela de 60 minutos; só a origem dos
  hashes muda. A Fase 1 previa que isto poderia exigir enfraquecer a Barreira 3: **não exigiu.**
  O que **não** é reconstruído (atomicidade entre as três fontes; artefato imutável arquivável;
  caminho offline) está nomeado como risco aceito em AD-058 — não maquiado.

- **`--simular` deixa de ser offline.**
  *Antes:* 100% offline depois que o `.xlsx` estava na pasta.
  *Depois:* dado pessoal real atravessa a rede em **toda** execução, inclusive o ensaio contra o
  emulador. O aviso do runbook §6 sobe para o topo do documento.

- **Custo de re-executar o ensaio.**
  *Antes:* runbook §4 — _"Não existe custo em rodar de novo."_
  *Depois:* há custo de quota e rede, e ele é irrelevante nesta ordem de grandeza (6 requisições
  contra 300/min). Em troca, **some o passo de re-exportar**: cada rodada lê a planilha de agora.

- **Runbook §2 e §3 — pré-requisitos e preparação.**
  *Antes:* os três `.xlsx` com nomes exatos em `dados-reais/`.
  *Depois:* credencial de leitura configurada, planilhas compartilhadas com a service account, e
  `dados-reais/fontes.json` com os três links. `dados-reais/` continua necessária — é onde
  `relatorios/` mora.

- **[resolvido Q5] Flags `--raiz` e `--dados`.** **Continuam existindo**, com o sentido encolhido:
  localizam `relatorios/`, `conferencia-<ts>.json` e o default de `fontes.json`, e deixam de
  localizar dado bruto. Flag nova `--fontes`.

- **Campo `arquivos` em `importacoes/{id}`** → **`fontes`**, com `hash`, `planilhaId` e `lidoEm` por
  fonte. Chaves do mapa perdem o `.xlsx` (`almoco.xlsx` → `almoco`), aqui e em `conferencia-<ts>.json`.

- **Superfície de risco de privacidade da spec-mãe.**
  *Antes:* vetores 1-3 = arquivo de dado pessoal no disco, mitigados por `.gitignore` em duas camadas
  + gate de commit.
  *Depois:* esses vetores **somem do fluxo principal** (o importador nunca escreve planilha em
  disco), e entra um vetor novo de classe diferente — credencial de acesso a dado **vivo**. Vetor 8
  (transcrição/log) **piora** e passa a ter mitigação por mecanismo, não por disciplina.

- **`.gitignore`** ganha uma camada 3, nomeada e justificada, para `fontes.json` — a camada 2
  (extensões de planilha) não alcança `.json`.

## REMOVIDO

**[resolvido Q7 — a Fase 1 deixava isto condicionado; a resposta foi (c), substituição completa]**

- **O modo `.xlsx`, por inteiro.** Sai a exigência de nomes de arquivo exatos em `dados-reais/`
  (runbook §3), sai o uso de `excelize.OpenFile`/`GetCellValue`/`GetRows`/`GetSheetList`/
  `GetCellFormula` do caminho de produção, e **sai o caminho offline** — sem rede, não há carga.
- **Funções:** `AbrirPlanilha`, `ehFormula` (já era código morto em produção), `HashArquivo`,
  `HashesDosTresArquivos`.

**NÃO removido, ao contrário do que "migração total" poderia sugerir:**

- **`excelize` continua no `go.mod`** — por três funções **puras, sem I/O**: `ExcelDateToTime` (a
  época do serial do Sheets é a mesma), `ColumnNumberToName` e `ColumnNameToNumber`. Remover o
  módulo seria trocar código testado por código novo sem ganho.

**Nunca removido, em nenhuma hipótese** — registrado aqui para barrar a tentação:

- `.gitignore` em duas camadas (`/dados-reais/`, `*.xlsx`, `*.csv`) e o gate de commit
  `scripts/no-planilhas.mjs`. Continuam cobrindo download acidental, mesmo que o fluxo principal
  deixe de produzir `.xlsx`. Removê-los seria trocar proteção testada por confiança num fluxo novo —
  exatamente o que L-015 proíbe.
- Qualquer uma das **seis barreiras** de produção. Trocar a fonte de **leitura** não afeta, não
  afrouxa e não dispensa nenhuma barreira de **escrita** (`Architect.md` §D11).
- A disciplina "coordenada, nunca conteúdo", agora estendida a respostas cruas de API.
- Fixtures de teste construídas à mão, nunca derivadas do dado real — inclusive de resposta de API.

## Mudança 2026-09-27 — Almoço: só a primeira aba (AD-071)

Delta **em relação ao que está implementado hoje** (AD-064, commit posterior a `2d31118`), não em
relação ao `.xlsx`. Só o Almoço; Atendimento e Membros não mudam.

### ADICIONADO

- **Erro fatal quando a primeira aba falha na validação de conteúdo** — A1 sem data serial, A1 com
  data de outro ano, ou T4 diferente de "Notas". Três mensagens distintas, em pt-BR, nomeando fonte,
  aba e célula; nunca o valor da célula. Aborta antes de qualquer escrita, inclusive em `--simular`.
- **Erro fatal quando a planilha do Almoço não tem nenhuma aba visível.**
- **`googlesheets.Cliente.ListarAbasVisiveis`** — lista só as abas não ocultas (mesma requisição de
  metadado, pedindo também `hidden`). Usado só pelo Almoço; `ListarAbas` não muda.

### MODIFICADO

- **Quais abas do Almoço são lidas.**
  *Antes (AD-064):* toda aba devolvida por `ListarAbas` é baixada e avaliada; cada uma que passa em
  A1/T4 vira um evento.
  *Depois:* **só a primeira aba visível** (a primeira não oculta na ordem da planilha) é baixada e
  avaliada. Abas ocultas são ignoradas (QA1).
  Resultado: **exatamente um** evento do Almoço por carga.
- **Falha de validação.**
  *Antes (AD-064):* aba que falha é pulada e vira `Ocorrencia` em `Relatorio.Recusas`; a carga segue.
  *Depois:* falha na primeira aba é **erro fatal**; não há outra aba a tentar.
- **Hash do Almoço (§D8 / Barreira 3).**
  *Antes (AD-064):* cobre todas as abas, na ordem de `ListarAbas` — mexer em qualquer aba, inclusive
  cópia de impressão, invalida a conferência.
  *Depois:* cobre só a primeira aba — mexer em outra aba não invalida a conferência. Reordenar as
  abas de forma que outra vire a primeira **muda** o hash (outra aba passa a ser lida).
- **Contagem `eventos` no relatório** — deixa de variar com o número de abas: é sempre 1 numa carga
  bem-sucedida.
- **Recarga do Almoço** *(acrescentado na Fase 3, R1-B3)*. Desde AD-066 toda carga reseta o módulo
  (`eventos`/`reservas`/`produtos`) e reescreve.
  *Antes (AD-064):* a recarga reescrevia todos os eventos que a planilha tivesse.
  *Depois:* a recarga deixa **um** evento no destino. Os eventos que a carga anterior tinha trazido
  somem, mesmo que continuem na planilha.

### REMOVIDO

- **Iteração sobre todas as abas do Almoço** e o "pular e reportar" de AD-064.
- **Os três motivos de `Ocorrencia` de aba pulada** (`MotivoAbaAlmocoSemData`,
  `MotivoAbaAlmocoDataForaDoAno`, `MotivoAbaAlmocoSemMarcadorNotas`) — a distinção entre eles
  sobrevive, mas como mensagem de erro fatal, não como motivo de recusa no relatório.
- **Checagem de "duas abas aceitas a menos de 15 dias"** — sem par a comparar.
- **Checagem de "zero abas aceitas"** — subsumida pelo erro da primeira aba.

### Mantido, explicitamente

- A1 só aceita **serial** de data, do ano da carga (`anoCarga2026`) — o texto legado continua fora.
- T4 == "Notas", comparação exata após `TrimSpace`, sensível a maiúsculas.
- Validação **antes** de ler qualquer linha de dado da aba.
- `GuardaDeAbas` (§D5) continua **fora** do Almoço — não volta a lista fixa de nomes.
