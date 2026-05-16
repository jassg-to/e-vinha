/**
 * realtime/produtos.ts — listener de produtos via onSnapshot para cozinha e caixa.
 *
 * Espelha realtime/reservas.ts (AD-030/AD-031):
 * - onSnapshot com onError (não engole o erro)
 * - normalização Timestamp→ISO no boundary do snapshot
 * - injeção de id do doc.id (doc data não contém id)
 *
 * Difere de userDoc.ts:
 * - Parametrizado por eventoId
 * - Ciclo de vida atado à rota (start no onMount, stop no onDestroy)
 * - onError sem signOut — permission-denied na subcoleção ≠ sessão inválida
 *
 * Leitura autorizada pela regra firestore.rules adicionada em Passo 1.
 * Toda escrita passa pelo backend (Admin SDK ignora rules).
 */

import { collection, onSnapshot } from "firebase/firestore";
import { db } from "$lib/firebase";
import { toIso } from "$lib/firestoreTime";
import type { Produto } from "$lib/types";

/**
 * subscribeProdutos inicia um onSnapshot sobre a subcoleção
 * `eventos/{eventoId}/produtos` e chama onData com os docs normalizados.
 *
 * Normalização no boundary:
 * - doc.id → id (campo id não está no doc data)
 * - price, remaining: via Number (Firestore retorna number, mas o cast protege)
 * - category: preservada como-está
 * - createdAt, updatedAt: Timestamp → ISO string
 *
 * @param eventoId  - ID do evento cujos produtos serão observados
 * @param onData    - callback chamado a cada snapshot (array completo)
 * @param onError   - callback em caso de erro do listener (ex.: permission-denied)
 * @returns         unsubscribe — chamar no onDestroy para cancelar o listener
 */
export function subscribeProdutos(
  eventoId: string,
  onData: (produtos: Produto[]) => void,
  onError: (e: Error) => void,
): () => void {
  const ref = collection(db, "eventos", eventoId, "produtos");

  const unsubscribe = onSnapshot(
    ref,
    (snap) => {
      const produtos: Produto[] = snap.docs.map((docSnap) => {
        const data = docSnap.data() as Record<string, unknown>;
        return normalizeProduto(docSnap.id, data);
      });
      onData(produtos);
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

// ─── Normalização interna ─────────────────────────────────────────────────────

function normalizeProduto(
  docId: string,
  data: Record<string, unknown>,
): Produto {
  return {
    id: docId,
    name: String(data.name ?? ""),
    category: (data.category === "bebida"
      ? "bebida"
      : "sobremesa") as Produto["category"],
    price: Number(data.price ?? 0),
    remaining: Number(data.remaining ?? 0),
    createdAt: toIso(data.createdAt),
    createdBy: String(data.createdBy ?? ""),
    updatedAt: toIso(data.updatedAt),
  };
}
