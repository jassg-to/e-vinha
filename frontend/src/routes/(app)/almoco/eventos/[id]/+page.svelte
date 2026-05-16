<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";
  import { Button, TextField } from "m3-svelte";
  import { api, type Evento, type UpdateEventoPayload } from "$lib/api";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { parseCADToCents, isEventoEditavel } from "$lib/format";
  import ProdutosManager from "$lib/components/ProdutosManager.svelte";

  // Rota [id] sempre fornece o parâmetro; ?? "" apenas satisfaz o tipo.
  const id = $page.params.id ?? "";

  let evento = $state<Evento | null>(null);
  let loaded = $state(false);
  let submitting = $state(false);

  // campos do form (strings, como nos inputs)
  let date = $state("");
  let originalDate = $state("");
  let precoAdulto = $state("");
  let precoInfantil = $state("");
  let precoPote = $state("");
  let precoTakeoutCompleto = $state("");
  let meatCapacity = $state("");
  let veganCapacity = $state("");

  function centsToInput(cents: number): string {
    return (cents / 100).toFixed(2);
  }

  // Aviso: edição de capacidade que deixaria remaining negativo (BR-ALM-EVT-010/026).
  // novoRemaining = novaCapacidade − consumo, consumo = capAntiga − remainingAntigo.
  let remainingNegativo = $derived.by(() => {
    if (!evento) return false;
    const checks: Array<[string, number, number]> = [
      [meatCapacity, evento.meatCapacity, evento.meatRemaining],
      [veganCapacity, evento.veganCapacity, evento.veganRemaining],
    ];
    return checks.some(([str, capAntiga, remAntigo]) => {
      if (str.trim() === "") return false;
      const nova = Number(str);
      if (!Number.isInteger(nova)) return false;
      return nova - (capAntiga - remAntigo) < 0;
    });
  });

  onMount(async () => {
    try {
      const eventos = await api.listEventos();
      const found = eventos.find((e) => e.id === id) ?? null;
      if (!found) {
        snackbarStore.show({
          text: "Evento não encontrado.",
          severity: "error",
        });
        goto("/almoco/eventos");
        return;
      }
      evento = found;
      date = found.date;
      originalDate = found.date;
      precoAdulto = centsToInput(found.precoAdulto);
      precoInfantil = centsToInput(found.precoInfantil);
      precoPote = centsToInput(found.precoPote);
      precoTakeoutCompleto = centsToInput(found.precoTakeoutCompleto);
      meatCapacity = String(found.meatCapacity);
      veganCapacity = String(found.veganCapacity);
      loaded = true;
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  });

  function requiredCents(label: string, str: string): number {
    const cents = parseCADToCents(str);
    if (Number.isNaN(cents) || cents <= 0) {
      throw new Error(`${label}: informe um valor maior que zero`);
    }
    return cents;
  }
  function requiredInt(label: string, str: string): number {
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
      const payload: UpdateEventoPayload = {
        precoAdulto: requiredCents("Preço adulto", precoAdulto),
        precoInfantil: requiredCents("Preço infantil", precoInfantil),
        precoPote: requiredCents("Preço só o pote", precoPote),
        precoTakeoutCompleto: requiredCents(
          "Preço takeout completo",
          precoTakeoutCompleto,
        ),
        meatCapacity: requiredInt("Capacidade carne", meatCapacity),
        veganCapacity: requiredInt("Capacidade vegana", veganCapacity),
      };
      // Só envia date quando alterada — omitir preserva data passada de evento recente.
      if (date !== originalDate) {
        payload.date = date;
      }
      await api.updateEvento(id, payload);
      snackbarStore.show({ text: "Evento atualizado.", severity: "info" });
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
    <h1 class="headline">Editar evento</h1>
    <Button variant="text" onclick={() => goto("/almoco/eventos")}>
      ← Eventos
    </Button>
  </header>

  {#if loaded && evento}
    <form onsubmit={onSubmit} class="form">
      <TextField label="Data" type="date" bind:value={date} required />
      <TextField
        label="Preço adulto (CAD)"
        type="text"
        inputmode="decimal"
        bind:value={precoAdulto}
        required
      />
      <TextField
        label="Preço infantil (CAD)"
        type="text"
        inputmode="decimal"
        bind:value={precoInfantil}
        required
      />
      <TextField
        label="Preço só o pote (CAD)"
        type="text"
        inputmode="decimal"
        bind:value={precoPote}
        required
      />
      <TextField
        label="Preço takeout completo (CAD)"
        type="text"
        inputmode="decimal"
        bind:value={precoTakeoutCompleto}
        required
      />
      <TextField
        label="Capacidade carne"
        type="number"
        bind:value={meatCapacity}
        required
      />
      <TextField
        label="Capacidade vegana"
        type="number"
        bind:value={veganCapacity}
        required
      />

      {#if remainingNegativo}
        <p class="warn">
          Atenção: esta capacidade deixa o evento esgotado (vagas restantes
          ficariam negativas).
        </p>
      {/if}

      <div class="actions">
        <Button variant="filled" type="submit" disabled={submitting}>
          Salvar
        </Button>
      </div>
    </form>

    <div class="reservas-link">
      <Button
        variant="tonal"
        onclick={() => goto(`/almoco/eventos/${id}/reservas`)}
      >
        Reservas
      </Button>
    </div>

    <ProdutosManager eventoId={id} editable={isEventoEditavel(evento.date)} />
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
  .form {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    max-width: 28rem;
  }
  .actions {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  .warn {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-error);
  }
  .reservas-link {
    margin-top: 0.5rem;
  }
</style>
