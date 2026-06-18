<script lang="ts">
  import PageHeader from "$lib/components/PageHeader.svelte";
</script>

<section class="page">
  <PageHeader title="Atendimento Fraterno" backHref="/" backLabel="Início" />
  <p class="body">Em desenvolvimento.</p>
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 1rem;
  }
  .body {
    margin: 0;
    font: var(--m3-body-large);
    color: var(--m3c-on-surface);
  }
</style>
