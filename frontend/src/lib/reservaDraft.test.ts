import { describe, it, expect } from "vitest";
import {
  reservaDraftDirty,
  rascunhoIdentidadeSujo,
  saidaSemPerguntar,
} from "./reservaDraft";
import type { ReservaDraft } from "./reservaDraft";

const ITEM_PADRAO = {
  type: "tradicional" as const,
  categoria: "adulto" as const,
  quantidade: 1,
  notes: "",
};

const SEED_WALKIN_VAZIO: ReservaDraft = {
  items: [ITEM_PADRAO],
  productItems: [],
  extraCharge: 0,
  pessoaId: "",
};

describe("reservaDraftDirty", () => {
  it("pristino (igual ao seed) → false", () => {
    const seed: ReservaDraft = {
      items: [ITEM_PADRAO],
      productItems: [],
      extraCharge: 0,
      pessoaId: "",
    };
    expect(reservaDraftDirty(seed, seed)).toBe(false);
  });

  it("extraCharge alterado → true", () => {
    const seed: ReservaDraft = {
      items: [],
      productItems: [],
      extraCharge: 0,
      pessoaId: "",
    };
    expect(reservaDraftDirty({ ...seed, extraCharge: 100 }, seed)).toBe(true);
  });

  it("item de prato com quantidade diferente → true", () => {
    const seed: ReservaDraft = {
      items: [ITEM_PADRAO],
      productItems: [],
      extraCharge: 0,
      pessoaId: "",
    };
    const draft: ReservaDraft = {
      ...seed,
      items: [{ ...ITEM_PADRAO, quantidade: 2 }],
    };
    expect(reservaDraftDirty(draft, seed)).toBe(true);
  });

  it("array de produto com qtd diferente → true", () => {
    const seed: ReservaDraft = {
      items: [],
      productItems: [{ produtoId: "p1", quantity: 1 }],
      extraCharge: 0,
      pessoaId: "",
    };
    const draft: ReservaDraft = {
      ...seed,
      productItems: [{ produtoId: "p1", quantity: 2 }],
    };
    expect(reservaDraftDirty(draft, seed)).toBe(true);
  });

  it("produto novo anexado (length diff) → true", () => {
    const seed: ReservaDraft = {
      items: [],
      productItems: [],
      extraCharge: 0,
      pessoaId: "",
    };
    const draft: ReservaDraft = {
      ...seed,
      productItems: [{ produtoId: "p1", quantity: 1 }],
    };
    expect(reservaDraftDirty(draft, seed)).toBe(true);
  });

  it("ordem preservada não falsa-positiva (mesmo conteúdo = false)", () => {
    const seed: ReservaDraft = {
      items: [ITEM_PADRAO],
      productItems: [{ produtoId: "p1", quantity: 1 }],
      extraCharge: 0,
      pessoaId: "",
    };
    expect(reservaDraftDirty(seed, seed)).toBe(false);
  });

  it("seed de walk-in vazio comparado consigo → false", () => {
    expect(reservaDraftDirty(SEED_WALKIN_VAZIO, SEED_WALKIN_VAZIO)).toBe(false);
  });

  it("pessoaId alterado (P10) → true — sem isso, fechar a expansão descartaria uma troca de vínculo pendente sem avisar", () => {
    const seed: ReservaDraft = {
      items: [],
      productItems: [],
      extraCharge: 0,
      pessoaId: "",
    };
    expect(reservaDraftDirty({ ...seed, pessoaId: "pessoa-1" }, seed)).toBe(
      true,
    );
  });
});

// rascunhoIdentidadeSujo (P11): o ReservaDraft deixou de carregar name/contact
// (não é mais o que a reserva persiste), então esta é a rede que impede o
// walk-in de descartar em silêncio um nome digitado no PessoaPicker sem
// Pessoa resolvida (Architect.md §Risco 9).
describe("rascunhoIdentidadeSujo", () => {
  it("nome e contato vazios → false", () => {
    expect(rascunhoIdentidadeSujo("", "")).toBe(false);
  });

  it("só espaços em branco → false (trim)", () => {
    expect(rascunhoIdentidadeSujo("   ", "  ")).toBe(false);
  });

  it("nome digitado, contato vazio → true", () => {
    expect(rascunhoIdentidadeSujo("Maria", "")).toBe(true);
  });

  it("contato digitado, nome vazio → true", () => {
    expect(rascunhoIdentidadeSujo("", "+14165551234")).toBe(true);
  });

  it("os dois digitados → true", () => {
    expect(rascunhoIdentidadeSujo("Maria", "+14165551234")).toBe(true);
  });
});

describe("saidaSemPerguntar", () => {
  const pronta = { estado: "pronto" as const, roles: { almoco: "voluntario" } };
  const u = (p: string) => new URL(p, "http://localhost");

  it("/login, /login?redirect=… e /espera passam sem perguntar", () => {
    expect(saidaSemPerguntar(u("/login"), pronta)).toBe(true);
    expect(saidaSemPerguntar(u("/login?redirect=%2Falmoco"), pronta)).toBe(
      true,
    );
    expect(saidaSemPerguntar(u("/espera"), pronta)).toBe(true);
  });

  it("destinos normais com sessão pronta e roles.almoco perguntam", () => {
    expect(saidaSemPerguntar(u("/"), pronta)).toBe(false);
    expect(saidaSemPerguntar(u("/almoco/eventos/x/reservas"), pronta)).toBe(
      false,
    );
  });

  it("sessão não pronta passa sem perguntar", () => {
    for (const estado of [
      "carregando",
      "sem-pessoa",
      "irrecuperavel",
    ] as const) {
      expect(
        saidaSemPerguntar(u("/"), { estado, roles: { almoco: "voluntario" } }),
      ).toBe(true);
    }
  });

  it("sem roles.almoco passa sem perguntar (guard do módulo)", () => {
    expect(saidaSemPerguntar(u("/"), { estado: "pronto", roles: {} })).toBe(
      true,
    );
  });

  it("url nulo com sessão válida pergunta", () => {
    expect(saidaSemPerguntar(null, pronta)).toBe(false);
  });
});
