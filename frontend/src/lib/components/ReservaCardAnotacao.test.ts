// Nome diferente de reservaCard.test.ts: os dois colidiriam por caixa em
// filesystems case-insensitive (TS1261) — mesma lição do ReservaCardCarimbo.test.ts.
import { describe, it, expect } from "vitest";
import { render } from "@testing-library/svelte";
import ReservaCard from "./ReservaCard.svelte";
import type { Reserva } from "$lib/types";

function makeReserva(anotacao: string): Reserva {
  return {
    id: "r1",
    name: "Ana",
    contact: "",
    items: [],
    productItems: [],
    payments: [],
    aPagar: 0,
    updatedAt: "2026-11-27T03:30:00Z",
    anotacao,
  } as unknown as Reserva;
}

describe("ReservaCard — anotação (D8)", () => {
  it("mostra o texto inteiro, com as quebras de linha", () => {
    const { container } = render(ReservaCard, {
      reserva: makeReserva("chega às 13h\npaga o da mãe também"),
    });
    const el = container.querySelector(".anotacao");
    expect(el).not.toBeNull();
    expect(el!.textContent).toBe("chega às 13h\npaga o da mãe também");
  });

  it("anotação vazia → não renderiza .anotacao", () => {
    const { container } = render(ReservaCard, { reserva: makeReserva("") });
    expect(container.querySelector(".anotacao")).toBeNull();
  });

  it("HTML aparece literal: texto puro, sem elemento <b>", () => {
    const { container } = render(ReservaCard, {
      reserva: makeReserva("<b>x</b>"),
    });
    const el = container.querySelector(".anotacao")!;
    expect(el.textContent).toBe("<b>x</b>");
    expect(el.querySelector("b")).toBeNull();
  });
});
