<script lang="ts">
  import { goto } from "$app/navigation";
  import { Button } from "m3-svelte";
</script>

<section class="page">
  <h1 class="headline">Atendimento Fraterno</h1>
  <p class="body">Em desenvolvimento.</p>
  <Button variant="text" onclick={() => goto("/")}>← Voltar ao hub</Button>
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 1rem;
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
</style>
