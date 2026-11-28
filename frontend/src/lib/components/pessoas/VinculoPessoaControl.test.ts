import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, waitFor, fireEvent } from "@testing-library/svelte";

vi.mock("$lib/api", () => ({
  api: {
    getPessoa: vi.fn(),
    updatePessoa: vi.fn(),
    searchPessoas: vi.fn().mockResolvedValue([]),
    createPessoa: vi.fn().mockResolvedValue({}),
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
import type { Pessoa } from "$lib/types";
import VinculoPessoaControl from "./VinculoPessoaControl.svelte";

function makePessoa(overrides: Partial<Pessoa> = {}): Pessoa {
  return {
    id: "pessoa-1",
    name: "Maria Silva",
    nameFold: "maria silva",
    contact: "+14165551234",
    phoneKey: "+14165551234",
    usernameKey: "",
    nicknames: [],
    uids: [],
    createdAt: "2026-07-01T00:00:00Z",
    createdBy: "uid-x",
    updatedAt: "2026-07-01T00:00:00Z",
    mergedInto: "",
    mergedAt: null,
    ...overrides,
  };
}

function notFoundError(): Error & { status: number } {
  return Object.assign(new Error("pessoa não encontrada"), { status: 404 });
}

describe("VinculoPessoaControl", () => {
  beforeEach(() => vi.clearAllMocks());

  it("órfã: pessoaId vazio mostra 'Sem vínculo' e não chama getPessoa", async () => {
    const { findByText } = render(VinculoPessoaControl, {
      props: { pessoaId: "", pessoaIdPersistido: "" },
    });
    expect(await findByText("Sem vínculo com o catálogo")).toBeTruthy();
    expect(api.getPessoa).not.toHaveBeenCalled();
  });

  it("vinculada (sem troca pendente): resolve identidade por api.getPessoa e mostra nome/telefone", async () => {
    (api.getPessoa as ReturnType<typeof vi.fn>).mockResolvedValue(
      Object.assign(
        makePessoa({ name: "João Souza", contact: "+15145550000" }),
        {
          redirectedFrom: "",
        },
      ),
    );
    const { findByText } = render(VinculoPessoaControl, {
      props: { pessoaId: "pessoa-1", pessoaIdPersistido: "pessoa-1" },
    });
    await waitFor(() => expect(api.getPessoa).toHaveBeenCalledWith("pessoa-1"));
    expect(await findByText("João Souza")).toBeTruthy();
    // telefone-padrao-busca-final: a identidade aparece formatada.
    expect(await findByText("+1 (514) 555-0000")).toBeTruthy();
  });

  it("identidade +14165551234 aparece +1 (416) 555-1234 e a correção abre formatada (R1-W4)", async () => {
    (api.getPessoa as ReturnType<typeof vi.fn>).mockResolvedValue(
      Object.assign(makePessoa({ name: "Ana", contact: "+14165551234" }), {
        redirectedFrom: "",
      }),
    );
    const { container, findByText } = render(VinculoPessoaControl, {
      props: { pessoaId: "pessoa-1", pessoaIdPersistido: "pessoa-1" },
    });
    expect(await findByText("+1 (416) 555-1234")).toBeTruthy();
    const campos = Array.from(
      container.querySelectorAll<HTMLInputElement>('input[type="text"]'),
    );
    expect(campos.map((c) => c.value)).toContain("+1 (416) 555-1234");
  });

  it("Pessoa apagada: 404 mostra o placeholder de identidade ausente, e a correção fica desabilitada (só 'Trocar' é oferecida)", async () => {
    (api.getPessoa as ReturnType<typeof vi.fn>).mockRejectedValue(
      notFoundError(),
    );
    const { findByText, queryByText } = render(VinculoPessoaControl, {
      props: {
        pessoaId: "pessoa-fantasma",
        pessoaIdPersistido: "pessoa-fantasma",
      },
    });
    expect(await findByText("(pessoa não encontrada)")).toBeTruthy();
    expect(queryByText("Salvar correção da pessoa")).toBeNull();
    expect(await findByText("Trocar")).toBeTruthy();
  });

  it("mesclada: redirectedFrom preenchido mostra o placeholder de mesclada, correção indisponível, 'Trocar' disponível (F4/A7, catalogo-pessoas-consistencia)", async () => {
    (api.getPessoa as ReturnType<typeof vi.fn>).mockResolvedValue(
      Object.assign(
        makePessoa({ id: "pessoa-canonica", name: "Ana Canônica" }),
        {
          redirectedFrom: "pessoa-fantasma",
        },
      ),
    );
    const { findByText, queryByText } = render(VinculoPessoaControl, {
      props: {
        pessoaId: "pessoa-fantasma",
        pessoaIdPersistido: "pessoa-fantasma",
      },
    });
    expect(
      await findByText('Ana Canônica (pessoa mesclada — use "Trocar")'),
    ).toBeTruthy();
    expect(queryByText("Salvar correção da pessoa")).toBeNull();
    expect(await findByText("Trocar")).toBeTruthy();
  });

  it("mesclada não é confundida com não-encontrada: os dois estados usam textos DIFERENTES", async () => {
    (api.getPessoa as ReturnType<typeof vi.fn>).mockResolvedValue(
      Object.assign(makePessoa({ name: "Beto Canônico" }), {
        redirectedFrom: "pessoa-fantasma-2",
      }),
    );
    const { queryByText } = render(VinculoPessoaControl, {
      props: {
        pessoaId: "pessoa-fantasma-2",
        pessoaIdPersistido: "pessoa-fantasma-2",
      },
    });
    await waitFor(() => expect(api.getPessoa).toHaveBeenCalled());
    // O placeholder de "não encontrada" (404) NÃO deve aparecer no estado
    // mesclado — são estados degenerados diferentes com textos diferentes,
    // apesar de renderizarem a mesma estrutura de botão.
    expect(queryByText("(pessoa não encontrada)")).toBeNull();
  });

  it("selecionar uma sugestão no picker vincula (getPessoa passa a resolver o novo id)", async () => {
    (api.searchPessoas as ReturnType<typeof vi.fn>).mockResolvedValue([
      makePessoa({ id: "p-novo", name: "Nova Pessoa" }),
    ]);
    (api.getPessoa as ReturnType<typeof vi.fn>).mockResolvedValue(
      Object.assign(makePessoa({ id: "p-novo", name: "Nova Pessoa" }), {
        redirectedFrom: "",
      }),
    );
    const { container, findByText } = render(VinculoPessoaControl, {
      props: { pessoaId: "", pessoaIdPersistido: "" },
    });

    await fireEvent.click(await findByText("Vincular"));
    const nameInput =
      container.querySelector<HTMLInputElement>('input[type="text"]');
    expect(nameInput).toBeTruthy();
    await fireEvent.input(nameInput!, { target: { value: "Nova" } });
    const sugestao = await findByText("Nova Pessoa");
    await fireEvent.click(sugestao);

    // Picker fechou e a identidade nova foi resolvida — prova que pessoaId
    // (bindable) foi atualizado internamente para "p-novo". pessoaIdPersistido
    // continua "" (não mudou) — é exatamente o estado de troca pendente, e
    // mesmo assim o nome resolvido aparece (em leitura).
    await waitFor(() => expect(api.getPessoa).toHaveBeenCalledWith("p-novo"));
    expect(await findByText("Nova Pessoa")).toBeTruthy();
  });

  it("abrir o picker pré-preenche com a identidade RESOLVIDA (P11 — não há mais snapshot da reserva)", async () => {
    (api.getPessoa as ReturnType<typeof vi.fn>).mockResolvedValue(
      Object.assign(
        makePessoa({ name: "Fulano Vinculado", contact: "+15145551111" }),
        { redirectedFrom: "" },
      ),
    );
    const { container, findByText } = render(VinculoPessoaControl, {
      props: { pessoaId: "pessoa-1", pessoaIdPersistido: "pessoa-1" },
    });
    await findByText("Fulano Vinculado");

    await fireEvent.click(await findByText("Trocar"));
    // Omnibar (telefone-padrao-busca-final): uma caixa só, que mostra o NOME da
    // Pessoa resolvida; o contato segue na prop `contact`, fora da tela.
    const caixas = Array.from(
      container.querySelectorAll<HTMLInputElement>('input[type="text"]'),
    );
    expect(caixas).toHaveLength(1);
    expect(caixas[0].value).toBe("Fulano Vinculado");
  });

  it("mensagem de erro não-404 vai pro snackbar, não vira placeholder", async () => {
    (api.getPessoa as ReturnType<typeof vi.fn>).mockRejectedValue(
      new Error("falha de rede"),
    );
    render(VinculoPessoaControl, {
      props: { pessoaId: "pessoa-1", pessoaIdPersistido: "pessoa-1" },
    });
    await waitFor(() =>
      expect(snackbarStore.show).toHaveBeenCalledWith(
        expect.objectContaining({ text: "falha de rede", severity: "error" }),
      ),
    );
  });

  // --- correção inline (P11) ---

  it("correção inline chama api.updatePessoa com o pessoaIdPersistido (nunca o pendente)", async () => {
    (api.getPessoa as ReturnType<typeof vi.fn>).mockResolvedValue(
      Object.assign(
        makePessoa({ name: "Maria Silva", contact: "+14165551234" }),
        {
          redirectedFrom: "",
        },
      ),
    );
    (api.updatePessoa as ReturnType<typeof vi.fn>).mockResolvedValue({});
    const { container, findByText } = render(VinculoPessoaControl, {
      props: { pessoaId: "pessoa-1", pessoaIdPersistido: "pessoa-1" },
    });
    await findByText("Maria Silva");

    const [nameInput] = Array.from(
      container.querySelectorAll<HTMLInputElement>('input[type="text"]'),
    );
    await fireEvent.input(nameInput, { target: { value: "Maria Corrigida" } });
    await fireEvent.click(await findByText("Salvar correção da pessoa"));

    await waitFor(() =>
      expect(api.updatePessoa).toHaveBeenCalledWith("pessoa-1", {
        name: "Maria Corrigida",
        contact: "+14165551234",
      }),
    );
  });

  it("onIdentidadeCorrigida é emitido com (pessoaIdPersistido, identidade) em sucesso", async () => {
    (api.getPessoa as ReturnType<typeof vi.fn>).mockResolvedValue(
      Object.assign(
        makePessoa({ name: "Maria Silva", contact: "+14165551234" }),
        {
          redirectedFrom: "",
        },
      ),
    );
    (api.updatePessoa as ReturnType<typeof vi.fn>).mockResolvedValue({});
    const onIdentidadeCorrigida = vi.fn();
    const { container, findByText } = render(VinculoPessoaControl, {
      props: {
        pessoaId: "pessoa-1",
        pessoaIdPersistido: "pessoa-1",
        onIdentidadeCorrigida,
      },
    });
    await findByText("Maria Silva");

    const [nameInput] = Array.from(
      container.querySelectorAll<HTMLInputElement>('input[type="text"]'),
    );
    await fireEvent.input(nameInput, { target: { value: "Maria Corrigida" } });
    await fireEvent.click(await findByText("Salvar correção da pessoa"));

    await waitFor(() =>
      expect(onIdentidadeCorrigida).toHaveBeenCalledWith("pessoa-1", {
        name: "Maria Corrigida",
        contact: "+14165551234",
      }),
    );
  });

  it("troca pendente (pessoaId !== pessoaIdPersistido): correção fica desabilitada, identidade recém-escolhida aparece em leitura", async () => {
    (api.getPessoa as ReturnType<typeof vi.fn>).mockResolvedValue(
      Object.assign(makePessoa({ id: "pessoa-2", name: "Pessoa Nova" }), {
        redirectedFrom: "",
      }),
    );
    const { findByText, queryByText } = render(VinculoPessoaControl, {
      props: { pessoaId: "pessoa-2", pessoaIdPersistido: "pessoa-1" },
    });

    expect(await findByText("Pessoa Nova")).toBeTruthy();
    expect(
      await findByText(/Troca pendente — salve a reserva para confirmar/),
    ).toBeTruthy();
    expect(queryByText("Salvar correção da pessoa")).toBeNull();
    expect(await findByText("Trocar de novo")).toBeTruthy();
  });
});
