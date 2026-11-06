<script lang="ts">
  import { onMount } from "svelte";
  import { SvelteSet, SvelteMap } from "svelte/reactivity";
  import { goto } from "$app/navigation";
  import { Button } from "m3-svelte";
  import { sessaoStore } from "$lib/stores/sessao";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { api } from "$lib/api";
  import type { PessoaUsuario } from "$lib/types";
  import { mesclarLista, aplicarLinha, novosIds } from "$lib/painelRealtime";
  import {
    abrirStreamUsuarios,
    type EstadoStream,
  } from "$lib/realtime/usuariosStream";
  import AdminUserRow from "$lib/components/AdminUserRow.svelte";
  import AdminUserCard from "$lib/components/AdminUserCard.svelte";
  import PageHeader from "$lib/components/PageHeader.svelte";

  // Duração do realce de "conta nova" (D11) — deve bater com a transição
  // CSS de AdminUserRow/AdminUserCard (1.5s de esmaecimento após a classe
  // sair, então 4s de exibição dá folga confortável pro olho notar antes de
  // começar a sumir).
  const REALCE_MS = 4000;

  type Filter =
    | "todos"
    | "ativos"
    | "aguardando"
    | "almoco"
    | "atendimento"
    | "gestao"
    | "membros";

  const FILTERS: { value: Filter; label: string }[] = [
    { value: "todos", label: "Todos" },
    { value: "ativos", label: "Ativos" },
    { value: "aguardando", label: "Aguardando" },
    { value: "almoco", label: "Almoço" },
    { value: "atendimento", label: "Atendimento" },
    { value: "gestao", label: "Gestão" },
    { value: "membros", label: "Membros" },
  ];

  let pessoas = $state<PessoaUsuario[]>([]);
  let activeFilter = $state<Filter>("todos");

  // listasDoStream conta as "lista" aplicadas pelo stream — reload() (GET)
  // guarda o valor ANTES do fetch e descarta a resposta se ele mudou
  // enquanto o GET estava em voo (D10, "GET × stream", R1-W1): o stream já
  // entregou algo pelo menos tão recente, ou vai entregar o recálculo
  // disparado pela própria mutação que motivou o reload.
  let listasDoStream = $state(0);
  // realcados: ids com o realce de "conta nova" ativo (D11). SvelteSet, não
  // `$state(new Set())` mutado — um Set mutado dentro de $state() não é
  // reativo no Svelte 5 (precedente: ReservaItemsEditor.svelte).
  const realcados = new SvelteSet<string>();
  const realceTimers = new SvelteMap<string, ReturnType<typeof setTimeout>>();

  let estadoStream = $state<EstadoStream>("conectando");

  async function reload(): Promise<void> {
    const contadorAoDisparar = listasDoStream;
    try {
      const resposta = await api.listUsers();
      if (listasDoStream !== contadorAoDisparar) return; // stream já entregou algo mais novo
      pessoas = mesclarLista(pessoas, resposta);
    } catch {
      snackbarStore.show({
        text: "Erro ao carregar usuários.",
        severity: "error",
      });
    }
  }

  onMount(() => {
    // Síncrono de propósito (R1-W4): um callback async devolve Promise, e o
    // Svelte ignora o valor de retorno — o cleanup abaixo nunca rodaria, e o
    // stream ficaria aberto depois de navegar pra outra rota.
    reload();
    const fecharStream = abrirStreamUsuarios({
      onLista: (lista) => {
        for (const id of novosIds(pessoas, lista)) {
          realcados.add(id);
          const antigo = realceTimers.get(id);
          if (antigo) clearTimeout(antigo);
          realceTimers.set(
            id,
            setTimeout(() => {
              realcados.delete(id);
              realceTimers.delete(id);
            }, REALCE_MS),
          );
        }
        listasDoStream += 1;
        pessoas = mesclarLista(pessoas, lista);
      },
      onEstado: (estado) => {
        estadoStream = estado;
      },
    });

    return () => {
      fecharStream();
      for (const timer of realceTimers.values()) clearTimeout(timer);
      realceTimers.clear();
    };
  });

  let displayed = $derived.by(() => {
    switch (activeFilter) {
      case "ativos":
        return pessoas.filter((p) => Object.keys(p.roles).length > 0);
      case "aguardando":
        return pessoas.filter((p) => Object.keys(p.roles).length === 0);
      case "almoco":
        return pessoas.filter((p) => p.roles?.almoco);
      case "atendimento":
        return pessoas.filter((p) => p.roles?.atendimento);
      case "gestao":
        return pessoas.filter((p) => p.roles?.gestao);
      case "membros":
        return pessoas.filter((p) => p.roles?.membros);
      default:
        return pessoas;
    }
  });

  let viewerRoles = $derived($sessaoStore.roles);

  async function onAlmocoChange(
    pessoaId: string,
    value: string,
  ): Promise<void> {
    try {
      const updated = await api.patchRoles(pessoaId, {
        almoco: value || null,
      });
      pessoas = aplicarLinha(pessoas, updated);
    } catch (err: unknown) {
      snackbarStore.show({
        text: (err as Error).message,
        severity: "error",
      });
    }
  }

  async function onAtendimentoChange(
    pessoaId: string,
    value: string,
  ): Promise<void> {
    try {
      const updated = await api.patchRoles(pessoaId, {
        atendimento: value || null,
      });
      pessoas = aplicarLinha(pessoas, updated);
    } catch (err: unknown) {
      snackbarStore.show({
        text: (err as Error).message,
        severity: "error",
      });
    }
  }

  async function onGestaoChange(
    pessoaId: string,
    value: string,
  ): Promise<void> {
    try {
      const updated = await api.patchRoles(pessoaId, {
        gestao: value || null,
      });
      pessoas = aplicarLinha(pessoas, updated);
    } catch (err: unknown) {
      snackbarStore.show({
        text: (err as Error).message,
        severity: "error",
      });
    }
  }

  async function onMembrosChange(
    pessoaId: string,
    value: string,
  ): Promise<void> {
    try {
      const updated = await api.patchRoles(pessoaId, {
        membros: value || null,
      });
      pessoas = aplicarLinha(pessoas, updated);
    } catch (err: unknown) {
      snackbarStore.show({
        text: (err as Error).message,
        severity: "error",
      });
    }
  }
</script>

<section class="page">
  <PageHeader title="Painel Administrativo">
    <!-- O botão "Mesclar duplicatas" saiu na catalogo-pessoas-crud: a
         ferramenta mudou de casa para /membros/pessoas, alcançável pelo drawer
         e pelo hub. Não vira link novo aqui porque a mesclagem deixou de ser
         ferramenta do painel admin. -->
    {#if $sessaoStore.roles.gestao === "admin"}
      <Button variant="text" onclick={() => goto("/admin/auditoria")}>
        Ver log de auditoria
      </Button>
    {/if}
  </PageHeader>

  {#if estadoStream === "indisponivel"}
    <p class="stream-aviso" role="status">
      Atualização automática indisponível — recarregue para ver mudanças.
    </p>
  {/if}

  <div class="toolbar">
    <div class="filter-chips" role="group" aria-label="Filtrar usuários">
      {#each FILTERS as f (f.value)}
        {@const active = activeFilter === f.value}
        <button
          type="button"
          class="filter-chip"
          class:active
          aria-pressed={active}
          onclick={() => (activeFilter = f.value)}
        >
          {f.label}
        </button>
      {/each}
    </div>
  </div>

  <div class="desktop-only">
    <table>
      <thead>
        <tr>
          <th>Pessoa</th>
          <th>Almoço</th>
          <th>Atendimento</th>
          <th>Gestão</th>
          <th>Membros</th>
        </tr>
      </thead>
      <tbody>
        {#each displayed as pessoa (pessoa.pessoaId)}
          <AdminUserRow
            {pessoa}
            {viewerRoles}
            {onGestaoChange}
            {onAlmocoChange}
            {onAtendimentoChange}
            {onMembrosChange}
            onVinculoChange={reload}
            realcado={realcados.has(pessoa.pessoaId)}
          />
        {/each}
      </tbody>
    </table>
  </div>

  <div class="mobile-only">
    {#each displayed as pessoa (pessoa.pessoaId)}
      <AdminUserCard
        {pessoa}
        {viewerRoles}
        {onGestaoChange}
        {onAlmocoChange}
        {onAtendimentoChange}
        {onMembrosChange}
        onVinculoChange={reload}
        realcado={realcados.has(pessoa.pessoaId)}
      />
    {/each}
  </div>

  <p class="hint">
    Clique num papel para conceder acesso · Clique novamente para revogar
  </p>
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }
  .toolbar {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 1rem;
    flex-wrap: wrap;
  }
  .filter-chips {
    display: flex;
    flex-wrap: nowrap;
    gap: 0.375rem;
    overflow-x: auto;
    scrollbar-width: none;
    -webkit-overflow-scrolling: touch;
    justify-content: flex-end;
  }
  .filter-chips::-webkit-scrollbar {
    display: none;
  }
  .filter-chip {
    display: inline-flex;
    align-items: center;
    height: 32px;
    padding: 0 0.75rem;
    border: 1px solid var(--m3c-outline);
    border-radius: var(--m3-shape-full);
    background: transparent;
    color: var(--m3c-on-surface-variant);
    font: var(--m3-label-large);
    cursor: pointer;
    transition:
      background-color 120ms ease,
      color 120ms ease,
      border-color 120ms ease;
    white-space: nowrap;
  }
  .filter-chip:hover:not(.active) {
    background: color-mix(in srgb, var(--m3c-on-surface) 8%, transparent);
    color: var(--m3c-on-surface);
  }
  .filter-chip:focus-visible {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 2px;
  }
  .filter-chip.active {
    background: var(--m3c-secondary-container);
    border-color: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
    font-weight: 600;
  }
  .hint {
    margin: 0;
    font: var(--m3-label-small);
    font-size: 0.625rem;
    font-weight: 400;
    color: var(--m3c-on-surface-variant);
    opacity: 0.6;
  }
  /* Faixa discreta (D11) — não é snackbar, some sozinha quando volta a
     "ativo" (onEstado chama de novo e o {#if} deixa de renderizar). */
  .stream-aviso {
    margin: 0;
    padding: 0.5rem 0.75rem;
    border-radius: var(--m3-shape-small);
    background: var(--m3c-surface-container-high);
    color: var(--m3c-on-surface-variant);
    font: var(--m3-label-medium);
  }
  table {
    width: 100%;
    border-collapse: collapse;
    background: var(--m3c-surface-container-low);
    color: var(--m3c-on-surface);
    border-radius: var(--m3-shape-medium);
    overflow: hidden;
  }
  th {
    text-align: left;
    padding: 0.75rem;
    background: var(--m3c-surface-container-high);
    color: var(--m3c-on-surface);
    font: var(--m3-title-small);
    font-weight: 700;
  }
  :global(tbody tr:nth-child(even)) {
    background: color-mix(in srgb, var(--m3c-on-surface) 4%, transparent);
  }
  .desktop-only {
    display: block;
  }
  .mobile-only {
    display: none;
    flex-direction: column;
    background: var(--m3c-surface-container-low);
    border-radius: var(--m3-shape-medium);
    padding: 0 0.75rem;
    overflow: hidden;
  }
  @media (max-width: 599px) {
    .desktop-only {
      display: none;
    }
    .mobile-only {
      display: flex;
    }
    .toolbar {
      justify-content: flex-start;
    }
    .filter-chips {
      display: grid;
      grid-template-columns: repeat(3, 1fr);
      overflow-x: unset;
      width: 100%;
    }
    .filter-chip {
      justify-content: center;
      width: 100%;
    }
  }
</style>
