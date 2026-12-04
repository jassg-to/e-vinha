import type { Reserva } from "$lib/types";
import { formatCAD, classificarAPagar } from "$lib/format";
import { ROTULO_ANONIMO } from "$lib/identidadeReservas";

export interface ReservaCardData {
  nome: string;
  totalItens: number;
  totalCents: number;
  aPagarCents: number;
  pago: boolean;
  parcial: boolean;
  checkedIn: boolean;
  labelResumo: string;
}

export function deriveReservaCardData(r: Reserva): ReservaCardData {
  const totalPago = r.payments.reduce((s, p) => s + p.amount, 0);
  const aPagarCents = r.aPagar;
  // total = o que já foi pago + o que ainda é devido
  const totalCents = totalPago + aPagarCents;
  const estado = classificarAPagar(aPagarCents);
  const pago = estado !== "devendo";
  const parcial = estado === "devendo" && totalPago > 0;

  const totalItens =
    r.items.reduce((s, i) => s + i.quantidade, 0) +
    r.productItems.reduce((s, i) => s + i.quantity, 0);

  const labelResumo = totalItens === 1 ? "1 item" : `${totalItens} itens`;

  return {
    // Walk-in anônimo (lancamento-almoco D1): name vem vazio do servidor; o rótulo é da tela.
    nome: r.anonimo ? ROTULO_ANONIMO : r.name,
    totalItens,
    totalCents,
    aPagarCents,
    pago,
    parcial,
    checkedIn: !!r.checkedInAt,
    labelResumo,
  };
}

export function formatTotalLabel(data: ReservaCardData): string {
  return formatCAD(data.totalCents);
}
