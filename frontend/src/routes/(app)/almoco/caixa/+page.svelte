<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { goto } from "$app/navigation";
  import { Button } from "m3-svelte";
  import {
    api,
    type RegisterPaymentPayload,
    type RevokePaymentPayload,
    type EditPaymentPayload,
    type ReservaItemPayload,
    type ProductItemPayload,
  } from "$lib/api";
  import type { Evento, Produto } from "$lib/types";
  import { todayTorontoISO, formatCAD, classificarAPagar } from "$lib/format";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { refreshToken } from "$lib/stores/auth";
  import { guessE164, waMeUrl } from "$lib/phone";
  import { computeAPagarReserva } from "$lib/apagar";
  import {
    filterBySearch,
    filterByStatus,
    sortRows,
    hasDineIn,
    paymentMethods,
    type Linha,
    type StatusFiltro,
    type Coluna,
    type Ordenacao,
  } from "$lib/caixaTable";
  import { subscribeReservas, type RawReserva } from "$lib/realtime/reservas";
  import { subscribeEvento } from "$lib/realtime/evento";
  import { subscribeProdutos } from "$lib/realtime/produtos";
  import PaymentForm from "$lib/components/PaymentForm.svelte";
  import PaymentList from "$lib/components/PaymentList.svelte";
  import PaymentBadge from "$lib/components/PaymentBadge.svelte";
  import ReservaItemsEditor from "$lib/components/ReservaItemsEditor.svelte";
  import FundoCaixaPanel from "$lib/components/FundoCaixaPanel.svelte";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import { reservaDraftDirty, type ReservaDraft } from "$lib/reservaDraft";
  import { somaDinheiro } from "$lib/fundoCaixa";

  // ─── Tipos ───────────────────────────────────────────────────────────────

  type Expansao =
    | null
    | { tipo: "pagamento"; id: string }
    | { tipo: "edicao"; id: string }
    | { tipo: "walkin" };

  // ─── Estado realtime ──────────────────────────────────────────────────────

  let reservasRaw = $state<RawReserva[]>([]);
  let evento = $state<Evento | null>(null);
  let carregando = $state(true);
  let erroListener = $state(false);
  let unsubscribe: (() => void) | null = null;
  let unsubscribeEv: (() => void) | null = null;
  let unsubscribeProdutos: (() => void) | null = null;

  // ─── Estado de interação ─────────────────────────────────────────────────

  // Modos mutuamente exclusivos: busca ↔ filtro (CXA-006)
  let busca = $state("");
  let statusFiltro = $state<StatusFiltro>("todos");
  let ordenacao = $state<Ordenacao | null>(null);

  // Máquina de expansão unificada (edição, pagamento, walk-in — uma por vez)
  let expansao = $state<Expansao>(null);
  let expansaoEl = $state<HTMLTableRowElement | undefined>(undefined);
  let destacarExpansao = $state(false);

  // IDs com ação em progresso (check-in/undo/pagamento)
  let emAndamento = $state<Set<string>>(new Set());

  // ─── Walk-in (última linha vazia permanente) ──────────────────────────────

  let produtos = $state<Produto[]>([]);
  let salvandoWalkIn = $state(false);
  // Walk-in nasce sem pratos (bug G2-5): operador adiciona explicitamente.
  // O default de tipo "simples" (bug G2-6) vive no ReservaItemsEditor.addItem.
  const SEED_WALKIN_VAZIO: ReservaDraft = {
    name: "",
    contact: "",
    items: [],
    productItems: [],
    extraCharge: 0,
  };
  let wiNome = $state("");
  let wiContato = $state("");
  let wiItems = $state<ReservaItemPayload[]>([]);
  let wiProductItems = $state<ProductItemPayload[]>([]);
  let wiExtra = $state(0);

  // Preview de "A pagar" do walk-in em rascunho. ProductItems do payload não têm
  // price — enriquecer com o preço do produto carregado para o cálculo (RSV-009).
  let wiAPagar = $derived.by(() => {
    if (!evento) return 0;
    const enriched = wiProductItems.map((pi) => {
      const prod = produtos.find((p) => p.id === pi.produtoId);
      return {
        produtoId: pi.produtoId,
        name: prod?.name ?? "",
        price: prod?.price ?? 0,
        quantity: pi.quantity,
      };
    });
    return computeAPagarReserva(
      {
        items: wiItems,
        productItems: enriched,
        extraCharge: wiExtra,
        payments: [],
      },
      evento,
    );
  });

  // ─── Rascunho de edição inline ────────────────────────────────────────────

  let edNome = $state("");
  let edContato = $state("");
  let edItems = $state<ReservaItemPayload[]>([]);
  let edProductItems = $state<ProductItemPayload[]>([]);
  let edExtra = $state(0);
  let edForce = $state(false);
  let edSeed = $state<ReservaDraft | null>(null);
  let salvandoEdicao = $state(false);
  let pagamentoSujo = $state(false);

  let edAPagar = $derived.by(() => {
    if (!evento || expansao?.tipo !== "edicao") return 0;
    const id = (expansao as { tipo: "edicao"; id: string }).id;
    const enriched = edProductItems.map((pi) => {
      const prod = produtos.find((p) => p.id === pi.produtoId);
      return {
        produtoId: pi.produtoId,
        name: prod?.name ?? "",
        price: prod?.price ?? 0,
        quantity: pi.quantity,
      };
    });
    const reservaAberta = reservasRaw.find((r) => r.id === id);
    return computeAPagarReserva(
      {
        items: edItems,
        productItems: enriched,
        extraCharge: edExtra,
        payments: reservaAberta?.payments ?? [],
      },
      evento,
    );
  });

  // ─── Derivações reativas ─────────────────────────────────────────────────

  // Σ pagamentos em dinheiro de todas as reservas do evento (R4 — fonte da Diferença).
  // Deriva de reservasRaw (reativo) para atualizar a Diferença ao vivo conforme pagamentos mudam.
  let somaDinheiroCents = $derived(somaDinheiro(reservasRaw));

  // Linhas = RawReserva + aPagar derivado (computeAPagarReserva)
  let linhas = $derived<Linha[]>(
    evento
      ? reservasRaw.map((r) => ({
          ...r,
          aPagar: computeAPagarReserva(r, evento!),
        }))
      : [],
  );

  // Visíveis = linhas filtradas (busca OU status) + ordenadas.
  let visiveis: Linha[] = $derived.by(() => {
    let rows = linhas;
    if (busca.trim()) {
      rows = filterBySearch(rows, busca);
    } else {
      rows = filterByStatus(rows, statusFiltro);
    }
    return sortRows(rows, ordenacao);
  });

  // ─── Montagem e lifecycle ────────────────────────────────────────────────

  onMount(async () => {
    try {
      const eventos = await api.listEventos();
      const today = todayTorontoISO();
      const proximo =
        eventos
          .filter((e) => e.date >= today)
          .sort((a, b) => a.date.localeCompare(b.date))[0] ?? null;

      if (!proximo) {
        carregando = false;
        return;
      }

      evento = proximo;
      iniciarListeners(proximo.id);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      carregando = false;
    }
  });

  onDestroy(() => {
    unsubscribe?.();
    unsubscribeEv?.();
    unsubscribeProdutos?.();
  });

  function iniciarListeners(eventoId: string): void {
    unsubscribe?.(); // cancela listener anterior, se houver
    unsubscribeEv?.();
    unsubscribeProdutos?.();
    erroListener = false;

    unsubscribe = subscribeReservas(
      eventoId,
      (dados) => {
        reservasRaw = dados;
        carregando = false;
        erroListener = false;
      },
      (err) => {
        // Listener terminou em erro (ex.: permission-denied). Não forçar signOut
        // (≠ userDoc.ts) — userDoc.ts é a autoridade de validade de sessão.
        // Mostra snackbar + estado de escape manual (frontend-svelte.md §6, R1).
        console.error("reservas onSnapshot falhou:", err);
        snackbarStore.show({
          text: 'Erro ao receber reservas em tempo real. Use "Recarregar" para tentar novamente.',
          severity: "error",
        });
        erroListener = true;
        carregando = false;
      },
    );

    unsubscribeEv = subscribeEvento(
      eventoId,
      (dados) => {
        evento = dados;
        erroListener = false;
      },
      (err) => {
        console.error("evento onSnapshot falhou:", err);
        snackbarStore.show({
          text: 'Erro ao receber dados do evento em tempo real. Use "Recarregar" para tentar novamente.',
          severity: "error",
        });
        erroListener = true;
      },
    );

    // Produtos são opcionais para walk-in — onError preserva tolerância atual:
    // logar + manter produtos=[], sem banner global nem signOut (W2/R1).
    unsubscribeProdutos = subscribeProdutos(
      eventoId,
      (dados) => {
        produtos = dados;
      },
      (err) => {
        console.error("produtos onSnapshot falhou:", err);
        produtos = [];
      },
    );
  }

  async function recarregar(): Promise<void> {
    if (!evento) return;
    carregando = true;
    try {
      await refreshToken(); // renova token (frontend-svelte.md §6)
      iniciarListeners(evento.id);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      carregando = false;
    }
  }

  // ─── Máquina de expansão ─────────────────────────────────────────────────

  function expansaoAbertaSuja(): boolean {
    if (!expansao) return false;
    if (expansao.tipo === "edicao") {
      if (!edSeed) return false;
      return reservaDraftDirty(
        {
          name: edNome,
          contact: edContato,
          items: edItems,
          productItems: edProductItems,
          extraCharge: edExtra,
        },
        edSeed,
      );
    }
    if (expansao.tipo === "walkin") {
      return reservaDraftDirty(
        {
          name: wiNome,
          contact: wiContato,
          items: wiItems,
          productItems: wiProductItems,
          extraCharge: wiExtra,
        },
        SEED_WALKIN_VAZIO,
      );
    }
    return pagamentoSujo;
  }

  function isSameExpansao(atual: Expansao, alvo: Expansao): boolean {
    if (!atual || !alvo) return false;
    if (atual.tipo !== alvo.tipo) return false;
    if (atual.tipo === "walkin") return true;
    return "id" in atual && "id" in alvo && atual.id === alvo.id;
  }

  function fecharExpansao(): void {
    expansao = null;
    edNome = "";
    edContato = "";
    edItems = [];
    edProductItems = [];
    edExtra = 0;
    edForce = false;
    edSeed = null;
  }

  function abrirEdicao(id: string): void {
    const r = reservasRaw.find((x) => x.id === id);
    if (!r) return;
    edNome = r.name;
    edContato = r.contact;
    edItems = r.items.map((i) => ({
      type: i.type,
      categoria: i.categoria,
      quantidade: i.quantidade,
      notes: i.notes,
    }));
    edProductItems = r.productItems.map((pi) => ({
      produtoId: pi.produtoId,
      quantity: pi.quantity,
    }));
    edExtra = r.extraCharge;
    edForce = false;
    edSeed = {
      name: r.name,
      contact: r.contact,
      items: edItems.map((i) => ({ ...i })),
      productItems: edProductItems.map((pi) => ({ ...pi })),
      extraCharge: r.extraCharge,
    };
    expansao = { tipo: "edicao", id };
  }

  function tentarAbrir(alvo: Expansao): void {
    if (!expansao) {
      // Case 1: nada aberto → abre
      if (alvo?.tipo === "edicao") {
        abrirEdicao(alvo.id);
      } else {
        expansao = alvo;
      }
      return;
    }

    // Case 2: mesma expansão → fecha (toggle; descarta rascunho se houver)
    if (isSameExpansao(expansao, alvo)) {
      fecharExpansao();
      return;
    }

    // Case 3: expansão diferente aberta
    if (expansaoAbertaSuja()) {
      // Suja → recusar; scroll + destaque
      snackbarStore.show({
        text: "Salve ou descarte a edição aberta antes de abrir outra.",
        severity: "warning",
      });
      expansaoEl?.scrollIntoView({ behavior: "smooth", block: "center" });
      destacarExpansao = true;
      setTimeout(() => (destacarExpansao = false), 1500);
      return;
    }

    // Pristina → fecha a atual e abre nova
    fecharExpansao();
    if (alvo?.tipo === "edicao") {
      abrirEdicao(alvo.id);
    } else {
      expansao = alvo;
    }
  }

  // ─── Handlers de interação ────────────────────────────────────────────────

  function onBuscaInput(e: Event): void {
    busca = (e.target as HTMLInputElement).value;
    // Busca ativa → limpa filtro de status (CXA-006)
    if (busca.trim()) statusFiltro = "todos";
  }

  function onFiltroStatus(novo: StatusFiltro): void {
    statusFiltro = novo;
    // Filtro ativo → limpa busca (CXA-006)
    if (novo !== "todos") busca = "";
  }

  function toggleOrdenacao(col: Coluna): void {
    // Ordenação preserva busca/filtro (CXA-006 — ortogonal)
    if (ordenacao?.coluna === col) {
      ordenacao = {
        coluna: col,
        dir: ordenacao.dir === "asc" ? "desc" : "asc",
      };
    } else {
      ordenacao = { coluna: col, dir: "asc" };
    }
  }

  function sortIcon(col: Coluna): string {
    if (ordenacao?.coluna !== col) return "unfold_more";
    return ordenacao.dir === "asc" ? "arrow_upward" : "arrow_downward";
  }

  async function onCheckIn(r: Linha): Promise<void> {
    if (!evento || emAndamento.has(r.id)) return;
    emAndamento = new Set([...emAndamento, r.id]);
    try {
      // Não aplicar patch manual — o snapshot reflete a mudança (Architect §Realtime)
      if (r.checkedInAt) {
        await api.undoCheckIn(evento.id, r.id);
        snackbarStore.show({ text: "Check-in desfeito.", severity: "info" });
      } else {
        await api.checkIn(evento.id, r.id);
        snackbarStore.show({ text: "Check-in registrado.", severity: "info" });
      }
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      emAndamento = new Set([...emAndamento].filter((id) => id !== r.id));
    }
  }

  async function onRegisterPayment(
    r: Linha,
    payload: RegisterPaymentPayload,
  ): Promise<void> {
    if (!evento || emAndamento.has(r.id)) return;
    emAndamento = new Set([...emAndamento, r.id]);
    try {
      // Não aplicar patch manual — o snapshot reflete a mudança (Architect §Realtime)
      await api.registerPayment(evento.id, r.id, payload);
      expansao = null;
      snackbarStore.show({ text: "Pagamento registrado.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      emAndamento = new Set([...emAndamento].filter((id) => id !== r.id));
    }
  }

  async function onRevokePayment(
    r: Linha,
    index: number,
    expected: RevokePaymentPayload["expected"],
  ): Promise<void> {
    if (!evento || emAndamento.has(r.id)) return;
    emAndamento = new Set([...emAndamento, r.id]);
    try {
      // Não aplicar patch manual — onSnapshot reflete a mudança (realtime)
      await api.revokePayment(evento.id, r.id, index, {
        expected,
        expectedCount: r.payments.length,
      });
      snackbarStore.show({ text: "Pagamento revogado.", severity: "info" });
    } catch (e: unknown) {
      // Exibir err.message — distingue 409 de concorrência de 409 de janela de edição
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      emAndamento = new Set([...emAndamento].filter((id) => id !== r.id));
    }
  }

  async function onEditPayment(
    r: Linha,
    index: number,
    expected: EditPaymentPayload["expected"],
    novo: { method: "dinheiro" | "square" | "etransfer"; amount: number },
  ): Promise<void> {
    if (!evento || emAndamento.has(r.id)) return;
    emAndamento = new Set([...emAndamento, r.id]);
    try {
      // Não aplicar patch manual — onSnapshot reflete a mudança (realtime)
      await api.editPayment(evento.id, r.id, index, {
        expected,
        expectedCount: r.payments.length,
        method: novo.method,
        amount: novo.amount,
      });
      snackbarStore.show({ text: "Pagamento atualizado.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      emAndamento = new Set([...emAndamento].filter((id) => id !== r.id));
    }
  }

  async function salvarEdicao(): Promise<void> {
    if (!evento || !expansao || expansao.tipo !== "edicao" || salvandoEdicao)
      return;
    if (!edNome.trim()) {
      snackbarStore.show({ text: "Nome é obrigatório.", severity: "error" });
      return;
    }
    const id = expansao.id;
    salvandoEdicao = true;
    try {
      await api.updateReserva(evento.id, id, {
        name: edNome.trim(),
        contact: edContato,
        items: edItems,
        productItems: edProductItems,
        extraCharge: edExtra,
        force: edForce,
      });
      snackbarStore.show({ text: "Reserva atualizada.", severity: "info" });
      fecharExpansao();
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      salvandoEdicao = false;
    }
  }

  // ─── Walk-in: adicionar novo pedido ──────────────────────────────────────

  function onContatoWalkInBlur(): void {
    wiContato = guessE164(wiContato);
  }

  function onContatoEdBlur(): void {
    edContato = guessE164(edContato);
  }

  function resetWalkIn(): void {
    wiNome = "";
    wiContato = "";
    wiItems = [];
    wiProductItems = [];
    wiExtra = 0;
    expansao = null;
  }

  async function adicionarWalkIn(): Promise<void> {
    if (!evento || salvandoWalkIn) return;
    if (!wiNome.trim()) {
      snackbarStore.show({
        text: "Informe o nome do pedido.",
        severity: "error",
      });
      return;
    }
    if (wiItems.length === 0 && wiProductItems.length === 0) {
      snackbarStore.show({
        text: "Adicione ao menos um prato ou produto.",
        severity: "error",
      });
      return;
    }
    salvandoWalkIn = true;
    try {
      // walkIn: true → backend cria a reserva já presente (checkedInAt = agora).
      // Não aplicar patch manual — o snapshot insere a nova linha ao vivo.
      await api.createReserva(evento.id, {
        name: wiNome.trim(),
        contact: wiContato,
        items: wiItems,
        productItems: wiProductItems,
        extraCharge: wiExtra,
        force: false,
        walkIn: true,
      });
      snackbarStore.show({
        text: "Pedido walk-in adicionado.",
        severity: "info",
      });
      resetWalkIn();
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      salvandoWalkIn = false;
    }
  }

  // ─── Constantes de UI ────────────────────────────────────────────────────

  const FILTROS_STATUS = [
    { valor: "todos" as StatusFiltro, label: "Todos" },
    { valor: "nao-pagos" as StatusFiltro, label: "Não pagos" },
    { valor: "nao-chegaram" as StatusFiltro, label: "Não chegaram" },
  ];

  // ─── Formatação ───────────────────────────────────────────────────────────

  function formatResumoItens(r: Linha): string {
    return r.items
      .map((i) => `${i.quantidade}× ${i.type} (${i.categoria})`)
      .join(", ");
  }

  function formatMetodos(r: Linha): string[] {
    return paymentMethods(r);
  }
</script>

<section class="page">
  <PageHeader title="Caixa" backHref="/almoco" backLabel="Almoço Fraterno">
    {#if evento}
      <span class="evento-badge">{evento.date}</span>
      {#if evento.tradicionalWalkinRemaining !== null}
        <span
          class="pool-chip"
          class:pool-chip--over={evento.tradicionalWalkinRemaining < 0}
          class:pool-chip--fechado={evento.tradicionalWalkinRemaining === 0}
          title="Walk-in Tradicional"
          >T: {evento.tradicionalWalkinRemaining}</span
        >
        <span
          class="pool-chip"
          class:pool-chip--over={evento.simplesWalkinRemaining! < 0}
          class:pool-chip--fechado={evento.simplesWalkinRemaining === 0}
          title="Walk-in Simples">S: {evento.simplesWalkinRemaining}</span
        >
        <span
          class="pool-chip"
          class:pool-chip--over={evento.veganWalkinRemaining! < 0}
          class:pool-chip--fechado={evento.veganWalkinRemaining === 0}
          title="Walk-in Vegana">V: {evento.veganWalkinRemaining}</span
        >
      {/if}
    {/if}
    <!-- Abre a folha de preparo de takeout do próximo evento em nova aba
         (página standalone print-focused; âncora não-bloqueada por popup). -->
    <a
      class="folha-link"
      href="/almoco/folha-takeout"
      target="_blank"
      rel="noopener"
    >
      <span class="material-symbols-outlined" aria-hidden="true">print</span>
      Folha de takeout
    </a>
  </PageHeader>

  <!-- Erro do listener — escape manual (frontend-svelte.md §6) -->
  {#if erroListener}
    <div class="banner banner-erro" role="alert">
      <span class="material-symbols-outlined" aria-hidden="true">error</span>
      <span>Atualizações em tempo real interrompidas.</span>
      <Button variant="tonal" onclick={recarregar}>Recarregar</Button>
    </div>
  {/if}

  {#if carregando}
    <LoadingFeedback variant="spinner" label="Carregando dados da caixa…" />
  {:else if !evento}
    <EmptyState
      icon="point_of_sale"
      title="Sem evento próximo"
      description="Nenhum evento agendado para hoje ou nos próximos dias."
    />
  {:else}
    <!-- Controles: busca + filtros de status -->
    <div class="controles">
      <div class="busca-wrapper">
        <span class="material-symbols-outlined busca-icon" aria-hidden="true"
          >search</span
        >
        <input
          class="busca-input"
          type="search"
          placeholder="Buscar por nome ou contato…"
          value={busca}
          oninput={onBuscaInput}
          aria-label="Buscar reserva"
        />
      </div>
      <div class="filtros" role="group" aria-label="Filtrar por status">
        {#each FILTROS_STATUS as f (f.valor)}
          <button
            type="button"
            class="filtro-btn"
            class:filtro-btn--ativo={statusFiltro === f.valor && !busca.trim()}
            onclick={() => onFiltroStatus(f.valor as StatusFiltro)}
          >
            {f.label}
          </button>
        {/each}
      </div>
    </div>

    <!-- Tabela — sempre renderizada (a última linha walk-in é permanente) -->
    <div class="tabela-wrapper">
      <table class="tabela" aria-label="Reservas do evento">
        <thead>
          <tr>
            <th class="th th-nome">
              <button
                type="button"
                class="sort-btn"
                onclick={() => toggleOrdenacao("nome")}
                aria-label="Ordenar por nome"
              >
                Nome
                <span
                  class="material-symbols-outlined sort-icon"
                  aria-hidden="true">{sortIcon("nome")}</span
                >
              </button>
            </th>
            <th class="th th-chegou">
              <button
                type="button"
                class="sort-btn"
                onclick={() => toggleOrdenacao("chegou")}
                aria-label="Ordenar por chegada"
              >
                Chegou?
                <span
                  class="material-symbols-outlined sort-icon"
                  aria-hidden="true">{sortIcon("chegou")}</span
                >
              </button>
            </th>
            <th class="th th-itens">Itens</th>
            <th class="th th-apagar">
              <button
                type="button"
                class="sort-btn"
                onclick={() => toggleOrdenacao("aPagar")}
                aria-label="Ordenar por valor a pagar"
              >
                A pagar
                <span
                  class="material-symbols-outlined sort-icon"
                  aria-hidden="true">{sortIcon("aPagar")}</span
                >
              </button>
            </th>
            <th class="th th-metodos">Métodos</th>
            <th class="th th-acoes" aria-label="Ações"></th>
          </tr>
        </thead>
        <tbody>
          {#each visiveis as r (r.id)}
            {@const estado = classificarAPagar(r.aPagar)}
            {@const dineIn = hasDineIn(r)}
            {@const metodos = formatMetodos(r)}
            {@const expandidoEdicao =
              expansao?.tipo === "edicao" && expansao.id === r.id}
            {@const expandidoPagamento =
              expansao?.tipo === "pagamento" && expansao.id === r.id}
            <tr
              class="tr"
              class:tr--expandido={expandidoEdicao || expandidoPagamento}
            >
              <!-- Nome -->
              <td class="td td-nome">
                <span class="nome-text">{r.name}</span>
                {#if r.contact}
                  {@const wa = waMeUrl(r.contact)}
                  {#if wa}
                    <a
                      class="contato-text contato-link"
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
                {/if}
              </td>

              <!-- Chegou? — checkbox para dine-in, traço para só-takeout (RSV-016) -->
              <td class="td td-chegou">
                {#if dineIn}
                  <button
                    type="button"
                    class="checkin-btn"
                    class:checkin-btn--chegou={!!r.checkedInAt}
                    disabled={emAndamento.has(r.id)}
                    onclick={() => onCheckIn(r)}
                    aria-label={r.checkedInAt
                      ? "Desfazer check-in"
                      : "Registrar check-in"}
                    aria-pressed={!!r.checkedInAt}
                  >
                    {#if r.checkedInAt}
                      <span class="material-symbols-outlined" aria-hidden="true"
                        >check_circle</span
                      >
                    {:else}
                      <span class="material-symbols-outlined" aria-hidden="true"
                        >radio_button_unchecked</span
                      >
                    {/if}
                  </button>
                {:else}
                  <span class="takeout-dash" title="Só takeout">—</span>
                {/if}
              </td>

              <!-- Resumo de itens -->
              <td class="td td-itens">
                <span class="itens-text">{formatResumoItens(r)}</span>
              </td>

              <!-- A pagar -->
              <td class="td td-apagar">
                {#if estado === "doação"}
                  <span class="apagar-valor apagar-valor--doação"
                    >Doação: {formatCAD(-r.aPagar)}</span
                  >
                {:else}
                  {@const totalPago = r.payments.reduce(
                    (s, p) => s + p.amount,
                    0,
                  )}
                  {@const pago = estado !== "devendo"}
                  {@const parcial = estado === "devendo" && totalPago > 0}
                  <PaymentBadge
                    {pago}
                    {parcial}
                    saldo={r.aPagar}
                    total={totalPago + r.aPagar}
                  />
                {/if}
              </td>

              <!-- Indicadores de método -->
              <td class="td td-metodos">
                <div class="metodos-chips">
                  {#each metodos as m (m)}
                    <span class="chip">{m}</span>
                  {/each}
                </div>
              </td>

              <!-- Ações: editar + pagamento (botões-ícone) -->
              <td class="td td-acoes">
                <div class="acoes-grupo">
                  <button
                    type="button"
                    class="btn-icone"
                    aria-label={expandidoEdicao
                      ? "Fechar edição"
                      : "Editar reserva"}
                    disabled={emAndamento.has(r.id)}
                    onclick={() => tentarAbrir({ tipo: "edicao", id: r.id })}
                  >
                    <span class="material-symbols-outlined" aria-hidden="true"
                      >{expandidoEdicao ? "close" : "edit"}</span
                    >
                  </button>
                  <button
                    type="button"
                    class="btn-icone"
                    aria-label={expandidoPagamento
                      ? "Fechar pagamento"
                      : "Registrar pagamento"}
                    disabled={emAndamento.has(r.id)}
                    onclick={() => tentarAbrir({ tipo: "pagamento", id: r.id })}
                  >
                    <span class="material-symbols-outlined" aria-hidden="true"
                      >{expandidoPagamento ? "close" : "point_of_sale"}</span
                    >
                  </button>
                  <button
                    type="button"
                    class="btn-icone"
                    aria-label="Dividir reserva"
                    disabled={emAndamento.has(r.id)}
                    onclick={() =>
                      goto(
                        `/almoco/eventos/${evento!.id}/reservas/${r.id}/dividir?de=caixa`,
                      )}
                  >
                    <span class="material-symbols-outlined" aria-hidden="true"
                      >call_split</span
                    >
                  </button>
                </div>
              </td>
            </tr>

            <!-- Linha-editor inline (edição) — montar/desmontar via {#if} para re-semear o ReservaItemsEditor (R2-B2) -->
            {#if expandidoEdicao}
              <tr
                class="tr-edicao"
                bind:this={expansaoEl}
                class:expansao--destacar={destacarExpansao}
              >
                <td colspan="6" class="td-edicao">
                  <div class="edicao-campos">
                    <label class="edicao-label">
                      Nome
                      <input
                        class="edicao-input"
                        type="text"
                        bind:value={edNome}
                      />
                    </label>
                    <label class="edicao-label">
                      Contato (opcional)
                      <input
                        class="edicao-input"
                        type="text"
                        placeholder="+14165551234"
                        bind:value={edContato}
                        onblur={onContatoEdBlur}
                      />
                    </label>
                  </div>
                  <ReservaItemsEditor
                    bind:items={edItems}
                    bind:productItems={edProductItems}
                    bind:extraCharge={edExtra}
                    {produtos}
                  />
                  <div class="edicao-footer">
                    <span class="edicao-apagar">
                      A pagar: <strong>{formatCAD(edAPagar)}</strong>
                    </span>
                    <label class="edicao-force">
                      <input type="checkbox" bind:checked={edForce} />
                      Forçar (capacidade/disponibilidade esgotada)
                    </label>
                    <div class="edicao-botoes">
                      <Button
                        variant="text"
                        onclick={fecharExpansao}
                        disabled={salvandoEdicao}
                      >
                        Descartar
                      </Button>
                      <Button
                        variant="tonal"
                        onclick={salvarEdicao}
                        disabled={salvandoEdicao}
                      >
                        {salvandoEdicao ? "Salvando…" : "Salvar"}
                      </Button>
                    </div>
                  </div>
                </td>
              </tr>
            {/if}

            <!-- Linha expandida com PaymentList + PaymentForm -->
            {#if expandidoPagamento}
              <tr
                class="tr-pagamento"
                bind:this={expansaoEl}
                class:expansao--destacar={destacarExpansao}
              >
                <td colspan="6" class="td-pagamento">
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
                    bind:dirty={pagamentoSujo}
                    onsubmit={(payload) => onRegisterPayment(r, payload)}
                  />
                </td>
              </tr>
            {/if}
          {/each}

          <!-- Estado vazio (sem reservas ou sem correspondência ao filtro) -->
          {#if visiveis.length === 0}
            <tr class="tr-vazio">
              <td colspan="6" class="td-vazio">
                {linhas.length === 0
                  ? "Nenhuma reserva ainda. Use a linha abaixo para adicionar um pedido walk-in."
                  : "Nenhuma reserva corresponde ao filtro."}
              </td>
            </tr>
          {/if}

          <!-- Última linha permanente: adicionar pedido walk-in (nasce presente) -->
          <tr class="tr tr-walkin">
            <!-- Nome -->
            <td class="td td-nome">
              <input
                class="walkin-input"
                type="text"
                placeholder="+ Novo pedido (nome)"
                bind:value={wiNome}
                aria-label="Nome do pedido walk-in"
                onkeydown={(e) => {
                  if (e.key === "Enter") adicionarWalkIn();
                }}
              />
            </td>
            <!-- Chegou? — walk-in nasce presente -->
            <td class="td td-chegou">
              <span class="walkin-presente" title="Walk-in entra já presente"
                >✓</span
              >
            </td>
            <!-- Resumo de itens (rascunho) + toggle do editor -->
            <td class="td td-itens">
              <button
                type="button"
                class="walkin-itens-btn"
                onclick={() => tentarAbrir({ tipo: "walkin" })}
                aria-expanded={expansao?.tipo === "walkin"}
              >
                {wiItems
                  .map((i) => `${i.quantidade}× ${i.type} (${i.categoria})`)
                  .join(", ") || "Sem itens"}
                <span
                  class="material-symbols-outlined sort-icon"
                  aria-hidden="true"
                  >{expansao?.tipo === "walkin"
                    ? "expand_less"
                    : "expand_more"}</span
                >
              </button>
            </td>
            <!-- A pagar (preview do rascunho) -->
            <td class="td td-apagar">
              <span class="apagar-valor">{formatCAD(wiAPagar)}</span>
            </td>
            <!-- Métodos — n/a no walk-in -->
            <td class="td td-metodos">
              <span class="takeout-dash">—</span>
            </td>
            <!-- Ações -->
            <td class="td td-acoes">
              <div class="acoes-grupo">
                <Button
                  variant="tonal"
                  disabled={!wiNome.trim() ||
                    salvandoWalkIn ||
                    (wiItems.length === 0 && wiProductItems.length === 0)}
                  onclick={adicionarWalkIn}
                >
                  {salvandoWalkIn ? "..." : "Adicionar"}
                </Button>
              </div>
            </td>
          </tr>

          <!-- Editor de itens do walk-in (expandido) — montar/desmontar via {#if} (R2-B2) -->
          {#if expansao?.tipo === "walkin"}
            <tr
              class="tr-pagamento"
              bind:this={expansaoEl}
              class:expansao--destacar={destacarExpansao}
            >
              <td colspan="6" class="td-pagamento">
                <label class="walkin-field">
                  Contato (opcional)
                  <input
                    class="walkin-input"
                    type="text"
                    placeholder="+14165551234"
                    bind:value={wiContato}
                    onblur={onContatoWalkInBlur}
                  />
                </label>
                <ReservaItemsEditor
                  bind:items={wiItems}
                  bind:productItems={wiProductItems}
                  bind:extraCharge={wiExtra}
                  {produtos}
                />
              </td>
            </tr>
          {/if}
        </tbody>
      </table>
    </div>

    <!-- Painel de Fundo de Caixa — BR-CXA-012..017 -->
    <div class="fundo-caixa-wrapper">
      <FundoCaixaPanel eventoId={evento.id} {evento} {somaDinheiroCents} />
    </div>
  {/if}
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  /* ─── Cabeçalho ─────────────────────────────────────────────────────────── */
  .evento-badge {
    padding: 0.2rem 0.6rem;
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
    border-radius: 1rem;
    font: var(--m3-body-small);
  }
  .folha-link {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    margin-left: auto;
    padding: 0.4rem 1rem;
    border: 1px solid var(--m3c-outline);
    border-radius: var(--m3-shape-full);
    color: var(--m3c-primary);
    font: var(--m3-label-large);
    text-decoration: none;
  }
  .folha-link .material-symbols-outlined {
    font-size: 18px;
  }
  .pool-chip {
    padding: 0.2rem 0.55rem;
    background: var(--m3c-primary-container);
    color: var(--m3c-on-primary-container);
    border-radius: 1rem;
    font: var(--m3-label-small);
    font-weight: 600;
    white-space: nowrap;
  }
  /* Overbooking: pool < 0 — aviso informativo (BR-ALM-EVT-019). Estrutura .pool-chip
     é diferente de .pool-card da cozinha, logo CSS escopado não reutilizável. */
  .pool-chip--over {
    background: var(--m3c-error-container);
    color: var(--m3c-on-error-container);
  }
  /* Fechado: pool === 0 (sem vagas, mas não negativo) */
  .pool-chip--fechado {
    background: var(--m3c-surface-variant);
    color: var(--m3c-on-surface-variant);
    opacity: 0.7;
  }

  /* ─── Banner de erro ────────────────────────────────────────────────────── */
  .banner {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.75rem 1rem;
    border-radius: 0.5rem;
    font: var(--m3-body-medium);
    flex-wrap: wrap;
  }
  .banner-erro {
    background: var(--m3c-error-container);
    color: var(--m3c-on-error-container);
  }
  .banner .material-symbols-outlined {
    font-size: 20px;
    flex-shrink: 0;
  }

  /* ─── Controles ─────────────────────────────────────────────────────────── */
  .controles {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    flex-wrap: wrap;
  }
  .busca-wrapper {
    position: relative;
    display: flex;
    align-items: center;
  }
  .busca-icon {
    position: absolute;
    left: 0.5rem;
    font-size: 18px;
    color: var(--m3c-on-surface-variant);
    pointer-events: none;
  }
  .busca-input {
    padding: 0.4rem 0.75rem 0.4rem 2rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 2rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-medium);
    width: 18rem;
  }
  .busca-input:focus {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 1px;
  }
  .filtros {
    display: flex;
    gap: 0.25rem;
  }
  .filtro-btn {
    padding: 0.35rem 0.85rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 2rem;
    background: transparent;
    color: var(--m3c-on-surface-variant);
    font: var(--m3-body-small);
    cursor: pointer;
    transition: background 0.1s;
  }
  .filtro-btn:hover {
    background: var(--m3c-surface-variant);
  }
  .filtro-btn--ativo {
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
    border-color: var(--m3c-secondary-container);
    font-weight: 600;
  }

  /* ─── Tabela ─────────────────────────────────────────────────────────────── */
  .tabela-wrapper {
    overflow-x: auto;
  }
  .tabela {
    width: 100%;
    border-collapse: collapse;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .th {
    padding: 0.5rem 0.75rem;
    text-align: left;
    font: var(--m3-label-medium);
    color: var(--m3c-on-surface-variant);
    font-weight: 600;
    border-bottom: 2px solid var(--m3c-outline-variant);
    white-space: nowrap;
  }
  .th-chegou,
  .th-metodos,
  .th-acoes {
    text-align: center;
  }
  .sort-btn {
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    background: none;
    border: none;
    padding: 0;
    cursor: pointer;
    font: inherit;
    color: inherit;
    font-weight: 600;
  }
  .sort-icon {
    font-size: 16px;
    vertical-align: middle;
  }
  .tr {
    border-bottom: 1px solid var(--m3c-outline-variant);
  }
  .tr:hover {
    background: var(--m3c-surface-variant);
  }
  .tr--expandido {
    background: var(--m3c-surface-variant);
  }
  .td {
    padding: 0.6rem 0.75rem;
    vertical-align: middle;
  }

  /* Colunas específicas */
  .td-nome {
    min-width: 10rem;
  }
  .nome-text {
    display: block;
    font-weight: 500;
  }
  .contato-text {
    display: block;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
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

  .td-chegou {
    text-align: center;
    width: 6rem;
  }
  .checkin-btn {
    background: none;
    border: none;
    cursor: pointer;
    padding: 0.2rem;
    color: var(--m3c-on-surface-variant);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border-radius: 50%;
  }
  .checkin-btn:disabled {
    opacity: 0.4;
    cursor: not-allowed;
  }
  .checkin-btn--chegou {
    color: var(--m3c-primary);
  }
  .checkin-btn .material-symbols-outlined {
    font-size: 22px;
  }
  .takeout-dash {
    color: var(--m3c-on-surface-variant);
    font-size: 1.1rem;
  }

  .td-itens {
    min-width: 12rem;
  }
  .itens-text {
    color: var(--m3c-on-surface-variant);
  }

  .td-apagar {
    white-space: nowrap;
    min-width: 7rem;
  }
  .apagar-valor {
    font-weight: 500;
  }
  .apagar-valor--doação {
    color: var(--m3c-tertiary, var(--m3c-primary));
  }

  .td-metodos {
    min-width: 7rem;
  }
  .metodos-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
    justify-content: center;
  }
  .chip {
    padding: 0.15rem 0.5rem;
    border-radius: 1rem;
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
    font: var(--m3-label-small);
    white-space: nowrap;
  }

  .td-acoes {
    width: 6rem;
    text-align: center;
  }
  .acoes-grupo {
    display: flex;
    justify-content: center;
    gap: 0.25rem;
  }
  .btn-icone {
    background: none;
    border: none;
    padding: 0.25rem;
    cursor: pointer;
    color: var(--m3c-on-surface-variant);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border-radius: 50%;
    transition: background 0.1s;
  }
  .btn-icone:hover {
    background: var(--m3c-surface-variant);
  }
  .btn-icone:disabled {
    opacity: 0.4;
    cursor: not-allowed;
  }
  .btn-icone .material-symbols-outlined {
    font-size: 22px;
  }

  /* Linha de pagamento expandida */
  .tr-pagamento {
    background: var(--m3c-surface-variant);
  }
  .td-pagamento {
    padding: 0.75rem 1rem;
    border-bottom: 1px solid var(--m3c-outline-variant);
  }

  /* Linha de edição inline */
  .tr-edicao {
    background: var(--m3c-surface-container-low, var(--m3c-surface));
  }
  .td-edicao {
    padding: 0.75rem 1rem;
    border-bottom: 1px solid var(--m3c-outline-variant);
  }
  .edicao-campos {
    display: flex;
    flex-wrap: wrap;
    gap: 0.75rem;
    margin-bottom: 0.75rem;
  }
  .edicao-label {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
    min-width: 12rem;
    flex: 1;
  }
  .edicao-input {
    padding: 0.4rem 0.6rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.25rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-medium);
    width: 100%;
  }
  .edicao-footer {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.75rem;
    margin-top: 0.75rem;
    padding-top: 0.75rem;
    border-top: 1px solid var(--m3c-outline-variant);
  }
  .edicao-apagar {
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .edicao-force {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
    cursor: pointer;
  }
  .edicao-botoes {
    display: flex;
    gap: 0.5rem;
    margin-left: auto;
  }

  /* Destaque transitório na recusa de abertura suja */
  .expansao--destacar {
    outline: 2px solid var(--m3c-primary);
    outline-offset: -2px;
  }

  /* Estado vazio dentro da tabela */
  .td-vazio {
    padding: 1rem 0.75rem;
    text-align: center;
    color: var(--m3c-on-surface-variant);
    font: var(--m3-body-medium);
  }

  /* Última linha permanente: walk-in */
  .tr-walkin {
    background: var(--m3c-surface-container-low, var(--m3c-surface));
    border-top: 2px solid var(--m3c-outline-variant);
  }
  .walkin-input {
    padding: 0.4rem 0.6rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.25rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-medium);
    width: 100%;
  }
  .walkin-input:focus {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 1px;
  }
  .walkin-presente {
    color: var(--m3c-primary);
    font-weight: 600;
  }
  .walkin-itens-btn {
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    background: none;
    border: none;
    padding: 0;
    cursor: pointer;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
    text-align: left;
  }
  .walkin-field {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
    max-width: 16rem;
    margin-bottom: 0.5rem;
  }
</style>
