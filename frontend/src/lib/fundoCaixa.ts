/**
 * fundoCaixa.ts — Lógica pura para conciliação de caixa.
 *
 * Módulo sem efeitos colaterais: totais, soma de dinheiro, Diferença.
 * Testável em Vitest sem DOM.
 *
 * Tabela canônica denominação→centavos (W1, espelhada em Go ContaDenominacoes.Total()):
 *   c100=10000  c50=5000  c20=2000  c10=1000  c5=500
 *   c2=200  c1=100  c025=25  c010=10  c005=5
 * Não há penny ($0.01) — retirado de circulação no CAD.
 */

import type { ContaDenominacoes, Payment } from "$lib/types";

// Tabela canônica denominação→centavos. Ordem desc (maior primeiro — BR-CXA-014/W1).
// Testes em fundoCaixa.test.ts verificam os 10 valores para travar divergência.
export const DENOMINACOES: ReadonlyArray<{
  key: keyof ContaDenominacoes;
  label: string;
  centavos: number;
}> = [
  { key: "c100", label: "$100", centavos: 10000 },
  { key: "c50", label: "$50", centavos: 5000 },
  { key: "c20", label: "$20", centavos: 2000 },
  { key: "c10", label: "$10", centavos: 1000 },
  { key: "c5", label: "$5", centavos: 500 },
  { key: "c2", label: "$2", centavos: 200 },
  { key: "c1", label: "$1", centavos: 100 },
  { key: "c025", label: "$0.25", centavos: 25 },
  { key: "c010", label: "$0.10", centavos: 10 },
  { key: "c005", label: "$0.05", centavos: 5 },
] as const;

/**
 * totalConta retorna o valor total de uma ContaDenominacoes em centavos CAD.
 * Usa a tabela canônica W1 — BR-CXA-014.
 */
export function totalConta(c: ContaDenominacoes): number {
  return DENOMINACOES.reduce((acc, d) => acc + c[d.key] * d.centavos, 0);
}

/**
 * somaDinheiro retorna a soma de todos os pagamentos com method="dinheiro"
 * das reservas fornecidas, em centavos CAD — BR-CXA-015.
 * Square e e-transfer são ignorados por definição do BR.
 * Aceita qualquer objeto com campo `payments: Payment[]` para ser tipável
 * com o estado local da page (RawReserva), sem depender do tipo completo de Reserva.
 */
export function somaDinheiro(
  reservas: ReadonlyArray<{ payments: Payment[] }>,
): number {
  return reservas.reduce((total, r) => {
    return (
      total +
      r.payments
        .filter((p) => p.method === "dinheiro")
        .reduce((s, p) => s + p.amount, 0)
    );
  }, 0);
}

/** Direção da Diferença do caixa. */
export type DirecaoDiferenca = "sobra" | "falta" | "confere";

/** Resultado de calcularDiferenca. */
export interface ResultadoDiferenca {
  /** Diferença em centavos. Pode ser negativo. */
  valor: number;
  /**
   * Variação física esperada em centavos.
   * - incluiInicial=true:  total final − total inicial
   * - incluiInicial=false: total final (inicial não entra no cálculo — AD-035)
   */
  esperado: number;
  /** Σ pagamentos em dinheiro em centavos. */
  somaDinheiroCents: number;
  /** Σ compras de emergência em centavos (lancamento-almoco D5); 0 quando não há. */
  somaComprasCents: number;
  /**
   * completo = true quando as contagens exigidas pela flag estão presentes.
   * - incluiInicial=true:  exige inicial E final.
   * - incluiInicial=false: exige apenas final (AD-035/R-C).
   * false = Diferença parcial/indisponível — não exibir como $0,00 real.
   */
  completo: boolean;
  /** Direção da Diferença (só significativa quando completo = true). */
  direcao: DirecaoDiferenca;
}

/**
 * calcularDiferenca computa a Diferença do caixa conforme a flag `incluiInicial` (AD-035):
 *
 * - incluiInicial=true  (BR-CXA-015 original):
 *     Diferença = (total final − total inicial) − Σ dinheiro
 *     completo exige inicial E final.
 *
 * - incluiInicial=false (default/ausente — BR-ALM-CXA-018):
 *     Diferença = total final − Σ dinheiro
 *     completo exige apenas final; inicial pode ser null.
 *
 * Nunca trata contagem ausente como $0,00 — invariante central do módulo (BR-CXA-013).
 */
export function calcularDiferenca(args: {
  inicial: ContaDenominacoes | null;
  final: ContaDenominacoes | null;
  somaDinheiroCents: number;
  /**
   * Compras de emergência pagas com dinheiro do fundo (D5). OBRIGATÓRIO de propósito: o
   * compilador aponta todo chamador (FundoCaixaPanel, resumoFundo). Com 0 o valor é idêntico
   * ao de antes. Fórmula nas duas variantes: valor = esperado − somaDinheiro + somaCompras.
   */
  somaComprasCents: number;
  incluiInicial: boolean;
}): ResultadoDiferenca {
  const { inicial, final, somaDinheiroCents, somaComprasCents, incluiInicial } =
    args;

  if (incluiInicial) {
    // Modo "inclui": exige ambas as contagens (comportamento original).
    const completo = inicial !== null && final !== null;
    if (!completo) {
      return {
        valor: 0,
        esperado: 0,
        somaDinheiroCents,
        somaComprasCents,
        completo: false,
        direcao: "confere",
      };
    }
    const esperado = totalConta(final) - totalConta(inicial);
    const valor = esperado - somaDinheiroCents + somaComprasCents;
    return {
      valor,
      esperado,
      somaDinheiroCents,
      somaComprasCents,
      completo: true,
      direcao: direcaoValor(valor),
    };
  } else {
    // Modo "não inclui" (default): só o final é exigido; inicial é ignorado no cálculo.
    const completo = final !== null;
    if (!completo) {
      return {
        valor: 0,
        esperado: 0,
        somaDinheiroCents,
        somaComprasCents,
        completo: false,
        direcao: "confere",
      };
    }
    const esperado = totalConta(final);
    const valor = esperado - somaDinheiroCents + somaComprasCents;
    return {
      valor,
      esperado,
      somaDinheiroCents,
      somaComprasCents,
      completo: true,
      direcao: direcaoValor(valor),
    };
  }
}

/** Classifica o sinal da Diferença. */
function direcaoValor(valor: number): DirecaoDiferenca {
  if (valor > 0) return "sobra";
  if (valor < 0) return "falta";
  return "confere";
}
