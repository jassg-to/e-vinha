<script lang="ts">
  import { Button } from "m3-svelte";
  import { parseCADToCents } from "$lib/format";
  import type { RegisterPaymentPayload } from "$lib/api";
  import {
    pagamentosDoRascunho,
    type RascunhoPagamento,
  } from "$lib/pagamentoRascunho";

  type Props = {
    disabled?: boolean;
    dirty?: boolean;
    onsubmit?: (payload: RegisterPaymentPayload) => void;
    // false = modo embutido (lancamento-almoco D3, Critic R1-B1): sem <form>, sem botão e sem
    // submit — Enter num campo não faz nada (o submit limparia o rascunho em silêncio). Quem
    // embute é dono do rascunho (bind:rascunho) e o salva junto do pedido.
    mostrarBotao?: boolean;
    // Textos crus dos três campos. No modo embutido o rascunho é DO CHAMADOR, para sobreviver
    // a desmontar/remontar (recolher a expansão do walk-in no Caixa). Sem bind: o componente
    // usa o próprio estado (modo normal).
    rascunho?: RascunhoPagamento;
  };

  let {
    disabled = false,
    dirty = $bindable(false),
    onsubmit,
    mostrarBotao = true,
    rascunho = $bindable({ dinheiro: "", square: "", etransfer: "" }),
  }: Props = $props();

  // Campos de valor por método — string para compatibilidade com parseCADToCents
  // (R1-W1: type="text" inputmode="decimal", nunca type="number" bind:value)
  let hasAnyValue = $derived(
    parseCADToCents(rascunho.dinheiro) > 0 ||
      parseCADToCents(rascunho.square) > 0 ||
      parseCADToCents(rascunho.etransfer) > 0,
  );

  $effect(() => {
    dirty = hasAnyValue;
  });

  function handleSubmit(e: SubmitEvent): void {
    e.preventDefault();
    const entries = pagamentosDoRascunho(rascunho);

    if (entries.length === 0) return; // nenhum valor > 0 — backend rejeitaria com 400

    onsubmit?.({ payments: entries });

    // Limpa os campos após submissão bem-sucedida (o chamador controla o estado de loading)
    rascunho.dinheiro = "";
    rascunho.square = "";
    rascunho.etransfer = "";
  }
</script>

{#snippet campos()}
  <div class="fields">
    <label class="field-label">
      Dinheiro (CAD)
      <input
        class="input-money"
        type="text"
        inputmode="decimal"
        placeholder="0.00"
        bind:value={rascunho.dinheiro}
        {disabled}
      />
    </label>
    <label class="field-label">
      Square (CAD)
      <input
        class="input-money"
        type="text"
        inputmode="decimal"
        placeholder="0.00"
        bind:value={rascunho.square}
        {disabled}
      />
    </label>
    <label class="field-label">
      E-transfer (CAD)
      <input
        class="input-money"
        type="text"
        inputmode="decimal"
        placeholder="0.00"
        bind:value={rascunho.etransfer}
        {disabled}
      />
    </label>
  </div>
{/snippet}

{#if mostrarBotao}
  <form class="payment-form" onsubmit={handleSubmit}>
    {@render campos()}
    <Button variant="tonal" type="submit" disabled={disabled || !hasAnyValue}>
      Registrar pagamento
    </Button>
  </form>
{:else}
  <div class="payment-form">
    {@render campos()}
  </div>
{/if}

<style>
  .payment-form {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  .fields {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .field-label {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .input-money {
    width: 7rem;
    padding: 0.4rem 0.5rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.25rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-medium);
    text-align: right;
  }
  .input-money:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
</style>
