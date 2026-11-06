import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, waitFor, fireEvent } from "@testing-library/svelte";

vi.mock("$lib/api", () => ({
  api: {
    searchPessoasByNome: vi.fn().mockResolvedValue([]),
    searchPessoasByContato: vi.fn().mockResolvedValue([]),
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
import PessoaPicker from "./PessoaPicker.svelte";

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

function inputs(container: HTMLElement): HTMLInputElement[] {
  return Array.from(
    container.querySelectorAll<HTMLInputElement>('input[type="text"]'),
  );
}

describe("PessoaPicker", () => {
  beforeEach(() => vi.clearAllMocks());

  it("digitar nome (≥2 chars) dispara busca debounced e renderiza sugestão", async () => {
    (api.searchPessoasByNome as ReturnType<typeof vi.fn>).mockResolvedValue([
      makePessoa({ name: "Maria Silva" }),
    ]);
    const { container, findByText } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "" },
    });
    const [nameInput] = inputs(container);
    await fireEvent.input(nameInput, { target: { value: "Mar" } });

    await waitFor(() =>
      expect(api.searchPessoasByNome).toHaveBeenCalledWith("Mar"),
    );
    expect(await findByText("Maria Silva")).toBeTruthy();
  });

  it("nome curto (<2 chars) não dispara busca", async () => {
    const { container } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "" },
    });
    const [nameInput] = inputs(container);
    await fireEvent.input(nameInput, { target: { value: "M" } });
    // Espera além do debounce; a busca não deve ter sido chamada.
    await new Promise((r) => setTimeout(r, 300));
    expect(api.searchPessoasByNome).not.toHaveBeenCalled();
  });

  it("selecionar uma sugestão vincula (mostra 'Vinculado ao catálogo')", async () => {
    (api.searchPessoasByNome as ReturnType<typeof vi.fn>).mockResolvedValue([
      makePessoa({ id: "p-42", name: "João Souza" }),
    ]);
    const { container, findByText, queryByText } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "" },
    });
    const [nameInput] = inputs(container);
    await fireEvent.input(nameInput, { target: { value: "João" } });

    const sugestao = await findByText("João Souza");
    await fireEvent.click(sugestao);

    expect(await findByText("Vinculado ao catálogo")).toBeTruthy();
    // A lista de sugestões some após vincular.
    expect(queryByText("João Souza")).toBeNull();
  });

  it("criar-nova chama createPessoa com nome+telefone e vincula", async () => {
    (api.searchPessoasByNome as ReturnType<typeof vi.fn>).mockResolvedValue([]);
    (api.createPessoa as ReturnType<typeof vi.fn>).mockResolvedValue(
      makePessoa({ id: "nova-1", name: "Ana Nova", contact: "+15195550000" }),
    );
    const { container, findByText } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "" },
    });
    const [nameInput, phoneInput] = inputs(container);
    await fireEvent.input(nameInput, { target: { value: "Ana Nova" } });
    await fireEvent.input(phoneInput, { target: { value: "+15195550000" } });

    // Sem sugestões → aparece o botão "Criar".
    const criar = await findByText(/Criar/);
    await fireEvent.click(criar);

    await waitFor(() =>
      expect(api.createPessoa).toHaveBeenCalledWith({
        name: "Ana Nova",
        contact: "+15195550000",
      }),
    );
    expect(await findByText("Vinculado ao catálogo")).toBeTruthy();
  });

  it("busca por telefone canoniza a entrada antes de consultar", async () => {
    (api.searchPessoasByContato as ReturnType<typeof vi.fn>).mockResolvedValue([
      makePessoa(),
    ]);
    const { container, findByText } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "" },
    });
    const [, phoneInput] = inputs(container);
    // 11 dígitos → guessE164 prefixa +55 (celular BR não-ambíguo).
    await fireEvent.input(phoneInput, { target: { value: "11987654321" } });

    await waitFor(() =>
      expect(api.searchPessoasByContato).toHaveBeenCalledWith("+5511987654321"),
    );
    expect(await findByText("Maria Silva")).toBeTruthy();
  });

  it("busca por username manda a entrada CRUA — guessE164 não pode mutilar o handle (R4)", async () => {
    (api.searchPessoasByContato as ReturnType<typeof vi.fn>).mockResolvedValue([
      makePessoa({ contact: "@maria.silva" }),
    ]);
    const { container, findByText } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "" },
    });
    const [, phoneInput] = inputs(container);
    await fireEvent.input(phoneInput, { target: { value: "@maria.silva" } });

    await waitFor(() =>
      expect(api.searchPessoasByContato).toHaveBeenCalledWith("@maria.silva"),
    );
    expect(await findByText("Maria Silva")).toBeTruthy();
  });

  it("editar o nome após selecionar desfaz o vínculo (decisão da dona, eval 2026-07-19)", async () => {
    (api.searchPessoasByNome as ReturnType<typeof vi.fn>).mockResolvedValue([
      makePessoa({ id: "p-7", name: "Rita Lima" }),
    ]);
    const { container, findByText, queryByText } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "" },
    });
    const [nameInput] = inputs(container);
    await fireEvent.input(nameInput, { target: { value: "Rit" } });
    await fireEvent.click(await findByText("Rita Lima"));
    expect(await findByText("Vinculado ao catálogo")).toBeTruthy();

    // Corrigir um typo depois de vincular derruba o vínculo — editar = desvincular.
    await fireEvent.input(nameInput, { target: { value: "Rita Lim" } });

    await waitFor(() =>
      expect(queryByText("Vinculado ao catálogo")).toBeNull(),
    );
  });

  it("editar o telefone após selecionar também desfaz o vínculo", async () => {
    (api.searchPessoasByNome as ReturnType<typeof vi.fn>).mockResolvedValue([
      makePessoa({ id: "p-8", name: "Caio Reis", contact: "+14165551234" }),
    ]);
    const { container, findByText, queryByText } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "" },
    });
    const [nameInput, phoneInput] = inputs(container);
    await fireEvent.input(nameInput, { target: { value: "Cai" } });
    await fireEvent.click(await findByText("Caio Reis"));
    expect(await findByText("Vinculado ao catálogo")).toBeTruthy();

    await fireEvent.input(phoneInput, { target: { value: "+14165551235" } });

    await waitFor(() =>
      expect(queryByText("Vinculado ao catálogo")).toBeNull(),
    );
  });

  it("blur no telefone reescreve a entrada no E.164 inferido", async () => {
    const { container } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "" },
    });
    const [, phoneInput] = inputs(container);
    await fireEvent.input(phoneInput, { target: { value: "11987654321" } });
    await fireEvent.blur(phoneInput);

    await waitFor(() => expect(phoneInput.value).toBe("+5511987654321"));
  });

  it("blur num username NÃO canoniza — @maria.silva sobrevive intacto (R4)", async () => {
    const { container } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "" },
    });
    const [, phoneInput] = inputs(container);
    await fireEvent.input(phoneInput, { target: { value: "@maria.silva" } });
    await fireEvent.blur(phoneInput);

    // guessE164 aplicado cegamente devolveria a entrada intacta por
    // ACIDENTE (não tem 10/11 dígitos) — o guard explícito é o que garante
    // isso não depender desse acidente de implementação.
    await waitFor(() => expect(phoneInput.value).toBe("@maria.silva"));
  });

  it("blur num username pelado (sem @) também não canoniza", async () => {
    const { container } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "" },
    });
    const [, phoneInput] = inputs(container);
    await fireEvent.input(phoneInput, { target: { value: "maria.silva" } });
    await fireEvent.blur(phoneInput);

    await waitFor(() => expect(phoneInput.value).toBe("maria.silva"));
  });

  it("erro na busca por nome mostra snackbar e cai no estado vazio", async () => {
    (api.searchPessoasByNome as ReturnType<typeof vi.fn>).mockRejectedValue(
      new Error("erro de rede"),
    );
    const { container, findByText } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "" },
    });
    const [nameInput] = inputs(container);
    await fireEvent.input(nameInput, { target: { value: "Mar" } });

    await waitFor(() =>
      expect(snackbarStore.show).toHaveBeenCalledWith({
        text: "erro de rede",
        severity: "error",
      }),
    );
    expect(await findByText("Nenhuma pessoa encontrada.")).toBeTruthy();
  });

  it("erro no criar-nova mostra snackbar e não vincula", async () => {
    (api.searchPessoasByNome as ReturnType<typeof vi.fn>).mockResolvedValue([]);
    (api.createPessoa as ReturnType<typeof vi.fn>).mockRejectedValue(
      new Error("falha ao criar"),
    );
    const { container, findByText, queryByText } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "" },
    });
    const [nameInput] = inputs(container);
    await fireEvent.input(nameInput, { target: { value: "Ana Nova" } });

    const criar = await findByText(/Criar/);
    await fireEvent.click(criar);

    await waitFor(() =>
      expect(snackbarStore.show).toHaveBeenCalledWith({
        text: "falha ao criar",
        severity: "error",
      }),
    );
    expect(queryByText("Vinculado ao catálogo")).toBeNull();
  });

  it("criar-nova sem telefone envia payload só com nome", async () => {
    (api.searchPessoasByNome as ReturnType<typeof vi.fn>).mockResolvedValue([]);
    (api.createPessoa as ReturnType<typeof vi.fn>).mockResolvedValue(
      makePessoa({ id: "nova-2", name: "Walk In", contact: "" }),
    );
    const { container, findByText } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "" },
    });
    const [nameInput] = inputs(container);
    await fireEvent.input(nameInput, { target: { value: "Walk In" } });

    const criar = await findByText(/Criar/);
    await fireEvent.click(criar);

    await waitFor(() =>
      expect(api.createPessoa).toHaveBeenCalledWith({ name: "Walk In" }),
    );
    expect(await findByText("Vinculado ao catálogo")).toBeTruthy();
  });

  it("requireVinculo=true + nome preenchido + pessoaId vazio mostra o aviso", async () => {
    (api.searchPessoasByNome as ReturnType<typeof vi.fn>).mockResolvedValue([]);
    const { container, findByText } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "", requireVinculo: true },
    });
    const [nameInput] = inputs(container);
    await fireEvent.input(nameInput, { target: { value: "Sem Vinculo" } });

    expect(
      await findByText(
        "Selecione ou crie uma pessoa do catálogo para continuar",
      ),
    ).toBeTruthy();
  });

  it("requireVinculo=true + pessoaId resolvido faz o aviso sumir", async () => {
    (api.searchPessoasByNome as ReturnType<typeof vi.fn>).mockResolvedValue([
      makePessoa({ id: "p-9", name: "Vinculada Depois" }),
    ]);
    const { container, findByText, queryByText } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "", requireVinculo: true },
    });
    const [nameInput] = inputs(container);
    await fireEvent.input(nameInput, { target: { value: "Vinc" } });

    expect(
      await findByText(
        "Selecione ou crie uma pessoa do catálogo para continuar",
      ),
    ).toBeTruthy();

    await fireEvent.click(await findByText("Vinculada Depois"));

    expect(await findByText("Vinculado ao catálogo")).toBeTruthy();
    expect(
      queryByText("Selecione ou crie uma pessoa do catálogo para continuar"),
    ).toBeNull();
  });

  it("requireVinculo omitido (default false) nunca mostra o aviso — sem regressão nos outros consumidores", async () => {
    (api.searchPessoasByNome as ReturnType<typeof vi.fn>).mockResolvedValue([]);
    const { container, queryByText } = render(PessoaPicker, {
      props: { name: "", contact: "", pessoaId: "" },
    });
    const [nameInput] = inputs(container);
    await fireEvent.input(nameInput, { target: { value: "Qualquer Nome" } });
    await new Promise((r) => setTimeout(r, 300));

    expect(
      queryByText("Selecione ou crie uma pessoa do catálogo para continuar"),
    ).toBeNull();
  });
});
