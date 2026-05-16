import { describe, it, expect } from "vitest";
import {
  incrementProduto,
  decrementProduto,
  quantidadeDe,
} from "./reservaProdutos";
import type { ProductItemPayload } from "$lib/api";

describe("incrementProduto", () => {
  it("adiciona produto ausente com qtd 1", () => {
    const result = incrementProduto([], "p1");
    expect(result).toEqual([{ produtoId: "p1", quantity: 1 }]);
  });

  it("incrementa produto existente", () => {
    const items: ProductItemPayload[] = [{ produtoId: "p1", quantity: 2 }];
    const result = incrementProduto(items, "p1");
    expect(result).toEqual([{ produtoId: "p1", quantity: 3 }]);
  });

  it("não muta o array original", () => {
    const items: ProductItemPayload[] = [{ produtoId: "p1", quantity: 1 }];
    incrementProduto(items, "p1");
    expect(items[0].quantity).toBe(1);
  });
});

describe("decrementProduto", () => {
  it("reduz quantidade de produto existente", () => {
    const items: ProductItemPayload[] = [{ produtoId: "p1", quantity: 3 }];
    const result = decrementProduto(items, "p1");
    expect(result).toEqual([{ produtoId: "p1", quantity: 2 }]);
  });

  it("remove produto ao chegar a 0", () => {
    const items: ProductItemPayload[] = [{ produtoId: "p1", quantity: 1 }];
    const result = decrementProduto(items, "p1");
    expect(result).toEqual([]);
  });

  it("não muta o array original", () => {
    const items: ProductItemPayload[] = [{ produtoId: "p1", quantity: 2 }];
    decrementProduto(items, "p1");
    expect(items[0].quantity).toBe(2);
  });
});

describe("quantidadeDe", () => {
  it("retorna 0 para produto ausente", () => {
    expect(quantidadeDe([], "p1")).toBe(0);
  });

  it("retorna quantidade do produto presente", () => {
    const items: ProductItemPayload[] = [{ produtoId: "p1", quantity: 3 }];
    expect(quantidadeDe(items, "p1")).toBe(3);
  });
});
