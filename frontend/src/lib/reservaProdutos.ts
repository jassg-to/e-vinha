import type { ProductItemPayload } from "$lib/api";

export function incrementProduto(
  items: ProductItemPayload[],
  produtoId: string,
): ProductItemPayload[] {
  const idx = items.findIndex((pi) => pi.produtoId === produtoId);
  if (idx === -1) return [...items, { produtoId, quantity: 1 }];
  return items.map((pi, i) =>
    i === idx ? { ...pi, quantity: pi.quantity + 1 } : pi,
  );
}

export function decrementProduto(
  items: ProductItemPayload[],
  produtoId: string,
): ProductItemPayload[] {
  return items
    .map((pi) =>
      pi.produtoId === produtoId ? { ...pi, quantity: pi.quantity - 1 } : pi,
    )
    .filter((pi) => pi.quantity > 0);
}

export function quantidadeDe(
  items: ProductItemPayload[],
  produtoId: string,
): number {
  return items.find((pi) => pi.produtoId === produtoId)?.quantity ?? 0;
}
