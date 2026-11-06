/**
 * apagar.ts — helper puro de derivação de "A pagar" para a tabela do Caixa.
 *
 * IMPORTANTE: `computeAPagarReserva` duplica a lógica de `aPagar()` do backend Go.
 * O backend é a fonte canônica — em caso de divergência, o backend prevalece.
 * Ver reserva_service.go (almoco package) para a implementação autoritativa.
 * Esta duplicação é justificada pela exigência de "A pagar em tempo real" (RSV-009).
 *
 * Nome distinto de `split.ts: computeAPagar` (deliberado — W1 / AD-028 / CriticReview):
 * `split.ts` já exporta `computeAPagar(side: SplitSideState, evento)` com shape
 * incompatível (`SplitSideState` em alocação vs `Reserva` persistida). Um segundo
 * `computeAPagar` com mesma assinatura superficial seria armadilha de import silencioso.
 *
 * Precificação por categoria (AD-028): cada categoria lê seu campo independente no
 * Evento — adulto→precoAdulto, infantil→precoInfantil (independente, sem floor),
 * pote→precoPote, takeout-completo→precoTakeoutCompleto.
 *
 * Todos os valores monetários em centavos inteiros (sem float).
 * Resultado negativo = doação (excesso de pagamento, RSV-010).
 */

import type { Evento, Reserva } from "$lib/types";
import { precoCategoria } from "$lib/reservaItens";

/**
 * computeAPagarReserva calcula o valor líquido a pagar de uma reserva persistida.
 * Espelha `aPagar()` do Go: Σ quantidade×preço(categoria) + Σ price×qty + extraCharge − Σ payments.amount
 *
 * @param r - reserva (ou Pick com os campos relevantes)
 * @param ev - evento com preços
 * @returns centavos inteiros; negativo = doação (RSV-010)
 */
export function computeAPagarReserva(
  r: Pick<Reserva, "items" | "productItems" | "extraCharge" | "payments">,
  ev: Evento,
): number {
  let total = 0;

  for (const item of r.items) {
    // precoCategoria centraliza o mapa categoria→campo (AD-028)
    total += item.quantidade * precoCategoria(item.categoria, ev);
  }

  for (const pi of r.productItems) {
    total += pi.price * pi.quantity;
  }

  total += r.extraCharge;

  for (const p of r.payments) {
    total -= p.amount;
  }

  return total;
}
