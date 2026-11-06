<!--
  Guarda do CATÁLOGO DE PESSOAS. Primeira subrota do repo cuja guarda ALARGA a
  do layout que a hospeda, em vez de restringi-la (AD-043).

  Por quê: a Pessoa é entidade de PLATAFORMA, não de Membros — /membros/pessoas
  mora aqui por organização de menu, e herdar roles.membros tornaria o acesso à
  identidade refém de onde a tela foi pendurada. Concretamente: uma admin de
  gestao sem roles.membros perderia a mesclagem que tinha em /admin/pessoas.
  Por isso a guarda de filiação desceu para o grupo (filiacao) e esta subrota
  ficou irmã dela, com gate próprio.

  podeAcessarCatalogo espelha requireCatalogo do backend (BR-ACL-018) — este
  guard é usabilidade; o gate real roda no servidor.
-->
<script lang="ts">
  import { goto } from "$app/navigation";
  import { browser } from "$app/environment";
  import { sessaoStore } from "$lib/stores/sessao";
  import { podeAcessarCatalogo } from "$lib/pessoasAcesso";

  let { children } = $props();

  $effect(() => {
    if (!browser) return;
    const sessao = $sessaoStore;
    // O teste de estado === "pronto" não é decorativo: em "sem-pessoa" o
    // (app)/+layout já está mandando para /espera, e uma guarda que ignore o
    // estado dispara um goto("/") concorrente. if (browser) é obrigatório em
    // goto() dentro de efeito reativo — sem ele o vite build quebra (AD-005/AD-006).
    if (sessao.estado === "pronto" && !podeAcessarCatalogo(sessao.roles)) {
      goto("/");
    }
  });
</script>

{@render children?.()}
