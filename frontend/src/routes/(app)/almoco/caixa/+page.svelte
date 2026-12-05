<script lang="ts">
  import { onMount, onDestroy, untrack } from "svelte";
  import { goto, replaceState } from "$app/navigation";
  import { Button } from "m3-svelte";
  import {
    api,
    type RegisterPaymentPayload,
    type RevokePaymentPayload,
    type EditPaymentPayload,
    type ReservaItemPayload,
    type ProductItemPayload,
  } from "$lib/api";
  import type { Compra, Estouro, Evento, Produto } from "$lib/types";
  import {
    todayTorontoISO,
    formatCAD,
    classificarAPagar,
    idadeRelativa,
  } from "$lib/format";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { refreshToken } from "$lib/stores/auth";
  import { contactLink, formatarContato } from "$lib/contato";
  import { computeAPagarReserva } from "$lib/apagar";
  import {
    filterBySearch,
    filterByStatus,
    sortRows,
    paymentMethods,
    resumoItensCaixa,
    totalPago,
    type Linha,
    type StatusFiltro,
    type Coluna,
    type Ordenacao,
  } from "$lib/caixaTable";
  import { subscribeReservas, type RawReserva } from "$lib/realtime/reservas";
  import { subscribeEvento } from "$lib/realtime/evento";
  import { subscribeProdutos } from "$lib/realtime/produtos";
  import { subscribeCompras } from "$lib/realtime/compras";
  import { somaCompras } from "$lib/compras";
  import { criarAssinaturaPorEvento } from "$lib/realtime/assinaturaEvento";
  import {
    semearDeReservas,
    idsNaoResolvidos,
    resolverIdentidades,
    idsFalhados,
    aplicarIdentidade,
    type IdentidadePessoa,
  } from "$lib/identidadeReservas";
  import PaymentForm from "$lib/components/PaymentForm.svelte";
  import PaymentList from "$lib/components/PaymentList.svelte";
  import PaymentBadge from "$lib/components/PaymentBadge.svelte";
  import ReservaItemsEditor from "$lib/components/ReservaItemsEditor.svelte";
  import FundoCaixaPanel from "$lib/components/FundoCaixaPanel.svelte";
  import ComprasEmergenciaPanel from "$lib/components/ComprasEmergenciaPanel.svelte";
  import SeletorEvento from "$lib/components/SeletorEvento.svelte";
  import {
    MSG_ERRO_EVENTOS,
    MSG_EVENTO_NAO_ENCONTRADO,
    MSG_SEM_EVENTOS,
    MSG_TROCA_RECUSADA,
    opcoesSeletor,
    resolverSelecao,
    textoAvisoNaoPadrao,
  } from "$lib/eventoSelecao";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import {
    reservaDraftDirty,
    rascunhoIdentidadeSujo,
    type ReservaDraft,
  } from "$lib/reservaDraft";
  import { somaDinheiro } from "$lib/fundoCaixa";
  import {
    RASCUNHO_PAGAMENTO_VAZIO,
    pagamentosDoRascunho,
    rascunhoPagamentoValido,
    rascunhoPagamentoSujo,
    type RascunhoPagamento,
  } from "$lib/pagamentoRascunho";
  import PessoaPicker from "$lib/components/pessoas/PessoaPicker.svelte";
  import VinculoPessoaControl from "$lib/components/pessoas/VinculoPessoaControl.svelte";
  import AnotacaoField from "$lib/components/AnotacaoField.svelte";
  import OverrideConfirm from "$lib/components/OverrideConfirm.svelte";
  import RemoverReservaConfirm from "$lib/components/RemoverReservaConfirm.svelte";
  import { avisosRemocao } from "$lib/remocaoReserva";
  import { ROTULO_ANONIMO } from "$lib/identidadeReservas";
  import { patchPessoaId, textoSemPessoaEscolhida } from "$lib/vinculo";

  // ─── Tipos ───────────────────────────────────────────────────────────────

  type Expansao =
    | null
    | { tipo: "pagamento"; id: string }
    | { tipo: "edicao"; id: string }
    | { tipo: "walkin" }
    | { tipo: "remocao"; id: string };

  // ─── Estado realtime ──────────────────────────────────────────────────────

  let reservasRaw = $state<RawReserva[]>([]);
  let evento = $state<Evento | null>(null);
  // carregando (P11): passa a depender de DOIS marcos, não só o primeiro
  // snapshot — o join de identidade por HTTP (semeadura) é assíncrono e
  // separado do onSnapshot. Sem os dois flags, há uma janela em que as
  // linhas têm name === "" e a busca por nome não acha nada (Architect
  // §Risco 8). Os caminhos em que a semeadura NUNCA vai acontecer (sem
  // evento próximo; listEventos falhou) setam os dois flags — ver onMount.
  let snapshotChegou = $state(false);
  let semeaduraChegou = $state(false);
  let carregando = $derived(!(snapshotChegou && semeaduraChegou));
  let erroListener = $state(false);
  // Troca de listeners por evento (encerra antes de assinar + guarda de geração).
  const assinatura = criarAssinaturaPorEvento();

  // ─── Seleção de evento (almoco-seletor-evento) ───────────────────────────
  // `eventoId` é a fonte da verdade da seleção (lido uma vez de ?evento no
  // mount; replaceState não atualiza page.url). Só aponta para evento
  // resolvido em `eventos`, ou null (R1-W1).
  let eventos = $state<Evento[]>([]);
  let eventoId = $state<string | null>(null);
  let padrao = $state<Evento | null>(null);
  let hoje = $state(todayTorontoISO());
  let estadoSelecao = $state<
    "carregando" | "erro" | "sem-eventos" | "nao-encontrado" | "ok"
  >("carregando");
  // Escritos pelo FundoCaixaPanel (bind:); usados na guarda de troca.
  let fundoSujo = $state(false);
  let fundoSalvando = $state(false);
  // Idem para o ComprasEmergenciaPanel (lancamento-almoco D5).
  let comprasSujo = $state(false);
  let comprasSalvando = $state(false);
  let comprasEl = $state<HTMLDivElement | undefined>(undefined);

  let opcoes = $derived(opcoesSeletor(eventos, hoje, eventoId));
  let eventoSelecionado = $derived(
    evento && evento.id === eventoId
      ? evento
      : (eventos.find((e) => e.id === eventoId) ?? null),
  );
  let aviso = $derived(textoAvisoNaoPadrao(eventoSelecionado, padrao));

  // ─── Identidade resolvida por HTTP (P11) ─────────────────────────────────
  // pessoaId continua vindo ao vivo pelo onSnapshot (reservasRaw); name/contact
  // são resolvidos à parte, sem subscription (Architect §Abordagem 6, decisão
  // da dona 2026-08-18). idsRequisitados é controle, não renderização — fora
  // do $state para não disparar re-render a cada chamada em voo.
  let identidades = $state<Record<string, IdentidadePessoa>>({});
  // Deliberadamente um Set nativo, não SvelteSet: é controle interno (evita
  // re-pedir um id em voo), nunca lido pelo template — reatividade aqui só
  // custaria re-render sem propósito.
  // eslint-disable-next-line svelte/prefer-svelte-reactivity
  const idsRequisitados = new Set<string>();
  // Backoff da re-tentativa de identidade (EvalReport P11, F3): sem isso, um
  // erro transitório (rede/5xx) persistente vira laço quente — a reatribuição
  // de `identidades` no `.then()` reinvalida o próprio `$effect`, que remove o
  // id de `idsRequisitados` e re-chama na mesma volta de microtask, sem
  // nenhum intervalo. `retryNudge` é o único dependente reativo que reabre o
  // `$effect` após o backoff; `timersRetry` existe só para poder cancelar os
  // `setTimeout` pendentes no `onDestroy` (a página fica aberta o serviço
  // inteiro no tablet do balcão — não pode vazar timer).
  const RETRY_BACKOFF_MS = 5000;
  let retryNudge = $state(0);
  // eslint-disable-next-line svelte/prefer-svelte-reactivity
  const timersRetry = new Set<ReturnType<typeof setTimeout>>();

  // ─── Estado de interação ─────────────────────────────────────────────────

  // Relógio da célula Nome do walk-in anônimo ("há 3 minutos", lancamento-almoco D1): avança
  // a cada 30 s. Timer criado no onMount (nunca roda no build) e limpo no onDestroy.
  let agora = $state(Date.now());
  let timerAgora: ReturnType<typeof setInterval> | undefined;

  // Modos mutuamente exclusivos: busca ↔ filtro (CXA-006)
  let busca = $state("");
  let statusFiltro = $state<StatusFiltro>("todos");
  let ordenacao = $state<Ordenacao | null>(null);

  // Máquina de expansão unificada (edição, pagamento, walk-in — uma por vez)
  let expansao = $state<Expansao>(null);
  let expansaoEl = $state<HTMLTableRowElement | undefined>(undefined);
  // Alvos de scroll quando a troca de evento é recusada por rascunho sujo.
  let walkinRowEl = $state<HTMLTableRowElement | undefined>(undefined);
  let fundoEl = $state<HTMLDivElement | undefined>(undefined);
  let destacarExpansao = $state(false);

  // IDs com ação em progresso (check-in/undo/pagamento)
  let emAndamento = $state<Set<string>>(new Set());

  // ─── Walk-in (última linha vazia permanente) ──────────────────────────────

  let produtos = $state<Produto[]>([]);
  // Compras de emergência do evento (D5), ao vivo; entram na Diferença do fundo.
  let compras = $state<Compra[]>([]);
  let salvandoWalkIn = $state(false);
  // Walk-in nasce sem pratos (bug G2-5): operador adiciona explicitamente.
  // O default de tipo "simples" (bug G2-6) vive no ReservaItemsEditor.addItem.
  const SEED_WALKIN_VAZIO: ReservaDraft = {
    items: [],
    productItems: [],
    extraCharge: 0,
    pessoaId: "",
    anotacao: "",
  };
  let wiNome = $state("");
  let wiContato = $state("");
  let wiPessoaId = $state("");
  // fluxo de override do walk-in: motivo do 409 de pessoaId duplicado (D6), ou
  // null quando sem confirmação pendente
  let walkInOverrideMotivo = $state<string | null>(null);
  let wiItems = $state<ReservaItemPayload[]>([]);
  let wiProductItems = $state<ProductItemPayload[]>([]);
  let wiExtra = $state(0);
  // Anotação do walk-in (D6/D7): entra no "sujo" via reservaDraftDirty.
  let wiAnotacao = $state("");
  // Pagamento junto do walk-in (D3, Critic R1-B1): o rascunho mora AQUI, não no PaymentForm,
  // porque recolher a expansão desmonta o componente mas o rascunho wi* sobrevive.
  let wiPagamento = $state<RascunhoPagamento>({ ...RASCUNHO_PAGAMENTO_VAZIO });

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

  // Qualquer mudança no rascunho com a confirmação aberta FECHA a confirmação (Critic R1-N7):
  // confirmar reenvia o corpo atual, que nunca pode ser um estouro diferente do mostrado.
  $effect(() => {
    void JSON.stringify([
      wiItems,
      wiProductItems,
      wiExtra,
      wiAnotacao,
      wiPessoaId,
      wiNome,
      wiContato,
      wiPagamento,
    ]);
    untrack(() => {
      walkInOverrideMotivo = null;
    });
  });

  // Resumo do rascunho do walk-in: mesma lista completa (pratos, produtos, acréscimo) da
  // tabela (D7). Os produtos do payload não têm nome — enriquece com o produto carregado.
  let wiResumo = $derived(
    resumoItensCaixa({
      items: wiItems,
      productItems: wiProductItems.map((pi) => ({
        produtoId: pi.produtoId,
        name: produtos.find((p) => p.id === pi.produtoId)?.name ?? "",
        price: 0,
        quantity: pi.quantity,
      })),
      extraCharge: wiExtra,
    }),
  );

  // ─── Rascunho de edição inline ────────────────────────────────────────────

  let edItems = $state<ReservaItemPayload[]>([]);
  let edProductItems = $state<ProductItemPayload[]>([]);
  let edExtra = $state(0);
  // vínculo com o catálogo de Pessoas (P10) — edPessoaIdOriginal semeado do
  // servidor em abrirEdicao, comparado contra edPessoaId por patchPessoaId.
  let edPessoaId = $state("");
  let edPessoaIdOriginal = $state("");
  // A reserva aberta é anônima (D1): salvar sem pessoa é válido e ela continua anônima.
  let edAnonimo = $state(false);
  // Anotação da reserva em edição (D6/D7); semeada em abrirEdicao.
  let edAnotacao = $state("");
  // Pagamento junto da edição (D3): zerado em abrirEdicao/fecharExpansao.
  let edPagamento = $state<RascunhoPagamento>({ ...RASCUNHO_PAGAMENTO_VAZIO });
  let edSeed = $state<ReservaDraft | null>(null);
  // fluxo de override de 409 na edição inline (P10, espelha o do walk-in):
  // motivo do 409 de pessoaId duplicado, ou null quando sem confirmação pendente.
  let edicaoOverrideMotivo = $state<string | null>(null);
  let salvandoEdicao = $state(false);
  let pagamentoSujo = $state(false);

  $effect(() => {
    void JSON.stringify([
      edItems,
      edProductItems,
      edExtra,
      edAnotacao,
      edPessoaId,
      edPagamento,
    ]);
    untrack(() => {
      edicaoOverrideMotivo = null;
    });
  });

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
  let somaComprasCents = $derived(somaCompras(compras));

  // Linhas = RawReserva + identidade resolvida (aplicarIdentidade, P11) +
  // aPagar derivado (computeAPagarReserva). aplicarIdentidade NÃO devolve
  // Reserva[] — aPagar é acrescentado aqui, como já era antes da P11
  // (Architect §Abordagem 6, R1-B1).
  let linhas = $derived<Linha[]>(
    evento
      ? aplicarIdentidade(reservasRaw, identidades).map((r) => ({
          ...r,
          aPagar: computeAPagarReserva(r, evento!),
        }))
      : [],
  );

  // Resolve incrementalmente os pessoaId ainda não resolvidos a cada
  // snapshot novo — é este ramo que cobre "troca de Pessoa em outro
  // dispositivo" (Analyst.md, edge case): o pessoaId novo chega ao vivo pelo
  // onSnapshot, o nome antigo NUNCA persiste na linha porque o cache é
  // indexado por pessoaId, e a identidade nova entra logo depois.
  $effect(() => {
    void retryNudge; // dependência deliberada — ver comentário em RETRY_BACKOFF_MS acima
    const faltando = idsNaoResolvidos(reservasRaw, identidades).filter(
      (id) => !idsRequisitados.has(id),
    );
    if (faltando.length === 0) return;
    for (const id of faltando) idsRequisitados.add(id);
    resolverIdentidades(faltando, api.getPessoa).then((novas) => {
      if (Object.keys(novas).length > 0) {
        identidades = { ...identidades, ...novas };
      }
      // Erro transitório (rede/5xx): o id não entrou em `novas` (nem sucesso
      // nem 404) — honra o contrato de retry documentado em
      // identidadeReservas.ts (EvalReport P11, F1), mas só depois de
      // `RETRY_BACKOFF_MS`: remover do Set na mesma volta de microtask virava
      // laço quente sob falha persistente (EvalReport P11, F3).
      const falhados = idsFalhados(faltando, novas);
      if (falhados.length === 0) return;
      const timer = setTimeout(() => {
        timersRetry.delete(timer);
        for (const id of falhados) idsRequisitados.delete(id);
        retryNudge++;
      }, RETRY_BACKOFF_MS);
      timersRetry.add(timer);
    });
  });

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

  // semearIdentidades dispara api.listReservas UMA vez (em paralelo com o
  // onSnapshot) e aquece o cache de identidade em lote — o backend já
  // entrega name/contact resolvidos na listagem (Architect §Abordagem 6).
  // Erro de rede aqui não pode travar a página em "Carregando…" para sempre:
  // o catch mostra snackbar e o finally destrava semeaduraChegou de qualquer
  // forma. `vivo` (geração da troca de evento): uma semeadura de um evento
  // anterior não destrava o "Carregando…" do novo nem mostra o erro dele. O
  // merge em `identidades` vale mesmo de geração antiga (cache por pessoaId).
  async function semearIdentidades(
    id: string,
    vivo: () => boolean,
  ): Promise<void> {
    try {
      const lista = await api.listReservas(id);
      identidades = { ...identidades, ...semearDeReservas(lista) };
    } catch (e: unknown) {
      if (vivo()) {
        snackbarStore.show({ text: (e as Error).message, severity: "error" });
      }
    } finally {
      if (vivo()) semeaduraChegou = true;
    }
  }

  onMount(async () => {
    timerAgora = setInterval(() => (agora = Date.now()), 30_000);
    try {
      eventos = await api.listEventos();
      hoje = todayTorontoISO();
      const idDaUrl =
        new URLSearchParams(window.location.search).get("evento") || null;
      const sel = resolverSelecao(eventos, hoje, idDaUrl);

      if (sel.estado === "sem-eventos") {
        // Nenhum evento cadastrado: a semeadura nunca vai acontecer — destravar
        // os dois flags (R2-B5), senão a página fica presa em "Carregando…".
        estadoSelecao = "sem-eventos";
        snapshotChegou = true;
        semeaduraChegou = true;
        return;
      }

      padrao = sel.padrao;
      if (sel.estado === "nao-encontrado") {
        // Id inválido da URL é descartado (eventoId = null, R1-W1): sem
        // listeners, o usuário escolhe no seletor.
        estadoSelecao = "nao-encontrado";
        snapshotChegou = true;
        semeaduraChegou = true;
        return;
      }

      eventoId = sel.evento.id;
      estadoSelecao = "ok";
      ativarEvento(sel.evento.id, { resetInteracao: true });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      // listEventos falhou: a semeadura também nunca vai acontecer (mesmo
      // motivo do ramo acima, R2-B5). Estado "erro" (R1-B3).
      estadoSelecao = "erro";
      snapshotChegou = true;
      semeaduraChegou = true;
    }
  });

  onDestroy(() => {
    if (timerAgora) clearInterval(timerAgora);
    assinatura.encerrar();
    for (const timer of timersRetry) clearTimeout(timer);
    timersRetry.clear();
  });

  // ativarEvento é a única função que liga listeners: mount, troca de evento
  // e Recarregar passam por ela. Ordem estrita (Architect §4).
  function ativarEvento(
    id: string,
    { resetInteracao }: { resetInteracao: boolean },
  ): void {
    // 1. Zera o estado do evento anterior.
    reservasRaw = [];
    produtos = [];
    // Sem zerar, a Diferença do evento novo somaria as compras do anterior até o primeiro
    // snapshot (e para sempre se o listener falhar) — Critic R3-W2.
    compras = [];
    evento = eventos.find((e) => e.id === id) ?? null;
    erroListener = false;
    snapshotChegou = false;
    semeaduraChegou = false;
    fundoSujo = false;
    fundoSalvando = false;
    comprasSujo = false;
    comprasSalvando = false;

    // 2. Zera a interação se for uma troca (o Recarregar só reconecta).
    if (resetInteracao) {
      busca = "";
      statusFiltro = "todos";
      ordenacao = null;
      fecharExpansao();
      resetWalkIn();
      walkInOverrideMotivo = null;
      pagamentoSujo = false;
    }

    // 3. Encerra os listeners anteriores e assina os novos; todo callback é
    // guardado por `vivo()`.
    const vivo = assinatura.trocar((vivo) => [
      subscribeReservas(
        id,
        (dados) => {
          if (!vivo()) return;
          reservasRaw = dados;
          snapshotChegou = true;
          erroListener = false;
        },
        (err) => {
          if (!vivo()) return;
          // Listener terminou em erro (ex.: permission-denied). Não forçar signOut
          // (≠ userDoc.ts) — userDoc.ts é a autoridade de validade de sessão.
          // Mostra snackbar + estado de escape manual (frontend-svelte.md §6, R1).
          console.error("reservas onSnapshot falhou:", err);
          snackbarStore.show({
            text: 'Erro ao receber reservas em tempo real. Use "Recarregar" para tentar novamente.',
            severity: "error",
          });
          erroListener = true;
          snapshotChegou = true;
        },
      ),
      subscribeEvento(
        id,
        (dados) => {
          if (!vivo()) return;
          evento = dados;
          erroListener = false;
        },
        (err) => {
          if (!vivo()) return;
          console.error("evento onSnapshot falhou:", err);
          snackbarStore.show({
            text: 'Erro ao receber dados do evento em tempo real. Use "Recarregar" para tentar novamente.',
            severity: "error",
          });
          erroListener = true;
        },
      ),
      // Produtos são opcionais para walk-in — onError preserva tolerância atual:
      // logar + manter produtos=[], sem banner global nem signOut (W2/R1).
      subscribeProdutos(
        id,
        (dados) => {
          if (!vivo()) return;
          produtos = dados;
        },
        (err) => {
          if (!vivo()) return;
          console.error("produtos onSnapshot falhou:", err);
          produtos = [];
        },
      ),
      // Compras NÃO são silenciosas como produtos: sem elas a Diferença fica errada sem aviso
      // nenhum. Erro → mesmo tratamento do de reservas (snackbar + banner "Recarregar").
      subscribeCompras(
        id,
        (dados) => {
          if (!vivo()) return;
          compras = dados;
        },
        (err) => {
          if (!vivo()) return;
          console.error("compras onSnapshot falhou:", err);
          snackbarStore.show({
            text: 'Erro ao receber as compras de emergência em tempo real. Use "Recarregar" para tentar novamente.',
            severity: "error",
          });
          erroListener = true;
        },
      ),
    ]);

    // 4. Aquece o cache de identidade do evento novo.
    void semearIdentidades(id, vivo);
  }

  async function recarregar(): Promise<void> {
    if (!eventoId) return;
    // Re-semeia também (R2-W1): sem isso, "Recarregar" nunca traz um nome
    // corrigido em outro dispositivo — o "pode levar um refresh" que a dona
    // aceitou (Analyst.md, edge case) virava "só com F5".
    snapshotChegou = false;
    semeaduraChegou = false;
    try {
      await refreshToken(); // renova token (frontend-svelte.md §6)
      // R1-B2: `eventoId` é lido DEPOIS do await. O seletor segue habilitado
      // durante o refreshToken; um id capturado antes religaria o evento
      // anterior enquanto o seletor mostra o novo.
      if (!eventoId) return;
      ativarEvento(eventoId, { resetInteracao: false });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      snapshotChegou = true;
      semeaduraChegou = true;
    }
  }

  // Troca de evento pelo seletor (onescolher). `false` recusa a troca e o
  // <select> reverte. replaceState só aqui, a partir do handler (em DEV lança
  // "before router is initialized" se chamado cedo) e não atualiza page.url.
  function escolherEvento(id: string): boolean {
    if (id === eventoId) return true;

    // Gravação em voo: o seletor já está disabled (Q-A2 = (a)); defesa em
    // profundidade.
    if (
      salvandoEdicao ||
      salvandoWalkIn ||
      emAndamento.size > 0 ||
      fundoSalvando ||
      comprasSalvando
    ) {
      return false;
    }

    // Rascunho sujo (Q-A1 = (a)): a troca remonta tudo e descartaria em
    // silêncio. walkInSujo() cobre o walk-in recolhido (R2-B1).
    if (expansaoAbertaSuja() || walkInSujo() || fundoSujo || comprasSujo) {
      snackbarStore.show({ text: MSG_TROCA_RECUSADA, severity: "warning" });
      if (expansaoAbertaSuja()) {
        expansaoEl?.scrollIntoView({ behavior: "smooth", block: "center" });
        destacarExpansao = true;
        setTimeout(() => (destacarExpansao = false), 1500);
      } else if (walkInSujo()) {
        walkinRowEl?.scrollIntoView({ behavior: "smooth", block: "center" });
      } else if (comprasSujo) {
        comprasEl?.scrollIntoView({ behavior: "smooth", block: "center" });
      } else {
        fundoEl?.scrollIntoView({ behavior: "smooth", block: "center" });
      }
      return false;
    }

    eventoId = id;
    estadoSelecao = "ok";
    replaceState(`?evento=${encodeURIComponent(id)}`, {});
    ativarEvento(id, { resetInteracao: true });
    return true;
  }

  // ─── Máquina de expansão ─────────────────────────────────────────────────

  function expansaoAbertaSuja(): boolean {
    if (!expansao) return false;
    if (expansao.tipo === "edicao") {
      if (!edSeed) return false;
      return (
        reservaDraftDirty(
          {
            items: edItems,
            productItems: edProductItems,
            extraCharge: edExtra,
            pessoaId: edPessoaId,
            anotacao: edAnotacao,
          },
          edSeed,
        ) || rascunhoPagamentoSujo(edPagamento)
      );
    }
    if (expansao.tipo === "walkin") return walkInSujo();
    // Remoção (D4) não tem rascunho. Sem este ramo cairia no `pagamentoSujo`, que não é zerado
    // por fecharExpansao e poderia travar a troca de evento ou a abertura de outra expansão.
    if (expansao.tipo === "remocao") return false;
    return pagamentoSujo;
  }

  // Rascunho do walk-in com alterações. Independe de a expansão estar aberta:
  // recolher o walk-in (fecharExpansao) não zera os campos wi* (R2-B1).
  function walkInSujo(): boolean {
    // ReservaDraft não carrega mais name/contact (P11) — rascunhoIdentidadeSujo
    // cobre o nome/telefone digitados no picker sem Pessoa resolvida, senão
    // fechar a linha descartaria em silêncio um nome já digitado.
    return (
      reservaDraftDirty(
        {
          items: wiItems,
          productItems: wiProductItems,
          extraCharge: wiExtra,
          pessoaId: wiPessoaId,
          anotacao: wiAnotacao,
        },
        SEED_WALKIN_VAZIO,
      ) ||
      rascunhoIdentidadeSujo(wiNome, wiContato) ||
      rascunhoPagamentoSujo(wiPagamento)
    );
  }

  function isSameExpansao(atual: Expansao, alvo: Expansao): boolean {
    if (!atual || !alvo) return false;
    if (atual.tipo !== alvo.tipo) return false;
    if (atual.tipo === "walkin") return true;
    return "id" in atual && "id" in alvo && atual.id === alvo.id;
  }

  function fecharExpansao(): void {
    expansao = null;
    edItems = [];
    edProductItems = [];
    edExtra = 0;
    edPessoaId = "";
    edPessoaIdOriginal = "";
    edAnonimo = false;
    edAnotacao = "";
    edPagamento = { ...RASCUNHO_PAGAMENTO_VAZIO };
    edSeed = null;
    edicaoOverrideMotivo = null;
  }

  function abrirEdicao(id: string): void {
    const r = reservasRaw.find((x) => x.id === id);
    if (!r) return;
    edItems = r.items.map((i) => ({
      type: i.type,
      categoria: i.categoria,
      quantidade: i.quantidade,
    }));
    edProductItems = r.productItems.map((pi) => ({
      produtoId: pi.produtoId,
      quantity: pi.quantity,
    }));
    edExtra = r.extraCharge;
    edPessoaId = r.pessoaId;
    edPessoaIdOriginal = r.pessoaId;
    edAnonimo = r.anonimo;
    edAnotacao = r.anotacao;
    edPagamento = { ...RASCUNHO_PAGAMENTO_VAZIO };
    edSeed = {
      items: edItems.map((i) => ({ ...i })),
      productItems: edProductItems.map((pi) => ({ ...pi })),
      extraCharge: r.extraCharge,
      pessoaId: r.pessoaId,
      anotacao: r.anotacao,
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

  // Remover reserva (D4): sempre permitido; os avisos (check-in, pagamentos) vêm de
  // avisosRemocao. O id entra em emAndamento (desabilita a linha e faz escolherEvento recusar a
  // troca com a remoção em voo). O onSnapshot tira a linha; um 404 concorrente vira snackbar.
  async function onRemover(r: Linha): Promise<void> {
    if (!evento || emAndamento.has(r.id)) return;
    emAndamento = new Set([...emAndamento, r.id]);
    try {
      await api.deleteReserva(evento.id, r.id);
      snackbarStore.show({ text: "Reserva removida.", severity: "info" });
      // A expansão não pode ficar apontando para uma linha que sumiu (Critic R4-N2).
      fecharExpansao();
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

  async function salvarEdicao(force = false): Promise<void> {
    if (!evento || !expansao || expansao.tipo !== "edicao" || salvandoEdicao)
      return;
    // Guarda manual (defesa em profundidade — A9 item 3,
    // catalogo-pessoas-consistencia P12; espelha o guard de
    // atendimento/agendamentos/+page.svelte e o já existente na página de
    // edição de reserva): o PessoaPicker (dentro de VinculoPessoaControl)
    // zera edPessoaId quando a operadora digita em vez de selecionar (Q6) —
    // "" é o único valor que patchPessoaId traduz em null, e null na reserva
    // é sempre 400 "pessoa é obrigatória". Bloquear no cliente em vez de
    // deixar o 400 cru acontecer.
    // Reserva anônima (D1) é exceção: sem pessoa ela continua anônima (pessoaId não vai).
    if (edPessoaId === "" && !edAnonimo) {
      snackbarStore.show({
        text: "Selecione uma pessoa para a reserva antes de salvar.",
        severity: "error",
      });
      return;
    }
    if (!rascunhoPagamentoValido(edPagamento)) {
      snackbarStore.show({
        text: "Confira o valor do pagamento.",
        severity: "error",
      });
      return;
    }
    const id = expansao.id;
    const pagamentos = pagamentosDoRascunho(edPagamento);
    // Limpar confirmação obsoleta no início de cada tentativa (espelha o
    // walk-in em adicionarWalkIn).
    edicaoOverrideMotivo = null;
    salvandoEdicao = true;
    try {
      // Sempre manda primeiro sem force (a checkbox "Forçar" saiu, lancamento-almoco D2):
      // um 409 com `estouros` abre a confirmação única; `force` (o parâmetro) vem do
      // OverrideConfirm e reenvia o MESMO corpo. `caixa: true` é a exceção E (no período de
      // reservas o Caixa não checa carne/vegana); a fase do gate é decidida no servidor.
      await api.updateReserva(evento.id, id, {
        items: edItems,
        productItems: edProductItems,
        extraCharge: edExtra,
        force,
        caixa: true,
        pessoaId: patchPessoaId(edPessoaIdOriginal, edPessoaId),
        anotacao: edAnotacao,
        ...(pagamentos.length > 0 ? { payments: pagamentos } : {}),
      });
      snackbarStore.show({
        text:
          pagamentos.length > 0
            ? "Reserva atualizada e pagamento registrado."
            : "Reserva atualizada.",
        severity: "info",
      });
      fecharExpansao();
    } catch (e: unknown) {
      const err = e as {
        status?: number;
        message?: string;
        estouros?: Estouro[];
      };
      // Só o 409 COM `estouros` é confirmável (D2); qualquer outro 409 (ex.: janela de 90
      // dias) e os demais erros vão para o snackbar — nunca se oferece confirmar o que não
      // tem saída.
      if (
        err.status === 409 &&
        !force &&
        err.estouros &&
        err.estouros.length > 0
      ) {
        edicaoOverrideMotivo = err.message ?? "";
      } else {
        snackbarStore.show({ text: (e as Error).message, severity: "error" });
      }
    } finally {
      salvandoEdicao = false;
    }
  }

  // ─── Walk-in: adicionar novo pedido ──────────────────────────────────────

  function resetWalkIn(): void {
    wiNome = "";
    wiContato = "";
    wiPessoaId = "";
    wiAnotacao = "";
    wiPagamento = { ...RASCUNHO_PAGAMENTO_VAZIO };
    wiItems = [];
    wiProductItems = [];
    wiExtra = 0;
    expansao = null;
  }

  async function adicionarWalkIn(force = false): Promise<void> {
    if (!evento || salvandoWalkIn) return;
    // Walk-in SEM pessoa é válido (lancamento-almoco D1): vira reserva anônima. Para não
    // criar anônimo por engano, recusa quando o operador digitou algo no picker (nome OU
    // contato — telefone e @usuário vão para `contact` com `name` vazio) sem escolher
    // ninguém. O PessoaPicker zera wiPessoaId sempre que se digita em vez de selecionar.
    if (textoSemPessoaEscolhida(wiPessoaId, wiNome, wiContato)) {
      snackbarStore.show({
        text: "Escolha a pessoa na lista ou apague o que foi digitado para registrar sem pessoa.",
        severity: "error",
      });
      if (expansao?.tipo !== "walkin") tentarAbrir({ tipo: "walkin" });
      return;
    }
    if (wiItems.length === 0 && wiProductItems.length === 0) {
      snackbarStore.show({
        text: "Adicione ao menos um prato ou produto.",
        severity: "error",
      });
      return;
    }
    if (!rascunhoPagamentoValido(wiPagamento)) {
      snackbarStore.show({
        text: "Confira o valor do pagamento.",
        severity: "error",
      });
      // O "Adicionar" mora na linha recolhida: abre a expansão para o campo citado ficar à
      // vista (Critic R3-N1).
      if (expansao?.tipo !== "walkin") tentarAbrir({ tipo: "walkin" });
      return;
    }
    const pagamentos = pagamentosDoRascunho(wiPagamento);
    walkInOverrideMotivo = null;
    salvandoWalkIn = true;
    try {
      // walkIn: true → backend cria a reserva já presente (checkedInAt = agora).
      // Não aplicar patch manual — o snapshot insere a nova linha ao vivo.
      await api.createReserva(evento.id, {
        items: wiItems,
        productItems: wiProductItems,
        extraCharge: wiExtra,
        force,
        walkIn: true,
        // Anônimo: pessoaId nem vai no corpo.
        ...(wiPessoaId !== "" ? { pessoaId: wiPessoaId } : {}),
        anotacao: wiAnotacao,
        ...(pagamentos.length > 0 ? { payments: pagamentos } : {}),
      });
      snackbarStore.show({
        text:
          pagamentos.length > 0
            ? "Pedido walk-in adicionado e pagamento registrado."
            : "Pedido walk-in adicionado.",
        severity: "info",
      });
      resetWalkIn();
    } catch (e: unknown) {
      const err = e as {
        status?: number;
        message?: string;
        estouros?: Estouro[];
      };
      if (
        err.status === 409 &&
        !force &&
        err.estouros &&
        err.estouros.length > 0
      ) {
        walkInOverrideMotivo = err.message ?? "";
      } else {
        snackbarStore.show({ text: (e as Error).message, severity: "error" });
      }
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

  function formatMetodos(r: Linha): string[] {
    return paymentMethods(r);
  }
</script>

<section class="page">
  <PageHeader title="Caixa" backHref="/almoco" backLabel="Almoço Fraterno">
    {#if evento}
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
    <!-- Abre a folha de preparo de takeout do evento selecionado em nova aba
         (página standalone print-focused; âncora não-bloqueada por popup).
         Sem eventoId (estados vazios), sem ?evento: a folha cai no padrão. -->
    <a
      class="folha-link"
      href={eventoId
        ? `/almoco/folha-takeout?evento=${encodeURIComponent(eventoId)}`
        : "/almoco/folha-takeout"}
      target="_blank"
      rel="noopener"
    >
      <span class="material-symbols-outlined" aria-hidden="true">print</span>
      Folha de takeout
    </a>
    <!-- Relatório financeiro (conferência pós-evento) em nova aba, no evento
         selecionado. Sem eventoId, sem ?evento: o relatório usa o padrão dele
         (evento mais recente com data <= hoje). -->
    <a
      class="folha-link"
      href={eventoId
        ? `/almoco/relatorio-financeiro?evento=${encodeURIComponent(eventoId)}`
        : "/almoco/relatorio-financeiro"}
      target="_blank"
      rel="noopener"
    >
      <span class="material-symbols-outlined" aria-hidden="true"
        >receipt_long</span
      >
      Relatório financeiro
    </a>
  </PageHeader>

  <!-- Seletor fora do {#if carregando}: fica visível durante a carga de um
       evento novo. -->
  <div class="seletor-faixa">
    <SeletorEvento
      {opcoes}
      selecionadoId={eventoId}
      {aviso}
      disabled={salvandoEdicao ||
        salvandoWalkIn ||
        emAndamento.size > 0 ||
        fundoSalvando ||
        comprasSalvando}
      onescolher={escolherEvento}
    />
  </div>

  <!-- Erro do listener — escape manual (frontend-svelte.md §6) -->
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
    <EmptyState icon="point_of_sale" title={MSG_SEM_EVENTOS} />
  {:else if estadoSelecao === "nao-encontrado"}
    <EmptyState icon="event_busy" title={MSG_EVENTO_NAO_ENCONTRADO} />
  {:else if carregando}
    <LoadingFeedback variant="spinner" label="Carregando dados da caixa…" />
  {:else if !evento}
    <EmptyState icon="event_busy" title={MSG_EVENTO_NAO_ENCONTRADO} />
  {:else}
    {#key eventoId}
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
              class:filtro-btn--ativo={statusFiltro === f.valor &&
                !busca.trim()}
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
                  aria-label="Ordenar por chegada ou retirada"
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
              {@const metodos = formatMetodos(r)}
              {@const pagoCents = totalPago(r)}
              {@const expandidoEdicao =
                expansao?.tipo === "edicao" && expansao.id === r.id}
              {@const expandidoPagamento =
                expansao?.tipo === "pagamento" && expansao.id === r.id}
              {@const expandidoRemocao =
                expansao?.tipo === "remocao" && expansao.id === r.id}
              <tr
                class="tr"
                class:tr--expandido={expandidoEdicao ||
                  expandidoPagamento ||
                  expandidoRemocao}
              >
                <!-- Nome -->
                <td class="td td-nome">
                  {#if r.anonimo}
                    <!-- Walk-in anônimo (D1): sem nome — idade relativa no lugar -->
                    <span class="nome-text nome-anonimo"
                      >{idadeRelativa(r.createdAt, agora)}</span
                    >
                  {:else}
                    <span class="nome-text">{r.name}</span>
                  {/if}
                  {#if r.contact}
                    {@const link = contactLink(r.contact)}
                    {#if link}
                      <a
                        class="contato-text contato-link"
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
                      <span class="contato-text"
                        >{formatarContato(r.contact)}</span
                      >
                    {/if}
                  {/if}
                  <!-- Anotação da reserva (D8): uma linha com reticências; o
                       title mostra o texto inteiro, com as quebras. A expansão
                       de edição mostra o campo completo. Texto puro, sem {@html}. -->
                  {#if r.anotacao}
                    <span class="anotacao-linha" title={r.anotacao}
                      >{r.anotacao}</span
                    >
                  {/if}
                </td>

                <!-- Chegou? — controle de check-in em toda reserva; checked_in_at
                   passa a significar chegada presencial OU retirada de take-out
                   (revertido de "checkbox só para dine-in, traço para só-takeout"
                   em 2026-09-04, caixa-checkin-takeout/AD-050) -->
                <td class="td td-chegou">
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
                </td>

                <!-- Resumo de itens -->
                <td class="td td-itens">
                  <!-- Lista completa (D7): cada item num span que quebra linha, sem corte -->
                  <div class="itens-lista">
                    {#each resumoItensCaixa(r) as item, i (i)}
                      <span class="itens-text">{item}</span>
                    {/each}
                  </div>
                </td>

                <!-- A pagar -->
                <td class="td td-apagar">
                  {#if estado === "doação"}
                    <span class="apagar-valor apagar-valor--doação"
                      >Doação: {formatCAD(-r.aPagar)}</span
                    >
                  {:else}
                    {@const pago = estado !== "devendo"}
                    {@const parcial = estado === "devendo" && pagoCents > 0}
                    <PaymentBadge
                      {pago}
                      {parcial}
                      saldo={r.aPagar}
                      total={pagoCents + r.aPagar}
                    />
                  {/if}
                  {#if pagoCents > 0}
                    <span class="pago-valor">Pago {formatCAD(pagoCents)}</span>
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
                      onclick={() =>
                        tentarAbrir({ tipo: "pagamento", id: r.id })}
                    >
                      <span class="material-symbols-outlined" aria-hidden="true"
                        >{expandidoPagamento ? "close" : "point_of_sale"}</span
                      >
                    </button>
                    <button
                      type="button"
                      class="btn-icone btn-icone--remover"
                      aria-label={expandidoRemocao
                        ? "Fechar remoção"
                        : "Remover reserva"}
                      disabled={emAndamento.has(r.id)}
                      onclick={() => tentarAbrir({ tipo: "remocao", id: r.id })}
                    >
                      <span class="material-symbols-outlined" aria-hidden="true"
                        >{expandidoRemocao ? "close" : "delete"}</span
                      >
                    </button>
                    <button
                      type="button"
                      class="btn-icone"
                      aria-label="Dividir reserva"
                      disabled={emAndamento.has(r.id)}
                      onclick={() =>
                        goto(
                          `/almoco/eventos/${eventoId}/reservas/${r.id}/dividir?de=caixa`,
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
                    <!-- Nome/contato saíram (P11) — identidade é resolvida a
                       partir da Pessoa vinculada, dentro do próprio
                       VinculoPessoaControl (correção inline substitui os
                       inputs que existiam aqui). onIdentidadeCorrigida
                       regrava a entrada do cache na hora — sem isso, a
                       própria célula "Nome" desta linha ficaria mostrando o
                       valor antigo até um refresh. -->
                    <VinculoPessoaControl
                      bind:pessoaId={edPessoaId}
                      pessoaIdPersistido={edPessoaIdOriginal}
                      onIdentidadeCorrigida={(id, ident) =>
                        (identidades = { ...identidades, [id]: ident })}
                    />
                    <AnotacaoField bind:value={edAnotacao} />
                    <ReservaItemsEditor
                      bind:items={edItems}
                      bind:productItems={edProductItems}
                      bind:extraCharge={edExtra}
                      {produtos}
                      {evento}
                    >
                      <!-- Rodapé injetado na coluna do resumo: o A pagar oficial
                         (desconta pagamentos) e as ações moram sob o total -->
                      {#snippet rodape()}
                        <div class="edicao-footer">
                          <span class="edicao-apagar">
                            A pagar: <strong>{formatCAD(edAPagar)}</strong>
                          </span>
                          <PaymentForm
                            mostrarBotao={false}
                            disabled={salvandoEdicao}
                            bind:rascunho={edPagamento}
                          />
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
                              onclick={() => salvarEdicao(false)}
                              disabled={salvandoEdicao}
                            >
                              {salvandoEdicao ? "Salvando…" : "Salvar"}
                            </Button>
                          </div>
                        </div>
                      {/snippet}
                    </ReservaItemsEditor>
                    {#if edicaoOverrideMotivo}
                      <OverrideConfirm
                        motivo={edicaoOverrideMotivo}
                        titulo="Confirmar mesmo assim?"
                        pergunta=""
                        rotuloConfirmar="Confirmar e salvar"
                        disabled={salvandoEdicao}
                        onconfirm={() => salvarEdicao(true)}
                        oncancel={() => (edicaoOverrideMotivo = null)}
                      />
                    {/if}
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

              <!-- Linha de confirmação de remoção (D4) -->
              {#if expandidoRemocao}
                <tr
                  class="tr-pagamento"
                  bind:this={expansaoEl}
                  class:expansao--destacar={destacarExpansao}
                >
                  <td colspan="6" class="td-pagamento">
                    <RemoverReservaConfirm
                      rotulo={r.anonimo ? ROTULO_ANONIMO.toLowerCase() : r.name}
                      avisos={avisosRemocao(r)}
                      disabled={emAndamento.has(r.id)}
                      onconfirm={() => onRemover(r)}
                      oncancel={fecharExpansao}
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
            <tr class="tr tr-walkin" bind:this={walkinRowEl}>
              <!-- Nome: botão/rótulo que expande o editor (o PessoaPicker mora lá — D3) -->
              <td class="td td-nome">
                <button
                  type="button"
                  class="walkin-nome-btn"
                  onclick={() => tentarAbrir({ tipo: "walkin" })}
                  aria-expanded={expansao?.tipo === "walkin"}
                >
                  {wiNome || "+ Novo pedido"}
                </button>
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
                  <span class="itens-lista">
                    {#each wiResumo as item, i (i)}
                      <span class="itens-text">{item}</span>
                    {:else}
                      Sem itens
                    {/each}
                  </span>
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
                    disabled={salvandoWalkIn ||
                      (wiItems.length === 0 && wiProductItems.length === 0)}
                    onclick={() => adicionarWalkIn(false)}
                  >
                    {salvandoWalkIn ? "..." : "Adicionar"}
                  </Button>
                </div>
              </td>
            </tr>

            <!-- Override do warning D6 (pessoaId duplicado) — visível independente
               do estado de expansão, mesmo padrão da tela "nova reserva" -->
            {#if walkInOverrideMotivo}
              <tr class="tr-walkin-override">
                <td colspan="6" class="td-pagamento">
                  <OverrideConfirm
                    motivo={walkInOverrideMotivo}
                    titulo="Confirmar mesmo assim?"
                    pergunta=""
                    rotuloConfirmar="Confirmar e salvar"
                    disabled={salvandoWalkIn}
                    onconfirm={() => adicionarWalkIn(true)}
                    oncancel={() => (walkInOverrideMotivo = null)}
                  />
                </td>
              </tr>
            {/if}

            <!-- Editor de itens do walk-in (expandido) — montar/desmontar via {#if} (R2-B2) -->
            {#if expansao?.tipo === "walkin"}
              <tr
                class="tr-pagamento"
                bind:this={expansaoEl}
                class:expansao--destacar={destacarExpansao}
              >
                <td colspan="6" class="td-pagamento">
                  <!-- name/contact viram rascunho de CRIAÇÃO de Pessoa (P11) —
                     não são mais campos da reserva; wiNome continua servindo
                     de rótulo do botão que abre este editor. -->
                  <PessoaPicker
                    bind:name={wiNome}
                    bind:contact={wiContato}
                    bind:pessoaId={wiPessoaId}
                    contactLabel="Telefone ou usuário do WhatsApp (opcional)"
                    requireVinculo
                  />
                  <AnotacaoField bind:value={wiAnotacao} />
                  <ReservaItemsEditor
                    bind:items={wiItems}
                    bind:productItems={wiProductItems}
                    bind:extraCharge={wiExtra}
                    {produtos}
                    {evento}
                  />
                  <!-- Pagamento junto (D3): modo embutido, rascunho no Caixa -->
                  <PaymentForm
                    mostrarBotao={false}
                    disabled={salvandoWalkIn}
                    bind:rascunho={wiPagamento}
                  />
                </td>
              </tr>
            {/if}
          </tbody>
        </table>
      </div>

      <!-- Compras de emergência (D5): acima do fundo, no mesmo {#key} (remonta por evento) -->
      <div class="fundo-caixa-wrapper" bind:this={comprasEl}>
        <ComprasEmergenciaPanel
          eventoId={evento.id}
          {compras}
          bind:sujo={comprasSujo}
          bind:salvando={comprasSalvando}
        />
      </div>

      <!-- Painel de Fundo de Caixa — BR-CXA-012..017 -->
      <div class="fundo-caixa-wrapper" bind:this={fundoEl}>
        <FundoCaixaPanel
          eventoId={evento.id}
          {evento}
          {somaDinheiroCents}
          {somaComprasCents}
          bind:sujo={fundoSujo}
          bind:salvando={fundoSalvando}
        />
      </div>
    {/key}
  {/if}
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  /* ─── Cabeçalho ─────────────────────────────────────────────────────────── */
  .seletor-faixa {
    display: flex;
    width: 100%;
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
  .folha-link + .folha-link {
    margin-left: 0;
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
  /* Uma linha com reticências (D8). max-width explícito: numa <td> de
     table-layout auto, nowrap sem teto faria a coluna crescer em vez de cortar
     (Risco 5). O teto tem de ser absoluto: com `min(100%, 28ch)` o percentual
     é ignorado no cálculo intrínseco da tabela e a coluna chegou a 2000px. */
  .anotacao-linha {
    display: block;
    max-width: 28ch;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font: var(--m3-body-small);
    font-style: italic;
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
  /* Lista completa (D7): itens que quebram linha, sem ellipsis nem corte. */
  .itens-lista {
    display: flex;
    flex-wrap: wrap;
    gap: 0.15rem 0.5rem;
  }
  .itens-text {
    color: var(--m3c-on-surface-variant);
    overflow-wrap: anywhere;
  }
  .pago-valor {
    display: block;
    font: var(--m3-body-small);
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
  .btn-icone--remover {
    color: var(--m3c-error);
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
  /* Vive na coluna do resumo do ReservaItemsEditor (snippet rodape) —
     empilhado, com o A pagar líquido em destaque logo abaixo do total */
  .edicao-footer {
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
    margin-top: 0.75rem;
    padding-top: 0.75rem;
    border-top: 1px solid var(--m3c-outline-variant);
  }
  .edicao-apagar {
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .edicao-apagar strong {
    font-size: 1.15rem;
    font-variant-numeric: tabular-nums;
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
  .walkin-presente {
    color: var(--m3c-primary);
    font-weight: 600;
  }
  .walkin-itens-btn,
  .walkin-nome-btn {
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
  .walkin-nome-btn {
    color: var(--m3c-on-surface);
    font-weight: 500;
  }
</style>
