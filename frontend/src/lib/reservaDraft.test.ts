import { describe, it, expect } from "vitest";
import { reservaDraftDirty } from "./reservaDraft";
import type { ReservaDraft } from "./reservaDraft";

const ITEM_PADRAO = {
  type: "tradicional" as const,
  categoria: "adulto" as const,
  quantidade: 1,
  notes: "",
};

const SEED_WALKIN_VAZIO: ReservaDraft = {
  name: "",
  contact: "",
  items: [ITEM_PADRAO],
  productItems: [],
  extraCharge: 0,
};

describe("reservaDraftDirty", () => {
  it("pristino (igual ao seed) → false", () => {
    const seed: ReservaDraft = {
      name: "Ana",
      contact: "",
      items: [ITEM_PADRAO],
      productItems: [],
      extraCharge: 0,
    };
    expect(reservaDraftDirty(seed, seed)).toBe(false);
  });

  it("nome alterado → true", () => {
    const seed: ReservaDraft = {
      name: "Ana",
      contact: "",
      items: [],
      productItems: [],
      extraCharge: 0,
    };
    expect(reservaDraftDirty({ ...seed, name: "Bia" }, seed)).toBe(true);
  });

  it("contato alterado → true", () => {
    const seed: ReservaDraft = {
      name: "Ana",
      contact: "",
      items: [],
      productItems: [],
      extraCharge: 0,
    };
    expect(reservaDraftDirty({ ...seed, contact: "+15141234567" }, seed)).toBe(
      true,
    );
  });

  it("extraCharge alterado → true", () => {
    const seed: ReservaDraft = {
      name: "Ana",
      contact: "",
      items: [],
      productItems: [],
      extraCharge: 0,
    };
    expect(reservaDraftDirty({ ...seed, extraCharge: 100 }, seed)).toBe(true);
  });

  it("item de prato com quantidade diferente → true", () => {
    const seed: ReservaDraft = {
      name: "Ana",
      contact: "",
      items: [ITEM_PADRAO],
      productItems: [],
      extraCharge: 0,
    };
    const draft: ReservaDraft = {
      ...seed,
      items: [{ ...ITEM_PADRAO, quantidade: 2 }],
    };
    expect(reservaDraftDirty(draft, seed)).toBe(true);
  });

  it("array de produto com qtd diferente → true", () => {
    const seed: ReservaDraft = {
      name: "Ana",
      contact: "",
      items: [],
      productItems: [{ produtoId: "p1", quantity: 1 }],
      extraCharge: 0,
    };
    const draft: ReservaDraft = {
      ...seed,
      productItems: [{ produtoId: "p1", quantity: 2 }],
    };
    expect(reservaDraftDirty(draft, seed)).toBe(true);
  });

  it("produto novo anexado (length diff) → true", () => {
    const seed: ReservaDraft = {
      name: "Ana",
      contact: "",
      items: [],
      productItems: [],
      extraCharge: 0,
    };
    const draft: ReservaDraft = {
      ...seed,
      productItems: [{ produtoId: "p1", quantity: 1 }],
    };
    expect(reservaDraftDirty(draft, seed)).toBe(true);
  });

  it("ordem preservada não falsa-positiva (mesmo conteúdo = false)", () => {
    const seed: ReservaDraft = {
      name: "Ana",
      contact: "",
      items: [ITEM_PADRAO],
      productItems: [{ produtoId: "p1", quantity: 1 }],
      extraCharge: 0,
    };
    expect(reservaDraftDirty(seed, seed)).toBe(false);
  });

  it("seed de walk-in vazio comparado consigo → false", () => {
    expect(reservaDraftDirty(SEED_WALKIN_VAZIO, SEED_WALKIN_VAZIO)).toBe(false);
  });
});
