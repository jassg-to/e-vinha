# Critic Review: Importador com fonte Google Sheets

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica, verificada contra o código de `develop` (3c9e9f4).
> Round 2 = fresh-eyes adversarial por agente independente.
>
> **Escopo mantido fechado:** a migração total (Q7=(c), AD-058), o risco aceito de atomicidade (P1) e
> o pacote genérico `internal/googlesheets` (AD-059) **não foram reabertos** — são decisão da dona.
> A 4ª planilha (histórico adicional de membros) está **fora de escopo** e não foi considerada.

## Incremento AD-071 (só a primeira aba do Almoço) — harden de 2026-09-27

> **Veredito: aprovado para implementar, condicionado à confirmação da dona sobre o R13 corrigido.**
>
> Harden **só do incremento** (`Analyst.md` §Mudança de requisito 2026-09-27, `Delta.md` §Mudança
> 2026-09-27, `Architect.md` §D15 + R13/R14, `tasks.md` Passos 24a-29). A spec estava em S3
> (Passos 1-24 implementados), mas nenhum passo do incremento tinha começado. Por isso o harden
> ficou restrito a ele e não tocou nada já implementado. As rodadas de 2026-09-12 abaixo continuam
> autoritativas para os Passos 1-24.

### Round 2 (fresh-eyes) — findings

Agente independente (opus, contexto zero, instruído a não repetir o Round 1 nem reabrir as decisões
da dona). Achou **1 blocker, 4 warnings e 6 notes** que o Round 1 perdeu. Todas as afirmações
foram conferidas no código antes de aplicar. Nenhuma exige redesign.

O padrão se repete (já registrado na Round 2 de 2026-09-12): o Round 1 corrigiu o texto de R13 em
três arquivos e **não repetiu a correção no quarto** (`STATE.md`, que ele mesmo tinha mandado
arrumar). E escreveu um critério de verificação ao vivo (`eventos: 1`) sem conferir o que o
`--simular` realmente imprime depois da `import-modular-por-fonte`.

#### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B1 | O bloco da AD no `STATE.md` (`:977-978`) ainda diz "a Barreira 5 impede uma segunda carga", o que contradiz o R13 corrigido. O Passo 24a só renumerava e movia. Depois do 24a o bloco ficaria **sem `**Onde:**`** (o que está nele é do AD-064), e o "Status" cita Passos 24b-29 | `tasks.md` Passo 24a reescreve consequência, status e Onde próprio; Passo 28 deixa de afirmar "texto já arrumado" |

#### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-W1 | **A verificação ao vivo do Passo 29 não verifica nada.** `just importar --simular` sem `--fonte` sai com exit 1 (`main.go:124-128`). No `--simular`, `Contagens` não tem `eventos` (`executar.go:538-545`; só `executor_almoco.go:118` incrementa, e só no `Escrever`) | Passo 29: `--fonte almoco`, e o critério passa a ser a linha única `aviso: almoco: aba "Setembro" aceita como evento de 2026-09-27` (`main.go:423`); Passo 28 explica isso no runbook |
| R2-W2 | O grep do gate (`abasPorConteudo` = zero) falharia pelos comentários de `fontes_test.go:227,249,278`, que o Passo 25 mandava deixar "intocados" | Passo 25 atualiza esses comentários (os testes continuam intocados); o grep do Passo 29 é explícito sobre `backend/` inteiro |
| R2-W3 | "Validar antes de ler linha de dado" (Delta, "Mantido") perdia o único teste que a provava (`almoco_test.go:397`, removido) | Architect §D15 testes; Passo 27: A1 inválido + lixo em E2/E4 → erro de A1 |
| R2-W4 | Comentários que ficariam falsos e não estavam listados: `executar.go:202-204` ("nomes vindos de ListarAbas", sem citar §D14, então o grep não acha) e o comentário de bloco `coordenada.go:39-41` | Passo 25 (executar.go) e Passo 26 (coordenada.go) |

#### Round 2 Notes

| ID | Finding | Decisão |
|----|---------|---------|
| R2-N1 | A tabela de propriedades do hash em §D8 (`:819`) ainda diz "ordem de abas → hash igual", o que é falso para o Almoço desde §D14. A §D4 (`:458`) cita só `fields=sheets.properties.title` | **Aplicado**: aviso em §D8; §D4 com os dois `fields` |
| R2-N2 | Uma conferência feita antes do deploy de AD-071 é recusada com "a planilha mudou desde o ensaio" (`conferencia.go:440`). A recusa é segura, mas a mensagem engana | **Aplicado**: Passo 28 põe no runbook "reensaiar depois de atualizar o binário" |
| R2-N3 | A mensagem de A1-fora-do-ano não comporta sentinela (A1 tem de ser serial numérico) | **Aplicado**: §D15 + Passo 27 afirmam que o serial `46388` não aparece no erro |
| R2-N4 | Uma aba de gráfico (`SheetType` `OBJECT`) como primeira visível dá 400 no `batchGet`, e a mensagem sai sem dica | **Não aplicado**: filtrar por tipo seria uma segunda regra que a dona não pediu. Registrado como risco residual em §D15 |
| R2-N5 | Nenhum documento diz como reverter | **Aplicado**: parágrafo "Rollback" em §D15 |
| R2-N6 | Detalhes: `fontes.go:330`→`:331`; são 12 call sites, não ~11; `current_step` deveria ser `24a`; o link de exemplo do runbook com `#gid=0` | **Aplicado**, menos o `#gid=0` (não é material: o gid não influencia a seleção, que vem de `ListarAbasVisiveis`) |

#### Round 2 sobrescreveu Round 1
- R1-B1 criou o Passo 24a só para renumerar e mover. R2-B1 amplia o passo para reescrever o
  conteúdo. Estado final: Passo 24a renumera, move **e** reescreve.

#### Riscos residuais (não verificáveis offline)
- A API real omite `hidden` nas abas visíveis. É plausível pelo `omitempty`, mas não foi testado ao
  vivo. O Passo 29 cobre, se houver aba oculta na planilha no momento.
- **Confirmação da dona sobre o R13 corrigido**: pré-condição ⛔ do Passo 24b.

### Round 1 (autocrítica, verificada contra o código de `develop` @ `2e630c1`)

**4 blockers, 5 warnings, 3 notes. Todas aplicadas.**

| ID | Sev | Finding | Aplicado em |
|----|-----|---------|-------------|
| R1-B1 | 🔴 | **Colisão de número de AD.** "AD-065" já é da `realtime-painel-admin` (commit `069fba6`, citada em `cmd/server/main.go`), e AD-066 a AD-070 são da `import-modular-por-fonte`. O `STATE.md` ficou com dois `### AD-065`. Próxima livre: AD-071 | Renumerada para **AD-071** em Analyst/Delta/Architect/tasks/status.json; `tasks.md` Passo 24a (novo) arruma o `STATE.md` |
| R1-B2 | 🔴 | **O bloco novo foi inserido no meio do AD-064 no `STATE.md`.** Entrou antes da linha `**Onde:**` do AD-064, então o "Onde" do AD-064 ficou pendurado no bloco novo | `tasks.md` Passo 24a: devolver o "Onde" ao AD-064, mover a AD-071 para depois da AD-070, cabeçalho → AD-072 |
| R1-B3 | 🔴 | **A premissa de R13 ficou velha.** "A Barreira 5 exige destino vazio, então não há segunda carga" deixou de ser verdade com AD-066 (implementada em 2026-09-24): toda carga reseta o módulo Almoço (`modulo.go:66-69` — `eventos`, `reservas`, `produtos`). Com AD-071, o destino **nunca** tem mais de um evento importado, e cada recarga apaga o anterior. A consequência para a dona é maior do que a descrita, e ela ainda não confirmou (as notas do `status.json` já marcavam R13 como pendente) | Analyst §Consequência, Architect §D15 + R13, Delta §MODIFICADO (bullet "Recarga do Almoço"). **Pré-condição ⛔ no topo do bloco AD-071 de `tasks.md`**: confirmação da dona antes do Passo 24b |
| R1-B4 | 🔴 | **`executor_almoco_test.go` não estava listado.** `TestExecutorAlmoco_Parsear_IndicePorReservaNaOrdem` monta 2 abas e afirma 2 eventos e `idxReserva={{0,1},{2}}`, e quebra com AD-071 | Architect §D15 (testes + Onde), `tasks.md` Passo 27 |
| R1-W1 | 🟡 | **O item de integração do Passo 27 está velho.** Não existe mais asserção de 6 datas: a `import-modular-por-fonte` reescreveu `importacao_integration_test.go`, e o Almoço usa `fonteAlmocoSimples` (uma aba, Setembro, `:63-75`), já compatível | Architect §D15 testes; Passo 27 ("sem mudança esperada") |
| R1-W2 | 🟡 | `redacao_test.go` tem três pontos concretos que o Passo 27 não nomeava: `:115` (assinatura), `:145-152` (sanidade de aba pulada) e `:315` (`append` de `abasPuladasAlmoco` em `Recusas`) | Architect §D15 testes; Passo 27 |
| R1-W3 | 🟡 | **`FonteLida.Abas` vem de `encontradas`** (`fontes.go:331`). Com `ListarAbasVisiveis`, `Parsear` ainda receberia todas as abas visíveis, o que contradiz a tabela de §D15 ("só `[visiveis[0]]`") | Architect §D15 "Um interruptor só"; Passo 25 (com `soPrimeiraAba`, `Abas` vem das faixas; só no Almoço) |
| R1-W4 | 🟡 | **Dois interruptores podem divergir.** A escolha `ListarAbasVisiveis`/`ListarAbas` em `BuscarFonte` precisa usar o **mesmo** campo que `planejarBusca`. Essa escolha não tem teste unitário (`*Cliente` concreto), e `TestPlanejarBusca_Almoco_AbasExtrasAceitasSemErro` (`fontes_test.go:231`) precisa ser **reescrito**, não só acrescido | Architect §D15; Passo 25 (campo único `soPrimeiraAba`, teste nomeado; cobertura da escolha = Passo 29 ao vivo) |
| R1-W5 | 🟡 | **O runbook tem três trechos que descrevem AD-064 e o Passo 28 só mandava acrescentar**: §3 `:128-150` ("pulada e reportada", 15 dias, zero abas), a tabela de erros `:404` e os números esperados `:236-237` ("6 eventos … ~292 reservas"). Falta também dizer que a recarga apaga os eventos anteriores | Passo 28 reescrito, com linhas e validação por grep |
| R1-N1 | 🟢 | O teste "lixo nas abas 2+ não é lido" no nível de `ParseAlmoco` fica vazio: com a assinatura nova ela recebe um nome só. A garantia real está em `planejarBusca` + `Parsear` usando `Abas[0]` | Architect §D15 testes (a)/(b); Passo 27 (`executor_almoco_test.go` com segunda aba de lixo) |
| R1-N2 | 🟢 | A API omite `hidden` quando é `false` (`omitempty`). O fake de `cliente_test.go` precisa omitir o campo para provar que ausente = visível | Architect §D15; Passo 24b |
| R1-N3 | 🟢 | "Antes de qualquer escrita" é impreciso na execução real: `Parsear` roda depois do Passo 4 (a trava já foi gravada). O `defer` do Passo 4 libera a trava na falha, então o exit fica em 1 e nenhuma trava fica presa | Architect §D15 (texto precisado) |

**Verificado e correto (sem finding):** `SheetProperties.Hidden` existe; o exit code é 1 via
`finalizarErro`; `Parsear` roda antes do reset (Passo 10) e também no caminho `--simular`
(`executar.go:524`, `:538`); nenhum outro executor lê `FonteLida.Abas`; nenhum doc em
`docs/`/`.claude/conventions/`/`.claude/anti-patterns/` descreve o comportamento de aba do Almoço
(só o runbook).

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial, agente independente, contexto zero, com a instrução explícita de não
reabrir as decisões fechadas da dona (migração total/AD-058, risco aceito de atomicidade, AD-059) nem
considerar a 4ª planilha fora de escopo. Achou **2 blockers, 6 warnings e 3 notes** que o Round 1
perdeu. **Todas aplicadas**, e todas conferidas contra o código antes de aplicar.

**O padrão do que escapou ao Round 1 é nítido e vale registrar:** não houve erro de tese — houve
**varredura incompleta**. O Round 1 achou `redacao_test.go` (B2) e **não repetiu a varredura** para
os outros arquivos de teste, deixando `conferencia_test.go` (F1); corrigiu a ordem de execução (W1) e
**não conferiu se a lista de pré-checagens estava completa** (F2). Duas correções pela metade, do
mesmo tipo. É exatamente o blind spot que uma segunda janela existe para pegar.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| F1 | **`conferencia_test.go` não é nomeado por nenhum passo e não compila depois do Passo 13** — usa `HashArquivo` (`:27,31,35`), `HashesDosTresArquivos` (`:134`) e `MontarOpcoesProducao` com `caminhosAtuais` (`:160`). Pior que o não-compila: `TestMontarOpcoesProducao_RecalculaHashesDosArquivosDeAgora` (`:121-176`) é o **único** teste da propriedade "a Barreira 3 usa os hashes de AGORA". Com snapshots, quem captura "agora" vira `cmd/importar`, que não tem teste — e **I5 não substitui** ("não toca disco" ≠ "captura o estado atual"). A migração removeria cobertura de uma barreira **sem dizer** | `Architect.md` §Arquivos a modificar (linha nova), §Plano de testes (**I5b** novo), §Riscos **R12** novo; `tasks.md` Passo 13 |
| F2 | **A pré-checagem do passo 0 (correção R1-W1) ficou pela metade** — faltou a recusa de `--guardas-de-data` na forma coletiva, que vale incondicionalmente em `--producao` nos **dois** caminhos (`AbrirProducao:140-145`, `AbrirProducaoParaSimular:256-261`) e hoje aborta antes de qualquer leitura. Sem ela, `--producao --guardas-de-data=suspender` volta a **baixar as três planilhas de dado pessoal real antes de falhar** — a mesma regressão que W1 corrigiu | `Architect.md` §D9 (item novo + regra de completude); `tasks.md` Passo 15 |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| F3 | **A premissa factual do R1-W5 é falsa.** `.env.example` não tem "só" vars do servidor: tem `FIRESTORE_EMULATOR_HOST`/`FIREBASE_AUTH_EMULATOR_HOST` (`:36-37`) e, decisivo, `# GOOGLE_APPLICATION_CREDENTIALS=/path/to/service-account-key.json` (`:44`) — **precedente exato** de caminho de credencial comentado. A decisão (bloco só-comentário) sobrevive; o argumento foi refeito sobre o fato | `Architect.md` §Contrato de CLI |
| F4 | **O rótulo `arquivo` das coordenadas ficou indefinido.** `executar.go:302,313,319,324` passam `"almoco.xlsx"` etc., que viram `Coordenada.Arquivo` e aparecem no relatório (`relatorio.go:211,256`) e em toda mensagem de `ResolverColunas`. Renomear só as chaves de `fontes` produziria: Firestore diz `almoco`, relatório diz `almoco.xlsx`, arquivo que não existe mais | `Architect.md` §Modelo de dados (subseção nova, com a decisão e a distinção rótulo × parsing); `tasks.md` Passo 12 |
| F5 | **"Duas mensagens de erro" não existem** — há **uma** (`producao.go:178-182`, com "quatro arquivos" *e* "o CSV") mais **dois comentários de doc** obsoletos (`:54` "3 planilhas", `:74` "quatro arquivos") que se contradizem a cinco linhas de distância | `Architect.md` §D11 (item 3 novo); `tasks.md` Passo 14 |
| F6 | **O invariante de índice de §D3 cobria linha e esquecia coluna.** `ResolverColunas` (`planilha.go:75`) e `atendimento.go:273,316` derivam a **letra** da coluna de `i+1`: toda faixa precisa começar em **A**, não só na linha 1. Faixa deslocada não daria erro — leria a coluna errada | `Architect.md` §D3 |
| F7 | **Números de §D1 errados** (o `Analyst.md` estava certo; §D1 regrediu ao recontar): `GetRows` tem **7** sítios (`planilha.go:55`, `atendimento.go:87,261`, `membros.go:151,212,327`, `almoco.go:156`), não 6 — e as linhas citadas não existiam. `GetSheetList` é `:114`, não `:112` | `Architect.md` §D1 |
| F8 | **Contagem de fixtures errada** (inclusive na minha própria correção do R1-B2, que dizia "5 fixtures"): são **13 sítios de `excelize.NewFile` em 6 arquivos** | `Architect.md` §Riscos R8 |

### Round 2 Notes (aplicadas)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| F9 | O cabeçalho do `.gitignore` afirma _"As duas camadas abaixo são a única proteção que existe hoje"_ — o Passo 17 acrescenta a terceira e não mandava corrigir a frase | `tasks.md` Passo 17 |
| F10 | `scripts/no-planilhas.mjs --area` **já** recusa qualquer arquivo sob `dados-reais/`, "QUALQUER extensão — inclusive .md, .json" (`:19-24`). A camada 3 agrega valor **fora** de `dados-reais/`; §D6 não reconhecia a proteção existente e a subestimava | `Architect.md` §D6 |
| F11 | `justfile:104-109` afirma que sem `--raiz` "a ferramenta procuraria as planilhas em `backend/dados-reais/`" — obsoleto; e o `justfile` estava na lista "não tocados, **e é afirmação**" | `Architect.md` §Arquivos a modificar + §Não tocados; `tasks.md` **Passo 19b** novo |

### Round 2 sobrescreveu Round 1

- **F3 × R1-W5.** A **decisão** do Round 1 (bloco só-comentário no `.env.example`, nada em
  `config.Load()`, nada nos GitHub Environments) **foi mantida** — Round 2 explicitamente a endossa.
  O que Round 2 derrubou foi o **argumento**: eu afirmei que o arquivo continha apenas vars do
  servidor, e ele contém um caminho de credencial comentado (`:44`). Estado final: mesma decisão,
  justificativa reescrita sobre o fato verificado, com a correção marcada no texto. Deixar o
  argumento falso de pé seria pior que o erro original — é o tipo de premissa que alguém cita depois.
- **F8 × R1-B2.** A correção do Round 1 ("são 5 fixtures, não 4") estava certa na direção e errada no
  número. Estado final: 13 sítios em 6 arquivos, enumerados.
- **F7** corrige números que a Fase 2 introduziu e que o Round 1 **não conferiu** — eu validei a
  completude da tabela (que `GetCellType` era comentário) sem recontar as linhas dela.

Nenhuma finding do Round 2 exigiu redesenho, e nenhuma reabriu decisão da dona. As duas blockers são
varredura e completude; as warnings são texto, número e uma decisão pequena (F4) que ninguém tinha
tomado.

### Round 2 — riscos residuais

- O que depende da **planilha viva** (V2, o marcador do Passe) e da fonte do módulo pinado: o Round 2
  não pôde verificar e aceitou a verificação do Round 1 (escopos default, ordem dos `ValueRanges`) —
  as duas foram conferidas por mim direto no `$GOMODCACHE`, com citação de linha.
- Round 2 não leu o bloco `export` do topo do `justfile` e deixou em aberto se `just` repassa
  `EVINHA_CREDENCIAL_GOOGLE_SHEETS`. **Verificado depois:** o `justfile` exporta **só** as duas vars
  de emulador (`:7-8`), e `just` herda o resto do ambiente — a credencial atravessa. Registrado em
  §Arquivos a modificar e no Passo 19b.

---

## Round 1 (autocrítica) — findings

Método: cada afirmação carregada do `Architect.md` foi conferida contra o código real
(`internal/importacao`, `internal/carga`, `cmd/importar`), contra as convenções
(`.claude/conventions/testing.md`), contra o runbook, contra o `go.mod` e contra a **fonte do módulo
pinado** `google.golang.org/api@v0.280.0`. Nenhuma finding abaixo é inferida do próprio documento.

**4 blockers, 6 warnings, 6 notes — todas aplicadas.**

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| B1 | **`FontesLidas` não consegue montar o documento que §Modelo de dados exige.** A struct de §D9 carregava `Planilha` + `Hashes map[string]string`, mas o campo `fontes` de `importacoes/{id}` exige `hash`, `planilhaId` e `lidoEm` **por fonte**. `planilhaId` nunca chegava a `Executar`, e `LidoEm()` é método do `Snapshot`, que um campo tipado como `Planilha` não expõe (nem deve). O coder bateria nisso no Passo 12 e improvisaria contrato no meio da implementação | `Architect.md` §D9 (tipo `FonteLida` novo + `FontesLidas.Hashes()`), §Modelo de dados; `tasks.md` Passos 11 e 12 |
| B2 | **`redacao_test.go` ficou fora das duas listas de migração.** Constrói **três** `excelize.NewFile` (`:40`, `:69`, `:116`) e chama os três parsers — **não compila** depois do Passo 6. Não estava em `tasks.md` Passo 10 nem em §Arquivos a modificar. É o teste que o próprio arquivo marca como _"NÃO PODE SER AFROUXADO: se falhar, o vazamento é real"_ — a prova de "coordenada, nunca conteúdo" | `Architect.md` §Arquivos a modificar (linha nova), §Plano de testes I8, §Riscos R11; `tasks.md` **Passo 10b novo** |
| B3 | **Teste I7 posto no conjunto sem emulador, mas `Executar` toca Firestore mesmo em `--simular`.** `executar.go:265-270` chama `verificarAlvo(ctx, sondaFirestore{fs: client}, destino)` também quando `Simular: true` — a simulação não cria o doc, mas **lê o alvo**. Um teste de `Executar` num arquivo de unitários é o anti-padrão `emulator-skip-everywhere` que `testing.md` §1 proíbe nominalmente ("apareceu em 4 rounds de eval"; coverage aparente cai de ~65% para ~17% **sem sinal de erro**) | `Architect.md` §Plano de testes (nota nova + linha I7); `tasks.md` Passos 12 e 16 |
| B4 | **A ordem de iteração do hash de §D8 era impossível de implementar como escrita, e o erro provável é catastrófico.** O texto dizia "na ordem declarada (a lista de §D5)", mas `Snapshot.Hash()` vive no pacote genérico, que **não conhece §D5** (§D2/AD-059). Sem ordem definida, a implementação natural é iterar o mapa de células — e **ordem de mapa em Go é aleatorizada por execução**: o hash mudaria a cada rodada, a Barreira 3 recusaria **toda** execução real e o id determinístico deixaria de ser determinístico. Faltava também dizer que `LidoEm` **não** entra no digest (é campo do `Snapshot`; um hash sobre a struct o incluiria e nenhuma conferência jamais bateria) | `Architect.md` §D8 (3 proibições explícitas), §D2 (contrato de `Abas`/`DeMatriz`); §Plano de testes G8; `tasks.md` Passo 4 |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W1 | **A ordem nova de §D9 regride a proteção de produção e a de privacidade.** Hoje `main.go:139` roda as Barreiras 1-2 (`AbrirProducaoParaSimular`) **antes** de ler qualquer arquivo, e `main.go:102-104` pede a frase do `--nuvem` **antes** de conectar. Com a busca movida para antes do destino e nada no lugar, um `--producao` num shell com `FIRESTORE_EMULATOR_HOST` setada — **o engano que a Barreira 1 existe para pegar** — passaria a **baixar as três planilhas de dado pessoal real antes de falhar**; e o `--nuvem` perderia a chance de abortar antes de o dado cruzar a rede | `Architect.md` §D9 (**passo 0**: pré-checagens locais, sem rede e sem dado, que *não substituem* nenhuma barreira); `tasks.md` Passo 15 |
| W2 | **`Planilha.Abas()` fica sem chamador de produção — e é uma porta aberta para o bug que §D5 mata.** §D1 derivou o terceiro método do único sítio de `GetSheetList()` (`almoco.go:112`), mas §D5 **elimina esse sítio** (`ParseAlmoco` recebe a lista; a descoberta vira `Cliente.ListarAbas`, antes do `batchGet`). Manter `Abas()` no tipo que os parsers enxergam convida a reescrever `for _, aba := range p.Abas()` — exatamente o laço que corrompe com `anoCarga2026` | `Architect.md` §D1 (interface cai para **2 métodos**, com o porquê), §D2 (`Snapshot` mantém `Abas()`); `tasks.md` Passo 6 |
| W3 | **A mensagem da Barreira 3 passa a acusar a pessoa errada.** O texto atual afirma _"alguém editou a planilha ou o CSV depois da simulação"_. Com hash de **snapshot**, o digest depende também do código que leu: recompilar entre a conferência e a execução (lista de abas, regra de conversão) muda o hash sem ninguém tocar na planilha. Como o Passo 14 já reescreve essas duas mensagens, o conserto é grátis | `Architect.md` §D11; `tasks.md` Passo 14 |
| W4 | **G10 cobriria só metade do vazamento.** `googleapi.Error.Error()` tem **dois** ramos (verificado em `googleapi.go:94-110`): com `Errors`/`Message` vazios imprime `.Body`; caso contrário imprime `.Message` **e** `.Details` serializados em JSON. O teste plantava sentinela só em `.Body` | `Architect.md` §Plano de testes G10 (sentinela nos **quatro** campos) |
| W5 | **`.env.example` quebraria o precedente e criaria uma armadilha.** `EVINHA_CREDENCIAL_PRODUCAO` **não está** no arquivo (só vars do servidor: `FIREBASE_PROJECT_ID`, `FRONTEND_ORIGINS`, `PORT`, `CORS_PREVIEW_PREFIX`). Listar só a irmã nova cria assimetria bem onde §D7 trabalha para manter as duas distintas; e `.env` é lido pelo `cmd/server`, **não** pelo `cmd/importar`, então uma linha comentada convida a descomentá-la onde ela não faz efeito | `Architect.md` §Contrato de CLI (bloco **só de comentário**, nomeando as duas + "nada em `config.Load()`, nada nos GitHub Environments"); `tasks.md` Passo 18 |
| W6 | **`Março` em NFC vs NFD derruba a guarda de abas com uma mensagem indepurável.** A comparação é byte a byte e `ç` tem duas formas Unicode visualmente idênticas. Uma constante **digitada à mão** num editor que normaliza diferente do Sheets faz a guarda recusar dizendo que `"Março"` não é `"Março"` | `Architect.md` §D5 (copiar de `ListarAbas`, nunca redigitar; `%+q` no diagnóstico; normalização na comparação considerada e recusada), §Riscos R10; `tasks.md` Passos 7 e 11 |

### Round 1 Notes (aplicadas)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| N1 | §D3 é completa em **tipos** (`string`/`float64`/`bool`/`nil` é tudo que o `encoding/json` sem `UseNumber()` produz), mas faltava uma **classe de valor**: célula em erro (`#REF!`, `#N/A`) volta como `string` com esse texto. Deve atravessar intacta e morrer no parser de valor — **não** virar `""`, que trocaria recusa visível por linha silenciosamente vazia | `Architect.md` §D3 |
| N2 | `OpcoesExecucao.Raiz`/`Dados` ficam **mortos**: o único uso em `Executar` é `resolverContraRaiz(opts.Raiz, opts.Dados)` (`:236`) para montar os caminhos `.xlsx`. `cmd/importar` já tem `resolverContraRaizCLI` | `Architect.md` §D9; `tasks.md` Passo 12 |
| N3 | Os comentários de `celulaCrua` (`:21-26`) e `normalizarData` (`:107-112`) descrevem `RawCellValue`/`excelize.GetCellType`, mecanismos que saem — o arquivo passaria a documentar o que não existe | `Architect.md` §D1; `tasks.md` Passo 6 |
| N4 | `excelize` está hoje no bloco **`// indirect`** (`go.mod:50`) apesar de ser import direto. Um `go mod tidy` pós-migração **move a linha para o bloco direto** — diff esperado, não regressão. Nenhum gate de CI roda `tidy` (workflows rodam `go vet` + `go test -p 1`) | `Architect.md` §Arquivos a remover; `tasks.md` Passo 24 |
| N5 | A camada 3 do `.gitignore` deve entrar **logo depois da camada 2**, não no fim do arquivo entre regras de editor e de OS — as três camadas são um argumento que se lê junto | `tasks.md` Passo 17 |
| N6 | Assimetria que parece incoerência e não é: o Atendimento **deriva o ano do nome da aba** (`anoDoNomeDaAba`, regexp `\d{4}`), o Almoço não (data vem de `B1` + `anoCarga2026`). É por isso que a guarda de abas é mais crítica no Almoço — a rigidez de §D5 está no lugar certo | `Architect.md` §D5 |

### Verificações que fechei — V1, V3 e V4 saem da lista

Contra a planilha **viva**, via API, com o acesso já concedido (2026-09-12). Só nomes de aba —
contrato de integração, não conteúdo; nenhuma célula foi lida ou transcrita:

- **V1 ✅** as 5 abas do Almoço são `Maio`, `Abril`, `Março`, `Fevereiro`, `Janeiro` → entram em §D5 e
  em `abasLidasAlmoco2026`. O Passo 7 deixa de nascer com `TODO`.
- **V3 ✅** `Payment  History` tem mesmo **dois espaços** — a hipótese do `Analyst.md` de ser artefato
  do export `.xlsx` está descartada, e `membros.go:14` está certo. O "primeiro tropeço esperado" não
  vai acontecer.
- **V4 ✅** `Form Responses 1` e `Master member list` existem com esses nomes.
- Achado junto: o Atendimento tem **quatro** abas — `AF 2025`/`Passe 2025` além das duas de 2026 —
  já registradas em §D5 como **toleradas** (a Fase 2 as incorporou).

**Resta V2** (o marcador do Passe é `1` ou checkbox — R1), **V5** e **V6**. V2 é a única que depende
de olhar conteúdo, e só a primeira `--simular` responde.

### Os 4 pontos que o Architect pediu para atacar primeiro

Respondidos um a um em `Architect.md` §Pontos que peço ao Critic para atacar primeiro. Resumo:

1. **§D8 reconstrói mesmo a Barreira 3?** **Sim — a tese se sustenta**, e o ganho é maior do que o
   documento reivindicava (hoje a conferência hasheia em `main.go:155` **depois** de `Executar` ter
   parseado; a janela existe nas duas pontas). Os furos achados (B4) são de **especificação do
   hash**, não da tese.
2. **Tabela de §D3 completa?** Sim em tipos; faltava a classe "célula em erro" (N1).
3. **Lista de abas como constante — rigidez demais?** Não: o Almoço é a única fonte sem ano no nome
   da aba, então é exatamente ali que uma aba nova importaria com ano errado em silêncio (N6).
4. **Interface de 3 métodos suficiente?** Suficiente — e **grande demais**: `Abas()` sobra e é
   perigoso (W2). `Celula`+`Linhas` cobrem os ~40 sítios, inclusive os dois usos não óbvios de
   `GetRows` (contagem de linhas em `almoco.go:156`; `numColunas := len(cabecalho[2])` em
   `atendimento.go:272`, que depende de linhas **raggadas** — a API entrega assim).

### Suposições do Architect que VERIFIQUEI serem verdadeiras

- `sheets.NewService` aplica **cinco escopos default**, incluindo `drive` e `spreadsheets` (ambos de
  escrita), *prepended* para que escopo explícito vença — `sheets-gen.go:124-133`. §D7 está certo, e
  `option.WithScopes(sheets.SpreadsheetsReadonlyScope)` é mesmo obrigatório.
- `googleapi.Error.Error()` imprime `.Body` cru (`"got HTTP response code %d with body: %v"`) quando
  `Errors` e `Message` estão vazios. §D10 está certo (e W4 o completa).
- `google.golang.org/api v0.280.0` é dependência **direta** (`go.mod:11`) e `sheets/v4` existe no
  módulo baixado. Nenhuma dependência nova.
- `ResolverColunas` casa coluna por **texto de cabeçalho**, nunca por posição (`planilha.go:54-94`);
  e já recusa a aba nomeando-a quando a linha de cabeçalho não existe — o edge case "aba existente e
  vazia" do `Analyst.md` **já está coberto** pelo código atual.
- `colunasDaAba` lê **só `linhas[0]`** de `Form Responses 1` (`membros.go:314-338`) — logo
  `Faixa{LinhasIniciais: 1}` é suficiente e nenhum dado pessoal dessa aba trafega.
- `AD-057` é mesmo a última AD de `specs/STATE.md` — a numeração 058/059 está livre.
- Todas as seções do runbook citadas na tabela §Runbook existem (§2, §3, §4, §5, §6, §7, §7.2, §7.3,
  §7.6, §10, §11).
- `just importar` repassa o ambiente do shell, então `EVINHA_CREDENCIAL_GOOGLE_SHEETS` exportada uma
  vez atravessa a recipe; `--raiz {{justfile_directory()}}` faz `<raiz>/dados-reais/fontes.json`
  resolver certo mesmo com o `cd backend` da recipe.
- `excelize.GetCellType` no grep de `planilha.go:108` é **comentário**, não uso — a tabela de §D1
  está completa.

### Riscos residuais (não verificáveis offline)

- **V2** — o marcador do Passe (`"1"` vs checkbox). Só a primeira `--simular` responde. R1 segue Alta.
- **O escopo read-only efetivo do token** — não observável em teste unitário (já era decisão do
  Architect: revisão de código + verificação manual, V6).
- ~~Ordem dos `ValueRanges` do `batchGet`~~ — **verificada e confirmada** no módulo pinado
  (`sheets/v4/sheets-gen.go:1564-1566`, literal: _"The order of the ValueRanges is the same as the
  order of the requested ranges"_). A afirmação de §D4 está certa e o casamento por índice é
  legítimo. Fica só a guarda barata acrescentada ao Passo 5: afirmar
  `len(ValueRanges) == len(faixas)` e falhar ruidosamente se não bater — custa uma linha e converte
  uma suposição correta numa suposição **checada**.
