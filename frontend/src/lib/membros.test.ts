import { describe, it, expect } from "vitest";
import { foldNome, filterMembrosByNome, membroStatusBadge } from "./membros";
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

describe("filterMembrosByNome", () => {
  const membros = [
    membroFixture({ id: "1", name: "José Antônio" }),
    membroFixture({ id: "2", name: "Joana" }),
    membroFixture({ id: "3", name: "Carlos" }),
  ];

  it("termo vazio devolve a lista completa", () => {
    expect(filterMembrosByNome(membros, "")).toEqual(membros);
    expect(filterMembrosByNome(membros, "   ")).toEqual(membros);
  });

  it("casa por substring sem acento", () => {
    const res = filterMembrosByNome(membros, "jose");
    expect(res.map((m) => m.id)).toEqual(["1"]);
  });

  it("casa por prefixo comum a mais de um nome", () => {
    const res = filterMembrosByNome(membros, "jo");
    expect(res.map((m) => m.id).sort()).toEqual(["1", "2"]);
  });

  it("é case-insensitive", () => {
    const res = filterMembrosByNome(membros, "CARLOS");
    expect(res.map((m) => m.id)).toEqual(["3"]);
  });

  it("sem match devolve lista vazia", () => {
    expect(filterMembrosByNome(membros, "inexistente")).toEqual([]);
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
