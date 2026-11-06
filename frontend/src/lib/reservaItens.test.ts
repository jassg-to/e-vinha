import { describe, it, expect } from "vitest";
import type { ReservaItemPayload } from "$lib/api";
import type { Produto } from "$lib/types";
import {
  precoCategoria,
  quantidadeDeItem,
  incrementItem,
  decrementItem,
  setItemNotes,
  subtotalReserva,
  type PrecosEvento,
} from "./reservaItens";

const PRECOS: PrecosEvento = {
  precoAdulto: 2500,
  precoInfantil: 1250,
  precoPote: 1500,
  precoTakeoutCompleto: 2200,
};

const item = (over: Partial<ReservaItemPayload> = {}): ReservaItemPayload => ({
  type: "simples",
  categoria: "adulto",
  quantidade: 1,
  notes: "",
  ...over,
});

describe("precoCategoria", () => {
  it("lê o campo homônimo de cada categoria (AD-028)", () => {
    expect(precoCategoria("adulto", PRECOS)).toBe(2500);
    expect(precoCategoria("infantil", PRECOS)).toBe(1250);
    expect(precoCategoria("pote", PRECOS)).toBe(1500);
    expect(precoCategoria("takeout-completo", PRECOS)).toBe(2200);
  });
});

describe("incrementItem / decrementItem / quantidadeDeItem", () => {
  it("cria o item com quantidade 1 e notes vazias quando a célula não existe", () => {
    const out = incrementItem([], "tradicional", "pote");
    expect(out).toEqual([
      { type: "tradicional", categoria: "pote", quantidade: 1, notes: "" },
    ]);
  });

  it("incrementa a célula existente sem criar duplicata (BR-ALM-RSV-004)", () => {
    const out = incrementItem([item()], "simples", "adulto");
    expect(out).toHaveLength(1);
    expect(out[0].quantidade).toBe(2);
  });

  it("não confunde células de mesmo tipo em categorias diferentes", () => {
    const out = incrementItem([item()], "simples", "infantil");
    expect(out).toHaveLength(2);
    expect(quantidadeDeItem(out, "simples", "adulto")).toBe(1);
    expect(quantidadeDeItem(out, "simples", "infantil")).toBe(1);
    expect(quantidadeDeItem(out, "vegana", "adulto")).toBe(0);
  });

  it("decrementa e remove o item ao chegar em zero", () => {
    const dois = incrementItem([item()], "simples", "adulto");
    const um = decrementItem(dois, "simples", "adulto");
    expect(um[0].quantidade).toBe(1);
    expect(decrementItem(um, "simples", "adulto")).toEqual([]);
  });

  it("decrementar célula inexistente é no-op", () => {
    expect(decrementItem([item()], "vegana", "pote")).toEqual([item()]);
  });

  it("preserva notes ao incrementar", () => {
    const out = incrementItem(
      [item({ notes: "sem couve" })],
      "simples",
      "adulto",
    );
    expect(out[0].notes).toBe("sem couve");
  });
});

describe("setItemNotes", () => {
  it("grava notes só na célula alvo", () => {
    const lista = [item(), item({ categoria: "infantil" })];
    const out = setItemNotes(lista, "simples", "infantil", "sem feijão");
    expect(out[0].notes).toBe("");
    expect(out[1].notes).toBe("sem feijão");
  });
});

describe("subtotalReserva", () => {
  const produtos: Produto[] = [
    { id: "agua", name: "Água", price: 100 } as Produto,
    { id: "guarana", name: "Guaraná", price: 250 } as Produto,
  ];

  it("soma pratos por categoria + produtos + cobrança extra", () => {
    const items = [
      item({ quantidade: 2 }), // 2 × 2500
      item({ type: "vegana", categoria: "pote" }), // 1 × 1500
    ];
    const productItems = [{ produtoId: "agua", quantity: 3 }]; // 3 × 100
    expect(subtotalReserva(items, productItems, 500, produtos, PRECOS)).toBe(
      2 * 2500 + 1500 + 300 + 500,
    );
  });

  it("produto deletado da lista conta preço 0 (BR-ALM-RSV-026)", () => {
    const productItems = [{ produtoId: "fantasma", quantity: 2 }];
    expect(subtotalReserva([], productItems, 0, produtos, PRECOS)).toBe(0);
  });

  it("vazio = só a cobrança extra", () => {
    expect(subtotalReserva([], [], 250, [], PRECOS)).toBe(250);
  });
});
