<script lang="ts">
  import { Card } from "m3-svelte";
  import type { AuditEntry } from "$lib/types";

  type Props = { entry: AuditEntry };
  let { entry }: Props = $props();

  let formatted = $derived(
    new Date(entry.timestamp).toLocaleString("pt-BR", {
      day: "2-digit",
      month: "2-digit",
      year: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    }),
  );
</script>

<Card variant="outlined">
  <div class="card-inner">
    <dl>
      <dt>Data</dt>
      <dd>{formatted}</dd>
      <dt>Tipo</dt>
      <dd>{entry.entityType ?? "—"}</dd>
      <dt>Ator (UID)</dt>
      <dd class="mono">{entry.actorUid}</dd>
      <dt>Alvo (UID)</dt>
      <dd class="mono">{entry.targetUid}</dd>
      <dt>Ação</dt>
      <dd>{entry.action}</dd>
    </dl>
  </div>
</Card>

<style>
  .card-inner {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 1rem;
  }
  dl {
    margin: 0;
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 0.25rem 0.75rem;
  }
  dt {
    font: var(--m3-label-small);
    color: var(--m3c-on-surface-variant);
  }
  dd {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .mono {
    font-family: var(--m3-font-mono);
    font-size: 0.9em;
  }
</style>
