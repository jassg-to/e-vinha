<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";
  import { Button } from "m3-svelte";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import {
    api,
    type Reserva,
    type ReservaItemPayload,
    type ProductItemPayload,
    type Produto,
    type Evento,
  } from "$lib/api";
  import { formatCAD } from "$lib/format";
  import { snackbarStore } from "$lib/stores/snackbar";
  import ReservaItemsEditor from "$lib/components/ReservaItemsEditor.svelte";
  import OverrideConfirm from "$lib/components/OverrideConfirm.svelte";
  import VinculoPessoaControl from "$lib/components/pessoas/VinculoPessoaControl.svelte";
  import { patchPessoaId } from "$lib/vinculo";

  const eventoId = $page.params.id ?? "";
  const reservaId = $page.params.reservaId ?? "";

  let reserva = $state<Reserva | null>(null);
  let loaded = $state(false);
  let submitting = $state(false);

  // campos do form
  let items = $state<ReservaItemPayload[]>([]);
  let productItems = $state<ProductItemPayload[]>([]);
  let extraCharge = $state(0);
  let produtos = $state<Produto[]>([]);
  let eventoAtual = $state<Evento | null>(null);
  // vínculo com o catálogo de Pessoas (P10) — pessoaIdOriginal semeado do
  // servidor, comparado contra pessoaId por patchPessoaId no envio.
  let pessoaId = $state("");
  let pessoaIdOriginal = $state("");

  // fluxo de override: motivo do 409, ou null quando sem confirmação pendente
  let overrideMotivo = $state<string | null>(null);

  onMount(async () => {
    try {
      const [lista, prods, eventos] = await Promise.all([
        api.listReservas(eventoId),
        api.listProdutos(eventoId).catch(() => [] as Produto[]),
        // Evento é opcional (preços na grade/resumo) — falha não bloqueia o form
        api.listEventos().catch(() => [] as Evento[]),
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
      pessoaId = found.pessoaId;
      pessoaIdOriginal = found.pessoaId;
      produtos = prods;
      eventoAtual = eventos.find((e) => e.id === eventoId) ?? null;
      loaded = true;
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  });

  async function enviar(force: boolean): Promise<void> {
    // Limpar confirmação obsoleta no início de cada tentativa
    overrideMotivo = null;
    submitting = true;
    try {
      await api.updateReserva(eventoId, reservaId, {
        items,
        productItems,
        extraCharge,
        force,
        pessoaId: patchPessoaId(pessoaIdOriginal, pessoaId),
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
    // Guarda manual (defesa em profundidade — P11, vínculo obrigatório): o
    // botão já fica disabled com pessoaId === "", mas o PessoaPicker (dentro
    // de VinculoPessoaControl) zera pessoaId sempre que o operador digita em
    // vez de selecionar, então o estado inválido é alcançável a qualquer
    // momento.
    if (pessoaId === "") {
      snackbarStore.show({
        text: "Selecione ou crie uma pessoa antes de salvar a reserva.",
        severity: "error",
      });
      return;
    }
    enviar(false);
  }
</script>

<section class="page">
  <PageHeader
    title="Reserva"
    backHref={`/almoco/eventos/${eventoId}/reservas`}
    backLabel="Reservas"
  />

  {#if loaded && reserva}
    <form class="form" onsubmit={onSubmit}>
      <ReservaItemsEditor
        bind:items
        bind:productItems
        bind:extraCharge
        {produtos}
        evento={eventoAtual}
      />

      <!-- Nome/contato saíram (P11): identidade é resolvida a partir da
           Pessoa vinculada, dentro do próprio VinculoPessoaControl —
           correção inline substitui os TextFields que existiam aqui. -->
      <VinculoPessoaControl
        bind:pessoaId
        pessoaIdPersistido={pessoaIdOriginal}
      />

      <p class="apagar">
        A pagar: <strong>{formatCAD(reserva.aPagar)}</strong>
      </p>

      <div class="actions">
        <Button
          variant="filled"
          type="submit"
          disabled={submitting ||
            pessoaId === "" ||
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
