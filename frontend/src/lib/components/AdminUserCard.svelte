<script lang="ts">
  import { Card, Select } from "m3-svelte";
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

<Card variant="outlined">
  <div class="card-inner">
    <dl>
      <dt>Nome</dt>
      <dd>{user.displayName}</dd>
      <dt>E-mail</dt>
      <dd>{user.email}</dd>
    </dl>

    <div class="field">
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
    </div>

    <div class="field">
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
    </div>

    <div class="field">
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
    </div>
  </div>
</Card>

<style>
  .card-inner {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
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
  .field {
    margin-top: 0.5rem;
  }
</style>
