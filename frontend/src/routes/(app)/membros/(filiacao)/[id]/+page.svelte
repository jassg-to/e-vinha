<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";
  import { Button, TextField, Switch } from "m3-svelte";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import StatusBadge from "$lib/components/StatusBadge.svelte";
  import DatePicker from "$lib/components/DatePicker.svelte";
  import {
    api,
    type Membro,
    type RenovacaoPayload,
    type UpdateMembroPayload,
  } from "$lib/api";
  import { membroStatusBadge } from "$lib/membros";
  import { formatarContato } from "$lib/contato";
  import { formatDateBR, todayLocalISO } from "$lib/format";
  import { snackbarStore } from "$lib/stores/snackbar";

  // Rota [id] sempre fornece o parâmetro; ?? "" apenas satisfaz o tipo.
  const id = $page.params.id ?? "";

  let membro = $state<Membro | null>(null);
  let loaded = $state(false);

  // Controles de secretario (editar/excluir) só aparecem quando a resposta
  // contém os campos restritos (defesa em profundidade — Architect Passo 15;
  // o backend continua sendo a barreira real via BR-MBR-008/009).
  let podeEditar = $derived(membro?.endereco !== undefined);

  async function load(): Promise<void> {
    try {
      membro = await api.getMembro(id);
      loaded = true;
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      goto("/membros");
    }
  }

  onMount(load);

  // --- registrar renovação (qualquer papel de roles.membros — fato aditivo) ---
  // ano como texto (inputmode numeric): type="number" coage bind:value para
  // number silenciosamente (AD-023/L-001) — mantém string e converte no submit.
  let renovAnoStr = $state(String(new Date().getFullYear()));
  let renovData = $state(todayLocalISO());
  let renovSubmitting = $state(false);

  async function submitRenovacao(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const ano = Number(renovAnoStr);
    if (!Number.isInteger(ano)) {
      snackbarStore.show({
        text: "Informe um ano válido.",
        severity: "error",
      });
      return;
    }
    renovSubmitting = true;
    try {
      const payload: RenovacaoPayload = { ano, data: renovData };
      membro = await api.registrarRenovacao(id, payload);
      snackbarStore.show({
        text: "Renovação registrada.",
        severity: "info",
      });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      renovSubmitting = false;
    }
  }

  // --- editar (só secretario) ---
  let showEdit = $state(false);
  let editEndereco = $state("");
  let editTelefone = $state("");
  let editAutorizaImagem = $state(false);
  let editSubmitting = $state(false);

  function openEdit(): void {
    if (!membro) return;
    editEndereco = membro.endereco ?? "";
    editTelefone = membro.telefone ?? "";
    editAutorizaImagem = membro.autorizaImagem;
    showEdit = true;
  }

  async function submitEdit(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    editSubmitting = true;
    try {
      const payload: UpdateMembroPayload = {
        endereco: editEndereco.trim() === "" ? null : editEndereco.trim(),
        telefone: editTelefone.trim() === "" ? null : editTelefone.trim(),
        autorizaImagem: editAutorizaImagem,
      };
      membro = await api.updateMembro(id, payload);
      showEdit = false;
      snackbarStore.show({ text: "Membro atualizado.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      editSubmitting = false;
    }
  }

  // --- excluir (só secretario, com confirmação) ---
  let confirmingDelete = $state(false);
  let deleting = $state(false);

  async function confirmDelete(): Promise<void> {
    deleting = true;
    try {
      await api.deleteMembro(id);
      snackbarStore.show({ text: "Membro excluído.", severity: "info" });
      goto("/membros");
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      deleting = false;
    }
  }
</script>

<section class="page">
  <PageHeader
    title={membro?.name ?? "Membro"}
    backHref="/membros"
    backLabel="Membros"
  />

  {#if !loaded}
    <LoadingFeedback variant="spinner" label="Carregando membro…" />
  {:else if membro}
    {@const badge = membroStatusBadge(membro.emDia)}
    <div class="detalhe">
      <div class="detalhe-head">
        <StatusBadge status={badge.status} label={badge.label} />
        <span class="detalhe-registro"
          >Registrado em {formatDateBR(membro.dataRegistro)}</span
        >
      </div>

      {#if membro.nicknames.length > 0}
        <p class="detalhe-linha">
          <strong>Apelidos:</strong>
          {membro.nicknames.join(", ")}
        </p>
      {/if}
      {#if membro.contact !== undefined}
        <p class="detalhe-linha">
          <strong>Contato:</strong>
          {formatarContato(membro.contact) || "sem contato"}
        </p>
      {/if}
      {#if membro.endereco !== undefined}
        <p class="detalhe-linha">
          <strong>Endereço:</strong>
          {membro.endereco || "sem endereço"}
        </p>
      {/if}
      {#if membro.telefone !== undefined}
        <p class="detalhe-linha">
          <strong>Telefone (filiação):</strong>
          {formatarContato(membro.telefone) || "não informado"}
        </p>
      {/if}
      <p class="detalhe-linha">
        <strong>Autoriza uso de imagem:</strong>
        {membro.autorizaImagem ? "Sim" : "Não"}
      </p>

      {#if podeEditar}
        <div class="detalhe-acoes">
          <Button variant="tonal" type="button" onclick={openEdit}>
            Editar
          </Button>
          <Button
            variant="text"
            type="button"
            disabled={deleting}
            onclick={() => (confirmingDelete = true)}
          >
            Excluir
          </Button>
        </div>
      {/if}

      {#if showEdit}
        <form class="form-panel" onsubmit={submitEdit}>
          <h2 class="form-title">Editar membro</h2>
          <TextField label="Endereço" type="text" bind:value={editEndereco} />
          <TextField
            label="Telefone (filiação)"
            type="text"
            bind:value={editTelefone}
          />
          <label class="switch-row">
            <Switch bind:checked={editAutorizaImagem} />
            Autoriza uso de imagem
          </label>
          <div class="form-acoes">
            <Button variant="filled" type="submit" disabled={editSubmitting}>
              Salvar
            </Button>
            <Button
              variant="text"
              type="button"
              onclick={() => (showEdit = false)}
            >
              Cancelar
            </Button>
          </div>
        </form>
      {/if}

      {#if confirmingDelete}
        <div class="form-panel confirm">
          <h2 class="form-title">Confirmar exclusão</h2>
          <p class="confirm-body">
            <strong>{membro.name}</strong> será removido, junto com o histórico de
            renovações. A pessoa continua no catálogo.
          </p>
          <div class="form-acoes">
            <Button
              variant="filled"
              type="button"
              disabled={deleting}
              onclick={confirmDelete}
            >
              Excluir definitivamente
            </Button>
            <Button
              variant="text"
              type="button"
              disabled={deleting}
              onclick={() => (confirmingDelete = false)}
            >
              Cancelar
            </Button>
          </div>
        </div>
      {/if}
    </div>

    <section class="renovacoes">
      <h2 class="section-title">Renovações</h2>

      {#if membro.renovacoes.length === 0}
        <EmptyState
          icon="history"
          title="Nenhuma renovação registrada"
          description="O histórico de renovações aparece aqui."
        />
      {:else}
        <ul class="renov-list">
          {#each membro.renovacoes as r (r.ano)}
            <li class="renov-item">
              <span class="renov-ano">{r.ano}</span>
              <span class="renov-data">{formatDateBR(r.data)}</span>
            </li>
          {/each}
        </ul>
      {/if}

      <form class="form-panel" onsubmit={submitRenovacao}>
        <h2 class="form-title">Registrar renovação</h2>
        <TextField
          label="Ano"
          type="text"
          inputmode="numeric"
          bind:value={renovAnoStr}
          required
        />
        <DatePicker label="Data" bind:value={renovData} required />
        <div class="form-acoes">
          <Button variant="filled" type="submit" disabled={renovSubmitting}>
            Registrar
          </Button>
        </div>
      </form>
    </section>
  {/if}
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1.5rem;
  }
  .detalhe {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .detalhe-head {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    flex-wrap: wrap;
  }
  .detalhe-registro {
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .detalhe-linha {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .detalhe-acoes {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
    padding-top: 0.25rem;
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
  .confirm-body {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .section-title {
    margin: 0 0 0.75rem;
    font: var(--m3-title-medium);
    color: var(--m3c-on-surface);
  }
  .renovacoes {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }
  .renov-list {
    display: flex;
    flex-direction: column;
    gap: 0.375rem;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .renov-item {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    padding: 0.5rem 0.75rem;
    background: var(--m3c-surface-container-low);
    border-radius: 8px;
  }
  .renov-ano {
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
  }
  .renov-data {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
</style>
