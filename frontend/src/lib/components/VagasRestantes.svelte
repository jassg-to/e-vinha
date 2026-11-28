<script lang="ts">
  // VagasRestantes — exibe vagas restantes de carne e vegana ("Carne N / M vagas").
  // Read-only: não dispara mutação nem listener. Mobile-first.
  // Três estados por chip (D9): normal, acabando (restante ≤ 10% da capacidade,
  // inclusive) e esgotada (≤ 0). A etiqueta textual sempre acompanha a cor.
  // Formatação: ponto como separador decimal (canadense). Negativo exibe o valor
  // real com o sinal de menos tipográfico.
  import { estadoVagas, formatRestante, rotuloVagas } from "$lib/vagas";

  type Props = {
    meatRemaining: number;
    veganRemaining: number;
    meatCapacity: number;
    veganCapacity: number;
  };

  let { meatRemaining, veganRemaining, meatCapacity, veganCapacity }: Props =
    $props();

  const chips = $derived([
    {
      rotulo: "Carne",
      restante: meatRemaining,
      capacidade: meatCapacity,
    },
    {
      rotulo: "Vegana",
      restante: veganRemaining,
      capacidade: veganCapacity,
    },
  ]);
</script>

<div class="vagas">
  {#each chips as c (c.rotulo)}
    {@const estado = estadoVagas(c.restante, c.capacidade)}
    <span
      class="chip"
      class:chip--acabando={estado === "acabando"}
      class:chip--esgotada={estado === "esgotada"}
    >
      <span class="rotulo">{c.rotulo}</span>
      <!-- .valor envolve só o restante: o e2e G2-1 o lê e compara antes/depois. -->
      <span class="valor">{formatRestante(c.restante)}</span>
      <span class="de"
        >/ {formatRestante(c.capacidade)} {rotuloVagas(c.capacidade)}</span
      >
      {#if estado !== "normal"}
        <span class="etiqueta">{estado}</span>
      {/if}
    </span>
  {/each}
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

  .chip--acabando {
    background: var(--m3c-tertiary-container);
    color: var(--m3c-on-tertiary-container);
  }

  .chip--esgotada {
    background: color-mix(in srgb, var(--m3c-error-container) 80%, transparent);
    color: var(--m3c-on-error-container);
  }

  .rotulo {
    font-weight: 500;
  }

  .valor {
    font-variant-numeric: tabular-nums;
    font-weight: 700;
  }

  .de {
    font-variant-numeric: tabular-nums;
  }

  .etiqueta {
    font: var(--m3-label-small);
    opacity: 0.8;
  }
</style>
