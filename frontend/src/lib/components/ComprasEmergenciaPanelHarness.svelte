<script lang="ts">
  // Harness só de teste: liga bind:sujo / bind:salvando (o render não faz bind:).
  import ComprasEmergenciaPanel from "./ComprasEmergenciaPanel.svelte";
  import type { Compra } from "$lib/types";

  let { compras }: { compras: Compra[] } = $props();
  let sujo = $state(false);
  let salvando = $state(false);
</script>

<ComprasEmergenciaPanel eventoId="e1" {compras} bind:sujo bind:salvando />
<output data-testid="sujo">{sujo}</output>
<output data-testid="salvando">{salvando}</output>
