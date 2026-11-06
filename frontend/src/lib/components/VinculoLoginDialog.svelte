<script lang="ts">
  import { Button } from "m3-svelte";
  import type { LoginInfo } from "$lib/types";
  import { api } from "$lib/api";
  import { snackbarStore } from "$lib/stores/snackbar";
  import PessoaPicker from "./pessoas/PessoaPicker.svelte";

  // Ações de vínculo por login (P5/D4): vincular anexa este login a uma
  // Pessoa existente do catálogo (união de papéis, D5); desvincular devolve o
  // login a uma Pessoa nova e vazia (D6). `onDone` é a única superfície de
  // saída — o pai (admin/+page.svelte) reage recarregando `listUsers()` em
  // vez de tentar corrigir o estado local incrementalmente: um vínculo pode
  // mexer em duas Pessoas de uma vez (origem e destino), e um desvínculo cria
  // uma Pessoa nova — não dá pra expressar isso como um replace de uma linha.
  type Props = {
    login: LoginInfo;
    onDone: () => void;
  };

  let { login, onDone }: Props = $props();

  type Modo = "fechado" | "vincular" | "desvincular";
  let modo = $state<Modo>("fechado");
  let salvando = $state(false);

  let destinoNome = $state("");
  let destinoContact = $state("");
  let destinoPessoaId = $state("");

  function abrirVincular(): void {
    destinoNome = "";
    destinoContact = "";
    destinoPessoaId = "";
    modo = "vincular";
  }

  function abrirDesvincular(): void {
    modo = "desvincular";
  }

  function fechar(): void {
    modo = "fechado";
  }

  async function confirmarVincular(): Promise<void> {
    if (destinoPessoaId === "") return;
    salvando = true;
    try {
      await api.vincularLogin(login.uid, destinoPessoaId);
      snackbarStore.show({
        text: `${login.displayName} vinculado(a) ao catálogo.`,
        severity: "info",
      });
      modo = "fechado";
      onDone();
    } catch (err: unknown) {
      snackbarStore.show({ text: (err as Error).message, severity: "error" });
    } finally {
      salvando = false;
    }
  }

  async function confirmarDesvincular(): Promise<void> {
    salvando = true;
    try {
      await api.desvincularLogin(login.uid);
      snackbarStore.show({
        text: `${login.displayName} desvinculado(a) — perdeu acesso.`,
        severity: "info",
      });
      modo = "fechado";
      onDone();
    } catch (err: unknown) {
      snackbarStore.show({ text: (err as Error).message, severity: "error" });
    } finally {
      salvando = false;
    }
  }
</script>

<div class="vinculo-actions">
  <button
    type="button"
    class="icon-btn"
    title="Vincular a outra pessoa"
    aria-label="Vincular {login.displayName} a outra pessoa"
    onclick={abrirVincular}
  >
    <span class="material-symbols-outlined" aria-hidden="true">link</span>
  </button>
  <button
    type="button"
    class="icon-btn"
    title="Desvincular"
    aria-label="Desvincular {login.displayName}"
    onclick={abrirDesvincular}
  >
    <span class="material-symbols-outlined" aria-hidden="true">link_off</span>
  </button>
</div>

{#if modo === "vincular"}
  <div class="vinculo-panel">
    <p class="vinculo-title">Vincular {login.displayName} a outra pessoa</p>
    <PessoaPicker
      bind:name={destinoNome}
      bind:contact={destinoContact}
      bind:pessoaId={destinoPessoaId}
      allowCreate={false}
    />
    <div class="actions">
      <Button
        variant="filled"
        type="button"
        disabled={destinoPessoaId === "" || salvando}
        onclick={confirmarVincular}
      >
        Vincular
      </Button>
      <Button variant="text" type="button" disabled={salvando} onclick={fechar}>
        Cancelar
      </Button>
    </div>
  </div>
{:else if modo === "desvincular"}
  <div class="vinculo-panel">
    <p class="vinculo-title">Desvincular {login.displayName}?</p>
    <p class="vinculo-aviso">
      O login perde os papéis atuais e passa a apontar para uma pessoa nova, sem
      acesso.
    </p>
    <div class="actions">
      <Button
        variant="filled"
        type="button"
        disabled={salvando}
        onclick={confirmarDesvincular}
      >
        Desvincular
      </Button>
      <Button variant="text" type="button" disabled={salvando} onclick={fechar}>
        Cancelar
      </Button>
    </div>
  </div>
{/if}

<style>
  .vinculo-actions {
    display: inline-flex;
    gap: 0.125rem;
  }
  .icon-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 28px;
    height: 28px;
    border: none;
    border-radius: 50%;
    background: transparent;
    color: var(--m3c-on-surface-variant);
    cursor: pointer;
  }
  .icon-btn:hover {
    background: color-mix(in srgb, var(--m3c-on-surface) 8%, transparent);
    color: var(--m3c-on-surface);
  }
  .icon-btn:focus-visible {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 2px;
  }
  .icon-btn .material-symbols-outlined {
    font-size: 16px;
  }
  .vinculo-panel {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    margin-top: 0.375rem;
    padding: 0.625rem;
    border: 1px solid var(--m3c-outline-variant);
    border-radius: var(--m3-shape-medium);
    background: var(--m3c-surface-container-low);
  }
  .vinculo-title {
    margin: 0;
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
  }
  .vinculo-aviso {
    margin: 0;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .actions {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
</style>
