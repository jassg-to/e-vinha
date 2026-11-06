<script lang="ts">
  import { onMount } from "svelte";
  import { page } from "$app/stores";
  import { Button } from "m3-svelte";
  import { api, type HistoricoPessoa } from "$lib/api";
  import { progressoLabel } from "$lib/checkin";
  import { formatDateBR } from "$lib/format";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import PessoaPicker from "$lib/components/pessoas/PessoaPicker.svelte";
  import StatusBadge from "$lib/components/StatusBadge.svelte";
  import { snackbarStore } from "$lib/stores/snackbar";

  // Rota nova af-passes-prescricoes (Passo 32) — PessoaPicker → histórico
  // completo da pessoa: TODAS as séries (inclusive a oculta pelos 28 dias e
  // a absorvida por consolidação da mesclagem, sinalizada) e TODOS os passes
  // (inclusive de data anterior). SEM guard próprio — o +layout.svelte de
  // /atendimento já guarda o módulo.
  //
  // ÚNICA ação de mutação: excluir passe (R1-B1). É a única superfície onde
  // um passe de data anterior é alcançável — a lista de check-in é sempre de
  // um dia só. Nada mais muta aqui: não prescreve, não cancela série, não
  // registra passe.
  let pickerName = $state("");
  let pickerContact = $state("");
  let pickerPessoaId = $state("");

  let historico = $state<HistoricoPessoa | null>(null);
  let loading = $state(false);
  let confirmandoExcluirId = $state<string | null>(null);

  async function carregarHistorico(pessoaId: string): Promise<void> {
    loading = true;
    try {
      historico = await api.historico(pessoaId);
      // Sincroniza o picker com o nome/contato canônicos do histórico — o
      // prefill via ?pessoaId= (vindo da Recepção) só traz o id.
      pickerName = historico.name;
      pickerContact = historico.contact;
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      historico = null;
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    const prefill = $page.url.searchParams.get("pessoaId");
    if (prefill) pickerPessoaId = prefill;
  });

  // Reage à seleção do picker (busca, criação, ou o prefill do onMount) —
  // idiomático Svelte 5 para "buscar de novo quando o vínculo muda".
  $effect(() => {
    if (pickerPessoaId !== "") {
      carregarHistorico(pickerPessoaId);
    } else {
      historico = null;
    }
  });

  async function excluirPasse(passeId: string): Promise<void> {
    try {
      const resultado = await api.excluirPasse(passeId);
      if (pickerPessoaId !== "") await carregarHistorico(pickerPessoaId);
      snackbarStore.show({
        text: resultado.motivo || "Passe excluído.",
        severity: "info",
      });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      confirmandoExcluirId = null;
    }
  }
</script>

<section class="page">
  <PageHeader
    title="Passes"
    backHref="/atendimento"
    backLabel="Atendimento Fraterno"
  />

  <PessoaPicker
    bind:name={pickerName}
    bind:contact={pickerContact}
    bind:pessoaId={pickerPessoaId}
    allowCreate={false}
  />

  {#if loading}
    <LoadingFeedback variant="spinner" label="Carregando histórico…" />
  {:else if pickerPessoaId === ""}
    <EmptyState
      icon="person_search"
      title="Busque uma pessoa"
      description="Selecione uma pessoa do catálogo para ver o histórico de prescrições e passes."
    />
  {:else if historico}
    <section class="secao">
      <h2 class="secao-titulo">Prescrições</h2>
      {#if historico.prescricoes.length === 0}
        <p class="vazio">Nenhuma prescrição registrada.</p>
      {:else}
        <div class="list">
          {#each historico.prescricoes as p (p.id)}
            <div class="prescricao-item">
              <div class="prescricao-header">
                <StatusBadge
                  status={p.status === "concluida"
                    ? "sucesso"
                    : p.status === "cancelado"
                      ? "erro"
                      : "info"}
                  label={p.status === "ativo"
                    ? "Ativa"
                    : p.status === "concluida"
                      ? "Concluída"
                      : "Cancelada"}
                  icon="volunteer_activism"
                />
                <span class="prescricao-progresso">{progressoLabel(p)}</span>
              </div>
              {#if p.mergedInto !== ""}
                <p class="prescricao-absorvida">
                  <span class="material-symbols-outlined" aria-hidden="true"
                    >link</span
                  >
                  Absorvida numa mesclagem — os passes desta série contam na série
                  sobrevivente.
                </p>
              {/if}
              <p class="prescricao-meta">
                Prescrita por {p.prescritoPorNome} em {formatDateBR(
                  p.createdAt.slice(0, 10),
                )}
              </p>
            </div>
          {/each}
        </div>
      {/if}
    </section>

    <section class="secao">
      <h2 class="secao-titulo">Passes</h2>
      {#if historico.passes.length === 0}
        <p class="vazio">Nenhum passe registrado.</p>
      {:else}
        <div class="list">
          {#each historico.passes as passe (passe.id)}
            <div class="passe-item">
              <span class="passe-data">{formatDateBR(passe.sessionDate)}</span>
              <span class="passe-origem">
                {passe.prescricaoId !== "" ? "Vinculado" : "Avulso"}
              </span>
              {#if confirmandoExcluirId === passe.id}
                <span class="passe-confirmar">
                  Excluir este passe?
                  <Button
                    variant="filled"
                    type="button"
                    onclick={() => excluirPasse(passe.id)}
                  >
                    Confirmar
                  </Button>
                  <Button
                    variant="text"
                    type="button"
                    onclick={() => (confirmandoExcluirId = null)}
                  >
                    Voltar
                  </Button>
                </span>
              {:else}
                <Button
                  variant="text"
                  type="button"
                  onclick={() => (confirmandoExcluirId = passe.id)}
                >
                  <span class="material-symbols-outlined" aria-hidden="true"
                    >close</span
                  >
                  Excluir
                </Button>
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    </section>
  {/if}
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1.5rem;
  }
  .secao {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  .secao-titulo {
    margin: 0;
    font: var(--m3-title-medium);
    color: var(--m3c-on-surface);
  }
  .vazio {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .list {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  .prescricao-item {
    display: flex;
    flex-direction: column;
    gap: 0.375rem;
    padding: 0.75rem;
    background: var(--m3c-surface-container-low);
    border-radius: 12px;
    border: 1px solid var(--m3c-outline-variant);
  }
  .prescricao-header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  .prescricao-progresso {
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .prescricao-absorvida {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    margin: 0;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .prescricao-meta {
    margin: 0;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .passe-item {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    flex-wrap: wrap;
    padding: 0.625rem 0.75rem;
    background: var(--m3c-surface-container-low);
    border-radius: 12px;
    border: 1px solid var(--m3c-outline-variant);
  }
  .passe-data {
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
  }
  .passe-origem {
    font: var(--m3-label-medium);
    color: var(--m3c-on-surface-variant);
    padding: 0.125rem 0.5rem;
    border: 1px solid var(--m3c-outline-variant);
    border-radius: 999px;
  }
  .passe-confirmar {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
    margin-left: auto;
  }
</style>
