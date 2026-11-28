<script lang="ts">
  import { Button } from "m3-svelte";
  import type {
    CheckinItemPrescricao,
    CheckinItemPasseAvulso,
  } from "$lib/types";
  import { acoesDoItem, progressoLabel } from "$lib/checkin";
  import { contactLink, formatarContato } from "$lib/contato";
  import { formatDateBR } from "$lib/format";
  import StatusBadge from "../StatusBadge.svelte";

  // Card de check-in para as entradas de tipo "prescricao" e "passeAvulso"
  // (af-passes-prescricoes, Passo 25) — a de tipo "agendamento" continua no
  // AgendamentoCard existente (Architect.md §A11). Renderiza os dois tipos a
  // partir de props, sem buscar nada sozinho — quem chama decide o que as
  // ações fazem (o card não sabe de API).
  type Props = {
    item: CheckinItemPrescricao | CheckinItemPasseAvulso;
    onReceberPasse?: () => void;
    onDesfazerPasseHoje?: () => void;
    onCancelarPrescricao?: () => void;
    // onAbrirHistorico: clique no nome navega para /atendimento/passes com a
    // pessoa pré-selecionada (o card não conhece rotas).
    onAbrirHistorico?: () => void;
  };

  let {
    item,
    onReceberPasse,
    onDesfazerPasseHoje,
    onCancelarPrescricao,
    onAbrirHistorico,
  }: Props = $props();

  let acoes = $derived(acoesDoItem(item));
  let link = $derived(item.contact ? contactLink(item.contact) : null);

  // Confirmação PRÉVIA para as duas ações destrutivas — BR-AF-PSS-013
  // ("confirmação simples") e BR-AF-PSS-018 ("confirmação prévia"), mesmo
  // idioma do confirm inline de AgendamentoCard (confirmandoCancelamento).
  let confirmandoDesfazer = $state(false);
  let confirmandoCancelar = $state(false);
</script>

<div class="checkin-passe-card">
  <div class="card-header">
    <button type="button" class="nome-btn" onclick={onAbrirHistorico}>
      {item.name}
    </button>
    {#if item.tipo === "prescricao"}
      <StatusBadge
        status={item.prescricao.status === "concluida" ? "sucesso" : "info"}
        label={progressoLabel(item.prescricao)}
        icon="volunteer_activism"
      />
    {:else}
      <StatusBadge
        status="neutro"
        label={`Passe de ${formatDateBR(item.passe.sessionDate)}`}
        icon="volunteer_activism"
      />
    {/if}
  </div>

  {#if item.contact}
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
      {:else}
        <span class="contato-text">{formatarContato(item.contact)}</span>
      {/if}
    </div>
  {/if}

  <div class="card-acoes">
    {#if acoes.podeReceberPasse}
      <Button variant="filled" type="button" onclick={onReceberPasse}>
        <span class="material-symbols-outlined" aria-hidden="true"
          >check_circle</span
        >
        Recebeu passe
      </Button>
    {/if}
    {#if acoes.podeDesfazerPasseHoje && !confirmandoDesfazer}
      <Button
        variant="text"
        type="button"
        onclick={() => (confirmandoDesfazer = true)}
      >
        <span class="material-symbols-outlined" aria-hidden="true">undo</span>
        Excluir passe de hoje
      </Button>
    {/if}
    {#if acoes.podeCancelarPrescricao && !confirmandoCancelar}
      <Button
        variant="text"
        type="button"
        onclick={() => (confirmandoCancelar = true)}
      >
        <span class="material-symbols-outlined" aria-hidden="true">close</span>
        Cancelar prescrição
      </Button>
    {/if}
  </div>

  {#if confirmandoDesfazer}
    <div class="confirm-acao">
      <p class="confirm-pergunta">Excluir o passe de hoje de {item.name}?</p>
      <div class="confirm-botoes">
        <Button
          variant="filled"
          type="button"
          onclick={() => {
            confirmandoDesfazer = false;
            onDesfazerPasseHoje?.();
          }}
        >
          Confirmar exclusão
        </Button>
        <Button
          variant="text"
          type="button"
          onclick={() => (confirmandoDesfazer = false)}
        >
          Voltar
        </Button>
      </div>
    </div>
  {/if}

  {#if confirmandoCancelar}
    <div class="confirm-acao">
      <p class="confirm-pergunta">Cancelar a prescrição de {item.name}?</p>
      <div class="confirm-botoes">
        <Button
          variant="filled"
          type="button"
          onclick={() => {
            confirmandoCancelar = false;
            onCancelarPrescricao?.();
          }}
        >
          Confirmar cancelamento
        </Button>
        <Button
          variant="text"
          type="button"
          onclick={() => (confirmandoCancelar = false)}
        >
          Voltar
        </Button>
      </div>
    </div>
  {/if}
</div>

<style>
  .checkin-passe-card {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0.875rem 1rem;
    background: var(--m3c-surface-container-low);
    border-radius: 12px;
    border: 1px solid var(--m3c-outline-variant);
  }
  .card-header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }
  .nome-btn {
    min-height: 44px; /* alvo tocável */
    padding: 0 0.25rem;
    border: none;
    background: transparent;
    text-align: left;
    cursor: pointer;
    font: var(--m3-title-small);
    color: var(--m3c-primary);
  }
  .nome-btn:hover,
  .nome-btn:focus-visible {
    text-decoration: underline;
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
  .contato-text {
    font: var(--m3-body-medium);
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
  .confirm-acao {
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
  .confirm-botoes {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
</style>
