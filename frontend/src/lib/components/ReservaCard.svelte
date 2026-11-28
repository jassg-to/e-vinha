<script lang="ts">
  import type { Reserva } from "$lib/types";
  import { deriveReservaCardData, formatTotalLabel } from "./reservaCard";
  import PaymentBadge from "./PaymentBadge.svelte";
  import StatusBadge from "./StatusBadge.svelte";
  import { formatDiaMesHoraBR } from "$lib/format";
  import { instante } from "$lib/reservasOrdenacao";

  type Props = { reserva: Reserva; mostrarAtualizacao?: boolean };
  let { reserva, mostrarAtualizacao = false }: Props = $props();

  let data = $derived(deriveReservaCardData(reserva));
  // Carimbo só quando pedido e a data é válida: nunca "Invalid Date" nem o
  // zero do Go (mesmo critério que manda a reserva ao fim da ordenação).
  let atualizadaEm = $derived.by(() => {
    if (!mostrarAtualizacao) return null;
    if (instante(reserva.updatedAt) === Number.NEGATIVE_INFINITY) return null;
    return formatDiaMesHoraBR(new Date(reserva.updatedAt));
  });
</script>

<div class="reserva-card">
  <div class="card-header">
    <span class="nome">{data.nome}</span>
    <span class="resumo">{data.labelResumo} · {formatTotalLabel(data)}</span>
    {#if atualizadaEm}
      <span class="resumo">Atualizada {atualizadaEm}</span>
    {/if}
  </div>
  <div class="card-badges">
    <PaymentBadge
      pago={data.pago}
      parcial={data.parcial}
      saldo={data.aPagarCents}
      total={data.totalCents}
    />
    {#if data.checkedIn}
      <StatusBadge status="sucesso" label="Check-in" icon="check_circle" />
    {/if}
  </div>
</div>

<style>
  .reserva-card {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0.875rem 1rem;
    background: var(--m3c-surface-container-low);
    border-radius: 12px;
    border: 1px solid var(--m3c-outline-variant);
  }
  .card-header {
    display: flex;
    flex-direction: column;
    gap: 0.125rem;
  }
  .nome {
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
  }
  .resumo {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .card-badges {
    display: flex;
    flex-wrap: wrap;
    gap: 0.375rem;
  }
</style>
