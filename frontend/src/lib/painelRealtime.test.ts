import { describe, it, expect } from "vitest";
import { mesclarLista, aplicarLinha, novosIds } from "./painelRealtime";
import type { PessoaUsuario } from "$lib/types";

function pessoa(overrides: Partial<PessoaUsuario> = {}): PessoaUsuario {
  return {
    pessoaId: "p1",
    nome: "Alice",
    roles: {},
    logins: [],
    versao: 1,
    ...overrides,
  };
}

describe("mesclarLista", () => {
  it("a filiação e a ordem vêm da recebida — conta nova entra, pessoa que saiu sai", () => {
    const local = [pessoa({ pessoaId: "p1" }), pessoa({ pessoaId: "p2" })];
    const recebida = [pessoa({ pessoaId: "p3" }), pessoa({ pessoaId: "p1" })];

    const resultado = mesclarLista(local, recebida);

    expect(resultado.map((p) => p.pessoaId)).toEqual(["p3", "p1"]);
  });

  it("por linha, vence a de maior versao — local mais nova (patch recente) não regride", () => {
    const local = [pessoa({ pessoaId: "p1", nome: "Nome Novo", versao: 10 })];
    const recebida = [
      pessoa({ pessoaId: "p1", nome: "Nome Velho", versao: 3 }),
    ];

    const resultado = mesclarLista(local, recebida);

    expect(resultado[0]).toEqual(local[0]);
  });

  it("lista velha (versao menor) não regride uma linha patchada", () => {
    // Cenário do Architect D10: o hub calculou a lista ANTES do PATCH do
    // próprio viewer comitar, e ela chega depois da resposta do PATCH.
    const localPatchado = [
      pessoa({ pessoaId: "p1", roles: { gestao: "admin" }, versao: 500 }),
    ];
    const listaVelhaDoStream = [
      pessoa({ pessoaId: "p1", roles: {}, versao: 100 }),
    ];

    const resultado = mesclarLista(localPatchado, listaVelhaDoStream);

    expect(resultado[0].roles).toEqual({ gestao: "admin" });
    expect(resultado[0].versao).toBe(500);
  });

  it("empate de versao vale a recebida, não a local", () => {
    const local = [pessoa({ pessoaId: "p1", nome: "Local", versao: 7 })];
    const recebida = [pessoa({ pessoaId: "p1", nome: "Recebida", versao: 7 })];

    const resultado = mesclarLista(local, recebida);

    expect(resultado[0]).toEqual(recebida[0]);
  });

  it("versao ausente na local conta como 0 — a recebida com versao real vence", () => {
    const local = [
      pessoa({ pessoaId: "p1", versao: undefined as unknown as number }),
    ];
    const recebida = [pessoa({ pessoaId: "p1", versao: 1 })];

    const resultado = mesclarLista(local, recebida);

    expect(resultado[0]).toEqual(recebida[0]);
  });

  it("versao ausente na recebida conta como 0 — a local com versao real vence", () => {
    const local = [pessoa({ pessoaId: "p1", versao: 5 })];
    const recebida = [
      pessoa({
        pessoaId: "p1",
        nome: "Recebida",
        versao: undefined as unknown as number,
      }),
    ];

    const resultado = mesclarLista(local, recebida);

    expect(resultado[0]).toEqual(local[0]);
  });

  it("pessoa nova (sem correspondente local) entra direto da recebida", () => {
    const resultado = mesclarLista([], [pessoa({ pessoaId: "novo" })]);
    expect(resultado.map((p) => p.pessoaId)).toEqual(["novo"]);
  });
});

describe("aplicarLinha", () => {
  it("troca a linha quando a nova versao é maior", () => {
    const local = [pessoa({ pessoaId: "p1", nome: "Antigo", versao: 1 })];
    const nova = pessoa({ pessoaId: "p1", nome: "Novo", versao: 2 });

    const resultado = aplicarLinha(local, nova);

    expect(resultado[0]).toEqual(nova);
  });

  it("troca a linha quando a versao é igual (>=)", () => {
    const local = [pessoa({ pessoaId: "p1", nome: "Antigo", versao: 5 })];
    const nova = pessoa({ pessoaId: "p1", nome: "Novo", versao: 5 });

    const resultado = aplicarLinha(local, nova);

    expect(resultado[0]).toEqual(nova);
  });

  it("NÃO troca (não regride) quando a nova versao é menor", () => {
    const local = [pessoa({ pessoaId: "p1", nome: "Atual", versao: 10 })];
    const velha = pessoa({ pessoaId: "p1", nome: "Velho", versao: 2 });

    const resultado = aplicarLinha(local, velha);

    expect(resultado[0]).toEqual(local[0]);
  });

  it("devolve local sem mudança se a linha não existe localmente", () => {
    const local = [pessoa({ pessoaId: "p1" })];
    const linhaDeOutraPessoa = pessoa({ pessoaId: "p-inexistente" });

    const resultado = aplicarLinha(local, linhaDeOutraPessoa);

    expect(resultado).toBe(local); // mesma referência — não insere, não muda
  });
});

describe("novosIds", () => {
  it("primeira carga (local vazio) não realça nada", () => {
    const recebida = [pessoa({ pessoaId: "p1" }), pessoa({ pessoaId: "p2" })];
    expect(novosIds([], recebida)).toEqual([]);
  });

  it("ids da recebida ausentes de local são os novos", () => {
    const local = [pessoa({ pessoaId: "p1" })];
    const recebida = [
      pessoa({ pessoaId: "p1" }),
      pessoa({ pessoaId: "p2" }),
      pessoa({ pessoaId: "p3" }),
    ];

    expect(novosIds(local, recebida)).toEqual(["p2", "p3"]);
  });

  it("nenhum id novo devolve []", () => {
    const local = [pessoa({ pessoaId: "p1" }), pessoa({ pessoaId: "p2" })];
    const recebida = [pessoa({ pessoaId: "p2" }), pessoa({ pessoaId: "p1" })];

    expect(novosIds(local, recebida)).toEqual([]);
  });
});
