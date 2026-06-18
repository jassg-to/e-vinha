<script lang="ts">
  import TouchTarget from "./TouchTarget.svelte";

  type Props = {
    label: string;
    value: number | null;
    disabled?: boolean;
    onDecrement: () => void;
    onIncrement: () => void;
  };

  let {
    label,
    value,
    disabled = false,
    onDecrement,
    onIncrement,
  }: Props = $props();

  let fechado = $derived(value === 0);
  let overbooking = $derived(value !== null && value < 0);
</script>

<div class="walkin-control" class:fechado class:overbooking>
  <span class="walkin-label">{label}</span>
  <div class="walkin-controles">
    <TouchTarget minSize={48}>
      <button
        type="button"
        class="walkin-btn"
        aria-label="Reduzir vagas {label}"
        disabled={disabled || (value ?? 0) <= 0}
        onclick={onDecrement}>−</button
      >
    </TouchTarget>
    <span class="walkin-valor">{value ?? "—"}</span>
    <TouchTarget minSize={48}>
      <button
        type="button"
        class="walkin-btn"
        aria-label="Aumentar vagas {label}"
        {disabled}
        onclick={onIncrement}>+</button
      >
    </TouchTarget>
  </div>
  {#if fechado}
    <span class="walkin-status walkin-status--fechado">FECHADO</span>
  {:else if overbooking}
    <span class="walkin-status walkin-status--over">
      <span class="material-symbols-outlined" aria-hidden="true">warning</span>
      Overbooking
    </span>
  {/if}
</div>

<style>
  .walkin-control {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.375rem;
    padding: 0.75rem;
    background: var(--m3c-surface-container-low);
    border-radius: 12px;
    border: 1px solid var(--m3c-outline-variant);
  }
  .walkin-label {
    font: var(--m3-label-large);
    color: var(--m3c-on-surface);
  }
  .walkin-controles {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .walkin-btn {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 48px;
    height: 48px;
    border: 1px solid var(--m3c-outline);
    border-radius: var(--m3-shape-full);
    background: transparent;
    color: var(--m3c-primary);
    font-size: 1.25rem;
    cursor: pointer;
    transition: background-color 120ms ease;
  }
  .walkin-btn:hover:not(:disabled) {
    background: color-mix(in srgb, var(--m3c-primary) 8%, transparent);
  }
  .walkin-btn:disabled {
    opacity: 0.38;
    cursor: default;
  }
  .walkin-valor {
    font: var(--m3-title-large);
    min-width: 2.5rem;
    text-align: center;
    color: var(--m3c-on-surface);
  }
  .walkin-status {
    font: var(--m3-label-small);
    display: flex;
    align-items: center;
    gap: 0.25rem;
  }
  .walkin-status--fechado {
    color: var(--m3c-error);
    font-weight: 700;
  }
  .walkin-status--over {
    color: var(--m3c-tertiary);
  }
  .material-symbols-outlined {
    font-size: 16px;
  }
</style>
