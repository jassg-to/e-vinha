# Tasks: Importação modular por fonte

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo (ou um par arquivo + teste), uma mudança, seus testes.
> Rationale, alternativas recusadas, dependências e locks: `Architect.md`.
>
> Q-A decidida pela dona (2026-09-24): opção B. Os itens marcados **[B]** implementam o desempate
> por procedência (`Architect.md` §D5, AD-070) e fazem parte do escopo.

### Camada: Firestore (rules / indexes)

_Nada a fazer._ Sem rule e sem índice (`Architect.md` §Modelo de dados). `importacaoControle` é só
backend e o deny-all padrão serve.

### Camada: exports e service de domínio

- [x] **Passo 1** — `backend/internal/almoco/produto_service.go`: exportar `ProdutosSubcollection = "produtos"`
      e fazer o uso interno passar pela exportada.
      **Done quando:** `just be` fica verde, sem mudança de comportamento.
- [x] **Passo 2** — `backend/internal/membros/service.go`: exportar
      `MsgMembroDuplicado = "esta pessoa já possui registro de membro"` e usá-la no `HTTPError` de
      `CreateMembro`.
      **Done quando:** `just be` fica verde e os testes que ancoram a mensagem continuam passando.
- [x] **Passo 3** — `backend/internal/pessoas/service.go` + `types.go` + `service_test.go`:
      `PreencherContatoSeVazio(ctx, pr, id, contato) (ResultadoPreenchimento, error)` (§D11).
      Transação: lê, decide (`contact == ""`, não tombstone) e grava `contact`/`phoneKey`/`usernameKey`
      via `DerivarChavesContato` + audit no mesmo commit.
      **Done quando:** os testes sem emulador provam 403 sem papel de catálogo e 400 com contato
      vazio, os dois antes de qualquer I/O (client nil).
- [x] **Passo 4** — `backend/internal/pessoas/pessoas_integration_test.go`:
      `TestIntegration_PreencherContatoSeVazio`.
      **Done quando:**
      - vazio → preenche, com 1 audit no mesmo commit;
      - já preenchido → `JaTinhaContato`, sem nada escrito e sem audit;
      - tombstone → `Tombstone`.

### Camada: `internal/importacao` — núcleo puro

- [x] **Passo 5** — `modulo.go` + `modulo_test.go`: tipo `Fonte` (conjunto fechado), descritores de
      §D2 (coleção, subcoleções, `entityType`), `colecoesDeTopoConhecidas()` (§D10).
      **Done quando:** `TestModulos_InventarioCobreTodaColecaoDeDominio` passa e cobre:
      - toda constante exportada de coleção dos três pacotes aparece em exatamente um descritor;
      - `pessoas`/`users`/`audit`/`importacoes`/`importacaoControle` não aparecem em nenhum
        descritor;
      - a enumeração é feita com **`go/parser` + `go/ast`** sobre os `.go` não-`_test` de
        `internal/{almoco,atendimento,membros}` (Go não enumera constantes em runtime): toda
        `const` com valor literal string cujo nome contém `collection` (sem caixa) ou termina em
        `Sub`, exportada ou não, e todo literal passado a `.Collection(`/`.CollectionGroup(`, têm
        de estar no inventário (R3, harden R1-W6);
      - os nomes de subcoleção (`reservas`, `produtos`) não aparecem como coleção de topo nem sob
        outro pai (garante que o collection group do reset só pega `eventos/{id}/…`).
- [x] **Passo 6** — `fontes.go` + `fontes_test.go`: `lerFontes(caminho, fonte)` exige só a chave
      escolhida e valida as presentes; `BuscarFonte` substitui `BuscarFontes` (§D1). `FontesLidas`
      **permanece** até o passo 19, para o pacote seguir compilando.
      **Done quando:**
      - chave escolhida ausente → recusa;
      - outra chave ausente → aceita;
      - outra chave vazia → recusa;
      - chave desconhecida → recusa;
      - nenhuma mensagem ecoa o link.
- [x] **Passo 7** — `identidade.go` + `identidade_test.go`: `OcorrenciaIdentidade.Papel`;
      `PessoaResolvida.FoneEvidencia` (inclui a origem `membros`). A escada não muda.
      **Done quando:**
      - os testes existentes passam sem alteração de expectativa;
      - um teste novo prova que `FoneEvidencia` de um grupo só-Membros é a `phoneKey` do telefone de
        Membros **e** que `Telefone`/`PhoneKey` do mesmo grupo continuam `""` (AD-062).
- [x] **Passo 8** — `catalogo.go` + `catalogo_test.go`: `LeitorDeCatalogo`, o adaptador Firestore
      (`GetAll` de `pessoas`/`membros`, com `createdAt`; `Get` de `importacaoControle/ator`;
      contagem por `Count()`, **collection group** para `reservas`/`produtos`), `Catalogo` (índice,
      `Digital()`), `ContagemModulo` (§D4). `mergedInto` ausente = vivo. **Verificar R11:** rodar
      uma contagem contra o emulador pinado antes de fechar o passo, inclusive sobre collection
      group.
      **Done quando:** os casos de `catalogo_test.go` em `Architect.md` §Plano de testes passam com
      o leitor fake, incluindo:
      - `Digital()` estável em N repetições;
      - `Digital()` insensível a `updatedAt`/apelidos/papéis e sensível ao resto;
      - elo quebrado e cadeia circular → erro pt-BR com o id;
      - ator excluído (o de `importacaoControle/ator` **e** os legados `name == nomeAtorSintetico`
        + `createdBy == ""`).
- [x] **Passo 9** — `correspondencia.go` + `correspondencia_test.go`: Etapa B (§D5) e, **[B]**, o
      desempate por `ProcedenciaUltimaCarga` (`{comTelefone, semTelefone}`, ids resolvidos até a
      canônica), aplicado em **todo** ramo ambíguo das regras 1-2 (inclusive "regra 3 interna com
      `C2 ≠ ∅`"). A procedência **desta** carga é a pessoa final de **todo** grupo (criada, ligada
      pela escada, pelo desempate ou por aprovação — Q-B, decisão da dona 2026-09-24), por estado de
      telefone; é montada a partir da `Resolucao` (passo 10) e gravada pelo passo 19 no 11b.
      **Done quando:**
      - a tabela de edge cases do Analyst passa, uma linha por caso;
      - o teste de idempotência em **três** cargas (carga 1 → catálogo → carga 2 → catálogo →
        carga 3 = zero novas na 2 e na 3) passa, nos casos de `Architect.md` §Plano de testes
        (harden R1-B1/R1-B1b);
      - **[B]** o caso "duas existentes + a criada pela carga anterior" liga à criada;
      - **Q-B:** o caso "duas existentes + a aprovada pela carga anterior" liga à aprovada, sem
        pessoa nova; o residual "duas da procedência no mesmo `C2`" fica pendente;
      - ponteiro/registro de procedência ausente → lista vazia + aviso, sem erro.
- [x] **Passo 10** — `plano.go` + `plano_test.go`: `Plano`, `ItemConferencia` (pares, `ID`,
      `Codigo`), `ConferenciaID` (com `versaoPlano`), `AplicarDecisoes`, `Resolucao`, colisões
      previstas (§D6, §D13) e os motivos `MotivoPessoaDuplicadaNoEvento`/`MotivoMembroDuplicado`
      em `coordenada.go` (é lá que o conjunto fechado de motivos vive, `coordenada.go:17-44`).
      `Plano.UltimaCarga` entra no `ConferenciaID`. Preenchimento de contato **um por existente
      final**, com `montarPessoa` sobre a união dos componentes ligados a ela (harden R1-W2).
      **Done quando:** os casos de `plano_test.go` em §Plano de testes passam, incluindo o erro
      "duas existentes" nomeando os dois códigos (e a variante aprovação + ligação automática) e o
      preenchimento único determinístico.

### Camada: `internal/importacao` — I/O

- [x] **Passo 11** — `reset.go` + `reset_integration_test.go`:
      `resetarModulo(ctx, fs, pr, execucaoID, desc, posse)` (§D3). Cada lote é uma **transação**
      (`RunTransaction`) que primeiro lê a trava e confere o dono, depois faz até 200 deleções +
      200 audits. `reservas`/`produtos` listados por **collection group**; filhos antes dos pais.
      `posse` é a referência da trava + `execucaoId`; os testes sem trava passam um verificador
      injetado.
      **Done quando:** `TestIntegration_Reset_ApagaSoOModuloComAuditPorDocumento` passa para as três
      fontes; trocar o dono da trava antes do 2º lote faz a execução parar com o 1º lote commitado e
      **nenhum** documento do 2º lote apagado; `TestIntegration_Reset_PegaSubdocumentoOrfao` passa.
- [x] **Passo 12** — `conferencia.go` + `conferencia_test.go`:
      - `ConferenciaGravada` v2 (itens com nomes e `decisao`);
      - `EmitirConferencia` (json + md, **sem nenhum telefone ou contato**);
      - `LerConferencia`, `ValidarDecisoes`, diagnóstico de divergência por componente;
      - `GerarDesafio(fonte, apagar, pessoasNovas)`; o `desafio` gravado no JSON é **prévia** com as
        decisões padrão, rotulada assim no `.md` (harden R1-B2);
      - JSON v2 grava `ultimaCarga` (execucaoId); o diagnóstico nomeia "a última carga desta fonte
        mudou";
      - `MontarOpcoesProducao` com `fonte`, e **sem** devolver o desafio esperado;
      - `ValidarConferenciaLocal` (destinos de teste, sem janela) (§D7).

      **Done quando:** os casos de `conferencia_test.go` em §Plano de testes passam.
- [x] **Passo 13** — `trava.go` + `trava_integration_test.go`: adquirir (criando
      `importacoes/{autoId}` na mesma transação, trava com `escritaIniciada: false`); marcar
      `escritaIniciada: true` conferindo o dono; assumir por id — exigindo a mesma fonte **só** se
      `escritaIniciada` (anterior vira `interrompida`), qualquer fonte se não (anterior vira
      `falhou-antes-de-escrever`) (harden R1-B3); liberar conferindo o dono; `verificarPosse`;
      gravar a procedência + `ultimaCarga_<fonte>` conferindo o dono (§D8, §D9 passo 11b).
      **Done quando:** `TestIntegration_Trava_DuasExecucoesSimultaneas` (mesma fonte e fontes
      diferentes) e `TestIntegration_Trava_AssumirSoPorNomeEMesmaFonte` passam.
- [x] **Passo 14** — `ator.go` + caso em `trava_integration_test.go`: reusar
      `importacaoControle/ator` / adotar o legado mais antigo / criar (§D11).
      **Done quando:** `TestIntegration_Ator_ReusaEAdotaLegado` passa.

### Camada: `internal/importacao` — executores (copiam os escritores; não apagam de `executar.go`)

- [x] **Passo 15** — `executor_almoco.go`: `executorAlmoco` (parse → ocorrências com
      `idxOcorrencia` → escrita). A colisão `MsgPessoaDuplicadaNoEvento` vira recusa, não aborto.
      `verificarPosse` (parâmetro de `Escrever`, §D1) a cada 100 escritas.
      **Done quando:** compila e o teste de unidade da montagem de ocorrências prova um índice por
      reserva, na ordem.
- [x] **Passo 16** — `executor_atendimento.go` + `atendimento.go` (+ `atendimento_test.go`): AF +
      Passe. **Atendente vira ocorrência** (`Papel: "atendente"`, coordenada com a coluna
      "Atendente") e não é mais criado por nome cru. `ParseAtendimentoAF` passa a preencher
      `AgendamentoAF.CoordAtendente` (mesma linha, `Coluna: col[colAtendente]`), porque só o parser
      conhece a letra da coluna (harden R2-B4, `Architect.md` §D1).
      **Done quando:** o teste de unidade prova que uma linha do AF com atendente gera 2 ocorrências
      com coordenadas distintas e que o agendamento aponta para o índice do atendido; os testes
      existentes de `atendimento_test.go` passam sem mudança de expectativa, e um caso novo prova
      `CoordAtendente` numa linha com atendente herdado.
- [x] **Passo 17** — `executor_membros.go`: `MsgMembroDuplicado` vira recusa. **Nunca** referencia
      `PreencherContatoSeVazio`.
      **Done quando:** compila, e um teste afirma, por inspeção da `Resolucao` para a fonte
      `membros`, que a lista de preenchimentos é vazia.
- [x] **Passo 18** — `relatorio.go`: campos de §D12, candidatos por par de `pessoaId`, seções novas.
      Sai `UltimoEvento`.
      **Done quando:** `Renderizar` produz as seções novas, e o teste de redação existente continua
      passando.

### Camada: orquestração

- [x] **Passo 19** — `executar.go`: reescrita de `Executar(ctx, client, token, opts, fonte FonteLida)`
      na ordem de §D9.
      - `OpcoesExecucao` ganha `Fonte`, `Conferencia *ConferenciaGravada`, `AssumirTrava`, e
        `ConfirmarDesafio func(desafio string) error` recebe o desafio **recalculado da
        `Resolucao`** (harden R1-B2).
      - `SondaDeAlvo` com `Contar`; `verificarAlvo(ctx, sonda, destino, fonte)` (§D10).
      - `escritaIniciada` (marcada na trava no passo 8) decide se a trava é liberada.
      - `verificarPosse` a cada 100 `CreatePessoa`/`PreencherContatoSeVazio`.
      - Verificação pós-escrita (contagem **total** de `pessoas`, não "vivas").
      - **[B]** passo 11b: grava `procedencia` (pessoa final de todo grupo, inclusive aprovadas —
        Q-B) e `ultimaCarga_<fonte>` logo depois das pessoas, antes dos registros do módulo
        (harden R1-W1).
      - **Remove** os símbolos de §D14 e os escritores antigos, e também `FontesLidas`.

      **Done quando:** `go vet ./...` limpo e o pacote compila sem nenhum símbolo de §D14.
- [x] **Passo 20** — `executar_test.go`: reescrito para `verificarAlvo` por fonte (coleção de topo
      desconhecida em produção aborta; conjunto conhecido passa; estado antes com todos os
      descritores). Remove os testes de `idDeterministicoImportacao`/cinco vazias.
      **Done quando:** `just be` fica verde.
- [x] **Passo 21** — `redacao_test.go`: sentinelas de nome/contato/`Membro.Telefone` (§Plano de
      testes).
      **Done quando:**
      - telefone/contato → 0 ocorrências em relatório, registro, erros **e conferência**;
      - nomes presentes na conferência e ausentes no relatório e no registro.
- [x] **Passo 22** — `importacao_integration_test.go`: reescrito com
      - `Pipeline10Pontos` por fonte;
      - `PorFonte_NaoTocaOutroModulo`;
      - `RecargaNaoDuplicaPessoas`;
      - `Conferencia_CatalogoMudouRecusa` (e contagem do módulo);
      - `Decisoes_AprovacaoLigaERecusaSepara`;
      - `Trava_PerdaDePosseAbortaEscrita`;
      - `Procedencia_GravadaAntesDosRegistros` (harden R1-W1).

      **Done quando:** `just test-emu` fica verde.

### Camada: produção e CLI

- [x] **Passo 23** — `backend/internal/carga/producao.go` + `producao_test.go`:
      - **`janelaConferencia` de `60 * time.Minute` para `120 * time.Minute`** (`producao.go:41`), com
        o comentário da constante citando Q-C (decisão da dona 2026-09-24, trade-off consciente que
        enfraquece a Barreira 3a do AD-052; `Architect.md` §D7). `producao_test.go:109-112` (hoje
        `-61 min` = vencida) passa a provar `-119 min` aceita e `-121 min` recusada;
      - texto ("três fontes" → "a fonte"; comentário da Barreira 5; comentário de
      `Conferencia.Desafio` (`producao.go:62`), que deixa de ser "o texto exato a digitar" e vira
      prévia — o desafio conferido é o recalculado por `Executar`, harden R1-B2).
      **Done quando:** `just be` fica verde.
- [x] **Passo 24** — `backend/cmd/importar/main.go`:
      - `--fonte` (obrigatória, antes de qualquer rede);
      - `--assumir-trava`;
      - conferência em todo `--simular`;
      - `--conferido` opcional nos destinos de teste (com `ValidarConferenciaLocal`);
      - exit 1/2 por `escritaIniciada`;
      - `ConfirmarDesafio` imprime e confere o desafio **recebido de `Executar`**, não o do JSON;
      - aviso de trava ativa no ensaio (com fonte e se a escrita tinha começado).

      **Done quando:**
      - `go vet` limpo;
      - verificação manual no emulador: `just importar --simular` sem `--fonte` → exit 1 com a
        mensagem de §Contrato de CLI;
      - `just importar --fonte membros --simular` emite a conferência;
      - a execução com `--conferido` editado aplica as decisões;
      - Ctrl+C no prompt do desafio (em `--nuvem` ou num teste manual equivalente) → a próxima
        execução de **outra** fonte assume com `--assumir-trava <id>`.

### Camada: documentação

- [x] **Passo 25** — `.claude/procedures/IMPORTACAO_DADOS_REAIS.md`: tudo de `Architect.md`
      §Runbook — o que muda.
      Inclui: §1 tabela de destinos (Produção deixa de ser "uma vez, no lançamento"); §7.6 ordem
      real das barreiras; desafio da conferência como prévia; §7.6c com as duas regras de tomada;
      §8 com `importacaoControle` no reset manual de `test-evinha`; §7.5/§7.6 com a janela de
      **120 min** (Q-C) e o motivo; recarga repete as aprovações anteriores (Q-B).
      **Done quando:** toda flag e toda mensagem de recusa nova do código aparece no runbook, e a
      tabela "o que cada fonte apaga" está em §1.
- [x] **Passo 25b — Atualizar convenções** (harden R2-W10).
      - `.claude/conventions/testing.md` §7 — a nota "Importar dados reais … e rodar o e2e **não
        convivem no mesmo banco** … a carga exige alvo vazio" fica errada: a carga não exige mais
        alvo vazio. Reescrever: continuam não convivendo, porque as pessoas do seed entram na
        correspondência da carga.
      - `.claude/procedures/README.md` — descrição do runbook de importação passa a dizer "por
        fonte, com recarga".
      - Validação: `grep -rn "alvo vazio" .claude/` não retorna mais nada sobre o importador.
- [x] **Passo 26** — `specs/STATE.md`:
      - AD-066 a AD-070, conforme `Architect.md` §ADs propostos (o AD-069 registra a janela de
        120 min como enfraquecimento consciente da Barreira 3a do AD-052; o AD-070 inclui Q-B) (AD-065 é da spec paralela
        `realtime-painel-admin`);
      - nota no AD-052 apontando a reversão da "garantia que sobrevive" (→ AD-066);
      - nota cruzada para `dump-producao-teste` (Fase 2 ainda não escrita): excluir
        `importacaoControle` (no mínimo a `trava`) do dump para teste (`Architect.md` §Modelo de
        dados, R13);
      - cabeçalho do `STATE.md` ("próxima AD-…") atualizado para depois da maior AD registrada no
        corpo naquele momento (a `realtime-painel-admin` também mexe nele — conferir na hora);
      - linha em Quick Tasks, se aplicável.

      **Done quando:** AD-066 a AD-070 estão no `STATE.md` e o AD-052 aponta para o AD-066.
