# Delta: agendamento-pessoa-obrigatoria (P7)

> Specification delta — o que muda em relação ao sistema atual.

## ADDED

- Validação de existência + `mergedInto` da `Pessoa` em `CreateAgendamento` roda
  **incondicionalmente** (hoje só roda dentro de `if novo.PessoaID != ""`).
- Join em lote (`GetAll`) com `pessoas` em `ListAgendamentos` — hoje a listagem não toca a
  coleção `pessoas` de forma alguma.
- Placeholder de identidade (`"(pessoa não encontrada)"`, mesma string de
  `membros.orfaoPlaceholder`) para agendamentos cujo `pessoaId` vinculado não resolve.
- Prop nova no `PessoaPicker` (`requireVinculo`, nome a confirmar no Architect) que bloqueia
  submit quando `pessoaId` não está resolvido — sem alterar a semântica da prop `required`
  existente, para não afetar outros consumidores do componente (vínculo de login no admin).
  Usada nos três formulários de criação de agendamento (walk-in Recepção, walk-in Gerência,
  novo agendamento Gerência).
- Parâmetro `pessoaId` no contrato de URL entre Recepção e Gerência (`?novo=1&pessoaId=...`),
  além dos já existentes `nome`/`telefone`.

## MODIFIED

- **`CreateAgendamentoPayload.PessoaID`**: `*string` opcional → obrigatório (400 se
  ausente/vazio). `backend/internal/atendimento/types.go`.
- **`Agendamento` (documento Firestore)**: `Name`/`Phone` deixam de ser gravados no documento
  `agendamentos/{id}`. `backend/internal/atendimento/types.go`, `agendamentoData()`,
  `snapToAgendamento()`.
- **Resposta da API** (`Agendamento` no shape de resposta de `GET`/`POST`/`PATCH`): `name`/
  `phone` passam de snapshot gravado → leitura viva da `Pessoa` vinculada, resolvida no momento
  da resposta. Contrato JSON (nomes de campo, tipos) não muda — só a origem do valor.
- **`UpdateAgendamentoPayload`**: perde os campos `Name`/`Phone` (`*string` e `json.RawMessage`
  respectivamente). `backend/internal/atendimento/types.go`.
- **String de audit** em `CreateAgendamento`/`UpdateAgendamento`: hoje monta a partir de
  `novo.Name`/`ag.Name` (campo do payload). Passa a usar o nome da `Pessoa` lido dentro da
  transação (já lido ali para validar o vínculo — "sai de graça").
- **Formulários de criação** (`recepcao/+page.svelte`, `agendamentos/+page.svelte` — walk-in e
  "novo agendamento"): ganham a prop nova `requireVinculo` no `PessoaPicker`, exigindo
  `pessoaId != ""` antes do submit.
- **Formulário de edição** (`agendamentos/+page.svelte`, `submitEdit`/`handleEditar`): remove os
  campos `TextField` de nome e telefone; `UpdateAgendamentoPayload` enviado pelo submit deixa de
  incluir `name`/`phone`.
- **`gotoNovoPrefill`/`handleRemarcar`** (`recepcao/+page.svelte`) e o `onMount` que lê os query
  params (`agendamentos/+page.svelte`): contrato de URL ganha `pessoaId`, lido/escrito junto de
  `nome`/`telefone`.

## REMOVED

- Caminho de criação de agendamento **sem** vínculo com o catálogo (`pessoaId` ausente) —
  hoje aceito, passa a ser rejeitado com 400.
- Capacidade de renomear/trocar telefone de um agendamento via `PATCH
  /atendimento/agendamentos/{id}` — `name`/`phone` saem do payload aceito. Renomear volta a
  existir só quando a P9 (`catalogo-pessoas-crud`) entregar `PATCH /pessoas/{id}`.
- Campos de nome/telefone editáveis no formulário de edição da Gerência (substituídos por
  exibição read-only via join).
