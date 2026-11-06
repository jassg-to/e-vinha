# Analyst: catalogo-pessoas-almoco (P2)

> Phase 1 — Problem definition. Approved before architecture begins.

## Goal / Outcome

**Scope classification:** Medium (per ROADMAP.md)

A trilha Catálogo de Pessoas (P1, AD-039) criou a entidade `Pessoa` — registro de identidade
compartilhada (nome, telefone canonizado E.164, apelidos, vínculo multi-UID) — e ligou a
primeira integração no Atendimento Fraterno (3 forms de criação usando `PessoaPicker.svelte`).
O Almoço é o segundo perfil consumidor do catálogo, previsto desde a concepção da P1.

Hoje uma Reserva do Almoço guarda `name`/`contact` como texto livre, sem vínculo a nenhuma
identidade central — cada reserva é uma ilha, mesmo quando o mesmo convidado retorna em
eventos diferentes. Esta mordida conecta a criação de Reserva ao catálogo: o operador (caixa
ou gerência) busca/reusa uma `Pessoa` existente ou cria uma nova ali mesmo, com o mesmo
autocomplete já usado no Atendimento — reduzindo duplicidade de identidade e preparando o
terreno para P4 (merge) e P5 (autorização) enxergarem o Almoço também.

## Scope

**Included:**
- `PessoaPicker` embutido nas duas superfícies de **criação** de Reserva do Almoço:
  - Reserva regular — `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte`
  - Encaixe walk-in do caixa — `frontend/src/routes/(app)/almoco/caixa/+page.svelte` (form inline "Adicionar")
- `PessoaPicker` embutido **nos dois lados** da tela de divisão de reserva
  (`.../reservas/[reservaId]/dividir/+page.svelte`) — original (esquerda) e nova (direita),
  cada lado com busca/vínculo/criação independentes. Nome/telefone de cada lado continuam
  pré-preenchidos com os valores originais (BR-ALM-RSV-022); `pessoaId` de cada lado inicia
  igual ao `pessoaId` da reserva original (mesmo espírito do pré-preenchimento existente) e
  se desvincula assim que o operador edita ou reseleciona nesse lado — comportamento nativo do
  `PessoaPicker`, sem lógica nova.
- Campo `pessoaId` (opcional, `""` = sem vínculo) em `Reserva`/`ReservaPayload` **e em
  `SplitSide`**, preenchido na criação (POST) e na divisão (POST `.../divisao`, ambos os
  lados) — nunca em PATCH de edição simples.
- Validação em transação Firestore: se `pessoaId` vier preenchido (criação **ou** cada lado da
  divisão), a `Pessoa` DEVE existir no momento da escrita (mesmo padrão de `CreateAgendamento`
  — `backend/internal/atendimento/service.go`; leitura antes de escrita, mesma tx que já lê a
  reserva original em `SplitReserva`).
- Gate `requireCatalogo` (`backend/internal/pessoas/service.go`) ampliado para aceitar
  `roles.almoco` (qualquer valor — BR-ACL-005, papel sem subdivisão), somando-se a
  `roles.atendimento`/`roles.membros` já existentes. O comentário no código já sinaliza essa
  extensão como esperada nesta mordida.
- Audit/escrita de `pessoaId` na mesma transação da criação/divisão da Reserva (AD-002).

**Excluded (non-goals):**
- **Backfill de reservas históricas** — não há histórico real a migrar; decisão confirmada pela
  dona. Reservas já existentes simplesmente não têm `pessoaId` até serem tocadas por criação ou
  divisão nova.
- **Edição simples de reserva existente** (`.../reservas/[reservaId]/+page.svelte`, campos
  `edNome`/`edContato`) — sem picker, `pessoaId` não muda nesse fluxo. Remédio para um vínculo
  errado: apagar a reserva (`DELETE .../reservas/{reservaId}`, hard delete que restaura
  capacidade/estoque) e recriar — **mas só funciona pré-check-in**, porque BR-ALM-RSV-015
  bloqueia cancelamento de reserva com `checked_in_at` setado (botão nem aparece). Pós-check-in,
  a divisão (agora com picker nos dois lados) é o caminho estrutural pra corrigir a pessoa
  vinculada, reatribuindo o lado esquerdo (que mantém o ID da reserva original).
- Mudança de semântica de `contact` (continua string livre, "" = sem contato — BR-ALM-RSV-002
  intacta).
- Qualquer mudança em P3/P4/P5 ou no modelo `Pessoa` em si.

## Behaviour

- Quando o operador cria uma reserva regular ou um encaixe walk-in do Almoço, o sistema deve
  oferecer busca por nome (prefixo incremental) e por telefone (canonizado) no catálogo de
  Pessoas, reusando a mesma UX do `PessoaPicker`.
- Quando o operador seleciona uma sugestão do catálogo, o sistema deve vincular a Reserva a essa
  `Pessoa` (`pessoaId`) e usar o nome/telefone dela como snapshot inicial dos campos da reserva.
- Quando o operador edita nome ou telefone depois de selecionar uma sugestão (mas antes de
  enviar), o sistema deve desfazer o vínculo (`pessoaId = ""`) — o snapshot divergiu do
  catálogo (comportamento já embutido no componente, sem mudança necessária).
- Quando o operador digita um nome sem selecionar nenhuma sugestão e confirma "Criar", o sistema
  deve criar uma nova `Pessoa` e vincular a Reserva a ela.
- Quando o operador não interage com o autocomplete e apenas digita nome/telefone livre sem
  nunca acionar busca/seleção/criação, o sistema deve permitir a criação da reserva normalmente,
  com `pessoaId = ""` (retrocompatibilidade — nenhum fluxo existente quebra).
- Quando a Reserva é criada com `pessoaId` preenchido, o sistema deve validar que a `Pessoa`
  existe antes de commitar a escrita, na mesma transação.
- Quando o operador divide uma reserva, o sistema deve permitir buscar, vincular ou criar uma
  `Pessoa` independentemente para cada lado (original e nova), validando a existência de cada
  `pessoaId` preenchido antes de commitar a divisão, na mesma transação.
- Quando um papel `roles.almoco` (qualquer valor) chama os endpoints de busca/criação do
  catálogo (`GET /pessoas?nome=`, `GET /pessoas?telefone=`, `POST /pessoas`), o sistema deve
  autorizar — hoje só `roles.atendimento`/`roles.membros` passam pelo gate.

## Rules & Constraints

- `pessoaId` é sempre opcional — nenhuma reserva (nova ou já existente) fica bloqueada por
  identidade ausente do catálogo (walk-in na porta sem telefone continua válido — BR-ALM-RSV-002).
- `pessoaId` é setável em dois momentos: criação (`ReservaPayload`, POST) e divisão (`SplitSide`
  de cada lado, POST `.../divisao`) — imutável via PATCH de edição simples da reserva.
- `pessoaId` não é exclusivo: duas reservas — inclusive os dois lados de uma divisão — podem
  apontar para a mesma `Pessoa` sem checagem de unicidade, mesmo padrão já aceito para
  nome/contato duplicados na divisão (BR-ALM-RSV-022).
- A validação de existência da `Pessoa` roda dentro da mesma transação Firestore que cria a
  Reserva (ajusta `meat_remaining`/`vegan_remaining`, BR-ALM-RSV-006) ou que executa a divisão
  (já lê a reserva original antes de escrever) — leitura antes de qualquer escrita, mesma
  exigência do client Go em transação já seguida por `CreateAgendamento`.
- `contact` da Reserva continua o valor canonizado que o operador confirmou no form (via
  `PessoaPicker`/`guessE164`) — não passa a ser derivado ao vivo da `Pessoa`; é snapshot, mesmo
  padrão da P1 (`Agendamento.phone` continua string livre).
- Audit da criação da Reserva (já existente) permanece na mesma transação; `pessoaId` é só mais
  um campo do mesmo documento, não abre uma escrita separada.
- Gate `requireCatalogo` some `roles.almoco` às roles aceitas — sem subdivisão (BR-ACL-005),
  qualquer voluntário do Almoço pode buscar/criar `Pessoa`.

## Edge Cases

| Scenario | Expected behaviour |
|----------|--------------------|
| `pessoaId` selecionado é excluído do catálogo entre a seleção no picker e o submit | Transação de criação retorna 400 "pessoa não encontrada" — mesmo padrão de `CreateAgendamento` |
| Operador não interage com sugestões, só digita nome/telefone livre | Reserva é criada normalmente com `pessoaId = ""` |
| Walk-in na porta sem telefone (BR-ALM-RSV-002) | Busca por telefone não dispara (campo vazio); reserva pode ser criada sem `pessoaId` e sem `contact` |
| Operador seleciona uma `Pessoa` e depois edita o nome/telefone no form antes de enviar | Vínculo se desfaz (`pessoaId = ""`), reserva é criada como texto livre — comportamento herdado do `PessoaPicker`, sem mudança de código |
| Divisão de uma reserva com `pessoaId` preenchido, operador não toca em nenhum dos dois pickers | Ambos os lados (original e nova) herdam o mesmo `pessoaId` do original — aceito, sem checagem de unicidade (mesmo padrão de nome/contato duplicado, BR-ALM-RSV-022) |
| Divisão: operador busca/seleciona uma `Pessoa` diferente só no lado direito (nova) | Lado esquerdo (original) mantém o `pessoaId` herdado; lado direito passa a apontar pra a pessoa recém-selecionada |
| `Pessoa` vinculada num dos lados da divisão é excluída do catálogo entre preencher o form e confirmar | Transação de divisão retorna 400 "pessoa não encontrada", mesmo padrão da criação — nenhum dos dois lados é escrito |
| Edição simples de nome/contato de uma reserva já criada (fora do fluxo de divisão) | `pessoaId` da reserva permanece inalterado — edição não passa pelo picker, não recalcula vínculo |
| Vínculo errado numa reserva pré-check-in | Remédio: apagar (`DELETE`, hard delete restaura capacidade/estoque) e recriar com o picker |
| Vínculo errado numa reserva pós-check-in | `DELETE` bloqueado por BR-ALM-RSV-015 (botão nem aparece); caminho estrutural é dividir a reserva reatribuindo o `pessoaId` do lado esquerdo (original) via picker |
| `roles.almoco` sem nenhum outro papel chama `GET /pessoas?nome=` | Autorizado (gate ampliado) — hoje seria 403 |
| Reserva criada antes desta feature (sem `pessoaId`) é lida/exibida depois | Campo ausente/`""`, sem erro — retrocompatibilidade, sem backfill |

## Open Questions

| Question | Answer |
|----------|--------|
| A divisão de reserva (`/dividir`) também ganha o picker nesta mordida? | **Sim** (decisão da dona) — os dois lados ganham `PessoaPicker` independente, permitindo atribuir pessoas diferentes a cada lado. |
| Reserva editada (nome/contato, fora da divisão) revalida ou atualiza o vínculo `pessoaId`? | Não — permanece campo imutável via PATCH simples. Remédio pra vínculo errado: apagar+recriar pré-check-in, ou dividir reatribuindo o lado esquerdo pós-check-in (ver Edge Cases). |
| Existe forma de apagar uma reserva inteira? | Sim — `DELETE /almoco/eventos/{id}/reservas/{reservaId}` já existe (hard delete, restaura capacidade/estoque em transação), mas BR-ALM-RSV-015 bloqueia com check-in feito. |
| Backfill de reservas históricas entra nesta mordida? | Não — confirmado pela dona, não há histórico real a migrar. |
| O gate `requireCatalogo` precisa de subdivisão de papel dentro de `roles.almoco`? | Não — `roles.almoco` não tem subdivisão (BR-ACL-005); qualquer voluntário do Almoço pode usar o picker. |
| `pessoaId` precisa ser único por evento (duas reservas não podem apontar pra mesma Pessoa)? | Não — mesmo padrão de nome/contato duplicado já aceito na divisão (BR-ALM-RSV-022); sem checagem de unicidade. |

## Analyst Checklist

- [x] Goal is tied to a specific user need
- [x] Scope boundaries are explicit — what's in and what's out
- [x] All ambiguities resolved — no open questions remain
- [x] Behaviour is declarative, not prescriptive
- [x] Edge cases are identified and handled
- [x] Non-goals prevent scope creep
