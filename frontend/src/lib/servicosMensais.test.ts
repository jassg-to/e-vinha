import { describe, it, expect } from "vitest";
import { rotuloTipo, formatarPeriodo, textoVagas } from "$lib/servicosMensais";

describe("rotuloTipo", () => {
  it("traduz irradiacao", () => {
    expect(rotuloTipo("irradiacao")).toBe("Irradiação");
  });

  it("traduz aed", () => {
    expect(rotuloTipo("aed")).toBe("AED");
  });
});

describe("formatarPeriodo", () => {
  it("converte YYYY-MM para mês/ano em pt-BR", () => {
    expect(formatarPeriodo("2026-09")).toBe("setembro/2026");
  });

  it("cobre os 12 meses", () => {
    expect(formatarPeriodo("2026-01")).toBe("janeiro/2026");
    expect(formatarPeriodo("2026-02")).toBe("fevereiro/2026");
    expect(formatarPeriodo("2026-03")).toBe("março/2026");
    expect(formatarPeriodo("2026-04")).toBe("abril/2026");
    expect(formatarPeriodo("2026-05")).toBe("maio/2026");
    expect(formatarPeriodo("2026-06")).toBe("junho/2026");
    expect(formatarPeriodo("2026-07")).toBe("julho/2026");
    expect(formatarPeriodo("2026-08")).toBe("agosto/2026");
    expect(formatarPeriodo("2026-10")).toBe("outubro/2026");
    expect(formatarPeriodo("2026-11")).toBe("novembro/2026");
    expect(formatarPeriodo("2026-12")).toBe("dezembro/2026");
  });

  it("vira o ano corretamente", () => {
    expect(formatarPeriodo("2027-01")).toBe("janeiro/2027");
  });

  it("devolve o valor cru se malformado", () => {
    expect(formatarPeriodo("nao-e-periodo")).toBe("nao-e-periodo");
  });
});

describe("textoVagas", () => {
  it("AED lotado mostra 'Lotado', independente de vagasRestantes", () => {
    expect(
      textoVagas({ vagasRestantes: 0, lotado: true, excedido: false }),
    ).toBe("Lotado");
  });

  it("Irradiação excedida mostra o excesso acima da capacidade", () => {
    expect(
      textoVagas({ vagasRestantes: -1, lotado: false, excedido: true }),
    ).toBe("1 vaga acima da capacidade");
    expect(
      textoVagas({ vagasRestantes: -3, lotado: false, excedido: true }),
    ).toBe("3 vagas acima da capacidade");
  });

  it("vagas positivas usam plural correto", () => {
    expect(
      textoVagas({ vagasRestantes: 1, lotado: false, excedido: false }),
    ).toBe("1 vaga restante");
    expect(
      textoVagas({ vagasRestantes: 3, lotado: false, excedido: false }),
    ).toBe("3 vagas restantes");
  });

  it("zero vagas (capacidade exatamente atingida, sem lotado/excedido) usa plural", () => {
    expect(
      textoVagas({ vagasRestantes: 0, lotado: false, excedido: false }),
    ).toBe("0 vagas restantes");
  });
});
