<script lang="ts">
  import { canEditModule } from "$lib/admin";
  import type { UserDoc } from "$lib/types";
  import RoleChipGroup from "./RoleChipGroup.svelte";

  type Props = {
    user: UserDoc;
    viewerRoles: Record<string, string>;
    canEdit: boolean;
    onAlmocoChange: (uid: string, value: string) => void;
    onAtendimentoChange: (uid: string, value: string) => void;
    onGestaoChange: (uid: string, value: string) => void;
  };

  let {
    user,
    viewerRoles,
    canEdit,
    onAlmocoChange,
    onAtendimentoChange,
    onGestaoChange,
  }: Props = $props();

  let canEditAlmoco = $derived(canEdit && canEditModule(viewerRoles, "almoco"));
  let canEditAtendimento = $derived(
    canEdit && canEditModule(viewerRoles, "atendimento"),
  );
  let canEditGestao = $derived(canEdit && viewerRoles.gestao === "admin");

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

<div class="role-control">
  <div class="role-row">
    <span class="role-label">Almoço</span>
    <RoleChipGroup
      opts={ALMOCO_OPTS}
      current={user.roles?.almoco ?? ""}
      canEdit={canEditAlmoco}
      ariaLabel="Papel no módulo Almoço"
      onChange={(v) => onAlmocoChange(user.uid, v)}
    />
  </div>

  <div class="role-row">
    <span class="role-label">Atendimento</span>
    <RoleChipGroup
      opts={ATEND_OPTS}
      current={user.roles?.atendimento ?? ""}
      canEdit={canEditAtendimento}
      ariaLabel="Papel no módulo Atendimento"
      onChange={(v) => onAtendimentoChange(user.uid, v)}
    />
  </div>

  <div class="role-row">
    <span class="role-label">Gestão</span>
    <RoleChipGroup
      opts={GESTAO_OPTS}
      current={user.roles?.gestao ?? ""}
      canEdit={canEditGestao}
      ariaLabel="Papel no módulo Gestão"
      onChange={(v) => onGestaoChange(user.uid, v)}
    />
  </div>
</div>

<style>
  .role-control {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 0.5rem 0.375rem;
    border-top: 1px solid var(--m3c-outline-variant);
    padding-top: 0.625rem;
    margin-top: 0.25rem;
  }
  .role-row {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 0.375rem;
  }
  .role-label {
    font: var(--m3-label-small);
    color: var(--m3c-on-surface-variant);
  }
</style>
