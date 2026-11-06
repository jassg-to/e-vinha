import type { Agendamento } from "$lib/types";

// Ocupação de (date, slot) para o aviso de BR-AF-AGD-003 (AD-072): o limite de
// 2 é recomendado, não imposto — a API aceita, a UI só avisa. Lógica PURA em
// $lib (não no componente) porque o coverage do Vitest é src/lib/** (mesmo
// idioma de $lib/checkin.ts). Sem import de store nem de componente.

// BR-AF-AGD-003 (AD-072): recomendado, não imposto. Fixo (Q3a).
export const LIMITE_RECOMENDADO_POR_SLOT = 2;

// Conta agendamentos não-cancelados no (date, slot), excluindo excludeId.
// slot "" (walk-in/emergencial) nunca conta → 0.
export function contarOcupacaoSlot(
  agendamentos: Pick<Agendamento, "id" | "date" | "slot" | "status">[],
  date: string,
  slot: string,
  excludeId: string | null,
): number {
  if (slot === "") return 0;
  return agendamentos.filter(
    (a) =>
      a.date === date &&
      a.slot === slot &&
      a.status !== "cancelado" &&
      a.id !== excludeId,
  ).length;
}

export interface EstadoSlot {
  date: string;
  slot: string;
  status: string;
}

// true quando a edição COLOCA o registro no (date, slot) resultante:
// resultante conta (slot !== "" && status !== "cancelado") E
// (date mudou || slot mudou || original.status === "cancelado").
export function edicaoEntraNoSlot(
  original: EstadoSlot,
  resultante: EstadoSlot,
): boolean {
  const conta = resultante.slot !== "" && resultante.status !== "cancelado";
  if (!conta) return false;
  return (
    resultante.date !== original.date ||
    resultante.slot !== original.slot ||
    original.status === "cancelado"
  );
}
