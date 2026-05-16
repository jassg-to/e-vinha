# Delta: Folha de Preparo de Takeout

> Delta de especificação — o que muda em relação ao sistema atual.
> A folha em si é uma view nova (greenfield); o delta cobre os pontos de entrada
> existentes que passam a apontar para ela e o reuso do data layer.

## ADICIONADO

- Nova rota/página de impressão da folha de takeout do próximo evento (frontend-only).
- Derivações de leitura sobre `RawReserva[]`:
  - filtro "tem ≥1 item takeout" (`categoria ∈ {pote, takeout-completo}`);
  - totais de marmita por tipo (cabeçalho, CXA-008);
  - resumo de célula por (reserva × tipo) com o vocabulário CXA-010 (colchetes literais na nota);
  - lista ordenada alfabeticamente por nome (CXA-009).
- Bloco de 5 linhas em branco (CXA-011).
- Página **standalone print-focused** (nova aba / pop-up), sem AppBar — não vive no chrome do app.
- CSS `@media print` que oculta os três únicos controles de tela (Atualizar, Imprimir, Fechar).
- Botões "Atualizar", "Imprimir" e "Fechar" (fecha a aba) na tela, ocultos na impressão.

## MODIFICADO

- **Hub do Almoço** (`/almoco` `+page.svelte`): a grade de cards ganha um card novo que
  **abre a folha em nova aba**. Comportamento original: 4 cards (Eventos, Reservas, Caixa,
  Cozinha) → novo: + card "Folha de takeout".
- **Página do Caixa** (`/almoco/caixa`): o cabeçalho ganha um botão que **abre a folha em
  nova aba** para o mesmo próximo evento. Original: cabeçalho sem link para impressão → novo:
  botão para a folha.

## REMOVIDO

- Nada. Nenhum comportamento existente é retirado; a separação takeout/dine-in que hoje é
  feita olhando a tabela do Caixa permanece disponível — a folha é um complemento de impressão.
