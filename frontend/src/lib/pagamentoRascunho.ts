/**
 * pagamentoRascunho.ts — rascunho de pagamento que mora no CHAMADOR (lancamento-almoco D3,
 * Critic R1-B1). O PaymentForm embutido edita este objeto por bind; recolher a expansão do
 * Caixa desmonta o componente mas o rascunho (no pai) sobrevive, como os demais `wi*`.
 */

import { parseCADToCents } from "$lib/format";
import type { Payment } from "$lib/types";

/** Textos crus dos três campos (dólares, "12.50"). */
export interface RascunhoPagamento {
  dinheiro: string;
  square: string;
  etransfer: string;
}

export const RASCUNHO_PAGAMENTO_VAZIO: Readonly<RascunhoPagamento> = {
  dinheiro: "",
  square: "",
  etransfer: "",
};

const METODOS = ["dinheiro", "square", "etransfer"] as const;

/** pagamentosDoRascunho: só valores > 0, na ordem dinheiro, square, etransfer. */
export function pagamentosDoRascunho(r: RascunhoPagamento): Payment[] {
  const out: Payment[] = [];
  for (const method of METODOS) {
    const amount = parseCADToCents(r[method]);
    if (amount > 0) out.push({ method, amount });
  }
  return out;
}

/**
 * rascunhoPagamentoValido: campo vazio é válido; texto que não vira número, ou que vira
 * ≤ 0, é inválido (o servidor recusaria com 400).
 */
export function rascunhoPagamentoValido(r: RascunhoPagamento): boolean {
  for (const method of METODOS) {
    if (r[method].trim() === "") continue;
    const amount = parseCADToCents(r[method]);
    if (Number.isNaN(amount) || amount <= 0) return false;
  }
  return true;
}

/** rascunhoPagamentoSujo: algum campo tem texto (entra nas guardas de "sujo" do Caixa). */
export function rascunhoPagamentoSujo(r: RascunhoPagamento): boolean {
  return METODOS.some((m) => r[m].trim() !== "");
}
