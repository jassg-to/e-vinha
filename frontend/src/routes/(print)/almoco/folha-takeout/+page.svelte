<script lang="ts">
  // Folha de preparo de takeout — página standalone print-focused (sem AppBar).
  // Carga única (instantâneo de início de dia, não onSnapshot); o botão Atualizar
  // re-busca. O evento vem do seletor / ?evento= e, sem indicação, é o evento
  // padrão (o mais próximo de hoje — regra única de $lib/eventoSelecao, igual a
  // Caixa, Cozinha e Reservas). Molde do relatório financeiro: ?evento= lido
  // uma vez no mount; daí em diante a fonte da verdade é o estado `eventoId`
  // (replaceState não atualiza page.url) e `seq` descarta respostas obsoletas.
  //
  // P11: passa a usar api.listReservas em vez de ler o Firestore direto — o
  // backend já entrega name/contact resolvidos na listagem (join com
  // pessoas/{id}), e a folha, sendo carga única, não paga custo de realtime
  // por isso (Analyst.md, edge case "Folha de takeout impressa").
  import { onMount } from "svelte";
  import { replaceState } from "$app/navigation";
  import { api } from "$lib/api";
  import { formatarContato } from "$lib/contato";
  import { tituloAba } from "$lib/ambiente";
  import type { Evento, Reserva } from "$lib/types";
  import { todayTorontoISO, formatDateBR } from "$lib/format";
  import SeletorEvento from "$lib/components/SeletorEvento.svelte";
  import {
    MSG_EVENTO_NAO_ENCONTRADO,
    MSG_SEM_EVENTOS,
    opcoesSeletor,
    resolverSelecao,
    textoAvisoNaoPadrao,
  } from "$lib/eventoSelecao";
  import {
    totaisMarmita,
    linhasFolha,
    type TotaisMarmita,
    type LinhaFolha,
  } from "$lib/folhaTakeout";

  let eventos = $state<Evento[]>([]);
  let eventoId = $state<string | null>(null);
  let padrao = $state<Evento | null>(null);
  let hoje = $state(todayTorontoISO());
  let reservas = $state<Reserva[]>([]);
  let carregando = $state(true);
  let erro = $state(false);

  // Descarta respostas obsoletas (troca rápida no seletor ou Atualizar no meio).
  let seq = 0;
  // Só a primeira carga resolve o padrão; depois vale o estado.
  let primeiraCarga = true;

  // O evento exibido sai sempre da lista (null se o id não existe mais).
  let evento = $derived(eventos.find((e) => e.id === eventoId) ?? null);
  let opcoes = $derived(opcoesSeletor(eventos, hoje, evento?.id ?? null));
  let aviso = $derived(textoAvisoNaoPadrao(evento, padrao));

  // 5 linhas em branco para pedidos aceitos no dia (CXA-011).
  const linhasBranco: number[] = Array.from({ length: 5 }, (_, i) => i);

  let totais = $derived<TotaisMarmita>(totaisMarmita(reservas));
  let linhas = $derived<LinhaFolha[]>(linhasFolha(reservas));

  async function carregar(): Promise<void> {
    const minha = ++seq;
    carregando = true;
    erro = false;
    try {
      const lista = await api.listEventos();
      if (minha !== seq) return;
      const hojeAgora = todayTorontoISO();
      let padraoNovo = padrao;
      if (primeiraCarga) {
        primeiraCarga = false;
        const sel = resolverSelecao(lista, hojeAgora, eventoId);
        if (sel.estado === "ok") {
          eventoId = sel.evento.id;
          padraoNovo = sel.padrao;
        } else if (sel.estado === "nao-encontrado") {
          // Mantém o id da URL: `evento` fica null e a tela pede a escolha.
          padraoNovo = sel.padrao;
        }
      }
      const alvo = lista.find((e) => e.id === eventoId) ?? null;
      const rs = alvo ? await api.listReservas(alvo.id) : [];
      if (minha !== seq) return;
      hoje = hojeAgora;
      padrao = padraoNovo;
      eventos = lista;
      reservas = rs;
    } catch {
      if (minha !== seq) return;
      erro = true;
    } finally {
      if (minha === seq) carregando = false;
    }
  }

  // onescolher do seletor: troca via estado + replaceState (só no handler).
  function escolherEvento(id: string): void {
    if (id === "" || id === eventoId) return;
    eventoId = id;
    replaceState(`?evento=${encodeURIComponent(id)}`, {});
    reservas = [];
    void carregar();
  }

  function imprimir(): void {
    window.print();
  }

  function fechar(): void {
    window.close();
  }

  onMount(() => {
    eventoId =
      new URLSearchParams(window.location.search).get("evento") || null;
    void carregar();
  });
</script>

<svelte:head>
  <title>{tituloAba("Folha de takeout")}</title>
</svelte:head>

<!-- Toolbar sempre renderizada (fora do {#if carregando}): o seletor não
     desmonta a cada troca/Atualizar. Some na impressão — o aviso, que mora
     dentro do SeletorEvento, vai junto (S5). -->
<div class="toolbar">
  <div class="seletor-wrap">
    <SeletorEvento
      {opcoes}
      selecionadoId={evento?.id ?? null}
      {aviso}
      onescolher={escolherEvento}
    />
  </div>
  <button type="button" onclick={carregar}>Atualizar</button>
  <button type="button" onclick={imprimir}>Imprimir</button>
  <button type="button" onclick={fechar}>Fechar</button>
</div>

{#if carregando}
  <p class="status">Carregando…</p>
{:else if erro}
  <p class="status">Não foi possível carregar a folha. Tente Atualizar.</p>
{:else if eventos.length === 0}
  <p class="status">{MSG_SEM_EVENTOS}</p>
{:else if !evento}
  <p class="status">{MSG_EVENTO_NAO_ENCONTRADO}</p>
{:else}
  <header class="folha-head">
    <h1>Folha de preparo de takeout</h1>
    <p class="data">{formatDateBR(evento.date)}</p>
  </header>

  <table>
    <thead>
      <tr>
        <th class="col-nome">Nome</th>
        <th class="col-telefone">Contato</th>
        <!-- Totais por tipo inline no cabeçalho (BR-ALM-CXA-008). -->
        <th>Tradicional <span class="qtd">×{totais.tradicional}</span></th>
        <th>Simples <span class="qtd">×{totais.simples}</span></th>
        <th>Vegana <span class="qtd">×{totais.vegana}</span></th>
      </tr>
    </thead>
    <tbody>
      {#each linhas as linha (linha.id)}
        <tr>
          <td class="col-nome"
            >{linha.name}{#if linha.anotacao}<span class="anotacao"
                >{linha.anotacao}</span
              >{/if}</td
          >
          <td class="col-telefone">{formatarContato(linha.contact)}</td>
          <td>{linha.tradicional}</td>
          <td>{linha.simples}</td>
          <td>{linha.vegana}</td>
        </tr>
      {/each}
      {#each linhasBranco as i (i)}
        <tr class="branco">
          <!-- &nbsp; dá a mesma altura de linha das linhas preenchidas -->
          <td class="col-nome">&nbsp;</td>
          <td class="col-telefone">&nbsp;</td>
          <td>&nbsp;</td>
          <td>&nbsp;</td>
          <td>&nbsp;</td>
        </tr>
      {/each}
    </tbody>
  </table>
{/if}

<style>
  .status {
    padding: 2rem;
    text-align: center;
    color: var(--m3c-on-surface-variant);
    font: var(--m3-body-large);
  }

  .toolbar {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: 0.5rem;
    padding: 1rem;
  }
  .seletor-wrap {
    flex: 1 1 18rem;
  }
  .toolbar button {
    min-height: 40px;
    padding: 0 1.25rem;
    border: 1px solid var(--m3c-outline);
    border-radius: var(--m3-shape-full);
    background: transparent;
    color: var(--m3c-primary);
    font: var(--m3-label-large);
    cursor: pointer;
  }

  .folha-head {
    padding: 0 1rem;
  }
  .folha-head h1 {
    margin: 0;
    font: var(--m3-headline-small);
  }
  .data {
    margin: 0.25rem 0 0.75rem;
    font: var(--m3-title-medium);
  }
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th,
  td {
    border: 1px solid var(--m3c-outline);
    padding: 0.5rem;
    text-align: left;
    vertical-align: top;
  }
  .col-nome {
    width: 32%;
  }
  .col-telefone {
    width: 18%;
    white-space: nowrap;
  }
  .qtd {
    font-weight: 700;
    white-space: nowrap;
  }
  /* Anotação da reserva sob o nome (D8): bloco, menor e em itálico, com as
     quebras de linha. Texto puro (interpolação, sem {@html}). */
  .anotacao {
    display: block;
    font-size: 0.85em;
    font-style: italic;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  /* A linha com anotação fica mais alta; não deixar a página quebrar no meio. */
  tr {
    break-inside: avoid;
  }

  @media print {
    .toolbar {
      display: none;
    }
    th,
    td {
      border-color: #000;
    }
  }
</style>
