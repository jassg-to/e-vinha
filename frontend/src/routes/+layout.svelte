<script lang="ts">
  import "m3-svelte/misc/styles.css";
  import "m3-svelte/misc/recommended-styles.css";
  import "$lib/styles/tokens.css";
  import "$lib/styles/scheme.css";
  import "$lib/styles/global.css";
  import "@fontsource/roboto/400.css";
  import "@fontsource/roboto/500.css";
  import "@fontsource/roboto/700.css";
  import "$lib/firebase";
  import SnackbarHost from "$lib/components/SnackbarHost.svelte";

  let { children } = $props();
</script>

<SnackbarHost />
{@render children?.()}
