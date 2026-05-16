import { writable } from "svelte/store";
import { browser } from "$app/environment";

export type Theme = "light" | "dark";

const STORAGE_KEY = "evinha:theme";

function readInitial(): Theme {
  if (!browser) return "light";
  const fromDom = document.documentElement.dataset.theme;
  if (fromDom === "light" || fromDom === "dark") return fromDom;
  return "light";
}

const { subscribe, set } = writable<Theme>(readInitial());

function apply(theme: Theme): void {
  if (!browser) return;
  document.documentElement.dataset.theme = theme;
  try {
    localStorage.setItem(STORAGE_KEY, theme);
  } catch {
    // ignore quota / disabled storage
  }
}

export function setTheme(theme: Theme): void {
  apply(theme);
  set(theme);
}

export function toggle(): void {
  const next: Theme =
    browser && document.documentElement.dataset.theme === "dark"
      ? "light"
      : "dark";
  setTheme(next);
}

export const themeStore = { subscribe, toggle, setTheme };
