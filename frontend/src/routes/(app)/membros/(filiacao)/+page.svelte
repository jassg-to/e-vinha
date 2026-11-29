<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { Button, TextField, Switch, Card } from "m3-svelte";
  import { api, type Membro, type CreateMembroPayload } from "$lib/api";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import StatusBadge from "$lib/components/StatusBadge.svelte";
  import PessoaPicker from "$lib/components/pessoas/PessoaPicker.svelte";
  import DatePicker from "$lib/components/DatePicker.svelte";
  import { filterMembros, membroStatusBadge } from "$lib/membros";
  import { formatarContato } from "$lib/contato";
  import { todayLocalISO } from "$lib/format";
  import { snackbarStore } from "$lib/stores/snackbar";

  let membros = $state<Membro[]>([]);
  let loaded = $state(false);
  let searchTerm = $state("");
  let filtered = $derived(filterMembros(membros, searchTerm));

  async function refetch(): Promise<void> {
    try {
      membros = await api.listMembros();
      loaded = true;
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }

  onMount(() => {
    refetch();
  });

  // --- novo membro ---
  let showForm = $state(false);
  let novoName = $state("");
  let novoContact = $state("");
  // Vínculo com o catálogo (catalogo-pessoas); "" = sem vínculo — obrigatório
  // aqui (BR-MBR-001: todo Membro referencia exatamente uma Pessoa).
  let novoPessoaId = $state("");
  let novoEndereco = $state("");
  // Telefone de FILIAÇÃO (D4, distinto do contato da Pessoa acima) —
  // BR-MBR-007: qualquer papel com roles.membros pode informar no cadastro
  // (o voluntario informa e não vê de volta depois, mesma assimetria de
  // endereco).
  let novoTelefone = $state("");
  let novoDataRegistro = $state(todayLocalISO());
  let novoAutorizaImagem = $state(false);
  let novoSubmitting = $state(false);

  function openForm(): void {
    showForm = !showForm;
    if (showForm) novoDataRegistro = todayLocalISO();
  }

  function resetForm(): void {
    novoName = "";
    novoContact = "";
    novoPessoaId = "";
    novoEndereco = "";
    novoTelefone = "";
    novoDataRegistro = todayLocalISO();
    novoAutorizaImagem = false;
    showForm = false;
  }

  async function submitNovo(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (novoPessoaId === "") {
      snackbarStore.show({
        text: "Vincule uma pessoa ao membro (busque ou crie uma nova).",
        severity: "error",
      });
      return;
    }
    novoSubmitting = true;
    try {
      const payload: CreateMembroPayload = {
        pessoaId: novoPessoaId,
        dataRegistro: novoDataRegistro,
        autorizaImagem: novoAutorizaImagem,
      };
      if (novoEndereco.trim() !== "") payload.endereco = novoEndereco.trim();
      if (novoTelefone.trim() !== "") payload.telefone = novoTelefone.trim();
      await api.createMembro(payload);
      resetForm();
      await refetch();
      snackbarStore.show({ text: "Membro cadastrado.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      novoSubmitting = false;
    }
  }
</script>

<section class="page">
  <PageHeader title="Membros" backHref="/" backLabel="Início" />

  <div class="toolbar">
    <TextField
      label="Buscar por nome ou telefone"
      type="text"
      bind:value={searchTerm}
    />
    <Button variant="tonal" type="button" onclick={openForm}>
      <span class="material-symbols-outlined" aria-hidden="true">add</span>
      Novo membro
    </Button>
  </div>

  {#if showForm}
    <form class="form-panel" onsubmit={submitNovo}>
      <h2 class="form-title">Novo membro</h2>
      <PessoaPicker
        bind:name={novoName}
        bind:contact={novoContact}
        bind:pessoaId={novoPessoaId}
        required
      />
      <TextField label="Endereço" type="text" bind:value={novoEndereco} />
      <TextField
        label="Telefone (filiação)"
        type="text"
        bind:value={novoTelefone}
      />
      <DatePicker
        label="Data de registro"
        bind:value={novoDataRegistro}
        required
      />
      <label class="switch-row">
        <Switch bind:checked={novoAutorizaImagem} />
        Autoriza uso de imagem
      </label>
      <div class="form-acoes">
        <Button variant="filled" type="submit" disabled={novoSubmitting}>
          Cadastrar
        </Button>
        <Button variant="text" type="button" onclick={resetForm}>
          Cancelar
        </Button>
      </div>
    </form>
  {/if}

  {#if !loaded}
    <LoadingFeedback variant="spinner" label="Carregando membros…" />
  {:else if membros.length === 0}
    <EmptyState
      icon="card_membership"
      title="Nenhum membro cadastrado"
      description="Cadastre o primeiro membro da associação."
    />
  {:else if filtered.length === 0}
    <EmptyState
      icon="search_off"
      title="Nenhum membro encontrado"
      description="Ajuste o termo de busca."
    />
  {:else}
    <div class="list">
      {#each filtered as m (m.id)}
        {@const badge = membroStatusBadge(m.emDia)}
        <Card variant="outlined" onclick={() => goto(`/membros/${m.id}`)}>
          <div class="membro-card">
            <div class="membro-info">
              <span class="membro-nome">{m.name}</span>
              {#if m.contact !== undefined}
                <span class="membro-detalhe"
                  >{formatarContato(m.contact) || "sem contato"}</span
                >
              {/if}
              {#if m.endereco !== undefined && m.endereco !== ""}
                <span class="membro-detalhe">{m.endereco}</span>
              {/if}
            </div>
            <StatusBadge status={badge.status} label={badge.label} />
          </div>
        </Card>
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
    align-items: center;
    gap: 0.75rem;
  }
  .toolbar .material-symbols-outlined {
    font-size: 18px;
  }
  .form-panel {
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
  .switch-row {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .form-acoes {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  .list {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .membro-card {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    width: 100%;
  }
  .membro-info {
    display: flex;
    flex-direction: column;
    gap: 0.125rem;
    min-width: 0;
  }
  .membro-nome {
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
  }
  .membro-detalhe {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
</style>
