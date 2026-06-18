<script lang="ts">
  type Opt = { label: string; value: string };

  type Props = {
    opts: Opt[];
    current: string;
    canEdit: boolean;
    ariaLabel: string;
    onChange: (value: string) => void;
  };

  let { opts, current, canEdit, ariaLabel, onChange }: Props = $props();
</script>

<div class="chip-group" role="group" aria-label={ariaLabel}>
  {#each opts as opt (opt.value)}
    {@const active = current === opt.value}
    <button
      type="button"
      class="chip"
      class:active
      disabled={!canEdit}
      aria-pressed={active}
      onclick={() => onChange(active ? "" : opt.value)}
    >
      {opt.label}
    </button>
  {/each}
</div>

<style>
  .chip-group {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    height: 32px;
    padding: 0 0.625rem;
    border: 1px solid var(--m3c-outline);
    border-radius: var(--m3-shape-full);
    background: transparent;
    color: var(--m3c-on-surface-variant);
    font: var(--m3-label-medium);
    cursor: pointer;
    transition:
      background-color 120ms ease,
      color 120ms ease,
      border-color 120ms ease;
    white-space: nowrap;
  }
  .chip:hover:not(:disabled) {
    background: color-mix(in srgb, var(--m3c-on-surface) 8%, transparent);
    color: var(--m3c-on-surface);
  }
  .chip:focus-visible {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 2px;
  }
  .chip.active {
    background: var(--m3c-primary);
    border-color: var(--m3c-primary);
    color: var(--m3c-on-primary);
  }
  .chip.active:hover:not(:disabled) {
    background: color-mix(in srgb, var(--m3c-primary) 92%, black);
  }
  .chip:disabled {
    opacity: 0.5;
    cursor: default;
  }
</style>
