<script lang="ts">
  // Harness só de teste: o render do Testing Library não faz bind:, então este
  // componente liga o value do AnotacaoField e expõe o valor no DOM. Também
  // renderiza dois campos juntos, sem id, como na Divisão.
  import AnotacaoField from "./AnotacaoField.svelte";

  let { inicial = "" }: { inicial?: string } = $props();
  // Semente única: o harness só precisa do valor inicial, depois o bind assume.
  // svelte-ignore state_referenced_locally
  let esquerda = $state(inicial);
  let direita = $state("");
</script>

<AnotacaoField bind:value={esquerda} label="Anotação (original)" />
<AnotacaoField bind:value={direita} label="Anotação (nova)" />
<output data-testid="esquerda">{esquerda}</output>
<output data-testid="direita">{direita}</output>
