/**
 * eventoSelecao.ts — regra única de "quais eventos o Almoço oferece" e "qual
 * é o evento padrão" (Caixa, Cozinha, Folha de takeout, Reservas e o atalho
 * /almoco/reservas). Puro: sem Svelte, sem API. `hojeISO` é sempre parâmetro
 * (as telas passam `todayTorontoISO()`), o que deixa o Vitest determinístico.
 *
 * Regras: BR-ALM-CXA-024..026. Não confundir com `eventoPadrao` de
 * `$lib/relatorioFinanceiro` (regra própria: "mais recente <= hoje").
 */

import { EDIT_WINDOW_DAYS, formatDateBR } from "$lib/format";
import type { Evento } from "$lib/types";

export const MSG_EVENTO_NAO_ENCONTRADO =
  "Evento não encontrado. Escolha um evento no seletor.";
export const MSG_SEM_EVENTOS = "Nenhum evento cadastrado.";
export const MSG_TROCA_RECUSADA =
  "Salve ou descarte as alterações não salvas antes de trocar de evento.";
export const MSG_ERRO_EVENTOS =
  "Não foi possível carregar os eventos. Recarregue a página.";

const MS_POR_DIA = 86_400_000;

function utcDe(iso: string): number {
  const [y, m, d] = iso.split("-").map(Number);
  return Date.UTC(y, m - 1, d);
}

/** Soma dias a uma data ISO (YYYY-MM-DD) em UTC, sem efeito de DST. */
export function somarDiasISO(iso: string, dias: number): string {
  const dt = new Date(utcDe(iso));
  dt.setUTCDate(dt.getUTCDate() + dias);
  return dt.toISOString().slice(0, 10);
}

/** Diferença absoluta, em dias inteiros, entre duas datas ISO. */
export function distanciaDias(aISO: string, bISO: string): number {
  return Math.round(Math.abs(utcDe(aISO) - utcDe(bISO)) / MS_POR_DIA);
}

function porDataEId(a: Evento, b: Evento): number {
  return a.date.localeCompare(b.date) || a.id.localeCompare(b.id);
}

/** Eventos com data >= hoje − 90 dias, em ordem cronológica crescente. */
export function eventosOferecidos(
  eventos: Evento[],
  hojeISO: string,
): Evento[] {
  const piso = somarDiasISO(hojeISO, -EDIT_WINDOW_DAYS);
  return eventos.filter((e) => e.date >= piso).sort(porDataEId);
}

function maisProximoDe(lista: Evento[], hojeISO: string): Evento | null {
  let melhor: Evento | null = null;
  let melhorDist = Infinity;
  for (const e of [...lista].sort(porDataEId)) {
    const dist = distanciaDias(e.date, hojeISO);
    const futuro = e.date > hojeISO;
    const melhorFuturo = melhor !== null && melhor.date > hojeISO;
    if (
      melhor === null ||
      dist < melhorDist ||
      // empate de distância: vence o futuro; o desempate final por id já
      // vem da ordenação (o primeiro visto fica).
      (dist === melhorDist && futuro && !melhorFuturo)
    ) {
      melhor = e;
      melhorDist = dist;
    }
  }
  return melhor;
}

/**
 * Evento padrão: o mais próximo de hoje entre os oferecidos (empate: o
 * futuro). Sem nenhum oferecido, recua para o mais próximo de todos. `null`
 * só com a lista vazia.
 */
export function eventoMaisProximo(
  eventos: Evento[],
  hojeISO: string,
): Evento | null {
  const oferecidos = eventosOferecidos(eventos, hojeISO);
  return maisProximoDe(oferecidos.length > 0 ? oferecidos : eventos, hojeISO);
}

export type Selecao =
  | { estado: "sem-eventos" }
  | { estado: "nao-encontrado"; padrao: Evento }
  | { estado: "ok"; evento: Evento; padrao: Evento };

/** Resolve o `?evento=` indicado (ou o padrão) contra a lista. */
export function resolverSelecao(
  eventos: Evento[],
  hojeISO: string,
  idIndicado: string | null,
): Selecao {
  const padrao = eventoMaisProximo(eventos, hojeISO);
  if (padrao === null) return { estado: "sem-eventos" };
  if (idIndicado === null || idIndicado === "") {
    return { estado: "ok", evento: padrao, padrao };
  }
  const indicado = eventos.find((e) => e.id === idIndicado);
  if (!indicado) return { estado: "nao-encontrado", padrao };
  return { estado: "ok", evento: indicado, padrao };
}

/** Opções do seletor: oferecidos ∪ padrão ∪ selecionado, sem duplicata. */
export function opcoesSeletor(
  eventos: Evento[],
  hojeISO: string,
  selecionadoId: string | null,
): Evento[] {
  const mapa = new Map<string, Evento>();
  for (const e of eventosOferecidos(eventos, hojeISO)) mapa.set(e.id, e);
  const padrao = eventoMaisProximo(eventos, hojeISO);
  if (padrao) mapa.set(padrao.id, padrao);
  if (selecionadoId) {
    const sel = eventos.find((e) => e.id === selecionadoId);
    if (sel) mapa.set(sel.id, sel);
  }
  return [...mapa.values()].sort(porDataEId);
}

/** Aviso de evento não padrão; `null` quando é o padrão ou não há seleção. */
export function textoAvisoNaoPadrao(
  selecionado: Evento | null,
  padrao: Evento | null,
): string | null {
  if (!selecionado) return null;
  if (padrao && selecionado.id === padrao.id) return null;
  const deles = `Você está no evento de ${formatDateBR(selecionado.date)}`;
  if (!padrao) return `${deles}.`;
  return `${deles}, não no evento mais próximo de hoje (${formatDateBR(padrao.date)}).`;
}

export interface FraseAviso {
  texto: string;
  /** Quando presente, a página renderiza `texto`, o botão com `rotulo` e ".". */
  link?: { eventoId: string; rotulo: string };
}

export interface AvisoReservas {
  frases: FraseAviso[];
}

const FRASE_MUITO_LONGE =
  "Este evento está muito longe — provavelmente estamos na data errada.";

/**
 * Faixa única de avisos das Reservas: até duas frases, sem data repetida.
 * - A: há reservas abertas em `eventoAtivo`, que é o padrão → o aviso de não
 *   padrão perde a data do padrão (ela aparece no link).
 * - B: há reservas abertas em outro evento → duas frases, cada uma com a sua data.
 * - C: "muito longe" (só existe sem evento ativo) + aviso de não padrão.
 */
export function textoAvisoReservas(args: {
  selecionado: Evento | null;
  padrao: Evento | null;
  eventoAtivo: Evento | null;
  muitoFuturo: boolean;
}): AvisoReservas | null {
  const { selecionado, padrao, eventoAtivo, muitoFuturo } = args;
  const naoPadrao = textoAvisoNaoPadrao(selecionado, padrao);
  const frases: FraseAviso[] = [];

  if (eventoAtivo) {
    const linkAtivo = {
      eventoId: eventoAtivo.id,
      rotulo: formatDateBR(eventoAtivo.date),
    };
    if (naoPadrao && selecionado) {
      if (padrao && eventoAtivo.id === padrao.id) {
        // Caso A: a data do padrão é a do link.
        frases.push({
          texto: `Você está no evento de ${formatDateBR(selecionado.date)}, não no evento mais próximo de hoje.`,
        });
      } else {
        frases.push({ texto: naoPadrao });
      }
    }
    frases.push({ texto: "Há reservas abertas para ", link: linkAtivo });
  } else {
    if (muitoFuturo) frases.push({ texto: FRASE_MUITO_LONGE });
    if (naoPadrao) frases.push({ texto: naoPadrao });
  }

  return frases.length > 0 ? { frases } : null;
}
