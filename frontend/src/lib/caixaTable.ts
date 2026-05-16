/**
 * caixaTable.ts — helpers puros para a tabela do Caixa (CXA-005/CXA-006).
 *
 * Todos os helpers operam sobre `Linha` (= RawReserva & { aPagar: number }),
 * não `RawReserva` — `filterByStatus` (nao-pagos) e `sortRows` (coluna aPagar)
 * dependem do `aPagar` já derivado via `computeAPagarReserva` (W3 / CriticReview).
 * Estruturalmente idêntica a `Reserva` (que já inclui aPagar: number).
 *
 * RawReserva = Omit<Reserva, "aPagar"> — definido em realtime/reservas.ts.
 * Linha = RawReserva & { aPagar: number } = Reserva (estruturalmente).
 */

import type { Reserva } from "$lib/types";

/**
 * Linha agrega RawReserva (doc cru sem aPagar persistido) com aPagar derivado.
 * Estruturalmente equivalente a Reserva; declarada explícita para deixar claro
 * que aPagar vem de computeAPagarReserva, não do doc Firestore (RSV-009).
 */
export type Linha = Reserva;

// ─── Status filter ────────────────────────────────────────────────────────────

export type StatusFiltro = "todos" | "nao-pagos" | "nao-chegaram";

/**
 * hasDineIn retorna true se a reserva tem ao menos um item dine-in
 * (categoria adulto ou infantil). Pote e takeout-completo são take-out.
 * Usado por filterByStatus "nao-chegaram" (RSV-016/CXA-004).
 */
export function hasDineIn(r: Pick<Reserva, "items">): boolean {
  return r.items.some(
    (item) => item.categoria === "adulto" || item.categoria === "infantil",
  );
}

/**
 * filterByStatus filtra linhas conforme o estado de pagamento/presença.
 * - "todos"       → todas as linhas
 * - "nao-pagos"   → aPagar > 0 (devendo; exclui quitado e doação)
 * - "nao-chegaram"→ checkedInAt == null E tem ao menos um item dine-in
 *                   (exclui reservas só-takeout — RSV-016/CXA-004)
 */
export function filterByStatus(rows: Linha[], status: StatusFiltro): Linha[] {
  switch (status) {
    case "todos":
      return rows;
    case "nao-pagos":
      return rows.filter((r) => r.aPagar > 0);
    case "nao-chegaram":
      return rows.filter((r) => r.checkedInAt === null && hasDineIn(r));
  }
}

// ─── Search filter ────────────────────────────────────────────────────────────

/**
 * normalize reduz uma string a lowercase sem diacríticos para comparação
 * acento/caixa-insensível.
 */
function normalize(s: string): string {
  return s
    .normalize("NFD")
    .replace(/\p{Diacritic}/gu, "")
    .toLowerCase();
}

/**
 * filterBySearch filtra linhas por termo de busca (substring) sobre name e contact.
 * Case e acento-insensível. Termo vazio → todas as linhas.
 */
export function filterBySearch(rows: Linha[], termo: string): Linha[] {
  const t = normalize(termo.trim());
  if (!t) return rows;
  return rows.filter(
    (r) => normalize(r.name).includes(t) || normalize(r.contact).includes(t),
  );
}

// ─── Sort ─────────────────────────────────────────────────────────────────────

export type Coluna = "nome" | "aPagar" | "chegou";

export interface Ordenacao {
  coluna: Coluna;
  dir: "asc" | "desc";
}

/**
 * sortRows ordena as linhas conforme a ordenação especificada.
 * null → ordem padrão (nome asc, locale pt-BR).
 * Estável: mantém a ordem relativa de linhas com mesmo valor.
 *
 * Colunas:
 * - "nome"   → localeCompare em pt-BR
 * - "aPagar" → numérico
 * - "chegou" → checkedInAt null/não-null (null = não chegou = maior em asc)
 */
export function sortRows(rows: Linha[], ord: Ordenacao | null): Linha[] {
  const sorted = [...rows]; // cópia para não mutar o original

  const effectiveOrd: Ordenacao = ord ?? { coluna: "nome", dir: "asc" };
  const { coluna, dir } = effectiveOrd;
  const sign = dir === "asc" ? 1 : -1;

  sorted.sort((a, b) => {
    let cmp = 0;
    switch (coluna) {
      case "nome":
        cmp = a.name.localeCompare(b.name, "pt-BR");
        break;
      case "aPagar":
        cmp = a.aPagar - b.aPagar;
        break;
      case "chegou": {
        // checkedInAt null = não chegou. Em asc: chegou (non-null) vem antes.
        const aChegou = a.checkedInAt !== null ? 0 : 1;
        const bChegou = b.checkedInAt !== null ? 0 : 1;
        cmp = aChegou - bChegou;
        break;
      }
    }
    return sign * cmp;
  });

  return sorted;
}

// ─── Misc helpers ─────────────────────────────────────────────────────────────

/**
 * paymentMethods retorna os métodos de pagamento distintos presentes nos
 * payments da reserva, em ordem de aparição.
 */
export function paymentMethods(r: Pick<Reserva, "payments">): string[] {
  const seen = new Set<string>();
  const result: string[] = [];
  for (const p of r.payments) {
    if (!seen.has(p.method)) {
      seen.add(p.method);
      result.push(p.method);
    }
  }
  return result;
}
