<script lang="ts">
  // VagasRestantes — exibe vagas restantes de carne e vegana para o Reservador.
  // Read-only: não dispara mutação nem listener. Mobile-first.
  // Formatação: ponto como separador decimal (canadense). Negativo exibe o valor real.

  type Props = {
    meatRemaining: number;
    veganRemaining: number;
  };

  let { meatRemaining, veganRemaining }: Props = $props();

  // Formata número: inteiro → "90"; fracionário → "87.5" (ponto canadense, toFixed(1)).
  function fmt(v: number): string {
    return Number.isInteger(v) ? String(v) : v.toFixed(1);
  }
</script>

<div class="vagas">
  <span class="chip" class:esgotada={meatRemaining <= 0}>
    <span class="rotulo">Carne</span>
    <span class="valor">{fmt(meatRemaining)}</span>
    {#if meatRemaining <= 0}
      <span class="tag-esgotada">esgotada</span>
    {/if}
  </span>
  <span class="chip" class:esgotada={veganRemaining <= 0}>
    <span class="rotulo">Vegana</span>
    <span class="valor">{fmt(veganRemaining)}</span>
    {#if veganRemaining <= 0}
      <span class="tag-esgotada">esgotada</span>
    {/if}
  </span>
</div>

<style>
  .vagas {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }

  .chip {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.25rem 0.625rem;
    border-radius: 1rem;
    font: var(--m3-label-medium);
    background: color-mix(
      in srgb,
      var(--m3c-secondary-container) 80%,
      transparent
    );
    color: var(--m3c-on-secondary-container);
  }

  .chip.esgotada {
    background: color-mix(in srgb, var(--m3c-error-container) 80%, transparent);
    color: var(--m3c-on-error-container);
  }

  .rotulo {
    font-weight: 500;
  }

  .valor {
    font-variant-numeric: tabular-nums;
  }

  .tag-esgotada {
    font: var(--m3-label-small);
    opacity: 0.8;
  }
</style>
