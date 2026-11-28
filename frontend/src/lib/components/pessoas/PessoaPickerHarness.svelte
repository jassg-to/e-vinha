<script lang="ts">
  // Harness só de teste: o render do Testing Library não faz bind:, então este
  // componente liga name/contact/pessoaId do PessoaPicker, expõe os valores no
  // DOM e dá ao teste dois botões que escrevem as props POR FORA — o que um
  // formulário-pai faz ao resetar depois de salvar ou ao pré-preencher por
  // query-param (R2 do telefone-padrao-busca-final).
  import PessoaPicker from "./PessoaPicker.svelte";

  let {
    inicialName = "",
    inicialContact = "",
    inicialPessoaId = "",
    allowCreate = true,
    requireVinculo = false,
    required = false,
    label,
  }: {
    inicialName?: string;
    inicialContact?: string;
    inicialPessoaId?: string;
    allowCreate?: boolean;
    requireVinculo?: boolean;
    required?: boolean;
    label?: string;
  } = $props();

  // Semente única: o harness só precisa do valor inicial, depois o bind assume.
  /* svelte-ignore state_referenced_locally */
  let name = $state(inicialName);
  /* svelte-ignore state_referenced_locally */
  let contact = $state(inicialContact);
  /* svelte-ignore state_referenced_locally */
  let pessoaId = $state(inicialPessoaId);

  function resetarPorFora(): void {
    name = "";
    contact = "";
    pessoaId = "";
  }
  function preencherPorFora(): void {
    name = "Preenchida Por Fora";
    contact = "";
    pessoaId = "";
  }
</script>

<PessoaPicker
  bind:name
  bind:contact
  bind:pessoaId
  {allowCreate}
  {requireVinculo}
  {required}
  {label}
/>
<button type="button" data-testid="resetar" onclick={resetarPorFora}
  >resetar por fora</button
>
<button type="button" data-testid="preencher" onclick={preencherPorFora}
  >preencher por fora</button
>
<output data-testid="name">{name}</output>
<output data-testid="contact">{contact}</output>
<output data-testid="pessoaId">{pessoaId}</output>
