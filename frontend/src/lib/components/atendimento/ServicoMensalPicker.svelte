<script lang="ts">
  import { onMount } from "svelte";
  import { Button } from "m3-svelte";
  import {
    api,
    type JanelaServicosMensais,
    type ServicoMensalCelula,
    type InscricaoView,
  } from "$lib/api";
  import {
    rotuloTipo,
    formatarPeriodo,
    textoVagas,
  } from "$lib/servicosMensais";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import StatusBadge from "$lib/components/StatusBadge.svelte";
  import { snackbarStore } from "$lib/stores/snackbar";

  // Picker de encaminhamento (af-servicos-mensais) — aberto a partir de um
  // agendamento `realizado` com voluntário efetivo, hospedado por
  // agendamentos/+page.svelte (Passo 20). Os dois tipos agrupados por
  // período, numa lista única (SVC-011) — célula VIRTUAL (sem documento
  // ainda) idêntica em aparência e ação à REAL (SVC-008): o cliente manda a
  // mesma coisa nos dois casos (tipo, periodo) e não sabe a diferença.
  //
  // Os derivados (inscritos/lotado/excedido) vêm SEMPRE do backend — nada
  // aqui recalcula política de limite (Architect.md §Semântica dos campos).
  type Props = {
    appointmentId: string;
    onSuccess: (inscricao: InscricaoView) => void;
    onCancelar?: () => void;
  };
  let { appointmentId, onSuccess, onCancelar }: Props = $props();

  let janela = $state<JanelaServicosMensais | null>(null);
  let loading = $state(true);
  let inscrevendo = $state(false);

  async function carregarJanela(): Promise<void> {
    loading = true;
    try {
      janela = await api.listarServicosMensais();
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    carregarJanela();
  });

  async function inscrever(celula: ServicoMensalCelula): Promise<void> {
    inscrevendo = true;
    try {
      const view = await api.criarInscricao({
        appointmentId,
        tipo: celula.tipo,
        periodo: celula.periodo,
      });
      snackbarStore.show({
        text: `${view.nome} encaminhada para ${rotuloTipo(view.tipo)} — ${formatarPeriodo(view.periodo)}.`,
        severity: "info",
      });
      onSuccess(view);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      inscrevendo = false;
    }
  }
</script>

<div class="picker">
  <h2 class="picker-titulo">Encaminhar para serviço mensal</h2>

  {#if loading}
    <LoadingFeedback variant="spinner" label="Carregando…" />
  {:else if janela}
    {#each janela.periodos as periodoJanela (periodoJanela.periodo)}
      <div class="periodo-grupo">
        <h3 class="periodo-titulo">{formatarPeriodo(periodoJanela.periodo)}</h3>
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
              {#if celula.lotado}
                <StatusBadge status="erro" label="LOTADO" />
              {:else}
                <Button
                  variant="tonal"
                  disabled={inscrevendo}
                  onclick={() => inscrever(celula)}
                >
                  Inscrever
                </Button>
              {/if}
            </div>
          {/each}
        </div>
      </div>
    {/each}

    <div class="picker-acoes">
      <Button variant="text" type="button" onclick={onCancelar}>Fechar</Button>
    </div>
  {/if}
</div>

<style>
  .picker {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    max-width: 32rem;
    padding: 1rem;
    background: var(--m3c-surface-container-low);
    border-radius: 12px;
    border: 1px solid var(--m3c-outline-variant);
  }
  .picker-titulo {
    margin: 0;
    font: var(--m3-title-medium);
    color: var(--m3c-on-surface);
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
  .picker-acoes {
    display: flex;
    justify-content: flex-end;
  }
</style>
