/**
 * buscaContato.ts — casamento por NOME ou por DÍGITOS do contato, para os
 * filtros client-side (Caixa, Recepção, lista de Membros) do
 * telefone-padrao-busca-final (D8).
 *
 * Puro e sem Svelte. Dobra acento e caixa localmente (e não importa de
 * `membros.ts`) para `membros.ts` poder importar este módulo sem ciclo.
 * `reservasBusca.ts` já é "digit-aware" e NÃO usa isto (não regride).
 */

// Separadores que uma pessoa digita num telefone: espaço, ( ) . + -
const SEPARADORES = /[\s().+-]/g;

function dobrar(s: string): string {
  return s
    .trim()
    .normalize("NFD")
    .replace(/\p{Diacritic}/gu, "")
    .toLowerCase();
}

/**
 * digitosDoTermo devolve os dígitos do termo quando ele, sem separadores, é
 * SÓ dígitos e não vazio; senão null (termo com letra nunca casa por dígitos —
 * "a1" não casa "1").
 */
export function digitosDoTermo(termo: string): string | null {
  const limpo = termo.replace(SEPARADORES, "");
  return /^\d+$/.test(limpo) ? limpo : null;
}

/**
 * casaDigitos diz se o termo (só dígitos, separadores ignorados) está contido
 * nos dígitos de ALGUM dos valores (separadores ignorados dos dois lados).
 * Valores vazios/undefined/null são ignorados. Termo não numérico → false.
 */
export function casaDigitos(
  termo: string,
  ...valores: (string | null | undefined)[]
): boolean {
  const d = digitosDoTermo(termo);
  if (d === null) return false;
  return valores.some((v) => !!v && v.replace(/\D/g, "").includes(d));
}

/**
 * casaNomeOuContato: o nome casa por TRECHO sem acento/caixa (`includes`, não
 * prefixo — como os filtros de hoje), OU o termo é numérico e casa os dígitos
 * de algum valor. Termo vazio → true (não filtra).
 */
export function casaNomeOuContato(
  nome: string,
  termo: string,
  ...valores: (string | null | undefined)[]
): boolean {
  const t = dobrar(termo);
  if (t === "") return true;
  if (dobrar(nome).includes(t)) return true;
  return casaDigitos(termo, ...valores);
}
