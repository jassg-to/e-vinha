import { describe, it, expect } from "vitest";
import {
  DENOMINACOES,
  totalConta,
  somaDinheiro,
  calcularDiferenca,
} from "$lib/fundoCaixa";
import type { ContaDenominacoes } from "$lib/types";

// ─── Tabela canônica W1 ────────────────────────────────────────────────────────
// Espelha TestContaDenominacoes_Total_TabelaCanonica em Go (fundo_caixa_service_test.go).

describe("DENOMINACOES — tabela canônica W1 (BR-CXA-014)", () => {
  const expected: Record<string, number> = {
    c100: 10000,
    c50: 5000,
    c20: 2000,
    c10: 1000,
    c5: 500,
    c2: 200,
    c1: 100,
    c025: 25,
    c010: 10,
    c005: 5,
  };

  it("tem exatamente 10 denominações", () => {
    expect(DENOMINACOES).toHaveLength(10);
  });

  it.each(DENOMINACOES)("$key = $centavos centavos", ({ key, centavos }) => {
    expect(centavos).toBe(expected[key]);
  });
});

// ─── totalConta ────────────────────────────────────────────────────────────────

describe("totalConta", () => {
  const zero: ContaDenominacoes = {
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

  it("todos-zero retorna 0 (≠ não-contado)", () => {
    expect(totalConta(zero)).toBe(0);
  });

  it("1×c100 = 10000 centavos", () => {
    expect(totalConta({ ...zero, c100: 1 })).toBe(10000);
  });

  it("1×c50 = 5000 centavos", () => {
    expect(totalConta({ ...zero, c50: 1 })).toBe(5000);
  });

  it("1×c005 = 5 centavos", () => {
    expect(totalConta({ ...zero, c005: 1 })).toBe(5);
  });

  it("combinação: 1×$20 + 2×$1 + 3×$0.25 = 2275 centavos", () => {
    expect(totalConta({ ...zero, c20: 1, c1: 2, c025: 3 })).toBe(2275);
  });
});

// ─── somaDinheiro ──────────────────────────────────────────────────────────────

describe("somaDinheiro", () => {
  it("lista vazia retorna 0", () => {
    expect(somaDinheiro([])).toBe(0);
  });

  it("ignora pagamentos square e etransfer", () => {
    expect(
      somaDinheiro([
        { payments: [{ method: "square", amount: 5000 }] },
        { payments: [{ method: "etransfer", amount: 3000 }] },
      ]),
    ).toBe(0);
  });

  it("soma só os pagamentos em dinheiro", () => {
    expect(
      somaDinheiro([
        {
          payments: [
            { method: "dinheiro", amount: 1000 },
            { method: "square", amount: 500 },
          ],
        },
        {
          payments: [
            { method: "dinheiro", amount: 2000 },
            { method: "etransfer", amount: 800 },
          ],
        },
      ]),
    ).toBe(3000); // 1000 + 2000
  });

  it("reserva sem pagamentos contribui 0", () => {
    expect(somaDinheiro([{ payments: [] }])).toBe(0);
  });
});

// ─── calcularDiferenca ─────────────────────────────────────────────────────────
// Dois modos: incluiInicial=true (BR-CXA-015 original) e incluiInicial=false (BR-ALM-CXA-018 / AD-035).

describe("calcularDiferenca", () => {
  const zero: ContaDenominacoes = {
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

  // ── Modo "inclui inicial" (incluiInicial=true) — comportamento original ─────

  describe("incluiInicial=true (fórmula original: final−inicial−Σdinheiro)", () => {
    it("completo=false quando inicial é null", () => {
      const r = calcularDiferenca({
        inicial: null,
        final: { ...zero, c20: 5 },
        somaDinheiroCents: 1000,
        somaComprasCents: 0,
        incluiInicial: true,
      });
      expect(r.completo).toBe(false);
    });

    it("completo=false quando final é null", () => {
      const r = calcularDiferenca({
        inicial: { ...zero, c20: 5 },
        final: null,
        somaDinheiroCents: 1000,
        somaComprasCents: 0,
        incluiInicial: true,
      });
      expect(r.completo).toBe(false);
    });

    it("completo=false quando ambos são null", () => {
      const r = calcularDiferenca({
        inicial: null,
        final: null,
        somaDinheiroCents: 0,
        somaComprasCents: 0,
        incluiInicial: true,
      });
      expect(r.completo).toBe(false);
    });

    it("confere quando Diferença = 0 (final−inicial=Σdinheiro)", () => {
      // inicial $0; final $20; Σ dinheiro $20 → Diferença = 0
      const r = calcularDiferenca({
        inicial: { ...zero },
        final: { ...zero, c20: 1 },
        somaDinheiroCents: 2000,
        somaComprasCents: 0,
        incluiInicial: true,
      });
      expect(r.completo).toBe(true);
      expect(r.valor).toBe(0);
      expect(r.direcao).toBe("confere");
    });

    it("sobra quando variação física > Σ dinheiro", () => {
      // inicial $0; final $30; Σ dinheiro $20 → sobra $10
      const r = calcularDiferenca({
        inicial: { ...zero },
        final: { ...zero, c20: 1, c10: 1 }, // $30
        somaDinheiroCents: 2000,
        somaComprasCents: 0,
        incluiInicial: true,
      });
      expect(r.completo).toBe(true);
      expect(r.valor).toBe(1000); // $10 em centavos
      expect(r.direcao).toBe("sobra");
    });

    it("falta quando variação física < Σ dinheiro", () => {
      // inicial $0; final $10; Σ dinheiro $20 → falta $10
      const r = calcularDiferenca({
        inicial: { ...zero },
        final: { ...zero, c10: 1 }, // $10
        somaDinheiroCents: 2000,
        somaComprasCents: 0,
        incluiInicial: true,
      });
      expect(r.completo).toBe(true);
      expect(r.valor).toBe(-1000); // −$10 em centavos
      expect(r.direcao).toBe("falta");
    });

    it("esperado = total final − total inicial", () => {
      // inicial $50 (1×c50); final $70 (1×c50 + 1×c20); esperado = $20
      const r = calcularDiferenca({
        inicial: { ...zero, c50: 1 },
        final: { ...zero, c50: 1, c20: 1 },
        somaDinheiroCents: 0,
        somaComprasCents: 0,
        incluiInicial: true,
      });
      expect(r.esperado).toBe(2000); // $20 em centavos
      expect(r.somaDinheiroCents).toBe(0);
    });

    it("somaDinheiroCents propagado no resultado (ambos null)", () => {
      const r = calcularDiferenca({
        inicial: null,
        final: null,
        somaDinheiroCents: 4500,
        somaComprasCents: 0,
        incluiInicial: true,
      });
      expect(r.somaDinheiroCents).toBe(4500);
    });
  });

  // ── Modo "não inclui inicial" (incluiInicial=false) — BR-ALM-CXA-018/AD-035 ─

  describe("incluiInicial=false (fórmula nova: final−Σdinheiro)", () => {
    it("completo=true com só final (inicial null) — diferencial do modo", () => {
      // inicial null + final $30 + Σ dinheiro $20 → Diferença = $10 (sobra)
      const r = calcularDiferenca({
        inicial: null,
        final: { ...zero, c20: 1, c10: 1 }, // $30
        somaDinheiroCents: 2000,
        somaComprasCents: 0,
        incluiInicial: false,
      });
      expect(r.completo).toBe(true);
      expect(r.esperado).toBe(3000); // total final = $30
      expect(r.valor).toBe(1000); // $30 − $20 = $10
      expect(r.direcao).toBe("sobra");
    });

    it("completo=false quando final é null (único exigido no modo não-inclui)", () => {
      const r = calcularDiferenca({
        inicial: { ...zero, c20: 3 },
        final: null,
        somaDinheiroCents: 0,
        somaComprasCents: 0,
        incluiInicial: false,
      });
      expect(r.completo).toBe(false);
    });

    it("completo=false quando ambos são null", () => {
      const r = calcularDiferenca({
        inicial: null,
        final: null,
        somaDinheiroCents: 0,
        somaComprasCents: 0,
        incluiInicial: false,
      });
      expect(r.completo).toBe(false);
    });

    it("confere quando final = Σ dinheiro (inicial ignorado)", () => {
      // inicial $50 (irrelevante); final $25; Σ dinheiro $25 → Diferença = 0
      const r = calcularDiferenca({
        inicial: { ...zero, c50: 1 }, // $50 — não deve entrar no cálculo
        final: { ...zero, c20: 1, c5: 1 }, // $25
        somaDinheiroCents: 2500,
        somaComprasCents: 0,
        incluiInicial: false,
      });
      expect(r.completo).toBe(true);
      expect(r.esperado).toBe(2500); // total final, sem subtrair inicial
      expect(r.valor).toBe(0);
      expect(r.direcao).toBe("confere");
    });

    it("falta quando final < Σ dinheiro", () => {
      // final $20; Σ dinheiro $25 → falta $5
      const r = calcularDiferenca({
        inicial: null,
        final: { ...zero, c20: 1 }, // $20
        somaDinheiroCents: 2500,
        somaComprasCents: 0,
        incluiInicial: false,
      });
      expect(r.completo).toBe(true);
      expect(r.valor).toBe(-500); // −$5
      expect(r.direcao).toBe("falta");
    });

    it("inicial presente mas ignorado no cálculo do esperado", () => {
      // inicial $100 (1×c100); final $30; esperado deve ser $30, não $30−$100
      const r = calcularDiferenca({
        inicial: { ...zero, c100: 1 }, // $100
        final: { ...zero, c20: 1, c10: 1 }, // $30
        somaDinheiroCents: 0,
        somaComprasCents: 0,
        incluiInicial: false,
      });
      expect(r.esperado).toBe(3000); // totalConta(final) = $30
      expect(r.valor).toBe(3000); // $30 − $0 dinheiro = sobra
    });

    it("somaDinheiroCents propagado no resultado (final null)", () => {
      const r = calcularDiferenca({
        inicial: null,
        final: null,
        somaDinheiroCents: 3300,
        somaComprasCents: 0,
        incluiInicial: false,
      });
      expect(r.somaDinheiroCents).toBe(3300);
    });
  });
});

describe("calcularDiferenca — compras de emergência (lancamento-almoco D5)", () => {
  const z: ContaDenominacoes = {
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
  const final = { ...z, c20: 5 }; // $100
  it("compras = 0 dá o mesmo valor de antes, nas duas variantes", () => {
    const base = { inicial: { ...z, c20: 1 }, final, somaDinheiroCents: 3000 };
    expect(
      calcularDiferenca({ ...base, somaComprasCents: 0, incluiInicial: false })
        .valor,
    ).toBe(7000);
    expect(
      calcularDiferenca({ ...base, somaComprasCents: 0, incluiInicial: true })
        .valor,
    ).toBe(5000);
  });
  it("compras somam à Diferença e voltam no resultado", () => {
    const r = calcularDiferenca({
      inicial: null,
      final,
      somaDinheiroCents: 3000,
      somaComprasCents: 1200,
      incluiInicial: false,
    });
    expect(r.valor).toBe(7000 + 1200);
    expect(r.somaComprasCents).toBe(1200);
    const r2 = calcularDiferenca({
      inicial: { ...z, c20: 1 },
      final,
      somaDinheiroCents: 3000,
      somaComprasCents: 1200,
      incluiInicial: true,
    });
    expect(r2.valor).toBe(5000 + 1200);
  });
});
