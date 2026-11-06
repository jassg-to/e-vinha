# Analyst: agendamento-pessoa-obrigatoria (P7)

> Phase 1 — Problem definition. Approved before architecture begins.

## Goal / Outcome

**Scope classification:** Large

`Agendamento` (Atendimento Fraterno) passa a **exigir** `pessoaId` na criação. `Name`/`Phone`
saem do documento persistido e viram leitura viva da `Pessoa` vinculada (mesmo padrão já usado
por `Membro`/`MembroView`). Hoje o vínculo é opcional e a maioria dos registros novos nasce sem
ele desde o reset de dados de 2026-08-03 (`DATA_RESET_P5.md`). Decisão já tomada pela dona:
histórico individual é o que importa no AF, então identidade vem sempre do catálogo — **sem
fallback para não-vinculado**.

**Sem limpeza/migração de dados nesta mordida.** O sistema ainda não foi ao ar e não vai ao ar
até a trilha do Catálogo de Pessoas fechar — decisão explícita da dona (2026-08-06). Qualquer
`agendamento` hoje em `test`/`prod` com `pessoaId == ""` é dado de desenvolvimento, descartável;
não precisa de runbook, backfill nem confirmação operacional. A mudança de validação some
simplesmente com a possibilidade de criar registros sem vínculo daqui pra frente — dados
antigos ficam como estão, sem tratamento especial.

Ganho estrutural: `Agendamento` fica idêntico a `Membro` — registro do módulo + `pessoaId`,
identidade por join. Todo mundo que passa pela recepção (inclusive walk-in) entra no catálogo.

## Scope

**Included:**
- `POST /atendimento/agendamentos`: `pessoaId` passa a ser obrigatório (400 se ausente/vazio,
  mesma validação de existência + checagem de `mergedInto` que já roda dentro da tx).
- `Agendamento` (documento Firestore): campos `name`/`phone` saem da escrita. `PATCH
  /atendimento/agendamentos/{id}`: `name`/`phone` saem do payload aceito — renomear passa a ser
  operação do catálogo (fora desta mordida — não existe endpoint de edição de Pessoa ainda, ver
  P9 no ROADMAP).
- Resposta da API (`GET`/`POST`/`PATCH`, todos os três caminhos que devolvem um `Agendamento`)
  continua expondo `name`/`phone` — agora como leitura viva da `Pessoa` vinculada (join),
  mesmo padrão de `MembroView`/`pessoaInfoFromSnap`. Contrato JSON do frontend não muda de
  forma; a origem do dado muda.
- `ListAgendamentos`: join em lote com a coleção `pessoas` (mesmo padrão de `ListMembros` —
  `s.fs.GetAll(ctx, refs)`), sem N+1.
- Pessoa vinculada mas ilegível (doc apagado/tombstone) usa o placeholder já usado por
  `membros` (`"(pessoa não encontrada)"`) em vez de quebrar a listagem.
- UI de criação (walk-in na Recepção, walk-in e "novo agendamento" na Gerência): o
  `PessoaPicker` já está presente nos três formulários — mas hoje só marca o campo texto de
  nome como obrigatório, **não** o vínculo (`pessoaId`). Passa a bloquear o submit sem um
  `pessoaId` resolvido (seleção de sugestão ou "Criar 'Fulano'"), com mensagem pt-BR.
- UI de edição (gerência, `submitEdit`): remove os campos de nome/telefone do formulário —
  eles não fazem mais parte do payload de PATCH. Nome/telefone continuam visíveis no card
  (leitura), sem affordance de edição nesta mordida.
- Contrato de pré-preenchimento entre Recepção e Gerência ("Remarcar" / "Consulta seguinte",
  hoje `?novo=1&nome=&telefone=`) passa a carregar `pessoaId` também, para que o formulário de
  novo agendamento nasça com o vínculo já resolvido em vez de só texto solto.

**Excluded (non-goals):**
- Limpeza ou migração de dados existentes (`agendamentos` com `pessoaId == ""` em `test`/
  `prod`). Sistema pré-lançamento — nada a preservar, nenhum runbook necessário.
- Editar `pessoaId` de um agendamento existente (torná-lo mutável via PATCH) — isso é a P10
  (`vinculo-editavel`), que depende da P9 (`catalogo-pessoas-crud`) não fechada ainda.
- Qualquer UI de edição da `Pessoa` a partir do agendamento (edição inline) — também P10.
- `GET`/`PATCH /pessoas/{id}` (endpoint de edição do catálogo) — P9, fora desta mordida.
- Mudar a validação de capacidade de slot, ordenação de `ListAgendamentos` ou qualquer índice
  Firestore — já verificado que nada nesse caminho depende de `name`.
- Tocar o módulo Almoço (`Reserva` permanece deliberadamente denormalizado — AD-005 da trilha
  Catálogo de Pessoas, não este AD-005 do CLAUDE.md) ou qualquer outro módulo além de
  `atendimento`.
- Backfill de identidade para registros antigos — corte, não migração (mesmo precedente D10).

## Behaviour

- Quando um operador submete `POST /atendimento/agendamentos` sem `pessoaId` (ausente ou `""`),
  o sistema deve rejeitar com 400 e mensagem pt-BR — nenhum agendamento nasce sem vínculo.
- Quando um operador submete `POST /atendimento/agendamentos` com um `pessoaId` que não existe
  no catálogo, ou que aponta para uma `Pessoa` já mesclada (`mergedInto != ""`), o sistema deve
  rejeitar com 400 (comportamento já existente, hoje condicional a `pessoaId != ""` — passa a
  rodar sempre).
- Quando o sistema lista, cria ou atualiza um agendamento, a resposta deve trazer `name`/`phone`
  lidos da `Pessoa` vinculada no momento da resposta — nunca de um snapshot gravado no próprio
  documento do agendamento.
- Quando a `Pessoa` vinculada a um agendamento não é encontrada (documento apagado/tombstone
  irrecuperável), o sistema deve devolver um placeholder de identidade em vez de falhar a
  listagem inteira ou omitir o registro.
- Quando um operador tenta submeter um formulário de criação de agendamento (walk-in ou
  regular) sem ter resolvido um vínculo com o catálogo (nenhuma sugestão selecionada, nenhuma
  pessoa nova criada), a UI deve impedir o envio e explicar por quê, em vez de deixar o backend
  responder 400 depois de round-trip.
- Quando um operador cria um agendamento a partir do atalho "Remarcar" ou "Consulta seguinte"
  (originado na Recepção), o vínculo com o catálogo do agendamento de origem deve chegar
  pré-resolvido no novo formulário — o atalho não pode forçar o operador a re-resolver
  manualmente um vínculo que já existia.
- Quando um operador edita um agendamento existente pela Gerência, o formulário não deve
  oferecer campos de nome/telefone para edição — esses dados são exibidos como leitura viva do
  catálogo, não como estado editável do agendamento.

## Rules & Constraints

- Toda checagem de permissão (`requireAtendimento`) roda antes de qualquer I/O — sem mudança
  aqui, mordida não toca controle de acesso além do que já existe (BR-ACL-018 governa o
  `PessoaPicker`, que já está em uso nesses formulários).
- A validação de existência + `mergedInto` da `Pessoa` continua rodando **dentro** da
  transação de `CreateAgendamento` (leitura antes de qualquer escrita) — só deixa de ser
  condicional a `pessoaId != ""`.
- O join de identidade em `ListAgendamentos` deve ser em lote (`GetAll` com um slice de refs),
  nunca uma leitura por documento dentro de um loop — mesmo padrão e mesma razão de
  `ListMembros`.
- `PessoaPicker` ganha uma prop nova (`requireVinculo`, nome a confirmar no Architect) para o
  bloqueio de submit por `pessoaId` vazio — a prop `required` existente (hoje só valida o texto
  do nome) não muda de semântica, para não afetar os consumidores atuais do componente (vínculo
  de login no admin, e qualquer outro que reuse o picker sem precisar de vínculo obrigatório).
- pt-BR em toda mensagem de erro/validação nova (backend e frontend).
- Mutação de agendamento (`CreateAgendamento`, `UpdateAgendamento`) continua audit no mesmo
  batch/transaction (AD-002) — sem mudança de padrão, só a string do audit passa a poder usar o
  nome da `Pessoa` já lido na tx em vez do campo `name` do payload.

## Edge Cases

| Scenario | Expected behaviour |
|----------|--------------------|
| `POST` sem `pessoaId` | 400, mensagem pt-BR — mesmo formato dos outros 400 do módulo. |
| `POST` com `pessoaId` de uma `Pessoa` mesclada (`mergedInto != ""`) | 400 — "esta pessoa foi mesclada com outra; busque novamente" (comportamento já existente, hoje só roda quando `pessoaId != ""`). |
| `ListAgendamentos` encontra um agendamento cujo `pessoaId` não resolve nenhum documento em `pessoas` (tombstone real, fora do fluxo de merge) | Item aparece na lista com placeholder de identidade (`"(pessoa não encontrada)"`), não é omitido nem derruba a listagem inteira. |
| Formulário de walk-in/novo agendamento: operador digita um nome, sugestões aparecem, operador ignora e tenta submeter sem clicar em nenhuma | Submit bloqueado na UI, mensagem explicando que é preciso selecionar ou criar a pessoa. |
| Atalho "Remarcar" (Recepção → Gerência) | Novo formulário nasce com o mesmo `pessoaId` do agendamento original já vinculado — operador não precisa re-buscar. |
| Atalho "Consulta seguinte" (Recepção → Gerência) | Mesmo comportamento do "Remarcar" — vínculo pré-resolvido. |
| Editar um agendamento existente (Gerência) | Formulário não mostra campos de nome/telefone; card continua mostrando nome/telefone (via join) sem affordance de edição. |
| `agendamentos` já existentes com `pessoaId == ""` (dado de desenvolvimento pré-lançamento) | Sem tratamento/limpeza — ficam como estão. `pessoaId` vazio não é uma referência válida de documento para o join; a listagem deve tratá-los com o mesmo placeholder de identidade da linha de tombstone acima, não tentar resolver um `Pessoa` inexistente nem quebrar a query em lote. |

## Open Questions

| Question | Answer |
|----------|--------|
| Limpeza/migração de dados existentes entra no escopo desta mordida? | **Respondido pela dona (2026-08-06): não.** Sistema pré-lançamento, nada a preservar — removido do escopo inteiramente. |
| A resposta da API deve continuar se chamando `Agendamento` (reaproveitando o mesmo shape, `name`/`phone` agora vindos de join) ou vira um tipo novo `AgendamentoView` (paralelo a `MembroView`)? | **Respondido pela dona: reaproveitar `Agendamento`.** Sem tipo novo — não há campo sensível a filtrar por papel aqui. |
| O formulário de edição da Gerência, ao remover os campos de nome/telefone, deve oferecer algum link/atalho para "ver a pessoa no catálogo" mesmo sem endpoint de edição existir ainda (P9 não fechada)? | **Respondido pela dona: sem link.** Só exibição read-only nesta mordida — sem destino pra navegar, um link morto seria pior que nenhum. |
| O bloqueio de submit por `pessoaId` vazio no `PessoaPicker`/formulários é uma mudança no próprio componente `PessoaPicker` (prop `required` passa a exigir `pessoaId`, não só o texto) ou fica como validação local em cada um dos três formulários que o usam? | **Respondido pela dona: nova prop no `PessoaPicker`** (ex. `requireVinculo`) — não muda a semântica de `required` para os consumidores existentes (vínculo de login etc.); só quem passar a prop nova exige `pessoaId` resolvido antes do submit. |

## Analyst Checklist

- [x] Goal is tied to a specific user need
- [x] Scope boundaries are explicit — what's in and what's out
- [x] All ambiguities resolved — no open questions remain
- [x] Behaviour is declarative, not prescriptive
- [x] Edge cases are identified and handled
- [x] Non-goals prevent scope creep
