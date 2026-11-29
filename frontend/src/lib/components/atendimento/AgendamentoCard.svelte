<script lang="ts">
  import { Button } from "m3-svelte";
  import type { Agendamento, AgendamentoStatus } from "$lib/types";
  import { contactLink, formatarContato } from "$lib/contato";
  import { formatDateBR } from "$lib/format";
  import StatusBadge from "../StatusBadge.svelte";

  type Props = {
    agendamento: Agendamento;
    // variant recepcao (tela da porta, só hoje): oculta data/Editar/Cancelar,
    // mostra chip de origem e a ação "Consulta seguinte". Default preserva o
    // comportamento da gerência.
    variant?: "gerencia" | "recepcao";
    // onSetStatus: ações rápidas que só trocam o status (confirmar chegada,
    // reverter, não compareceu). Edição de qualquer outro campo (incl. status
    // arbitrário) passa por onEditar.
    onSetStatus?: (status: AgendamentoStatus) => void;
    // onRemarcar: marca remarcado E sinaliza ao caller para abrir o form de
    // novo agendamento pré-preenchido (BR-AF-AGD-010) — a Card não conhece forms.
    onRemarcar?: () => void;
    onEditar?: () => void;
    // onCancelar: chamado só depois da confirmação inline (BR-AF-AGD-018).
    onCancelar?: () => void;
    // onConsultaSeguinte: navegação pura para a gerência pré-preenchida —
    // não altera o status do item atual.
    onConsultaSeguinte?: () => void;
    // atorPessoaId: a Pessoa de quem está olhando a tela (não o uid do login —
    // AD-041). Entra por PROP, não por import de store: o Card é puramente
    // prop-driven, e as duas páginas que o hospedam já alcançam $sessaoStore.
    // Default "" é a direção SEGURA — sem identidade, um registro travado
    // esconde as ações. A API continua sendo a autoridade (403).
    atorPessoaId?: string;
    // --- af-passes-prescricoes (Passo 27/29): a Card ganha as ações de
    // passe/prescrição de quem já era renderizado por ela, sem duplicar a
    // lógica de layout num card paralelo. Todas opcionais e SÓ aparecem na
    // variant="recepcao" quando o caller as passa — a gerência (variant
    // default) nunca vê "Recebeu passe"/"Excluir passe" (PSS-019 é ação de
    // check-in, não de gestão de agenda).
    //
    // recebeuPasseHoje: espelha CheckinItem.recebeuPasseHoje — decide entre
    // oferecer "Recebeu passe" (PSS-019) ou "Excluir passe de hoje"
    // (desfazer, PSS-013). A Card não sabe registrar/excluir passe sozinha.
    recebeuPasseHoje?: boolean;
    onReceberPasse?: () => void;
    onDesfazerPasseHoje?: () => void;
    // onPrescreverPasses: só oferecida quando status === "realizado" e
    // actualVolunteerPessoaId === atorPessoaId (Passo 29) — abre o
    // formulário de prescrição na gerência, hospedado pela página, não pela
    // Card (a Card não conhece PrescreverPassesForm).
    onPrescreverPasses?: () => void;
    // onEncaminharServicoMensal: mesmo gate de onPrescreverPasses (SVC-009/
    // BR-AF-AGD-015 espelha PSS-004 — status===realizado e o ator é o
    // actualVolunteer) — abre o picker de Irradiação/AED, hospedado pela
    // página (af-servicos-mensais, Passo 20).
    onEncaminharServicoMensal?: () => void;
  };

  let {
    agendamento,
    variant = "gerencia",
    onSetStatus,
    onRemarcar,
    onEditar,
    onCancelar,
    onConsultaSeguinte,
    atorPessoaId = "",
    recebeuPasseHoje = false,
    onReceberPasse,
    onDesfazerPasseHoje,
    onPrescreverPasses,
    onEncaminharServicoMensal,
  }: Props = $props();

  // Mapeamento dos 7 status AF → variante/label/icon de StatusBadge (genérico,
  // não renderiza a string crua) — Architect.md §UI.
  const STATUS_BADGE: Record<
    AgendamentoStatus,
    {
      status: "sucesso" | "alerta" | "erro" | "neutro" | "info";
      label: string;
      icon: string;
    }
  > = {
    agendado: { status: "info", label: "Agendado", icon: "event" },
    confirmado: {
      status: "sucesso",
      label: "Confirmado",
      icon: "check_circle",
    },
    "walk-in": { status: "info", label: "Encaixe", icon: "forum" },
    realizado: { status: "neutro", label: "Realizado", icon: "check_circle" },
    cancelado: { status: "erro", label: "Cancelado", icon: "close" },
    remarcado: { status: "alerta", label: "Remarcado", icon: "refresh" },
    "no-show": { status: "alerta", label: "Não compareceu", icon: "warning" },
  };

  let badge = $derived(STATUS_BADGE[agendamento.status]);
  // Trava (BR-AF-AGD-013/016): `locked` vem calculado do servidor — a UI não
  // recalcula fuso nem fronteira. Travado para o ator = travado E o ator não é
  // o voluntário efetivo; para o próprio dono nada some (ele inclusive pode
  // limpar o campo e destravar). Defesa em profundidade: esconder as ações
  // evita o 403, não o substitui — `locked` pode envelhecer com a tela aberta.
  let travadoParaAtor = $derived(
    agendamento.locked && agendamento.actualVolunteerPessoaId !== atorPessoaId,
  );
  // Ações rápidas escondidas para status que já encerraram o ciclo desta fatia
  // (cancelado/realizado/remarcado) — correções residuais passam por "Editar".
  // `remarcado` entra aqui nas duas variants: um item remarcado já teve seu
  // substituto criado, chegada/não-compareceu/remarcar não se aplicam mais.
  let quickActionsVisible = $derived(
    !travadoParaAtor &&
      agendamento.status !== "cancelado" &&
      agendamento.status !== "realizado" &&
      agendamento.status !== "remarcado",
  );
  let link = $derived(
    agendamento.contact ? contactLink(agendamento.contact) : null,
  );
  let recepcao = $derived(variant === "recepcao");
  // Origem derivada de slot (imutável na prática), não de status (livre):
  // um encaixe que muda de status não perde a origem. Passes entram como
  // terceira origem na mordida #9 (outra fonte de dados).
  let origem = $derived(agendamento.slot ? "Agendamento" : "Encaixe");
  // Passo 29: "Prescrever passes" só para quem REALIZOU o atendimento —
  // status===realizado E o ator é o actualVolunteer, os dois eixos
  // (PSS-004 já garante o mesmo gate no backend; aqui é só visibilidade,
  // defesa em profundidade, igual à trava).
  let podePrescreverPasses = $derived(
    agendamento.status === "realizado" &&
      agendamento.actualVolunteerPessoaId !== "" &&
      agendamento.actualVolunteerPessoaId === atorPessoaId,
  );
  // af-servicos-mensais (Passo 20): mesmo gate — SVC-009/BR-AF-AGD-015
  // espelha PSS-004 no mesmo ponto de entrada (o agendamento realizado). O
  // backend é a autoridade (403); aqui é só visibilidade.
  let podeEncaminharServicoMensal = $derived(
    agendamento.status === "realizado" &&
      agendamento.actualVolunteerPessoaId !== "" &&
      agendamento.actualVolunteerPessoaId === atorPessoaId,
  );

  let confirmandoCancelamento = $state(false);
  let confirmandoDesfazerPasse = $state(false);
</script>

<div
  class="agendamento-card"
  class:cancelado={recepcao && agendamento.status === "cancelado"}
>
  <div class="card-header">
    <span class="nome">{agendamento.name}</span>
    <div class="card-badges">
      {#if !recepcao}
        <span class="data">{formatDateBR(agendamento.date)}</span>
      {/if}
      {#if agendamento.slot}
        <span class="slot">{agendamento.slot}</span>
      {/if}
      {#if agendamento.isEmergency}
        <span class="emergencial">
          <span
            class="material-symbols-outlined emergencial-icon"
            aria-hidden="true">warning</span
          >
          Emergencial
        </span>
      {:else if recepcao}
        <span class="origem">{origem}</span>
      {/if}
      <StatusBadge
        status={badge.status}
        label={badge.label}
        icon={badge.icon}
      />
    </div>
  </div>

  {#if agendamento.contact}
    <div class="contato">
      {#if link}
        <a
          class="contato-link"
          href={link.href}
          target="_blank"
          rel="noopener noreferrer"
          title={link.kind === "whatsapp"
            ? "Abrir no WhatsApp"
            : "Abrir no Instagram"}
        >
          <span
            class="material-symbols-outlined contato-icon"
            aria-hidden="true"
            >{link.kind === "whatsapp" ? "chat" : "forum"}</span
          >
          {link.display}
        </a>
        {#if link.warn}
          <span
            class="material-symbols-outlined contato-warn"
            aria-hidden="true"
            title="Código de país fora de +1/+55">warning</span
          >
        {/if}
      {:else}
        <span class="contato-text">{formatarContato(agendamento.contact)}</span>
      {/if}
    </div>
  {/if}

  {#if agendamento.notes}
    <p class="notes">{agendamento.notes}</p>
  {/if}

  <!-- Nomes de voluntário: join vivo do servidor. Quem tem só o id (e nenhum
       nome) não chega aqui — o backend devolve os dois juntos. -->
  {#if agendamento.actualVolunteerName || agendamento.plannedVolunteerName}
    <div class="voluntarios">
      {#if agendamento.actualVolunteerName}
        <span class="voluntario">
          <span
            class="material-symbols-outlined voluntario-icon"
            aria-hidden="true">volunteer_activism</span
          >
          Realizado por {agendamento.actualVolunteerName}
        </span>
      {/if}
      {#if agendamento.plannedVolunteerName}
        <span class="voluntario">
          <span
            class="material-symbols-outlined voluntario-icon"
            aria-hidden="true">volunteer_activism</span
          >
          Voluntário previsto: {agendamento.plannedVolunteerName}
        </span>
      {/if}
    </div>
  {/if}

  {#if travadoParaAtor}
    <p class="travado">
      <span class="material-symbols-outlined travado-icon" aria-hidden="true"
        >warning</span
      >
      Registro travado — apenas {agendamento.actualVolunteerName} pode editá-lo.
    </p>
  {/if}

  <div class="card-acoes">
    {#if quickActionsVisible}
      {#if agendamento.status === "confirmado"}
        <Button
          variant="text"
          type="button"
          onclick={() => onSetStatus?.("agendado")}
        >
          <span class="material-symbols-outlined" aria-hidden="true">undo</span>
          Reverter chegada
        </Button>
      {:else}
        <Button
          variant="text"
          type="button"
          onclick={() => onSetStatus?.("confirmado")}
        >
          <span class="material-symbols-outlined" aria-hidden="true"
            >check_circle</span
          >
          Confirmar chegada
        </Button>
      {/if}
      {#if agendamento.status !== "no-show"}
        <Button
          variant="text"
          type="button"
          onclick={() => onSetStatus?.("no-show")}
        >
          <span class="material-symbols-outlined" aria-hidden="true"
            >event_busy</span
          >
          Não compareceu
        </Button>
      {/if}
      <Button variant="text" type="button" onclick={onRemarcar}>
        <span class="material-symbols-outlined" aria-hidden="true">refresh</span
        >
        Remarcar
      </Button>
    {/if}
    {#if recepcao}
      <!-- af-passes-prescricoes (Passo 27, PSS-019): "Recebeu passe"/"Excluir
           passe de hoje" — só aparecem quando o caller passa os callbacks
           (a Recepção sempre passa; nenhum outro consumidor do Card hoje). -->
      {#if !recebeuPasseHoje && onReceberPasse}
        <Button variant="filled" type="button" onclick={onReceberPasse}>
          <span class="material-symbols-outlined" aria-hidden="true"
            >check_circle</span
          >
          Recebeu passe
        </Button>
      {:else if recebeuPasseHoje && onDesfazerPasseHoje && !confirmandoDesfazerPasse}
        <Button
          variant="text"
          type="button"
          onclick={() => (confirmandoDesfazerPasse = true)}
        >
          <span class="material-symbols-outlined" aria-hidden="true">undo</span>
          Excluir passe de hoje
        </Button>
      {/if}
      <Button variant="text" type="button" onclick={onConsultaSeguinte}>
        <span class="material-symbols-outlined" aria-hidden="true"
          >event_upcoming</span
        >
        Consulta seguinte
      </Button>
    {:else if !travadoParaAtor}
      <!-- Editar e Cancelar somem quando travado para o ator: as duas geram
           PATCH. "Consulta seguinte" (acima) é navegação pura e permanece. -->
      <Button variant="text" type="button" onclick={onEditar}>
        <span class="material-symbols-outlined" aria-hidden="true">edit</span>
        Editar
      </Button>
      {#if quickActionsVisible}
        <Button
          variant="text"
          type="button"
          onclick={() => (confirmandoCancelamento = true)}
        >
          <span class="material-symbols-outlined" aria-hidden="true">close</span
          >
          Cancelar
        </Button>
      {/if}
      {#if podePrescreverPasses && onPrescreverPasses}
        <Button variant="tonal" type="button" onclick={onPrescreverPasses}>
          <span class="material-symbols-outlined" aria-hidden="true"
            >volunteer_activism</span
          >
          Prescrever passes
        </Button>
      {/if}
      {#if podeEncaminharServicoMensal && onEncaminharServicoMensal}
        <Button
          variant="tonal"
          type="button"
          onclick={onEncaminharServicoMensal}
        >
          <span class="material-symbols-outlined" aria-hidden="true"
            >calendar_month</span
          >
          Serviço mensal
        </Button>
      {/if}
    {/if}
  </div>

  {#if confirmandoDesfazerPasse}
    <div class="confirm-cancelamento">
      <p class="confirm-pergunta">
        Excluir o passe de hoje de {agendamento.name}?
      </p>
      <div class="confirm-acoes">
        <Button
          variant="filled"
          type="button"
          onclick={() => {
            confirmandoDesfazerPasse = false;
            onDesfazerPasseHoje?.();
          }}
        >
          Confirmar exclusão
        </Button>
        <Button
          variant="text"
          type="button"
          onclick={() => (confirmandoDesfazerPasse = false)}
        >
          Voltar
        </Button>
      </div>
    </div>
  {/if}

  {#if confirmandoCancelamento}
    <div class="confirm-cancelamento">
      <p class="confirm-pergunta">
        Cancelar o agendamento de {agendamento.name}?
      </p>
      <div class="confirm-acoes">
        <Button
          variant="filled"
          type="button"
          onclick={() => {
            confirmandoCancelamento = false;
            onCancelar?.();
          }}
        >
          Confirmar cancelamento
        </Button>
        <Button
          variant="text"
          type="button"
          onclick={() => (confirmandoCancelamento = false)}
        >
          Voltar
        </Button>
      </div>
    </div>
  {/if}
</div>

<style>
  .agendamento-card {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0.875rem 1rem;
    background: var(--m3c-surface-container-low);
    border-radius: 12px;
    border: 1px solid var(--m3c-outline-variant);
  }
  .agendamento-card.cancelado {
    opacity: 0.55;
  }
  .origem {
    font: var(--m3-label-medium);
    color: var(--m3c-on-surface-variant);
    padding: 0.125rem 0.5rem;
    border: 1px solid var(--m3c-outline-variant);
    border-radius: 999px;
  }
  .emergencial {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    font: var(--m3-label-medium);
    color: var(--m3c-on-error-container);
    background: var(--m3c-error-container);
    padding: 0.125rem 0.5rem;
    border-radius: 999px;
  }
  .emergencial-icon {
    font-size: 14px;
  }
  .voluntarios {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem 0.75rem;
  }
  .voluntario {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .voluntario-icon {
    font-size: 16px;
  }
  .travado {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    margin: 0;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .travado-icon {
    font-size: 16px;
    color: var(--m3c-tertiary);
  }
  .card-header {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }
  .nome {
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
  }
  .card-badges {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.375rem;
  }
  .data {
    font: var(--m3-label-medium);
    color: var(--m3c-on-surface-variant);
  }
  .slot {
    font: var(--m3-label-medium);
    color: var(--m3c-on-surface-variant);
  }
  .contato {
    display: flex;
    align-items: center;
    gap: 0.25rem;
  }
  .contato-link {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    color: var(--m3c-primary);
    text-decoration: none;
    font: var(--m3-body-medium);
  }
  .contato-link:hover {
    text-decoration: underline;
  }
  .contato-icon {
    font-size: 16px;
  }
  .contato-warn {
    font-size: 16px;
    color: var(--m3c-tertiary);
  }
  .contato-text {
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .notes {
    margin: 0;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .card-acoes {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
  }
  .card-acoes .material-symbols-outlined {
    font-size: 18px;
  }
  .confirm-cancelamento {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0.75rem;
    background: color-mix(in srgb, var(--m3c-error) 8%, transparent);
    border-radius: 8px;
  }
  .confirm-pergunta {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .confirm-acoes {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
</style>
