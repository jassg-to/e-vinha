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

// waMeUrl monta o link WhatsApp por NÚMERO (https://wa.me/<dígitos>) a partir
// de um contato em E.164 (+dígitos); wa.me exige só os dígitos, sem o "+".
// Contato vazio ou com menos de 8 dígitos (mínimo E.164) → null (sem link).
export function waMeUrl(contact: string): string | null {
  const digits = contact.replace(/\D/g, "");
  if (digits.length < 8) return null;
  return `https://wa.me/${digits}`;
}

// waMeUsernameUrl monta o link WhatsApp por USERNAME — MESMO caminho do link
// por número, sem prefixo "/u/" nem host distinto (Analyst.md §Pesquisa
// externa, confiança alta). handle já deve vir normalizado (sem "@").
export function waMeUsernameUrl(handle: string): string {
  return `https://wa.me/${handle}`;
}

// --- Classificação do contato (Architect D2) ---
//
// Espelho em TypeScript de backend/internal/pessoas/contato.go — MESMA
// ordem de avaliação, MESMA forma de telefone, MESMA regra de caixa. As duas
// implementações compartilham o TIPO; a canonização de telefone (guessE164
// aqui, CanonPhone em Go) convergiu no quick fix pós-implementação de
// 2026-09-23 (decisão da Liz) — CanonPhone passou a inferir o país (+1/+55)
// para números sem "+", igual guessE164, documentado no Architect (D2
// §Contrato de classificação). A tabela de vetores de contato.test.ts é
// replicada VERBATIM em contato_test.go (Riscos §R1) — é a mitigação contra
// as duas implementações divergirem em silêncio.

export type TipoContato = "telefone" | "username" | "instagram" | "livre";

// usernameGrammar é a gramática SIMPLIFICADA decidida no gate (Analyst.md) —
// 3–30 caracteres, só minúsculas/dígitos/ponto/sublinhado. "Ao menos uma
// letra" é checado à parte (casaGramaticaUsername), espelhando o Go (que não
// tem lookahead nativo simples de manter em paridade byte-a-byte com a regex
// única do TS abaixo).
const USERNAME_GRAMMAR = /^[a-z0-9._]{3,30}$/;
const INSTAGRAM_HANDLE_GRAMMAR = /^[A-Za-z0-9._]{1,30}$/;
// telefoneShapeRe: sem nenhuma letra, só dígitos/+/()/espaço/./-.
const TELEFONE_SHAPE = /^[0-9+()\s.-]+$/;

function casaGramaticaUsername(s: string): boolean {
  return USERNAME_GRAMMAR.test(s) && /[a-z]/.test(s);
}

// classificarContato aplica a ordem de avaliação decidida no gate (D2/D5,
// harden R2): `ig:` → `@` → dígitos/`+` → gramática de username → texto
// livre. A ORDEM IMPORTA (testada em contato.test.ts): se a gramática fosse
// avaliada antes do `ig:`, "ig:maria" casaria a gramática de username e
// viraria link de WhatsApp para um username "ig:maria" inexistente.
export function classificarContato(raw: string): TipoContato {
  const trimmed = raw.trim();
  if (trimmed === "") return "livre";

  // 1. ig:<handle> — marcador explícito, case-insensitive.
  if (trimmed.slice(0, 3).toLowerCase() === "ig:") {
    const handle = trimmed.slice(3).trim().replace(/^@/, "");
    if (handle !== "" && INSTAGRAM_HANDLE_GRAMMAR.test(handle)) {
      return "instagram";
    }
    return "livre";
  }

  // 2. @<username> — handle baixado para MINÚSCULAS antes da gramática: o
  // "@" já declara intenção, a caixa digitada é ruído.
  if (trimmed.startsWith("@")) {
    const handle = trimmed.slice(1).toLowerCase();
    if (handle !== "" && casaGramaticaUsername(handle)) {
      return "username";
    }
    return "livre";
  }

  // 3. Telefone por FORMA — sem nenhuma letra, ao menos um dígito, só
  // dígitos/+/()/espaço/./-. Vem antes da gramática de username porque
  // username exige ao menos uma letra (os dois espaços de valor nunca
  // colidem).
  if (
    !/[a-zA-Z]/.test(trimmed) &&
    /[0-9]/.test(trimmed) &&
    TELEFONE_SHAPE.test(trimmed)
  ) {
    return "telefone";
  }

  // 4. Username PELADO — gramática aplicada SEM baixar caixa (mantém
  // "Maria"/"Recado" como texto livre — defesa contra anotação virar link
  // falso).
  if (casaGramaticaUsername(trimmed)) {
    return "username";
  }

  // 5. Texto livre.
  return "livre";
}

export type ContactLinkKind = "whatsapp" | "instagram";

export interface ContactLink {
  href: string;
  kind: ContactLinkKind;
  // display: o valor a exibir — para telefone é o E.164 inferido (com código de
  // país via guessE164); para username, o handle como digitado (sem "@"); para
  // Instagram, o "@handle". A heurística de país é UI-only (BR-AF-AGD-020): o
  // backend guarda a string crua.
  display: string;
  // warn: "+" explícito com código de país que não é +1 nem +55 (BR-AF-AGD-020).
  warn?: boolean;
}

// contactLink decide, a partir do valor livre de `contact` (BR-AF-AGD-020),
// se há link e qual o destino — dispatcha por classificarContato, MESMA
// ordem/regra do Go (D2):
//   ig:<handle>              → Instagram (instagram.com/<handle>)
//   @<username> ou username  → WhatsApp por username (wa.me/<handle>)
//     pelado (gramática)
//   dígitos ou "+"           → WhatsApp por número via guessE164/waMeUrl;
//                              warn se o código de país não for +1 nem +55
//   qualquer outra coisa     → texto livre, sem link (null)
// `ContactLinkKind` NÃO ganha variante nova (D5): WhatsApp por número e por
// username têm o mesmo destino visual (ícone `chat`, título "Abrir no
// WhatsApp") — só o `href` muda. Ícone do link é sempre genérico (chat/forum)
// — WhatsApp/Instagram não são glifos do Material Symbols.
export function contactLink(raw: string): ContactLink | null {
  const trimmed = raw.trim();
  const tipo = classificarContato(trimmed);

  switch (tipo) {
    case "instagram": {
      // ig: já validado por classificarContato — reextrai o handle igual.
      const handle = trimmed.slice(3).trim().replace(/^@/, "");
      return {
        href: `https://instagram.com/${handle}`,
        kind: "instagram",
        display: `@${handle}`,
      };
    }
    case "username": {
      const handle = trimmed.startsWith("@")
        ? trimmed.slice(1).toLowerCase()
        : trimmed;
      return {
        href: waMeUsernameUrl(handle),
        kind: "whatsapp",
        display: handle,
      };
    }
    case "telefone": {
      const e164 = guessE164(trimmed);
      const wa = waMeUrl(e164);
      if (!wa) return null;
      if (e164.startsWith("+1") || e164.startsWith("+55")) {
        return { href: wa, kind: "whatsapp", display: e164 };
      }
      return { href: wa, kind: "whatsapp", display: e164, warn: true };
    }
    case "livre":
    default:
      return null;
  }
}
