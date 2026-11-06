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
  let userMenuOpen = $state(false);

  let hasDestinations = $derived(sections.some((s) => s.items.length > 0));

  async function handleLogout(): Promise<void> {
    userMenuOpen = false;
    // Canonical sequence (CLAUDE.md): unsubscribe → signOut → goto.
    unsubscribeUserDoc();
    await signOut();
    await goto("/login");
  }
</script>

{#if browser}
  <header class="app-bar">
    <!-- Hamburger: visible on mobile, hidden on desktop (sidebar is persistent) -->
    {#if hasDestinations}
      <button
        type="button"
        class="icon-btn mobile-only"
        aria-label="Abrir menu"
        onclick={() => (drawerOpen = true)}
      >
        <span class="material-symbols-outlined" aria-hidden="true">menu</span>
      </button>
    {:else}
      <span class="icon-btn-placeholder mobile-only" aria-hidden="true"></span>
    {/if}

    <!-- Brand: mobile-only when sidebar exists; always visible when no sidebar -->
    <div class="identity" class:mobile-only={hasDestinations}>
      <img
        src="/logo-mandala.svg"
        alt=""
        class="logo"
        aria-hidden="true"
        width="32"
        height="32"
      />
      <!-- título só no mobile (ou nunca no desktop sem sidebar) -->
      {#if hasDestinations}
        <h1 class="title">e-vinha</h1>
      {/if}
    </div>

    <!-- Spacer on desktop so actions flush right -->
    <div class="spacer"></div>

    <div class="actions">
      <ThemeToggle />

      <!-- User menu -->
      {#if $userDocStore}
        <div class="user-menu-wrapper">
          <button
            type="button"
            class="user-btn"
            aria-label="Conta do usuário"
            aria-expanded={userMenuOpen}
            onclick={() => (userMenuOpen = !userMenuOpen)}
          >
            <span class="material-symbols-outlined" aria-hidden="true"
              >account_circle</span
            >
          </button>

          {#if userMenuOpen}
            <!-- invisible backdrop to close on click-outside -->
            <div
              class="menu-backdrop"
              role="button"
              tabindex="-1"
              aria-label="Fechar menu"
              onclick={() => (userMenuOpen = false)}
              onkeydown={(e) => {
                if (e.key === "Escape") userMenuOpen = false;
              }}
            ></div>

            <div class="user-dropdown" role="menu">
              <div class="user-info">
                <p class="user-name">{$userDocStore.displayName}</p>
                <p class="user-email">{$userDocStore.email}</p>
              </div>
              <hr class="divider" />
              <button
                type="button"
                class="menu-item logout-item"
                role="menuitem"
                onclick={handleLogout}
              >
                <span class="material-symbols-outlined" aria-hidden="true"
                  >logout</span
                >
                Sair
              </button>
            </div>
          {/if}
        </div>
      {/if}
    </div>
  </header>

  {#if hasDestinations}
    <NavDrawer bind:open={drawerOpen} {sections} />
  {/if}
{/if}

<style>
  .app-bar {
    position: sticky;
    top: var(--ambiente-faixa-altura, 0px);
    z-index: 800;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    height: 64px;
    padding: 0 1rem;
    background: var(--m3c-surface-container);
    color: var(--m3c-on-surface);
    border-bottom: 1px solid var(--m3c-outline-variant);
  }

  /* Mobile-only elements */
  .mobile-only {
    display: flex;
  }
  @media (min-width: 1024px) {
    .mobile-only {
      display: none !important;
    }
  }

  .spacer {
    flex: 1;
  }

  .identity {
    align-items: center;
    gap: 0.5rem;
    min-width: 0;
  }
  .logo {
    flex-shrink: 0;
    border-radius: 50%;
  }
  .title {
    margin: 0;
    font: var(--m3-title-large);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .actions {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    flex-shrink: 0;
  }

  /* ── Icon button base ── */
  .icon-btn,
  .user-btn {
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
  .icon-btn:focus-visible,
  .user-btn:hover,
  .user-btn:focus-visible {
    background: var(--m3c-surface-container-high);
  }
  .user-btn {
    color: var(--m3c-primary);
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

  /* ── User menu dropdown ── */
  .user-menu-wrapper {
    position: relative;
  }
  .menu-backdrop {
    position: fixed;
    inset: 0;
    z-index: 900;
    border: 0;
    padding: 0;
    background: transparent;
    cursor: default;
  }
  .user-dropdown {
    position: absolute;
    top: calc(100% + 8px);
    right: 0;
    min-width: 220px;
    background: var(--m3c-surface-container-high);
    border: 1px solid var(--m3c-outline-variant);
    border-radius: 12px;
    box-shadow: var(--m3-elevation-2);
    z-index: 901;
    overflow: hidden;
  }
  .user-info {
    padding: 1rem 1rem 0.75rem;
  }
  .user-name {
    margin: 0;
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .user-email {
    margin: 0.125rem 0 0;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .divider {
    margin: 0;
    border: none;
    border-top: 1px solid var(--m3c-outline-variant);
  }
  .menu-item {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    width: 100%;
    padding: 0.75rem 1rem;
    border: 0;
    background: transparent;
    font: var(--m3-label-large);
    text-align: left;
    cursor: pointer;
  }
  .logout-item {
    color: var(--m3c-error);
  }
  .logout-item:hover,
  .logout-item:focus-visible {
    background: color-mix(in srgb, var(--m3c-error) 8%, transparent);
  }
</style>
