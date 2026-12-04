/**
 * realtime/compras.ts — listener de compras de emergência via onSnapshot para o Caixa
 * (lancamento-almoco D5). Espelha realtime/produtos.ts: onSnapshot com onError, Timestamp→ISO
 * no boundary, id do doc.id. Leitura autorizada pela regra de `compras` em firestore.rules;
 * toda escrita passa pelo backend.
 */

import { collection, onSnapshot } from "firebase/firestore";
import { db } from "$lib/firebase";
import { toIso } from "$lib/firestoreTime";
import type { Compra } from "$lib/types";

/**
 * subscribeCompras observa `eventos/{eventoId}/compras` e chama onData com as compras
 * normalizadas, ordenadas por createdAt crescente (ISO compara lexicograficamente).
 * onError sem signOut: permission-denied na subcoleção ≠ sessão inválida.
 *
 * @returns unsubscribe — chamar no onDestroy / na troca de evento
 */
export function subscribeCompras(
  eventoId: string,
  onData: (compras: Compra[]) => void,
  onError: (e: Error) => void,
): () => void {
  const ref = collection(db, "eventos", eventoId, "compras");
  return onSnapshot(
    ref,
    (snap) => {
      const compras: Compra[] = snap.docs.map((docSnap) =>
        normalizeCompra(docSnap.id, docSnap.data() as Record<string, unknown>),
      );
      compras.sort((a, b) => a.createdAt.localeCompare(b.createdAt));
      onData(compras);
    },
    (error) => onError(error),
  );
}

function normalizeCompra(docId: string, data: Record<string, unknown>): Compra {
  return {
    id: docId,
    descricao: String(data.descricao ?? ""),
    valor: Number(data.valor ?? 0),
    createdAt: toIso(data.createdAt),
    createdBy: String(data.createdBy ?? ""),
    updatedAt: toIso(data.updatedAt),
  };
}
