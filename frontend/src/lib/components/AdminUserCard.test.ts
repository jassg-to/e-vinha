import { describe, it, expect, vi } from "vitest";
import { render, fireEvent } from "@testing-library/svelte";
import AdminUserCard from "./AdminUserCard.svelte";
import type { PessoaUsuario } from "$lib/types";

// Ver PessoaUsuarioCard.test.ts: AdminUserCard renderiza PessoaUsuarioCard →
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
    roles: { gestao: "admin" },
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

describe("AdminUserCard", () => {
  it("mostra a identidade da pessoa e o resumo dos papéis ativos recolhido", () => {
    const { getByText } = render(AdminUserCard, {
      props: {
        pessoa: makePessoa({ roles: { almoco: "voluntario" } }),
        viewerRoles: adminViewer,
        onGestaoChange: noop,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onMembrosChange: noop,
      },
    });
    expect(getByText("Alice Silva")).toBeTruthy();
    expect(getByText("voluntario")).toBeTruthy();
  });

  it("expande o editor de papéis ao clicar no chevron, sem quebrar por button aninhado", async () => {
    const { container, queryByText } = render(AdminUserCard, {
      props: {
        pessoa: makePessoa(),
        viewerRoles: adminViewer,
        onGestaoChange: noop,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onMembrosChange: noop,
      },
    });

    expect(queryByText("Almoço")).toBeNull();

    const chevron = container.querySelector<HTMLButtonElement>(".chevron-btn");
    expect(chevron).not.toBeNull();
    await fireEvent.click(chevron!);

    expect(queryByText("Almoço")).not.toBeNull();
  });

  it("chama onGestaoChange com o pessoaId ao alterar o papel de gestão no editor expandido", async () => {
    const onGestaoChange = vi.fn();
    const { container } = render(AdminUserCard, {
      props: {
        pessoa: makePessoa({ pessoaId: "p-abc" }),
        viewerRoles: adminViewer,
        onGestaoChange,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onMembrosChange: noop,
      },
    });

    await fireEvent.click(
      container.querySelector<HTMLButtonElement>(".chevron-btn")!,
    );
    const group = container.querySelector(
      '[aria-label="Papel no módulo Gestão"]',
    );
    const chip = group!.querySelector<HTMLButtonElement>(".chip.active");
    await fireEvent.click(chip!);

    // "admin" já ativo → clique revoga (toggle off).
    expect(onGestaoChange).toHaveBeenCalledWith("p-abc", "");
  });

  it("o bloco de identidade não fica aninhado dentro de um <button> (HTML válido, mesmo com vínculo aberto)", () => {
    const { container } = render(AdminUserCard, {
      props: {
        pessoa: makePessoa(),
        viewerRoles: adminViewer,
        onGestaoChange: noop,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onMembrosChange: noop,
        onVinculoChange: noop,
      },
    });
    const vinculoBtn = container.querySelector(".vinculo-actions button");
    expect(vinculoBtn).not.toBeNull();
    expect(vinculoBtn!.closest("button.chevron-btn")).toBeNull();
  });

  it("aplica a classe realcado quando a prop é true", () => {
    const { container } = render(AdminUserCard, {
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
    expect(container.querySelector(".user-row.realcado")).not.toBeNull();
  });

  it("não aplica a classe realcado sem a prop (padrão false)", () => {
    const { container } = render(AdminUserCard, {
      props: {
        pessoa: makePessoa(),
        viewerRoles: adminViewer,
        onGestaoChange: noop,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onMembrosChange: noop,
      },
    });
    expect(container.querySelector(".user-row.realcado")).toBeNull();
  });
});
