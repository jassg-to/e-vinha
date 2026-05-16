<script lang="ts">
  import { themeStore } from "$lib/stores/theme";

  let isDark = $derived($themeStore === "dark");
</script>

<button
  type="button"
  class="theme-toggle"
  aria-label="Alternar tema claro/escuro"
  aria-pressed={isDark}
  onclick={() => themeStore.toggle()}
>
  <span class="material-symbols-outlined" aria-hidden="true">
    {isDark ? "light_mode" : "dark_mode"}
  </span>
</button>

<style>
  .theme-toggle {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 40px;
    height: 40px;
    padding: 0;
    border: 0;
    border-radius: var(--m3-shape-full);
    background: transparent;
    color: var(--m3c-on-surface);
    cursor: pointer;
    transition: background-color 120ms ease;
  }
  .theme-toggle:hover,
  .theme-toggle:focus-visible {
    background: var(--m3c-surface-container-high);
  }
  .material-symbols-outlined {
    font-size: 24px;
    line-height: 1;
  }
</style>
