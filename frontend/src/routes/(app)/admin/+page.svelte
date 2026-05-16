<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { Button, Checkbox } from "m3-svelte";
  import { userDocStore } from "$lib/stores/userDoc";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { api, type UserDoc } from "$lib/api";
  import AdminUserRow from "$lib/components/AdminUserRow.svelte";
  import AdminUserCard from "$lib/components/AdminUserCard.svelte";

  let users = $state<UserDoc[]>([]);
  let filterPending = $state(false);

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

  let displayed = $derived(
    filterPending
      ? users.filter((u) => Object.keys(u.roles).length === 0)
      : users,
  );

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
  <h1 class="headline">Painel Administrativo</h1>

  <div class="toolbar">
    <label class="filter">
      <Checkbox>
        <input type="checkbox" bind:checked={filterPending} />
      </Checkbox>
      <span>Mostrar apenas aguardando aprovação</span>
    </label>

    {#if $userDocStore?.roles?.gestao === "admin"}
      <Button variant="text" onclick={() => goto("/admin/auditoria")}>
        Ver log de auditoria
      </Button>
    {/if}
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
  .toolbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    flex-wrap: wrap;
  }
  .filter {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    cursor: pointer;
    color: var(--m3c-on-surface);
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
