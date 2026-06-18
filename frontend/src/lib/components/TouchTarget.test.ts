import { describe, it, expect } from "vitest";
import { render } from "@testing-library/svelte";
import type { Snippet } from "svelte";
import TouchTarget from "./TouchTarget.svelte";

describe("TouchTarget", () => {
  it("applies min-width and min-height of 44px by default", () => {
    const { container } = render(TouchTarget, {
      props: { children: (() => {}) as unknown as Snippet },
    });
    const el = container.querySelector(".touch-target") as HTMLElement | null;
    expect(el?.style.minWidth).toBe("44px");
    expect(el?.style.minHeight).toBe("44px");
  });

  it("applies min-width and min-height of 48px when specified", () => {
    const { container } = render(TouchTarget, {
      props: { minSize: 48, children: (() => {}) as unknown as Snippet },
    });
    const el = container.querySelector(".touch-target") as HTMLElement | null;
    expect(el?.style.minWidth).toBe("48px");
    expect(el?.style.minHeight).toBe("48px");
  });

  it("renders touch-target element", () => {
    const { container } = render(TouchTarget, {
      props: { children: (() => {}) as unknown as Snippet },
    });
    expect(container.querySelector(".touch-target")).toBeTruthy();
  });
});
