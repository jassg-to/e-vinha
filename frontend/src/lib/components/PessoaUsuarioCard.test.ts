import { describe, it, expect, vi } from "vitest";
import { render } from "@testing-library/svelte";
import PessoaUsuarioCard from "./PessoaUsuarioCard.svelte";
import type { PessoaUsuario } from "$lib/types";

// PessoaUsuarioCard renderiza VinculoLoginDialog → PessoaPicker, que importa
// $lib/api estaticamente mesmo quando o painel de vínculo não está aberto.
// $lib/api real importa $lib/stores/auth → firebase/auth, que quebra em jsdom
// sem config de projeto Firebase real (auth/invalid-api-key). Mock evita a
// cadeia inteira, igual ao padrão de ProdutosManager.test.ts.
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
    roles: { almoco: "voluntario" },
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

describe("PessoaUsuarioCard", () => {
  it("mostra o nome da pessoa e todos os logins vinculados (agrupamento por pessoa)", () => {
    const pessoa = makePessoa({
      logins: [
        {
          uid: "u1",
          displayName: "Alice",
          email: "alice@a.com",
          photoURL: "",
          createdAt: "2026-01-01T00:00:00Z",
          lastLoginAt: "2026-01-01T00:00:00Z",
        },
        {
          uid: "u2",
          displayName: "Alice (trabalho)",
          email: "alice.trabalho@a.com",
          photoURL: "",
          createdAt: "2026-01-02T00:00:00Z",
          lastLoginAt: "2026-01-02T00:00:00Z",
        },
      ],
    });
    const { getByText } = render(PessoaUsuarioCard, {
      props: { pessoaUsuario: pessoa },
    });

    expect(getByText("Alice Silva")).toBeTruthy();
    expect(getByText("Alice")).toBeTruthy();
    expect(getByText("alice@a.com")).toBeTruthy();
    expect(getByText("Alice (trabalho)")).toBeTruthy();
    expect(getByText("alice.trabalho@a.com")).toBeTruthy();
  });

  it("mostra o aviso de papéis compartilhados só quando há mais de um login", () => {
    const umLogin = render(PessoaUsuarioCard, {
      props: { pessoaUsuario: makePessoa() },
    });
    expect(umLogin.queryByText(/papéis valem para todos os logins/i)).toBe(
      null,
    );
    umLogin.unmount();

    const doisLogins = render(PessoaUsuarioCard, {
      props: {
        pessoaUsuario: makePessoa({
          logins: [
            {
              uid: "u1",
              displayName: "Alice",
              email: "alice@a.com",
              photoURL: "",
              createdAt: "2026-01-01T00:00:00Z",
              lastLoginAt: "2026-01-01T00:00:00Z",
            },
            {
              uid: "u2",
              displayName: "Alice 2",
              email: "alice2@a.com",
              photoURL: "",
              createdAt: "2026-01-01T00:00:00Z",
              lastLoginAt: "2026-01-01T00:00:00Z",
            },
          ],
        }),
      },
    });
    expect(
      doisLogins.getByText(/papéis valem para todos os logins/i),
    ).toBeTruthy();
  });

  it("mostra o ícone de aguardando aprovação quando a pessoa não tem nenhum papel", () => {
    const { container } = render(PessoaUsuarioCard, {
      props: { pessoaUsuario: makePessoa({ roles: {} }) },
    });
    expect(
      container.querySelector('[aria-label="Aguardando aprovação"]'),
    ).not.toBeNull();
  });

  it("NÃO mostra controles de vínculo quando viewerRoles não é admin (defesa em profundidade)", () => {
    const { container } = render(PessoaUsuarioCard, {
      props: {
        pessoaUsuario: makePessoa(),
        viewerRoles: { almoco: "voluntario" },
        onVinculoChange: () => {},
      },
    });
    expect(container.querySelectorAll(".vinculo-actions").length).toBe(0);
  });

  it("NÃO mostra controles de vínculo quando onVinculoChange não é passado, mesmo para admin", () => {
    const { container } = render(PessoaUsuarioCard, {
      props: {
        pessoaUsuario: makePessoa(),
        viewerRoles: { gestao: "admin" },
      },
    });
    expect(container.querySelectorAll(".vinculo-actions").length).toBe(0);
  });

  it("mostra controles de vínculo por login quando viewerRoles.gestao === admin", () => {
    const pessoa = makePessoa({
      logins: [
        {
          uid: "u1",
          displayName: "Alice",
          email: "alice@a.com",
          photoURL: "",
          createdAt: "2026-01-01T00:00:00Z",
          lastLoginAt: "2026-01-01T00:00:00Z",
        },
        {
          uid: "u2",
          displayName: "Alice 2",
          email: "alice2@a.com",
          photoURL: "",
          createdAt: "2026-01-01T00:00:00Z",
          lastLoginAt: "2026-01-01T00:00:00Z",
        },
      ],
    });
    const { container } = render(PessoaUsuarioCard, {
      props: {
        pessoaUsuario: pessoa,
        viewerRoles: { gestao: "admin" },
        onVinculoChange: () => {},
      },
    });
    // Um bloco de ações de vínculo por login (2 logins → 2 blocos).
    expect(container.querySelectorAll(".vinculo-actions").length).toBe(2);
  });
});
