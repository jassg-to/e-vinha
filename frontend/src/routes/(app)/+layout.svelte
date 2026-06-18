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
  <div class="splash" role="status" aria-label="Carregando">
    <img
      src="/logo-mandala.svg"
      alt=""
      class="splash-logo"
      aria-hidden="true"
      width="72"
      height="72"
    />
    <p class="splash-label">Carregando…</p>
  </div>
{:else if $userDocStore === null}
  <div class="splash" role="status" aria-label="Carregando perfil">
    <img
      src="/logo-mandala.svg"
      alt=""
      class="splash-logo"
      aria-hidden="true"
      width="72"
      height="72"
    />
    <p class="splash-label">Carregando perfil…</p>
    {#if showEscape}
      <div class="splash-escape">
        <p class="hint">Está demorando mais que o normal.</p>
        <button type="button" class="escape-btn" onclick={handleLogout}
          >Sair</button
        >
      </div>
    {/if}
  </div>
{:else}
  <div
    class="app-shell"
    class:has-nav={sections.some((s) => s.items.length > 0)}
  >
    <AppBar {sections} />
    <main>{@render children?.()}</main>
  </div>
{/if}

<style>
  @media (min-width: 1024px) {
    .app-shell.has-nav {
      margin-left: 88px;
    }
  }
  .splash {
    min-height: 100dvh;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 1.25rem;
    background: var(--m3c-surface);
  }
  .splash-logo {
    border-radius: 50%;
    animation: splash-pulse 2s ease-in-out infinite;
  }
  @keyframes splash-pulse {
    0%,
    100% {
      opacity: 0.6;
      transform: scale(1);
    }
    50% {
      opacity: 1;
      transform: scale(1.06);
    }
  }
  .splash-label {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
    letter-spacing: 0.02em;
  }
  .splash-escape {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.75rem;
    margin-top: 0.5rem;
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
