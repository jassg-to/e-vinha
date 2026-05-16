<script lang="ts">
  import { Button } from "m3-svelte";
  import { formatCAD, parseCADToCents } from "$lib/format";

  // Tipo local — espelha Payment do wire (method+amount).
  type Payment = {
    method: "dinheiro" | "square" | "etransfer";
    amount: number;
  };

  type Props = {
    payments: Payment[];
    disabled?: boolean;
    // onrevoke: chamador anexa expectedCount = payments.length ao montar o payload
    onrevoke?: (index: number, expected: Payment) => void;
    // onedit: novo = {method, amount} validado pelo componente
    onedit?: (
      index: number,
      expected: Payment,
      novo: { method: "dinheiro" | "square" | "etransfer"; amount: number },
    ) => void;
  };

  let { payments, disabled = false, onrevoke, onedit }: Props = $props();

  // Label pt-BR por método
  function labelMetodo(method: string): string {
    if (method === "dinheiro") return "Dinheiro";
    if (method === "square") return "Square";
    if (method === "etransfer") return "E-transfer";
    return method;
  }

  // --- Estado de edição inline ---
  let editingIndex = $state<number | null>(null);
  let editMethod = $state<"dinheiro" | "square" | "etransfer">("dinheiro");
  let editAmountStr = $state("");
  let editError = $state("");

  function startEdit(index: number): void {
    const p = payments[index];
    editingIndex = index;
    editMethod = p.method;
    editAmountStr = (p.amount / 100).toFixed(2);
    editError = "";
    confirmingRevokeIndex = null; // fecha confirmação de revogação se aberta
  }

  function cancelEdit(): void {
    editingIndex = null;
    editError = "";
  }

  function saveEdit(): void {
    if (editingIndex === null) return;
    const newAmount = parseCADToCents(editAmountStr);
    if (!Number.isFinite(newAmount) || newAmount <= 0) {
      editError = "Informe um valor maior que zero.";
      return;
    }
    const expected = payments[editingIndex];
    onedit?.(editingIndex, expected, { method: editMethod, amount: newAmount });
    editingIndex = null;
    editError = "";
  }

  // --- Estado de confirmação de revogação inline ---
  let confirmingRevokeIndex = $state<number | null>(null);

  function startRevoke(index: number): void {
    confirmingRevokeIndex = index;
    editingIndex = null; // fecha edição inline se aberta
    editError = "";
  }

  function cancelRevoke(): void {
    confirmingRevokeIndex = null;
  }

  function confirmRevoke(): void {
    if (confirmingRevokeIndex === null) return;
    const expected = payments[confirmingRevokeIndex];
    onrevoke?.(confirmingRevokeIndex, expected);
    confirmingRevokeIndex = null;
  }
</script>

{#if payments.length === 0}
  <p class="vazio">Nenhum pagamento registrado.</p>
{:else}
  <ul class="lista">
    {#each payments as p, i (i)}
      <li class="item">
        {#if editingIndex === i}
          <!-- Edição inline -->
          <div class="edit-inline">
            <select
              class="select-metodo"
              bind:value={editMethod}
              {disabled}
              aria-label="Método de pagamento"
            >
              <option value="dinheiro">Dinheiro</option>
              <option value="square">Square</option>
              <option value="etransfer">E-transfer</option>
            </select>
            <input
              class="input-money"
              type="text"
              inputmode="decimal"
              placeholder="0.00"
              bind:value={editAmountStr}
              {disabled}
              aria-label="Valor do pagamento"
            />
            {#if editError}
              <span class="erro">{editError}</span>
            {/if}
            <div class="acoes-inline">
              <Button
                variant="tonal"
                type="button"
                {disabled}
                onclick={saveEdit}
              >
                Salvar
              </Button>
              <Button variant="text" type="button" onclick={cancelEdit}>
                Cancelar
              </Button>
            </div>
          </div>
        {:else if confirmingRevokeIndex === i}
          <!-- Confirmação de revogação inline -->
          <div class="confirm-revoke">
            <span class="confirm-texto">
              {`Revogar ${labelMetodo(p.method)} ${formatCAD(p.amount)}?`}
            </span>
            <div class="acoes-inline">
              <Button
                variant="tonal"
                type="button"
                {disabled}
                onclick={confirmRevoke}
              >
                Confirmar
              </Button>
              <Button variant="text" type="button" onclick={cancelRevoke}>
                Cancelar
              </Button>
            </div>
          </div>
        {:else}
          <!-- Linha normal -->
          <span class="metodo">{labelMetodo(p.method)}</span>
          <span class="valor">{formatCAD(p.amount)}</span>
          <div class="acoes">
            <button
              class="icon-btn"
              type="button"
              {disabled}
              onclick={() => startEdit(i)}
              aria-label="Editar pagamento"
              title="Editar"
            >
              <span class="material-symbols-outlined">edit</span>
            </button>
            <button
              class="icon-btn icon-btn--danger"
              type="button"
              {disabled}
              onclick={() => startRevoke(i)}
              aria-label="Revogar pagamento"
              title="Revogar"
            >
              <span class="material-symbols-outlined">close</span>
            </button>
          </div>
        {/if}
      </li>
    {/each}
  </ul>
{/if}

<style>
  .lista {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }

  .item {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.25rem 0;
    min-height: 2.25rem;
  }

  .metodo {
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
    min-width: 5rem;
  }

  .valor {
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
    min-width: 4rem;
    text-align: right;
  }

  .acoes {
    display: flex;
    gap: 0.25rem;
    margin-left: auto;
  }

  .icon-btn {
    display: flex;
    align-items: center;
    justify-content: center;
    background: none;
    border: none;
    padding: 0.25rem;
    border-radius: 50%;
    cursor: pointer;
    color: var(--m3c-on-surface-variant);
    transition: background 0.15s;
  }

  .icon-btn:hover:not(:disabled) {
    background: color-mix(
      in srgb,
      var(--m3c-on-surface-variant) 8%,
      transparent
    );
  }

  .icon-btn:disabled {
    opacity: 0.38;
    cursor: not-allowed;
  }

  .icon-btn--danger {
    color: var(--m3c-error);
  }

  .icon-btn--danger:hover:not(:disabled) {
    background: color-mix(in srgb, var(--m3c-error) 8%, transparent);
  }

  .icon-btn .material-symbols-outlined {
    font-size: 1.1rem;
  }

  .edit-inline,
  .confirm-revoke {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    width: 100%;
  }

  .select-metodo {
    padding: 0.3rem 0.5rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.25rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-medium);
  }

  .input-money {
    width: 6rem;
    padding: 0.3rem 0.5rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.25rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-medium);
    text-align: right;
  }

  .input-money:disabled,
  .select-metodo:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .acoes-inline {
    display: flex;
    gap: 0.25rem;
  }

  .confirm-texto {
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }

  .erro {
    font: var(--m3-body-small);
    color: var(--m3c-error);
    width: 100%;
  }

  .vazio {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
    margin: 0;
    padding: 0.25rem 0;
  }
</style>
