import { describe, it, expect } from "vitest";
import { render, screen, fireEvent } from "@testing-library/svelte";

import ReservaItemsEditor from "./ReservaItemsEditor.svelte";
import type { PrecosEvento } from "$lib/reservaItens";

const PRECOS: PrecosEvento = {
  precoAdulto: 2500,
  precoInfantil: 1250,
  precoPote: 1500,
  precoTakeoutCompleto: 2200,
};

const baseProps = {
  items: [],
  productItems: [],
  extraCharge: 0,
  produtos: [],
  evento: PRECOS,
};

// ─── Grade de pratos: matriz tipo × categoria substitui os drop-downs ──────

describe("ReservaItemsEditor — grade de pratos", () => {
  it("renderiza as 12 células na ordem tradicional, simples, vegana × adulto, infantil, pote, completo (G2-6)", () => {
    render(ReservaItemsEditor, { props: { ...baseProps } });

    const celulas = screen
      .getAllByRole("button")
      .map((b) => b.getAttribute("aria-label"))
      .filter((l): l is string => l?.startsWith("Adicionar ") ?? false);

    expect(celulas).toEqual([
      "Adicionar Tradicional Adulto",
      "Adicionar Tradicional Infantil",
      "Adicionar Tradicional Pote",
      "Adicionar Tradicional Completo",
      "Adicionar Simples Adulto",
      "Adicionar Simples Infantil",
      "Adicionar Simples Pote",
      "Adicionar Simples Completo",
      "Adicionar Vegana Adulto",
      "Adicionar Vegana Infantil",
      "Adicionar Vegana Pote",
      "Adicionar Vegana Completo",
    ]);
  });

  it("toque na célula incrementa a quantidade e cria a linha no resumo", async () => {
    render(ReservaItemsEditor, { props: { ...baseProps } });

    const celula = screen.getByLabelText("Adicionar Simples Adulto");
    await fireEvent.click(celula);
    await fireEvent.click(celula);

    expect(celula.textContent?.trim()).toBe("2");
    expect(screen.getByText(/Simples · Adulto/)).toBeTruthy();
  });

  it("célula takeout marca a linha do resumo com a tag takeout", async () => {
    render(ReservaItemsEditor, { props: { ...baseProps } });

    await fireEvent.click(screen.getByLabelText("Adicionar Vegana Pote"));

    expect(screen.getByText("takeout")).toBeTruthy();
  });

  it("decrementar até zero remove a linha do resumo", async () => {
    render(ReservaItemsEditor, { props: { ...baseProps } });

    await fireEvent.click(
      screen.getByLabelText("Adicionar Tradicional Adulto"),
    );
    // Dois alvos de decremento (célula da grade + stepper do resumo) — mesmo efeito
    const menos = screen.getAllByLabelText("Remover um Tradicional Adulto");
    await fireEvent.click(menos[0]);

    expect(screen.queryByText(/Tradicional · Adulto/)).toBeNull();
    expect(screen.getByText(/Nenhum item ainda/)).toBeTruthy();
  });
});

// ─── Resumo unificado: total e observações ──────────────────────────────────

describe("ReservaItemsEditor — resumo", () => {
  it("soma pratos por categoria no Total dos itens quando evento tem preços", async () => {
    render(ReservaItemsEditor, { props: { ...baseProps } });

    await fireEvent.click(screen.getByLabelText("Adicionar Simples Adulto")); // 2500
    await fireEvent.click(screen.getByLabelText("Adicionar Vegana Pote")); // 1500

    expect(screen.getByText("Total dos itens")).toBeTruthy();
    expect(screen.getByText("$40.00")).toBeTruthy();
  });

  it("sem evento, não exibe total nem preços", async () => {
    render(ReservaItemsEditor, { props: { ...baseProps, evento: null } });

    await fireEvent.click(screen.getByLabelText("Adicionar Simples Adulto"));

    expect(screen.queryByText("Total dos itens")).toBeNull();
  });

  it("botão Obs. abre o campo e grava nas notes do item", async () => {
    render(ReservaItemsEditor, { props: { ...baseProps } });

    await fireEvent.click(screen.getByLabelText("Adicionar Simples Adulto"));
    await fireEvent.click(screen.getByText("Obs."));

    const input = screen.getByPlaceholderText(/Observações/);
    await fireEvent.input(input, { target: { value: "sem couve" } });

    expect(screen.getByText("Obs. ✓")).toBeTruthy();
  });

  it("item que chega com notes preexistentes nasce com o campo aberto", () => {
    render(ReservaItemsEditor, {
      props: {
        ...baseProps,
        items: [
          {
            type: "simples" as const,
            categoria: "adulto" as const,
            quantidade: 1,
            notes: "sem couve",
          },
        ],
      },
    });

    const input = screen.getByPlaceholderText(/Observações/);
    expect((input as HTMLInputElement).value).toBe("sem couve");
  });
});
