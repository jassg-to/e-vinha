/**
 * reservasBusca.ts — filtro da busca na lista de Reservas (D11, BR-ALM-RSV-03x).
 *
 * Puro e sem Svelte. Casa por nome e contato, sem acento nem caixa, com E entre
 * os termos (qualquer ordem). Termos sem letra casam também por dígitos do
 * contato ("555-0142" acha "(416) 555-0142"). Não reordena: preserva a ordem de
 * entrada e não muta o array.
 */

import { foldNome } from "$lib/membros";

const TEM_LETRA = /\p{L}/u;
const TEM_DIGITO = /\d/;

function digitos(s: string): string {
  return s.replace(/\D/g, "");
}

export function filtrarReservas<T extends { name: string; contact: string }>(
  reservas: readonly T[],
  termo: string,
): T[] {
  const termos = foldNome(termo).split(/\s+/).filter(Boolean);
  if (termos.length === 0) return [...reservas];

  return reservas.filter((r) => {
    const nome = foldNome(r.name);
    const contato = foldNome(r.contact);
    const contatoDigitos = digitos(r.contact);
    return termos.every((t) => {
      if (nome.includes(t) || contato.includes(t)) return true;
      // Só termos sem letra e com dígito casam por dígitos: "a1" não casa por "1".
      if (!TEM_LETRA.test(t) && TEM_DIGITO.test(t)) {
        const d = digitos(t);
        return d !== "" && contatoDigitos.includes(d);
      }
      return false;
    });
  });
}
