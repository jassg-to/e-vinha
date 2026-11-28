<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";
  import { Button } from "m3-svelte";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import {
    api,
    type ReservaItemPayload,
    type ProductItemPayload,
    type Produto,
    type Evento,
  } from "$lib/api";
  import { snackbarStore } from "$lib/stores/snackbar";
  import ReservaItemsEditor from "$lib/components/ReservaItemsEditor.svelte";
  import OverrideConfirm from "$lib/components/OverrideConfirm.svelte";
  import VagasRestantes from "$lib/components/VagasRestantes.svelte";
  import PessoaPicker from "$lib/components/pessoas/PessoaPicker.svelte";
  import AnotacaoField from "$lib/components/AnotacaoField.svelte";

  const eventoId = $page.params.id ?? "";

  let name = $state("");
  let contact = $state("");
  let pessoaId = $state("");
  // Nasce vazia (D10): o operador marca os pratos; "Criar reserva" continua
  // desabilitado até haver ao menos um prato ou produto.
  let items = $state<ReservaItemPayload[]>([]);
  let anotacao = $state("");
  let productItems = $state<ProductItemPayload[]>([]);
  let extraCharge = $state(0);
  let produtos = $state<Produto[]>([]);
  let submitting = $state(false);
  let eventoAtual = $state<Evento | null>(null);

  // fluxo de override: motivo do 409, ou null quando sem confirmação pendente
  let overrideMotivo = $state<string | null>(null);

  onMount(async () => {
    try {
      const [prods, eventos] = await Promise.all([
        api.listProdutos(eventoId),
        api.listEventos(),
      ]);
      produtos = prods;
      eventoAtual = eventos.find((e) => e.id === eventoId) ?? null;
    } catch {
      // produtos e evento opcionais para o form — silenciar erro de carregamento
    }
  });

  async function enviar(force: boolean): Promise<void> {
    // Limpar confirmação obsoleta no início de cada tentativa
    overrideMotivo = null;
    submitting = true;
    try {
      await api.createReserva(eventoId, {
        items,
        productItems,
        extraCharge,
        force,
        pessoaId,
        anotacao,
      });
      snackbarStore.show({ text: "Reserva criada.", severity: "info" });
      goto(`/almoco/eventos/${eventoId}/reservas`);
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

  function onSubmit(e: SubmitEvent): void {
    e.preventDefault();
    // Guarda manual (defesa em profundidade — P11, vínculo obrigatório): o
    // botão já fica disabled com pessoaId === "", mas o PessoaPicker zera
    // pessoaId sempre que o operador digita em vez de selecionar uma
    // sugestão, então o estado inválido é alcançável a qualquer momento.
    if (pessoaId === "") {
      snackbarStore.show({
        text: "Selecione ou crie uma pessoa antes de criar a reserva.",
        severity: "error",
      });
      return;
    }
    enviar(false);
  }
</script>

<section class="page">
  <PageHeader
    title="Nova reserva"
    backHref={`/almoco/eventos/${eventoId}/reservas`}
    backLabel="Reservas"
  />

  {#if eventoAtual}
    <VagasRestantes
      meatRemaining={eventoAtual.meatRemaining}
      veganRemaining={eventoAtual.veganRemaining}
      meatCapacity={eventoAtual.meatCapacity}
      veganCapacity={eventoAtual.veganCapacity}
    />
  {/if}

  <form class="form" onsubmit={onSubmit}>
    <!-- name/contact viraram rascunho de CRIAÇÃO de Pessoa no PessoaPicker
         (P11) — não são mais campos da reserva. Só pessoaId vai no payload.
         requireVinculo mostra o aviso visual quando o operador digita sem
         selecionar (mesmo padrão de Recepção/Agendamentos); o bloqueio de
         verdade é o disabled do botão + a guarda manual em onSubmit — o
         PessoaPicker zera pessoaId sempre que o operador digita em vez de
         selecionar uma sugestão. -->
    <PessoaPicker
      bind:name
      bind:contact
      bind:pessoaId
      contactLabel="Telefone ou usuário do WhatsApp"
      required
      requireVinculo
    />

    <AnotacaoField bind:value={anotacao} />

    <ReservaItemsEditor
      bind:items
      bind:productItems
      bind:extraCharge
      {produtos}
      evento={eventoAtual}
    />

    <div class="actions">
      <Button
        variant="filled"
        type="submit"
        disabled={submitting ||
          pessoaId === "" ||
          (items.length === 0 && productItems.length === 0)}
      >
        Criar reserva
      </Button>
      <Button
        variant="text"
        type="button"
        onclick={() => goto(`/almoco/eventos/${eventoId}/reservas`)}
      >
        Voltar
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
  .actions {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
    padding-top: 0.5rem;
  }
</style>
