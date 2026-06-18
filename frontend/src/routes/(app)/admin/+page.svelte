<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { Button } from "m3-svelte";
  import { userDocStore } from "$lib/stores/userDoc";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { api, type UserDoc } from "$lib/api";
  import AdminUserRow from "$lib/components/AdminUserRow.svelte";
  import AdminUserCard from "$lib/components/AdminUserCard.svelte";
  import PageHeader from "$lib/components/PageHeader.svelte";

  type Filter =
    | "todos"
    | "ativos"
    | "aguardando"
    | "almoco"
    | "atendimento"
    | "gestao";

  const FILTERS: { value: Filter; label: string }[] = [
    { value: "todos", label: "Todos" },
    { value: "ativos", label: "Ativos" },
    { value: "aguardando", label: "Aguardando" },
    { value: "almoco", label: "Almoço" },
    { value: "atendimento", label: "Atendimento" },
    { value: "gestao", label: "Gestão" },
  ];

  let users = $state<UserDoc[]>([]);
  let activeFilter = $state<Filter>("todos");

  onMount(async () => {
    try {
      users = await api.listUsers();
    } catch {
      snackbarStore.show({
        text: "Erro ao carregar usuários.",
        severity: "error",
      });
    }
  });

  let displayed = $derived.by(() => {
    switch (activeFilter) {
      case "ativos":
        return users.filter((u) => Object.keys(u.roles).length > 0);
      case "aguardando":
        return users.filter((u) => Object.keys(u.roles).length === 0);
      case "almoco":
        return users.filter((u) => u.roles?.almoco);
      case "atendimento":
        return users.filter((u) => u.roles?.atendimento);
      case "gestao":
        return users.filter((u) => u.roles?.gestao);
      default:
        return users;
    }
  });

  let viewerRoles = $derived($userDocStore?.roles ?? {});

  async function onAlmocoChange(uid: string, value: string): Promise<void> {
    try {
      const updated = await api.patchRoles(uid, { almoco: value || null });
      users = users.map((u) => (u.uid === uid ? updated : u));
    } catch (err: unknown) {
      snackbarStore.show({
        text: (err as Error).message,
        severity: "error",
      });
    }
  }

  async function onAtendimentoChange(
    uid: string,
    value: string,
  ): Promise<void> {
    try {
      const updated = await api.patchRoles(uid, {
        atendimento: value || null,
      });
      users = users.map((u) => (u.uid === uid ? updated : u));
    } catch (err: unknown) {
      snackbarStore.show({
        text: (err as Error).message,
        severity: "error",
      });
    }
  }

  async function onGestaoChange(uid: string, value: string): Promise<void> {
    try {
      const updated = await api.patchRoles(uid, { gestao: value || null });
      users = users.map((u) => (u.uid === uid ? updated : u));
    } catch (err: unknown) {
      snackbarStore.show({
        text: (err as Error).message,
        severity: "error",
      });
    }
  }
</script>

<section class="page">
  <PageHeader title="Painel Administrativo">
    {#if $userDocStore?.roles?.gestao === "admin"}
      <Button variant="text" onclick={() => goto("/admin/auditoria")}>
        Ver log de auditoria
      </Button>
    {/if}
  </PageHeader>

  <div class="toolbar">
    <div class="filter-chips" role="group" aria-label="Filtrar usuários">
      {#each FILTERS as f (f.value)}
        {@const active = activeFilter === f.value}
        <button
          type="button"
          class="filter-chip"
          class:active
          aria-pressed={active}
          onclick={() => (activeFilter = f.value)}
        >
          {f.label}
        </button>
      {/each}
    </div>
  </div>

  <div class="desktop-only">
    <table>
      <thead>
        <tr>
          <th>Nome</th>
          <th>E-mail</th>
          <th>Almoço</th>
          <th>Atendimento</th>
          <th>Gestão</th>
        </tr>
      </thead>
      <tbody>
        {#each displayed as user (user.uid)}
          <AdminUserRow
            {user}
            {viewerRoles}
            {onGestaoChange}
            {onAlmocoChange}
            {onAtendimentoChange}
          />
        {/each}
      </tbody>
    </table>
  </div>

  <div class="mobile-only">
    {#each displayed as user (user.uid)}
      <AdminUserCard
        {user}
        {viewerRoles}
        {onGestaoChange}
        {onAlmocoChange}
        {onAtendimentoChange}
      />
    {/each}
  </div>

  <p class="hint">
    Clique num papel para conceder acesso · Clique novamente para revogar
  </p>
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }
  .toolbar {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 1rem;
    flex-wrap: wrap;
  }
  .filter-chips {
    display: flex;
    flex-wrap: nowrap;
    gap: 0.375rem;
    overflow-x: auto;
    scrollbar-width: none;
    -webkit-overflow-scrolling: touch;
    justify-content: flex-end;
  }
  .filter-chips::-webkit-scrollbar {
    display: none;
  }
  .filter-chip {
    display: inline-flex;
    align-items: center;
    height: 32px;
    padding: 0 0.75rem;
    border: 1px solid var(--m3c-outline);
    border-radius: var(--m3-shape-full);
    background: transparent;
    color: var(--m3c-on-surface-variant);
    font: var(--m3-label-large);
    cursor: pointer;
    transition:
      background-color 120ms ease,
      color 120ms ease,
      border-color 120ms ease;
    white-space: nowrap;
  }
  .filter-chip:hover:not(.active) {
    background: color-mix(in srgb, var(--m3c-on-surface) 8%, transparent);
    color: var(--m3c-on-surface);
  }
  .filter-chip:focus-visible {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 2px;
  }
  .filter-chip.active {
    background: var(--m3c-secondary-container);
    border-color: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
    font-weight: 600;
  }
  .hint {
    margin: 0;
    font: var(--m3-label-small);
    font-size: 0.625rem;
    font-weight: 400;
    color: var(--m3c-on-surface-variant);
    opacity: 0.6;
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
  :global(tbody tr:nth-child(even)) {
    background: color-mix(in srgb, var(--m3c-on-surface) 4%, transparent);
  }
  .desktop-only {
    display: block;
  }
  .mobile-only {
    display: none;
    flex-direction: column;
    background: var(--m3c-surface-container-low);
    border-radius: var(--m3-shape-medium);
    padding: 0 0.75rem;
    overflow: hidden;
  }
  @media (max-width: 599px) {
    .desktop-only {
      display: none;
    }
    .mobile-only {
      display: flex;
    }
    .toolbar {
      justify-content: flex-start;
    }
    .filter-chips {
      display: grid;
      grid-template-columns: repeat(3, 1fr);
      overflow-x: unset;
      width: 100%;
    }
    .filter-chip {
      justify-content: center;
      width: 100%;
    }
  }
</style>
