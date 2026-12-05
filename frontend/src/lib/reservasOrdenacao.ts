/**
 * reservasOrdenacao.ts — ordenação da lista de reservas do Almoço
 * (specs/archive/2026-11-26-reservas-ordenacao-salvar, D1; BR-ALM-RSV-029).
 *
 * Módulo puro (exceto leitura/escrita da preferência em localStorage) para
 * entrar na coverage de src/lib/**.
 */

import { browser } from "$app/environment";
import type { Reserva } from "$lib/types";
import { PLACEHOLDER_IDENTIDADE_AUSENTE } from "$lib/identidadeReservas";

export type OrdemReservas = "atualizacao" | "nome";

export const ORDEM_PADRAO: OrdemReservas = "atualizacao";

const CHAVE_ORDEM = "evinha:almoco:reservas:ordem";

// Instante de updatedAt em ms; NaN e o zero do Go (0001-01-01) viram -Infinity
// para irem ao fim na ordem decrescente. Nunca comparar a string: o Go corta
// zeros finais da fração ("…:05.1Z" vs "…:05.12Z").
export function instante(updatedAt: string): number {
  const t = Date.parse(updatedAt);
  if (Number.isNaN(t) || t <= Date.parse("0001-01-02T00:00:00Z")) {
    return Number.NEGATIVE_INFINITY;
  }
  return t;
}

function compararNome(a: Reserva, b: Reserva): number {
  // Anônimo (lancamento-almoco D1, Critic R1-W3): depois das nomeadas e do placeholder de
  // órfã, entre si por createdAt crescente. Vale nas duas ordens (o desempate de
  // "atualizacao" também passa por aqui).
  const aAnon = a.anonimo === true;
  const bAnon = b.anonimo === true;
  if (aAnon !== bAnon) return aAnon ? 1 : -1;
  if (aAnon) return a.createdAt.localeCompare(b.createdAt);
  const aPh = a.name === PLACEHOLDER_IDENTIDADE_AUSENTE;
  const bPh = b.name === PLACEHOLDER_IDENTIDADE_AUSENTE;
  if (aPh !== bPh) return aPh ? -1 : 1;
  return a.name.localeCompare(b.name, "pt-BR", { sensitivity: "base" });
}

function compararAtualizacaoDesc(a: Reserva, b: Reserva): number {
  const ta = instante(a.updatedAt);
  const tb = instante(b.updatedAt);
  if (ta === tb) return 0;
  return ta > tb ? -1 : 1;
}

function compararId(a: Reserva, b: Reserva): number {
  return a.id < b.id ? -1 : a.id > b.id ? 1 : 0;
}

export function ordenarReservas(
  reservas: Reserva[],
  ordem: OrdemReservas,
): Reserva[] {
  const copia = [...reservas];
  if (ordem === "nome") {
    return copia.sort(
      (a, b) =>
        compararNome(a, b) || compararAtualizacaoDesc(a, b) || compararId(a, b),
    );
  }
  return copia.sort(
    (a, b) =>
      compararAtualizacaoDesc(a, b) || compararNome(a, b) || compararId(a, b),
  );
}

export function lerOrdemSalva(): OrdemReservas {
  if (!browser) return ORDEM_PADRAO;
  try {
    const v = localStorage.getItem(CHAVE_ORDEM);
    return v === "atualizacao" || v === "nome" ? v : ORDEM_PADRAO;
  } catch {
    return ORDEM_PADRAO;
  }
}

export function salvarOrdem(o: OrdemReservas): void {
  if (!browser) return;
  try {
    localStorage.setItem(CHAVE_ORDEM, o);
  } catch {
    // storage desativado ou cheio: a escolha vale só nesta sessão.
  }
}
