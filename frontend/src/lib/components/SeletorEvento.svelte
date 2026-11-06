<script lang="ts">
  import type { Evento } from "$lib/types";
  import { formatDateBR } from "$lib/format";

  // Seletor de evento do Almoço (Caixa, Cozinha, Folha, Reservas). Não sabe de
  // URL, navegação nem listener: a tela decide o que fazer em `onescolher`.
  // Devolver `false` recusa a troca e o <select> volta ao evento atual (o
  // `value` do Svelte é só de ida; sem o revert, o DOM mostraria o recusado).
  type Props = {
    opcoes: Evento[];
    selecionadoId: string | null;
    aviso: string | null;
    disabled?: boolean;
    onescolher: (id: string) => boolean | void;
  };

  let {
    opcoes,
    selecionadoId,
    aviso,
    disabled = false,
    onescolher,
  }: Props = $props();

  const uid = $props.id();

  function aoMudar(e: Event & { currentTarget: HTMLSelectElement }): void {
    const alvo = e.currentTarget;
    const resposta = onescolher(alvo.value);
    if (resposta === false) alvo.value = selecionadoId ?? "";
  }
</script>

<div class="seletor-evento">
  <div class="linha">
    <label for="{uid}-select">Evento</label>
    <select
      id="{uid}-select"
      value={selecionadoId ?? ""}
      {disabled}
      onchange={aoMudar}
    >
      <option value="" disabled>Escolha um evento</option>
      {#each opcoes as e (e.id)}
        <option value={e.id}>{formatDateBR(e.date)}</option>
      {/each}
    </select>
  </div>
  {#if aviso !== null}
    <div class="aviso" role="status">
      <span class="material-symbols-outlined" aria-hidden="true">info</span>
      <span>{aviso}</span>
    </div>
  {/if}
</div>

<style>
  .seletor-evento {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    width: 100%;
  }
  .linha {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  label {
    font: var(--m3-label-large);
    color: var(--m3c-on-surface);
  }
  select {
    flex: 1;
    max-width: 24rem;
    min-height: 44px;
    padding: 0 0.75rem;
    border: 1px solid var(--m3c-outline);
    border-radius: var(--m3-shape-small);
    background: transparent;
    color: var(--m3c-on-surface);
    font: var(--m3-body-large);
  }
  select:disabled {
    opacity: 0.6;
  }
  .aviso {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.75rem 1rem;
    border-radius: 0.5rem;
    font: var(--m3-body-medium);
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
  }
  .aviso .material-symbols-outlined {
    font-size: 20px;
    flex-shrink: 0;
  }
</style>
