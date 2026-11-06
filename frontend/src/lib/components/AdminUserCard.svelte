<script lang="ts">
  import type { PessoaUsuario } from "$lib/types";
  import PessoaUsuarioCard from "./PessoaUsuarioCard.svelte";
  import UserRoleControl from "./UserRoleControl.svelte";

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

  let expanded = $state(false);

  let isPending = $derived(Object.keys(pessoa.roles).length === 0);

  let activeRoles = $derived.by(() => {
    const labels: string[] = [];
    if (pessoa.roles?.almoco) labels.push(pessoa.roles.almoco);
    if (pessoa.roles?.atendimento) labels.push(pessoa.roles.atendimento);
    if (pessoa.roles?.gestao) labels.push(pessoa.roles.gestao);
    if (pessoa.roles?.membros) labels.push(pessoa.roles.membros);
    return labels;
  });
</script>

<div class="user-row" class:pending={isPending} class:realcado>
  <div class="row-summary">
    <div class="row-identity">
      <PessoaUsuarioCard
        pessoaUsuario={pessoa}
        {viewerRoles}
        {onVinculoChange}
      />
      {#if !isPending && activeRoles.length}
        <span class="role-summary">{activeRoles.join(" · ")}</span>
      {/if}
    </div>
    <!-- Botão separado do bloco de identidade acima: PessoaUsuarioCard pode
    conter botões próprios (vínculo de login), e HTML não permite <button>
    aninhado — não dá pra envolver a linha inteira num único toggle. -->
    <button
      type="button"
      class="chevron-btn"
      aria-expanded={expanded}
      aria-label={expanded ? "Recolher papéis" : "Expandir papéis"}
      onclick={() => (expanded = !expanded)}
    >
      <span
        class="material-symbols-outlined chevron"
        class:rotated={expanded}
        aria-hidden="true">expand_more</span
      >
    </button>
  </div>

  {#if expanded}
    <div class="row-editor">
      <UserRoleControl
        {pessoa}
        {viewerRoles}
        canEdit={true}
        {onAlmocoChange}
        {onAtendimentoChange}
        {onGestaoChange}
        {onMembrosChange}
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
  /* Realce de conta nova (D11) — mesma disciplina de AdminUserRow.svelte:
     transição na entrada E na saída (classe removida após 4s em
     +page.svelte), sem transição sob prefers-reduced-motion. */
  .user-row {
    transition: background-color 1.5s ease-out;
  }
  .user-row.realcado {
    background-color: color-mix(in srgb, var(--m3c-primary) 12%, transparent);
  }
  @media (prefers-reduced-motion: reduce) {
    .user-row {
      transition: none;
    }
  }

  .row-summary {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    padding: 0.625rem 0;
    gap: 0.5rem;
  }

  .row-identity {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    flex: 1;
    min-width: 0;
  }
  .role-summary {
    font: var(--m3-label-small);
    color: var(--m3c-primary);
  }

  .chevron-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    width: 32px;
    height: 32px;
    border: 0;
    border-radius: 50%;
    background: transparent;
    cursor: pointer;
    color: inherit;
  }
  .chevron-btn:hover {
    background: color-mix(in srgb, var(--m3c-on-surface) 8%, transparent);
  }
  .chevron-btn:focus-visible {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 2px;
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
