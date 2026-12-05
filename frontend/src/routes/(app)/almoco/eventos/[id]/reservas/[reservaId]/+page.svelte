<script lang="ts">
  import { onMount } from "svelte";
  import { beforeNavigate, goto } from "$app/navigation";
  import { page } from "$app/stores";
  import { Button } from "m3-svelte";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import {
    api,
    type Reserva,
    type ReservaItemPayload,
    type ProductItemPayload,
    type Produto,
    type Evento,
  } from "$lib/api";
  import { formatCAD } from "$lib/format";
  import { snackbarStore } from "$lib/stores/snackbar";
  import ReservaItemsEditor from "$lib/components/ReservaItemsEditor.svelte";
  import OverrideConfirm from "$lib/components/OverrideConfirm.svelte";
  import VinculoPessoaControl from "$lib/components/pessoas/VinculoPessoaControl.svelte";
  import AnotacaoField from "$lib/components/AnotacaoField.svelte";
  import { patchPessoaId } from "$lib/vinculo";
  import ConfirmarDescarteDialog from "$lib/components/ConfirmarDescarteDialog.svelte";
  import {
    reservaDraftDirty,
    saidaSemPerguntar,
    type ReservaDraft,
  } from "$lib/reservaDraft";
  import { sessaoStore } from "$lib/stores/sessao";

  const eventoId = $page.params.id ?? "";
  const reservaId = $page.params.reservaId ?? "";
  const listaHref = `/almoco/eventos/${eventoId}/reservas`;

  let reserva = $state<Reserva | null>(null);
  let loaded = $state(false);
  let submitting = $state(false);

  // campos do form
  let items = $state<ReservaItemPayload[]>([]);
  let productItems = $state<ProductItemPayload[]>([]);
  let extraCharge = $state(0);
  let produtos = $state<Produto[]>([]);
  let eventoAtual = $state<Evento | null>(null);
  // vínculo com o catálogo de Pessoas (P10) — pessoaIdOriginal semeado do
  // servidor, comparado contra pessoaId por patchPessoaId no envio.
  let pessoaId = $state("");
  let pessoaIdOriginal = $state("");
  // Anotação da reserva (D3/D7): semeada de found.anotacao; PATCH é full replace,
  // então sempre reenviada.
  let anotacao = $state("");

  // fluxo de override: motivo do 409, ou null quando sem confirmação pendente
  let overrideMotivo = $state<string | null>(null);

  // Rascunho (Q5/Q6): seed = o que a reserva persiste, capturado no onMount
  // (cópia profunda — o editor faz bind nos arrays). sujo = difere do seed.
  let seed = $state<ReservaDraft | null>(null);
  let sujo = $derived(
    seed !== null &&
      reservaDraftDirty(
        { items, productItems, extraCharge, pessoaId, anotacao },
        seed,
      ),
  );
  // Disponibilidade única dos dois "Salvar" (topo e pé).
  // Reserva anônima (walk-in sem pessoa, lancamento-almoco D1) salva sem pessoa e continua
  // anônima: o termo de pessoa só vale para as demais.
  let podeSalvar = $derived(
    !submitting &&
      (pessoaId !== "" || reserva?.anonimo === true) &&
      (items.length > 0 || productItems.length > 0),
  );

  // Saída com confirmação (D7). `liberado` vira true imediatamente antes de
  // qualquer saída intencional, para o beforeNavigate não interceptar o goto
  // da própria tela.
  let liberado = false;
  let confirmandoDescarte = $state(false);
  let destinoPendente: URL | string | null = null;

  beforeNavigate((nav) => {
    if (liberado || !sujo) return;
    // Navegações de guard/sessão (logout, 401, /espera, perda de roles.almoco)
    // não podem ser canceladas — senão o usuário fica preso aqui (R1-B1).
    if (saidaSemPerguntar(nav.to?.url ?? null, $sessaoStore)) return;
    nav.cancel();
    // recarregar/fechar aba/link externo: cancel() dispara o aviso nativo.
    if (nav.willUnload) return;
    destinoPendente = nav.to?.url ?? null;
    confirmandoDescarte = true;
  });

  function sair(destino: URL | string): void {
    liberado = true;
    void goto(destino);
  }

  function descartar(): void {
    if (!sujo) {
      sair(listaHref);
      return;
    }
    destinoPendente = listaHref;
    confirmandoDescarte = true;
  }

  onMount(async () => {
    try {
      const [lista, prods, eventos] = await Promise.all([
        api.listReservas(eventoId),
        api.listProdutos(eventoId).catch(() => [] as Produto[]),
        // Evento é opcional (preços na grade/resumo) — falha não bloqueia o form
        api.listEventos().catch(() => [] as Evento[]),
      ]);
      const found = lista.find((r) => r.id === reservaId) ?? null;
      if (!found) {
        snackbarStore.show({
          text: "Reserva não encontrada.",
          severity: "error",
        });
        goto(`/almoco/eventos/${eventoId}/reservas`);
        return;
      }
      reserva = found;
      // Full-array: reconstruir items e productItems do estado atual (R1-N2)
      items = found.items.map((i) => ({
        type: i.type,
        categoria: i.categoria,
        quantidade: i.quantidade,
      }));
      productItems = found.productItems.map((pi) => ({
        produtoId: pi.produtoId,
        quantity: pi.quantity,
      }));
      extraCharge = found.extraCharge;
      pessoaId = found.pessoaId;
      pessoaIdOriginal = found.pessoaId;
      anotacao = found.anotacao;
      seed = {
        items: items.map((i) => ({ ...i })),
        productItems: productItems.map((pi) => ({ ...pi })),
        extraCharge,
        pessoaId,
        anotacao,
      };
      produtos = prods;
      eventoAtual = eventos.find((e) => e.id === eventoId) ?? null;
      loaded = true;
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  });

  async function enviar(force: boolean): Promise<void> {
    // Limpar confirmação obsoleta no início de cada tentativa
    overrideMotivo = null;
    submitting = true;
    try {
      await api.updateReserva(eventoId, reservaId, {
        items,
        productItems,
        extraCharge,
        force,
        pessoaId: patchPessoaId(pessoaIdOriginal, pessoaId),
        anotacao,
      });
      snackbarStore.show({ text: "Reserva atualizada.", severity: "info" });
      sair(listaHref);
    } catch (e: unknown) {
      const err = e as { status?: number; message?: string };
      // 409 na 1ª tentativa (force=false) → oferecer override com o motivo do backend
      if (err.status === 409 && !force) {
        overrideMotivo = err.message ?? "Conflito desconhecido.";
      } else {
        // 400/404/outros, ou 409 que volta com force=true → snackbar (sem loop)
        snackbarStore.show({ text: (e as Error).message, severity: "error" });
      }
    } finally {
      submitting = false;
    }
  }

  function salvar(): void {
    // Guarda manual (defesa em profundidade — P11, vínculo obrigatório): o
    // botão já fica disabled com pessoaId === "", mas o PessoaPicker (dentro
    // de VinculoPessoaControl) zera pessoaId sempre que o operador digita em
    // vez de selecionar, então o estado inválido é alcançável a qualquer
    // momento.
    // Exceção: reserva anônima (D1) salva sem pessoa e o pessoaId não vai no corpo.
    if (pessoaId === "" && reserva?.anonimo !== true) {
      snackbarStore.show({
        text: "Selecione ou crie uma pessoa antes de salvar a reserva.",
        severity: "error",
      });
      return;
    }
    // Q6: sem mudança não grava (sem updatedAt, sem audit, sem snackbar).
    if (!sujo) {
      sair(listaHref);
      return;
    }
    enviar(false);
  }

  function onSubmit(e: SubmitEvent): void {
    e.preventDefault();
    salvar();
  }
  // Alvo de toque ≥44px (Analyst §Regras; frontend-svelte.md §8): o Button
  // padrão do m3-svelte (size "s") tem 40px. `style` sobrescreve só a altura.
  const alvoToque = "height: 44px;";
</script>

<section class="page">
  <!-- Sem backHref: a saída é "Descartar" (com confirmação se sujo). Descartar
       fica sempre visível, inclusive com a carga falhada (R2-W1). -->
  <PageHeader title="Reserva">
    <Button
      variant="text"
      style={alvoToque}
      disabled={submitting}
      onclick={descartar}
    >
      Descartar
    </Button>
    {#if loaded && reserva}
      <Button
        variant="filled"
        type="button"
        style={alvoToque}
        disabled={!podeSalvar}
        onclick={salvar}
      >
        Salvar
      </Button>
    {/if}
  </PageHeader>

  {#if loaded && reserva}
    <form class="form" onsubmit={onSubmit}>
      <ReservaItemsEditor
        bind:items
        bind:productItems
        bind:extraCharge
        {produtos}
        evento={eventoAtual}
      />

      <!-- Nome/contato saíram (P11): identidade é resolvida a partir da
           Pessoa vinculada, dentro do próprio VinculoPessoaControl —
           correção inline substitui os TextFields que existiam aqui. -->
      <VinculoPessoaControl
        bind:pessoaId
        pessoaIdPersistido={pessoaIdOriginal}
      />

      <AnotacaoField bind:value={anotacao} />

      <p class="apagar">
        A pagar: <strong>{formatCAD(reserva.aPagar)}</strong>
      </p>

      <div class="actions">
        <Button
          variant="filled"
          type="submit"
          style={alvoToque}
          disabled={!podeSalvar}
        >
          Salvar
        </Button>
        <Button
          variant="text"
          type="button"
          style={alvoToque}
          disabled={submitting}
          onclick={descartar}
        >
          Descartar
        </Button>
      </div>
    </form>

    <!-- OverrideConfirm fora do <form> para evitar duplo-submit -->
    {#if overrideMotivo}
      <OverrideConfirm
        motivo={overrideMotivo}
        disabled={submitting}
        onconfirm={() => enviar(true)}
        oncancel={() => (overrideMotivo = null)}
      />
    {/if}
  {/if}

  <ConfirmarDescarteDialog
    bind:open={confirmandoDescarte}
    onconfirmar={() => sair(destinoPendente ?? listaHref)}
    oncontinuar={() => {
      confirmandoDescarte = false;
      destinoPendente = null;
    }}
  />
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }
  .form {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    max-width: 32rem;
  }
  .apagar {
    margin: 0;
    font: var(--m3-body-large);
    color: var(--m3c-on-surface);
  }
  .actions {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
    padding-top: 0.5rem;
  }
</style>
