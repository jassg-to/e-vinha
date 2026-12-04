<script lang="ts">
  import { Button } from "m3-svelte";
  import { api } from "$lib/api";
  import type { ContaDenominacoes, Evento } from "$lib/types";
  import { formatCAD } from "$lib/format";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { DENOMINACOES, totalConta, calcularDiferenca } from "$lib/fundoCaixa";

  type Props = {
    eventoId: string;
    evento: Evento | null;
    somaDinheiroCents: number;
    // Σ compras de emergência do evento (lancamento-almoco D5), em centavos. Entra na
    // Diferença; a linha "+ Compras de emergência" só aparece quando > 0, então sem compras
    // o painel fica idêntico ao de antes.
    somaComprasCents?: number;
    // Só de saída (o pai faz bind:): rascunho não salvo em alguma seção /
    // gravação em voo. O Caixa usa as duas na guarda da troca de evento.
    sujo?: boolean;
    salvando?: boolean;
  };

  let {
    eventoId,
    evento,
    somaDinheiroCents,
    somaComprasCents = 0,
    sujo = $bindable(false),
    salvando = $bindable(false),
  }: Props = $props();

  // Contagem zerada usada como ponto de partida para um editor vazio.
  const ZEROS: ContaDenominacoes = {
    c100: 0,
    c50: 0,
    c20: 0,
    c10: 0,
    c5: 0,
    c2: 0,
    c1: 0,
    c025: 0,
    c010: 0,
    c005: 0,
  };

  // ─── Acordeon ────────────────────────────────────────────────────────────────
  // Estado puramente local de UI — não persistido (AD-035/Architect §2).
  // Default expandido.

  let expandido = $state(true);

  // ─── Rascunho editável ────────────────────────────────────────────────────────
  // Representação interna das quantidades enquanto o operador está digitando.
  // Semeado do evento na montagem / quando não-sujo (R5).

  let draftInicial = $state<ContaDenominacoes>({ ...ZEROS });
  let draftFinal = $state<ContaDenominacoes>({ ...ZEROS });

  // Flag de "sujo" por seção: true quando o operador editou algo desde o último seed/save.
  // Não usar $derived sobre draftX/seedX para evitar ciclo com $effect (R5).
  let iniHasEdits = $state(false);
  let finalHasEdits = $state(false);

  // ─── Semeadura (R5) ──────────────────────────────────────────────────────────
  // Quando evento muda E a seção não está suja → semear do servidor.
  // Snapshot chega mas operador está editando → NÃO sobrescrever os campos em edição.

  $effect(() => {
    const curr = evento?.fundoCaixaInicial ?? null; // dependência: evento
    if (!iniHasEdits) {
      // dependência: iniHasEdits
      draftInicial = curr ? { ...curr } : { ...ZEROS };
    }
  });

  $effect(() => {
    const curr = evento?.fundoCaixaFinal ?? null; // dependência: evento
    if (!finalHasEdits) {
      // dependência: finalHasEdits
      draftFinal = curr ? { ...curr } : { ...ZEROS };
    }
  });

  // ─── Totais derivados do rascunho (preview ao vivo durante edição) ───────────

  let totalDraftInicial = $derived(totalConta(draftInicial));
  let totalDraftFinal = $derived(totalConta(draftFinal));

  // ─── Flag "fundo final inclui o fundo inicial" ───────────────────────────────
  // Derivada de evento (verdade do servidor). Save imediato no toggle (AD-035).

  let incluiInicial = $derived(evento?.fundoFinalIncluiInicial ?? false);

  // ─── Diferença e totais persistidos (sempre do servidor — R5) ───────────────
  // Estes derivados usam `evento` (snapshot do servidor), NÃO os drafts.
  // Permanecem reativos mesmo enquanto o operador está editando.

  let diferenca = $derived(
    calcularDiferenca({
      inicial: evento?.fundoCaixaInicial ?? null,
      final: evento?.fundoCaixaFinal ?? null,
      somaDinheiroCents,
      somaComprasCents,
      incluiInicial,
    }),
  );

  // ─── Salvamento ──────────────────────────────────────────────────────────────

  let salvandoInicial = $state(false);
  let salvandoFinal = $state(false);
  let salvandoFlag = $state(false);

  $effect(() => {
    sujo = iniHasEdits || finalHasEdits;
  });
  $effect(() => {
    salvando = salvandoInicial || salvandoFinal || salvandoFlag;
  });

  // Descarta o rascunho da seção: re-semeia do valor salvo e zera o sujo.
  // Sem API e sem snackbar (R3-D1).
  function descartarInicial(): void {
    draftInicial = evento?.fundoCaixaInicial
      ? { ...evento.fundoCaixaInicial }
      : { ...ZEROS };
    iniHasEdits = false;
  }

  function descartarFinal(): void {
    draftFinal = evento?.fundoCaixaFinal
      ? { ...evento.fundoCaixaFinal }
      : { ...ZEROS };
    finalHasEdits = false;
  }

  function parseQty(raw: string): number {
    // Garante int ≥ 0 (R3/L-001: type="number" entrega número via oninput, mas o input
    // pode ser vazio/NaN; normalizar antes de persistir).
    const n = parseInt(raw, 10);
    return isNaN(n) || n < 0 ? 0 : n;
  }

  async function salvarInicial(): Promise<void> {
    if (salvandoInicial) return;
    salvandoInicial = true;
    try {
      await api.updateFundoCaixa(eventoId, {
        fundoCaixaInicial: { ...draftInicial },
      });
      iniHasEdits = false; // limpa dirty → próximo snapshot pode semear
      snackbarStore.show({ text: "Fundo inicial salvo.", severity: "success" });
    } catch (e: unknown) {
      snackbarStore.show({
        text: (e as Error).message ?? "Erro ao salvar fundo inicial.",
        severity: "error",
      });
    } finally {
      salvandoInicial = false;
    }
  }

  async function salvarFinal(): Promise<void> {
    if (salvandoFinal) return;
    salvandoFinal = true;
    try {
      await api.updateFundoCaixa(eventoId, {
        fundoCaixaFinal: { ...draftFinal },
      });
      finalHasEdits = false;
      snackbarStore.show({ text: "Fundo final salvo.", severity: "success" });
    } catch (e: unknown) {
      snackbarStore.show({
        text: (e as Error).message ?? "Erro ao salvar fundo final.",
        severity: "error",
      });
    } finally {
      salvandoFinal = false;
    }
  }

  /**
   * alterarFlag persiste imediatamente a nova escolha de fundoFinalIncluiInicial.
   * Display deriva de `evento` (verdade do servidor); em erro, reverte via snackbar.
   * Sem draft/dirty-guard — flag é um booleano único, sem risco de clobber (AD-035).
   */
  async function alterarFlag(novoValor: boolean): Promise<void> {
    if (salvandoFlag) return;
    salvandoFlag = true;
    try {
      await api.updateFundoCaixa(eventoId, {
        fundoFinalIncluiInicial: novoValor,
      });
      // Display já reativo via evento (snapshot realtime) — sem atualização manual.
    } catch (e: unknown) {
      // Reverte: display já mostra evento (servidor), então o checkbox volta sozinho
      // quando o snapshot realtime chegar. Snackbar informa o erro.
      snackbarStore.show({
        text: (e as Error).message ?? "Erro ao salvar opção de fundo.",
        severity: "error",
      });
    } finally {
      salvandoFlag = false;
    }
  }
</script>

<!-- Painel de Fundo de Caixa — BR-CXA-012..017 / AD-035 -->
<section class="fundo-caixa-panel">
  <!-- ── Cabeçalho / botão de acordeon ────────────────────────────────── -->
  <button
    class="panel-header"
    onclick={() => (expandido = !expandido)}
    aria-expanded={expandido}
    aria-controls="fundo-caixa-body"
    type="button"
  >
    <h2 class="panel-title">Fundo de Caixa</h2>
    <span class="acordeon-icon" aria-hidden="true">{expandido ? "▲" : "▼"}</span
    >
  </button>

  {#if expandido}
    <div id="fundo-caixa-body">
      <!-- ── Opção: fundo final inclui o fundo inicial ─────────────────── -->
      <div class="flag-row">
        <label class="flag-label">
          <input
            type="checkbox"
            checked={incluiInicial}
            disabled={salvandoFlag}
            onchange={(e) => alterarFlag(e.currentTarget.checked)}
            class="flag-checkbox"
          />
          O fundo final inclui o fundo inicial
        </label>
        {#if salvandoFlag}
          <span class="flag-salvando">Salvando…</span>
        {/if}
      </div>

      <div class="contagens">
        <!-- ── Fundo Inicial ─────────────────────────────────────────────── -->
        <div class="contagem-section">
          <h3 class="secao-titulo">Fundo Inicial</h3>

          <table class="denom-table">
            <thead>
              <tr>
                <th>Denominação</th>
                <th>Qtd.</th>
                <th class="col-subtotal">Subtotal</th>
              </tr>
            </thead>
            <tbody>
              {#each DENOMINACOES as d (d.key)}
                <tr>
                  <td class="denom-label">{d.label}</td>
                  <td class="denom-qty">
                    <input
                      type="number"
                      min="0"
                      step="1"
                      value={draftInicial[d.key]}
                      oninput={(e) => {
                        const v = parseQty(e.currentTarget.value);
                        draftInicial = { ...draftInicial, [d.key]: v };
                        iniHasEdits = true;
                      }}
                      class="qty-input"
                      aria-label="{d.label} fundo inicial"
                    />
                  </td>
                  <td class="col-subtotal">
                    {formatCAD(draftInicial[d.key] * d.centavos)}
                  </td>
                </tr>
              {/each}
            </tbody>
            <tfoot>
              <tr class="total-row">
                <td colspan="2"><strong>Total</strong></td>
                <td class="col-subtotal">
                  <strong>{formatCAD(totalDraftInicial)}</strong>
                </td>
              </tr>
            </tfoot>
          </table>

          <div class="secao-footer">
            {#if evento?.fundoCaixaInicial != null}
              <span class="persistido-label"
                >Salvo: {formatCAD(totalConta(evento.fundoCaixaInicial))}</span
              >
            {:else}
              <span class="nao-contado">Não contado</span>
            {/if}
            <div class="secao-acoes">
              {#if iniHasEdits}
                <Button
                  variant="text"
                  onclick={descartarInicial}
                  disabled={salvandoInicial || salvandoFinal}
                >
                  Descartar
                </Button>
              {/if}
              <Button
                variant="filled"
                onclick={salvarInicial}
                disabled={salvandoInicial || salvandoFinal}
              >
                {salvandoInicial ? "Salvando…" : "Salvar inicial"}
              </Button>
            </div>
          </div>
        </div>

        <!-- ── Fundo Final ─────────────────────────────────────────────── -->
        <div class="contagem-section">
          <h3 class="secao-titulo">Fundo Final</h3>

          <table class="denom-table">
            <thead>
              <tr>
                <th>Denominação</th>
                <th>Qtd.</th>
                <th class="col-subtotal">Subtotal</th>
              </tr>
            </thead>
            <tbody>
              {#each DENOMINACOES as d (d.key)}
                <tr>
                  <td class="denom-label">{d.label}</td>
                  <td class="denom-qty">
                    <input
                      type="number"
                      min="0"
                      step="1"
                      value={draftFinal[d.key]}
                      oninput={(e) => {
                        const v = parseQty(e.currentTarget.value);
                        draftFinal = { ...draftFinal, [d.key]: v };
                        finalHasEdits = true;
                      }}
                      class="qty-input"
                      aria-label="{d.label} fundo final"
                    />
                  </td>
                  <td class="col-subtotal">
                    {formatCAD(draftFinal[d.key] * d.centavos)}
                  </td>
                </tr>
              {/each}
            </tbody>
            <tfoot>
              <tr class="total-row">
                <td colspan="2"><strong>Total</strong></td>
                <td class="col-subtotal">
                  <strong>{formatCAD(totalDraftFinal)}</strong>
                </td>
              </tr>
            </tfoot>
          </table>

          <div class="secao-footer">
            {#if evento?.fundoCaixaFinal != null}
              <span class="persistido-label"
                >Salvo: {formatCAD(totalConta(evento.fundoCaixaFinal))}</span
              >
            {:else}
              <span class="nao-contado">Não contado</span>
            {/if}
            <div class="secao-acoes">
              {#if finalHasEdits}
                <Button
                  variant="text"
                  onclick={descartarFinal}
                  disabled={salvandoInicial || salvandoFinal}
                >
                  Descartar
                </Button>
              {/if}
              <Button
                variant="filled"
                onclick={salvarFinal}
                disabled={salvandoInicial || salvandoFinal}
              >
                {salvandoFinal ? "Salvando…" : "Salvar final"}
              </Button>
            </div>
          </div>
        </div>
      </div>

      <!-- ── Diferença ──────────────────────────────────────────────────── -->
      <div
        class="diferenca-bloco"
        class:confere={diferenca.direcao === "confere" && diferenca.completo}
        class:atencao={diferenca.direcao !== "confere" || !diferenca.completo}
      >
        <h3 class="diferenca-titulo">Diferença</h3>

        {#if !diferenca.completo}
          <!-- Parcial: falta(m) contagem(ns) exigida(s) pela opção em vigor -->
          <p class="diferenca-parcial">
            {#if incluiInicial}
              ⚠ Diferença indisponível — {evento?.fundoCaixaInicial == null
                ? "fundo inicial não contado"
                : "fundo final não contado"}.
            {:else}
              ⚠ Diferença indisponível — fundo final não contado.
            {/if}
          </p>
        {:else if diferenca.direcao === "confere"}
          <p class="diferenca-valor confere">✓ Confere — {formatCAD(0)}</p>
        {:else}
          <p class="diferenca-valor atencao">
            {diferenca.direcao === "sobra" ? "▲ Sobra" : "▼ Falta"}
            {formatCAD(Math.abs(diferenca.valor))}
          </p>
        {/if}

        <!-- Componentes da Diferença — sempre visíveis quando completo (BR-CXA-016) -->
        {#if diferenca.completo}
          <table class="diferenca-componentes">
            <tbody>
              <tr>
                <!-- Rótulo condicionado à opção: AD-035/Analyst §Comportamento -->
                <td
                  >{incluiInicial
                    ? "Variação física (final − inicial)"
                    : "Fundo final"}</td
                >
                <td class="valor-col">{formatCAD(diferenca.esperado)}</td>
              </tr>
              <tr>
                <td>Pagamentos em dinheiro</td>
                <td class="valor-col"
                  >{formatCAD(diferenca.somaDinheiroCents)}</td
                >
              </tr>
              {#if diferenca.somaComprasCents > 0}
                <tr>
                  <td>+ Compras de emergência</td>
                  <td class="valor-col"
                    >{formatCAD(diferenca.somaComprasCents)}</td
                  >
                </tr>
              {/if}
              <tr class="diferenca-liquida">
                <td><strong>Diferença líquida</strong></td>
                <td class="valor-col">
                  <strong>{formatCAD(diferenca.valor)}</strong>
                </td>
              </tr>
            </tbody>
          </table>
        {/if}
      </div>
    </div>
  {/if}
</section>

<style>
  .fundo-caixa-panel {
    padding: 1rem;
    border-radius: 12px;
    background: var(--m3c-surface-container-low);
  }

  /* Cabeçalho clicável do acordeon */
  .panel-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    background: none;
    border: none;
    cursor: pointer;
    padding: 0;
    margin-bottom: 0.75rem;
    text-align: left;
    color: inherit;
  }

  .panel-header:focus-visible {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 2px;
    border-radius: 4px;
  }

  .panel-title {
    font-size: 1.25rem;
    font-weight: 600;
    margin: 0;
  }

  .acordeon-icon {
    font-size: 0.85rem;
    color: var(--m3c-on-surface-variant);
  }

  /* Linha da flag "inclui inicial" */
  .flag-row {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    margin-bottom: 1rem;
  }

  .flag-label {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    cursor: pointer;
    font-size: 0.9rem;
  }

  .flag-checkbox {
    width: 1.1rem;
    height: 1.1rem;
    cursor: pointer;
  }

  .flag-salvando {
    font-size: 0.8rem;
    color: var(--m3c-on-surface-variant);
    font-style: italic;
  }

  .contagens {
    display: flex;
    gap: 2rem;
    flex-wrap: wrap;
    margin-bottom: 1.5rem;
  }

  .contagem-section {
    flex: 1 1 280px;
  }

  .secao-titulo {
    font-size: 1rem;
    font-weight: 600;
    margin-bottom: 0.5rem;
  }

  .denom-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.9rem;
  }

  .denom-table th,
  .denom-table td {
    padding: 0.25rem 0.5rem;
    text-align: left;
  }

  .col-subtotal {
    text-align: right;
  }

  .denom-label {
    width: 5rem;
    font-variant-numeric: tabular-nums;
  }

  .denom-qty {
    width: 4rem;
  }

  .qty-input {
    width: 100%;
    padding: 0.2rem 0.4rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 4px;
    font-size: 0.9rem;
    text-align: right;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
  }

  .qty-input:focus {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 1px;
  }

  .total-row td {
    padding-top: 0.5rem;
    border-top: 1px solid var(--m3c-outline-variant);
  }

  .secao-footer {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    margin-top: 0.75rem;
    flex-wrap: wrap;
  }

  .secao-acoes {
    display: flex;
    align-items: center;
    gap: 0.25rem;
  }

  .persistido-label {
    font-size: 0.85rem;
    color: var(--m3c-on-surface-variant);
  }

  .nao-contado {
    font-size: 0.85rem;
    color: var(--m3c-error);
    font-style: italic;
  }

  /* Bloco Diferença */
  .diferenca-bloco {
    padding: 1rem;
    border-radius: 8px;
    border: 1px solid var(--m3c-outline-variant);
  }

  .diferenca-bloco.confere {
    border-color: var(--m3c-tertiary);
    background: color-mix(
      in srgb,
      var(--m3c-tertiary-container) 30%,
      transparent
    );
  }

  .diferenca-bloco.atencao {
    border-color: var(--m3c-error);
    background: color-mix(in srgb, var(--m3c-error-container) 30%, transparent);
  }

  .diferenca-titulo {
    font-size: 1rem;
    font-weight: 600;
    margin-bottom: 0.5rem;
  }

  .diferenca-valor {
    font-size: 1.1rem;
    font-weight: 600;
    margin-bottom: 0.5rem;
  }

  .diferenca-valor.confere {
    color: var(--m3c-tertiary);
  }

  .diferenca-valor.atencao {
    color: var(--m3c-error);
  }

  .diferenca-parcial {
    color: var(--m3c-on-surface-variant);
    font-style: italic;
  }

  .diferenca-componentes {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.9rem;
    margin-top: 0.5rem;
  }

  .diferenca-componentes td {
    padding: 0.2rem 0;
  }

  .valor-col {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }

  .diferenca-liquida td {
    padding-top: 0.5rem;
    border-top: 1px solid var(--m3c-outline-variant);
  }
</style>
