import { describe, it, expect, vi, afterEach } from "vitest";
import {
  formatCAD,
  parseCADToCents,
  formatDateBR,
  todayTorontoISO,
  todayLocalISO,
  isEventoFuturo,
  isEventoEditavel,
  isEventoAtivo,
  formatCapacity,
  classificarAPagar,
  formatDateTimeBR,
  formatDiaMesHoraBR,
  idadeRelativa,
  formatHoraBR,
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

describe("todayLocalISO", () => {
  it("devolve a data local como YYYY-MM-DD com zero à esquerda", () => {
    const d = new Date();
    const expected = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
    expect(todayLocalISO()).toBe(expected);
    expect(todayLocalISO()).toMatch(/^\d{4}-\d{2}-\d{2}$/);
  });
});

describe("formatDateTimeBR", () => {
  it("converte UTC para a hora de Toronto (dia anterior em Toronto)", () => {
    // 02:30Z de 13/10 = 22:30 de 12/10 em Toronto (EDT, UTC-4).
    expect(formatDateTimeBR(new Date("2026-10-13T02:30:00Z"))).toBe(
      "12/10/2026 22:30",
    );
  });

  it("usa 24h depois das 12h", () => {
    expect(formatDateTimeBR(new Date("2026-10-12T18:05:00Z"))).toBe(
      "12/10/2026 14:05",
    );
  });

  it("logo depois da meia-noite de Toronto sai 00:MM, nunca 24:MM", () => {
    // 04:05Z de 13/10 = 00:05 de 13/10 em Toronto.
    expect(formatDateTimeBR(new Date("2026-10-13T04:05:00Z"))).toBe(
      "13/10/2026 00:05",
    );
  });

  it("respeita horário de inverno (EST, UTC-5)", () => {
    expect(formatDateTimeBR(new Date("2026-12-15T05:07:00Z"))).toBe(
      "15/12/2026 00:07",
    );
  });
});

describe("formatDiaMesHoraBR", () => {
  it("converte para Toronto (dia anterior) em dd/MM HH:mm", () => {
    expect(formatDiaMesHoraBR(new Date("2026-11-27T03:30:00Z"))).toBe(
      "26/11 22:30",
    );
  });
  it("meia-noite de Toronto sai 00:mm, nunca 24:mm", () => {
    // 2026-11-27T05:05Z = 00:05 EST (UTC−5)
    expect(formatDiaMesHoraBR(new Date("2026-11-27T05:05:00Z"))).toBe(
      "27/11 00:05",
    );
  });
  it("horário de verão (EDT, UTC−4)", () => {
    expect(formatDiaMesHoraBR(new Date("2026-07-15T16:00:00Z"))).toBe(
      "15/07 12:00",
    );
  });
});

describe("idadeRelativa", () => {
  const base = Date.parse("2026-12-04T15:00:00Z");
  const iso = (offsetMs: number) => new Date(base - offsetMs).toISOString();
  it("< 60 s", () =>
    expect(idadeRelativa(iso(30_000), base)).toBe("há menos de 1 minuto"));
  it("1 min", () =>
    expect(idadeRelativa(iso(60_000), base)).toBe("há 1 minuto"));
  it("N minutos", () =>
    expect(idadeRelativa(iso(59 * 60_000 + 59_000), base)).toBe(
      "há 59 minutos",
    ));
  it("2 minutos", () =>
    expect(idadeRelativa(iso(120_000), base)).toBe("há 2 minutos"));
  it("≥ 60 min", () => {
    expect(idadeRelativa(iso(60 * 60_000), base)).toBe("há 1 h 00 min");
    expect(idadeRelativa(iso(125 * 60_000), base)).toBe("há 2 h 05 min");
  });
  it("futuro (relógio adiantado)", () =>
    expect(idadeRelativa(iso(-5 * 60_000), base)).toBe("há menos de 1 minuto"));
});

describe("formatHoraBR", () => {
  it("HH:mm em Toronto, 24h", () => {
    expect(formatHoraBR(new Date("2026-12-04T17:34:00Z"))).toBe("12:34");
    expect(formatHoraBR(new Date("2026-12-04T05:05:00Z"))).toBe("00:05");
  });
});
