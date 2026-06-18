<script lang="ts">
  type Status = "sucesso" | "alerta" | "erro" | "neutro" | "info";

  type Props = {
    status: Status;
    label: string;
    icon?: string;
    iconOnly?: boolean;
  };

  let { status, label, icon, iconOnly = false }: Props = $props();
</script>

<span class="badge status-{status}" aria-label={iconOnly ? label : undefined}>
  {#if icon}
    <span
      class="material-symbols-outlined badge-icon"
      aria-hidden={iconOnly ? "true" : undefined}>{icon}</span
    >
  {/if}
  {#if !iconOnly}
    <span class="badge-label">{label}</span>
  {/if}
</span>

<style>
  .badge {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    padding: 0.25rem 0.625rem;
    border-radius: var(--m3-shape-full);
    font: var(--m3-label-small);
    font-weight: 600;
    white-space: nowrap;
  }
  .badge-icon {
    font-size: 14px;
    line-height: 1;
  }

  /* Variantes semânticas via tokens — zero hex literal */
  .status-sucesso {
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
  }
  .status-alerta {
    background: var(--m3c-tertiary-container);
    color: var(--m3c-on-tertiary-container);
  }
  .status-erro {
    background: var(--m3c-error-container);
    color: var(--m3c-on-error-container);
  }
  .status-neutro {
    background: var(--m3c-surface-variant);
    color: var(--m3c-on-surface-variant);
  }
  .status-info {
    background: var(--m3c-primary-container);
    color: var(--m3c-on-primary-container);
  }
</style>
