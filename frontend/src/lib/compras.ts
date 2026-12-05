/**
 * compras.ts — helpers puros das compras de emergência do Caixa (lancamento-almoco D5).
 */

import type { Compra } from "$lib/types";
import { parseCADToCents } from "$lib/format";

/** somaCompras soma o valor (centavos) das compras. */
export function somaCompras(
  compras: ReadonlyArray<Pick<Compra, "valor">>,
): number {
  return compras.reduce((acc, c) => acc + c.valor, 0);
}

export const MAX_DESCRICAO_COMPRA = 200;

/**
 * validarCompraDraft espelha as regras do servidor (validateCompraPayload): descrição com
 * trim de 1 a 200 caracteres, valor > 0. Devolve a mensagem pt-BR ou null quando válido.
 * `valorTexto` é o texto do campo em dólares ("12.00"), lido por parseCADToCents.
 */
export function validarCompraDraft(
  descricao: string,
  valorTexto: string,
): string | null {
  const desc = descricao.trim();
  if (desc === "") return "Informe o que foi comprado.";
  if ([...desc].length > MAX_DESCRICAO_COMPRA)
    return "A descrição da compra pode ter no máximo 200 caracteres.";
  const cents = parseCADToCents(valorTexto);
  if (Number.isNaN(cents) || cents <= 0)
    return "O valor da compra deve ser maior que zero.";
  return null;
}
