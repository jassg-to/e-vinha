import type { PessoaUsuario } from "$lib/types";

// painelRealtime.ts: funções puras do painel admin em tempo real (D10/D11,
// realtime-painel-admin). Usadas por +page.svelte pra combinar as três
// fontes que podem tocar `pessoas` (GET inicial/pós-vínculo, PATCH de
// papéis, stream) sem que uma mais velha regrida uma linha mais nova.
//
// versao ausente/undefined conta como 0 (rollback: um cliente novo contra um
// backend velho, ou um payload de teste sem o campo, sempre perde contra
// qualquer versao real) — Architect.md §Rollback.
function versaoDe(p: PessoaUsuario): number {
  return p.versao ?? 0;
}

// mesclarLista combina a lista local com uma lista recebida (GET ou
// "lista" do stream): quem está na lista vem da RECEBIDA (filiação — conta
// nova entra, pessoa que saiu sai) e na MESMA ORDEM dela; o conteúdo de
// cada linha presente nos dois lados é o de maior versao — empate (mesma
// versao) vale a recebida, nunca a local (D10).
export function mesclarLista(
  local: PessoaUsuario[],
  recebida: PessoaUsuario[],
): PessoaUsuario[] {
  const porId = new Map(local.map((p) => [p.pessoaId, p]));
  return recebida.map((linhaRecebida) => {
    const linhaLocal = porId.get(linhaRecebida.pessoaId);
    if (!linhaLocal) return linhaRecebida;
    return versaoDe(linhaLocal) > versaoDe(linhaRecebida)
      ? linhaLocal
      : linhaRecebida;
  });
}

// aplicarLinha troca a linha de mesmo pessoaId só se a nova tiver versao
// >= a atual (nunca regride); se a linha não existe localmente (pessoa
// removida da lista entre o disparo e a resposta), devolve local sem
// mudança — não insere. Usado pela resposta do PATCH de papéis e do
// vínculo/desvínculo de login.
export function aplicarLinha(
  local: PessoaUsuario[],
  linha: PessoaUsuario,
): PessoaUsuario[] {
  const idx = local.findIndex((p) => p.pessoaId === linha.pessoaId);
  if (idx === -1) return local;
  if (versaoDe(linha) < versaoDe(local[idx])) return local;
  const copia = local.slice();
  copia[idx] = linha;
  return copia;
}

// novosIds devolve os pessoaId da lista recebida ausentes de `local` — pro
// realce de "conta nova" (D11). [] quando local está vazio: a PRIMEIRA
// carga não realça nada (não há "conhecido" ainda pra comparar).
export function novosIds(
  local: PessoaUsuario[],
  recebida: PessoaUsuario[],
): string[] {
  if (local.length === 0) return [];
  const conhecidos = new Set(local.map((p) => p.pessoaId));
  return recebida
    .filter((p) => !conhecidos.has(p.pessoaId))
    .map((p) => p.pessoaId);
}
