/**
 * remocaoReserva.ts — avisos da confirmação de remover reserva (lancamento-almoco D4).
 * Função pura; usada pelo Caixa e pela tela de Reservas.
 */

import { formatCAD } from "$lib/format";
import type { Reserva } from "$lib/types";

/**
 * avisosRemocao lista o que a operadora precisa saber antes de remover: check-in feito
 * (a pessoa pode já estar no salão) e pagamentos que deixam de aparecer no Relatório
 * financeiro e na conta do fundo (Σ dinheiro). Sem nenhum dos dois → [].
 */
export function avisosRemocao(
  r: Pick<Reserva, "checkedInAt" | "payments">,
): string[] {
  const avisos: string[] = [];
  if (r.checkedInAt !== null) {
    avisos.push(
      "Esta reserva já tem check-in: a pessoa pode já estar no salão.",
    );
  }
  const total = r.payments.reduce((acc, p) => acc + p.amount, 0);
  if (total > 0) {
    avisos.push(
      `Pagamentos de ${formatCAD(total)} deixam de aparecer no Relatório financeiro e na conta do fundo de caixa (Σ dinheiro).`,
    );
  }
  return avisos;
}
