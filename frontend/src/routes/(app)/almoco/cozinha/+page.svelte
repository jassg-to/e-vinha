<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { replaceState } from "$app/navigation";
  import { Button } from "m3-svelte";
  import { api } from "$lib/api";
  import type { Evento, Produto } from "$lib/types";
  import { todayTorontoISO, formatCapacity } from "$lib/format";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import WalkinControl from "$lib/components/WalkinControl.svelte";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { refreshToken } from "$lib/stores/auth";
  import { subscribeReservas, type RawReserva } from "$lib/realtime/reservas";
  import { subscribeEvento } from "$lib/realtime/evento";
  import { subscribeProdutos } from "$lib/realtime/produtos";
  import {
    totaisVespera,
    naoChegaramPorTipo,
    naoChegaramPesoPorTipo,
    faltaServirPorTipo,
    MEAL_TYPES,
    type TipoRefeicao,
  } from "$lib/cozinhaPreparo";
  import ProdutosManager from "$lib/components/ProdutosManager.svelte";
  import SeletorEvento from "$lib/components/SeletorEvento.svelte";
  import { criarAssinaturaPorEvento } from "$lib/realtime/assinaturaEvento";
  import {
    MSG_ERRO_EVENTOS,
    MSG_EVENTO_NAO_ENCONTRADO,
    MSG_SEM_EVENTOS,
    opcoesSeletor,
    resolverSelecao,
    textoAvisoNaoPadrao,
  } from "$lib/eventoSelecao";

  // ─── Estado ──────────────────────────────────────────────────────────────

  let reservas = $state<RawReserva[]>([]);
  let evento = $state<Evento | null>(null);
  let produtos = $state<Produto[]>([]);
  let carregando = $state(true);
  let erroListener = $state(false);
  let salvando = $state(false);
  // Gravação de produto em andamento (ProdutosManager, bind:salvando).
  let produtosSalvando = $state(false);
  // Troca de listeners por evento (encerra antes de assinar + guarda de geração).
  const assinatura = criarAssinaturaPorEvento();

  // ─── Seleção de evento (almoco-seletor-evento) ───────────────────────────
  // `eventoId` é a fonte da verdade (lido uma vez de ?evento no mount;
  // replaceState não atualiza page.url). Só aponta para evento resolvido, ou null.
  let eventos = $state<Evento[]>([]);
  let eventoId = $state<string | null>(null);
  let padrao = $state<Evento | null>(null);
  let hoje = $state(todayTorontoISO());
  let estadoSelecao = $state<
    "carregando" | "erro" | "sem-eventos" | "nao-encontrado" | "ok"
  >("carregando");

  let opcoes = $derived(opcoesSeletor(eventos, hoje, eventoId));
  let eventoSelecionado = $derived(
    evento && evento.id === eventoId
      ? evento
      : (eventos.find((e) => e.id === eventoId) ?? null),
  );
  let aviso = $derived(textoAvisoNaoPadrao(eventoSelecionado, padrao));

  // Inputs para "Abrir o dia"
  let abrirTrad = $state(0);
  let abrirSimp = $state(0);
  let abrirVeg = $state(0);

  // ─── Derivações ──────────────────────────────────────────────────────────

  // Gate canônico de modo (BR-ALM-CXA-003): null = véspera, número = dia.
  let modoVespera = $derived(evento?.tradicionalWalkinRemaining === null);

  let totais = $derived(totaisVespera(reservas));
  let naoChegaram = $derived(naoChegaramPorTipo(reservas));
  // "Falta servir" (lancamento-almoco D6): não chegaram (com peso, infantil ½) + vagas. null em
  // véspera; um tipo com vaga null mostra "—". Tempo real pelos mesmos snapshots de reservas
  // e evento (walk-in consome a vaga; check-in tira de "não chegaram"; remover devolve).
  let faltaServir = $derived(
    evento
      ? faltaServirPorTipo(naoChegaramPesoPorTipo(reservas), evento)
      : null,
  );

  // ─── Lifecycle ───────────────────────────────────────────────────────────

  onMount(async () => {
    try {
      eventos = await api.listEventos();
      hoje = todayTorontoISO();
      const idDaUrl =
        new URLSearchParams(window.location.search).get("evento") || null;
      const sel = resolverSelecao(eventos, hoje, idDaUrl);

      if (sel.estado === "sem-eventos") {
        estadoSelecao = "sem-eventos";
        carregando = false;
        return;
      }

      padrao = sel.padrao;
      if (sel.estado === "nao-encontrado") {
        // Id inválido da URL é descartado (eventoId = null, R1-W1).
        estadoSelecao = "nao-encontrado";
        carregando = false;
        return;
      }

      eventoId = sel.evento.id;
      estadoSelecao = "ok";
      ativarEvento(sel.evento.id, { resetInteracao: true });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      estadoSelecao = "erro";
      carregando = false;
    }
  });

  onDestroy(() => {
    assinatura.encerrar();
  });

  // ativarEvento é a única função que liga listeners: mount, troca de evento e
  // Recarregar passam por ela. Ordem estrita (Architect §6).
  function ativarEvento(
    id: string,
    { resetInteracao }: { resetInteracao: boolean },
  ): void {
    // Zera o estado do evento anterior. `evento` recebe a semente da lista
    // para que `evento.id` seja o do evento novo desde o primeiro instante:
    // as escritas (pools, "Abrir o dia") leem evento.id (R1-B4).
    reservas = [];
    produtos = [];
    evento = eventos.find((e) => e.id === id) ?? null;
    erroListener = false;
    carregando = true;
    produtosSalvando = false;

    // S4: os inputs de "Abrir o dia" voltam a zero na troca.
    if (resetInteracao) {
      abrirTrad = 0;
      abrirSimp = 0;
      abrirVeg = 0;
    }

    assinatura.trocar((vivo) => [
      subscribeReservas(
        id,
        (dados) => {
          if (!vivo()) return;
          reservas = dados;
          carregando = false;
          erroListener = false;
        },
        (err) => {
          if (!vivo()) return;
          console.error("reservas onSnapshot falhou:", err);
          snackbarStore.show({
            text: 'Erro ao receber reservas. Use "Recarregar" para tentar novamente.',
            severity: "error",
          });
          erroListener = true;
          carregando = false;
        },
      ),
      subscribeEvento(
        id,
        (dados) => {
          if (!vivo()) return;
          evento = dados;
          carregando = false;
          erroListener = false;
        },
        (err) => {
          if (!vivo()) return;
          console.error("evento onSnapshot falhou:", err);
          snackbarStore.show({
            text: 'Erro ao receber dados do evento. Use "Recarregar" para tentar novamente.',
            severity: "error",
          });
          erroListener = true;
          carregando = false;
        },
      ),
      subscribeProdutos(
        id,
        (dados) => {
          if (!vivo()) return;
          produtos = dados;
        },
        (err) => {
          if (!vivo()) return;
          console.error("produtos onSnapshot falhou:", err);
          snackbarStore.show({
            text: 'Erro ao receber produtos. Use "Recarregar" para tentar novamente.',
            severity: "error",
          });
          erroListener = true;
        },
      ),
    ]);
  }

  async function recarregar(): Promise<void> {
    if (!eventoId) return;
    carregando = true;
    try {
      await refreshToken();
      // R1-B2: `eventoId` é lido DEPOIS do await. O seletor segue habilitado
      // durante o refreshToken; um id capturado antes religaria o evento anterior.
      if (!eventoId) {
        carregando = false;
        return;
      }
      ativarEvento(eventoId, { resetInteracao: false });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      carregando = false;
    }
  }

  // Troca de evento pelo seletor (onescolher). `false` recusa e o <select>
  // reverte. Bloqueada durante gravação (pools ou produtos). Não há guarda de
  // rascunho: os únicos inputs são os de "Abrir o dia", que zeram (S4).
  function escolherEvento(id: string): boolean {
    if (id === eventoId) return true;
    if (salvando || produtosSalvando) return false;
    eventoId = id;
    estadoSelecao = "ok";
    replaceState(`?evento=${encodeURIComponent(id)}`, {});
    ativarEvento(id, { resetInteracao: true });
    return true;
  }

  // ─── Ações ───────────────────────────────────────────────────────────────

  async function abrirDia(): Promise<void> {
    if (!evento || salvando) return;
    salvando = true;
    try {
      await api.updatePools(evento.id, {
        tradicionalWalkinRemaining: abrirTrad,
        simplesWalkinRemaining: abrirSimp,
        veganWalkinRemaining: abrirVeg,
      });
      snackbarStore.show({ text: "Dia aberto.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      salvando = false;
    }
  }

  async function atualizarPool(
    tipo: TipoRefeicao,
    delta: number,
  ): Promise<void> {
    if (!evento || salvando) return;
    const campo = tipoParaCampo(tipo);
    const atual = evento[campo] ?? 0;
    // Snap ao próximo inteiro na direção do clique, com piso em zero (AD-032).
    // O caixa pode deixar a pool fracionária (ex.: 4.5) ou negativa (overbooking);
    // o stepper normaliza de volta a um inteiro limpo num clique.
    // "+ clique" → Math.floor(atual)+1; "− clique" → Math.ceil(atual)−1.
    // Piso em zero: a cozinha nunca envia negativo (o backend rejeitaria com 400).
    const alvo = delta > 0 ? Math.floor(atual) + 1 : Math.ceil(atual) - 1;
    const novo = Math.max(0, alvo);
    if (novo === atual) return; // no-op: já em 0 pressionando −
    salvando = true;
    try {
      await api.updatePools(evento.id, { [campo]: novo });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      salvando = false;
    }
  }

  // ─── Helpers ─────────────────────────────────────────────────────────────

  type CampoPool =
    | "tradicionalWalkinRemaining"
    | "simplesWalkinRemaining"
    | "veganWalkinRemaining";

  function tipoParaCampo(tipo: TipoRefeicao): CampoPool {
    if (tipo === "tradicional") return "tradicionalWalkinRemaining";
    if (tipo === "simples") return "simplesWalkinRemaining";
    return "veganWalkinRemaining";
  }

  function poolPorTipo(tipo: TipoRefeicao): number | null {
    if (!evento) return null;
    return evento[tipoParaCampo(tipo)];
  }

  const LABELS: Record<TipoRefeicao, string> = {
    tradicional: "Tradicional",
    simples: "Simples",
    vegana: "Vegana",
  };

  const CATS = [
    { key: "adulto" as const, label: "Adulto" },
    { key: "infantil" as const, label: "Infantil" },
    { key: "pote" as const, label: "Pote" },
    { key: "takeout-completo" as const, label: "Takeout" },
  ];
</script>

<section class="page">
  <PageHeader title="Cozinha" backHref="/almoco" backLabel="Almoço Fraterno">
    {#if evento}
      <span class="modo-badge" class:modo-badge--dia={!modoVespera}>
        {modoVespera ? "Véspera" : "Dia"}
      </span>
    {/if}
  </PageHeader>

  <!-- Seletor fora do {#if carregando}: fica visível durante a carga do evento
       novo. Linha própria, largura cheia (celular). -->
  <div class="seletor-faixa">
    <SeletorEvento
      {opcoes}
      selecionadoId={eventoId}
      {aviso}
      disabled={salvando || produtosSalvando}
      onescolher={escolherEvento}
    />
  </div>

  {#if erroListener}
    <div class="banner banner-erro" role="alert">
      <span class="material-symbols-outlined" aria-hidden="true">error</span>
      <span>Atualizações em tempo real interrompidas.</span>
      <Button variant="tonal" onclick={recarregar}>Recarregar</Button>
    </div>
  {/if}

  {#if estadoSelecao === "erro"}
    <EmptyState icon="error" title={MSG_ERRO_EVENTOS} />
  {:else if estadoSelecao === "sem-eventos"}
    <EmptyState icon="skillet" title={MSG_SEM_EVENTOS} />
  {:else if estadoSelecao === "nao-encontrado"}
    <EmptyState icon="event_busy" title={MSG_EVENTO_NAO_ENCONTRADO} />
  {:else if carregando}
    <LoadingFeedback variant="spinner" label="Carregando evento…" />
  {:else if !evento}
    <EmptyState icon="event_busy" title={MSG_EVENTO_NAO_ENCONTRADO} />
  {:else}
    <!-- Evento existe: renderizar sub-cadeia de modos + ProdutosManager (W-A/R2).
         ProdutosManager fica fora da cadeia modoVespera/{:else} para aparecer em
         ambos os modos (criar sobremesas do dia acontece na véspera). -->

    {#if modoVespera}
      <!-- ─── Modo Véspera ───────────────────────────────────────────────── -->

      <h2 class="secao-titulo">Totais do dia</h2>
      <div class="tabela-wrapper">
        <table class="tabela" aria-label="Totais por tipo e categoria">
          <thead>
            <tr>
              <th class="th th-tipo">Tipo</th>
              {#each CATS as cat (cat.key)}
                <th class="th">{cat.label}</th>
              {/each}
              <th class="th th-total">Total</th>
            </tr>
          </thead>
          <tbody>
            {#each MEAL_TYPES as tipo (tipo)}
              {@const row = totais[tipo]}
              <tr class="tr">
                <td class="td td-tipo">{LABELS[tipo]}</td>
                {#each CATS as cat (cat.key)}
                  <td class="td td-num">
                    {cat.key === "takeout-completo"
                      ? row["takeout-completo"]
                      : row[cat.key]}
                  </td>
                {/each}
                <td class="td td-total">{row.total.toFixed(1)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>

      <!-- Abrir o dia -->
      <div class="abrir-dia">
        <h2 class="secao-titulo">Abrir o dia</h2>
        <p class="info">
          Informe quantas vagas walk-in estão disponíveis por tipo.
        </p>
        <div class="abrir-inputs">
          <label class="abrir-label">
            Tradicional
            <input
              class="abrir-input"
              type="number"
              min="0"
              bind:value={abrirTrad}
              aria-label="Vagas Tradicional"
            />
          </label>
          <label class="abrir-label">
            Simples
            <input
              class="abrir-input"
              type="number"
              min="0"
              bind:value={abrirSimp}
              aria-label="Vagas Simples"
            />
          </label>
          <label class="abrir-label">
            Vegana
            <input
              class="abrir-input"
              type="number"
              min="0"
              bind:value={abrirVeg}
              aria-label="Vagas Vegana"
            />
          </label>
        </div>
        <Button variant="filled" onclick={abrirDia} disabled={salvando}>
          {salvando ? "Abrindo…" : "Abrir o dia"}
        </Button>
      </div>
    {:else}
      <!-- ─── Modo Dia ─────────────────────────────────────────────────── -->

      <h2 class="secao-titulo">Não chegaram (dine-in)</h2>
      <div class="dia-grid">
        {#each MEAL_TYPES as tipo (tipo)}
          {@const count = naoChegaram[tipo]}
          <div class="dia-card">
            <span class="dia-card-label">{LABELS[tipo]}</span>
            <span
              class="dia-card-value"
              class:dia-card-value--zero={count === 0}
            >
              {count}
            </span>
            <span class="dia-card-sub">aguardando</span>
          </div>
        {/each}
      </div>

      <h2 class="secao-titulo">Falta servir</h2>
      <div class="dia-grid">
        {#each MEAL_TYPES as tipo (tipo)}
          {@const falta = faltaServir?.[tipo] ?? null}
          <div class="dia-card">
            <span class="dia-card-label">{LABELS[tipo]}</span>
            <span class="dia-card-value">
              {falta === null ? "—" : formatCapacity(falta)}
            </span>
          </div>
        {/each}
      </div>
      <p class="falta-legenda">não chegaram + vagas; infantil conta ½</p>

      <h2 class="secao-titulo">Vagas walk-in</h2>
      <div class="pools-grid">
        {#each MEAL_TYPES as tipo (tipo)}
          <WalkinControl
            label={LABELS[tipo]}
            value={poolPorTipo(tipo)}
            disabled={salvando}
            onDecrement={() => atualizarPool(tipo, -1)}
            onIncrement={() => atualizarPool(tipo, 1)}
          />
        {/each}
      </div>
    {/if}

    <!-- ─── Produtos (visível em véspera e dia) ──────────────────────────── -->
    {#key eventoId}
      <ProdutosManager
        eventoId={evento.id}
        editable={true}
        {produtos}
        bind:salvando={produtosSalvando}
      />
    {/key}
  {/if}
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
    padding-bottom: 2rem;
  }

  /* ─── Cabeçalho ─────────────────────────────────────────────────────────── */
  .seletor-faixa {
    display: flex;
    width: 100%;
  }
  .modo-badge {
    padding: 0.2rem 0.6rem;
    background: var(--m3c-surface-variant);
    color: var(--m3c-on-surface-variant);
    border-radius: 1rem;
    font: var(--m3-body-small);
    font-weight: 600;
  }
  .modo-badge--dia {
    background: var(--m3c-primary-container);
    color: var(--m3c-on-primary-container);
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

  /* ─── Info / vazio ──────────────────────────────────────────────────────── */
  .info {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .secao-titulo {
    margin: 0;
    font: var(--m3-title-medium);
    color: var(--m3c-on-surface);
  }

  /* ─── Tabela véspera ─────────────────────────────────────────────────────── */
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
    text-align: right;
    font: var(--m3-label-medium);
    color: var(--m3c-on-surface-variant);
    font-weight: 600;
    border-bottom: 2px solid var(--m3c-outline-variant);
    white-space: nowrap;
  }
  .th-tipo {
    text-align: left;
  }
  .th-total {
    color: var(--m3c-primary);
  }
  .tr {
    border-bottom: 1px solid var(--m3c-outline-variant);
  }
  .td {
    padding: 0.75rem;
    vertical-align: middle;
  }
  .td-tipo {
    font-weight: 500;
  }
  .td-num {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .td-total {
    text-align: right;
    font-weight: 700;
    color: var(--m3c-primary);
    font-variant-numeric: tabular-nums;
  }

  /* ─── Abrir o dia ────────────────────────────────────────────────────────── */
  .abrir-dia {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    padding: 1rem;
    background: var(--m3c-surface-container-low, var(--m3c-surface));
    border-radius: 0.75rem;
    border: 1px solid var(--m3c-outline-variant);
  }
  .abrir-inputs {
    display: flex;
    gap: 1rem;
    flex-wrap: wrap;
  }
  .abrir-label {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
    min-width: 7rem;
  }
  .abrir-input {
    padding: 0.6rem 0.75rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.5rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-large);
    font-size: 1.25rem;
    width: 100%;
    text-align: center;
  }
  .abrir-input:focus {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 1px;
  }

  /* ─── Dia: não chegaram ──────────────────────────────────────────────────── */
  .dia-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
    gap: 0.75rem;
  }
  .dia-card {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.25rem;
    padding: 1rem 0.5rem;
    background: var(--m3c-surface-variant);
    border-radius: 0.75rem;
    text-align: center;
  }
  .dia-card-label {
    font: var(--m3-label-medium);
    color: var(--m3c-on-surface-variant);
    font-weight: 600;
  }
  .dia-card-value {
    font-size: 2.5rem;
    font-weight: 700;
    color: var(--m3c-on-surface);
    font-variant-numeric: tabular-nums;
    line-height: 1;
  }
  .dia-card-value--zero {
    color: var(--m3c-on-surface-variant);
  }
  .falta-legenda {
    margin: 0;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .dia-card-sub {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }

  /* ─── Dia: pools walk-in ─────────────────────────────────────────────────── */
  .pools-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(140px, 1fr));
    gap: 0.75rem;
  }
</style>
