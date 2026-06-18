<script lang="ts">
  import type { Snippet } from "svelte";

  type Props = {
    children: Snippet;
    minSize?: 44 | 48;
  };

  let { children, minSize = 44 }: Props = $props();
</script>

<span
  class="touch-target"
  style="min-width: {minSize}px; min-height: {minSize}px;"
>
  {@render children()}
</span>

<style>
  .touch-target {
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }
</style>
