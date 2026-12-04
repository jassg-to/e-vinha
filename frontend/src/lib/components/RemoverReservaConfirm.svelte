<script lang="ts">
  import { Button } from "m3-svelte";

  // Confirmação de remover reserva (lancamento-almoco D4), usada no Caixa e na tela de
  // Reservas. Os avisos vêm de avisosRemocao ($lib/remocaoReserva): check-in feito e/ou
  // pagamentos que deixam de aparecer no Relatório financeiro.
  type Props = {
    // Nome da pessoa ou "walk-in anônimo".
    rotulo: string;
    avisos: string[];
    disabled?: boolean;
    onconfirm?: () => void;
    oncancel?: () => void;
  };

  let {
    rotulo,
    avisos,
    disabled = false,
    onconfirm,
    oncancel,
  }: Props = $props();
</script>

<div class="remover" role="group" aria-label={`Remover reserva de ${rotulo}`}>
  <p class="pergunta">Remover a reserva de <strong>{rotulo}</strong>?</p>
  {#if avisos.length > 0}
    <ul class="avisos">
      {#each avisos as aviso (aviso)}
        <li>{aviso}</li>
      {/each}
    </ul>
  {/if}
  <div class="actions">
    <!-- type="button": nunca submete um <form> pai -->
    <span class="btn-remover">
      <Button variant="filled" type="button" {disabled} onclick={onconfirm}>
        Remover
      </Button>
    </span>
    <Button variant="text" type="button" {disabled} onclick={oncancel}>
      Voltar
    </Button>
  </div>
</div>

<style>
  .remover {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0.75rem 1rem;
    border: 1px solid var(--m3c-error);
    border-radius: 0.5rem;
  }
  .pergunta {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .avisos {
    margin: 0;
    padding-left: 1.25rem;
    font: var(--m3-body-small);
    color: var(--m3c-error);
  }
  /* Botão preenchido na cor de erro: a ação é destrutiva. */
  .btn-remover :global(button) {
    background: var(--m3c-error);
    color: var(--m3c-on-error);
  }
  .actions {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
</style>
