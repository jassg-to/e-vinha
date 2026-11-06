import { describe, it, expect } from "vitest";
import { reservaDraftDirty, rascunhoIdentidadeSujo } from "./reservaDraft";
import type { ReservaDraft } from "./reservaDraft";

const ITEM_PADRAO = {
  type: "tradicional" as const,
  categoria: "adulto" as const,
  quantidade: 1,
  notes: "",
};

const SEED_WALKIN_VAZIO: ReservaDraft = {
  items: [ITEM_PADRAO],
  productItems: [],
  extraCharge: 0,
  pessoaId: "",
};

describe("reservaDraftDirty", () => {
  it("pristino (igual ao seed) → false", () => {
    const seed: ReservaDraft = {
      items: [ITEM_PADRAO],
      productItems: [],
      extraCharge: 0,
      pessoaId: "",
    };
    expect(reservaDraftDirty(seed, seed)).toBe(false);
  });

  it("extraCharge alterado → true", () => {
    const seed: ReservaDraft = {
      items: [],
      productItems: [],
      extraCharge: 0,
      pessoaId: "",
    };
    expect(reservaDraftDirty({ ...seed, extraCharge: 100 }, seed)).toBe(true);
  });

  it("item de prato com quantidade diferente → true", () => {
    const seed: ReservaDraft = {
      items: [ITEM_PADRAO],
      productItems: [],
      extraCharge: 0,
      pessoaId: "",
    };
    const draft: ReservaDraft = {
      ...seed,
      items: [{ ...ITEM_PADRAO, quantidade: 2 }],
    };
    expect(reservaDraftDirty(draft, seed)).toBe(true);
  });

  it("array de produto com qtd diferente → true", () => {
    const seed: ReservaDraft = {
      items: [],
      productItems: [{ produtoId: "p1", quantity: 1 }],
      extraCharge: 0,
      pessoaId: "",
    };
    const draft: ReservaDraft = {
      ...seed,
      productItems: [{ produtoId: "p1", quantity: 2 }],
    };
    expect(reservaDraftDirty(draft, seed)).toBe(true);
  });

  it("produto novo anexado (length diff) → true", () => {
    const seed: ReservaDraft = {
      items: [],
      productItems: [],
      extraCharge: 0,
      pessoaId: "",
    };
    const draft: ReservaDraft = {
      ...seed,
      productItems: [{ produtoId: "p1", quantity: 1 }],
    };
    expect(reservaDraftDirty(draft, seed)).toBe(true);
  });

  it("ordem preservada não falsa-positiva (mesmo conteúdo = false)", () => {
    const seed: ReservaDraft = {
      items: [ITEM_PADRAO],
      productItems: [{ produtoId: "p1", quantity: 1 }],
      extraCharge: 0,
      pessoaId: "",
    };
    expect(reservaDraftDirty(seed, seed)).toBe(false);
  });

  it("seed de walk-in vazio comparado consigo → false", () => {
    expect(reservaDraftDirty(SEED_WALKIN_VAZIO, SEED_WALKIN_VAZIO)).toBe(false);
  });

  it("pessoaId alterado (P10) → true — sem isso, fechar a expansão descartaria uma troca de vínculo pendente sem avisar", () => {
    const seed: ReservaDraft = {
      items: [],
      productItems: [],
      extraCharge: 0,
      pessoaId: "",
    };
    expect(reservaDraftDirty({ ...seed, pessoaId: "pessoa-1" }, seed)).toBe(
      true,
    );
  });
});

// rascunhoIdentidadeSujo (P11): o ReservaDraft deixou de carregar name/contact
// (não é mais o que a reserva persiste), então esta é a rede que impede o
// walk-in de descartar em silêncio um nome digitado no PessoaPicker sem
// Pessoa resolvida (Architect.md §Risco 9).
describe("rascunhoIdentidadeSujo", () => {
  it("nome e contato vazios → false", () => {
    expect(rascunhoIdentidadeSujo("", "")).toBe(false);
  });

  it("só espaços em branco → false (trim)", () => {
    expect(rascunhoIdentidadeSujo("   ", "  ")).toBe(false);
  });

  it("nome digitado, contato vazio → true", () => {
    expect(rascunhoIdentidadeSujo("Maria", "")).toBe(true);
  });

  it("contato digitado, nome vazio → true", () => {
    expect(rascunhoIdentidadeSujo("", "+14165551234")).toBe(true);
  });

  it("os dois digitados → true", () => {
    expect(rascunhoIdentidadeSujo("Maria", "+14165551234")).toBe(true);
  });
});
