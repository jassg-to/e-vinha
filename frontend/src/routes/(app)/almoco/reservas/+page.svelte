<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { api } from "$lib/api";
  import { todayTorontoISO } from "$lib/format";
  import { eventoMaisProximo } from "$lib/eventoSelecao";
  import { snackbarStore } from "$lib/stores/snackbar";

  // Atalho: abre as reservas do evento padrão (o mais próximo de hoje, inclusive
  // pelo recuo fora da janela). replaceState para o "voltar" não cair de novo
  // aqui e redirecionar outra vez.
  onMount(async () => {
    try {
      const eventos = await api.listEventos();
      const padrao = eventoMaisProximo(eventos, todayTorontoISO());
      if (!padrao) {
        goto("/almoco/eventos", { replaceState: true });
      } else {
        goto(`/almoco/eventos/${padrao.id}/reservas`, { replaceState: true });
      }
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      goto("/almoco/eventos", { replaceState: true });
    }
  });
</script>

<p class="info">Carregando...</p>

<style>
  .info {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
</style>
