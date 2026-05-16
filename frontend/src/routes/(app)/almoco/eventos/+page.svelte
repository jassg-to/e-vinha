<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { Button, Card } from "m3-svelte";
  import { api, type Evento } from "$lib/api";
  import { snackbarStore } from "$lib/stores/snackbar";
  import {
    formatCAD,
    formatDateBR,
    isEventoFuturo,
    isEventoEditavel,
  } from "$lib/format";

  let eventos = $state<Evento[]>([]);
  let loaded = $state(false);
  let confirmingId = $state<string | null>(null);
  let reservasCount = $state<number | null>(null);
  let deleting = $state(false);

  const meses = [
    "janeiro",
    "fevereiro",
    "março",
    "abril",
    "maio",
    "junho",
    "julho",
    "agosto",
    "setembro",
    "outubro",
    "novembro",
    "dezembro",
  ];

  function mesAno(iso: string): string {
    const [y, m] = iso.split("-");
    return `${meses[Number(m) - 1]}/${y}`;
  }

  async function load(): Promise<void> {
    try {
      eventos = await api.listEventos();
      loaded = true;
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }

  onMount(load);

  async function startDelete(id: string): Promise<void> {
    confirmingId = id;
    reservasCount = null;
    try {
      const reservas = await api.listReservas(id);
      reservasCount = reservas.length;
    } catch {
      reservasCount = null;
    }
  }

  async function confirmDelete(): Promise<void> {
    if (confirmingId === null) return;
    deleting = true;
    try {
      const res = await api.deleteEvento(confirmingId);
      const parts: string[] = [];
      if (res.reservasRemovidas > 0)
        parts.push(`${res.reservasRemovidas} reservas removidas`);
      if (res.produtosRemovidos > 0)
        parts.push(`${res.produtosRemovidos} produtos removidos`);
      const detalhe = parts.length > 0 ? ` (${parts.join(", ")})` : "";
      snackbarStore.show({
        text: `Evento excluído${detalhe}.`,
        severity: "info",
      });
      confirmingId = null;
      await load();
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      deleting = false;
    }
  }
</script>

<section class="page">
  <header class="head">
    <h1 class="headline">Eventos</h1>
    <Button variant="text" onclick={() => goto("/almoco")}>← Almoço</Button>
  </header>

  <Button variant="filled" onclick={() => goto("/almoco/eventos/novo")}>
    Novo evento
  </Button>

  {#if loaded}
    {#if eventos.length === 0}
      <p class="empty">Nenhum evento ainda. Crie o primeiro.</p>
    {:else}
      <div class="list">
        {#each eventos as ev (ev.id)}
          {@const editavel = isEventoEditavel(ev.date)}
          {@const futuro = isEventoFuturo(ev.date)}
          <Card variant="outlined">
            <div class="card-inner">
              <div class="card-head">
                <div>
                  <span class="mes">{mesAno(ev.date)}</span>
                  <span class="data">{formatDateBR(ev.date)}</span>
                </div>
                <span class="badge" class:ro={!editavel}>
                  {editavel ? "editável" : "somente leitura"}
                </span>
              </div>

              <dl class="grid">
                <dt>Adulto</dt>
                <dd>{formatCAD(ev.precoAdulto)}</dd>
                <dt>Infantil</dt>
                <dd>{formatCAD(ev.precoInfantil)}</dd>
                <dt>Só o pote</dt>
                <dd>{formatCAD(ev.precoPote)}</dd>
                <dt>Takeout completo</dt>
                <dd>{formatCAD(ev.precoTakeoutCompleto)}</dd>
                <dt>Carne</dt>
                <dd>{ev.meatRemaining} / {ev.meatCapacity}</dd>
                <dt>Vegana</dt>
                <dd>{ev.veganRemaining} / {ev.veganCapacity}</dd>
              </dl>

              <div class="actions">
                {#if editavel}
                  <Button
                    variant="tonal"
                    onclick={() => goto(`/almoco/eventos/${ev.id}`)}
                  >
                    Editar
                  </Button>
                {/if}
                {#if futuro}
                  <Button
                    variant="text"
                    disabled={deleting}
                    onclick={() => startDelete(ev.id)}
                  >
                    Excluir
                  </Button>
                {/if}
              </div>

              {#if confirmingId === ev.id}
                <div class="confirm">
                  <h2 class="confirm-title">Confirmar exclusão</h2>
                  <p class="confirm-body">
                    Evento de <strong>{mesAno(ev.date)}</strong>
                    ({formatDateBR(ev.date)}) será removido.
                  </p>
                  <p class="confirm-body">
                    {#if reservasCount === null}
                      Carregando reservas…
                    {:else if reservasCount === 0}
                      Nenhuma reserva será afetada.
                    {:else if reservasCount === 1}
                      1 reserva também será removida.
                    {:else}
                      {reservasCount} reservas também serão removidas.
                    {/if}
                  </p>
                  <div class="actions">
                    <Button
                      variant="filled"
                      onclick={confirmDelete}
                      disabled={deleting}
                    >
                      Confirmar exclusão
                    </Button>
                    <Button
                      variant="text"
                      disabled={deleting}
                      onclick={() => (confirmingId = null)}
                    >
                      Cancelar
                    </Button>
                  </div>
                </div>
              {/if}
            </div>
          </Card>
        {/each}
      </div>
    {/if}
  {/if}
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
  .headline {
    margin: 0;
    font: var(--m3-headline-small);
    color: var(--m3c-on-surface);
  }
  .empty {
    margin: 0;
    color: var(--m3c-on-surface-variant);
    font: var(--m3-body-medium);
  }
  .list {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .card-inner {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    padding: 1rem;
  }
  .card-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 0.5rem;
  }
  .mes {
    display: block;
    font: var(--m3-title-medium);
    color: var(--m3c-on-surface);
    text-transform: capitalize;
  }
  .data {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .badge {
    font: var(--m3-label-small);
    color: var(--m3c-on-primary-container);
    background: var(--m3c-primary-container);
    padding: 0.15rem 0.5rem;
    border-radius: var(--m3-shape-full);
    white-space: nowrap;
  }
  .badge.ro {
    color: var(--m3c-on-surface-variant);
    background: var(--m3c-surface-container-high);
  }
  .grid {
    margin: 0;
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 0.2rem 0.75rem;
  }
  dt {
    font: var(--m3-label-medium);
    color: var(--m3c-on-surface-variant);
  }
  dd {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .actions {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  .confirm {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    padding-top: 0.5rem;
    border-top: 1px solid var(--m3c-outline-variant);
  }
  .confirm-title {
    margin: 0;
    font: var(--m3-title-medium);
    color: var(--m3c-on-surface);
  }
  .confirm-body {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
</style>
