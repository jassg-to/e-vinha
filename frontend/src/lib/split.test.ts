import { describe, it, expect } from "vitest";
import {
  computeAPagar,
  aggregatePaymentsByMethod,
  suggestPaymentSplit,
  isDivisible,
  rotulosDivisao,
  type SplitSideState,
} from "$lib/split";
import type { Evento, Reserva } from "$lib/types";

// ─── Fixtures ────────────────────────────────────────────────────────────────

/** Evento mínimo para testes de computeAPagar. */
const eventoBase: Evento = {
  id: "ev1",
  date: "2026-06-08",
  precoAdulto: 2000, // $20.00
  precoInfantil: 1000, // $10.00 (independente — AD-028)
  precoPote: 1500, // $15.00
  precoTakeoutCompleto: 2500, // $25.00
  meatCapacity: 50,
  veganCapacity: 20,
  meatRemaining: 50,
  veganRemaining: 20,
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

/** Side vazia para compose nos testes. */
function makeSide(overrides: Partial<SplitSideState> = {}): SplitSideState {
  return {
    name: "Teste",
    contact: "",
    items: [],
    productItems: [],
    extraCharge: 0,
    payments: [],
    ...overrides,
  };
}

// ─── computeAPagar ────────────────────────────────────────────────────────────

describe("computeAPagar", () => {
  it("retorna 0 para side vazia sem pagamentos", () => {
    expect(computeAPagar(makeSide(), eventoBase)).toBe(0);
  });

  it("calcula corretamente para item adulto", () => {
    const side = makeSide({
      items: [{ type: "tradicional", categoria: "adulto", quantidade: 3 }],
    });
    // 3 × 2000 = 6000
    expect(computeAPagar(side, eventoBase)).toBe(6000);
  });

  it("calcula corretamente para item infantil — precoInfantil independente (AD-028)", () => {
    const side = makeSide({
      items: [{ type: "vegana", categoria: "infantil", quantidade: 2 }],
    });
    // 2 × 1000 = 2000 (NÃO adulto × 0.5)
    expect(computeAPagar(side, eventoBase)).toBe(2000);
  });

  it("calcula corretamente para item pote", () => {
    const side = makeSide({
      items: [{ type: "simples", categoria: "pote", quantidade: 1 }],
    });
    // 1 × 1500 = 1500
    expect(computeAPagar(side, eventoBase)).toBe(1500);
  });

  it("calcula corretamente para item takeout-completo", () => {
    const side = makeSide({
      items: [
        {
          type: "tradicional",
          categoria: "takeout-completo",
          quantidade: 2,
        },
      ],
    });
    // 2 × 2500 = 5000
    expect(computeAPagar(side, eventoBase)).toBe(5000);
  });

  it("soma múltiplas categorias", () => {
    const side = makeSide({
      items: [
        { type: "tradicional", categoria: "adulto", quantidade: 2 },
        { type: "vegana", categoria: "infantil", quantidade: 1 },
      ],
    });
    // 2×2000 + 1×1000 = 5000
    expect(computeAPagar(side, eventoBase)).toBe(5000);
  });

  it("soma produtos (ProductItem com price snapshot)", () => {
    const side = makeSide({
      productItems: [
        { produtoId: "p1", name: "Suco", price: 500, quantity: 3 }, // 1500
        { produtoId: "p2", name: "Bolo", price: 800, quantity: 1 }, // 800
      ],
    });
    expect(computeAPagar(side, eventoBase)).toBe(2300);
  });

  it("inclui extraCharge", () => {
    const side = makeSide({ extraCharge: 300 });
    expect(computeAPagar(side, eventoBase)).toBe(300);
  });

  it("subtrai pagamentos", () => {
    const side = makeSide({
      items: [{ type: "tradicional", categoria: "adulto", quantidade: 1 }],
      payments: [{ method: "dinheiro", amount: 1500 }],
    });
    // 2000 - 1500 = 500
    expect(computeAPagar(side, eventoBase)).toBe(500);
  });

  it("cenário completo: itens + produto + extra - pagamento", () => {
    const side = makeSide({
      items: [
        { type: "tradicional", categoria: "adulto", quantidade: 1 },
        { type: "vegana", categoria: "infantil", quantidade: 1 },
      ],
      productItems: [
        { produtoId: "p1", name: "Suco", price: 600, quantity: 2 }, // 1200
      ],
      extraCharge: 100,
      payments: [{ method: "square", amount: 500 }],
    });
    // 2000 + 1000 + 1200 + 100 - 500 = 3800
    expect(computeAPagar(side, eventoBase)).toBe(3800);
  });

  it("pode retornar negativo quando pagamentos excedem o total (doação)", () => {
    const side = makeSide({
      items: [{ type: "tradicional", categoria: "adulto", quantidade: 1 }],
      payments: [{ method: "dinheiro", amount: 3000 }],
    });
    // 2000 - 3000 = -1000
    expect(computeAPagar(side, eventoBase)).toBe(-1000);
  });
});

// ─── aggregatePaymentsByMethod ─────────────────────────────────────────────

describe("aggregatePaymentsByMethod", () => {
  it("retorna {} para array vazio", () => {
    expect(aggregatePaymentsByMethod([])).toEqual({});
  });

  it("agrega único método", () => {
    expect(
      aggregatePaymentsByMethod([{ method: "dinheiro", amount: 1000 }]),
    ).toEqual({ dinheiro: 1000 });
  });

  it("soma múltiplas entradas do mesmo método", () => {
    expect(
      aggregatePaymentsByMethod([
        { method: "dinheiro", amount: 1000 },
        { method: "dinheiro", amount: 500 },
      ]),
    ).toEqual({ dinheiro: 1500 });
  });

  it("agrega métodos distintos separadamente", () => {
    expect(
      aggregatePaymentsByMethod([
        { method: "dinheiro", amount: 1000 },
        { method: "square", amount: 2000 },
        { method: "etransfer", amount: 500 },
      ]),
    ).toEqual({ dinheiro: 1000, square: 2000, etransfer: 500 });
  });

  it("múltiplos lançamentos de métodos distintos", () => {
    expect(
      aggregatePaymentsByMethod([
        { method: "dinheiro", amount: 500 },
        { method: "square", amount: 300 },
        { method: "dinheiro", amount: 200 },
        { method: "square", amount: 100 },
      ]),
    ).toEqual({ dinheiro: 700, square: 400 });
  });

  it("amount zero incluído na agregação (conservação requer a entrada)", () => {
    expect(
      aggregatePaymentsByMethod([
        { method: "etransfer", amount: 0 },
        { method: "dinheiro", amount: 1000 },
      ]),
    ).toEqual({ etransfer: 0, dinheiro: 1000 });
  });
});

// ─── suggestPaymentSplit ───────────────────────────────────────────────────

describe("suggestPaymentSplit", () => {
  it("target ≤ 0 → nova recebe 0 em todos os métodos", () => {
    const payments = [
      { method: "dinheiro", amount: 1000 },
      { method: "square", amount: 500 },
    ];
    const result = suggestPaymentSplit(payments, 0);
    expect(result).toEqual({ dinheiro: 0, square: 0 });
  });

  it("target negativo também retorna zeros", () => {
    const payments = [{ method: "dinheiro", amount: 1000 }];
    const result = suggestPaymentSplit(payments, -100);
    expect(result).toEqual({ dinheiro: 0 });
  });

  it("amount ≤ target → método vai inteiro para nova", () => {
    const payments = [{ method: "dinheiro", amount: 1000 }];
    const result = suggestPaymentSplit(payments, 1500);
    expect(result).toEqual({ dinheiro: 1000 });
  });

  it("amount exatamente igual ao target → método vai inteiro para nova", () => {
    const payments = [{ method: "dinheiro", amount: 1000 }];
    const result = suggestPaymentSplit(payments, 1000);
    expect(result).toEqual({ dinheiro: 1000 });
  });

  it("amount > target → apenas target vai para nova", () => {
    const payments = [{ method: "dinheiro", amount: 2000 }];
    const result = suggestPaymentSplit(payments, 800);
    expect(result).toEqual({ dinheiro: 800 });
  });

  it("multi-método: preenche em ordem dinheiro→square→etransfer até target", () => {
    const payments = [
      { method: "dinheiro", amount: 500 },
      { method: "square", amount: 500 },
      { method: "etransfer", amount: 500 },
    ];
    // target = 800: dinheiro 500 (remaining=300) + square 300 (remaining=0) + etransfer 0
    const result = suggestPaymentSplit(payments, 800);
    expect(result).toEqual({ dinheiro: 500, square: 300, etransfer: 0 });
  });

  it("multi-método: target maior que soma total → todos vão para nova", () => {
    const payments = [
      { method: "dinheiro", amount: 300 },
      { method: "square", amount: 200 },
    ];
    const result = suggestPaymentSplit(payments, 9999);
    expect(result).toEqual({ dinheiro: 300, square: 200 });
  });

  it("preserva ordem estável (dinheiro antes de outros na ausência de square/etransfer)", () => {
    const payments = [{ method: "dinheiro", amount: 1000 }];
    const result = suggestPaymentSplit(payments, 600);
    expect(Object.keys(result)).toEqual(["dinheiro"]);
  });
});

// ─── isDivisible ──────────────────────────────────────────────────────────

describe("isDivisible", () => {
  function makeReserva(overrides: Partial<Reserva>): Reserva {
    return {
      id: "r1",
      name: "Teste",
      contact: "",
      items: [],
      productItems: [],
      extraCharge: 0,
      payments: [],
      checkedInAt: null,
      aPagar: 0,
      createdAt: "2026-01-01T00:00:00Z",
      createdBy: "uid1",
      updatedAt: "2026-01-01T00:00:00Z",
      pessoaId: "",
      anonimo: false,
      anotacao: "",
      ...overrides,
    };
  }

  it("units ≥ 2 via itens → divisível", () => {
    const r = makeReserva({
      items: [{ type: "tradicional", categoria: "adulto", quantidade: 2 }],
    });
    expect(isDivisible(r)).toBe(true);
  });

  it("units ≥ 2 via produtos → divisível", () => {
    const r = makeReserva({
      productItems: [
        { produtoId: "p1", name: "Suco", price: 500, quantity: 3 },
      ],
    });
    expect(isDivisible(r)).toBe(true);
  });

  it("units ≥ 2 via misto (item + produto) → divisível", () => {
    const r = makeReserva({
      items: [{ type: "simples", categoria: "adulto", quantidade: 1 }],
      productItems: [
        { produtoId: "p1", name: "Suco", price: 500, quantity: 1 },
      ],
    });
    expect(isDivisible(r)).toBe(true);
  });

  it("1 item qty=1 sem extraCharge → indivisível", () => {
    const r = makeReserva({
      items: [{ type: "tradicional", categoria: "adulto", quantidade: 1 }],
    });
    expect(isDivisible(r)).toBe(false);
  });

  it("1 item + extraCharge > 0 → divisível", () => {
    const r = makeReserva({
      items: [{ type: "tradicional", categoria: "adulto", quantidade: 1 }],
      extraCharge: 1,
    });
    expect(isDivisible(r)).toBe(true);
  });

  it("units=0 + extraCharge=1 → indivisível (< 2)", () => {
    const r = makeReserva({ extraCharge: 1 });
    expect(isDivisible(r)).toBe(false);
  });

  it("units=0 + extraCharge ≥ 2 → divisível", () => {
    const r = makeReserva({ extraCharge: 2 });
    expect(isDivisible(r)).toBe(true);
  });

  it("reserva completamente vazia → indivisível", () => {
    expect(isDivisible(makeReserva({}))).toBe(false);
  });

  it("qty=0 em todos os itens → conta como units=0", () => {
    const r = makeReserva({
      items: [
        { type: "tradicional", categoria: "adulto", quantidade: 0 },
        { type: "vegana", categoria: "infantil", quantidade: 0 },
      ],
    });
    expect(isDivisible(r)).toBe(false);
  });
});

describe("rotulosDivisao (lancamento-almoco D8)", () => {
  it("fora do Caixa: Original à esquerda, Nova à direita, textos de hoje", () => {
    const r = rotulosDivisao(false);
    expect(r.ordem).toEqual(["original", "nova"]);
    expect(r.titulo).toEqual({ original: "Original", nova: "Nova" });
    expect(r.anotacao).toEqual({
      original: "Anotação (original)",
      nova: "Anotação (nova)",
    });
    expect(r.ariaNova).toBe("para a nova reserva");
    expect(r.textoPagamentos).toBe(
      "Quanto de cada método vai para a nova reserva (à direita).",
    );
    expect(r.setaPagamento).toBe("→");
    expect(r.avisoSemValor.original).toBe("⚠ Lado esquerdo sem valor efetivo.");
    expect(r.avisoSemValor.nova).toBe("⚠ Lado direito sem valor efetivo.");
  });

  it("pelo Caixa: Agora (nova) primeiro, Depois (original) em seguida", () => {
    const r = rotulosDivisao(true);
    expect(r.ordem).toEqual(["nova", "original"]);
    expect(r.titulo).toEqual({ nova: "Agora", original: "Depois" });
    expect(r.anotacao.nova).toBe("Anotação (agora)");
    expect(r.ariaNova).toBe("para a reserva de agora");
    expect(r.textoPagamentos).toContain("reserva de agora (à esquerda)");
    expect(r.setaPagamento).toBe("←");
    expect(r.avisoSemValor.nova).toBe("⚠ Agora sem valor efetivo.");
    expect(r.avisoSemValor.original).toBe("⚠ Depois sem valor efetivo.");
  });
});
