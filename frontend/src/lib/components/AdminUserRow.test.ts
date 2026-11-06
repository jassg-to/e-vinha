import { describe, it, expect, vi } from "vitest";
import { render } from "@testing-library/svelte";
import AdminUserRow from "./AdminUserRow.svelte";
import type { PessoaUsuario } from "$lib/types";

// Ver PessoaUsuarioCard.test.ts: AdminUserRow renderiza PessoaUsuarioCard →
// VinculoLoginDialog → PessoaPicker → $lib/api (estático), que puxa firebase
// se não mockado.
vi.mock("$lib/api", () => ({
  api: {
    vincularLogin: vi.fn(),
    desvincularLogin: vi.fn(),
    searchPessoasByNome: vi.fn().mockResolvedValue([]),
    searchPessoasByContato: vi.fn().mockResolvedValue([]),
    createPessoa: vi.fn(),
  },
}));

function makePessoa(overrides: Partial<PessoaUsuario> = {}): PessoaUsuario {
  return {
    pessoaId: "p1",
    nome: "Alice Silva",
    roles: {},
    logins: [
      {
        uid: "u1",
        displayName: "Alice",
        email: "alice@a.com",
        photoURL: "",
        createdAt: "2026-01-01T00:00:00Z",
        lastLoginAt: "2026-01-01T00:00:00Z",
      },
    ],
    versao: 1,
    ...overrides,
  };
}

const noop = vi.fn();
const adminViewer = { gestao: "admin" };

describe("AdminUserRow", () => {
  it("renderiza a identidade da pessoa e os quatro grupos de papel numa linha de tabela", () => {
    const { container, getByText } = render(AdminUserRow, {
      props: {
        pessoa: makePessoa(),
        viewerRoles: adminViewer,
        onGestaoChange: noop,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onMembrosChange: noop,
      },
    });
    expect(getByText("Alice Silva")).toBeTruthy();
    expect(container.querySelectorAll('[role="group"]').length).toBe(4);
  });

  it("chama onAlmocoChange com o pessoaId (não o uid do login) ao clicar num chip", () => {
    const onAlmocoChange = vi.fn();
    const { container } = render(AdminUserRow, {
      props: {
        pessoa: makePessoa({ pessoaId: "p-xyz" }),
        viewerRoles: adminViewer,
        onGestaoChange: noop,
        onAlmocoChange,
        onAtendimentoChange: noop,
        onMembrosChange: noop,
      },
    });
    const group = container.querySelector(
      '[aria-label="Papel no módulo Almoço"]',
    );
    const chip = group!.querySelector<HTMLButtonElement>(".chip");
    chip!.click();
    expect(onAlmocoChange).toHaveBeenCalledWith("p-xyz", "voluntario");
  });

  it("marca a linha como pending quando a pessoa não tem nenhum papel", () => {
    const { container } = render(AdminUserRow, {
      props: {
        pessoa: makePessoa({ roles: {} }),
        viewerRoles: adminViewer,
        onGestaoChange: noop,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onMembrosChange: noop,
      },
    });
    expect(container.querySelector("tr.pending")).not.toBeNull();
  });

  it("aplica a classe realcado quando a prop é true", () => {
    const { container } = render(AdminUserRow, {
      props: {
        pessoa: makePessoa(),
        viewerRoles: adminViewer,
        onGestaoChange: noop,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onMembrosChange: noop,
        realcado: true,
      },
    });
    expect(container.querySelector("tr.realcado")).not.toBeNull();
  });

  it("não aplica a classe realcado sem a prop (padrão false)", () => {
    const { container } = render(AdminUserRow, {
      props: {
        pessoa: makePessoa(),
        viewerRoles: adminViewer,
        onGestaoChange: noop,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onMembrosChange: noop,
      },
    });
    expect(container.querySelector("tr.realcado")).toBeNull();
  });
});
