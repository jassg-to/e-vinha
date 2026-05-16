import { describe, it, expect } from "vitest";
import {
  filterBySearch,
  filterByStatus,
  sortRows,
  hasDineIn,
  paymentMethods,
  type Linha,
} from "$lib/caixaTable";

// ─── Fixtures ────────────────────────────────────────────────────────────────

function makeLinha(overrides: Partial<Linha> = {}): Linha {
  return {
    id: "r1",
    name: "Ana Silva",
    contact: "",
    items: [
      { type: "tradicional", categoria: "adulto", quantidade: 1, notes: "" },
    ],
    productItems: [],
    extraCharge: 0,
    payments: [],
    checkedInAt: null,
    aPagar: 2500,
    createdAt: "2026-06-01T00:00:00Z",
    createdBy: "uid1",
    updatedAt: "2026-06-01T00:00:00Z",
    ...overrides,
  };
}

// ─── hasDineIn ────────────────────────────────────────────────────────────────

describe("hasDineIn", () => {
  it("retorna true quando tem item adulto", () => {
    const r = makeLinha({
      items: [
        { type: "tradicional", categoria: "adulto", quantidade: 1, notes: "" },
      ],
    });
    expect(hasDineIn(r)).toBe(true);
  });

  it("retorna true quando tem item infantil", () => {
    const r = makeLinha({
      items: [
        { type: "simples", categoria: "infantil", quantidade: 2, notes: "" },
      ],
    });
    expect(hasDineIn(r)).toBe(true);
  });

  it("retorna false para só-takeout (pote)", () => {
    const r = makeLinha({
      items: [{ type: "vegana", categoria: "pote", quantidade: 1, notes: "" }],
    });
    expect(hasDineIn(r)).toBe(false);
  });

  it("retorna false para só-takeout (takeout-completo)", () => {
    const r = makeLinha({
      items: [
        {
          type: "tradicional",
          categoria: "takeout-completo",
          quantidade: 2,
          notes: "",
        },
      ],
    });
    expect(hasDineIn(r)).toBe(false);
  });

  it("retorna false para itens vazios", () => {
    expect(hasDineIn(makeLinha({ items: [] }))).toBe(false);
  });
});

// ─── filterBySearch ───────────────────────────────────────────────────────────

describe("filterBySearch", () => {
  const linhas = [
    makeLinha({ id: "r1", name: "Ana Souza", contact: "" }),
    makeLinha({ id: "r2", name: "Béatrice", contact: "" }),
    makeLinha({ id: "r3", name: "Carlos Lima", contact: "+15195550001" }),
    makeLinha({ id: "r4", name: "Débora", contact: "" }),
  ];

  it("retorna todas quando termo vazio", () => {
    expect(filterBySearch(linhas, "")).toHaveLength(4);
  });

  it("retorna todas quando termo só espaços", () => {
    expect(filterBySearch(linhas, "   ")).toHaveLength(4);
  });

  it("filtra por nome exato (case-insensível)", () => {
    const r = filterBySearch(linhas, "ana");
    expect(r.map((x) => x.id)).toEqual(["r1"]);
  });

  it("filtra insensível a acentos (beatrice encontra Béatrice)", () => {
    const r = filterBySearch(linhas, "beatrice");
    expect(r.map((x) => x.id)).toEqual(["r2"]);
  });

  it("filtra por substring do nome", () => {
    const r = filterBySearch(linhas, "lima");
    expect(r.map((x) => x.id)).toEqual(["r3"]);
  });

  it("filtra por contact (substring)", () => {
    const r = filterBySearch(linhas, "519");
    expect(r.map((x) => x.id)).toEqual(["r3"]);
  });

  it("retorna vazio quando sem correspondência", () => {
    expect(filterBySearch(linhas, "zzz")).toHaveLength(0);
  });

  it("termo com acento busca por nome sem acento", () => {
    // "débora" com acento deve encontrar "Débora"
    const r = filterBySearch(linhas, "débora");
    expect(r.map((x) => x.id)).toEqual(["r4"]);
  });
});

// ─── filterByStatus ───────────────────────────────────────────────────────────

describe("filterByStatus", () => {
  const devendoComDineIn = makeLinha({
    id: "r1",
    aPagar: 2500,
    checkedInAt: null,
    items: [
      { type: "tradicional", categoria: "adulto", quantidade: 1, notes: "" },
    ],
  });
  const quitadoComDineIn = makeLinha({
    id: "r2",
    aPagar: 0,
    checkedInAt: "2026-06-08T12:00:00Z",
    items: [
      { type: "tradicional", categoria: "adulto", quantidade: 1, notes: "" },
    ],
  });
  const doacaoComDineIn = makeLinha({
    id: "r3",
    aPagar: -500,
    checkedInAt: null,
    items: [
      { type: "tradicional", categoria: "adulto", quantidade: 1, notes: "" },
    ],
  });
  const soTakeout = makeLinha({
    id: "r4",
    aPagar: 2300,
    checkedInAt: null,
    items: [
      {
        type: "tradicional",
        categoria: "takeout-completo",
        quantidade: 1,
        notes: "",
      },
    ],
  });
  const naoChegouComDineIn = makeLinha({
    id: "r5",
    aPagar: 0,
    checkedInAt: null,
    items: [{ type: "simples", categoria: "adulto", quantidade: 1, notes: "" }],
  });

  const linhas = [
    devendoComDineIn,
    quitadoComDineIn,
    doacaoComDineIn,
    soTakeout,
    naoChegouComDineIn,
  ];

  it("todos → retorna todas", () => {
    expect(filterByStatus(linhas, "todos")).toHaveLength(5);
  });

  it("nao-pagos → inclui só aPagar > 0 (exclui quitado e doação)", () => {
    const r = filterByStatus(linhas, "nao-pagos");
    // devendoComDineIn (2500) + soTakeout (2300) = 2
    expect(r.map((x) => x.id)).toContain("r1");
    expect(r.map((x) => x.id)).toContain("r4");
    expect(r.map((x) => x.id)).not.toContain("r2"); // quitado
    expect(r.map((x) => x.id)).not.toContain("r3"); // doação
    expect(r).toHaveLength(2);
  });

  it("nao-chegaram → exclui checkedInAt não-null", () => {
    const r = filterByStatus(linhas, "nao-chegaram");
    expect(r.map((x) => x.id)).not.toContain("r2"); // checkedInAt set
  });

  it("nao-chegaram → exclui só-takeout (RSV-016)", () => {
    const r = filterByStatus(linhas, "nao-chegaram");
    expect(r.map((x) => x.id)).not.toContain("r4"); // só-takeout
  });

  it("nao-chegaram → inclui dine-in sem check-in (devendo e doação)", () => {
    const r = filterByStatus(linhas, "nao-chegaram");
    // r1 (devendo, dineIn, null), r3 (doação, dineIn, null), r5 (quitado, dineIn, null)
    expect(r.map((x) => x.id)).toEqual(
      expect.arrayContaining(["r1", "r3", "r5"]),
    );
    expect(r).toHaveLength(3);
  });
});

// ─── sortRows ─────────────────────────────────────────────────────────────────

describe("sortRows", () => {
  const linhas: Linha[] = [
    makeLinha({
      id: "r1",
      name: "Carlos",
      aPagar: 1500,
      checkedInAt: "2026-06-08T10:00:00Z",
    }),
    makeLinha({ id: "r2", name: "Ana", aPagar: 3000, checkedInAt: null }),
    makeLinha({ id: "r3", name: "Beatriz", aPagar: 500, checkedInAt: null }),
    makeLinha({
      id: "r4",
      name: "David",
      aPagar: 3000,
      checkedInAt: "2026-06-08T11:00:00Z",
    }),
  ];

  it("null → ordena por nome asc (padrão)", () => {
    const r = sortRows(linhas, null);
    expect(r.map((x) => x.id)).toEqual(["r2", "r3", "r1", "r4"]);
  });

  it("nome asc", () => {
    const r = sortRows(linhas, { coluna: "nome", dir: "asc" });
    expect(r.map((x) => x.id)).toEqual(["r2", "r3", "r1", "r4"]);
  });

  it("nome desc", () => {
    const r = sortRows(linhas, { coluna: "nome", dir: "desc" });
    expect(r.map((x) => x.id)).toEqual(["r4", "r1", "r3", "r2"]);
  });

  it("aPagar asc", () => {
    const r = sortRows(linhas, { coluna: "aPagar", dir: "asc" });
    // 500 < 1500 < 3000 (r2 e r4 empatados — estável: r2 antes de r4)
    expect(r[0].id).toBe("r3");
    expect(r[1].id).toBe("r1");
    expect(r[2].aPagar).toBe(3000);
    expect(r[3].aPagar).toBe(3000);
  });

  it("aPagar desc", () => {
    const r = sortRows(linhas, { coluna: "aPagar", dir: "desc" });
    // 3000 > 1500 > 500
    expect(r[0].aPagar).toBe(3000);
    expect(r[1].aPagar).toBe(3000);
    expect(r[2].id).toBe("r1");
    expect(r[3].id).toBe("r3");
  });

  it("chegou asc — chegou (non-null) vem antes", () => {
    const r = sortRows(linhas, { coluna: "chegou", dir: "asc" });
    // r1 e r4 têm checkedInAt (chegou), r2 e r3 não
    const chegouIds = r
      .slice(0, 2)
      .map((x) => x.id)
      .sort();
    const naoChegouIds = r
      .slice(2)
      .map((x) => x.id)
      .sort();
    expect(chegouIds).toEqual(["r1", "r4"]);
    expect(naoChegouIds).toEqual(["r2", "r3"]);
  });

  it("chegou desc — não chegou vem antes", () => {
    const r = sortRows(linhas, { coluna: "chegou", dir: "desc" });
    const naoChegouIds = r
      .slice(0, 2)
      .map((x) => x.id)
      .sort();
    const chegouIds = r
      .slice(2)
      .map((x) => x.id)
      .sort();
    expect(naoChegouIds).toEqual(["r2", "r3"]);
    expect(chegouIds).toEqual(["r1", "r4"]);
  });

  it("não muta o array original", () => {
    const original = [...linhas];
    sortRows(linhas, { coluna: "aPagar", dir: "desc" });
    expect(linhas.map((x) => x.id)).toEqual(original.map((x) => x.id));
  });
});

// ─── paymentMethods ───────────────────────────────────────────────────────────

describe("paymentMethods", () => {
  it("retorna vazio se sem pagamentos", () => {
    expect(paymentMethods(makeLinha({ payments: [] }))).toEqual([]);
  });

  it("retorna método único", () => {
    const r = makeLinha({
      payments: [{ method: "dinheiro", amount: 1000 }],
    });
    expect(paymentMethods(r)).toEqual(["dinheiro"]);
  });

  it("retorna métodos distintos em ordem de aparição", () => {
    const r = makeLinha({
      payments: [
        { method: "dinheiro", amount: 500 },
        { method: "square", amount: 1000 },
        { method: "dinheiro", amount: 300 }, // duplicado — não repete
      ],
    });
    expect(paymentMethods(r)).toEqual(["dinheiro", "square"]);
  });
});
