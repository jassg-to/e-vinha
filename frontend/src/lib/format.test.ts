import { describe, it, expect, vi, afterEach } from "vitest";
import {
  formatCAD,
  parseCADToCents,
  formatDateBR,
  todayTorontoISO,
  isEventoFuturo,
  isEventoEditavel,
  isEventoAtivo,
  formatCapacity,
  classificarAPagar,
} from "$lib/format";

describe("formatCAD", () => {
  it("formata centavos como dólares com 2 casas", () => {
    expect(formatCAD(2500)).toBe("$25.00");
  });
  it("formata zero", () => {
    expect(formatCAD(0)).toBe("$0.00");
  });
  it("formata valores não-redondos", () => {
    expect(formatCAD(2599)).toBe("$25.99");
    expect(formatCAD(12345)).toBe("$123.45");
  });
});

describe("parseCADToCents", () => {
  it("converte entrada com ponto decimal (BR-ALM-CXA-017) para centavos", () => {
    expect(parseCADToCents("25.00")).toBe(2500);
  });
  it("converte inteiro sem decimais", () => {
    expect(parseCADToCents("25")).toBe(2500);
  });
  it("arredonda ao centavo mais próximo", () => {
    expect(parseCADToCents("25.999")).toBe(2600);
    expect(parseCADToCents("25.994")).toBe(2599);
  });
  it("converte zero", () => {
    expect(parseCADToCents("0")).toBe(0);
  });
  it("devolve NaN para entrada vazia ou inválida", () => {
    expect(parseCADToCents("")).toBeNaN();
    expect(parseCADToCents("abc")).toBeNaN();
  });
});

describe("formatDateBR", () => {
  it("converte ISO YYYY-MM-DD para dd/MM/yyyy", () => {
    expect(formatDateBR("2026-05-29")).toBe("29/05/2026");
  });
  it("não desloca por fuso (parse manual)", () => {
    expect(formatDateBR("2026-01-01")).toBe("01/01/2026");
  });
});

describe("formatCapacity", () => {
  it("inteiro: sem casa decimal", () => {
    expect(formatCapacity(90)).toBe("90");
    expect(formatCapacity(0)).toBe("0");
  });
  it("fracionário: uma casa decimal com ponto (canadense)", () => {
    expect(formatCapacity(89.5)).toBe("89.5");
    expect(formatCapacity(1.5)).toBe("1.5");
  });
  it("negativo (venda a descoberto com force)", () => {
    expect(formatCapacity(-0.5)).toBe("-0.5");
    expect(formatCapacity(-2)).toBe("-2");
  });
});

describe("classificarAPagar", () => {
  it("positivo → devendo", () => {
    expect(classificarAPagar(2500)).toBe("devendo");
    expect(classificarAPagar(1)).toBe("devendo");
  });
  it("zero → quitado", () => {
    expect(classificarAPagar(0)).toBe("quitado");
  });
  it("negativo → doação (RSV-010)", () => {
    expect(classificarAPagar(-1)).toBe("doação");
    expect(classificarAPagar(-2500)).toBe("doação");
  });
});

describe("helpers de data (Toronto)", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  // 2026-06-15T16:00:00Z → 12:00 EDT em Toronto → data "2026-06-15".
  // Piso da janela de 90 dias a partir de 2026-06-15 = 2026-03-17.
  function freezeAt() {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-06-15T16:00:00Z"));
  }

  it("todayTorontoISO devolve a data local de Toronto", () => {
    freezeAt();
    expect(todayTorontoISO()).toBe("2026-06-15");
  });

  it("isEventoFuturo: estritamente após hoje", () => {
    freezeAt();
    expect(isEventoFuturo("2026-06-16")).toBe(true);
    expect(isEventoFuturo("2026-06-15")).toBe(false);
    expect(isEventoFuturo("2026-06-14")).toBe(false);
  });

  it("isEventoEditavel: boundary da janela de 90 dias", () => {
    freezeAt();
    expect(isEventoEditavel("2026-03-17")).toBe(true); // piso exato
    expect(isEventoEditavel("2026-03-16")).toBe(false); // 1 dia antes do piso
    expect(isEventoEditavel("2026-06-15")).toBe(true); // hoje
    expect(isEventoEditavel("2099-01-01")).toBe(true); // futuro
  });

  it("isEventoAtivo: boundary da janela de 15 dias (hoje=2026-06-15, teto=2026-06-30)", () => {
    freezeAt();
    expect(isEventoAtivo("2026-06-15")).toBe(true); // hoje = dentro
    expect(isEventoAtivo("2026-06-30")).toBe(true); // teto exato = dentro
    expect(isEventoAtivo("2026-07-01")).toBe(false); // 1 dia além do teto = fora
    expect(isEventoAtivo("2026-06-14")).toBe(false); // passado = fora
  });
});
