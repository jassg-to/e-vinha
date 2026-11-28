import { describe, it, expect } from "vitest";
import { estadoVagas, formatRestante, rotuloVagas } from "./vagas";

describe("estadoVagas", () => {
  it("9/90 → acabando (10% inclusive)", () => {
    expect(estadoVagas(9, 90)).toBe("acabando");
  });
  it("10/90 → normal", () => {
    expect(estadoVagas(10, 90)).toBe("normal");
  });
  it("0.5/90 → acabando", () => {
    expect(estadoVagas(0.5, 90)).toBe("acabando");
  });
  it("0/90 → esgotada", () => {
    expect(estadoVagas(0, 90)).toBe("esgotada");
  });
  it("−3/90 → esgotada", () => {
    expect(estadoVagas(-3, 90)).toBe("esgotada");
  });
  it("0/0 → esgotada", () => {
    expect(estadoVagas(0, 0)).toBe("esgotada");
  });
  it("90/90 → normal", () => {
    expect(estadoVagas(90, 90)).toBe("normal");
  });
});

describe("formatRestante", () => {
  it("inteiro sem decimal", () => {
    expect(formatRestante(9)).toBe("9");
    expect(formatRestante(0)).toBe("0");
  });
  it("fracionário com ponto e uma casa", () => {
    expect(formatRestante(0.5)).toBe("0.5");
    expect(formatRestante(87.5)).toBe("87.5");
  });
  it("negativo com U+2212, não hífen", () => {
    expect(formatRestante(-3)).toBe("−3");
    expect(formatRestante(-3)).not.toBe("-3");
  });
  it("negativo fracionário", () => {
    expect(formatRestante(-2.5)).toBe("−2.5");
  });
});

describe("rotuloVagas", () => {
  it("capacidade 1 → vaga", () => {
    expect(rotuloVagas(1)).toBe("vaga");
  });
  it("outras → vagas", () => {
    expect(rotuloVagas(90)).toBe("vagas");
    expect(rotuloVagas(0)).toBe("vagas");
  });
});
