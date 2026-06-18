<script lang="ts">
  import { canEditModule } from "$lib/admin";
  import type { UserDoc } from "$lib/types";
  import RoleChipGroup from "./RoleChipGroup.svelte";

  type Props = {
    user: UserDoc;
    viewerRoles: Record<string, string>;
    onGestaoChange: (uid: string, value: string) => void;
    onAlmocoChange: (uid: string, value: string) => void;
    onAtendimentoChange: (uid: string, value: string) => void;
  };

  let {
    user,
    viewerRoles,
    onGestaoChange,
    onAlmocoChange,
    onAtendimentoChange,
  }: Props = $props();

  let isPending = $derived(Object.keys(user.roles).length === 0);
  let canEditAlmoco = $derived(canEditModule(viewerRoles, "almoco"));
  let canEditAtendimento = $derived(canEditModule(viewerRoles, "atendimento"));
  let canEditGestao = $derived(viewerRoles.gestao === "admin");

  const ALMOCO_OPTS = [{ label: "membro", value: "membro" }];
  const ATEND_OPTS = [
    { label: "membro", value: "membro" },
    { label: "atendente", value: "atendente" },
  ];
  const GESTAO_OPTS = [
    { label: "delegador", value: "delegador" },
    { label: "admin", value: "admin" },
  ];
</script>

<tr class:pending={isPending}>
  <td>
    <div class="nome-cell">
      <span class="nome-text">{user.displayName}</span>
      {#if isPending}
        <span
          class="material-symbols-outlined pending-icon"
          title="Aguardando aprovação"
          aria-label="Aguardando aprovação">schedule</span
        >
      {/if}
    </div>
  </td>
  <td class="email-cell">{user.email}</td>
  <td>
    <RoleChipGroup
      opts={ALMOCO_OPTS}
      current={user.roles?.almoco ?? ""}
      canEdit={canEditAlmoco}
      ariaLabel="Papel no módulo Almoço"
      onChange={(v) => onAlmocoChange(user.uid, v)}
    />
  </td>
  <td>
    <RoleChipGroup
      opts={ATEND_OPTS}
      current={user.roles?.atendimento ?? ""}
      canEdit={canEditAtendimento}
      ariaLabel="Papel no módulo Atendimento"
      onChange={(v) => onAtendimentoChange(user.uid, v)}
    />
  </td>
  <td>
    <RoleChipGroup
      opts={GESTAO_OPTS}
      current={user.roles?.gestao ?? ""}
      canEdit={canEditGestao}
      ariaLabel="Papel no módulo Gestão"
      onChange={(v) => onGestaoChange(user.uid, v)}
    />
  </td>
</tr>

<style>
  td {
    padding: 0.625rem 0.75rem;
    color: var(--m3c-on-surface);
    border-bottom: 1px solid var(--m3c-outline-variant);
    font: var(--m3-body-medium);
    vertical-align: middle;
  }
  .nome-cell {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .nome-text {
    font: var(--m3-title-small);
  }
  .email-cell {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  tr.pending {
    opacity: 0.55;
  }
  .pending-icon {
    font-size: 16px;
    color: var(--m3c-on-surface-variant);
    flex-shrink: 0;
  }
</style>
