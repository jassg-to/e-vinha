/**
 * split.ts — helpers puros para a tela de divisão de reserva.
 *
 * IMPORTANTE: `computeAPagar` duplica a lógica de `aPagar()` do backend Go.
 * O backend é a fonte canônica — em caso de divergência, o backend prevalece.
 * Ver reserva_service.go (almoco package) para a implementação autoritativa.
 * Esta duplicação é justificada pela exigência de "A pagar em tempo real" (RSV-021).
 *
 * Precificação por categoria (R1-N1 / AD-028): cada categoria lê seu campo
 * independente no Evento — adulto→precoAdulto, infantil→precoInfantil,
 * pote→precoPote, takeout-completo→precoTakeoutCompleto.
 * O peso 0.5 do infantil é de CAPACIDADE apenas — nunca entra no cálculo de dinheiro.
 *
 * Todos os valores monetários em centavos inteiros (sem float).
 */

import type { Evento, Reserva } from "$lib/types";

/** Lado de uma divisão durante a alocação. */
export interface SplitSideState {
  name: string;
  contact: string;
  /** Itens de prato com quantidade alocada a este lado. */
  items: Array<{
    type: string;
    categoria: string;
    quantidade: number;
  }>;
  /** Produtos com quantity alocada a este lado (inclui price do snapshot). */
  productItems: Array<{
    produtoId: string;
    name: string;
    price: number; // centavos CAD, snapshot
    quantity: number;
  }>;
  extraCharge: number; // centavos CAD
  /** Pagamentos alocados a este lado (por método). */
  payments: Array<{ method: string; amount: number }>;
}

/**
 * computeAPagar calcula o valor a pagar de um lado da divisão em tempo real.
 * Espelha `aPagar()` do Go: Σ quantidade×preço(categoria) + Σ price×qty + extraCharge − Σ payments.amount
 *
 * Precificação por categoria (AD-028): independente por campo do evento.
 * Resultado em centavos inteiros.
 */
export function computeAPagar(side: SplitSideState, evento: Evento): number {
  let total = 0;
  for (const item of side.items) {
    switch (item.categoria) {
      case "adulto":
        total += item.quantidade * evento.precoAdulto;
        break;
      case "infantil":
        // precoInfantil é independente (não derivado de adulto — AD-028)
        total += item.quantidade * evento.precoInfantil;
        break;
      case "pote":
        total += item.quantidade * evento.precoPote;
        break;
      case "takeout-completo":
        total += item.quantidade * evento.precoTakeoutCompleto;
        break;
    }
  }
  for (const pi of side.productItems) {
    total += pi.price * pi.quantity;
  }
  total += side.extraCharge;
  for (const p of side.payments) {
    total -= p.amount;
  }
  return total;
}

/**
 * aggregatePaymentsByMethod agrega um array de pagamentos por método,
 * somando os amounts. Retorna um Record<método, totalCentavos>.
 */
export function aggregatePaymentsByMethod(
  payments: Array<{ method: string; amount: number }>,
): Record<string, number> {
  const agg: Record<string, number> = {};
  for (const p of payments) {
    agg[p.method] = (agg[p.method] ?? 0) + p.amount;
  }
  return agg;
}

/**
 * suggestPaymentSplit distribui os pagamentos da reserva original entre os dois lados
 * pela regra "encaixa tudo se couber" (BR-RSV-021).
 *
 * `target` = aPagar bruto da reserva nova (direita), SEM subtrair pagamentos.
 * Retorna um Record<método, amountParaNova> — quanto de cada método vai para a nova.
 * A original recebe o complemento (Σorig[método] − amountParaNova[método]).
 * Conservação por método é mantida por construção.
 *
 * Ordem estável: dinheiro → square → etransfer → outros.
 *
 * Edge cases:
 * - target ≤ 0 → todos os pagamentos ficam na original (nova recebe 0).
 * - amount ≤ target → método vai inteiro para a nova; target -= amount.
 * - amount > target → target vai para a nova, resto fica na original; target = 0.
 */
export function suggestPaymentSplit(
  origPayments: Array<{ method: string; amount: number }>,
  target: number,
): Record<string, number> {
  const origAgg = aggregatePaymentsByMethod(origPayments);
  const novaSplit: Record<string, number> = {};

  // Ordem estável: métodos padrão primeiro, depois outros em inserção
  const stableOrder = ["dinheiro", "square", "etransfer"];
  const allMethods = [
    ...stableOrder.filter((m) => m in origAgg),
    ...Object.keys(origAgg).filter((m) => !stableOrder.includes(m)),
  ];

  let remaining = target;
  for (const method of allMethods) {
    const amount = origAgg[method] ?? 0;
    if (remaining <= 0) {
      novaSplit[method] = 0;
    } else if (amount <= remaining) {
      novaSplit[method] = amount;
      remaining -= amount;
    } else {
      novaSplit[method] = remaining;
      remaining = 0;
    }
  }
  return novaSplit;
}

/**
 * isDivisible verifica se uma reserva tem substância suficiente para dois lados efetivos.
 *
 * Regra (R4, Architect.md):
 *   units = Σ items.quantidade + Σ productItems.quantity
 *   divisível = units ≥ 2
 *            || (units == 1 && extraCharge > 0)
 *            || (units == 0 && extraCharge ≥ 2)
 *
 * Pagamentos não entram no critério de divisibilidade.
 */
export function isDivisible(reserva: Reserva): boolean {
  let units = 0;
  for (const item of reserva.items) {
    units += item.quantidade;
  }
  for (const pi of reserva.productItems) {
    units += pi.quantity;
  }
  const extra = reserva.extraCharge;

  if (units >= 2) return true;
  if (units === 1 && extra > 0) return true;
  if (units === 0 && extra >= 2) return true;
  return false;
}

/** Qual das duas reservas (a original, que mantém o ID, ou a nova) uma coluna mostra. */
export type LadoDivisao = "original" | "nova";

/** Rótulos e ordem das colunas da divisão (lancamento-almoco D8). */
export interface RotulosDivisao {
  /** Ordem visual das colunas, da esquerda para a direita. */
  ordem: [LadoDivisao, LadoDivisao];
  /** Título de cada coluna. */
  titulo: Record<LadoDivisao, string>;
  /** Rótulo do campo de anotação de cada coluna. */
  anotacao: Record<LadoDivisao, string>;
  /** Sufixo dos aria-labels dos inputs que decidem quanto vai para a NOVA reserva. */
  ariaNova: string;
  /** Texto da seção Pagamentos: para onde vai o valor digitado. */
  textoPagamentos: string;
  /** Seta da linha de pagamento: o input da nova fica à direita ("→") ou à esquerda ("←"). */
  setaPagamento: "→" | "←";
  /** Aviso de lado sem valor efetivo, por coluna (nomeia a coluna). */
  avisoSemValor: Record<LadoDivisao, string>;
}

/**
 * rotulosDivisao decide ordem e textos da tela de divisão. Pelo Caixa (deCaixa) a coluna da
 * nova vem primeiro e se chama "Agora" (a reserva que a pessoa leva já) e a original vem
 * depois, "Depois"; fora do Caixa fica como antes ("Original" à esquerda, "Nova" à direita).
 * O payload da API não muda: só a apresentação.
 */
export function rotulosDivisao(deCaixa: boolean): RotulosDivisao {
  if (deCaixa) {
    return {
      ordem: ["nova", "original"],
      titulo: { nova: "Agora", original: "Depois" },
      anotacao: { nova: "Anotação (agora)", original: "Anotação (depois)" },
      ariaNova: "para a reserva de agora",
      textoPagamentos:
        "Quanto de cada método vai para a reserva de agora (à esquerda).",
      setaPagamento: "←",
      avisoSemValor: {
        nova: "⚠ Agora sem valor efetivo.",
        original: "⚠ Depois sem valor efetivo.",
      },
    };
  }
  return {
    ordem: ["original", "nova"],
    titulo: { original: "Original", nova: "Nova" },
    anotacao: { original: "Anotação (original)", nova: "Anotação (nova)" },
    ariaNova: "para a nova reserva",
    textoPagamentos:
      "Quanto de cada método vai para a nova reserva (à direita).",
    setaPagamento: "→",
    avisoSemValor: {
      original: "⚠ Lado esquerdo sem valor efetivo.",
      nova: "⚠ Lado direito sem valor efetivo.",
    },
  };
}
