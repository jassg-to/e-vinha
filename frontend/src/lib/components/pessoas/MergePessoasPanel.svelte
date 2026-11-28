<script lang="ts">
  import { Button } from "m3-svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import PessoaPicker from "$lib/components/pessoas/PessoaPicker.svelte";
  import {
    api,
    type MergePreview,
    type MergeResult,
    type MergePessoasPayload,
  } from "$lib/api";
  import { formatarContato } from "$lib/contato";
  import type { Origem } from "$lib/types";
  import { snackbarStore } from "$lib/stores/snackbar";

  // Fluxo de mesclagem de duplicatas do catálogo de Pessoas
  // (catalogo-pessoas-merge), extraído de admin/pessoas/+page.svelte na
  // catalogo-pessoas-crud para poder ser hospedado pela tela de catálogo.
  //
  // QUEM GATEIA A RENDERIZAÇÃO É O CONSUMIDOR: este componente NÃO se protege
  // sozinho e não assume nada sobre o layout em que está montado. Quem o
  // renderiza deve condicioná-lo a roles.gestao — a guarda da rota que o
  // hospeda hoje (/membros/pessoas) exige apenas requireCatalogo, que é mais
  // amplo. Isso é usabilidade; o gate real da mesclagem roda no servidor
  // (BR-ACL-019), incluindo a exigência de roles.membros == "secretario"
  // quando a operação consolida dois registros de Membro.
  //
  // Três fases: selecionar as duas pessoas → comparar (com o bloqueio por
  // falta de secretario já visível aqui, ANTES de escolher qualquer campo,
  // Analyst.md §Behaviour) → confirmar. A comparação é informativa; o gate
  // real roda no POST (defesa em profundidade, Architect D6).
  type Fase = "selecionar" | "comparar" | "resultado";
  let fase = $state<Fase>("selecionar");

  // --- fase "selecionar" ---
  let targetName = $state("");
  let targetContact = $state("");
  let targetId = $state("");
  let duplicateName = $state("");
  let duplicateContact = $state("");
  let duplicateId = $state("");

  let podeComparar = $derived(
    targetId !== "" && duplicateId !== "" && targetId !== duplicateId,
  );
  let mesmaPessoaSelecionada = $derived(
    targetId !== "" && duplicateId !== "" && targetId === duplicateId,
  );

  function trocarLados(): void {
    [targetName, duplicateName] = [duplicateName, targetName];
    [targetContact, duplicateContact] = [duplicateContact, targetContact];
    [targetId, duplicateId] = [duplicateId, targetId];
  }

  // --- fase "comparar" ---
  let preview = $state<MergePreview | null>(null);
  let comparando = $state(false);
  let origemName = $state<Origem>("target");
  let origemContact = $state<Origem>("target");
  let origemEndereco = $state<Origem>("target");
  let origemTelefoneMembro = $state<Origem>("target");
  let origemAutorizaImagem = $state<Origem>("target");

  async function carregarComparacao(): Promise<void> {
    comparando = true;
    try {
      preview = await api.previewMergePessoas(targetId, duplicateId);
      origemName = "target";
      origemContact = "target";
      origemEndereco = "target";
      origemTelefoneMembro = "target";
      origemAutorizaImagem = "target";
      fase = "comparar";
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      comparando = false;
    }
  }

  function voltarParaSelecao(): void {
    preview = null;
    fase = "selecionar";
  }

  // --- fase "resultado" ---
  let result = $state<MergeResult | null>(null);
  let mesclando = $state(false);

  async function confirmarMesclagem(): Promise<void> {
    if (!preview) return;
    mesclando = true;
    try {
      const payload: MergePessoasPayload = {
        targetId,
        duplicateId,
        name: origemName,
        contact: origemContact,
        endereco: origemEndereco,
        telefoneMembro: origemTelefoneMembro,
        autorizaImagem: origemAutorizaImagem,
      };
      result = await api.mergePessoas(payload);
      fase = "resultado";
      snackbarStore.show({
        text: `Mesclagem concluída: ${result.target.name}.`,
        severity: "info",
      });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      mesclando = false;
    }
  }

  function novaMesclagem(): void {
    targetName = "";
    targetContact = "";
    targetId = "";
    duplicateName = "";
    duplicateContact = "";
    duplicateId = "";
    preview = null;
    result = null;
    fase = "selecionar";
  }

  function fmt(v: string): string {
    return v.trim() !== "" ? v : "—";
  }

  // Contato da Pessoa e telefone de filiação aparecem formatados
  // (telefone-padrao-busca-final); o endereço segue por `fmt`.
  function fmtContato(v: string): string {
    return fmt(formatarContato(v));
  }
</script>

<div class="painel">
  {#if fase === "selecionar"}
    <p class="intro">
      Escolha duas pessoas do catálogo já existentes. A <strong
        >sobrevivente</strong
      >
      fica com o ID; a <strong>duplicata</strong> é mesclada nela e vira registro
      histórico (não é excluída).
    </p>

    <div class="selecao-grid">
      <div class="selecao-coluna">
        <h2 class="coluna-titulo">Sobrevivente</h2>
        <PessoaPicker
          bind:name={targetName}
          bind:contact={targetContact}
          bind:pessoaId={targetId}
          allowCreate={false}
        />
      </div>

      <div class="trocar-wrap">
        <Button variant="tonal" type="button" onclick={trocarLados}>
          <span class="material-symbols-outlined" aria-hidden="true"
            >swap_horiz</span
          >
          Trocar
        </Button>
      </div>

      <div class="selecao-coluna">
        <h2 class="coluna-titulo">Duplicata (será mesclada)</h2>
        <PessoaPicker
          bind:name={duplicateName}
          bind:contact={duplicateContact}
          bind:pessoaId={duplicateId}
          allowCreate={false}
        />
      </div>
    </div>

    {#if mesmaPessoaSelecionada}
      <p class="erro-inline">As duas pessoas devem ser diferentes.</p>
    {/if}

    <div class="acoes">
      <Button
        variant="filled"
        type="button"
        disabled={!podeComparar || comparando}
        onclick={carregarComparacao}
      >
        {comparando ? "Comparando…" : "Comparar"}
      </Button>
    </div>
  {:else if fase === "comparar" && preview}
    {#if preview.resolvedTargetId !== targetId || preview.resolvedDuplicateId !== duplicateId}
      <p class="aviso-info">
        Um dos registros escolhidos já havia sido mesclado antes — usando os
        registros atuais: <strong>{preview.target.name}</strong> e
        <strong>{preview.duplicate.name}</strong>.
      </p>
    {/if}

    <div class="comparacao-grid">
      <div class="comparacao-coluna">
        <h2 class="coluna-titulo">Sobrevivente</h2>
        <p class="campo-fixo"><strong>Nome:</strong> {preview.target.name}</p>
        <p class="campo-fixo">
          <strong>Contato:</strong>
          {fmtContato(preview.target.contact)}
        </p>
      </div>
      <div class="comparacao-coluna">
        <h2 class="coluna-titulo">Duplicata</h2>
        <p class="campo-fixo">
          <strong>Nome:</strong>
          {preview.duplicate.name}
        </p>
        <p class="campo-fixo">
          <strong>Contato:</strong>
          {fmtContato(preview.duplicate.contact)}
        </p>
      </div>
    </div>

    <div class="campo-origem">
      <span class="campo-origem-label">Nome do resultado</span>
      <div
        class="origem-toggle"
        role="radiogroup"
        aria-label="Nome do resultado"
      >
        <button
          type="button"
          class="origem-opt"
          class:selected={origemName === "target"}
          onclick={() => (origemName = "target")}
        >
          {preview.target.name}
        </button>
        <button
          type="button"
          class="origem-opt"
          class:selected={origemName === "duplicate"}
          onclick={() => (origemName = "duplicate")}
        >
          {preview.duplicate.name}
        </button>
      </div>
    </div>

    <div class="campo-origem">
      <span class="campo-origem-label">Contato do resultado</span>
      <div
        class="origem-toggle"
        role="radiogroup"
        aria-label="Contato do resultado"
      >
        <button
          type="button"
          class="origem-opt"
          class:selected={origemContact === "target"}
          onclick={() => (origemContact = "target")}
        >
          {fmtContato(preview.target.contact)}
        </button>
        <button
          type="button"
          class="origem-opt"
          class:selected={origemContact === "duplicate"}
          onclick={() => (origemContact = "duplicate")}
        >
          {fmtContato(preview.duplicate.contact)}
        </button>
      </div>
    </div>

    <p class="referencias-resumo">
      Serão re-apontados: <strong>{preview.referencias.reservas}</strong>
      reserva(s),
      <strong>{preview.referencias.agendamentos}</strong>
      agendamento(s){#if preview.referencias.membros > 0}, <strong
          >{preview.referencias.membros}</strong
        > vínculo(s) de membro{/if}{#if preview.referencias.logins > 0}, <strong
          >{preview.referencias.logins}</strong
        > login(s){/if}{#if preview.referencias.voluntariosPrevistos > 0}, <strong
          >{preview.referencias.voluntariosPrevistos}</strong
        > voluntário(s) planejado(s){/if}{#if preview.referencias.voluntariosEfetivos > 0},
        <strong>{preview.referencias.voluntariosEfetivos}</strong>
        voluntário(s) efetivo(s){/if}{#if preview.referencias.mesclagensAnteriores > 0},
        <strong>{preview.referencias.mesclagensAnteriores}</strong>
        mesclagem(ns) anterior(es) desta pessoa{/if}{#if preview.referencias.prescricoes > 0},
        <strong>{preview.referencias.prescricoes}</strong>
        prescrição(ões){/if}{#if preview.referencias.passes > 0},
        <strong>{preview.referencias.passes}</strong>
        passe(s){/if}{#if preview.referencias.inscricoesServicoMensal > 0},
        <strong>{preview.referencias.inscricoesServicoMensal}</strong>
        inscrição(ões) em serviço mensal{/if}.
    </p>

    {#if preview.consolidaMembro}
      <div class="membro-aviso" class:bloqueado={!preview.podeConcluir}>
        <span class="material-symbols-outlined" aria-hidden="true">warning</span
        >
        <div>
          <p class="membro-aviso-titulo">
            Ambas as pessoas possuem registro de membro
          </p>
          {#if !preview.podeConcluir}
            <p class="membro-aviso-texto">{preview.motivoBloqueio}</p>
          {:else}
            <p class="membro-aviso-texto">
              Esta mesclagem vai unir os dois registros de Membro num só,
              preservando o registro mais antigo e a união das renovações.
            </p>
          {/if}
        </div>
      </div>

      {#if preview.podeConcluir && preview.membroTarget && preview.membroDuplicate}
        <div class="comparacao-grid">
          <div class="comparacao-coluna">
            <p class="campo-fixo">
              <strong>Registrado em:</strong>
              {preview.membroTarget.dataRegistro}
            </p>
            <p class="campo-fixo">
              <strong>Renovações:</strong>
              {preview.membroTarget.renovacoes.length}
            </p>
          </div>
          <div class="comparacao-coluna">
            <p class="campo-fixo">
              <strong>Registrado em:</strong>
              {preview.membroDuplicate.dataRegistro}
            </p>
            <p class="campo-fixo">
              <strong>Renovações:</strong>
              {preview.membroDuplicate.renovacoes.length}
            </p>
          </div>
        </div>

        {#if preview.membroTarget.endereco !== undefined && preview.membroDuplicate.endereco !== undefined}
          <div class="campo-origem">
            <span class="campo-origem-label">Endereço do resultado</span>
            <div
              class="origem-toggle"
              role="radiogroup"
              aria-label="Endereço do resultado"
            >
              <button
                type="button"
                class="origem-opt"
                class:selected={origemEndereco === "target"}
                onclick={() => (origemEndereco = "target")}
              >
                {fmt(preview.membroTarget.endereco ?? "")}
              </button>
              <button
                type="button"
                class="origem-opt"
                class:selected={origemEndereco === "duplicate"}
                onclick={() => (origemEndereco = "duplicate")}
              >
                {fmt(preview.membroDuplicate.endereco ?? "")}
              </button>
            </div>
          </div>
        {/if}

        {#if preview.membroTarget.telefone !== undefined && preview.membroDuplicate.telefone !== undefined}
          <div class="campo-origem">
            <span class="campo-origem-label"
              >Telefone (filiação) do resultado</span
            >
            <div
              class="origem-toggle"
              role="radiogroup"
              aria-label="Telefone (filiação) do resultado"
            >
              <button
                type="button"
                class="origem-opt"
                class:selected={origemTelefoneMembro === "target"}
                onclick={() => (origemTelefoneMembro = "target")}
              >
                {fmtContato(preview.membroTarget.telefone ?? "")}
              </button>
              <button
                type="button"
                class="origem-opt"
                class:selected={origemTelefoneMembro === "duplicate"}
                onclick={() => (origemTelefoneMembro = "duplicate")}
              >
                {fmtContato(preview.membroDuplicate.telefone ?? "")}
              </button>
            </div>
          </div>
        {/if}

        <div class="campo-origem">
          <span class="campo-origem-label">Autoriza uso de imagem</span>
          <div
            class="origem-toggle"
            role="radiogroup"
            aria-label="Autoriza uso de imagem"
          >
            <button
              type="button"
              class="origem-opt"
              class:selected={origemAutorizaImagem === "target"}
              onclick={() => (origemAutorizaImagem = "target")}
            >
              {preview.membroTarget.autorizaImagem ? "Sim" : "Não"}
            </button>
            <button
              type="button"
              class="origem-opt"
              class:selected={origemAutorizaImagem === "duplicate"}
              onclick={() => (origemAutorizaImagem = "duplicate")}
            >
              {preview.membroDuplicate.autorizaImagem ? "Sim" : "Não"}
            </button>
          </div>
        </div>
      {/if}
    {/if}

    <div class="acoes">
      <Button
        variant="filled"
        type="button"
        disabled={!preview.podeConcluir || mesclando}
        onclick={confirmarMesclagem}
      >
        {mesclando ? "Mesclando…" : "Confirmar mesclagem"}
      </Button>
      <Button variant="text" type="button" onclick={voltarParaSelecao}>
        Voltar
      </Button>
    </div>
  {:else if fase === "resultado" && result}
    <div class="resultado">
      <span class="material-symbols-outlined resultado-icone" aria-hidden="true"
        >check_circle</span
      >
      <p class="resultado-titulo">
        Mesclagem concluída: <strong>{result.target.name}</strong>
      </p>
      <p class="campo-fixo">
        Re-apontados: {result.reapontadas.reservas} reserva(s), {result
          .reapontadas.agendamentos} agendamento(s){#if result.reapontadas.membros > 0},
          {result.reapontadas.membros} vínculo(s) de membro{/if}{#if result.reapontadas.logins > 0},
          {result.reapontadas.logins} login(s){/if}{#if result.reapontadas.voluntariosPrevistos > 0},
          {result.reapontadas.voluntariosPrevistos} voluntário(s) planejado(s)
        {/if}{#if result.reapontadas.voluntariosEfetivos > 0},
          {result.reapontadas.voluntariosEfetivos} voluntário(s) efetivo(s)
        {/if}{#if result.reapontadas.mesclagensAnteriores > 0},
          {result.reapontadas.mesclagensAnteriores} mesclagem(ns) anterior(es) desta
          pessoa
        {/if}{#if result.reapontadas.prescricoes > 0},
          {result.reapontadas.prescricoes} prescrição(ões)
        {/if}{#if result.reapontadas.passes > 0},
          {result.reapontadas.passes} passe(s)
        {/if}{#if result.reapontadas.inscricoesServicoMensal > 0},
          {result.reapontadas.inscricoesServicoMensal} inscrição(ões) em serviço mensal
        {/if}.
      </p>
      {#if result.consolidouMembro}
        <p class="campo-fixo">Os registros de Membro foram consolidados.</p>
      {/if}
      {#if result.residuo.reservas > 0 || result.residuo.agendamentos > 0 || result.residuo.membros > 0 || result.residuo.logins > 0 || result.residuo.voluntariosPrevistos > 0 || result.residuo.voluntariosEfetivos > 0 || result.residuo.mesclagensAnteriores > 0 || result.residuo.prescricoes > 0 || result.residuo.passes > 0 || result.residuo.inscricoesServicoMensal > 0}
        <div class="aviso-residuo">
          <p class="aviso-residuo-titulo">
            Algumas referências não puderam ser fechadas automaticamente e podem
            exigir atenção manual:
          </p>
          <ul class="aviso-residuo-lista">
            {#if result.residuo.logins > 0}
              <li class="aviso-residuo-login">
                <strong>{result.residuo.logins}</strong> login(s) — a pessoa pode
                ficar sem conseguir acessar o app
              </li>
            {/if}
            {#if result.residuo.reservas > 0}
              <li><strong>{result.residuo.reservas}</strong> reserva(s)</li>
            {/if}
            {#if result.residuo.agendamentos > 0}
              <li>
                <strong>{result.residuo.agendamentos}</strong> agendamento(s)
              </li>
            {/if}
            {#if result.residuo.membros > 0}
              <li>
                <strong>{result.residuo.membros}</strong> vínculo(s) de membro
              </li>
            {/if}
            {#if result.residuo.voluntariosPrevistos > 0}
              <li>
                <strong>{result.residuo.voluntariosPrevistos}</strong> voluntário(s)
                planejado(s)
              </li>
            {/if}
            {#if result.residuo.voluntariosEfetivos > 0}
              <li>
                <strong>{result.residuo.voluntariosEfetivos}</strong> voluntário(s)
                efetivo(s)
              </li>
            {/if}
            {#if result.residuo.mesclagensAnteriores > 0}
              <li>
                <strong>{result.residuo.mesclagensAnteriores}</strong> mesclagem(ns)
                anterior(es) desta pessoa
              </li>
            {/if}
            {#if result.residuo.prescricoes > 0}
              <li>
                <strong>{result.residuo.prescricoes}</strong> prescrição(ões)
              </li>
            {/if}
            {#if result.residuo.passes > 0}
              <li><strong>{result.residuo.passes}</strong> passe(s)</li>
            {/if}
            {#if result.residuo.inscricoesServicoMensal > 0}
              <li>
                <strong>{result.residuo.inscricoesServicoMensal}</strong>
                inscrição(ões) em serviço mensal
              </li>
            {/if}
          </ul>
        </div>
      {/if}
    </div>

    <div class="acoes">
      <Button variant="filled" type="button" onclick={novaMesclagem}>
        Nova mesclagem
      </Button>
    </div>
  {:else}
    <LoadingFeedback variant="spinner" label="Carregando…" />
  {/if}
</div>

<style>
  .painel {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
  }
  .intro {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
    max-width: 40rem;
  }
  .selecao-grid {
    display: grid;
    /* 3 filhos no DOM (coluna, botão Trocar, coluna) — 1fr 1fr sozinho
       quebrava a grade em duas linhas e o botão sobrepunha a lista de
       sugestões da primeira coluna (achado pelo smoke e2e, Step 32). */
    grid-template-columns: 1fr auto 1fr;
    gap: 1rem;
    align-items: start;
  }
  .trocar-wrap {
    /* Nunca passar class= para o Button do m3-svelte: {...props} espalhado
       depois de class="m3-container ..." SOBRESCREVE a classe inteira
       (perde position:relative), fazendo o hitbox do Layer (position:
       absolute; inset:0) escapar para o viewport inteiro — achado pelo
       smoke e2e, Step 32. Posicionamento fica neste wrapper. */
    padding-top: 2rem;
  }
  .comparacao-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 1rem;
    align-items: start;
  }
  .selecao-coluna,
  .comparacao-coluna {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 1rem;
    background: var(--m3c-surface-container-low);
    border-radius: 12px;
    border: 1px solid var(--m3c-outline-variant);
  }
  .coluna-titulo {
    margin: 0;
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
  }
  .campo-fixo {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .erro-inline {
    margin: 0;
    font: var(--m3-body-small);
    color: var(--m3c-error);
  }
  .aviso-info {
    margin: 0;
    padding: 0.75rem 1rem;
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
    border-radius: 8px;
    font: var(--m3-body-medium);
  }
  .aviso-residuo {
    padding: 0.75rem 1rem;
    background: var(--m3c-error-container);
    color: var(--m3c-on-error-container);
    border-radius: 8px;
    font: var(--m3-body-medium);
  }
  .aviso-residuo-titulo {
    margin: 0 0 0.375rem;
  }
  .aviso-residuo-lista {
    margin: 0;
    padding-left: 1.25rem;
  }
  .aviso-residuo-login {
    font-weight: 600;
  }
  .referencias-resumo {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .membro-aviso {
    display: flex;
    gap: 0.75rem;
    padding: 0.75rem 1rem;
    background: var(--m3c-tertiary-container);
    color: var(--m3c-on-tertiary-container);
    border-radius: 8px;
  }
  .membro-aviso.bloqueado {
    background: var(--m3c-error-container);
    color: var(--m3c-on-error-container);
  }
  .membro-aviso-titulo {
    margin: 0 0 0.25rem;
    font: var(--m3-title-small);
  }
  .membro-aviso-texto {
    margin: 0;
    font: var(--m3-body-medium);
  }
  .campo-origem {
    display: flex;
    flex-direction: column;
    gap: 0.375rem;
  }
  .campo-origem-label {
    font: var(--m3-label-large);
    color: var(--m3c-on-surface-variant);
  }
  .origem-toggle {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0.5rem;
  }
  .origem-opt {
    padding: 0.5rem 0.75rem;
    min-height: 44px;
    border: 1px solid var(--m3c-outline);
    border-radius: 8px;
    background: transparent;
    color: var(--m3c-on-surface);
    font: var(--m3-body-medium);
    text-align: left;
    cursor: pointer;
    transition:
      background-color 120ms ease,
      border-color 120ms ease;
  }
  .origem-opt:hover {
    background: color-mix(in srgb, var(--m3c-on-surface) 8%, transparent);
  }
  .origem-opt.selected {
    background: var(--m3c-secondary-container);
    border-color: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
    font-weight: 600;
  }
  .acoes {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  .resultado {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    align-items: flex-start;
    padding: 1rem;
    background: var(--m3c-surface-container-low);
    border-radius: 12px;
    border: 1px solid var(--m3c-outline-variant);
  }
  .resultado-icone {
    font-size: 32px;
    color: var(--m3c-primary);
  }
  .resultado-titulo {
    margin: 0;
    font: var(--m3-title-medium);
    color: var(--m3c-on-surface);
  }
  @media (max-width: 599px) {
    .selecao-grid,
    .comparacao-grid {
      grid-template-columns: 1fr;
    }
  }
</style>
