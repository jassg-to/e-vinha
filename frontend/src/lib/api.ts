import { goto } from "$app/navigation";
import { refreshToken } from "$lib/stores/auth";
import { snackbarStore } from "$lib/stores/snackbar";
import type {
  UserDoc,
  AuditEntry,
  RolesPayload,
  Evento,
  ContaDenominacoes,
  Produto,
  Reserva,
  SplitReservaResult,
} from "$lib/types";

export type {
  UserDoc,
  AuditEntry,
  RolesPayload,
  Evento,
  ContaDenominacoes,
  Produto,
  Reserva,
  SplitReservaResult,
};

// Payloads de evento: preços/capacidades em centavos; campos opcionais (ausente
// → copia do mais recente no create / no-op no update).
// Ordem de preços: adulto → infantil → pote → takeout-completo.
export interface CreateEventoPayload {
  date: string;
  precoAdulto?: number;
  precoInfantil?: number;
  precoPote?: number;
  precoTakeoutCompleto?: number;
  meatCapacity?: number;
  veganCapacity?: number;
}

export interface UpdateEventoPayload {
  date?: string;
  precoAdulto?: number;
  precoInfantil?: number;
  precoPote?: number;
  precoTakeoutCompleto?: number;
  meatCapacity?: number;
  veganCapacity?: number;
}

export interface UpdatePoolsPayload {
  tradicionalWalkinRemaining?: number;
  simplesWalkinRemaining?: number;
  veganWalkinRemaining?: number;
}

// FundoCaixaPayload é o corpo de PATCH /almoco/eventos/{id}/fundo-caixa.
// Todos os campos são opcionais: ausente → no-op (mantém o valor existente — AD-031).
// Pelo menos um campo deve ser informado. NÃO inclui UpdateEventoPayload.
// fundoFinalIncluiInicial: ausente = no-op (AD-035).
export interface FundoCaixaPayload {
  fundoCaixaInicial?: ContaDenominacoes;
  fundoCaixaFinal?: ContaDenominacoes;
  fundoFinalIncluiInicial?: boolean;
}

// Payloads de produto: price/remaining em centavos/inteiro; campos ausentes = no-op no update.
export interface CreateProdutoPayload {
  name: string;
  category: "bebida" | "sobremesa";
  price: number; // centavos CAD, > 0
  remaining: number; // -1 (ilimitado) ou >= 0
}

export interface UpdateProdutoPayload {
  name?: string;
  price?: number;
  remaining?: number;
}

// RegisterPaymentPayload é o corpo de POST .../pagamentos.
// amount em centavos CAD (>0); method ∈ {dinheiro, square, etransfer}.
// O frontend filtra entradas com amount==0 antes de enviar.
export interface RegisterPaymentPayload {
  payments: Array<{
    method: "dinheiro" | "square" | "etransfer";
    amount: number; // centavos CAD, > 0
  }>;
}

// RevokePaymentPayload é o corpo de DELETE .../pagamentos/{index}.
// expected = valor que o cliente vê na posição {index}; expectedCount = payments.length visto pelo cliente.
// Ambos são detecção otimista de concorrência (409 se divergir).
export interface RevokePaymentPayload {
  expected: { method: "dinheiro" | "square" | "etransfer"; amount: number };
  expectedCount: number; // payments.length que o cliente via
}

// EditPaymentPayload é o corpo de PATCH .../pagamentos/{index}.
// expected/expectedCount = estado atual visto pelo cliente (concorrência); method/amount = novo valor.
export interface EditPaymentPayload {
  expected: { method: "dinheiro" | "square" | "etransfer"; amount: number };
  expectedCount: number;
  method: "dinheiro" | "square" | "etransfer";
  amount: number;
}

// Payloads de reserva: full-array replace (sem ponteiros).
// O frontend reenvia o conjunto mutável completo reconstruído do estado atual.
// Payloads de divisão de reserva.
// O backend valida conservação (Σ dos dois lados = original).
// amount ≥ 0 em Payments (zero = método não-alocado, filtrado pelo backend antes de persistir).
export interface SplitSidePayload {
  name: string;
  contact: string;
  items: ReservaItemPayload[];
  productItems: ProductItemPayload[];
  extraCharge: number;
  payments: Array<{
    method: "dinheiro" | "square" | "etransfer";
    amount: number;
  }>;
}

export interface SplitReservaPayload {
  left: SplitSidePayload; // reserva original (mantém ID)
  right: SplitSidePayload; // reserva nova (novo doc)
  checkInNova?: boolean; // true = nova recebe checkedInAt=agora (BR-RSV-022, divisão pelo caixa); ausente/false = herda da original (BR-RSV-026)
}

export interface ReservaItemPayload {
  type: "tradicional" | "simples" | "vegana";
  categoria: "adulto" | "infantil" | "pote" | "takeout-completo";
  quantidade: number;
  notes: string;
}

export interface ProductItemPayload {
  produtoId: string;
  quantity: number;
}

export interface ReservaPayload {
  name: string;
  contact: string;
  items: ReservaItemPayload[];
  productItems: ProductItemPayload[];
  extraCharge: number;
  force: boolean;
  // walkIn: criação pelo Caixa de quem chega sem reserva — nasce presente
  // (checkedInAt = agora). Só createReserva respeita. Opcional p/ compat.
  walkIn?: boolean;
}

const BASE_URL = import.meta.env.VITE_API_BASE_URL ?? "";

async function apiFetch<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  const token = await refreshToken();

  const response = await fetch(`${BASE_URL}${path}`, {
    ...options,
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
      ...(options.headers ?? {}),
    },
  });

  if (response.status === 401) {
    snackbarStore.show({
      text: "Sessão expirada. Faça login novamente.",
      severity: "error",
    });
    goto("/login");
    throw new Error("unauthenticated");
  }

  if (!response.ok) {
    const body = await response
      .json()
      .catch(() => ({ error: response.statusText }));
    throw Object.assign(new Error(body.error ?? "api error"), {
      status: response.status,
    });
  }

  return response.json() as Promise<T>;
}

export const api = {
  syncUser(profile: {
    displayName: string;
    email: string;
    photoURL: string;
  }): Promise<UserDoc> {
    return apiFetch("/api/v1/auth/sync", {
      method: "POST",
      body: JSON.stringify(profile),
    });
  },

  listUsers(): Promise<UserDoc[]> {
    return apiFetch("/api/v1/users");
  },

  patchRoles(uid: string, payload: RolesPayload): Promise<UserDoc> {
    return apiFetch(`/api/v1/users/${uid}/roles`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
  },

  getAudit(params?: {
    actorUid?: string;
    targetUid?: string;
  }): Promise<AuditEntry[]> {
    const qs = new URLSearchParams();
    if (params?.actorUid) qs.set("actorUid", params.actorUid);
    if (params?.targetUid) qs.set("targetUid", params.targetUid);
    const query = qs.toString() ? `?${qs.toString()}` : "";
    return apiFetch(`/api/v1/audit${query}`);
  },

  listEventos(): Promise<Evento[]> {
    return apiFetch("/api/v1/almoco/eventos");
  },

  createEvento(payload: CreateEventoPayload): Promise<Evento> {
    return apiFetch("/api/v1/almoco/eventos", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  updateEvento(id: string, payload: UpdateEventoPayload): Promise<Evento> {
    return apiFetch(`/api/v1/almoco/eventos/${id}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
  },

  updatePools(eventoId: string, payload: UpdatePoolsPayload): Promise<Evento> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/pools`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
  },

  updateFundoCaixa(
    eventoId: string,
    payload: FundoCaixaPayload,
  ): Promise<Evento> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/fundo-caixa`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
  },

  deleteEvento(id: string): Promise<{
    eventoId: string;
    reservasRemovidas: number;
    produtosRemovidos: number;
  }> {
    return apiFetch(`/api/v1/almoco/eventos/${id}`, {
      method: "DELETE",
    });
  },

  listProdutos(eventoId: string): Promise<Produto[]> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/produtos`);
  },

  createProduto(
    eventoId: string,
    payload: CreateProdutoPayload,
  ): Promise<Produto> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/produtos`, {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  updateProduto(
    eventoId: string,
    produtoId: string,
    payload: UpdateProdutoPayload,
  ): Promise<Produto> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/produtos/${produtoId}`,
      {
        method: "PATCH",
        body: JSON.stringify(payload),
      },
    );
  },

  deleteProduto(
    eventoId: string,
    produtoId: string,
  ): Promise<{ produtoId: string }> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/produtos/${produtoId}`,
      {
        method: "DELETE",
      },
    );
  },

  listReservas(eventoId: string): Promise<Reserva[]> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/reservas`);
  },

  createReserva(eventoId: string, payload: ReservaPayload): Promise<Reserva> {
    return apiFetch(`/api/v1/almoco/eventos/${eventoId}/reservas`, {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },

  updateReserva(
    eventoId: string,
    reservaId: string,
    payload: ReservaPayload,
  ): Promise<Reserva> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}`,
      {
        method: "PATCH",
        body: JSON.stringify(payload),
      },
    );
  },

  deleteReserva(
    eventoId: string,
    reservaId: string,
  ): Promise<{ reservaId: string; eventoId: string }> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}`,
      {
        method: "DELETE",
      },
    );
  },

  registerPayment(
    eventoId: string,
    reservaId: string,
    payload: RegisterPaymentPayload,
  ): Promise<Reserva> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}/pagamentos`,
      {
        method: "POST",
        body: JSON.stringify(payload),
      },
    );
  },

  revokePayment(
    eventoId: string,
    reservaId: string,
    index: number,
    payload: RevokePaymentPayload,
  ): Promise<Reserva> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}/pagamentos/${index}`,
      {
        method: "DELETE",
        body: JSON.stringify(payload),
      },
    );
  },

  editPayment(
    eventoId: string,
    reservaId: string,
    index: number,
    payload: EditPaymentPayload,
  ): Promise<Reserva> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}/pagamentos/${index}`,
      {
        method: "PATCH",
        body: JSON.stringify(payload),
      },
    );
  },

  checkIn(eventoId: string, reservaId: string): Promise<Reserva> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}/checkin`,
      {
        method: "POST",
      },
    );
  },

  undoCheckIn(eventoId: string, reservaId: string): Promise<Reserva> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}/checkin`,
      {
        method: "DELETE",
      },
    );
  },

  splitReserva(
    eventoId: string,
    reservaId: string,
    payload: SplitReservaPayload,
  ): Promise<SplitReservaResult> {
    return apiFetch(
      `/api/v1/almoco/eventos/${eventoId}/reservas/${reservaId}/divisao`,
      {
        method: "POST",
        body: JSON.stringify(payload),
      },
    );
  },
};
