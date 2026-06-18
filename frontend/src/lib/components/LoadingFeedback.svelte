<script lang="ts">
  import { LoadingIndicator } from "m3-svelte";

  type Props = {
    variant?: "spinner" | "skeleton";
    label?: string;
    size?: number;
  };

  let { variant = "spinner", label, size = 32 }: Props = $props();
</script>

<div
  class="loading-feedback"
  class:skeleton={variant === "skeleton"}
  aria-busy="true"
  aria-live="polite"
  aria-label={label ?? "Carregando"}
>
  {#if variant === "spinner"}
    <LoadingIndicator {size} />
    {#if label}
      <p class="label">{label}</p>
    {/if}
  {:else}
    <div class="skeleton-bar" style="height: {size}px;"></div>
  {/if}
</div>

<style>
  .loading-feedback {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 0.75rem;
    padding: 1.5rem;
  }
  .label {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .skeleton-bar {
    width: 100%;
    border-radius: 4px;
    background: linear-gradient(
      90deg,
      var(--m3c-surface-container) 25%,
      var(--m3c-surface-container-high) 50%,
      var(--m3c-surface-container) 75%
    );
    background-size: 200% 100%;
    animation: shimmer 1.5s infinite;
  }
  @keyframes shimmer {
    0% {
      background-position: 200% 0;
    }
    100% {
      background-position: -200% 0;
    }
  }
</style>
