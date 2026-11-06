<script lang="ts">
  import { TextField, Button } from "m3-svelte";
  import { api, type Pessoa } from "$lib/api";
  import { guessE164, classificarContato } from "$lib/contato";
  import { debounce } from "$lib/debounce";
  import { snackbarStore } from "$lib/stores/snackbar";

  // Autocomplete reutilizável do catálogo de pessoas (catalogo-pessoas).
  // Emite o vínculo + snapshot via props bindable: `name`/`contact` (o que o
  // operador digitou/selecionou) e `pessoaId` (id da Pessoa vinculada, "" = sem
  // vínculo). Peça de plataforma — futuras integrações (Almoço, Passes) reusam.
  //
  // Assimetria do Analyst: nome sugere incrementalmente (prefixo, debounced);
  // telefone é canonizado (guessE164) antes de comparar — sem sugestão
  // determinística até a entrada ser canonizável.
  interface Props {
    name: string;
    contact: string;
    pessoaId: string;
    nameLabel?: string;
    contactLabel?: string;
    required?: boolean;
    // allowCreate=false esconde o caminho de criação — usado por telas de
    // SELEÇÃO PURA (ex.: mesclagem de duplicatas), onde o picker serve para
    // escolher um registro já existente, não para cadastrar um novo
    // (catalogo-pessoas-merge, Architect Riscos §6).
    allowCreate?: boolean;
    // requireVinculo: mostra um aviso visual quando o operador digitou algo
    // mas não resolveu um pessoaId (nem selecionou sugestão, nem criou).
    // NÃO muda a semântica de `required` (que continua só o TextField de
    // nome) — outros consumidores (vínculo de login no admin) ficam
    // inalterados por omitirem esta prop. É só feedback visual: o bloqueio
    // real de submit é responsabilidade do form consumidor (guard manual
    // `if (xPessoaId === "")` — ver recepcao/+page.svelte e
    // agendamentos/+page.svelte). Um 4º consumidor futuro que ligue
    // requireVinculo sem replicar o guard manual teria aviso visível mas
    // submit não bloqueado (Architect Risks §5).
    requireVinculo?: boolean;
  }
  let {
    name = $bindable(""),
    contact = $bindable(""),
    pessoaId = $bindable(""),
    nameLabel = "Nome",
    contactLabel = "Telefone ou usuário do WhatsApp",
    required = false,
    allowCreate = true,
    requireVinculo = false,
  }: Props = $props();

  let suggestions = $state<Pessoa[]>([]);
  let searching = $state(false);
  let creating = $state(false);
  // Só mostra a área de sugestões depois de uma busca disparada por digitação —
  // evita piscar a lista ao pré-preencher (prefill de query-param / remarcação).
  let active = $state(false);

  const NAME_MIN = 2; // prefixo curto demais varre resultados amplos; espera 2 chars.

  async function runSearchNome(q: string): Promise<void> {
    if (q.trim().length < NAME_MIN) {
      suggestions = [];
      searching = false;
      return;
    }
    searching = true;
    try {
      suggestions = await api.searchPessoasByNome(q);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      suggestions = [];
    } finally {
      searching = false;
    }
  }

  async function runSearchContato(raw: string): Promise<void> {
    // Canoniza ANTES de buscar só quando classifica como telefone (mesma
    // heurística do fluxo do almoço); o backend classifica de novo e compara
    // por igualdade de phoneKey/usernameKey. Username vai CRU — canonizar
    // aqui mutilaria o handle (R4, Architect Riscos §4). Entrada que não
    // classifica como nenhum dos dois → [] (sem erro), curto-circuito no
    // backend.
    const paraBuscar =
      classificarContato(raw) === "telefone" ? guessE164(raw) : raw.trim();
    searching = true;
    try {
      suggestions = await api.searchPessoasByContato(paraBuscar);
    } catch (e: unknown) {
      snackbarStore.show({ text: (e as Error).message, severity: "error" });
      suggestions = [];
    } finally {
      searching = false;
    }
  }

  const debouncedNome = debounce((q: string) => void runSearchNome(q), 250);
  const debouncedTelefone = debounce(
    (q: string) => void runSearchContato(q),
    250,
  );

  function onNomeInput(e: Event): void {
    name = (e.target as HTMLInputElement).value;
    // Editar o nome desfaz um vínculo anterior — o snapshot passou a divergir.
    // Divergência da leitura literal do Analyst ("guarda o digitado mantendo o
    // vínculo") aprovada pela dona no eval de 2026-07-19: editar = desvincular.
    pessoaId = "";
    active = true;
    debouncedNome(name);
  }

  function onTelefoneInput(e: Event): void {
    contact = (e.target as HTMLInputElement).value;
    pessoaId = "";
    active = true;
    debouncedTelefone(contact);
  }

  function onTelefoneBlur(): void {
    // Convenção do almoço (AGD-020): ao sair do campo, reescreve o telefone no
    // formato canônico E.164 inferido. SÓ quando a classificação der telefone
    // (R4, Architect Riscos §4) — antes desta feature, guessE164 sobre um
    // username sobrevivia por ACIDENTE de implementação (a função devolve a
    // entrada intacta quando não tem 10/11 dígitos), não por garantia. Deixar
    // isso implícito quebraria no dia em que guessE164 ganhasse mais um
    // padrão de tamanho.
    if (classificarContato(contact) !== "telefone") return;
    const canon = guessE164(contact);
    if (canon !== contact) contact = canon;
  }

  function selecionar(p: Pessoa): void {
    debouncedNome.cancel();
    debouncedTelefone.cancel();
    name = p.name;
    contact = p.contact;
    pessoaId = p.id;
    suggestions = [];
    active = false;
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
    debouncedNome.cancel();
    debouncedTelefone.cancel();
    creating = true;
    try {
      const payload: { name: string; contact?: string } = { name: nome };
      if (contact.trim() !== "") payload.contact = contact.trim();
      const nova = await api.createPessoa(payload);
      pessoaId = nova.id;
      suggestions = [];
      active = false;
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

  // Rótulo do contato da sugestão: mostra o cru; "sem contato" quando vazio.
  function telLabel(p: Pessoa): string {
    return p.contact !== "" ? p.contact : "sem contato";
  }
</script>

<div class="pessoa-picker">
  <TextField
    label={nameLabel}
    type="text"
    value={name}
    oninput={onNomeInput}
    {required}
  />
  <TextField
    label={contactLabel}
    type="text"
    value={contact}
    oninput={onTelefoneInput}
    onblur={onTelefoneBlur}
  />

  {#if pessoaId !== ""}
    <p class="vinculo" role="status">
      <span class="material-symbols-outlined" aria-hidden="true"
        >check_circle</span
      >
      Vinculado ao catálogo
    </p>
  {:else if requireVinculo && (name.trim() !== "" || contact.trim() !== "")}
    <p class="vinculo-aviso" role="status">
      <span class="material-symbols-outlined" aria-hidden="true">warning</span>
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
      {:else}
        <p class="sugestao-status">Nenhuma pessoa encontrada.</p>
      {/if}

      {#if allowCreate && name.trim() !== ""}
        <Button
          variant="tonal"
          type="button"
          disabled={creating}
          onclick={criarNova}
        >
          <span class="material-symbols-outlined" aria-hidden="true"
            >person_add</span
          >
          Criar "{name.trim()}"
        </Button>
      {/if}
    </div>
  {/if}
</div>

<style>
  .pessoa-picker {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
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
