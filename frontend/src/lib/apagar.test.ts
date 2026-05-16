import { describe, it, expect } from "vitest";
import { computeAPagarReserva } from "$lib/apagar";
import type { Evento, Reserva } from "$lib/types";

// ─── Fixtures ────────────────────────────────────────────────────────────────

/** Evento mínimo com preços para testes. */
const eventoBase: Evento = {
  id: "ev1",
  date: "2026-06-08",
  precoAdulto: 2500, // $25.00
  precoInfantil: 1000, // $10.00 (independente — AD-028)
  precoPote: 1500, // $15.00
  precoTakeoutCompleto: 2300, // $23.00
  meatCapacity: 90,
  veganCapacity: 10,
  meatRemaining: 90,
  veganRemaining: 10,
  createdAt: "2026-01-01T00:00:00Z",
  createdBy: "uid1",
  updatedAt: "2026-01-01T00:00:00Z",
  tradicionalWalkinRemaining: null,
  simplesWalkinRemaining: null,
  veganWalkinRemaining: null,
  fundoCaixaInicial: null,
  fundoCaixaFinal: null,
  fundoFinalIncluiInicial: false,
};

/** Reserva mínima para compose nos testes. */
function makeReserva(
  overrides: Partial<
    Pick<Reserva, "items" | "productItems" | "extraCharge" | "payments">
  >,
): Pick<Reserva, "items" | "productItems" | "extraCharge" | "payments"> {
  return {
    items: [],
    productItems: [],
    extraCharge: 0,
    payments: [],
    ...overrides,
  };
}

// ─── computeAPagarReserva ─────────────────────────────────────────────────────

describe("computeAPagarReserva", () => {
  it("retorna 0 para reserva vazia sem pagamentos", () => {
    expect(computeAPagarReserva(makeReserva({}), eventoBase)).toBe(0);
  });

  it("calcula corretamente para adulto", () => {
    const r = makeReserva({
      items: [
        { type: "tradicional", categoria: "adulto", quantidade: 2, notes: "" },
      ],
    });
    // 2 × 2500 = 5000
    expect(computeAPagarReserva(r, eventoBase)).toBe(5000);
  });

  it("calcula infantil independente (AD-028) — não deriva de adulto", () => {
    const r = makeReserva({
      items: [
        { type: "simples", categoria: "infantil", quantidade: 3, notes: "" },
      ],
    });
    // 3 × 1000 = 3000 (precoInfantil é independente, não metade do adulto)
    expect(computeAPagarReserva(r, eventoBase)).toBe(3000);
  });

  it("calcula pote", () => {
    const r = makeReserva({
      items: [{ type: "vegana", categoria: "pote", quantidade: 1, notes: "" }],
    });
    // 1 × 1500 = 1500
    expect(computeAPagarReserva(r, eventoBase)).toBe(1500);
  });

  it("calcula takeout-completo", () => {
    const r = makeReserva({
      items: [
        {
          type: "tradicional",
          categoria: "takeout-completo",
          quantidade: 2,
          notes: "",
        },
      ],
    });
    // 2 × 2300 = 4600
    expect(computeAPagarReserva(r, eventoBase)).toBe(4600);
  });

  it("soma productItems (price×quantity)", () => {
    const r = makeReserva({
      items: [
        { type: "tradicional", categoria: "adulto", quantidade: 1, notes: "" },
      ],
      productItems: [
        { produtoId: "p1", name: "Suco", price: 500, quantity: 2 }, // 1000
        { produtoId: "p2", name: "Café", price: 200, quantity: 1 }, // 200
      ],
    });
    // 2500 + 1000 + 200 = 3700
    expect(computeAPagarReserva(r, eventoBase)).toBe(3700);
  });

  it("soma extraCharge ao total", () => {
    const r = makeReserva({
      items: [
        { type: "tradicional", categoria: "adulto", quantidade: 1, notes: "" },
      ],
      extraCharge: 300,
    });
    // 2500 + 300 = 2800
    expect(computeAPagarReserva(r, eventoBase)).toBe(2800);
  });

  it("subtrai payments do total", () => {
    const r = makeReserva({
      items: [
        { type: "tradicional", categoria: "adulto", quantidade: 1, notes: "" },
      ],
      payments: [
        { method: "dinheiro", amount: 1000 },
        { method: "square", amount: 500 },
      ],
    });
    // 2500 - 1000 - 500 = 1000
    expect(computeAPagarReserva(r, eventoBase)).toBe(1000);
  });

  it("retorna negativo (doação) quando payments excedem o total (RSV-010)", () => {
    const r = makeReserva({
      items: [
        { type: "tradicional", categoria: "adulto", quantidade: 1, notes: "" },
      ],
      payments: [{ method: "dinheiro", amount: 3000 }], // excede 2500
    });
    // 2500 - 3000 = -500 (doação implícita)
    expect(computeAPagarReserva(r, eventoBase)).toBe(-500);
  });

  it("combina todos os campos (adulto + infantil + productItems + extraCharge − payments)", () => {
    const r = makeReserva({
      items: [
        { type: "tradicional", categoria: "adulto", quantidade: 1, notes: "" }, // 2500
        { type: "simples", categoria: "infantil", quantidade: 2, notes: "" }, // 2000
      ],
      productItems: [
        { produtoId: "p1", name: "Suco", price: 400, quantity: 1 }, // 400
      ],
      extraCharge: 200,
      payments: [{ method: "etransfer", amount: 1500 }],
    });
    // 2500 + 2000 + 400 + 200 - 1500 = 3600
    expect(computeAPagarReserva(r, eventoBase)).toBe(3600);
  });
});
