import type { Membro } from "$lib/types";

/**
 * foldNome reduz um nome a lowercase sem diacríticos para comparação
 * acento/caixa-insensível — espelha membros.foldName (Go): trim + lowercase +
 * NFD + remoção de marcas diacríticas. Mesmo padrão de caixaTable.ts.
 *
 * NOTA (EvalReport Finding 7, decisão da dona 2026-07-23 — documentar e deixar):
 * o passo de remoção aqui usa `\p{Diacritic}`, enquanto o Go remove `\p{Mn}`
 * (Mark, nonspacing). Os dois conjuntos convergem para todo o script latino
 * (ç/ã/é/ü etc. decompõem em marca que é Mn E Diacritic), mas divergem no caso
 * Unicode geral (ex. modificadores espaçados são Diacritic mas não Mn; certas
 * marcas índicas são Mn mas não Diacritic). A convergência só é garantida para
 * nomes latinos pt-BR — o único input desta feature, já que a filtragem é
 * 100% client-side (Architect decisão 10, sem busca server-side). Se este fold
 * for reusado onde precise casar byte-a-byte com o Go (ex. busca server-side)
 * ou aceitar input não-latino, trocar por `\p{Mn}` para alinhar ao backend.
 */
export function foldNome(s: string): string {
  return s
    .trim()
    .normalize("NFD")
    .replace(/\p{Diacritic}/gu, "")
    .toLowerCase();
}

/**
 * filterMembrosByNome filtra a listagem por nome (substring, acento/caixa-
 * insensível). Termo vazio → lista completa. Client-side: a listagem é
 * pequena (dezenas/centenas), sem busca server-side (Architect decisão 10).
 */
export function filterMembrosByNome(
  membros: Membro[],
  termo: string,
): Membro[] {
  const t = foldNome(termo);
  if (!t) return membros;
  return membros.filter((m) => foldNome(m.name).includes(t));
}

export type MembroStatus = "sucesso" | "alerta";

/**
 * membroStatusBadge deriva label + prop `status` do StatusBadge a partir de
 * `emDia` (BR-MBR-002 — status é sempre derivado, nunca armazenado).
 * "Em dia" (sucesso) vs "Pendente" (alerta — precisa renovar, não é erro).
 */
export function membroStatusBadge(emDia: boolean): {
  status: MembroStatus;
  label: string;
} {
  return emDia
    ? { status: "sucesso", label: "Em dia" }
    : { status: "alerta", label: "Pendente" };
}
