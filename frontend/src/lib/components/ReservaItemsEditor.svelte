<script lang="ts">
  import type { ReservaItemPayload, ProductItemPayload } from "$lib/api";
  import type { Produto } from "$lib/types";
  import { formatCAD } from "$lib/format";
  import {
    incrementProduto,
    decrementProduto,
    quantidadeDe,
  } from "$lib/reservaProdutos";

  type Props = {
    items?: ReservaItemPayload[];
    productItems?: ProductItemPayload[];
    extraCharge?: number;
    produtos?: Produto[];
  };

  let {
    items = $bindable<ReservaItemPayload[]>([]),
    productItems = $bindable<ProductItemPayload[]>([]),
    extraCharge = $bindable(0),
    produtos = [],
  }: Props = $props();

  function addItem(): void {
    items = [
      ...items,
      { type: "simples", categoria: "adulto", quantidade: 1, notes: "" },
    ];
  }

  function removeItem(idx: number): void {
    items = items.filter((_, i) => i !== idx);
  }

  function updateItem(
    idx: number,
    field: keyof ReservaItemPayload,
    value: string | number,
  ): void {
    items = items.map((item, i) =>
      i === idx ? { ...item, [field]: value } : item,
    );
  }

  let extraChargeStr = $state((extraCharge / 100).toFixed(2));
  $effect(() => {
    const cents = Math.round(parseFloat(extraChargeStr) * 100);
    extraCharge = isNaN(cents) || cents < 0 ? 0 : cents;
  });
</script>

<div class="editor">
  <!-- Itens de prato -->
  <h3 class="secao-titulo">Pratos</h3>
  {#each items as item, idx (idx)}
    <div class="item-row">
      <label class="field-label">
        Tipo
        <select
          class="select"
          value={item.type}
          onchange={(e) =>
            updateItem(
              idx,
              "type",
              (e.target as HTMLSelectElement)
                .value as ReservaItemPayload["type"],
            )}
        >
          <!-- Ordem fixa tradicional/simples/vegana; simples é o default (mais comum) -->
          <option value="tradicional">Tradicional</option>
          <option value="simples">Simples</option>
          <option value="vegana">Vegana</option>
        </select>
      </label>
      <label class="field-label">
        Categoria
        <select
          class="select"
          name="categoria"
          value={item.categoria}
          onchange={(e) =>
            updateItem(
              idx,
              "categoria",
              (e.target as HTMLSelectElement)
                .value as ReservaItemPayload["categoria"],
            )}
        >
          <option value="adulto">Adulto</option>
          <option value="infantil">Infantil</option>
          <option value="pote">Só o pote</option>
          <option value="takeout-completo">Takeout completo</option>
        </select>
      </label>
      <label class="field-label">
        Quantidade
        <input
          class="input-num"
          type="text"
          inputmode="numeric"
          name="quantidade"
          value={String(item.quantidade)}
          oninput={(e) =>
            updateItem(
              idx,
              "quantidade",
              Math.max(
                1,
                parseInt((e.target as HTMLInputElement).value, 10) || 1,
              ),
            )}
        />
      </label>
      <label class="field-label field-notes">
        Observações
        <input
          class="input-text"
          type="text"
          value={item.notes}
          oninput={(e) =>
            updateItem(idx, "notes", (e.target as HTMLInputElement).value)}
        />
      </label>
      <button type="button" class="btn-remove" onclick={() => removeItem(idx)}
        >Remover</button
      >
    </div>
  {/each}
  <button type="button" class="btn-add" onclick={addItem}
    >+ Adicionar prato</button
  >

  <!-- Produtos -->
  {#if produtos.length > 0}
    <h3 class="secao-titulo">Produtos</h3>
    <div class="produto-grade">
      {#each produtos as p (p.id)}
        {@const qtd = quantidadeDe(productItems, p.id)}
        <div class="produto-btn-wrap">
          <button
            type="button"
            class="produto-btn"
            class:produto-btn--ativo={qtd > 0}
            aria-label="Adicionar {p.name}"
            onclick={() =>
              (productItems = incrementProduto(productItems, p.id))}
          >
            {p.name}
            <span class="produto-preco">{formatCAD(p.price)}</span>
            {#if qtd > 0}
              <span class="produto-badge">×{qtd}</span>
            {/if}
          </button>
          {#if qtd > 0}
            <button
              type="button"
              class="produto-decr"
              aria-label="Remover um {p.name}"
              onclick={() =>
                (productItems = decrementProduto(productItems, p.id))}>−</button
            >
          {/if}
        </div>
      {/each}
    </div>
  {/if}

  <!-- Cobrança extra -->
  <h3 class="secao-titulo">Cobrança extra</h3>
  <label class="field-label">
    Valor (CAD)
    <input
      class="input-num"
      type="text"
      inputmode="decimal"
      bind:value={extraChargeStr}
    />
  </label>
</div>

<style>
  .editor {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .secao-titulo {
    margin: 0.5rem 0 0;
    font: var(--m3-title-medium);
    color: var(--m3c-on-surface);
  }
  .item-row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: flex-end;
    padding: 0.5rem;
    border: 1px solid var(--m3c-outline-variant);
    border-radius: 0.5rem;
  }
  .field-label {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
    min-width: 5rem;
  }
  .field-notes {
    flex: 1;
    min-width: 10rem;
  }
  .select,
  .input-num,
  .input-text {
    padding: 0.4rem 0.5rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.25rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-medium);
    width: 100%;
  }
  .input-num {
    max-width: 5rem;
  }
  .btn-add {
    align-self: flex-start;
    padding: 0.4rem 0.75rem;
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
    border: none;
    border-radius: 1rem;
    cursor: pointer;
    font: var(--m3-label-large);
  }
  .btn-remove {
    padding: 0.3rem 0.6rem;
    background: transparent;
    color: var(--m3c-error);
    border: 1px solid var(--m3c-error);
    border-radius: 0.25rem;
    cursor: pointer;
    font: var(--m3-label-medium);
    align-self: flex-end;
  }
  .produto-grade {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .produto-btn-wrap {
    display: flex;
    align-items: stretch;
    border-radius: 1rem;
    overflow: hidden;
    border: 1px solid var(--m3c-outline-variant);
  }
  .produto-btn {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.4rem 0.75rem;
    background: var(--m3c-surface-container);
    color: var(--m3c-on-surface);
    border: none;
    cursor: pointer;
    font: var(--m3-label-large);
  }
  .produto-btn--ativo {
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
  }
  .produto-preco {
    font: var(--m3-body-small);
    opacity: 0.7;
  }
  .produto-badge {
    font: var(--m3-label-medium);
    font-weight: 700;
  }
  .produto-decr {
    padding: 0.4rem 0.6rem;
    background: var(--m3c-error-container);
    color: var(--m3c-on-error-container);
    border: none;
    border-left: 1px solid var(--m3c-outline-variant);
    cursor: pointer;
    font: var(--m3-label-large);
    line-height: 1;
  }
</style>
