# Delta: Catálogo central de pessoas

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe porque esta feature reativa uma decisão engavetada e modifica comportamento
> existente do Atendimento.

## ADICIONADO

Requisitos inteiramente novos.

- Entidade **`Pessoa`**: registro de identidade compartilhada entre módulos (nome,
  telefone canonizado, apelidos/nomes alternativos, vínculos de UID Firebase). Nova
  coleção no Firestore (forma exata é decisão da Fase 2).
- Uma `Pessoa` pode vincular **≥0 UIDs Firebase** — suporte de modelo para "mesma pessoa,
  múltiplos logins".
- **Busca/autocomplete de pessoas** por nome **e** por telefone, com sugestão de match ao
  digitar e opção de criar nova a partir do que foi digitado.
- **Canonização E.164** do telefone dentro do catálogo, como chave suave de matching.
- **Audit de mutações do catálogo** (criação/edição de `Pessoa`), no mesmo
  batch/transaction da mutação (AD-002).

## MODIFICADO

Formato: **comportamento original** → **novo comportamento**.

- **BR-AF-AGD-021** (autocomplete de nome/telefone no Atendimento):
  **original** — lookup `GET /contatos/lookup?q=` que agrega pares `(nome, telefone)` de
  `Agendamento` e `PasseSessao`, com a nota explícita *"Não existe entidade `Pessoa`
  dedicada nesta fase"*
  → **novo** — o autocomplete é servido pelo **catálogo `Pessoa`**; a entidade dedicada
  passa a existir. (Fonte `PasseSessao` continua futura, pois Passes ainda não foram
  construídos.)

- **Criação de Agendamento do Atendimento** (`af-recepcao-base` / persona Reservador):
  **original** — operador digita `name` e `phone` livres; cada agendamento é uma ilha de
  identidade
  → **novo** — a entrada é assistida pelo catálogo: o operador **vincula a uma `Pessoa`
  existente ou cria uma nova**; o `Agendamento` passa a poder **referenciar** a `Pessoa`.
  O `name`/`phone` do próprio agendamento permanecem como snapshot do módulo (semântica de
  BR-AF-AGD-020 preservada: `phone` do agendamento segue string livre sem validação).

- **ROADMAP #11 `af-contatos-lookup`** (`Small/Medium`, "Sem entidade `Pessoa` dedicada"):
  **original** — planejado como lookup agregador sem entidade dedicada, dependente de #9
  → **novo** — substituído/absorvido por esta feature de catálogo (`Complex`), que cria a
  entidade `Pessoa`. O ROADMAP deve ser atualizado para refletir a inversão (registrar
  como AD na Fase 2/5).

## REMOVIDO

Requisitos que não se aplicam mais.

- A postura *"Não existe entidade `Pessoa` dedicada nesta fase"* de **BR-AF-AGD-021** é
  **revertida**. A partir desta feature, existe entidade `Pessoa` dedicada e o
  autocomplete se apoia nela em vez de agregar pares soltos de registros de módulo.
