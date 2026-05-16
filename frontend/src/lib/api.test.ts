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

  it("syncUser returns typed UserDoc on 200", async () => {
    const expected = {
      uid: "uid-1",
      displayName: "Test User",
      email: "test@test.com",
      photoURL: "",
      roles: {},
      createdAt: "2024-01-01T00:00:00Z",
      lastLoginAt: "2024-01-01T00:00:00Z",
    };

    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => expected,
    });

    const result = await api.syncUser({
      displayName: "Test User",
      email: "test@test.com",
      photoURL: "",
    });

    expect(result.uid).toBe("uid-1");
    expect(result.roles).toEqual({});
  });

  it("patchRoles hits PATCH /api/v1/users/{uid}/roles with serialized body", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({}),
    });

    await api.patchRoles("uid-x", { almoco: "membro" });

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/users/uid-x/roles"),
      expect.objectContaining({
        method: "PATCH",
        body: JSON.stringify({ almoco: "membro" }),
      }),
    );
  });

  it("patchRoles hits PATCH /api/v1/users/{uid}/roles with gestao body", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({}),
    });

    await api.patchRoles("uid-y", { gestao: "admin" });

    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/users/uid-y/roles"),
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

  it("getAudit appends actorUid and targetUid filters as query string", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => [],
    });

    await api.getAudit({ actorUid: "a-1", targetUid: "t-2" });

    const [url] = mockFetch.mock.calls[0];
    expect(url).toContain("actorUid=a-1");
    expect(url).toContain("targetUid=t-2");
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
      name: "Maria",
      contact: "+14165551234",
      items: [
        {
          type: "tradicional" as const,
          categoria: "adulto" as const,
          quantidade: 2,
          notes: "",
        },
      ],
      productItems: [],
      extraCharge: 0,
      force: false,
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

  it("updateReserva PATCHes serialized payload to /api/v1/almoco/eventos/{id}/reservas/{reservaId}", async () => {
    mockFetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({ id: "rsv-2" }),
    });

    const payload = {
      name: "Pedro",
      contact: "",
      items: [
        {
          type: "simples" as const,
          categoria: "adulto" as const,
          quantidade: 3,
          notes: "",
        },
      ],
      productItems: [],
      extraCharge: 0,
      force: false,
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
});
