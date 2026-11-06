import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, fireEvent } from "@testing-library/svelte";
import VinculoLoginDialog from "./VinculoLoginDialog.svelte";
import type { LoginInfo, Pessoa } from "$lib/types";

vi.mock("$lib/api", () => ({
  api: {
    vincularLogin: vi.fn(),
    desvincularLogin: vi.fn(),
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

function makePessoa(overrides: Partial<Pessoa> = {}): Pessoa {
  return {
    id: "p-destino",
    name: "Bianca Souza",
    nameFold: "bianca souza",
    contact: "",
    phoneKey: "",
    usernameKey: "",
    nicknames: [],
    uids: [],
    createdAt: "2026-07-01T00:00:00Z",
    createdBy: "p-x",
    updatedAt: "2026-07-01T00:00:00Z",
    mergedInto: "",
    mergedAt: null,
    ...overrides,
  };
}

const login: LoginInfo = {
  uid: "u1",
  displayName: "Alice",
  email: "alice@a.com",
  photoURL: "",
  createdAt: "2026-01-01T00:00:00Z",
  lastLoginAt: "2026-01-01T00:00:00Z",
};

describe("VinculoLoginDialog", () => {
  beforeEach(() => vi.clearAllMocks());

  it("renderiza os dois botões de ação (vincular/desvincular) e nenhum painel aberto", () => {
    const { getByLabelText, container } = render(VinculoLoginDialog, {
      props: { login, onDone: vi.fn() },
    });
    expect(getByLabelText(/vincular alice a outra pessoa/i)).toBeTruthy();
    expect(getByLabelText(/desvincular alice/i)).toBeTruthy();
    expect(container.querySelector(".vinculo-panel")).toBeNull();
  });

  it("abre o painel de desvínculo e confirma: chama api.desvincularLogin(uid) e onDone()", async () => {
    vi.mocked(api.desvincularLogin).mockResolvedValue(
      // @ts-expect-error resultado simplificado
      { pessoaId: "p-nova" },
    );
    const onDone = vi.fn();
    const { getByLabelText, getByText } = render(VinculoLoginDialog, {
      props: { login, onDone },
    });

    await fireEvent.click(getByLabelText(/desvincular alice/i));
    expect(getByText(/desvincular alice\?/i)).toBeTruthy();

    await fireEvent.click(getByText("Desvincular"));

    expect(api.desvincularLogin).toHaveBeenCalledWith("u1");
    expect(onDone).toHaveBeenCalledTimes(1);
  });

  it("cancelar no painel de desvínculo fecha sem chamar a API", async () => {
    const { getByLabelText, getByText, queryByText } = render(
      VinculoLoginDialog,
      { props: { login, onDone: vi.fn() } },
    );

    await fireEvent.click(getByLabelText(/desvincular alice/i));
    await fireEvent.click(getByText("Cancelar"));

    expect(api.desvincularLogin).not.toHaveBeenCalled();
    expect(queryByText(/desvincular alice\?/i)).toBeNull();
  });

  it("vincula a uma pessoa escolhida no PessoaPicker: chama api.vincularLogin(uid, pessoaId) e onDone()", async () => {
    vi.mocked(api.searchPessoasByNome).mockResolvedValue([makePessoa()]);
    vi.mocked(api.vincularLogin).mockResolvedValue(
      // @ts-expect-error resultado simplificado
      { pessoaId: "p-destino" },
    );
    const onDone = vi.fn();
    const { getByLabelText, findByText, getByText, container } = render(
      VinculoLoginDialog,
      { props: { login, onDone } },
    );

    await fireEvent.click(getByLabelText(/vincular alice a outra pessoa/i));
    const nameInput =
      container.querySelector<HTMLInputElement>('input[type="text"]')!;
    await fireEvent.input(nameInput, { target: { value: "Bianca" } });

    const sugestao = await findByText("Bianca Souza");
    await fireEvent.click(sugestao);

    const vincularBtn = getByText("Vincular");
    await fireEvent.click(vincularBtn);

    expect(api.vincularLogin).toHaveBeenCalledWith("u1", "p-destino");
    expect(onDone).toHaveBeenCalledTimes(1);
  });
});
