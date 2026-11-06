<script lang="ts">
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
