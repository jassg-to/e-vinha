<script lang="ts">
  import { canEditModule } from "$lib/admin";
  import type { PessoaUsuario } from "$lib/types";
  import PessoaUsuarioCard from "./PessoaUsuarioCard.svelte";
  import RoleChipGroup from "./RoleChipGroup.svelte";

  type Props = {
    pessoa: PessoaUsuario;
    viewerRoles: Record<string, string>;
    onGestaoChange: (pessoaId: string, value: string) => void;
    onAlmocoChange: (pessoaId: string, value: string) => void;
    onAtendimentoChange: (pessoaId: string, value: string) => void;
    onMembrosChange: (pessoaId: string, value: string) => void;
    onVinculoChange?: () => void;
    // realcado: conta nova detectada pelo stream em tempo real (D11,
    // realtime-painel-admin) — realce breve, nunca na primeira carga.
    realcado?: boolean;
  };

  let {
    pessoa,
    viewerRoles,
    onGestaoChange,
    onAlmocoChange,
    onAtendimentoChange,
    onMembrosChange,
    onVinculoChange,
    realcado = false,
  }: Props = $props();

  let isPending = $derived(Object.keys(pessoa.roles).length === 0);
  let canEditAlmoco = $derived(canEditModule(viewerRoles, "almoco"));
  let canEditAtendimento = $derived(canEditModule(viewerRoles, "atendimento"));
  let canEditGestao = $derived(viewerRoles.gestao === "admin");
  let canEditMembros = $derived(canEditModule(viewerRoles, "membros"));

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

<tr class:pending={isPending} class:realcado>
  <td>
    <PessoaUsuarioCard pessoaUsuario={pessoa} {viewerRoles} {onVinculoChange} />
  </td>
  <td>
    <RoleChipGroup
      opts={ALMOCO_OPTS}
      current={pessoa.roles?.almoco ?? ""}
      canEdit={canEditAlmoco}
      ariaLabel="Papel no módulo Almoço"
      onChange={(v) => onAlmocoChange(pessoa.pessoaId, v)}
    />
  </td>
  <td>
    <RoleChipGroup
      opts={ATEND_OPTS}
      current={pessoa.roles?.atendimento ?? ""}
      canEdit={canEditAtendimento}
      ariaLabel="Papel no módulo Atendimento"
      onChange={(v) => onAtendimentoChange(pessoa.pessoaId, v)}
    />
  </td>
  <td>
    <RoleChipGroup
      opts={GESTAO_OPTS}
      current={pessoa.roles?.gestao ?? ""}
      canEdit={canEditGestao}
      ariaLabel="Papel no módulo Gestão"
      onChange={(v) => onGestaoChange(pessoa.pessoaId, v)}
    />
  </td>
  <td>
    <RoleChipGroup
      opts={MEMBROS_OPTS}
      current={pessoa.roles?.membros ?? ""}
      canEdit={canEditMembros}
      ariaLabel="Papel no módulo Membros"
      onChange={(v) => onMembrosChange(pessoa.pessoaId, v)}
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
  tr.pending {
    opacity: 0.55;
  }
  /* Realce de conta nova (D11): a transição vale pra ENTRADA e pra SAÍDA —
     é a saída (classe removida após 4s em +page.svelte) que precisa
     esmaecer suavemente, não sumir de golpe. */
  tr {
    transition: background-color 1.5s ease-out;
  }
  tr.realcado {
    background-color: color-mix(in srgb, var(--m3c-primary) 12%, transparent);
  }
  @media (prefers-reduced-motion: reduce) {
    tr {
      transition: none;
    }
  }
</style>
