/**
 * firestoreTime.ts — normalização de Timestamp do Firestore JS SDK para ISO string.
 *
 * O Admin SDK (backend Go) escreve time.Time como Timestamp nativo do Firestore.
 * O JS SDK devolve esses campos como instâncias `Timestamp` do firebase/firestore,
 * não como strings ISO — sem normalização, `new Date(timestampObject)` retorna
 * Invalid Date (firebase.md §7).
 *
 * Extraído de userDoc.ts como helper compartilhado quando reservas.ts se tornou
 * a terceira coleção a usar o padrão (N2/CriticReview, AD-030 / caixa-tabela).
 */

import { Timestamp } from "firebase/firestore";

/**
 * toIso normaliza um valor de campo de tempo Firestore para string ISO.
 * - Timestamp → toDate().toISOString()
 * - string    → passa direto (já normalizado)
 * - null/undefined/outro → ""
 *
 * Preserva null com `toIsoOrNull` para campos nullable (ex.: checkedInAt).
 */
export function toIso(value: unknown): string {
  if (value instanceof Timestamp) return value.toDate().toISOString();
  if (typeof value === "string") return value;
  return "";
}

/**
 * toIsoOrNull preserva null para campos que admitem ausência (ex.: checkedInAt).
 * Timestamp → ISO string; null/undefined → null; string → passa direto.
 */
export function toIsoOrNull(value: unknown): string | null {
  if (value === null || value === undefined) return null;
  return toIso(value);
}
