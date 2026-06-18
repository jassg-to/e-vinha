<script lang="ts">
  import type { Snippet } from "svelte";

  type Props = {
    icon: string;
    title: string;
    description?: string;
    children?: Snippet;
  };

  let { icon, title, description, children }: Props = $props();
</script>

<div class="empty-state" role="status" aria-label={title}>
  <span class="material-symbols-outlined icon" aria-hidden="true">{icon}</span>
  <p class="title">{title}</p>
  {#if description}
    <p class="description">{description}</p>
  {/if}
  {#if children}
    <div class="cta">
      {@render children()}
    </div>
  {/if}
</div>

<style>
  .empty-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 0;
    padding: 2.5rem 1.5rem;
    text-align: center;
  }
  .icon {
    font-size: 52px;
    line-height: 1;
    color: var(--m3c-outline);
    margin-bottom: 1rem;
  }
  .title {
    margin: 0 0 0.5rem;
    font: var(--m3-title-large);
    font-weight: 600;
    color: var(--m3c-on-surface);
  }
  .description {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
    max-width: 48ch;
    line-height: 1.5;
  }
  .cta {
    margin-top: 1.5rem;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.5rem;
  }
</style>
