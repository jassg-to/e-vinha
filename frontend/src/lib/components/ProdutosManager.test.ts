import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor, fireEvent } from "@testing-library/svelte";

vi.mock("$lib/api", () => ({
  api: {
    listProdutos: vi.fn().mockResolvedValue([]),
    createProduto: vi.fn().mockResolvedValue({}),
    updateProduto: vi.fn().mockResolvedValue({}),
    deleteProduto: vi.fn().mockResolvedValue({}),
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

vi.mock("$lib/format", () => ({
  formatCAD: (cents: number) => `$${(cents / 100).toFixed(2)}`,
  parseCADToCents: (str: string) => Math.round(parseFloat(str) * 100),
}));

import { api } from "$lib/api";
import type { Produto } from "$lib/types";
import ProdutosManager from "./ProdutosManager.svelte";

// ─── Fixtures ─────────────────────────────────────────────────────────────────

function makeProduto(overrides: Partial<Produto> = {}): Produto {
  return {
    id: "prod-1",
    name: "Suco",
    category: "bebida",
    price: 350,
    remaining: 10,
    createdAt: "2024-01-01T00:00:00Z",
    createdBy: "uid-x",
    updatedAt: "2024-01-01T00:00:00Z",
    ...overrides,
  };
}

// ─── Testes ───────────────────────────────────────────────────────────────────

describe("ProdutosManager", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(api.listProdutos).mockResolvedValue([]);
    vi.mocked(api.updateProduto).mockResolvedValue(makeProduto());
  });

  describe("modo controlado (prop produtos presente)", () => {
    it("renderiza produtos da prop sem chamar listProdutos", async () => {
      const produto = makeProduto({ name: "Suco de laranja" });

      render(ProdutosManager, {
        props: { eventoId: "evt-1", editable: false, produtos: [produto] },
      });

      await waitFor(() => {
        expect(screen.getByText("Suco de laranja")).toBeTruthy();
      });
      expect(vi.mocked(api.listProdutos)).not.toHaveBeenCalled();
    });

    it("não exibe 'Carregando...' quando prop é passada (loading inicia false)", async () => {
      render(ProdutosManager, {
        props: { eventoId: "evt-1", editable: false, produtos: [] },
      });

      // Sem loading spinner — componente deve estar pronto
      await waitFor(() => {
        expect(screen.queryByText("Carregando...")).toBeNull();
      });
    });
  });

  describe("modo não controlado (prop produtos ausente)", () => {
    it("chama listProdutos no mount", async () => {
      vi.mocked(api.listProdutos).mockResolvedValue([
        makeProduto({ name: "Café" }),
      ]);

      render(ProdutosManager, {
        props: { eventoId: "evt-2", editable: false },
      });

      await waitFor(() => {
        expect(vi.mocked(api.listProdutos)).toHaveBeenCalledWith("evt-2");
      });
    });

    it("exibe produtos retornados pelo self-load", async () => {
      vi.mocked(api.listProdutos).mockResolvedValue([
        makeProduto({ name: "Chá verde" }),
      ]);

      render(ProdutosManager, {
        props: { eventoId: "evt-2", editable: false },
      });

      await waitFor(() => {
        expect(screen.getByText("Chá verde")).toBeTruthy();
      });
    });
  });

  describe("ação Fechar", () => {
    it("chama updateProduto com remaining:0 ao clicar Fechar", async () => {
      const produto = makeProduto({ id: "prod-fechar", remaining: 10 });

      render(ProdutosManager, {
        props: { eventoId: "evt-1", editable: true, produtos: [produto] },
      });

      await waitFor(() => {
        expect(screen.getByText("Fechar")).toBeTruthy();
      });

      fireEvent.click(screen.getByText("Fechar"));

      await waitFor(() => {
        expect(vi.mocked(api.updateProduto)).toHaveBeenCalledWith(
          "evt-1",
          "prod-fechar",
          { remaining: 0 },
        );
      });
    });

    it("não exibe botão Fechar quando remaining já é 0", async () => {
      const produto = makeProduto({ remaining: 0 });

      render(ProdutosManager, {
        props: { eventoId: "evt-1", editable: true, produtos: [produto] },
      });

      await waitFor(() => {
        expect(screen.queryByText("Fechar")).toBeNull();
      });
    });
  });

  describe("ação Reabrir", () => {
    it("chama updateProduto com remaining:1 ao clicar Reabrir", async () => {
      const produto = makeProduto({ id: "prod-reabrir", remaining: 0 });

      render(ProdutosManager, {
        props: { eventoId: "evt-1", editable: true, produtos: [produto] },
      });

      await waitFor(() => {
        expect(screen.getByText("Reabrir")).toBeTruthy();
      });

      fireEvent.click(screen.getByText("Reabrir"));

      await waitFor(() => {
        expect(vi.mocked(api.updateProduto)).toHaveBeenCalledWith(
          "evt-1",
          "prod-reabrir",
          { remaining: 1 },
        );
      });
    });

    it("não exibe botão Reabrir quando remaining não é 0", async () => {
      const produto = makeProduto({ remaining: 5 });

      render(ProdutosManager, {
        props: { eventoId: "evt-1", editable: true, produtos: [produto] },
      });

      await waitFor(() => {
        expect(screen.queryByText("Reabrir")).toBeNull();
      });
    });
  });

  describe("editable=false", () => {
    it("não exibe botões de ação quando editable é false", async () => {
      const produto = makeProduto({ remaining: 5 });

      render(ProdutosManager, {
        props: { eventoId: "evt-1", editable: false, produtos: [produto] },
      });

      await waitFor(() => {
        expect(screen.queryByText("Fechar")).toBeNull();
        expect(screen.queryByText("Reabrir")).toBeNull();
        expect(screen.queryByText("Editar")).toBeNull();
        expect(screen.queryByText("Excluir")).toBeNull();
      });
    });
  });
});
