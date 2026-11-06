import { describe, expect, it } from "vitest";
import {
  LIMITE_RECOMENDADO_POR_SLOT,
  contarOcupacaoSlot,
  edicaoEntraNoSlot,
} from "./ocupacaoSlot";

type Item = Parameters<typeof contarOcupacaoSlot>[0][number];

const D = "2026-06-24";
function ag(id: string, over: Partial<Item> = {}): Item {
  return { id, date: D, slot: "18:10", status: "agendado", ...over } as Item;
}

describe("contarOcupacaoSlot", () => {
  it("lista vazia → 0", () => {
    expect(contarOcupacaoSlot([], D, "18:10", null)).toBe(0);
  });
  it("2 no slot → 2", () => {
    expect(contarOcupacaoSlot([ag("a"), ag("b")], D, "18:10", null)).toBe(2);
  });
  it("cancelado não conta", () => {
    const l = [ag("a"), ag("b"), ag("c", { status: "cancelado" })];
    expect(contarOcupacaoSlot(l, D, "18:10", null)).toBe(2);
  });
  it("remarcado/realizado/no-show contam", () => {
    const l = [
      ag("a", { status: "remarcado" }),
      ag("b", { status: "realizado" }),
      ag("c", { status: "no-show" }),
    ];
    expect(contarOcupacaoSlot(l, D, "18:10", null)).toBe(3);
  });
  it("slot diferente não conta", () => {
    expect(
      contarOcupacaoSlot([ag("a", { slot: "19:30" })], D, "18:10", null),
    ).toBe(0);
  });
  it("date diferente não conta", () => {
    expect(
      contarOcupacaoSlot([ag("a", { date: "2026-07-01" })], D, "18:10", null),
    ).toBe(0);
  });
  it("excludeId exclui o próprio", () => {
    expect(contarOcupacaoSlot([ag("a"), ag("b")], D, "18:10", "a")).toBe(1);
  });
  it("slot vazio → 0 mesmo com walk-ins no dia", () => {
    const l = [ag("a", { slot: "" }), ag("b", { slot: "" })];
    expect(contarOcupacaoSlot(l, D, "", null)).toBe(0);
  });
});

describe("edicaoEntraNoSlot", () => {
  const base = { date: D, slot: "18:10", status: "agendado" };
  it("só notas (nada muda) → false", () => {
    expect(edicaoEntraNoSlot(base, { ...base })).toBe(false);
  });
  it("mudou date → true", () => {
    expect(edicaoEntraNoSlot(base, { ...base, date: "2026-07-01" })).toBe(true);
  });
  it("mudou slot → true", () => {
    expect(edicaoEntraNoSlot(base, { ...base, slot: "19:30" })).toBe(true);
  });
  it("cancelado → agendado no mesmo slot → true", () => {
    expect(
      edicaoEntraNoSlot({ ...base, status: "cancelado" }, { ...base }),
    ).toBe(true);
  });
  it("resultante cancelado → false", () => {
    expect(edicaoEntraNoSlot(base, { ...base, status: "cancelado" })).toBe(
      false,
    );
  });
  it("resultante slot vazio → false", () => {
    expect(edicaoEntraNoSlot(base, { ...base, slot: "" })).toBe(false);
  });
  it("walk-in (slot vazio) → slot 18:10 → true", () => {
    expect(edicaoEntraNoSlot({ ...base, slot: "" }, { ...base })).toBe(true);
  });
  it("agendado → confirmado no mesmo slot → false", () => {
    expect(edicaoEntraNoSlot(base, { ...base, status: "confirmado" })).toBe(
      false,
    );
  });
});

describe("LIMITE_RECOMENDADO_POR_SLOT", () => {
  it("é 2", () => {
    expect(LIMITE_RECOMENDADO_POR_SLOT).toBe(2);
  });
});
