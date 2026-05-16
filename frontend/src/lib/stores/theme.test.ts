import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { get } from "svelte/store";

vi.mock("$app/environment", () => ({ browser: true }));

const STORAGE_KEY = "evinha:theme";

describe("theme store", () => {
  beforeEach(() => {
    document.documentElement.dataset.theme = "light";
    localStorage.clear();
    vi.resetModules();
  });

  afterEach(() => {
    delete document.documentElement.dataset.theme;
    localStorage.clear();
  });

  it("initial value reads from documentElement.dataset.theme", async () => {
    document.documentElement.dataset.theme = "dark";
    const { themeStore } = await import("./theme");
    expect(get(themeStore)).toBe("dark");
  });

  it("toggle() flips light→dark and persists to localStorage + DOM", async () => {
    document.documentElement.dataset.theme = "light";
    const { themeStore } = await import("./theme");

    themeStore.toggle();

    expect(get(themeStore)).toBe("dark");
    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(localStorage.getItem(STORAGE_KEY)).toBe("dark");
  });

  it("toggle() flips dark→light", async () => {
    document.documentElement.dataset.theme = "dark";
    const { themeStore } = await import("./theme");

    themeStore.toggle();

    expect(get(themeStore)).toBe("light");
    expect(document.documentElement.dataset.theme).toBe("light");
    expect(localStorage.getItem(STORAGE_KEY)).toBe("light");
  });

  it("setTheme() accepts light", async () => {
    document.documentElement.dataset.theme = "dark";
    const { themeStore } = await import("./theme");
    themeStore.setTheme("light");

    expect(get(themeStore)).toBe("light");
    expect(document.documentElement.dataset.theme).toBe("light");
    expect(localStorage.getItem(STORAGE_KEY)).toBe("light");
  });

  it("setTheme() accepts dark", async () => {
    document.documentElement.dataset.theme = "light";
    const { themeStore } = await import("./theme");
    themeStore.setTheme("dark");

    expect(get(themeStore)).toBe("dark");
    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(localStorage.getItem(STORAGE_KEY)).toBe("dark");
  });
});
