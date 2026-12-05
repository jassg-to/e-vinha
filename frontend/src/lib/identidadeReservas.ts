/**
 * identidadeReservas.ts — dono único da resolução de identidade de reserva
 * no SPA (P11, vínculo obrigatório no Almoço).
 *
 * Com name/contact deixando de ser persistidos no documento Firestore
 * (join no backend), as duas telas do Almoço que consomem `onSnapshot`
 * (Caixa, folha de takeout) precisam resolver identidade por HTTP —
 * `pessoaId` continua vindo ao vivo pelo snapshot, mas name/contact vêm de
 * uma chamada separada (Architect.md §Abordagem 6, decisão da dona
 * 2026-08-18: "pessoaId ao vivo, identidade por HTTP").
 *
 * Módulo puro/injetado: mora em src/lib/** porque é o único diretório que o
 * coverage do Vitest enxerga (testing.md §6), e nada aqui importa `$lib/api`
 * diretamente — o fetcher é injetado em resolverIdentidades, senão o Vitest
 * precisaria de mock de módulo.
 */

import type { Reserva } from "$lib/types";
import type { RawReserva } from "$lib/realtime/reservas";

/** Shape resolvido de identidade — o que name/contact deixam de ser no documento. */
export interface IdentidadePessoa {
  name: string;
  contact: string;
}

/**
 * Dono único do texto "(pessoa não encontrada)" no SPA. Mesmo texto do
 * `orfaoPlaceholder` do backend (reserva_service.go) — consumido pelo Caixa,
 * pela folha de takeout e por VinculoPessoaControl (que passa a importar
 * daqui em vez de declarar o seu próprio, P11 Passo 26).
 */
export const PLACEHOLDER_IDENTIDADE_AUSENTE = "(pessoa não encontrada)";

/**
 * Rótulo fixo do walk-in anônimo (lancamento-almoco D1) nas telas que mostram nome:
 * Reservas, Folha de takeout e Relatório financeiro. O Caixa mostra a idade relativa.
 */
export const ROTULO_ANONIMO = "Walk-in anônimo";

/**
 * semearDeReservas extrai pessoaId → identidade de uma resposta de
 * api.listReservas — aquecimento em lote do cache: o backend já entrega
 * name/contact resolvidos na listagem, então não há chamada HTTP nova aqui,
 * só reindexação por pessoaId.
 */
export function semearDeReservas(
  reservas: Reserva[],
): Record<string, IdentidadePessoa> {
  const cache: Record<string, IdentidadePessoa> = {};
  for (const r of reservas) {
    if (r.pessoaId === "") continue;
    cache[r.pessoaId] = { name: r.name, contact: r.contact };
  }
  return cache;
}

/**
 * idsNaoResolvidos devolve os pessoaId distintos (não-vazios) de `raws` que
 * ainda não estão em `cache` — dedup para não pedir o mesmo id duas vezes no
 * mesmo lote.
 */
export function idsNaoResolvidos(
  raws: { pessoaId: string }[],
  cache: Record<string, IdentidadePessoa>,
): string[] {
  const vistos = new Set<string>();
  const faltando: string[] = [];
  for (const r of raws) {
    const id = r.pessoaId;
    if (id === "" || vistos.has(id) || id in cache) continue;
    vistos.add(id);
    faltando.push(id);
  }
  return faltando;
}

/**
 * resolverIdentidades busca cada id em `ids` via o fetcher injetado
 * (tipicamente api.getPessoa) e devolve um mapa pessoaId → identidade só com
 * os que resolveram ou deram 404.
 *
 * Cache negativo: um id que devolve 404 entra no mapa com o placeholder —
 * assim `idsNaoResolvidos` para de pedi-lo de novo a cada snapshot (id órfão
 * não é re-tentado na sessão, Architect §Risco 7). Outros erros (rede, 5xx)
 * NÃO entram no mapa — ficam para o próximo ciclo tentar de novo, porque são
 * transitórios por natureza.
 */
export async function resolverIdentidades(
  ids: string[],
  buscar: (id: string) => Promise<{ name: string; contact: string }>,
): Promise<Record<string, IdentidadePessoa>> {
  const resultado: Record<string, IdentidadePessoa> = {};
  await Promise.all(
    ids.map(async (id) => {
      try {
        const detalhe = await buscar(id);
        resultado[id] = { name: detalhe.name, contact: detalhe.contact };
      } catch (e: unknown) {
        const status = (e as { status?: number }).status;
        if (status === 404) {
          resultado[id] = {
            name: PLACEHOLDER_IDENTIDADE_AUSENTE,
            contact: "",
          };
        }
        // erro não-404: id fica de fora do mapa — idsNaoResolvidos volta a
        // pedi-lo no próximo ciclo.
      }
    }),
  );
  return resultado;
}

/**
 * idsFalhados devolve, dentre `tentados`, os ids que NÃO ganharam entrada em
 * `resolvidos` — ou seja, os que bateram em erro transitório (rede, 5xx) em
 * resolverIdentidades e por isso ficaram de fora do mapa retornado (ver
 * doc-comment de resolverIdentidades). Sucesso e 404 sempre entram no mapa
 * (cache positivo/negativo), então só sobra aqui quem falhou de verdade.
 *
 * Consumido pelo dono do Set de dedup (Caixa, folha de takeout): o
 * chamador deve remover esses ids do próprio controle de "já requisitado"
 * para reabrir a porta de retry no próximo ciclo — sem isso, uma falha
 * transitória marca o id como resolvido para sempre (EvalReport P11, F1).
 */
export function idsFalhados(
  tentados: string[],
  resolvidos: Record<string, IdentidadePessoa>,
): string[] {
  return tentados.filter((id) => !(id in resolvidos));
}

/**
 * aplicarIdentidade preenche name/contact de cada raw a partir do cache.
 * id ainda não resolvido (não está no cache) → "" nos dois — nunca um valor
 * antigo plausível.
 *
 * O retorno NÃO é Reserva[] (R1-B1 do Architect.md): Reserva.aPagar é
 * obrigatório (types.ts) e é derivado de computeAPagarReserva(r, evento) —
 * informação que este módulo puro não tem e não deve ter. Quem acrescenta
 * aPagar continua sendo o $derived de `linhas` do Caixa, como hoje.
 */
export function aplicarIdentidade(
  raws: RawReserva[],
  cache: Record<string, IdentidadePessoa>,
): Omit<Reserva, "aPagar">[] {
  return raws.map((r) => {
    // Anônimo (D1): identidade vazia sem consultar o cache; o rótulo é da tela.
    if (r.anonimo) return { ...r, name: "", contact: "" };
    const identidade = cache[r.pessoaId];
    return {
      ...r,
      name: identidade?.name ?? "",
      contact: identidade?.contact ?? "",
    };
  });
}
