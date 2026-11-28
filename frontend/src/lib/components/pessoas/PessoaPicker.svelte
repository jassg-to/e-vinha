<script lang="ts">
  import { TextField, Button } from "m3-svelte";
  import { api, type Pessoa } from "$lib/api";
  import {
    canonPhone,
    classificarContato,
    formatarContato,
  } from "$lib/contato";
  import { debounce } from "$lib/debounce";
  import { snackbarStore } from "$lib/stores/snackbar";

  // Omnibar do catálogo de pessoas (telefone-padrao-busca-final, D6): UMA caixa
  // que busca por nome OU por telefone (completo ou os últimos 4+ dígitos) OU
  // por username; o SERVIDOR decide a estratégia (GET /pessoas?q=). Para criar
  // uma Pessoa nova, "Criar pessoa" abre os campos Nome e Contato, já
  // preenchidos com o que foi digitado.
  //
  // CONTRATO DE PROPS INALTERADO (as ~12 telas consumidoras não mudam): emite o
  // vínculo + snapshot via props bindable — `name`/`contact` (o que o operador
  // digitou/selecionou) e `pessoaId` (id da Pessoa vinculada, "" = sem vínculo).
  // Peça de plataforma — futuras integrações (Almoço, Passes) reusam.
  //
  // O que foi digitado vai para `contact` quando classifica como telefone,
  // `@username` ou `ig:` (e `name` fica ""); senão vai para `name` (e `contact`
  // fica ""). Assim o "rascunho sujo" que Caixa e reservaDraft leem continua
  // existindo. R9: `contact` pode estar FORMATADO (blur do campo Contato);
  // quem compara por igualdade com o contato persistido usa normalizarContato.
  interface Props {
    name: string;
    contact: string;
    pessoaId: string;
    // Rótulo da caixa única (modo busca).
    label?: string;
    // Rótulos dos campos do modo criação.
    nameLabel?: string;
    contactLabel?: string;
    // required: a caixa de busca (e o Nome, no modo criação) é obrigatória.
    required?: boolean;
    // allowCreate=false esconde o caminho de criação — usado por telas de
    // SELEÇÃO PURA (ex.: mesclagem de duplicatas), onde o picker serve para
    // escolher um registro já existente, não para cadastrar um novo
    // (catalogo-pessoas-merge, Architect Riscos §6).
    allowCreate?: boolean;
    // requireVinculo: mostra um aviso visual quando o operador digitou algo
    // mas não resolveu um pessoaId (nem selecionou sugestão, nem criou).
    // NÃO muda a semântica de `required`. É só feedback visual: o bloqueio
    // real de submit é responsabilidade do form consumidor (guard manual
    // `if (xPessoaId === "")` — ver recepcao/+page.svelte e
    // agendamentos/+page.svelte). Um consumidor futuro que ligue
    // requireVinculo sem replicar o guard manual teria aviso visível mas
    // submit não bloqueado (Architect Risks §5).
    requireVinculo?: boolean;
  }
  let {
    name = $bindable(""),
    contact = $bindable(""),
    pessoaId = $bindable(""),
    label = "Buscar pessoa por nome ou telefone",
    nameLabel = "Nome",
    contactLabel = "Telefone ou usuário do WhatsApp",
    required = false,
    allowCreate = true,
    requireVinculo = false,
  }: Props = $props();

  let modo = $state<"busca" | "criacao">("busca");
  let suggestions = $state<Pessoa[]>([]);
  let searching = $state(false);
  let creating = $state(false);
  // Só mostra a área de sugestões depois de uma busca disparada por digitação —
  // evita piscar a lista ao pré-preencher (prefill de query-param / remarcação).
  let active = $state(false);

  const NAME_MIN = 2; // prefixo curto demais varre resultados amplos.
  const FINAL_MIN = 4; // últimos dígitos do telefone (D4).

  // O texto da caixa é o que o pai escreveu em name; senão em contact — a mesma
  // regra que a digitação produz, então prefill por query-param, divisão e
  // reset para "" caem no mesmo caminho (R2-N5).
  const texto = $derived(name !== "" ? name : contact);
  const temTexto = $derived(texto.trim() !== "");

  // --- Sincronização com o pai (R2) -------------------------------------
  // Toda escrita INTERNA em name/contact passa por `escrever`, que lembra o
  // que escreveu. Se name/contact mudarem sem ter sido por aqui, foi o pai
  // (reset após salvar, prefill, remarcação): limpa o estado transitório e,
  // se estava no modo criação com tudo zerado, volta à busca.
  let meus = "\u0000";
  function escrever(n: string, c: string): void {
    meus = n + "\u0000" + c;
    name = n;
    contact = c;
  }
  $effect(() => {
    const atual = name + "\u0000" + contact;
    if (atual === meus) return;
    meus = atual;
    debounced.cancel();
    seq++;
    suggestions = [];
    searching = false;
    active = false;
    if (modo === "criacao" && name === "" && contact === "") modo = "busca";
  });
  // Um vínculo escrito por fora (pessoaId preenchido) encerra a criação.
  $effect(() => {
    if (modo === "criacao" && pessoaId !== "") modo = "busca";
  });

  // --- Busca -------------------------------------------------------------

  // Espelho do que o servidor responde sem consulta (SearchOmnibar): não gasta
  // ida e volta com entrada que ele resolveria com [].
  function deveBuscar(raw: string): boolean {
    const q = raw.trim();
    if (q === "") return false;
    const tipo = classificarContato(q);
    if (tipo === "instagram") return false;
    if (tipo === "telefone") {
      if (canonPhone(q) !== null) return true; // número completo
      if (q.startsWith("+")) return false; // "+" incompleto nunca é final
      return q.replace(/\D/g, "").length >= FINAL_MIN;
    }
    return q.length >= NAME_MIN; // nome ou username
  }

  // Descarta resposta de busca superada por uma mais nova (ou por seleção).
  let seq = 0;

  async function executarBusca(q: string): Promise<void> {
    const minha = ++seq;
    searching = true;
    try {
      const res = await api.searchPessoas(q.trim());
      if (minha === seq) suggestions = res;
    } catch (e: unknown) {
      if (minha !== seq) return;
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      suggestions = [];
    } finally {
      if (minha === seq) searching = false;
    }
  }

  const debounced = debounce((q: string) => void executarBusca(q), 250);

  // Telefone, @username e ig: vão para `contact`; o resto é nome.
  function destino(raw: string): "contact" | "name" {
    const tipo = classificarContato(raw);
    if (tipo === "telefone" || tipo === "instagram") return "contact";
    if (tipo === "username" && raw.trim().startsWith("@")) return "contact";
    return "name";
  }

  function onBuscaInput(e: Event): void {
    const valor = (e.target as HTMLInputElement).value;
    // Editar desfaz um vínculo anterior — o snapshot passou a divergir.
    // Divergência da leitura literal do Analyst ("guarda o digitado mantendo o
    // vínculo") aprovada pela dona no eval de 2026-07-19: editar = desvincular.
    pessoaId = "";
    if (destino(valor) === "contact") escrever("", valor);
    else escrever(valor, "");
    active = true;
    if (deveBuscar(valor)) {
      debounced(valor);
    } else {
      debounced.cancel();
      seq++;
      suggestions = [];
      searching = false;
    }
  }

  function selecionar(p: Pessoa): void {
    debounced.cancel();
    seq++;
    escrever(p.name, p.contact);
    pessoaId = p.id;
    suggestions = [];
    searching = false;
    active = false;
  }

  // --- Criação -----------------------------------------------------------

  function abrirCriacao(): void {
    debounced.cancel();
    seq++;
    suggestions = [];
    searching = false;
    active = false;
    // name/contact já foram pré-preenchidos pela classificação da digitação.
    modo = "criacao";
  }

  function voltarABusca(): void {
    modo = "busca";
  }

  function onNomeCriacaoInput(e: Event): void {
    escrever((e.target as HTMLInputElement).value, contact);
    pessoaId = "";
  }

  function onContatoCriacaoInput(e: Event): void {
    escrever(name, (e.target as HTMLInputElement).value);
    pessoaId = "";
  }

  // Ao sair do Contato com telefone canonizável, mostra a forma formatada
  // (só tela: o backend normaliza para E.164 de qualquer jeito). SÓ quando
  // classifica como telefone (R4 do contato-whatsapp-pessoa): username/
  // Instagram/texto livre nunca são reescritos.
  function onContatoCriacaoBlur(): void {
    if (classificarContato(contact) !== "telefone") return;
    const formatado = formatarContato(contact);
    if (formatado !== contact) escrever(name, formatado);
  }

  async function criarNova(): Promise<void> {
    const nome = name.trim();
    if (nome === "") {
      snackbarStore.show({
        text: "Informe um nome para criar a pessoa.",
        severity: "error",
      });
      return;
    }
    creating = true;
    try {
      const payload: { name: string; contact?: string } = { name: nome };
      if (contact.trim() !== "") payload.contact = contact.trim();
      const nova = await api.createPessoa(payload);
      // As props recebem o que o backend devolveu (contact já normalizado);
      // a caixa volta à busca mostrando o nome, "Vinculado ao catálogo".
      escrever(nova.name, nova.contact);
      pessoaId = nova.id;
      modo = "busca";
      snackbarStore.show({
        text: `Pessoa "${nova.name}" criada e vinculada.`,
        severity: "info",
      });
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
    } finally {
      creating = false;
    }
  }

  // Rótulo do contato da sugestão: formatado; "sem contato" quando vazio.
  function telLabel(p: Pessoa): string {
    return p.contact !== "" ? formatarContato(p.contact) : "sem contato";
  }
</script>

<div class="pessoa-picker">
  {#if modo === "busca"}
    <TextField
      {label}
      type="text"
      value={texto}
      oninput={onBuscaInput}
      {required}
    />

    {#if pessoaId !== ""}
      <p class="vinculo" role="status">
        <span class="material-symbols-outlined" aria-hidden="true"
          >check_circle</span
        >
        Vinculado ao catálogo
      </p>
    {:else if requireVinculo && temTexto}
      <p class="vinculo-aviso" role="status">
        <span class="material-symbols-outlined" aria-hidden="true">warning</span
        >
        Selecione ou crie uma pessoa do catálogo para continuar
      </p>
    {/if}

    {#if active}
      <div class="sugestoes" role="listbox" aria-label="Sugestões de pessoas">
        {#if searching}
          <p class="sugestao-status">Buscando…</p>
        {:else if suggestions.length > 0}
          {#each suggestions as p (p.id)}
            <button
              type="button"
              class="sugestao"
              role="option"
              aria-selected="false"
              onclick={() => selecionar(p)}
            >
              <span class="material-symbols-outlined" aria-hidden="true"
                >person_search</span
              >
              <span class="sugestao-texto">
                <span class="sugestao-nome">{p.name}</span>
                <span class="sugestao-tel">{telLabel(p)}</span>
              </span>
            </button>
          {/each}
        {:else if !deveBuscar(texto)}
          <p class="sugestao-status">
            Digite ao menos 2 letras do nome ou 4 dígitos do telefone.
          </p>
        {:else}
          <p class="sugestao-status">Nenhuma pessoa encontrada.</p>
        {/if}
      </div>
    {/if}

    {#if allowCreate && pessoaId === "" && temTexto}
      <Button variant="tonal" type="button" onclick={abrirCriacao}>
        <span class="material-symbols-outlined" aria-hidden="true"
          >person_add</span
        >
        Criar pessoa
      </Button>
    {/if}
  {:else}
    <TextField
      label={nameLabel}
      type="text"
      value={name}
      oninput={onNomeCriacaoInput}
      {required}
    />
    <TextField
      label={contactLabel}
      type="text"
      value={contact}
      oninput={onContatoCriacaoInput}
      onblur={onContatoCriacaoBlur}
    />
    <div class="acoes">
      <Button
        variant="filled"
        type="button"
        disabled={creating}
        onclick={criarNova}
      >
        Criar
      </Button>
      <Button
        variant="text"
        type="button"
        disabled={creating}
        onclick={voltarABusca}
      >
        Voltar à busca
      </Button>
    </div>
  {/if}
</div>

<style>
  .pessoa-picker {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .acoes {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .vinculo {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    margin: 0;
    font-size: 0.85rem;
    color: rgb(var(--m3-scheme-primary));
  }
  .vinculo .material-symbols-outlined {
    font-size: 1.1rem;
  }
  .vinculo-aviso {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    margin: 0;
    font-size: 0.85rem;
    color: rgb(var(--m3-scheme-error));
  }
  .vinculo-aviso .material-symbols-outlined {
    font-size: 1.1rem;
  }
  .sugestoes {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    padding: 0.25rem;
    border: 1px solid rgb(var(--m3-scheme-outline-variant));
    border-radius: 0.75rem;
  }
  .sugestao-status {
    margin: 0;
    padding: 0.5rem;
    font-size: 0.85rem;
    color: rgb(var(--m3-scheme-on-surface-variant));
  }
  .sugestao {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: 44px; /* alvo tocável mobile-first */
    padding: 0.5rem;
    border: none;
    border-radius: 0.5rem;
    background: transparent;
    text-align: left;
    cursor: pointer;
    color: rgb(var(--m3-scheme-on-surface));
  }
  .sugestao:hover,
  .sugestao:focus-visible {
    background: rgb(var(--m3-scheme-surface-container-high));
  }
  .sugestao-texto {
    display: flex;
    flex-direction: column;
  }
  .sugestao-nome {
    font-weight: 500;
  }
  .sugestao-tel {
    font-size: 0.8rem;
    color: rgb(var(--m3-scheme-on-surface-variant));
  }
</style>
