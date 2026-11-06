<script lang="ts">
  import { canEditModule } from "$lib/admin";
  import type { PessoaUsuario } from "$lib/types";
  import RoleChipGroup from "./RoleChipGroup.svelte";

  type Props = {
    pessoa: PessoaUsuario;
    viewerRoles: Record<string, string>;
    canEdit: boolean;
    onAlmocoChange: (pessoaId: string, value: string) => void;
    onAtendimentoChange: (pessoaId: string, value: string) => void;
    onGestaoChange: (pessoaId: string, value: string) => void;
    onMembrosChange: (pessoaId: string, value: string) => void;
  };

  let {
    pessoa,
    viewerRoles,
    canEdit,
    onAlmocoChange,
    onAtendimentoChange,
    onGestaoChange,
    onMembrosChange,
  }: Props = $props();

  let canEditAlmoco = $derived(canEdit && canEditModule(viewerRoles, "almoco"));
  let canEditAtendimento = $derived(
    canEdit && canEditModule(viewerRoles, "atendimento"),
  );
  let canEditGestao = $derived(canEdit && viewerRoles.gestao === "admin");
  let canEditMembros = $derived(
    canEdit && canEditModule(viewerRoles, "membros"),
  );

  const ALMOCO_OPTS = [{ label: "voluntário", value: "voluntario" }];
  const ATEND_OPTS = [
    { label: "voluntário", value: "voluntario" },
    { label: "atendente", value: "atendente" },
  ];
  const GESTAO_OPTS = [
    { label: "delegador", value: "delegador" },
    { label: "admin", value: "admin" },
  ];
  const MEMBROS_OPTS = [
    { label: "voluntário", value: "voluntario" },
    { label: "secretário", value: "secretario" },
  ];
</script>

<div class="role-control">
  <div class="role-row">
    <span class="role-label">Almoço</span>
    <RoleChipGroup
      opts={ALMOCO_OPTS}
      current={pessoa.roles?.almoco ?? ""}
      canEdit={canEditAlmoco}
      ariaLabel="Papel no módulo Almoço"
      onChange={(v) => onAlmocoChange(pessoa.pessoaId, v)}
    />
  </div>

  <div class="role-row">
    <span class="role-label">Atendimento</span>
    <RoleChipGroup
      opts={ATEND_OPTS}
      current={pessoa.roles?.atendimento ?? ""}
      canEdit={canEditAtendimento}
      ariaLabel="Papel no módulo Atendimento"
      onChange={(v) => onAtendimentoChange(pessoa.pessoaId, v)}
    />
  </div>

  <div class="role-row">
    <span class="role-label">Gestão</span>
    <RoleChipGroup
      opts={GESTAO_OPTS}
      current={pessoa.roles?.gestao ?? ""}
      canEdit={canEditGestao}
      ariaLabel="Papel no módulo Gestão"
      onChange={(v) => onGestaoChange(pessoa.pessoaId, v)}
    />
  </div>

  <div class="role-row">
    <span class="role-label">Membros</span>
    <RoleChipGroup
      opts={MEMBROS_OPTS}
      current={pessoa.roles?.membros ?? ""}
      canEdit={canEditMembros}
      ariaLabel="Papel no módulo Membros"
      onChange={(v) => onMembrosChange(pessoa.pessoaId, v)}
    />
  </div>
</div>

<style>
  .role-control {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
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
