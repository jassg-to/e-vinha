import { describe, it, expect, vi, beforeEach } from "vitest";
import { get } from "svelte/store";

// vi.hoisted runs before imports — build a minimal store without external deps.
const { fakeUserDocStore } = vi.hoisted(() => {
  type FakeUserDoc = { pessoaId: string; displayName?: string } | null;
  let subscribers: Array<(v: FakeUserDoc) => void> = [];
  let current: FakeUserDoc = null;

  const fakeUserDocStore = {
    subscribe(fn: (v: FakeUserDoc) => void) {
      subscribers.push(fn);
      fn(current);
      return () => {
        subscribers = subscribers.filter((s) => s !== fn);
      };
    },
    set(v: FakeUserDoc) {
      current = v;
      subscribers.forEach((s) => s(v));
    },
  };

  return { fakeUserDocStore };
});

vi.mock("firebase/firestore", () => ({
  doc: vi.fn().mockImplementation((_db, _col, id) => ({ id })),
  getDoc: vi.fn().mockResolvedValue({ exists: () => false }),
  onSnapshot: vi.fn().mockReturnValue(() => {}),
}));

vi.mock("$lib/firebase", () => ({
  db: {},
}));

vi.mock("$lib/stores/userDoc", () => ({
  userDocStore: fakeUserDocStore,
  refreshUserDoc: vi.fn().mockResolvedValue(undefined),
}));

// R2-B3: pessoaDoc.ts (Step 28) passa a importar $lib/api, que puxa
// $app/navigation e $lib/stores/auth → $lib/firebase com onAuthStateChanged
// em module scope. Sem este mock, o arquivo inteiro morre no import antes
// de qualquer asserção — nenhum dos mocks acima cobre essa cadeia.
vi.mock("$lib/api", () => ({
  api: { reresolverSessao: vi.fn() },
}));

import {
  pessoaDocStore,
  pessoaDocFalhaStore,
  refreshPessoaDoc,
  unsubscribePessoaDoc,
} from "$lib/stores/pessoaDoc";
import { onSnapshot, getDoc, doc } from "firebase/firestore";
import { refreshUserDoc } from "$lib/stores/userDoc";
import { api } from "$lib/api";

describe("pessoaDoc store", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(onSnapshot).mockReturnValue(() => {});
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    vi.mocked(api.reresolverSessao).mockResolvedValue(undefined as any);
    fakeUserDocStore.set(null);
  });

  it("starts null when userDoc has no pessoaId", () => {
    expect(get(pessoaDocStore)).toBeNull();
  });

  it("attaches onSnapshot in pessoas/{pessoaId} when userDoc emits a pessoaId (encadeamento)", () => {
    fakeUserDocStore.set({ pessoaId: "p1" });

    expect(vi.mocked(onSnapshot)).toHaveBeenCalledTimes(1);
    expect(vi.mocked(doc)).toHaveBeenCalledWith({}, "pessoas", "p1");
  });

  it("detaches the listener when userDoc emits an empty pessoaId", () => {
    const unsub = vi.fn();
    vi.mocked(onSnapshot).mockReturnValue(unsub);

    fakeUserDocStore.set({ pessoaId: "p1" });
    fakeUserDocStore.set({ pessoaId: "" });

    expect(unsub).toHaveBeenCalledTimes(1);
    expect(get(pessoaDocStore)).toBeNull();
  });

  it("does not reopen the listener when pessoaId is unchanged across userDoc emissions", () => {
    fakeUserDocStore.set({ pessoaId: "p1", displayName: "Alice" });
    fakeUserDocStore.set({ pessoaId: "p1", displayName: "Alice v2" });

    expect(vi.mocked(onSnapshot)).toHaveBeenCalledTimes(1);
  });

  it("re-attaches (unsub old + attach new) when pessoaId changes — re-apontamento após vínculo/desvínculo", () => {
    const unsubP1 = vi.fn();
    vi.mocked(onSnapshot)
      .mockReturnValueOnce(unsubP1)
      .mockReturnValueOnce(vi.fn());

    fakeUserDocStore.set({ pessoaId: "p1" });
    fakeUserDocStore.set({ pessoaId: "p2" });

    expect(unsubP1).toHaveBeenCalledTimes(1);
    expect(vi.mocked(onSnapshot)).toHaveBeenCalledTimes(2);
    expect(vi.mocked(doc)).toHaveBeenLastCalledWith({}, "pessoas", "p2");
  });

  it("populates the store when onSnapshot fires with an existing doc", () => {
    const data = { name: "Alice", roles: { gestao: "admin" } };
    vi.mocked(onSnapshot).mockImplementation((_ref, cb) => {
      // @ts-expect-error simplified snapshot
      cb({ id: "p1", exists: () => true, data: () => data });
      return () => {};
    });

    fakeUserDocStore.set({ pessoaId: "p1" });

    expect(get(pessoaDocStore)).toEqual({
      id: "p1",
      name: "Alice",
      roles: { gestao: "admin" },
    });
  });

  it("sets the store to null when onSnapshot fires for a non-existent doc", () => {
    vi.mocked(onSnapshot).mockImplementation((_ref, cb) => {
      // @ts-expect-error simplified snapshot
      cb({ id: "p1", exists: () => false });
      return () => {};
    });

    fakeUserDocStore.set({ pessoaId: "p1" });

    expect(get(pessoaDocStore)).toBeNull();
  });

  it("re-resolves via refreshUserDoc on listener error, WITHOUT signing out (diferente de userDoc.ts)", () => {
    vi.useFakeTimers();
    try {
      vi.mocked(onSnapshot).mockImplementation((_ref, _onNext, onError) => {
        // @ts-expect-error simplified FirestoreError
        onError?.({ code: "permission-denied", message: "denied" });
        return () => {};
      });

      fakeUserDocStore.set({ pessoaId: "p1" });

      expect(get(pessoaDocStore)).toBeNull();
      // O retry é adiado (backoff) — não bate no emulador em loop apertado
      // enquanto um hiccup de propagação transitório se resolve sozinho.
      expect(vi.mocked(refreshUserDoc)).not.toHaveBeenCalled();
      vi.advanceTimersByTime(500);
      expect(vi.mocked(refreshUserDoc)).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it("reabre o listener quando refreshUserDoc re-emite o MESMO pessoaId após um erro transitório (regressão: hiccup de propagação da rule logo após vínculo travava em 'carregando' pra sempre)", () => {
    let onErrorCb: ((e: unknown) => void) | undefined;
    vi.mocked(onSnapshot).mockImplementation((_ref, _onNext, onError) => {
      onErrorCb = onError as (e: unknown) => void;
      return () => {};
    });

    fakeUserDocStore.set({ pessoaId: "p1" });
    expect(vi.mocked(onSnapshot)).toHaveBeenCalledTimes(1);

    // Listener falha transitoriamente (mesma classe de erro de rules que um
    // vínculo/desvínculo pode disparar por uma fração de segundo).
    onErrorCb?.({ code: "permission-denied", message: "denied" });
    expect(get(pessoaDocStore)).toBeNull();

    // refreshUserDoc() (mockado) faz userDocStore reemitir o MESMO pessoaId
    // "p1" — sem o reset de currentPessoaId, isto não reabriria o listener.
    fakeUserDocStore.set({ pessoaId: "p1" });

    expect(vi.mocked(onSnapshot)).toHaveBeenCalledTimes(2);
  });

  // --- escada de recuperação (D10) ---

  it("1ª falha: espera 500ms e chama refreshUserDoc, NÃO reresolverSessao (espaçamento — o defeito do L-010 é retentativa instantânea)", () => {
    vi.useFakeTimers();
    try {
      let onErrorCb: ((e: unknown) => void) | undefined;
      vi.mocked(onSnapshot).mockImplementation((_ref, _onNext, onError) => {
        onErrorCb = onError as (e: unknown) => void;
        return () => {};
      });

      fakeUserDocStore.set({ pessoaId: "p1" });
      onErrorCb?.({ code: "permission-denied" });

      // Nenhuma chamada antes do timer avançar.
      expect(vi.mocked(refreshUserDoc)).not.toHaveBeenCalled();
      vi.advanceTimersByTime(499);
      expect(vi.mocked(refreshUserDoc)).not.toHaveBeenCalled();

      vi.advanceTimersByTime(1);
      expect(vi.mocked(refreshUserDoc)).toHaveBeenCalledTimes(1);
      expect(vi.mocked(api.reresolverSessao)).not.toHaveBeenCalled();
      expect(get(pessoaDocFalhaStore)).toBe(false);
    } finally {
      vi.useRealTimers();
    }
  });

  it("2ª falha consecutiva (mesmo pessoaId): espera 1500ms, chama reresolverSessao() seguido de refreshUserDoc()", async () => {
    vi.useFakeTimers();
    try {
      let onErrorCb: ((e: unknown) => void) | undefined;
      vi.mocked(onSnapshot).mockImplementation((_ref, _onNext, onError) => {
        onErrorCb = onError as (e: unknown) => void;
        return () => {};
      });

      fakeUserDocStore.set({ pessoaId: "p1" }); // attach #1
      onErrorCb?.({ code: "permission-denied" }); // 1ª falha
      await vi.advanceTimersByTimeAsync(500); // dispara refreshUserDoc (mock, sem efeito colateral)

      // Simula o que o refreshUserDoc real faria: reemite o MESMO pessoaId,
      // reabrindo o listener (mesmo padrão do teste de regressão acima).
      fakeUserDocStore.set({ pessoaId: "p1" }); // attach #2
      onErrorCb?.({ code: "permission-denied" }); // 2ª falha

      expect(vi.mocked(api.reresolverSessao)).not.toHaveBeenCalled();
      await vi.advanceTimersByTimeAsync(1499);
      expect(vi.mocked(api.reresolverSessao)).not.toHaveBeenCalled();

      await vi.advanceTimersByTimeAsync(1);
      expect(vi.mocked(api.reresolverSessao)).toHaveBeenCalledTimes(1);
      // refreshUserDoc: 1x da 1ª falha + 1x encadeado depois do reresolve.
      expect(vi.mocked(refreshUserDoc)).toHaveBeenCalledTimes(2);
      expect(get(pessoaDocFalhaStore)).toBe(false);
    } finally {
      vi.useRealTimers();
    }
  });

  it("3ª falha consecutiva: não agenda mais nada e sinaliza o estado terminal via pessoaDocFalhaStore", async () => {
    vi.useFakeTimers();
    try {
      let onErrorCb: ((e: unknown) => void) | undefined;
      vi.mocked(onSnapshot).mockImplementation((_ref, _onNext, onError) => {
        onErrorCb = onError as (e: unknown) => void;
        return () => {};
      });

      fakeUserDocStore.set({ pessoaId: "p1" }); // attach #1
      onErrorCb?.({ code: "permission-denied" }); // 1ª falha
      await vi.advanceTimersByTimeAsync(500);

      fakeUserDocStore.set({ pessoaId: "p1" }); // attach #2
      onErrorCb?.({ code: "permission-denied" }); // 2ª falha
      await vi.advanceTimersByTimeAsync(1500);

      fakeUserDocStore.set({ pessoaId: "p1" }); // attach #3
      onErrorCb?.({ code: "permission-denied" }); // 3ª falha — desiste

      expect(get(pessoaDocFalhaStore)).toBe(true);

      const refreshCallsAntes = vi.mocked(refreshUserDoc).mock.calls.length;
      const reresolveCallsAntes = vi.mocked(api.reresolverSessao).mock.calls
        .length;
      await vi.advanceTimersByTimeAsync(10_000);
      expect(vi.mocked(refreshUserDoc)).toHaveBeenCalledTimes(
        refreshCallsAntes,
      );
      expect(vi.mocked(api.reresolverSessao)).toHaveBeenCalledTimes(
        reresolveCallsAntes,
      );
    } finally {
      vi.useRealTimers();
    }
  });

  it("snapshot bem-sucedido no meio da escada zera o contador (a 3ª falha seguinte volta a ser tratada como 1ª)", async () => {
    vi.useFakeTimers();
    try {
      let onNextCb: ((snap: unknown) => void) | undefined;
      let onErrorCb: ((e: unknown) => void) | undefined;
      vi.mocked(onSnapshot).mockImplementation((_ref, onNext, onError) => {
        onNextCb = onNext as (snap: unknown) => void;
        onErrorCb = onError as (e: unknown) => void;
        return () => {};
      });

      fakeUserDocStore.set({ pessoaId: "p1" }); // attach #1
      onErrorCb?.({ code: "permission-denied" }); // 1ª falha
      await vi.advanceTimersByTimeAsync(500);

      fakeUserDocStore.set({ pessoaId: "p1" }); // attach #2
      // Sucesso — zera a escada antes de qualquer 2ª falha real.
      onNextCb?.({
        id: "p1",
        exists: () => true,
        data: () => ({ name: "A", roles: {} }),
      });
      expect(get(pessoaDocFalhaStore)).toBe(false);

      // Falha de novo: deve se comportar como 1ª falha (500ms, sem reresolve).
      onErrorCb?.({ code: "permission-denied" });
      await vi.advanceTimersByTimeAsync(500);
      expect(vi.mocked(api.reresolverSessao)).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  });

  it("troca real de pessoaId zera o contador (identidade nova não é continuação da falha anterior)", async () => {
    vi.useFakeTimers();
    try {
      let onErrorCb: ((e: unknown) => void) | undefined;
      vi.mocked(onSnapshot).mockImplementation((_ref, _onNext, onError) => {
        onErrorCb = onError as (e: unknown) => void;
        return () => {};
      });

      fakeUserDocStore.set({ pessoaId: "p1" }); // attach #1
      onErrorCb?.({ code: "permission-denied" }); // 1ª falha de p1
      await vi.advanceTimersByTimeAsync(500);

      // pessoaId REALMENTE diferente (ex.: vínculo mudou o ponteiro) — não é
      // o reattach interno da escada.
      fakeUserDocStore.set({ pessoaId: "p2" });
      onErrorCb?.({ code: "permission-denied" }); // deve contar como 1ª falha de p2, não 2ª

      await vi.advanceTimersByTimeAsync(500);
      expect(vi.mocked(api.reresolverSessao)).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  });

  it("refreshPessoaDoc is a no-op (sets null) when userDoc has no pessoaId", async () => {
    fakeUserDocStore.set(null);
    await refreshPessoaDoc();
    expect(vi.mocked(getDoc)).not.toHaveBeenCalled();
    expect(get(pessoaDocStore)).toBeNull();
  });

  it("refreshPessoaDoc fetches and populates store when doc exists", async () => {
    fakeUserDocStore.set({ pessoaId: "p2" });
    vi.mocked(getDoc).mockResolvedValueOnce({
      id: "p2",
      // @ts-expect-error simplified snapshot
      exists: () => true,
      data: () => ({ name: "Bob", roles: { almoco: "voluntario" } }),
    });

    await refreshPessoaDoc();

    expect(get(pessoaDocStore)).toEqual({
      id: "p2",
      name: "Bob",
      roles: { almoco: "voluntario" },
    });
  });

  it("refreshPessoaDoc sets store to null when doc does not exist", async () => {
    fakeUserDocStore.set({ pessoaId: "p3" });
    vi.mocked(getDoc).mockResolvedValueOnce({
      id: "p3",
      // @ts-expect-error simplified snapshot
      exists: () => false,
    });

    await refreshPessoaDoc();

    expect(get(pessoaDocStore)).toBeNull();
  });

  it("unsubscribePessoaDoc can be called without error before any subscription", () => {
    expect(() => unsubscribePessoaDoc()).not.toThrow();
  });

  it("unsubscribePessoaDoc cancels the listener and clears the store", () => {
    const unsub = vi.fn();
    vi.mocked(onSnapshot).mockReturnValue(unsub);
    fakeUserDocStore.set({ pessoaId: "p1" });

    unsubscribePessoaDoc();

    expect(unsub).toHaveBeenCalledTimes(1);
    expect(get(pessoaDocStore)).toBeNull();
  });
});
