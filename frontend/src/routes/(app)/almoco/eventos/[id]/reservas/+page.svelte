<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";
  import { Button } from "m3-svelte";
  import {
    api,
    type Reserva,
    type Evento,
    type RegisterPaymentPayload,
    type RevokePaymentPayload,
    type EditPaymentPayload,
  } from "$lib/api";
  import {
    formatCAD,
    formatDateBR,
    isEventoAtivo,
    isEventoFuturo,
    classificarAPagar,
  } from "$lib/format";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { waMeUrl } from "$lib/phone";
  import PaymentForm from "$lib/components/PaymentForm.svelte";
  import PaymentList from "$lib/components/PaymentList.svelte";
  import VagasRestantes from "$lib/components/VagasRestantes.svelte";

  const eventoId = $page.params.id ?? "";

  let reservas = $state<Reserva[]>([]);
  let loading = $state(true);
  let eventoAtual = $state<Evento | null>(null);
  let eventoAtivo = $state<Evento | null>(null);
  let eventoAtualMuitoFuturo = $state(false);
  // ID da reserva cuja área de pagamento está expandida (null = nenhuma)
  let pagandoReservaId = $state<string | null>(null);
  // ID da reserva cuja confirmação de cancelamento está expandida (null = nenhuma)
  let cancelandoReservaId = $state<string | null>(null);
  // IDs com ação em progresso (pagamento/cancelamento)
  let emAndamento = $state<Set<string>>(new Set());

  onMount(async () => {
    try {
      const [reservasData, eventos] = await Promise.all([
        api.listReservas(eventoId),
        api.listEventos(),
      ]);
      reservas = reservasData;

      const ativo =
        eventos
          .filter((e) => isEventoAtivo(e.date))
          .sort((a, b) => a.date.localeCompare(b.date))[0] ?? null;

      eventoAtual = eventos.find((e) => e.id === eventoId) ?? null;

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

  function replaceReserva(updated: Reserva): void {
    reservas = reservas.map((r) => (r.id === updated.id ? updated : r));
  }

  // Ressincroniza a lista após 409 (concorrência) — página não-realtime.
  async function listReservas(): Promise<void> {
    try {
      reservas = await api.listReservas(eventoId);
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
  {#if eventoAtivo}
    <div class="banner banner-aviso">
      <span class="material-symbols-outlined" aria-hidden="true">info</span>
      <span>
        Há reservas abertas para
        <button
          type="button"
          class="banner-link"
          onclick={() => goto(`/almoco/eventos/${eventoAtivo!.id}/reservas`)}
        >
          {formatDateBR(eventoAtivo.date)}
        </button>.
      </span>
    </div>
  {:else if eventoAtualMuitoFuturo}
    <div class="banner banner-aviso">
      <span class="material-symbols-outlined" aria-hidden="true">warning</span>
      <span
        >Este evento está muito longe — provavelmente estamos na data errada.</span
      >
    </div>
  {/if}

  <header class="head">
    <h1 class="headline">Reservas</h1>
    {#if eventoAtual}
      <VagasRestantes
        meatRemaining={eventoAtual.meatRemaining}
        veganRemaining={eventoAtual.veganRemaining}
      />
    {/if}
    <div class="head-actions">
      <Button variant="text" onclick={() => goto("/almoco")}>← Almoço</Button>
      <Button
        variant="filled"
        onclick={() => goto(`/almoco/eventos/${eventoId}/reservas/novo`)}
      >
        Nova reserva
      </Button>
    </div>
  </header>

  {#if loading}
    <p class="info">Carregando...</p>
  {:else if reservas.length === 0}
    <p class="info">Nenhuma reserva ainda.</p>
  {:else}
    <ul class="lista">
      {#each reservas as r (r.id)}
        {@const estado = classificarAPagar(r.aPagar)}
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
              <span class="item-nome">
                {r.name}
                {#if r.checkedInAt}
                  <span class="badge-checkin" aria-label="presente">✓</span>
                {/if}
              </span>
              <span class="item-info">
                {r.items
                  .map((i) => `${i.quantidade}× ${i.type} (${i.categoria})`)
                  .join(", ")}
              </span>
              <span class="item-apagar item-apagar--{estado}">
                {estado === "devendo"
                  ? `A pagar: ${formatCAD(r.aPagar)}`
                  : estado === "quitado"
                    ? "Quitado"
                    : `Doação: ${formatCAD(-r.aPagar)}`}
              </span>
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
            {@const wa = waMeUrl(r.contact)}
            <div class="item-contato">
              {#if wa}
                <a
                  class="contato-link"
                  href={wa}
                  target="_blank"
                  rel="noopener noreferrer"
                  title="Abrir no WhatsApp"
                >
                  <span
                    class="material-symbols-outlined contato-icon"
                    aria-hidden="true">chat</span
                  >
                  {r.contact}
                </a>
              {:else}
                <span class="contato-text">{r.contact}</span>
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
  .banner-link {
    background: none;
    border: none;
    padding: 0;
    cursor: pointer;
    font: var(--m3-body-medium);
    color: var(--m3c-on-secondary-container);
    text-decoration: underline;
  }
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .head-actions {
    display: flex;
    gap: 0.5rem;
    align-items: center;
  }
  .headline {
    margin: 0;
    font: var(--m3-headline-small);
    color: var(--m3c-on-surface);
  }
  .info {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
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
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    flex: 1;
    padding: 0.75rem 1rem;
    background: transparent;
    border: none;
    border-right: 1px solid var(--m3c-outline-variant);
    cursor: pointer;
    text-align: left;
  }
  .item-nome {
    font: var(--m3-body-large);
    color: var(--m3c-on-surface);
    font-weight: 500;
    display: flex;
    align-items: center;
    gap: 0.4rem;
  }
  .badge-checkin {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    background: var(--m3c-primary);
    color: var(--m3c-on-primary);
    border-radius: 50%;
    width: 1.25rem;
    height: 1.25rem;
    font-size: 0.75rem;
    font-weight: 700;
    flex-shrink: 0;
  }
  .item-info {
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .item-apagar {
    font: var(--m3-body-medium);
    font-weight: 500;
  }
  .item-apagar--devendo {
    color: var(--m3c-error);
  }
  .item-apagar--quitado {
    color: var(--m3c-primary);
  }
  .item-apagar--doação {
    color: var(--m3c-tertiary, var(--m3c-primary));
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
