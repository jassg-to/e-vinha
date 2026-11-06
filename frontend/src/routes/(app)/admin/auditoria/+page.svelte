<script lang="ts">
  import { onMount } from "svelte";
  import { api, type AuditEntry } from "$lib/api";
  import { snackbarStore } from "$lib/stores/snackbar";
  import AuditEntryCard from "$lib/components/AuditEntryCard.svelte";
  import AuditFilter from "$lib/components/AuditFilter.svelte";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";

  // `allEntries` é o conjunto devolvido pela ÚLTIMA busca no servidor (todas,
  // ou as de um ator). `entries` é ele depois do refino local por ação.
  let allEntries = $state<AuditEntry[]>([]);
  let entries = $state<AuditEntry[]>([]);
  let loaded = $state(false);
  let filtrando = $state(false);

  onMount(async () => {
    await carregar({});
    loaded = true;
  });

  // Busca no backend por ator (P5/D8): `actorPessoaId` vai como query param e
  // usa o índice composto actorPessoaId+timestamp. Antes esta tela lia a
  // coleção de audit inteira e filtrava tudo em memória — não escala, e não
  // era o filtro por pessoa que o Analyst pede.
  async function carregar(params: {
    actorPessoaId?: string;
    acao?: string;
  }): Promise<void> {
    filtrando = true;
    try {
      allEntries = await api.getAudit({ actorPessoaId: params.actorPessoaId });
      aplicarAcao(params.acao);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      filtrando = false;
    }
  }

  // `acao` fica no cliente: é busca por substring, para a qual não há índice,
  // e o campo já vem em cada entrada do conjunto lido.
  function aplicarAcao(acao?: string): void {
    entries = acao
      ? allEntries.filter((e) =>
          e.action.toLowerCase().includes(acao.toLowerCase()),
        )
      : allEntries;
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

  function handleFilter(params: {
    actorPessoaId?: string;
    acao?: string;
  }): void {
    void carregar(params);
  }
</script>

<section class="page">
  <PageHeader
    title="Log de Auditoria"
    backHref="/admin"
    backLabel="Painel Admin"
  />

  <AuditFilter onFilter={handleFilter} />

  {#if !loaded || filtrando}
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
            <th>Autor</th>
            <th>Tipo</th>
            <th>Ação</th>
          </tr>
        </thead>
        <tbody>
          {#each entries as entry (entry.id)}
            <tr>
              <td>{formatDate(entry.timestamp)}</td>
              <td>{entry.actorNome}</td>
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
