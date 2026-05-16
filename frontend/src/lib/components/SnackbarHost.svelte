<script lang="ts">
  import { browser } from "$app/environment";
  import { SnackbarItem } from "m3-svelte";
  import { snackbarStore } from "$lib/stores/snackbar";
</script>

{#if browser && $snackbarStore.current}
  {@const m = $snackbarStore.current}
  <div class="snackbar-host" role="status" aria-live="polite">
    <SnackbarItem>
      <p class="msg">
        {m.text}{#if m.count > 1}&nbsp;×{m.count}{/if}
      </p>
      <button
        type="button"
        class="close"
        aria-label="Fechar mensagem"
        onclick={() => snackbarStore.dismiss(m.id)}
      >
        <span class="material-symbols-outlined" aria-hidden="true">close</span>
      </button>
    </SnackbarItem>
  </div>
{/if}

<style>
  .snackbar-host {
    position: fixed;
    bottom: 1rem;
    left: 50%;
    transform: translateX(-50%);
    z-index: 1000;
    max-width: min(90vw, 480px);
    pointer-events: auto;
  }
  .msg {
    margin: 0;
    color: var(--m3c-inverse-on-surface);
  }
  .close {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 32px;
    height: 32px;
    padding: 0;
    border: 0;
    border-radius: var(--m3-shape-full);
    background: transparent;
    color: var(--m3c-inverse-primary);
    cursor: pointer;
  }
  .close:hover,
  .close:focus-visible {
    background: rgba(255, 255, 255, 0.08);
  }
  .material-symbols-outlined {
    font-size: 20px;
    line-height: 1;
  }
</style>
