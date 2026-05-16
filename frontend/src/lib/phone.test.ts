import { describe, it, expect } from "vitest";
import { guessE164, waMeUrl } from "$lib/phone";

describe("guessE164", () => {
  it("vazio e espaços → vazio", () => {
    expect(guessE164("")).toBe("");
    expect(guessE164("   ")).toBe("");
  });

  it("já com + → respeita, remove separadores", () => {
    expect(guessE164("+1 416 555 1234")).toBe("+14165551234");
    expect(guessE164("+55-11-9-0000-0000")).toBe("+5511900000000");
    expect(guessE164("+14165551234")).toBe("+14165551234");
  });

  it("11 dígitos → +55 (celular BR, não-ambíguo)", () => {
    expect(guessE164("11900000000")).toBe("+5511900000000");
    expect(guessE164("11 9 0000-0000")).toBe("+5511900000000");
  });

  it("10 dígitos, area ∈ CA_EXCEPTIONS → +1 (carve-out CA)", () => {
    expect(guessE164("3680001234")).toBe("+13680001234"); // 368, d3=8
    expect(guessE164("7091234567")).toBe("+17091234567"); // 709 Terra Nova, d3=9
    expect(guessE164("778 555 1234")).toBe("+17785551234"); // 778 BC, d3=8
    expect(guessE164("8791234567")).toBe("+18791234567"); // 879 AB, d3=9
  });

  it("10 dígitos, d3 ∈ {8,9} e area ∉ CA_EXCEPTIONS → +55 (BR)", () => {
    expect(guessE164("1190000000")).toBe("+551190000000"); // d3=9, BR
    expect(guessE164("11 9000 0000")).toBe("+551190000000");
    expect(guessE164("1180000000")).toBe("+551180000000"); // d3=8, BR
  });

  it("10 dígitos, d3 ∉ {8,9} e area ∉ CA_EXCEPTIONS → +1 (CA/US)", () => {
    expect(guessE164("4165551234")).toBe("+14165551234"); // 416 Toronto, d3=6
    expect(guessE164("416 555 1234")).toBe("+14165551234");
    expect(guessE164("5141234567")).toBe("+15141234567"); // 514 Montreal, d3=4
    expect(guessE164("2125550000")).toBe("+12125550000"); // 212 NYC, d3=2
  });

  it("outro tamanho → devolve como veio (usuário corrige)", () => {
    expect(guessE164("123")).toBe("123");
    expect(guessE164("123456789012345")).toBe("123456789012345");
  });
});

describe("waMeUrl", () => {
  it("E.164 → link wa.me só com dígitos (sem +)", () => {
    expect(waMeUrl("+14165551234")).toBe("https://wa.me/14165551234");
    expect(waMeUrl("+5511900000000")).toBe("https://wa.me/5511900000000");
  });

  it("ignora separadores no contato", () => {
    expect(waMeUrl("+1 416 555 1234")).toBe("https://wa.me/14165551234");
  });

  it("vazio ou poucos dígitos → null (sem link)", () => {
    expect(waMeUrl("")).toBeNull();
    expect(waMeUrl("   ")).toBeNull();
    expect(waMeUrl("12345")).toBeNull(); // < 8 dígitos, abaixo do mínimo E.164
  });
});
