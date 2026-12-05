import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/svelte";

vi.mock("$lib/api", () => ({
  api: {
    createCompra: vi.fn().mockResolvedValue({}),
    updateCompra: vi.fn().mockResolvedValue({}),
    deleteCompra: vi.fn().mockResolvedValue({}),
  },
}));
vi.mock("$lib/stores/snackbar", () => ({
  snackbarStore: {
    show: vi.fn(),
    subscribe: vi.fn(() => () => {}),
    dismiss: vi.fn(),
    clear: vi.fn(),
  },
}));

import { api } from "$lib/api";
import { snackbarStore } from "$lib/stores/snackbar";
import Panel from "./ComprasEmergenciaPanel.svelte";
import Harness from "./ComprasEmergenciaPanelHarness.svelte";
import type { Compra } from "$lib/types";

const compra = (id: string, descricao: string, valor: number): Compra => ({
  id,
  descricao,
  valor,
  createdAt: "2026-12-04T10:00:00Z",
  createdBy: "p",
  updatedAt: "2026-12-04T10:00:00Z",
});

beforeEach(() => vi.clearAllMocks());

describe("ComprasEmergenciaPanel", () => {
  it("lista as compras e mostra o total", () => {
    render(Panel, {
      props: {
        eventoId: "e1",
        compras: [compra("a", "Farinha", 1200), compra("b", "Ovos", 800)],
      },
    });
    expect(screen.getByText("Farinha")).toBeTruthy();
    expect(screen.getByText("$12.00")).toBeTruthy();
    expect(screen.getByText("$20.00")).toBeTruthy(); // total
  });

  it("registra: valida antes da API e manda centavos", async () => {
    render(Panel, { props: { eventoId: "e1", compras: [] } });
    await fireEvent.click(
      screen.getByRole("button", { name: "Registrar compra" }),
    );
    expect(api.createCompra).not.toHaveBeenCalled();
    expect(snackbarStore.show).toHaveBeenCalledWith(
      expect.objectContaining({
        text: "Informe o que foi comprado.",
        severity: "error",
      }),
    );
    await fireEvent.input(screen.getByLabelText("Descrição"), {
      target: { value: " Farinha " },
    });
    await fireEvent.input(screen.getByLabelText(/Valor \(CAD\)/), {
      target: { value: "12.00" },
    });
    await fireEvent.click(
      screen.getByRole("button", { name: "Registrar compra" }),
    );
    await waitFor(() =>
      expect(api.createCompra).toHaveBeenCalledWith("e1", {
        descricao: "Farinha",
        valor: 1200,
      }),
    );
  });

  it("edita inline e remove com confirmação", async () => {
    render(Panel, {
      props: { eventoId: "e1", compras: [compra("a", "Farinha", 1200)] },
    });
    await fireEvent.click(
      screen.getByRole("button", { name: "Editar compra Farinha" }),
    );
    const valor = screen.getByLabelText("Valor da compra (CAD)");
    await fireEvent.input(valor, { target: { value: "10.00" } });
    await fireEvent.click(screen.getByRole("button", { name: "Salvar" }));
    await waitFor(() =>
      expect(api.updateCompra).toHaveBeenCalledWith("e1", "a", {
        descricao: "Farinha",
        valor: 1000,
      }),
    );
    await fireEvent.click(
      screen.getByRole("button", { name: "Remover compra Farinha" }),
    );
    expect(api.deleteCompra).not.toHaveBeenCalled();
    await fireEvent.click(
      screen.getByRole("button", { name: "Confirmar remoção" }),
    );
    await waitFor(() =>
      expect(api.deleteCompra).toHaveBeenCalledWith("e1", "a"),
    );
  });

  it("erro da API vira snackbar", async () => {
    vi.mocked(api.createCompra).mockRejectedValueOnce(
      new Error("evento fora da janela de edição de 90 dias"),
    );
    render(Panel, { props: { eventoId: "e1", compras: [] } });
    await fireEvent.input(screen.getByLabelText("Descrição"), {
      target: { value: "x" },
    });
    await fireEvent.input(screen.getByLabelText(/Valor \(CAD\)/), {
      target: { value: "1" },
    });
    await fireEvent.click(
      screen.getByRole("button", { name: "Registrar compra" }),
    );
    await waitFor(() =>
      expect(snackbarStore.show).toHaveBeenCalledWith(
        expect.objectContaining({
          text: "evento fora da janela de edição de 90 dias",
        }),
      ),
    );
  });

  it("sujo vira true ao digitar", async () => {
    render(Harness, { props: { compras: [] } });
    expect(screen.getByTestId("sujo").textContent).toBe("false");
    await fireEvent.input(screen.getByLabelText("Descrição"), {
      target: { value: "x" },
    });
    expect(screen.getByTestId("sujo").textContent).toBe("true");
  });
});
