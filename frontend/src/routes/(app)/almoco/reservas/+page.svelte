<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { api } from "$lib/api";
  import { todayTorontoISO } from "$lib/format";

  onMount(async () => {
    const eventos = await api.listEventos(); // ordenados date DESC
    const today = todayTorontoISO();
    const proximo = eventos
      .filter((e) => e.date >= today)
      .sort((a, b) => a.date.localeCompare(b.date))[0];
    if (!proximo) {
      goto("/almoco/eventos");
    } else {
      goto(`/almoco/eventos/${proximo.id}/reservas`);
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
