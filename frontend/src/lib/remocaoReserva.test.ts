import { describe, it, expect } from "vitest";
import { avisosRemocao } from "./remocaoReserva";

describe("avisosRemocao", () => {
  it("sem check-in nem pagamento: sem avisos", () => {
    expect(avisosRemocao({ checkedInAt: null, payments: [] })).toEqual([]);
  });
  it("só check-in", () => {
    expect(
      avisosRemocao({ checkedInAt: "2026-12-04T12:00:00Z", payments: [] }),
    ).toEqual([
      "Esta reserva já tem check-in: a pessoa pode já estar no salão.",
    ]);
  });
  it("só pagamentos, com o total formatado", () => {
    const a = avisosRemocao({
      checkedInAt: null,
      payments: [
        { method: "dinheiro", amount: 1000 },
        { method: "square", amount: 550 },
      ],
    });
    expect(a).toHaveLength(1);
    expect(a[0]).toContain("$15.50");
    expect(a[0]).toContain("Relatório financeiro");
  });
  it("os dois, check-in primeiro", () => {
    const a = avisosRemocao({
      checkedInAt: "2026-12-04T12:00:00Z",
      payments: [{ method: "dinheiro", amount: 100 }],
    });
    expect(a).toHaveLength(2);
    expect(a[0]).toMatch(/check-in/);
    expect(a[1]).toMatch(/\$1\.00/);
  });
});
