import { describe, it, expect } from "vitest";
import {
  casaDigitos,
  casaNomeOuContato,
  digitosDoTermo,
} from "$lib/buscaContato";

describe("digitosDoTermo", () => {
  it("só dígitos, separadores ignorados", () => {
    expect(digitosDoTermo("1234")).toBe("1234");
    expect(digitosDoTermo("555-1234")).toBe("5551234");
    expect(digitosDoTermo("(416) 555")).toBe("416555");
    expect(digitosDoTermo("+1 416")).toBe("1416");
  });
  it("com letra, vazio ou só separador → null", () => {
    expect(digitosDoTermo("a1")).toBeNull();
    expect(digitosDoTermo("maria")).toBeNull();
    expect(digitosDoTermo("")).toBeNull();
    expect(digitosDoTermo("   ")).toBeNull();
    expect(digitosDoTermo("()-")).toBeNull();
  });
});

describe("casaDigitos", () => {
  const contato = "+1 (416) 555-1234";
  it("final do número", () => {
    expect(casaDigitos("1234", contato)).toBe(true);
  });
  it("com separador no termo", () => {
    expect(casaDigitos("555-1234", contato)).toBe(true);
    expect(casaDigitos("(416) 555", contato)).toBe(true);
  });
  it("independe da formatação do valor", () => {
    expect(casaDigitos("1234", "+14165551234")).toBe(true);
    expect(casaDigitos("1234", "416 555 1234")).toBe(true);
  });
  it("não casa dígitos que não estão no valor", () => {
    expect(casaDigitos("9999", contato)).toBe(false);
  });
  it("termo com letra não casa por dígitos", () => {
    expect(casaDigitos("a1234", contato)).toBe(false);
    expect(casaDigitos("1234a", contato)).toBe(false);
  });
  it("valor vazio, undefined ou null é ignorado", () => {
    expect(casaDigitos("1234", "", undefined, null)).toBe(false);
    expect(casaDigitos("1234", undefined, contato)).toBe(true);
  });
  it("termo vazio → false (quem decide 'não filtrar' é o chamador)", () => {
    expect(casaDigitos("", contato)).toBe(false);
  });
  it("vários valores: casa se algum casa", () => {
    expect(casaDigitos("0042", "+14165551234", "+15145550042")).toBe(true);
  });
});

describe("casaNomeOuContato", () => {
  it("termo vazio não filtra", () => {
    expect(casaNomeOuContato("Maria", "", "+14165551234")).toBe(true);
    expect(casaNomeOuContato("Maria", "   ")).toBe(true);
  });
  it("nome por trecho, sem acento nem caixa", () => {
    expect(casaNomeOuContato("Maria Silva", "mari")).toBe(true);
    expect(casaNomeOuContato("Maria Silva", "silva")).toBe(true); // trecho no meio
    expect(casaNomeOuContato("José", "jose")).toBe(true);
    expect(casaNomeOuContato("Maria Silva", "pedro")).toBe(false);
  });
  it("dígitos do contato", () => {
    expect(casaNomeOuContato("Maria", "1234", "+1 (416) 555-1234")).toBe(true);
    expect(casaNomeOuContato("Maria", "555-1234", "+14165551234")).toBe(true);
    expect(casaNomeOuContato("Maria", "9999", "+14165551234")).toBe(false);
  });
  it("termo com letra não casa o contato por dígitos", () => {
    expect(casaNomeOuContato("Maria", "a1234", "+14165551234")).toBe(false);
  });
  it("vários valores (contato e telefone de filiação)", () => {
    expect(
      casaNomeOuContato("Ana", "0042", "+14165551234", "+15145550042"),
    ).toBe(true);
  });
});
