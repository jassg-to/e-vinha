<script lang="ts">
  // Harness só de teste: o render do Testing Library não faz bind:, então o harness liga
  // bind:rascunho e expõe o estado do "pai" no DOM (e permite desmontar/remontar o filho).
  import PaymentForm from "./PaymentForm.svelte";
  import {
    RASCUNHO_PAGAMENTO_VAZIO,
    type RascunhoPagamento,
  } from "$lib/pagamentoRascunho";

  let rascunho = $state<RascunhoPagamento>({ ...RASCUNHO_PAGAMENTO_VAZIO });
  let montado = $state(true);
</script>

<button type="button" onclick={() => (montado = !montado)}>alternar</button>
{#if montado}
  <PaymentForm mostrarBotao={false} bind:rascunho />
{/if}
<output data-testid="dinheiro">{rascunho.dinheiro}</output>
