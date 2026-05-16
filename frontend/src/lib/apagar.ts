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
    switch (item.categoria) {
      case "adulto":
        total += item.quantidade * ev.precoAdulto;
        break;
      case "infantil":
        // precoInfantil é independente (não derivado de adulto — AD-028)
        total += item.quantidade * ev.precoInfantil;
        break;
      case "pote":
        total += item.quantidade * ev.precoPote;
        break;
      case "takeout-completo":
        total += item.quantidade * ev.precoTakeoutCompleto;
        break;
    }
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
