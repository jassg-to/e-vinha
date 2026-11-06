<script lang="ts">
  // Harness só de teste: liga bind:sujo / bind:salvando do FundoCaixaPanel e
  // expõe os valores no DOM (o render do Testing Library não faz bind:).
  import FundoCaixaPanel from "./FundoCaixaPanel.svelte";
  import type { Evento } from "$lib/types";

  let { evento }: { evento: Evento } = $props();
  let sujo = $state(false);
  let salvando = $state(false);
</script>

<FundoCaixaPanel
  eventoId="e1"
  {evento}
  somaDinheiroCents={0}
  bind:sujo
  bind:salvando
/>
<output data-testid="sujo">{sujo}</output>
<output data-testid="salvando">{salvando}</output>
