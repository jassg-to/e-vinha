import { describe, it, expect } from "vitest";
import { deriveReservaCardData, formatTotalLabel } from "./reservaCard";
import type { Reserva } from "$lib/types";

function makeReserva(overrides: Partial<Reserva> = {}): Reserva {
  return {
    id: "r1",
    name: "João Silva",
    contact: "",
    items: [{ type: "tradicional", categoria: "adulto", quantidade: 2 }],
    productItems: [
      { produtoId: "p1", name: "Produto", price: 2500, quantity: 1 },
    ],
    extraCharge: 0,
    payments: [],
    checkedInAt: null,
    aPagar: 2500,
    createdAt: "2026-01-01T00:00:00Z",
    createdBy: "uid1",
    updatedAt: "2026-01-01T00:00:00Z",
    pessoaId: "",
    anonimo: false,
    anotacao: "",
    ...overrides,
  };
}

describe("deriveReservaCardData — anônimo (lancamento-almoco D1)", () => {
  it("mostra o rótulo fixo no lugar do nome vazio", () => {
    const d = deriveReservaCardData(makeReserva({ name: "", anonimo: true }));
    expect(d.nome).toBe("Walk-in anônimo");
  });
  it("reserva nomeada mantém o nome", () => {
    expect(deriveReservaCardData(makeReserva()).nome).toBe("João Silva");
  });
});

describe("deriveReservaCardData", () => {
  it("calcula totalCents via productItems + extraCharge", () => {
    const data = deriveReservaCardData(makeReserva());
    expect(data.totalCents).toBe(2500);
  });

  it("pago=false quando aPagar > 0", () => {
    const data = deriveReservaCardData(makeReserva({ aPagar: 1000 }));
    expect(data.pago).toBe(false);
  });

  it("pago=true quando aPagar === 0", () => {
    const data = deriveReservaCardData(makeReserva({ aPagar: 0 }));
    expect(data.pago).toBe(true);
  });

  it("parcial=true quando há pagamento mas ainda deve", () => {
    const data = deriveReservaCardData(
      makeReserva({
        payments: [{ method: "dinheiro", amount: 1000 }],
        aPagar: 1500,
      }),
    );
    expect(data.parcial).toBe(true);
  });

  it("checkedIn=true quando checkedInAt preenchido", () => {
    const data = deriveReservaCardData(
      makeReserva({ checkedInAt: "2026-01-01T12:00:00Z" }),
    );
    expect(data.checkedIn).toBe(true);
  });

  it("conta quantidade de ReservaItem", () => {
    const data = deriveReservaCardData(makeReserva());
    expect(data.totalItens).toBe(3); // 2 items + 1 productItem
  });

  it("labelResumo singular para 1 item", () => {
    const data = deriveReservaCardData(
      makeReserva({
        items: [{ type: "simples", categoria: "adulto", quantidade: 1 }],
        productItems: [],
      }),
    );
    expect(data.labelResumo).toBe("1 item");
  });

  it("labelResumo plural para múltiplos itens", () => {
    const data = deriveReservaCardData(makeReserva());
    expect(data.labelResumo).toBe("3 itens");
  });
});

describe("formatTotalLabel", () => {
  it("formata total em CAD", () => {
    const data = deriveReservaCardData(makeReserva());
    expect(formatTotalLabel(data)).toBe("$25.00");
  });
});
