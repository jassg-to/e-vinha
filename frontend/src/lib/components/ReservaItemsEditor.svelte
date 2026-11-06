<script lang="ts">
  import type { Snippet } from "svelte";
  import { SvelteSet } from "svelte/reactivity";
  import type { ReservaItemPayload, ProductItemPayload } from "$lib/api";
  import type { Produto } from "$lib/types";
  import { formatCAD } from "$lib/format";
  import {
    incrementProduto,
    decrementProduto,
    quantidadeDe,
  } from "$lib/reservaProdutos";
  import {
    incrementItem,
    decrementItem,
    quantidadeDeItem,
    setItemNotes,
    precoCategoria,
    subtotalReserva,
    type ItemTipo,
    type ItemCategoria,
    type PrecosEvento,
  } from "$lib/reservaItens";

  type Props = {
    items?: ReservaItemPayload[];
    productItems?: ProductItemPayload[];
    extraCharge?: number;
    produtos?: Produto[];
    // Preços por categoria (AD-028) para a grade e o resumo; null = sem valores
    evento?: PrecosEvento | null;
    // Rodapé opcional renderizado dentro da coluna do resumo, abaixo do total
    // (o caixa injeta aqui o A pagar oficial + botões de ação)
    rodape?: Snippet;
  };

  let {
    items = $bindable<ReservaItemPayload[]>([]),
    productItems = $bindable<ProductItemPayload[]>([]),
    extraCharge = $bindable(0),
    produtos = [],
    evento = null,
    rodape,
  }: Props = $props();

  // Ordem fixa tradicional/simples/vegana (bug G2-6)
  const TIPOS: { id: ItemTipo; label: string }[] = [
    { id: "tradicional", label: "Tradicional" },
    { id: "simples", label: "Simples" },
    { id: "vegana", label: "Vegana" },
  ];
  // {adulto, infantil} = no local; {pote, takeout-completo} = takeout — a
  // separação é estrutural (BR-ALM-RSV-005) e vira grupo de colunas na grade
  const CATS: { id: ItemCategoria; label: string; takeout: boolean }[] = [
    { id: "adulto", label: "Adulto", takeout: false },
    { id: "infantil", label: "Infantil", takeout: false },
    { id: "pote", label: "Pote", takeout: true },
    { id: "takeout-completo", label: "Completo", takeout: true },
  ];

  const chave = (t: ItemTipo, c: ItemCategoria): string => `${t}|${c}`;
  const labelDe = (t: ItemTipo, c: ItemCategoria): string =>
    `${TIPOS.find((x) => x.id === t)!.label} ${CATS.find((x) => x.id === c)!.label}`;

  // Linhas com notes preexistentes nascem com o campo aberto — o operador
  // precisa ver o que já foi anotado sem caçar o botão
  const obsAbertas = new SvelteSet(
    items.filter((i) => i.notes !== "").map((i) => chave(i.type, i.categoria)),
  );

  function toggleObs(t: ItemTipo, c: ItemCategoria): void {
    const k = chave(t, c);
    if (obsAbertas.has(k)) obsAbertas.delete(k);
    else obsAbertas.add(k);
  }

  function produtoDe(id: string): Produto | undefined {
    return produtos.find((p) => p.id === id);
  }

  let subtotal = $derived(
    evento
      ? subtotalReserva(items, productItems, extraCharge, produtos, evento)
      : null,
  );
  let resumoVazio = $derived(
    items.length === 0 && productItems.length === 0 && extraCharge === 0,
  );

  let extraChargeStr = $state((extraCharge / 100).toFixed(2));
  $effect(() => {
    const cents = Math.round(parseFloat(extraChargeStr) * 100);
    extraCharge = isNaN(cents) || cents < 0 ? 0 : cents;
  });
</script>

<div class="editor-wrap">
  <div class="editor">
    <div class="entrada">
      <!-- Grade de pratos: tipo × categoria, toque = +1 -->
      <h3 class="secao-titulo">Pratos</h3>
      <div class="grade-wrap">
        <table class="grade">
          <thead>
            <tr>
              <th></th>
              <th class="grupo" colspan="2" scope="colgroup">No local</th>
              <th class="grupo grupo--takeout" colspan="2" scope="colgroup"
                >Takeout</th
              >
            </tr>
            <tr>
              <th></th>
              {#each CATS as c (c.id)}
                <th class="cat" scope="col">
                  {c.label}
                  {#if evento}
                    <span class="cat-preco"
                      >{formatCAD(precoCategoria(c.id, evento))}</span
                    >
                  {/if}
                </th>
              {/each}
            </tr>
          </thead>
          <tbody>
            {#each TIPOS as t (t.id)}
              <tr>
                <th class="tipo" scope="row">{t.label}</th>
                {#each CATS as c (c.id)}
                  {@const qtd = quantidadeDeItem(items, t.id, c.id)}
                  <td class="celula">
                    <button
                      type="button"
                      class="cel-btn"
                      class:cel-btn--takeout={c.takeout}
                      class:cel-btn--ativo={qtd > 0}
                      aria-label="Adicionar {labelDe(t.id, c.id)}"
                      onclick={() => (items = incrementItem(items, t.id, c.id))}
                    >
                      {qtd > 0 ? qtd : "+"}
                    </button>
                    {#if qtd > 0}
                      <button
                        type="button"
                        class="cel-menos"
                        aria-label="Remover um {labelDe(t.id, c.id)}"
                        onclick={() =>
                          (items = decrementItem(items, t.id, c.id))}>−</button
                      >
                    {/if}
                  </td>
                {/each}
              </tr>
            {/each}
          </tbody>
        </table>
      </div>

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
                    (productItems = decrementProduto(productItems, p.id))}
                  >−</button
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

    <!-- Resumo unificado: pratos → produtos → extra → total (coluna lateral
         fixa quando o container é largo — tela do caixa) -->
    <aside class="resumo">
      <h3 class="resumo-titulo">Resumo</h3>
      {#if resumoVazio}
        <p class="resumo-vazio">
          Nenhum item ainda — toque na grade ou nos produtos.
        </p>
      {:else}
        {#each items as item (chave(item.type, item.categoria))}
          {@const cat = CATS.find((c) => c.id === item.categoria)!}
          <div class="linha-outer">
            <div class="linha">
              <span class="step">
                <button
                  type="button"
                  aria-label="Remover um {labelDe(item.type, item.categoria)}"
                  onclick={() =>
                    (items = decrementItem(items, item.type, item.categoria))}
                  >−</button
                >
                <span class="step-n">{item.quantidade}</span>
                <button
                  type="button"
                  aria-label="Adicionar um {labelDe(item.type, item.categoria)}"
                  onclick={() =>
                    (items = incrementItem(items, item.type, item.categoria))}
                  >+</button
                >
              </span>
              <span class="linha-desc">
                {TIPOS.find((t) => t.id === item.type)!.label} · {cat.label}
                {#if cat.takeout}<span class="tk-tag">takeout</span>{/if}
              </span>
              {#if evento}
                <span class="linha-valor"
                  >{formatCAD(
                    item.quantidade * precoCategoria(item.categoria, evento),
                  )}</span
                >
              {/if}
              <button
                type="button"
                class="btn-obs"
                onclick={() => toggleObs(item.type, item.categoria)}
              >
                {item.notes ? "Obs. ✓" : "Obs."}
              </button>
            </div>
            {#if obsAbertas.has(chave(item.type, item.categoria))}
              <input
                class="obs-input"
                type="text"
                placeholder="Observações (ex.: sem couve)"
                value={item.notes}
                oninput={(e) =>
                  (items = setItemNotes(
                    items,
                    item.type,
                    item.categoria,
                    (e.target as HTMLInputElement).value,
                  ))}
              />
            {/if}
          </div>
        {/each}

        {#each productItems as pi (pi.produtoId)}
          {@const p = produtoDe(pi.produtoId)}
          <div class="linha">
            <span class="step">
              <button
                type="button"
                aria-label="Remover um {p?.name ?? 'produto'}"
                onclick={() =>
                  (productItems = decrementProduto(productItems, pi.produtoId))}
                >−</button
              >
              <span class="step-n">{pi.quantity}</span>
              <button
                type="button"
                aria-label="Adicionar um {p?.name ?? 'produto'}"
                onclick={() =>
                  (productItems = incrementProduto(productItems, pi.produtoId))}
                >+</button
              >
            </span>
            <span class="linha-desc">{p?.name ?? "Produto removido"}</span>
            <span class="linha-valor"
              >{formatCAD((p?.price ?? 0) * pi.quantity)}</span
            >
          </div>
        {/each}

        {#if extraCharge > 0}
          <div class="linha linha--extra">
            <span class="linha-desc">Cobrança extra</span>
            <span class="linha-valor">{formatCAD(extraCharge)}</span>
          </div>
        {/if}

        {#if subtotal !== null}
          <div class="total">
            <span>Total dos itens</span>
            <span class="total-valor">{formatCAD(subtotal)}</span>
          </div>
        {/if}
      {/if}
      {@render rodape?.()}
    </aside>
  </div>
</div>

<style>
  /* Container query: o componente reflui sozinho — pilha no celular (rotas de
     reserva), painel com coluna do dinheiro na expansão larga do caixa */
  .editor-wrap {
    container-type: inline-size;
  }
  .editor {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .entrada {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    min-width: 0;
  }
  .resumo {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
    border-top: 1px solid var(--m3c-outline-variant);
    padding-top: 0.6rem;
  }
  @container (min-width: 46rem) {
    .editor {
      display: grid;
      grid-template-columns: minmax(0, 1fr) 22rem;
      gap: 0.75rem 1.5rem;
      align-items: start;
    }
    .resumo {
      position: sticky;
      top: calc(1rem + var(--ambiente-faixa-altura, 0px));
      border: 1px solid var(--m3c-outline-variant);
      border-radius: 0.75rem;
      padding: 0.9rem 1rem 1rem;
      background: var(--m3c-surface);
    }
    .cel-btn {
      height: 3.4rem;
    }
  }

  .secao-titulo,
  .resumo-titulo {
    margin: 0.5rem 0 0;
    font: var(--m3-title-medium);
    color: var(--m3c-on-surface);
  }
  .resumo-titulo {
    margin: 0;
    font: var(--m3-title-small);
  }

  /* ─── Grade de pratos ─── */
  .grade-wrap {
    overflow-x: auto;
  }
  .grade {
    border-collapse: separate;
    border-spacing: 0.3rem;
    width: 100%;
  }
  .grade th {
    font: var(--m3-label-medium);
    color: var(--m3c-on-surface-variant);
    padding: 0;
  }
  .grupo {
    font: var(--m3-label-small);
    letter-spacing: 0.08em;
    text-transform: uppercase;
    padding: 0.2rem 0;
    border-bottom: 2px solid var(--m3c-outline-variant);
  }
  .grupo--takeout {
    color: var(--m3c-tertiary);
    border-bottom-color: var(--m3c-tertiary);
  }
  th.cat {
    line-height: 1.2;
    padding-bottom: 0.2rem;
  }
  .cat-preco {
    display: block;
    font: var(--m3-body-small);
    font-weight: 400;
    color: var(--m3c-on-surface-variant);
  }
  th.tipo {
    text-align: left;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
    white-space: nowrap;
    padding-right: 0.4rem;
  }
  td.celula {
    position: relative;
    padding: 0;
  }
  .cel-btn {
    width: 100%;
    min-width: 3.4rem;
    height: 3rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.55rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface-variant);
    font: var(--m3-title-medium);
    font-variant-numeric: tabular-nums;
    cursor: pointer;
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .cel-btn--takeout {
    background: var(--m3c-tertiary-container);
    color: var(--m3c-on-tertiary-container);
  }
  .cel-btn--ativo {
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
    border-color: var(--m3c-primary);
    font-weight: 700;
  }
  .cel-menos {
    position: absolute;
    right: 0.18rem;
    top: 0.18rem;
    width: 1.15rem;
    height: 1.15rem;
    line-height: 1;
    border: none;
    border-radius: 0.3rem;
    background: var(--m3c-error-container);
    color: var(--m3c-on-error-container);
    font-size: 0.8rem;
    cursor: pointer;
    padding: 0;
  }

  /* ─── Produtos (inalterado) ─── */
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

  /* ─── Cobrança extra ─── */
  .field-label {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
    min-width: 5rem;
  }
  .input-num {
    padding: 0.4rem 0.5rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.25rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-medium);
    font-variant-numeric: tabular-nums;
    max-width: 6rem;
  }

  /* ─── Resumo ─── */
  .resumo-vazio {
    margin: 0;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
    font-style: italic;
  }
  .linha-outer {
    display: flex;
    flex-direction: column;
  }
  .linha {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    background: var(--m3c-surface);
    border: 1px solid var(--m3c-outline-variant);
    border-radius: 0.5rem;
    padding: 0.35rem 0.55rem;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .linha--extra {
    border-style: dashed;
  }
  .linha-desc {
    flex: 1;
    min-width: 0;
  }
  .tk-tag {
    color: var(--m3c-tertiary);
    font: var(--m3-label-small);
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    margin-left: 0.25rem;
  }
  .linha-valor {
    font-variant-numeric: tabular-nums;
    color: var(--m3c-on-surface-variant);
  }
  .step {
    display: flex;
    align-items: center;
    gap: 0.15rem;
  }
  .step button {
    width: 1.6rem;
    height: 1.6rem;
    border-radius: 0.4rem;
    border: 1px solid var(--m3c-outline);
    background: var(--m3c-surface-container);
    color: var(--m3c-on-surface);
    cursor: pointer;
    font-size: 0.95rem;
    line-height: 1;
    padding: 0;
  }
  .step-n {
    min-width: 1.4rem;
    text-align: center;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }
  .btn-obs {
    border: none;
    background: transparent;
    color: var(--m3c-primary);
    font: var(--m3-label-medium);
    cursor: pointer;
    padding: 0.2rem 0.3rem;
    text-decoration: underline;
  }
  .obs-input {
    width: 100%;
    margin-top: 0.3rem;
    padding: 0.35rem 0.5rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.35rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-small);
  }
  .total {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    border-top: 2px solid var(--m3c-outline-variant);
    margin-top: 0.3rem;
    padding: 0.5rem 0.55rem 0;
    font: var(--m3-title-small);
    font-weight: 700;
    color: var(--m3c-on-surface);
  }
  .total-valor {
    font-variant-numeric: tabular-nums;
    font-size: 1.15rem;
  }
</style>
