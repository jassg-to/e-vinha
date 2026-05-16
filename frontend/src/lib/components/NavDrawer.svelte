<script lang="ts">
  import { goto } from "$app/navigation";
  import type { NavSection, NavItem } from "$lib/nav";

  type Props = {
    open: boolean;
    sections: NavSection[];
  };

  let { open = $bindable(false), sections }: Props = $props();

  async function navigate(item: NavItem): Promise<void> {
    open = false;
    await goto(item.href);
  }

  function close(): void {
    open = false;
  }
</script>

{#if open}
  <div
    class="scrim"
    role="button"
    tabindex="-1"
    aria-label="Fechar menu"
    onclick={close}
    onkeydown={(e) => {
      if (e.key === "Escape") close();
    }}
  ></div>
  <aside class="drawer" aria-label="Menu de navegação">
    <nav>
      {#each sections as section, sectionIdx (sectionIdx)}
        {#if section.header}
          <h2 class="section-header">{section.header}</h2>
        {/if}
        <ul>
          {#each section.items as item (item.href)}
            <li>
              <button
                type="button"
                class="nav-item"
                onclick={() => navigate(item)}
              >
                <span class="material-symbols-outlined" aria-hidden="true">
                  {item.icon}
                </span>
                <span class="label">{item.label}</span>
              </button>
              {#if item.children && item.children.length}
                <ul class="children">
                  {#each item.children as child (child.href)}
                    <li>
                      <button
                        type="button"
                        class="nav-item child"
                        onclick={() => navigate(child)}
                      >
                        <span
                          class="material-symbols-outlined"
                          aria-hidden="true"
                        >
                          {child.icon}
                        </span>
                        <span class="label">{child.label}</span>
                      </button>
                    </li>
                  {/each}
                </ul>
              {/if}
            </li>
          {/each}
        </ul>
      {/each}
    </nav>
  </aside>
{/if}

<style>
  .scrim {
    position: fixed;
    inset: 0;
    background: var(--m3c-scrim);
    opacity: 0.32;
    z-index: 900;
    border: 0;
    padding: 0;
  }
  .drawer {
    position: fixed;
    top: 0;
    left: 0;
    bottom: 0;
    width: min(320px, 80vw);
    background: var(--m3c-surface-container-low);
    color: var(--m3c-on-surface);
    z-index: 901;
    padding: 0.75rem;
    box-shadow: var(--m3-elevation-1);
    overflow-y: auto;
  }
  nav ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .section-header {
    margin: 0.75rem 1rem 0.25rem;
    font: var(--m3-title-small);
    color: var(--m3c-on-surface-variant);
  }
  .nav-item {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    width: 100%;
    padding: 0.75rem 1rem;
    border: 0;
    border-radius: var(--m3-shape-full);
    background: transparent;
    color: var(--m3c-on-surface-variant);
    font: var(--m3-label-large);
    text-align: left;
    cursor: pointer;
  }
  .nav-item:hover,
  .nav-item:focus-visible {
    background: var(--m3c-surface-container-high);
    color: var(--m3c-on-surface);
  }
  .nav-item.child {
    padding-left: 2.5rem;
  }
  .material-symbols-outlined {
    font-size: 24px;
    line-height: 1;
  }
  .label {
    flex: 1;
  }
  .children {
    margin-left: 1rem;
  }
</style>
