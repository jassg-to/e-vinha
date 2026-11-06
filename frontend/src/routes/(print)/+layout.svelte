<script lang="ts">
  // Guard de auth do route group (print) — folhas standalone de impressão, sem
  // AppBar nem navegação do app. Espelha o gate de auth de (app)/+layout.svelte
  // em versão enxuta: sem escape-hatch e sem redirect de /espera (o guard de
  // papel de (print)/almoco/+layout.svelte trata sem-papel mandando para "/",
  // que então cai em /espera pelo (app)).
  //
  // Render gateado até sessaoStore sair de "carregando" para não vazar a folha
  // antes do perfil resolver — e, por consequência, o onMount da página (que
  // chama listEventos e exige token) só dispara depois do gate. AD-005/AD-006.
  import { goto } from "$app/navigation";
  import { browser } from "$app/environment";
  import { page } from "$app/stores";
  import { authStore } from "$lib/stores/auth";
  import { sessaoStore } from "$lib/stores/sessao";

  let { children } = $props();

  $effect(() => {
    if (!browser) return;
    const auth = $authStore;
    if (auth.loading) return;
    if (!auth.user) {
      const redirect = $page.url.pathname;
      goto(`/login?redirect=${encodeURIComponent(redirect)}`);
    }
  });
</script>

{#if $authStore.loading || !$authStore.user}
  <p class="loading">Carregando…</p>
{:else if $sessaoStore.estado === "carregando"}
  <p class="loading">Carregando perfil…</p>
{:else if $sessaoStore.estado === "irrecuperavel"}
  <p class="loading">
    Não conseguimos carregar seu perfil. Tente sair e entrar novamente.
  </p>
{:else}
  {@render children?.()}
{/if}

<style>
  .loading {
    padding: 2rem;
    text-align: center;
    color: var(--m3c-on-surface-variant);
    font: var(--m3-body-large);
  }
</style>
