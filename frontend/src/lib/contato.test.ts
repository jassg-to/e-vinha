import { describe, it, expect } from "vitest";
import {
  guessE164,
  canonPhone,
  normalizarContato,
  formatarTelefone,
  formatarContato,
  waMeUrl,
  waMeUsernameUrl,
  contactLink,
  classificarContato,
  type TipoContato,
} from "$lib/contato";

describe("guessE164", () => {
  it("vazio e espaços → vazio", () => {
    expect(guessE164("")).toBe("");
    expect(guessE164("   ")).toBe("");
  });

  it("já com + → respeita, remove separadores", () => {
    expect(guessE164("+1 416 555 1234")).toBe("+14165551234");
    expect(guessE164("+55-11-9-0000-0000")).toBe("+5511900000000");
    expect(guessE164("+14165551234")).toBe("+14165551234");
  });

  it("11 dígitos → +55 (celular BR), salvo 1 + 3º dígito ≠ 9 → +1", () => {
    expect(guessE164("11900000000")).toBe("+5511900000000");
    expect(guessE164("11 9 0000-0000")).toBe("+5511900000000");
    // 1 + 3º dígito ≠ 9 → US/CA com o 1 do país (telefone-padrao-busca-final)
    expect(guessE164("14165551234")).toBe("+14165551234");
    expect(guessE164("1 (416) 555-1234")).toBe("+14165551234");
    // não começa com 1 → +55; 1 + 3º dígito 9 → +55
    expect(guessE164("21987654321")).toBe("+5521987654321");
    expect(guessE164("11987654321")).toBe("+5511987654321");
  });

  it("10 dígitos, area ∈ CA_EXCEPTIONS → +1 (carve-out CA)", () => {
    expect(guessE164("3680001234")).toBe("+13680001234"); // 368, d3=8
    expect(guessE164("7091234567")).toBe("+17091234567"); // 709 Terra Nova, d3=9
    expect(guessE164("778 555 1234")).toBe("+17785551234"); // 778 BC, d3=8
    expect(guessE164("8791234567")).toBe("+18791234567"); // 879 AB, d3=9
  });

  it("10 dígitos, d3 ∈ {8,9} e area ∉ CA_EXCEPTIONS → +55 (BR)", () => {
    expect(guessE164("1190000000")).toBe("+551190000000"); // d3=9, BR
    expect(guessE164("11 9000 0000")).toBe("+551190000000");
    expect(guessE164("1180000000")).toBe("+551180000000"); // d3=8, BR
  });

  it("10 dígitos, d3 ∉ {8,9} e area ∉ CA_EXCEPTIONS → +1 (CA/US)", () => {
    expect(guessE164("4165551234")).toBe("+14165551234"); // 416 Toronto, d3=6
    expect(guessE164("416 555 1234")).toBe("+14165551234");
    expect(guessE164("5141234567")).toBe("+15141234567"); // 514 Montreal, d3=4
    expect(guessE164("2125550000")).toBe("+12125550000"); // 212 NYC, d3=2
  });

  it("outro tamanho → devolve como veio (usuário corrige)", () => {
    expect(guessE164("123")).toBe("123");
    expect(guessE164("123456789012345")).toBe("123456789012345");
  });
});

describe("waMeUrl", () => {
  it("E.164 → link wa.me só com dígitos (sem +)", () => {
    expect(waMeUrl("+14165551234")).toBe("https://wa.me/14165551234");
    expect(waMeUrl("+5511900000000")).toBe("https://wa.me/5511900000000");
  });

  it("ignora separadores no contato", () => {
    expect(waMeUrl("+1 416 555 1234")).toBe("https://wa.me/14165551234");
  });

  it("vazio ou poucos dígitos → null (sem link)", () => {
    expect(waMeUrl("")).toBeNull();
    expect(waMeUrl("   ")).toBeNull();
    expect(waMeUrl("12345")).toBeNull(); // < 8 dígitos, abaixo do mínimo E.164
  });
});

describe("waMeUsernameUrl", () => {
  it("monta o link no MESMO caminho do link por número, sem prefixo", () => {
    expect(waMeUsernameUrl("maria.silva")).toBe("https://wa.me/maria.silva");
  });
});

// --- Contrato de classificação (Architect D2) ---
//
// Tabela de vetores REPLICADA VERBATIM de backend/internal/pessoas/
// contato_test.go (Riscos §R1) — assere só a coluna TIPO, que é o que as
// duas implementações compartilham. Qualquer entrada nova precisa ser
// espelhada nos dois arquivos.
const vetoresContato: { nome: string; raw: string; tipo: TipoContato }[] = [
  // --- telefone (forma, não canonização) ---
  { nome: "10 dígitos sem +", raw: "4165551234", tipo: "telefone" },
  { nome: "11 dígitos sem +", raw: "14165551234", tipo: "telefone" },
  { nome: "E.164 completo", raw: "+14165551234", tipo: "telefone" },
  { nome: "+ fora de +1/+55", raw: "+447911123456", tipo: "telefone" },
  { nome: "parênteses/espaço/hífen", raw: "(416) 555-1234", tipo: "telefone" },

  // --- username, prefixo @ (caixa baixada antes da gramática) ---
  { nome: "@ + username minúsculo", raw: "@maria.silva", tipo: "username" },
  { nome: "@ + username com maiúscula", raw: "@Maria.Silva", tipo: "username" },
  { nome: "@ sozinho", raw: "@", tipo: "livre" },
  { nome: "@ + espaço interno", raw: "@Maria Silva", tipo: "livre" },

  // --- username pelado (gramática, SEM baixar caixa) ---
  { nome: "username pelado minúsculo", raw: "maria.silva", tipo: "username" },
  {
    nome: "username pelado com dígitos e letra",
    raw: "123abc",
    tipo: "username",
  },
  {
    nome: "pelado com maiúscula não casa (nome próprio)",
    raw: "Maria.Silva",
    tipo: "livre",
  },
  {
    nome: "pelado com maiúscula não casa (Recado)",
    raw: "Recado",
    tipo: "livre",
  },
  {
    nome: "pelado só dígitos não casa (é telefone)",
    raw: "123456",
    tipo: "telefone",
  },
  { nome: "curto demais (2 chars)", raw: "ab", tipo: "livre" },
  {
    nome: "exatamente 30 chars (fronteira válida)",
    raw: "abcdefghijklmnopqrstuvwxyz1234",
    tipo: "username",
  },
  {
    nome: "31 chars (fronteira inválida)",
    raw: "abcdefghijklmnopqrstuvwxyz12345",
    tipo: "livre",
  },
  {
    nome: "falso-positivo aceito: anotação minúscula sem espaço",
    raw: "recado",
    tipo: "username",
  },

  // --- Instagram, marcador explícito ig: ---
  { nome: "ig: minúsculo", raw: "ig:maria", tipo: "instagram" },
  {
    nome: "IG: maiúsculo (case-insensitive)",
    raw: "IG:maria",
    tipo: "instagram",
  },
  { nome: "Ig: misto", raw: "Ig:Maria.Silva", tipo: "instagram" },
  { nome: "ig: sozinho, sem handle", raw: "ig:", tipo: "livre" },
  { nome: "ig: com só espaços", raw: "ig:   ", tipo: "livre" },
  {
    nome: "ig: nunca capturado pela gramática de username (ordem)",
    raw: "ig:maria",
    tipo: "instagram",
  },

  // --- texto livre ---
  { nome: "vazio", raw: "", tipo: "livre" },
  { nome: "anotação com espaço", raw: "sem whats", tipo: "livre" },
  {
    nome: "anotação com espaço e maiúscula",
    raw: "casa da Maria",
    tipo: "livre",
  },
];

describe("classificarContato — tabela de vetores (espelha contato_test.go)", () => {
  for (const v of vetoresContato) {
    it(`${v.nome}: ${JSON.stringify(v.raw)} → ${v.tipo}`, () => {
      expect(classificarContato(v.raw)).toBe(v.tipo);
    });
  }
});

describe("classificarContato — ordem de avaliação (R2)", () => {
  it("ig:maria precisa vencer a gramática de username, não virar username", () => {
    expect(classificarContato("ig:maria")).toBe("instagram");
  });
  it("@ precisa ser avaliado antes da gramática pelada", () => {
    expect(classificarContato("@maria")).toBe("username");
  });
});

// contactLink: dispatcha por classificarContato (D2/D5). ContactLinkKind
// permanece "whatsapp" | "instagram" — WhatsApp por número e por username
// têm o MESMO destino visual, só o href muda.
describe("contactLink", () => {
  it("vazio ou só espaços → null", () => {
    expect(contactLink("")).toBeNull();
    expect(contactLink("   ")).toBeNull();
  });

  it("@handle → WhatsApp por username (D1: @ deixou de significar Instagram)", () => {
    expect(contactLink("@joaosilva")).toEqual({
      href: "https://wa.me/joaosilva",
      kind: "whatsapp",
      display: "joaosilva",
    });
  });

  it("@Handle com maiúscula → username normalizado para minúsculo no link", () => {
    expect(contactLink("@Maria.Silva")).toEqual({
      href: "https://wa.me/maria.silva",
      kind: "whatsapp",
      display: "maria.silva",
    });
  });

  it("username pelado (sem @) que casa a gramática → WhatsApp por username", () => {
    expect(contactLink("maria.silva")).toEqual({
      href: "https://wa.me/maria.silva",
      kind: "whatsapp",
      display: "maria.silva",
    });
  });

  it("ig:<handle> → link Instagram, case-insensitive no marcador", () => {
    expect(contactLink("ig:joaosilva")).toEqual({
      href: "https://instagram.com/joaosilva",
      kind: "instagram",
      display: "@joaosilva",
    });
    expect(contactLink("IG:joaosilva")).toEqual({
      href: "https://instagram.com/joaosilva",
      kind: "instagram",
      display: "@joaosilva",
    });
  });

  it("@ sozinho (handle vazio) → null", () => {
    expect(contactLink("@")).toBeNull();
    expect(contactLink("@   ")).toBeNull();
  });

  it("ig: sozinho (handle vazio) → null", () => {
    expect(contactLink("ig:")).toBeNull();
  });

  it("anotação com espaço/maiúscula (não casa gramática) → null, texto livre", () => {
    expect(contactLink("sem telefone")).toBeNull();
    expect(contactLink("Maria - vizinha")).toBeNull();
    expect(contactLink("casa da Maria")).toBeNull();
  });

  it("dígitos (10/11) → WhatsApp por número via guessE164, display com código de país", () => {
    expect(contactLink("4165551234")).toEqual({
      href: "https://wa.me/14165551234",
      kind: "whatsapp",
      display: "+1 (416) 555-1234",
    });
    expect(contactLink("11900000000")).toEqual({
      href: "https://wa.me/5511900000000",
      kind: "whatsapp",
      display: "+55 (11) 90000-0000",
    });
  });

  it("+1 ou +55 explícito → WhatsApp, sem warn", () => {
    expect(contactLink("+14165551234")).toEqual({
      href: "https://wa.me/14165551234",
      kind: "whatsapp",
      display: "+1 (416) 555-1234",
    });
    expect(contactLink("+5511900000000")).toEqual({
      href: "https://wa.me/5511900000000",
      kind: "whatsapp",
      display: "+55 (11) 90000-0000",
    });
  });

  it("+ com código de país fora de +1/+55 → WhatsApp com warn", () => {
    expect(contactLink("+351912345678")).toEqual({
      href: "https://wa.me/351912345678",
      kind: "whatsapp",
      display: "+351912345678",
      warn: true,
    });
  });

  it("dígitos abaixo do mínimo E.164 → null", () => {
    expect(contactLink("123")).toBeNull();
  });

  it("ig:maria não vira link de WhatsApp (ordem de avaliação, R2)", () => {
    const link = contactLink("ig:maria");
    expect(link?.kind).toBe("instagram");
  });
});

// --- telefone-padrao-busca-final: canonPhone / normalizarContato / formatação ---
//
// Tabelas REPLICADAS VERBATIM de TestCanonPhone_Canonizable /
// TestCanonPhone_NonCanonizable (backend/internal/pessoas/service_test.go) e de
// TestNormalizarContato (contato_test.go) — mitigação R6: as duas
// implementações não podem divergir em silêncio (inclui o caso corrigido dos
// 11 dígitos e CA_EXCEPTIONS).
describe("canonPhone — espelha CanonPhone (Go)", () => {
  const canonizaveis: [string, string][] = [
    ["+14165551234", "+14165551234"],
    ["+1 416 555 1234", "+14165551234"],
    ["+55 (11) 98765-4321", "+5511987654321"],
    ["  +14165551234  ", "+14165551234"],
    ["4165551234", "+14165551234"],
    ["(416) 555-1234", "+14165551234"],
    ["1198765432", "+551198765432"],
    ["4388765432", "+14388765432"],
    ["11987654321", "+5511987654321"],
    ["14165551234", "+14165551234"],
    ["1 (416) 555-1234", "+14165551234"],
    ["21987654321", "+5521987654321"],
    ["+1 (416) 555-1234", "+14165551234"],
  ];
  for (const [entrada, quer] of canonizaveis) {
    it(`${JSON.stringify(entrada)} → ${quer}`, () => {
      expect(canonPhone(entrada)).toBe(quer);
    });
  }

  const naoCanonizaveis = [
    "",
    "   ",
    "+0123456789",
    "+123",
    "abc",
    "555-1234",
    "+" + "9999999999999999",
  ];
  for (const entrada of naoCanonizaveis) {
    it(`${JSON.stringify(entrada)} → null`, () => {
      expect(canonPhone(entrada)).toBeNull();
    });
  }
});

describe("normalizarContato — espelha NormalizarContato (Go)", () => {
  const casos: [string, string, string][] = [
    ["telefone +1 formatado → E.164", "+1 (416) 555-1234", "+14165551234"],
    ["telefone +1 já E.164", "+14165551234", "+14165551234"],
    ["telefone sem + infere +1", "416 555 1234", "+14165551234"],
    ["11 dígitos começando com 1 → +1", "14165551234", "+14165551234"],
    ["celular BR 11 dígitos → +55", "11987654321", "+5511987654321"],
    ["+55 formatado → E.164", "+55 (11) 98765-4321", "+5511987654321"],
    ["telefone não canonizável: só trim", "  555-1234 ", "555-1234"],
    ["+ incompleto não canoniza: como veio", "+1 416 555", "+1 416 555"],
    ["username: só trim", "  @Maria.Silva ", "@Maria.Silva"],
    ["instagram: só trim", " ig:maria ", "ig:maria"],
    ["texto livre: só trim", " Recado ", "Recado"],
    ["vazio", "", ""],
    ["só espaços", "   ", ""],
  ];
  for (const [nome, entrada, quer] of casos) {
    it(`${nome}: ${JSON.stringify(entrada)} → ${JSON.stringify(quer)}`, () => {
      expect(normalizarContato(entrada)).toBe(quer);
    });
  }
});

describe("formatarTelefone", () => {
  it("+1 → +1 (AAA) PPP-NNNN", () => {
    expect(formatarTelefone("+14165557391")).toBe("+1 (416) 555-7391");
  });
  it("+55 celular (11 dígitos nacionais) → +55 (DD) 9NNNN-NNNN", () => {
    expect(formatarTelefone("+5511987654321")).toBe("+55 (11) 98765-4321");
  });
  it("+55 fixo (10 dígitos nacionais) → +55 (DD) NNNN-NNNN", () => {
    expect(formatarTelefone("+551134567890")).toBe("+55 (11) 3456-7890");
  });
  it("outro país → como veio", () => {
    expect(formatarTelefone("+447911123456")).toBe("+447911123456");
    expect(formatarTelefone("+351912345678")).toBe("+351912345678");
  });
  it("+1 com tamanho errado → como veio", () => {
    expect(formatarTelefone("+1416555")).toBe("+1416555");
  });
});

describe("formatarContato", () => {
  it("telefone canonizável (cru ou já E.164) → formatado", () => {
    expect(formatarContato("+14165557391")).toBe("+1 (416) 555-7391");
    expect(formatarContato("4165557391")).toBe("+1 (416) 555-7391");
    expect(formatarContato("(416) 555-7391")).toBe("+1 (416) 555-7391");
    expect(formatarContato("11987654321")).toBe("+55 (11) 98765-4321");
    expect(formatarContato("+5511987654321")).toBe("+55 (11) 98765-4321");
  });
  it("outro país canonizável → E.164 como está", () => {
    expect(formatarContato("+447911123456")).toBe("+447911123456");
  });
  it("telefone não canonizável → como está", () => {
    expect(formatarContato("555-1234")).toBe("555-1234");
    expect(formatarContato("+1 416 555")).toBe("+1 416 555");
  });
  it("username, Instagram e texto livre → intactos", () => {
    expect(formatarContato("@maria.silva")).toBe("@maria.silva");
    expect(formatarContato("ig:maria")).toBe("ig:maria");
    expect(formatarContato("Recado do vizinho")).toBe("Recado do vizinho");
  });
  it("vazio → vazio", () => {
    expect(formatarContato("")).toBe("");
  });
});
