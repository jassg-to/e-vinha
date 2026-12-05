<script lang="ts">
  // Relatório financeiro do Almoço — folha imprimível de conferência pós-evento
  // (BR-ALM-CXA-019..023). Frontend-only: carga única de api.listEventos +
  // api.listReservas (sem onSnapshot); o botão Atualizar re-busca. Toda a
  // derivação vive em $lib/relatorioFinanceiro (pura, testada em Vitest).
  //
  // Seleção do evento: `?evento=<id>` é lido UMA vez no onMount; depois a fonte
  // da verdade é o estado local `eventoId`. replaceState (shallow routing) NÃO
  // atualiza page.url, então nunca re-derivar o evento da URL (Atualizar usaria
  // o ?evento original e reverteria a escolha). replaceState só é chamado de
  // handler de evento (em DEV lança antes do router iniciar).
  import { onMount } from "svelte";
  import { replaceState } from "$app/navigation";
  import { api } from "$lib/api";
  import { formatarContato } from "$lib/contato";
  import { tituloAba } from "$lib/ambiente";
  import type { Compra, Evento, Reserva } from "$lib/types";
  import {
    todayTorontoISO,
    formatDateBR,
    formatDateTimeBR,
    formatCAD,
  } from "$lib/format";
  import {
    eventoPadrao,
    secoesPagamento,
    totalRecebido,
    pendencias,
    resumoFundo,
    rotuloDiferenca,
    secaoCompras,
  } from "$lib/relatorioFinanceiro";

  let eventos = $state<Evento[]>([]);
  let eventoId = $state<string | null>(null);
  let reservas = $state<Reserva[]>([]);
  // Compras de emergência (D5): carregadas junto das reservas, também no "Atualizar".
  let compras = $state<Compra[]>([]);
  let geradoEm = $state<Date | null>(null);
  let carregando = $state(true);
  let erro = $state(false);

  // Descarta respostas obsoletas (troca rápida no seletor ou Atualizar no meio).
  let seq = 0;
  // Só a primeira carga resolve o evento padrão; depois vale o estado.
  let primeiraCarga = true;

  let evento = $derived(eventos.find((e) => e.id === eventoId) ?? null);
  let secoes = $derived(secoesPagamento(reservas));
  let totalGeral = $derived(totalRecebido(secoes));
  let pend = $derived(pendencias(reservas));
  let fundo = $derived(evento ? resumoFundo(evento, reservas, compras) : null);
  let blocoCompras = $derived(secaoCompras(compras));
  let diferenca = $derived(fundo ? rotuloDiferenca(fundo) : null);

  function plural(n: number): string {
    return n === 1 ? "1 pagamento" : `${n} pagamentos`;
  }

  function contagem(total: number | null): string {
    return total === null ? "não contado" : formatCAD(total);
  }

  async function carregar(): Promise<void> {
    const minha = ++seq;
    carregando = true;
    erro = false;
    try {
      const lista = await api.listEventos();
      if (minha !== seq) return;
      if (primeiraCarga) {
        primeiraCarga = false;
        if (eventoId === null) {
          eventoId = eventoPadrao(lista, todayTorontoISO())?.id ?? null;
        }
      }
      const alvo = lista.find((e) => e.id === eventoId) ?? null;
      const [rs, cs] = alvo
        ? await Promise.all([
            api.listReservas(alvo.id),
            api.listCompras(alvo.id),
          ])
        : [[], []];
      if (minha !== seq) return;
      eventos = lista;
      reservas = rs;
      compras = cs;
      geradoEm = new Date();
    } catch {
      if (minha !== seq) return;
      erro = true;
    } finally {
      if (minha === seq) carregando = false;
    }
  }

  function escolherEvento(
    e: Event & { currentTarget: HTMLSelectElement },
  ): void {
    const id = e.currentTarget.value;
    if (id === "" || id === eventoId) return;
    eventoId = id;
    replaceState(`?evento=${encodeURIComponent(id)}`, {});
    reservas = [];
    compras = [];
    void carregar();
  }

  function imprimir(): void {
    window.print();
  }

  function fechar(): void {
    window.close();
  }

  onMount(() => {
    eventoId =
      new URLSearchParams(window.location.search).get("evento") || null;
    void carregar();
  });
</script>

<svelte:head>
  <title>{tituloAba("Relatório financeiro")}</title>
</svelte:head>

<div class="toolbar tela-only">
  <label class="seletor">
    <span>Evento</span>
    <select value={evento?.id ?? ""} onchange={escolherEvento}>
      <option value="" disabled>Escolha um evento</option>
      {#each eventos as e (e.id)}
        <option value={e.id}>{formatDateBR(e.date)}</option>
      {/each}
    </select>
  </label>
  <button type="button" onclick={carregar}>Atualizar</button>
  <button type="button" onclick={imprimir}>Imprimir</button>
  <button type="button" onclick={fechar}>Fechar</button>
</div>

<div class="relatorio">
  {#if carregando}
    <p class="status">Carregando…</p>
  {:else if erro}
    <p class="status">
      Não foi possível carregar o relatório. Tente Atualizar.
    </p>
  {:else if eventos.length === 0}
    <p class="status">Nenhum evento cadastrado.</p>
  {:else if eventoId === null}
    <p class="status">Escolha um evento no seletor.</p>
  {:else if !evento}
    <p class="status">Evento não encontrado. Escolha um evento no seletor.</p>
  {:else}
    <header class="cabecalho">
      <h1>Relatório financeiro</h1>
      <p class="data">{formatDateBR(evento.date)}</p>
      {#if geradoEm}
        <p class="gerado">Gerado em {formatDateTimeBR(geradoEm)}</p>
      {/if}
    </header>

    {#each secoes as sec (sec.forma)}
      <section aria-labelledby={`h-${sec.forma}`} class="secao">
        <h2 id={`h-${sec.forma}`}>{sec.rotulo}</h2>

        {#if sec.forma === "dinheiro" && fundo && diferenca}
          <section aria-labelledby="h-fundo" class="fundo">
            <h3 id="h-fundo">Fundo de caixa</h3>
            <dl>
              <div class="par">
                <dt>Fundo inicial</dt>
                <dd>{contagem(fundo.inicial)}</dd>
              </div>
              <div class="par">
                <dt>Fundo final</dt>
                <dd>{contagem(fundo.final)}</dd>
              </div>
              <div class="par">
                <dt>Σ dinheiro</dt>
                <dd>{formatCAD(fundo.somaDinheiroCents)}</dd>
              </div>
              {#if fundo.somaComprasCents > 0}
                <div class="par">
                  <dt>+ Compras de emergência</dt>
                  <dd>{formatCAD(fundo.somaComprasCents)}</dd>
                </div>
              {/if}
              <div
                class="par diferenca"
                class:atencao={diferenca.estado === "atencao"}
              >
                <dt>Diferença</dt>
                <dd>{diferenca.texto}</dd>
              </div>
            </dl>
          </section>
        {/if}

        {#if sec.forma === "dinheiro" && blocoCompras.linhas.length > 0}
          <section aria-labelledby="h-compras" class="fundo">
            <h3 id="h-compras">Compras de emergência</h3>
            <dl>
              {#each blocoCompras.linhas as c (c.chave)}
                <div class="par">
                  <dt>{c.descricao}</dt>
                  <dd>{formatCAD(c.valor)}</dd>
                </div>
              {/each}
              <div class="par">
                <dt>Total de compras</dt>
                <dd>{formatCAD(blocoCompras.total)}</dd>
              </div>
            </dl>
          </section>
        {/if}

        <div class="tabela-wrap">
          <table>
            <thead>
              <tr>
                <th class="col-nome">Nome</th>
                <th class="col-valor">Valor</th>
                <th class="col-forma">Forma</th>
                <th class="col-check">✓</th>
              </tr>
            </thead>
            <tbody>
              {#each sec.linhas as linha (linha.chave)}
                <tr>
                  <td class="col-nome">{linha.nome}</td>
                  <td class="col-valor">{formatCAD(linha.valor)}</td>
                  <td class="col-forma">{linha.rotuloForma}</td>
                  <td class="col-check"></td>
                </tr>
              {:else}
                <tr>
                  <td colspan="4" class="vazio">nenhum pagamento</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        <p class="subtotal">
          Subtotal {sec.rotulo}: <strong>{formatCAD(sec.subtotal)}</strong>
          ({plural(sec.quantidade)})
        </p>
      </section>
    {/each}

    <p class="total-geral">
      Total geral recebido: <strong>{formatCAD(totalGeral)}</strong>
    </p>

    <section aria-labelledby="h-pendencias" class="secao">
      <h2 id="h-pendencias">Pendências</h2>
      {#if pend.linhas.length === 0}
        <p class="vazio-bloco">nenhuma pendência</p>
      {:else}
        <div class="tabela-wrap">
          <table>
            <thead>
              <tr>
                <th class="col-nome">Nome</th>
                <th class="col-telefone">Telefone</th>
                <th class="col-valor">A pagar</th>
                <th class="col-chegou">Chegou?</th>
                <th class="col-check">✓</th>
              </tr>
            </thead>
            <tbody>
              {#each pend.linhas as linha (linha.chave)}
                <tr>
                  <td class="col-nome">{linha.nome}</td>
                  <td class="col-telefone">{formatarContato(linha.telefone)}</td
                  >
                  <td class="col-valor">{formatCAD(linha.aPagar)}</td>
                  <td class="col-chegou">{linha.chegou ? "Sim" : "Não"}</td>
                  <td class="col-check"></td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
      <p class="subtotal">
        Total pendente: <strong>{formatCAD(pend.total)}</strong>
      </p>
    </section>
  {/if}
</div>

<style>
  .status {
    padding: 2rem;
    text-align: center;
    color: var(--m3c-on-surface-variant);
    font: var(--m3-body-large);
  }

  .toolbar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    padding: 1rem;
  }
  .toolbar button {
    min-height: 40px;
    padding: 0 1.25rem;
    border: 1px solid var(--m3c-outline);
    border-radius: var(--m3-shape-full);
    background: transparent;
    color: var(--m3c-primary);
    font: var(--m3-label-large);
    cursor: pointer;
  }
  .seletor {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    font: var(--m3-label-large);
  }
  .seletor select {
    min-height: 40px;
    padding: 0 0.75rem;
    border: 1px solid var(--m3c-outline);
    border-radius: var(--m3-shape-small);
    background: transparent;
    color: var(--m3c-on-surface);
    font: var(--m3-body-large);
  }

  .relatorio {
    padding: 0 1rem 2rem;
  }
  .cabecalho h1 {
    margin: 0;
    font: var(--m3-headline-small);
  }
  .data {
    margin: 0.25rem 0 0;
    font: var(--m3-title-medium);
  }
  .gerado {
    margin: 0.25rem 0 1rem;
    font: var(--m3-label-medium);
    color: var(--m3c-on-surface-variant);
  }

  .secao {
    margin-top: 1.5rem;
  }
  .secao h2 {
    margin: 0 0 0.5rem;
    font: var(--m3-title-large);
  }

  .fundo {
    margin-bottom: 0.75rem;
    padding: 0.5rem 0.75rem;
    border: 1px solid var(--m3c-outline);
    break-inside: avoid;
  }
  .fundo h3 {
    margin: 0 0 0.25rem;
    font: var(--m3-title-medium);
  }
  .fundo dl {
    margin: 0;
  }
  .par {
    display: flex;
    justify-content: space-between;
    gap: 1rem;
    padding: 0.15rem 0;
  }
  .par dt,
  .par dd {
    margin: 0;
  }
  .par dd {
    font-variant-numeric: tabular-nums;
  }
  .diferenca {
    margin-top: 0.25rem;
    border-top: 1px solid var(--m3c-outline);
    font-weight: 600;
  }
  .diferenca.atencao dd {
    text-decoration: underline;
  }

  .tabela-wrap {
    overflow-x: auto;
  }
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th,
  td {
    border: 1px solid var(--m3c-outline);
    padding: 0.5rem;
    text-align: left;
    vertical-align: top;
  }
  tr {
    break-inside: avoid;
  }
  .col-valor {
    text-align: right;
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .col-telefone {
    white-space: nowrap;
  }
  .col-check {
    width: 3rem;
    text-align: center;
  }
  .vazio,
  .vazio-bloco {
    color: var(--m3c-on-surface-variant);
    font-style: italic;
  }
  .subtotal {
    margin: 0.5rem 0 0;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .total-geral {
    margin: 1.5rem 0 0;
    padding-top: 0.5rem;
    border-top: 2px solid var(--m3c-outline);
    text-align: right;
    font: var(--m3-title-large);
    font-variant-numeric: tabular-nums;
  }

  @media print {
    .tela-only {
      display: none;
    }
    .relatorio {
      color: #000;
      background: #fff;
    }
    .tabela-wrap {
      overflow: visible;
    }
    th,
    td,
    .fundo,
    .diferenca,
    .total-geral {
      border-color: #000;
    }
    .gerado,
    .vazio,
    .vazio-bloco {
      color: #000;
    }
  }
</style>
