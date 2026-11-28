// Fica neste arquivo, e não em ReservaCard.test.ts (como o Architect.md previa),
// porque reservaCard.test.ts já existe e os dois nomes colidem por caixa em
// filesystems case-insensitive (TS1261 no svelte-check). Divergência de spec.
import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/svelte";
import ReservaCard from "./ReservaCard.svelte";
import type { Reserva } from "$lib/types";

function makeReserva(updatedAt: string): Reserva {
  return {
    id: "r1",
    name: "Ana",
    contact: "",
    items: [],
    productItems: [],
    payments: [],
    aPagar: 0,
    updatedAt,
  } as unknown as Reserva;
}

describe("ReservaCard — carimbo de atualização", () => {
  it("sem a prop não mostra 'Atualizada'", () => {
    render(ReservaCard, { reserva: makeReserva("2026-11-27T03:30:00Z") });
    expect(screen.queryByText(/Atualizada/)).toBeNull();
  });

  it("com a prop e data válida mostra 'Atualizada dd/MM HH:mm'", () => {
    render(ReservaCard, {
      reserva: makeReserva("2026-11-27T03:30:00Z"),
      mostrarAtualizacao: true,
    });
    expect(screen.getByText("Atualizada 26/11 22:30")).toBeTruthy();
  });

  it("com data inválida não mostra linha nem 'Invalid'", () => {
    const { container } = render(ReservaCard, {
      reserva: makeReserva("lixo"),
      mostrarAtualizacao: true,
    });
    expect(screen.queryByText(/Atualizada/)).toBeNull();
    expect(container.textContent).not.toContain("Invalid");
  });

  it("com o zero do Go não mostra linha (a reserva vai ao fim da ordenação)", () => {
    render(ReservaCard, {
      reserva: makeReserva("0001-01-01T00:00:00Z"),
      mostrarAtualizacao: true,
    });
    expect(screen.queryByText(/Atualizada/)).toBeNull();
  });
});
