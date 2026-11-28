/**
 * vagas.ts — estado e formatação dos chips "Carne N / M vagas" (D9).
 *
 * Funções puras, sem Svelte. O restante é o `meatRemaining`/`veganRemaining` do
 * evento (pode ser fracionário, pois infantil pesa 0.5, e negativo por
 * overbooking via force); a capacidade é `meatCapacity`/`veganCapacity`.
 */

export type EstadoVagas = "normal" | "acabando" | "esgotada";

/**
 * restante ≤ 0 → esgotada; restante ≤ 10% da capacidade → acabando (limite
 * inclusive); senão normal. Compara `restante * 10` com a capacidade em vez de
 * `0.1 * capacidade` para fugir de ponto flutuante: 9/90 → 90 ≤ 90 acabando;
 * 10/90 → 100 > 90 normal.
 */
export function estadoVagas(restante: number, capacidade: number): EstadoVagas {
  if (restante <= 0) return "esgotada";
  if (restante * 10 <= capacidade) return "acabando";
  return "normal";
}

/**
 * Inteiro → "90"; fracionário → "87.5" (ponto canadense, toFixed(1)). Negativo
 * mostra o valor real com o sinal de menos tipográfico (U+2212): "−3".
 */
export function formatRestante(v: number): string {
  const abs = Math.abs(v);
  const corpo = Number.isInteger(abs) ? String(abs) : abs.toFixed(1);
  return v < 0 ? `−${corpo}` : corpo;
}

/** "vaga" só para capacidade 1; senão "vagas". */
export function rotuloVagas(capacidade: number): "vaga" | "vagas" {
  return capacidade === 1 ? "vaga" : "vagas";
}
