<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { Button, TextField } from "m3-svelte";
  import { api, type Produto } from "$lib/api";
  import { formatCAD, parseCADToCents } from "$lib/format";
  import { snackbarStore } from "$lib/stores/snackbar";

  type Props = {
    eventoId: string;
    editable: boolean;
    produtos?: Produto[];
    // Só de saída (o pai faz bind:): há gravação de produto em andamento. A
    // Cozinha usa para bloquear a troca de evento (almoco-seletor-evento).
    salvando?: boolean;
  };

  let {
    eventoId,
    editable,
    produtos = undefined,
    salvando = $bindable(false),
  }: Props = $props();

  // Estado interno — usado no modo não controlado (prop ausente)
  let selfProdutos = $state<Produto[]>([]);
  // loading=false imediatamente no modo controlado: dados vêm da prop, não de carregar().
  // untrack: ler apenas o valor inicial da prop sem criar dependência reativa (B1/R1).
  let loading = $state(untrack(() => produtos === undefined));
  let submitting = $state(false);
  $effect(() => {
    salvando = submitting;
  });

  // Lista ativa: prop controlada quando presente, estado interno quando não
  let lista = $derived(produtos ?? selfProdutos);

  let bebidas = $derived(lista.filter((p) => p.category === "bebida"));
  let sobremesas = $derived(lista.filter((p) => p.category === "sobremesa"));

  // --- form de adição ---
  let addCategory = $state<"bebida" | "sobremesa">("bebida");
  let addName = $state("");
  let addPrice = $state(""); // string, CAD (ex: "2.50")
  let addIlimitado = $state(true);
  let addQuantidade = $state(""); // string, inteiro >= 0

  // --- edição inline ---
  let editingId = $state<string | null>(null);
  let editName = $state("");
  let editPrice = $state("");
  let editIlimitado = $state(true);
  let editQuantidade = $state("");
  // updatedAt do produto no momento de abrir o editor — para detectar edição concorrente
  let editUpdatedAt = $state<string | null>(null);
  let editConflito = $state(false);

  // Aviso de edição concorrente: compara updatedAt da prop com o capturado ao abrir
  $effect(() => {
    if (editingId === null || editUpdatedAt === null) {
      editConflito = false;
      return;
    }
    const current = lista.find((p) => p.id === editingId);
    if (!current) return;
    if (current.updatedAt > editUpdatedAt) {
      editConflito = true;
    }
  });

  onMount(async () => {
    // Self-load só no modo não controlado
    if (produtos === undefined) {
      await carregar();
    }
  });

  async function carregar(): Promise<void> {
    loading = true;
    try {
      selfProdutos = await api.listProdutos(eventoId);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      loading = false;
    }
  }

  function parseCents(label: string, str: string): number {
    const cents = parseCADToCents(str);
    if (Number.isNaN(cents) || cents <= 0) {
      throw new Error(`${label}: informe um valor maior que zero`);
    }
    return cents;
  }

  function parseQtd(label: string, str: string): number {
    const n = Number(str.trim());
    if (!Number.isInteger(n) || n < 0) {
      throw new Error(`${label}: informe um número inteiro >= 0`);
    }
    return n;
  }

  async function adicionarProduto(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    submitting = true;
    try {
      const price = parseCents("Preço", addPrice);
      const remaining = addIlimitado
        ? -1
        : parseQtd("Quantidade", addQuantidade);
      await api.createProduto(eventoId, {
        name: addName.trim(),
        category: addCategory,
        price,
        remaining,
      });
      addName = "";
      addPrice = "";
      addQuantidade = "";
      addIlimitado = true;
      // Refetch só no modo não controlado — no modo controlado o onSnapshot pai empurra
      if (produtos === undefined) await carregar();
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      submitting = false;
    }
  }

  function iniciarEdicao(p: Produto): void {
    editingId = p.id;
    editUpdatedAt = p.updatedAt;
    editConflito = false;
    editName = p.name;
    editPrice = (p.price / 100).toFixed(2);
    editIlimitado = p.remaining === -1;
    editQuantidade = p.remaining === -1 ? "" : String(p.remaining);
  }

  function cancelarEdicao(): void {
    editingId = null;
    editUpdatedAt = null;
    editConflito = false;
  }

  async function salvarEdicao(produtoId: string): Promise<void> {
    submitting = true;
    try {
      const price = parseCents("Preço", editPrice);
      const remaining = editIlimitado
        ? -1
        : parseQtd("Quantidade", editQuantidade);
      await api.updateProduto(eventoId, produtoId, {
        name: editName.trim(),
        price,
        remaining,
      });
      editingId = null;
      editUpdatedAt = null;
      editConflito = false;
      if (produtos === undefined) await carregar();
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      submitting = false;
    }
  }

  async function fecharProduto(produtoId: string): Promise<void> {
    submitting = true;
    try {
      await api.updateProduto(eventoId, produtoId, { remaining: 0 });
      if (produtos === undefined) await carregar();
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      submitting = false;
    }
  }

  async function reabrirProduto(produtoId: string): Promise<void> {
    submitting = true;
    try {
      await api.updateProduto(eventoId, produtoId, { remaining: 1 });
      if (produtos === undefined) await carregar();
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      submitting = false;
    }
  }

  async function excluirProduto(
    produtoId: string,
    nome: string,
  ): Promise<void> {
    if (!confirm(`Excluir "${nome}"?`)) return;
    submitting = true;
    try {
      await api.deleteProduto(eventoId, produtoId);
      if (produtos === undefined) await carregar();
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      submitting = false;
    }
  }

  function remainingLabel(remaining: number): string {
    if (remaining === -1) return "Ilimitado";
    if (remaining === 0) return "Esgotado";
    return `${remaining} restantes`;
  }
</script>

<section data-testid="produtos-manager" class="manager">
  <h2 class="titulo">Bebidas e Sobremesas</h2>

  {#if loading}
    <p class="info">Carregando...</p>
  {:else}
    <!-- Lista de bebidas -->
    {#if bebidas.length > 0 || sobremesas.length > 0}
      {#if bebidas.length > 0}
        <h3 class="categoria-titulo">Bebidas</h3>
        <ul class="lista">
          {#each bebidas as p (p.id)}
            <li class="item">
              {#if editingId === p.id}
                {#if editConflito}
                  <p class="aviso-conflito">
                    Este produto foi alterado em outro dispositivo. Salvar vai
                    sobrescrever.
                  </p>
                {/if}
                <form
                  class="edit-form"
                  onsubmit={(e) => {
                    e.preventDefault();
                    salvarEdicao(p.id);
                  }}
                >
                  <TextField
                    label="Nome"
                    type="text"
                    bind:value={editName}
                    required
                  />
                  <TextField
                    label="Preço (CAD)"
                    type="text"
                    inputmode="decimal"
                    bind:value={editPrice}
                    required
                  />
                  <label class="toggle-label">
                    <input type="checkbox" bind:checked={editIlimitado} />
                    Ilimitado
                  </label>
                  {#if !editIlimitado}
                    <TextField
                      label="Quantidade"
                      type="text"
                      inputmode="numeric"
                      bind:value={editQuantidade}
                      required
                    />
                  {/if}
                  <div class="item-actions">
                    <Button variant="filled" type="submit" disabled={submitting}
                      >Salvar</Button
                    >
                    <Button
                      variant="text"
                      type="button"
                      onclick={cancelarEdicao}>Cancelar</Button
                    >
                  </div>
                </form>
              {:else}
                <span class="item-nome">{p.name}</span>
                <span class="item-info"
                  >{formatCAD(p.price)} · {remainingLabel(p.remaining)}</span
                >
                {#if editable}
                  <div class="item-actions">
                    {#if p.remaining !== 0}
                      <Button
                        variant="text"
                        type="button"
                        onclick={() => fecharProduto(p.id)}
                        disabled={submitting}>Fechar</Button
                      >
                    {:else}
                      <Button
                        variant="text"
                        type="button"
                        onclick={() => reabrirProduto(p.id)}
                        disabled={submitting}>Reabrir</Button
                      >
                    {/if}
                    <Button
                      variant="text"
                      type="button"
                      onclick={() => iniciarEdicao(p)}>Editar</Button
                    >
                    <Button
                      variant="text"
                      type="button"
                      onclick={() => excluirProduto(p.id, p.name)}
                      >Excluir</Button
                    >
                  </div>
                {/if}
              {/if}
            </li>
          {/each}
        </ul>
      {:else}
        <p class="info">Sem bebidas.</p>
      {/if}

      {#if sobremesas.length > 0}
        <h3 class="categoria-titulo">Sobremesas</h3>
        <ul class="lista">
          {#each sobremesas as p (p.id)}
            <li class="item">
              {#if editingId === p.id}
                {#if editConflito}
                  <p class="aviso-conflito">
                    Este produto foi alterado em outro dispositivo. Salvar vai
                    sobrescrever.
                  </p>
                {/if}
                <form
                  class="edit-form"
                  onsubmit={(e) => {
                    e.preventDefault();
                    salvarEdicao(p.id);
                  }}
                >
                  <TextField
                    label="Nome"
                    type="text"
                    bind:value={editName}
                    required
                  />
                  <TextField
                    label="Preço (CAD)"
                    type="text"
                    inputmode="decimal"
                    bind:value={editPrice}
                    required
                  />
                  <label class="toggle-label">
                    <input type="checkbox" bind:checked={editIlimitado} />
                    Ilimitado
                  </label>
                  {#if !editIlimitado}
                    <TextField
                      label="Quantidade"
                      type="text"
                      inputmode="numeric"
                      bind:value={editQuantidade}
                      required
                    />
                  {/if}
                  <div class="item-actions">
                    <Button variant="filled" type="submit" disabled={submitting}
                      >Salvar</Button
                    >
                    <Button
                      variant="text"
                      type="button"
                      onclick={cancelarEdicao}>Cancelar</Button
                    >
                  </div>
                </form>
              {:else}
                <span class="item-nome">{p.name}</span>
                <span class="item-info"
                  >{formatCAD(p.price)} · {remainingLabel(p.remaining)}</span
                >
                {#if editable}
                  <div class="item-actions">
                    {#if p.remaining !== 0}
                      <Button
                        variant="text"
                        type="button"
                        onclick={() => fecharProduto(p.id)}
                        disabled={submitting}>Fechar</Button
                      >
                    {:else}
                      <Button
                        variant="text"
                        type="button"
                        onclick={() => reabrirProduto(p.id)}
                        disabled={submitting}>Reabrir</Button
                      >
                    {/if}
                    <Button
                      variant="text"
                      type="button"
                      onclick={() => iniciarEdicao(p)}>Editar</Button
                    >
                    <Button
                      variant="text"
                      type="button"
                      onclick={() => excluirProduto(p.id, p.name)}
                      >Excluir</Button
                    >
                  </div>
                {/if}
              {/if}
            </li>
          {/each}
        </ul>
      {:else if bebidas.length === 0}
        <!-- mostra aviso de lista vazia apenas quando não há nenhum produto -->
      {:else}
        <p class="info">Sem sobremesas.</p>
      {/if}
    {:else}
      <p class="info">
        Sem produtos. {editable ? "Adicione bebidas e sobremesas abaixo." : ""}
      </p>
    {/if}

    <!-- Form de adição — apenas quando editável -->
    {#if editable}
      <h3 class="categoria-titulo">Adicionar produto</h3>
      <form class="add-form" onsubmit={adicionarProduto}>
        <label class="select-label">
          Categoria
          <select bind:value={addCategory} class="select">
            <option value="bebida">Bebida</option>
            <option value="sobremesa">Sobremesa</option>
          </select>
        </label>
        <TextField label="Nome" type="text" bind:value={addName} required />
        <TextField
          label="Preço (CAD)"
          type="text"
          inputmode="decimal"
          bind:value={addPrice}
          required
        />
        <label class="toggle-label">
          <input type="checkbox" bind:checked={addIlimitado} />
          Ilimitado
        </label>
        {#if !addIlimitado}
          <TextField
            label="Quantidade"
            type="text"
            inputmode="numeric"
            bind:value={addQuantidade}
            required
          />
        {/if}
        <Button variant="filled" type="submit" disabled={submitting}
          >Adicionar</Button
        >
      </form>
    {/if}
  {/if}
</section>

<style>
  .manager {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    margin-top: 1.5rem;
  }
  .titulo {
    margin: 0;
    font: var(--m3-headline-small);
    color: var(--m3c-on-surface);
  }
  .categoria-titulo {
    margin: 0.5rem 0 0.25rem;
    font: var(--m3-title-medium);
    color: var(--m3c-on-surface);
  }
  .lista {
    list-style: none;
    padding: 0;
    margin: 0;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  .item {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    padding: 0.5rem;
    border: 1px solid var(--m3c-outline-variant);
    border-radius: 0.5rem;
  }
  .item-nome {
    font: var(--m3-body-large);
    color: var(--m3c-on-surface);
  }
  .item-info {
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .item-actions {
    display: flex;
    gap: 0.25rem;
    flex-wrap: wrap;
  }
  .edit-form,
  .add-form {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    max-width: 28rem;
  }
  .toggle-label {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
    cursor: pointer;
  }
  .select-label {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .select {
    padding: 0.5rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.25rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-medium);
  }
  .info {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .aviso-conflito {
    margin: 0;
    padding: 0.5rem 0.75rem;
    background: var(--m3c-tertiary-container, var(--m3c-surface-variant));
    color: var(--m3c-on-tertiary-container, var(--m3c-on-surface-variant));
    border-radius: 0.375rem;
    font: var(--m3-body-small);
  }
</style>
