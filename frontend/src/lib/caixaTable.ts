/**
 * caixaTable.ts — helpers puros para a tabela do Caixa (CXA-005/CXA-006).
 *
 * Todos os helpers operam sobre `Linha` (= RawReserva & { aPagar: number }),
 * não `RawReserva` — `filterByStatus` (nao-pagos) e `sortRows` (coluna aPagar)
 * dependem do `aPagar` já derivado via `computeAPagarReserva` (W3 / CriticReview).
 * Estruturalmente idêntica a `Reserva` (que já inclui aPagar: number).
 *
 * RawReserva = Omit<Reserva, "aPagar" | "name" | "contact"> — definido em
 * realtime/reservas.ts (P11: name/contact saíram do documento Firestore).
 * Linha, porém, continua = Reserva (estruturalmente): quem monta `linhas` no
 * Caixa passa por aplicarIdentidade ($lib/identidadeReservas.ts) ANTES de
 * acrescentar aPagar — então por aqui (caixaTable.ts) toda `Linha` já chega
 * com name/contact resolvidos. Este arquivo não muda uma linha de código por
 * causa disso — só esta nota, que estava desatualizada (R1-W7).
 */

import type { Reserva } from "$lib/types";
import { casaNomeOuContato } from "$lib/buscaContato";
import { formatCAD } from "$lib/format";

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
 *
 * Predicado da COZINHA — único consumidor é `naoChegaramPorTipo`
 * (`cozinhaPreparo.ts`), que mede demanda de panela (BR-ALM-RSV-016 revisada:
 * reservas 100% take-out continuam contribuindo 0 para o contador "não
 * chegaram" da cozinha). NÃO usar como gate de check-in no caixa — essa
 * ligação existiu e foi revertida em 2026-09-04 (erro de planejamento
 * corrigido a pedido da dona do domínio; `caixa-checkin-takeout`, AD-050):
 * o caixa passou a exibir controle de check-in em toda reserva, take-out
 * inclusive. Não re-ligar este predicado a `filterByStatus`.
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
 * - "nao-chegaram"→ checkedInAt == null (toda reserva sem check-in, dine-in
 *                   ou take-out — inclui só-takeout desde 2026-09-04,
 *                   `caixa-checkin-takeout`/AD-050; antes excluía por
 *                   RSV-016/CXA-004, revertido)
 */
export function filterByStatus(rows: Linha[], status: StatusFiltro): Linha[] {
  switch (status) {
    case "todos":
      return rows;
    case "nao-pagos":
      return rows.filter((r) => r.aPagar > 0);
    case "nao-chegaram":
      return rows.filter((r) => r.checkedInAt === null);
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
 * filterBySearch filtra linhas por termo de busca sobre name e contact.
 * Case e acento-insensível. Termo vazio → todas as linhas.
 *
 * telefone-padrao-busca-final: termo só de dígitos (separadores ignorados)
 * casa pelos DÍGITOS do contato, qualquer que seja a formatação gravada
 * ("555-1234" acha "+14165551234"). MANTÉM o casamento por substring do TEXTO
 * do contato que já existia (ex.: "@maria" acha o username — R1-N3), que
 * os dígitos sozinhos não cobrem.
 */
export function filterBySearch(rows: Linha[], termo: string): Linha[] {
  const t = normalize(termo.trim());
  if (!t) return rows;
  return rows.filter(
    (r) =>
      casaNomeOuContato(r.name, termo, r.contact) ||
      normalize(r.contact).includes(t),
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
      case "nome": {
        // Anônimos (lancamento-almoco D1, Critic R1-W3) depois dos nomeados, entre si por
        // createdAt crescente; `dir: "desc"` inverte tudo (sign abaixo). Sem isto, name ""
        // cai no topo pelo localeCompare e empurra as reservas nomeadas para baixo.
        const aAnon = a.anonimo === true;
        const bAnon = b.anonimo === true;
        if (aAnon !== bAnon) cmp = aAnon ? 1 : -1;
        else if (aAnon) cmp = a.createdAt.localeCompare(b.createdAt);
        else cmp = a.name.localeCompare(b.name, "pt-BR");
        break;
      }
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

/**
 * resumoItensCaixa lista tudo que a reserva leva, um item por string, na ordem: pratos
 * ("2× tradicional (adulto)"), produtos ("1× Pudim") e o acréscimo avulso ("Acréscimo
 * $5.00") quando extraCharge > 0 (D7). A célula renderiza cada item num span que quebra
 * linha, sem ellipsis.
 */
export function resumoItensCaixa(
  r: Pick<Reserva, "items" | "productItems" | "extraCharge">,
): string[] {
  const out: string[] = r.items.map(
    (i) => `${i.quantidade}× ${i.type} (${i.categoria})`,
  );
  for (const p of r.productItems) out.push(`${p.quantity}× ${p.name}`);
  if (r.extraCharge > 0) out.push(`Acréscimo ${formatCAD(r.extraCharge)}`);
  return out;
}

/** totalPago soma os payments da reserva (centavos). */
export function totalPago(r: Pick<Reserva, "payments">): number {
  return r.payments.reduce((acc, p) => acc + p.amount, 0);
}
