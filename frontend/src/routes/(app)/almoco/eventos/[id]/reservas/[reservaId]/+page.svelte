<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";
  import { Button, TextField } from "m3-svelte";
  import {
    api,
    type Reserva,
    type ReservaItemPayload,
    type ProductItemPayload,
    type Produto,
  } from "$lib/api";
  import { formatCAD } from "$lib/format";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { guessE164 } from "$lib/phone";
  import ReservaItemsEditor from "$lib/components/ReservaItemsEditor.svelte";
  import OverrideConfirm from "$lib/components/OverrideConfirm.svelte";

  const eventoId = $page.params.id ?? "";
  const reservaId = $page.params.reservaId ?? "";

  let reserva = $state<Reserva | null>(null);
  let loaded = $state(false);
  let submitting = $state(false);

  // campos do form
  let name = $state("");
  let contact = $state("");
  let items = $state<ReservaItemPayload[]>([]);
  let productItems = $state<ProductItemPayload[]>([]);
  let extraCharge = $state(0);
  let produtos = $state<Produto[]>([]);

  // fluxo de override: motivo do 409, ou null quando sem confirmação pendente
  let overrideMotivo = $state<string | null>(null);

  onMount(async () => {
    try {
      const [lista, prods] = await Promise.all([
        api.listReservas(eventoId),
        api.listProdutos(eventoId).catch(() => [] as Produto[]),
      ]);
      const found = lista.find((r) => r.id === reservaId) ?? null;
      if (!found) {
        snackbarStore.show({
          text: "Reserva não encontrada.",
          severity: "error",
        });
        goto(`/almoco/eventos/${eventoId}/reservas`);
        return;
      }
      reserva = found;
      name = found.name;
      contact = found.contact;
      // Full-array: reconstruir items e productItems do estado atual (R1-N2)
      items = found.items.map((i) => ({
        type: i.type,
        categoria: i.categoria,
        quantidade: i.quantidade,
        notes: i.notes,
      }));
      productItems = found.productItems.map((pi) => ({
        produtoId: pi.produtoId,
        quantity: pi.quantity,
      }));
      extraCharge = found.extraCharge;
      produtos = prods;
      loaded = true;
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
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
      await api.updateReserva(eventoId, reservaId, {
        name: name.trim(),
        contact,
        items,
        productItems,
        extraCharge,
        force,
      });
      snackbarStore.show({ text: "Reserva atualizada.", severity: "info" });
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
    <h1 class="headline">Reserva</h1>
    <Button
      variant="text"
      onclick={() => goto(`/almoco/eventos/${eventoId}/reservas`)}
    >
      ← Reservas
    </Button>
  </header>

  {#if loaded && reserva}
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

      <p class="apagar">
        A pagar: <strong>{formatCAD(reserva.aPagar)}</strong>
      </p>

      <div class="actions">
        <Button
          variant="filled"
          type="submit"
          disabled={submitting ||
            (items.length === 0 && productItems.length === 0)}
        >
          Salvar
        </Button>
        <Button
          variant="text"
          type="button"
          disabled={submitting}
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
  .apagar {
    margin: 0;
    font: var(--m3-body-large);
    color: var(--m3c-on-surface);
  }
  .actions {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
    padding-top: 0.5rem;
  }
</style>
