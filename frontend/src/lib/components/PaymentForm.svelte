<script lang="ts">
  import { Button } from "m3-svelte";
  import { parseCADToCents } from "$lib/format";
  import type { RegisterPaymentPayload } from "$lib/api";

  type Props = {
    disabled?: boolean;
    dirty?: boolean;
    onsubmit?: (payload: RegisterPaymentPayload) => void;
  };

  let {
    disabled = false,
    dirty = $bindable(false),
    onsubmit,
  }: Props = $props();

  // Campos de valor por método — string para compatibilidade com parseCADToCents
  // (R1-W1: type="text" inputmode="decimal", nunca type="number" bind:value)
  let dinheiro = $state("");
  let square = $state("");
  let etransfer = $state("");

  let hasAnyValue = $derived(
    parseCADToCents(dinheiro) > 0 ||
      parseCADToCents(square) > 0 ||
      parseCADToCents(etransfer) > 0,
  );

  $effect(() => {
    dirty = hasAnyValue;
  });

  function handleSubmit(e: SubmitEvent): void {
    e.preventDefault();
    const entries: RegisterPaymentPayload["payments"] = [];

    const dinheiroAmt = parseCADToCents(dinheiro);
    if (dinheiroAmt > 0)
      entries.push({ method: "dinheiro", amount: dinheiroAmt });

    const squareAmt = parseCADToCents(square);
    if (squareAmt > 0) entries.push({ method: "square", amount: squareAmt });

    const etransferAmt = parseCADToCents(etransfer);
    if (etransferAmt > 0)
      entries.push({ method: "etransfer", amount: etransferAmt });

    if (entries.length === 0) return; // nenhum valor > 0 — backend rejeitaria com 400

    onsubmit?.({ payments: entries });

    // Limpa os campos após submissão bem-sucedida (o chamador controla o estado de loading)
    dinheiro = "";
    square = "";
    etransfer = "";
  }
</script>

<form class="payment-form" onsubmit={handleSubmit}>
  <div class="fields">
    <label class="field-label">
      Dinheiro (CAD)
      <input
        class="input-money"
        type="text"
        inputmode="decimal"
        placeholder="0.00"
        bind:value={dinheiro}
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
        bind:value={square}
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
        bind:value={etransfer}
        {disabled}
      />
    </label>
  </div>
  <Button variant="tonal" type="submit" disabled={disabled || !hasAnyValue}>
    Registrar pagamento
  </Button>
</form>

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
