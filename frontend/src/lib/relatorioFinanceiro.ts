/**
 * relatorioFinanceiro.ts — lógica pura do relatório financeiro do Almoço
 * (conferência pós-evento). Sem Svelte e sem API: testável em Vitest.
 *
 * Uma fonte da verdade por número (sem fórmula própria):
 * - A pagar vem de `Reserva.aPagar` (backend, BR-ALM-RSV-009);
 * - o critério de pendência é o filtro "Não pagos" do Caixa (`filterByStatus`);
 * - Σ dinheiro e Diferença usam `somaDinheiro`/`calcularDiferenca` (`fundoCaixa`),
 *   as mesmas funções do FundoCaixaPanel.
 *
 * Regras: BR-ALM-CXA-019..023.
 */

import { filterByStatus } from "$lib/caixaTable";
import {
  calcularDiferenca,
  somaDinheiro,
  totalConta,
  type ResultadoDiferenca,
} from "$lib/fundoCaixa";
import { formatCAD, formatHoraBR } from "$lib/format";
import { ROTULO_ANONIMO } from "$lib/identidadeReservas";
import type { Compra, Evento, Payment, Reserva } from "$lib/types";
import { somaCompras } from "$lib/compras";

/** Ordem fixa das formas de pagamento (BR-ALM-RSV-011). */
export const FORMAS = ["dinheiro", "square", "etransfer"] as const;

export const ROTULO_FORMA: Record<Payment["method"], string> = {
  dinheiro: "Dinheiro",
  square: "Square",
  etransfer: "E-transfer",
};

export interface LinhaPagamento {
  /** `${reservaId}:${indice}` — chave estável (uma linha por pagamento). */
  chave: string;
  nome: string;
  /** Centavos CAD. */
  valor: number;
  forma: Payment["method"];
  rotuloForma: string;
}

export interface SecaoPagamento {
  forma: Payment["method"];
  rotulo: string;
  linhas: LinhaPagamento[];
  /** Soma inteira (centavos) das linhas da seção. */
  subtotal: number;
  quantidade: number;
}

export interface LinhaPendencia {
  chave: string;
  nome: string;
  telefone: string;
  /** Centavos CAD, sempre > 0. */
  aPagar: number;
  chegou: boolean;
}

export interface ResumoFundo {
  /** Total da contagem em centavos; null = não contado (BR-ALM-CXA-013), nunca 0. */
  inicial: number | null;
  final: number | null;
  incluiInicial: boolean;
  somaDinheiroCents: number;
  /** Σ compras de emergência (centavos, D5). */
  somaComprasCents: number;
  diferenca: ResultadoDiferenca;
}

const COLLATOR = "pt-BR";

/**
 * eventoPadrao devolve o evento de maior `date` com `date <= hojeISO`, ou null
 * se não houver nenhum. `hojeISO` é injetado para o teste ser determinístico.
 */
export function eventoPadrao(
  eventos: ReadonlyArray<Evento>,
  hojeISO: string,
): Evento | null {
  let melhor: Evento | null = null;
  for (const e of eventos) {
    if (e.date > hojeISO) continue;
    if (melhor === null || e.date > melhor.date) melhor = e;
  }
  return melhor;
}

/**
 * Nome da linha no relatório: o da pessoa, ou "Walk-in anônimo · HH:mm" (hora de criação,
 * Toronto 24h) para o anônimo, para a conferência distinguir as linhas (D1).
 */
export function nomeNoRelatorio(
  r: Pick<Reserva, "name" | "anonimo" | "createdAt">,
): string {
  if (!r.anonimo) return r.name;
  return `${ROTULO_ANONIMO} · ${formatHoraBR(new Date(r.createdAt))}`;
}

type ChaveOrdem = {
  nome: string;
  id: string;
  indice: number;
  anonimo?: boolean;
  createdAt?: string;
};

/**
 * Comparador por nome (pt-BR) com desempate determinístico por id e índice. Nomeados
 * primeiro; anônimos depois, por createdAt crescente (D1).
 */
function compararNome(a: ChaveOrdem, b: ChaveOrdem): number {
  const aAnon = a.anonimo === true;
  const bAnon = b.anonimo === true;
  if (aAnon !== bAnon) return aAnon ? 1 : -1;
  if (aAnon) {
    const c = (a.createdAt ?? "").localeCompare(b.createdAt ?? "");
    if (c !== 0) return c;
    return a.id.localeCompare(b.id) || a.indice - b.indice;
  }
  return (
    a.nome.localeCompare(b.nome, COLLATOR) ||
    a.id.localeCompare(b.id) ||
    a.indice - b.indice
  );
}

/**
 * secoesPagamento devolve sempre 3 seções (ordem de FORMAS); cada pagamento
 * gera uma linha, ordenadas por nome.
 */
export function secoesPagamento(
  reservas: ReadonlyArray<Reserva>,
): SecaoPagamento[] {
  return FORMAS.map((forma) => {
    const itens: Array<{
      linha: LinhaPagamento;
      id: string;
      indice: number;
      anonimo: boolean;
      createdAt: string;
    }> = [];
    for (const r of reservas) {
      r.payments.forEach((p, indice) => {
        if (p.method !== forma) return;
        itens.push({
          id: r.id,
          indice,
          anonimo: r.anonimo === true,
          createdAt: r.createdAt,
          linha: {
            chave: `${r.id}:${indice}`,
            nome: nomeNoRelatorio(r),
            valor: p.amount,
            forma,
            rotuloForma: ROTULO_FORMA[forma],
          },
        });
      });
    }
    itens.sort((a, b) =>
      compararNome(
        {
          nome: a.linha.nome,
          id: a.id,
          indice: a.indice,
          anonimo: a.anonimo,
          createdAt: a.createdAt,
        },
        {
          nome: b.linha.nome,
          id: b.id,
          indice: b.indice,
          anonimo: b.anonimo,
          createdAt: b.createdAt,
        },
      ),
    );
    const linhas = itens.map((i) => i.linha);
    return {
      forma,
      rotulo: ROTULO_FORMA[forma],
      linhas,
      subtotal: linhas.reduce((s, l) => s + l.valor, 0),
      quantidade: linhas.length,
    };
  });
}

/** Total geral recebido = Σ subtotais (não inclui pendências — N3). */
export function totalRecebido(secoes: ReadonlyArray<SecaoPagamento>): number {
  return secoes.reduce((s, sec) => s + sec.subtotal, 0);
}

/** Reservas com A pagar > 0 (mesmo predicado do filtro "Não pagos" do Caixa). */
export function pendencias(reservas: ReadonlyArray<Reserva>): {
  linhas: LinhaPendencia[];
  total: number;
} {
  const linhas = filterByStatus([...reservas], "nao-pagos")
    .sort((a, b) =>
      compararNome(
        {
          nome: a.name,
          id: a.id,
          indice: 0,
          anonimo: a.anonimo,
          createdAt: a.createdAt,
        },
        {
          nome: b.name,
          id: b.id,
          indice: 0,
          anonimo: b.anonimo,
          createdAt: b.createdAt,
        },
      ),
    )
    .map((r) => ({
      chave: r.id,
      nome: nomeNoRelatorio(r),
      telefone: r.contact,
      aPagar: r.aPagar,
      chegou: r.checkedInAt !== null,
    }));
  return { linhas, total: linhas.reduce((s, l) => s + l.aPagar, 0) };
}

/** Bloco de fundo de caixa: só exibe o que o Caixa já calcula (BR-ALM-CXA-015/018). */
export function resumoFundo(
  evento: Evento,
  reservas: ReadonlyArray<Reserva>,
  compras: ReadonlyArray<Compra>,
): ResumoFundo {
  const incluiInicial = evento.fundoFinalIncluiInicial === true;
  const soma = somaDinheiro([...reservas]);
  const somaComprasCents = somaCompras(compras);
  return {
    inicial:
      evento.fundoCaixaInicial === null ||
      evento.fundoCaixaInicial === undefined
        ? null
        : totalConta(evento.fundoCaixaInicial),
    final:
      evento.fundoCaixaFinal === null || evento.fundoCaixaFinal === undefined
        ? null
        : totalConta(evento.fundoCaixaFinal),
    incluiInicial,
    somaDinheiroCents: soma,
    somaComprasCents,
    diferenca: calcularDiferenca({
      inicial: evento.fundoCaixaInicial ?? null,
      final: evento.fundoCaixaFinal ?? null,
      somaDinheiroCents: soma,
      somaComprasCents,
      incluiInicial,
    }),
  };
}

/**
 * rotuloDiferenca devolve o texto da Diferença no vocabulário do
 * FundoCaixaPanel. Símbolo + texto carregam o significado (preto e branco).
 * Contagem ausente nunca vira "$0.00".
 */
export function rotuloDiferenca(resumo: ResumoFundo): {
  texto: string;
  estado: "confere" | "atencao";
} {
  const d = resumo.diferenca;
  if (!d.completo) {
    const falta =
      resumo.incluiInicial && resumo.inicial === null
        ? "fundo inicial não contado"
        : "fundo final não contado";
    return { texto: `⚠ Diferença indisponível — ${falta}.`, estado: "atencao" };
  }
  if (d.direcao === "confere") {
    return { texto: `✓ Confere — ${formatCAD(0)}`, estado: "confere" };
  }
  const simbolo = d.direcao === "sobra" ? "▲ Sobra" : "▼ Falta";
  return {
    texto: `${simbolo} ${formatCAD(Math.abs(d.valor))}`,
    estado: "atencao",
  };
}

export interface LinhaCompra {
  chave: string;
  descricao: string;
  /** Centavos CAD. */
  valor: number;
}

/** Bloco "Compras de emergência" da seção Dinheiro (D5): linhas na ordem de createdAt e o total. */
export function secaoCompras(compras: ReadonlyArray<Compra>): {
  linhas: LinhaCompra[];
  total: number;
} {
  const linhas = [...compras]
    .sort(
      (a, b) =>
        a.createdAt.localeCompare(b.createdAt) || a.id.localeCompare(b.id),
    )
    .map((c) => ({ chave: c.id, descricao: c.descricao, valor: c.valor }));
  return { linhas, total: somaCompras(compras) };
}
