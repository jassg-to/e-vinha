<script lang="ts">
  import { browser } from "$app/environment";
  import { goto } from "$app/navigation";
  import { userDocStore, unsubscribeUserDoc } from "$lib/stores/userDoc";
  import { signOut } from "$lib/stores/auth";
  import type { NavSection } from "$lib/nav";
  import ThemeToggle from "./ThemeToggle.svelte";
  import NavDrawer from "./NavDrawer.svelte";

  type Props = { sections: NavSection[] };
  let { sections }: Props = $props();

  let drawerOpen = $state(false);

  let hasDestinations = $derived(sections.some((s) => s.items.length > 0));

  async function handleLogout(): Promise<void> {
    // Canonical sequence (CLAUDE.md): unsubscribe → signOut → goto.
    // snackbar.clear() happens inside unsubscribeUserDoc — do NOT duplicate it
    // here.
    unsubscribeUserDoc();
    await signOut();
    await goto("/login");
  }
</script>

{#if browser}
  <header class="app-bar">
    {#if hasDestinations}
      <button
        type="button"
        class="icon-btn"
        aria-label="Abrir menu"
        onclick={() => (drawerOpen = true)}
      >
        <span class="material-symbols-outlined" aria-hidden="true">menu</span>
      </button>
    {:else}
      <span class="icon-btn-placeholder" aria-hidden="true"></span>
    {/if}

    <h1 class="title">e-vinha</h1>

    <div class="actions">
      <ThemeToggle />
      {#if $userDocStore}
        <span class="user-chip" title={$userDocStore.email}>
          {$userDocStore.displayName}
        </span>
      {/if}
      <button
        type="button"
        class="icon-btn"
        aria-label="Sair"
        onclick={handleLogout}
      >
        <span class="material-symbols-outlined" aria-hidden="true">logout</span>
      </button>
    </div>
  </header>

  <NavDrawer bind:open={drawerOpen} {sections} />
{/if}

<style>
  .app-bar {
    position: sticky;
    top: 0;
    z-index: 800;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    height: 64px;
    padding: 0 1rem;
    background: var(--m3c-surface-container);
    color: var(--m3c-on-surface);
    box-shadow: var(--m3-elevation-0);
  }
  .title {
    flex: 1;
    margin: 0;
    font: var(--m3-title-large);
  }
  .actions {
    display: flex;
    align-items: center;
    gap: 0.25rem;
  }
  .user-chip {
    padding: 0.25rem 0.75rem;
    border-radius: var(--m3-shape-full);
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
    font: var(--m3-label-medium);
    max-width: 12rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .icon-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 40px;
    height: 40px;
    padding: 0;
    border: 0;
    border-radius: var(--m3-shape-full);
    background: transparent;
    color: var(--m3c-on-surface);
    cursor: pointer;
    transition: background-color 120ms ease;
  }
  .icon-btn:hover,
  .icon-btn:focus-visible {
    background: var(--m3c-surface-container-high);
  }
  .icon-btn-placeholder {
    display: inline-block;
    width: 40px;
    height: 40px;
  }
  .material-symbols-outlined {
    font-size: 24px;
    line-height: 1;
  }
</style>
