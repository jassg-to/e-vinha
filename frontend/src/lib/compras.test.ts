import { describe, it, expect } from "vitest";
import { somaCompras, validarCompraDraft } from "./compras";

describe("somaCompras", () => {
  it("soma e vazio dá 0", () => {
    expect(somaCompras([])).toBe(0);
    expect(somaCompras([{ valor: 1200 }, { valor: 800 }])).toBe(2000);
  });
});

describe("validarCompraDraft", () => {
  it("válido", () => expect(validarCompraDraft("Farinha", "12.00")).toBeNull());
  it("descrição vazia ou só espaços", () => {
    expect(validarCompraDraft("", "5")).toBe("Informe o que foi comprado.");
    expect(validarCompraDraft("   ", "5")).toBe("Informe o que foi comprado.");
  });
  it("descrição longa demais (201), 200 multibyte ok", () => {
    expect(validarCompraDraft("a".repeat(201), "5")).toMatch(/no máximo 200/);
    expect(validarCompraDraft("ç".repeat(200), "5")).toBeNull();
  });
  it("valor vazio, texto, zero e negativo", () => {
    for (const v of ["", "abc", "0", "-3"])
      expect(validarCompraDraft("x", v)).toBe(
        "O valor da compra deve ser maior que zero.",
      );
  });
});
