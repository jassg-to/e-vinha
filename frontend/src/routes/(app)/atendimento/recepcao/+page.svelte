<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { Button, TextField } from "m3-svelte";
  import DatePicker from "$lib/components/DatePicker.svelte";
  import { Select } from "m3-svelte";
  import {
    api,
    type Agendamento,
    type AgendamentoStatus,
    type Atendente,
    type CreateAgendamentoPayload,
    type CheckinItem,
    type CheckinItemAgendamento,
    type CheckinItemPrescricao,
  } from "$lib/api";
  import { sessaoStore } from "$lib/stores/sessao";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import AgendamentoCard from "$lib/components/atendimento/AgendamentoCard.svelte";
  import CheckinPasseCard from "$lib/components/atendimento/CheckinPasseCard.svelte";
  import PessoaPicker from "$lib/components/pessoas/PessoaPicker.svelte";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { todayLocalISO, formatDateBR } from "$lib/format";
  import { casaNomeOuContato } from "$lib/buscaContato";

  const hoje = todayLocalISO();

  // af-passes-prescricoes (Passo 27): a Recepção passa a ser a lista de
  // check-in unificada — GET /checkin no lugar de listAgendamentos(hoje).
  // A ordenação (agendamentos por slot, depois prescrições/avulsos por nome)
  // já vem pronta do backend; o filtro por nome abaixo preserva a ordem.
  let itens = $state<CheckinItem[]>([]);
  let loaded = $state(false);

  // Filtro por nome OU por dígitos do contato — client-side sobre a lista já
  // carregada, sem round-trip (telefone-padrao-busca-final D8): "1234" acha o
  // item cujo contato termina em 1234, qualquer que seja a formatação gravada.
  let filtro = $state("");
  let itensFiltrados = $derived(
    filtro.trim() === ""
      ? itens
      : itens.filter((i) => casaNomeOuContato(i.name, filtro, i.contact)),
  );

  // Atendentes para o select de voluntário efetivo do emergencial. Lista vazia
  // é estado legítimo — o registro pode ser criado sem voluntário.
  let atendentes = $state<Atendente[]>([]);
  let atendenteOptions = $derived([
    { text: "Nenhum", value: "" },
    ...atendentes.map((a) => ({ text: a.nome, value: a.pessoaId })),
  ]);
  // Identidade do ator: a PESSOA, não o uid do login (AD-041).
  let atorPessoaId = $derived($sessaoStore.pessoaId ?? "");

  async function refetch(): Promise<void> {
    try {
      itens = await api.listCheckin(hoje);
      loaded = true;
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }

  async function fetchAtendentes(): Promise<void> {
    try {
      atendentes = await api.listAtendentes();
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }

  onMount(() => {
    refetch();
    fetchAtendentes();
  });

  // --- encaixe (mesmo comportamento e validações da gerência) ---
  let showWalkinForm = $state(false);
  let walkinName = $state("");
  let walkinContact = $state("");
  // Vínculo com o catálogo (catalogo-pessoas); "" = sem vínculo.
  let walkinPessoaId = $state("");
  // Encaixe não é necessariamente de hoje (BR-AF-AGD-004: hoje até 15 dias
  // atrás) — vem preenchido com hoje, mas a recepção pode ajustar. Se a data
  // não for hoje, o item não aparece nesta lista (ela é exclusivamente "hoje").
  let walkinDate = $state(hoje);
  let walkinNotes = $state("");
  let walkinSubmitting = $state(false);

  function openWalkinForm(): void {
    showWalkinForm = !showWalkinForm;
    // Os três mini-forms do toolbar são mutuamente exclusivos.
    showEmergencialForm = false;
    showNovaPessoaForm = false;
    if (showWalkinForm) walkinDate = todayLocalISO();
  }

  async function submitWalkin(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (walkinDate === "") {
      snackbarStore.show({ text: "Selecione uma data.", severity: "error" });
      return;
    }
    if (walkinPessoaId === "") {
      snackbarStore.show({
        text: "Selecione ou crie uma pessoa para continuar.",
        severity: "error",
      });
      return;
    }
    walkinSubmitting = true;
    try {
      const payload: CreateAgendamentoPayload = {
        date: walkinDate,
        walkin: true,
        pessoaId: walkinPessoaId,
      };
      if (walkinNotes.trim() !== "") payload.notes = walkinNotes;
      await api.createAgendamento(payload);
      walkinName = "";
      walkinContact = "";
      walkinPessoaId = "";
      walkinDate = todayLocalISO();
      walkinNotes = "";
      showWalkinForm = false;
      await refetch();
      snackbarStore.show({ text: "Encaixe registrado.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      walkinSubmitting = false;
    }
  }

  // --- emergencial (BR-AF-AGD-005): quem chega em crise na porta. Data = hoje,
  // sem slot, nasce realizado. Indicar voluntário efetivo trava o registro na
  // hora — daí a confirmação inline antes de salvar.
  let showEmergencialForm = $state(false);
  let emergName = $state("");
  let emergContact = $state("");
  let emergPessoaId = $state("");
  let emergNotes = $state("");
  let emergActualVolunteer = $state("");
  let emergSubmitting = $state(false);
  let confirmandoEmergTrava = $state(false);
  let emergTravaParaTerceiro = $derived(
    emergActualVolunteer !== "" && emergActualVolunteer !== atorPessoaId,
  );
  let nomeEmergActualVolunteer = $derived(
    atendentes.find((a) => a.pessoaId === emergActualVolunteer)?.nome ?? "",
  );

  function openEmergencialForm(): void {
    showEmergencialForm = !showEmergencialForm;
    showWalkinForm = false;
    showNovaPessoaForm = false;
    confirmandoEmergTrava = false;
  }

  async function submitEmergencial(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    // Guard manual: requireVinculo no PessoaPicker é só aviso visual, e desde a
    // P7 o backend responde 400 "pessoa é obrigatória". Espelha submitWalkin.
    if (emergPessoaId === "") {
      snackbarStore.show({
        text: "Selecione ou crie uma pessoa para continuar.",
        severity: "error",
      });
      return;
    }
    if (emergTravaParaTerceiro && !confirmandoEmergTrava) {
      confirmandoEmergTrava = true;
      return;
    }
    emergSubmitting = true;
    try {
      const payload: CreateAgendamentoPayload = {
        date: hoje,
        walkin: false,
        emergency: true,
        pessoaId: emergPessoaId,
      };
      if (emergActualVolunteer !== "") {
        payload.actualVolunteerPessoaId = emergActualVolunteer;
      }
      if (emergNotes.trim() !== "") payload.notes = emergNotes;
      await api.createAgendamento(payload);
      emergName = "";
      emergContact = "";
      emergPessoaId = "";
      emergNotes = "";
      emergActualVolunteer = "";
      confirmandoEmergTrava = false;
      showEmergencialForm = false;
      await refetch();
      snackbarStore.show({
        text: "Atendimento emergencial registrado.",
        severity: "info",
      });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      emergSubmitting = false;
    }
  }

  // --- Nova pessoa para passe (af-passes-prescricoes, PSS-002/A7): forma
  // "pessoaId + sessionDate" de POST /passes — pessoaId vem do PessoaPicker
  // que acabou de buscar, então o backend REJEITA tombstone (corrida), e a
  // vinculação automática à série ativa (R1-B5) acontece server-side sem a
  // tela precisar saber se a pessoa tem série ou não.
  let showNovaPessoaForm = $state(false);
  let novaPessoaName = $state("");
  let novaPessoaContact = $state("");
  let novaPessoaPessoaId = $state("");
  let novaPessoaSubmitting = $state(false);

  function openNovaPessoaForm(): void {
    showNovaPessoaForm = !showNovaPessoaForm;
    showWalkinForm = false;
    showEmergencialForm = false;
  }

  async function submitNovaPessoa(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (novaPessoaPessoaId === "") {
      snackbarStore.show({
        text: "Selecione ou crie uma pessoa para continuar.",
        severity: "error",
      });
      return;
    }
    novaPessoaSubmitting = true;
    try {
      await api.registrarPasse({
        pessoaId: novaPessoaPessoaId,
        sessionDate: hoje,
      });
      novaPessoaName = "";
      novaPessoaContact = "";
      novaPessoaPessoaId = "";
      showNovaPessoaForm = false;
      await refetch();
      snackbarStore.show({ text: "Passe registrado.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      novaPessoaSubmitting = false;
    }
  }

  // --- ações de passe (as três fontes) ---

  async function receberPasseAgendamento(
    item: CheckinItemAgendamento,
  ): Promise<void> {
    try {
      await api.registrarPasse({
        appointmentId: item.agendamento.id,
        sessionDate: hoje,
      });
      await refetch();
      snackbarStore.show({ text: "Passe registrado.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }

  async function receberPassePrescricao(
    item: CheckinItemPrescricao,
  ): Promise<void> {
    try {
      await api.registrarPasse({
        prescricaoId: item.prescricao.id,
        sessionDate: hoje,
      });
      await refetch();
      snackbarStore.show({ text: "Passe registrado.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }

  // excluirPasseHoje: alvo é SEMPRE passeHojeId (R1-W1) — com dois passes do
  // dia para a mesma pessoa, é o mais recente, não necessariamente o id do
  // passe que este item específico carrega.
  async function excluirPasseHoje(passeHojeId: string): Promise<void> {
    if (passeHojeId === "") return;
    try {
      const resultado = await api.excluirPasse(passeHojeId);
      await refetch();
      // A8: quando a reversão de concluida→ativo é SUPRIMIDA pela
      // precedência de PSS-007, o motivo explica por que a série não voltou
      // — sem isto a operadora concluiria que a exclusão falhou.
      snackbarStore.show({
        text: resultado.motivo || "Passe excluído.",
        severity: "info",
      });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }

  async function cancelarPrescricao(prescricaoId: string): Promise<void> {
    try {
      await api.cancelarPrescricao(prescricaoId);
      await refetch();
      snackbarStore.show({
        text: "Prescrição cancelada.",
        severity: "info",
      });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }

  // abrirHistorico: navega para a rota de histórico (Passo 32) com a pessoa
  // pré-selecionada — o card não conhece rotas, só emite o pessoaId.
  function abrirHistorico(pessoaId: string): void {
    goto(`/atendimento/passes?pessoaId=${encodeURIComponent(pessoaId)}`);
  }

  // --- ações rápidas de porta (agendamento) ---
  async function handleSetStatus(
    ag: Agendamento,
    status: AgendamentoStatus,
  ): Promise<void> {
    try {
      await api.updateAgendamento(ag.id, { status });
      await refetch();
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }

  // Atalhos que navegam para a gerência com o form de novo agendamento
  // pré-preenchido (?novo=1&nome=&contato= — contrato lido no mount de lá).
  // `remarcarDe` (opcional) leva o id do original para a gerência marcá-lo
  // remarcado só quando o novo for criado (ver handleRemarcar).
  function gotoNovoPrefill(ag: Agendamento, remarcarDeId?: string): void {
    const params = new URLSearchParams({ novo: "1", nome: ag.name });
    if (ag.contact) params.set("contato", ag.contact);
    if (ag.pessoaId) params.set("pessoaId", ag.pessoaId);
    if (remarcarDeId) params.set("remarcarDe", remarcarDeId);
    goto(`/atendimento/agendamentos?${params.toString()}`);
  }

  // BR-AF-AGD-010: navega para a marcação nova pré-preenchida. NÃO marca
  // remarcado aqui — o status do original só muda quando o novo agendamento é
  // criado com sucesso na gerência (via ?remarcarDe=), evitando um `remarcado`
  // órfão se a recepcionista abandonar o formulário.
  function handleRemarcar(ag: Agendamento): void {
    gotoNovoPrefill(ag, ag.id);
  }
</script>

<section class="page">
  <PageHeader
    title="Recepção"
    subtitle={formatDateBR(hoje)}
    backHref="/atendimento"
    backLabel="Atendimento Fraterno"
  />

  <div class="toolbar">
    <Button variant="tonal" type="button" onclick={openWalkinForm}>
      <span class="material-symbols-outlined" aria-hidden="true">add</span>
      Encaixe
    </Button>
    <Button variant="tonal" type="button" onclick={openEmergencialForm}>
      <span class="material-symbols-outlined" aria-hidden="true">warning</span>
      Emergencial
    </Button>
    <Button variant="tonal" type="button" onclick={openNovaPessoaForm}>
      <span class="material-symbols-outlined" aria-hidden="true"
        >volunteer_activism</span
      >
      Nova pessoa para passe
    </Button>
  </div>

  {#if showWalkinForm}
    <form class="form-panel" onsubmit={submitWalkin}>
      <h2 class="form-title">Registrar encaixe</h2>
      <PessoaPicker
        bind:name={walkinName}
        bind:contact={walkinContact}
        bind:pessoaId={walkinPessoaId}
        required
        requireVinculo
      />
      <DatePicker label="Data" bind:value={walkinDate} required />
      <TextField label="Observação" type="text" bind:value={walkinNotes} />
      <div class="form-acoes">
        <Button variant="filled" type="submit" disabled={walkinSubmitting}>
          Registrar
        </Button>
        <Button
          variant="text"
          type="button"
          onclick={() => (showWalkinForm = false)}
        >
          Cancelar
        </Button>
      </div>
    </form>
  {/if}

  {#if showEmergencialForm}
    <form class="form-panel" onsubmit={submitEmergencial}>
      <h2 class="form-title">Registrar atendimento emergencial</h2>
      <PessoaPicker
        bind:name={emergName}
        bind:contact={emergContact}
        bind:pessoaId={emergPessoaId}
        required
        requireVinculo
      />
      <Select
        label="Voluntário que realizou"
        bind:value={emergActualVolunteer}
        options={atendenteOptions}
      />
      <TextField label="Observação" type="text" bind:value={emergNotes} />
      {#if confirmandoEmergTrava}
        <div class="aviso-trava">
          <p class="aviso-texto">
            Este atendimento ficará travado assim que for salvo: somente
            {nomeEmergActualVolunteer} poderá editá-lo. Você não conseguirá corrigi-lo
            depois.
          </p>
        </div>
      {/if}
      <div class="form-acoes">
        <Button variant="filled" type="submit" disabled={emergSubmitting}>
          {confirmandoEmergTrava ? "Confirmar e salvar" : "Registrar"}
        </Button>
        <Button
          variant="text"
          type="button"
          onclick={() => (showEmergencialForm = false)}
        >
          Cancelar
        </Button>
      </div>
    </form>
  {/if}

  {#if showNovaPessoaForm}
    <form class="form-panel" onsubmit={submitNovaPessoa}>
      <h2 class="form-title">Nova pessoa para passe</h2>
      <PessoaPicker
        bind:name={novaPessoaName}
        bind:contact={novaPessoaContact}
        bind:pessoaId={novaPessoaPessoaId}
        required
        requireVinculo
      />
      <div class="form-acoes">
        <Button variant="filled" type="submit" disabled={novaPessoaSubmitting}>
          Registrar passe
        </Button>
        <Button
          variant="text"
          type="button"
          onclick={() => (showNovaPessoaForm = false)}
        >
          Cancelar
        </Button>
      </div>
    </form>
  {/if}

  <TextField
    label="Filtrar por nome ou telefone"
    type="text"
    bind:value={filtro}
  />

  {#if !loaded}
    <LoadingFeedback variant="spinner" label="Carregando a lista de hoje…" />
  {:else if itens.length === 0}
    <EmptyState
      icon="door_open"
      title="Ninguém marcado para hoje"
      description="Se alguém chegar sem agendamento, registre um encaixe ou um passe avulso."
    />
  {:else if itensFiltrados.length === 0}
    <EmptyState icon="search_off" title="Nenhum resultado para o filtro">
      <Button variant="text" type="button" onclick={() => (filtro = "")}>
        Limpar filtro
      </Button>
    </EmptyState>
  {:else}
    <div class="list">
      {#each itensFiltrados as item (item.pessoaId + item.tipo + (item.tipo === "agendamento" ? item.agendamento.id : item.tipo === "prescricao" ? item.prescricao.id : item.passe.id))}
        {#if item.tipo === "agendamento"}
          <AgendamentoCard
            agendamento={item.agendamento}
            variant="recepcao"
            {atorPessoaId}
            recebeuPasseHoje={item.recebeuPasseHoje}
            onSetStatus={(status) => handleSetStatus(item.agendamento, status)}
            onRemarcar={() => handleRemarcar(item.agendamento)}
            onConsultaSeguinte={() => gotoNovoPrefill(item.agendamento)}
            onReceberPasse={() => receberPasseAgendamento(item)}
            onDesfazerPasseHoje={() => excluirPasseHoje(item.passeHojeId)}
          />
        {:else}
          <CheckinPasseCard
            {item}
            onReceberPasse={item.tipo === "prescricao"
              ? () => receberPassePrescricao(item)
              : undefined}
            onDesfazerPasseHoje={() => excluirPasseHoje(item.passeHojeId)}
            onCancelarPrescricao={item.tipo === "prescricao"
              ? () => cancelarPrescricao(item.prescricao.id)
              : undefined}
            onAbrirHistorico={() => abrirHistorico(item.pessoaId)}
          />
        {/if}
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
  .form-acoes {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  .aviso-trava {
    padding: 0.75rem;
    background: color-mix(in srgb, var(--m3c-tertiary) 12%, transparent);
    border-radius: 8px;
  }
  .aviso-texto {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .list {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
</style>
