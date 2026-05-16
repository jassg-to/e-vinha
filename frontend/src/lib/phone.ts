// Códigos de área canadenses cujo 3º dígito é 8 ou 9 (seriam mal-lidos como
// celular BR sem esta exceção). 709 (Terra Nova) acrescentado em 2026-06-05.
export const CA_EXCEPTIONS = new Set([
  "368",
  "568",
  "778",
  "428",
  "879",
  "249",
  "289",
  "519",
  "548",
  "418",
  "438",
  "468",
  "579",
  "819",
  "639",
  "709",
]);

// guessE164 é UI-only (AGD-020): palpite editável, nunca validado pelo backend.
// Vazio → "". Com + → respeita e só remove separadores.
// 11 dígitos → +55 (celular BR, não-ambíguo).
// 10 dígitos: area ∈ CA_EXCEPTIONS → +1; d3 ∈ {8,9} → +55; senão → +1 (CA/US).
// Outro tamanho → devolve como veio (usuário corrige no campo).
export function guessE164(raw: string): string {
  const trimmed = raw.trim();
  if (trimmed === "") return "";

  if (trimmed.startsWith("+")) {
    const digits = trimmed.slice(1).replace(/\D/g, "");
    return "+" + digits;
  }

  const digits = trimmed.replace(/\D/g, "");

  if (digits.length === 11) {
    return "+55" + digits;
  }

  if (digits.length === 10) {
    const area = digits.slice(0, 3);
    const d3 = digits[2];
    if (CA_EXCEPTIONS.has(area)) return "+1" + digits;
    if (d3 === "8" || d3 === "9") return "+55" + digits;
    return "+1" + digits;
  }

  return trimmed;
}

// waMeUrl monta o link WhatsApp (https://wa.me/<dígitos>) a partir de um contato.
// O contato é armazenado em E.164 (+dígitos); wa.me exige só os dígitos, sem o "+".
// Contato vazio ou com menos de 8 dígitos (mínimo E.164) → null (sem link).
export function waMeUrl(contact: string): string | null {
  const digits = contact.replace(/\D/g, "");
  if (digits.length < 8) return null;
  return `https://wa.me/${digits}`;
}
