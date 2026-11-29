<script lang="ts">
  import { onMount } from "svelte";
  import { Button, TextField, Select } from "m3-svelte";
  import {
    api,
    type JanelaServicosMensais,
    type ServicoMensalCelula,
    type TipoServicoMensal,
    type InscricaoView,
  } from "$lib/api";
  import { sessaoStore } from "$lib/stores/sessao";
  import { formatarContato } from "$lib/contato";
  import {
    rotuloTipo,
    formatarPeriodo,
    textoVagas,
  } from "$lib/servicosMensais";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import StatusBadge from "$lib/components/StatusBadge.svelte";
  import { snackbarStore } from "$lib/stores/snackbar";

  // Área de administração de af-servicos-mensais (Passo 19) — janela de
  // meses, criar mês, ajustar capacidade, lista de inscritos, cancelar.
  //
  // SEM guard próprio (R2-N2): (app)/atendimento/+layout.svelte já guarda
  // roles.atendimento para o módulo inteiro; nenhuma página irmã repete o
  // guard. A defesa em profundidade aqui é sobre as AÇÕES DE ESCRITA —
  // ocultas para quem não é atendente, com a API como autoridade (AD-006).
  //
  // Célula VIRTUAL (id === "") não oferece "ver inscritos" nem "ajustar
  // capacidade" (R1-W3) — as duas rotas são chaveadas por {id} e não há
  // documento. A única ação dela AQUI é "criar mês" (pré-preenche o form
  // manual com tipo/período). A paridade virtual/real de SVC-008 vale no
  // PICKER (ServicoMensalPicker.svelte), não nesta tela.

  const TIPO_OPTIONS = [
    { text: "Irradiação", value: "irradiacao" },
    { text: "AED", value: "aed" },
  ];

  let isAtendente = $derived($sessaoStore.roles.atendimento === "atendente");

  let janela = $state<JanelaServicosMensais | null>(null);
  let loading = $state(true);

  async function refetchJanela(): Promise<void> {
    try {
      janela = await api.listarServicosMensais();
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    refetchJanela();
  });

  // --- criar mês (SVC-015) ---
  let showCriarForm = $state(false);
  let criarTipo = $state<TipoServicoMensal>("irradiacao");
  let criarPeriodo = $state("");
  // "text" + inputmode="numeric" (NUNCA type="number") — coerção de
  // type="number" entrega `number`, não string, e quebra .trim() no
  // submit, invisível a svelte-check (testing.md §7, AD-023/L-001).
  let criarCapacidade = $state("");
  let criarSubmitting = $state(false);

  function abrirCriarForm(prefill?: {
    tipo: TipoServicoMensal;
    periodo: string;
  }): void {
    showCriarForm = true;
    criarTipo = prefill?.tipo ?? "irradiacao";
    criarPeriodo = prefill?.periodo ?? "";
    criarCapacidade = "";
    ajustandoId = null;
    verInscritosId = null;
  }

  async function submitCriar(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (criarPeriodo === "") {
      snackbarStore.show({ text: "Selecione um período.", severity: "error" });
      return;
    }
    const capacidade = parseInt(criarCapacidade.trim(), 10);
    if (!Number.isFinite(capacidade) || capacidade <= 0) {
      snackbarStore.show({
        text: "Informe uma capacidade válida (maior que zero).",
        severity: "error",
      });
      return;
    }
    criarSubmitting = true;
    try {
      await api.criarServicoMensal({
        tipo: criarTipo,
        periodo: criarPeriodo,
        capacidade,
      });
      showCriarForm = false;
      await refetchJanela();
      snackbarStore.show({ text: "Mês criado.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      criarSubmitting = false;
    }
  }

  // --- ajustar capacidade (SVC-004/014) ---
  let ajustandoId = $state<string | null>(null);
  let ajustarCapacidadeValor = $state("");
  let ajustarSubmitting = $state(false);

  function abrirAjuste(celula: ServicoMensalCelula): void {
    ajustandoId = celula.id;
    ajustarCapacidadeValor = String(celula.capacidade);
    showCriarForm = false;
    verInscritosId = null;
  }

  async function submitAjuste(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (!ajustandoId) return;
    const nova = parseInt(ajustarCapacidadeValor.trim(), 10);
    if (!Number.isFinite(nova) || nova <= 0) {
      snackbarStore.show({
        text: "Informe uma capacidade válida (maior que zero).",
        severity: "error",
      });
      return;
    }
    ajustarSubmitting = true;
    try {
      await api.ajustarCapacidadeServicoMensal(ajustandoId, {
        capacidade: nova,
      });
      ajustandoId = null;
      await refetchJanela();
      snackbarStore.show({ text: "Capacidade ajustada.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      ajustarSubmitting = false;
    }
  }

  // --- lista de inscritos (Q2) ---
  let verInscritosId = $state<string | null>(null);
  let inscritos = $state<InscricaoView[]>([]);
  let inscritosLoading = $state(false);

  async function abrirInscritos(celula: ServicoMensalCelula): Promise<void> {
    verInscritosId = celula.id;
    ajustandoId = null;
    showCriarForm = false;
    inscritosLoading = true;
    try {
      inscritos = await api.listarInscritosDoServico(celula.id);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      inscritos = [];
    } finally {
      inscritosLoading = false;
    }
  }

  async function cancelarInscricao(inscricaoId: string): Promise<void> {
    try {
      await api.cancelarInscricao(inscricaoId);
      inscritos = inscritos.filter((i) => i.id !== inscricaoId);
      await refetchJanela();
      snackbarStore.show({ text: "Inscrição cancelada.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }
</script>

<section class="page">
  <PageHeader
    title="Serviços mensais"
    backHref="/atendimento"
    backLabel="Atendimento Fraterno"
  />

  {#if isAtendente}
    <div class="toolbar">
      <Button variant="tonal" type="button" onclick={() => abrirCriarForm()}>
        <span class="material-symbols-outlined" aria-hidden="true">add</span>
        Novo mês
      </Button>
    </div>
  {/if}

  {#if showCriarForm}
    <form class="form-panel" onsubmit={submitCriar}>
      <h2 class="form-title">Criar mês de serviço</h2>
      <Select label="Tipo" bind:value={criarTipo} options={TIPO_OPTIONS} />
      <label class="campo-label" for="criar-periodo">Período</label>
      <input
        id="criar-periodo"
        class="periodo-input"
        type="month"
        bind:value={criarPeriodo}
        required
      />
      <TextField
        label="Capacidade"
        type="text"
        inputmode="numeric"
        bind:value={criarCapacidade}
        required
      />
      <div class="form-acoes">
        <Button variant="filled" type="submit" disabled={criarSubmitting}>
          Criar
        </Button>
        <Button
          variant="text"
          type="button"
          onclick={() => (showCriarForm = false)}
        >
          Cancelar
        </Button>
      </div>
    </form>
  {/if}

  {#if loading}
    <LoadingFeedback variant="spinner" label="Carregando…" />
  {:else if !janela || janela.periodos.length === 0}
    <EmptyState
      icon="calendar_month"
      title="Nenhum mês na janela"
      description="A janela mostra o mês atual e os seguintes."
    />
  {:else}
    <div class="lista">
      {#each janela.periodos as periodoJanela (periodoJanela.periodo)}
        <div class="periodo-grupo">
          <h3 class="periodo-titulo">
            {formatarPeriodo(periodoJanela.periodo)}
          </h3>
          <div class="celulas">
            {#each periodoJanela.celulas as celula (celula.tipo)}
              <div class="celula" class:celula-lotada={celula.lotado}>
                <div class="celula-cabecalho">
                  <span class="celula-tipo">{rotuloTipo(celula.tipo)}</span>
                  {#if celula.excedido}
                    <StatusBadge
                      status="alerta"
                      label="Acima da capacidade"
                      icon="add"
                      iconOnly
                    />
                  {/if}
                </div>
                <p class="celula-vagas">{textoVagas(celula)}</p>
                <p class="celula-capacidade">
                  Capacidade: {celula.capacidade} · Inscritos: {celula.inscritos}
                </p>

                {#if celula.virtual}
                  {#if isAtendente}
                    <Button
                      variant="tonal"
                      type="button"
                      onclick={() =>
                        abrirCriarForm({
                          tipo: celula.tipo,
                          periodo: celula.periodo,
                        })}
                    >
                      Criar mês
                    </Button>
                  {/if}
                {:else}
                  <div class="celula-acoes">
                    <Button
                      variant="text"
                      type="button"
                      onclick={() => abrirInscritos(celula)}
                    >
                      Ver inscritos
                    </Button>
                    {#if isAtendente}
                      <Button
                        variant="text"
                        type="button"
                        onclick={() => abrirAjuste(celula)}
                      >
                        Ajustar capacidade
                      </Button>
                    {/if}
                  </div>

                  {#if ajustandoId === celula.id}
                    <form class="ajuste-form" onsubmit={submitAjuste}>
                      <TextField
                        label="Nova capacidade"
                        type="text"
                        inputmode="numeric"
                        bind:value={ajustarCapacidadeValor}
                        required
                      />
                      <div class="form-acoes">
                        <Button
                          variant="filled"
                          type="submit"
                          disabled={ajustarSubmitting}
                        >
                          Salvar
                        </Button>
                        <Button
                          variant="text"
                          type="button"
                          onclick={() => (ajustandoId = null)}
                        >
                          Cancelar
                        </Button>
                      </div>
                    </form>
                  {/if}

                  {#if verInscritosId === celula.id}
                    <div class="inscritos-painel">
                      {#if inscritosLoading}
                        <LoadingFeedback size={20} label="Carregando…" />
                      {:else if inscritos.length === 0}
                        <p class="inscritos-vazio">Ninguém inscrito ainda.</p>
                      {:else}
                        <ul class="inscritos-lista">
                          {#each inscritos as inscricao (inscricao.id)}
                            <li class="inscrito-item">
                              <div class="inscrito-identidade">
                                <span class="inscrito-nome">
                                  {inscricao.nome}
                                </span>
                                {#if inscricao.contact}
                                  <span class="inscrito-telefone">
                                    {formatarContato(inscricao.contact)}
                                  </span>
                                {/if}
                              </div>
                              {#if isAtendente}
                                <Button
                                  variant="text"
                                  type="button"
                                  onclick={() =>
                                    cancelarInscricao(inscricao.id)}
                                >
                                  Cancelar
                                </Button>
                              {/if}
                            </li>
                          {/each}
                        </ul>
                      {/if}
                      <Button
                        variant="text"
                        type="button"
                        onclick={() => (verInscritosId = null)}
                      >
                        Fechar
                      </Button>
                    </div>
                  {/if}
                {/if}
              </div>
            {/each}
          </div>
        </div>
      {/each}
    </div>
  {/if}
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }
  .toolbar {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .toolbar .material-symbols-outlined {
    font-size: 18px;
  }
  .form-panel,
  .ajuste-form {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    max-width: 28rem;
    padding: 1rem;
    background: var(--m3c-surface-container-low);
    border-radius: 12px;
    border: 1px solid var(--m3c-outline-variant);
  }
  .form-title {
    margin: 0;
    font: var(--m3-title-medium);
    color: var(--m3c-on-surface);
  }
  .form-acoes {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  .campo-label {
    font: var(--m3-label-large);
    color: var(--m3c-on-surface-variant);
  }
  .periodo-input {
    min-height: 44px;
    padding: 0.5rem 0.75rem;
    border-radius: 8px;
    border: 1px solid var(--m3c-outline);
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-large);
  }
  .lista {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }
  .periodo-grupo {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  .periodo-titulo {
    margin: 0;
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
    text-transform: capitalize;
  }
  .celulas {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.5rem;
  }
  .celula {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
    padding: 0.75rem;
    background: var(--m3c-surface-container);
    border-radius: 8px;
  }
  .celula-lotada {
    background: color-mix(in srgb, var(--m3c-error) 8%, transparent);
  }
  .celula-cabecalho {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.35rem;
  }
  .celula-tipo {
    font: var(--m3-label-large);
    font-weight: 600;
    color: var(--m3c-on-surface);
  }
  .celula-vagas {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .celula-capacidade {
    margin: 0;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .celula-acoes {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
  }
  .inscritos-painel {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding-top: 0.5rem;
    border-top: 1px solid var(--m3c-outline-variant);
  }
  .inscritos-vazio {
    margin: 0;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .inscritos-lista {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  .inscrito-item {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }
  .inscrito-identidade {
    display: flex;
    flex-direction: column;
  }
  .inscrito-nome {
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .inscrito-telefone {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
</style>
