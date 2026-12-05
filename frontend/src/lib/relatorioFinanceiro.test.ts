import { describe, it, expect } from "vitest";
import {
  eventoPadrao,
  secoesPagamento,
  totalRecebido,
  pendencias,
  resumoFundo as resumoFundoComCompras,
  secaoCompras,
  nomeNoRelatorio,
  rotuloDiferenca,
  FORMAS,
} from "$lib/relatorioFinanceiro";
import { calcularDiferenca, totalConta } from "$lib/fundoCaixa";
import type { ContaDenominacoes, Evento, Payment, Reserva } from "$lib/types";

// Os testes anteriores à D5 (compras) não passam compras: o wrapper repassa [] e mantém a
// intenção de cada caso. Os casos de compras chamam resumoFundoComCompras direto.
const resumoFundo = (e: Evento, rs: ReadonlyArray<Reserva>) =>
  resumoFundoComCompras(e, rs, []);

const ZERO: ContaDenominacoes = {
  c100: 0,
  c50: 0,
  c20: 0,
  c10: 0,
  c5: 0,
  c2: 0,
  c1: 0,
  c025: 0,
  c010: 0,
  c005: 0,
};
const conta = (p: Partial<ContaDenominacoes>): ContaDenominacoes => ({
  ...ZERO,
  ...p,
});

function evento(p: Partial<Evento> = {}): Evento {
  return {
    id: "ev",
    date: "2026-10-09",
    precoAdulto: 2500,
    precoInfantil: 1000,
    precoPote: 1500,
    precoTakeoutCompleto: 2500,
    meatCapacity: 90,
    veganCapacity: 10,
    meatRemaining: 90,
    veganRemaining: 10,
    createdAt: "",
    createdBy: "",
    updatedAt: "",
    tradicionalWalkinRemaining: null,
    simplesWalkinRemaining: null,
    veganWalkinRemaining: null,
    fundoCaixaInicial: null,
    fundoCaixaFinal: null,
    fundoFinalIncluiInicial: false,
    ...p,
  };
}

function reserva(p: Partial<Reserva> & { id: string }): Reserva {
  return {
    name: p.id,
    contact: "",
    items: [],
    productItems: [],
    extraCharge: 0,
    payments: [],
    checkedInAt: null,
    aPagar: 0,
    createdAt: "",
    createdBy: "",
    updatedAt: "",
    pessoaId: "",
    anonimo: false,
    anotacao: "",
    ...p,
  };
}

const pg = (method: Payment["method"], amount: number): Payment => ({
  method,
  amount,
});

describe("eventoPadrao", () => {
  const eventos = [
    evento({ id: "a", date: "2026-10-02" }),
    evento({ id: "b", date: "2026-10-09" }),
    evento({ id: "c", date: "2026-10-16" }),
  ];

  it("escolhe a maior data <= hoje", () => {
    expect(eventoPadrao(eventos, "2026-10-12")?.id).toBe("b");
  });

  it("ignora eventos futuros", () => {
    expect(eventoPadrao(eventos, "2026-10-01")).toBeNull();
    expect(eventoPadrao(eventos, "2026-10-20")?.id).toBe("c");
  });

  it("devolve null sem evento passado ou lista vazia", () => {
    expect(eventoPadrao([], "2026-10-12")).toBeNull();
  });

  it("evento com data == hoje entra", () => {
    expect(eventoPadrao(eventos, "2026-10-16")?.id).toBe("c");
  });
});

describe("secoesPagamento", () => {
  it("sempre devolve 3 seções na ordem fixa, vazias com subtotal 0", () => {
    const s = secoesPagamento([]);
    expect(s.map((x) => x.forma)).toEqual([...FORMAS]);
    for (const sec of s) {
      expect(sec.linhas).toEqual([]);
      expect(sec.subtotal).toBe(0);
      expect(sec.quantidade).toBe(0);
    }
  });

  it("dois pagamentos em dinheiro da mesma reserva geram duas linhas", () => {
    const s = secoesPagamento([
      reserva({
        id: "r1",
        name: "Ana",
        payments: [pg("dinheiro", 2500), pg("dinheiro", 1000)],
      }),
    ]);
    expect(s[0].linhas.map((l) => l.valor)).toEqual([2500, 1000]);
    expect(s[0].subtotal).toBe(3500);
    expect(s[0].quantidade).toBe(2);
    expect(s[0].linhas.map((l) => l.chave)).toEqual(["r1:0", "r1:1"]);
  });

  it("dinheiro + square na mesma reserva: uma linha em cada seção", () => {
    const s = secoesPagamento([
      reserva({
        id: "r1",
        name: "Ana",
        payments: [pg("dinheiro", 2500), pg("square", 1500)],
      }),
    ]);
    expect(s[0].quantidade).toBe(1);
    expect(s[1].quantidade).toBe(1);
    expect(s[2].quantidade).toBe(0);
    expect(s[1].linhas[0].rotuloForma).toBe("Square");
  });

  it("rotuloForma em cada linha", () => {
    const s = secoesPagamento([
      reserva({
        id: "r1",
        payments: [pg("dinheiro", 1), pg("square", 2), pg("etransfer", 3)],
      }),
    ]);
    expect(s.map((x) => x.linhas[0].rotuloForma)).toEqual([
      "Dinheiro",
      "Square",
      "E-transfer",
    ]);
  });

  it("ordena alfabeticamente em pt-BR (acento)", () => {
    const s = secoesPagamento([
      reserva({ id: "1", name: "Zé", payments: [pg("dinheiro", 1)] }),
      reserva({ id: "2", name: "Álvaro", payments: [pg("dinheiro", 1)] }),
      reserva({ id: "3", name: "Ana", payments: [pg("dinheiro", 1)] }),
      reserva({ id: "4", name: "bruno", payments: [pg("dinheiro", 1)] }),
    ]);
    expect(s[0].linhas.map((l) => l.nome)).toEqual([
      "Álvaro",
      "Ana",
      "bruno",
      "Zé",
    ]);
  });

  it("desempata nomes iguais por id da reserva e índice", () => {
    const rs = [
      reserva({ id: "b", name: "Ana", payments: [pg("dinheiro", 2)] }),
      reserva({
        id: "a",
        name: "Ana",
        payments: [pg("dinheiro", 1), pg("dinheiro", 3)],
      }),
    ];
    const esperado = ["a:0", "a:1", "b:0"];
    expect(secoesPagamento(rs)[0].linhas.map((l) => l.chave)).toEqual(esperado);
    expect(
      secoesPagamento([...rs].reverse())[0].linhas.map((l) => l.chave),
    ).toEqual(esperado);
  });
});

describe("totalRecebido", () => {
  it("soma os subtotais das seções", () => {
    const secoes = secoesPagamento([
      reserva({
        id: "1",
        payments: [
          pg("dinheiro", 2500),
          pg("square", 1500),
          pg("etransfer", 100),
        ],
      }),
    ]);
    expect(totalRecebido(secoes)).toBe(4100);
  });

  it("invariante: subtotal Dinheiro === somaDinheiroCents do fundo", () => {
    const rs = [
      reserva({ id: "1", payments: [pg("dinheiro", 2500), pg("square", 900)] }),
      reserva({ id: "2", payments: [pg("dinheiro", 1005)] }),
    ];
    const secoes = secoesPagamento(rs);
    expect(secoes[0].subtotal).toBe(
      resumoFundo(evento(), rs).somaDinheiroCents,
    );
  });
});

describe("pendencias", () => {
  it("só aPagar > 0; exclui 0 e negativo; com e sem check-in", () => {
    const p = pendencias([
      reserva({ id: "1", name: "Quitada", aPagar: 0 }),
      reserva({ id: "2", name: "Doação", aPagar: -500 }),
      reserva({
        id: "3",
        name: "Devendo",
        aPagar: 2500,
        contact: "+15145550177",
      }),
      reserva({
        id: "4",
        name: "Chegou",
        aPagar: 1500,
        checkedInAt: "2026-10-09T18:00:00Z",
      }),
    ]);
    expect(p.linhas.map((l) => l.nome)).toEqual(["Chegou", "Devendo"]);
    expect(p.linhas[0].chegou).toBe(true);
    expect(p.linhas[1].chegou).toBe(false);
    expect(p.linhas[1].telefone).toBe("+15145550177");
    expect(p.total).toBe(4000);
  });

  it("telefone vazio é preservado", () => {
    const p = pendencias([reserva({ id: "1", aPagar: 100, contact: "" })]);
    expect(p.linhas[0].telefone).toBe("");
  });

  it("ordena por nome e o total é independente do recebido", () => {
    const rs = [
      reserva({
        id: "1",
        name: "Zé",
        aPagar: 100,
        payments: [pg("dinheiro", 9999)],
      }),
      reserva({ id: "2", name: "Ana", aPagar: 200 }),
    ];
    const p = pendencias(rs);
    expect(p.linhas.map((l) => l.nome)).toEqual(["Ana", "Zé"]);
    expect(p.total).toBe(300);
    expect(totalRecebido(secoesPagamento(rs))).toBe(9999);
  });

  it("lista vazia: total 0", () => {
    expect(pendencias([])).toEqual({ linhas: [], total: 0 });
  });
});

describe("placeholder de pessoa não encontrada", () => {
  const PH = "(pessoa não encontrada)";
  const rs = [
    reserva({
      id: "1",
      name: "Ana",
      aPagar: 500,
      payments: [pg("dinheiro", 100)],
    }),
    reserva({
      id: "2",
      name: PH,
      contact: "",
      aPagar: 700,
      payments: [pg("dinheiro", 300)],
    }),
  ];

  it("entra nos subtotais e no total pendente", () => {
    const secoes = secoesPagamento(rs);
    expect(secoes[0].subtotal).toBe(400);
    expect(pendencias(rs).total).toBe(1200);
  });

  it("ordena antes dos nomes com letra (comportamento aceito, R1-N1)", () => {
    expect(secoesPagamento(rs)[0].linhas.map((l) => l.nome)).toEqual([
      PH,
      "Ana",
    ]);
    expect(pendencias(rs).linhas.map((l) => l.nome)).toEqual([PH, "Ana"]);
  });
});

describe("resumoFundo / rotuloDiferenca", () => {
  const rs = [reserva({ id: "1", payments: [pg("dinheiro", 3500)] })];

  it("final null: 'não contado', nunca $0.00", () => {
    const r = resumoFundo(evento(), rs);
    expect(r.final).toBeNull();
    const l = rotuloDiferenca(r);
    expect(l.texto).toContain("fundo final não contado");
    expect(l.texto).not.toContain("$0.00");
    expect(l.estado).toBe("atencao");
  });

  it("incluiInicial=true com inicial null: fundo inicial não contado", () => {
    const r = resumoFundo(
      evento({
        fundoFinalIncluiInicial: true,
        fundoCaixaFinal: conta({ c20: 2 }),
      }),
      rs,
    );
    expect(r.inicial).toBeNull();
    expect(rotuloDiferenca(r).texto).toContain("fundo inicial não contado");
  });

  it("incluiInicial=false com inicial null e final presente: calcula a Diferença", () => {
    const r = resumoFundo(evento({ fundoCaixaFinal: conta({ c20: 2 }) }), rs);
    expect(r.inicial).toBeNull();
    expect(r.final).toBe(4000);
    expect(r.diferenca.completo).toBe(true);
    expect(rotuloDiferenca(r)).toEqual({
      texto: "▲ Sobra $5.00",
      estado: "atencao",
    });
  });

  it("confere", () => {
    const r = resumoFundo(
      evento({ fundoCaixaFinal: conta({ c20: 1, c10: 1, c5: 1 }) }),
      [reserva({ id: "1", payments: [pg("dinheiro", 3500)] })],
    );
    const l = rotuloDiferenca(r);
    expect(l.texto).toBe("✓ Confere — $0.00");
    expect(l.estado).toBe("confere");
  });

  it("falta", () => {
    const r = resumoFundo(evento({ fundoCaixaFinal: conta({ c20: 1 }) }), rs);
    expect(rotuloDiferenca(r).texto).toBe("▼ Falta $15.00");
  });

  it("incluiInicial=true: usa final - inicial", () => {
    const e = evento({
      fundoFinalIncluiInicial: true,
      fundoCaixaInicial: conta({ c20: 1 }),
      fundoCaixaFinal: conta({ c20: 2 }),
    });
    const r = resumoFundo(e, [
      reserva({ id: "1", payments: [pg("dinheiro", 2000)] }),
    ]);
    expect(r.inicial).toBe(totalConta(e.fundoCaixaInicial!));
    expect(rotuloDiferenca(r).texto).toBe("✓ Confere — $0.00");
  });

  it("diferença idêntica à de calcularDiferenca direto", () => {
    const e = evento({ fundoCaixaFinal: conta({ c20: 3 }) });
    const r = resumoFundo(e, rs);
    expect(r.diferenca).toEqual(
      calcularDiferenca({
        inicial: null,
        final: e.fundoCaixaFinal,
        somaDinheiroCents: 3500,
        somaComprasCents: 0,
        incluiInicial: false,
      }),
    );
  });
});

describe("walk-in anônimo no relatório (lancamento-almoco D1)", () => {
  const anon = (id: string, createdAt: string, p: Partial<Reserva> = {}) =>
    reserva({ id, name: "", anonimo: true, createdAt, ...p });

  it('nome "Walk-in anônimo · HH:mm" em Toronto 24h', () => {
    expect(
      nomeNoRelatorio({
        name: "",
        anonimo: true,
        createdAt: "2026-12-04T17:34:00Z",
      }),
    ).toBe("Walk-in anônimo · 12:34");
    expect(
      nomeNoRelatorio({
        name: "Ana",
        anonimo: false,
        createdAt: "2026-12-04T17:34:00Z",
      }),
    ).toBe("Ana");
  });

  it("secoesPagamento: nomeados (pt-BR) e depois anônimos por createdAt", () => {
    const rs = [
      anon("a2", "2026-12-04T18:00:00Z", { payments: [pg("dinheiro", 100)] }),
      reserva({ id: "z", name: "Zélia", payments: [pg("dinheiro", 200)] }),
      anon("a1", "2026-12-04T17:00:00Z", { payments: [pg("dinheiro", 300)] }),
      reserva({ id: "b", name: "Bia", payments: [pg("dinheiro", 400)] }),
    ];
    const nomes = secoesPagamento(rs)[0].linhas.map((l) => l.nome);
    expect(nomes).toEqual([
      "Bia",
      "Zélia",
      "Walk-in anônimo · 12:00",
      "Walk-in anônimo · 13:00",
    ]);
  });

  it("pendencias: anônimos depois dos nomeados", () => {
    const rs = [
      anon("a1", "2026-12-04T17:00:00Z", { aPagar: 500 }),
      reserva({ id: "b", name: "Bia", aPagar: 700 }),
    ];
    expect(pendencias(rs).linhas.map((l) => l.chave)).toEqual(["b", "a1"]);
  });
});

describe("compras de emergência no relatório (D5)", () => {
  const compra = (id: string, createdAt: string, valor: number) => ({
    id,
    descricao: id,
    valor,
    createdAt,
    createdBy: "p",
    updatedAt: createdAt,
  });
  it("secaoCompras devolve as linhas por createdAt e o total", () => {
    const s = secaoCompras([
      compra("b", "2026-12-04T11:00:00Z", 800),
      compra("a", "2026-12-04T10:00:00Z", 1200),
    ]);
    expect(s.linhas.map((l) => l.chave)).toEqual(["a", "b"]);
    expect(s.total).toBe(2000);
    expect(secaoCompras([])).toEqual({ linhas: [], total: 0 });
  });
  it("resumoFundo repassa a soma e a Diferença a considera", () => {
    const e = evento({ fundoCaixaFinal: conta({ c20: 3 }) }); // $60
    const sem = resumoFundoComCompras(e, [], []);
    const com = resumoFundoComCompras(
      e,
      [],
      [compra("a", "2026-12-04T10:00:00Z", 1200)],
    );
    expect(com.somaComprasCents).toBe(1200);
    expect(com.diferenca.valor).toBe(sem.diferenca.valor + 1200);
  });
});
