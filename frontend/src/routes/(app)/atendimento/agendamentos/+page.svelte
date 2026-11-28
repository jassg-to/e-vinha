<script lang="ts">
  import { onMount } from "svelte";
  import { page } from "$app/stores";
  import { Button, TextField, Select } from "m3-svelte";
  import DatePicker from "$lib/components/DatePicker.svelte";
  import {
    api,
    type Agendamento,
    type AgendamentoStatus,
    type Atendente,
    type CreateAgendamentoPayload,
    type UpdateAgendamentoPayload,
    type InscricaoView,
  } from "$lib/api";
  import { sessaoStore } from "$lib/stores/sessao";
  import { rotuloTipo, formatarPeriodo } from "$lib/servicosMensais";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import { formatDateBR, todayLocalISO } from "$lib/format";
  import {
    contarOcupacaoSlot,
    edicaoEntraNoSlot,
    LIMITE_RECOMENDADO_POR_SLOT,
  } from "$lib/ocupacaoSlot";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import AgendamentoCard from "$lib/components/atendimento/AgendamentoCard.svelte";
  import PrescreverPassesForm from "$lib/components/atendimento/PrescreverPassesForm.svelte";
  import ServicoMensalPicker from "$lib/components/atendimento/ServicoMensalPicker.svelte";
  import PessoaPicker from "$lib/components/pessoas/PessoaPicker.svelte";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { patchPessoaId } from "$lib/vinculo";
  import { formatarContato } from "$lib/contato";

  const SLOT_CHOICES = [
    { text: "18:10", value: "18:10" },
    { text: "18:35", value: "18:35" },
    { text: "19:00", value: "19:00" },
    { text: "19:30", value: "19:30" },
  ];
  const NOVO_SLOT_OPTIONS = [
    { text: "Selecione um horário", value: "" },
    ...SLOT_CHOICES,
  ];
  const EDIT_SLOT_OPTIONS = [
    { text: "Sem slot (walk-in)", value: "" },
    ...SLOT_CHOICES,
  ];
  const STATUS_OPTIONS = [
    { text: "Agendado", value: "agendado" },
    { text: "Confirmado", value: "confirmado" },
    { text: "Walk-in", value: "walk-in" },
    { text: "Realizado", value: "realizado" },
    { text: "Cancelado", value: "cancelado" },
    { text: "Remarcado", value: "remarcado" },
    { text: "Não compareceu", value: "no-show" },
  ];

  let agendamentos = $state<Agendamento[]>([]);
  let loaded = $state(false);

  // Atendentes para os selects de voluntário (GET /atendimento/atendentes).
  // Lista vazia é estado legítimo: os selects ficam só com "Nenhum" e a
  // criação/edição segue possível sem voluntário.
  let atendentes = $state<Atendente[]>([]);
  let atendenteOptions = $derived([
    { text: "Nenhum", value: "" },
    ...atendentes.map((a) => ({ text: a.nome, value: a.pessoaId })),
  ]);
  // Identidade do ator: a PESSOA, não o uid (AD-041). Alimenta o Card por prop
  // e o aviso de trava dos forms.
  let atorPessoaId = $derived($sessaoStore.pessoaId ?? "");

  async function refetch(): Promise<void> {
    try {
      agendamentos = await api.listAgendamentos();
      loaded = true;
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }

  // Falha ao listar atendentes não bloqueia a tela — só deixa os selects
  // vazios; o backend rejeita qualquer id inválido de qualquer forma.
  async function fetchAtendentes(): Promise<void> {
    try {
      atendentes = await api.listAtendentes();
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }

  // ?novo=1&nome=&contato=&remarcarDe=: contrato dos atalhos da Recepção
  // (remarcar / consulta seguinte) — abre o form de novo agendamento
  // pré-preenchido. `remarcarDe` (só no atalho Remarcar) carrega o id do
  // original, que só vira `remarcado` quando o novo for criado (submitNovo).
  onMount(() => {
    const params = $page.url.searchParams;
    if (params.get("novo") === "1") {
      novoName = params.get("nome") ?? "";
      novoContact = params.get("contato") ?? "";
      novoPessoaId = params.get("pessoaId") ?? "";
      remarcandoDeId = params.get("remarcarDe");
      showNovoForm = true;
    }
    refetch();
    fetchAtendentes();
  });

  // --- walk-in (encaixe) ---
  let showWalkinForm = $state(false);
  let walkinName = $state("");
  let walkinContact = $state("");
  // Vínculo com o catálogo (catalogo-pessoas); "" = sem vínculo.
  let walkinPessoaId = $state("");
  // Encaixe não é necessariamente de hoje (BR-AF-AGD-004: hoje até 15 dias
  // atrás) — vem preenchido com hoje, mas a recepção pode ajustar.
  let walkinDate = $state(todayLocalISO());
  let walkinNotes = $state("");
  let walkinSubmitting = $state(false);

  function openWalkinForm(): void {
    showWalkinForm = !showWalkinForm;
    showNovoForm = false;
    editingId = null;
    remarcandoDeId = null;
    prescrevendoId = null;
    encaminhandoId = null;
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

  // --- novo agendamento regular ---
  let showNovoForm = $state(false);
  let novoName = $state("");
  let novoContact = $state("");
  // Vínculo com o catálogo (catalogo-pessoas); "" = sem vínculo.
  let novoPessoaId = $state("");
  let novoDate = $state("");
  let novoSlot = $state("");
  let novoNotes = $state("");
  let novoSubmitting = $state(false);
  // Emergencial (BR-AF-AGD-005): esconde o slot e libera qualquer data. O
  // PessoaPicker continua — pessoaId é obrigatório em toda criação (P7).
  let novoEmergencial = $state(false);
  let novoPlannedVolunteer = $state("");
  // Voluntário efetivo só faz sentido no ramo emergencial (é o único que nasce
  // realizado); nos demais, entra depois pela edição.
  let novoActualVolunteer = $state("");
  // Confirmação inline (não há Dialog reutilizável no projeto): apontar
  // terceiro como voluntário efetivo de um emergencial trava o registro na
  // hora, inclusive para quem está criando.
  let confirmandoNovoTrava = $state(false);
  // Aviso de slot acima do recomendado (BR-AF-AGD-003, AD-072): confirmação
  // em dois passos amarrada a (date|slot) — mudar data/horário descarta.
  let novoSlotAvisoChave = $state<string | null>(null);
  let novoSlotAvisoQtd = $state(0);
  let confirmandoNovoSlot = $derived(
    novoSlotAvisoChave !== null &&
      novoSlotAvisoChave === `${novoDate}|${novoSlot}`,
  );
  let novoTravaParaTerceiro = $derived(
    novoEmergencial &&
      novoActualVolunteer !== "" &&
      novoActualVolunteer !== atorPessoaId,
  );
  let nomeNovoActualVolunteer = $derived(
    atendentes.find((a) => a.pessoaId === novoActualVolunteer)?.nome ?? "",
  );
  // Quando o form novo foi aberto via "Remarcar", guarda o id do agendamento
  // de origem: ele só vira `remarcado` quando o novo for criado (submitNovo).
  // Qualquer caminho que abandone/troque o form novo limpa este id, para não
  // remarcar por engano um agendamento não relacionado.
  let remarcandoDeId = $state<string | null>(null);

  function openNovoForm(): void {
    showNovoForm = !showNovoForm;
    showWalkinForm = false;
    editingId = null;
    remarcandoDeId = null;
    confirmandoNovoTrava = false;
    novoSlotAvisoChave = null;
    prescrevendoId = null;
    encaminhandoId = null;
  }

  function closeNovoForm(): void {
    showNovoForm = false;
    remarcandoDeId = null;
    confirmandoNovoTrava = false;
    novoSlotAvisoChave = null;
  }

  async function submitNovo(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (novoDate === "") {
      snackbarStore.show({ text: "Selecione uma data.", severity: "error" });
      return;
    }
    // Emergencial não tem slot — o backend rejeita se vier um.
    if (!novoEmergencial && novoSlot === "") {
      snackbarStore.show({
        text: "Selecione um horário.",
        severity: "error",
      });
      return;
    }
    if (novoPessoaId === "") {
      snackbarStore.show({
        text: "Selecione ou crie uma pessoa para continuar.",
        severity: "error",
      });
      return;
    }
    // Aviso inline antes de gravar: o registro trava na hora e sai das mãos de
    // quem está criando. Confirmar é um segundo submit.
    if (novoTravaParaTerceiro && !confirmandoNovoTrava) {
      confirmandoNovoTrava = true;
      return;
    }
    if (!novoEmergencial && !confirmandoNovoSlot) {
      novoSubmitting = true;
      let qtd = 0;
      try {
        const doDia = await api.listAgendamentos(novoDate);
        qtd = contarOcupacaoSlot(doDia, novoDate, novoSlot, null);
      } catch {
        // Aviso é consultivo (AD-072, Architect D4): falha na consulta não
        // bloqueia — a API aceita de qualquer forma.
        qtd = 0;
      } finally {
        novoSubmitting = false;
      }
      if (qtd >= LIMITE_RECOMENDADO_POR_SLOT) {
        novoSlotAvisoQtd = qtd;
        novoSlotAvisoChave = `${novoDate}|${novoSlot}`;
        return;
      }
    }
    novoSubmitting = true;
    try {
      const payload: CreateAgendamentoPayload = {
        date: novoDate,
        walkin: false,
        pessoaId: novoPessoaId,
      };
      if (novoEmergencial) {
        payload.emergency = true;
        if (novoActualVolunteer !== "") {
          payload.actualVolunteerPessoaId = novoActualVolunteer;
        }
      } else {
        payload.slot = novoSlot as CreateAgendamentoPayload["slot"];
      }
      if (novoPlannedVolunteer !== "") {
        payload.plannedVolunteerPessoaId = novoPlannedVolunteer;
      }
      if (novoNotes.trim() !== "") payload.notes = novoNotes;
      await api.createAgendamento(payload);
      // BR-AF-AGD-010: o original só vira `remarcado` agora, depois que o novo
      // foi criado. Se este PATCH falhar, o novo já existe e o original fica
      // ativo (recuperável via Editar) — o catch abaixo mostra o erro.
      const eraRemarcacao = remarcandoDeId !== null;
      if (remarcandoDeId !== null) {
        await api.updateAgendamento(remarcandoDeId, { status: "remarcado" });
        remarcandoDeId = null;
      }
      novoName = "";
      novoContact = "";
      novoPessoaId = "";
      novoDate = "";
      novoSlot = "";
      novoNotes = "";
      const eraEmergencial = novoEmergencial;
      novoEmergencial = false;
      novoPlannedVolunteer = "";
      novoActualVolunteer = "";
      confirmandoNovoTrava = false;
      novoSlotAvisoChave = null;
      showNovoForm = false;
      await refetch();
      snackbarStore.show({
        text: eraRemarcacao
          ? "Novo agendamento criado; o original foi remarcado."
          : eraEmergencial
            ? "Atendimento emergencial registrado."
            : "Agendamento criado.",
        severity: "info",
      });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      novoSubmitting = false;
    }
  }

  // --- prescrever passes (af-passes-prescricoes, Passo 31) ---
  // Mutuamente exclusivo com editingId/showWalkinForm/showNovoForm, mesmo
  // idioma dos outros mini-forms desta página.
  let prescrevendoId = $state<string | null>(null);

  function handlePrescreverPasses(ag: Agendamento): void {
    prescrevendoId = ag.id;
    editingId = null;
    showWalkinForm = false;
    showNovoForm = false;
    encaminhandoId = null;
  }

  // --- encaminhar para serviço mensal (af-servicos-mensais, Passo 20) ---
  // Mutuamente exclusivo com os outros mini-forms, mesmo idioma de
  // prescrevendoId acima. Ao abrir, carrega as inscrições JÁ vinculadas a
  // este agendamento (a lista que o detalhe do agendamento exibe, Q2/J10) —
  // é também a mesma consulta que o gancho BR-AF-AGD-009 usa no backend
  // para decidir se um PATCH de status/voluntário deve ser recusado.
  let encaminhandoId = $state<string | null>(null);
  let inscricoesDoAgendamento = $state<InscricaoView[]>([]);
  let inscricoesLoading = $state(false);

  async function carregarInscricoesDoAgendamento(
    appointmentId: string,
  ): Promise<void> {
    inscricoesLoading = true;
    try {
      inscricoesDoAgendamento =
        await api.listarInscricoesDoAgendamento(appointmentId);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      inscricoesDoAgendamento = [];
    } finally {
      inscricoesLoading = false;
    }
  }

  function handleEncaminharServicoMensal(ag: Agendamento): void {
    encaminhandoId = ag.id;
    editingId = null;
    showWalkinForm = false;
    showNovoForm = false;
    prescrevendoId = null;
    carregarInscricoesDoAgendamento(ag.id);
  }

  async function cancelarInscricaoDoAgendamento(
    inscricaoId: string,
  ): Promise<void> {
    try {
      await api.cancelarInscricao(inscricaoId);
      inscricoesDoAgendamento = inscricoesDoAgendamento.filter(
        (i) => i.id !== inscricaoId,
      );
      snackbarStore.show({ text: "Inscrição cancelada.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }

  // --- editar (qualquer campo, incl. status arbitrário) ---
  let editingId = $state<string | null>(null);
  let editDate = $state("");
  let editSlot = $state("");
  let editStatus = $state("agendado");
  let editNotes = $state("");
  let editSubmitting = $state(false);
  let editIsEmergency = $state(false);
  let editPlannedVolunteer = $state("");
  let editActualVolunteer = $state("");
  // Valores carregados, para só enviar o que mudou (o campo de voluntário
  // efetivo é sensível: mandá-lo junto com status ≠ realizado é 400).
  let editActualVolunteerOriginal = $state("");
  let editPlannedVolunteerOriginal = $state("");
  let editDateOriginal = $state("");
  let editSlotOriginal = $state("");
  let editStatusOriginal = $state("");
  let editSlotAvisoChave = $state<string | null>(null);
  let editSlotAvisoQtd = $state(0);
  let confirmandoEditSlot = $derived(
    editSlotAvisoChave !== null &&
      editSlotAvisoChave === `${editDate}|${editSlot}|${editStatus}`,
  );
  // O select de voluntário efetivo só aparece quando o status RESULTANTE é
  // `realizado` — é a mesma regra que o backend aplica por estado resultante.
  let editMostraActualVolunteer = $derived(editStatus === "realizado");
  let confirmandoEditTrava = $state(false);
  let editTravaParaTerceiro = $derived(
    editIsEmergency &&
      editMostraActualVolunteer &&
      editActualVolunteer !== "" &&
      editActualVolunteer !== atorPessoaId,
  );
  let nomeEditActualVolunteer = $derived(
    atendentes.find((a) => a.pessoaId === editActualVolunteer)?.nome ?? "",
  );

  // --- bloco de identidade da Pessoa (P10, Q1) ---
  // Dois recursos distintos, dois tempos: a correção inline (nome/telefone)
  // PERSISTE NA HORA via PATCH /pessoas/{id}; a troca de Pessoa só entra no
  // payload pendente e só persiste no "Salvar" do formulário (junto com
  // data/slot/status). editPessoaId é o campo que viaja no payload;
  // editPessoaIdOriginal é o vínculo hoje PERSISTIDO — a correção inline grava
  // SEMPRE nele, nunca em editPessoaId (exigência 0, CriticReview R2-W7): as
  // duas leituras (gravar no vínculo persistido vs. no pendente) são
  // defensáveis, e é exatamente a ambiguidade que a Q1 existe para eliminar.
  let editPessoaId = $state("");
  let editPessoaIdOriginal = $state("");
  let editTrocaPendente = $derived(editPessoaId !== editPessoaIdOriginal);

  // Resolução da identidade PERSISTIDA (editPessoaIdOriginal), via
  // api.getPessoa — não a partir de ag.name/ag.contact (spec divergence,
  // CLAUDE.md §Spec divergence): ag.name/ag.contact vêm de pessoaIdentity() no
  // backend (atendimento/service.go), que NÃO segue a cadeia de mesclagem —
  // para um vínculo tombstoneado, ag.name é o nome OBSOLETO gravado antes da
  // mesclagem, sem nenhum sinal que distinga esse caso do de um nome válido.
  // GET /pessoas/{id} (P9) já resolve a cadeia e devolve redirectedFrom
  // preenchido quando o id pedido foi mesclado — é o único jeito confiável de
  // detectar os dois estados degenerados do Architect §Risco 11 (404 e
  // tombstone) sem arriscar pré-preencher o bloco de correção com uma string
  // de sistema ou um nome morto.
  let editIdentLoading = $state(false);
  let editIdentDegenerada = $state(false);
  let editIdentPlaceholder = $state("");
  let editIdentName = $state("");
  let editIdentContact = $state("");
  let editIdentSalvando = $state(false);

  // "Trocar pessoa": picker próprio, nunca ligado a editIdentName/editIdentContact
  // (mesmo raciocínio de Q5 — trocar o vínculo não sobrescreve a identidade
  // exibida). trocaPickerPessoaId é local ao picker; só quando uma seleção de
  // verdade acontece (não uma digitação, que zera pessoaId — Q6) é que o valor
  // migra para editPessoaId e o picker fecha.
  let trocandoPessoa = $state(false);
  let trocaName = $state("");
  let trocaContact = $state("");
  let trocaPickerPessoaId = $state("");

  $effect(() => {
    if (trocandoPessoa && trocaPickerPessoaId !== "") {
      editPessoaId = trocaPickerPessoaId;
      trocandoPessoa = false;
    }
  });

  function abrirTrocaPessoa(): void {
    trocaName = "";
    trocaContact = "";
    trocaPickerPessoaId = "";
    trocandoPessoa = true;
  }

  function cancelarTrocaPessoa(): void {
    trocandoPessoa = false;
    trocaPickerPessoaId = "";
  }

  async function carregarIdentidadeEdicao(
    id: string,
    pessoaId: string,
  ): Promise<void> {
    editIdentLoading = true;
    editIdentDegenerada = false;
    editIdentPlaceholder = "";
    editIdentName = "";
    editIdentContact = "";
    try {
      const d = await api.getPessoa(pessoaId);
      if (editingId !== id) return; // edição fechou/trocou enquanto resolvia
      if (d.redirectedFrom !== "") {
        // ag.pessoaId aponta para um tombstone: o doc existe, mas
        // PATCH /pessoas/{ag.pessoaId} responde 409 (P9 nunca segue a cadeia
        // no PATCH — §UpdatePessoa). Correção inline fica desabilitada.
        editIdentDegenerada = true;
        editIdentPlaceholder = `${d.name} (pessoa mesclada — use "Trocar pessoa")`;
      } else {
        editIdentName = d.name;
        // Abre FORMATADO; o backend normaliza ao salvar (envio inalterado, R1-W4).
        editIdentContact = formatarContato(d.contact);
      }
    } catch (e: unknown) {
      if (editingId !== id) return;
      const status = (e as { status?: number }).status;
      if (status === 404) {
        editIdentDegenerada = true;
        editIdentPlaceholder = "(pessoa não encontrada)";
      } else {
        snackbarStore.show({ text: (e as Error).message, severity: "error" });
      }
    } finally {
      if (editingId === id) editIdentLoading = false;
    }
  }

  async function salvarCorrecaoIdentidade(): Promise<void> {
    if (!editingId || editTrocaPendente || editIdentDegenerada) return;
    const nome = editIdentName.trim();
    if (nome === "") {
      snackbarStore.show({ text: "O nome é obrigatório.", severity: "error" });
      return;
    }
    editIdentSalvando = true;
    try {
      // Grava SEMPRE em editPessoaIdOriginal — o vínculo PERSISTIDO (exigência 0).
      await api.updatePessoa(editPessoaIdOriginal, {
        name: nome,
        contact:
          editIdentContact.trim() === "" ? null : editIdentContact.trim(),
      });
      snackbarStore.show({
        text: "Correção da pessoa salva.",
        severity: "info",
      });
      // ag.name é join vivo resolvido no backend; sem refetch() o card continua
      // com o nome antigo (CriticReview R1-C2/exigência 1).
      await refetch();
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      editIdentSalvando = false;
    }
  }

  function handleEditar(ag: Agendamento): void {
    editingId = ag.id;
    editDate = ag.date;
    editSlot = ag.slot;
    editStatus = ag.status;
    editDateOriginal = ag.date;
    editSlotOriginal = ag.slot;
    editStatusOriginal = ag.status;
    editNotes = ag.notes;
    editIsEmergency = ag.isEmergency;
    editPlannedVolunteer = ag.plannedVolunteerPessoaId;
    editPlannedVolunteerOriginal = ag.plannedVolunteerPessoaId;
    editActualVolunteer = ag.actualVolunteerPessoaId;
    editActualVolunteerOriginal = ag.actualVolunteerPessoaId;
    confirmandoEditTrava = false;
    editSlotAvisoChave = null;
    showWalkinForm = false;
    showNovoForm = false;
    remarcandoDeId = null;
    prescrevendoId = null;
    encaminhandoId = null;

    // vínculo com o catálogo (P10)
    editPessoaId = ag.pessoaId;
    editPessoaIdOriginal = ag.pessoaId;
    trocandoPessoa = false;
    trocaName = "";
    trocaContact = "";
    trocaPickerPessoaId = "";
    if (ag.pessoaId !== "") {
      carregarIdentidadeEdicao(ag.id, ag.pessoaId);
    } else {
      editIdentDegenerada = false;
      editIdentName = "";
      editIdentContact = "";
    }
  }

  function fecharEdicao(): void {
    editingId = null;
    editSlotAvisoChave = null;
    trocandoPessoa = false;
    trocaName = "";
    trocaContact = "";
    trocaPickerPessoaId = "";
    editPessoaId = "";
    editPessoaIdOriginal = "";
    editIdentDegenerada = false;
    editIdentPlaceholder = "";
    editIdentName = "";
    editIdentContact = "";
  }

  async function submitEdit(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (!editingId) return;
    if (editDate === "") {
      snackbarStore.show({ text: "Selecione uma data.", severity: "error" });
      return;
    }
    // Guard C1/P4: o PessoaPicker zera pessoaId quando a operadora digita em
    // vez de selecionar (Q6, deliberado) — "" é o único valor que
    // patchPessoaId traduz em null, e null no agendamento é sempre 400
    // "pessoa é obrigatória". Bloquear no cliente em vez de deixar o 400
    // acontecer (replica o guard manual que os caminhos de criação já têm).
    if (editPessoaId === "") {
      snackbarStore.show({
        text: "Selecione uma pessoa para o agendamento antes de salvar.",
        severity: "error",
      });
      return;
    }
    if (editTravaParaTerceiro && !confirmandoEditTrava) {
      confirmandoEditTrava = true;
      return;
    }
    const entraNoSlot = edicaoEntraNoSlot(
      {
        date: editDateOriginal,
        slot: editSlotOriginal,
        status: editStatusOriginal,
      },
      { date: editDate, slot: editSlot, status: editStatus },
    );
    if (entraNoSlot && !confirmandoEditSlot) {
      editSubmitting = true;
      let qtd = 0;
      try {
        const doDia = await api.listAgendamentos(editDate);
        qtd = contarOcupacaoSlot(doDia, editDate, editSlot, editingId);
      } catch {
        // Aviso consultivo (AD-072, Architect D4) — falha não bloqueia.
        qtd = 0;
      } finally {
        editSubmitting = false;
      }
      if (qtd >= LIMITE_RECOMENDADO_POR_SLOT) {
        editSlotAvisoQtd = qtd;
        editSlotAvisoChave = `${editDate}|${editSlot}|${editStatus}`;
        return;
      }
    }
    editSubmitting = true;
    try {
      const payload: UpdateAgendamentoPayload = {
        slot:
          editSlot === ""
            ? null
            : (editSlot as NonNullable<UpdateAgendamentoPayload["slot"]>),
        date: editDate,
        status: editStatus as AgendamentoStatus,
        notes: editNotes.trim() === "" ? null : editNotes,
        pessoaId: patchPessoaId(editPessoaIdOriginal, editPessoaId),
      };
      // Voluntário planejado: "" no select = limpar (null), não omitir.
      if (editPlannedVolunteer !== editPlannedVolunteerOriginal) {
        payload.plannedVolunteerPessoaId =
          editPlannedVolunteer === "" ? null : editPlannedVolunteer;
      }
      // Voluntário efetivo é a ÚNICA exceção ao "manda tudo" deste form: só
      // entra quando o select está visível (status resultante `realizado`) E o
      // valor mudou. Com status resultante ≠ realizado o campo é OMITIDO — o
      // backend auto-limpa; mandá-lo explicitamente seria 400.
      if (
        editMostraActualVolunteer &&
        editActualVolunteer !== editActualVolunteerOriginal
      ) {
        payload.actualVolunteerPessoaId =
          editActualVolunteer === "" ? null : editActualVolunteer;
      }
      await api.updateAgendamento(editingId, payload);
      confirmandoEditTrava = false;
      editSlotAvisoChave = null;
      fecharEdicao();
      await refetch();
      snackbarStore.show({
        text: "Agendamento atualizado.",
        severity: "info",
      });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      editSubmitting = false;
    }
  }

  // --- ações rápidas da Card ---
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

  async function handleCancelar(ag: Agendamento): Promise<void> {
    try {
      await api.updateAgendamento(ag.id, { status: "cancelado" });
      await refetch();
      snackbarStore.show({
        text: "Agendamento cancelado.",
        severity: "info",
      });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    }
  }

  // BR-AF-AGD-010: abre o form de novo agendamento pré-preenchido com nome e
  // telefone. NÃO marca remarcado agora — guarda o id do original em
  // remarcandoDeId; ele só vira `remarcado` quando o novo for criado
  // (submitNovo), evitando um `remarcado` órfão se o form for abandonado.
  function handleRemarcar(ag: Agendamento): void {
    remarcandoDeId = ag.id;
    novoName = ag.name;
    novoContact = ag.contact;
    novoPessoaId = ag.pessoaId;
    novoDate = "";
    novoSlot = "";
    novoNotes = "";
    showNovoForm = true;
    showWalkinForm = false;
    editingId = null;
    snackbarStore.show({
      text: "Preencha o novo agendamento — o original será remarcado ao salvar.",
      severity: "info",
    });
  }
</script>

<section class="page">
  <PageHeader
    title="Agendamentos"
    backHref="/atendimento"
    backLabel="Atendimento Fraterno"
  />

  <div class="toolbar">
    <Button variant="tonal" type="button" onclick={openWalkinForm}>
      <span class="material-symbols-outlined" aria-hidden="true">add</span>
      Encaixe
    </Button>
    <Button variant="tonal" type="button" onclick={openNovoForm}>
      <span class="material-symbols-outlined" aria-hidden="true">add</span>
      Novo agendamento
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

  {#if showNovoForm}
    <form class="form-panel" onsubmit={submitNovo}>
      <h2 class="form-title">Novo agendamento</h2>
      <PessoaPicker
        bind:name={novoName}
        bind:contact={novoContact}
        bind:pessoaId={novoPessoaId}
        required
        requireVinculo
      />
      <label class="toggle-label">
        <input type="checkbox" bind:checked={novoEmergencial} />
        Emergencial (sem horário de sessão, qualquer data)
      </label>
      <DatePicker label="Data" bind:value={novoDate} required />
      {#if !novoEmergencial}
        <Select
          label="Horário"
          bind:value={novoSlot}
          options={NOVO_SLOT_OPTIONS}
        />
      {/if}
      <Select
        label="Voluntário previsto"
        bind:value={novoPlannedVolunteer}
        options={atendenteOptions}
      />
      {#if novoEmergencial}
        <Select
          label="Voluntário que realizou"
          bind:value={novoActualVolunteer}
          options={atendenteOptions}
        />
      {/if}
      <TextField label="Observação" type="text" bind:value={novoNotes} />
      {#if confirmandoNovoTrava}
        <div class="aviso-trava">
          <p class="aviso-texto">
            Este atendimento emergencial ficará travado assim que for salvo:
            somente {nomeNovoActualVolunteer} poderá editá-lo. Você não conseguirá
            corrigi-lo depois.
          </p>
        </div>
      {/if}
      {#if confirmandoNovoSlot}
        <div class="aviso-trava">
          <p class="aviso-texto">
            O horário {novoSlot} de {formatDateBR(novoDate)} já tem {novoSlotAvisoQtd}
            agendamentos — o recomendado é no máximo {LIMITE_RECOMENDADO_POR_SLOT}.
            Você pode salvar mesmo assim.
          </p>
        </div>
      {/if}
      <div class="form-acoes">
        <Button variant="filled" type="submit" disabled={novoSubmitting}>
          {confirmandoNovoTrava || confirmandoNovoSlot
            ? "Confirmar e salvar"
            : "Criar agendamento"}
        </Button>
        <Button variant="text" type="button" onclick={closeNovoForm}>
          Cancelar
        </Button>
      </div>
    </form>
  {/if}

  {#if !loaded}
    <LoadingFeedback variant="spinner" label="Carregando agendamentos…" />
  {:else if agendamentos.length === 0}
    <EmptyState
      icon="event"
      title="Nenhum agendamento"
      description="Registre um encaixe ou crie um novo agendamento."
    />
  {:else}
    <div class="list">
      {#each agendamentos as ag (ag.id)}
        <AgendamentoCard
          agendamento={ag}
          {atorPessoaId}
          onSetStatus={(status) => handleSetStatus(ag, status)}
          onRemarcar={() => handleRemarcar(ag)}
          onEditar={() => handleEditar(ag)}
          onCancelar={() => handleCancelar(ag)}
          onPrescreverPasses={() => handlePrescreverPasses(ag)}
          onEncaminharServicoMensal={() => handleEncaminharServicoMensal(ag)}
        />
        {#if prescrevendoId === ag.id}
          <PrescreverPassesForm
            appointmentId={ag.id}
            onSuccess={() => {
              prescrevendoId = null;
              refetch();
            }}
            onCancelar={() => (prescrevendoId = null)}
          />
        {/if}
        {#if encaminhandoId === ag.id}
          <div class="servico-mensal-painel">
            {#if inscricoesLoading}
              <LoadingFeedback size={20} label="Carregando inscrições…" />
            {:else if inscricoesDoAgendamento.length > 0}
              <div class="inscricoes-existentes">
                <h3 class="inscricoes-titulo">Inscrições deste atendimento</h3>
                <ul class="inscricoes-lista">
                  {#each inscricoesDoAgendamento as inscricao (inscricao.id)}
                    <li class="inscricao-item">
                      <span class="inscricao-rotulo">
                        {rotuloTipo(inscricao.tipo)} — {formatarPeriodo(
                          inscricao.periodo,
                        )}
                      </span>
                      <Button
                        variant="text"
                        type="button"
                        onclick={() =>
                          cancelarInscricaoDoAgendamento(inscricao.id)}
                      >
                        Cancelar
                      </Button>
                    </li>
                  {/each}
                </ul>
              </div>
            {/if}
            <ServicoMensalPicker
              appointmentId={ag.id}
              onSuccess={(inscricao) => {
                inscricoesDoAgendamento = [
                  ...inscricoesDoAgendamento,
                  inscricao,
                ];
              }}
              onCancelar={() => (encaminhandoId = null)}
            />
          </div>
        {/if}
        {#if editingId === ag.id}
          <form class="form-panel" onsubmit={submitEdit}>
            <h2 class="form-title">Editar agendamento</h2>

            <!-- Bloco de identidade (P10, Q1): dois caminhos explícitos —
                 correção inline (persiste na hora) e troca de Pessoa
                 (persiste só no Salvar do formulário). Nunca ambíguo qual dos
                 dois está acontecendo. -->
            <div class="identidade-bloco">
              {#if trocandoPessoa}
                <p class="identidade-rotulo">Trocar pessoa</p>
                <PessoaPicker
                  bind:name={trocaName}
                  bind:contact={trocaContact}
                  bind:pessoaId={trocaPickerPessoaId}
                  nameLabel="Nova pessoa"
                  contactLabel="Telefone ou usuário do WhatsApp"
                />
                <Button
                  variant="text"
                  type="button"
                  onclick={cancelarTrocaPessoa}
                >
                  Cancelar troca
                </Button>
              {:else if editTrocaPendente}
                <div class="identidade-pendente">
                  <p class="identidade-aviso">
                    Troca pendente — salve o agendamento para confirmar a troca.
                  </p>
                  <span class="identidade-nome">{trocaName}</span>
                  {#if trocaContact}
                    <span class="identidade-tel"
                      >{formatarContato(trocaContact)}</span
                    >
                  {/if}
                  <Button
                    variant="text"
                    type="button"
                    onclick={abrirTrocaPessoa}
                  >
                    Trocar de novo
                  </Button>
                </div>
              {:else if editIdentLoading}
                <LoadingFeedback size={20} label="Resolvendo pessoa…" />
              {:else if editIdentDegenerada}
                <div class="identidade-degenerada">
                  <span class="identidade-morta">{editIdentPlaceholder}</span>
                  <Button
                    variant="tonal"
                    type="button"
                    onclick={abrirTrocaPessoa}
                  >
                    Trocar pessoa
                  </Button>
                </div>
              {:else}
                <div class="identidade-correcao">
                  <TextField
                    label="Nome da pessoa"
                    type="text"
                    bind:value={editIdentName}
                  />
                  <TextField
                    label="Contato"
                    type="text"
                    bind:value={editIdentContact}
                  />
                  <div class="identidade-acoes">
                    <Button
                      variant="tonal"
                      type="button"
                      disabled={editIdentSalvando}
                      onclick={salvarCorrecaoIdentidade}
                    >
                      {editIdentSalvando
                        ? "Salvando…"
                        : "Salvar correção da pessoa"}
                    </Button>
                    <Button
                      variant="text"
                      type="button"
                      onclick={abrirTrocaPessoa}
                    >
                      Trocar pessoa
                    </Button>
                  </div>
                </div>
              {/if}
            </div>

            <DatePicker label="Data" bind:value={editDate} required />
            {#if !editIsEmergency}
              <Select
                label="Horário"
                bind:value={editSlot}
                options={EDIT_SLOT_OPTIONS}
              />
            {/if}
            <Select
              label="Status"
              bind:value={editStatus}
              options={STATUS_OPTIONS}
            />
            <Select
              label="Voluntário previsto"
              bind:value={editPlannedVolunteer}
              options={atendenteOptions}
            />
            {#if editMostraActualVolunteer}
              <Select
                label="Voluntário que realizou"
                bind:value={editActualVolunteer}
                options={atendenteOptions}
              />
            {/if}
            <TextField label="Observação" type="text" bind:value={editNotes} />
            {#if confirmandoEditTrava}
              <div class="aviso-trava">
                <p class="aviso-texto">
                  Este atendimento emergencial ficará travado ao salvar: somente
                  {nomeEditActualVolunteer} poderá editá-lo.
                </p>
              </div>
            {/if}
            {#if confirmandoEditSlot}
              <div class="aviso-trava">
                <p class="aviso-texto">
                  O horário {editSlot} de {formatDateBR(editDate)} já tem {editSlotAvisoQtd}
                  agendamentos — o recomendado é no máximo {LIMITE_RECOMENDADO_POR_SLOT}.
                  Você pode salvar mesmo assim.
                </p>
              </div>
            {/if}
            <div class="form-acoes">
              <Button variant="filled" type="submit" disabled={editSubmitting}>
                {confirmandoEditTrava || confirmandoEditSlot
                  ? "Confirmar e salvar"
                  : "Salvar"}
              </Button>
              <Button variant="text" type="button" onclick={fecharEdicao}>
                Cancelar
              </Button>
            </div>
          </form>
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
  .toggle-label {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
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
  .identidade-bloco {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0.75rem;
    background: var(--m3c-surface-container-low);
    border-radius: 8px;
  }
  .identidade-rotulo {
    margin: 0;
    font: var(--m3-label-large);
    color: var(--m3c-on-surface-variant);
  }
  .identidade-pendente,
  .identidade-degenerada,
  .identidade-correcao {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  .identidade-aviso {
    margin: 0;
    font: var(--m3-body-small);
    color: var(--m3c-tertiary);
  }
  .identidade-nome {
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
  }
  .identidade-tel {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .identidade-morta {
    font: var(--m3-body-medium);
    color: var(--m3c-error);
    font-style: italic;
  }
  .identidade-acoes {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  .list {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .servico-mensal-painel {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .inscricoes-existentes {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0.75rem;
    background: var(--m3c-surface-container-low);
    border-radius: 8px;
  }
  .inscricoes-titulo {
    margin: 0;
    font: var(--m3-label-large);
    color: var(--m3c-on-surface-variant);
  }
  .inscricoes-lista {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
  }
  .inscricao-item {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }
  .inscricao-rotulo {
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
</style>
