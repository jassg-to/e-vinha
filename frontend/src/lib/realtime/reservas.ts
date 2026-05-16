/**
 * realtime/reservas.ts — listener de reservas via onSnapshot para a tabela do Caixa.
 *
 * Espelha o padrão de userDoc.ts (AD-006/AD-007 + firebase.md §3/§7):
 * - onSnapshot com onError (não engole o erro)
 * - normalização Timestamp→ISO no boundary do snapshot
 * - injeção de id do doc.id (doc data não contém id — W1/CriticReview)
 *
 * Difere de userDoc.ts:
 * - Parametrizado por eventoId (não é singleton)
 * - Ciclo de vida atado à rota (start no onMount, stop no onDestroy)
 * - onError sem signOut — permission-denied na subcoleção ≠ sessão inválida
 *   (userDoc.ts é a autoridade de sessão; R1 resolvido no Architect)
 *
 * Leitura autorizada pela regra firestore.rules adicionada em Passo 1 (AD-030).
 * Toda escrita passa pelo backend (Admin SDK ignora rules).
 */

import { collection, getDocs, onSnapshot } from "firebase/firestore";
import { db } from "$lib/firebase";
import { toIso, toIsoOrNull } from "$lib/firestoreTime";
import type { Reserva } from "$lib/types";

/**
 * RawReserva = Reserva sem aPagar (que é derivado, não persistido — RSV-009).
 * aPagar é adicionado pela página via computeAPagarReserva.
 */
export type RawReserva = Omit<Reserva, "aPagar">;

/**
 * subscribeReservas inicia um onSnapshot sobre a subcoleção
 * `eventos/{eventoId}/reservas` e chama onData com os docs normalizados.
 *
 * Normalização no boundary:
 * - doc.id → id (campo id não está no doc data — W1/CriticReview)
 * - checkedInAt: Timestamp|null → string|null
 * - createdAt, updatedAt: Timestamp → ISO string
 *
 * @param eventoId  - ID do evento cujas reservas serão observadas
 * @param onData    - callback chamado a cada snapshot (array completo)
 * @param onError   - callback em caso de erro do listener (ex.: permission-denied)
 * @returns         unsubscribe — chamar no onDestroy para cancelar o listener
 */
export function subscribeReservas(
  eventoId: string,
  onData: (reservas: RawReserva[]) => void,
  onError: (e: Error) => void,
): () => void {
  const ref = collection(db, "eventos", eventoId, "reservas");

  const unsubscribe = onSnapshot(
    ref,
    (snap) => {
      const reservas: RawReserva[] = snap.docs.map((docSnap) => {
        const data = docSnap.data() as Record<string, unknown>;
        return normalizeReserva(docSnap.id, data);
      });
      onData(reservas);
    },
    (error) => {
      // O Firestore já removeu o listener. Não forçar signOut (≠ userDoc.ts):
      // permission-denied só na subcoleção ≠ sessão inválida. A página mostrará
      // snackbar de erro + botão "Recarregar" (frontend-svelte.md §6).
      onError(error);
    },
  );

  return unsubscribe;
}

/**
 * fetchReservasOnce faz uma leitura única (carga única, não realtime) da
 * subcoleção `eventos/{eventoId}/reservas` e devolve os docs normalizados.
 *
 * Usado pela folha de preparo de takeout — artefato de impressão de início de
 * dia (instantâneo, não `onSnapshot`). O botão "Atualizar" da folha re-chama.
 * Reusa a mesma normalização de boundary do listener (normalizeReserva).
 *
 * Leitura autorizada pela regra de `eventos/{id}/reservas` (AD-030).
 *
 * @param eventoId  - ID do evento cujas reservas serão lidas
 * @returns         array de reservas normalizadas (sem aPagar — RSV-009)
 */
export async function fetchReservasOnce(
  eventoId: string,
): Promise<RawReserva[]> {
  const ref = collection(db, "eventos", eventoId, "reservas");
  const snap = await getDocs(ref);
  return snap.docs.map((docSnap) =>
    normalizeReserva(docSnap.id, docSnap.data() as Record<string, unknown>),
  );
}

// ─── Normalização interna ─────────────────────────────────────────────────────

function normalizeReserva(
  docId: string,
  data: Record<string, unknown>,
): RawReserva {
  return {
    // Injeta id do doc.id — doc data não contém o id (W1/CriticReview).
    // Necessário para api.checkIn(eventoId, reservaId) e api.registerPayment.
    id: docId,
    name: String(data.name ?? ""),
    contact: String(data.contact ?? ""),
    items: normalizeItems(data.items),
    productItems: normalizeProductItems(data.productItems),
    extraCharge: Number(data.extraCharge ?? 0),
    payments: normalizePayments(data.payments),
    // checkedInAt pode ser null (não chegou) — preservar null
    checkedInAt: toIsoOrNull(data.checkedInAt),
    createdAt: toIso(data.createdAt),
    createdBy: String(data.createdBy ?? ""),
    updatedAt: toIso(data.updatedAt),
  };
}

function normalizeItems(raw: unknown): RawReserva["items"] {
  if (!Array.isArray(raw)) return [];
  return raw.map((item) => {
    const m = item as Record<string, unknown>;
    return {
      type: String(m.type ?? "") as RawReserva["items"][number]["type"],
      categoria: String(
        m.categoria ?? "",
      ) as RawReserva["items"][number]["categoria"],
      quantidade: Number(m.quantidade ?? 0),
      notes: String(m.notes ?? ""),
    };
  });
}

function normalizeProductItems(raw: unknown): RawReserva["productItems"] {
  if (!Array.isArray(raw)) return [];
  return raw.map((pi) => {
    const m = pi as Record<string, unknown>;
    return {
      produtoId: String(m.produtoId ?? ""),
      name: String(m.name ?? ""),
      price: Number(m.price ?? 0),
      quantity: Number(m.quantity ?? 0),
    };
  });
}

function normalizePayments(raw: unknown): RawReserva["payments"] {
  if (!Array.isArray(raw)) return [];
  return raw.map((p) => {
    const m = p as Record<string, unknown>;
    return {
      method: String(
        m.method ?? "",
      ) as RawReserva["payments"][number]["method"],
      amount: Number(m.amount ?? 0),
    };
  });
}
