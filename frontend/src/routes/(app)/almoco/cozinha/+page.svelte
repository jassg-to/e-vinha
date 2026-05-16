<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { Button } from "m3-svelte";
  import { goto } from "$app/navigation";
  import { api } from "$lib/api";
  import type { Evento, Produto } from "$lib/types";
  import { todayTorontoISO } from "$lib/format";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { refreshToken } from "$lib/stores/auth";
  import { subscribeReservas, type RawReserva } from "$lib/realtime/reservas";
  import { subscribeEvento } from "$lib/realtime/evento";
  import { subscribeProdutos } from "$lib/realtime/produtos";
  import {
    totaisVespera,
    naoChegaramPorTipo,
    MEAL_TYPES,
    type TipoRefeicao,
  } from "$lib/cozinhaPreparo";
  import ProdutosManager from "$lib/components/ProdutosManager.svelte";

  // ─── Estado ──────────────────────────────────────────────────────────────

  let reservas = $state<RawReserva[]>([]);
  let evento = $state<Evento | null>(null);
  let produtos = $state<Produto[]>([]);
  let carregando = $state(true);
  let erroListener = $state(false);
  let salvando = $state(false);
  let unsubscribeReservas: (() => void) | null = null;
  let unsubscribeEvento: (() => void) | null = null;
  let unsubscribeProdutos: (() => void) | null = null;

  // Inputs para "Abrir o dia"
  let abrirTrad = $state(0);
  let abrirSimp = $state(0);
  let abrirVeg = $state(0);

  // ─── Derivações ──────────────────────────────────────────────────────────

  // Gate canônico de modo (BR-ALM-CXA-003): null = véspera, número = dia.
  let modoVespera = $derived(evento?.tradicionalWalkinRemaining === null);

  let totais = $derived(totaisVespera(reservas));
  let naoChegaram = $derived(naoChegaramPorTipo(reservas));

  // ─── Lifecycle ───────────────────────────────────────────────────────────

  onMount(async () => {
    try {
      const eventos = await api.listEventos();
      const today = todayTorontoISO();
      const proximo =
        eventos
          .filter((e) => e.date >= today)
          .sort((a, b) => a.date.localeCompare(b.date))[0] ?? null;

      if (!proximo) {
        carregando = false;
        return;
      }

      iniciarListeners(proximo.id);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      carregando = false;
    }
  });

  onDestroy(() => {
    unsubscribeReservas?.();
    unsubscribeEvento?.();
    unsubscribeProdutos?.();
  });

  function iniciarListeners(eventoId: string): void {
    unsubscribeReservas?.();
    unsubscribeEvento?.();
    unsubscribeProdutos?.();
    erroListener = false;

    unsubscribeReservas = subscribeReservas(
      eventoId,
      (dados) => {
        reservas = dados;
        carregando = false;
        erroListener = false;
      },
      (err) => {
        console.error("reservas onSnapshot falhou:", err);
        snackbarStore.show({
          text: 'Erro ao receber reservas. Use "Recarregar" para tentar novamente.',
          severity: "error",
        });
        erroListener = true;
        carregando = false;
      },
    );

    unsubscribeEvento = subscribeEvento(
      eventoId,
      (dados) => {
        evento = dados;
        carregando = false;
        erroListener = false;
      },
      (err) => {
        console.error("evento onSnapshot falhou:", err);
        snackbarStore.show({
          text: 'Erro ao receber dados do evento. Use "Recarregar" para tentar novamente.',
          severity: "error",
        });
        erroListener = true;
        carregando = false;
      },
    );

    // Usar param eventoId (não evento.id): evento ainda é null neste momento,
    // pois é populado pelo callback de subscribeEvento (W4/R1, cozinha-produtos).
    unsubscribeProdutos = subscribeProdutos(
      eventoId,
      (dados) => {
        produtos = dados;
      },
      (err) => {
        console.error("produtos onSnapshot falhou:", err);
        snackbarStore.show({
          text: 'Erro ao receber produtos. Use "Recarregar" para tentar novamente.',
          severity: "error",
        });
        erroListener = true;
      },
    );
  }

  async function recarregar(): Promise<void> {
    if (!evento) return;
    carregando = true;
    try {
      await refreshToken();
      iniciarListeners(evento.id);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      carregando = false;
    }
  }

  // ─── Ações ───────────────────────────────────────────────────────────────

  async function abrirDia(): Promise<void> {
    if (!evento || salvando) return;
    salvando = true;
    try {
      await api.updatePools(evento.id, {
        tradicionalWalkinRemaining: abrirTrad,
        simplesWalkinRemaining: abrirSimp,
        veganWalkinRemaining: abrirVeg,
      });
      snackbarStore.show({ text: "Dia aberto.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      salvando = false;
    }
  }

  async function atualizarPool(
    tipo: TipoRefeicao,
    delta: number,
  ): Promise<void> {
    if (!evento || salvando) return;
    const campo = tipoParaCampo(tipo);
    const atual = evento[campo] ?? 0;
    // Snap ao próximo inteiro na direção do clique, com piso em zero (AD-032).
    // O caixa pode deixar a pool fracionária (ex.: 4.5) ou negativa (overbooking);
    // o stepper normaliza de volta a um inteiro limpo num clique.
    // "+ clique" → Math.floor(atual)+1; "− clique" → Math.ceil(atual)−1.
    // Piso em zero: a cozinha nunca envia negativo (o backend rejeitaria com 400).
    const alvo = delta > 0 ? Math.floor(atual) + 1 : Math.ceil(atual) - 1;
    const novo = Math.max(0, alvo);
    if (novo === atual) return; // no-op: já em 0 pressionando −
    salvando = true;
    try {
      await api.updatePools(evento.id, { [campo]: novo });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      salvando = false;
    }
  }

  // ─── Helpers ─────────────────────────────────────────────────────────────

  type CampoPool =
    | "tradicionalWalkinRemaining"
    | "simplesWalkinRemaining"
    | "veganWalkinRemaining";

  function tipoParaCampo(tipo: TipoRefeicao): CampoPool {
    if (tipo === "tradicional") return "tradicionalWalkinRemaining";
    if (tipo === "simples") return "simplesWalkinRemaining";
    return "veganWalkinRemaining";
  }

  function poolPorTipo(tipo: TipoRefeicao): number | null {
    if (!evento) return null;
    return evento[tipoParaCampo(tipo)];
  }

  const LABELS: Record<TipoRefeicao, string> = {
    tradicional: "Tradicional",
    simples: "Simples",
    vegana: "Vegana",
  };

  const CATS = [
    { key: "adulto" as const, label: "Adulto" },
    { key: "infantil" as const, label: "Infantil" },
    { key: "pote" as const, label: "Pote" },
    { key: "takeout-completo" as const, label: "Takeout" },
  ];
</script>

<section class="page">
  <Button variant="text" onclick={() => goto("/almoco")}
    >← Voltar ao Almoço</Button
  >

  <header class="head">
    <h1 class="headline">Cozinha</h1>
    {#if evento}
      <span class="evento-badge">{evento.date}</span>
      <span class="modo-badge" class:modo-badge--dia={!modoVespera}>
        {modoVespera ? "Véspera" : "Dia"}
      </span>
    {/if}
  </header>

  {#if erroListener}
    <div class="banner banner-erro" role="alert">
      <span class="material-symbols-outlined" aria-hidden="true">error</span>
      <span>Atualizações em tempo real interrompidas.</span>
      <Button variant="tonal" onclick={recarregar}>Recarregar</Button>
    </div>
  {/if}

  {#if carregando}
    <p class="info">Carregando...</p>
  {:else if !evento}
    <p class="info">Nenhum evento próximo encontrado.</p>
  {:else}
    <!-- Evento existe: renderizar sub-cadeia de modos + ProdutosManager (W-A/R2).
         ProdutosManager fica fora da cadeia modoVespera/{:else} para aparecer em
         ambos os modos (criar sobremesas do dia acontece na véspera). -->

    {#if modoVespera}
      <!-- ─── Modo Véspera ───────────────────────────────────────────────── -->

      <h2 class="secao-titulo">Totais do dia</h2>
      <div class="tabela-wrapper">
        <table class="tabela" aria-label="Totais por tipo e categoria">
          <thead>
            <tr>
              <th class="th th-tipo">Tipo</th>
              {#each CATS as cat (cat.key)}
                <th class="th">{cat.label}</th>
              {/each}
              <th class="th th-total">Total</th>
            </tr>
          </thead>
          <tbody>
            {#each MEAL_TYPES as tipo (tipo)}
              {@const row = totais[tipo]}
              <tr class="tr">
                <td class="td td-tipo">{LABELS[tipo]}</td>
                {#each CATS as cat (cat.key)}
                  <td class="td td-num">
                    {cat.key === "takeout-completo"
                      ? row["takeout-completo"]
                      : row[cat.key]}
                  </td>
                {/each}
                <td class="td td-total">{row.total.toFixed(1)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>

      <!-- Abrir o dia -->
      <div class="abrir-dia">
        <h2 class="secao-titulo">Abrir o dia</h2>
        <p class="info">
          Informe quantas vagas walk-in estão disponíveis por tipo.
        </p>
        <div class="abrir-inputs">
          <label class="abrir-label">
            Tradicional
            <input
              class="abrir-input"
              type="number"
              min="0"
              bind:value={abrirTrad}
              aria-label="Vagas Tradicional"
            />
          </label>
          <label class="abrir-label">
            Simples
            <input
              class="abrir-input"
              type="number"
              min="0"
              bind:value={abrirSimp}
              aria-label="Vagas Simples"
            />
          </label>
          <label class="abrir-label">
            Vegana
            <input
              class="abrir-input"
              type="number"
              min="0"
              bind:value={abrirVeg}
              aria-label="Vagas Vegana"
            />
          </label>
        </div>
        <Button variant="filled" onclick={abrirDia} disabled={salvando}>
          {salvando ? "Abrindo…" : "Abrir o dia"}
        </Button>
      </div>
    {:else}
      <!-- ─── Modo Dia ─────────────────────────────────────────────────── -->

      <h2 class="secao-titulo">Não chegaram (dine-in)</h2>
      <div class="dia-grid">
        {#each MEAL_TYPES as tipo (tipo)}
          {@const count = naoChegaram[tipo]}
          <div class="dia-card">
            <span class="dia-card-label">{LABELS[tipo]}</span>
            <span
              class="dia-card-value"
              class:dia-card-value--zero={count === 0}
            >
              {count}
            </span>
            <span class="dia-card-sub">aguardando</span>
          </div>
        {/each}
      </div>

      <h2 class="secao-titulo">Vagas walk-in</h2>
      <div class="pools-grid">
        {#each MEAL_TYPES as tipo (tipo)}
          {@const pool = poolPorTipo(tipo)}
          {@const fechado = pool === 0}
          {@const overbooking = pool !== null && pool < 0}
          <div
            class="pool-card"
            class:pool-card--fechado={fechado}
            class:pool-card--over={overbooking}
          >
            <span class="pool-label">{LABELS[tipo]}</span>
            <div class="pool-controles">
              <button
                type="button"
                class="pool-btn"
                aria-label="Reduzir vagas {LABELS[tipo]}"
                disabled={salvando || (pool ?? 0) <= 0}
                onclick={() => atualizarPool(tipo, -1)}>−</button
              >
              <span class="pool-valor">
                {pool ?? "—"}
              </span>
              <button
                type="button"
                class="pool-btn"
                aria-label="Aumentar vagas {LABELS[tipo]}"
                disabled={salvando}
                onclick={() => atualizarPool(tipo, 1)}>+</button
              >
            </div>
            {#if fechado}
              <span class="pool-status pool-status--fechado">FECHADO</span>
            {:else if overbooking}
              <span class="pool-status pool-status--over">
                <span class="material-symbols-outlined" aria-hidden="true"
                  >warning</span
                >
                Overbooking
              </span>
            {/if}
          </div>
        {/each}
      </div>
    {/if}

    <!-- ─── Produtos (visível em véspera e dia) ──────────────────────────── -->
    <ProdutosManager eventoId={evento.id} editable={true} {produtos} />
  {/if}
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
    padding-bottom: 2rem;
  }

  /* ─── Cabeçalho ─────────────────────────────────────────────────────────── */
  .head {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    flex-wrap: wrap;
  }
  .headline {
    margin: 0;
    font: var(--m3-headline-small);
    color: var(--m3c-on-surface);
  }
  .evento-badge {
    padding: 0.2rem 0.6rem;
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
    border-radius: 1rem;
    font: var(--m3-body-small);
  }
  .modo-badge {
    padding: 0.2rem 0.6rem;
    background: var(--m3c-surface-variant);
    color: var(--m3c-on-surface-variant);
    border-radius: 1rem;
    font: var(--m3-body-small);
    font-weight: 600;
  }
  .modo-badge--dia {
    background: var(--m3c-primary-container);
    color: var(--m3c-on-primary-container);
  }

  /* ─── Banner de erro ────────────────────────────────────────────────────── */
  .banner {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.75rem 1rem;
    border-radius: 0.5rem;
    font: var(--m3-body-medium);
    flex-wrap: wrap;
  }
  .banner-erro {
    background: var(--m3c-error-container);
    color: var(--m3c-on-error-container);
  }
  .banner .material-symbols-outlined {
    font-size: 20px;
    flex-shrink: 0;
  }

  /* ─── Info / vazio ──────────────────────────────────────────────────────── */
  .info {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .secao-titulo {
    margin: 0;
    font: var(--m3-title-medium);
    color: var(--m3c-on-surface);
  }

  /* ─── Tabela véspera ─────────────────────────────────────────────────────── */
  .tabela-wrapper {
    overflow-x: auto;
  }
  .tabela {
    width: 100%;
    border-collapse: collapse;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .th {
    padding: 0.5rem 0.75rem;
    text-align: right;
    font: var(--m3-label-medium);
    color: var(--m3c-on-surface-variant);
    font-weight: 600;
    border-bottom: 2px solid var(--m3c-outline-variant);
    white-space: nowrap;
  }
  .th-tipo {
    text-align: left;
  }
  .th-total {
    color: var(--m3c-primary);
  }
  .tr {
    border-bottom: 1px solid var(--m3c-outline-variant);
  }
  .td {
    padding: 0.75rem;
    vertical-align: middle;
  }
  .td-tipo {
    font-weight: 500;
  }
  .td-num {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .td-total {
    text-align: right;
    font-weight: 700;
    color: var(--m3c-primary);
    font-variant-numeric: tabular-nums;
  }

  /* ─── Abrir o dia ────────────────────────────────────────────────────────── */
  .abrir-dia {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    padding: 1rem;
    background: var(--m3c-surface-container-low, var(--m3c-surface));
    border-radius: 0.75rem;
    border: 1px solid var(--m3c-outline-variant);
  }
  .abrir-inputs {
    display: flex;
    gap: 1rem;
    flex-wrap: wrap;
  }
  .abrir-label {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
    min-width: 7rem;
  }
  .abrir-input {
    padding: 0.6rem 0.75rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.5rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-large);
    font-size: 1.25rem;
    width: 100%;
    text-align: center;
  }
  .abrir-input:focus {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 1px;
  }

  /* ─── Dia: não chegaram ──────────────────────────────────────────────────── */
  .dia-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
    gap: 0.75rem;
  }
  .dia-card {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.25rem;
    padding: 1rem 0.5rem;
    background: var(--m3c-surface-variant);
    border-radius: 0.75rem;
    text-align: center;
  }
  .dia-card-label {
    font: var(--m3-label-medium);
    color: var(--m3c-on-surface-variant);
    font-weight: 600;
  }
  .dia-card-value {
    font-size: 2.5rem;
    font-weight: 700;
    color: var(--m3c-on-surface);
    font-variant-numeric: tabular-nums;
    line-height: 1;
  }
  .dia-card-value--zero {
    color: var(--m3c-on-surface-variant);
  }
  .dia-card-sub {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }

  /* ─── Dia: pools walk-in ─────────────────────────────────────────────────── */
  .pools-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
    gap: 0.75rem;
  }
  .pool-card {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.5rem;
    padding: 1rem 0.5rem;
    background: var(--m3c-surface-container-low, var(--m3c-surface));
    border: 1px solid var(--m3c-outline-variant);
    border-radius: 0.75rem;
    text-align: center;
  }
  .pool-card--fechado {
    border-color: var(--m3c-outline);
    opacity: 0.7;
  }
  .pool-card--over {
    border-color: var(--m3c-error);
    background: var(--m3c-error-container);
  }
  .pool-label {
    font: var(--m3-label-medium);
    color: var(--m3c-on-surface-variant);
    font-weight: 600;
  }
  .pool-controles {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .pool-btn {
    width: 3rem;
    height: 3rem;
    border-radius: 50%;
    border: none;
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
    font-size: 1.5rem;
    font-weight: 700;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    transition: background 0.1s;
    touch-action: manipulation;
  }
  .pool-btn:hover {
    background: var(--m3c-secondary);
    color: var(--m3c-on-secondary);
  }
  .pool-btn:disabled {
    opacity: 0.4;
    cursor: not-allowed;
  }
  .pool-valor {
    font-size: 2rem;
    font-weight: 700;
    color: var(--m3c-on-surface);
    font-variant-numeric: tabular-nums;
    min-width: 3rem;
    text-align: center;
    line-height: 1;
  }
  .pool-status {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    font: var(--m3-label-small);
    font-weight: 600;
  }
  .pool-status--fechado {
    color: var(--m3c-on-surface-variant);
    letter-spacing: 0.05em;
  }
  .pool-status--over {
    color: var(--m3c-on-error-container);
  }
  .pool-status--over .material-symbols-outlined {
    font-size: 16px;
  }
</style>
