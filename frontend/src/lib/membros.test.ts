import { describe, it, expect } from "vitest";
import { foldNome, filterMembros, membroStatusBadge } from "./membros";
import type { Membro } from "$lib/types";

function membroFixture(overrides: Partial<Membro> = {}): Membro {
  return {
    id: "m1",
    pessoaId: "p1",
    name: "Maria Silva",
    nicknames: [],
    dataRegistro: "2026-01-01",
    renovacoes: [],
    emDia: true,
    autorizaImagem: false,
    createdAt: "2026-01-01T00:00:00Z",
    createdBy: "uid-1",
    updatedAt: "2026-01-01T00:00:00Z",
    ...overrides,
  };
}

describe("foldNome", () => {
  it.each([
    ["José", "jose"],
    ["João", "joao"],
    ["São Paulo", "sao paulo"],
    ["Antônio", "antonio"],
    ["Conceição", "conceicao"],
    ["Müller", "muller"],
    ["  Ana  ", "ana"],
    ["CAMILA", "camila"],
    ["André", "andre"],
  ])("foldNome(%s) === %s", (input, expected) => {
    expect(foldNome(input)).toBe(expected);
  });
});

describe("filterMembros", () => {
  const membros = [
    membroFixture({ id: "1", name: "José Antônio" }),
    membroFixture({ id: "2", name: "Joana" }),
    membroFixture({ id: "3", name: "Carlos" }),
  ];

  it("termo vazio devolve a lista completa", () => {
    expect(filterMembros(membros, "")).toEqual(membros);
    expect(filterMembros(membros, "   ")).toEqual(membros);
  });

  it("casa por substring sem acento", () => {
    const res = filterMembros(membros, "jose");
    expect(res.map((m) => m.id)).toEqual(["1"]);
  });

  it("casa por prefixo comum a mais de um nome", () => {
    const res = filterMembros(membros, "jo");
    expect(res.map((m) => m.id).sort()).toEqual(["1", "2"]);
  });

  it("é case-insensitive", () => {
    const res = filterMembros(membros, "CARLOS");
    expect(res.map((m) => m.id)).toEqual(["3"]);
  });

  it("sem match devolve lista vazia", () => {
    expect(filterMembros(membros, "inexistente")).toEqual([]);
  });
});

describe("filterMembros — dígitos do telefone (telefone-padrao-busca-final)", () => {
  const membros = [
    membroFixture({
      id: "1",
      name: "Ana",
      contact: "+14165551234",
      telefone: "+15145550042", // só o secretário recebe este campo
    }),
    membroFixture({ id: "2", name: "Beto", contact: "+14165559876" }), // sem telefone (voluntário)
    membroFixture({ id: "3", name: "Cris" }), // sem contact nem telefone
  ];

  it("casa os dígitos do contato da Pessoa, qualquer que seja a formatação", () => {
    expect(filterMembros(membros, "1234").map((m) => m.id)).toEqual(["1"]);
    expect(filterMembros(membros, "555-9876").map((m) => m.id)).toEqual(["2"]);
    expect(filterMembros(membros, "(416) 555").map((m) => m.id)).toEqual([
      "1",
      "2",
    ]);
  });

  it("casa os dígitos do telefone de filiação quando o campo existe (secretário)", () => {
    expect(filterMembros(membros, "0042").map((m) => m.id)).toEqual(["1"]);
  });

  it("sem o campo telefone (voluntário) não casa por ele", () => {
    const voluntario = membros.map((m) => ({ ...m, telefone: undefined }));
    expect(filterMembros(voluntario, "0042")).toEqual([]);
    // mas o contato da Pessoa continua casando
    expect(filterMembros(voluntario, "1234").map((m) => m.id)).toEqual(["1"]);
  });

  it("termo com letra não casa por dígitos", () => {
    expect(filterMembros(membros, "a1234")).toEqual([]);
  });

  it("nome continua casando junto com os dígitos", () => {
    expect(filterMembros(membros, "beto").map((m) => m.id)).toEqual(["2"]);
  });
});

describe("membroStatusBadge", () => {
  it("emDia=true → sucesso / Em dia", () => {
    expect(membroStatusBadge(true)).toEqual({
      status: "sucesso",
      label: "Em dia",
    });
  });

  it("emDia=false → alerta / Pendente", () => {
    expect(membroStatusBadge(false)).toEqual({
      status: "alerta",
      label: "Pendente",
    });
  });
});
