# Analyst: Vínculo editável (P10)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Complex

O vínculo com o catálogo de Pessoas é hoje **invisível e imutável**. Depois que uma
reserva ou um agendamento é criado, o `pessoaId` não muda mais: `UpdateReserva`
preserva explicitamente o valor antigo ([reserva_service.go:1146](../../backend/internal/almoco/reserva_service.go#L1146), decisão D7) e o
`UpdateAgendamentoPayload` sequer tem o campo ([types.go:152-159](../../backend/internal/atendimento/types.go#L152-L159)). Nenhum card mostra
se o registro está vinculado, e nenhuma tela resolve `pessoaId → identidade`.

As duas consequências que a dona nomeou: **vínculo errado não tem conserto** (a
única saída estrutural hoje é a divisão da reserva, ou cancelar e recriar o
agendamento) e **órfão não tem adoção** (uma reserva sem `pessoaId` nunca ganha um).

A P9 entregou a peça que faltava — `GET /pessoas/{id}` resolve identidade
atravessando a cadeia de mesclagem, e `PATCH /pessoas/{id}` corrige nome/telefone
(AD-043). Esta mordida usa as duas para tornar o vínculo **visível, corrigível e
adotável** nos dois módulos que o carregam: Almoço (reserva) e Atendimento
(agendamento).

**Papéis atendidos:** Caixa e Reservador (Almoço, `roles.almoco`), Recepção e
voluntário/atendente do Atendimento (`roles.atendimento`). O gate de identidade é
o `requireCatalogo` já existente (`BR-ACL-018`), que aceita os dois.

**Decisão de sequenciamento da dona (2026-08-16):** ela decidiu que o Almoço deve
**forçar** o vínculo, espelhando o que a P7 fez no Atendimento — toda reserva
nascendo vinculada, `name`/`contact` virando leitura viva. Isso é o destino, mas
**não é esta mordida**: não se pode tornar o vínculo obrigatório antes de existir
o caminho de consertar um errado e adotar um órfão. Esta P10 constrói essa
máquina; a obrigatoriedade vira mordida própria (P11) logo em seguida. Detalhe em
§Excluído.

## Escopo

**Incluído:**

- **`pessoaId` mutável na reserva.** Trocar por outra Pessoa, vincular uma reserva
  órfã, ou desvincular. Revoga a imutabilidade de D7 / `BR-ALM-RSV-027`.
- **`pessoaId` mutável no agendamento.** Só troca — nunca remoção, porque a P7
  tornou o vínculo obrigatório lá.
- **Vínculo visível no card da reserva.** Indicador de "vinculado" no `ReservaCard`.
  Não se aplica ao agendamento: pós-P7 todo agendamento é vinculado, então não há
  distinção a mostrar.
- **Identidade resolvida na superfície de edição.** Ao abrir a edição de uma
  reserva ou de um agendamento, o operador vê **quem** é a Pessoa vinculada — não
  só que existe um vínculo.
- **Edição inline da Pessoa a partir do agendamento.** Nome e telefone editáveis
  direto do formulário do agendamento, gravando na `Pessoa` (não desvinculando).
- **Adoção de órfão.** Reserva sem `pessoaId` ganha caminho para vincular.

**Excluído (não-objetivos):**

- **Forçar o vínculo no Almoço → mordida P11.** Tornar `pessoaId` obrigatório na
  criação e na divisão, e converter `name`/`contact` da reserva em leitura viva por
  join, é o destino decidido pela dona mas **depende desta mordida existir primeiro**.
  Razão: forçar o vínculo sem caminho de correção multiplica registros errados sem
  conserto, e sem caminho de adoção deixa toda reserva sem vínculo permanentemente
  inválida — inclusive as criadas nesta própria janela, entre a P10 e a P11.
  Também tem alcance próprio que a P10 não tem — o walk-in do Caixa na
  porta passa a exigir criação de `Pessoa` (`BR-ALM-RSV-002` reconciliada), a
  divisão passa a exigir duas Pessoas resolvidas no balcão, a checagem de duplicata
  por nome/contato ([reserva_service.go:832](../../backend/internal/almoco/reserva_service.go#L832), [:1041](../../backend/internal/almoco/reserva_service.go#L1041)) muda de sentido, a folha de
  takeout e a busca do caixa passam a ler nome vivo, e o D10 da P9 é reaberto.
  **Sem backfill de dado real: o sistema ainda não lançou e o banco de produção
  será limpo antes do lançamento (confirmado pela dona, 2026-08-16) — a P11 não
  carrega script de migração porque não há histórico a preservar.**
  **Registrar como P11 no ROADMAP após aprovação desta fase.**
- **Propagação retroativa de correção de nome para o snapshot da reserva.** Enquanto
  a reserva guardar `name`/`contact` próprios, corrigir a `Pessoa` não os altera —
  mantém o D10 da P9 intacto até a P11.
- **Migração/backfill de reservas sem vínculo.** Adoção é ação do operador, uma
  reserva por vez, sem script de varredura — e sem necessidade de um, porque não
  há dado de produção a migrar (sistema pré-lançamento, banco limpo antes do
  lançamento). Se este documento for revisitado pós-lançamento, essa premissa
  precisa ser reconfirmada antes de reusar a decisão.
- **Novo modo no `PessoaPicker`.** A decisão de "dois caminhos explícitos" no
  agendamento (§Questões resolvidas Q1) elimina a necessidade — ver Q6.
- **Qualquer mudança no comportamento do picker no Almoço.** Decisão da dona: a
  divisão não precisa de rigor no nome; desvincular ao digitar continua correto lá.
- **Mudança na divisão de reserva.** `SplitReserva` e `BR-ALM-RSV-028` ficam como
  estão. A divisão deixa de ser a única forma de corrigir vínculo, mas não muda.
- **Editar papéis, uids ou mesclagem a partir do agendamento.** A edição inline
  cobre nome e telefone, exatamente o que o `PATCH /pessoas/{id}` da P9 aceita.
- **Vínculo em `Membro`.** Fora de escopo; `MembroView` já lê identidade por join.

## Comportamento

### Reserva (Almoço)

- Quando o operador edita uma reserva, o sistema deve mostrar a identidade da
  `Pessoa` vinculada — nome e telefone do catálogo — e não apenas a existência do
  vínculo.
- Quando o operador troca a `Pessoa` vinculada de uma reserva, o sistema deve
  gravar o novo `pessoaId` e registrar a mudança em auditoria na mesma operação
  atômica.
- Quando o operador vincula uma reserva que não tinha vínculo, o sistema deve
  gravar o `pessoaId` — mesmo caminho da troca.
- Quando o operador desvincula uma reserva, o sistema deve gravar vínculo ausente,
  e a reserva continua válida.
- Quando o `pessoaId` enviado não corresponde a nenhuma `Pessoa` existente, o
  sistema deve rejeitar a edição inteira sem gravar nada.
- Quando o `pessoaId` enviado aponta para uma `Pessoa` absorvida numa mesclagem, o
  sistema deve gravar a `Pessoa` canônica da cadeia, nunca o registro absorvido.
- Quando a troca de vínculo aponta para uma `Pessoa` que já tem outra reserva no
  **mesmo evento**, o sistema deve avisar o operador e permitir que ele confirme e
  prossiga — mesmo aviso dispensável que a criação já emite.
- Quando o operador edita apenas itens, valores ou nome/contato da reserva, o
  sistema não deve alterar o vínculo.
- Quando uma reserva tem vínculo, o card na listagem deve indicá-lo; quando não
  tem, o card não mostra indicador.
- Quando o `pessoaId` de uma reserva aponta para uma `Pessoa` que não existe mais,
  a superfície de edição deve mostrar o mesmo placeholder de identidade ausente já
  usado por `Membro` e `Agendamento`, e oferecer troca.
- Quando a reserva já tem check-in ou pagamentos registrados, a troca de vínculo
  continua permitida — vínculo é metadado de identidade, não estado financeiro.

### Agendamento (Atendimento)

- Quando o operador edita um agendamento, o sistema deve mostrar a identidade da
  `Pessoa` vinculada com nome e telefone **editáveis**, e uma ação **separada e
  explícita** para trocar de `Pessoa`.
- Quando o operador altera o nome ou o telefone nesse campo, o sistema deve gravar
  a correção na `Pessoa` do catálogo — o vínculo do agendamento não muda, e a
  correção passa a valer em todas as telas que leem aquela `Pessoa`.
- Quando o operador usa a ação de trocar de `Pessoa`, o sistema deve substituir o
  `pessoaId` do agendamento, sem alterar nenhuma `Pessoa`.
- Quando a troca aponta para uma `Pessoa` inexistente, o sistema deve rejeitar a
  edição inteira sem gravar nada.
- Quando a troca aponta para uma `Pessoa` absorvida numa mesclagem, o sistema deve
  gravar a `Pessoa` canônica da cadeia.
- Quando a edição tenta remover o vínculo do agendamento, o sistema deve rejeitar —
  `pessoaId` é obrigatório desde a P7.
- Quando o agendamento está travado (`BR-AF-AGD-013`), nem a troca de `Pessoa` nem
  a correção inline devem estar acessíveis a partir dele, pelas mesmas regras que
  já governam a edição do agendamento.

## Regras e restrições

- Sempre validar `actorUID` via `middleware.UIDFromContext`; permissão antes de
  qualquer I/O Firestore.
- **Gate de identidade:** ler ou corrigir uma `Pessoa` usa o `requireCatalogo` já
  existente (`BR-ACL-018`). Nenhum gate novo é criado por esta mordida.
- **Gate do registro:** trocar o `pessoaId` de uma reserva exige o mesmo acesso que
  editar a reserva (`roles.almoco`); do agendamento, o mesmo que editar o
  agendamento (`roles.atendimento`), **incluindo a trava de `BR-AF-AGD-013`** —
  depois da fronteira, só o `actualVolunteer` pode mexer.
- **Existência validada na mesma transação da escrita**, leitura antes de escrita —
  mesmo padrão de `CreateReserva` e `CreateAgendamento`.
- **Tombstone nunca é gravado.** Um `pessoaId` que aponte para uma `Pessoa`
  absorvida resolve para a canônica antes da gravação (mesma travessia de cadeia do
  `GET /pessoas/{id}`).
- **Mutação + audit no mesmo batch/transaction** (AD-002). Vale para a troca de
  vínculo nos dois módulos; a correção de `Pessoa` já audita desde a P9.
- **A correção inline de `Pessoa` a partir do agendamento não é uma escrita nova** —
  é o `PATCH /pessoas/{id}` da P9, com a recanonização de `nameFold`/`phoneKey` que
  ele já faz. Não duplicar essa lógica.
- **A reserva continua com `name`/`contact` próprios** (snapshot, `BR-ALM-RSV-027`).
  Trocar o vínculo não sobrescreve nenhum dos dois; se o nome também estava errado,
  o operador o corrige nos campos que já existem, no mesmo formulário.
- **A duplicidade de vínculo no evento continua *soft*** — aviso dispensável, nunca
  bloqueio. A divisão continua isenta (`BR-ALM-RSV-028`).
- Strings de UI e mensagens de erro em pt-BR.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Reserva sem `pessoaId` (vínculo ainda opcional nesta mordida) | Card sem indicador; edição oferece "vincular" (adoção). Nada é forçado — não é dado legado a migrar, é o estado normal até a P11 forçar o vínculo. |
| `pessoaId` da reserva aponta para `Pessoa` apagada | Edição mostra o placeholder de identidade ausente e oferece troca. O `name`/`contact` snapshot continua renderizando normalmente no card e na folha de takeout. |
| `pessoaId` aponta para `Pessoa` absorvida (tombstone) | Resolve para a canônica; grava a canônica. Nunca grava o tombstone. |
| Troca aponta para `Pessoa` que já tem reserva no mesmo evento | Aviso dispensável por confirmação do operador (mesmo 409 + `force` da criação). Só dispara quando o `pessoaId` de fato muda. |
| PATCH da reserva que não mexe no vínculo | Vínculo preservado. Editar itens/valores/nome não pode zerar `pessoaId` por omissão. |
| Tentativa de remover o vínculo do agendamento | Rejeitada — `pessoaId` obrigatório (P7). |
| Agendamento travado (`date + 2` passou, ou emergencial com `actualVolunteer`) | Nem troca nem correção inline acessíveis a partir do agendamento. A `Pessoa` ainda pode ser corrigida por `/membros/pessoas`, que tem gate próprio — a trava protege o registro do atendimento, não a identidade da pessoa. |
| Mesclagem concorrente durante a troca | A transação falha e a operação é rejeitada; o operador reenvia. Mesmo comportamento que a P9 já tem no `PATCH /pessoas/{id}`. |
| Troca do vínculo de reserva com check-in/pagamentos | Permitida. |
| Trocar o vínculo do agendamento para a mesma `Pessoa` já vinculada | No-op bem-sucedido, sem audit espúrio. |
| Correção inline apaga o telefone da `Pessoa` | Aceito — `PATCH /pessoas/{id}` já distingue "ausente" de "limpar" (P9). |
| Reserva vinculada cujo `name` snapshot diverge do nome da `Pessoa` | Estado legítimo e visível na edição (as duas identidades aparecem). Não é reconciliado automaticamente — isso é a P11. |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| **Q1.** No agendamento, como coexistem "corrigir a Pessoa" e "trocar de Pessoa"? | **Dois caminhos explícitos** (dona, 2026-08-16). Nome/telefone editáveis inline gravam em `pessoas/{id}`; uma ação separada "Trocar pessoa" re-aponta o `pessoaId`. Nunca é ambíguo qual dos dois está acontecendo. |
| **Q2.** O que o card da reserva mostra? | **Só um indicador de "vinculado"** quando há vínculo, nada quando órfã (dona, 2026-08-16). Custo zero na listagem — nenhuma leitura nova do catálogo. Quem é a `Pessoa` aparece ao abrir a edição. |
| **Q3.** Trocar vínculo via PATCH dispara o aviso de duplicidade no evento? | **Sim, mesmo aviso dispensável da criação** (dona, 2026-08-16). Mesmo risco, mesma saída. Só dispara quando o `pessoaId` muda. |
| **Q4.** A reserva do Almoço continua aceitando vínculo ausente? | **Não como destino** — a dona decidiu forçar o vínculo, espelhando a P7 (2026-08-16). Mas **sim nesta mordida**: forçar depende de a correção e a adoção existirem primeiro. Vira a **P11**. Ver §Excluído. |
| **Q10.** A P11 vai precisar migrar/fazer backfill de reservas sem vínculo quando forçar? | **Não** (dona, 2026-08-16) — o sistema ainda não lançou; o banco de produção será limpo antes do lançamento. Não existe dado real a preservar, então a P11 não carrega script de migração nem estado "legado". Registrado como fato de projeto (memória persistente) para não ser assumido diferente em mordidas futuras. |
| **Q5.** Trocar o vínculo sobrescreve `name`/`contact` da reserva com os da `Pessoa`? | **Não.** A reserva guarda snapshot confirmado pelo operador (`BR-ALM-RSV-027`, D10 da P9). Os dois campos já são editáveis no mesmo formulário. Reconciliar as duas identidades é a P11. |
| **Q6.** O `PessoaPicker` precisa de um modo novo? | **Não.** O ROADMAP previa que sim porque assumia um campo único onde digitar seria ambíguo. Com dois caminhos explícitos (Q1), o picker só aparece no fluxo de **troca**, que é seleção pura — desvincular ao digitar é o comportamento certo ali. O campo de correção inline não é o picker. Fecha o "detalhe herdado da P7". |
| **Q7.** A trava do agendamento bloqueia a correção inline da `Pessoa`? | A correção vai para outro recurso, com gate próprio — a trava não a alcança tecnicamente. Mas o formulário de edição inteiro já é inacessível quando travado, então na prática não há caminho a partir do agendamento. `/membros/pessoas` continua disponível para quem tem `requireCatalogo`. |
| **Q8.** Um `pessoaId` tombstone é gravável? | **Não.** Resolve pela cadeia de mesclagem e grava a canônica. Gravar o tombstone criaria um vínculo que nasce morto. |
| **Q9.** O caixa também ganha o controle de vínculo? | **Sim.** O balcão é onde o vínculo errado é descoberto — a edição inline de reserva do caixa recebe o mesmo controle da tela de edição. |

## Decisão de dispositivo

**Mobile-first com conforto desktop, nos dois módulos.** As superfícies tocadas
cobrem as duas classes de persona: Caixa e Recepção são **desktop** (edição inline
na tabela do caixa; formulário da recepção), enquanto Reservador e a gerência de
agendamentos são **mobile-first**. Nenhum controle novo pode depender de hover ou
de largura de tabela. Sem tablets.

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada
