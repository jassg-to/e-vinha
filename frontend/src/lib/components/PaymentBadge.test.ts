import { describe, it, expect } from "vitest";
import { render } from "@testing-library/svelte";
import PaymentBadge from "./PaymentBadge.svelte";

describe("PaymentBadge", () => {
  it("shows 'Pago' when pago=true", () => {
    const { getByText } = render(PaymentBadge, { props: { pago: true } });
    expect(getByText("Pago")).toBeTruthy();
  });

  it("shows parcial state with saldo and total", () => {
    const { getByText } = render(PaymentBadge, {
      props: { pago: false, parcial: true, saldo: 1000, total: 2500 },
    });
    expect(getByText(/Parcial/)).toBeTruthy();
    expect(getByText(/\$10\.00/)).toBeTruthy();
    expect(getByText(/\$25\.00/)).toBeTruthy();
  });

  it("shows 'A pagar' with total when not paid", () => {
    const { getByText } = render(PaymentBadge, {
      props: { pago: false, total: 2500 },
    });
    expect(getByText(/A pagar: \$25\.00/)).toBeTruthy();
  });

  it("shows 'Não pago' fallback without total", () => {
    const { getByText } = render(PaymentBadge, { props: { pago: false } });
    expect(getByText("Não pago")).toBeTruthy();
  });

  it("three states are visually distinct via StatusBadge classes", () => {
    const { container: c1 } = render(PaymentBadge, { props: { pago: true } });
    const { container: c2 } = render(PaymentBadge, {
      props: { pago: false, parcial: true, saldo: 500, total: 1000 },
    });
    const { container: c3 } = render(PaymentBadge, {
      props: { pago: false, total: 1000 },
    });
    expect(c1.querySelector(".status-sucesso")).toBeTruthy();
    expect(c2.querySelector(".status-alerta")).toBeTruthy();
    expect(c3.querySelector(".status-neutro")).toBeTruthy();
  });
});
