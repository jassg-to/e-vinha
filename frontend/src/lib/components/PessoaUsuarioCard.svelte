<script lang="ts">
  import type { PessoaUsuario } from "$lib/types";
  import VinculoLoginDialog from "./VinculoLoginDialog.svelte";

  type Props = {
    pessoaUsuario: PessoaUsuario;
    viewerRoles?: Record<string, string>;
    onVinculoChange?: () => void;
  };

  let { pessoaUsuario, viewerRoles = {}, onVinculoChange }: Props = $props();

  let isPending = $derived(Object.keys(pessoaUsuario.roles).length === 0);
  let temVariosLogins = $derived(pessoaUsuario.logins.length > 1);
  // Defesa em profundidade (Step 42): só admin vê os controles de vínculo —
  // o backend já gate `gestao == "admin"` (D4), isto só evita mostrar botões
  // que dariam 403 pra delegador/voluntário.
  let podeVincular = $derived(viewerRoles.gestao === "admin");
</script>

<div class="pessoa-identity">
  <div class="pessoa-nome">
    <span class="nome-text">{pessoaUsuario.nome}</span>
    {#if isPending}
      <span
        class="material-symbols-outlined pending-icon"
        title="Aguardando aprovação"
        aria-label="Aguardando aprovação">schedule</span
      >
    {/if}
  </div>
  <ul class="logins-list">
    {#each pessoaUsuario.logins as login (login.uid)}
      <li class="login-item">
        <span class="login-name">{login.displayName}</span>
        <span class="login-email">{login.email}</span>
        {#if podeVincular && onVinculoChange}
          <VinculoLoginDialog {login} onDone={onVinculoChange} />
        {/if}
      </li>
    {/each}
  </ul>
  {#if temVariosLogins}
    <p class="logins-hint">Os papéis valem para todos os logins acima.</p>
  {/if}
</div>

<style>
  .pessoa-identity {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    min-width: 0;
  }
  .pessoa-nome {
    display: flex;
    align-items: center;
    gap: 0.375rem;
  }
  .nome-text {
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .pending-icon {
    font-size: 16px;
    color: var(--m3c-on-surface-variant);
    flex-shrink: 0;
  }
  .logins-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.125rem;
  }
  .login-item {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.375rem;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .login-email {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .logins-hint {
    margin: 0;
    font: var(--m3-label-small);
    font-size: 0.6875rem;
    color: var(--m3c-on-surface-variant);
    opacity: 0.75;
  }
</style>
