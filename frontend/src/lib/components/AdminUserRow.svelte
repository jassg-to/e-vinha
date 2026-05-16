<script lang="ts">
  import { Select } from "m3-svelte";
  import { canEditModule } from "$lib/admin";
  import type { UserDoc } from "$lib/types";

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

  let canEditAlmoco = $derived(canEditModule(viewerRoles, "almoco"));
  let canEditAtendimento = $derived(canEditModule(viewerRoles, "atendimento"));
  let canEditGestao = $derived(viewerRoles.gestao === "admin");
</script>

<tr>
  <td>{user.displayName}</td>
  <td>{user.email}</td>
  <td>
    <Select
      label="Almoço"
      value={user.roles?.almoco ?? ""}
      disabled={!canEditAlmoco}
      options={[
        { text: "—", value: "" },
        { text: "membro", value: "membro" },
      ]}
      onchange={(e) =>
        onAlmocoChange(user.uid, (e.target as HTMLSelectElement).value)}
    />
  </td>
  <td>
    <Select
      label="Atendimento"
      value={user.roles?.atendimento ?? ""}
      disabled={!canEditAtendimento}
      options={[
        { text: "—", value: "" },
        { text: "membro", value: "membro" },
        { text: "atendente", value: "atendente" },
      ]}
      onchange={(e) =>
        onAtendimentoChange(user.uid, (e.target as HTMLSelectElement).value)}
    />
  </td>
  <td>
    <Select
      label="Gestão"
      value={user.roles?.gestao ?? ""}
      disabled={!canEditGestao}
      options={[
        { text: "—", value: "" },
        { text: "delegador", value: "delegador" },
        { text: "admin", value: "admin" },
      ]}
      onchange={(e) =>
        onGestaoChange(user.uid, (e.target as HTMLSelectElement).value)}
    />
  </td>
</tr>

<style>
  td {
    padding: 0.5rem 0.75rem;
    color: var(--m3c-on-surface);
    border-bottom: 1px solid var(--m3c-outline-variant);
    font: var(--m3-body-medium);
    vertical-align: middle;
  }
</style>
