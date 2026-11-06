<script lang="ts">
  import { userDocStore, refreshUserDoc } from "$lib/stores/userDoc";
  import { refreshPessoaDoc } from "$lib/stores/pessoaDoc";
  import { refreshToken } from "$lib/stores/auth";
  import { api } from "$lib/api";
  import { snackbarStore } from "$lib/stores/snackbar";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";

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
      // D12: re-resolve o ponteiro ANTES de reler — sem este passo o botão
      // relê o mesmo ponteiro obsoleto indefinidamente, e é o único caminho
      // de recuperação que a pessoa presa tem na mão.
      try {
        await api.reresolverSessao();
      } catch (err) {
        // Falha da re-resolução NÃO aborta os dois refreshes seguintes: o
        // caso comum é nada estar obsoleto, e a pessoa aperta o botão só
        // para ver se ganhou papéis. O 409 (login sem Pessoa) vira snackbar
        // honesto, não silencioso.
        const message =
          err instanceof Error
            ? err.message
            : "não foi possível re-resolver a identidade deste login";
        snackbarStore.show({ text: message, severity: "error" });
      }
      // Re-resolve a cadeia inteira (BR-AUTH-012): userDoc primeiro (pode ter
      // ganhado/perdido pessoaId), depois pessoaDoc (papéis vivem lá agora) —
      // sem o segundo passo, papéis concedidos enquanto o listener de
      // pessoas/{pessoaId} estava derrubado ficam invisíveis pro botão.
      await refreshUserDoc();
      await refreshPessoaDoc();
    } finally {
      refreshing = false;
    }
  }
</script>

<section class="page">
  <EmptyState
    icon="hourglass_empty"
    title="Aguardando aprovação"
    description="Peça ao líder da sua equipe para liberar seu acesso — geralmente é resolvido na hora."
  >
    <p class="redirect-hint">Você será redirecionado automaticamente.</p>

    {#if $userDocStore}
      <p class="user-meta">
        Cadastrado em {formatDate($userDocStore.createdAt)}
        ({elapsed($userDocStore.createdAt)})
      </p>
    {/if}

    <button
      class="refresh-btn"
      type="button"
      disabled={refreshing}
      aria-busy={refreshing}
      onclick={handleRefresh}
      data-testid="refresh-btn"
    >
      {#if refreshing}
        <LoadingFeedback variant="spinner" size={18} />
        <span>Verificando…</span>
      {:else}
        <span class="material-symbols-outlined" aria-hidden="true">refresh</span
        >
        <span>Verificar agora</span>
      {/if}
    </button>
  </EmptyState>
</section>

<style>
  .page {
    min-height: calc(100dvh - 64px - var(--ambiente-faixa-altura, 0px));
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 2rem 1.5rem;
  }

  .redirect-hint {
    margin: 0;
    font-size: 0.8125rem;
    color: var(--m3c-on-surface-variant);
    text-align: center;
  }

  .user-meta {
    margin: 0 0 0.75rem;
    font-size: 0.875rem;
    color: var(--m3c-on-surface-variant);
    text-align: center;
  }

  .refresh-btn {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.625rem 1.25rem;
    min-height: 44px;
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
    border: none;
    border-radius: 9999px;
    font-size: 0.9375rem;
    font-weight: 500;
    cursor: pointer;
    transition: filter 120ms ease;
  }

  .refresh-btn:hover:not(:disabled) {
    filter: brightness(0.95);
  }

  .refresh-btn:focus-visible {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 2px;
  }

  .refresh-btn:disabled {
    opacity: 0.65;
    cursor: not-allowed;
  }

  .refresh-btn .material-symbols-outlined {
    font-size: 20px;
  }
</style>
