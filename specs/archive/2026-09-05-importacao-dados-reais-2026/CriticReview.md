# Critic Review: Importação de dados reais 2026

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica.
> Round 2 = fresh-eyes adversarial por agente independente.
>
> **Foco obrigatório desta fase** (`tasks.md` §topo, `Architect.md` §Riscos): a superfície de
> escrita em produção, desenhada em 2026-09-04 na mesma sessão em que a dona pediu a reversão
> de escopo, sem nenhuma revisão adversarial antes desta.

---

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial, por agente independente com contexto zero, focado na superfície de
produção. Achou **3 blockers, 7 warnings e 4 notes** que a Round 1 perdeu. Todas aplicadas.

Veredito do agente: _"O caminho de teste está sólido; o caminho de produção não está pronto
para codar."_ Depois das correções abaixo, está — o desenho das seis barreiras **não caiu**,
mas quatro seções e nove passos foram reescritos.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| **R2-F1** | **A forma canônica da Round 1 suspendia erros que não são a guarda.** `ValidateSessionDate` (`atendimento/passe_service.go:30-46`) valida **formato** e propaga erro de infra de `walkinWindowFloor`/`todayToronto` **antes** de chegar à comparação de janela; `checkEditWindow` (`almoco/produto_service.go:266-274`) devolve o erro de `editWindowFloor()` antes de `ev.Date < floor`. Envolver `err != nil` — que foi exatamente o que R1-B1 mandou fazer — faz a guarda suspensa **gravar um `Passe` com data ilegível**. Verificado nos dois corpos | `Architect.md` §D4: a seção "Forma canônica" passou a ter **duas** regras (ordem **e alcance**), com tabela da forma exata em cada um dos quatro sítios e o bloco de código de `validarSessionDate` (fachada exportada intacta, delegando para a versão com política); `tasks.md` passos 8b, 11, 12 |
| **R2-F2** | **Dois processos concorrentes em produção escrevem os dois** — a pergunta que a Round 1 deixou explicitamente aberta, respondida com "não fechava". A Barreira 5 é consulta-e-decide fora de transação e o `--conferido` vale 60 min sem ser consumido. **AD-048 já registra a lição literal:** "consultar-e-criar dentro da tx não fecha a corrida — a transação trava o que a consulta devolveu, nunca a ausência" | `Architect.md` §D3, bloco novo "A Barreira 5 é consulta-e-decide": verificação de alvo vazio + `tx.Create` do doc de `importacoes` com **id determinístico** (`sha256` das 4 entradas + destino) na **mesma** transação. Substitui a escrita de início que §D7 já exigia — troca `Set` por `Create` e id auto por id derivado; §D7 atualizado; `tasks.md` passo 30 |
| **R2-F3** | **O passo 31b (criado pela Round 1) pedia teste sem emulador para código que faz I/O Firestore, sem definir o seam.** `verificarAlvo`/`estadoAntes` precisam de `*firestore.Client` concreto, `Limit(1)` e `Collections(ctx)` — nada mockável. Sem decidir agora, a barreira que "segura o peso" volta a ficar sem teste: a recorrência literal de R1-B4, dentro da própria correção de R1-B4 | `Architect.md` §Plano de testes, bloco novo "O seam que torna as Barreiras 5 e 6 testáveis sem emulador": interface `SondaDeAlvo` de **duas** perguntas, `sondaFirestore` como adaptador fino sem decisão, `verificarAlvo` carregando toda a decisão e testada com fake de struct — sem bufconn; `tasks.md` passos 30 e 31b |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| **R2-F4** | **"Binário byte-idêntico" (§D1) era falso.** Seis arquivos de `almoco`/`atendimento` mudam e `carga.Politica`/`De`/`Suspensa` passam a ser alcançáveis de `cmd/server`. Só `AbrirProducao`/`projetoProducao` são inalcançáveis — e **nenhum passo verificava isso** | `Architect.md` §D1 reescrito: a afirmação correta é "não ganha capacidade de produção", verificável em vez de assumível; `tasks.md` passo 41 ganhou `strings bin/server.exe \| grep -c evinha-6fc89` == 0, que é a resposta empírica à pergunta 4 do §Riscos |
| **R2-F5** | **O contador da compensação infla por retry de transação.** `checkEditWindow` roda **dentro** do closure de `RunTransaction` em 9 dos 12 sítios (verificado em `SetCheckin`, `reserva_service.go:620-626`); o closure reexecuta sob contenção e `Suspensa` notifica N vezes pela mesma linha. O relatório publica isso como "quantas linhas a guarda teria recusado" | `Architect.md` §D4, "Compensação obrigatória": o `Observador` acumula `map[string]map[Coordenada]struct{}` e o relatório imprime a **cardinalidade do conjunto**, não a contagem de avisos — idempotente sob retry; `tasks.md` passo 31b |
| **R2-F6** | **A suspensão era bidirecional.** `BR-AF-AGD-004` (`atendimento/service.go:507`) e `BR-AF-PSS-011` (`passe_service.go:41`) recusam `Date > today` **no mesmo `if`** que recusa o passado. Suspender passava a aceitar data **futura**, inclusive em produção; a carga só precisa do passado | `Architect.md` §D4, bloco "Por que o limite futuro nunca é suspensível" + a tabela por sítio; `tasks.md` passos 11 e 12, com teste explícito de data futura recusada sob guarda suspensa |
| **R2-F7** | **`--simular` × doc `importacoes`.** §D7 e o passo 30 mandavam gravar o doc "logo após a verificação de alvo vazio", sem ressalva; §Contrato de CLI dizia que `--simular` não escreve nada. Em `--producao --simular` isso decidia se a conferência deixa rastro no banco real | `Architect.md` §Contrato de CLI (linha de `--simular`) e §D7: **não escreve documento nenhum em `--simular`, em nenhum destino**; o rastro de uma simulação é o arquivo em `<dados>/relatorios/`; `tasks.md` passo 30 |
| **R2-F8** | **`s.cargaAutorizada` não tinha passo.** §D4 dizia que `DefinirPoliticaDeData` marca a flag que habilita `SetCheckinEm`; os passos 6 e 9 não a mencionavam — só o 409 negativo era testado | `tasks.md` passos 6 (a flag é setada) e 9 (teste dos **dois** lados: 409 sem token, passa com token) |
| **R2-F9** | **Os testes de `carga` rodam com a var de emulador exportada.** `justfile:7-8` exporta `FIRESTORE_EMULATOR_HOST` para **toda** recipe, `just test` incluída. Sem manipulação explícita, "recusa sem `FIRESTORE_EMULATOR_HOST`" nunca exercita a ausência e a Barreira 1 passaria **pelo motivo errado** | `Architect.md` §R13 (novo); `tasks.md` passos 4 e 4b |
| **R2-F10** | **`godotenv` indefinido para `cmd/importar`.** `cmd/server/main.go:26` faz `godotenv.Load()` e `.env.example` distribui `FIRESTORE_EMULATOR_HOST=localhost:8080`. Espelhar o irmão faria todo `--producao` rodado de `backend/` morrer na Barreira 1 — falha segura, mas inexplicável para quem opera | `Architect.md` §R13 (novo): **`cmd/importar` não carrega `.env`**, e a razão fica escrita; `tasks.md` passo 33 |

### Round 2 Notes

- **R2-F11** — §R11 estava **errado**: `.gitignore:49-50` já cobre `*-service-account*.json` e
  `service-account*.json`. **Aplicado** — §R11 corrigido, e a pergunta em aberto ("vale
  acrescentar `*.json` ao gate?") fechada com **não**: o buraco residual é só uma credencial
  com nome fora do padrão e fora de `dados-reais/`, e para esse caso o `gitleaks` é a camada certa.
- **R2-F12** — `specs/STATE.md:8` diz "Próxima entrada disponível: AD-051, B-002, **L-015**",
  mas AD-050 e L-014/L-015 já existem como seções. **Aplicado** — passo 39 passa a mandar
  atualizar o header junto.
- **R2-F13** — Precedente não comparado: `membros.Service` recebe `now func() time.Time`
  (AD-040) exatamente para tornar guarda de data testável. **Reconhecido, não aplicado.** As
  duas resolvem problemas diferentes: injetar o relógio move a fronteira do tempo para o teste;
  `Politica` decide **por BR** se a guarda vale, e precisa aparecer no relatório e no documento
  de execução. Um `now` injetado não conta o que teria recusado. Registrado para que a
  comparação não precise ser refeita.
- **R2-F14** — Subcoleção órfã escapa da Barreira 5: `Collections(ctx)` lista só a raiz, e
  `Limit(1)` em `eventos` não vê `eventos/{id}/reservas` de pai apagado. **Aplicado como risco
  declarado** — `Architect.md` §R14 (novo). Estado só alcançável por deleção manual parcial;
  não vale o custo de varrer.

### Round 2 sobrescreveu Round 1

Uma vez, e é a finding mais importante das duas rodadas.

- **R1-B1 mandou tirar o desvio de `BR-ACL-014` de dentro de `checkEditWindow` e levá-lo aos 12
  sítios de chamada**, na forma `if err := s.checkEditWindow(ev); err != nil && !Suspensa(...)`.
  Foi aplicado no `tasks.md` passo 8b.
- **R2-F1 contradisse**, e tem razão: `checkEditWindow` devolve o erro de `editWindowFloor()`
  antes de comparar a data, então `err != nil` engole falha de infra junto com a recusa de
  guarda. A Round 1 consertou a **ordem** dos operandos e, ao consertá-la, ampliou o **alcance**
  da suspensão — trocou um bug de contagem por um bug de correção.
- **Estado final:** o desvio volta para **dentro** de `checkEditWindow` (que era onde o
  Architect original o punha), depois do `if err != nil`, envolvendo só `ev.Date < floor`. Os 12
  sítios de chamada ficam inalterados. A disciplina de ordem da Round 1 **fica** — ela continua
  valendo, e agora acompanhada da regra de alcance. As duas regras estão juntas em §D4 porque
  aplicar uma sem a outra produz um defeito em cada direção.

---

## Round 1 (autocrítica) — findings

Passe adversarial pelas lentes do `sdd-critico`, com verificação pontual do código onde a
afirmação do spec era checável (`grep`/`sed` sobre `backend/internal/`, `.gitignore`,
`justfile`, `lefthook.yaml`, `firestore.rules`, `docs/business-rules/`).

**6 blockers e 7 warnings.** Três dos blockers são do foco obrigatório (produção); os outros
três são de mecanismo — e um deles (R1-B1) teria apagado em silêncio a compensação que o
`Analyst.md` §Regras declara obrigatória, sem quebrar nenhum teste que o spec previa.

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| **R1-B1** | **A compensação obrigatória não funcionava com a forma escrita.** §D4 dava duas formas do desvio, e as duas estavam erradas. A da linha 481 (`if !Suspensa(BR) { …check… }`) conta uma vez por linha **processada**, não por linha que a guarda teria recusado. A da linha 522 (`if !Suspensa(BR) && <condição>`) é pior: o Go curto-circuita o `&&`, então com a guarda suspensa `!Suspensa` é `false` e **`<condição>` nunca é avaliada** — exatamente o contrário do que a mesma seção afirma ("a condição continua sendo avaliada mesmo quando suspensa"). O contador ficaria em zero e o relatório afirmaria que a suspensão não custou nada, que é a cegueira que a compensação existe para impedir | `Architect.md` §D4, bloco novo "Forma canônica do desvio — a ordem dos operandos é correção, não estilo" (condição primeiro, `&& !Suspensa` depois, com os dois anti-exemplos nomeados); §D4 "Compensação obrigatória" reescrita; `tasks.md` passos 7, 8b, 11, 12 |
| **R1-B2** | **`Politica.Suspensa` entraria em panic no binário do servidor.** Com a forma corrigida de B1, `Suspensa` passa a ser chamada em produção **toda vez que uma guarda recusa** — e o `Observador` do zero value é `nil`. A primeira reserva recusada por janela de 90 dias derrubaria o servidor. O desenho original escondia isso porque a forma errada nunca chegava lá | `Architect.md` §D4, contrato de `Suspensa` reescrito no bloco de código (`Aplicar` → devolve `false` **sem tocar `obs`**; `Suspender` → notifica só se `obs != nil`); `tasks.md` passos 3 e 4 |
| **R1-B3** | **`DefinirPoliticaDeData(a *carga.Autorizacao, …)` não aceita o que `Abrir` devolve.** `Abrir`/`AbrirProducao` devolvem `Autorizacao` (interface); a assinatura pedia ponteiro-para-interface. Não compila sem `&`, e ponteiro-para-interface é anti-idiomático em Go — interface nil já é comparável a nil | `Architect.md` §D4, assinatura trocada para `DefinirPoliticaDeData(a carga.Autorizacao, p carga.Politica)`; `tasks.md` passos 6 e 10 |
| **R1-B4** | **A Barreira 5 estava em dois arquivos ao mesmo tempo e sem teste em nenhum.** §D3 e `tasks.md` passo 3b diziam que as seis barreiras vivem em `carga/producao.go` "na ordem"; §Abordagem (fase 1), §D7 e o passo 30 punham a verificação de alvo vazio em `importacao/executar.go`. Pior: nem o passo 4b nem a linha `carga.AbrirProducao` do §Plano de testes listavam teste de alvo não-vazio ou de `estadoAntes` — as dez asserções cobriam só as barreiras 1-4. **A única barreira que o próprio spec chama de estrutural ("é esta que segura o peso") era a única sem teste próprio** | `Architect.md` §D3, tabela nova "Onde cada uma mora" (5 e 6 são do orquestrador e valem nos três destinos; `producao.go` implementa quatro); §Plano de testes ganhou a linha "Barreiras 5 e 6 — `importacao.verificarAlvo`"; `tasks.md` passo 3b corrigido, passo 30 explicitado, **passo 31b novo** |
| **R1-B5** | **`--dados` e o relatório resolviam contra o CWD, e `just importar` roda com CWD em `backend/`.** Todas as recipes de backend do `justfile` fazem `cd backend &&`, e a recipe proposta em §D1 também. Então `dados-reais` viraria `backend/dados-reais/`. Duas consequências, a segunda pior: (1) a ferramenta não acha as planilhas onde a dona as pôs; (2) **`.gitignore:15` é `/dados-reais/`, ancorado na raiz** — `backend/dados-reais/` não cai na camada 1, e a camada 2 cobre `*.xlsx`/`*.csv` mas **não** `.md` nem `.json`. O relatório e o JSON de conferência nasceriam **versionáveis**, violando o `Analyst.md` §Comportamento ("todo artefato dentro da área ignorada") e reabrindo o vetor 3 do §Riscos de privacidade | `Architect.md` §D1 (flag `--raiz`, recipe com `{{justfile_directory()}}`, e as quatro regras de código que fecham o caso); §D8 (relatório derivado de `--dados`, recusa de escrita fora da árvore, checada em caminho absoluto); §Contrato de CLI (linha de `--raiz`); `tasks.md` passos 30, 33, 34, 37 |
| **R1-B6** | **O glob do lefthook impedia o script de ver o que ele foi escrito para recusar.** §D9 exigia que `no-planilhas.mjs` recusasse "**qualquer** arquivo sob `dados-reais/`, independentemente de extensão", mas o comando recebia `glob: "*.{xlsx,…,ods}"` — e o lefthook filtra `{staged_files}` pelo glob **antes** de invocar, pulando o comando inteiro quando nada casa. Um `credencial.json`, um `LEIA-ME.md` ou um relatório `.md` forçado com `git add -f` de dentro de `dados-reais/` nunca chegaria ao script. É exatamente o buraco que §R11 levanta para a credencial de produção | `Architect.md` §D9, dois comandos (`planilhas` com glob → `--extensao`; `area-de-dados` **sem glob** → `--area`), mais a ressalva sobre ordem não ser garantida por posição no YAML; `tasks.md` passos 1 e 2 |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| **R1-W1** | **A tabela "lista completa" de §D4 não era completa — a mesma classe de erro do §Achado, encontrada pelo mesmo método.** `UpdateEvento` (`almoco/service.go`) repete **inline** as checagens de `BR-ALM-EVT-002` (`:318-320`) e `BR-ACL-014` (`:336-341`) **sem chamar `checkEditWindow`** — então o grep pelo nome do helper não as via. `DeleteEvento` (`:412`) tem uma terceira. Nenhuma morde nesta carga (a ordem de escrita não chama `UpdateEvento` nem `DeleteEvento`), mas a afirmação de completude era falsa, e a consequência precisa estar escrita: numa execução com `BR-ACL-014` suspensa, a mesma BR fica suspensa num caminho e aplicada no outro | `Architect.md` §D4, tabela nova "As duas ocorrências que ficam de fora, e por quê" (as três ficam **sempre aplicadas**, com a razão); §R2 ganhou o registro e a lição de método: **grepar por `time.Now()`/`todayToronto()`/`*WindowFloor()`, nunca pelo nome do helper**; `tasks.md` passos 5 e 8b |
| **R1-W2** | **Nenhum passo atualizava `docs/business-rules/`.** As quatro BRs estão escritas como absolutas nos docs canônicos (`eventos.md:11`, `controle-de-acesso.md:103`, `agendamentos.md:21`, `passes-e-prescricoes.md:69` — "são rejeitadas pela API"). Depois desta feature existe um caminho de código em que não são, e `CLAUDE.md` §Camada canônica faz de `docs/business-rules/` a fonte para regra de negócio. Deixá-las sem nota é L-015 do lado da documentação | `Architect.md` §Arquivos a modificar (linha nova com as quatro BRs); `tasks.md` **passo 40b novo** |
| **R1-W3** | **O bootstrap do ator sintético é circular e nenhum passo o resolvia.** §D4 monta o `Principal` com `PessoaID: <id da Pessoa criada abaixo>`, mas criar essa Pessoa exige um `Principal`, e `pessoas.CreatePessoa` grava `CreatedBy: pr.PessoaID`. Sem a ordem declarada, ou o passo 30 improvisa, ou todo `createdBy` da carga sai vazio. _(Verificado que os gates passam: `pessoas.requireCatalogo` aceita a presença de qualquer um dos quatro papéis — `pessoas/service.go:84-96` — e nenhum service exige `PessoaID` não-vazio)_ | `Architect.md` §D4, bloco novo "A ordem do bootstrap" (4 passos; a Pessoa do ator é o **único** documento com `createdBy` vazio, e isso é honesto); `tasks.md` passos 30 e 32 |
| **R1-W4** | **A janela de 60 min não recusava conferência com idade negativa.** Comparação por idade sobre `time.Now()` local: um arquivo com timestamp no futuro (relógio ajustado, arquivo copiado de outra máquina) passava como "recém-gerado". Fecha os casos **não-adversariais** da pergunta 1 de §Riscos por uma linha | `Architect.md` §D3, Barreira 3 item 2; §Plano de testes; `tasks.md` passo 4b |
| **R1-W5** | **A ordem das barreiras deixava a digitação do desafio antes da checagem de alvo vazio.** A operadora digitava o desafio (4) e só então descobria que o alvo não estava vazio (5). Não é furo — nenhuma das seis escreve — mas treina a digitar o desafio como formalidade, que é o oposto do que a Barreira 4 existe para produzir | `Architect.md` §D3, ordem de execução passa a ser **1→2→3→5→6→4**, com a razão; `tasks.md` passo 37b (o runbook documenta as barreiras na ordem real) |
| **R1-W6** | **O "quase" da Barreira 5 era um furo real, e era a resposta às perguntas 2 e 5 de §Riscos ao mesmo tempo.** Cinco coleções não são o banco: um banco de produção **vivo** cujas cinco tivessem sido esvaziadas ainda teria `prescricoes`, `inscricoesServicoMensal`, `servicosMensais`, `audit`, `users` — e a carga entraria. A Barreira 6 **já listava** as coleções de topo; faltava agir sobre a lista | `Architect.md` §D3, bloco novo "O 'quase' que a Barreira 5 deixava aberto, e que agora fecha": em `--producao`, coleção de topo não-vazia fora de uma allowlist **constante de compilação** (`users`/`audit`/`importacoes`) aborta. O item "para a Fase 3 avaliar" do bloco de backup fica riscado e respondido; `tasks.md` passos 30, 31b, 37b |
| **R1-W7** | **Nada ligava o `Autorizacao` ao client, e §D7 exigia `destino` no documento.** O doc `importacoes` tem de gravar `destino` (`"emulador"`/`"test-evinha"`/`"producao"`), e o desenho não oferecia fonte para esse valor além de reler as flags — que é o padrão "o ambiente vota" que o `Analyst.md` §Regras proíbe. **O dado já estava dentro do token** (`destinoInterno() destino`); faltava só um acessor. Isso responde a pergunta 3 de §Riscos com "sim, e é barato" em vez de "vale considerar" | `Architect.md` §D3 (`carga.DestinoDe(a Autorizacao) string`, com as duas razões e a ressalva de que **lê, nunca decide**); §D4 (nota do `DefinirPoliticaDeData`); §Plano de testes (assert de coerência token × client); `tasks.md` passos 3, 4, 30, 31b |

### Round 1 Notes reconhecidas

- **R1-N1** — §Achado dizia `produto_service.go:265` e §D4 dizia `:266`; o `func` está em **266**
  (265 é o comentário). **Aplicado** — uniformizado em §Achado.
- **R1-N2** — `firestore.rules` **tem** um `match /{document=**}` (linha 65), mas é
  `allow read, write: if false`. A conclusão do §Modelo de dados ("`importacoes` cai no deny-all")
  está **correta**, e o passo 36 está bem redigido ("não tem catch-all **permissivo**").
  **Não aplicado** — a redação já é precisa; anotado para não virar falso positivo na Round 2.
- **R1-N3** — A ordem dos comandos no `pre-commit` do lefthook não é garantida por posição no
  YAML em toda versão. **Aplicado** como ressalva em §D9 e no passo 2: se a ordem importar,
  usar `priority:`; se não importar, não afirmar que importa.

### Round 1 — suposições do spec que VERIFIQUEI serem verdadeiras

Registradas porque uma suposição verificada vale tanto quanto um blocker, e porque a Round 2
não precisa gastar orçamento nelas:

- **`checkEditWindow` tem exatamente 12 sítios de chamada**, nas linhas que o spec lista
  (`reserva_service.go` ×8: 402, 470, 551, 626, 691, 755, 956, 1159 · `produto_service.go` ×3:
  67, 104, 155 · `split_service.go` ×1: 115). O `grep -c 'checkEditWindow(ev)'` do passo 8
  devolve 12 e continua devolvendo 12 depois da conversão para método (a definição usa
  `(ev *Evento)` e não casa o padrão).
- **`atendimento/passe_service.go:142`** é literalmente a chamada de `ValidateSessionDate`, e
  ela vem **depois** de `requireAtendimento(pr.Roles)` — permissão antes de I/O, como a
  convenção exige.
- **`pessoas.FoldName` e `pessoas.CanonPhone` são exportadas** (`pessoas/service.go:156` e
  `:166`), como §D6 afirma.
- **`pessoas.Principal` tem exatamente `UID`, `PessoaID`, `Nome`, `Roles`** (`pessoas/types.go:64-69`)
  — o ator sintético de §D4 é construtível como escrito.
- **Os quatro papéis do ator sintético passam por todos os gates da carga**: `requireCatalogo`
  aceita qualquer um dos quatro (`pessoas/service.go:84-96`), `requireAlmoco`,
  `requireAtendimento` e `requireMembros` pedem a chave do módulo, `requireSecretario` pede
  `membros: "secretario"` — que o ator tem.
- **Todos os 12 métodos de service que §R5 lista existem com esses nomes e essas assinaturas**
  (`CreatePessoa`, `CreateEvento`, `CreateProduto`, `CreateReserva`, `RegisterPayment`,
  `SetCheckin`, `SplitReserva`, `CreateAgendamento`, `UpdateAgendamento`, `RegistrarPasse`,
  `CreateMembro`, `RegistrarRenovacao`).
- **Metade de §R7 está confirmada:** o gate de trava de `UpdateAgendamento`
  (`atendimento/service.go:856`) chama `IsLockedAt`, e `IsLockedAt` devolve `false` de saída
  quando `ActualVolunteerPessoaID == ""` (`service.go:114-117`). Como o importador nunca grava
  `actualVolunteerPessoaId` (R8), a trava **não dispara** em nenhuma das ~150 chamadas.
- **`membros.resolveData` recusa só data futura** e é método de `Service` (`membros/service.go:134`),
  como §D4 afirma — `membros` e `pessoas` de fato não precisam de política.
- **`go.mod` tem exatamente as 8 dependências diretas** que §D2 lista, e nenhuma é biblioteca
  de planilha.
- **`just test-emu` (`justfile:59`) e `just vuln-api` (`justfile:90`) existem** e são o que os
  passos 14, 32 e 41 chamam.
- **`total_steps` bate:** 49 passos em `tasks.md`, 49 em `status.json`.

### Round 1 — riscos residuais (não verificáveis offline)

- **§R12 — o JSON de conferência não é assinado.** Aceito e declarado: o modelo de ameaça é o
  descuido da operadora autorizada, não um adversário com acesso ao disco dela — quem tem esse
  acesso tem a credencial de produção e não precisa do importador. A Round 1 não discorda.
- **§R6 — estado parcial em produção não tem retomada.** A inclinação do Architect (não
  implementar retomada, porque reabriria a idempotência que a Barreira 5 fechou) sobrevive à
  Round 1. O que a Round 1 exige é o que o passo 37b já pede: o aviso na **mesma página** do
  comando.
- **Comportamento de `excelize` com estas planilhas** — só o primeiro parse real mostra.

---

## Veredito

**Aprovado para a Fase 4.** Duas rodadas, 9 blockers e 14 warnings, todas aplicadas.

O desenho das seis barreiras **sobreviveu** — nenhuma finding exigiu redesenho, e por isso o
spec não volta para o `sdd-arquiteto`. O que mudou foi mecanismo, alcance e teste:

- As barreiras **5 e 6 saíram** de `carga/producao.go` para `importacao/executar.go`, valem nos
  três destinos, ganharam teste próprio e um seam que as torna testáveis sem emulador.
- A Barreira 5 passou de "cinco coleções vazias" para "banco inteiro, com allowlist" em
  produção, e de "consulta-e-decide" para "`tx.Create` com id determinístico" — que é o que de
  fato arbitra a corrida.
- A ordem de execução virou **1→2→3→5→6→4**: o desafio digitado é o último ato antes da escrita.
- A suspensão de guarda ganhou **duas** regras — ordem e alcance — porque cada uma sozinha
  produz um defeito: sem a primeira, o contador mente; sem a segunda, a guarda suspensa engole
  erro de formato e de infra.

O risco residual reconhecido e aceito continua sendo o do §R12 (o JSON de conferência não é
assinado) e o do §R6 (estado parcial em produção não tem retomada, e o caminho de volta é o
reset completo). Os dois estão declarados no lugar certo, e o runbook os carrega na mesma
página do comando.

**Blind spot das duas rodadas:** nenhuma delas executou código. Os itens que só o primeiro
`go test` revela — comportamento de `excelize` com estas planilhas, se o linker de fato elimina
a string `evinha-6fc89` (passo 41 responde), se `UpdateAgendamento` aceita `realizado` sem
voluntário efetivo (passo 13 responde) — continuam sendo trabalho do `sdd-codificador`.
