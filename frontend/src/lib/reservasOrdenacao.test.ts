import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import type { Reserva } from "$lib/types";
import { PLACEHOLDER_IDENTIDADE_AUSENTE } from "$lib/identidadeReservas";

vi.mock("$app/environment", () => ({ browser: true }));

import {
  ordenarReservas,
  lerOrdemSalva,
  salvarOrdem,
  ORDEM_PADRAO,
} from "./reservasOrdenacao";

function r(id: string, name: string, updatedAt: string): Reserva {
  return { id, name, updatedAt } as Reserva;
}

const ids = (l: Reserva[]) => l.map((x) => x.id);

describe("ordenarReservas — atualizacao", () => {
  it("ordena por updatedAt decrescente", () => {
    const l = [
      r("a", "A", "2026-11-01T10:00:00Z"),
      r("b", "B", "2026-11-03T10:00:00Z"),
      r("c", "C", "2026-11-02T10:00:00Z"),
    ];
    expect(ids(ordenarReservas(l, "atualizacao"))).toEqual(["b", "c", "a"]);
  });

  it("mesmo updatedAt desempata por nome A–Z", () => {
    const t = "2026-11-01T10:00:00Z";
    const l = [r("1", "Bruno", t), r("2", "Ana", t)];
    expect(ids(ordenarReservas(l, "atualizacao"))).toEqual(["2", "1"]);
  });

  it("compara o instante, não a string (fração de tamanhos diferentes)", () => {
    const l = [
      r("curto", "X", "2026-11-01T10:00:05.1Z"),
      r("longo", "X", "2026-11-01T10:00:05.12Z"),
    ];
    expect(ids(ordenarReservas(l, "atualizacao"))).toEqual(["longo", "curto"]);
  });

  it("parseia fração de 6 e 9 casas", () => {
    const l = [
      r("a", "X", "2026-11-01T10:00:05.123456Z"),
      r("b", "X", "2026-11-01T10:00:05.123456789Z"),
      r("c", "X", "2026-11-01T10:00:06Z"),
    ];
    expect(ids(ordenarReservas(l, "atualizacao"))[0]).toBe("c");
    expect(Number.isNaN(Date.parse(l[0].updatedAt))).toBe(false);
    expect(Number.isNaN(Date.parse(l[1].updatedAt))).toBe(false);
  });

  it("zero do Go e inválido vão para o fim", () => {
    const l = [
      r("zero", "A", "0001-01-01T00:00:00Z"),
      r("lixo", "B", "nao-e-data"),
      r("ok", "Z", "2026-11-01T10:00:00Z"),
    ];
    expect(ids(ordenarReservas(l, "atualizacao"))).toEqual([
      "ok",
      "zero",
      "lixo",
    ]);
  });

  it("não muta a entrada", () => {
    const l = [
      r("a", "A", "2026-11-01T10:00:00Z"),
      r("b", "B", "2026-11-03T10:00:00Z"),
    ];
    const copia = [...l];
    const out = ordenarReservas(l, "atualizacao");
    expect(l).toEqual(copia);
    expect(out).not.toBe(l);
  });
});

describe("ordenarReservas — nome", () => {
  it("junta caixa e acento", () => {
    const l = [
      r("1", "Bruno", "2026-11-01T10:00:00Z"),
      r("2", "Álvaro", "2026-11-01T10:00:00Z"),
      r("3", "alvaro", "2026-11-02T10:00:00Z"),
    ];
    const out = ids(ordenarReservas(l, "nome"));
    expect(out[2]).toBe("1");
    expect(out.slice(0, 2).sort()).toEqual(["2", "3"]);
  });

  it("placeholder vem antes de nomes com letra", () => {
    const l = [
      r("1", "Ana", "2026-11-01T10:00:00Z"),
      r("2", PLACEHOLDER_IDENTIDADE_AUSENTE, "2026-11-01T10:00:00Z"),
    ];
    expect(ids(ordenarReservas(l, "nome"))).toEqual(["2", "1"]);
  });

  it("mesmo nome → updatedAt decrescente → id", () => {
    const l = [
      r("b", "Ana", "2026-11-01T10:00:00Z"),
      r("a", "Ana", "2026-11-01T10:00:00Z"),
      r("c", "Ana", "2026-11-02T10:00:00Z"),
    ];
    expect(ids(ordenarReservas(l, "nome"))).toEqual(["c", "a", "b"]);
  });
});

describe("persistência da ordem", () => {
  beforeEach(() => localStorage.clear());
  afterEach(() => vi.restoreAllMocks());

  it("sem chave → padrão", () => {
    expect(lerOrdemSalva()).toBe(ORDEM_PADRAO);
    expect(ORDEM_PADRAO).toBe("atualizacao");
  });

  it('com "nome" → nome', () => {
    localStorage.setItem("evinha:almoco:reservas:ordem", "nome");
    expect(lerOrdemSalva()).toBe("nome");
  });

  it("com lixo → padrão", () => {
    localStorage.setItem("evinha:almoco:reservas:ordem", "xyz");
    expect(lerOrdemSalva()).toBe("atualizacao");
  });

  it("getItem lançando → padrão", () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("negado");
    });
    expect(lerOrdemSalva()).toBe("atualizacao");
  });

  it("salvarOrdem grava e não propaga erro de setItem", () => {
    salvarOrdem("nome");
    expect(localStorage.getItem("evinha:almoco:reservas:ordem")).toBe("nome");
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("cheio");
    });
    expect(() => salvarOrdem("atualizacao")).not.toThrow();
  });
});

describe("ordenarReservas — anônimas (lancamento-almoco D1, Critic R1-W3)", () => {
  const anon = (id: string, createdAt: string, updatedAt: string) =>
    ({ id, name: "", anonimo: true, createdAt, updatedAt }) as Reserva;
  const nomeada = (id: string, name: string, updatedAt: string) =>
    ({
      id,
      name,
      anonimo: false,
      createdAt: "2026-01-01T00:00:00Z",
      updatedAt,
    }) as Reserva;
  const lista = [
    anon("a2", "2026-06-01T11:00:00Z", "2026-06-01T11:00:00Z"),
    nomeada("z", "Zélia", "2026-06-01T09:00:00Z"),
    anon("a1", "2026-06-01T10:00:00Z", "2026-06-01T12:00:00Z"),
    nomeada("o", PLACEHOLDER_IDENTIDADE_AUSENTE, "2026-06-01T08:00:00Z"),
    nomeada("b", "Bia", "2026-06-01T07:00:00Z"),
  ];
  it("por nome: órfã, nomeadas, anônimas por createdAt", () => {
    expect(ids(ordenarReservas(lista, "nome"))).toEqual([
      "o",
      "b",
      "z",
      "a1",
      "a2",
    ]);
  });
  it("por atualização: desempate de mesma data também põe anônimas no fim", () => {
    const iguais = [
      anon("a1", "2026-06-01T10:00:00Z", "2026-06-01T12:00:00Z"),
      nomeada("n", "Ana", "2026-06-01T12:00:00Z"),
    ];
    expect(ids(ordenarReservas(iguais, "atualizacao"))).toEqual(["n", "a1"]);
  });
});
