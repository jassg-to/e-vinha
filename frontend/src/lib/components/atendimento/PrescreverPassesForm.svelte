<script lang="ts">
  import { onMount } from "svelte";
  import { Button, TextField } from "m3-svelte";
  import { api, type ContextoPrescricao, type Prescricao } from "$lib/api";
  import { progressoLabel } from "$lib/checkin";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import { snackbarStore } from "$lib/stores/snackbar";

  // Formulário de prescrição de passes (af-passes-prescricoes, Passo 28) —
  // hospedado pela gerência de agendamentos (Passo 31), aberto a partir da
  // ação "Prescrever passes" de AgendamentoCard (Passo 29).
  //
  // Carrega GET /prescricoes/contexto no mount para os DOIS avisos de BR sem
  // inventar semântica de 409 (Architect.md): prescricaoAtiva preenchida
  // avisa que ela será concluída (PSS-007); passeAvulsoHoje preenchido
  // oferece a vinculação com confirmação EXPLÍCITA (PSS-015/016, NUNCA
  // automática).
  type Props = {
    appointmentId: string;
    onSuccess: (nova: Prescricao) => void;
    onCancelar?: () => void;
  };
  let { appointmentId, onSuccess, onCancelar }: Props = $props();

  let contexto = $state<ContextoPrescricao | null>(null);
  let loading = $state(true);
  // total="text" + inputmode="numeric" (NUNCA type="number") — armadilha de
  // coerção da testing.md §7: type="number" entrega `number`, não string, e
  // quebra .trim() no submit, invisível a svelte-check (AD-023/L-001).
  let total = $state("");
  // Confirmação EXPLÍCITA da vinculação do avulso — nasce false mesmo quando
  // contexto.passeAvulsoHoje existe (PSS-016: "NÃO é automática").
  let vincularAvulso = $state(false);
  let submitting = $state(false);

  async function carregarContexto(): Promise<void> {
    loading = true;
    try {
      contexto = await api.contextoPrescricao(appointmentId);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    carregarContexto();
  });

  async function submit(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const totalPrescrito = parseInt(total.trim(), 10);
    if (!Number.isFinite(totalPrescrito) || totalPrescrito < 1) {
      snackbarStore.show({
        text: "Informe um total de passes válido (no mínimo 1).",
        severity: "error",
      });
      return;
    }
    submitting = true;
    try {
      const payload: {
        appointmentId: string;
        totalPrescrito: number;
        vincularPasseId?: string;
      } = { appointmentId, totalPrescrito };
      if (vincularAvulso && contexto?.passeAvulsoHoje) {
        payload.vincularPasseId = contexto.passeAvulsoHoje.id;
      }
      const nova = await api.criarPrescricao(payload);
      snackbarStore.show({
        text: `Prescrição registrada para ${nova.name}.`,
        severity: "info",
      });
      onSuccess(nova);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      submitting = false;
    }
  }
</script>

<form class="prescrever-form" onsubmit={submit}>
  <h2 class="form-title">Prescrever passes</h2>

  {#if loading}
    <LoadingFeedback variant="spinner" label="Carregando…" />
  {:else if contexto}
    {#if !contexto.podePrescrever}
      <p class="aviso-bloqueio" role="status">
        <span class="material-symbols-outlined" aria-hidden="true">warning</span
        >
        {contexto.motivo}
      </p>
    {/if}

    <TextField
      label="Total de passes"
      type="text"
      inputmode="numeric"
      bind:value={total}
      required
    />

    {#if contexto.prescricaoAtiva}
      <div class="aviso-serie-ativa">
        <span class="material-symbols-outlined" aria-hidden="true">warning</span
        >
        <p class="aviso-texto">
          {contexto.name} já tem uma série ativa ({progressoLabel(
            contexto.prescricaoAtiva,
          )}). Ela será marcada como concluída ao confirmar esta nova
          prescrição.
        </p>
      </div>
    {/if}

    {#if contexto.passeAvulsoHoje}
      <label class="toggle-label">
        <input type="checkbox" bind:checked={vincularAvulso} />
        Vincular o passe avulso de hoje ({contexto.passeAvulsoHoje.sessionDate})
        como o primeiro passe desta série
      </label>
    {/if}

    <div class="form-acoes">
      <Button
        variant="filled"
        type="submit"
        disabled={submitting || !contexto.podePrescrever}
      >
        Prescrever
      </Button>
      <Button variant="text" type="button" onclick={onCancelar}>
        Cancelar
      </Button>
    </div>
  {/if}
</form>

<style>
  .prescrever-form {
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
  .aviso-bloqueio {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-error);
  }
  .aviso-serie-ativa {
    display: flex;
    gap: 0.5rem;
    padding: 0.75rem;
    background: color-mix(in srgb, var(--m3c-tertiary) 12%, transparent);
    border-radius: 8px;
  }
  .aviso-serie-ativa .material-symbols-outlined {
    color: var(--m3c-tertiary);
  }
  .aviso-texto {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .toggle-label {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .form-acoes {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
</style>
