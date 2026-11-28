import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/svelte";
import VagasRestantes from "$lib/components/VagasRestantes.svelte";

const base = {
  meatRemaining: 42,
  veganRemaining: 8,
  meatCapacity: 90,
  veganCapacity: 10,
};

function chip(rotulo: string): HTMLElement {
  return screen.getByText(rotulo).closest(".chip") as HTMLElement;
}

describe("VagasRestantes", () => {
  it("normal: 'Carne 42 / 90 vagas', sem etiqueta", () => {
    render(VagasRestantes, base);
    const c = chip("Carne");
    expect(c.textContent?.replace(/\s+/g, " ").trim()).toBe(
      "Carne 42 / 90 vagas",
    );
    expect(c.classList.contains("chip--acabando")).toBe(false);
    expect(c.classList.contains("chip--esgotada")).toBe(false);
    expect(screen.queryByText("acabando")).toBeNull();
    expect(screen.queryByText("esgotada")).toBeNull();
  });

  it("valor fracionário com ponto canadense (87.5, não 87,5)", () => {
    render(VagasRestantes, { ...base, meatRemaining: 87.5 });
    expect(screen.getByText("87.5")).toBeTruthy();
  });

  it("acabando: 9 de 90 (10% inclusive) ganha a classe e a etiqueta", () => {
    render(VagasRestantes, { ...base, meatRemaining: 9 });
    const c = chip("Carne");
    expect(c.classList.contains("chip--acabando")).toBe(true);
    expect(c.textContent).toContain("acabando");
    expect(c.textContent?.replace(/\s+/g, " ")).toContain("9 / 90 vagas");
  });

  it("10 de 90 ainda é normal", () => {
    render(VagasRestantes, { ...base, meatRemaining: 10 });
    expect(chip("Carne").classList.contains("chip--acabando")).toBe(false);
  });

  it("esgotada: 0 de 10 na vegana", () => {
    render(VagasRestantes, { ...base, veganRemaining: 0 });
    const c = chip("Vegana");
    expect(c.classList.contains("chip--esgotada")).toBe(true);
    expect(c.textContent).toContain("esgotada");
    expect(screen.getAllByText("esgotada")).toHaveLength(1);
  });

  it("negativo mostra o valor real com U+2212 e fica esgotada", () => {
    render(VagasRestantes, { ...base, meatRemaining: -3 });
    expect(screen.getByText("−3")).toBeTruthy();
    expect(chip("Carne").classList.contains("chip--esgotada")).toBe(true);
  });

  it("capacidade 1 → '1 / 1 vaga' (singular)", () => {
    render(VagasRestantes, {
      ...base,
      veganRemaining: 1,
      veganCapacity: 1,
    });
    expect(chip("Vegana").textContent?.replace(/\s+/g, " ")).toContain(
      "1 / 1 vaga",
    );
    expect(chip("Vegana").textContent).not.toContain("vagas");
  });

  it(".valor envolve só o restante (o e2e G2-1 o lê)", () => {
    render(VagasRestantes, base);
    expect(chip("Carne").querySelector(".valor")!.textContent).toBe("42");
  });

  it("ambas esgotadas mostram duas etiquetas", () => {
    render(VagasRestantes, { ...base, meatRemaining: 0, veganRemaining: -1 });
    expect(screen.getAllByText("esgotada")).toHaveLength(2);
  });
});
