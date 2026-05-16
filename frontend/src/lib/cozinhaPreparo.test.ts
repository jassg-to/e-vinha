import { describe, it, expect } from "vitest";
import { totaisVespera, naoChegaramPorTipo } from "./cozinhaPreparo";
import type { Reserva } from "./types";

type ItemLike = Reserva["items"][number];
type ReservaLike = Pick<Reserva, "items" | "checkedInAt">;

function item(
  type: ItemLike["type"],
  categoria: ItemLike["categoria"],
  quantidade: number,
): ItemLike {
  return { type, categoria, quantidade, notes: "" };
}

function reserva(
  items: ItemLike[],
  checkedInAt: string | null = null,
): ReservaLike {
  return { items, checkedInAt };
}

// ─── totaisVespera ────────────────────────────────────────────────────────────

describe("totaisVespera", () => {
  it("retorna zeros em reservas vazias", () => {
    const totais = totaisVespera([]);
    expect(totais.tradicional.adulto).toBe(0);
    expect(totais.simples.total).toBe(0);
    expect(totais.vegana.total).toBe(0);
  });

  it("peso infantil é 0.5 (BR-ALM-EVT-009)", () => {
    const totais = totaisVespera([
      reserva([item("tradicional", "infantil", 2)]),
    ]);
    expect(totais.tradicional.infantil).toBe(2);
    expect(totais.tradicional.total).toBeCloseTo(1.0); // 2 × 0.5
  });

  it("peso adulto é 1.0", () => {
    const totais = totaisVespera([reserva([item("simples", "adulto", 3)])]);
    expect(totais.simples.adulto).toBe(3);
    expect(totais.simples.total).toBeCloseTo(3.0);
  });

  it("takeout contabiliza na categoria pote", () => {
    const totais = totaisVespera([reserva([item("vegana", "pote", 4)])]);
    expect(totais.vegana.pote).toBe(4);
    expect(totais.vegana.total).toBeCloseTo(4.0);
  });

  it("takeout-completo contabiliza na categoria takeout-completo", () => {
    const totais = totaisVespera([
      reserva([item("tradicional", "takeout-completo", 2)]),
    ]);
    expect(totais.tradicional["takeout-completo"]).toBe(2);
    expect(totais.tradicional.total).toBeCloseTo(2.0);
  });

  it("agrega múltiplas reservas e tipos", () => {
    const totais = totaisVespera([
      reserva([
        item("tradicional", "adulto", 2),
        item("simples", "infantil", 4),
      ]),
      reserva([item("tradicional", "adulto", 1)]),
    ]);
    expect(totais.tradicional.adulto).toBe(3);
    expect(totais.simples.infantil).toBe(4);
    expect(totais.simples.total).toBeCloseTo(2.0); // 4 × 0.5
  });

  it("reserva mista (dine-in + takeout) conta em véspera", () => {
    const totais = totaisVespera([
      reserva([
        item("tradicional", "adulto", 1),
        item("tradicional", "pote", 2),
      ]),
    ]);
    expect(totais.tradicional.adulto).toBe(1);
    expect(totais.tradicional.pote).toBe(2);
    expect(totais.tradicional.total).toBeCloseTo(3.0);
  });
});

// ─── naoChegaramPorTipo ───────────────────────────────────────────────────────

describe("naoChegaramPorTipo", () => {
  it("retorna zeros em reservas vazias", () => {
    const nc = naoChegaramPorTipo([]);
    expect(nc.tradicional).toBe(0);
    expect(nc.simples).toBe(0);
    expect(nc.vegana).toBe(0);
  });

  it("conta dine-in de reserva não chegada", () => {
    const nc = naoChegaramPorTipo([
      reserva([item("tradicional", "adulto", 2)], null),
    ]);
    expect(nc.tradicional).toBe(2);
  });

  it("exclui reserva já chegada (checkedInAt != null)", () => {
    const nc = naoChegaramPorTipo([
      reserva([item("tradicional", "adulto", 2)], "2026-01-01T12:00:00Z"),
    ]);
    expect(nc.tradicional).toBe(0);
  });

  it("exclui reservas só-takeout (hasDineIn false)", () => {
    const nc = naoChegaramPorTipo([
      reserva([item("tradicional", "pote", 3)], null),
    ]);
    expect(nc.tradicional).toBe(0);
  });

  it("exclui reservas só-takeout-completo (hasDineIn false)", () => {
    const nc = naoChegaramPorTipo([
      reserva([item("simples", "takeout-completo", 2)], null),
    ]);
    expect(nc.simples).toBe(0);
  });

  it("reserva com dine-in + takeout: conta só os itens dine-in", () => {
    const nc = naoChegaramPorTipo([
      reserva(
        [item("tradicional", "adulto", 1), item("tradicional", "pote", 5)],
        null,
      ),
    ]);
    expect(nc.tradicional).toBe(1);
  });

  it("conta infantil como dine-in (quantidade não ponderada)", () => {
    const nc = naoChegaramPorTipo([
      reserva([item("vegana", "infantil", 3)], null),
    ]);
    expect(nc.vegana).toBe(3); // sem peso 0.5 — é contagem bruta de pessoas
  });
});
