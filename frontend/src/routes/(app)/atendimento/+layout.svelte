<script lang="ts">
  import { goto } from "$app/navigation";
  import { browser } from "$app/environment";
  import { userDocStore } from "$lib/stores/userDoc";

  let { children } = $props();

  $effect(() => {
    if (!browser) return;
    const userDoc = $userDocStore;
    if (userDoc !== null && !userDoc.roles?.atendimento) {
      goto("/");
    }
  });
</script>

{@render children?.()}
