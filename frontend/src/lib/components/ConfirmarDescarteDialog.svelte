<script lang="ts">
  import { Button, Dialog } from "m3-svelte";

  // Confirmação de saída de formulário com rascunho (BR-ALM-RSV-030).
  // `oncontinuar` DEVE ser idempotente: "Continuar editando" o chama no clique
  // e de novo no `close` que o Dialog dispara quando o pai põe open = false.
  type Props = {
    open: boolean;
    onconfirmar: () => void;
    oncontinuar: () => void;
  };
  let { open = $bindable(), onconfirmar, oncontinuar }: Props = $props();

  // "Descartar" marca antes de chamar onconfirmar, para o `close` seguinte
  // não chamar oncontinuar também.
  let confirmou = false;

  // Sincroniza pelo evento nativo `close` (não por `toggle`, que Safari/iOS
  // mais antigos não disparam): Esc ou clique fora = continuar editando.
  function aoFechar(): void {
    if (confirmou) {
      confirmou = false;
      return;
    }
    oncontinuar();
  }

  function descartar(): void {
    confirmou = true;
    onconfirmar();
  }
</script>

<Dialog headline="Descartar alterações?" bind:open onclose={aoFechar}>
  As alterações desta reserva não foram salvas e serão perdidas. Correções
  feitas no cadastro da pessoa já foram gravadas e continuam valendo.
  {#snippet buttons()}
    <Button variant="text" type="button" onclick={oncontinuar}>
      Continuar editando
    </Button>
    <Button variant="filled" type="button" onclick={descartar}>
      Descartar
    </Button>
  {/snippet}
</Dialog>
