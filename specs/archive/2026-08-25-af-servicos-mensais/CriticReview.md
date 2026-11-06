# Critic Review: af-servicos-mensais

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica.
> Round 2 = fresh-eyes adversarial por agente independente.
>
> Estado de entrada: **S1** (Analyst + Delta + Architect + tasks, sem CriticReview).
> `status.json` já dizia `"ready"`, mas sem audit trail de nenhuma rodada — tratado
> como Fase 3 não executada, não como verification pass.

---

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco, por agente independente (janela zero),
achou **2 blockers + 5 warnings + 4 notes** adicionais que a Round 1 perdeu. **Todas
aplicadas.**

Os dois blockers caem na mesma classe e no mesmo lugar: **o gancho AGD-009**. A Round 1
gastou a rodada nas contradições de *nomenclatura e identidade* e passou por cima da
**lógica do gancho** — que é, ironicamente, o que o próprio Architect elegeu como o risco
mais provável da mordida (R3). É o blind spot compartilhado clássico: R3 descreve três
modos de falhar em silêncio, a Round 1 leu os três, concordou com os três, e não conferiu
se o predicado publicado **realiza** o que R3 mandava.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-F1 | **`trocouVoluntario` deixava a REMOÇÃO do voluntário efetivo passar — contra a Q4, que é decisão da dona.** `actualSetExplicito` (`service.go` ~L794) exige valor não-vazio. Um PATCH `{"actualVolunteerPessoaId": null}` com o status continuando `realizado`: ~L935 zera o campo; ~L957 não dispara (campo já `""`, status ainda `realizado`); `actualSetExplicito` é `false` → predicado falso; e `saiuDeRealizado` também é falso, porque ninguém tocou no status. **Nenhuma das duas guardas fecha** — a inscrição sobrevive apontando para um agendamento sem procedência, exatamente o estado que Q4 existe para impedir. Correção: escopar a **`actualPresent`**, que fecha o furo **sem** perder R3.2, porque a cura de carona roda no ramo `actualPresent == false` (~L1001). Verificados os quatro casos um a um (remove ✅ dispara, troca ✅ dispara, mesma Pessoa ✅ não, cura de carona ✅ não). | `Architect.md` A9 (predicado renomeado para `mexeuNoVoluntario` + tabela dos 4 casos) e R3.2; `tasks.md` Passos 7 e 11 |
| R2-F2 | **O Passo 7 posicionava o gancho onde nenhum dos dois predicados é computável.** "Depois do gate de trava" (~L857) é necessário e **insuficiente**: `ag.Status` só recebe o patch em ~L926-928 e o canônico resultante do voluntário só existe em ~L995-1010. Aplicado ao pé da letra, `saiuDeRealizado` compara `realizado` consigo mesmo — a falha silenciosa que R3.1 descreve, reintroduzida pela leitura literal de R3.3. A janela real (~L1013 a ~L1036) nunca era nomeada. Correção: endereço explícito — logo após o `if err != nil` que fecha a resolução do voluntário e **antes** do bloco de slot, com a tabela de linhas e a justificativa da ordem entre os dois 409. | `Architect.md` A9 (tabela de posições); `tasks.md` Passo 7 |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-F3 | **Sobreviveram dois `agendamentoId` no `Architect.md`** depois de R1-B1 declarar a resolução completa: §Índices e §Dependências entre passos — e esta última é justamente a linha que diz ao implementador do Passo 7 qual é o campo. Uma correção de nomenclatura que não varre o documento inteiro deixa a armadilha no lugar mais perigoso. | `Architect.md` §Índices e §Dependências entre passos |
| R2-F4 | **`ResolveChainSoft` nas duas listagens é N+1 e contraria a convenção do módulo** — e a citação que a Round 1 usou para justificar estava errada. Toda listagem do repo usa `ResolveChainBatch`: `ListAgendamentos` (~L658), `ListReservas` (~L880), `ListMembros` (~L463), `listCheckin` (~L276); o doc-comment de `ResolveChainBatch` nomeia essas listagens como sua razão de existir. `Soft` é o caminho de **documento único** (o `UpdateAgendamento`). Ver §"Round 2 sobrescreveu Round 1". | `Architect.md` §Semântica dos campos (tabela helper-por-caminho); `tasks.md` Passos 4 e 5 |
| R2-F5 | **`docs/design.md` §D21 é uma SEXTA divergência**, fora dos dois blocos de modelo que R1-W4 mapeou — e o Passo 22 não a alcançava. D21 descreve `GET /servicos-mensais?tipo=...` (janela **por tipo**, não unificada), "todos os meses reais com `periodo ≥ mês atual`" (sem o teto que R1-N2 acrescentou) e o mês extra decidido **por tipo**, enquanto A7 decide explicitamente **por período**. | `Architect.md` §Modelo de dados (tabela D21); `tasks.md` Passo 22 |
| R2-F6 | **A consulta de duplicata não aparecia na auditoria de §Índices.** `Where("servicoMensalId","==") + Where("pessoaId","==")` são dois filtros de igualdade, servidos só por *index merging* — e nenhum dos dois endpoints de roster define ordenação, então qualquer `OrderBy` acrescentado depois vira índice composto faltando, que passa no emulador e quebra em produção (L-013). | `Architect.md` §Índices (tabela consulta-por-consulta + aviso sobre `OrderBy`); `tasks.md` Passo 4 |
| R2-F7 | **`tx.Create` vs `tx.Set` nunca era nomeado para os dois caminhos de criação de mês.** Com id determinístico, um `tx.Set` sobre `{tipo}_{periodo}` existente reseta `vagasRestantes` para `capacidade` e órfã as inscrições, **sem erro**. `tx.Set` é o hábito do pacote (`UpdateAgendamento` ~L1036), então é o erro natural. `tx.Create` falha alto e vira o 409 de SVC-016 — e é a **segunda linha de defesa de A3** se a premissa de contenção de R1 não se sustentar. | `Architect.md` A3; `tasks.md` Passos 4 e 5 |

### Round 2 Notes (aplicadas)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-N1 | §Arquivos a criar ainda listava `capacidadeHerdada`, dividido por R1-W2 em `queryCapacidadeHerdada` + `capacidadeDeSnaps`; e A7 escrevia `MontarJanela` (exportado) contra `montarJanela` no resto. | `Architect.md` §Arquivos a criar |
| R2-N2 | O Passo 19 pedia guard reativo com `goto()` na página nova, mas `(app)/atendimento/+layout.svelte` já guarda `roles.atendimento` e nenhuma página irmã tem guard próprio — acrescentar um diverge do padrão da rota. | `Architect.md` A12; `tasks.md` Passo 19 |
| R2-N3 | O edge case do Analyst "capacidade ajustada para o mesmo valor = no-op sem audit" não tinha contrapartida em A5 nem no Passo 4. | `Architect.md` A5; `tasks.md` Passo 4 |
| R2-N4 | PATCH que seta o voluntário explicitamente **e** sai de `realizado` devolve o 400 pré-existente (~L959) antes do 409 do gancho. Está certo assim, mas o Analyst não cobre e o teste do Passo 11 precisava saber. | `Architect.md` §Semântica dos campos; `tasks.md` Passo 11 |

### Round 2 sobrescreveu Round 1

**R2-F4 corrige R1-B3, sem revogá-la.** A Round 1 acertou o *quê* (resolver a cadeia de
mesclagem; `orfaoPlaceholder` direto no tombstone contradiz o Analyst) e errou o *como* e a
citação: escreveu que usar `ResolveChainSoft` "é literalmente o que `ListAgendamentos` já
faz". Não é — `ListAgendamentos` usa `ResolveChainBatch`; `Soft` é o caminho de documento
único do `UpdateAgendamento`.

Estado final: a cadeia continua sendo resolvida em todos os caminhos (R1-B3 de pé), mas
**por `ResolveChainBatch` nas duas listagens** e por `ResolveChainSoft` só no documento
único de `CriarInscricao` (A6b). Nenhuma correção da Round 1 foi desfeita em silêncio.

### Round 2 — findings marcadas como "exige redesenho" e por que foram aplicadas mesmo assim

O agente fresh-eyes rotulou **F1 e F2** como "volta para a Fase 2, não aplicar em
silêncio". Aplicadas, com o rótulo revisto. Registro do raciocínio, para auditoria:

- A skill manda escalar quando a Round 2 **"propõe arquitetura diferente"** ou levanta algo
  que **"muda design"**. Nenhuma das duas propõe arquitetura alternativa nem abre decisão.
- **F1 não pede decisão nova — restaura uma decisão já tomada.** Q4 do Analyst ("recusar
  trocar **ou remover**") é decisão explícita da dona, de 2026-08-19. A9 publicou um
  predicado que não a entrega. Corrigir `actualSetExplicito` → `actualPresent` realinha a
  implementação com a regra; os quatro casos foram verificados contra o código e só um
  predicado satisfaz todos. Resolução única, zero grau de liberdade.
- É a **mesma classe** de R1-B3 e R1-B5 (item 23 do checklist de Round 2: "Architect.md
  contradiz Analyst.md?"), ambas aplicadas na Round 1 sem escalação.
- **F2 é erro de verificação puro** — posição de código, resolvida por leitura do arquivo.
- O caminho alternativo era marcar `ready` com um furo conhecido contra decisão da dona, o
  que a skill proíbe explicitamente ("não marcar ready com findings abertas").

Nada disto foi feito em silêncio: está aqui, e foi reportado à dona no fecho da Fase 3. Se
ela discordar do enquadramento, o ponto a reabrir é **A9** — e só ele.

### Round 2 — riscos residuais (não verificáveis offline)

- **R1 do Architect** (contenção do `tx.Get` em documento ausente **no emulador**): aberta
  por construção. O Passo 10 responde, e R2-F7 (`tx.Create`) agora é a rede de segurança se
  a premissa não valer.
- Se o *index merging* atende a consulta de duplicata no projeto real (R2-F6). O aviso
  contra acrescentar `OrderBy` fica no documento; confirmar no primeiro deploy.

---

## Round 1 (autocrítica) — findings

Passe adversarial contra o código real do repositório (não contra a memória do que
"deveria" existir). **5 blockers + 6 warnings + 3 notes.** Todos aplicados.

Padrão dominante dos blockers: **contradição interna entre os arquivos da própria
spec**, sempre resolvida por uma terceira fonte externa (o BR canônico, o código já
mergeado, ou a spec irmã já em execução no mesmo pacote). Nenhum exigiu decisão da
dona — em todos os cinco a evidência apontava para uma única saída.

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-B1 | **O campo de referência ao agendamento tem dois nomes dentro da mesma spec.** A2 e A9 escreviam `appointmentId`; §Modelo de dados, o corpo de `POST /inscricoes`, `InscricaoView` e `tasks.md` Passo 7 escreviam `agendamentoId`. Uma consulta `Where("appointmentId", ...)` contra documentos gravados com `agendamentoId` devolve **vazio, sem erro** — o gancho AGD-009 nunca dispara e todo teste de caminho feliz continua verde. Resolvido para **`appointmentId`** por duas evidências externas convergentes: BR-AF-SVC-010 (doc canônico) usa esse nome, e a spec irmã #9 **já gravou** `Prescricao.AppointmentID`/`Passe.AppointmentID` com tag `json:"appointmentId"` em `atendimento/passes_types.go` — mesmo pacote, mesma rodada. | `Architect.md` A2 (nota normativa), §Contrato de API, §Semântica dos campos, §Modelo de dados; `tasks.md` Passos 2, 5, 7, 22 |
| R1-B2 | **`inscricoesServicoMensal` não tinha `updatedAt` — e sem ele a inscrição não cabe em `classesUniformes`.** `pessoasmerge/service.go` (~L317) acrescenta `firestore.Update{Path: "updatedAt", Value: now}` a **todo** documento re-apontado por classe uniforme. O doc-comment de `classeReferencia` registra que foi exatamente a ausência desse campo que manteve `logins` fora do descritor (R1-W2 da `catalogo-pessoas-consistencia`), e a #9 acrescentou `Passe.UpdatedAt` só para caber na família, com nota "NÃO REMOVER". Sem o campo declarado no tipo Go, o `tx.Update` cria um campo fantasma que nenhuma leitura enxerga e a quebra só aparece na varredura de reconciliação, meses depois, sem nada vermelho. | `Architect.md` §Modelo de dados (campo + nota de por que não é campo morto); `tasks.md` Passo 2 |
| R1-B3 | **`InscricaoView` mandava usar `orfaoPlaceholder` para tombstone — o Analyst manda exibir a Pessoa que absorveu.** §Semântica dos campos dizia "`orfaoPlaceholder` para tombstone/ausente", contra o Analyst §Identidade: *"quando a Pessoa vinculada foi absorvida por uma mesclagem, o sistema deve exibir a identidade da Pessoa que a absorveu"*. Tombstone e ausência são casos distintos. O helper certo já existe e já é usado pelo mesmo pacote: `pessoas.ResolveChainSoft`, que atravessa a cadeia e só degrada para placeholder em id vazio, elo apagado ou cadeia estourada. | `Architect.md` §Semântica dos campos; `tasks.md` Passos 4 e 5 |
| R1-B4 | **`CriarInscricao` gravaria o `pessoaId` cru do agendamento — e a recusa de duplicata da Q6 fura em silêncio.** O `pessoaId` persistido no agendamento **pode ser tombstone**: a cura de carona (F2/A4) só o regrava quando alguém faz PATCH naquele registro. Copiado cru, uma inscrição com o id absorvido e outra com o canônico não colidem na consulta `(servicoMensalId, pessoaId)` — a mesma pessoa queima duas vagas, e em AED tira a vaga de alguém. Nada fica vermelho. Correção: resolver a cadeia dentro da tx e persistir o canônico; duplicata compara canônico contra canônico. | `Architect.md` A6b (seção nova); `tasks.md` Passo 5 |
| R1-B5 | **A tabela de "papel mínimo" do `POST /inscricoes` derrubava o gate de papel pré-I/O.** Dizia só "voluntário efetivo daquele agendamento" — que é uma checagem *depois* de ler o agendamento. O Analyst §Regras é explícito: *"escrever qualquer coisa — **inscrever**, cancelar, criar mês, ajustar capacidade — exige `roles.atendimento = "atendente"`"* e *"o gate de papel roda antes da primeira leitura"*. `tasks.md` Passo 9 já cobrava os dois gates; era a tabela do contrato que estava errada. Sem o gate pré-I/O a permissão fica intestável com `nil` client (backend-go.md §5). | `Architect.md` §Contrato de API; `tasks.md` Passos 5 e 9 |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-W1 | **O Passo 14 mandava editar funções cujo invariante documentado é "nunca tocar".** `contarOperacoes`/`contarOperacoesRodada` recebem `documentosDistintos` e são deliberadamente arity-estáveis; o doc-comment diz que nomear classes na assinatura foi justamente o bug que uma rodada anterior de harden corrigiu ("uma classe nova simplesmente não entraria no total, subestimando o teto silenciosamente"). `Referencias.somar` e `fraseClasses` também iteram a tabela. Cumprir o passo como escrito seria **desfazer** uma correção paga. | `Architect.md` A10 + §Arquivos a modificar (linha removida) + §File locks; `tasks.md` Passo 14 vira **verificação**, com `git diff --stat` vazio como critério |
| R1-W2 | **`capacidadeHerdada(tx, tipo)` tem duas chamadoras com modos de leitura incompatíveis.** A8 assinava com `tx`, mas A7 diz que o picker a usa **fora** de transação — e `tx.Documents(q)` e `q.Documents(ctx)` são caminhos diferentes. O resultado provável seria uma segunda consulta escrita à mão, que é como as duas divergem depois. O repositório já tem o padrão e o registrou como correção de rodada: `pessoasmerge.classeReferencia.consulta` devolve só a `firestore.Query` e o chamador decide o modo. | `Architect.md` A8 (`queryCapacidadeHerdada` + `capacidadeDeSnaps` puro); `tasks.md` Passo 4 |
| R1-W3 | **Célula virtual não tem `id`, mas duas rotas de administração exigem `{id}`.** `ServicoMensalCelula.id` é `""` quando virtual, e a tela de administração lista a janela inteira oferecendo "ver inscritos" (`GET /servicos-mensais/{id}/inscricoes`) e "ajustar capacidade" (`PATCH /servicos-mensais/{id}`). A paridade virtual/real de SVC-008/011 é do **picker**, onde a ação é chaveada por `(tipo, periodo)` — não da administração. | `Architect.md` A12; `tasks.md` Passo 19 |
| R1-W4 | **`docs/design.md` já descreve as duas entidades e diverge em cinco pontos** — `tipo: irradiacao \| **AED**` (maiúsculo, e o valor entra no id do documento por A3), `servicoId` em vez de `servicoMensalId`, `attendeeName`/`phone` **persistidos** (exatamente o que Q1 proíbe), `inscritoPorUid` em vez de `createdBy` (AD-041), e `appointmentId` nullable. O Passo 22 dizia só "modelo das duas entidades", o que se lê como acréscimo e não como reescrita. | `Architect.md` §Modelo de dados (tabela de divergências) + §Arquivos a modificar; `tasks.md` Passo 22 |
| R1-W5 | **Faltavam constantes de `entityType` do audit.** Os quatro caminhos de escrita ficam em dois arquivos de service; divergir de letra entre eles cria discriminador quebrado na tela de auditoria sem quebrar o build. A #9 já criou `entityTypePrescricao`/`entityTypePasse` no mesmo pacote pelo mesmo motivo, com a justificativa escrita. | `Architect.md` §Modelo de dados; `tasks.md` Passos 2 e 4 |
| R1-W6 | **O `_Done:` do Passo 22 era inalcançável como escrito** — "nenhuma referência a AGD-009 como pendente sobra no repo" alcançaria a spec irmã #9 e specs arquivadas, que registram o gancho como inerte no momento em que foram escritas e não devem ser reescritas. | `tasks.md` Passo 22 (critério escopado a `docs/`, `backend/`, `CLAUDE.md`, `.claude/`) |

### Round 1 Notes (aplicadas)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-N1 | `periodoAtual` não pode reusar `todayToronto()` — o helper chama `time.Now()` por dentro e não é injetável, o que colide com R6. O que se reusa é a constante `torontoTimezone`, não a função. A1 listava `todayToronto` entre os helpers reusados. | `Architect.md` A1 e A7 |
| R1-N2 | A consulta da janela (`Where("periodo", ">=", …)`) não tinha teto: com o tempo devolve todo mês futuro já criado, em toda abertura do picker. Um `<=` do quarto período custa nada e continua sendo campo único. | `Architect.md` A7; `tasks.md` Passo 4 |
| R1-N3 | O teste de concorrência de R1 deve usar **duas** goroutines. `RunTransaction` do client Go tem `MaxAttempts` default 5 — contenção alta falha por limite de retry, não por violação de unicidade, e os dois diagnósticos são indistinguíveis no assert. Importa porque R1 é a premissa que a spec manda *não aceitar por raciocínio*. | `Architect.md` R1 |

### Round 1 — suposições verificadas contra o código

Confirmadas verdadeiras, uma a uma:

- `atendimento.Collection` = `"agendamentos"` já está tomada — `CollectionServicos`/`CollectionInscricoes` são nomes livres (A11 ✅).
- Os helpers que A1 promete reusar existem no pacote: `requireAtendimento`, `pessoaIdentity`, `resolveVinculoChain`, `orfaoPlaceholder`, `rolesFromSnap` (✅), `todayToronto` (existe, mas não serve — R1-N1).
- O comentário `SPEC DIVERGENCE` do gancho AGD-009 está de fato no doc-comment do `Service` (`service.go` ~L28-35), literal como o Delta descreve ✅.
- `UpdateAgendamento` muta `ag` em memória (`ag.Status = *p.Status`) — a premissa de R3.1 procede ✅. E `canonicalActualVolunteerID` já é resolvido no bloco de leituras, acima do gate de trava: o gancho **não precisa** de captura nova para o lado do voluntário (refinamento aplicado ao Passo 7).
- O gate de trava responde 403 antes de qualquer regra de estado resultante — a posição que A9.1 exige é alcançável ✅.
- `Referencias` tem **7** campos hoje; a aritmética "9 com a #9, 10 com esta" fecha ✅.
- `classeReferencia.consulta` devolve `firestore.Query` e o chamador escolhe o modo — o padrão que R1-W2 manda copiar existe literalmente ✅.
- `audit.Data(actorPessoaID, actorNome, entityType, targetID, action)` e `audit.Collection` existem com essa assinatura ✅.
- `just test-emu`, `just e2e-ci`, `just vet`, `just test` existem no justfile ✅.
- Os quatro roles do smoke (`sem-role`, `almoco`, `atendimento`, `atendente`) já estão semeados em `frontend/e2e/users.ts` — nenhum seed novo ✅.
- O padrão de limpeza `Authorization: "Bearer owner"` é o que `frontend/e2e/global-setup.ts` usa ✅.
- O card "Serviços mensais" está no hub com `disabled: true` e selo "em breve" ✅.
- `firestore.indexes.json` tem `indexes` + `fieldOverrides`, e `reservas.pessoaId` de fato precisa de `COLLECTION_GROUP` — o argumento de A2 contra subcoleção procede ✅.
- `frontend/src/lib/api.ts` e `types.ts` são arquivos (não diretórios) ✅. Threshold de coverage de 70% em `lines` confirmado ✅.

### Round 1 — não verificável offline

- **R1 do Architect** (semântica de contenção do `tx.Get` de documento ausente **no emulador**): é o risco que a própria spec manda provar por teste, não por raciocínio. Continua aberto por construção — o Passo 10 é quem responde.
- Se a #9 estará integrada quando esta mordida for codificada. `status.json` da #9 hoje: `current_step: 2` de 48. A contagem de `Referencias` (8 vs 10) depende disso, e o plano já instrui a auditar em vez de assumir.

---

_(A seção da Round 2 fica no topo deste documento — ordem cronológica inversa, mais recente primeiro.)_
