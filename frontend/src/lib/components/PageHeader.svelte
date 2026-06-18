<script lang="ts">
  import type { Snippet } from "svelte";

  type Props = {
    title: string;
    subtitle?: string;
    backHref?: string;
    backLabel?: string;
    children?: Snippet;
  };

  let { title, subtitle, backHref, backLabel, children }: Props = $props();
</script>

<header class="page-header">
  {#if backHref}
    <a
      class="back-btn"
      href={backHref}
      aria-label={backLabel ? `Voltar — ${backLabel}` : "Voltar"}
    >
      <span class="material-symbols-outlined" aria-hidden="true"
        >arrow_back</span
      >
    </a>
  {:else}
    <div class="back-placeholder" aria-hidden="true"></div>
  {/if}
  <div class="title-block">
    <h1 class="title">{title}</h1>
    {#if subtitle}
      <p class="subtitle">{subtitle}</p>
    {/if}
  </div>
  {#if children}
    <div class="actions">
      {@render children()}
    </div>
  {/if}
</header>

<style>
  .page-header {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    min-height: 48px;
    flex-wrap: wrap;
  }
  .back-placeholder {
    width: 44px;
    height: 44px;
    flex-shrink: 0;
  }
  @media (max-width: 599px) {
    .back-placeholder {
      display: none;
    }
  }
  .back-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 44px;
    height: 44px;
    border-radius: 50%;
    color: var(--m3c-on-surface-variant);
    text-decoration: none;
    flex-shrink: 0;
    transition: background-color 120ms ease;
    animation: back-btn-in 150ms ease;
  }
  @keyframes back-btn-in {
    from {
      opacity: 0;
      transform: translateX(-4px);
    }
    to {
      opacity: 1;
      transform: translateX(0);
    }
  }
  .back-btn:hover,
  .back-btn:focus-visible {
    background: color-mix(in srgb, var(--m3c-on-surface) 8%, transparent);
  }
  .back-btn .material-symbols-outlined {
    font-size: 24px;
    line-height: 1;
  }
  .title-block {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 0.125rem;
  }
  .title {
    margin: 0;
    font: var(--m3-headline-small);
    color: var(--m3c-on-surface);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .subtitle {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .actions {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    flex-wrap: wrap;
    margin-left: auto;
  }
</style>
