<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";
  import { Button, TextField } from "m3-svelte";
  import {
    api,
    type ReservaItemPayload,
    type ProductItemPayload,
    type Produto,
    type Evento,
  } from "$lib/api";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { guessE164 } from "$lib/phone";
  import ReservaItemsEditor from "$lib/components/ReservaItemsEditor.svelte";
  import OverrideConfirm from "$lib/components/OverrideConfirm.svelte";
  import VagasRestantes from "$lib/components/VagasRestantes.svelte";

  const eventoId = $page.params.id ?? "";

  let name = $state("");
  let contact = $state("");
  let items = $state<ReservaItemPayload[]>([
    { type: "simples", categoria: "adulto", quantidade: 1, notes: "" },
  ]);
  let productItems = $state<ProductItemPayload[]>([]);
  let extraCharge = $state(0);
  let produtos = $state<Produto[]>([]);
  let submitting = $state(false);
  let eventoAtual = $state<Evento | null>(null);

  // fluxo de override: motivo do 409, ou null quando sem confirmação pendente
  let overrideMotivo = $state<string | null>(null);

  onMount(async () => {
    try {
      const [prods, eventos] = await Promise.all([
        api.listProdutos(eventoId),
        api.listEventos(),
      ]);
      produtos = prods;
      eventoAtual = eventos.find((e) => e.id === eventoId) ?? null;
    } catch {
      // produtos e evento opcionais para o form — silenciar erro de carregamento
    }
  });

  function onContactBlur(): void {
    contact = guessE164(contact);
  }

  async function enviar(force: boolean): Promise<void> {
    // Limpar confirmação obsoleta no início de cada tentativa
    overrideMotivo = null;
    submitting = true;
    try {
      await api.createReserva(eventoId, {
        name: name.trim(),
        contact,
        items,
        productItems,
        extraCharge,
        force,
      });
      snackbarStore.show({ text: "Reserva criada.", severity: "info" });
      goto(`/almoco/eventos/${eventoId}/reservas`);
    } catch (e: unknown) {
      const err = e as { status?: number; message?: string };
      // 409 na 1ª tentativa (force=false) → oferecer override com o motivo do backend
      if (err.status === 409 && !force) {
        overrideMotivo = err.message ?? "Conflito desconhecido.";
      } else {
        // 400/404/outros, ou 409 que volta com force=true → snackbar (sem loop)
        snackbarStore.show({ text: (e as Error).message, severity: "error" });
      }
    } finally {
      submitting = false;
    }
  }

  function onSubmit(e: SubmitEvent): void {
    e.preventDefault();
    enviar(false);
  }
</script>

<section class="page">
  <header class="head">
    <h1 class="headline">Nova reserva</h1>
    <Button
      variant="text"
      onclick={() => goto(`/almoco/eventos/${eventoId}/reservas`)}
    >
      ← Reservas
    </Button>
  </header>

  {#if eventoAtual}
    <VagasRestantes
      meatRemaining={eventoAtual.meatRemaining}
      veganRemaining={eventoAtual.veganRemaining}
    />
  {/if}

  <form class="form" onsubmit={onSubmit}>
    <TextField label="Nome" type="text" bind:value={name} required />
    <TextField
      label="Contato (telefone)"
      type="text"
      inputmode="tel"
      bind:value={contact}
      onblur={onContactBlur}
    />

    <ReservaItemsEditor
      bind:items
      bind:productItems
      bind:extraCharge
      {produtos}
    />

    <div class="actions">
      <Button
        variant="filled"
        type="submit"
        disabled={submitting ||
          (items.length === 0 && productItems.length === 0)}
      >
        Criar reserva
      </Button>
      <Button
        variant="text"
        type="button"
        onclick={() => goto(`/almoco/eventos/${eventoId}/reservas`)}
      >
        Voltar
      </Button>
    </div>
  </form>

  <!-- OverrideConfirm fora do <form> para evitar duplo-submit -->
  {#if overrideMotivo}
    <OverrideConfirm
      motivo={overrideMotivo}
      disabled={submitting}
      onconfirm={() => enviar(true)}
      oncancel={() => (overrideMotivo = null)}
    />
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
    max-width: 32rem;
  }
  .actions {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
    padding-top: 0.5rem;
  }
</style>
