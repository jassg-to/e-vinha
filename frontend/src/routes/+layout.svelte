<script lang="ts">
  import "m3-svelte/misc/styles.css";
  import "m3-svelte/misc/recommended-styles.css";
  import "$lib/styles/tokens.css";
  import "$lib/styles/scheme.css";
  import "$lib/styles/global.css";
  import "@fontsource/roboto/400.css";
  import "@fontsource/roboto/500.css";
  import "@fontsource/roboto/700.css";
  import "@fontsource/material-symbols-outlined/400.css";
  import "$lib/firebase";
  import SnackbarHost from "$lib/components/SnackbarHost.svelte";
  import MarcadorAmbiente from "$lib/components/MarcadorAmbiente.svelte";
  import { ambienteAtual, tituloAba } from "$lib/ambiente";

  let { children } = $props();
</script>

<!-- Marcador de ambiente: montado só aqui, fora de qualquer {#if} de guard (AD-074). -->
<MarcadorAmbiente />
<SnackbarHost />
<svelte:head>
  {#if ambienteAtual().id !== "prod"}
    <title>{tituloAba("e-vinha")}</title>
  {/if}
</svelte:head>

{@render children?.()}
