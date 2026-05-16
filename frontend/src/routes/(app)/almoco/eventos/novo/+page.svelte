<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { Button, TextField } from "m3-svelte";
  import { api, type CreateEventoPayload } from "$lib/api";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { parseCADToCents } from "$lib/format";

  let date = $state("");
  let precoAdulto = $state("");
  let precoInfantil = $state("");
  let precoPote = $state("");
  let precoTakeoutCompleto = $state("");
  let meatCapacity = $state("");
  let veganCapacity = $state("");

  // Se já existe evento, pré-preenchemos com cópia do mais recente; caso
  // contrário (primeiro evento), os campos ficam em branco e obrigatórios.
  let primeiroEvento = $state(false);
  let submitting = $state(false);

  function centsToInput(cents: number): string {
    return (cents / 100).toFixed(2);
  }

  onMount(async () => {
    try {
      const eventos = await api.listEventos();
      if (eventos.length === 0) {
        primeiroEvento = true;
        return;
      }
      const latest = eventos[0]; // lista vem ordenada por date desc → mais recente
      precoAdulto = centsToInput(latest.precoAdulto);
      precoInfantil = centsToInput(latest.precoInfantil);
      precoPote = centsToInput(latest.precoPote);
      precoTakeoutCompleto = centsToInput(latest.precoTakeoutCompleto);
      meatCapacity = String(latest.meatCapacity);
      veganCapacity = String(latest.veganCapacity);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  });

  // optionalCents devolve undefined se vazio; lança em entrada inválida.
  function optionalCents(label: string, str: string): number | undefined {
    if (str.trim() === "") return undefined;
    const cents = parseCADToCents(str);
    if (Number.isNaN(cents) || cents <= 0) {
      throw new Error(`${label}: informe um valor maior que zero`);
    }
    return cents;
  }

  function optionalInt(label: string, str: string): number | undefined {
    if (str.trim() === "") return undefined;
    const n = Number(str);
    if (!Number.isInteger(n) || n < 0) {
      throw new Error(`${label}: informe um número inteiro válido`);
    }
    return n;
  }

  async function onSubmit(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    submitting = true;
    try {
      const payload: CreateEventoPayload = { date };
      payload.precoAdulto = optionalCents("Preço adulto", precoAdulto);
      payload.precoInfantil = optionalCents("Preço infantil", precoInfantil);
      payload.precoPote = optionalCents("Preço só o pote", precoPote);
      payload.precoTakeoutCompleto = optionalCents(
        "Preço takeout completo",
        precoTakeoutCompleto,
      );
      payload.meatCapacity = optionalInt("Capacidade carne", meatCapacity);
      payload.veganCapacity = optionalInt("Capacidade vegana", veganCapacity);

      await api.createEvento(payload);
      snackbarStore.show({ text: "Evento criado.", severity: "info" });
      goto("/almoco/eventos");
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      submitting = false;
    }
  }
</script>

<section class="page">
  <header class="head">
    <h1 class="headline">Novo evento</h1>
    <Button variant="text" onclick={() => goto("/almoco/eventos")}>
      ← Eventos
    </Button>
  </header>

  {#if primeiroEvento}
    <p class="hint">
      Primeiro evento do sistema: informe todos os preços e capacidades.
    </p>
  {:else}
    <p class="hint">Campos pré-preenchidos com o evento mais recente.</p>
  {/if}

  <form onsubmit={onSubmit} class="form">
    <TextField label="Data" type="date" bind:value={date} required />
    <TextField
      label="Preço adulto (CAD)"
      type="text"
      inputmode="decimal"
      bind:value={precoAdulto}
      required={primeiroEvento}
    />
    <TextField
      label="Preço infantil (CAD)"
      type="text"
      inputmode="decimal"
      bind:value={precoInfantil}
      required={primeiroEvento}
    />
    <TextField
      label="Preço só o pote (CAD)"
      type="text"
      inputmode="decimal"
      bind:value={precoPote}
      required={primeiroEvento}
    />
    <TextField
      label="Preço takeout completo (CAD)"
      type="text"
      inputmode="decimal"
      bind:value={precoTakeoutCompleto}
      required={primeiroEvento}
    />
    <TextField
      label="Capacidade carne"
      type="text"
      inputmode="numeric"
      bind:value={meatCapacity}
      required={primeiroEvento}
    />
    <TextField
      label="Capacidade vegana"
      type="text"
      inputmode="numeric"
      bind:value={veganCapacity}
      required={primeiroEvento}
    />

    <Button variant="filled" type="submit" disabled={submitting}>
      Criar evento
    </Button>
  </form>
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
  .hint {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .form {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    max-width: 28rem;
  }
</style>
