import { writable, get, type Readable } from "svelte/store";
import { doc, getDoc, onSnapshot } from "firebase/firestore";
import { db } from "$lib/firebase";
import { userDocStore, refreshUserDoc } from "$lib/stores/userDoc";
import { api } from "$lib/api";

// PessoaDoc é a projeção mínima de pessoas/{id} que o SPA lê ao vivo — nome +
// papéis (P5/D9). Declarado localmente, NÃO é o `Pessoa` de $lib/types (a
// resposta de GET /pessoas): `roles` é `json:"-"` no Go e nunca chega por ali
// — um tipo só para as duas fontes mentiria em uma delas (R2-W7).
export interface PessoaDoc {
  id: string;
  name: string;
  roles: Record<string, string>;
}

const { subscribe, set } = writable<PessoaDoc | null>(null);

let unsubscribeSnapshot: (() => void) | null = null;
let currentPessoaId: string | null = null;

// Escada de recuperação (D10): 1ª falha reloga o hiccup transitório do
// L-010; 2ª escala para a re-resolução sob demanda (ponteiro pode estar
// obsoleto); 3ª desiste e sinaliza o estado terminal via
// pessoaDocFalhaStore — nunca ciclo indefinido.
const ESPERA_1A_FALHA_MS = 500;
const ESPERA_2A_FALHA_MS = 1500;
const MAX_TENTATIVAS = 3;

let falhaCount = 0;
// Chaveado pelo VALOR do pessoaId, nunca pelo evento de attach() (R1-B2): o
// onError abaixo zera `currentPessoaId` de propósito (conserto do L-010),
// então todo reattach pós-falha se apresenta como "troca de pessoaId" — um
// contador que resetasse no evento de attach() nunca chegaria a 3.
let ultimoPessoaIdComFalha: string | null = null;

const { subscribe: subscribeFalha, set: setFalha } = writable<boolean>(false);

function resetFalha(): void {
  falhaCount = 0;
  ultimoPessoaIdComFalha = null;
  setFalha(false);
}

function normalize(snapId: string, data: Record<string, unknown>): PessoaDoc {
  return {
    id: snapId,
    name: (data.name as string | undefined) ?? "",
    roles: (data.roles as Record<string, string> | undefined) ?? {},
  };
}

function attach(pessoaId: string): void {
  if (unsubscribeSnapshot) {
    unsubscribeSnapshot();
    unsubscribeSnapshot = null;
  }
  // pessoaId REALMENTE diferente do que falhou por último = identidade nova,
  // não continuação da falha anterior (D10).
  if (pessoaId !== ultimoPessoaIdComFalha) {
    resetFalha();
  }
  currentPessoaId = pessoaId;
  const pessoaRef = doc(db, "pessoas", pessoaId);
  unsubscribeSnapshot = onSnapshot(
    pessoaRef,
    (snap) => {
      resetFalha(); // snapshot bem-sucedido zera a escada (D10)
      if (snap.exists()) {
        set(normalize(snap.id, snap.data() as Record<string, unknown>));
      } else {
        set(null);
      }
    },
    (error) => {
      // Diferente de userDoc.ts: este listener NÃO desloga em erro. Uma
      // corrida entre vínculo/desvínculo (que reaponta pessoaId) e a
      // propagação deste listener é esperada, não uma sessão inválida —
      // re-resolve puxando userDoc de novo, que por sua vez reabre este
      // listener com o pessoaId corrente via a subscription abaixo
      // (Architect Riscos §5).
      //
      // `currentPessoaId` já foi atualizado pro id que acabou de falhar
      // (attach() seta antes de abrir o onSnapshot) — sem zerá-lo aqui, a
      // subscription abaixo compara `userDoc.pessoaId !== currentPessoaId`
      // e, se o pessoaId não tiver MUDADO (ex.: o próprio erro foi um hiccup
      // transitório de propagação da rule contra o doc recém-escrito pelo
      // vínculo, não uma mudança de identidade), o `if` dá falso e o
      // listener quebrado nunca é reaberto — trava em "carregando" pra
      // sempre. Zerar força o reattach mesmo quando o pessoaId é o mesmo.
      console.error(
        "pessoaDoc onSnapshot falhou (tentativa " + (falhaCount + 1) + "):",
        error,
      );
      set(null);
      currentPessoaId = null;
      falhaCount += 1;
      ultimoPessoaIdComFalha = pessoaId;

      // Espaçamento é deliberado (medido contra o emulator: sem ele, o retry
      // instantâneo bate ~250x/s até o commit da transação de vínculo
      // propagar pro subsistema de listeners).
      if (falhaCount === 1) {
        setTimeout(() => void refreshUserDoc(), ESPERA_1A_FALHA_MS);
      } else if (falhaCount === 2) {
        setTimeout(() => {
          void api
            .reresolverSessao()
            .catch(() => {
              // Re-resolução pode legitimamente não resolver nada (ex.: 409
              // login sem Pessoa) — o refresh abaixo roda de qualquer jeito
              // para a 3ª tentativa decidir se convergiu ou não.
            })
            .finally(() => void refreshUserDoc());
        }, ESPERA_2A_FALHA_MS);
      } else if (falhaCount >= MAX_TENTATIVAS) {
        setFalha(true);
      }
    },
  );
}

function detach(): void {
  if (unsubscribeSnapshot) {
    unsubscribeSnapshot();
    unsubscribeSnapshot = null;
  }
  currentPessoaId = null;
  resetFalha();
  set(null);
}

// Listener encadeado (D9): reage a mudanças de pessoaId em userDoc — login
// novo, cura de órfão, vínculo ou desvínculo — abrindo/fechando o listener de
// pessoas/{pessoaId} de acordo. Comparação por id evita reabrir o listener
// em toda emissão de userDoc que não mudou de pessoa (ex.: só lastLoginAt).
userDocStore.subscribe((userDoc) => {
  if (userDoc?.pessoaId) {
    if (userDoc.pessoaId !== currentPessoaId) {
      attach(userDoc.pessoaId);
    }
  } else {
    detach();
  }
});

/** One-shot manual fetch — par de refreshUserDoc(), usado pelo botão de
 *  atualização manual da tela de espera (BR-AUTH-012/D12). Relê
 *  pessoas/{pessoaId} direto, sem esperar o listener.
 *
 *  Guardado com try/catch (R2-W5): o D12 manda handleRefresh continuar até o
 *  fim mesmo quando a re-resolução não consertou nada — que é justamente o
 *  caso 409, em que o ponteiro CONTINUA obsoleto. Sem o guard, a rule nega o
 *  getDoc e a promise rejeita sem tratamento, estourando handleRefresh no
 *  meio da cadeia. */
export async function refreshPessoaDoc(): Promise<void> {
  const userDoc = get(userDocStore);
  if (!userDoc?.pessoaId) {
    set(null);
    return;
  }
  const pessoaRef = doc(db, "pessoas", userDoc.pessoaId);
  try {
    const snap = await getDoc(pessoaRef);
    if (snap.exists()) {
      set(normalize(snap.id, snap.data() as Record<string, unknown>));
    } else {
      set(null);
    }
  } catch (error) {
    console.error("refreshPessoaDoc falhou (ponteiro ainda obsoleto?):", error);
    set(null);
  }
}

/** Cancela o listener do Firestore. Espelha unsubscribeUserDoc(). */
export function unsubscribePessoaDoc(): void {
  detach();
}

export const pessoaDocStore = { subscribe };

// true quando a escada esgotou as tentativas e o listener desistiu. Zera em
// todo attach bem-sucedido e em toda troca real de pessoaId (D10/R1-B1).
// Canal próprio porque `pessoaDocStore` (set(null)) já carrega três
// significados (doc não existe, detach(), erro de listener) — empilhar um
// quarto é o L-008 de novo.
export const pessoaDocFalhaStore: Readable<boolean> = {
  subscribe: subscribeFalha,
};
