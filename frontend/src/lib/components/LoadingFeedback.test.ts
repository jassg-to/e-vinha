import { describe, it, expect } from "vitest";
import { render } from "@testing-library/svelte";
import LoadingFeedback from "./LoadingFeedback.svelte";

describe("LoadingFeedback", () => {
  it("has aria-busy=true", () => {
    const { container } = render(LoadingFeedback, { props: {} });
    const el = container.querySelector(".loading-feedback");
    expect(el?.getAttribute("aria-busy")).toBe("true");
  });

  it("has aria-live=polite", () => {
    const { container } = render(LoadingFeedback, { props: {} });
    const el = container.querySelector(".loading-feedback");
    expect(el?.getAttribute("aria-live")).toBe("polite");
  });

  it("shows label text when provided", () => {
    const { getByText } = render(LoadingFeedback, {
      props: { label: "Carregando reservas…" },
    });
    expect(getByText("Carregando reservas…")).toBeTruthy();
  });

  it("omits label element when not provided", () => {
    const { queryByText } = render(LoadingFeedback, { props: {} });
    expect(queryByText("Carregando reservas…")).toBeNull();
  });

  it("renders skeleton variant", () => {
    const { container } = render(LoadingFeedback, {
      props: { variant: "skeleton", size: 20 },
    });
    expect(container.querySelector(".skeleton-bar")).toBeTruthy();
  });
});
