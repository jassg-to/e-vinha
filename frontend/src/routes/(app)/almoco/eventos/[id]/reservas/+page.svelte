<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";
  import { Button } from "m3-svelte";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import ReservaCard from "$lib/components/ReservaCard.svelte";
  import {
    api,
    type Reserva,
    type Evento,
    type RegisterPaymentPayload,
    type RevokePaymentPayload,
    type EditPaymentPayload,
  } from "$lib/api";
  import { isEventoAtivo, isEventoFuturo, todayTorontoISO } from "$lib/format";
  import SeletorEvento from "$lib/components/SeletorEvento.svelte";
  import {
    MSG_EVENTO_NAO_ENCONTRADO,
    eventoMaisProximo,
    opcoesSeletor,
    textoAvisoReservas,
  } from "$lib/eventoSelecao";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { contactLink, formatarContato } from "$lib/contato";
  import PaymentForm from "$lib/components/PaymentForm.svelte";
  import PaymentList from "$lib/components/PaymentList.svelte";
  import VagasRestantes from "$lib/components/VagasRestantes.svelte";
  import {
    ORDEM_PADRAO,
    lerOrdemSalva,
    ordenarReservas,
    salvarOrdem,
    type OrdemReservas,
  } from "$lib/reservasOrdenacao";
  import { filtrarReservas } from "$lib/reservasBusca";

  const eventoId = $page.params.id ?? "";

  // A lista exibida é o próprio array, ordenado só em pontos de carga (carga
  // inicial, ressincronização após 409, troca de ordem) — nunca por $derived:
  // pagar/editar na lista não pode fazer a reserva pular de lugar (Q4).
  let reservas = $state<Reserva[]>([]);
  let ordem = $state<OrdemReservas>(ORDEM_PADRAO);
  // Busca por nome/contato (D11): só no cliente, sem persistência — sair da tela
  // ou trocar de evento remonta a página e zera. A ordem de `reservas` não muda:
  // `visiveis` só filtra, então uma reserva entra/sai conforme casa, sem pular.
  let busca = $state("");
  let visiveis = $derived(filtrarReservas(reservas, busca));
  let loading = $state(true);
  let eventoAtual = $state<Evento | null>(null);
  let eventoAtivo = $state<Evento | null>(null);
  let eventoAtualMuitoFuturo = $state(false);
  // Seleção de evento (almoco-seletor-evento): lista da carga, padrão e o
  // estado "evento inexistente" (seletor com placeholder + mensagem, sem erro).
  const hoje = todayTorontoISO();
  let eventos = $state<Evento[]>([]);
  let naoEncontrado = $state(false);
  let opcoes = $derived(opcoesSeletor(eventos, hoje, eventoId));
  let padrao = $derived(eventoMaisProximo(eventos, hoje));
  // Faixa única de avisos (até duas frases, sem data repetida).
  let avisos = $derived(
    textoAvisoReservas({
      selecionado: eventoAtual,
      padrao,
      eventoAtivo,
      muitoFuturo: eventoAtualMuitoFuturo,
    }),
  );
  let avisoIcone = $derived(
    avisos?.frases.some((f) => f.texto.includes("muito longe"))
      ? "warning"
      : "info",
  );
  // ID da reserva cuja área de pagamento está expandida (null = nenhuma)
  let pagandoReservaId = $state<string | null>(null);
  // ID da reserva cuja confirmação de cancelamento está expandida (null = nenhuma)
  let cancelandoReservaId = $state<string | null>(null);
  // IDs com ação em progresso (pagamento/cancelamento)
  let emAndamento = $state<Set<string>>(new Set());

  onMount(async () => {
    ordem = lerOrdemSalva();
    try {
      // listReservas com catch local: para um evento inexistente ela dá 404, e
      // isso não pode derrubar a tela (vira "não encontrado", sem snackbar).
      let erroReservas: Error | null = null;
      const [reservasData, lista] = await Promise.all([
        api.listReservas(eventoId).catch((e: unknown) => {
          erroReservas = e as Error;
          return [] as Reserva[];
        }),
        api.listEventos(),
      ]);
      eventos = lista;

      eventoAtual = lista.find((e) => e.id === eventoId) ?? null;
      if (!eventoAtual) {
        naoEncontrado = true;
        return;
      }
      if (erroReservas) {
        snackbarStore.show({
          text: (erroReservas as Error).message,
          severity: "error",
        });
      }
      reservas = ordenarReservas(reservasData, ordem);

      const ativo =
        lista
          .filter((e) => isEventoAtivo(e.date))
          .sort((a, b) => a.date.localeCompare(b.date))[0] ?? null;

      if (ativo && ativo.id !== eventoId) {
        eventoAtivo = ativo;
      } else if (
        !ativo &&
        eventoAtual &&
        !isEventoAtivo(eventoAtual.date) &&
        isEventoFuturo(eventoAtual.date)
      ) {
        eventoAtualMuitoFuturo = true;
      }
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      loading = false;
    }
  });

  // Troca de evento pelo seletor: navegação (push, o "voltar" retorna). O
  // +layout.svelte remonta a página quando o id muda. Bloqueada durante ação em
  // andamento (a resposta cairia na tela do outro evento).
  function escolherEvento(id: string): boolean {
    if (emAndamento.size > 0) return false;
    if (id === eventoId) return true;
    void goto(`/almoco/eventos/${id}/reservas`);
    return true;
  }

  function escolherOrdem(o: OrdemReservas): void {
    salvarOrdem(o);
    ordem = o;
    reservas = ordenarReservas(reservas, o);
  }

  function replaceReserva(updated: Reserva): void {
    reservas = reservas.map((r) => (r.id === updated.id ? updated : r));
  }

  // Ressincroniza a lista após 409 (concorrência) — página não-realtime.
  async function listReservas(): Promise<void> {
    try {
      reservas = ordenarReservas(await api.listReservas(eventoId), ordem);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }

  async function onRevokePayment(
    r: Reserva,
    index: number,
    expected: { method: "dinheiro" | "square" | "etransfer"; amount: number },
  ): Promise<void> {
    if (emAndamento.has(r.id)) return;
    emAndamento = new Set([...emAndamento, r.id]);
    try {
      const payload: RevokePaymentPayload = {
        expected,
        expectedCount: r.payments.length,
      };
      const updated = await api.revokePayment(eventoId, r.id, index, payload);
      replaceReserva(updated);
    } catch (e: unknown) {
      const err = e as Error & { status?: number };
      snackbarStore.show({ text: err.message, severity: "error" });
      if (err.status === 409) {
        await listReservas();
      }
    } finally {
      emAndamento = new Set([...emAndamento].filter((id) => id !== r.id));
    }
  }

  async function onEditPayment(
    r: Reserva,
    index: number,
    expected: { method: "dinheiro" | "square" | "etransfer"; amount: number },
    novo: { method: "dinheiro" | "square" | "etransfer"; amount: number },
  ): Promise<void> {
    if (emAndamento.has(r.id)) return;
    emAndamento = new Set([...emAndamento, r.id]);
    try {
      const payload: EditPaymentPayload = {
        expected,
        expectedCount: r.payments.length,
        method: novo.method,
        amount: novo.amount,
      };
      const updated = await api.editPayment(eventoId, r.id, index, payload);
      replaceReserva(updated);
    } catch (e: unknown) {
      const err = e as Error & { status?: number };
      snackbarStore.show({ text: err.message, severity: "error" });
      if (err.status === 409) {
        await listReservas();
      }
    } finally {
      emAndamento = new Set([...emAndamento].filter((id) => id !== r.id));
    }
  }

  async function onRegisterPayment(
    r: Reserva,
    payload: RegisterPaymentPayload,
  ): Promise<void> {
    if (emAndamento.has(r.id)) return;
    emAndamento = new Set([...emAndamento, r.id]);
    try {
      const updated = await api.registerPayment(eventoId, r.id, payload);
      replaceReserva(updated);
      pagandoReservaId = null;
      snackbarStore.show({ text: "Pagamento registrado.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      emAndamento = new Set([...emAndamento].filter((id) => id !== r.id));
    }
  }

  async function onCancelar(r: Reserva): Promise<void> {
    if (emAndamento.has(r.id)) return;
    emAndamento = new Set([...emAndamento, r.id]);
    try {
      await api.deleteReserva(eventoId, r.id);
      reservas = reservas.filter((rv) => rv.id !== r.id);
      cancelandoReservaId = null;
      snackbarStore.show({ text: "Reserva cancelada.", severity: "info" });
      // Ressincroniza os totais de carne/vegana do topo (capacidade liberada).
      // Página não-realtime: o backend já recalculou; relemos o evento por id.
      // Falha de refetch não reverte o cancelamento — apenas avisa que os totais
      // podem estar defasados até um reload.
      try {
        const eventos = await api.listEventos();
        eventoAtual = eventos.find((e) => e.id === eventoId) ?? eventoAtual;
      } catch {
        snackbarStore.show({
          text: "Reserva cancelada, mas os totais podem estar desatualizados — recarregue a página.",
          severity: "warning",
        });
      }
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      cancelandoReservaId = null;
    } finally {
      emAndamento = new Set([...emAndamento].filter((id) => id !== r.id));
    }
  }
</script>

<section class="page">
  <PageHeader
    title="Reservas"
    backHref={`/almoco/eventos/${eventoId}`}
    backLabel="Evento"
  >
    {#if eventoAtual}
      <VagasRestantes
        meatRemaining={eventoAtual.meatRemaining}
        veganRemaining={eventoAtual.veganRemaining}
        meatCapacity={eventoAtual.meatCapacity}
        veganCapacity={eventoAtual.veganCapacity}
      />
    {/if}
    {#if !naoEncontrado}
      <Button
        variant="filled"
        onclick={() => goto(`/almoco/eventos/${eventoId}/reservas/novo`)}
      >
        Nova reserva
      </Button>
    {/if}
  </PageHeader>

  <!-- Seletor abaixo do header, fora do {#if loading}. O aviso de evento não
       padrão entra na faixa única abaixo (aviso={null}), junto com os banners. -->
  <SeletorEvento
    {opcoes}
    selecionadoId={naoEncontrado ? null : eventoId}
    aviso={null}
    disabled={emAndamento.size > 0}
    onescolher={escolherEvento}
  />

  {#if avisos}
    <div class="banner banner-aviso" role="status">
      <span class="material-symbols-outlined" aria-hidden="true"
        >{avisoIcone}</span
      >
      <span>
        {#each avisos.frases as frase, i (i)}
          <span class="frase"
            >{frase.texto}{#if frase.link}<button
                type="button"
                class="banner-link"
                onclick={() =>
                  goto(`/almoco/eventos/${frase.link!.eventoId}/reservas`)}
                >{frase.link.rotulo}</button
              >.{/if}</span
          >
        {/each}
      </span>
    </div>
  {/if}

  {#if loading}
    <LoadingFeedback variant="spinner" label="Carregando reservas…" />
  {:else if naoEncontrado}
    <EmptyState icon="event_busy" title={MSG_EVENTO_NAO_ENCONTRADO} />
  {:else if reservas.length === 0}
    <EmptyState
      icon="forum"
      title="Nenhuma reserva"
      description="Ainda não há reservas para este evento."
    />
  {:else}
    <div class="barra">
      <div class="busca">
        <input
          type="search"
          class="busca-input"
          bind:value={busca}
          placeholder="Buscar por nome ou contato"
          aria-label="Buscar reservas por nome ou contato"
        />
        {#if busca !== ""}
          <button
            type="button"
            class="busca-limpar"
            aria-label="Limpar busca"
            onclick={() => (busca = "")}
          >
            <span class="material-symbols-outlined" aria-hidden="true"
              >close</span
            >
          </button>
        {/if}
      </div>
      <div class="ordem" role="group" aria-label="Ordenar reservas">
        <span class="ordem-rotulo">Ordenar:</span>
        <button
          type="button"
          class="ordem-btn"
          class:ordem-btn--ativo={ordem === "atualizacao"}
          aria-pressed={ordem === "atualizacao"}
          onclick={() => escolherOrdem("atualizacao")}
        >
          Última atualização
        </button>
        <button
          type="button"
          class="ordem-btn"
          class:ordem-btn--ativo={ordem === "nome"}
          aria-pressed={ordem === "nome"}
          onclick={() => escolherOrdem("nome")}
        >
          Nome (A–Z)
        </button>
      </div>
    </div>
    {#if visiveis.length === 0}
      <EmptyState
        icon="search_off"
        title={`Nenhuma reserva encontrada para “${busca.trim()}”.`}
      >
        <Button
          variant="outlined"
          style="height: 44px;"
          onclick={() => (busca = "")}
        >
          Limpar busca
        </Button>
      </EmptyState>
    {/if}
    <ul class="lista">
      {#each visiveis as r (r.id)}
        <li class="item">
          <!-- Linha principal: navegação e ações inline como irmãos (R1-W2) -->
          <div class="item-row">
            <!-- Botão de navegação — não aninha interativos dentro -->
            <button
              type="button"
              class="item-btn"
              onclick={() =>
                goto(`/almoco/eventos/${eventoId}/reservas/${r.id}`)}
            >
              <ReservaCard
                reserva={r}
                mostrarAtualizacao={ordem === "atualizacao"}
              />
            </button>

            <!-- Ações inline (irmãs do botão de navegação, fora dele) -->
            <div class="item-acoes">
              <Button
                variant="text"
                disabled={emAndamento.has(r.id)}
                onclick={() => {
                  pagandoReservaId = pagandoReservaId === r.id ? null : r.id;
                  cancelandoReservaId = null;
                }}
              >
                {pagandoReservaId === r.id
                  ? "Fechar pagamento"
                  : r.payments.length > 0
                    ? "Pagamentos"
                    : "Registrar pagamento"}
              </Button>
              <!-- RSV-015: ocultar "Cancelar reserva" quando reserva possui check-in (defesa em profundidade — backend também rejeita com 409) -->
              {#if !r.checkedInAt}
                <Button
                  variant="text"
                  disabled={emAndamento.has(r.id)}
                  onclick={() => {
                    cancelandoReservaId =
                      cancelandoReservaId === r.id ? null : r.id;
                    pagandoReservaId = null;
                  }}
                >
                  {cancelandoReservaId === r.id ? "Fechar" : "Cancelar reserva"}
                </Button>
              {/if}
            </div>
          </div>

          <!-- Telefone com link de WhatsApp — irmão do botão de navegação (não
               aninhado em <button>); espelha o padrão do Caixa (R1-W2/A11y). -->
          {#if r.contact}
            {@const link = contactLink(r.contact)}
            <div class="item-contato">
              {#if link}
                <a
                  class="contato-link"
                  href={link.href}
                  target="_blank"
                  rel="noopener noreferrer"
                  title={link.kind === "whatsapp"
                    ? "Abrir no WhatsApp"
                    : "Abrir no Instagram"}
                >
                  <span
                    class="material-symbols-outlined contato-icon"
                    aria-hidden="true"
                    >{link.kind === "whatsapp" ? "chat" : "forum"}</span
                  >
                  {link.display}
                </a>
              {:else}
                <span class="contato-text">{formatarContato(r.contact)}</span>
              {/if}
            </div>
          {/if}

          <!-- Área de pagamento (expandível) -->
          {#if pagandoReservaId === r.id}
            <div class="item-pagamento">
              <PaymentList
                payments={r.payments}
                disabled={emAndamento.has(r.id)}
                onrevoke={(index, expected) =>
                  onRevokePayment(r, index, expected)}
                onedit={(index, expected, novo) =>
                  onEditPayment(r, index, expected, novo)}
              />
              <PaymentForm
                disabled={emAndamento.has(r.id)}
                onsubmit={(payload) => onRegisterPayment(r, payload)}
              />
            </div>
          {/if}

          <!-- Área de confirmação de cancelamento (expandível) -->
          {#if cancelandoReservaId === r.id}
            <div class="item-cancelar">
              <p class="cancelar-pergunta">
                Cancelar reserva de <strong>{r.name}</strong>?
              </p>
              <div class="cancelar-acoes">
                <Button
                  variant="filled"
                  type="button"
                  disabled={emAndamento.has(r.id)}
                  onclick={() => onCancelar(r)}
                >
                  Confirmar cancelamento
                </Button>
                <Button
                  variant="text"
                  type="button"
                  disabled={emAndamento.has(r.id)}
                  onclick={() => (cancelandoReservaId = null)}
                >
                  Voltar
                </Button>
              </div>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }
  .banner {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.75rem 1rem;
    border-radius: 0.5rem;
    font: var(--m3-body-medium);
  }
  .banner-aviso {
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
  }
  .banner .material-symbols-outlined {
    font-size: 20px;
    flex-shrink: 0;
  }
  .frase + .frase {
    margin-left: 0.3em;
  }
  .banner-link {
    background: none;
    border: none;
    padding: 0;
    cursor: pointer;
    font: var(--m3-body-medium);
    color: var(--m3c-on-secondary-container);
    text-decoration: underline;
  }
  .barra {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem 1rem;
  }
  .busca {
    position: relative;
    flex: 1 1 16rem;
    min-width: 0;
  }
  .busca-input {
    width: 100%;
    box-sizing: border-box;
    min-height: 44px;
    padding: 0.5rem 2.75rem 0.5rem 0.75rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.5rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-medium);
  }
  /* O "x" nativo do WebKit some: o botão próprio (44×44) é o único. */
  .busca-input::-webkit-search-cancel-button {
    display: none;
  }
  .busca-limpar {
    position: absolute;
    top: 0;
    right: 0;
    width: 44px;
    height: 44px;
    display: flex;
    align-items: center;
    justify-content: center;
    border: none;
    background: transparent;
    color: var(--m3c-on-surface-variant);
    cursor: pointer;
  }
  .ordem {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .ordem-rotulo {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .ordem-btn {
    min-height: 44px;
    padding: 0.35rem 0.85rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 2rem;
    background: transparent;
    color: var(--m3c-on-surface-variant);
    font: var(--m3-body-small);
    cursor: pointer;
    transition: background 0.1s;
  }
  .ordem-btn:hover {
    background: var(--m3c-surface-variant);
  }
  .ordem-btn--ativo {
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
    border-color: var(--m3c-secondary-container);
    font-weight: 600;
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
    border: 1px solid var(--m3c-outline-variant);
    border-radius: 0.5rem;
    overflow: hidden;
  }
  /* item-row: botão de navegação + ações como irmãos (R1-W2) */
  .item-row {
    display: flex;
    align-items: stretch;
    gap: 0;
  }
  .item-btn {
    flex: 1;
    padding: 0;
    background: transparent;
    border: none;
    border-right: 1px solid var(--m3c-outline-variant);
    cursor: pointer;
    text-align: left;
  }
  .item-acoes {
    display: flex;
    flex-direction: column;
    justify-content: center;
    gap: 0.25rem;
    padding: 0.5rem;
    flex-shrink: 0;
  }
  .item-contato {
    padding: 0 1rem 0.5rem;
    font: var(--m3-body-small);
  }
  .contato-link {
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    color: var(--m3c-primary);
    text-decoration: none;
    width: fit-content;
  }
  .contato-link:hover {
    text-decoration: underline;
  }
  .contato-icon {
    font-size: 14px;
  }
  .contato-text {
    color: var(--m3c-on-surface-variant);
  }
  .item-pagamento {
    padding: 0.75rem 1rem;
    border-top: 1px solid var(--m3c-outline-variant);
    background: var(--m3c-surface-variant);
  }
  .item-cancelar {
    padding: 0.75rem 1rem;
    border-top: 1px solid var(--m3c-outline-variant);
    background: var(--m3c-surface-variant);
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .cancelar-pergunta {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .cancelar-acoes {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
</style>
