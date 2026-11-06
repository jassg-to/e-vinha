/**
 * realtime/usuariosStream.ts — cliente SSE do painel admin em tempo real
 * (D7, realtime-painel-admin).
 *
 * `fetch` + `ReadableStream`, NÃO `EventSource` (D1): EventSource não manda
 * header customizado, e o token vai sempre em `Authorization: Bearer`, nunca
 * em query string (vazaria pro log de request do Cloud Run).
 *
 * Ciclo de vida atado à rota (padrão de realtime/reservas.ts): a página
 * chama abrirStreamUsuarios no onMount e usa o retorno (fechar) como
 * cleanup. Não é store global.
 */

import { API_BASE_URL } from "$lib/api";
import { refreshToken } from "$lib/stores/auth";
import { auth } from "$lib/firebase";
import type { PessoaUsuario } from "$lib/types";

export type EstadoStream = "conectando" | "ativo" | "pausado" | "indisponivel";

export interface SSEEvento {
  event: string;
  data: string;
}

/**
 * parseSSE é puro e incremental: recebe o buffer sobrando da chamada
 * anterior + o chunk novo, devolve os eventos completos (separados por
 * linha em branco) e o resto (cauda incompleta) pra próxima chamada.
 * Linhas de comentário (começando com ":", ex.: "': ping'") são ignoradas —
 * um bloco só de comentário não vira evento (o heartbeat não tem `event:`
 * nem `data:` pro cliente agir; ele só existe pra manter a conexão viva e
 * alimentar o watchdog, que já reresseta a cada byte recebido).
 */
export function parseSSE(
  buffer: string,
  chunk: string,
): { eventos: SSEEvento[]; resto: string } {
  const texto = buffer + chunk;
  const blocos = texto.split("\n\n");
  const resto = blocos.pop() ?? "";

  const eventos: SSEEvento[] = [];
  for (const bloco of blocos) {
    const evento = parseBloco(bloco);
    if (evento) eventos.push(evento);
  }
  return { eventos, resto };
}

function parseBloco(bloco: string): SSEEvento | null {
  let event = "";
  const dataLinhas: string[] = [];
  for (const linhaCrua of bloco.split("\n")) {
    const linha = linhaCrua.replace(/\r$/, "");
    if (linha === "" || linha.startsWith(":")) continue; // comentário/heartbeat
    if (linha.startsWith("event:")) {
      event = linha.slice("event:".length).trim();
    } else if (linha.startsWith("data:")) {
      dataLinhas.push(linha.slice("data:".length).trim());
    }
  }
  if (!event) return null; // bloco vazio ou só comentário — sem event: não é um evento nomeado
  return { event, data: dataLinhas.join("\n") };
}

const BACKOFF_DEGRAUS_MS = [1000, 2000, 4000, 8000, 16000, 30000];
const JANELA_INDISPONIVEL_MS = 10_000;
const WATCHDOG_MS = 45_000;

function comJitter(baseMs: number): number {
  // ±20% de jitter — evita que várias abas/instâncias reconectem em uníssono.
  const jitter = baseMs * (Math.random() * 0.4 - 0.2);
  return Math.max(0, Math.round(baseMs + jitter));
}

export interface AbrirStreamUsuariosOpcoes {
  onLista: (lista: PessoaUsuario[]) => void;
  onEstado: (estado: EstadoStream) => void;
}

/**
 * abrirStreamUsuarios inicia a conexão e devolve fechar(). Não chama goto
 * nem snackbar (D7) — a página decide o que fazer com onEstado.
 */
export function abrirStreamUsuarios({
  onLista,
  onEstado,
}: AbrirStreamUsuariosOpcoes): () => void {
  let fechado = false;
  let pausado = false;
  let backoffIndex = 0;
  let reconexaoAgendada = false;
  let abortAtual: AbortController | null = null;
  let watchdogTimer: ReturnType<typeof setTimeout> | null = null;
  let indisponivelTimer: ReturnType<typeof setTimeout> | null = null;
  let backoffTimer: ReturnType<typeof setTimeout> | null = null;

  function setEstado(estado: EstadoStream) {
    if (fechado) return;
    onEstado(estado);
  }

  function armarIndisponivelSeNecessario() {
    if (indisponivelTimer || pausado || fechado) return;
    indisponivelTimer = setTimeout(() => {
      indisponivelTimer = null;
      setEstado("indisponivel");
    }, JANELA_INDISPONIVEL_MS);
  }

  function limparIndisponivel() {
    if (indisponivelTimer) {
      clearTimeout(indisponivelTimer);
      indisponivelTimer = null;
    }
  }

  function armarWatchdog() {
    limparWatchdog();
    watchdogTimer = setTimeout(() => {
      watchdogTimer = null;
      // 45s sem nenhum byte: aborta a conexão travada e reconecta como falha.
      abortAtual?.abort();
      agendarReconexao();
    }, WATCHDOG_MS);
  }

  function limparWatchdog() {
    if (watchdogTimer) {
      clearTimeout(watchdogTimer);
      watchdogTimer = null;
    }
  }

  function limparBackoffTimer() {
    if (backoffTimer) {
      clearTimeout(backoffTimer);
      backoffTimer = null;
    }
  }

  function limparTudo() {
    limparWatchdog();
    limparIndisponivel();
    limparBackoffTimer();
  }

  // agendarReconexao trata a saída como FALHA (backoff 1-2-4-8-16-30s ±20%,
  // D7): encerrado/erro/EOF/rede/HTTP≠200, watchdog, e rotação antes de
  // qualquer lista nesta conexão (freio do laço, R1-B3).
  function agendarReconexao() {
    if (fechado || pausado || reconexaoAgendada) return;
    reconexaoAgendada = true;
    armarIndisponivelSeNecessario();
    const espera = comJitter(
      BACKOFF_DEGRAUS_MS[Math.min(backoffIndex, BACKOFF_DEGRAUS_MS.length - 1)],
    );
    backoffIndex = Math.min(backoffIndex + 1, BACKOFF_DEGRAUS_MS.length - 1);
    backoffTimer = setTimeout(() => {
      backoffTimer = null;
      reconexaoAgendada = false;
      conectarComEstado();
    }, espera);
  }

  // reconectarAgora trata a saída como FIM ESPERADO (rotação depois de ao
  // menos uma lista nesta conexão): reconecta já, sem backoff nem aviso.
  function reconectarAgora() {
    if (fechado || pausado || reconexaoAgendada) return;
    reconexaoAgendada = true;
    queueMicrotask(() => {
      reconexaoAgendada = false;
      conectarComEstado();
    });
  }

  function conectarComEstado() {
    if (fechado || pausado) return;
    setEstado("conectando");
    armarIndisponivelSeNecessario();
    void tentarConexao();
  }

  async function tentarConexao(): Promise<void> {
    if (fechado || pausado) return;

    if (!auth.currentUser) {
      // Logout em curso: para em silêncio (D7) — o unmount da página fecha
      // o stream de qualquer forma quando a perda de acesso é real.
      return;
    }

    let token: string;
    try {
      token = await refreshToken();
    } catch {
      agendarReconexao();
      return;
    }
    if (fechado || pausado) return;

    const controller = new AbortController();
    abortAtual = controller;
    let recebeuListaNestaConexao = false;
    let buffer = "";

    try {
      const resposta = await fetch(`${API_BASE_URL}/api/v1/users/stream`, {
        headers: { Authorization: `Bearer ${token}` },
        signal: controller.signal,
      });

      if (resposta.status !== 200 || !resposta.body) {
        agendarReconexao();
        return;
      }

      const reader = resposta.body.getReader();
      const decoder = new TextDecoder();
      armarWatchdog();

      for (;;) {
        const { done, value } = await reader.read();
        if (fechado || pausado) return;
        if (done) {
          // EOF sem termos reagido a um evento nomeado antes — falha (D7).
          agendarReconexao();
          return;
        }
        armarWatchdog();

        const chunk = decoder.decode(value, { stream: true });
        const resultado = parseSSE(buffer, chunk);
        buffer = resultado.resto;

        for (const evento of resultado.eventos) {
          if (evento.event === "lista") {
            recebeuListaNestaConexao = true;
            backoffIndex = 0;
            limparIndisponivel();
            setEstado("ativo");
            let lista: PessoaUsuario[];
            try {
              lista = JSON.parse(evento.data) as PessoaUsuario[];
            } catch {
              continue; // payload malformado — ignora o evento, mantém a conexão
            }
            onLista(lista);
          } else if (evento.event === "rotacao") {
            limparWatchdog();
            controller.abort();
            if (recebeuListaNestaConexao) {
              reconectarAgora();
            } else {
              // Freio contra laço de rotação (D7/R1-B3): uma rotação antes
              // de qualquer lista é tratada como falha, não como fim
              // esperado — entra no backoff em vez de reconectar na hora.
              agendarReconexao();
            }
            return;
          } else if (evento.event === "encerrado" || evento.event === "erro") {
            limparWatchdog();
            controller.abort();
            agendarReconexao();
            return;
          }
          // eventos desconhecidos: ignorados (compatibilidade futura)
        }
      }
    } catch {
      if (fechado || pausado) return;
      agendarReconexao();
    }
  }

  function aoMudarVisibilidade() {
    if (fechado) return;
    if (document.hidden) {
      if (pausado) return;
      pausado = true;
      limparTudo();
      abortAtual?.abort();
      setEstado("pausado");
    } else {
      if (!pausado) return;
      pausado = false;
      backoffIndex = 0;
      reconexaoAgendada = false;
      conectarComEstado();
    }
  }

  document.addEventListener("visibilitychange", aoMudarVisibilidade);
  conectarComEstado();

  return function fechar() {
    fechado = true;
    document.removeEventListener("visibilitychange", aoMudarVisibilidade);
    limparTudo();
    abortAtual?.abort();
  };
}
