import { describe, it, expect } from "vitest";
import { render } from "@testing-library/svelte";
import StatusBadge from "./StatusBadge.svelte";

const STATUSES = ["sucesso", "alerta", "erro", "neutro", "info"] as const;

describe("StatusBadge", () => {
  it("renders label text", () => {
    const { getByText } = render(StatusBadge, {
      props: { status: "sucesso", label: "Pago" },
    });
    expect(getByText("Pago")).toBeTruthy();
  });

  it.each(STATUSES)("applies status-%s class", (status) => {
    const { container } = render(StatusBadge, {
      props: { status, label: "Teste" },
    });
    expect(container.querySelector(`.status-${status}`)).toBeTruthy();
  });

  it("renders icon when provided", () => {
    const { getByText } = render(StatusBadge, {
      props: { status: "sucesso", label: "OK", icon: "check_circle" },
    });
    expect(getByText("check_circle")).toBeTruthy();
  });

  it("omits icon element when not provided", () => {
    const { container } = render(StatusBadge, {
      props: { status: "neutro", label: "Pendente" },
    });
    expect(container.querySelector(".badge-icon")).toBeNull();
  });
});
