import { writable, get } from "svelte/store";
import { doc, getDoc, onSnapshot } from "firebase/firestore";
import { db } from "$lib/firebase";
import { authStore, signOut } from "$lib/stores/auth";
import { snackbarStore } from "./snackbar";
import { toIso } from "$lib/firestoreTime";
import type { UserDoc } from "$lib/types";

export type { UserDoc };

const { subscribe, set } = writable<UserDoc | null>(null);

let unsubscribeSnapshot: (() => void) | null = null;

// Backend writes createdAt/lastLoginAt as Go time.Time → Firestore native
// Timestamp. JS SDK returns those as Timestamp instances, not ISO strings.
// Normalize to ISO so the UserDoc.createdAt: string contract holds and
// `new Date(...)` works in consumers (espera page, audit, etc.).
// toIso is shared via $lib/firestoreTime (extracted when reservas.ts became
// the 3rd collection using the pattern — N2/CriticReview, caixa-tabela).

function normalize(snapId: string, data: Record<string, unknown>): UserDoc {
  return {
    ...(data as Omit<UserDoc, "uid">),
    uid: snapId,
    createdAt: toIso(data.createdAt),
    lastLoginAt: toIso(data.lastLoginAt),
  };
}

authStore.subscribe((authState) => {
  // Clean up previous listener whenever auth state changes.
  if (unsubscribeSnapshot) {
    unsubscribeSnapshot();
    unsubscribeSnapshot = null;
  }

  if (authState.user) {
    const userRef = doc(db, "users", authState.user.uid);
    unsubscribeSnapshot = onSnapshot(
      userRef,
      (snap) => {
        if (snap.exists()) {
          set(normalize(snap.id, snap.data() as Record<string, unknown>));
        } else {
          set(null);
        }
      },
      (error) => {
        // O listener terminou em erro (ex.: permission-denied de token revogado
        // ou conta removida — sessão inválida restaurada do cache do Firebase).
        // O Firestore já removeu o listener; sem isto a store ficaria null pra
        // sempre e o layout travaria em "Carregando perfil…". Encerra a sessão
        // para que a guarda do layout redirecione ao login (espelha o 401 em
        // api.ts; BR-AUTH-006/007).
        console.error("userDoc onSnapshot falhou; encerrando sessão:", error);
        snackbarStore.show({
          text: "Sessão inválida. Faça login novamente.",
          severity: "error",
        });
        void signOut();
      },
    );
  } else {
    set(null);
  }
});

/** One-shot manual fetch — use when the onSnapshot listener may have dropped
 *  (background tab, network recovery). Falls back to null if no user or doc. */
export async function refreshUserDoc(): Promise<void> {
  const authState = get(authStore);
  if (!authState.user) return;
  const userRef = doc(db, "users", authState.user.uid);
  const snap = await getDoc(userRef);
  if (snap.exists()) {
    set(normalize(snap.id, snap.data() as Record<string, unknown>));
  } else {
    set(null);
  }
}

/** Cancel the Firestore listener. Must be called before signOut() to avoid
 *  listening on a null document after auth is cleared. */
export function unsubscribeUserDoc(): void {
  snackbarStore.clear();
  if (unsubscribeSnapshot) {
    unsubscribeSnapshot();
    unsubscribeSnapshot = null;
  }
  set(null);
}

export const userDocStore = { subscribe };
