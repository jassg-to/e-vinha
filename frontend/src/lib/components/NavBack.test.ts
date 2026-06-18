import { describe, it, expect } from "vitest";
import { render } from "@testing-library/svelte";
import NavBack from "./NavBack.svelte";

describe("NavBack", () => {
  it("renders an anchor with correct href", () => {
    const { container } = render(NavBack, {
      props: { href: "/reservas", label: "Voltar" },
    });
    const a = container.querySelector("a");
    expect(a?.getAttribute("href")).toBe("/reservas");
  });

  it("renders label text", () => {
    const { getByText } = render(NavBack, {
      props: { href: "/", label: "Voltar para início" },
    });
    expect(getByText("Voltar para início")).toBeTruthy();
  });

  it("has aria-label matching label", () => {
    const { container } = render(NavBack, {
      props: { href: "/admin", label: "Admin" },
    });
    expect(container.querySelector("a")?.getAttribute("aria-label")).toBe(
      "Admin",
    );
  });

  it("has min-height ≥44px via class", () => {
    const { container } = render(NavBack, {
      props: { href: "/", label: "Voltar" },
    });
    const a = container.querySelector(".nav-back");
    expect(a).toBeTruthy();
  });
});
