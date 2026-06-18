import { describe, it, expect } from "vitest";
import { render } from "@testing-library/svelte";
import EmptyState from "./EmptyState.svelte";

describe("EmptyState", () => {
  it("renders icon and title", () => {
    const { getByText, getByRole } = render(EmptyState, {
      props: { icon: "inbox", title: "Nenhum item" },
    });
    expect(getByText("Nenhum item")).toBeTruthy();
    expect(getByRole("status")).toBeTruthy();
  });

  it("renders description when provided", () => {
    const { getByText } = render(EmptyState, {
      props: { icon: "inbox", title: "Vazio", description: "Tente novamente" },
    });
    expect(getByText("Tente novamente")).toBeTruthy();
  });

  it("omits description when not provided", () => {
    const { queryByText } = render(EmptyState, {
      props: { icon: "inbox", title: "Vazio" },
    });
    expect(queryByText("Tente novamente")).toBeNull();
  });

  it("aria-label matches title", () => {
    const { getByRole } = render(EmptyState, {
      props: { icon: "inbox", title: "Sem reservas" },
    });
    expect(getByRole("status").getAttribute("aria-label")).toBe("Sem reservas");
  });
});
