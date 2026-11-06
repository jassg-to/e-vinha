# Tasks: Importador com fonte Google Sheets

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo (ou um par indissociável), uma mudança, seus testes.
> Rationale, trade-offs e alternativas recusadas: `Architect.md`. Dependências e locks: §Dependências
> entre passos e §Paralelização daquele documento.
>
> **Nenhum passo inventa dado.** Nomes de aba, links de planilha e conteúdo de célula são dado real:
> vêm da planilha ou da dona, nunca de suposição (§Riscos V1-V6).

### Camada: Firestore (rules / indexes)

_Nada a fazer._ Sem coleção, índice ou rule nova (`Architect.md` §Modelo de dados). A única mudança
de schema é o campo `fontes` em `importacoes/{id}`, que acontece no Passo 12.

### Camada: pacote novo `internal/googlesheets`

- [x] **Passo 1** — `backend/internal/googlesheets/valor.go`: conversão `interface{}` → string crua
      (§D3) e par eixo A1 ↔ índice de matriz. Testes G2, G3, G4.
      **Done quando:** `float64(46047)`→`"46047"`, `float64(12.5)`→`"12.5"`, `bool(true)`→`"TRUE"`,
      `nil`→`""`; número grande sai em decimal, nunca científico; `AB14`→(13,27).
      ⚠️ `strconv.FormatFloat(v, 'f', -1, 64)` — `%v`/`%g`/`Sprintf` são proibidos aqui.
- [x] **Passo 2** — `backend/internal/googlesheets/credencial.go`: `EmailDaCredencial` (só
      `client_email`) e `ExtrairID` (§D6). Testes G1, G9.
      **Done quando:** URL com `#gid`/`?usp`, URL simples e ID nu extraem; link de Docs e string
      vazia recusam; `private_key` nunca é devolvida nem logada.
- [x] **Passo 3** — `backend/internal/googlesheets/erros.go`: `googleapi.Error` → erro de conjunto
      fechado em pt-BR (§D10). Teste G10.
      **Done quando:** 401/403/404/429/400-range produzem a mensagem da classe certa **e** um
      sentinela plantado em `.Body` não aparece em lugar nenhum da saída.
- [x] **Passo 4** — `backend/internal/googlesheets/snapshot.go`: `Snapshot`, `Abas`/`Celula`/`Linhas`/
      `LidoEm`, `DeMatriz`, `Hash` (§D2, §D8). Testes G5, G6, G8.
      ⚠️ **`Hash` itera `s.Abas()`** — a ordem em que as faixas foram pedidas, guardada no `Snapshot`.
      **Proibido** iterar o mapa de células direto (ordem de mapa em Go é aleatorizada por execução →
      hash diferente a cada rodada → Barreira 3 recusa **toda** execução real), **proibido** ordenar
      as abas, e **`LidoEm` NÃO entra no hash** (§D8). `DeMatriz` preserva a ordem do slice recebido.
      **Done quando:** célula vazia/fora da área → `""` sem erro; aba inexistente → erro nomeando a
      aba; `Linhas` preserva comprimentos diferentes; hash é determinístico **em N repetições no mesmo
      processo**, muda com 1 célula, **não colide** entre `["ab","c"]` e `["a","bc"]`, é **igual** para
      dois snapshots de mesmo conteúdo e `LidoEm` diferentes, e não muda se as abas forem reordenadas
      na planilha de origem.
- [x] **Passo 5** — `backend/internal/googlesheets/cliente.go`: `NovoCliente`, `ListarAbas`, `Baixar`,
      `Faixa`, `citarFaixa` (§D2, §D4). Teste G7.
      ⚠️ **`option.WithScopes(sheets.SpreadsheetsReadonlyScope)` é obrigatório** — sem ele o token
      nasce com escopo de escrita (§D7). **Done quando:** `batchGet` pede `UNFORMATTED_VALUE` +
      `SERIAL_NUMBER` + `ROWS`; uma requisição por planilha; `'Payment  History'` cita correto.
      ⚠️ O `Snapshot` casa faixa↔resposta **por índice** — legítimo, porque a resposta vem na ordem
      das faixas pedidas (confirmado no módulo pinado, `sheets-gen.go:1564-1566`). Ainda assim,
      afirmar `len(ValueRanges) == len(faixas)` e falhar ruidosamente se não bater: uma linha, e
      transforma suposição correta em suposição checada. A ordem das faixas vira a ordem de
      `Abas()`, que é a ordem do `Hash` (§D8) — não reordenar ao montar.

### Camada: interface e parsers (`internal/importacao`)

- [x] **Passo 6** — `planilha.go`: declara `Planilha` (**2 métodos** — `Celula` e `Linhas`, §D1;
      **sem `Abas()`**, que ficou sem chamador de produção depois de §D5); `celulaCrua` e
      `ResolverColunas` passam a recebê-la; **remove** `AbrirPlanilha` e `ehFormula`; comentário
      registrando por que `excelize` fica no `go.mod`.
      ⚠️ Atualizar também os **comentários** de `celulaCrua` (`:21-26`) e de `normalizarData`
      (`:107-112`): os dois descrevem `RawCellValue`/`excelize.GetCellType`, que deixam de existir —
      passam a descrever `UNFORMATTED_VALUE` (§D3). O arquivo não pode documentar mecanismo que saiu.
      **Done quando:** o pacote **não compila ainda** (parsers pendentes) mas `planilha.go` não cita
      `excelize.File` em nenhuma assinatura.
- [x] **Passo 7** — `almoco.go`: assinaturas → `Planilha`; `ParseAlmoco(p, arquivo, abas []string)`
      itera a lista recebida em vez de `GetSheetList()`; declara `abasLidasAlmoco2026`.
      ✅ **V1 resolvida na Fase 3** — os cinco nomes vieram da planilha viva e estão em §D5:
      `{"Maio", "Abril", "Março", "Fevereiro", "Janeiro"}`. Não nasce mais com `TODO`.
      ⚠️ **Copiar, não redigitar** (§D5): `Março` tem duas formas Unicode idênticas na tela (NFC/NFD)
      e a guarda compara byte a byte. Colar de §D5 ou da saída de `ListarAbas`.
      ⚠️ A **ordem** do slice é a ordem das faixas e a ordem do `Hash` (§D8) — não reordenar.
- [x] **Passo 8** — `atendimento.go`: assinaturas → `Planilha`. _(paralelo a 7 e 9)_
- [x] **Passo 9** — `membros.go`: assinaturas → `Planilha`. _(paralelo a 7 e 8)_
      ⚠️ **`heuristicaDataAmbigua`/`hojeToronto` (AD-054) não fazem parte desta troca.** É mecânica de
      tipo, não limpeza de lógica — decisão da dona (2026-09-12, `Architect.md` "Decisão mantida") foi
      manter a heurística ativa mesmo com a coluna "Data do pagamento" já 100% tipo `Date` na planilha
      viva. Não remover, simplificar nem tocar no comportamento; só a assinatura ao redor muda.
- [x] **Passo 10** — fixtures de teste → `googlesheets.DeMatriz` em `planilha_test.go`,
      `almoco_test.go`, `atendimento_test.go`, `membros_test.go`; remove o teste de `ehFormula`.
      **Done quando:** `go test ./internal/importacao/...` passa **sem nenhuma expectativa de parsing
      alterada** (I1). Expectativa que precisou mudar = regressão, não migração — parar e investigar.
- [x] **Passo 10b** — ⚠️ **`redacao_test.go` — faltava na Fase 2 (R1-B2), e é o teste mais sensível
      do pacote.** Monta **três** `excelize.NewFile` (linhas 40, 69, 116) e chama os três parsers:
      **não compila** depois do Passo 6, então não dá para adiar. Fixtures → `DeMatriz`, mantendo as
      sentinelas exatamente como estão; depois estender às mensagens novas (I8): fonte, rede,
      credencial e guarda de abas.
      ⚠️ **Nenhuma asserção é afrouxada.** O próprio arquivo diz: _"este teste NÃO PODE SER
      AFROUXADO: se falhar, o vazamento é real"_. Sentinela que aparece na saída é **vazamento**, não
      expectativa desatualizada — parar e consertar o código, nunca o teste (R11).
      **Done quando:** zero sentinelas no relatório, em `err.Error()` e no payload equivalente ao doc
      de `importacoes`, com as mensagens novas incluídas.

### Camada: aquisição e orquestração

- [x] **Passo 11** — `fontes.go` (novo): `lerFontes` (§D6), guarda de abas (§D5), guarda de credencial
      compartilhada (§D7), montagem de `FontesLidas` (três `FonteLida`: snapshot + `planilhaId` +
      `hash` + `lidoEm`, §D9) e o método `Hashes()`. Testes I2, I3, I6.
      ⚠️ Na recusa da guarda de abas, quando os conjuntos divergem **só em normalização Unicode**,
      imprimir também `%+q` — senão a mensagem mostra dois nomes idênticos na tela (§D5, R10).
      **Done quando:** arquivo ausente/JSON inválido/chave faltando/chave desconhecida/valor não-link
      recusam **nomeando a chave e sem ecoar valor**; aba a mais e aba a menos recusam nomeando aba e
      fonte; duas credenciais no mesmo arquivo recusam.
- [x] **Passo 12** — `executar.go`: `FontesLidas`/`FonteLida`; remove I/O de planilha e
      `HashesDosTresArquivos`; `idDeterministicoImportacao` com as chaves novas (`fontes.Hashes()`);
      doc `fontes` com `hash`/`planilhaId`/`lidoEm` por fonte.
      ⚠️ **O rótulo `arquivo` passado aos parsers acompanha as chaves (R2-F4):** `:302,313,319,324`
      passam a `"almoco"`/`"atendimento"`/`"membros"`, sem `.xlsx`. Ele vira `Coordenada.Arquivo` e é
      o que a operadora lê em cada recusa — apontar para um arquivo que não existe mais a manda
      procurar o que não há. Expectativa de teste que só troca o **rótulo da fonte** é esta
      renomeação, **não** regressão de parsing (a regra de I1 continua valendo para contagem, recusa
      e valor).
      ⚠️ **Remover `Raiz` e `Dados` de `OpcoesExecucao`** (§Contrato de CLI, R1-N2): o único uso era
      `resolverContraRaiz(opts.Raiz, opts.Dados)` (`:236`) para montar os três caminhos `.xlsx`.
      `cmd/importar` já tem o seu `resolverContraRaizCLI`. `resolverContraRaiz` e o teste dela ficam.
      Teste I4. **Done quando:** `Executar` não referencia `excelize`, caminho de arquivo nem rede.
      _(O fim-a-fim com `DeMatriz` em `--simular` é o Passo 16 — exige emulador, ver ali.)_
- [x] **Passo 13** — `conferencia.go`: remove `HashArquivo`/`HashesDosTresArquivos`;
      `MontarOpcoesProducao` passa a receber hashes de snapshot. Teste I5.
      ⚠️ **`conferencia_test.go` faz parte deste passo (R2-F1) — nenhum passo da Fase 2 o nomeava, e
      ele não compila sem isto.** Usa `HashArquivo` (`:27,31,35`), `HashesDosTresArquivos` (`:134`) e
      `MontarOpcoesProducao(caminho, caminhosAtuais, …)` (`:160`).
      ⚠️ **Não deletar e seguir.** `TestMontarOpcoesProducao_RecalculaHashesDosArquivosDeAgora`
      (`:121-176`) é o **único** teste da propriedade "a Barreira 3 usa os hashes de AGORA, não os
      gravados na conferência". Ela não desaparece com os arquivos — muda de lugar. Escrever **I5b**
      no mesmo passo: snapshot → `FontesLidas.Hashes()` → `MontarOpcoesProducao`; mudar uma célula do
      snapshot; afirmar que `HashesAtuais` mudou. **I5 não cobre isso** ("não toca disco" ≠ "captura o
      estado atual"). Passo não está pronto com a cobertura líquida negativa (R12).
- [x] **Passo 14** — ⚠️ **`backend/internal/carga/producao.go` — PASSO ISOLADO, REVISÃO DE PRODUÇÃO.**
      Só `HashesArquivos` → `HashesFontes` e o texto de 2 mensagens que dizem "quatro arquivos"/"o
      CSV" (§D11). **Zero mudança de lógica.** Ajustar `producao_test.go` (C1).
      ⚠️ A mensagem de hash divergente **não pode mais afirmar que alguém editou a planilha** (§D11,
      R1-W3): com hash de snapshot, recompilar o importador entre a conferência e a execução também
      muda o hash. Texto factual — _"o conteúdo lido de ao menos uma das três fontes está diferente do
      que foi conferido"_ — mais os dois consertos plausíveis.
      ⚠️ **São três pontos de texto, não dois (R2-F5):** **uma** mensagem (`:178-182`, que diz "quatro
      arquivos" *e* "o CSV" na mesma frase) e **dois comentários de doc** — `HashesArquivos` (`:54`,
      "3 planilhas") e `HashesAtuais` (`:74`, "quatro arquivos"), que hoje se contradizem a cinco
      linhas de distância. Comentário que mente sobre produção é a mesma dívida que mensagem que mente.
      **Done quando:** o diff cabe numa tela e nenhuma condição mudou.
- [x] **Passo 15** — `cmd/importar/main.go`: flag `--fontes`; ordem nova (§D9: **pré-checagens locais**
      → fontes → cliente → guarda de abas → baixar → hashes → destino → `Executar`); credencial de
      leitura; erros de §D10 para stderr com exit code 1.
      ⚠️ **O passo 0 de §D9 não é opcional (R1-W1).** Antes de qualquer leitura de planilha: guarda de
      credencial compartilhada; se `--producao`, `FIRESTORE_EMULATOR_HOST` ausente, credencial de
      produção legível **e `--guardas-de-data` coletiva recusada** (R2-F2 — vale incondicionalmente em
      `--producao`, nos dois caminhos: `AbrirProducao:140-145` e `AbrirProducaoParaSimular:256-261`);
      se `--nuvem`, a frase de confirmação **já digitada**; se `--producao` sem `--simular`,
      `--conferido` e `--backup` presentes.
      ⚠️ **Regra de completude:** toda recusa incondicional de `--producao` que não dependa de ler
      planilha tem de estar no passo 0. Pré-checagem pela metade é pior que nenhuma — parece resolvido
      e não está. Hoje `main.go:139` e `:102-104` fazem isso
      antes de ler qualquer arquivo — sem o passo 0 a migração **regride** isso e passa a baixar três
      planilhas de dado pessoal real antes de falhar na Barreira 1. Pré-checagem **não substitui**
      barreira: as Barreiras 1-3 seguem intactas dentro de `carga/producao.go`, e o passo 0 só pode
      recusar antes, nunca autorizar.
      **Done quando:** nenhuma leitura de planilha acontece depois de `carga.Abrir`/`AbrirProducao`,
      **nem antes de uma pré-checagem local falhar**.
- [x] **Passo 16** — `importacao_integration_test.go`: monta `FontesLidas` de `DeMatriz` (migra os 3
      `excelize.NewFile`, linhas 66/91/147). **É aqui que mora I7** — `Executar` com `Simular: true`
      chama `verificarAlvo` → `sondaFirestore`, que é I/O real de Firestore, então o teste **exige
      emulador** e não pode morar em arquivo de unitários (`testing.md` §1/§3, anti-padrão
      `emulator-skip-everywhere` — R1-B3). Cliente sempre via `testsupport.NewClient(t)`.
      **Done quando:** o teste de integração passa contra o emulador, **sem nenhuma rede de planilha**.

### Camada: config, proteção e docs

- [x] **Passo 17** — `.gitignore`: camada 3 nomeada e justificada para `fontes.json` (§D6),
      **imediatamente depois da camada 2**, para as três camadas se lerem juntas (não no fim do
      arquivo, entre regras de editor e de OS).
      ⚠️ Corrigir também o **cabeçalho** do arquivo, que afirma _"As duas camadas abaixo são a única
      proteção que existe hoje"_ (R2-F9) — passam a ser três, e o gate `no-planilhas.mjs` já era uma
      quarta. Um cabeçalho que subconta as próprias defesas envelhece mal exatamente onde não pode.
      ⚠️ **Nenhuma regra de negação (`!`) dentro de `/dados-reais/`** — o próprio arquivo proíbe.
- [x] **Passo 18** — `backend/.env.example`: **bloco só de comentário**, sem nenhuma linha `VAR=`,
      nomeando **as duas** credenciais (`EVINHA_CREDENCIAL_PRODUCAO` e
      `EVINHA_CREDENCIAL_GOOGLE_SHEETS`) e dizendo que nenhuma das duas mora ali, porque
      `cmd/importar` **não carrega `.env`** (§Contrato de CLI, R1-W5). Texto pronto no Architect.
      ⚠️ **Nada em `internal/config`** (`config.Load()` é fail-fast e governa o *servidor*) e
      **nenhuma variable/secret nova nos GitHub Environments** — o importador roda na máquina da
      operadora, nunca no deploy.
- [x] **Passo 19** — `.claude/procedures/IMPORTACAO_DADOS_REAIS.md`: todas as linhas da tabela
      §Runbook do `Architect.md` — aviso de "dado sai da máquina" sobe para o topo; §2 e §3
      reescritas; §4 requalificada; nova seção de falhas de leitura; §10 e §11 estendidas; a linha de
      disciplina sobre não editar durante a execução.
- [x] **Passo 19b** — `justfile`: só o **comentário** de `:104-109` (R2-F11). Ele justifica `--raiz`
      dizendo que sem ele _"a ferramenta procuraria as planilhas em `backend/dados-reais/`"_ — agora
      são `fontes.json` e os relatórios. ⚠️ **A recipe `importar` não muda nem uma letra**; `just`
      herda o ambiente (o `export` do topo é só das duas vars de emulador), então
      `EVINHA_CREDENCIAL_GOOGLE_SHEETS` exportada no shell atravessa sem mais nada.
- [x] **Passo 20** — `specs/STATE.md`: transcrever AD-058 e AD-059 (texto pronto em §ADs propostos).

### Camada: verificação contra a planilha real (não automatizável)

- [x] **Passo 21** — ✅ **V1/V3/V4 já resolvidas na Fase 3** (verificação ao vivo, 2026-09-12):
      `Payment  History` tem mesmo **dois espaços**, `Form Responses 1` e `Master member list`
      existem com esses nomes, e as 5 abas do Almoço são `Maio`/`Abril`/`Março`/`Fevereiro`/`Janeiro`.
      O que **resta** deste passo: rodar a guarda de abas contra as três planilhas (é a primeira coisa
      que `--simular` faz) e conferir que ela **passa em silêncio**. Se recusar, suspeitar de
      normalização Unicode antes de suspeitar da planilha (§D5, R10).
- [x] **Passo 22** — V5/V6: as três planilhas compartilhadas **como leitor** com o `client_email` da
      SA; confirmar que a credencial **não consegue** escrever.
- [x] **Passo 23** — V2: rodar `just importar --simular` e conferir as contagens contra os números do
      runbook §5 — em especial **a contagem de passes**.
      ✅ **A dúvida de tipo já foi resolvida (2026-09-12, `Architect.md` §D3 "Armadilha nomeada").** O
      marcador de `Passe 2026` é checkbox com valor customizado numérico (`1`/ausente), não o par
      booleano `TRUE`/`FALSE` — `atendimento.go:324` (`== "1"`) já casa sem mudança de código; R1 deixa
      de ser risco em aberto. **Fechado em 2026-09-23:** a conferência de contagem rodou na carga real
      no emulador (`relatorios/importacao-2026-09-23T18-49-36.md`: agendamentos 185, eventos 6, membros
      54, passes 1190, pessoas 528, produtos 11, renovações 35, reservas 292, 52 recusas); a coluna
      TOTAL da matriz continua excluída (sem dia no cabeçalho). Os números atuais (passes 1236) estão
      no `status.json` do `import-modular-por-fonte` arquivado.

### Gate final

- [x] **Passo 24** — `just be` (vet + test) limpo; `grep` confirma que `excelize.OpenFile`,
      `GetCellValue`, `GetRows`, `GetSheetList` e `GetCellFormula` **não aparecem** em código de
      produção; `excelize` **continua** no `go.mod` (só as 3 funções puras). Self-reflection do
      `CLAUDE.md` antes de invocar `sdd-avaliador`.
      ⚠️ Ao grepar, lembrar que `excelize.GetCellType` aparece **dentro de um comentário** em
      `planilha.go` — match de comentário não é uso (e o Passo 6 já deve ter reescrito esse texto).
      ⚠️ Se rodar `go mod tidy`, `excelize` **sai do bloco `// indirect` e vira dependência direta**
      (hoje está marcado indirect, `go.mod:50`, embora seja import direto). Esse diff é **esperado e
      correto** — não revertê-lo. Nenhum gate de CI roda `tidy` (só `go vet` + `go test -p 1`).
      ⚠️ Rodar a suíte **com o emulador de pé** (`just emulators`): os testes de integração I7/Passo 16
      pulam em silêncio sem ele, e é justamente o fim-a-fim da migração que deixaria de ser exercido.

### AD-071 — Almoço: só a primeira aba (2026-09-27, `Architect.md` §D15)

> Mudança de requisito posterior à Fase 5. Só o Almoço; Atendimento e Membros não mudam.
> Dependência: 24a → 24b → 25 → 26 → 27 → 28 → 29 (29 é gate).
>
> Número da AD: nasceu como "AD-065", mas esse número já é da `realtime-painel-admin` (commit
> `069fba6`, citado em `cmd/server/main.go`), e AD-066 a AD-070 são da `import-modular-por-fonte`.
> Renumerada para **AD-071** na Fase 3 (R1-B1). Comentário de código novo cita AD-071.
>
> ✅ **Pré-condição (R1-B3) — CONFIRMADA pela dona em 2026-09-27.** Antes do Passo 24b: a dona confirmou a **versão corrigida** de R13
> (`Architect.md` §Riscos). Toda carga do Almoço reseta o módulo (AD-066), então o destino nunca
> terá mais de um evento importado, e cada recarga apaga o anterior. Sem essa confirmação, parar e
> perguntar. Não implementar.

- [x] **Passo 24a** — `specs/STATE.md` *(Fase 3, R1-B1 + R1-B2)*: o bloco "AD-065: Almoço — importa
      SÓ A PRIMEIRA ABA" (hoje por volta da linha 962, ainda não commitado) (1) passa a se chamar
      **AD-071**, e (2) **sai de dentro do AD-064**. Foi inserido *antes* da linha `**Onde:**` do
      AD-064, então essa linha (`backend/internal/importacao/{coordenada,almoco,fontes,executar,planilha}.go`
      … `§D14 (nova)` … `IMPORTACAO_DADOS_REAIS.md §3`) está pendurada no AD-071. Devolver essa linha
      ao AD-064 e mover o bloco AD-071 para **depois da AD-070**, na ordem numérica. Atualizar o
      cabeçalho "Próxima entrada disponível" (linha 8) de `AD-071` para `AD-072`. O AD-064 ganha, ao
      fim, uma linha: `**Superada em parte por AD-071 (2026-09-27).**`
      **E reescrever o conteúdo da AD-071** *(Fase 3, R2-B1)*: o texto de hoje contradiz o R13
      corrigido. Três trechos:
      - "**Consequência aceita (R13):** … a Barreira 5 impede uma segunda carga que os traga" vira:
        toda carga do Almoço reseta o módulo (AD-066); o destino nunca tem mais de um evento vindo
        do importador; cada recarga apaga o evento da carga anterior.
      - "**Status:** decidido, não implementado (tasks.md Passos 24b-29)" passa a citar
        "Passos 24a-29".
      - Um `**Onde:**` **próprio** (depois que o do AD-064 voltar para lá, o bloco fica sem nenhum):
        `backend/internal/googlesheets/cliente.go` (`ListarAbasVisiveis`);
        `backend/internal/importacao/{fontes,almoco,coordenada,executor_almoco,executar,planilha}.go`;
        testes `cliente_test.go`, `fontes_test.go`, `almoco_test.go`, `executor_almoco_test.go`,
        `redacao_test.go`; `.claude/procedures/IMPORTACAO_DADOS_REAIS.md`;
        `specs/archive/2026-09-27-importador-fonte-google-sheets/Architect.md` §D15.
      Validação: `grep -c "^### AD-065" specs/STATE.md` = 1 (só a do painel admin);
      `grep -n "^### AD-07[01]" specs/STATE.md` mostra 070 antes de 071; o `**Onde:**` logo acima do
      `### AD-065: Painel admin` é o do AD-064 **ou** o da AD-071 (nunca os dois colados).

- [x] **Passo 24b** — `googlesheets/cliente.go`: `ListarAbasVisiveis` (§D15) — `spreadsheets.get`
      com `Fields("sheets.properties(title,hidden)")`, filtra `Properties.Hidden` (e ignora
      `Properties == nil`, como `ListarAbas`). `ListarAbas` **não muda**. Testes em
      `cliente_test.go` com `http.RoundTripper` falso: filtra as ocultas, preserva a ordem, pede os
      dois campos, todas ocultas → vazio, **`hidden` ausente no JSON = visível** (R1-N2). Erro via
      `ClassificarErro`, nunca `%w` do erro cru da API (§D10).

- [x] **Passo 25** — `fontes.go`: renomear `abasPorConteudo` → `soPrimeiraAba` (o nome antigo
      mente). **O mesmo campo** decide as duas coisas, para não haver dois interruptores
      divergentes (R1-W4): em `BuscarFonte`, `esp.soPrimeiraAba` → `cliente.ListarAbasVisiveis`,
      senão `cliente.ListarAbas`; em `planejarBusca`, `soPrimeiraAba` → `[]Faixa{{Aba: visiveis[0]}}`,
      vazio → erro "nenhuma aba visível" (mensagem de §D15). `FonteLida.Abas` do Almoço passa a
      carregar só a primeira aba (com `soPrimeiraAba`, `Abas` vem das faixas e **não** de `encontradas`;
      Atendimento/Membros continuam com `encontradas`). Hoje `BuscarFonte` põe
      `Abas: encontradas` (`fontes.go:331`), o que entregaria todas as abas a `Parsear`. Atualizar
      os comentários de `fontes.go` (`:208-212`, `:229-232`, `:255-264`), `planilha.go:28`,
      `almoco.go:113-121,171-178,274-277` que citam §D14/"itera todas as abas", **e também**
      `executar.go:202-204` (diz que `FonteLida.Abas` são "os nomes vindos de ListarAbas" e não
      cita §D14, então o grep por §D14 não o acha, R2-W4) e os comentários de `fontes_test.go`
      `:227`, `:249`, `:278` que citam `abasPorConteudo` (R2-W2; o gate do Passo 29 exige zero).
      `fontes_test.go`: **reescrever** `TestPlanejarBusca_Almoco_AbasExtrasAceitasSemErro`
      (`:231`, hoje afirma uma `Faixa` por aba) → 3 abas dão uma `Faixa`, a primeira. Novo: zero
      abas → erro. Os três testes de isolamento de Atendimento/Membros (`:252`, `:266`, `:280`)
      ficam **intocados**. A escolha `ListarAbasVisiveis` vs `ListarAbas` dentro de `BuscarFonte`
      não tem teste unitário (`*googlesheets.Cliente` concreto, precisa de rede). Quem a cobre é a
      verificação ao vivo do Passo 29.

- [x] **Passo 26** — `almoco.go`: `ParseAlmoco(p Planilha, arquivo, aba string) ([]EventoAlmoco, error)`;
      `validarAbaEventoAlmoco` devolve `error` com as três mensagens de §D15 (nunca valor de célula,
      só nome da aba e `anoCarga2026`); remove a checagem de 15 dias, `diasEntreDatasISO` e a de
      zero abas aceitas (e os imports `math`/`time` se ficarem órfãos). Aviso "aba %q aceita como
      evento de %s" mantido. `coordenada.go`: remove os três `MotivoAbaAlmoco*` **e o comentário de bloco acima deles**
      (`:39-41`, R2-W4).
      `executor_almoco.go`: chamada nova com `fonte.Abas[0]` (a guarda `len(fonte.Abas) == 0`
      continua), sem `abasPuladas`.

- [x] **Passo 27** — testes:
      - `almoco_test.go`: os 12 call sites (`:32-245`) `eventos, _, err := ParseAlmoco(f, "almoco.xlsx", []string{"25 de janeiro"})`
        viram `eventos, err := ParseAlmoco(f, "almoco.xlsx", "25 de janeiro")`. Casos novos e
        removidos conforme a lista de §D15: os três erros fatais **distintos** (T4, A1 texto, A1
        2027). **Novo (R2-W3)**: primeira aba com A1 inválido **e** lixo em E2/E4 → o erro é o de
        A1, não o de `paraCentavos`. Isso prova "validar antes de ler linha de dado", que o Delta
        mantém explicitamente e cujo único teste (`…AbaPulada_NaoLeLinhasDeDado`) é removido.
        Removidos: `…PuladaEReportada` (×2, reescritos como erro fatal),
        `…AbaPulada_NaoLeLinhasDeDado`, `…DuasAbasAceitasPertoDemais_ErroFatal`,
        `…ZeroAbasValidas_ErroFatal`, `…OrdemDosEventosSegueOrdemDasAbas`.
      - `executor_almoco_test.go` *(R1-B4)*: reescrever
        `TestExecutorAlmoco_Parsear_IndicePorReservaNaOrdem` (hoje 2 abas → 2 eventos,
        `idxReserva = {{0,1},{2}}`) para **um** evento com ≥3 reservas (`{{0,1,2}}`, nomes na
        ordem). `Abas` recebe uma segunda aba com lixo que quebraria o parser, e o teste afirma
        `len(exec.eventos) == 1` (prova (b) de §D15, R1-N1).
      - `redacao_test.go` *(R1-W2)*: `:115` com a assinatura nova; o bloco `:145-152` ("aba pulada
        por falta de Notas") vira erro fatal, com a sentinela procurada em `err.Error()` das
        mensagens de **T4** e de **A1 texto**. A mensagem de **A1 fora do ano** não comporta
        sentinela (A1 precisa ser serial numérico, e `contemSentinela` procura `ZZSENTINELA-`). Ali o
        teste afirma que o serial usado (ex.: `"46388"`) **não** aparece em `err.Error()` (R2-N3); `:315` (`append(rel.Recusas, abasPuladasAlmoco...)`) sai.
      - `importacao_integration_test.go` *(R1-W1)*: **sem mudança esperada**. `fonteAlmocoSimples`
        (`:63-75`) já é uma aba só, Setembro. Só confirmar verde no gate.
      ⚠️ Mesma regra do Passo 10b: sentinela que aparece em `redacao_test.go` = vazamento real,
      nunca expectativa a ajustar.

- [x] **Passo 28** — runbook `.claude/procedures/IMPORTACAO_DADOS_REAIS.md` *(escopo detalhado,
      R1-W5)*. **Reescrever** (não só acrescentar):
      - §3, o parágrafo "A lista de abas do Almoço deixou de ser constante fixa (AD-064…)"
        (`:128-150`), que hoje descreve "pulada e reportada", a checagem de 15 dias e a de zero abas.
        Passa a dizer: só a primeira aba **visível** é importada, abas ocultas são ignoradas, A1/T4
        falhando é erro fatal, e o conserto é mover a aba do evento para a primeira posição.
      - A linha da tabela de erros (`:404`), que diz que no Almoço "uma aba com nome estranho vira
        'pulada' no relatório". Ela passa a apontar para os erros fatais de A1/T4 e para "nenhuma
        aba visível".
      - Os números esperados (`:236-237`: "6 eventos … ~292 reservas"). `eventos` passa a ser 1, e
        as reservas passam a ser só as da primeira aba. Anotar que o número antigo era de antes de
        AD-071.
      - Acrescentar em §1/§7 (recarga): **a recarga do Almoço apaga os eventos anteriores e deixa
        só o da primeira aba** (R13 corrigido).
      - Acrescentar *(R2-N2)*: uma conferência (`--simular`) feita com o binário **anterior** a
        AD-071 é recusada na execução real com "a planilha mudou desde o ensaio"
        (`conferencia.go:440`), porque o hash agora cobre só a primeira aba. A planilha não mudou,
        mudou o leitor. O conserto é **reensaiar depois de atualizar o binário**.
      - Os números esperados de `eventos` valem para a **carga real**. No `--simular`, `Contagens`
        só tem `pessoas` (`executar.go:538-545`), e a aba importada aparece como aviso
        `almoco: aba "<nome>" aceita como evento de <data>` (R2-W1).
      `specs/STATE.md`: marcar AD-071 como implementada. O **texto** foi reescrito no Passo 24a
      (consequência, status, Onde); aqui só muda o status.
      Validação: `grep -n "pulada\|15 dias\|zero abas" .claude/procedures/IMPORTACAO_DADOS_REAIS.md`
      não mostra mais o comportamento de AD-064 para o Almoço.

- [x] **Passo 29** — gate: `just vet` limpo + suíte completa **com o emulador de pé**
      (`EVINHA_REQUIRE_EMULATOR=1`, `just test-emu`);
      `grep -rn "MotivoAbaAlmoco\|diasEntreDatasISO\|abasPorConteudo" backend/` → **zero**,
      inclusive em `_test.go` e em comentário (o Passo 25 atualiza os comentários de
      `fontes_test.go`, R2-W2).
      Verificação ao vivo *(corrigida na Fase 3, R2-W1)*: `just importar --fonte almoco --simular`
      contra a planilha real. Sem `--fonte` o binário sai com exit 1 (`cmd/importar/main.go:124-128`).
      No `--simular`, `Contagens` **não tem** `eventos` (só `pessoas`, `executar.go:538-545`), então
      **não** procurar `eventos: 1`. O critério é: exit 0, exatamente **uma** linha
      `aviso: almoco: aba "Setembro" aceita como evento de 2026-09-27` (impressa por
      `finalizarRelatorio`, `main.go:423`) e nenhuma outra linha `aceita como evento`. `eventos: 1`
      só se confere numa carga real no emulador (opcional, com reset autorizado pela dona). Se a
      planilha tiver alguma aba oculta no momento, conferir que ela não foi a importada.
