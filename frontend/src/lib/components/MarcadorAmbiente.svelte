<script lang="ts">
  import { ambienteAtual, type Ambiente } from "$lib/ambiente";

  // A prop só é passada em teste; o layout raiz não passa nada (AD-074).
  let { ambiente = ambienteAtual() }: { ambiente?: Ambiente } = $props();
</script>

{#if ambiente.rotulo !== null}
  <div
    class="marcador-ambiente"
    role="note"
    aria-label="Ambiente"
    data-ambiente={ambiente.id}
  >
    {ambiente.rotulo}
  </div>
{/if}

<style>
  /*
   * A altura é LITERAL de propósito: o componente não lê
   * --ambiente-faixa-altura. Sem suporte a :has() a variável fica 0 e a faixa
   * colapsaria. A expressão tem que bater com a de global.css (sentinela).
   */
  .marcador-ambiente {
    position: sticky;
    top: 0;
    z-index: 1000;
    height: calc(1.5rem + env(safe-area-inset-top, 0px));
    padding-top: env(safe-area-inset-top, 0px);
    display: flex;
    align-items: center;
    justify-content: center;
    box-sizing: border-box;
    text-align: center;
    font: var(--m3-label-medium);
  }

  .marcador-ambiente[data-ambiente="test"] {
    background: var(--m3c-tertiary);
    color: var(--m3c-on-tertiary);
  }

  .marcador-ambiente[data-ambiente="local"] {
    background: var(--m3c-inverse-surface);
    color: var(--m3c-inverse-on-surface);
  }

  .marcador-ambiente[data-ambiente="desconhecido"] {
    background: var(--m3c-error);
    color: var(--m3c-on-error);
  }

  /* Monocromático e sem depender de "imprimir fundos". Só na 1a página (D5). */
  @media print {
    .marcador-ambiente {
      position: static;
      height: auto;
      background: white !important;
      color: black !important;
      border: 2px solid black;
      font-weight: 700;
    }
  }
</style>
