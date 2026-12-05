/**
 * cozinhaPreparo.ts — helpers de agregação para o painel da Cozinha.
 * Funções puras (sem side-effects); testadas via Vitest.
 */

import { hasDineIn } from "$lib/caixaTable";
import type { Evento, Reserva } from "$lib/types";

export type TipoRefeicao = "tradicional" | "simples" | "vegana";

const MEAL_TYPES: readonly TipoRefeicao[] = [
  "tradicional",
  "simples",
  "vegana",
] as const;

// BR-ALM-EVT-009: infantil = 0.5 vaga; todos os outros = 1.0.
const PESO: Record<string, number> = {
  adulto: 1.0,
  infantil: 0.5,
  pote: 1.0,
  "takeout-completo": 1.0,
};

const DINE_IN = new Set(["adulto", "infantil"]);

export interface TotaisTipo {
  adulto: number;
  infantil: number;
  pote: number;
  "takeout-completo": number;
  total: number; // Σ quantidade × PESO (BR-ALM-EVT-009)
}

function emptyTotais(): TotaisTipo {
  return { adulto: 0, infantil: 0, pote: 0, "takeout-completo": 0, total: 0 };
}

type ItemsSource = Pick<Reserva, "items">;
type NaoChegouSource = Pick<Reserva, "items" | "checkedInAt">;

/**
 * totaisVespera agrega os itens de todas as reservas em uma matriz tipo × categoria.
 * Cada célula é a soma de `quantidade`; `total` é ponderado pelo PESO da categoria.
 * Usado na tela véspera da Cozinha para saber quantos pratos preparar.
 */
export function totaisVespera(
  reservas: ItemsSource[],
): Record<TipoRefeicao, TotaisTipo> {
  const result: Record<TipoRefeicao, TotaisTipo> = {
    tradicional: emptyTotais(),
    simples: emptyTotais(),
    vegana: emptyTotais(),
  };

  for (const r of reservas) {
    for (const item of r.items) {
      const tipo = item.type;
      if (!(tipo in result)) continue;
      const cat = item.categoria as keyof Omit<TotaisTipo, "total">;
      (result[tipo][cat] as number) += item.quantidade;
      result[tipo].total += item.quantidade * (PESO[item.categoria] ?? 1.0);
    }
  }

  return result;
}

/**
 * naoChegaramPorTipo conta quantos itens dine-in (adulto/infantil) ainda não chegaram,
 * agrupados por tipo de refeição. Considera apenas reservas com checkedInAt === null
 * que tenham ao menos um item dine-in (hasDineIn).
 * Usado na tela dia da Cozinha para acompanhar presença em tempo real.
 */
export function naoChegaramPorTipo(
  reservas: NaoChegouSource[],
): Record<TipoRefeicao, number> {
  const result: Record<TipoRefeicao, number> = {
    tradicional: 0,
    simples: 0,
    vegana: 0,
  };

  for (const r of reservas) {
    if (r.checkedInAt !== null) continue;
    if (!hasDineIn(r)) continue;
    for (const item of r.items) {
      if (!DINE_IN.has(item.categoria)) continue;
      const tipo = item.type;
      if (!(tipo in result)) continue;
      result[tipo] += item.quantidade;
    }
  }

  return result;
}

/**
 * naoChegaramPesoPorTipo é o irmão ponderado de naoChegaramPorTipo (D6): mesmo filtro
 * (checkedInAt null, hasDineIn, só itens dine-in) mas soma quantidade × PESO (infantil 0,5,
 * adulto 1), para bater com a comida na panela. O número "Não chegaram" exibido continua
 * sendo a contagem; só o subtotal "Falta servir" usa o peso.
 */
export function naoChegaramPesoPorTipo(
  reservas: NaoChegouSource[],
): Record<TipoRefeicao, number> {
  const result: Record<TipoRefeicao, number> = {
    tradicional: 0,
    simples: 0,
    vegana: 0,
  };
  for (const r of reservas) {
    if (r.checkedInAt !== null) continue;
    if (!hasDineIn(r)) continue;
    for (const item of r.items) {
      if (!DINE_IN.has(item.categoria)) continue;
      const tipo = item.type;
      if (!(tipo in result)) continue;
      result[tipo] += item.quantidade * (PESO[item.categoria] ?? 1.0);
    }
  }
  return result;
}

type PoolsEvento = Pick<
  Evento,
  | "tradicionalWalkinRemaining"
  | "simplesWalkinRemaining"
  | "veganWalkinRemaining"
>;

/**
 * faltaServirPorTipo (D6) = não chegaram (peso) + vaga de walk-in, por tipo. `null` em
 * véspera (vagas fechadas: mesmo critério do modoVespera da Cozinha,
 * tradicionalWalkinRemaining === null). Vaga negativa soma o valor real. Uma vaga isolada
 * `null` (PATCH parcial de pools) dá `null` só naquele tipo, exibido como "—".
 */
export function faltaServirPorTipo(
  naoChegaramPeso: Record<TipoRefeicao, number>,
  evento: PoolsEvento,
): Record<TipoRefeicao, number | null> | null {
  if (evento.tradicionalWalkinRemaining === null) return null;
  const soma = (peso: number, pool: number | null): number | null =>
    pool === null ? null : peso + pool;
  return {
    tradicional: soma(
      naoChegaramPeso.tradicional,
      evento.tradicionalWalkinRemaining,
    ),
    simples: soma(naoChegaramPeso.simples, evento.simplesWalkinRemaining),
    vegana: soma(naoChegaramPeso.vegana, evento.veganWalkinRemaining),
  };
}

export { MEAL_TYPES };
