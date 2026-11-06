# Tasks: Importação de dados reais 2026

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Rationale, dependências e paralelização em `Architect.md`.
>
> **Sem bloqueios.** As duas decisões da dona de 2026-09-04 estão incorporadas: guardas de data
> viram configuração explícita (`Architect.md` §D4) e **produção vira destino legítimo** (§D3).
>
> ⚠️ **Quatro passos constroem o caminho de escrita em produção: 3b, 4b, 33b e 37b.** Estão
> marcados `[caminho de produção — só depois da Fase 3]` um a um, e a marca não é decorativa —
> até 2026-09-04 não existia neste repositório **nenhum** binário local capaz de escrever no banco
> da associação; o único caminho era o backend no Cloud Run, atrás de Auth e de papel.
>
> **A Fase 3 (Critic/Harden) tem foco obrigatório nessa superfície**, e é a decisão mais cara
> desta spec: `Architect.md` §Riscos **abre** com as cinco perguntas que o Critic tem de atacar de
> frente, antes de qualquer outra coisa. Se a Fase 3 derrubar o desenho das seis barreiras (§D3),
> são estes quatro passos que mudam — os demais **45** (de 49 no total) são independentes dele.
> **Nenhum dos quatro começa antes de a Fase 3 ter passado**; os outros 45 podem entrar na ordem
> normal enquanto isso.
>
> ✅ **A Fase 3 rodou em 2026-09-04** (`CriticReview.md`). O desenho não caiu, mas mudou em
> quatro pontos que estes passos já refletem: as barreiras **5 e 6 saíram de `carga/producao.go`
> para `importacao/executar.go`** e valem nos três destinos (R1-B4); a Barreira 5 em produção
> passou a ser sobre o **banco inteiro**, com allowlist de coleções de topo (R1-W6); a **ordem de
> execução** virou 1→2→3→5→6→4, com o desafio por último (R1-W5); e o token ganhou
> `carga.DestinoDe` (R1-W7). Passos novos desta rodada: **31b** (teste das barreiras
> estruturais) e **40b** (nota nas quatro BRs canônicas).

### Camada: Higiene de git (independente, pode entrar primeiro)

- [x] Passo 1: `scripts/no-planilhas.mjs` — **dois modos** (`Architect.md` §D9, R1-B6):
      `--extensao` recusa extensão de planilha; `--area` recusa **qualquer** caminho que
      contenha um segmento `dados-reais/`, em qualquer profundidade e qualquer extensão.
      Mensagem pt-BR explicando por que o `gitleaks` não cobre; sai com código 2.
      Done: `--extensao` com um `.xlsx` falso sai 2 e com um `.go` sai 0; `--area` com
      `backend/dados-reais/relatorios/x.md` sai 2 e com `backend/internal/x.go` sai 0.
- [x] Passo 2: `lefthook.yaml` — **dois comandos** no `pre-commit`: `planilhas`
      (`glob: "*.{xlsx,xlsm,xls,xlsb,csv,tsv,ods}"` → `--extensao`) e `area-de-dados`
      (**sem `glob`**, de propósito — o lefthook filtra `{staged_files}` pelo glob antes de
      invocar e pula o comando quando nada casa → `--area`). Se a ordem em relação ao `gofmt`
      importar, usar `priority:` explícito em vez de confiar na posição no YAML.
      Done: `git add -f` de um `.xlsx` é recusado; `git add -f` de um `.md` sob
      `dados-reais/` **também** é recusado; commit normal de `.go` passa.

### Camada: Destino seguro e token de carga (`internal/carga`)

- [x] Passo 3: `backend/internal/carga/carga.go` — `Autorizacao` (interface **selada**, método
      unexported), **`DestinoDe(a Autorizacao) string`** (R1-W7), `Opcoes`, `FraseConfirmacao`,
      `Abrir` (teste), `Politica`, `Regra`, `Observador`. Constante
      `projetoTeste = "test-evinha"`; **o identificador de produção não aparece neste arquivo,
      em nenhuma forma**. `Abrir` nunca lê `FIREBASE_PROJECT_ID`. Mensagens pt-BR.
      **`Politica.Suspensa` segue o contrato do `Architect.md` §D4:** consulta `De(br)`; se
      `Aplicar`, devolve `false` **sem tocar `obs`** (R1-B2 — `obs` é nil no binário do
      servidor); se `Suspender`, notifica `obs` quando não-nil e devolve `true`.
      Done: `go build ./...` limpo.
- [x] Passo 3b: **[caminho de produção — só depois da Fase 3]** `backend/internal/carga/producao.go`
      — `projetoProducao`, `CredencialEnv`, `OpcoesProducao`, `Conferencia`, `AbrirProducao`, com
      as **barreiras 1-4** do `Architect.md` §D3 na ordem. **As barreiras 5 e 6 NÃO ficam aqui**
      — são do orquestrador (`importacao/executar.go`, passo 30) e valem nos três destinos
      (R1-B4; ver a tabela "Onde cada uma mora" do §D3). Arquivo separado de propósito.
      `option.WithCredentialsFile`, **sem fallback para ADC**. Done: `go build ./...` limpo e
      nenhuma referência a `projetoProducao` fora deste arquivo.
- [x] Passo 4: `backend/internal/carga/carga_test.go` — sem emulador: recusa sem
      `FIRESTORE_EMULATOR_HOST`; recusa `--nuvem` **com** a var setada; recusa `--nuvem` sem a
      frase exata; `FIREBASE_PROJECT_ID` setada para valor bobo não muda o destino; **`Abrir`
      nunca devolve destino de produção** com nenhuma combinação de `Opcoes`; `Politica` zero
      value devolve `Aplicar` para qualquer BR; **`Politica{}.Suspensa(qualquer)` devolve
      `false` sem panic com `obs` nil** (R1-B2); **`Suspensa` notifica exatamente uma vez, e só
      quando a regra está suspensa**; BR desconhecida = erro fatal; `DestinoDe` devolve o
      destino do token (R1-W7). **Todo teste que depende de `FIRESTORE_EMULATOR_HOST` manipula
      a var explicitamente com `t.Setenv`/`os.Unsetenv`** — `justfile:7-8` a exporta para toda
      recipe, `just test` incluída, então sem isso o teste "recusa sem a var" nunca exercita a
      ausência e a Barreira 1 passaria pelo motivo errado (R2-F9). Done: `just test` verde.
- [x] Passo 4b: **[caminho de produção — só depois da Fase 3]**
      `backend/internal/carga/producao_test.go` — uma barreira por teste: var de emulador setada ·
      sem `EVINHA_CREDENCIAL_PRODUCAO` e **não cai em ADC** · sem `--conferido` · conferência de
      destino de teste · conferência com mais de 60 min · **conferência com idade negativa**
      (R1-W4) · `sha256` divergente em qualquer das 4 entradas · política diferente da conferida ·
      desafio errado (inclusive por espaço a mais) · `--guardas-de-data` coletiva recusada ·
      sem `--backup`. **Manipular `FIRESTORE_EMULATOR_HOST` explicitamente** — o `just` a
      exporta, então o teste da Barreira 1 passaria pelo motivo errado se confiasse no
      ambiente (R2-F9). Done: `just test` verde.

### Camada: Modo carga histórica nos services (Almoço)

- [x] Passo 5: **verificação, antes de editar** — grep por
      `time.Now()`/`todayToronto()`/`*WindowFloor()` em `almoco`, `atendimento`, `membros`,
      `pessoas` — **nunca pelo nome do helper** (`checkEditWindow`), porque a duplicata inline
      é justamente a que não o chama (`Architect.md` §R2, R1-W1). Conferir cada ocorrência
      contra as **duas** tabelas do §D4 (a das quatro configuráveis e a das três que ficam
      sempre aplicadas) e registrar no PR se aparecer uma sétima. Done: lista conferida,
      nenhuma surpresa não registrada.
- [x] Passo 6: `almoco/service.go` — campo `politica carga.Politica` no `Service` +
      `DefinirPoliticaDeData(a carga.Autorizacao, p carga.Politica)` — **interface, não
      `*carga.Autorizacao`** (R1-B3: é o que `Abrir`/`AbrirProducao` devolvem) — com `panic` em
      `a == nil`. **Zero value do `Service` = tudo aplicado**, sem nenhuma chamada. A mesma
      chamada marca `s.cargaAutorizada` — a flag que o passo 9 exige para `SetCheckinEm`
      (`Architect.md` §D4; R2-F8: ela estava descrita no §D4 e não aparecia em passo nenhum).
      Done: `go vet` limpo, `cmd/server/main.go` intocado.
- [x] Passo 7: `almoco/service.go:184-186` — **forma canônica do `Architect.md` §D4**:
      `if p.Date < today && !s.politica.Suspensa("BR-ALM-EVT-002") { …recusa existente… }` —
      condição **primeiro**, `Suspensa` depois (R1-B1: invertido, o `&&` curto-circuita e o
      contador fica em zero). Comentário nomeando a BR e esta spec. Done: teste de unidade
      cobre os dois ramos, prova que `NewService(fs)` sem política continua recusando, **e**
      cobre os dois casos do contador (suspensa+condição verdadeira → 1; suspensa+condição
      falsa → 0).
- [x] Passo 8: `almoco/produto_service.go` — `checkEditWindow` vira método `(s *Service)`;
      atualizar os **12 sítios** de chamada (`reserva_service.go` ×8 — 402, 470, 551, 626, 691,
      755, 956, 1159 — `produto_service.go` ×3 — 67, 104, 155 — `split_service.go` ×1 — 115).
      Mudança mecânica, sem alteração de comportamento. Done: `just be` verde e
      `grep -c 'checkEditWindow(ev)'` continua somando 12.
- [x] Passo 8b: desvio de `BR-ACL-014` **dentro de `checkEditWindow`**, depois do
      `if err != nil` de `editWindowFloor()`, envolvendo **só** a comparação
      `ev.Date < floor` — nunca o `err` (R2-F1: `checkEditWindow` devolve o erro de
      `LoadLocation` antes de comparar a data, e envolver `err != nil` faria a guarda suspensa
      engolir falha de infra). Os **12 sítios de chamada ficam inalterados** além da troca
      feita no passo 8. **Não** dar desvio às duas duplicatas inline de `UpdateEvento`
      (`service.go:318-320` e `:336-341`) nem à de `DeleteEvento` (`:412`): ficam sempre
      aplicadas, com comentário "sem desvio: fora do caminho de carga" (`Architect.md` §D4,
      R1-W1). Done: teste dos dois ramos + os dois casos do contador + **um teste provando que
      erro de `editWindowFloor` atravessa mesmo com a guarda suspensa** + regressão de produção.
- [x] Passo 9: `almoco/reserva_service.go` — `SetCheckinEm(ctx, pr, eventoID, reservaID, quando)`;
      **guardado por `s.cargaAutorizada`** (setada no passo 6): fora do caminho de carga devolve
      409 **antes de qualquer I/O**; grava 12:00 `America/Toronto` da data do evento, em UTC.
      Done: teste sem emulador prova o 409 com `NewService(nil)` **e** que a mesma chamada passa
      depois de `DefinirPoliticaDeData` com um token válido (R2-F8).

### Camada: Modo carga histórica nos services (Atendimento)

- [x] Passo 10: `atendimento/service.go` — campo `politica` + `DefinirPoliticaDeData`
      (assinatura de interface, como no passo 6). Done: `go vet` limpo.
- [x] Passo 11: `atendimento/service.go:499-509` — desvio de `BR-AF-AGD-004` **só no ramo do
      passado**: `if (p.Date < floor && !s.politica.Suspensa("BR-AF-AGD-004")) || p.Date > today`.
      O limite **futuro** não é suspensível (R2-F6: hoje os dois ramos moram no mesmo `if`, e
      suspender o `if` inteiro faria a carga histórica aceitar data futura). Done: teste dos
      dois ramos + os dois casos do contador + **um teste provando que data futura continua
      recusada com a guarda suspensa** + regressão de produção.
- [x] Passo 12: `atendimento/passe_service.go` — `ValidateSessionDate` **fica exportada e
      byte-equivalente**, delegando para `validarSessionDate(sessionDate, pol carga.Politica)`
      conforme o bloco de código do `Architect.md` §D4; `RegistrarPasse:142` passa a chamar
      `validarSessionDate(p.SessionDate, s.politica)`. Formato, infra e limite **futuro** ficam
      fora da suspensão; só `sessionDate < floor` é suspensível (R2-F1/R2-F6). Done: teste dos
      dois ramos, os dois casos do contador, **um teste com `sessionDate` malformado provando
      que ele continua recusado com a guarda suspensa**, **um com data futura idem**, e o teste
      existente de `ValidateSessionDate` continua passando sem alteração.
- [x] Passo 13: **verificação** — (a) nenhum service relê `roles` do chamador a partir do
      Firestore (`Architect.md` §R4); (b) `UpdateAgendamento` aceita `realizado` com
      `actualVolunteerPessoaId` vazio (§R7 — a metade da trava **já foi verificada na Fase 3**:
      `IsLockedAt` devolve `false` quando `ActualVolunteerPessoaID == ""`,
      `atendimento/service.go:114-117`; falta só confirmar que o resto de `UpdateAgendamento`
      não recusa `realizado` sem voluntário efetivo). Done: as duas conclusões registradas em
      comentário no PR; se alguma falhar, parar e escalar.

### Camada: Dependência e primitivas de leitura

- [x] Passo 14: `backend/go.mod` — `go get github.com/xuri/excelize/v2@v2.11.0`. Done:
      `just be` verde, `just vuln-api` sem CVE alcançável nova.
- [x] Passo 15: `importacao/coordenada.go` — `Coordenada`, `Ocorrencia`, constantes de motivo.
      `Ocorrencia` **não tem campo para valor de célula**. Done: compila.
- [x] Passo 16: `importacao/planilha.go` — abertura via `excelize` com
      `Options{RawCellValue: true}` em **toda** leitura; `normalizarData`, `paraCentavos`,
      validação de cabeçalho contratual (recusa a aba inteira, nomeando a coluna ausente).
      Done: compila.
- [x] Passo 17: `importacao/planilha_test.go` — fixtures **geradas em código** com `excelize` em
      `t.TempDir()`, nomes inventados. Cobre: serial do Excel, texto `dd/MM/yyyy`, texto sem zero
      à esquerda, data-hora com fuso, ambíguo → recusa; dinheiro que não converte exato → recusa;
      cabeçalho renomeado → recusa da aba. Done: `just test` verde, sem emulador.

### Camada: Capacidade

- [x] Passo 18: `importacao/capacidades.go` — parse estrito de CSV (`encoding/csv`), `map[string]Capacidade`
      por `YYYY-MM-DD`; casamento com as datas de evento; recusa do Almoço nomeando as datas sem par.
      Done: compila.
- [x] Passo 19: `importacao/capacidades_test.go` — data fora do formato ISO → fatal; capacidade
      ≤ 0 → fatal; data repetida → fatal; evento sem par → recusa do Almoço; par sem evento →
      aviso; capacidade < realizado → importa e avisa. Done: `just test` verde.

### Camada: Parsers das três planilhas

- [x] Passo 20: `importacao/almoco.go` — 5 abas; data do cabeçalho da coluna A; preços da linha 2;
      linha 3 pulada; template reconhecido como não-linha; colunas A-R conforme a tabela do
      `Architect.md` §Modelo de dados. Done: compila.
- [x] Passo 21: `importacao/almoco_test.go` — grade → modelo; `here`/`to go`; `ok`/`NAO`/`Canc`;
      quantidade fracionária → recusa; linha só com nome. Done: `just test` verde.
- [x] Passo 22: `importacao/atendimento.go` — `AF 2026` (cabeçalho na **linha 2**, atendente
      herdado por preenchimento para baixo, faixas de horário 12h → 4 slots, status na coluna
      `Anotação`) e `Passe 2026` (matriz, cabeçalho na **linha 3**, cada `1` → passe avulso).
      Done: compila.
- [x] Passo 23: `importacao/atendimento_test.go` — as quatro faixas → os quatro slots; linha sem
      horário e não walk-in → recusa `BR-AF-AGD-002`; status na coluna errada; matriz → N passes.
      Done: `just test` verde.
- [x] Passo 24: `importacao/membros.go` — 3 abas; junção `Master member list` × `Payment History`
      **pelo e-mail, em memória**, descartado ao fim; `dataRegistro = YYYY-01-01`; `Form Responses 1`
      inteira ignorada e reportada por nome de coluna. Done: compila.
- [x] Passo 25: `importacao/membros_test.go` — junção por e-mail; pagante sem membro → recusa;
      renovação do ano de registro → recusa `BR-MBR-004`; segunda linha para a mesma pessoa →
      recusa `BR-MBR-001`. Done: `just test` verde.

### Camada: Identidade e relatório

- [x] Passo 26: `importacao/identidade.go` — escada de 4 regras usando **`pessoas.FoldName` e
      `pessoas.CanonPhone`** (nunca reimplementadas); precedência `membros > atendimento > almoco`;
      coleta de candidatos a mesclagem; ordenação determinística. Done: compila.
- [x] Passo 27: `importacao/identidade_test.go` — as 4 regras uma a uma; precedência; regra 3
      produz Pessoas separadas **e** candidato a mesclagem; prefixo e primeiro+último token viram
      candidato; duas execuções produzem a mesma ordem. Done: `just test` verde.
- [x] Passo 28: `importacao/relatorio.go` — agregação (contagens, recusas, guardas suspensas,
      candidatos, colunas ignoradas, template, avisos); renderização pt-BR; escrita em
      `dados-reais/relatorios/importacao-<timestamp>.md`, criando o diretório. Nunca escreve fora
      de `dados-reais/`. Done: compila.
- [x] Passo 29: `importacao/redacao_test.go` — **o teste das sentinelas**: fixture com todo valor
      textual único (`ZZSENTINELA-NNNN`), pipeline completo, zero sentinelas no relatório
      renderizado, em qualquer `err.Error()` e no payload do doc de `importacoes`. Done:
      `just test` verde. **Este teste não pode ser afrouxado; se falhar, o vazamento é real.**

### Camada: Orquestração e binário

- [x] Passo 29b: `importacao/conferencia.go` + `conferencia_test.go` — emissão do JSON de
      conferência (`sha256` das 4 entradas, contagens previstas, política, desafio) e revalidação
      com todos os motivos de recusa isolados (`Architect.md` §D3, Barreiras 3-4). Done:
      `just test` verde.
- [x] Passo 30: `importacao/executar.go` — as 5 fases; **Barreiras 5 e 6** (R1-B4: moram aqui,
      não em `carga/producao.go`, e valem nos três destinos): verificação de alvo vazio nas 5
      coleções **antes de abrir arquivo** e, **em `--producao` apenas**, aborto por coleção de
      topo não-vazia fora da allowlist constante (`users`/`audit`/`importacoes` liberadas —
      `Architect.md` §D3, R1-W6); `estadoAntes` (contagens das 5 + lista de coleções de topo
      com contagem, da mesma varredura); **a decisão vive em
      `verificarAlvo(ctx, SondaDeAlvo, destino)`, atrás da interface de duas perguntas do
      §Plano de testes** (R2-F3), com `sondaFirestore` como adaptador fino sem decisão;
      **verificação de alvo vazio + `tx.Create` do doc `importacoes` com id determinístico
      (`sha256` das 4 entradas + destino) na MESMA transação** (R2-F2, precedente AD-048) —
      é o `Create` que arbitra a corrida entre dois processos, não a consulta;
      **nada disso escreve em `--simular`** (R2-F7); **assert de coerência `carga.DestinoDe(token)` × o
      projeto do client, antes da fase 4** (R1-W7), com o mesmo valor indo para o campo
      `destino` do doc `importacoes` — nunca re-derivado das flags; **bootstrap do ator na
      ordem do §D4** (Principal com `PessoaID: ""` → `CreatePessoa` → reatribuir `pr.PessoaID`
      ao id devolvido → todo o resto), a Pessoa do ator com `roles = {}` e papéis **só em
      memória**; `DefinirPoliticaDeData` nos dois services; doc `importacoes` no início e no
      fim, com `politicaGuardas` **sempre** gravada; linha de progresso a cada 50 registros.
      Resolução de `--dados`/`--capacidades`/`relatorios` contra `--raiz`, nunca contra o CWD
      (R1-B5). Done: compila.
- [x] Passo 31: `importacao/executar.go` — ordem de escrita `pessoas → eventos → produtos →
      reservas → agendamentos → passes → membros`, com o mapa `nome → produtoId` **por evento**
      (o 2º ao 5º herdam bebidas com ids próprios via `BR-ALM-EVT-006`). Done: compila.
- [x] Passo 31b: `importacao/executar_test.go` — **sem emulador, com um fake de `SondaDeAlvo`
      (struct, não bufconn — R2-F3)**, as barreiras estruturais que não tinham teste em lugar
      nenhum (R1-B4): cada uma das 5 coleções não-vazia aborta nomeando **aquela**; as 5 vazias
      passam; em `--producao`, coleção de topo não-vazia fora da allowlist aborta nomeando-a e
      `users`/`audit`/`importacoes` **não** abortam; nos destinos de teste a allowlist não se
      aplica; `estadoAntes` registra as duas coisas; **nada foi escrito em nenhum caminho de
      aborto**. Mais o assert de coerência token × client (R1-W7), a resolução de caminho
      contra `--raiz` com `os.Chdir` para um diretório qualquer (R1-B5), e **o `Observador`
      contando por coordenada: duas notificações da mesma `(BR, Coordenada)` contam 1**
      (R2-F5). Done: `just test` verde.
- [x] Passo 32: `importacao/importacao_integration_test.go` — os 10 pontos do `Architect.md`
      §Plano de testes, com `testsupport.NewClient(t)`, em arquivo separado dos unitários.
      Mais a asserção de `createdBy`: todo documento importado aponta para a Pessoa do ator, e
      só a dela tem `createdBy` vazio (R1-W3). Done: `just test-emu` verde.
- [x] Passo 33: `backend/cmd/importar/main.go` — flags `--raiz`, `--dados`, `--capacidades`,
      `--nuvem`, `--simular`, `--guardas-de-data`, `--guarda-de-data`; leitura da confirmação em
      `stdin`; exit codes 0/1/2. `--nuvem` + `--producao` juntas = erro fatal. Fino: nenhuma
      decisão de negócio aqui. **NÃO chamar `godotenv.Load()`** — diferente de
      `cmd/server/main.go`, e de propósito: `backend/.env` distribui
      `FIRESTORE_EMULATOR_HOST=localhost:8080`, e carregá-lo faria todo `--producao` rodado de
      dentro de `backend/` morrer na Barreira 1 por um motivo que a operadora não veria
      (R2-F10). Done: `just importar --simular` roda contra o emulador vazio
      **e encontra as planilhas em `<raiz>/dados-reais/`, não em `backend/dados-reais/`**
      (R1-B5).
- [x] Passo 33b: **[caminho de produção — só depois da Fase 3]** `cmd/importar/main.go` — flags
      `--producao`, `--conferido`, `--backup`; recusa de `--guardas-de-data` coletiva em produção;
      impressão do resumo e leitura do **desafio** derivado da carga. A ajuda de `--backup` diz
      explicitamente que a URI é **registrada e não verificada**. Done: cada recusa reproduzida à
      mão contra credencial inválida, sem nunca alcançar escrita.
- [x] Passo 34: `justfile` — recipe `importar *ARGS`, com
      `cd backend && go run ./cmd/importar --raiz {{justfile_directory()}} {{ARGS}}` — o
      `--raiz` **não é opcional aqui**: toda recipe de backend faz `cd backend`, e sem ele a
      ferramenta procuraria as planilhas em `backend/dados-reais/`, que **não** cai na camada 1
      do `.gitignore` (`/dados-reais/` é ancorado na raiz) — R1-B5. **Sem** recipe para
      `--nuvem` nem para `--producao` (`Architect.md` §D1). Done: `just --list` mostra a recipe
      com descrição, e `just importar --simular` acha as planilhas na raiz.
- [x] Passo 35: `.claude/hooks/emulator-guard.mjs` — regex de `cmd/server` para
      `cmd/(server|importar)`, com exceção para comandos que contenham `--nuvem` **ou**
      `--producao`. Done: hook bloqueia `go run ./cmd/importar` sem a var e deixa passar com
      qualquer das duas flags.

### Camada: Verificação de Firestore

- [x] Passo 36: confirmar que `firestore.rules` **não** tem `match /{document=**}` permissivo, de
      modo que a coleção `importacoes` cai no deny-all. Se tiver, adicionar bloco explícito
      `allow read, write: if false`. Done: conclusão registrada; sem mudança, ou com a regra
      adicionada e o deploy anotado no runbook.

### Camada: Documentação

- [x] Passo 37: `.claude/procedures/IMPORTACAO_DADOS_REAIS.md` — runbook com as **12 seções** do
      `Architect.md` §Runbook, no formato de `DATA_RESET_P5.md`. Inclui o CSV de capacidades
      literal, o aviso de não editar no Excel, o comando cru da nuvem com a frase, e a higiene de
      "coordenada nunca conteúdo". **Mais o aviso de que a raiz de dados é a raiz do repo** —
      `just importar` passa `--raiz` por isso; um comando cru rodado de dentro de `backend/`
      sem `--raiz` procura as planilhas no lugar errado e escreve relatório fora da área
      ignorada (R1-B5). Done: alguém que nunca viu a spec consegue rodar.
- [x] Passo 37b: **[caminho de produção — só depois da Fase 3]** a **seção 8 do mesmo runbook** —
      `Rodar contra PRODUÇÃO`, com os sete blocos do `Architect.md` §Runbook item 8: autorização
      da dona no momento · pré-requisitos técnicos (credencial fora do repo, var de emulador
      removida, export feito) · passo 1 conferência (`--producao --simular`) · passo 2 leitura
      humana do relatório · passo 3 execução dentro dos 60 min com o desafio · o que fazer quando
      **cada uma** das seis barreiras aborta — **na ordem em que de fato executam: 1→2→3→5→6→4**,
      com o desafio por último (R1-W5), e com a mensagem da Barreira 5 cobrindo os **dois**
      motivos de aborto (uma das cinco não-vazia; coleção de topo fora da allowlist — R1-W6) ·
      o depois. Mais o aviso do `Architect.md` §R6, **na
      mesma página do comando**: interromper no meio custa um reset completo de produção
      (`DATA_RESET_P5.md`), porque não há retomada. Seção separada de propósito: se a Fase 3
      redesenhar as barreiras, é este passo que muda. Done: cada barreira tem mensagem de erro e
      conserto escritos.
- [x] Passo 38: `.claude/procedures/README.md` — índice do runbook novo. Done: link resolve.
- [x] Passo 39: `specs/STATE.md` — **duas ADs novas**, numeradas em sequência
      (`Architect.md` §Arquivos a modificar): (1) **política de guardas de data configurável por
      BR**, com default `aplicar` e instalação só por token de destino verificado, mais a lista
      das quatro BRs; (2) **produção como destino do importador, atrás das seis barreiras** — esta
      **reverte** a postura da Fase 1 e é obrigada a **citar a decisão revertida** ("o processo
      deve ser incapaz de alvejar prod") junto com a razão da dona ("precisa mesmo escrever em
      produção"), no mesmo padrão de AD-049. Mais a lição do §Achado: guarda dependente de
      `time.Now()` não se encontra lendo BR, encontra-se lendo código. **Atualizar também a
      linha "Próxima entrada disponível" do topo do `STATE.md`** — ela diz `AD-051, B-002, L-015`
      e está desatualizada: AD-050 e L-014/L-015 já existem como seções (R2-F12). Done: as duas
      ADs numeradas em sequência, a AD (2) citando literalmente o que reverteu, e o header do
      `STATE.md` apontando para a próxima entrada de verdade.
- [x] Passo 40: uma linha em `.claude/conventions/testing.md` — importar e rodar e2e **não
      convivem no mesmo banco** (o `global-setup.ts` popula `pessoas`; a carga exige alvo vazio).
      Done: linha no lugar certo da convenção.
- [x] Passo 40b: **uma nota por BR em `docs/business-rules/`** (R1-W2) — `almoco-fraterno/eventos.md`
      (`BR-ALM-EVT-002`), `controle-de-acesso.md` (`BR-ACL-014`),
      `atendimento-fraterno/agendamentos.md` (`BR-AF-AGD-004`),
      `atendimento-fraterno/passes-e-prescricoes.md` (`BR-AF-PSS-011`). Hoje as quatro estão
      escritas como absolutas ("são rejeitadas pela API") e `CLAUDE.md` §Camada canônica faz de
      `docs/business-rules/` a fonte para regra de negócio; depois desta feature existe um
      caminho de carga em que são suspendíveis por configuração nomeada, com default `aplicar`.
      Cada nota aponta para a AD nova do passo 39. Done:
      `grep -rn "carga histórica" docs/business-rules/` devolve as quatro.

### Gate final

- [x] Passo 41: `just be` + `just test-emu` + `just vuln-api` verdes; auto-reflexão do
      `CLAUDE.md` §Self-reflection rodada; nenhum `.xlsx` versionado (`git ls-files | grep -i xls`
      vazio); **`cd backend && go build -o bin/server.exe ./cmd/server && strings bin/server.exe | grep -c evinha-6fc89`
      devolve `0`** — a prova empírica de que o binário do servidor não ganhou capacidade de
      produção, que é a pergunta 4 do `Architect.md` §Riscos e só o linker responde (R2-F4).
      Done: os comandos verdes e as duas verificações registradas.
