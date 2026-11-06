import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, fireEvent, waitFor } from "@testing-library/svelte";
import type { Pessoa } from "$lib/types";

vi.mock("$lib/api", () => ({
  api: {
    searchPessoasByNome: vi.fn().mockResolvedValue([]),
    searchPessoasByContato: vi.fn().mockResolvedValue([]),
    createPessoa: vi.fn(),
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
import AuditFilter from "./AuditFilter.svelte";

function makePessoa(overrides: Partial<Pessoa> = {}): Pessoa {
  return {
    id: "pessoa-ator",
    name: "Joana Autora",
    nameFold: "joana autora",
    contact: "",
    phoneKey: "",
    usernameKey: "",
    nicknames: [],
    uids: [],
    createdAt: "2026-07-01T00:00:00Z",
    createdBy: "pessoa-x",
    updatedAt: "2026-07-01T00:00:00Z",
    mergedInto: "",
    mergedAt: null,
    ...overrides,
  };
}

describe("AuditFilter", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(api.searchPessoasByNome).mockResolvedValue([]);
    vi.mocked(api.searchPessoasByContato).mockResolvedValue([]);
  });

  it("não tem campo de UID", () => {
    const { container } = render(AuditFilter, { props: { onFilter: vi.fn() } });
    const labels = Array.from(container.querySelectorAll("label")).map(
      (l) => l.textContent?.toLowerCase() ?? "",
    );
    expect(labels.some((l) => l.includes("uid"))).toBe(false);
  });

  it("escolhe o autor pelo catálogo, não por texto livre", () => {
    const { getByLabelText } = render(AuditFilter, {
      props: { onFilter: vi.fn() },
    });
    // O campo do autor é o do PessoaPicker (busca no catálogo), rotulado "Autor".
    expect(getByLabelText(/autor/i)).toBeTruthy();
  });

  it("tem campo de ação", () => {
    const { getByLabelText } = render(AuditFilter, {
      props: { onFilter: vi.fn() },
    });
    expect(getByLabelText(/ação/i)).toBeTruthy();
  });

  // O ponto do AU1/AUD2: o que sai do filtro é o pessoaId da Pessoa
  // SELECIONADA no catálogo — não o texto que o operador digitou.
  it("emite actorPessoaId da pessoa selecionada no catálogo", async () => {
    const onFilter = vi.fn();
    vi.mocked(api.searchPessoasByNome).mockResolvedValue([
      makePessoa({ id: "pessoa-ator", name: "Joana Autora" }),
    ]);

    const { getByLabelText, getByText, findByText } = render(AuditFilter, {
      props: { onFilter },
    });

    await fireEvent.input(getByLabelText(/autor/i), {
      target: { value: "Joana" },
    });
    // Sugestão do catálogo aparece e é escolhida.
    const sugestao = await findByText(/Joana Autora/);
    await fireEvent.click(sugestao);

    await fireEvent.submit(getByText("Filtrar").closest("form")!);

    await waitFor(() => {
      expect(onFilter).toHaveBeenCalledWith({
        actorPessoaId: "pessoa-ator",
        acao: undefined,
      });
    });
  });

  it("digitar um nome sem escolher no catálogo não filtra por autor", async () => {
    const onFilter = vi.fn();
    const { getByLabelText, getByText } = render(AuditFilter, {
      props: { onFilter },
    });

    await fireEvent.input(getByLabelText(/autor/i), {
      target: { value: "Joana" },
    });
    await fireEvent.submit(getByText("Filtrar").closest("form")!);

    // Sem seleção não há pessoaId — o filtro de autor fica ausente em vez de
    // virar uma busca por substring silenciosa.
    expect(onFilter).toHaveBeenCalledWith({
      actorPessoaId: undefined,
      acao: undefined,
    });
  });

  it("emite acao junto do autor", async () => {
    const onFilter = vi.fn();
    const { getByLabelText, getByText } = render(AuditFilter, {
      props: { onFilter },
    });

    await fireEvent.input(getByLabelText(/ação/i), {
      target: { value: "papéis" },
    });
    await fireEvent.submit(getByText("Filtrar").closest("form")!);

    expect(onFilter).toHaveBeenCalledWith({
      actorPessoaId: undefined,
      acao: "papéis",
    });
  });

  it("limpa campos ao clicar Limpar", async () => {
    const onFilter = vi.fn();
    const { getByText } = render(AuditFilter, { props: { onFilter } });
    await fireEvent.click(getByText("Limpar"));
    expect(onFilter).toHaveBeenCalledWith({});
  });
});
