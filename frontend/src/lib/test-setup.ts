/**
 * Vitest global setup — runs before each test file's imports.
 *
 * jsdom doesn't implement window.matchMedia; m3-svelte's Slider component
 * creates a MediaQuery instance at module-init time (via svelte/reactivity),
 * which calls window.matchMedia and throws before any test can run.
 */
import { vi } from "vitest";

Object.defineProperty(window, "matchMedia", {
  writable: true,
  value: vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: vi.fn(),
    removeListener: vi.fn(),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    dispatchEvent: vi.fn(),
  })),
});
