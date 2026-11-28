import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, waitFor, fireEvent, screen } from "@testing-library/svelte";

vi.mock("$lib/api", () => ({
  api: {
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
import PessoaPickerHarness from "./PessoaPickerHarness.svelte";

const buscar = api.searchPessoas as ReturnType<typeof vi.fn>;
const criar = api.createPessoa as ReturnType<typeof vi.fn>;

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

const ROTULO = "Buscar pessoa por nome ou telefone";

function caixa(): HTMLInputElement {
  return screen.getByLabelText(ROTULO) as HTMLInputElement;
}
function saida(id: "name" | "contact" | "pessoaId"): string {
  return screen.getByTestId(id).textContent ?? "";
}
async function digitar(valor: string): Promise<void> {
  await fireEvent.input(caixa(), { target: { value: valor } });
}
// Espera além do debounce de 250 ms.
const passarDebounce = () => new Promise((r) => setTimeout(r, 320));

describe("PessoaPicker — omnibar", () => {
  beforeEach(() => vi.clearAllMocks());

  it("uma única caixa, com o rótulo padrão", () => {
    const { container } = render(PessoaPickerHarness);
    expect(
      container.querySelectorAll<HTMLInputElement>('input[type="text"]'),
    ).toHaveLength(1);
    expect(caixa()).toBeTruthy();
  });

  it("aceita rótulo próprio (ex.: Auditoria passa 'Autor')", () => {
    render(PessoaPickerHarness, { label: "Autor" });
    expect(screen.getByLabelText("Autor")).toBeTruthy();
  });

  it("nome (≥2 chars): busca debounced em ?q= e renderiza a sugestão", async () => {
    buscar.mockResolvedValue([makePessoa({ name: "Maria Silva" })]);
    render(PessoaPickerHarness);
    await digitar("Mar");

    await waitFor(() => expect(buscar).toHaveBeenCalledWith("Mar"));
    expect(await screen.findByText("Maria Silva")).toBeTruthy();
    // sugestão mostra o contato FORMATADO
    expect(await screen.findByText("+1 (416) 555-1234")).toBeTruthy();
  });

  it("debounce: várias teclas seguidas geram uma busca só, com o último valor", async () => {
    render(PessoaPickerHarness);
    await digitar("Ma");
    await digitar("Mar");
    await digitar("Mari");
    await waitFor(() => expect(buscar).toHaveBeenCalledTimes(1));
    expect(buscar).toHaveBeenCalledWith("Mari");
  });

  it("final do telefone (4+ dígitos) vai para a busca", async () => {
    buscar.mockResolvedValue([makePessoa()]);
    render(PessoaPickerHarness);
    await digitar("1234");

    await waitFor(() => expect(buscar).toHaveBeenCalledWith("1234"));
    expect(await screen.findByText("Maria Silva")).toBeTruthy();
  });

  it("final com separadores (555-1234) também busca", async () => {
    render(PessoaPickerHarness);
    await digitar("555-1234");
    await waitFor(() => expect(buscar).toHaveBeenCalledWith("555-1234"));
  });

  it("menos de 4 dígitos não chama a API", async () => {
    render(PessoaPickerHarness);
    await digitar("123");
    await passarDebounce();
    expect(buscar).not.toHaveBeenCalled();
    expect(
      await screen.findByText(/Digite ao menos 2 letras do nome ou 4 dígitos/),
    ).toBeTruthy();
  });

  it("'+1 416' (+ incompleto) não chama a API", async () => {
    render(PessoaPickerHarness);
    await digitar("+1 416");
    await passarDebounce();
    expect(buscar).not.toHaveBeenCalled();
  });

  it("nome curto (<2 chars) não chama a API", async () => {
    render(PessoaPickerHarness);
    await digitar("M");
    await passarDebounce();
    expect(buscar).not.toHaveBeenCalled();
  });

  it("ig:handle não chama a API (não há chave de busca de Instagram)", async () => {
    render(PessoaPickerHarness);
    await digitar("ig:maria");
    await passarDebounce();
    expect(buscar).not.toHaveBeenCalled();
  });

  it("username pelado (maria) chama a API — o servidor une nome e username", async () => {
    buscar.mockResolvedValue([makePessoa()]);
    render(PessoaPickerHarness);
    await digitar("maria");
    await waitFor(() => expect(buscar).toHaveBeenCalledWith("maria"));
  });

  it("número completo vai CRU — o servidor canoniza (nada de guessE164 no cliente)", async () => {
    render(PessoaPickerHarness);
    await digitar("11987654321");
    await waitFor(() => expect(buscar).toHaveBeenCalledWith("11987654321"));
  });

  // --- o que cada prop recebe ---

  it("nome digitado vai para name; contact fica vazio", async () => {
    render(PessoaPickerHarness);
    await digitar("Maria");
    expect(saida("name")).toBe("Maria");
    expect(saida("contact")).toBe("");
  });

  it("telefone digitado vai para contact; name fica vazio", async () => {
    render(PessoaPickerHarness);
    await digitar("4165551234");
    expect(saida("contact")).toBe("4165551234");
    expect(saida("name")).toBe("");
  });

  it("@username digitado vai para contact", async () => {
    render(PessoaPickerHarness);
    await digitar("@maria.silva");
    expect(saida("contact")).toBe("@maria.silva");
    expect(saida("name")).toBe("");
  });

  it("username pelado vai para name (nome é a leitura mais provável)", async () => {
    render(PessoaPickerHarness);
    await digitar("maria");
    expect(saida("name")).toBe("maria");
    expect(saida("contact")).toBe("");
  });

  it("trocar o tipo no meio da digitação move o texto entre as props", async () => {
    render(PessoaPickerHarness);
    await digitar("41655");
    expect(saida("contact")).toBe("41655");
    await digitar("Ana 41655");
    expect(saida("name")).toBe("Ana 41655");
    expect(saida("contact")).toBe("");
  });

  // --- seleção / vínculo ---

  it("selecionar uma sugestão preenche as três props e mostra o nome", async () => {
    buscar.mockResolvedValue([
      makePessoa({ id: "p-42", name: "João Souza", contact: "+15145550000" }),
    ]);
    render(PessoaPickerHarness);
    await digitar("João");

    await fireEvent.click(await screen.findByText("João Souza"));

    expect(await screen.findByText("Vinculado ao catálogo")).toBeTruthy();
    expect(saida("pessoaId")).toBe("p-42");
    expect(saida("name")).toBe("João Souza");
    expect(saida("contact")).toBe("+15145550000");
    expect(caixa().value).toBe("João Souza");
    // a lista de sugestões some
    expect(screen.queryByRole("listbox")).toBeNull();
  });

  it("editar a caixa depois de selecionar desfaz o vínculo (eval 2026-07-19)", async () => {
    buscar.mockResolvedValue([makePessoa({ id: "p-7", name: "Rita Lima" })]);
    render(PessoaPickerHarness);
    await digitar("Rit");
    await fireEvent.click(await screen.findByText("Rita Lima"));
    expect(saida("pessoaId")).toBe("p-7");

    await digitar("Rita Lim");

    await waitFor(() => expect(saida("pessoaId")).toBe(""));
    expect(screen.queryByText("Vinculado ao catálogo")).toBeNull();
  });

  it("sugestão sem contato mostra 'sem contato'", async () => {
    buscar.mockResolvedValue([makePessoa({ name: "Sem Fone", contact: "" })]);
    render(PessoaPickerHarness);
    await digitar("Sem");
    expect(await screen.findByText("sem contato")).toBeTruthy();
  });

  it("sem resultado mostra 'Nenhuma pessoa encontrada.'", async () => {
    buscar.mockResolvedValue([]);
    render(PessoaPickerHarness);
    await digitar("Zzzz");
    expect(await screen.findByText("Nenhuma pessoa encontrada.")).toBeTruthy();
  });

  it("erro de busca → snackbar e estado vazio", async () => {
    buscar.mockRejectedValue(new Error("erro de rede"));
    render(PessoaPickerHarness);
    await digitar("Mar");

    await waitFor(() =>
      expect(snackbarStore.show).toHaveBeenCalledWith({
        text: "erro de rede",
        severity: "error",
      }),
    );
    expect(await screen.findByText("Nenhuma pessoa encontrada.")).toBeTruthy();
  });

  it("resposta de uma busca superada não sobrescreve a mais nova", async () => {
    let resolverLenta: (v: Pessoa[]) => void = () => {};
    buscar
      .mockImplementationOnce(
        () => new Promise<Pessoa[]>((r) => (resolverLenta = r)),
      )
      .mockResolvedValueOnce([
        makePessoa({ id: "nova", name: "Resposta Nova" }),
      ]);
    render(PessoaPickerHarness);
    await digitar("Mar");
    await waitFor(() => expect(buscar).toHaveBeenCalledTimes(1));
    await digitar("Mari");
    expect(await screen.findByText("Resposta Nova")).toBeTruthy();

    resolverLenta([makePessoa({ id: "velha", name: "Resposta Velha" })]);
    await new Promise((r) => setTimeout(r, 20));
    expect(screen.queryByText("Resposta Velha")).toBeNull();
    expect(screen.getByText("Resposta Nova")).toBeTruthy();
  });

  // --- criação ---

  it("'Criar pessoa' abre Nome e Contato; nome digitado vem pré-preenchido", async () => {
    render(PessoaPickerHarness);
    await digitar("Ana Nova");
    await fireEvent.click(await screen.findByText("Criar pessoa"));

    const nome = screen.getByLabelText("Nome") as HTMLInputElement;
    const contato = screen.getByLabelText(
      "Telefone ou usuário do WhatsApp",
    ) as HTMLInputElement;
    expect(nome.value).toBe("Ana Nova");
    expect(contato.value).toBe("");
    expect(screen.queryByLabelText(ROTULO)).toBeNull();
  });

  it("telefone digitado vem pré-preenchido no Contato, Nome vazio", async () => {
    render(PessoaPickerHarness);
    await digitar("416 555 1234");
    await fireEvent.click(await screen.findByText("Criar pessoa"));

    expect((screen.getByLabelText("Nome") as HTMLInputElement).value).toBe("");
    expect(
      (
        screen.getByLabelText(
          "Telefone ou usuário do WhatsApp",
        ) as HTMLInputElement
      ).value,
    ).toBe("416 555 1234");
  });

  it("criar com nome + contato chama createPessoa e volta à busca vinculada", async () => {
    criar.mockResolvedValue(
      makePessoa({ id: "nova-1", name: "Ana Nova", contact: "+14165557392" }),
    );
    render(PessoaPickerHarness);
    await digitar("Ana Nova");
    await fireEvent.click(await screen.findByText("Criar pessoa"));

    const contato = screen.getByLabelText("Telefone ou usuário do WhatsApp");
    await fireEvent.input(contato, { target: { value: "416 555 7392" } });
    await fireEvent.click(screen.getByRole("button", { name: "Criar" }));

    await waitFor(() =>
      expect(criar).toHaveBeenCalledWith({
        name: "Ana Nova",
        contact: "416 555 7392",
      }),
    );
    expect(await screen.findByText("Vinculado ao catálogo")).toBeTruthy();
    expect(saida("pessoaId")).toBe("nova-1");
    // props recebem o que o backend devolveu (já normalizado)
    expect(saida("contact")).toBe("+14165557392");
    expect(saida("name")).toBe("Ana Nova");
    // voltou ao modo busca, mostrando o nome
    expect(caixa().value).toBe("Ana Nova");
  });

  it("criar sem contato envia payload só com nome", async () => {
    criar.mockResolvedValue(
      makePessoa({ id: "nova-2", name: "Walk In", contact: "" }),
    );
    render(PessoaPickerHarness);
    await digitar("Walk In");
    await fireEvent.click(await screen.findByText("Criar pessoa"));
    await fireEvent.click(screen.getByRole("button", { name: "Criar" }));

    await waitFor(() =>
      expect(criar).toHaveBeenCalledWith({ name: "Walk In" }),
    );
    expect(await screen.findByText("Vinculado ao catálogo")).toBeTruthy();
  });

  it("criar com telefone pré-preenchido e Nome em branco: pede o nome", async () => {
    render(PessoaPickerHarness);
    await digitar("416 555 1234");
    await fireEvent.click(await screen.findByText("Criar pessoa"));
    await fireEvent.click(screen.getByRole("button", { name: "Criar" }));

    expect(criar).not.toHaveBeenCalled();
    expect(snackbarStore.show).toHaveBeenCalledWith({
      text: "Informe um nome para criar a pessoa.",
      severity: "error",
    });
  });

  it("erro ao criar → snackbar, continua no modo criação, sem vincular", async () => {
    criar.mockRejectedValue(new Error("falha ao criar"));
    render(PessoaPickerHarness);
    await digitar("Ana Nova");
    await fireEvent.click(await screen.findByText("Criar pessoa"));
    await fireEvent.click(screen.getByRole("button", { name: "Criar" }));

    await waitFor(() =>
      expect(snackbarStore.show).toHaveBeenCalledWith({
        text: "falha ao criar",
        severity: "error",
      }),
    );
    expect(screen.queryByText("Vinculado ao catálogo")).toBeNull();
    expect(screen.getByLabelText("Nome")).toBeTruthy();
  });

  it("'Voltar à busca' volta para a caixa única mantendo o texto", async () => {
    render(PessoaPickerHarness);
    await digitar("Ana Nova");
    await fireEvent.click(await screen.findByText("Criar pessoa"));
    await fireEvent.click(screen.getByText("Voltar à busca"));

    expect(caixa().value).toBe("Ana Nova");
    expect(screen.queryByLabelText("Nome")).toBeNull();
  });

  it("blur no Contato mostra o telefone formatado; o valor segue sendo o telefone", async () => {
    render(PessoaPickerHarness);
    await digitar("Ana Nova");
    await fireEvent.click(await screen.findByText("Criar pessoa"));
    const contato = screen.getByLabelText(
      "Telefone ou usuário do WhatsApp",
    ) as HTMLInputElement;
    await fireEvent.input(contato, { target: { value: "4165557392" } });
    await fireEvent.blur(contato);

    await waitFor(() => expect(contato.value).toBe("+1 (416) 555-7392"));
    expect(saida("contact")).toBe("+1 (416) 555-7392");
  });

  it("blur num username NÃO reescreve (@maria.silva e maria.silva intactos)", async () => {
    render(PessoaPickerHarness);
    await digitar("Ana Nova");
    await fireEvent.click(await screen.findByText("Criar pessoa"));
    const contato = screen.getByLabelText(
      "Telefone ou usuário do WhatsApp",
    ) as HTMLInputElement;

    await fireEvent.input(contato, { target: { value: "@maria.silva" } });
    await fireEvent.blur(contato);
    expect(contato.value).toBe("@maria.silva");

    await fireEvent.input(contato, { target: { value: "maria.silva" } });
    await fireEvent.blur(contato);
    expect(contato.value).toBe("maria.silva");
  });

  it("allowCreate={false} não mostra 'Criar pessoa'", async () => {
    render(PessoaPickerHarness, { allowCreate: false });
    await digitar("Ana Nova");
    await passarDebounce();
    expect(screen.queryByText("Criar pessoa")).toBeNull();
  });

  it("não oferece 'Criar pessoa' com a caixa vazia nem depois de vincular", async () => {
    buscar.mockResolvedValue([makePessoa({ id: "p-1", name: "Rita Lima" })]);
    render(PessoaPickerHarness);
    expect(screen.queryByText("Criar pessoa")).toBeNull();
    await digitar("Rit");
    await fireEvent.click(await screen.findByText("Rita Lima"));
    expect(screen.queryByText("Criar pessoa")).toBeNull();
  });

  // --- requireVinculo ---

  const AVISO = "Selecione ou crie uma pessoa do catálogo para continuar";

  it("requireVinculo + texto + sem vínculo mostra o aviso", async () => {
    render(PessoaPickerHarness, { requireVinculo: true });
    await digitar("Sem Vinculo");
    expect(await screen.findByText(AVISO)).toBeTruthy();
  });

  it("requireVinculo + vínculo resolvido faz o aviso sumir", async () => {
    buscar.mockResolvedValue([makePessoa({ id: "p-9", name: "Vinculada" })]);
    render(PessoaPickerHarness, { requireVinculo: true });
    await digitar("Vinc");
    expect(await screen.findByText(AVISO)).toBeTruthy();

    await fireEvent.click(await screen.findByText("Vinculada"));
    expect(await screen.findByText("Vinculado ao catálogo")).toBeTruthy();
    expect(screen.queryByText(AVISO)).toBeNull();
  });

  it("requireVinculo omitido nunca mostra o aviso", async () => {
    render(PessoaPickerHarness);
    await digitar("Qualquer Nome");
    await passarDebounce();
    expect(screen.queryByText(AVISO)).toBeNull();
  });

  // --- sincronização com o pai (R2) ---

  it("prefill do pai (name) aparece na caixa, sem abrir a lista de sugestões", () => {
    render(PessoaPickerHarness, { inicialName: "Prefill Nome" });
    expect(caixa().value).toBe("Prefill Nome");
    expect(screen.queryByRole("listbox")).toBeNull();
  });

  it("prefill do pai só com contact: a caixa mostra o contact", () => {
    render(PessoaPickerHarness, { inicialContact: "+14165551234" });
    expect(caixa().value).toBe("+14165551234");
  });

  it("prefill com vínculo mostra 'Vinculado ao catálogo'", () => {
    render(PessoaPickerHarness, {
      inicialName: "Já Vinculada",
      inicialPessoaId: "p-5",
    });
    expect(screen.getByText("Vinculado ao catálogo")).toBeTruthy();
  });

  it("reset pelo pai limpa a caixa, o vínculo e as sugestões", async () => {
    buscar.mockResolvedValue([makePessoa({ id: "p-1", name: "Rita Lima" })]);
    render(PessoaPickerHarness);
    await digitar("Rit");
    await fireEvent.click(await screen.findByText("Rita Lima"));
    expect(caixa().value).toBe("Rita Lima");

    await fireEvent.click(screen.getByTestId("resetar"));

    await waitFor(() => expect(caixa().value).toBe(""));
    expect(screen.queryByText("Vinculado ao catálogo")).toBeNull();
    expect(saida("pessoaId")).toBe("");
  });

  it("reset pelo pai com a lista aberta fecha a lista e cancela a busca pendente", async () => {
    render(PessoaPickerHarness);
    await digitar("Mar"); // busca debounced ainda pendente
    await fireEvent.click(screen.getByTestId("resetar"));
    await passarDebounce();

    expect(buscar).not.toHaveBeenCalled();
    expect(screen.queryByRole("listbox")).toBeNull();
    expect(caixa().value).toBe("");
  });

  it("prefill pelo pai depois de montado reflete na caixa", async () => {
    render(PessoaPickerHarness);
    await fireEvent.click(screen.getByTestId("preencher"));
    await waitFor(() => expect(caixa().value).toBe("Preenchida Por Fora"));
  });

  it("reset pelo pai com o modo criação aberto volta à busca", async () => {
    render(PessoaPickerHarness);
    await digitar("Ana Nova");
    await fireEvent.click(await screen.findByText("Criar pessoa"));
    expect(screen.getByLabelText("Nome")).toBeTruthy();

    await fireEvent.click(screen.getByTestId("resetar"));

    await waitFor(() => expect(screen.getByLabelText(ROTULO)).toBeTruthy());
    expect(screen.queryByLabelText("Nome")).toBeNull();
  });

  it("limpar os campos DIGITANDO no modo criação não volta à busca (é edição, não reset)", async () => {
    render(PessoaPickerHarness);
    await digitar("Ana");
    await fireEvent.click(await screen.findByText("Criar pessoa"));
    await fireEvent.input(screen.getByLabelText("Nome"), {
      target: { value: "" },
    });
    expect(screen.getByLabelText("Nome")).toBeTruthy();
  });
});
