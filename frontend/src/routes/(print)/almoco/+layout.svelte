<script lang="ts">
  // Guard de papel do Almoço no grupo (print) — espelha
  // (app)/almoco/+layout.svelte: sem roles.almoco → "/". Defesa em profundidade
  // (a regra de leitura de reservas já exige roles.almoco — AD-030).
  import { goto } from "$app/navigation";
  import { browser } from "$app/environment";
  import { sessaoStore } from "$lib/stores/sessao";

  let { children } = $props();

  $effect(() => {
    if (!browser) return;
    const sessao = $sessaoStore;
    if (sessao.estado === "pronto" && !sessao.roles.almoco) {
      goto("/");
    }
  });
</script>

{@render children?.()}
