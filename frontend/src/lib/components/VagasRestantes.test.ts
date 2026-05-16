import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/svelte";
import VagasRestantes from "$lib/components/VagasRestantes.svelte";

describe("VagasRestantes", () => {
  it("renderiza número inteiro sem decimal", () => {
    render(VagasRestantes, { meatRemaining: 42, veganRemaining: 8 });
    expect(screen.getByText("42")).toBeTruthy();
    expect(screen.getByText("8")).toBeTruthy();
  });

  it("renderiza valor fracionário com ponto canadense (87.5, não 87,5)", () => {
    render(VagasRestantes, { meatRemaining: 87.5, veganRemaining: 5 });
    expect(screen.getByText("87.5")).toBeTruthy();
  });

  it("exibe rótulos pt-BR Carne e Vegana", () => {
    render(VagasRestantes, { meatRemaining: 10, veganRemaining: 2 });
    expect(screen.getByText("Carne")).toBeTruthy();
    expect(screen.getByText("Vegana")).toBeTruthy();
  });

  it("mostra tag esgotada quando meatRemaining = 0", () => {
    render(VagasRestantes, { meatRemaining: 0, veganRemaining: 5 });
    // valor "0" aparece
    expect(screen.getByText("0")).toBeTruthy();
    // tag esgotada aparece (pode haver mais de uma se ambas zeradas, aqui só carne)
    const tags = screen.getAllByText("esgotada");
    expect(tags.length).toBe(1);
  });

  it("mostra tag esgotada quando veganRemaining = 0", () => {
    render(VagasRestantes, { meatRemaining: 10, veganRemaining: 0 });
    const tags = screen.getAllByText("esgotada");
    expect(tags.length).toBe(1);
  });

  it("exibe valor negativo real quando meatRemaining = -3 (overbooking via force)", () => {
    render(VagasRestantes, { meatRemaining: -3, veganRemaining: 5 });
    expect(screen.getByText("-3")).toBeTruthy();
    const tags = screen.getAllByText("esgotada");
    expect(tags.length).toBe(1);
  });

  it("ambas esgotadas mostram dois chips com tag esgotada", () => {
    render(VagasRestantes, { meatRemaining: 0, veganRemaining: -1 });
    const tags = screen.getAllByText("esgotada");
    expect(tags.length).toBe(2);
  });
});
