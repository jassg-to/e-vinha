import { describe, it, expect } from "vitest";
import {
  isTakeoutItem,
  hasTakeout,
  totaisMarmita,
  celulaTakeout,
  linhasFolha,
  type FolhaReserva,
} from "$lib/folhaTakeout";
import type { ReservaItem } from "$lib/types";

// ─── Fixtures ────────────────────────────────────────────────────────────────

function item(overrides: Partial<ReservaItem> = {}): ReservaItem {
  return {
    type: "tradicional",
    categoria: "adulto",
    quantidade: 1,
    ...overrides,
  };
}

function reserva(
  name: string,
  items: ReservaItem[],
  id = name,
  contact = "",
  anotacao = "",
): FolhaReserva {
  return { id, name, contact, items, anotacao };
}

// ─── isTakeoutItem / hasTakeout (CXA-007, RSV-005) ─────────────────────────────

describe("isTakeoutItem", () => {
  it("pote e takeout-completo são takeout", () => {
    expect(isTakeoutItem(item({ categoria: "pote" }))).toBe(true);
    expect(isTakeoutItem(item({ categoria: "takeout-completo" }))).toBe(true);
  });

  it("adulto e infantil não são takeout", () => {
    expect(isTakeoutItem(item({ categoria: "adulto" }))).toBe(false);
    expect(isTakeoutItem(item({ categoria: "infantil" }))).toBe(false);
  });
});

describe("hasTakeout", () => {
  it("reserva presencial-only é omitida (sem item takeout)", () => {
    const r = reserva("Ana", [
      item({ categoria: "adulto" }),
      item({ categoria: "infantil", type: "simples" }),
    ]);
    expect(hasTakeout(r)).toBe(false);
  });

  it("reserva mista (dine-in + takeout) aparece", () => {
    const r = reserva("Bia", [
      item({ categoria: "adulto" }),
      item({ categoria: "pote", type: "vegana" }),
    ]);
    expect(hasTakeout(r)).toBe(true);
  });
});

// ─── totaisMarmita (CXA-008: pote E takeout-completo contam) ────────────────────

describe("totaisMarmita", () => {
  it("entrada vazia → zeros", () => {
    expect(totaisMarmita([])).toEqual({
      tradicional: 0,
      simples: 0,
      vegana: 0,
    });
  });

  it("soma pote + takeout-completo por tipo; ignora dine-in", () => {
    const reservas: FolhaReserva[] = [
      reserva("Ana", [
        item({
          type: "tradicional",
          categoria: "takeout-completo",
          quantidade: 2,
        }),
        item({ type: "tradicional", categoria: "pote", quantidade: 1 }),
        item({ type: "tradicional", categoria: "adulto", quantidade: 5 }), // dine-in, ignorado
      ]),
      reserva("Bia", [
        item({ type: "vegana", categoria: "pote", quantidade: 3 }),
        item({ type: "simples", categoria: "takeout-completo", quantidade: 4 }),
      ]),
    ];
    expect(totaisMarmita(reservas)).toEqual({
      tradicional: 3, // 2 completa + 1 pote
      simples: 4,
      vegana: 3,
    });
  });
});

// ─── celulaTakeout (CXA-010) ───────────────────────────────

describe("celulaTakeout", () => {
  it("takeout-completo → sempre 'N completa'", () => {
    const r = reserva("Ana", [
      item({
        type: "tradicional",
        categoria: "takeout-completo",
        quantidade: 2,
      }),
    ]);
    expect(celulaTakeout(r, "tradicional")).toBe("2 completa");
  });

  it("pote → 'N só pote'", () => {
    const r = reserva("Ana", [
      item({ type: "simples", categoria: "pote", quantidade: 3 }),
    ]);
    expect(celulaTakeout(r, "simples")).toBe("3 só pote");
  });

  it("takeout-completo + pote do mesmo tipo → combinado, completo antes de pote", () => {
    const r = reserva("Ana", [
      item({
        type: "tradicional",
        categoria: "takeout-completo",
        quantidade: 1,
      }),
      item({ type: "tradicional", categoria: "pote", quantidade: 2 }),
    ]);
    expect(celulaTakeout(r, "tradicional")).toBe("1 completa + 2 só pote");
  });

  it("célula sem item takeout do tipo → ''", () => {
    const r = reserva("Ana", [
      item({ type: "tradicional", categoria: "pote", quantidade: 1 }),
    ]);
    expect(celulaTakeout(r, "vegana")).toBe("");
    // só item dine-in do tipo também → vazio
    const r2 = reserva("Bia", [
      item({ type: "vegana", categoria: "adulto", quantidade: 1 }),
    ]);
    expect(celulaTakeout(r2, "vegana")).toBe("");
  });
});

// ─── linhasFolha (CXA-007 filtro + CXA-009 ordenação pt-BR) ─────────────────────

describe("linhasFolha", () => {
  it("entrada vazia → []", () => {
    expect(linhasFolha([])).toEqual([]);
  });

  it("omite presencial-only e ordena alfabeticamente (pt-BR)", () => {
    const reservas: FolhaReserva[] = [
      reserva("Zélia", [
        item({ type: "vegana", categoria: "pote", quantidade: 1 }),
      ]),
      reserva("Ângela", [
        item({
          type: "tradicional",
          categoria: "takeout-completo",
          quantidade: 1,
        }),
      ]),
      reserva("Bruno", [item({ categoria: "adulto" })]), // presencial-only → omitido
    ];
    const linhas = linhasFolha(reservas);
    expect(linhas.map((l) => l.name)).toEqual(["Ângela", "Zélia"]);
  });

  it("mista mostra só células de itens takeout", () => {
    const r = reserva("Ana", [
      item({ type: "tradicional", categoria: "adulto", quantidade: 2 }), // dine-in
      item({ type: "vegana", categoria: "pote", quantidade: 1 }),
    ]);
    const [linha] = linhasFolha([r]);
    expect(linha.tradicional).toBe(""); // dine-in não renderiza
    expect(linha.vegana).toBe("1 só pote");
    expect(linha.simples).toBe("");
  });

  it("propaga o telefone (contact) para a linha", () => {
    const r = reserva(
      "Ana",
      [item({ type: "vegana", categoria: "pote", quantidade: 1 })],
      "ana-1",
      "+14165551234",
    );
    const [linha] = linhasFolha([r]);
    expect(linha.contact).toBe("+14165551234");
  });

  it("copia a anotação da reserva para a linha (D8)", () => {
    const r = reserva(
      "Ana",
      [item({ type: "vegana", categoria: "pote", quantidade: 1 })],
      "ana-1",
      "",
      "chega às 13h\npaga o da mãe",
    );
    const [linha] = linhasFolha([r]);
    expect(linha.anotacao).toBe("chega às 13h\npaga o da mãe");
  });

  it("reserva só dine-in com anotação não entra na folha", () => {
    const r = reserva(
      "Bruno",
      [item({ categoria: "adulto", quantidade: 2 })],
      "bruno-1",
      "",
      "alergia a amendoim",
    );
    expect(linhasFolha([r])).toEqual([]);
  });

  it("telefone ausente → string vazia na linha", () => {
    const r = reserva("Bia", [
      item({ type: "vegana", categoria: "pote", quantidade: 1 }),
    ]);
    const [linha] = linhasFolha([r]);
    expect(linha.contact).toBe("");
  });

  it("não muta o array de entrada", () => {
    const reservas: FolhaReserva[] = [
      reserva("Zélia", [
        item({ type: "vegana", categoria: "pote", quantidade: 1 }),
      ]),
      reserva("Ana", [
        item({ type: "vegana", categoria: "pote", quantidade: 1 }),
      ]),
    ];
    linhasFolha(reservas);
    expect(reservas.map((r) => r.name)).toEqual(["Zélia", "Ana"]);
  });
});

describe("linhasFolha — walk-in anônimo (lancamento-almoco D1)", () => {
  const potes = [item({ categoria: "pote" })];
  it("usa ROTULO_ANONIMO e ordena os anônimos no fim, por createdAt", () => {
    const anon = (id: string, createdAt: string): FolhaReserva => ({
      id,
      name: "",
      contact: "",
      items: potes,
      anotacao: "",
      anonimo: true,
      createdAt,
    });
    const linhas = linhasFolha([
      anon("a2", "2026-12-04T11:00:00Z"),
      reserva("Zélia", potes),
      anon("a1", "2026-12-04T10:00:00Z"),
      reserva("Bia", potes),
    ]);
    expect(linhas.map((l) => l.id)).toEqual(["Bia", "Zélia", "a1", "a2"]);
    expect(linhas[2].name).toBe("Walk-in anônimo");
  });
});
