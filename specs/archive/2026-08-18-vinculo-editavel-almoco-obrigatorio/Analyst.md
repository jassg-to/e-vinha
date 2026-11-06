# Analyst: Vínculo obrigatório no Almoço (P11)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
>
> **Reconciliado com a P10 em 2026-08-18.** Esta spec foi escrita em 2026-08-16,
> quando a `vinculo-editavel` (P10) ainda estava na Fase 1. As Fases 2 e 3 da P10
> fixaram detalhes de design que esta spec pressupunha de outro jeito. Os trechos
> marcados **"Correção contra a Architect.md da P10"** são dessa reconciliação e
> citam a seção de origem; o restante é o texto original de 2026-08-16. A
> reconciliação levantou duas decisões que a dona fechou no mesmo dia — **Q6**
> (identidade por HTTP, vínculo ao vivo) e **Q7** (fim do desvínculo).

## Objetivo

**Escopo:** Complex

A P10 (`vinculo-editavel`) tornou o vínculo `pessoaId` da reserva **visível e
corrigível**, mas manteve o Almoço aceitando reserva sem vínculo — decisão
deliberada da P10, porque forçar sem antes ter conserto e adoção multiplicaria
registro errado sem saída. Com a P10 fechada, esse pré-requisito existe.

Esta mordida fecha a lacuna que a P9 (AD-043) e a P7 (`agendamento-pessoa-
obrigatoria`) já fecharam nos outros dois cantos do catálogo: o Almoço passa a
**exigir** vínculo com o catálogo de Pessoas, espelhando o padrão do Atendimento —
toda reserva nasce vinculada, e `name`/`contact` deixam de ser texto livre gravado
no documento para virar **leitura viva** (join) da `Pessoa`, exatamente como
`Agendamento.Name`/`Phone` desde a P7.

**Motivação de negócio (não é preferência de arquitetura):** a dona depende desta
migração para o **catálogo central de pessoas** como pré-condição de lançamento do
sistema. Não há dado de produção a preservar — o banco será limpo antes do
lançamento (ação operacional de deploy, fora do código desta mordida). Por isso
esta spec **não** carrega backfill, script de migração, nem estado "legado" —
diferente do precedente da P7, que teve que conviver com dado pré-lançamento.

**Papéis atendidos:** Caixa e Reservador (`roles.almoco`) — os únicos criadores de
reserva.

## Escopo

**Incluído:**

- **`pessoaId` obrigatório na criação de reserva** (`POST`, regular e walk-in).
- **`pessoaId` obrigatório nos dois lados da divisão** (`POST .../divisao`), com
  herança do `pessoaId` da reserva original quando um lado omite o campo.
- **`name`/`contact` da reserva viram derivados** — leitura por join com a `Pessoa`
  vinculada, no momento da resposta (`GET`/`POST`/`PATCH`/listagem), nunca mais
  persistidos no documento `eventos/{id}/reservas/{reservaId}`.
- **Resolução de identidade por HTTP nas duas telas que hoje leem o documento cru**
  — tabela do Caixa e folha de takeout impressa. Elas continuam recebendo a reserva
  (e o `pessoaId`) por `onSnapshot`, e passam a resolver nome/telefone pelo backend,
  sem subscription. Ver Q6 e a nota abaixo da tabela de edge cases. A **Cozinha não
  entra**: não lê `name`/`contact` em lugar nenhum.
- **Remoção da checagem de duplicidade por nome/contato** na criação — superada
  pela checagem por `pessoaId` (já existente, `BR-ALM-RSV-027`).
- **Ajuste das três superfícies de criação/edição** que hoje coletam nome/contato
  como texto livre paralelo ao vínculo: criação de reserva, walk-in do Caixa,
  divisão. `PessoaPicker` já é usado nas três (P7 nunca as tocou); a mudança é de
  validação (bloquear submit sem vínculo resolvido), não de componente novo.
- **Extensão do padrão "dois caminhos explícitos" da P10** (correção inline da
  `Pessoa` + ação separada de troca) para as superfícies de **edição** de reserva
  que hoje editam nome/contato como texto livre: página de detalhe da reserva e
  edição inline no Caixa. Isso substitui a decisão da P10 (Q5) de a reserva manter
  snapshot próprio — não há mais snapshot para manter.

  ⚠️ **Correção contra a Architect.md da P10 (2026-08-18).** Quando esta spec foi
  escrita (2026-08-16) a P10 ainda não tinha Fase 2, e a frase acima subestimava o
  trabalho em três pontos que o design final da P10 fixou:

  - O par de telas de reserva **já vai ter** um controle compartilhado,
    `frontend/src/lib/components/pessoas/VinculoPessoaControl.svelte` (P10
    Architect §Abordagem 5; `tasks.md` passos 19-22). Ele resolve a identidade por
    `api.getPessoa` e expõe **vincular / trocar / desvincular** — mas **não** tem
    correção inline da `Pessoa`: esse caminho, na P10, existe só no formulário de
    agendamento (§Abordagem 4). Logo esta mordida **modifica** o componente
    existente; não é "nenhum controle novo" nem componente do zero.
  - O componente semeia os campos de rascunho do `PessoaPicker` **a partir do
    snapshot `name`/`contact` da reserva** (P10 `tasks.md` passo 19; Architect §5,
    primeira decisão interna). Esta mordida apaga o snapshot — a fonte de semente
    some e passa a ser a identidade resolvida da `Pessoa` vinculada.
  - A ação **desvincular** sai do componente (ver §Comportamento) — vínculo
    obrigatório não convive com um botão que o remove.

**Excluído (não-objetivos):**

- **Backfill ou migração de dado existente.** Não tem legado — o banco é limpo
  antes do lançamento. Nenhum script de varredura faz parte desta mordida.
- **Mudar o comportamento de desvínculo do `PessoaPicker`** (`onNomeInput` zera
  `pessoaId`). Continua correto — é o mecanismo que já impede submissão sem
  vínculo resolvido, via `requireVinculo` + guarda manual (mesmo padrão do
  Atendimento).
- **Tocar a lógica de capacidade, pagamento ou check-in.** Nada aqui muda.
- **Tocar `BR-ALM-RSV-028`** (divisão aceita `pessoaId` idêntico nos dois lados) —
  continua valendo; a herança de `pessoaId` ausente nesta mordida é consistente
  com ela, não a substitui.
- **Propagar a divisão para o Atendimento.** Escopo é só Almoço.
- **Wipe do banco em si.** Ação operacional de deploy — pré-condição desta
  mordida, não entregável dela.

## Comportamento

- Quando o operador tenta criar uma reserva (regular ou walk-in) sem `pessoaId`
  resolvido, o sistema deve bloquear o envio — tanto na UI (guarda antes do
  submit) quanto na API (rejeição, nenhuma escrita).
- Quando o operador digita um nome sem selecionar sugestão nem criar uma `Pessoa`
  nova, o sistema deve impedir a submissão até o vínculo ser resolvido — a criação
  de `Pessoa` a partir do nome digitado (já existente no `PessoaPicker`) é o
  caminho normal para quem não está no catálogo ainda, inclusive na porta sem
  telefone.
- Quando uma reserva é criada, o sistema deve gravar `pessoaId` e não gravar
  `name`/`contact` como campos próprios do documento.
- Quando a reserva (ou uma lista de reservas) é lida, o sistema deve mostrar
  `name`/`contact` vivos da `Pessoa` vinculada — corrigir o nome no catálogo passa
  a valer para toda reserva que aponte para aquela `Pessoa`, inclusive as já
  criadas.
- Quando a tela é uma das que acompanham o evento em tempo real (tabela do Caixa,
  folha de takeout), o **vínculo** deve chegar ao vivo e a **identidade** não
  precisa: `pessoaId` continua vindo pelo `onSnapshot` do documento, e
  `name`/`contact` são resolvidos por chamada HTTP ao backend, sem subscription.
  Uma correção de nome no catálogo pode levar um refresh para aparecer nessas
  telas; uma troca de `Pessoa`, não. *(Decisão da dona, 2026-08-18 — detalhe e
  motivo na nota abaixo da tabela de edge cases.)*
- Quando o operador divide uma reserva, cada lado deve ter um `pessoaId`
  resolvido — se o payload de um lado não trouxer o campo, o sistema deve herdar
  o `pessoaId` da reserva original para aquele lado.
- Quando os dois lados da divisão herdam ou recebem o mesmo `pessoaId`, o sistema
  não deve bloquear — comportamento normal, não duplicidade.
- Quando o operador edita nome ou telefone a partir da tela de reserva (detalhe ou
  Caixa), o sistema deve gravar a correção na `Pessoa` vinculada, não em um campo
  próprio da reserva.
- Quando o operador quer trocar a `Pessoa` vinculada a uma reserva existente, o
  sistema deve oferecer uma ação separada da correção de nome/telefone — mesmo
  padrão que a P10 já estabeleceu para o agendamento.
- Quando há **troca de `Pessoa` pendente** (escolhida no picker, ainda não salva) e
  o operador tenta corrigir nome/telefone, o sistema deve desabilitar a correção
  inline e mostrar a identidade recém-escolhida em leitura, com a dica de salvar
  primeiro. A correção inline endereça **sempre o vínculo persistido**, nunca o
  pendente. *(Contrato fixado pela P10 na Fase 3 — `CriticReview.md` R2-W7,
  `tasks.md` passo 23 exigência 0: sem essa regra, corrigir o nome depois de
  escolher outra `Pessoa` grava na `Pessoa` errada, e as duas leituras são
  defensáveis. A P11 herda a regra em vez de reabrir a ambiguidade.)*
- Quando um `PATCH` de reserva pede a **remoção** do vínculo (`pessoaId` como
  `null` ou string vazia), o sistema deve rejeitar com erro de campo obrigatório e
  não gravar nada — mesmo tratamento que o agendamento tem desde a P7. Omitir o
  campo continua sendo no-op que preserva o vínculo atual.

  ⚠️ **Correção contra a Architect.md da P10.** A P10 entrega o desvínculo como
  caminho real e testado: `PATCH` com `null`/`""` grava `""` (Architect §Abordagem
  1, tabela de três estados, e §Contrato de API, linha do PATCH da reserva),
  `patchPessoaId` devolve `null` para isso (`tasks.md` passo 14) e o botão existe
  no `VinculoPessoaControl` (passo 19). Sem esta cláusula, o "não há mais caminho
  de reserva órfã" desta mordida (§Delta REMOVIDO) seria falso — o desvínculo via
  PATCH continuaria aberto.
- Quando o `pessoaId` de uma reserva aponta para uma `Pessoa` ausente (caso
  defensivo — não há caminho de exclusão de `Pessoa` hoje), a leitura deve cair no
  mesmo placeholder de identidade já usado por `Membro`/`Agendamento`.
- Quando o `pessoaId` de uma reserva aponta para uma `Pessoa` absorvida numa
  mesclagem, a leitura deve resolver para a `Pessoa` canônica da cadeia — mesmo
  comportamento que `Agendamento` já tem desde a P4/P6.

## Regras e restrições

- Sempre validar `actorUID` via `middleware.UIDFromContext`; permissão
  (`roles.almoco`) antes de qualquer I/O Firestore.
- Existência do `pessoaId` validada na mesma transação da escrita, leitura antes
  de escrita — mesmo padrão já usado por `CreateReserva`/`SplitReserva`.
- Um `pessoaId` que aponte para `Pessoa` absorvida resolve para a canônica antes
  de gravar — nunca grava tombstone (mesma regra que a P10 já aplicou à troca).
- Mutação + audit no mesmo batch/transaction (AD-002).
- **A checagem de duplicidade por `pessoaId` no mesmo evento continua** — 409
  *soft*, dispensável por `force`, e continua **não se aplicando à divisão**
  (`BR-ALM-RSV-027`/`028`, inalteradas neste ponto).
- Strings de UI e mensagens de erro em pt-BR.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Walk-in na porta sem telefone | Continua válido — `PessoaPicker.criarNova()` só exige nome; `Pessoa.phone` pode ficar `""`. O que deixa de ser válido é **não ter `Pessoa` nenhuma**, não é não ter telefone. |
| Divisão: os dois lados omitem `pessoaId` no payload | Os dois herdam o `pessoaId` da reserva original — nunca fica vazio, porque a original já era obrigatoriamente vinculada. |
| Divisão: um lado explicita `pessoaId` diferente da original | Payload autoritativo — grava o que foi enviado, mesmo espírito de hoje. |
| Correção do nome da `Pessoa` depois de várias reservas criadas | Todas as reservas que apontam pra ela leem o nome novo — não há mais snapshot divergente a reconciliar (o non-goal D10 da P9 deixa de existir aqui). |
| `pessoaId` órfão (Pessoa ausente, sem passar por merge) | Placeholder de identidade ausente, mesmo padrão de `Membro`/`Agendamento`. Caso defensivo — não há caminho de produto que leve a isso hoje. |
| Folha de takeout impressa | **Muda de fonte, não de saída.** Hoje não lê resposta de API: consome o documento cru do Firestore (`fetchReservasOnce`). Continua imprimindo nome/telefone, agora resolvidos por HTTP no carregamento — a folha já é carga única por design ("instantâneo de início de dia"), então não-realtime não custa nada aqui. |
| Busca e ordenação do Caixa por nome/contato (`filterBySearch`, `sortRows`) | **Continuam funcionando, sobre identidade resolvida por HTTP.** A tabela segue vindo do `onSnapshot` (inclusive `pessoaId`); nome/telefone entram por join HTTP e alimentam filtro e ordenação como hoje. |
| Correção de nome no catálogo com o Caixa já aberto | Pode levar um refresh para aparecer na tabela e na folha — **aceito** (dona, 2026-08-18): identidade não precisa ser viva no Almoço. |
| Troca de `Pessoa` de uma reserva feita em outro dispositivo | **Precisa aparecer ao vivo.** `pessoaId` vem pelo `onSnapshot`, então a linha do Caixa muda de dono na hora, e a identidade correspondente é re-resolvida em seguida — nunca pode continuar exibindo o nome da `Pessoa` anterior. |
| Reserva antiga sem vínculo, pré-migração | Não existe — banco limpo antes do lançamento. Se algum dia reaparecer dado assim (restauração de backup, por exemplo), cai no mesmo placeholder de identidade ausente — não é um estado que a API precisa aceitar em escrita nova. |

### Realtime × leitura viva: `pessoaId` ao vivo, identidade por HTTP (resolvido, dona 2026-08-18)

As duas linhas corrigidas acima nasceram de uma premissa errada desta spec (2026-08-16):
que toda leitura de reserva passa por resposta de API. **Não passa.** A Architect.md
da P10 (§Modelo de dados Firestore, parágrafo "Sem mudança em `firestore.rules`")
diz literalmente: *"A regra de `eventos/{id}/reservas` já entrega o documento inteiro
ao Caixa (`roles.almoco != null`), e `pessoaId` já vem nele — o mapeador
`realtime/reservas.ts:115` já o lê."*

Confirmado no código:

- `frontend/src/lib/realtime/reservas.ts:104-105` mapeia `name`/`contact` **direto do
  documento Firestore**, pelo JS SDK.
- Três superfícies do Almoço consomem esse caminho sem tocar o backend: **Caixa**
  (`subscribeReservas`), **Cozinha** (idem) e a **folha de takeout impressa**
  (`fetchReservasOnce`). Mas **só duas exibem identidade**: `caixaTable.ts` usa
  `name`/`contact` para filtrar (`:76`) e `name` para ordenar (`:110`), e
  `folhaTakeout.ts` imprime os dois em cada linha. A **Cozinha não lê nenhum dos
  dois** (verificado: nem a página nem `cozinhaPreparo.ts` mencionam os campos) —
  ela agrega itens, não pessoas, e fica fora desta discussão.
- Join no cliente é **impossível hoje**: `firestore.rules` só libera `pessoas/{id}`
  quando `request.auth.uid in resource.data.uids` — cada login lê apenas a **própria**
  `Pessoa`. A P10 declara explicitamente "Sem mudança em `firestore.rules`" e que o SPA
  lê identidade de `Pessoa` **pelo backend**, nunca por `onSnapshot`.

Consequência: "`name`/`contact` nunca mais persistidos no documento" (§Escopo,
§Comportamento e `Delta.md`) **não é uma mudança de camada de resposta apenas** — sem
tratamento, deixa a tabela do Caixa e a folha de takeout sem nome/telefone e mata a busca
e a ordenação do Caixa.

**Decisão da dona (2026-08-18): separar o que precisa ser vivo do que não precisa.**

- **`pessoaId` continua vindo pelo `onSnapshot`**, junto com o resto do documento da
  reserva. Trocar a `Pessoa` de uma reserva **precisa** propagar em tempo real para o
  Caixa — é mudança de quem é o dono do pedido, e o balcão tem de ver na hora.
- **`name`/`contact` são resolvidos por HTTP** (join no backend), **sem subscription**.
  Mudança viva de nome/telefone não tem valor operacional no cenário do Almoço: se uma
  correção de nome no catálogo levar um refresh para aparecer no Caixa ou na folha, está
  bom. Defasagem de identidade é aceitável; defasagem de vínculo não é.

O que isso fecha: **nada de cópia de `name`/`contact` no documento** (a fonte de verdade
continua sendo só a `Pessoa`) e **nada de mudança em `firestore.rules`** (o catálogo não
é aberto ao SPA; quem faz o join é o backend, que já faz exatamente isso em `listReservas`
e no `GET` da reserva). As duas telas afetadas seguem autenticadas e podem chamar a API —
inclusive a folha, que vive sob o guard de auth de `routes/(print)/+layout.svelte`, e cujo
papel `roles.almoco` já satisfaz o `requireCatalogo` das rotas de `pessoas` (P10 Architect,
§Abordagem 5: "nenhum gate novo").

**O mecanismo exato fica para a Fase 2** — fetch on-mount, re-resolução quando um
`pessoaId` muda ou entra no snapshot, cache por evento, batch por lista: tudo isso é
decisão do Architect. Esta spec fixa só a divisão de responsabilidade acima.

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| **Q1.** Reserva legada sem vínculo — backfill ou grandfather? | **Nenhum dos dois — não tem legado.** O banco é limpo antes do lançamento; esta migração é pré-condição do próprio lançamento (dona, 2026-08-16). Sem script de migração nesta mordida. |
| **Q2.** A checagem de duplicidade por nome/contato cai fora? | **Sim** (dona, 2026-08-16). Superada pela checagem por `pessoaId`, que já existe. Mantê-la geraria falso-positivo (duas Pessoas legítimas podem se chamar Maria). |
| **Q3.** Divisão com lado sem `pessoaId` no payload — herda o original ou rejeita? | **Herda** (dona, 2026-08-16). Mantém o espírito de "payload autoritativo" já documentado em `BR-ALM-RSV-027` — a tela já pré-preenche os dois lados com o original, então omitir é herdar, não erro. |
| **Q4.** O que muda no `PessoaPicker` ou nas três telas que já o usam (criação, walk-in, divisão)? | Nada no componente. As três já coletam `pessoaId` via `PessoaPicker`; a mudança é validação de submit (`requireVinculo` + guarda manual, mesmo padrão do Atendimento), não UI nova. |
| **Q5.** E a decisão da P10 de que a reserva mantém `name`/`contact` como snapshot próprio? | **Superada por esta mordida.** A P10 decidiu isso porque na época o vínculo era opcional — snapshot era necessário para o caso sem `Pessoa`. Com vínculo obrigatório, não há mais razão pra existir snapshot; a reserva passa a se comportar como o agendamento desde a P7. **Consequência concreta descoberta na Architect.md da P10 (§Abordagem 5):** o `VinculoPessoaControl` semeia os campos de rascunho do `PessoaPicker` a partir desse snapshot — sem ele, a semente passa a ser a identidade resolvida da `Pessoa`. E o snapshot também alimenta o realtime do Caixa e da folha (ver a nota acima da tabela de edge cases), que é onde a remoção realmente dói. |
| **Q6.** Sem `name`/`contact` no documento, como o Caixa e a folha de takeout — que leem por `onSnapshot`, não por API — continuam mostrando, buscando e ordenando por nome? | **Híbrido: `pessoaId` ao vivo, identidade por HTTP** (dona, 2026-08-18). O documento continua chegando por `onSnapshot` com `pessoaId` — troca de `Pessoa` numa reserva **precisa** propagar em tempo real. `name`/`contact` passam a ser resolvidos por chamada HTTP (join no backend), **sem subscription**: mudança viva de nome/telefone não tem valor operacional no Almoço, e um refresh de atraso é aceitável. Descarta as três saídas óbvias — não persiste cópia no documento, não abre `pessoas` nas `firestore.rules`, e não tira o realtime dessas telas. Mecanismo (fetch on-mount, re-resolução por mudança de `pessoaId`, cache por evento) é decisão da Fase 2. |
| **Q7.** O desvínculo que a P10 entrega (ação no `VinculoPessoaControl` + `PATCH` com `null`/`""`) sobrevive ao vínculo obrigatório? | **Não** (dona, 2026-08-18). A ação sai do componente e o `PATCH` passa a rejeitar `null`/`""` com 400 `"pessoa é obrigatória"` — mesmo padrão que o agendamento tem desde a P7. Era o último caminho de reserva órfã depois de POST e divisão fecharem; mantê-lo tornaria falso o "não há mais caminho de reserva órfã" desta mordida. |

## Decisão de dispositivo

Mesma decisão da P10: **Caixa é desktop** (edição inline na tabela); **Reservador
é mobile-first**. Nenhum componente novo — reusa o `PessoaPicker` e **modifica** o
`VinculoPessoaControl.svelte` que a P10 entrega para as duas telas de reserva,
trazendo para ele o padrão de correção inline + troca que a P10 construiu para o
agendamento. Sem tablets.

O `VinculoPessoaControl` é montado na tela de reserva, que é mobile: as ações dele
já nascem sob o alvo tocável de 44px por exigência da P10 (`tasks.md` passo 19), e
a correção inline acrescentada aqui herda a mesma restrição.

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada
