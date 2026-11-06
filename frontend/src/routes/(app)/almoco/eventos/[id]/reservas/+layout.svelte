<script lang="ts">
  // Navegar de /eventos/A/reservas para /eventos/B/reservas é a MESMA rota com
  // outro parâmetro: o SvelteKit reaproveita o componente (onMount não roda de
  // novo e `const eventoId = $page.params.id` fica em A). A chave remonta a
  // página inteira (e as subrotas novo/[reservaId]/dividir, que têm o mesmo
  // `const`) quando o id muda; uma resposta atrasada de A cai num componente
  // desmontado e nunca é aplicada à lista de B. Entre subrotas do mesmo id a
  // chave não muda.
  import { page } from "$app/stores";

  let { children } = $props();
</script>

{#key $page.params.id}
  {@render children?.()}
{/key}
