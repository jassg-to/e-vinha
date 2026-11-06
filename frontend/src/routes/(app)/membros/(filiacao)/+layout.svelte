<!--
  Guarda das telas de FILIAÇÃO (/membros e /membros/[id]) — antes vivia em
  membros/+layout.svelte e valia para toda subrota de /membros.
  Desceu para o grupo (filiacao) na catalogo-pessoas-crud para que
  /membros/pessoas, que é catálogo de PLATAFORMA apenas hospedado sob esta URL,
  possa ter guarda própria e mais ampla (podeAcessarCatalogo) em vez de herdar
  roles.membros. Grupo não aparece na URL: /membros e /membros/[id] continuam
  resolvendo idênticos. Ver AD-043 e frontend-svelte.md §1.
-->
<script lang="ts">
  import { goto } from "$app/navigation";
  import { browser } from "$app/environment";
  import { sessaoStore } from "$lib/stores/sessao";

  let { children } = $props();

  $effect(() => {
    if (!browser) return;
    const sessao = $sessaoStore;
    if (sessao.estado === "pronto" && !sessao.roles.membros) {
      goto("/");
    }
  });
</script>

{@render children?.()}
