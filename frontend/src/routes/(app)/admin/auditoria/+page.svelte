<script lang="ts">
  import { goto } from "$app/navigation";
  import { Button, TextField } from "m3-svelte";
  import { api, type AuditEntry } from "$lib/api";
  import { snackbarStore } from "$lib/stores/snackbar";
  import AuditEntryCard from "$lib/components/AuditEntryCard.svelte";

  let actorUid = $state("");
  let targetUid = $state("");
  let entries = $state<AuditEntry[]>([]);
  let loaded = $state(false);

  async function load(): Promise<void> {
    try {
      entries = await api.getAudit({
        actorUid: actorUid || undefined,
        targetUid: targetUid || undefined,
      });
      loaded = true;
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }

  function formatDate(iso: string): string {
    return new Date(iso).toLocaleString("pt-BR", {
      day: "2-digit",
      month: "2-digit",
      year: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  }

  function onSubmit(e: SubmitEvent): void {
    e.preventDefault();
    load();
  }
</script>

<section class="page">
  <h1 class="headline">Log de Auditoria</h1>

  <Button variant="text" onclick={() => goto("/admin")}>← Painel Admin</Button>

  <form onsubmit={onSubmit} class="filter-form">
    <TextField label="UID do actor" bind:value={actorUid} />
    <TextField label="UID do alvo" bind:value={targetUid} />
    <Button variant="filled" type="submit">Filtrar</Button>
  </form>

  {#if loaded}
    {#if entries.length === 0}
      <p class="empty">Nenhum registro encontrado.</p>
    {:else}
      <div class="desktop-only">
        <table>
          <thead>
            <tr>
              <th>Data/Hora</th>
              <th>Tipo</th>
              <th>Actor</th>
              <th>Alvo</th>
              <th>Ação</th>
            </tr>
          </thead>
          <tbody>
            {#each entries as entry (entry.id)}
              <tr>
                <td>{formatDate(entry.timestamp)}</td>
                <td>{entry.entityType ?? "—"}</td>
                <td class="mono">{entry.actorUid}</td>
                <td class="mono">{entry.targetUid}</td>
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
  {/if}
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }
  .headline {
    margin: 0;
    font: var(--m3-headline-small);
    color: var(--m3c-on-surface);
  }
  .filter-form {
    display: flex;
    flex-wrap: wrap;
    gap: 0.75rem;
    align-items: flex-end;
  }
  .empty {
    margin: 0;
    color: var(--m3c-on-surface-variant);
    font: var(--m3-body-medium);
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
  }
  td {
    padding: 0.5rem 0.75rem;
    border-bottom: 1px solid var(--m3c-outline-variant);
    font: var(--m3-body-medium);
  }
  .mono {
    font-family: var(--m3-font-mono);
    font-size: 0.9em;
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
