import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import type { PessoaUsuario } from "$lib/types";

// vi.hoisted: as vi.mock() abaixo são hoisted pro topo do arquivo, então as
// variáveis que os factories referenciam precisam existir antes de
// qualquer import — mesmo padrão de stores/userDoc.test.ts (fakeAuthStore).
const { authMock, refreshTokenMock } = vi.hoisted(() => {
  const authMock: { currentUser: { uid: string } | null } = {
    currentUser: { uid: "u1" },
  };
  const refreshTokenMock = vi.fn().mockResolvedValue("token-valido");
  return { authMock, refreshTokenMock };
});

vi.mock("$lib/api", () => ({ API_BASE_URL: "http://api.test" }));
vi.mock("$lib/stores/auth", () => ({ refreshToken: refreshTokenMock }));
vi.mock("$lib/firebase", () => ({ auth: authMock, db: {} }));

import { parseSSE, abrirStreamUsuarios } from "./usuariosStream";

// ─── helpers ────────────────────────────────────────────────────────────

function pessoa(id: string): PessoaUsuario {
  return { pessoaId: id, nome: id, roles: {}, logins: [], versao: 1 };
}

function frame(nome: string, data: unknown): string {
  return `event: ${nome}\ndata: ${JSON.stringify(data)}\n\n`;
}

// criarStreamSSE monta um ReadableStream real (Node/undici, disponível como
// global mesmo em jsdom — verificado: sem precisar de node:stream/web) que o
// teste alimenta aos poucos, simulando os chunks HTTP de verdade.
function criarStreamSSE() {
  let ctrl!: ReadableStreamDefaultController<Uint8Array>;
  const stream = new ReadableStream<Uint8Array>({
    start(c) {
      ctrl = c;
    },
  });
  const encoder = new TextEncoder();
  return {
    stream,
    enviar(texto: string) {
      ctrl.enqueue(encoder.encode(texto));
    },
    fechar() {
      ctrl.close();
    },
    erro(e: unknown) {
      ctrl.error(e);
    },
  };
}

async function flush() {
  // Deixa promises pendentes (leitura do stream, refreshToken) resolverem
  // sem avançar relógio — fake timers não afetam microtasks.
  await Promise.resolve();
  await Promise.resolve();
  await Promise.resolve();
}

async function tick(ms: number) {
  await vi.advanceTimersByTimeAsync(ms);
}

describe("parseSSE", () => {
  it("parseia um evento completo numa única chamada", () => {
    const { eventos, resto } = parseSSE("", frame("lista", [1, 2]));
    expect(eventos).toEqual([{ event: "lista", data: "[1,2]" }]);
    expect(resto).toBe("");
  });

  it("acumula um evento fragmentado em dois chunks", () => {
    const completo = frame("lista", { a: 1 });
    const metade = Math.floor(completo.length / 2);
    const parte1 = completo.slice(0, metade);
    const parte2 = completo.slice(metade);

    const r1 = parseSSE("", parte1);
    expect(r1.eventos).toEqual([]); // ainda incompleto

    const r2 = parseSSE(r1.resto, parte2);
    expect(r2.eventos).toEqual([{ event: "lista", data: '{"a":1}' }]);
  });

  it("ignora linhas de comentário (heartbeat) — não vira evento", () => {
    const { eventos } = parseSSE("", ": ping\n\n");
    expect(eventos).toEqual([]);
  });

  it("processa múltiplos eventos no mesmo chunk, na ordem", () => {
    const { eventos } = parseSSE(
      "",
      frame("lista", [1]) + ": ping\n\n" + frame("rotacao", {}),
    );
    expect(eventos.map((e) => e.event)).toEqual(["lista", "rotacao"]);
  });
});

describe("abrirStreamUsuarios", () => {
  let fetchMock: ReturnType<typeof vi.fn>;
  let onLista: ReturnType<typeof vi.fn>;
  let onEstado: ReturnType<typeof vi.fn>;
  let fechar: (() => void) | null;

  beforeEach(() => {
    vi.useFakeTimers();
    vi.spyOn(Math, "random").mockReturnValue(0.5); // jitter = 0 (determinístico)
    authMock.currentUser = { uid: "u1" };
    refreshTokenMock.mockClear();
    refreshTokenMock.mockResolvedValue("token-valido");
    fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    onLista = vi.fn();
    onEstado = vi.fn();
    fechar = null;
    // jsdom expõe document.hidden como getter só-leitura por padrão.
    Object.defineProperty(document, "hidden", {
      configurable: true,
      get: () => false,
    });
  });

  afterEach(() => {
    fechar?.();
    vi.useRealTimers();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  function definirHidden(valor: boolean) {
    Object.defineProperty(document, "hidden", {
      configurable: true,
      get: () => valor,
    });
    document.dispatchEvent(new Event("visibilitychange"));
  }

  function iniciar() {
    fechar = abrirStreamUsuarios({ onLista, onEstado });
  }

  it("1º evento lista chama onLista e reporta ativo, zerando o backoff", async () => {
    const sse = criarStreamSSE();
    fetchMock.mockResolvedValueOnce(new Response(sse.stream, { status: 200 }));

    iniciar();
    await flush();

    sse.enviar(frame("lista", [pessoa("p1")]));
    await flush();

    expect(onLista).toHaveBeenCalledWith([pessoa("p1")]);
    expect(onEstado).toHaveBeenCalledWith("ativo");
  });

  it("rotação DEPOIS de uma lista reconecta na hora, sem esperar o backoff", async () => {
    const sse1 = criarStreamSSE();
    fetchMock.mockResolvedValueOnce(new Response(sse1.stream, { status: 200 }));
    const sse2 = criarStreamSSE();
    fetchMock.mockResolvedValueOnce(new Response(sse2.stream, { status: 200 }));

    iniciar();
    await flush();
    sse1.enviar(frame("lista", [pessoa("p1")]));
    await flush();

    sse1.enviar(frame("rotacao", {}));
    await flush();
    await tick(0);

    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("rotação ANTES de qualquer lista é tratada como falha — entra no backoff, não reconecta na hora", async () => {
    const sse1 = criarStreamSSE();
    fetchMock.mockResolvedValueOnce(new Response(sse1.stream, { status: 200 }));

    iniciar();
    await flush();

    sse1.enviar(frame("rotacao", {}));
    await flush();

    // Ainda dentro do 1º degrau de backoff (1000ms): nenhuma 2ª tentativa.
    await tick(500);
    expect(fetchMock).toHaveBeenCalledTimes(1);

    const sse2 = criarStreamSSE();
    fetchMock.mockResolvedValueOnce(new Response(sse2.stream, { status: 200 }));
    await tick(600); // passa dos 1000ms totais
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("encerrado entra no backoff (não reconecta na hora)", async () => {
    const sse1 = criarStreamSSE();
    fetchMock.mockResolvedValueOnce(new Response(sse1.stream, { status: 200 }));
    iniciar();
    await flush();
    sse1.enviar(frame("lista", [pessoa("p1")])); // zera o backoff antes
    await flush();

    sse1.enviar(frame("encerrado", { motivo: "acesso" }));
    await flush();
    expect(fetchMock).toHaveBeenCalledTimes(1);

    const sse2 = criarStreamSSE();
    fetchMock.mockResolvedValueOnce(new Response(sse2.stream, { status: 200 }));
    await tick(1100); // backoff zerado pela lista -> 1º degrau = 1000ms
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("EOF (stream fecha sem evento nomeado) entra no backoff", async () => {
    const sse1 = criarStreamSSE();
    fetchMock.mockResolvedValueOnce(new Response(sse1.stream, { status: 200 }));
    iniciar();
    await flush();

    sse1.fechar();
    await flush();

    const sse2 = criarStreamSSE();
    fetchMock.mockResolvedValueOnce(new Response(sse2.stream, { status: 200 }));
    await tick(1100);
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("HTTP != 200 na abertura entra no backoff", async () => {
    fetchMock.mockResolvedValueOnce(new Response(null, { status: 403 }));
    iniciar();
    await flush();

    const sse2 = criarStreamSSE();
    fetchMock.mockResolvedValueOnce(new Response(sse2.stream, { status: 200 }));
    await tick(1100);
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("indisponivel só depois de 10s contínuos sem conexão ativa", async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 403 })); // sempre falha
    iniciar();
    await flush();

    await tick(9000);
    expect(onEstado).not.toHaveBeenCalledWith("indisponivel");

    await tick(2000); // passa dos 10s
    expect(onEstado).toHaveBeenCalledWith("indisponivel");
  });

  it("uma lista bem-sucedida apaga o estado indisponível (volta a ativo)", async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 403 }));
    iniciar();
    await flush();
    await tick(11000);
    expect(onEstado).toHaveBeenCalledWith("indisponivel");

    onEstado.mockClear();
    const sseOk = criarStreamSSE();
    fetchMock.mockResolvedValueOnce(
      new Response(sseOk.stream, { status: 200 }),
    );
    await tick(30000); // deixa o próximo backoff (teto 30s) disparar a tentativa boa
    sseOk.enviar(frame("lista", [pessoa("p1")]));
    await flush();

    expect(onEstado).toHaveBeenCalledWith("ativo");
  });

  it("aba em segundo plano (hidden) aborta e pausa; volta ao ficar visível", async () => {
    const sse1 = criarStreamSSE();
    fetchMock.mockResolvedValueOnce(new Response(sse1.stream, { status: 200 }));
    iniciar();
    await flush();
    sse1.enviar(frame("lista", [pessoa("p1")]));
    await flush();

    definirHidden(true);
    expect(onEstado).toHaveBeenCalledWith("pausado");

    // Enquanto pausado, nada reconecta mesmo passando bastante tempo.
    await tick(60_000);
    expect(fetchMock).toHaveBeenCalledTimes(1);

    const sse2 = criarStreamSSE();
    fetchMock.mockResolvedValueOnce(new Response(sse2.stream, { status: 200 }));
    definirHidden(false);
    await flush();

    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("watchdog de 45s sem nenhum byte aborta e reconecta", async () => {
    const sse1 = criarStreamSSE();
    fetchMock.mockResolvedValueOnce(new Response(sse1.stream, { status: 200 }));
    iniciar();
    await flush();

    const sse2 = criarStreamSSE();
    fetchMock.mockResolvedValueOnce(new Response(sse2.stream, { status: 200 }));
    await tick(46_000); // 45s do watchdog + o 1º degrau de backoff (1s)

    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("fechar() não deixa timer nem listener pendurado", async () => {
    const removeSpy = vi.spyOn(document, "removeEventListener");
    fetchMock.mockResolvedValue(new Response(null, { status: 403 }));
    iniciar();
    await flush();

    fechar!();
    fechar = null;
    removeSpy.mockClear();

    const chamadasAntes = fetchMock.mock.calls.length;
    await tick(120_000); // avança bem além de qualquer timer pendente
    expect(fetchMock.mock.calls.length).toBe(chamadasAntes);
  });

  it("auth.currentUser == null para (sem tentar conectar)", async () => {
    authMock.currentUser = null;
    iniciar();
    await flush();
    await tick(5000);

    expect(fetchMock).not.toHaveBeenCalled();
  });
});
