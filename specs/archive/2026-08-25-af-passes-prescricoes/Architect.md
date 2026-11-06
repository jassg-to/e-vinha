# Architect: af-passes-prescricoes (+ catalogo-pessoas-passes)

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.
> Coordenado com `specs/2026-08-19-catalogo-pessoas-consistencia` — ver §Abordagem A9 e §Dependências.

## Abordagem

### A1 — Estender o pacote `atendimento`, com arquivos satélite; não criar pacote novo

Passes são do módulo AF: mesmo gate (`roles.atendimento`), mesma persona, e a lista de check-in **combina** agendamentos com prescrições e passes numa resposta só. Um pacote `internal/passes` obrigaria a duplicar `requireAtendimento`, `pessoaIdentity`, `resolveVinculoChain`, `orfaoPlaceholder` e `todayToronto`, ou a criar um import cruzado com `atendimento` — e a montagem da lista de check-in leria agendamentos de dentro dele de qualquer jeito.

`service.go` do `atendimento` já tem ~37 KB, então a extensão **não** entra nele: entra em arquivos satélite do mesmo pacote, exatamente como `almoco` faz (`reserva_service.go`, `split_service.go`, `produto_service.go`, `fundo_caixa_service.go`, `pools_service.go` convivem num pacote só). Os helpers existentes são reusados por estarem no mesmo pacote — zero duplicação nova.

### A2 — Duas coleções top-level, `prescricoes` e `passes`

Top-level, não subcoleção de `pessoas/{id}`: a consulta que domina o desenho é **por data de sessão** (`passes where sessionDate == D`) e **por status** (`prescricoes where status == "ativo"`), ambas cruzando pessoas. Subcoleção obrigaria collection-group query para o caminho mais quente, e o `fieldOverrides` de `reservas.pessoaId` no `firestore.indexes.json` existe justamente porque a mesclagem precisa varrer uma subcoleção como collection group — dívida que não se repete aqui de graça.

Constantes exportadas `CollectionPrescricoes` e `CollectionPasses` (a `Collection` existente continua sendo `"agendamentos"`), pelo mesmo motivo que `Collection` já é exportada: `pessoasmerge` importa `atendimento` numa via só e precisa nomear as coleções ao re-apontar (A9).

### A3 — Toda consulta é de **campo único**; zero índice composto, zero mudança em `firestore.rules`

Consequência direta da Q5 do `Analyst.md` (sem `onSnapshot`, o SPA não lê estas coleções) e da postura de AD-038/AD-039. As quatro consultas do desenho são:

| Consulta | Uso | Índice |
|---|---|---|
| `agendamentos where date == D` | fonte 1 da lista | já existe (#8a) |
| `prescricoes where status == "ativo"` | fonte 2 da lista | automático (campo único) |
| `passes where sessionDate == D` | fonte 3 da lista + "recebeu passe hoje" | automático |
| `prescricoes where pessoaId == X` / `passes where pessoaId == X` | invariante de PSS-007, histórico, mesclagem | automático |

**Filtro de status e janela de 28 dias acontecem em Go, não na query.** `prescricoes where pessoaId == X and status == "ativo"` seria equality composta — servível por zigzag merge join, mas é exatamente o tipo de aposta que o Passo 17 da spec paralela teve de ir verificar contra o emulador. Consultar por um campo só e filtrar em memória custa nada no volume real (uma pessoa tem um punhado de séries na vida) e mantém a promessa de "nenhuma mudança em `firestore.indexes.json`" sem precisar de verificação empírica.

### A4 — `ultimoPasseEm` é a **data da sessão**, não o instante da escrita (divergência declarada dos BRs)

`BR-AF-PSS-012` diz "atualizar `ultimoPasseEm` com o timestamp atual" e o `docs/design.md` tipa o campo como `timestamp`. **O plano diverge e grava a `sessionDate` do passe** (`YYYY-MM-DD`), pelas três razões abaixo — a divergência fica documentada em comentário no código e nas BRs reescritas:

1. **PSS-011 permite registrar passe retroativo (até 15 dias).** Com "instante atual", registrar hoje o passe da sessão de 10 dias atrás faria a janela de 28 dias contar a partir de hoje — a pessoa "compareceu" numa data em que não esteve. A janela mede comparecimento, e comparecimento tem data de sessão.
2. **A janela de PSS-003/PSS-001 é definida contra uma data** (`ultimoPasseEm ≥ D − 28 dias`, com `D` sendo a data da lista). Comparar timestamp com data exige normalizar fuso a cada leitura; comparar `YYYY-MM-DD` com `YYYY-MM-DD` é lexical e é o idioma já usado no repositório (AD-040: "comparações de data futura são lexicais entre strings `YYYY-MM-DD`, nunca parse de `time.Time` em outro fuso").
3. **A reversão de PSS-014 fica bem definida.** "O timestamp do `PasseSessao` vinculado imediatamente anterior" vira "a maior `sessionDate` entre os passes vinculados restantes" (desempate por `createdAt`), que é computável com os dados que já estão em mãos na transação.

`createdAt` continua sendo o instante real da escrita, para auditoria — os dois campos existem e respondem perguntas diferentes.

### A5 — Autoria é `createdBy`; **não** existe campo de "prescrito por" separado

O `docs/design.md` esboça `prescritoPorUid`/`registradoPorUid`. Não entram: desde AD-041 o autor de qualquer registro é `createdBy = pr.PessoaID`, e `PSS-004` garante por construção que quem criou a prescrição **é** o `actualVolunteer` do agendamento de origem. Um segundo campo com o mesmo conteúdo seria denormalização sem consumidor.

Isso tem uma consequência que importa para a A9: **autoria não é re-apontada pela mesclagem** ("autoria é histórica, nada é reescrito" — AD-041 D6). Nenhum documento cai em duas *classes de referência* por causa de autoria.

> **Mas a dedupe por documento é necessária mesmo assim (correção pós-R2-BB).** Uma versão anterior deste plano afirmava aqui que a armadilha "um documento em duas classes" não se materializava nesta mordida. **Deixou de ser verdade** quando o ramo de consolidação de séries ativas entrou (A9): um `PasseSessao` da pessoa absorvida que aponte para a série absorvida recebe **duas** reescritas na mesma transação — `pessoaId` (pela entrada uniforme da tabela) e `prescricaoId` (pelo ramo de consolidação). As duas têm de virar **um** `tx.Update` multi-campo, senão o documento consome duas escritas do teto e o `updatedAt` é gravado duas vezes. É exatamente o mecanismo que a spec paralela construiu para `agendamentos`, e que aqui deixa de ser herança ociosa para virar dependência real. Para `Referencias`, que conta **por classe**, esse passe continua contando 1 em `passes` — a reescrita de `prescricaoId` é efeito do ramo, não uma nona classe.

O nome de quem prescreveu, quando a UI precisar exibi-lo, sai de join com `pessoas/{createdBy}` no momento da resposta — mesmo padrão de todo o resto.

### A6 — Quatro transações, todas com audit no mesmo commit (AD-002)

Nenhuma das quatro é batch: as quatro leem para decidir antes de escrever. Todas seguem a disciplina "leituras antes de escritas" exigida pelo client Go.

**`CriarPrescricao`** — lê o agendamento; resolve a cadeia de mesclagem do `pessoaId` dele (A7); lê as prescrições daquela pessoa (filtro `ativo` em Go); lê o passe a vincular quando o payload traz um id. Escreve: cria a prescrição; conclui a anterior ativa se houver (PSS-007); vincula o passe avulso e nasce com 1 recebido se o payload pediu (PSS-017); audit.

**`RegistrarPasse`** — resolve a cadeia do `pessoaId`; **sempre que a chamada não nomeia uma série**, lê as prescrições da pessoa **dentro da transação** para achar a ativa (regra uniforme do contrato, R1-B5); lê a prescrição alvo quando o id vem explícito. Escreve: cria o passe; incrementa `passesRecebidos`, atualiza `ultimoPasseEm` e conclui a série ao atingir o total (PSS-008/009/012); audit.

**`ExcluirPasse`** — lê o passe; lê a prescrição vinculada; lê os passes restantes daquela prescrição para recalcular `ultimoPasseEm`. Escreve: apaga o passe; decrementa; recalcula; reverte `concluida` → `ativo` quando aplicável **e quando a reversão não criar uma segunda ativa** (A8); audit.

**`CancelarPrescricao`** — lê a prescrição (tem de estar `ativo`). Escreve: status `cancelado`; audit.

O incremento/decremento é lido-e-escrito dentro da transação (`passesRecebidos = valor lido ± 1`), nunca `firestore.Increment` — porque a decisão de concluir/reverter depende do valor resultante na mesma operação, e o valor precisa ser conhecido para isso.

### A7 — Tombstone: os caminhos de passe **resolvem**, o de identidade nova **rejeita**

Aplicação literal da assimetria já estabelecida (AD-045 item 2, AD-046 item 5, e a tabela A5b da spec paralela):

| Caminho | Origem do `pessoaId` | Política |
|---|---|---|
| `CriarPrescricao` (herda do agendamento) | registro antigo, cuja `Pessoa` pode ter sido mesclada depois | **resolve** a cadeia e grava a canônica |
| `RegistrarPasse` a partir de item da lista (agendamento/prescrição) | registro antigo | **resolve** |
| `RegistrarPasse` via "Nova pessoa para passe" | `PessoaPicker` que acabou de buscar | **rejeita** com 400 "esta pessoa foi mesclada com outra; busque novamente" — tombstone ali é corrida, mesmo texto e mesma política de `CreateAgendamento`/`CreateReserva`/`CreateMembro` |

Os dois lados se citam em comentário, como o eval da P10 exigiu (AD-045, Finding 1).

### A8 — Reversão de PSS-014 **não** pode criar duas prescrições ativas — o invariante de PSS-007 vence

Conflito real entre duas BRs, não coberto por nenhuma delas, e a decisão fica aqui de forma explícita:

> Série A é concluída pelo último passe. Depois, o atendente prescreve a série B para a mesma pessoa (PSS-007 não faz nada — A já estava `concluida`, não `ativo`). Alguém então exclui o passe que fechou A. A leitura literal de PSS-014 mandaria reverter A para `ativo` — e a pessoa ficaria com **A e B ativas ao mesmo tempo**, exatamente o estado que PSS-007 declara impossível ("Nunca existem duas prescrições ativas para a mesma pessoa").

**Decisão:** na exclusão, a transação lê as prescrições da pessoa; se já existe outra `ativo`, a série **decrementa o contador e permanece `concluida`**; a reversão de status só acontece quando não há outra ativa. Justificativa: PSS-007 é enunciada como invariante absoluto do modelo (e é a garantia de que a lista de check-in nunca mostra duas séries da mesma pessoa), enquanto a reversão de PSS-014 é conveniência de correção de input. O contador continua correto nos dois casos — o passe realmente deixou de existir.

**A supressão é dita, nunca silenciosa.** É o motivo de `DELETE /passes/{id}` responder `200` com corpo em vez de `204` (R1-B4): sem um canal de resposta, a operadora excluiria o passe, veria a série continuar `concluida` e concluiria que a exclusão falhou.

Marcada para confirmação da dona no gate (§Riscos R5). Se ela preferir o inverso, a mudança é local a esta transação.

### A9 — Mesclagem: **duas entradas** na tabela de descritores da spec paralela, 7 → 9 classes

A spec `2026-08-19-catalogo-pessoas-consistencia` (Fases 1–3 fechadas, roda antes desta por decisão da dona) refatora `pessoasmerge` de quatro classes escritas à mão para uma **tabela de descritores** percorrida em seis lugares (contagem do `Preview`, re-apontamento da transação principal, `reconcileRound`, `medirResiduo`, a soma em `Merge` e a soma em `reconcileSweep`), e acrescenta `voluntariosPrevistos`/`voluntariosEfetivos` — 4 → 7. O critério de aceite R9 dela é explícito: *"acrescentar uma classe deve ser acrescentar uma entrada, sem tocar nos quatro lugares"*, e diz de quem é a dívida: **desta mordida**.

> **Nota (2026-08-19, achado F10 da P12; nome confirmado pelo Round 3 do `sdd-fortalecer` em 2026-08-19):** o sétimo campo é `mesclagensAnteriores` — nome definitivo, não muda mais. O Round 3 validou o nome: cada mesclagem absorve exatamente uma duplicata, logo a contagem de tombstones apontando para uma `Pessoa` é exatamente a contagem de mesclagens anteriores dela — re-apontamento de tombstones dentro da própria coleção `pessoas`. Os números desta seção (aqui e adiante) já refletem a contagem com esse sétimo campo incluído.

Esta spec cobra essa promessa — mas só **uma** das duas classes a cumpre, e isso precisa ser dito na cara (correção R2-BB):

- `Referencias` ganha `prescricoes` e `passes` (7 → 9 campos). Aditivo; nada renomeado.
- **`passes` é família uniforme: uma entrada na tabela.** Vínculo simples — uma consulta de igualdade em `pessoaId`, um campo a reescrever, `updatedAt` a carimbar. Nenhuma unicidade, nenhum ramo. É exatamente o recorte que a R2-W2 da spec paralela declarou como escopo do descritor.
- **`prescricoes` NÃO é família uniforme e precisa de ramo próprio**, fora da tabela — pelo mesmo motivo que tirou `membros` de lá. `PrescricaoPasse` com `status = ativo` tem **unicidade por pessoa** (PSS-007), e mesclar duas `Pessoa`s que tenham uma série ativa cada produziria **duas ativas para a canônica**: o estado que PSS-007 declara impossível, e que tornaria não-determinística a pergunta "qual é a série ativa desta pessoa?" — pergunta que o `RegistrarPasse` (A6, regra de vinculação uniforme) e o `ExcluirPasse` (A8) fazem em toda escrita. O `membros` resolve isso com ramo de consolidação em `pessoasmerge/service.go`; `prescricoes` precisa do análogo.
- **A resolução do choque de séries ativas: consolidar as duas numa só** (decisão da dona, 2026-08-19 — *"mesclar duas pessoas com série ativa deve mesclar as duas séries também"*). Não é bloqueio de mesclagem nem invariante reenunciado: é ramo de consolidação de verdade, análogo ao de `membros`, mas que **combina** em vez de rejeitar. Prescrições `concluida` e `cancelado` re-apontam sempre, sem ramo; só a colisão de **ativas** entra aqui.

  O desenho não é escolha livre — quase todo ele cai por dedução de PSS-008 e PSS-009:

  | Campo / efeito | Resultado | De onde sai |
  |---|---|---|
  | Passes da série absorvida | **re-apontados** para a sobrevivente (`prescricaoId` reescrito) | PSS-008: `passesRecebidos` é *exclusivamente* a denormalização dos passes vinculados. Deixá-los apontando para uma série absorvida quebraria a única fonte de verdade do contador |
  | `passesRecebidos` | **soma** (`ra + rb`) | consequência forçada da linha acima: o contador tem de bater com a contagem dos passes agora vinculados |
  | `totalPrescrito` | **soma** (`ta + tb`) | é a única operação que preserva `passesRecebidos ≤ totalPrescrito` (de `ra ≤ ta` e `rb ≤ tb`). `max()` pode produzir contador acima do total e encolher silenciosamente o que foi prescrito a uma pessoa real |
  | `ultimoPasseEm` | **maior das duas** | mesma regra do recálculo de `ExcluirPasse` (A4): a maior `sessionDate` entre os passes vinculados |
  | Série completa após somar (`ra+rb == ta+tb`) | marcada **`concluida`** na mesma transação | PSS-009, sem exceção para esta porta de entrada |
  | Documento sobrevivente | o de **criação mais recente** | determinístico e sem empate prático; é a série que o atendente prescreveu por último, a "corrente" |
  | Documento absorvido | ganha `mergedInto` + `mergedAt`, **não é apagado** | AD-041 D6: autoria é histórica, nada é reescrito. Apagar levaria junto `appointmentId` (a origem: qual atendimento gerou aquela série) e `createdBy`. Mesmo idioma, mesmos nomes de campo e mesma semântica que `Pessoa` já usa |

  **Consequência de leitura:** toda consulta de "a série ativa desta pessoa" passa a filtrar `mergedInto == ""`, exatamente como as listagens de `Pessoa` já fazem. São três pontos (`RegistrarPasse`, `ExcluirPasse`, fonte 2 da lista de check-in) e o histórico, que **mostra** a absorvida, sinalizada — é o registro de que a consolidação aconteceu.
- **Nenhum outro arquivo de `pessoasmerge` deveria precisar de mudança** além de `types.go` (campos), da linha da tabela em `service.go` (`passes`), do ramo novo (`prescricoes`) e da contagem de operações (abaixo). Se o Coder se vir editando `reconcileRound`, `medirResiduo`, `Merge` ou `reconcileSweep` para acomodar as classes novas, a tabela não cumpriu o contrato dela — parar e reportar, não contornar (§Riscos R2).
- **O teto de 500 escritas é o sétimo e o oitavo lugar (correção R2-BC).** `contarOperacoes` (`merge.go:111`) e `contarOperacoesRodada` (`merge.go:130`) somam **posicionalmente** os tipos de referência. Acrescentar duas classes sem tocar neles faz o teto **subcontar**: a transação passa dos 500 do Firestore e falha em runtime, com a checagem que existe para evitar isso reportando que estava tudo bem. É a mesma família do R3 da spec paralela (o zero-value que compila enquanto mente), um passo adiante — e o ramo de consolidação de `prescricoes` adiciona escritas que **nenhum** dos dois contadores prevê.

  > **TODO/pendência ligada ao F10 (não resolvido aqui).** Com sete classes de referência em vez de seis, e com a nova classe do F10 (`mesclagensAnteriores`, re-apontamento de tombstones dentro de `pessoas`) tendo **fan-in potencialmente ilimitado** — uma `Pessoa` que já absorveu muitas duplicatas pode acumular um número não-trivial de tombstones apontando para ela —, as premissas do cálculo de `contarOperacoes`/`contarOperacoesRodada` (tipicamente "poucas referências por classe, por pessoa") precisam ser **reconferidas** quando o achado F10 for de fato aplicado (Fase 3/`sdd-fortalecer` da P12). Isto não está resolvido nesta spec; é pendência a carregar para quando os Passos 17–20 (Trilha C) forem executados.
- Frontend: o tipo `Referencias` em `types.ts` e as duas linhas novas nas três exibições do `MergePessoasPanel.svelte`.

  > **Quarto ponto de atenção em `MergePessoasPanel.svelte` (achado do Round 3 da P12, 2026-08-19), além das três exibições.** O gate de aviso de resíduo em `MergePessoasPanel.svelte:406` é um `{#if ...}` com OR de quatro termos (`residuo.reservas > 0 || residuo.agendamentos > 0 || residuo.membros > 0 || residuo.logins > 0`). Com nove campos em `Referencias` agora, um resíduo formado **só** pelas classes novas — incluindo `prescricoes`/`passes` desta spec e `mesclagensAnteriores` da P12 — não aciona esse gate: o aviso de "referências não fecharam automaticamente" some da tela mesmo havendo resíduo real. Não é uma das três exibições (que já contam as classes novas); é o **gate** que decide se o bloco de aviso aparece. Fica pendência a resolver quando a implementação real deste componente acontecer (Passo 35).

**Isto é uma dependência dura entre specs**: os passos de `pessoasmerge` desta mordida só podem rodar depois que a spec paralela estiver implementada e integrada. Declarada em §Dependências entre passos.

### A10 — A lista de check-in é montada **no backend**, num endpoint só

Três razões pelas quais o SPA não faz três chamadas e junta:

1. **A regra de exclusão da fonte 3 é cruzada** — "passes avulsos do dia, exceto os que referenciam um agendamento **do dia**" (PSS-001) exige conhecer as duas fontes ao mesmo tempo.
2. **"Recebeu passe hoje" é derivado sobre todas as fontes** (a decisão do bônus no `Analyst.md`): o conjunto de `pessoaId` com passe na data D marca entradas das três fontes.
3. **A identidade vem de join em lote.** Uma resposta única resolve todas as `Pessoa`s referenciadas com um `GetAll` só (padrão de `ListAgendamentos`/`ListMembros`); três chamadas separadas fariam três joins e N+1 no cliente.

A resposta é uma lista de itens com **discriminador de tipo** e um bloco de identidade comum, mais o payload específico do tipo. Ordenação decidida no backend (agendamentos por slot, depois prescrições e avulsos por nome — `Analyst.md`), para que a porta veja sempre a mesma ordem independentemente de quem renderiza.

**A fonte 1 é o dia inteiro, sem filtro de status (correção R2-BA).** PSS-001 diz "agendamentos com `status ∈ {agendado, confirmado, walk-in}`", e aplicar isso literalmente **apagaria da tela metade do que a Recepção hoje faz**: `ListAgendamentos` não filtra status de propósito ("a recepção precisa vê-los; a UI os estiliza distinto"), e o `AgendamentoCard` renderiza e opera `cancelado`, `realizado` e `remarcado`. Três consequências concretas, todas regressões:

- o **emergencial** criado pelo próprio toolbar da Recepção nasce `realizado` (BR-AF-AGD-005) e sumiria no refetch seguinte ao clique que o criou;
- marcar **"não compareceu"** viraria irreversível — o item sai da lista e o "reverter" fica inalcançável (jornada J10 da Recepção é exatamente desfazer isso);
- `cancelado` e `remarcado` sumiriam, e com eles o atalho de remarcação (BR-AF-AGD-010).

A fonte 1 é, portanto, **todos os agendamentos da data D**, como hoje; os três status de PSS-001 descrevem *quem é esperado*, não *o que a tela mostra*. É o terceiro refinamento de PSS-001 a registrar na BR (Passo 39), e o que sustenta a promessa do §A11 de que a tela "mantém tudo que já faz".

**A fonte 2 inclui a série concluída *na própria data D* (correção R1-B2).** PSS-001 diz "prescrições com `status = ativo`". Aplicado ao pé da letra, a série que o último passe acabou de concluir **desaparece da lista no instante seguinte ao registro** — e com ela some a única superfície onde o passe recém-criado pode ser desfeito, exatamente no momento em que desfazer é mais provável (registrei na pessoa errada). Pior: o passe também não reaparece pela fonte 3, porque está vinculado, não avulso. A pessoa evapora da tela.

A fonte 2 passa a ser: `status = ativo` dentro da janela **ou** `status = concluida` cuja conclusão tem passe com `sessionDate == D`. A entrada concluída aparece em estado terminal ("série concluída hoje"), sem a ação de registrar passe e **com** a de desfazer. No dia seguinte ela some sozinha, sem nenhuma escrita. Refinamento de PSS-001 a registrar na BR (Passo 39) — serve PSS-013/014, que sem ele ficariam inalcançáveis pela tela que os oferece.

A série **cancelada** não ganha o mesmo tratamento: cancelar é ação deliberada e confirmada, e a operadora que cancelou por engano tem o histórico da pessoa como caminho de conferência.

A tela da recepção passa a chamar **esse** endpoint em vez de `GET /atendimento/agendamentos?date=hoje`; as ações que ela já tem (mudar status, encaixe, emergencial) continuam batendo nos endpoints de agendamento que já existem.

### A11 — Frontend: uma tela reescrita, uma tela nova, um formulário embutido

- **`/atendimento/recepcao` reescrita** como a lista de check-in. Mantém tudo que já faz (mudança de status, mini-form de encaixe, atalho de emergencial) e ganha as ações de passe. As entradas do tipo agendamento continuam renderizadas por `AgendamentoCard.svelte` (que já sabe status, slot, trava e ações) — as outras duas ganham um card próprio.
- **Derivações puras em `$lib/checkin.ts`**, não dentro do componente: ordenação de fallback, rótulo de progresso da série, decisão de qual ação cada tipo oferece. É o que o Vitest consegue cobrir (`coverage.include` é `src/lib/**`; `src/lib/components/**` é excluído por convenção do `vitest.config.ts`).
- **Prescrição embutida em `/atendimento/agendamentos`**, na própria `AgendamentoCard`: a ação só aparece quando `status === "realizado"` e `actualVolunteerPessoaId === atorPessoaId` — mesmo idioma da prop `atorPessoaId` que a #8b já introduziu no componente para a trava. Não há tela de detalhe de agendamento no sistema e esta mordida não cria uma.
- **`/atendimento/passes` nova** (o card "Passes" do hub deixa de ser `disabled`): busca de pessoa via `PessoaPicker` → histórico daquela pessoa. É o destino do toque no nome na lista de check-in.
  **A tela é de leitura com uma exceção: excluir um passe (correção R1-B1).** O `Analyst.md` diz "só leitura; nenhuma ação de mutação **nova**" e, na tabela de edge cases, aceita explicitamente *"excluir um passe de outra data pelo histórico"*. As duas coisas convivem porque a exclusão não é mutação nova — é PSS-013, que já está no escopo — e o histórico é a **única** superfície onde um passe de data anterior é alcançável (a lista de check-in é sempre de um dia só). Sem isso, um passe registrado na data errada fica sem conserto assim que o dia vira. Nenhuma outra mutação entra: não se prescreve, não se cancela série e não se registra passe a partir do histórico.
- Sem rota nova em route group novo, sem guard novo (o `+layout.svelte` de `/atendimento` já guarda o módulo), sem `goto` reativo novo — logo nenhum `if (browser)` novo entra em jogo.

### A11b — Nomes que colidem no mesmo pacote (correção R1-B3)

Os arquivos satélite vivem no **mesmo pacote** `atendimento`, então tipo e método disputam o mesmo namespace. O plano original nomeava o tipo `ContextoPrescricao` **e** o método de service `ContextoPrescricao` — não compila.

| Papel | Nome |
|---|---|
| Tipo de resposta | `ContextoPrescricao` |
| Método de service | `ContextoParaPrescrever` |
| Tipo de resposta da exclusão | `ResultadoExclusaoPasse` |
| Método de service | `ExcluirPasse` |

Mesma disciplina para qualquer nome novo: **conferir contra o pacote inteiro**, não contra o arquivo em que se está escrevendo. `Collection` (já usada por `agendamentos`) é o precedente de por que as constantes novas são `CollectionPrescricoes`/`CollectionPasses` e não `Collection` de novo.

### A11c — Assinaturas: `Principal` só onde há autoria

Seguindo `backend-go.md` §4 ("não infle a assinatura de algo que não grava autor"): `CriarPrescricao`, `CancelarPrescricao`, `RegistrarPasse` e `ExcluirPasse` recebem `pr pessoas.Principal` (gravam `createdBy`, e o audit precisa de `PessoaID` + `Nome`). `ListCheckin` e `Historico` recebem `callerRoles map[string]string`, como `ListAgendamentos` já faz — são leitura pura, sem autoria.

`ContextoParaPrescrever` é leitura mas recebe `pr` mesmo assim, e a razão é específica: o campo `podePrescrever` da resposta compara `pr.PessoaID` com o `actualVolunteerPessoaId` do agendamento. Sem o `Principal` ele teria de receber um `pessoaId` solto por parâmetro — e id de ator vindo de fora do middleware é exatamente o que `backend-go.md` §4 proíbe.

### A12 — Erros e textos

Todas as mensagens de erro da API em pt-BR, no formato já usado no pacote (`&HTTPError{Code, Message}` → `{"error": "..."}`). Os textos reusados literalmente onde a política é a mesma que já existe ("pessoa não encontrada", "esta pessoa foi mesclada com outra; busque novamente") — divergir de letra em política idêntica é o que produziu o achado de string duplicada do eval da P10.

## Contrato de API

Todas as rotas entram no `Router()` já existente do `atendimento`, dentro do mesmo `r.Group` que aplica `pessoas.RequirePrincipal()`. **Papel mínimo em todas: `roles.atendimento` presente (qualquer valor)** — a única restrição adicional é de *identidade* (não de papel) na criação de prescrição.

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|---|---|---|---|---|---|
| `GET` | `/atendimento/checkin?date=YYYY-MM-DD` | — | `200` `CheckinItem[]` | Bearer | `roles.atendimento` |
| `POST` | `/atendimento/prescricoes` | `{appointmentId, totalPrescrito, vincularPasseId?}` | `201` `Prescricao` | Bearer | `roles.atendimento` **+ ser o `actualVolunteer` do agendamento** |
| `GET` | `/atendimento/prescricoes/contexto?appointmentId=` | — | `200` `ContextoPrescricao` | Bearer | `roles.atendimento` |
| `PATCH` | `/atendimento/prescricoes/{id}` | `{status: "cancelado"}` | `200` `Prescricao` | Bearer | `roles.atendimento` |
| `POST` | `/atendimento/passes` | `{pessoaId?, prescricaoId?, appointmentId?, sessionDate}` | `201` `Passe` | Bearer | `roles.atendimento` |
| `DELETE` | `/atendimento/passes/{id}` | — | `200` `ResultadoExclusaoPasse` | Bearer | `roles.atendimento` |
| `GET` | `/atendimento/historico/{pessoaId}` | — | `200` `HistoricoPessoa` | Bearer | `roles.atendimento` |

**`GET /checkin`** — `date` ausente = hoje em `America/Toronto` (mesmo helper `todayToronto()` do pacote). Devolve as três fontes já combinadas, ordenadas e com identidade resolvida.

**`CheckinItem`** — discriminador `tipo` + bloco de identidade comum + payload do tipo. Campos de tipo não-aplicável saem `null` (`omitempty` nos ponteiros):

```
tipo: "agendamento" | "prescricao" | "passeAvulso"
pessoaId, name, phone          identidade resolvida por join (name = placeholder se órfã)
recebeuPasseHoje: bool         a pessoa tem algum passe com sessionDate == D
passeHojeId: string            "" se não; id do passe do dia (alvo do "desfazer")
agendamento: Agendamento|null   preenchido só em tipo="agendamento" (shape já existente, com locked)
prescricao:  Prescricao|null    preenchido só em tipo="prescricao"
passe:       Passe|null         preenchido só em tipo="passeAvulso"
```

**`POST /prescricoes`** — `appointmentId` é a única origem possível (PSS-004): `pessoaId`, identidade e voluntário saem dele, nunca do corpo. `vincularPasseId` ausente/`""` = não vincular; presente = confirmação explícita de PSS-016, revalidada no servidor (o passe tem de ser avulso, da mesma pessoa e da mesma data). Erros: `400` total < 1; `400` agendamento não `realizado` ou sem voluntário efetivo; `403` quem chama não é o `actualVolunteer`; `400` passe a vincular inválido; `404` agendamento inexistente.

**`GET /prescricoes/contexto`** — alimenta o formulário antes de submeter, para que os dois avisos de BR sejam possíveis sem inventar semântica de `409`: `{pessoaId, name, phone, podePrescrever: bool, motivo: string, prescricaoAtiva: Prescricao|null, passeAvulsoHoje: Passe|null}`. `prescricaoAtiva` preenchida = a UI avisa que ela será concluída (PSS-007, jornada J03); `passeAvulsoHoje` preenchido = a UI oferece a vinculação (PSS-015/016).

**`PATCH /prescricoes/{id}`** — único patch aceito é `{"status":"cancelado"}` (PSS-018). Qualquer outro campo ou valor → `400`. Prescrição que não está `ativo` → `409`. Não há edição de `totalPrescrito` (não-objetivo do `Analyst.md`).

**`POST /passes`** — três formas de chamada, distinguidas pelo que vem preenchido:

| Chamada | Campos | Semântica |
|---|---|---|
| "Nova pessoa para passe" | `pessoaId` + `sessionDate` | `pessoaId` vem do `PessoaPicker` → **rejeita tombstone**; vinculação automática pela regra abaixo |
| "Recebeu passe" em prescrição | `prescricaoId` + `sessionDate` | vinculado à série indicada; `pessoaId` sai dela, ignorado se enviado |
| "Recebeu passe" em agendamento | `appointmentId` + `sessionDate` | `pessoaId` sai do agendamento (**resolve** tombstone); vinculação automática pela regra abaixo (PSS-019) |

> **Regra de vinculação uniforme, por pessoa (correção R1-B5).** Sempre que a chamada **não** nomeia uma série explicitamente, o servidor procura a série `ativo` daquela pessoa e vincula se existir; só nasce avulso (`prescricaoId = ""`) quando ela não tem nenhuma. PSS-019 enunciava isso só para o caminho do agendamento — aplicar a mesma regra ao caminho do `pessoaId` é o que faz a pessoa com **série ativa oculta pela janela de 28 dias** voltar a progredir ao aparecer na porta (o edge case do `Analyst.md`). Com a regra só no caminho do agendamento, o passe dela nasceria avulso e a série ficaria parada para sempre — a janela de visibilidade viraria, na prática, um cancelamento silencioso. "Avulso" passa a significar **"a pessoa não tinha série ativa"**, nunca "por qual porta o passe entrou".

`sessionDate` fora de `[hoje−15d, hoje]` → `400` (mesma janela e mesmo texto-espelho do walk-in). Corpo sem nenhum dos três discriminadores → `400`. `prescricaoId` de série não-`ativo` → `409`.

**`DELETE /passes/{id}`** — `200` com `ResultadoExclusaoPasse` (correção R1-B4: `204` sem corpo não conseguiria explicar a supressão de reversão do A8):

```
ResultadoExclusaoPasse: { prescricaoId, revertidaParaAtiva: bool, motivo: string }
```

`motivo` só é preenchido quando a reversão foi **suprimida** (`"a série permanece concluída porque esta pessoa já tem outra série ativa"`), para a UI dizer à operadora por que a série não voltou. `404` se o passe não existe. Toda a reversão de PSS-014 acontece aqui (A6/A8).

**`GET /historico/{pessoaId}`** — `{pessoaId, name, phone, prescricoes: Prescricao[], passes: Passe[]}`, ordenados do mais recente para o mais antigo, **sem** filtro de janela nem de status (é o único lugar onde a prescrição oculta pelos 28 dias aparece). Resolve a cadeia de mesclagem do `pessoaId` pedido e responde com o **canônico** — mesmo comportamento de `GET /pessoas/{id}` (AD-043 D2), inclusive `404` para id inexistente.

> Rota é `/atendimento/historico/{pessoaId}`, não `/atendimento/pessoas/{id}/historico` (R1-N1): o recurso é o histórico **de passes** do módulo AF, e pendurá-lo sob um `pessoas` aninhado sugeriria um sub-recurso do catálogo, que é entidade de plataforma com dono e gate próprios.

### Formas de `Prescricao` e `Passe` no wire

```
Prescricao: id, appointmentId, pessoaId, name*, phone*, totalPrescrito, passesRecebidos,
            ultimoPasseEm ("" | "YYYY-MM-DD"), status, createdAt, createdBy, prescritoPorNome*, updatedAt
Passe:      id, pessoaId, name*, phone*, sessionDate, prescricaoId (""=avulso),
            appointmentId (""=nenhum), createdAt, createdBy, updatedAt
```

`*` = **derivado por join, nunca persistido** (§Modelo de dados). Mesmo idioma de `Agendamento.Name`/`Phone` desde a P7 e dos dois `*VolunteerName` desde a #8b.

### Nota de contrato — o que não muda

Nenhuma rota existente muda de shape. `GET /atendimento/agendamentos` continua idêntica (a recepção deixa de chamá-la, a gerência continua chamando). `Referencias` do `pessoasmerge` ganha dois campos — acréscimo aditivo e compatível, terceiro precedente seguido (P6 e a spec paralela fizeram o mesmo).

## Modelo de dados Firestore

Duas coleções novas, top-level. Nenhuma coleção existente muda de schema.

### `prescricoes/{autoId}`

| Campo | Tipo | Notas |
|---|---|---|
| `appointmentId` | string | agendamento de origem; sempre preenchido (PSS-004 não tem outra porta) |
| `pessoaId` | string | **obrigatório**, canônico (cadeia resolvida na escrita). Classe de referência da mesclagem |
| `totalPrescrito` | int | ≥ 1, imutável |
| `passesRecebidos` | int | nasce 0 (ou 1 na conversão de PSS-017); só muda por criação/exclusão de passe |
| `ultimoPasseEm` | string | `""` = nenhum; senão `YYYY-MM-DD` da sessão do último passe vinculado (A4) |
| `status` | string | `ativo` \| `concluida` \| `cancelado` |
| `mergedInto` | string | `""` = série viva; senão, id da série que a absorveu na consolidação (A9). Mesmos nomes e semântica de `Pessoa.mergedInto` |
| `mergedAt` | timestamp \| nil | `nil` enquanto viva |
| `createdAt` / `createdBy` / `updatedAt` | timestamp / string / timestamp | `createdBy` = `pr.PessoaID` (AD-041); é também o "prescrito por" (A5) |

> **`mergedInto` obriga filtro em toda leitura de "série ativa desta pessoa"** — `RegistrarPasse`, `ExcluirPasse`, a fonte 2 da lista de check-in. Uma série absorvida continua com `status` intacto (o status descreve a série, não o destino dela), então filtrar por status **não** basta: sem `mergedInto == ""`, a consolidação criaria de volta a ambiguidade que ela existe para resolver. O histórico é a exceção deliberada: mostra a absorvida, sinalizada.

**Não persistidos:** `name`, `phone`, `prescritoPorNome` — join com `pessoas/{pessoaId}` e `pessoas/{createdBy}` no momento da resposta.

### `passes/{autoId}`

| Campo | Tipo | Notas |
|---|---|---|
| `pessoaId` | string | **obrigatório**, canônico. Classe de referência da mesclagem |
| `sessionDate` | string | `YYYY-MM-DD`; janela `[hoje−15d, hoje]` na escrita |
| `prescricaoId` | string | `""` = avulso |
| `appointmentId` | string | `""` = nenhum; usado pela exclusão da fonte 3 (PSS-001) |
| `createdAt` / `createdBy` / `updatedAt` | timestamp / string / timestamp | — |

**Não persistidos:** `name`, `phone`.

> **Por que `passes` tem `updatedAt` se um passe nunca é editado:** para caber na família *uniforme* da tabela de descritores do `pessoasmerge` (A9), que carimba `updatedAt` ao re-apontar `pessoaId`. Foi a **ausência** de `updatedAt` que tirou `logins` do descritor na spec paralela (R2-W2 dela). Nasce igual a `createdAt` e só a mesclagem o move. Comentar isso no `types.go` — sem a explicação, o campo parece morto e alguém o remove.

### Índices secundários

**Nenhum.** As quatro consultas são de igualdade em campo único (§Abordagem A3), servidas por índice automático. `firestore.indexes.json` **não** muda — e isso é asserção verificável: um passo de tasks roda as consultas novas contra o emulador e falha se alguma pedir índice.

Assimetria a **não** copiar por analogia: o `fieldOverrides` de `reservas.pessoaId` existe porque `reservas` é subcoleção varrida como **collection group** pela mesclagem. `prescricoes` e `passes` são coleções simples — não precisam de override equivalente. (Mesma armadilha que o Passo 17 da spec paralela documenta para `agendamentos`.)

### `firestore.rules`

**Sem mudança.** O SPA não lê nenhuma das duas coleções diretamente — toda leitura passa pelo backend via `apiFetch` (Q5 do `Analyst.md`, AD-038 mantido). O default deny-all continua valendo para elas, que é o estado correto.

### Migração de dado

**Nenhuma.** Coleções novas, banco pré-lançamento, nenhum passe legado (memória de projeto: lançamento com banco limpo). A P3 embutida elimina por construção o backfill que a sequência original teria exigido.

### Rollback

Reverter o código deixa duas coleções órfãs no Firestore, sem leitor — inertes e sem custo. Nenhuma escrita desta mordida altera documento pré-existente, com uma exceção declarada: **a extensão da mesclagem** (A9) passa a re-apontar `pessoaId` de prescrições e passes. Reverter só essa parte volta ao estado "mesclagem não enxerga passes", que é o estado de hoje — sem corromper nada já re-apontado.

## Smoke end-to-end (Playwright)

**Aplica? Sim.** A mordida reescreve uma rota que a recepção percorre no browser, habilita um card do hub que estava desabilitado, cria uma rota nova e adiciona quatro fluxos de mutação por formulário/botão — o caso central de AD-023 e da L-001 (unit + `svelte-check` + `build` não disparam submit).

### Matriz de acesso por role

Rotas tocadas. `atendimento` = voluntária (`roles.atendimento: "voluntario"`), `atendente` = `roles.atendimento: "atendente"` — os dois já semeados em `users.ts` desde a #8a/#8b.

| Rota | `atendimento` | `atendente` | `almoco` | `sem-role` |
|---|---|---|---|---|
| `/atendimento/recepcao` (lista de check-in) | acessa | acessa | redireciona | redireciona `/espera` |
| `/atendimento/passes` (histórico, rota nova) | acessa | acessa | redireciona | redireciona `/espera` |
| `/atendimento/agendamentos` (ação de prescrever) | acessa a tela; **não vê** a ação de prescrever | acessa; vê a ação **só nos próprios** atendimentos | redireciona | redireciona `/espera` |

A terceira linha é a única assimétrica e é a que importa: a diferença não é de rota, é de **item** — a ação aparece por agendamento, comparando `actualVolunteerPessoaId` com a Pessoa do ator. A negativa real é do servidor (`403`); o teste cobre a ausência do botão (defesa em profundidade) **e** o `403`, como `af-atendente.test.ts` já faz para a trava.

### Happy-paths críticos (arquivo novo `frontend/e2e/passes.test.ts`)

1. **Passe avulso pela porta** — como `atendimento`, em `/atendimento/recepcao`: "Nova pessoa para passe" → `PessoaPicker` cria/escolhe → confirma → **a pessoa aparece na lista** com marca de passe do dia. Asserção sobre o estado pós-mutação, não sobre o snackbar (⚠️ teste sensível a relógio — `AUTO_CLOSE_MS`).
2. **Prescrever e progredir** — como `atendente`, em `/atendimento/agendamentos`, sobre um agendamento `realizado` **do próprio**: prescrever total 2 → ir a `/atendimento/recepcao` → a prescrição aparece na lista com progresso `0 de 2` → "Recebeu passe" → progresso `1 de 2` → "Recebeu passe" de novo → **a entrada some da lista** (série concluída).
3. **Exclusão reverte** — na sequência do 2: abrir o histórico da pessoa, excluir o último passe → a prescrição **volta** à lista de check-in com `1 de 2`. É o sensor da transação de reversão (PSS-014) ponta a ponta.
4. **Ação ausente para quem não é o voluntário efetivo** — como `atendimento`, o mesmo agendamento do 2 **não** oferece prescrever.

Os fluxos 2 e 3 encadeiam de propósito: é a única forma de exercitar progressão e reversão contra estado real. O arquivo tem de ser **idempotente** — limpar `prescricoes`, `passes` e o agendamento semeado via REST com `Authorization: Bearer owner` no início, como `testing.md` §7 prescreve e os arquivos de `caixa-*` já fazem.

### Seed

**Reusa o seed existente.** `atendimento` e `atendente` já existem em `users.ts`; `pessoas` são criadas pelo próprio fluxo via `PessoaPicker`. O agendamento `realizado` com `actualVolunteerPessoaId` do `atendente` é semeado **pelo próprio teste** via REST (não em `global-setup.ts`): é estado específico deste arquivo e semear no setup global o tornaria visível às suítes da #8a/#8b, que contam itens na mesma tela.

### Regressão previsível nos e2e existentes

`atendimento.test.ts` (#8a) e `af-atendente.test.ts` (#8b) exercitam `/atendimento/recepcao` e `/atendimento/agendamentos`. A reescrita da recepção **vai** quebrar locators posicionais — é o terceiro round do mesmo padrão (AD-045 §Achados de execução quebrou dois; AD-046 quebrou mais). Tratado como passo próprio de tasks, não como surpresa do Coder, com a instrução explícita de migrar para `getByRole`/label em vez de reancorar posição.

## Arquivos a criar

| Arquivo | Propósito |
|---|---|
| `backend/internal/atendimento/passes_types.go` | `Prescricao`, `Passe`, `CheckinItem`, `ContextoPrescricao`, `HistoricoPessoa` e os payloads; constantes `CollectionPrescricoes`/`CollectionPasses` e os status de série |
| `backend/internal/atendimento/prescricao_service.go` | `CriarPrescricao`, `ContextoPrescricao`, `CancelarPrescricao` + helpers puros (validação de total, seleção da ativa) |
| `backend/internal/atendimento/passe_service.go` | `RegistrarPasse`, `ExcluirPasse` + o recálculo puro de `ultimoPasseEm` |
| `backend/internal/atendimento/checkin_service.go` | Montagem das três fontes, exclusão cruzada, marcação de "recebeu passe hoje", ordenação, join em lote |
| `backend/internal/atendimento/historico_service.go` | `HistoricoPessoa` (só leitura, sem janela nem filtro de status) |
| `backend/internal/atendimento/passes_handler.go` | As sete rotas novas — camada fina, sem regra |
| `backend/internal/atendimento/prescricao_service_test.go` | Unit sem emulador: permissão, validação, invariantes puros (`nil` client) |
| `backend/internal/atendimento/passe_service_test.go` | Unit sem emulador: janela de data, discriminadores do payload, recálculo de `ultimoPasseEm` |
| `backend/internal/atendimento/checkin_service_test.go` | Unit sem emulador: exclusão cruzada, ordenação, marcação do dia — funções puras sobre fixtures |
| `backend/internal/atendimento/passes_integration_test.go` | Integração sob emulador: as quatro transações, incluindo conclusão automática e reversão |
| `backend/internal/atendimento/checkin_integration_test.go` | Integração: as três fontes contra Firestore real, janela de 28 dias, identidade órfã sem quebrar a lista |
| `backend/internal/pessoasmerge/passes_integration_test.go` | Integração da extensão da mesclagem: prescrições e passes re-apontados, contados no preview, em `reapontadas` e em `residuo`; varredura cobrindo as classes novas |
| `frontend/src/lib/checkin.ts` | Derivações puras da lista (ordenação de fallback, rótulo de progresso, ações por tipo) |
| `frontend/src/lib/checkin.test.ts` | Vitest das derivações |
| `frontend/src/lib/components/atendimento/CheckinPasseCard.svelte` | Card das entradas de prescrição e de passe avulso (identidade + progresso + ações) |
| `frontend/src/lib/components/atendimento/CheckinPasseCard.test.ts` | Teste de componente (progresso, ações por tipo, estado "já recebeu hoje") |
| `frontend/src/lib/components/atendimento/PrescreverPassesForm.svelte` | Formulário de prescrição embutido na gerência (total + avisos de PSS-007/PSS-015) |
| `frontend/src/routes/(app)/atendimento/passes/+page.svelte` | Rota nova: busca de pessoa → histórico só leitura |
| `frontend/e2e/passes.test.ts` | Smoke: matriz de acesso + os quatro happy-paths |

## Arquivos a modificar

### Backend

| Arquivo | Mudança |
|---|---|
| `backend/internal/atendimento/handler.go` | Montar as sete rotas novas no `Router()` existente (dentro do mesmo `r.Group` com `RequirePrincipal`) |
| `backend/internal/atendimento/service.go` | Nada de lógica nova — apenas expor os helpers já privados (`pessoaIdentity`, `resolveVinculoChain`, `todayToronto`, `walkinWindowFloor`) para os arquivos satélite (mesmo pacote: já são acessíveis; o passo existe só se algum precisar de assinatura mais geral) |
| `backend/internal/pessoasmerge/types.go` | `Referencias` ganha `prescricoes` e `passes` (7 → 9) |
| `backend/internal/pessoasmerge/service.go` | **Uma entrada** na tabela de descritores (`passes`) + o **ramo de consolidação** de `prescricoes`, fora dela, ao lado do de `membros` (A9) |
| `backend/internal/pessoasmerge/merge.go` | `contarOperacoes`/`contarOperacoesRodada` passam a contar as classes novas e as escritas do ramo de consolidação — o sétimo e o oitavo lugar (A9) |

### Frontend

| Arquivo | Mudança |
|---|---|
| `frontend/src/lib/types.ts` | `Prescricao`, `Passe`, `CheckinItem`, `ContextoPrescricao`, `HistoricoPessoa`; `Referencias` ganha os dois campos |
| `frontend/src/lib/api.ts` | Os sete métodos novos, seguindo o idioma de `apiFetch` já usado no módulo |
| `frontend/src/routes/(app)/atendimento/recepcao/+page.svelte` | **Reescrita**: consome `GET /checkin` em vez de `listAgendamentos(hoje)`; renderiza os três tipos; ganha "Nova pessoa para passe", "Recebeu passe", excluir passe, cancelar prescrição; mantém encaixe e emergencial |
| `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte` | Ponto de entrada da prescrição nos agendamentos realizados do próprio ator |
| `frontend/src/lib/components/atendimento/AgendamentoCard.svelte` | Ação "Prescrever passes", visível só com `status === "realizado" && actualVolunteerPessoaId === atorPessoaId` (a prop `atorPessoaId` já existe desde a #8b) |
| `frontend/src/lib/components/atendimento/AgendamentoCard.test.ts` | Casos da ação nova (visível/invisível pelos dois eixos) |
| `frontend/src/routes/(app)/atendimento/+page.svelte` | Card "Passes" deixa de ser `disabled` e aponta para `/atendimento/passes` |
| `frontend/src/lib/components/pessoas/MergePessoasPanel.svelte` | Duas linhas novas nas três exibições (a re-apontar, re-apontadas, resíduo) |
| `frontend/src/app.html` | Ligatures novas do subset Material Symbols (progresso/passe/histórico) |

### Testes existentes a ajustar

| Arquivo | Por quê |
|---|---|
| `frontend/e2e/atendimento.test.ts` | Locators da recepção reescrita (#8a) — migrar para `getByRole`/label |
| `frontend/e2e/af-atendente.test.ts` | Idem (#8b) + a gerência ganha um botão novo por card |
| `backend/internal/pessoasmerge/{merge,reconcile}_integration_test.go` | As comparações `!= (Referencias{})` passam a valer sobre **nove** campos — auditar uma a uma (é o R3 da spec paralela, um passo adiante) |

### Documentação

| Arquivo | Mudança |
|---|---|
| `docs/business-rules/atendimento-fraterno/passes-e-prescricoes.md` | PSS-002 e PSS-005 reescritos (vínculo obrigatório); nota da divergência de `ultimoPasseEm` (A4); nota da precedência de PSS-007 sobre a reversão de PSS-014 (A8) |
| `docs/business-rules/atendimento-fraterno/agendamentos.md` | Fecha a nota final de AGD-021 ("fonte `PasseSessao` futura") |
| `docs/business-rules/controle-de-acesso.md` | `BR-ACL-019`: a varredura da mesclagem passa a enumerar as classes novas |
| `docs/design.md` | Blocos de `PrescricaoPasse`/`PasseSessao` alinhados (sem identidade persistida, autoria por `pessoaId`, `concluida`, `ultimoPasseEm` como data) |
| `specs/ROADMAP.md` | #9 e P3 saem quando a mordida fechar |

## Dependências entre passos

### Dependência **entre specs** (dura, bloqueante)

**Os Passos 17–20 (`pessoasmerge`) só podem começar depois que a spec `2026-08-19-catalogo-pessoas-consistencia` estiver implementada e integrada** — em particular o Passo 15 dela, que converte as classes de referência em tabela de descritores. Rodar antes obrigaria esta mordida a inventar a própria estrutura, que é exatamente o que a R9 dela combinou que **não** aconteceria. Se ao chegar nesses passos a tabela não existir no código, **parar e reportar** (§Riscos R2), não improvisar.

Nenhum outro passo desta mordida depende daquela spec: os Passos 1–16 e 21–43 podem rodar antes, durante ou depois.

### Dentro desta mordida

- **1 antes de tudo do backend** — todos os services referenciam os tipos e as constantes de coleção.
- **2 → 3** (`CriarPrescricao` usa os helpers puros, inclusive o helper único de "série ativa desta pessoa"); **2 → 6, 2 → 7, 2 → 8** (os quatro chamam esse mesmo helper); **5 → 6, 5 → 7** (a janela de data e o recálculo são compartilhados pelos dois caminhos de passe).
- **3, 4, 6, 7, 8, 9 → 10 → 10c** — os handlers só chamam services que existem; a montagem das rotas só depois dos handlers.
- **10c → 10b** — o teste de handler exercita as rotas montadas.
- **10c → 11** — a verificação de índice confere as consultas pela forma, com o caminho real já fechado.
- **3, 4 → 12**; **6, 7 → 13**; **8 → 14**; **3, 4, 6, 7 → 15**; **8 → 16** — teste depois do que ele testa.
- **17 → 18 → 18b → 18c → 20**; **18b → 19** — campo, entrada uniforme, ramo de consolidação, contagem do teto, auditoria das comparações, teste. **18c depois de 18b** porque só então se sabe quantas escritas o ramo produz.
- **10c → 21/22** — o frontend só tipa e chama contrato que já existe no backend.
- **22 → 23, 25, 27, 28, 32, 35** — todo componente e rota consome `api.ts`.
- **23 → 24**; **25 → 26**; **29 → 30** — teste depois do artefato.
- **25, 23 → 27** — a recepção compõe o card novo com as derivações puras.
- **28 → 29 → 31** — o formulário existe, o card ganha a ação, a página fia o formulário.
- **32 → 33** — habilitar o card do hub sem a rota é link para 404.
- **27, 29 → 37, 38** — os consertos de e2e existente só fazem sentido depois da tela reescrita e do botão novo.
- **27, 28, 31, 32 → 36** — o smoke novo exercita todas as superfícies.
- **Docs (39–43) por último**, exceto 39, que pode ser escrito junto de 3/7 (as divergências que ele registra são decididas aqui, não descobertas no código). **39b depois de 39** — as jornadas citam as BRs já reescritas.

## Paralelização

Cinco trilhas independentes, com os locks reais nomeados:

| Trilha | Passos | Observação |
|---|---|---|
| **A — núcleo backend** | 1 → 2 → 3 → 4 → 5 → 6 → 7 → 8 → 9 → 10 → 10c → 11 | sequencial por dependência de tipo e de handler |
| **B — testes backend** | 10b, 12–16 | cada um pode ir assim que o alvo fechar; entre si são independentes |
| **C — mesclagem (P3)** | 17 → 18 → 18b → 18c → 19 → 20 | **bloqueada pela spec paralela**; independente das trilhas A/B/D |
| **D — frontend** | 21 → 22 → {23→24, 25→26, 28→29→30} → 27 → 31 → 32 → 33 → 34 → 35 | destrava quando o Passo 10c fecha |
| **E — docs** | 39 → 39b, 40–43 | independente de tudo; 39 pode ser o primeiro passo da mordida |

**File locks a respeitar:**

- **Passos 2, 3 e 4 escrevem o mesmo arquivo** (`prescricao_service.go`) — nunca concorrentes entre si.
- **Passos 5, 6 e 7** idem (`passe_service.go`).
- **Passos 21 e 35** tocam arquivos diferentes, mas o campo novo de `Referencias` em `types.ts` (Passo 21) é pré-requisito do painel (Passo 35) — ordem, não lock.
- **Passos 29 e 30** são arquivos distintos (`.svelte` e `.test.ts`) e podem ser concorrentes; **27 e 37/38** não, porque os consertos leem o DOM que o 27 produz.
- **Passos 18 e 18b escrevem o mesmo arquivo** (`pessoasmerge/service.go`) — nunca concorrentes. **18c é outro arquivo** (`merge.go`), mas depende de 18b por conteúdo.
- **Passos 10 e 10c são arquivos distintos** (`passes_handler.go` e `handler.go`) — foi para isso que o passo foi partido; ainda assim 10c depende de 10.
- A trilha **C inteira** compete com a spec paralela pelos mesmos três arquivos (`pessoasmerge/{types,service,merge}.go`) — é o motivo de ela ser bloqueante e não apenas ordenada.

## Riscos e questões em aberto

Material para o Critic (Fase 3) morder. Os dois primeiros são os que mudam comportamento observável.

### R1 — `ultimoPasseEm` como data de sessão diverge da letra das BRs

A4 grava `YYYY-MM-DD` onde `BR-AF-PSS-012` diz "timestamp atual" e o `design.md` tipa `timestamp`. A divergência é deliberada e argumentada, mas é **divergência de spec**: precisa de comentário no tipo (convenção do `CLAUDE.md`) e de reescrita das BRs no mesmo commit, senão o próximo leitor "conserta" o código de volta e quebra a janela retroativa de PSS-011. O Critic deve verificar se algum consumidor (relatório anual futuro, ordenação do histórico) precisaria da hora do dia — se precisar, a resposta é `createdAt`, que continua lá, não trocar a semântica de `ultimoPasseEm`.

### R2 — A tabela de descritores pode não cumprir o contrato quando esta mordida chegar

A9 e §Dependências assumem que acrescentar uma classe é acrescentar uma entrada. Se a implementação da spec paralela acabar hardcodando seis classes, os Passos 17–20 explodem de escopo em silêncio — o Coder "só acrescenta mais dois blocos", a dívida se paga sozinha na direção errada e o próximo módulo herda oito blocos manuais. **Instrução explícita:** ao chegar no Passo 18, se a tabela não existir ou não aceitar entrada nova sem tocar nos **oito** lugares, **parar e reportar**. Não é falha desta mordida consertar a anterior.

> **Correção (2026-08-19, Round 3 do `sdd-fortalecer` da P12):** a contagem original desta instrução ("seis lugares") estava incompleta — são **oito**. Os dois que faltavam vivem dentro de `reconcileRound`, no backend do `pessoasmerge`: o curto-circuito de rodada vazia (`pessoasmerge/service.go:622-624`) e a arity fixa de `contarOperacoesRodada` (`pessoasmerge/merge.go:130`). Sem esses dois também dirigidos pela tabela, um retardatário isolado da classe nova (F10/`mesclagensAnteriores`) faz o sweep declarar falsa convergência e o registro vira resíduo permanente — vale tanto para `prescricoes` quanto para `passes`.

### R3 — Reversão de PSS-014 sob a precedência de PSS-007 (A8) — ✅ confirmada pela dona

A decisão de **não** reverter `concluida` → `ativo` quando já existe outra série ativa era a única regra desta mordida sem fonte direta numa BR (resolve um conflito entre duas). **Confirmada pela dona em 2026-08-19**, como está: a exclusão decrementa o contador, a série permanece concluída, e a resposta explica por quê. Fica o requisito de execução: a mensagem tem de chegar à operadora (é o motivo de `DELETE` responder `200` com corpo, R1-B4), senão a exclusão parece ter falhado.

### R3b — A consolidação de séries na mesclagem é a operação mais destrutiva desta mordida

O ramo do A9 **soma contadores e re-aponta passes de uma série para outra**. Se estiver errado, o estrago é silencioso e difícil de desfazer: uma pessoa fica com total prescrito maior do que qualquer atendente prescreveu, ou com passes contados duas vezes. Três defesas no plano, e o Critic deve verificar se bastam: (a) a asserção `passesRecebidos == count(passes vinculados)` no teste de integração (Passo 20) é a que fecha PSS-008 e falharia em qualquer um dos dois erros; (b) a série absorvida vira tombstone em vez de ser apagada, então o estado anterior é reconstruível; (c) o audit da mesclagem registra a consolidação. **Não há undo automático** — reverter uma mesclagem já não existia antes desta mordida, e continuar sem ele é herança consciente, não regressão.

### R4 — `prescricoes where status == "ativo"` cresce sem teto

A fonte 2 da lista lê **todas** as prescrições ativas do sistema e filtra a janela de 28 dias em memória (A3). Como PSS-003 nunca muda status por decurso de prazo, uma série abandonada fica `ativo` para sempre — o conjunto só cresce. No volume real (um centro, dezenas de séries por ano) isso é irrelevante por muitos anos, e a alternativa (índice composto `status` + `ultimoPasseEm`) compraria pouco a troco de romper a promessa de zero índice. **Aceito conscientemente, com o limite escrito**: se a coleção passar de alguns milhares de ativas, a consulta vira paginada ou indexada. O Critic deve verificar se há caminho barato de fechar séries antigas que eu não vi (não há BR para isso, e inventar uma seria regra sem fonte).

### R5 — Duas transações concorrentes podem criar duas séries ativas

O invariante de PSS-007 é verificado **dentro** da transação (lê as prescrições da pessoa, conclui a ativa, cria a nova). Duas prescrições simultâneas para a mesma pessoa, de dois atendentes, dependem de o Firestore detectar o conflito do conjunto lido — que é o comportamento serializável documentado, mas envolve uma **query** dentro da transação, não um `Get` de documento. O Critic deve confirmar que o padrão já usado no repositório (`membros.CreateMembro` faz exatamente isso para unicidade de `pessoaId`, AD-040) cobre este caso, e o teste de integração deve exercitar as duas transações concorrentes em vez de assumir.

### R6 — Duplo registro de passe é barrado só na UI

Decisão herdada do `Analyst.md` (bônus): a API não bloqueia dois passes da mesma pessoa na mesma data. Duas abas, ou um clique duplo antes do refetch, produzem dois passes e incrementam a série duas vezes. A correção é excluir (PSS-013). **Aceito** — mas o Critic deve avaliar se vale um guard barato de duplo-clique no cliente (desabilitar o botão durante o request), que não é regra de negócio nova e mata o caso realista.

### R7 — A reescrita da recepção quebra e2e existente

Terceira repetição do padrão (AD-045 e AD-046 quebraram locators posicionais em specs consecutivas). Está previsto como Passos 37/38, mas o risco real é o Coder **reancorar posição** em vez de migrar para `getByRole`/label, e a quarta spec quebrar de novo. O passo diz explicitamente qual conserto é aceitável.

### R8 — `updatedAt` em `passes` parece campo morto

Existe só para o passe caber na família uniforme do descritor de mesclagem (A9). Sem o comentário, é exatamente o tipo de campo que alguém remove por limpeza — e a remoção só quebraria na varredura de reconciliação, meses depois, sem nada ficar vermelho na hora. O comentário no `types.go` é parte do passo, não enfeite.

### R9 — Nome da coleção `passes` é genérico

`prescricoes` e `passes` são top-level e curtos. `passes` em particular é uma palavra que outro módulo poderia querer (passe de evento, passe de almoço). Não há colisão hoje e renomear coleção depois do lançamento é caro. Alternativa considerada e descartada: `passesSessao`/`prescricoesPasse` — mais precisos, mas destoam de `agendamentos`/`membros`/`reservas`, que também são substantivos simples do módulo. Fica registrado para o Critic contestar agora, que é quando ainda é barato.

### Questões em aberto

**Nenhuma.** As duas que o harden abriu foram decididas pela dona em 2026-08-19: a precedência de PSS-007 sobre a reversão de PSS-014 (R3/A8 — confirmada como estava no plano) e o tratamento de séries ativas colidindo na mesclagem (A9 — consolidar as duas numa só, em vez de concluir uma ou bloquear a mesclagem). O desenho de campo a campo da consolidação foi **derivado**, não escolhido: PSS-008 força re-apontar os passes, o que força somar `passesRecebidos`, o que força somar `totalPrescrito` para não quebrar `recebidos ≤ total`; PSS-009 força a conclusão automática quando a soma completa a série. Só duas decisões sobraram livres — qual documento sobrevive (o de criação mais recente, por determinismo) e o que acontece com o absorvido (tombstone em vez de apagar, por AD-041 D6).

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente — extensão do pacote `atendimento` em arquivos satélite, precedente literal de `almoco` (A1); handler fino, regra toda no service
- [x] Contrato de API definido antes de qualquer código — sete rotas, com corpo, resposta, códigos de erro e as três formas de `POST /passes` tabeladas
- [x] Mudança de Firestore identificada — duas coleções novas, **zero índice** (com passo de verificação empírica), **zero mudança em `firestore.rules`**, sem migração
- [x] Auth + checagem de role antes de I/O incluídas no plano — `RequirePrincipal` no grupo já existente; `requireAtendimento` no topo de cada service; a única restrição extra é de identidade (`pr.PessoaID == actualVolunteerPessoaId`), verificada após ler o agendamento, que é o mínimo de I/O possível para ela
- [x] Mutação com audit usa batch/transaction — quatro `RunTransaction`, audit no mesmo commit, leituras antes de escritas (A6); contador lido-e-escrito em vez de `firestore.Increment`, porque a decisão de concluir depende do resultante
- [x] CORS considerado — sem mudança de origem
- [x] Plano de teste cobre service sem emulador (Passos 12–14, funções puras e `nil` client), handler (rotas finas, cobertas pelos integration) e integração sob emulador (Passos 15, 16, 20)
- [x] Smoke e2e decidido explicitamente — **aplica**, com matriz de acesso, quatro happy-paths encadeados (incluindo a reversão), seed reusado e a regressão previsível já como passo próprio
- [x] Nenhum passo modifica vários arquivos não relacionados — 48 passos, um arquivo cada (o Passo 10 foi partido em 10/10c justamente por tocar dois)
- [x] Oportunidades de paralelização e file locks declarados — cinco trilhas, com os locks reais (2/3/4 e 5/6/7 no mesmo arquivo) e a dependência **entre specs** nomeada como bloqueante
- [x] Frontend: sem rota em group novo, sem guard novo, sem `goto` reativo novo — nenhum `if (browser)` entra em jogo; derivações puras em `$lib/checkin.ts` para caberem no coverage de `src/lib/**`
- [x] pt-BR em mensagens de erro retornadas — inclusive reusando literalmente os textos das políticas idênticas já existentes (A12)
