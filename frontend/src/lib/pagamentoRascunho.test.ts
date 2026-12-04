import { describe, it, expect } from "vitest";
import {
  RASCUNHO_PAGAMENTO_VAZIO,
  pagamentosDoRascunho,
  rascunhoPagamentoValido,
  rascunhoPagamentoSujo,
} from "./pagamentoRascunho";

const r = (d = "", s = "", e = "") => ({
  dinheiro: d,
  square: s,
  etransfer: e,
});

describe("pagamentoRascunho", () => {
  it("vazio: sem pagamentos, válido, não sujo", () => {
    expect(pagamentosDoRascunho(RASCUNHO_PAGAMENTO_VAZIO)).toEqual([]);
    expect(rascunhoPagamentoValido(RASCUNHO_PAGAMENTO_VAZIO)).toBe(true);
    expect(rascunhoPagamentoSujo(RASCUNHO_PAGAMENTO_VAZIO)).toBe(false);
  });
  it('"10" em dinheiro → 1000, sujo', () => {
    expect(pagamentosDoRascunho(r("10"))).toEqual([
      { method: "dinheiro", amount: 1000 },
    ]);
    expect(rascunhoPagamentoValido(r("10"))).toBe(true);
    expect(rascunhoPagamentoSujo(r("10"))).toBe(true);
  });
  it('"abc" e "0" são inválidos', () => {
    expect(rascunhoPagamentoValido(r("abc"))).toBe(false);
    expect(rascunhoPagamentoValido(r("0"))).toBe(false);
    expect(rascunhoPagamentoValido(r("", "-2"))).toBe(false);
  });
  it("três métodos na ordem fixa", () => {
    expect(pagamentosDoRascunho(r("1", "2.50", "3"))).toEqual([
      { method: "dinheiro", amount: 100 },
      { method: "square", amount: 250 },
      { method: "etransfer", amount: 300 },
    ]);
  });
});
