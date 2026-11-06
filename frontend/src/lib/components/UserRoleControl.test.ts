import { describe, it, expect, vi } from "vitest";
import { render } from "@testing-library/svelte";
import UserRoleControl from "./UserRoleControl.svelte";
import type { PessoaUsuario } from "$lib/types";

const noop = vi.fn();

function makePessoa(roles: Record<string, string> = {}): PessoaUsuario {
  return {
    pessoaId: "p1",
    nome: "Test",
    roles,
    logins: [
      {
        uid: "u1",
        displayName: "Test",
        email: "test@test.com",
        photoURL: "",
        createdAt: "2026-01-01T00:00:00Z",
        lastLoginAt: "2026-01-01T00:00:00Z",
      },
    ],
    versao: 1,
  };
}

const adminViewer = { gestao: "admin", almoco: "voluntario" };

describe("UserRoleControl", () => {
  it("renders four role groups", () => {
    const { container } = render(UserRoleControl, {
      props: {
        pessoa: makePessoa(),
        viewerRoles: adminViewer,
        canEdit: true,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onGestaoChange: noop,
        onMembrosChange: noop,
      },
    });
    expect(container.querySelectorAll('[role="group"]').length).toBe(4);
  });

  it("all chips disabled when canEdit=false", () => {
    const { container } = render(UserRoleControl, {
      props: {
        pessoa: makePessoa(),
        viewerRoles: adminViewer,
        canEdit: false,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onGestaoChange: noop,
        onMembrosChange: noop,
      },
    });
    const chips = container.querySelectorAll<HTMLButtonElement>(".chip");
    expect(chips.length).toBeGreaterThan(0);
    chips.forEach((c) => expect(c.disabled).toBe(true));
  });

  it("each row has min-height via role-row class", () => {
    const { container } = render(UserRoleControl, {
      props: {
        pessoa: makePessoa(),
        viewerRoles: adminViewer,
        canEdit: true,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onGestaoChange: noop,
        onMembrosChange: noop,
      },
    });
    expect(container.querySelectorAll(".role-row").length).toBe(4);
  });

  it("renders the Membros row with voluntário/secretário options and calls onMembrosChange with the pessoaId", () => {
    const onMembrosChange = vi.fn();
    const { container } = render(UserRoleControl, {
      props: {
        pessoa: makePessoa(),
        viewerRoles: adminViewer,
        canEdit: true,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onGestaoChange: noop,
        onMembrosChange,
      },
    });
    const group = container.querySelector(
      '[aria-label="Papel no módulo Membros"]',
    );
    expect(group).not.toBeNull();
    const chips = group!.querySelectorAll<HTMLButtonElement>(".chip");
    expect(Array.from(chips).map((c) => c.textContent?.trim())).toEqual([
      "voluntário",
      "secretário",
    ]);
    chips[1].click();
    expect(onMembrosChange).toHaveBeenCalledWith("p1", "secretario");
  });
});
