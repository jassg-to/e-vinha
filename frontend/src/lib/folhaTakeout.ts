/**
 * folhaTakeout.ts — lógica de derivação pura da folha de preparo de takeout.
 *
 * Sem dependência de Firestore/Svelte — testável isolado em Vitest (sem emulator).
 * Opera sobre o shape de reserva já normalizado; `Reserva` (types.ts) é
 * estruturalmente compatível com `FolhaReserva` (P11 — a folha passou a
 * consumir api.listReservas, não mais o documento cru do Firestore via
 * `RawReserva`; `RawReserva` DEIXOU de satisfazer esta interface, porque
 * name/contact saíram do documento).
 *
 * Regras: BR-ALM-RSV-004/005 (item é takeout ⇔ categoria ∈ {pote, takeout-completo};
 * (type, categoria) é único por reserva) e BR-ALM-CXA-007..011.
 */

import type { ReservaItem } from "$lib/types";
import { ROTULO_ANONIMO } from "$lib/identidadeReservas";

export type TipoPrato = ReservaItem["type"]; // "tradicional" | "simples" | "vegana"

/** Shape mínimo que a folha consome de cada reserva. Reserva satisfaz isto (P11). */
export interface FolhaReserva {
  id: string;
  name: string;
  contact: string;
  items: ReservaItem[];
  /** Anotação da reserva ("" = sem anotação); mostrada sob o nome (D8). */
  anotacao: string;
  /** Walk-in anônimo (lancamento-almoco D1): mostra ROTULO_ANONIMO e ordena no fim. */
  anonimo?: boolean;
  /** Desempate entre anônimos (createdAt crescente). */
  createdAt?: string;
}

/** Totais de marmita por tipo de prato (cabeçalho, CXA-008). */
export interface TotaisMarmita {
  tradicional: number;
  simples: number;
  vegana: number;
}

/** Uma linha da tabela da folha: nome + telefone + célula por tipo (CXA-009/010). */
export interface LinhaFolha {
  id: string;
  name: string;
  contact: string;
  anotacao: string;
  tradicional: string;
  simples: string;
  vegana: string;
}

/** Item é takeout sse categoria ∈ {pote, takeout-completo} (BR-ALM-RSV-005). */
export function isTakeoutItem(item: ReservaItem): boolean {
  return item.categoria === "pote" || item.categoria === "takeout-completo";
}

/** Reserva entra na folha sse tem ≥1 item takeout (CXA-007). */
export function hasTakeout(reserva: FolhaReserva): boolean {
  return reserva.items.some(isTakeoutItem);
}

/**
 * Total de marmita por tipo: Σ quantidade dos itens takeout daquele `type`
 * (pote E takeout-completo contam — CXA-008). Valores inteiros (infantil, único
 * peso fracionário, é dine-in e nunca takeout).
 */
export function totaisMarmita(reservas: FolhaReserva[]): TotaisMarmita {
  const totais: TotaisMarmita = { tradicional: 0, simples: 0, vegana: 0 };
  for (const reserva of reservas) {
    for (const item of reserva.items) {
      if (isTakeoutItem(item)) {
        totais[item.type] += item.quantidade;
      }
    }
  }
  return totais;
}

/**
 * Resumo de célula (reserva × tipo) segundo o vocabulário CXA-010. Por (type,
 * categoria) único (RSV-004) há no máximo um `takeout-completo` e um `pote`.
 * Ordem: takeout-completo antes de pote, unidos por " + ". Sem item takeout do
 * tipo → "". O takeout-completo mostra sempre `N completa`: a observação por
 * item saiu (reservas-anotacao-vagas, D5) e a anotação da reserva aparece à
 * parte, sob o nome.
 */
export function celulaTakeout(reserva: FolhaReserva, type: TipoPrato): string {
  const doTipo = reserva.items.filter(
    (item) => item.type === type && isTakeoutItem(item),
  );
  if (doTipo.length === 0) return "";

  const partes: string[] = [];

  const completo = doTipo.find((item) => item.categoria === "takeout-completo");
  if (completo) {
    partes.push(`${completo.quantidade} completa`);
  }

  const pote = doTipo.find((item) => item.categoria === "pote");
  if (pote) {
    partes.push(`${pote.quantidade} só pote`);
  }

  return partes.join(" + ");
}

/**
 * Reservas com takeout (CXA-007), ordenadas alfabeticamente por nome
 * (localeCompare pt-BR, CXA-009), mapeadas para linhas da tabela.
 */
export function linhasFolha(reservas: FolhaReserva[]): LinhaFolha[] {
  return reservas
    .filter(hasTakeout)
    .sort((a, b) => {
      // Anônimos no fim (D1), entre si por createdAt crescente.
      const aAnon = a.anonimo === true;
      const bAnon = b.anonimo === true;
      if (aAnon !== bAnon) return aAnon ? 1 : -1;
      if (aAnon) return (a.createdAt ?? "").localeCompare(b.createdAt ?? "");
      return a.name.localeCompare(b.name, "pt-BR");
    })
    .map((reserva) => ({
      id: reserva.id,
      name: reserva.anonimo === true ? ROTULO_ANONIMO : reserva.name,
      contact: reserva.contact,
      anotacao: reserva.anotacao,
      tradicional: celulaTakeout(reserva, "tradicional"),
      simples: celulaTakeout(reserva, "simples"),
      vegana: celulaTakeout(reserva, "vegana"),
    }));
}
