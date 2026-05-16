<script lang="ts">
  import { Button, LoadingIndicator } from "m3-svelte";
  import { userDocStore, refreshUserDoc } from "$lib/stores/userDoc";
  import { refreshToken } from "$lib/stores/auth";

  let refreshing = $state(false);

  function formatDate(iso: string): string {
    return new Date(iso).toLocaleDateString("pt-BR", {
      day: "2-digit",
      month: "2-digit",
      year: "numeric",
    });
  }

  function elapsed(iso: string): string {
    const ms = Date.now() - new Date(iso).getTime();
    const days = Math.floor(ms / (1000 * 60 * 60 * 24));
    if (days === 0) return "hoje";
    if (days === 1) return "há 1 dia";
    return `há ${days} dias`;
  }

  async function handleRefresh(): Promise<void> {
    refreshing = true;
    try {
      await refreshToken();
      await refreshUserDoc();
    } finally {
      refreshing = false;
    }
  }
</script>

<section class="page">
  <h1 class="headline">Aguardando liberação</h1>

  {#if $userDocStore}
    <p class="body">{$userDocStore.displayName}</p>
    <p class="meta">
      Cadastrado em {formatDate($userDocStore.createdAt)} ({elapsed(
        $userDocStore.createdAt,
      )})
    </p>
  {/if}

  <p class="body">Peça ao líder da equipe para liberar seu acesso.</p>

  <Button variant="tonal" disabled={refreshing} onclick={handleRefresh}>
    {#if refreshing}
      <LoadingIndicator size={20} />
      Atualizando…
    {:else}
      Atualizar
    {/if}
  </Button>
</section>

<style>
  .page {
    max-width: 480px;
    margin: 2rem auto;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 1rem;
    text-align: center;
  }
  .headline {
    margin: 0;
    font: var(--m3-headline-small);
    color: var(--m3c-on-surface);
  }
  .body {
    margin: 0;
    font: var(--m3-body-large);
    color: var(--m3c-on-surface);
  }
  .meta {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
</style>
