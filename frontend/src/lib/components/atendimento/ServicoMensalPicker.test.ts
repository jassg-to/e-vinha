import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, waitFor, fireEvent } from "@testing-library/svelte";

vi.mock("$lib/api", () => ({
  api: {
    listarServicosMensais: vi.fn(),
    criarInscricao: vi.fn(),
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
import type { JanelaServicosMensais, ServicoMensalCelula } from "$lib/types";
import ServicoMensalPicker from "./ServicoMensalPicker.svelte";

function celula(
  overrides: Partial<ServicoMensalCelula> = {},
): ServicoMensalCelula {
  return {
    id: "irradiacao_2026-09",
    tipo: "irradiacao",
    periodo: "2026-09",
    capacidade: 3,
    vagasRestantes: 2,
    inscritos: 1,
    virtual: false,
    lotado: false,
    excedido: false,
    ...overrides,
  };
}

function janela(
  periodos: JanelaServicosMensais["periodos"],
): JanelaServicosMensais {
  return { periodos };
}

describe("ServicoMensalPicker", () => {
  beforeEach(() => vi.clearAllMocks());

  it("mostra loading e depois a janela carregada", async () => {
    (api.listarServicosMensais as ReturnType<typeof vi.fn>).mockResolvedValue(
      janela([
        {
          periodo: "2026-09",
          celulas: [
            celula({ tipo: "irradiacao" }),
            celula({
              tipo: "aed",
              id: "aed_2026-09",
              capacidade: 2,
              vagasRestantes: 1,
            }),
          ],
        },
      ]),
    );
    const { findByText } = render(ServicoMensalPicker, {
      props: { appointmentId: "ag-1", onSuccess: vi.fn() },
    });
    expect(await findByText("Irradiação")).toBeTruthy();
    expect(await findByText("AED")).toBeTruthy();
  });

  it("célula VIRTUAL tem a mesma aparência e ação que a REAL (SVC-008/011)", async () => {
    (api.listarServicosMensais as ReturnType<typeof vi.fn>).mockResolvedValue(
      janela([
        {
          periodo: "2026-11",
          celulas: [
            celula({
              tipo: "irradiacao",
              id: "",
              virtual: true,
              capacidade: 3,
              vagasRestantes: 3,
              inscritos: 0,
            }),
            celula({
              tipo: "aed",
              id: "",
              virtual: true,
              capacidade: 2,
              vagasRestantes: 2,
              inscritos: 0,
            }),
          ],
        },
      ]),
    );
    const { findAllByText } = render(ServicoMensalPicker, {
      props: { appointmentId: "ag-1", onSuccess: vi.fn() },
    });
    // As duas células virtuais oferecem "Inscrever" — mesma ação da real.
    const botoes = await findAllByText("Inscrever");
    expect(botoes.length).toBe(2);
  });

  it("AED lotado mostra LOTADO e não oferece a ação de inscrever", async () => {
    (api.listarServicosMensais as ReturnType<typeof vi.fn>).mockResolvedValue(
      janela([
        {
          periodo: "2026-09",
          celulas: [
            celula({ tipo: "irradiacao" }),
            celula({
              tipo: "aed",
              id: "aed_2026-09",
              capacidade: 2,
              vagasRestantes: 0,
              inscritos: 2,
              lotado: true,
            }),
          ],
        },
      ]),
    );
    const { findByText, getAllByText } = render(ServicoMensalPicker, {
      props: { appointmentId: "ag-1", onSuccess: vi.fn() },
    });
    expect(await findByText("LOTADO")).toBeTruthy();
    // Só a célula de Irradiação oferece "Inscrever" — a de AED não.
    expect(getAllByText("Inscrever").length).toBe(1);
  });

  it("Irradiação excedida sinaliza o excesso e continua oferecendo inscrever", async () => {
    (api.listarServicosMensais as ReturnType<typeof vi.fn>).mockResolvedValue(
      janela([
        {
          periodo: "2026-09",
          celulas: [
            celula({
              tipo: "irradiacao",
              capacidade: 3,
              vagasRestantes: -1,
              inscritos: 4,
              excedido: true,
            }),
            celula({
              tipo: "aed",
              id: "aed_2026-09",
              capacidade: 2,
              vagasRestantes: 1,
            }),
          ],
        },
      ]),
    );
    const { container, findAllByText } = render(ServicoMensalPicker, {
      props: { appointmentId: "ag-1", onSuccess: vi.fn() },
    });
    // Continua oferecendo a ação nas duas células.
    expect((await findAllByText("Inscrever")).length).toBe(2);
    // Sinalização visual do excesso — StatusBadge iconOnly expõe o rótulo
    // como aria-label, não como texto visível.
    expect(
      container.querySelector('[aria-label="Acima da capacidade"]'),
    ).toBeTruthy();
  });

  it("clicar em Inscrever chama a API com (appointmentId, tipo, periodo) e dispara onSuccess", async () => {
    (api.listarServicosMensais as ReturnType<typeof vi.fn>).mockResolvedValue(
      janela([
        {
          periodo: "2026-09",
          celulas: [
            celula({ tipo: "irradiacao" }),
            celula({
              tipo: "aed",
              id: "aed_2026-09",
              capacidade: 2,
              vagasRestantes: 1,
            }),
          ],
        },
      ]),
    );
    const inscricaoView = {
      id: "insc-1",
      servicoMensalId: "irradiacao_2026-09",
      tipo: "irradiacao" as const,
      periodo: "2026-09",
      pessoaId: "pessoa-1",
      nome: "Maria Silva",
      telefone: "",
      appointmentId: "ag-1",
      createdAt: "2026-08-19T10:00:00Z",
      createdBy: "atendente-1",
    };
    (api.criarInscricao as ReturnType<typeof vi.fn>).mockResolvedValue(
      inscricaoView,
    );
    const onSuccess = vi.fn();
    const { findAllByText } = render(ServicoMensalPicker, {
      props: { appointmentId: "ag-1", onSuccess },
    });
    const [botaoIrradiacao] = await findAllByText("Inscrever");
    await fireEvent.click(botaoIrradiacao);

    await waitFor(() =>
      expect(api.criarInscricao).toHaveBeenCalledWith({
        appointmentId: "ag-1",
        tipo: "irradiacao",
        periodo: "2026-09",
      }),
    );
    expect(onSuccess).toHaveBeenCalledWith(inscricaoView);
    expect(snackbarStore.show).toHaveBeenCalled();
  });

  it("erro da API mostra snackbar e não chama onSuccess", async () => {
    (api.listarServicosMensais as ReturnType<typeof vi.fn>).mockResolvedValue(
      janela([
        {
          periodo: "2026-09",
          celulas: [
            celula({
              tipo: "aed",
              id: "aed_2026-09",
              capacidade: 1,
              vagasRestantes: 0,
              inscritos: 1,
              lotado: true,
            }),
            celula({ tipo: "irradiacao" }),
          ],
        },
      ]),
    );
    (api.criarInscricao as ReturnType<typeof vi.fn>).mockRejectedValue(
      new Error("AED está lotado neste período"),
    );
    const onSuccess = vi.fn();
    const { findAllByText } = render(ServicoMensalPicker, {
      props: { appointmentId: "ag-1", onSuccess },
    });
    const [botaoIrradiacao] = await findAllByText("Inscrever");
    await fireEvent.click(botaoIrradiacao);

    await waitFor(() => expect(api.criarInscricao).toHaveBeenCalled());
    expect(onSuccess).not.toHaveBeenCalled();
    expect(snackbarStore.show).toHaveBeenCalledWith(
      expect.objectContaining({ severity: "error" }),
    );
  });
});
