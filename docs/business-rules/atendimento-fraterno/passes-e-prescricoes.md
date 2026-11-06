# Passes e Prescrições — Atendimento Fraterno

Prefixo: `BR-AF-PSS`

Identidade por vínculo com o catálogo (af-passes-prescricoes, absorve a P3
`catalogo-pessoas-passes`): toda `PrescricaoPasse` e todo `PasseSessao`
referencia `pessoaId` do catálogo central de Pessoas — nome e telefone NUNCA
são campos próprios destas entidades. São sempre **join vivo** com
`pessoas/{pessoaId}` no momento da resposta, nunca um snapshot persistido —
uma correção posterior de nome/telefone no catálogo aparece retroativamente
em toda prescrição e todo passe da pessoa, sem migração. `attendeeName`/
`phone` (redação antiga) foram substituídos por este vínculo desde o dia 1;
nenhuma versão anterior com campo próprio de nome/telefone chegou a existir
em produção (lançamento com banco limpo).

---

## Lista de Check-in da Sessão

**BR-AF-PSS-001** — A lista de check-in de uma sessão combina em uma única visualização, para uma data D, três tipos de entrada:
1. **Todos os agendamentos da data D, sem filtro de status.** Os três status `agendado`/`confirmado`/`walk-in` dizem quem é *esperado* na sessão — não são um filtro do que a tela mostra. Filtrar por eles apagaria: o atendimento **emergencial** (nasce direto em `realizado`), o desfazer de **"não compareceu"** e o atalho de **remarcação** — que a Recepção já opera hoje sobre entradas em `cancelado`/`realizado`/`remarcado` *(refinamento do harden, R2-BA — corrige uma leitura literal anterior desta regra)*.
2. `PrescricaoPasse` com `status = ativo` e `ultimoPasseEm ≥ D − 28 dias` (ou `createdAt` — em data, não instante — se nunca recebeu passe), **mais** a série com `status = concluida` cuja conclusão aconteceu na própria data D. Sem esse acréscimo a série desaparece da tela no instante em que o último passe a completa, levando junto o único caminho de desfazer (`BR-AF-PSS-013`/`014`) — o passe que a completou está *vinculado*, não avulso, então não reaparece pela fonte 3. A entrada aparece em **estado terminal**: sem a ação de registrar passe, com a de desfazer; some sozinha no dia seguinte, sem nenhuma escrita *(refinamento do harden, R1-B2)*. Uma série absorvida por consolidação de mesclagem (`mergedInto ≠ ""`, ver `BR-AF-PSS-007`) nunca entra aqui, mesmo com `status = ativo`.
3. `PasseSessao` avulsos com `sessionDate = D` e `prescricaoId = null`, excluindo os que têm `appointmentId` referenciando um agendamento do dia (já representados pela fonte 1).

**BR-AF-PSS-002** — A lista de check-in DEVE oferecer as ações globais:
- **"Nova pessoa para passe"** — registra um `PasseSessao` para uma pessoa do catálogo (busca ou cria via o mesmo autocomplete do resto do sistema; nome/telefone digitados só existem para resolver o vínculo, nunca são gravados como campo do passe)
- **"Walk-in AF"** — cria `Agendamento` com `status = walk-in`

> **O que "avulso" significa mudou no harden (R1-B5 — ver a nota sob `BR-AF-PSS-019`).** Um `PasseSessao` só nasce avulso (`prescricaoId = null`) quando a pessoa não tem NENHUMA série `ativo` no momento do registro — nunca "por qual porta o passe entrou". "Nova pessoa para passe" pode perfeitamente vincular a uma série ativa oculta pela janela de 28 dias.

**BR-AF-PSS-003** — Prescrições com mais de 28 dias sem comparecimento ficam ocultas da lista de check-in, mas permanecem com `status = ativo` para fins de histórico (`GET /historico/{pessoaId}`, sem janela nem filtro de status). O status NÃO é alterado automaticamente — não há job/cron nesta mordida.

---

## PrescricaoPasse — Criação

**BR-AF-PSS-004** — Uma prescrição SOMENTE pode ser criada a partir de um agendamento com `status = realizado` e `actualVolunteerPessoaId` definido, e SOMENTE pela própria Pessoa que consta como `actualVolunteer` desse agendamento (comparação pelo vínculo canônico com o catálogo — a cadeia de mesclagem é resolvida antes de comparar).

**BR-AF-PSS-005** — Ao criar uma prescrição, `pessoaId` é herdado do `pessoaId` do agendamento de origem — resolvendo a cadeia de mesclagem se esse registro tiver sido absorvido depois de o agendamento existir. Nome e telefone NÃO são copiados nem persistidos em nenhum campo próprio: são sempre join vivo com `pessoas/{pessoaId}` no momento da resposta (ver nota de identidade no topo do documento). Os valores iniciais são: `passesRecebidos = 0`, `ultimoPasseEm = ""` (vazio — nunca `null`), `status = ativo`.

**BR-AF-PSS-006** — Total de passes prescrito (`totalPrescrito`) DEVE ser ≥ 1. Valores zero ou negativos são rejeitados.

**BR-AF-PSS-007** — Ao criar uma nova prescrição para uma pessoa que já possui uma `PrescricaoPasse` com `status = ativo`, a prescrição anterior é marcada como `concluida` imediatamente dentro da mesma transação, registrando a quantidade de passes recebidos até aquele momento. **Nunca existem duas prescrições ativas para a mesma pessoa** — este é o invariante central deste documento.

> **Caso da mesclagem de pessoas** *(refinamento do harden, R2-BB — decisão da dona, 2026-08-19: "mesclar duas pessoas com série ativa deve mesclar as duas séries também")*. Este invariante também vale depois de uma mesclagem de duplicatas do catálogo — mas mesclar não é criar, então não é o mecanismo acima que o garante ali. Quando as duas Pessoas mescladas têm, cada uma, uma série `ativo`, a mesclagem NÃO viola o invariante nem descarta uma das séries: ela **consolida as duas numa só**, na mesma transação da mesclagem:
> - sobrevive a série de **criação mais recente**;
> - `totalPrescrito` e `passesRecebidos` **somam** (é a única operação que preserva `passesRecebidos ≤ totalPrescrito` dos dois lados);
> - `ultimoPasseEm` fica com a **maior** das duas datas;
> - todos os `PasseSessao` das duas séries passam a apontar para a sobrevivente (`BR-AF-PSS-008` exige isso: o contador é *exclusivamente* a denormalização dos passes vinculados);
> - a série absorvida ganha `mergedInto` (aponta para a sobrevivente) e `mergedAt`, e **não é apagada** — mesma disciplina de `Pessoa.mergedInto` (autoria é histórica, nada é reescrito);
> - se a soma completar o total, a série resultante conclui automaticamente na mesma transação (`BR-AF-PSS-009`, sem exceção para esta porta de entrada).
>
> Toda consulta de "a série ativa desta pessoa" (registrar passe, excluir passe, a fonte 2 da lista de check-in) filtra `mergedInto = ""` além do status — uma série absorvida mantém o status que tinha (normalmente `ativo`, que é justamente o caso que dispara a consolidação). O histórico é a exceção deliberada: mostra também a série absorvida, sinalizada — é o único registro visível de que a consolidação aconteceu.

---

## PrescricaoPasse — Progressão

**BR-AF-PSS-008** — `passesRecebidos` é incrementado exclusivamente pela criação de um `PasseSessao` vinculado — nunca diretamente. Este invariante é o que torna o campo confiável mesmo depois de uma consolidação de mesclagem (`BR-AF-PSS-007`): o contador sempre bate com a contagem real de `PasseSessao` apontando para a série.

**BR-AF-PSS-009** — Quando `passesRecebidos` atinge `totalPrescrito`, a prescrição é marcada automaticamente como `concluida` dentro da mesma transação Firestore que produziu esse valor — seja a criação de um `PasseSessao` vinculado, seja a vinculação de um passe avulso na criação da prescrição (`BR-AF-PSS-017`), seja a consolidação de duas séries por mesclagem (`BR-AF-PSS-007`). Sem exceção por porta de entrada.

---

## PasseSessao — Criação

**BR-AF-PSS-010** — Uma `PasseSessao` com `prescricaoId = null` é um passe avulso — o que passou a significar **"a pessoa não tinha nenhuma série ativa no momento do registro"**, e não mais "entrou pelo caminho de passe avulso" *(refinamento do harden, R1-B5 — ver a nota sob `BR-AF-PSS-019`)*. Qualquer voluntário com acesso ao módulo AF PODE registrar um passe (avulso ou vinculado) — a restrição de identidade de `BR-AF-PSS-004` vale só para *criar a prescrição*, não para registrar comparecimento contra uma já existente.

**BR-AF-PSS-011** — `sessionDate` aceita datas até 15 dias no passado, em qualquer dia da semana. Datas além dessa janela, ou no futuro, são rejeitadas pela API. _(Nota 2026-09-04: existe um caminho de carga histórica — o importador de dados reais 2026 — em que o limite de 15 dias no passado é suspendível por configuração nomeada, com default `aplicar` idêntico ao de produção; formato e limite futuro nunca são suspensíveis. Ver AD-051 em `specs/STATE.md`.)_

**BR-AF-PSS-012** — Ao criar uma `PasseSessao` com `prescricaoId` definido, a API DEVE executar em uma única transação Firestore:
- Incrementar `PrescricaoPasse.passesRecebidos` em 1 (lido-e-escrito na própria transação, nunca via incremento atômico do banco — a decisão de concluir depende do valor resultante)
- Atualizar `PrescricaoPasse.ultimoPasseEm` com **a data da sessão** (`sessionDate` do passe, `YYYY-MM-DD`) — **não** o instante da escrita *(divergência deliberada, refinamento do harden A4)*. Um passe retroativo (`BR-AF-PSS-011` aceita até 15 dias no passado) tem de contar a partir da data em que a pessoa de fato compareceu — senão a janela de 28 dias (`BR-AF-PSS-003`) mediria comparecimento que não aconteceu naquele dia. Se o `sessionDate` do novo passe for anterior ao `ultimoPasseEm` já registrado, o campo NÃO retrocede: permanece a maior data entre os passes vinculados. `createdAt` continua sendo o instante real da escrita, para auditoria — os dois campos respondem perguntas diferentes.
- Se `passesRecebidos = totalPrescrito`, marcar a prescrição como `concluida` (`BR-AF-PSS-009`)

**BR-AF-PSS-019** — Ao clicar em "Recebeu passe" em um item do tipo **Agendamento** na lista de check-in (distinto de clicar em um item de `PrescricaoPasse` ou de passe avulso), o sistema cria uma `PasseSessao` com `appointmentId` definido. Se existir uma `PrescricaoPasse` com `status = ativo` para a mesma pessoa, o `prescricaoId` da nova `PasseSessao` também é preenchido e `passesRecebidos` é incrementado na mesma transação.

> **Vinculação uniforme, por pessoa** *(refinamento do harden, R1-B5)*. Esta regra deixa de ser exclusiva do caminho do agendamento. Sempre que um registro de passe NÃO nomeia uma série explicitamente — pelo caminho do agendamento (este parágrafo) **ou** pelo caminho de "Nova pessoa para passe" (`BR-AF-PSS-002`) — o sistema procura a série `ativo` daquela pessoa e vincula automaticamente se ela existir; só nasce avulso quando a pessoa não tem nenhuma série ativa (`BR-AF-PSS-010`, redefinido). Sem esta generalização, uma pessoa com série ativa OCULTA pela janela de 28 dias (`BR-AF-PSS-003`) que reaparecesse na porta pelo caminho de "Nova pessoa para passe" — em vez do caminho do agendamento — receberia um passe avulso, e a série ficaria parada para sempre: a janela de visibilidade se tornaria, na prática, um cancelamento silencioso da série.

---

## PasseSessao — Exclusão

**BR-AF-PSS-013** — Qualquer voluntário com acesso ao módulo AF PODE excluir uma `PasseSessao` após confirmação simples, para corrigir erros de input. É a única superfície onde um passe de data anterior (fora da lista de check-in, que é sempre de um dia só) é alcançável — pela tela de histórico por pessoa.

**BR-AF-PSS-014** — Ao excluir uma `PasseSessao` vinculada a uma `PrescricaoPasse`, a API DEVE executar em uma única transação Firestore:
- Decrementar `passesRecebidos` em 1
- Recalcular `ultimoPasseEm` como **a maior `sessionDate`** entre os `PasseSessao` vinculados restantes — desempatando por `createdAt` quando dois passes restantes têm a mesma data — ou `""` se não sobrar nenhum
- Se a prescrição estava `concluida` e o passe excluído era o que havia completado a série, reverter `status` para `ativo`

> **Precedência de `BR-AF-PSS-007` sobre esta reversão** *(refinamento do harden, A8 — cenário: a série A é concluída pelo último passe; o atendente prescreve a série B para a mesma pessoa — B nasce `ativo` livremente, porque A já não estava `ativo`; alguém então exclui o passe que fechou A)*. A leitura literal deste parágrafo mandaria reverter A para `ativo` — e a pessoa ficaria com A e B ativas ao mesmo tempo, o estado que `BR-AF-PSS-007` declara impossível. **A reversão é SUPRIMIDA quando a mesma pessoa já tem outra série `ativo`**: a série excluída permanece `concluida`, o contador é corrigido normalmente (o passe realmente deixou de existir), e a resposta da API explica o motivo pelo qual não reverteu — nunca em silêncio, ou a operadora concluiria que a exclusão falhou. `BR-AF-PSS-007` (nunca duas ativas para a mesma pessoa) é o invariante absoluto; esta reversão é conveniência de correção de input, e cede quando os dois colidem.
>
> **Só a prescrição MAIS RECENTE da pessoa é elegível para reverter** *(achado residual F2 da Fase 5, resolvido 2026-08-25, decisão da dona — cenário: série A, ainda `ativo` e não completa, é forçada a `concluida` por `BR-AF-PSS-007` quando a série B nasce para a mesma pessoa; B é depois CANCELADA; alguém exclui um passe antigo de A)*. O guard de A8 acima ("outra série `ativo`") não cobre este caso — B já não está `ativo` quando o passe de A é excluído. Mas A não foi concluída por ter batido o total: foi encerrada só porque B nasceu. Reabri-la reviveria uma série que a pessoa já deixou para trás. A API verifica se existe **qualquer** `PrescricaoPasse` da mesma pessoa com `createdAt` posterior ao da série sendo excluída — mesmo que essa mais nova já tenha sido cancelada. Se existir, a reversão é SUPRIMIDA (mesmo idioma de resposta do A8: motivo explícito, nunca silêncio); só a série vigente (a mais recente por `createdAt`, sem nenhuma sucessora) pode voltar a `ativo` por esta via.

---

## Conversão de Passe Avulso para Prescrição

**BR-AF-PSS-015** — Quando o `actualVolunteer` cria uma nova prescrição e existe uma `PasseSessao` avulsa do mesmo dia para a mesma pessoa, o sistema DEVE oferecer a opção de vincular o passe avulso à nova prescrição.

**BR-AF-PSS-016** — A vinculação requer confirmação explícita do atendente (um toque ou uma tecla). NÃO é automática.

**BR-AF-PSS-017** — Se a vinculação for confirmada: `PasseSessao.prescricaoId` recebe o id da nova prescrição, `passesRecebidos` inicia em 1 e `ultimoPasseEm` inicia com a `sessionDate` desse passe. Se recusada: `passesRecebidos` inicia em 0 e `ultimoPasseEm` em `""`, normalmente. Se o total prescrito já é 1, a vinculação confirmada completa a série na própria transação de criação (`BR-AF-PSS-009`).

---

## Cancelamento de Prescrição

**BR-AF-PSS-018** — Qualquer voluntário com acesso ao módulo AF PODE cancelar uma `PrescricaoPasse` com `status = ativo`, com confirmação prévia. Ao cancelar, `status` é atualizado para `cancelado` e a prescrição é removida da lista de check-in. Uma prescrição `concluida` não pode ser cancelada — só `ativo` admite esta transição.
