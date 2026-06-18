<script lang="ts">
  import { onMount } from "svelte";
  import { api, type AuditEntry } from "$lib/api";
  import { snackbarStore } from "$lib/stores/snackbar";
  import AuditEntryCard from "$lib/components/AuditEntryCard.svelte";
  import AuditFilter from "$lib/components/AuditFilter.svelte";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";

  let allEntries = $state<AuditEntry[]>([]);
  let entries = $state<AuditEntry[]>([]);
  let loaded = $state(false);

  onMount(async () => {
    try {
      allEntries = await api.getAudit({});
      entries = allEntries;
      loaded = true;
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      loaded = true;
    }
  });

  function formatDate(iso: string): string {
    return new Date(iso).toLocaleString("pt-BR", {
      day: "2-digit",
      month: "2-digit",
      year: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  }

  function handleFilter(params: { nome?: string; acao?: string }): void {
    entries = allEntries.filter((e) => {
      const nomeOk =
        !params.nome ||
        e.action.toLowerCase().includes(params.nome.toLowerCase());
      const acaoOk =
        !params.acao ||
        e.action.toLowerCase().includes(params.acao.toLowerCase());
      return nomeOk && acaoOk;
    });
  }
</script>

<section class="page">
  <PageHeader
    title="Log de Auditoria"
    backHref="/admin"
    backLabel="Painel Admin"
  />

  <AuditFilter onFilter={handleFilter} />

  {#if !loaded}
    <LoadingFeedback variant="spinner" label="Carregando registros…" />
  {:else if entries.length === 0}
    <EmptyState
      icon="search"
      title="Nenhum registro"
      description="Nenhuma entrada encontrada para os filtros aplicados."
    />
  {:else}
    <div class="desktop-only">
      <table>
        <thead>
          <tr>
            <th>Data/Hora</th>
            <th>Tipo</th>
            <th>Ação</th>
          </tr>
        </thead>
        <tbody>
          {#each entries as entry (entry.id)}
            <tr>
              <td>{formatDate(entry.timestamp)}</td>
              <td>{entry.entityType ?? "—"}</td>
              <td>{entry.action}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="mobile-only">
      {#each entries as entry (entry.id)}
        <AuditEntryCard {entry} />
      {/each}
    </div>
  {/if}
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    background: var(--m3c-surface-container-low);
    color: var(--m3c-on-surface);
    border-radius: var(--m3-shape-medium);
    overflow: hidden;
  }
  th {
    text-align: left;
    padding: 0.75rem;
    background: var(--m3c-surface-container-high);
    color: var(--m3c-on-surface);
    font: var(--m3-title-small);
    font-weight: 700;
  }
  td {
    padding: 0.5rem 0.75rem;
    border-bottom: 1px solid var(--m3c-outline-variant);
    font: var(--m3-body-medium);
  }
  .desktop-only {
    display: block;
  }
  .mobile-only {
    display: none;
    flex-direction: column;
    gap: 0.75rem;
  }
  @media (max-width: 599px) {
    .desktop-only {
      display: none;
    }
    .mobile-only {
      display: flex;
    }
  }
</style>
