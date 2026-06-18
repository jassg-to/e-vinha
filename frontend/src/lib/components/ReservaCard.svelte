<script lang="ts">
  import type { Reserva } from "$lib/types";
  import { deriveReservaCardData, formatTotalLabel } from "./reservaCard";
  import PaymentBadge from "./PaymentBadge.svelte";
  import StatusBadge from "./StatusBadge.svelte";

  type Props = { reserva: Reserva };
  let { reserva }: Props = $props();

  let data = $derived(deriveReservaCardData(reserva));
</script>

<div class="reserva-card">
  <div class="card-header">
    <span class="nome">{data.nome}</span>
    <span class="resumo">{data.labelResumo} · {formatTotalLabel(data)}</span>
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
