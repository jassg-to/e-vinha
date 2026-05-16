/**
 * realtime/evento.ts — listener do doc do evento via onSnapshot para caixa/cozinha.
 *
 * Espelha realtime/reservas.ts (AD-030 / AD-031):
 * - onSnapshot em doc (não subcoleção)
 * - normalização completa de todos os campos de Evento no boundary do snapshot
 * - onError sem signOut — permission-denied no doc ≠ sessão inválida
 *
 * Normaliza TODOS os campos (preços, capacidades, pools) porque computeAPagarReserva
 * no caixa depende dos campos de preço derivados do evento.
 */

import { doc, onSnapshot } from "firebase/firestore";
import { db } from "$lib/firebase";
import { toIso } from "$lib/firestoreTime";
import type { ContaDenominacoes, Evento } from "$lib/types";

/**
 * subscribeEvento inicia um onSnapshot no doc `eventos/{eventoId}` e chama
 * onData com o Evento normalizado a cada mudança.
 *
 * @param eventoId  - ID do evento a observar
 * @param onData    - callback com o Evento normalizado
 * @param onError   - callback em caso de erro (ex.: permission-denied)
 * @returns         unsubscribe — chamar no onDestroy para cancelar o listener
 */
export function subscribeEvento(
  eventoId: string,
  onData: (evento: Evento) => void,
  onError: (e: Error) => void,
): () => void {
  const ref = doc(db, "eventos", eventoId);

  const unsubscribe = onSnapshot(
    ref,
    (snap) => {
      if (!snap.exists()) return;
      const data = snap.data() as Record<string, unknown>;
      onData(normalizeEvento(snap.id, data));
    },
    (error) => {
      onError(error);
    },
  );

  return unsubscribe;
}

// ─── Normalização interna ─────────────────────────────────────────────────────

function normalizeEvento(docId: string, data: Record<string, unknown>): Evento {
  return {
    id: docId,
    date: String(data.date ?? ""),
    precoAdulto: Number(data.precoAdulto ?? 0),
    precoInfantil: Number(data.precoInfantil ?? 0),
    precoPote: Number(data.precoPote ?? 0),
    precoTakeoutCompleto: Number(data.precoTakeoutCompleto ?? 0),
    meatCapacity: Number(data.meatCapacity ?? 0),
    veganCapacity: Number(data.veganCapacity ?? 0),
    meatRemaining: Number(data.meatRemaining ?? 0),
    veganRemaining: Number(data.veganRemaining ?? 0),
    createdAt: toIso(data.createdAt),
    createdBy: String(data.createdBy ?? ""),
    updatedAt: toIso(data.updatedAt),
    // Pools: null quando ausente (modo véspera); número quando definido (modo dia).
    tradicionalWalkinRemaining:
      data.tradicionalWalkinRemaining == null
        ? null
        : Number(data.tradicionalWalkinRemaining),
    simplesWalkinRemaining:
      data.simplesWalkinRemaining == null
        ? null
        : Number(data.simplesWalkinRemaining),
    veganWalkinRemaining:
      data.veganWalkinRemaining == null
        ? null
        : Number(data.veganWalkinRemaining),
    // Fundo de caixa: null = não contado (≠ contagem zerada — BR-CXA-013/R1).
    // NUNCA coalescer ausente/null para zeros — ausente ≠ contagem de $0,00.
    fundoCaixaInicial: parseDenomMap(data.fundoCaixaInicial),
    fundoCaixaFinal: parseDenomMap(data.fundoCaixaFinal),
    // Ausente/null → false ("não inclui" default — AD-035/R-A).
    fundoFinalIncluiInicial: Boolean(data.fundoFinalIncluiInicial),
  };
}

/**
 * parseDenomMap converte o mapa Firestore de ContaDenominacoes.
 * ausente/null → null (não contado); mapa presente → ContaDenominacoes
 * (inclusive se todos-zero — contagem feita com $0,00 ≠ não contado).
 */
function parseDenomMap(v: unknown): ContaDenominacoes | null {
  if (v == null || typeof v !== "object") return null;
  const m = v as Record<string, unknown>;
  return {
    c100: Number(m.c100 ?? 0),
    c50: Number(m.c50 ?? 0),
    c20: Number(m.c20 ?? 0),
    c10: Number(m.c10 ?? 0),
    c5: Number(m.c5 ?? 0),
    c2: Number(m.c2 ?? 0),
    c1: Number(m.c1 ?? 0),
    c025: Number(m.c025 ?? 0),
    c010: Number(m.c010 ?? 0),
    c005: Number(m.c005 ?? 0),
  };
}
