import { describe, it, expect, vi, beforeEach } from "vitest";

vi.mock("$app/navigation", () => ({
  goto: vi.fn(),
}));

vi.mock("$lib/stores/auth", () => ({
  refreshToken: vi.fn().mockResolvedValue("test-token"),
}));

vi.mock("$lib/stores/snackbar", () => ({
  snackbarStore: {
    subscribe: vi.fn(() => () => {}),
    show: vi.fn(),
    dismiss: vi.fn(),
    clear: vi.fn(),
  },
}));

import { goto } from "$app/navigation";
import { refreshToken } from "$lib/stores/auth";
import { snackbarStore } from "$lib/stores/snackbar";
import { api } from "$lib/api";

describe("api", () => {
  const mockFetch = vi.fn();

  beforeEach(() => {
    vi.clearAllMocks();
    vi.stubGlobal("fetch", mockFetch);
    vi.mocked(refreshToken).mockResolvedValue("test-token");
  });

  it("injects Authorization Bearer header", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => [],
    });

    await api.listUsers();

    expect(mockFetch).toHaveBeenCalledWith(
      expect.any(String),
      expect.objectContaining({
        headers: expect.objectContaining({
          Authorization: "Bearer test-token",
        }),
      }),
    );
  });

  it("searchPessoas manda a entrada em ?q=, com encode", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => [],
    });

    await api.searchPessoas("+1 (416) 555-1234 & maria");

    const [url] = mockFetch.mock.calls[0];
    expect(url).toContain(
      "/api/v1/pessoas?q=" + encodeURIComponent("+1 (416) 555-1234 & maria"),
    );
    expect(url).not.toContain("nome=");
    expect(url).not.toContain("contato=");
  });

  it("calls refreshToken before sending each request", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => [],
    });

    await api.listUsers();

    expect(refreshToken).toHaveBeenCalledOnce();
  });

  it('calls goto("/login") and shows snackbar when API returns 401', async () => {
    mockFetch.mockResolvedValue({
      ok: false,
      status: 401,
      json: async () => ({ error: "unauthenticated" }),
    });

    await expect(api.listUsers()).rejects.toThrow("unauthenticated");
    expect(goto).toHaveBeenCalledWith("/login");
    expect(snackbarStore.show).toHaveBeenCalledWith({
      text: "Sessão expirada. Faça login novamente.",
      severity: "error",
    });
  });

  it("syncUser returns typed SessaoDoc on 200", async () => {
    const expected = {
      uid: "uid-1",
      pessoaId: "p1",
      nome: "Test User",
      roles: {},
      createdAt: "2024-01-01T00:00:00Z",
      lastLoginAt: "2024-01-01T00:00:00Z",
    };

    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => expected,
    });

    const result = await api.syncUser();

    const [, init] = mockFetch.mock.calls[0];
    expect(init.method).toBe("POST");
    expect(init.body).toBeUndefined();
    expect(result.uid).toBe("uid-1");
    expect(result.pessoaId).toBe("p1");
    expect(result.roles).toEqual({});
  });

  it("reresolverSessao POSTs to /api/v1/auth/reresolve with no body (D6)", async () => {
    const expected = {
      uid: "uid-1",
      pessoaId: "p-canonico",
      nome: "Test User",
      roles: { almoco: "voluntario" },
      createdAt: "2024-01-01T00:00:00Z",
      lastLoginAt: "2024-01-01T00:00:00Z",
    };
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => expected,
    });

    const result = await api.reresolverSessao();

    const [url, options] = mockFetch.mock.calls[0];
    expect(url).toMatch(/\/api\/v1\/auth\/reresolve$/);
    expect(options?.method).toBe("POST");
    expect(options?.body).toBeUndefined();
    expect(result.pessoaId).toBe("p-canonico");
  });

  it("patchRoles hits PATCH /api/v1/pessoas/{pessoaId}/roles with serialized body", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({}),
    });

    await api.patchRoles("pessoa-x", { almoco: "voluntario" });

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/pessoas/pessoa-x/roles"),
      expect.objectContaining({
        method: "PATCH",
        body: JSON.stringify({ almoco: "voluntario" }),
      }),
    );
  });

  it("patchRoles hits PATCH /api/v1/pessoas/{pessoaId}/roles with gestao body", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({}),
    });

    await api.patchRoles("pessoa-y", { gestao: "admin" });

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/pessoas/pessoa-y/roles"),
      expect.objectContaining({
        method: "PATCH",
        body: JSON.stringify({ gestao: "admin" }),
      }),
    );
  });

  it("getAudit without params hits /api/v1/audit with no query string", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => [],
    });

    await api.getAudit();

    const [url] = mockFetch.mock.calls[0];
    expect(url).toMatch(/\/api\/v1\/audit$/);
  });

  it("getAudit appends actorPessoaId and targetId filters as query string", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => [],
    });

    await api.getAudit({ actorPessoaId: "a-1", targetId: "t-2" });

    const [url] = mockFetch.mock.calls[0];
    expect(url).toContain("actorPessoaId=a-1");
    expect(url).toContain("targetId=t-2");
  });

  it("throws with status when API returns non-401 error and parses error body", async () => {
    mockFetch.mockResolvedValue({
      ok: false,
      status: 500,
      statusText: "Server Error",
      json: async () => ({ error: "boom" }),
    });

    await expect(api.listUsers()).rejects.toMatchObject({
      message: "boom",
      status: 500,
    });
    expect(goto).not.toHaveBeenCalled();
  });

  it("falls back to statusText when error body is not valid JSON", async () => {
    mockFetch.mockResolvedValue({
      ok: false,
      status: 500,
      statusText: "Server Error",
      json: async () => {
        throw new Error("invalid json");
      },
    });

    await expect(api.listUsers()).rejects.toMatchObject({
      message: "Server Error",
      status: 500,
    });
  });

  it("listEventos hits GET /api/v1/almoco/eventos", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => [],
    });

    await api.listEventos();

    const [url, options] = mockFetch.mock.calls[0];
    expect(url).toMatch(/\/api\/v1\/almoco\/eventos$/);
    // GET é o default — sem method explícito.
    expect(options?.method).toBeUndefined();
  });

  it("createEvento POSTs serialized payload to /api/v1/almoco/eventos", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 201,
      json: async () => ({ id: "ev-1" }),
    });

    const payload = { date: "2026-07-01", precoAdulto: 2500 };
    await api.createEvento(payload);

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/almoco/eventos"),
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify(payload),
      }),
    );
  });

  it("updateEvento PATCHes serialized payload to /api/v1/almoco/eventos/{id}", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({ id: "ev-2" }),
    });

    const payload = { precoAdulto: 3000 };
    await api.updateEvento("ev-2", payload);

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/almoco/eventos/ev-2"),
      expect.objectContaining({
        method: "PATCH",
        body: JSON.stringify(payload),
      }),
    );
  });

  it("deleteEvento DELETEs /api/v1/almoco/eventos/{id}", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({ eventoId: "ev-3", reservasRemovidas: 0 }),
    });

    const res = await api.deleteEvento("ev-3");

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/almoco/eventos/ev-3"),
      expect.objectContaining({ method: "DELETE" }),
    );
    expect(res.reservasRemovidas).toBe(0);
  });

  it("propagates error status from createEvento (409 proximidade)", async () => {
    mockFetch.mockResolvedValue({
      ok: false,
      status: 409,
      json: async () => ({ error: "já existe um evento a menos de 15 dias" }),
    });

    await expect(
      api.createEvento({ date: "2026-07-01" }),
    ).rejects.toMatchObject({
      message: "já existe um evento a menos de 15 dias",
      status: 409,
    });
  });

  it("409 com estouros: o erro lançado carrega status e estouros (lancamento-almoco D2)", async () => {
    mockFetch.mockResolvedValue({
      ok: false,
      status: 409,
      json: async () => ({
        error: "Sem vaga de walk-in: vegana.",
        estouros: [{ motivo: "vaga", nome: "vegana" }],
      }),
    });
    await expect(
      api.updateReserva("ev-1", "r-1", {
        items: [],
        productItems: [],
        extraCharge: 0,
        force: false,
        anotacao: "",
      }),
    ).rejects.toMatchObject({
      status: 409,
      estouros: [{ motivo: "vaga", nome: "vegana" }],
    });
  });

  it("409 sem estouros: estouros fica indefinido", async () => {
    mockFetch.mockResolvedValue({
      ok: false,
      status: 409,
      json: async () => ({
        error: "evento fora da janela de edição de 90 dias",
      }),
    });
    const err = await api.deleteReserva("ev-1", "r-1").catch((e) => e);
    expect(err.status).toBe(409);
    expect(err.estouros).toBeUndefined();
  });

  it("compras: list/create/update/delete batem nas rotas certas", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({}),
    });
    await api.listCompras("ev-1");
    await api.createCompra("ev-1", { descricao: "Farinha", valor: 1200 });
    await api.updateCompra("ev-1", "c-1", {
      descricao: "Farinha",
      valor: 1000,
    });
    await api.deleteCompra("ev-1", "c-1");
    const calls = mockFetch.mock.calls.map(([u, o]) => [
      String(u).replace(/^.*\/api/, "/api"),
      o?.method,
    ]);
    expect(calls).toEqual([
      ["/api/v1/almoco/eventos/ev-1/compras", undefined],
      ["/api/v1/almoco/eventos/ev-1/compras", "POST"],
      ["/api/v1/almoco/eventos/ev-1/compras/c-1", "PATCH"],
      ["/api/v1/almoco/eventos/ev-1/compras/c-1", "DELETE"],
    ]);
  });

  it("listProdutos hits GET /api/v1/almoco/eventos/{id}/produtos", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => [],
    });

    await api.listProdutos("ev-1");

    const [url, options] = mockFetch.mock.calls[0];
    expect(url).toMatch(/\/api\/v1\/almoco\/eventos\/ev-1\/produtos$/);
    expect(options?.method).toBeUndefined();
  });

  it("createProduto POSTs serialized payload to /api/v1/almoco/eventos/{id}/produtos", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 201,
      json: async () => ({ id: "prod-1" }),
    });

    const payload = {
      name: "Guaraná",
      category: "bebida" as const,
      price: 250,
      remaining: -1,
    };
    await api.createProduto("ev-1", payload);

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/almoco/eventos/ev-1/produtos"),
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify(payload),
      }),
    );
  });

  it("updateProduto PATCHes serialized payload to /api/v1/almoco/eventos/{id}/produtos/{produtoId}", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({ id: "prod-2" }),
    });

    const payload = { price: 300 };
    await api.updateProduto("ev-2", "prod-2", payload);

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/almoco/eventos/ev-2/produtos/prod-2"),
      expect.objectContaining({
        method: "PATCH",
        body: JSON.stringify(payload),
      }),
    );
  });

  it("deleteProduto DELETEs /api/v1/almoco/eventos/{id}/produtos/{produtoId}", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({ produtoId: "prod-3" }),
    });

    const res = await api.deleteProduto("ev-3", "prod-3");

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/almoco/eventos/ev-3/produtos/prod-3"),
      expect.objectContaining({ method: "DELETE" }),
    );
    expect(res.produtoId).toBe("prod-3");
  });

  it("listReservas hits GET /api/v1/almoco/eventos/{id}/reservas", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => [],
    });

    await api.listReservas("ev-1");

    const [url, options] = mockFetch.mock.calls[0];
    expect(url).toMatch(/\/api\/v1\/almoco\/eventos\/ev-1\/reservas$/);
    expect(options?.method).toBeUndefined();
  });

  it("createReserva POSTs serialized payload to /api/v1/almoco/eventos/{id}/reservas", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 201,
      json: async () => ({ id: "rsv-1" }),
    });

    const payload = {
      items: [
        {
          type: "tradicional" as const,
          categoria: "adulto" as const,
          quantidade: 2,
        },
      ],
      productItems: [],
      extraCharge: 0,
      force: false,
      pessoaId: "pessoa-abc",
      anotacao: "",
    };
    await api.createReserva("ev-1", payload);

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/almoco/eventos/ev-1/reservas"),
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify(payload),
      }),
    );
  });

  it("createReserva inclui pessoaId no corpo quando setado (catalogo-pessoas-almoco)", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 201,
      json: async () => ({ id: "rsv-1" }),
    });

    const payload = {
      items: [],
      productItems: [],
      extraCharge: 0,
      force: false,
      pessoaId: "pessoa-abc",
      anotacao: "",
    };
    await api.createReserva("ev-1", payload);

    const [, options] = mockFetch.mock.calls[0];
    const body = JSON.parse(options?.body as string);
    expect(body.pessoaId).toBe("pessoa-abc");
  });

  it("updateReserva PATCHes serialized payload to /api/v1/almoco/eventos/{id}/reservas/{reservaId}", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({ id: "rsv-2" }),
    });

    const payload = {
      items: [
        {
          type: "simples" as const,
          categoria: "adulto" as const,
          quantidade: 3,
        },
      ],
      productItems: [],
      extraCharge: 0,
      force: false,
      anotacao: "",
    };
    await api.updateReserva("ev-2", "rsv-2", payload);

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/almoco/eventos/ev-2/reservas/rsv-2"),
      expect.objectContaining({
        method: "PATCH",
        body: JSON.stringify(payload),
      }),
    );
  });

  it("splitReserva POSTs pessoaId de cada lado quando setado (catalogo-pessoas-almoco)", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({ original: { id: "rsv-2" }, nova: { id: "rsv-3" } }),
    });

    const payload = {
      left: {
        items: [],
        productItems: [],
        extraCharge: 0,
        payments: [],
        pessoaId: "pessoa-esquerda",
        anotacao: "",
      },
      right: {
        items: [],
        productItems: [],
        extraCharge: 0,
        payments: [],
        pessoaId: "pessoa-direita",
        anotacao: "",
      },
    };
    await api.splitReserva("ev-2", "rsv-2", payload);

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining(
        "/api/v1/almoco/eventos/ev-2/reservas/rsv-2/divisao",
      ),
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify(payload),
      }),
    );
  });

  it("deleteReserva DELETEs /api/v1/almoco/eventos/{id}/reservas/{reservaId}", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({ reservaId: "rsv-3", eventoId: "ev-3" }),
    });

    const res = await api.deleteReserva("ev-3", "rsv-3");

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/almoco/eventos/ev-3/reservas/rsv-3"),
      expect.objectContaining({ method: "DELETE" }),
    );
    expect(res.reservaId).toBe("rsv-3");
    expect(res.eventoId).toBe("ev-3");
  });

  it("revokePayment DELETEs /api/v1/almoco/eventos/{id}/reservas/{reservaId}/pagamentos/{index} with body", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({ id: "rsv-4" }),
    });

    const payload = {
      expected: { method: "dinheiro" as const, amount: 1000 },
      expectedCount: 2,
    };
    await api.revokePayment("ev-4", "rsv-4", 1, payload);

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining(
        "/api/v1/almoco/eventos/ev-4/reservas/rsv-4/pagamentos/1",
      ),
      expect.objectContaining({
        method: "DELETE",
        body: JSON.stringify(payload),
      }),
    );
  });

  it("editPayment PATCHes /api/v1/almoco/eventos/{id}/reservas/{reservaId}/pagamentos/{index} with body", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({ id: "rsv-5" }),
    });

    const payload = {
      expected: { method: "square" as const, amount: 500 },
      expectedCount: 1,
      method: "etransfer" as const,
      amount: 750,
    };
    await api.editPayment("ev-5", "rsv-5", 0, payload);

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining(
        "/api/v1/almoco/eventos/ev-5/reservas/rsv-5/pagamentos/0",
      ),
      expect.objectContaining({
        method: "PATCH",
        body: JSON.stringify(payload),
      }),
    );
  });

  it("revokePayment exposes status 409 on conflict error", async () => {
    mockFetch.mockResolvedValue({
      ok: false,
      status: 409,
      json: async () => ({
        error:
          "os pagamentos mudaram desde que você abriu — recarregue e tente de novo",
      }),
    });

    await expect(
      api.revokePayment("ev-6", "rsv-6", 0, {
        expected: { method: "dinheiro" as const, amount: 1000 },
        expectedCount: 1,
      }),
    ).rejects.toMatchObject({
      message:
        "os pagamentos mudaram desde que você abriu — recarregue e tente de novo",
      status: 409,
    });
  });

  it("editPayment exposes status 409 on conflict error", async () => {
    mockFetch.mockResolvedValue({
      ok: false,
      status: 409,
      json: async () => ({
        error:
          "os pagamentos mudaram desde que você abriu — recarregue e tente de novo",
      }),
    });

    await expect(
      api.editPayment("ev-7", "rsv-7", 0, {
        expected: { method: "dinheiro" as const, amount: 1000 },
        expectedCount: 1,
        method: "square" as const,
        amount: 1500,
      }),
    ).rejects.toMatchObject({
      message:
        "os pagamentos mudaram desde que você abriu — recarregue e tente de novo",
      status: 409,
    });
  });

  it("previewMergePessoas hits GET /api/v1/pessoas/merge/preview with targetId and duplicateId", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({
        target: {},
        duplicate: {},
        resolvedTargetId: "t-1",
        resolvedDuplicateId: "d-1",
        consolidaMembro: false,
        podeConcluir: true,
        motivoBloqueio: "",
        referencias: { reservas: 0, agendamentos: 0, membros: 0, logins: 0 },
      }),
    });

    await api.previewMergePessoas("t-1", "d-1");

    const [url, options] = mockFetch.mock.calls[0];
    expect(url).toMatch(/\/api\/v1\/pessoas\/merge\/preview\?/);
    expect(url).toContain("targetId=t-1");
    expect(url).toContain("duplicateId=d-1");
    expect(options?.method).toBeUndefined();
  });

  it("mergePessoas posts to /api/v1/pessoas/merge with the origem selectors", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({
        target: { id: "t-1", name: "Sobrevivente" },
        resolvedTargetId: "t-1",
        resolvedDuplicateId: "d-1",
        reapontadas: { reservas: 2, agendamentos: 1, membros: 0, logins: 1 },
        consolidouMembro: false,
        residuo: { reservas: 0, agendamentos: 0, membros: 0, logins: 0 },
      }),
    });

    const result = await api.mergePessoas({
      targetId: "t-1",
      duplicateId: "d-1",
      name: "target",
      contact: "duplicate",
      endereco: "target",
      telefoneMembro: "target",
      autorizaImagem: "target",
    });

    const [url, options] = mockFetch.mock.calls[0];
    expect(url).toMatch(/\/api\/v1\/pessoas\/merge$/);
    expect(options?.method).toBe("POST");
    expect(JSON.parse(options?.body as string)).toEqual({
      targetId: "t-1",
      duplicateId: "d-1",
      name: "target",
      contact: "duplicate",
      endereco: "target",
      telefoneMembro: "target",
      autorizaImagem: "target",
    });
    expect(result.reapontadas).toEqual({
      reservas: 2,
      agendamentos: 1,
      membros: 0,
      logins: 1,
    });
    // D7: residuo desserializa como Referencias com os 4 campos, não mais
    // um número único (residuoPendente).
    expect(result.residuo).toEqual({
      reservas: 0,
      agendamentos: 0,
      membros: 0,
      logins: 0,
    });
  });

  it("mergePessoas exposes status 403 when consolidation lacks secretario", async () => {
    mockFetch.mockResolvedValue({
      ok: false,
      status: 403,
      json: async () => ({
        error:
          "Ambas as pessoas possuem registro de membro. Concluir esta mesclagem exige papel de secretário no módulo Membros.",
      }),
    });

    await expect(
      api.mergePessoas({
        targetId: "t-1",
        duplicateId: "d-1",
        name: "target",
        contact: "target",
        endereco: "target",
        telefoneMembro: "target",
        autorizaImagem: "target",
      }),
    ).rejects.toMatchObject({
      message:
        "Ambas as pessoas possuem registro de membro. Concluir esta mesclagem exige papel de secretário no módulo Membros.",
      status: 403,
    });
  });
});
