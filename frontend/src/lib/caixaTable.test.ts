import { describe, it, expect } from "vitest";
import {
  filterBySearch,
  filterByStatus,
  sortRows,
  hasDineIn,
  paymentMethods,
  resumoItensCaixa,
  totalPago,
  type Linha,
} from "$lib/caixaTable";

// ─── Fixtures ────────────────────────────────────────────────────────────────

function makeLinha(overrides: Partial<Linha> = {}): Linha {
  return {
    id: "r1",
    name: "Ana Silva",
    contact: "",
    items: [{ type: "tradicional", categoria: "adulto", quantidade: 1 }],
    productItems: [],
    extraCharge: 0,
    payments: [],
    checkedInAt: null,
    aPagar: 2500,
    createdAt: "2026-06-01T00:00:00Z",
    createdBy: "uid1",
    updatedAt: "2026-06-01T00:00:00Z",
    pessoaId: "",
    anonimo: false,
    anotacao: "",
    ...overrides,
  };
}

// ─── hasDineIn ────────────────────────────────────────────────────────────────

describe("hasDineIn", () => {
  it("retorna true quando tem item adulto", () => {
    const r = makeLinha({
      items: [{ type: "tradicional", categoria: "adulto", quantidade: 1 }],
    });
    expect(hasDineIn(r)).toBe(true);
  });

  it("retorna true quando tem item infantil", () => {
    const r = makeLinha({
      items: [{ type: "simples", categoria: "infantil", quantidade: 2 }],
    });
    expect(hasDineIn(r)).toBe(true);
  });

  it("retorna false para só-takeout (pote)", () => {
    const r = makeLinha({
      items: [{ type: "vegana", categoria: "pote", quantidade: 1 }],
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
  it("termo de dígitos casa os dígitos do contato, qualquer que seja a formatação", () => {
    const l = [
      makeLinha({ id: "e1", name: "Eva", contact: "+14165551234" }),
      makeLinha({ id: "e2", name: "Fabio", contact: "(514) 555-9876" }),
      makeLinha({ id: "e3", name: "Gil", contact: "" }),
    ];
    expect(filterBySearch(l, "1234").map((x) => x.id)).toEqual(["e1"]);
    expect(filterBySearch(l, "555-1234").map((x) => x.id)).toEqual(["e1"]);
    expect(filterBySearch(l, "(416) 555").map((x) => x.id)).toEqual(["e1"]);
    expect(filterBySearch(l, "9876").map((x) => x.id)).toEqual(["e2"]);
    expect(filterBySearch(l, "5149876").map((x) => x.id)).toEqual([]);
  });

  it("regressão: username continua casando por substring do texto do contato", () => {
    const l = [
      makeLinha({ id: "u1", name: "Hana", contact: "@maria.silva" }),
      makeLinha({ id: "u2", name: "Ivo", contact: "ig:ivo" }),
    ];
    expect(filterBySearch(l, "@maria").map((x) => x.id)).toEqual(["u1"]);
    expect(filterBySearch(l, "maria.silva").map((x) => x.id)).toEqual(["u1"]);
    expect(filterBySearch(l, "ig:ivo").map((x) => x.id)).toEqual(["u2"]);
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
    items: [{ type: "tradicional", categoria: "adulto", quantidade: 1 }],
  });
  const quitadoComDineIn = makeLinha({
    id: "r2",
    aPagar: 0,
    checkedInAt: "2026-06-08T12:00:00Z",
    items: [{ type: "tradicional", categoria: "adulto", quantidade: 1 }],
  });
  const doacaoComDineIn = makeLinha({
    id: "r3",
    aPagar: -500,
    checkedInAt: null,
    items: [{ type: "tradicional", categoria: "adulto", quantidade: 1 }],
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
      },
    ],
  });
  const naoChegouComDineIn = makeLinha({
    id: "r5",
    aPagar: 0,
    checkedInAt: null,
    items: [{ type: "simples", categoria: "adulto", quantidade: 1 }],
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

  it("nao-chegaram → inclui só-takeout sem check-in", () => {
    // Revertido em 2026-09-04 (caixa-checkin-takeout/AD-050): o filtro
    // deixou de excluir reservas só-takeout — passou a significar "toda
    // reserva sem check-in", independente de categoria.
    const r = filterByStatus(linhas, "nao-chegaram");
    expect(r.map((x) => x.id)).toContain("r4"); // só-takeout, checkedInAt null
  });

  it("nao-chegaram → inclui dine-in sem check-in (devendo e doação)", () => {
    const r = filterByStatus(linhas, "nao-chegaram");
    // r1 (devendo, dineIn, null), r3 (doação, dineIn, null), r4 (só-takeout,
    // null — passou a entrar após 2026-09-04), r5 (quitado, dineIn, null)
    expect(r.map((x) => x.id)).toEqual(
      expect.arrayContaining(["r1", "r3", "r4", "r5"]),
    );
    expect(r).toHaveLength(4);
  });

  it("nao-chegaram → take-out COM checkedInAt continua fora do filtro", () => {
    // Fixture local (R2-B1 do CriticReview: NÃO anexar ao `const linhas`
    // compartilhado acima — quebraria as asserções de tamanho de sortRows).
    const soTakeoutRetirado = makeLinha({
      id: "r6",
      checkedInAt: "2026-06-08T12:30:00Z",
      items: [{ type: "vegana", categoria: "pote", quantidade: 1 }],
    });
    const linhasLocais = [...linhas, soTakeoutRetirado];
    const r = filterByStatus(linhasLocais, "nao-chegaram");
    expect(r.map((x) => x.id)).not.toContain("r6");
  });

  it("nao-chegaram → reserva sem itens entra no filtro", () => {
    // Edge case do Analyst.md: hoje hasDineIn([]) === false a excluía
    // silenciosamente do filtro do caixa; a partir de 2026-09-04 o filtro
    // não depende mais de hasDineIn, então uma reserva sem item algum
    // (só produtos avulsos, ou vazia) entra normalmente.
    const semItens = makeLinha({ id: "r7", checkedInAt: null, items: [] });
    const linhasLocais = [...linhas, semItens];
    const r = filterByStatus(linhasLocais, "nao-chegaram");
    expect(r.map((x) => x.id)).toContain("r7");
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

  it("chegou — linha só-takeout com checkedInAt ordena junto das dine-in (D6)", () => {
    // Regressão barata: sortRows nunca excluiu take-out (nunca dependeu de
    // hasDineIn); este caso pina que a semântica é uniforme por categoria.
    // Fixture local — não anexar ao `const linhas` compartilhado acima.
    const soTakeoutChegou = makeLinha({
      id: "r5",
      name: "Elza",
      checkedInAt: "2026-06-08T09:00:00Z",
      items: [{ type: "vegana", categoria: "pote", quantidade: 1 }],
    });
    const linhasLocais = [...linhas, soTakeoutChegou];
    const r = sortRows(linhasLocais, { coluna: "chegou", dir: "asc" });
    const chegouIds = r
      .slice(0, 3)
      .map((x) => x.id)
      .sort();
    expect(chegouIds).toEqual(["r1", "r4", "r5"]);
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

describe("walk-in anônimo (lancamento-almoco D1)", () => {
  const anon = (id: string, createdAt: string) =>
    makeLinha({ id, name: "", anonimo: true, pessoaId: "", createdAt });

  it("filterBySearch com termo não casa linha anônima; termo vazio mantém", () => {
    const rows = [anon("a1", "2026-06-01T10:00:00Z"), makeLinha({ id: "n1" })];
    expect(filterBySearch(rows, "ana").map((r) => r.id)).toEqual(["n1"]);
    expect(filterBySearch(rows, "").map((r) => r.id)).toEqual(["a1", "n1"]);
  });

  it("sortRows por nome (e padrão, ord null) põe anônimas depois, entre si por createdAt", () => {
    const rows = [
      anon("a2", "2026-06-01T11:00:00Z"),
      makeLinha({ id: "z", name: "Zélia" }),
      anon("a1", "2026-06-01T10:00:00Z"),
      makeLinha({ id: "b", name: "Bia" }),
    ];
    const ids = (o: Parameters<typeof sortRows>[1]) =>
      sortRows(rows, o).map((r) => r.id);
    expect(ids({ coluna: "nome", dir: "asc" })).toEqual(["b", "z", "a1", "a2"]);
    expect(ids(null)).toEqual(["b", "z", "a1", "a2"]);
    expect(ids({ coluna: "nome", dir: "desc" })).toEqual([
      "a2",
      "a1",
      "z",
      "b",
    ]);
  });
});

describe("resumoItensCaixa", () => {
  it("lista pratos, produtos e acréscimo, nessa ordem", () => {
    const r = makeLinha({
      items: [
        { type: "tradicional", categoria: "adulto", quantidade: 2 },
        { type: "vegana", categoria: "infantil", quantidade: 1 },
      ],
      productItems: [
        { produtoId: "p", name: "Pudim", price: 500, quantity: 1 },
      ],
      extraCharge: 500,
    });
    expect(resumoItensCaixa(r)).toEqual([
      "2× tradicional (adulto)",
      "1× vegana (infantil)",
      "1× Pudim",
      "Acréscimo $5.00",
    ]);
  });

  it("sem produtos nem acréscimo, só os pratos", () => {
    expect(resumoItensCaixa(makeLinha())).toEqual(["1× tradicional (adulto)"]);
  });
});

describe("totalPago", () => {
  it("soma os pagamentos", () => {
    expect(totalPago(makeLinha())).toBe(0);
    expect(
      totalPago(
        makeLinha({
          payments: [
            { method: "dinheiro", amount: 1000 },
            { method: "square", amount: 250 },
          ],
        }),
      ),
    ).toBe(1250);
  });
});
