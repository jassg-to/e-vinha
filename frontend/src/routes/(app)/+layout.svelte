<script lang="ts">
  import { goto } from "$app/navigation";
  import { browser } from "$app/environment";
  import { page } from "$app/stores";
  import { authStore, signOut } from "$lib/stores/auth";
  import { userDocStore, unsubscribeUserDoc } from "$lib/stores/userDoc";
  import { buildNavSections } from "$lib/nav";
  import AppBar from "$lib/components/AppBar.svelte";

  let { children } = $props();

  let sections = $derived(buildNavSections($userDocStore));

  // Escape hatch para "Carregando perfil…": se o doc do usuário some (ex.: foi
  // removido do Firestore com o token ainda válido) o onSnapshot reporta
  // exists()===false e a store fica null — sem AppBar, sem botão de sair, preso.
  // Não dá pra deslogar automático: no primeiro login o onSnapshot também
  // dispara null por um instante até o /auth/sync criar o doc. Então revelamos
  // um "Sair" manual só após alguns segundos de espera.
  let showEscape = $state(false);
  $effect(() => {
    if (!browser) return;
    const stuck =
      !$authStore.loading && !!$authStore.user && $userDocStore === null;
    if (!stuck) {
      showEscape = false;
      return;
    }
    const timer = setTimeout(() => (showEscape = true), 4000);
    return () => clearTimeout(timer);
  });

  async function handleLogout(): Promise<void> {
    // Sequência canônica (CLAUDE.md): unsubscribe → signOut → goto.
    unsubscribeUserDoc();
    await signOut();
    await goto("/login");
  }

  $effect(() => {
    if (!browser) return;

    const auth = $authStore;
    const userDoc = $userDocStore;

    if (auth.loading) return;

    if (!auth.user) {
      const redirect = $page.url.pathname;
      goto(`/login?redirect=${encodeURIComponent(redirect)}`);
      return;
    }

    if (userDoc !== null) {
      const waiting = Object.keys(userDoc.roles).length === 0;

      if (waiting && $page.url.pathname !== "/espera") {
        goto("/espera");
      } else if (!waiting && $page.url.pathname === "/espera") {
        goto("/");
      }
    }
  });
</script>

{#if $authStore.loading || !$authStore.user}
  <p class="loading">Carregando…</p>
{:else if $userDocStore === null}
  <div class="loading-state">
    <p class="loading">Carregando perfil…</p>
    {#if showEscape}
      <p class="hint">Está demorando mais que o normal.</p>
      <button type="button" class="escape-btn" onclick={handleLogout}>
        Sair
      </button>
    {/if}
  </div>
{:else}
  <AppBar {sections} />
  <main>{@render children?.()}</main>
{/if}

<style>
  .loading-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.75rem;
    padding: 2rem;
  }
  .loading {
    padding: 2rem;
    text-align: center;
    color: var(--m3c-on-surface-variant);
    font: var(--m3-body-large);
  }
  .loading-state .loading {
    padding: 0;
  }
  .hint {
    margin: 0;
    text-align: center;
    color: var(--m3c-on-surface-variant);
    font: var(--m3-body-medium);
  }
  .escape-btn {
    min-height: 40px;
    padding: 0 1.5rem;
    border: 1px solid var(--m3c-outline);
    border-radius: var(--m3-shape-full);
    background: transparent;
    color: var(--m3c-primary);
    font: var(--m3-label-large);
    cursor: pointer;
    transition: background-color 120ms ease;
  }
  .escape-btn:hover,
  .escape-btn:focus-visible {
    background: var(--m3c-surface-container-high);
  }
  main {
    padding: 1rem;
    max-width: 1200px;
    margin: 0 auto;
  }
</style>
