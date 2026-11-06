import { describe, it, expect, beforeEach, vi } from "vitest";
import { get } from "svelte/store";

// vi.hoisted runs before imports — build minimal controllable stores without
// touching Firebase/Firestore at all (sessao.ts only composes 3 other stores,
// it does no I/O of its own).
const {
  fakeAuthStore,
  fakeUserDocStore,
  fakePessoaDocStore,
  fakePessoaDocFalhaStore,
} = vi.hoisted(() => {
  function makeStore<T>(initial: T) {
    let subscribers: Array<(v: T) => void> = [];
    let current = initial;
    return {
      subscribe(fn: (v: T) => void) {
        subscribers.push(fn);
        fn(current);
        return () => {
          subscribers = subscribers.filter((s) => s !== fn);
        };
      },
      set(v: T) {
        current = v;
        subscribers.forEach((s) => s(v));
      },
    };
  }

  type FakeUserDoc = { pessoaId: string; displayName: string } | null;
  type FakePessoaDoc = { name: string; roles: Record<string, string> } | null;

  const fakeAuthStore = makeStore({
    user: null as { uid: string } | null,
    loading: true,
  });
  const fakeUserDocStore = makeStore(null as FakeUserDoc);
  const fakePessoaDocStore = makeStore(null as FakePessoaDoc);
  const fakePessoaDocFalhaStore = makeStore(false);

  return {
    fakeAuthStore,
    fakeUserDocStore,
    fakePessoaDocStore,
    fakePessoaDocFalhaStore,
  };
});

vi.mock("$lib/stores/auth", () => ({
  authStore: fakeAuthStore,
}));

vi.mock("$lib/stores/userDoc", () => ({
  userDocStore: fakeUserDocStore,
}));

// R2-B2: a factory abaixo SUBSTITUI o módulo $lib/stores/pessoaDoc inteiro.
// Depois do Step 29, sessao.ts também importa pessoaDocFalhaStore — sem
// exportá-lo aqui, o module init de sessao.ts (`pessoaDocFalhaStore.subscribe`)
// roda sobre `undefined` e o arquivo inteiro morre no import, antes de
// qualquer asserção.
vi.mock("$lib/stores/pessoaDoc", () => ({
  pessoaDocStore: fakePessoaDocStore,
  pessoaDocFalhaStore: fakePessoaDocFalhaStore,
}));

import { sessaoStore } from "$lib/stores/sessao";

describe("sessao store (derivada de auth + userDoc + pessoaDoc)", () => {
  beforeEach(() => {
    fakeAuthStore.set({ user: null, loading: true });
    fakeUserDocStore.set(null);
    fakePessoaDocStore.set(null);
    fakePessoaDocFalhaStore.set(false);
  });

  it('estado inicial é "carregando" (auth ainda resolvendo)', () => {
    expect(get(sessaoStore).estado).toBe("carregando");
  });

  it('permanece "carregando" quando auth resolve sem usuário (guards tratam o redirect)', () => {
    fakeAuthStore.set({ user: null, loading: false });
    expect(get(sessaoStore).estado).toBe("carregando");
  });

  it('vira "carregando" quando auth tem usuário mas userDoc ainda não tem pessoaId nem chegou', () => {
    fakeAuthStore.set({ user: { uid: "u1" }, loading: false });
    fakeUserDocStore.set({ pessoaId: "p1", displayName: "Alice" });
    // pessoaDoc ainda não chegou (fica null) — listener de pessoas/{pessoaId}
    // ainda não entregou o snapshot.
    expect(get(sessaoStore).estado).toBe("carregando");
  });

  it('vira "sem-pessoa" quando userDoc resolve sem pessoaId', () => {
    fakeAuthStore.set({ user: { uid: "u1" }, loading: false });
    fakeUserDocStore.set({ pessoaId: "", displayName: "Alice" });

    const sessao = get(sessaoStore);
    expect(sessao.estado).toBe("sem-pessoa");
    expect(sessao.roles).toEqual({});
    expect(sessao.nome).toBe("Alice");
  });

  it('vira "pronto" com os papéis da pessoa quando a cadeia inteira resolve', () => {
    fakeAuthStore.set({ user: { uid: "u1" }, loading: false });
    fakeUserDocStore.set({ pessoaId: "p1", displayName: "Alice" });
    fakePessoaDocStore.set({ name: "Alice Silva", roles: { gestao: "admin" } });

    const sessao = get(sessaoStore);
    expect(sessao.estado).toBe("pronto");
    expect(sessao.uid).toBe("u1");
    expect(sessao.pessoaId).toBe("p1");
    expect(sessao.nome).toBe("Alice Silva");
    expect(sessao.roles).toEqual({ gestao: "admin" });
  });

  it("usa o displayName do userDoc como fallback quando pessoaDoc.name está vazio", () => {
    fakeAuthStore.set({ user: { uid: "u1" }, loading: false });
    fakeUserDocStore.set({ pessoaId: "p1", displayName: "Alice" });
    fakePessoaDocStore.set({ name: "", roles: { almoco: "voluntario" } });

    expect(get(sessaoStore).nome).toBe("Alice");
  });

  it("reflete os novos papéis depois que pessoaId muda (vínculo) e o pessoaDoc da nova pessoa resolve", () => {
    fakeAuthStore.set({ user: { uid: "u1" }, loading: false });
    fakeUserDocStore.set({ pessoaId: "p1", displayName: "Alice" });
    fakePessoaDocStore.set({ name: "Alice", roles: { almoco: "voluntario" } });
    expect(get(sessaoStore).roles).toEqual({ almoco: "voluntario" });

    // Vínculo: userDoc reaponta pessoaId. `pessoaDoc.ts` não zera a store ao
    // reabrir o listener (attach() só troca a subscription, não faz
    // set(null) antes do snapshot novo chegar) — então os papéis da pessoa
    // ANTIGA continuam visíveis por um instante, até o snapshot da pessoa
    // nova resolver. sessaoStore reflete essa mesma janela: não é
    // "carregando", é "pronto" com dado desatualizado.
    fakeUserDocStore.set({ pessoaId: "p2", displayName: "Alice" });
    expect(get(sessaoStore)).toMatchObject({
      estado: "pronto",
      pessoaId: "p2",
      roles: { almoco: "voluntario" },
    });

    fakePessoaDocStore.set({
      name: "Alice",
      roles: { gestao: "admin", almoco: "voluntario" },
    });

    const sessao = get(sessaoStore);
    expect(sessao.estado).toBe("pronto");
    expect(sessao.pessoaId).toBe("p2");
    expect(sessao.roles).toEqual({ gestao: "admin", almoco: "voluntario" });
  });

  it('volta para "carregando" no logout (auth perde o usuário)', () => {
    fakeAuthStore.set({ user: { uid: "u1" }, loading: false });
    fakeUserDocStore.set({ pessoaId: "p1", displayName: "Alice" });
    fakePessoaDocStore.set({ name: "Alice", roles: { gestao: "admin" } });
    expect(get(sessaoStore).estado).toBe("pronto");

    fakeAuthStore.set({ user: null, loading: false });

    const sessao = get(sessaoStore);
    expect(sessao.estado).toBe("carregando");
    expect(sessao.roles).toEqual({});
  });

  it('NÃO passa por "sem-pessoa" quando auth resolve antes do userDoc entregar o primeiro snapshot (regressão do bounce /espera→"/" em toda navegação fresca)', () => {
    // userDocStore começa null (seu valor inicial, ANTES do listener de
    // users/{uid} responder) — indistinguível, em si, de "resolveu e não
    // tem pessoaId". Sem o reset em auth.subscribe, esse null era lido como
    // "sem-pessoa" (roles vazio) no instante em que auth resolve, disparando
    // o guard de "waiting" do (app)/+layout.svelte pra /espera.
    fakeUserDocStore.set(null);
    fakeAuthStore.set({ user: { uid: "u1" }, loading: false });

    expect(get(sessaoStore).estado).toBe("carregando");

    // userDoc entrega o snapshot real (pessoaId presente) — ainda
    // "carregando" até o pessoaDoc encadeado resolver.
    fakeUserDocStore.set({ pessoaId: "p1", displayName: "Alice" });
    expect(get(sessaoStore).estado).toBe("carregando");

    fakePessoaDocStore.set({
      name: "Alice",
      roles: { atendimento: "voluntario" },
    });
    expect(get(sessaoStore)).toMatchObject({
      estado: "pronto",
      roles: { atendimento: "voluntario" },
    });
  });

  // --- estado "irrecuperavel" (D10/D11/R1-B1) ---

  it('vira "irrecuperavel" quando pessoaDocFalhaStore sinaliza que a escada esgotou as tentativas', () => {
    fakeAuthStore.set({ user: { uid: "u1" }, loading: false });
    fakeUserDocStore.set({ pessoaId: "p1", displayName: "Alice" });
    // pessoaDoc nunca resolveu (fica null) — é exatamente o estado em que a
    // escada de recuperação desiste.
    fakePessoaDocFalhaStore.set(true);

    const sessao = get(sessaoStore);
    expect(sessao.estado).toBe("irrecuperavel");
    expect(sessao.uid).toBe("u1");
    expect(sessao.pessoaId).toBe("p1");
  });

  it('a checagem de falha vem ANTES do ramo "carregando" — sem isto o estado terminal fica escondido atrás de "carregando" (R1-B1)', () => {
    fakeAuthStore.set({ user: { uid: "u1" }, loading: false });
    fakeUserDocStore.set({ pessoaId: "p1", displayName: "Alice" });
    expect(get(sessaoStore).estado).toBe("carregando");

    fakePessoaDocFalhaStore.set(true);
    expect(get(sessaoStore).estado).toBe("irrecuperavel");
  });

  it('"irrecuperavel" NÃO se confunde com "sem-pessoa" — são estados distintos com causas distintas (D11)', () => {
    // "sem-pessoa": userDoc resolveu e NUNCA teve pessoaId — não é erro, é
    // "nunca teve papéis" por design (D1: não deveria acontecer, mas o
    // estado existe para não mentir "carregando" se acontecer).
    fakeAuthStore.set({ user: { uid: "u1" }, loading: false });
    fakeUserDocStore.set({ pessoaId: "", displayName: "Alice" });
    expect(get(sessaoStore).estado).toBe("sem-pessoa");

    // "irrecuperavel": pessoaId PRESENTE, mas a escada de recuperação
    // desistiu de ler o registro — "não conseguimos verificar", nunca
    // "você não tem acesso".
    fakeUserDocStore.set({ pessoaId: "p1", displayName: "Alice" });
    fakePessoaDocFalhaStore.set(true);
    expect(get(sessaoStore).estado).toBe("irrecuperavel");
    expect(get(sessaoStore).estado).not.toBe("sem-pessoa");
  });

  it('troca de uid reseta "irrecuperavel" (a flag de falha não pode vazar entre sessões — regressão do L-008)', () => {
    fakeAuthStore.set({ user: { uid: "u1" }, loading: false });
    fakeUserDocStore.set({ pessoaId: "p1", displayName: "Alice" });
    fakePessoaDocFalhaStore.set(true);
    expect(get(sessaoStore).estado).toBe("irrecuperavel");

    // Logout + login com uid diferente — a flag mockada continua "true" (o
    // fake não simula o reset real de pessoaDoc.ts), mas sessao.ts precisa
    // zerar a SUA cópia local (latestPessoaDocFalha) na transição de uid.
    fakeAuthStore.set({ user: null, loading: false });
    fakeAuthStore.set({ user: { uid: "u2" }, loading: false });

    expect(get(sessaoStore).estado).not.toBe("irrecuperavel");
  });

  it('a janela do L-008 (auth resolvido + userDoc no valor inicial) continua sendo "carregando", nunca "irrecuperavel"', () => {
    fakeUserDocStore.set(null);
    fakeAuthStore.set({ user: { uid: "u1" }, loading: false });

    expect(get(sessaoStore).estado).toBe("carregando");
  });
});

// Rota carregada sob demanda: o grafo da página (ex.: /almoco/caixa importa
// auth via api.ts) avalia antes do grafo do (app)/+layout, e o Firebase Auth
// resolve no meio — sessao.ts assina com auth JÁ resolvido e userDoc ainda no
// null de partida. Reproduzido no browser contra o emulador (Quick Task
// 2026-10-12): "sem-pessoa" → /espera → "/", perdendo o deep link.
describe("sessao store avaliada depois do auth resolver (rota carregada sob demanda)", () => {
  async function importarFresca() {
    vi.resetModules();
    return (await import("$lib/stores/sessao")).sessaoStore;
  }

  beforeEach(() => {
    fakeAuthStore.set({ user: { uid: "u1" }, loading: false });
    fakeUserDocStore.set(null);
    fakePessoaDocStore.set(null);
    fakePessoaDocFalhaStore.set(false);
  });

  it('NÃO passa por "sem-pessoa" com userDoc ainda no null inicial — fica "carregando" até o snapshot chegar', async () => {
    const fresca = await importarFresca();
    expect(get(fresca).estado).toBe("carregando");

    fakeUserDocStore.set({ pessoaId: "p1", displayName: "Alice" });
    expect(get(fresca).estado).toBe("carregando");

    fakePessoaDocStore.set({ name: "Alice", roles: { almoco: "voluntario" } });
    expect(get(fresca)).toMatchObject({
      estado: "pronto",
      roles: { almoco: "voluntario" },
    });
  });

  it("usa a cadeia já carregada quando userDoc e pessoaDoc resolveram antes do import", async () => {
    fakeUserDocStore.set({ pessoaId: "p1", displayName: "Alice" });
    fakePessoaDocStore.set({ name: "Alice", roles: { almoco: "voluntario" } });

    const fresca = await importarFresca();
    expect(get(fresca)).toMatchObject({
      estado: "pronto",
      roles: { almoco: "voluntario" },
    });
  });

  it('null emitido DEPOIS do subscribe inicial continua valendo como "sem-pessoa" (doc removido)', async () => {
    fakeUserDocStore.set({ pessoaId: "p1", displayName: "Alice" });
    const fresca = await importarFresca();

    fakeUserDocStore.set(null);
    expect(get(fresca).estado).toBe("sem-pessoa");
  });
});
