# Delta: caixa-produtos-inline

> Delta de especificação — o que muda em relação ao sistema atual.
> Brownfield sobre `caixa-tabela` (tabela do Caixa em `/almoco/caixa`) e o componente compartilhado `ReservaItemsEditor`.

## ADICIONADO

- **Editor inline por linha na tabela do Caixa.** Qualquer linha de reserva pode ser expandida para um editor da reserva (nome + contato + pratos + produtos + cobrança extra), abaixo da linha. Hoje só a linha virtual de walk-in tem editor; reservas existentes não têm edição inline no Caixa.
- **Botão "Salvar" por reserva existente** → uma única chamada `updateReserva` (PATCH) com o payload completo do rascunho (nome + contato + pratos + produtos + extra). Hoje não existe gravação de edição a partir do Caixa.
- **Preview de "A pagar" do rascunho** para reserva existente em edição (análogo ao `wiAPagar` que o walk-in já tem).
- **Exclusividade global de expansão, sensível a rascunho sujo:** no máximo uma expansão aberta por vez em toda a tabela (edição **ou** pagamento, qualquer linha, incluindo walk-in). Com uma já aberta, abrir outra: se a aberta está **pristina**, ela fecha sozinha e a nova abre (misclick); se está **suja**, a abertura é **recusada** — o sistema rola até a aberta e a destaca, em vez de descartar o rascunho silenciosamente.

## MODIFICADO

- **Seleção de produto no `ReservaItemsEditor`:** *dropdown* (`<select>` de produto + `+ Adicionar produto`, 2 cliques) → **menu sempre visível de botões**, um por produto, onde **1 clique adiciona/incrementa** e um controle **`−` reduz** (remove em 0), com badge `×N`. Aplica-se a **todos** os usos do componente: linha de walk-in do Caixa **e** tela de reserva do Reservador.
  - *Comportamento original:* abrir dropdown → escolher produto → ajustar quantidade em campo separado.
  - *Novo comportamento:* clicar no produto (1 clique) adiciona qtd 1; cliques repetidos incrementam; `−` reduz/remove.
- **Expansão de pagamento no Caixa (`pagandoId`):** continua existindo, mas passa a ser **mutuamente exclusiva** com a nova expansão de edição — e agora abrir uma segunda expansão só fecha a aberta automaticamente se ela estiver **pristina**; se **suja**, é recusada com scroll/destaque. Antes, o `pagandoId` simplesmente alternava (abrir um fechava o outro, sempre).

## REMOVIDO

- **Dropdown de produto (`<select>`) e o botão `+ Adicionar produto`** do `ReservaItemsEditor` — substituídos pelo menu de botões sempre visível. Removido em todos os usos do componente.
