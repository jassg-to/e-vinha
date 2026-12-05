<script lang="ts">
  import { Button } from "m3-svelte";
  import { api } from "$lib/api";
  import type { Compra } from "$lib/types";
  import { formatCAD, parseCADToCents } from "$lib/format";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { somaCompras, validarCompraDraft } from "$lib/compras";

  // Compras de emergência do evento (lancamento-almoco D5): lista com editar inline e remover
  // com confirmação, total e formulário de registro. As compras chegam ao vivo pelo
  // onSnapshot do Caixa (prop `compras`); toda escrita passa pelo backend.
  type Props = {
    eventoId: string;
    compras: Compra[];
    disabled?: boolean;
    // Só de saída (o pai faz bind:): rascunho/edição não salvos e gravação em voo. O Caixa
    // usa as duas na guarda de troca de evento, como as do FundoCaixaPanel.
    sujo?: boolean;
    salvando?: boolean;
  };

  let {
    eventoId,
    compras,
    disabled = false,
    sujo = $bindable(false),
    salvando = $bindable(false),
  }: Props = $props();

  let descricao = $state("");
  let valorTexto = $state("");
  let editandoId = $state<string | null>(null);
  let editDescricao = $state("");
  let editValorTexto = $state("");
  let removendoId = $state<string | null>(null);
  let emVoo = $state(false);

  let total = $derived(somaCompras(compras));

  $effect(() => {
    sujo =
      descricao.trim() !== "" ||
      valorTexto.trim() !== "" ||
      editandoId !== null;
  });
  $effect(() => {
    salvando = emVoo;
  });

  function erro(e: unknown): void {
    snackbarStore.show({
      text: (e as Error).message || "Não foi possível salvar a compra.",
      severity: "error",
    });
  }

  async function registrar(ev: SubmitEvent): Promise<void> {
    ev.preventDefault();
    const msg = validarCompraDraft(descricao, valorTexto);
    if (msg) {
      snackbarStore.show({ text: msg, severity: "error" });
      return;
    }
    emVoo = true;
    try {
      await api.createCompra(eventoId, {
        descricao: descricao.trim(),
        valor: parseCADToCents(valorTexto),
      });
      descricao = "";
      valorTexto = "";
      snackbarStore.show({ text: "Compra registrada.", severity: "info" });
    } catch (e) {
      erro(e);
    } finally {
      emVoo = false;
    }
  }

  function abrirEdicao(c: Compra): void {
    removendoId = null;
    editandoId = c.id;
    editDescricao = c.descricao;
    editValorTexto = (c.valor / 100).toFixed(2);
  }

  function cancelarEdicao(): void {
    editandoId = null;
  }

  async function salvarEdicao(c: Compra): Promise<void> {
    const msg = validarCompraDraft(editDescricao, editValorTexto);
    if (msg) {
      snackbarStore.show({ text: msg, severity: "error" });
      return;
    }
    emVoo = true;
    try {
      await api.updateCompra(eventoId, c.id, {
        descricao: editDescricao.trim(),
        valor: parseCADToCents(editValorTexto),
      });
      editandoId = null;
      snackbarStore.show({ text: "Compra atualizada.", severity: "info" });
    } catch (e) {
      erro(e);
    } finally {
      emVoo = false;
    }
  }

  async function remover(c: Compra): Promise<void> {
    emVoo = true;
    try {
      await api.deleteCompra(eventoId, c.id);
      removendoId = null;
      snackbarStore.show({ text: "Compra removida.", severity: "info" });
    } catch (e) {
      erro(e);
    } finally {
      emVoo = false;
    }
  }

  let travado = $derived(disabled || emVoo);
</script>

<section class="compras-panel" aria-labelledby="compras-titulo">
  <h2 id="compras-titulo" class="panel-title">Compras de emergência</h2>

  {#if compras.length === 0}
    <p class="vazio">Nenhuma compra registrada.</p>
  {:else}
    <ul class="lista">
      {#each compras as c (c.id)}
        <li class="item">
          {#if editandoId === c.id}
            <div class="linha-edicao">
              <input
                class="campo campo-desc"
                type="text"
                maxlength="200"
                aria-label="Descrição da compra"
                bind:value={editDescricao}
                disabled={travado}
              />
              <input
                class="campo campo-valor"
                type="text"
                inputmode="decimal"
                aria-label="Valor da compra (CAD)"
                bind:value={editValorTexto}
                disabled={travado}
              />
              <Button
                variant="tonal"
                type="button"
                disabled={travado}
                onclick={() => salvarEdicao(c)}>Salvar</Button
              >
              <Button
                variant="text"
                type="button"
                disabled={travado}
                onclick={cancelarEdicao}>Cancelar</Button
              >
            </div>
          {:else}
            <span class="desc">{c.descricao}</span>
            <span class="valor">{formatCAD(c.valor)}</span>
            <span class="acoes">
              <Button
                variant="text"
                type="button"
                disabled={travado}
                aria-label={`Editar compra ${c.descricao}`}
                onclick={() => abrirEdicao(c)}>Editar</Button
              >
              <Button
                variant="text"
                type="button"
                disabled={travado}
                aria-label={`Remover compra ${c.descricao}`}
                onclick={() => {
                  editandoId = null;
                  removendoId = c.id;
                }}>Remover</Button
              >
            </span>
          {/if}
          {#if removendoId === c.id}
            <div class="confirmar" role="group" aria-label="Confirmar remoção">
              <span>Remover esta compra?</span>
              <Button
                variant="filled"
                type="button"
                disabled={travado}
                onclick={() => remover(c)}>Confirmar remoção</Button
              >
              <Button
                variant="text"
                type="button"
                disabled={travado}
                onclick={() => (removendoId = null)}>Voltar</Button
              >
            </div>
          {/if}
        </li>
      {/each}
    </ul>
    <p class="total">
      Total de compras: <strong>{formatCAD(total)}</strong>
    </p>
  {/if}

  <form class="form" onsubmit={registrar}>
    <label class="field-label">
      Descrição
      <input
        class="campo campo-desc"
        type="text"
        maxlength="200"
        placeholder="Ex.: farinha"
        bind:value={descricao}
        disabled={travado}
      />
    </label>
    <label class="field-label">
      Valor (CAD)
      <input
        class="campo campo-valor"
        type="text"
        inputmode="decimal"
        placeholder="0.00"
        bind:value={valorTexto}
        disabled={travado}
      />
    </label>
    <Button variant="tonal" type="submit" disabled={travado}>
      Registrar compra
    </Button>
  </form>
</section>

<style>
  .compras-panel {
    padding: 1rem;
    border-radius: 12px;
    background: var(--m3c-surface-container-low);
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .panel-title {
    font-size: 1.25rem;
    font-weight: 600;
    margin: 0;
  }
  .vazio {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .lista {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  .item {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  .desc {
    flex: 1 1 10rem;
    overflow-wrap: anywhere;
  }
  .valor {
    font-variant-numeric: tabular-nums;
  }
  .linha-edicao,
  .confirmar,
  .form {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 0.5rem;
  }
  .confirmar {
    flex-basis: 100%;
    align-items: center;
    font: var(--m3-body-small);
    color: var(--m3c-error);
  }
  .field-label {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .campo {
    padding: 0.4rem 0.5rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.25rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-medium);
  }
  .campo-desc {
    width: 14rem;
    max-width: 100%;
  }
  .campo-valor {
    width: 7rem;
    text-align: right;
  }
  .campo:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
  .total {
    margin: 0;
    font: var(--m3-body-medium);
  }
</style>
