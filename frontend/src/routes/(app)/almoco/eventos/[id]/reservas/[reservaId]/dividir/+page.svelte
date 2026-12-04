<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";
  import { Button } from "m3-svelte";
  import { api, type Reserva, type Evento } from "$lib/api";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import { formatCAD } from "$lib/format";
  import { snackbarStore } from "$lib/stores/snackbar";
  import PessoaPicker from "$lib/components/pessoas/PessoaPicker.svelte";
  import AnotacaoField from "$lib/components/AnotacaoField.svelte";
  import { textoSemPessoaEscolhida } from "$lib/vinculo";
  import {
    computeAPagar,
    aggregatePaymentsByMethod,
    suggestPaymentSplit,
    isDivisible,
    rotulosDivisao,
    type LadoDivisao,
    type SplitSideState,
  } from "$lib/split";

  const eventoId = $page.params.id ?? "";
  const reservaId = $page.params.reservaId ?? "";
  const deCaixa = $page.url.searchParams.get("de") === "caixa";
  // Destino de voltar/cancelar conforme a origem da navegação (bug G2-7).
  // Do Caixa, volta no mesmo evento (?evento — almoco-seletor-evento).
  const voltarHref = deCaixa
    ? `/almoco/caixa?evento=${encodeURIComponent(eventoId)}`
    : `/almoco/eventos/${eventoId}/reservas`;

  // Ordem das colunas e textos (D8): pelo Caixa, "Agora" (nova) à esquerda e "Depois" (original).
  const rotulos = rotulosDivisao(deCaixa);

  let reserva = $state<Reserva | null>(null);
  // Original anônima (walk-in sem pessoa, D1): lado sem pessoa nasce anônimo; as guardas de
  // pessoa obrigatória (e o `required` dos pickers) só valem para original NÃO anônima.
  const anonima = $derived(reserva?.anonimo === true);
  let evento = $state<Evento | null>(null);
  let loaded = $state(false);
  let submitting = $state(false);

  // Nomes e contatos (default = original, editáveis — RSV-022)
  let leftName = $state("");
  let leftContact = $state("");
  let rightName = $state("");
  let rightContact = $state("");
  // Vínculo com o catálogo (catalogo-pessoas-almoco); "" = sem vínculo.
  // Cada lado inicia igual ao pessoaId da reserva original e desvincula ao
  // editar (nativo do PessoaPicker) — payload é autoritativo (D7-split).
  let leftPessoaId = $state("");
  let rightPessoaId = $state("");
  // Anotação por lado (D3/D7): os dois lados nascem com a anotação da original
  // (a herança mora aqui, na tela) e são editáveis; o servidor trata cada lado
  // como autoritativo, sem herdar.
  let leftAnotacao = $state("");
  let rightAnotacao = $state("");

  // Para cada item: quanto vai para a direita (esquerda = orig - right)
  // key = type + "|" + categoria
  let rightItemQty = $state<Record<string, number>>({});
  // Para cada product item: quanto vai para a direita
  // key = produtoId
  let rightProdQty = $state<Record<string, number>>({});
  // ExtraCharge: quanto vai para a direita
  let rightExtra = $state(0);
  // Pagamentos: quanto de cada método vai para a direita
  let rightPayAmt = $state<Record<string, number>>({});

  onMount(async () => {
    try {
      const [lista, eventos] = await Promise.all([
        api.listReservas(eventoId),
        api.listEventos(),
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
      const ev = eventos.find((e) => e.id === eventoId) ?? null;
      if (!ev) {
        snackbarStore.show({
          text: "Evento não encontrado.",
          severity: "error",
        });
        goto(`/almoco/eventos/${eventoId}/reservas`);
        return;
      }
      reserva = found;
      evento = ev;

      // Inicializar nomes e contatos com os valores originais
      leftName = found.name;
      leftContact = found.contact;
      rightName = found.name;
      rightContact = found.contact;
      leftPessoaId = found.pessoaId ?? "";
      rightPessoaId = found.pessoaId ?? "";
      leftAnotacao = found.anotacao;
      rightAnotacao = found.anotacao;

      // Tudo começa na esquerda, direita=0
      const iqt: Record<string, number> = {};
      for (const item of found.items) {
        iqt[item.type + "|" + item.categoria] = 0;
      }
      rightItemQty = iqt;

      const pqt: Record<string, number> = {};
      for (const pi of found.productItems) {
        pqt[pi.produtoId] = 0;
      }
      rightProdQty = pqt;

      rightExtra = 0;

      // Pagamentos: inicializar com sugestão baseada em aPagar=0 da direita
      // (caixa vê sugestão inicial e pode editar)
      const origAgg = aggregatePaymentsByMethod(found.payments);
      const initRight = suggestPaymentSplit(found.payments, 0);
      const pay: Record<string, number> = {};
      for (const m of Object.keys(origAgg)) {
        pay[m] = initRight[m] ?? 0;
      }
      rightPayAmt = pay;

      loaded = true;
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  });

  // ─── Estado derivado ────────────────────────────────────────────────────────

  /** Pagamentos agregados por método da reserva original. */
  const origPayAgg = $derived(
    reserva
      ? aggregatePaymentsByMethod(reserva.payments)
      : ({} as Record<string, number>),
  );

  /** Métodos de pagamento presentes na reserva original. */
  const payMethods = $derived(Object.keys(origPayAgg));

  /** SplitSideState para computeAPagar (esquerda). */
  const leftSide = $derived(
    reserva
      ? ({
          name: leftName,
          contact: leftContact,
          items: reserva.items.map((item) => {
            const key = item.type + "|" + item.categoria;
            const rq = Number(rightItemQty[key] ?? 0);
            const lq = item.quantidade - rq;
            return {
              type: item.type,
              categoria: item.categoria,
              quantidade: lq,
            };
          }),
          productItems: reserva.productItems.map((pi) => {
            const rq = Number(rightProdQty[pi.produtoId] ?? 0);
            const lq = pi.quantity - rq;
            return {
              produtoId: pi.produtoId,
              name: pi.name,
              price: pi.price,
              quantity: lq,
            };
          }),
          extraCharge: reserva.extraCharge - Number(rightExtra),
          payments: payMethods.map((m) => ({
            method: m,
            amount: (origPayAgg[m] ?? 0) - Number(rightPayAmt[m] ?? 0),
          })),
        } satisfies SplitSideState)
      : null,
  );

  /** SplitSideState para computeAPagar (direita). */
  const rightSide = $derived(
    reserva
      ? ({
          name: rightName,
          contact: rightContact,
          items: reserva.items.map((item) => ({
            type: item.type,
            categoria: item.categoria,
            quantidade: Number(
              rightItemQty[item.type + "|" + item.categoria] ?? 0,
            ),
          })),
          productItems: reserva.productItems.map((pi) => ({
            produtoId: pi.produtoId,
            name: pi.name,
            price: pi.price,
            quantity: Number(rightProdQty[pi.produtoId] ?? 0),
          })),
          extraCharge: Number(rightExtra),
          payments: payMethods.map((m) => ({
            method: m,
            amount: Number(rightPayAmt[m] ?? 0),
          })),
        } satisfies SplitSideState)
      : null,
  );

  /** aPagar de cada lado em tempo real. */
  const aPagarLeft = $derived(
    leftSide && evento ? computeAPagar(leftSide, evento) : 0,
  );
  const aPagarRight = $derived(
    rightSide && evento ? computeAPagar(rightSide, evento) : 0,
  );

  /** Efetividade de cada lado (RSV-020). */
  function isEffective(side: SplitSideState): boolean {
    if (side.items.some((i) => i.quantidade > 0)) return true;
    if (side.productItems.some((pi) => pi.quantity > 0)) return true;
    if (side.extraCharge > 0) return true;
    return false;
  }

  const leftEffective = $derived(leftSide ? isEffective(leftSide) : false);
  const rightEffective = $derived(rightSide ? isEffective(rightSide) : false);

  /** Divisível? */
  const divisivel = $derived(reserva ? isDivisible(reserva) : true);

  /** Botão "Confirmar divisão" habilitado quando ambos os lados são efetivos,
   * têm vínculo resolvido (P11 — vínculo obrigatório) e não submetendo. */
  const podeConfirmar = $derived(
    !submitting &&
      leftEffective &&
      rightEffective &&
      divisivel &&
      (anonima || (leftPessoaId !== "" && rightPessoaId !== "")),
  );

  // ─── Handlers ───────────────────────────────────────────────────────────────

  /** Aplica sugestão de pagamentos baseada no aPagar atual da direita. */
  function aplicarSugestao(): void {
    if (!reserva) return;
    const suggestion = suggestPaymentSplit(reserva.payments, aPagarRight);
    const updated: Record<string, number> = {};
    for (const m of payMethods) {
      updated[m] = suggestion[m] ?? 0;
    }
    rightPayAmt = updated;
  }

  async function onConfirmar(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (!reserva || !leftSide || !rightSide) return;
    // Guarda manual (defesa em profundidade — P11, vínculo obrigatório): o
    // botão já fica disabled sem vínculo nos dois lados, mas o PessoaPicker
    // zera o pessoaId daquele lado sempre que o operador digita em vez de
    // selecionar, então o estado inválido é alcançável a qualquer momento.
    // Sem esta guarda, o backend HERDARIA o pessoaId da original para o lado
    // que ficou vazio — atribuindo o pedido à pessoa errada, sem erro nenhum
    // (Architect.md §Abordagem 8).
    if (!anonima && (leftPessoaId === "" || rightPessoaId === "")) {
      snackbarStore.show({
        text: "Selecione ou crie uma pessoa nos dois lados antes de dividir.",
        severity: "error",
      });
      return;
    }
    // Original anônima: lado vazio = anônimo; mas texto no picker sem pessoa escolhida
    // é recusado (mesma razão do walk-in do Caixa, Critic R2-W1).
    if (
      anonima &&
      (textoSemPessoaEscolhida(leftPessoaId, leftName, leftContact) ||
        textoSemPessoaEscolhida(rightPessoaId, rightName, rightContact))
    ) {
      snackbarStore.show({
        text: "Escolha a pessoa na lista ou apague o que foi digitado para manter o lado sem pessoa.",
        severity: "error",
      });
      return;
    }
    submitting = true;
    try {
      // Montar payload com items/products/payments filtrados (o backend filtra zeros, mas enviamos o conjunto completo para conservação)
      const payload = {
        left: {
          items: reserva.items.map((item) => ({
            type: item.type,
            categoria: item.categoria,
            quantidade:
              item.quantidade -
              Number(rightItemQty[item.type + "|" + item.categoria] ?? 0),
          })),
          productItems: reserva.productItems.map((pi) => ({
            produtoId: pi.produtoId,
            quantity: pi.quantity - Number(rightProdQty[pi.produtoId] ?? 0),
          })),
          extraCharge: reserva.extraCharge - Number(rightExtra),
          payments: payMethods.map((m) => ({
            method: m as "dinheiro" | "square" | "etransfer",
            amount: (origPayAgg[m] ?? 0) - Number(rightPayAmt[m] ?? 0),
          })),
          pessoaId: leftPessoaId,
          anotacao: leftAnotacao,
        },
        right: {
          items: reserva.items.map((item) => ({
            type: item.type,
            categoria: item.categoria,
            quantidade: Number(
              rightItemQty[item.type + "|" + item.categoria] ?? 0,
            ),
          })),
          productItems: reserva.productItems.map((pi) => ({
            produtoId: pi.produtoId,
            quantity: Number(rightProdQty[pi.produtoId] ?? 0),
          })),
          extraCharge: Number(rightExtra),
          payments: payMethods.map((m) => ({
            method: m as "dinheiro" | "square" | "etransfer",
            amount: Number(rightPayAmt[m] ?? 0),
          })),
          pessoaId: rightPessoaId,
          anotacao: rightAnotacao,
        },
        checkInNova: deCaixa, // true = nova recebe checkedInAt=agora (BR-RSV-022, divisão pelo caixa)
      } satisfies Parameters<typeof api.splitReserva>[2];

      await api.splitReserva(eventoId, reservaId, payload);
      snackbarStore.show({
        text: "Reserva dividida com sucesso.",
        severity: "info",
      });
      goto(voltarHref);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      submitting = false;
    }
  }
</script>

<section class="page">
  <PageHeader
    title="Dividir reserva"
    backHref={voltarHref}
    backLabel={deCaixa ? "Caixa" : "Reservas"}
  />

  {#if loaded && reserva && evento}
    {#if !divisivel}
      <!-- Estado "Indivisível": reserva não tem substância para dois lados efetivos -->
      <div class="banner banner-erro">
        <span class="material-symbols-outlined" aria-hidden="true">block</span>
        <span>
          <strong>Reserva indivisível.</strong> Não há substância suficiente para
          dois lados efetivos (requer ≥2 unidades, ou 1 unidade + cobrança extra,
          ou cobrança extra ≥ $0,02).
        </span>
      </div>
    {/if}

    <form class="divisao-form" onsubmit={onConfirmar}>
      <!-- Colunas em snippets (D8): a ordem visual vem de rotulosDivisao(deCaixa).ordem — o DOM
           fica na ordem visual (acessível, sem `order` de CSS). O payload não muda: `left` =
           original, `right` = nova. A linha EDITÁVEL de quantidade fica sempre na coluna da
           ESQUERDA: `rótulo lq | [input rq]` fora do Caixa; `rótulo [input rq] | lq` pelo Caixa
           (o input continua editando a quantidade da NOVA). A outra coluna é só leitura. -->
      {#snippet linhaQty(
        label: string,
        lado: LadoDivisao,
        lq: string,
        rq: string,
        input: {
          rq: number;
          max: number;
          aria: string;
          onset: (v: number) => void;
        },
      )}
        {#if rotulos.ordem[0] === lado}
          <div class="item-row">
            <span class="item-label">{label}</span>
            {#if !deCaixa}
              <span class="item-qty">{lq}</span>
              <span class="item-sep">|</span>
            {/if}
            <input
              class="qty-input"
              type="number"
              min="0"
              max={input.max}
              value={input.rq}
              onchange={(e) => {
                const v = Number((e.target as HTMLInputElement).valueAsNumber);
                input.onset(Math.max(0, Math.min(input.max, v || 0)));
              }}
              aria-label={input.aria}
            />
            {#if deCaixa}
              <span class="item-sep">|</span>
              <span class="item-qty">{lq}</span>
            {/if}
          </div>
        {:else}
          <div class="item-row">
            <span class="item-label">{label}</span>
            <span class="item-qty">{lado === "original" ? lq : rq}</span>
          </div>
        {/if}
      {/snippet}

      {#snippet coluna(lado: LadoDivisao)}
        {@const ehOriginal = lado === "original"}
        <div class="coluna">
          <h2 class="coluna-titulo">
            {rotulos.titulo[lado]}
            {#if ehOriginal}
              <span class="coluna-badge">{reserva!.id.slice(0, 6)}…</span>
            {:else}
              <span class="coluna-badge coluna-badge--nova">nova</span>
            {/if}
          </h2>

          <!-- name/contact saíram do payload (P11) — o picker vira só coletor de pessoaId; os
               dois campos seguem como rascunho de criação de Pessoa e alimentam o cálculo local
               de aPagar via SplitSideState (que não muda, R2-N1). Com original ANÔNIMA (D1) o
               `required` não vale (viraria o atributo HTML e o submit seria barrado antes da
               guarda manual); `requireVinculo` fica: é só o aviso visual de "digitou sem escolher". -->
          {#if ehOriginal}
            <PessoaPicker
              bind:name={leftName}
              bind:contact={leftContact}
              bind:pessoaId={leftPessoaId}
              contactLabel="Telefone ou usuário do WhatsApp"
              required={!anonima}
              requireVinculo
            />
            <AnotacaoField
              bind:value={leftAnotacao}
              label={rotulos.anotacao.original}
            />
          {:else}
            <PessoaPicker
              bind:name={rightName}
              bind:contact={rightContact}
              bind:pessoaId={rightPessoaId}
              contactLabel="Telefone ou usuário do WhatsApp"
              required={!anonima}
              requireVinculo
            />
            <AnotacaoField
              bind:value={rightAnotacao}
              label={rotulos.anotacao.nova}
            />
          {/if}

          <!-- Itens de prato -->
          {#if reserva!.items.length > 0}
            <div class="secao">
              <h3 class="secao-titulo">Itens de prato</h3>
              {#each reserva!.items as item (item.type + "|" + item.categoria)}
                {@const key = item.type + "|" + item.categoria}
                {@const rq = Number(rightItemQty[key] ?? 0)}
                {@const lq = item.quantidade - rq}
                {@render linhaQty(
                  `${item.type} (${item.categoria})`,
                  lado,
                  String(lq),
                  String(rq),
                  {
                    rq,
                    max: item.quantidade,
                    aria: `Quantidade de ${item.type} ${item.categoria} ${rotulos.ariaNova}`,
                    onset: (v) =>
                      (rightItemQty = { ...rightItemQty, [key]: v }),
                  },
                )}
              {/each}
            </div>
          {/if}

          <!-- Produtos -->
          {#if reserva!.productItems.length > 0}
            <div class="secao">
              <h3 class="secao-titulo">Produtos</h3>
              {#each reserva!.productItems as pi (pi.produtoId)}
                {@const rq = Number(rightProdQty[pi.produtoId] ?? 0)}
                {@const lq = pi.quantity - rq}
                {@render linhaQty(pi.name, lado, String(lq), String(rq), {
                  rq,
                  max: pi.quantity,
                  aria: `Quantidade de ${pi.name} ${rotulos.ariaNova}`,
                  onset: (v) =>
                    (rightProdQty = { ...rightProdQty, [pi.produtoId]: v }),
                })}
              {/each}
            </div>
          {/if}

          <!-- Cobrança extra -->
          {#if reserva!.extraCharge > 0}
            <div class="secao">
              <h3 class="secao-titulo">Cobrança extra</h3>
              {@render linhaQty(
                "Extra",
                lado,
                formatCAD(reserva!.extraCharge - Number(rightExtra)),
                formatCAD(Number(rightExtra)),
                {
                  rq: Number(rightExtra),
                  max: reserva!.extraCharge,
                  aria: `Cobrança extra ${rotulos.ariaNova} (centavos)`,
                  onset: (v) => (rightExtra = v),
                },
              )}
              {#if rotulos.ordem[0] === lado}
                <p class="hint">Centavos CAD. Máx: {reserva!.extraCharge}.</p>
              {/if}
            </div>
          {/if}

          <p class="apagar">
            A pagar: <strong
              >{formatCAD(ehOriginal ? aPagarLeft : aPagarRight)}</strong
            >
          </p>

          {#if ehOriginal ? !leftEffective : !rightEffective}
            <p class="aviso-inefetivo">{rotulos.avisoSemValor[lado]}</p>
          {/if}
        </div>
      {/snippet}

      <div class="colunas">
        {#each rotulos.ordem as lado (lado)}
          {@render coluna(lado)}
        {/each}
      </div>

      <!-- ══════════════════════════════════════════════ PAGAMENTOS -->
      {#if payMethods.length > 0}
        <div class="secao-pagamentos">
          <div class="secao-pagamentos-header">
            <h3 class="secao-titulo">Pagamentos</h3>
            <Button variant="text" type="button" onclick={aplicarSugestao}>
              Aplicar sugestão
            </Button>
          </div>
          <p class="hint">{rotulos.textoPagamentos}</p>
          <div class="pagamentos-grid">
            {#each payMethods as method (method)}
              {@const total = origPayAgg[method] ?? 0}
              {@const rightAmt = Number(rightPayAmt[method] ?? 0)}
              {@const leftAmt = total - rightAmt}
              {@const inputPag = {
                rq: rightAmt,
                aria: `${method} ${rotulos.ariaNova} (centavos)`,
              }}
              <!-- Pelo Caixa (nova à esquerda): `método [input rq] ← lq / total`; fora do
                   Caixa: `método lq → [input rq] / total` (Critic R2-W2). -->
              <div class="pay-row">
                <span class="pay-method">{method}</span>
                {#if !deCaixa}
                  <span class="pay-left">{formatCAD(leftAmt)}</span>
                  <span class="pay-sep">{rotulos.setaPagamento}</span>
                {/if}
                <input
                  class="qty-input"
                  type="number"
                  min="0"
                  max={total}
                  value={inputPag.rq}
                  onchange={(e) => {
                    const v = Number(
                      (e.target as HTMLInputElement).valueAsNumber,
                    );
                    rightPayAmt = {
                      ...rightPayAmt,
                      [method]: Math.max(0, Math.min(total, v || 0)),
                    };
                  }}
                  aria-label={inputPag.aria}
                />
                {#if deCaixa}
                  <span class="pay-sep">{rotulos.setaPagamento}</span>
                  <span class="pay-left">{formatCAD(leftAmt)}</span>
                {/if}
                <span class="hint">/ {formatCAD(total)}</span>
              </div>
            {/each}
          </div>
        </div>
      {/if}

      <!-- Confirmar -->
      <div class="actions">
        <Button variant="filled" type="submit" disabled={!podeConfirmar}>
          {submitting ? "Dividindo…" : "Confirmar divisão"}
        </Button>
        <Button
          variant="text"
          type="button"
          onclick={() => goto(voltarHref)}
          disabled={submitting}
        >
          Cancelar
        </Button>
      </div>
    </form>
  {:else if !loaded}
    <p class="info">Carregando…</p>
  {/if}
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
  }
  .banner-erro {
    display: flex;
    align-items: flex-start;
    gap: 0.5rem;
    padding: 0.75rem 1rem;
    background: var(--m3c-error-container);
    color: var(--m3c-on-error-container);
    border-radius: 0.5rem;
    font: var(--m3-body-medium);
  }
  .colunas {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 1.5rem;
  }
  @media (max-width: 680px) {
    .colunas {
      grid-template-columns: 1fr;
    }
  }
  .coluna {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    padding: 1rem;
    border: 1px solid var(--m3c-outline-variant);
    border-radius: 0.75rem;
  }
  .coluna-titulo {
    margin: 0;
    font: var(--m3-title-medium);
    color: var(--m3c-on-surface);
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .coluna-badge {
    font: var(--m3-label-small);
    background: var(--m3c-surface-variant);
    color: var(--m3c-on-surface-variant);
    padding: 0.125rem 0.375rem;
    border-radius: 0.25rem;
  }
  .coluna-badge--nova {
    background: var(--m3c-primary-container);
    color: var(--m3c-on-primary-container);
  }
  .secao {
    display: flex;
    flex-direction: column;
    gap: 0.375rem;
  }
  .secao-titulo {
    margin: 0;
    font: var(--m3-label-large);
    color: var(--m3c-on-surface-variant);
  }
  .item-row {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .item-label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .item-qty {
    min-width: 2rem;
    text-align: center;
    font-weight: 500;
  }
  .item-sep {
    color: var(--m3c-outline);
    font: var(--m3-label-medium);
  }
  .qty-input {
    width: 4.5rem;
    padding: 0.25rem 0.5rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.25rem;
    font: var(--m3-body-medium);
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    text-align: right;
  }
  .qty-input:focus {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 1px;
  }
  .hint {
    margin: 0;
    font: var(--m3-label-small);
    color: var(--m3c-on-surface-variant);
  }
  .apagar {
    margin: 0.25rem 0 0;
    font: var(--m3-body-large);
    color: var(--m3c-on-surface);
  }
  .aviso-inefetivo {
    margin: 0;
    font: var(--m3-label-medium);
    color: var(--m3c-error);
  }
  /* Pagamentos */
  .secao-pagamentos {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 1rem;
    border: 1px solid var(--m3c-outline-variant);
    border-radius: 0.75rem;
  }
  .secao-pagamentos-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
  .pagamentos-grid {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  .pay-row {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .pay-method {
    min-width: 6rem;
    font-weight: 500;
  }
  .pay-left {
    min-width: 5rem;
    text-align: right;
    color: var(--m3c-on-surface-variant);
  }
  .pay-sep {
    color: var(--m3c-outline);
  }
  /* Actions */
  .actions {
    display: flex;
    gap: 0.75rem;
    flex-wrap: wrap;
    padding-top: 0.5rem;
  }
  .info {
    font: var(--m3-body-large);
    color: var(--m3c-on-surface-variant);
  }
  .divisao-form {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
  }
</style>
