import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/svelte";
import OverrideConfirm from "./OverrideConfirm.svelte";

describe("OverrideConfirm", () => {
  it("defaults: texto de sempre", () => {
    render(OverrideConfirm, {
      props: { motivo: "capacidade de carne insuficiente" },
    });
    expect(screen.getByText("Confirmar forçar?")).toBeTruthy();
    expect(
      screen.getByText("Deseja forçar a operação mesmo assim?"),
    ).toBeTruthy();
    expect(
      screen.getByRole("button", { name: "Forçar mesmo assim" }),
    ).toBeTruthy();
  });

  it("textos do Caixa: título e botão próprios, pergunta vazia oculta o <p>", () => {
    const { container } = render(OverrideConfirm, {
      props: {
        motivo: "Sem vaga de walk-in: vegana.",
        titulo: "Confirmar mesmo assim?",
        pergunta: "",
        rotuloConfirmar: "Confirmar e salvar",
      },
    });
    expect(screen.getByText("Confirmar mesmo assim?")).toBeTruthy();
    expect(
      screen.getByRole("button", { name: "Confirmar e salvar" }),
    ).toBeTruthy();
    expect(container.querySelector(".confirm-pergunta")).toBeNull();
    expect(screen.getByText("Sem vaga de walk-in: vegana.")).toBeTruthy();
  });
});
