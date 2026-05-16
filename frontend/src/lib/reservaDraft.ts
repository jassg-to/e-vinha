import type { ReservaItemPayload, ProductItemPayload } from "$lib/api";

export type ReservaDraft = {
  name: string;
  contact: string;
  items: ReservaItemPayload[];
  productItems: ProductItemPayload[];
  extraCharge: number;
};

export function reservaDraftDirty(
  draft: ReservaDraft,
  seed: ReservaDraft,
): boolean {
  if (draft.name !== seed.name) return true;
  if (draft.contact !== seed.contact) return true;
  if (draft.extraCharge !== seed.extraCharge) return true;

  if (draft.items.length !== seed.items.length) return true;
  for (let i = 0; i < draft.items.length; i++) {
    const d = draft.items[i];
    const s = seed.items[i];
    if (
      d.type !== s.type ||
      d.categoria !== s.categoria ||
      d.quantidade !== s.quantidade ||
      d.notes !== s.notes
    )
      return true;
  }

  if (draft.productItems.length !== seed.productItems.length) return true;
  for (let i = 0; i < draft.productItems.length; i++) {
    const d = draft.productItems[i];
    const s = seed.productItems[i];
    if (d.produtoId !== s.produtoId || d.quantity !== s.quantity) return true;
  }

  return false;
}
