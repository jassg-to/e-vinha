<script lang="ts">
  import { Button, TextField } from "m3-svelte";
  import PessoaPicker from "./PessoaPicker.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import { api } from "$lib/api";
  import { formatarContato, normalizarContato } from "$lib/contato";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { PLACEHOLDER_IDENTIDADE_AUSENTE } from "$lib/identidadeReservas";

  // VinculoPessoaControl (P10, modificado na P11 — vínculo obrigatório no
  // Almoço) — bloco de vínculo compartilhado pelas duas superfícies de
  // edição de reserva do Almoço (página de edição e linha expandida do
  // Caixa). Resolve a identidade da Pessoa vinculada por api.getPessoa e
  // expõe vincular/trocar + correção inline de nome/telefone.
  //
  // Mudanças da P11 (Architect.md §Abordagem 7):
  //   - Sai a ação "Desvincular" — vínculo obrigatório não convive com um
  //     botão que o remove (Analyst Q7).
  //   - Saem as props snapshotName/snapshotContact. A semente do rascunho do
  //     picker passa a ser a IDENTIDADE RESOLVIDA da Pessoa vinculada
  //     (identidadeNome/identidadeTelefone), que o componente já tem — não
  //     há mais snapshot da reserva para semear a partir dele.
  //   - Entra pessoaIdPersistido (não-bindable) ao lado de pessoaId
  //     (bindable = seleção pendente). Regra R2-W7 herdada da P10, não-
  //     negociável: a correção inline endereça SEMPRE o vínculo persistido,
  //     nunca o pendente. Quando pessoaId !== pessoaIdPersistido (troca
  //     pendente), a correção fica desabilitada e a identidade recém-
  //     escolhida aparece em leitura, com a dica de salvar primeiro.
  //   - Entra o bloco de correção inline (nome/telefone, persiste na hora via
  //     api.updatePessoa) — mesmo padrão que a P10 construiu para o
  //     agendamento (frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte).
  //   - Entra onIdentidadeCorrigida — o consumidor (Caixa) usa para regravar
  //     a entrada do cache de identidade na hora, sem esperar um refresh.
  //
  // Dois estados degenerados, não um (F4/A7, catalogo-pessoas-consistencia
  // P12): a LEITURA (GET /pessoas/{id}) atravessa a cadeia de mesclagem e
  // devolve redirectedFrom preenchido quando o id vinculado foi absorvido —
  // mas a ESCRITA (PATCH /pessoas/{id}) NÃO segue a cadeia, por decisão viva
  // (AD-043/D2), e responde 409 se apontada para um id tombstoneado. É por
  // isso que este componente distingue "mesclada" (o GET resolveu, mas
  // corrigir aqui bateria no 409) de "não encontrada" (404 — o documento não
  // existe mais) — nos dois casos a correção inline fica indisponível e só
  // "Trocar" é oferecida, mas o texto exibido é diferente para não confundir
  // a operadora sobre qual é o problema real.
  //
  // NÃO edita frontend/src/app.html além do comentário do subset (Passo 26) —
  // link_off continua no subset porque VinculoLoginDialog.svelte também o usa.
  interface Props {
    pessoaId: string;
    pessoaIdPersistido: string;
    onIdentidadeCorrigida?: (
      pessoaId: string,
      identidade: { name: string; contact: string },
    ) => void;
  }
  let {
    pessoaId = $bindable(""),
    pessoaIdPersistido,
    onIdentidadeCorrigida,
  }: Props = $props();

  let identidadeNome = $state<string | null>(null);
  let identidadeTelefone = $state("");
  let carregando = $state(false);
  let naoEncontrada = $state(false);
  // mesclada (F4/A7): redirectedFrom !== "" no GET — o vínculo aponta para um
  // tombstone. Correção inline indisponível (PATCH bateria em 409, AD-043/
  // D2), só "Trocar" — mesmo tratamento de naoEncontrada, texto diferente.
  let mesclada = $state(false);
  let mescladaPlaceholder = $state("");

  // Rascunho da correção inline — semeado do que resolveu, editado à parte
  // para não mutar identidadeNome/identidadeTelefone antes do save confirmar.
  let correcaoNome = $state("");
  let correcaoTelefone = $state("");
  let correcaoSalvando = $state(false);

  // Resolve a identidade sempre que pessoaId muda (inclusive troca vinda de
  // fora, se o consumidor resetar a prop). idResolvido evita corrida: uma
  // resposta atrasada de um id antigo não pode sobrescrever o estado depois
  // que o id já mudou de novo.
  let idResolvido = $state("");
  $effect(() => {
    const id = pessoaId;
    if (id === "") {
      idResolvido = "";
      identidadeNome = null;
      identidadeTelefone = "";
      naoEncontrada = false;
      mesclada = false;
      return;
    }
    if (id === idResolvido) return;
    resolverIdentidade(id);
  });

  async function resolverIdentidade(id: string): Promise<void> {
    carregando = true;
    naoEncontrada = false;
    mesclada = false;
    try {
      const detalhe = await api.getPessoa(id);
      if (id !== pessoaId) return; // pessoaId já mudou de novo — descarta
      idResolvido = id;
      if (detalhe.redirectedFrom !== "") {
        // O id vinculado é um tombstone: o GET seguiu a cadeia e devolveu a
        // Pessoa canônica, mas PATCH /pessoas/{id vinculado} responderia 409
        // (a escrita não segue a cadeia, AD-043/D2) — correção inline
        // desabilitada, só "Trocar" resolve.
        identidadeNome = null;
        identidadeTelefone = "";
        mesclada = true;
        mescladaPlaceholder = `${detalhe.name} (pessoa mesclada — use "Trocar")`;
      } else {
        identidadeNome = detalhe.name;
        identidadeTelefone = detalhe.contact;
        correcaoNome = detalhe.name;
        // O campo de correção abre com o contato FORMATADO (o backend normaliza
        // ao salvar); identidadeTelefone segue cru e é formatado só na exibição.
        correcaoTelefone = formatarContato(detalhe.contact);
      }
    } catch (e: unknown) {
      if (id !== pessoaId) return;
      const status = (e as { status?: number }).status;
      if (status === 404) {
        idResolvido = id;
        identidadeNome = null;
        identidadeTelefone = "";
        naoEncontrada = true;
      } else {
        snackbarStore.show({
          text: (e as Error).message,
          severity: "error",
        });
      }
    } finally {
      carregando = false;
    }
  }

  // --- picker de troca/vinculação ---
  let pickerAberto = $state(false);
  let pickerNome = $state("");
  let pickerContato = $state("");
  let pickerPessoaId = $state("");

  function abrirPicker(): void {
    // Semente do rascunho do picker = identidade RESOLVIDA da Pessoa
    // vinculada (P11) — não há mais snapshot da reserva para semear a
    // partir dele. identidadeNome é string | null (R1-N3).
    pickerNome = identidadeNome ?? "";
    pickerContato = identidadeTelefone;
    pickerPessoaId = "";
    pickerAberto = true;
  }

  function fecharPicker(): void {
    pickerAberto = false;
    pickerNome = "";
    pickerContato = "";
    pickerPessoaId = "";
  }

  // Reage à seleção/criação no picker: só pessoaId sai do picker para o
  // formulário — name/contact do rascunho do picker são descartados aqui.
  $effect(() => {
    if (pickerAberto && pickerPessoaId !== "") {
      pessoaId = pickerPessoaId;
      fecharPicker();
    }
  });

  // Correção inline (P11): grava SEMPRE em pessoaIdPersistido — o vínculo
  // PERSISTIDO, nunca o pendente (regra R2-W7, herdada da P10). Só alcançável
  // quando pessoaId === pessoaIdPersistido (sem troca pendente) e a
  // identidade resolveu (sem 404) — o template já gateia isso.
  async function salvarCorrecao(): Promise<void> {
    if (pessoaId !== pessoaIdPersistido || naoEncontrada || mesclada) return;
    const nome = correcaoNome.trim();
    if (nome === "") {
      snackbarStore.show({ text: "O nome é obrigatório.", severity: "error" });
      return;
    }
    correcaoSalvando = true;
    try {
      // O campo abre FORMATADO; o que sai é o valor normalizado (E.164 se for
      // telefone canonizável) — o backend normaliza de novo, mas manter o
      // payload e o callback em E.164 evita vazar a formatação de tela.
      const telefone = normalizarContato(correcaoTelefone);
      await api.updatePessoa(pessoaIdPersistido, {
        name: nome,
        contact: telefone === "" ? null : telefone,
      });
      identidadeNome = nome;
      identidadeTelefone = telefone;
      snackbarStore.show({
        text: "Correção da pessoa salva.",
        severity: "info",
      });
      onIdentidadeCorrigida?.(pessoaIdPersistido, {
        name: nome,
        contact: telefone,
      });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      correcaoSalvando = false;
    }
  }
</script>

<div class="vinculo-control">
  {#if pickerAberto}
    <div class="picker-area">
      <PessoaPicker
        bind:name={pickerNome}
        bind:contact={pickerContato}
        bind:pessoaId={pickerPessoaId}
        nameLabel="Nome da pessoa"
        contactLabel="Telefone ou usuário do WhatsApp"
      />
      <Button variant="text" type="button" onclick={fecharPicker}>
        Cancelar
      </Button>
    </div>
  {:else if pessoaId === ""}
    <!-- Estado alcançável por dado ANTERIOR à obrigatoriedade do vínculo (P11, AD-046)
         e, desde lancamento-almoco (D1), pelo walk-in anônimo do Caixa (pessoaId "" com
         anonimo true). O rótulo e o "Vincular" servem aos dois casos. Fora o walk-in
         anônimo, CreateReserva/CreateAgendamento exigem pessoaId (F8). -->
    <div class="estado-orfa">
      <span class="rotulo">Sem vínculo com o catálogo</span>
      <Button variant="tonal" type="button" onclick={abrirPicker}>
        <span class="material-symbols-outlined" aria-hidden="true">link</span>
        Vincular
      </Button>
    </div>
  {:else}
    <div class="estado-vinculada">
      {#if carregando}
        <LoadingFeedback size={20} label="Resolvendo pessoa…" />
      {:else if naoEncontrada}
        <span class="identidade-ausente">{PLACEHOLDER_IDENTIDADE_AUSENTE}</span>
        <div class="acoes">
          <Button variant="tonal" type="button" onclick={abrirPicker}>
            <span class="material-symbols-outlined" aria-hidden="true"
              >link</span
            >
            Trocar
          </Button>
        </div>
      {:else if mesclada}
        <span class="identidade-ausente">{mescladaPlaceholder}</span>
        <div class="acoes">
          <Button variant="tonal" type="button" onclick={abrirPicker}>
            <span class="material-symbols-outlined" aria-hidden="true"
              >link</span
            >
            Trocar
          </Button>
        </div>
      {:else if pessoaId !== pessoaIdPersistido}
        <div class="identidade-pendente">
          <p class="identidade-aviso">
            Troca pendente — salve a reserva para confirmar.
          </p>
          <span class="identidade">
            <span class="identidade-nome">{identidadeNome}</span>
            {#if identidadeTelefone !== ""}
              <span class="identidade-tel"
                >{formatarContato(identidadeTelefone)}</span
              >
            {/if}
          </span>
        </div>
        <div class="acoes">
          <Button variant="tonal" type="button" onclick={abrirPicker}>
            <span class="material-symbols-outlined" aria-hidden="true"
              >link</span
            >
            Trocar de novo
          </Button>
        </div>
      {:else}
        <span class="identidade">
          <span class="identidade-nome">{identidadeNome}</span>
          {#if identidadeTelefone !== ""}
            <span class="identidade-tel"
              >{formatarContato(identidadeTelefone)}</span
            >
          {/if}
        </span>
        <div class="identidade-correcao">
          <TextField
            label="Nome da pessoa"
            type="text"
            bind:value={correcaoNome}
          />
          <TextField
            label="Contato"
            type="text"
            bind:value={correcaoTelefone}
          />
          <div class="acoes">
            <Button
              variant="tonal"
              type="button"
              disabled={correcaoSalvando}
              onclick={salvarCorrecao}
            >
              {correcaoSalvando ? "Salvando…" : "Salvar correção da pessoa"}
            </Button>
            <Button variant="text" type="button" onclick={abrirPicker}>
              <span class="material-symbols-outlined" aria-hidden="true"
                >link</span
              >
              Trocar
            </Button>
          </div>
        </div>
      {/if}
    </div>
  {/if}
</div>

<style>
  .vinculo-control {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  .estado-orfa,
  .estado-vinculada {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;
  }
  .rotulo {
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface-variant);
  }
  .identidade {
    display: flex;
    flex-direction: column;
  }
  .identidade-nome {
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
  }
  .identidade-tel {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .identidade-ausente {
    font: var(--m3-body-medium);
    color: var(--m3c-error);
    font-style: italic;
  }
  .identidade-pendente {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }
  .identidade-aviso {
    font: var(--m3-body-small);
    color: var(--m3c-tertiary);
    margin: 0;
  }
  .identidade-correcao {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    width: 100%;
  }
  .acoes {
    display: flex;
    gap: 0.5rem;
  }
  /* Alvo tocável mínimo de 44px nas ações (vincular/trocar/salvar correção) —
     mobile-first, tela de edição de reserva (Analyst.md §Decisão de
     dispositivo; frontend-svelte.md §Alvo tocável). */
  .acoes :global(button),
  .estado-orfa :global(button) {
    min-height: 44px;
  }
  .picker-area {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
</style>
