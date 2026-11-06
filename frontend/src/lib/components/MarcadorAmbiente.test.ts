import { render } from "@testing-library/svelte";
import { describe, expect, it } from "vitest";
import { resolverAmbiente } from "$lib/ambiente";
import MarcadorAmbiente from "./MarcadorAmbiente.svelte";

describe("MarcadorAmbiente", () => {
  it("prod não renderiza nada", () => {
    const { container } = render(MarcadorAmbiente, {
      ambiente: resolverAmbiente("prod"),
    });
    expect(container.querySelector(".marcador-ambiente")).toBeNull();
  });

  it.each([
    ["test", "Ambiente de teste"],
    ["local", "Ambiente local"],
    ["xyz", "Ambiente não identificado"],
  ])("%s mostra o rótulo", (raw, rotulo) => {
    const amb = resolverAmbiente(raw);
    const { container } = render(MarcadorAmbiente, { ambiente: amb });
    const el = container.querySelector(".marcador-ambiente");
    expect(el).not.toBeNull();
    expect(el?.textContent?.trim()).toBe(rotulo);
    expect(el?.getAttribute("role")).toBe("note");
    expect(el?.getAttribute("data-ambiente")).toBe(amb.id);
  });
});
