<script lang="ts">
  import { Button, TextField } from "m3-svelte";
  import PageHeader from "$lib/components/PageHeader.svelte";
  import LoadingFeedback from "$lib/components/LoadingFeedback.svelte";
  import PessoaPicker from "$lib/components/pessoas/PessoaPicker.svelte";
  import MergePessoasPanel from "$lib/components/pessoas/MergePessoasPanel.svelte";
  import { api, type PessoaDetail, type UpdatePessoaPayload } from "$lib/api";
  import { sessaoStore } from "$lib/stores/sessao";
  import { snackbarStore } from "$lib/stores/snackbar";
  import { formatarContato, normalizarContato } from "$lib/contato";

  // Tela do catálogo de Pessoas (catalogo-pessoas-crud): buscar → detalhe →
  // corrigir identidade, com a mesclagem de duplicatas embutida.
  //
  // Mora sob /membros por organização de menu, mas o gate é o do CATÁLOGO
  // (podeAcessarCatalogo, no +layout.svelte irmão), não roles.membros — a
  // Pessoa é entidade de plataforma. Ver AD-043.
  //
  // Busca-primeiro: não há endpoint de listagem (decisão do Analyst). O
  // PessoaPicker é o localizador.

  // --- localizador ---
  let buscaName = $state("");
  let buscaContact = $state("");
  let pessoaId = $state("");

  // --- detalhe ---
  let detalhe = $state<PessoaDetail | null>(null);
  let carregando = $state(false);

  // --- rascunho de edição ---
  let editName = $state("");
  let editContact = $state("");
  let salvando = $state(false);

  let podeMesclar = $derived(Boolean($sessaoStore.roles.gestao));

  // Sujo = há algo a salvar. Comparado contra o detalhe carregado, não contra
  // o estado inicial: recarregar depois de salvar volta a limpar o botão.
  // O contato é comparado por normalizarContato nos dois lados (R1-W5): o campo
  // abre FORMATADO, e uma Pessoa ainda não migrada (gravada "416 555 1234")
  // não pode abrir suja nem enviar `contact` quando só a formatação mudou.
  let sujo = $derived(
    detalhe !== null &&
      (editName.trim() !== detalhe.name ||
        normalizarContato(editContact) !== normalizarContato(detalhe.contact)),
  );

  function descartarDetalhe(): void {
    detalhe = null;
    editName = "";
    editContact = "";
  }

  async function carregarDetalhe(id: string): Promise<void> {
    carregando = true;
    try {
      const d = await api.getPessoa(id);
      detalhe = d;
      editName = d.name;
      editContact = formatarContato(d.contact);
    } catch (e: unknown) {
      descartarDetalhe();
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      carregando = false;
    }
  }

  // O PessoaPicker NÃO emite callback de seleção — selecionar() só escreve nas
  // props $bindable. Por isso a tela reage a pessoaId mudar, e precisa tratar
  // os DOIS sentidos: preenchido → carrega o detalhe; vazio (a operadora
  // voltou a digitar) → descarta detalhe e rascunho, senão o form fica
  // editando uma Pessoa que não é mais a selecionada (D9).
  let idCarregado = $state("");
  $effect(() => {
    const id = pessoaId;
    if (id === "") {
      idCarregado = "";
      descartarDetalhe();
      return;
    }
    if (id === idCarregado) return;
    idCarregado = id;
    carregarDetalhe(id);
  });

  async function salvar(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (!detalhe) return;
    const nome = editName.trim();
    if (nome === "") {
      snackbarStore.show({ text: "O nome é obrigatório.", severity: "error" });
      return;
    }

    // Só envia o que mudou — a semântica AD-003 é por campo, e mandar tudo
    // sempre geraria audit de campo que ninguém tocou.
    const payload: UpdatePessoaPayload = {};
    if (nome !== detalhe.name) payload.name = nome;
    const fone = normalizarContato(editContact);
    if (fone !== normalizarContato(detalhe.contact))
      payload.contact = fone === "" ? null : fone;

    salvando = true;
    try {
      const atualizada = await api.updatePessoa(detalhe.id, payload);
      detalhe = atualizada;
      editName = atualizada.name;
      editContact = formatarContato(atualizada.contact);
      // O picker guarda o nome digitado; sem isto ele continuaria exibindo o
      // nome ANTIGO ao lado de um detalhe já corrigido.
      buscaName = atualizada.name;
      buscaContact = atualizada.contact;
      snackbarStore.show({ text: "Pessoa atualizada.", severity: "info" });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      salvando = false;
    }
  }

  function formatarData(iso: string): string {
    if (!iso) return "—";
    return new Date(iso).toLocaleDateString("pt-BR", {
      day: "2-digit",
      month: "2-digit",
      year: "numeric",
    });
  }

  function fmt(v: string): string {
    return v.trim() !== "" ? v : "—";
  }
</script>

<section class="page">
  <PageHeader
    title="Catálogo de pessoas"
    subtitle="Busque uma pessoa para ver e corrigir nome e contato."
  />

  <div class="bloco">
    <h2 class="bloco-titulo">Localizar</h2>
    <!-- allowCreate={false}: o default é true e poria um botão "criar nova
         pessoa" no localizador de uma tela cuja razão de existir é ELIMINAR
         duplicatas. Criar Pessoa continua nos forms de Atendimento, Membros e
         Almoço (D9). -->
    <PessoaPicker
      bind:name={buscaName}
      bind:contact={buscaContact}
      bind:pessoaId
      allowCreate={false}
    />
  </div>

  {#if carregando}
    <LoadingFeedback variant="spinner" label="Carregando pessoa…" />
  {:else if detalhe}
    {#if detalhe.redirectedFrom !== ""}
      <p class="aviso-info">
        A pessoa que você procurava foi mesclada com outra — mostrando o
        registro atual, <strong>{detalhe.name}</strong>.
      </p>
    {/if}

    <form class="bloco" onsubmit={salvar}>
      <h2 class="bloco-titulo">Identidade</h2>

      <TextField label="Nome" bind:value={editName} required />
      <TextField
        label="Número de telefone ou usuário do WhatsApp"
        bind:value={editContact}
      />
      <p class="dica">
        Aceita telefone, usuário do WhatsApp (com ou sem @) ou Instagram (<code
          >ig:usuário</code
        >). Deixe em branco para remover. Um valor que não casar nenhum desses
        formatos é guardado como está, mas não serve para busca.
      </p>

      <div class="leitura">
        <p class="campo-fixo">
          <strong>Apelidos:</strong>
          {detalhe.nicknames.length > 0 ? detalhe.nicknames.join(", ") : "—"}
        </p>
        <p class="campo-fixo">
          <strong>Criada em:</strong>
          {formatarData(detalhe.createdAt)}
        </p>
        <p class="campo-fixo">
          <strong>Última alteração:</strong>
          {formatarData(detalhe.updatedAt)}
        </p>
        <p class="campo-fixo">
          <strong>Chave de busca por telefone:</strong>
          {fmt(detalhe.phoneKey)}
        </p>
        <p class="campo-fixo">
          <strong>Chave de busca por usuário:</strong>
          {fmt(detalhe.usernameKey)}
        </p>
      </div>

      <div class="acoes">
        <Button variant="filled" type="submit" disabled={!sujo || salvando}>
          {salvando ? "Salvando…" : "Salvar"}
        </Button>
      </div>
    </form>
  {/if}

  <!-- Defesa em profundidade: esconder o painel de quem não tem roles.gestao é
       usabilidade; o gate real da mesclagem roda no servidor (BR-ACL-019). -->
  {#if podeMesclar}
    <div class="bloco">
      <h2 class="bloco-titulo">Mesclar duplicatas</h2>
      <MergePessoasPanel />
    </div>
  {/if}
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
  }
  .bloco {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    padding: 1rem;
    background: var(--m3c-surface-container-low);
    border-radius: 12px;
    border: 1px solid var(--m3c-outline-variant);
  }
  .bloco-titulo {
    margin: 0;
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
  }
  .leitura {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }
  .campo-fixo {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .dica {
    margin: 0;
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .aviso-info {
    margin: 0;
    padding: 0.75rem 1rem;
    background: var(--m3c-secondary-container);
    color: var(--m3c-on-secondary-container);
    border-radius: 8px;
    font: var(--m3-body-medium);
  }
  .acoes {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
</style>
