<script lang="ts">
  import type { UserDoc } from "$lib/types";
  import UserRoleControl from "./UserRoleControl.svelte";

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

  let expanded = $state(false);

  let isPending = $derived(Object.keys(user.roles).length === 0);

  let activeRoles = $derived.by(() => {
    const labels: string[] = [];
    if (user.roles?.almoco) labels.push(user.roles.almoco);
    if (user.roles?.atendimento) labels.push(user.roles.atendimento);
    if (user.roles?.gestao) labels.push(user.roles.gestao);
    return labels;
  });
</script>

<div class="user-row" class:pending={isPending}>
  <button
    type="button"
    class="row-summary"
    aria-expanded={expanded}
    onclick={() => (expanded = !expanded)}
  >
    <div class="row-identity">
      <span class="row-name">{user.displayName}</span>
      <div class="row-meta">
        <span class="row-email">{user.email}</span>
        {#if isPending}
          <span
            class="material-symbols-outlined pending-icon"
            title="Aguardando aprovação"
            aria-label="Aguardando aprovação">schedule</span
          >
        {:else if activeRoles.length}
          <span class="role-summary">{activeRoles.join(" · ")}</span>
        {/if}
      </div>
    </div>
    <span
      class="material-symbols-outlined chevron"
      class:rotated={expanded}
      aria-hidden="true">expand_more</span
    >
  </button>

  {#if expanded}
    <div class="row-editor">
      <UserRoleControl
        {user}
        {viewerRoles}
        canEdit={true}
        {onAlmocoChange}
        {onAtendimentoChange}
        {onGestaoChange}
      />
    </div>
  {/if}
</div>

<style>
  .user-row {
    border-bottom: 1px solid var(--m3c-outline-variant);
  }
  .user-row:last-child {
    border-bottom: none;
  }
  .user-row.pending {
    opacity: 0.55;
  }

  .row-summary {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    padding: 0.625rem 0;
    gap: 0.5rem;
    border: 0;
    background: transparent;
    cursor: pointer;
    text-align: left;
    color: inherit;
  }
  .row-summary:focus-visible {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 2px;
    border-radius: 4px;
  }

  .row-identity {
    display: flex;
    flex-direction: column;
    gap: 0.125rem;
    flex: 1;
    min-width: 0;
  }
  .row-name {
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .row-meta {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  .row-email {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .role-summary {
    font: var(--m3-label-small);
    color: var(--m3c-primary);
  }
  .pending-icon {
    font-size: 14px;
    color: var(--m3c-on-surface-variant);
    flex-shrink: 0;
  }

  .chevron {
    font-size: 20px;
    color: var(--m3c-on-surface-variant);
    flex-shrink: 0;
    transition: transform 200ms ease;
  }
  .chevron.rotated {
    transform: rotate(180deg);
  }

  .row-editor {
    padding-bottom: 0.75rem;
  }
</style>
