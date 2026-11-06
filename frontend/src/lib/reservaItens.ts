// Helpers puros para a grade de itens de prato do ReservaItemsEditor.
// Cada item é a célula (type, categoria) da matriz 3×4 com quantidade — a
// combinação é única dentro da reserva (BR-ALM-RSV-004), então increment/
// decrement operam sobre a célula, nunca criam duplicata.

import type { ReservaItemPayload, ProductItemPayload } from "$lib/api";
import type { Evento, Produto } from "$lib/types";

export type ItemTipo = ReservaItemPayload["type"];
export type ItemCategoria = ReservaItemPayload["categoria"];

// PrecosEvento é o recorte mínimo do Evento que a precificação exige (AD-028).
export type PrecosEvento = Pick<
  Evento,
  "precoAdulto" | "precoInfantil" | "precoPote" | "precoTakeoutCompleto"
>;

// precoCategoria: preço unitário (centavos) da categoria — cada categoria lê
// seu campo homônimo e independente no Evento (AD-028; sem floor, sem derivação).
export function precoCategoria(
  categoria: ItemCategoria,
  ev: PrecosEvento,
): number {
  switch (categoria) {
    case "adulto":
      return ev.precoAdulto;
    case "infantil":
      return ev.precoInfantil;
    case "pote":
      return ev.precoPote;
    case "takeout-completo":
      return ev.precoTakeoutCompleto;
  }
}

export function quantidadeDeItem(
  items: ReservaItemPayload[],
  type: ItemTipo,
  categoria: ItemCategoria,
): number {
  return (
    items.find((i) => i.type === type && i.categoria === categoria)
      ?.quantidade ?? 0
  );
}

export function incrementItem(
  items: ReservaItemPayload[],
  type: ItemTipo,
  categoria: ItemCategoria,
): ReservaItemPayload[] {
  const idx = items.findIndex(
    (i) => i.type === type && i.categoria === categoria,
  );
  if (idx === -1) {
    return [...items, { type, categoria, quantidade: 1, notes: "" }];
  }
  return items.map((i, k) =>
    k === idx ? { ...i, quantidade: i.quantidade + 1 } : i,
  );
}

// decrementItem: quantidade 1 → item sai da lista (e as notes vão junto).
export function decrementItem(
  items: ReservaItemPayload[],
  type: ItemTipo,
  categoria: ItemCategoria,
): ReservaItemPayload[] {
  return items
    .map((i) =>
      i.type === type && i.categoria === categoria
        ? { ...i, quantidade: i.quantidade - 1 }
        : i,
    )
    .filter((i) => i.quantidade > 0);
}

export function setItemNotes(
  items: ReservaItemPayload[],
  type: ItemTipo,
  categoria: ItemCategoria,
  notes: string,
): ReservaItemPayload[] {
  return items.map((i) =>
    i.type === type && i.categoria === categoria ? { ...i, notes } : i,
  );
}

// subtotalReserva: Σ quantidade×preço(categoria) + Σ produto.price×quantity
// + extraCharge, em centavos. É o "Total dos itens" do resumo — sem descontar
// pagamentos (o A pagar líquido é computeAPagarReserva em apagar.ts).
// Produto ausente da lista (doc deletado, BR-ALM-RSV-026) conta preço 0.
export function subtotalReserva(
  items: ReservaItemPayload[],
  productItems: ProductItemPayload[],
  extraCharge: number,
  produtos: Produto[],
  ev: PrecosEvento,
): number {
  let total = 0;
  for (const i of items) {
    total += i.quantidade * precoCategoria(i.categoria, ev);
  }
  for (const pi of productItems) {
    const preco = produtos.find((p) => p.id === pi.produtoId)?.price ?? 0;
    total += preco * pi.quantity;
  }
  return total + extraCharge;
}
