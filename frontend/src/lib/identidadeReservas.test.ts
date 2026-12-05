import { describe, it, expect } from "vitest";
import {
  semearDeReservas,
  idsNaoResolvidos,
  resolverIdentidades,
  idsFalhados,
  aplicarIdentidade,
  PLACEHOLDER_IDENTIDADE_AUSENTE,
  ROTULO_ANONIMO,
  type IdentidadePessoa,
} from "./identidadeReservas";
import type { Reserva } from "$lib/types";
import type { RawReserva } from "$lib/realtime/reservas";

// ─── Fixtures ────────────────────────────────────────────────────────────────

function makeReserva(overrides: Partial<Reserva> = {}): Reserva {
  return {
    id: "r1",
    name: "Ana Silva",
    contact: "+14165551234",
    items: [{ type: "tradicional", categoria: "adulto", quantidade: 1 }],
    productItems: [],
    extraCharge: 0,
    payments: [],
    checkedInAt: null,
    aPagar: 2500,
    createdAt: "2026-06-01T00:00:00Z",
    createdBy: "uid1",
    updatedAt: "2026-06-01T00:00:00Z",
    pessoaId: "pessoa-1",
    anonimo: false,
    anotacao: "",
    ...overrides,
  };
}

function makeRawReserva(overrides: Partial<RawReserva> = {}): RawReserva {
  return {
    id: "r1",
    items: [{ type: "tradicional", categoria: "adulto", quantidade: 1 }],
    productItems: [],
    extraCharge: 0,
    payments: [],
    checkedInAt: null,
    createdAt: "2026-06-01T00:00:00Z",
    createdBy: "uid1",
    updatedAt: "2026-06-01T00:00:00Z",
    pessoaId: "pessoa-1",
    anonimo: false,
    anotacao: "",
    ...overrides,
  };
}

// ─── semearDeReservas ─────────────────────────────────────────────────────────

describe("semearDeReservas", () => {
  it("extrai pessoaId → identidade de uma listagem", () => {
    const reservas = [
      makeReserva({
        id: "r1",
        pessoaId: "pessoa-1",
        anonimo: false,
        name: "Ana",
        contact: "+1",
      }),
      makeReserva({
        id: "r2",
        pessoaId: "pessoa-2",
        anonimo: false,
        name: "Beto",
        contact: "",
      }),
    ];
    const cache = semearDeReservas(reservas);
    expect(cache).toEqual({
      "pessoa-1": { name: "Ana", contact: "+1" },
      "pessoa-2": { name: "Beto", contact: "" },
    });
  });

  it("ignora reservas com pessoaId vazio (defensivo — não deveria existir pós-P11)", () => {
    const reservas = [makeReserva({ pessoaId: "" })];
    expect(semearDeReservas(reservas)).toEqual({});
  });

  it("duas reservas com o mesmo pessoaId colapsam numa entrada só", () => {
    const reservas = [
      makeReserva({ id: "r1", pessoaId: "pessoa-1", name: "Ana" }),
      makeReserva({ id: "r2", pessoaId: "pessoa-1", name: "Ana" }),
    ];
    expect(Object.keys(semearDeReservas(reservas))).toEqual(["pessoa-1"]);
  });
});

// ─── idsNaoResolvidos ─────────────────────────────────────────────────────────

describe("idsNaoResolvidos", () => {
  it("devolve ids não vazios que ainda não estão no cache", () => {
    const raws = [{ pessoaId: "pessoa-1" }, { pessoaId: "pessoa-2" }];
    expect(idsNaoResolvidos(raws, {})).toEqual(["pessoa-1", "pessoa-2"]);
  });

  it("ignora pessoaId vazio", () => {
    const raws = [{ pessoaId: "" }, { pessoaId: "pessoa-1" }];
    expect(idsNaoResolvidos(raws, {})).toEqual(["pessoa-1"]);
  });

  it("dedup: o mesmo id repetido nos raws aparece uma vez só", () => {
    const raws = [{ pessoaId: "pessoa-1" }, { pessoaId: "pessoa-1" }];
    expect(idsNaoResolvidos(raws, {})).toEqual(["pessoa-1"]);
  });

  it("ids já presentes no cache não voltam", () => {
    const raws = [{ pessoaId: "pessoa-1" }, { pessoaId: "pessoa-2" }];
    const cache: Record<string, IdentidadePessoa> = {
      "pessoa-1": { name: "Ana", contact: "" },
    };
    expect(idsNaoResolvidos(raws, cache)).toEqual(["pessoa-2"]);
  });
});

// ─── resolverIdentidades ──────────────────────────────────────────────────────

describe("resolverIdentidades", () => {
  it("resolve ids com sucesso para name/contact (phone → contact)", async () => {
    const buscar = async (id: string) => ({
      name: `Nome ${id}`,
      contact: "+1",
    });
    const resultado = await resolverIdentidades(["pessoa-1"], buscar);
    expect(resultado).toEqual({
      "pessoa-1": { name: "Nome pessoa-1", contact: "+1" },
    });
  });

  it("404 grava a entrada-placeholder (cache negativo)", async () => {
    const buscar = async () => {
      const err = new Error("não encontrada") as Error & { status: number };
      err.status = 404;
      throw err;
    };
    const resultado = await resolverIdentidades(["pessoa-x"], buscar);
    expect(resultado).toEqual({
      "pessoa-x": { name: PLACEHOLDER_IDENTIDADE_AUSENTE, contact: "" },
    });
  });

  it("um id 404 não é re-tentado: idsNaoResolvidos não o devolve de novo depois do cache atualizado", async () => {
    const buscar = async () => {
      const err = new Error("não encontrada") as Error & { status: number };
      err.status = 404;
      throw err;
    };
    let cache: Record<string, IdentidadePessoa> = {};
    cache = { ...cache, ...(await resolverIdentidades(["pessoa-x"], buscar)) };

    const raws = [{ pessoaId: "pessoa-x" }];
    expect(idsNaoResolvidos(raws, cache)).toEqual([]);
  });

  it("erro não-404 (rede/5xx) NÃO entra no cache — fica para re-tentar no próximo ciclo", async () => {
    const buscar = async () => {
      throw new Error("falha de rede");
    };
    const resultado = await resolverIdentidades(["pessoa-y"], buscar);
    expect(resultado).toEqual({});
  });
});

// ─── idsFalhados ──────────────────────────────────────────────────────────────

describe("idsFalhados", () => {
  it("devolve vazio quando todos os tentados resolveram (sucesso ou 404)", () => {
    const resolvidos: Record<string, IdentidadePessoa> = {
      "pessoa-1": { name: "Ana", contact: "" },
      "pessoa-2": { name: PLACEHOLDER_IDENTIDADE_AUSENTE, contact: "" },
    };
    expect(idsFalhados(["pessoa-1", "pessoa-2"], resolvidos)).toEqual([]);
  });

  it("devolve os ids ausentes de `resolvidos` — falha transitória (rede/5xx)", () => {
    const resolvidos: Record<string, IdentidadePessoa> = {
      "pessoa-1": { name: "Ana", contact: "" },
    };
    expect(idsFalhados(["pessoa-1", "pessoa-2"], resolvidos)).toEqual([
      "pessoa-2",
    ]);
  });

  it("integra com resolverIdentidades: erro não-404 marca o id pra retry", async () => {
    const buscar = async (id: string) => {
      if (id === "pessoa-boa") return { name: "Ana", contact: "" };
      throw new Error("falha de rede");
    };
    const tentados = ["pessoa-boa", "pessoa-ruim"];
    const resolvidos = await resolverIdentidades(tentados, buscar);
    expect(idsFalhados(tentados, resolvidos)).toEqual(["pessoa-ruim"]);
  });
});

// ─── aplicarIdentidade ────────────────────────────────────────────────────────

describe("aplicarIdentidade", () => {
  it("preenche name/contact a partir do cache", () => {
    const raws = [makeRawReserva({ id: "r1", pessoaId: "pessoa-1" })];
    const cache: Record<string, IdentidadePessoa> = {
      "pessoa-1": { name: "Ana Silva", contact: "+14165551234" },
    };
    const linhas = aplicarIdentidade(raws, cache);
    expect(linhas[0].name).toBe("Ana Silva");
    expect(linhas[0].contact).toBe("+14165551234");
  });

  it("id ainda não resolvido (fora do cache) → name/contact vazios, nunca um valor antigo", () => {
    const raws = [
      makeRawReserva({ id: "r1", pessoaId: "pessoa-nao-resolvida" }),
    ];
    const linhas = aplicarIdentidade(raws, {});
    expect(linhas[0].name).toBe("");
    expect(linhas[0].contact).toBe("");
  });

  it("preserva os demais campos do raw (não é Reserva[] — sem aPagar)", () => {
    const raws = [
      makeRawReserva({ id: "r1", pessoaId: "pessoa-1", createdBy: "uid-x" }),
    ];
    const cache: Record<string, IdentidadePessoa> = {
      "pessoa-1": { name: "Ana", contact: "" },
    };
    const linhas = aplicarIdentidade(raws, cache);
    expect(linhas[0].id).toBe("r1");
    expect(linhas[0].createdBy).toBe("uid-x");
    expect("aPagar" in linhas[0]).toBe(false);
  });

  it("pessoaId que muda entre snapshots resolve para a identidade NOVA, nunca mantém a anterior", () => {
    const cache: Record<string, IdentidadePessoa> = {
      "pessoa-antigo": { name: "Dono Antigo", contact: "" },
      "pessoa-novo": { name: "Dono Novo", contact: "" },
    };
    // snapshot 1: pessoaId ainda é o antigo
    const linha1 = aplicarIdentidade(
      [makeRawReserva({ id: "r1", pessoaId: "pessoa-antigo" })],
      cache,
    )[0];
    expect(linha1.name).toBe("Dono Antigo");

    // snapshot 2: pessoaId já mudou (troca de Pessoa em outro dispositivo)
    const linha2 = aplicarIdentidade(
      [makeRawReserva({ id: "r1", pessoaId: "pessoa-novo" })],
      cache,
    )[0];
    expect(linha2.name).toBe("Dono Novo");
    expect(linha2.name).not.toBe("Dono Antigo");
  });
});

describe("aplicarIdentidade — anônimo (lancamento-almoco D1)", () => {
  it("devolve name e contact vazios para anonimo, sem consultar o cache", () => {
    const raw = { ...makeRawReserva(), pessoaId: "", anonimo: true };
    const [out] = aplicarIdentidade([raw], {
      "": { name: "NÃO USAR", contact: "x" },
    });
    expect(out.name).toBe("");
    expect(out.contact).toBe("");
  });

  it("órfã legada (pessoaId vazio, anonimo false) mantém o comportamento atual", () => {
    const raw = { ...makeRawReserva(), pessoaId: "", anonimo: false };
    const [out] = aplicarIdentidade([raw], {});
    expect(out.name).toBe("");
  });

  it("ROTULO_ANONIMO", () => {
    expect(ROTULO_ANONIMO).toBe("Walk-in anônimo");
  });
});
