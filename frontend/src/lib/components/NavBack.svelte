<script lang="ts">
  type Props = {
    href: string;
    label: string;
  };

  let { href, label }: Props = $props();
</script>

<a class="nav-back" {href} aria-label={label}>
  <span class="material-symbols-outlined" aria-hidden="true">arrow_back</span>
  <span class="nav-back-label">{label}</span>
</a>

<style>
  .nav-back {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    min-height: 44px;
    min-width: 44px;
    padding: 0.5rem 0.75rem 0.5rem 0.25rem;
    border-radius: var(--m3-shape-full);
    color: var(--m3c-primary);
    text-decoration: none;
    font: var(--m3-label-large);
    transition: background-color 120ms ease;
  }
  .nav-back:hover,
  .nav-back:focus-visible {
    background: color-mix(in srgb, var(--m3c-primary) 8%, transparent);
  }
  .material-symbols-outlined {
    font-size: 20px;
    line-height: 1;
    flex-shrink: 0;
  }
</style>
