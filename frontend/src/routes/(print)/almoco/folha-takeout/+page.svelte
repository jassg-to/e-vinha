<script lang="ts">
  // Folha de preparo de takeout — página standalone print-focused (sem AppBar).
  // Carga única (instantâneo de início de dia, não onSnapshot); o botão Atualizar
  // re-busca. Seleção do próximo evento idêntica ao Caixa (data ≥ hoje Toronto).
  import { onMount } from "svelte";
  import { api } from "$lib/api";
  import type { Evento } from "$lib/types";
  import { todayTorontoISO, formatDateBR } from "$lib/format";
  import { fetchReservasOnce, type RawReserva } from "$lib/realtime/reservas";
  import {
    totaisMarmita,
    linhasFolha,
    type TotaisMarmita,
    type LinhaFolha,
  } from "$lib/folhaTakeout";

  let evento = $state<Evento | null>(null);
  let reservas = $state<RawReserva[]>([]);
  let carregando = $state(true);
  let erro = $state(false);

  // 5 linhas em branco para pedidos aceitos no dia (CXA-011).
  const linhasBranco: number[] = Array.from({ length: 5 }, (_, i) => i);

  let totais = $derived<TotaisMarmita>(totaisMarmita(reservas));
  let linhas = $derived<LinhaFolha[]>(linhasFolha(reservas));

  async function carregar(): Promise<void> {
    carregando = true;
    erro = false;
    try {
      const eventos = await api.listEventos();
      const today = todayTorontoISO();
      // Próximo evento: data ≥ hoje (Toronto) mais próxima — igual ao Caixa.
      const proximo =
        eventos
          .filter((e) => e.date >= today)
          .sort((a, b) => a.date.localeCompare(b.date))[0] ?? null;
      evento = proximo;
      reservas = proximo ? await fetchReservasOnce(proximo.id) : [];
    } catch {
      erro = true;
    } finally {
      carregando = false;
    }
  }

  function imprimir(): void {
    window.print();
  }

  function fechar(): void {
    window.close();
  }

  onMount(carregar);
</script>

<svelte:head>
  <title>Folha de takeout</title>
</svelte:head>

{#if carregando}
  <p class="status">Carregando…</p>
{:else}
  <div class="toolbar">
    <button type="button" onclick={carregar}>Atualizar</button>
    <button type="button" onclick={imprimir}>Imprimir</button>
    <button type="button" onclick={fechar}>Fechar</button>
  </div>

  {#if erro}
    <p class="status">Não foi possível carregar a folha. Tente Atualizar.</p>
  {:else if !evento}
    <p class="status">Nenhum evento próximo encontrado.</p>
  {:else}
    <header class="folha-head">
      <h1>Folha de preparo de takeout</h1>
      <p class="data">{formatDateBR(evento.date)}</p>
      <ul class="totais">
        <li><span>Tradicional</span><strong>{totais.tradicional}</strong></li>
        <li><span>Simples</span><strong>{totais.simples}</strong></li>
        <li><span>Vegana</span><strong>{totais.vegana}</strong></li>
      </ul>
    </header>

    <table>
      <thead>
        <tr>
          <th class="col-nome">Nome</th>
          <th class="col-telefone">Telefone</th>
          <th>Tradicional</th>
          <th>Simples</th>
          <th>Vegana</th>
        </tr>
      </thead>
      <tbody>
        {#each linhas as linha (linha.id)}
          <tr>
            <td class="col-nome">{linha.name}</td>
            <td class="col-telefone">{linha.contact}</td>
            <td>{linha.tradicional}</td>
            <td>{linha.simples}</td>
            <td>{linha.vegana}</td>
          </tr>
        {/each}
        {#each linhasBranco as i (i)}
          <tr class="branco">
            <td class="col-nome"></td>
            <td class="col-telefone"></td>
            <td></td>
            <td></td>
            <td></td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
{/if}

<style>
  .status {
    padding: 2rem;
    text-align: center;
    color: var(--m3c-on-surface-variant);
    font: var(--m3-body-large);
  }

  .toolbar {
    display: flex;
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

  .folha-head {
    padding: 0 1rem;
  }
  .folha-head h1 {
    margin: 0;
    font: var(--m3-headline-small);
  }
  .data {
    margin: 0.25rem 0 0.75rem;
    font: var(--m3-title-medium);
  }
  .totais {
    display: flex;
    gap: 1.5rem;
    list-style: none;
    margin: 0 0 1rem;
    padding: 0;
  }
  .totais li {
    display: flex;
    flex-direction: column;
  }
  .totais span {
    font: var(--m3-label-medium);
    color: var(--m3c-on-surface-variant);
  }
  .totais strong {
    font: var(--m3-headline-medium);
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
  .col-nome {
    width: 32%;
  }
  .col-telefone {
    width: 18%;
    white-space: nowrap;
  }
  .branco td {
    height: 1.75rem;
  }

  @media print {
    .toolbar {
      display: none;
    }
    th,
    td {
      border-color: #000;
    }
  }
</style>
