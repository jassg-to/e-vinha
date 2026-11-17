<script lang="ts">
  import { goto } from "$app/navigation";
  import type { NavSection, NavItem } from "$lib/nav";
  import { URL_CODIGO_FONTE } from "$lib/codigoFonte";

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

<!-- Scrim: mobile overlay only -->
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
{/if}

<aside class="sidebar" class:open aria-label="Menu de navegação">
  <div class="sidebar-header">
    <img
      src="/logo-mandala.svg"
      alt=""
      aria-hidden="true"
      width="36"
      height="36"
      class="sidebar-logo"
    />
    <span class="sidebar-brand mobile-label">e-vinha</span>
  </div>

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

  <!-- AGPL §13: acesso ao código-fonte para quem usa o sistema pela rede -->
  <a
    class="nav-item codigo-fonte"
    href={URL_CODIGO_FONTE}
    target="_blank"
    rel="noopener noreferrer"
  >
    <span class="material-symbols-outlined" aria-hidden="true">code</span>
    <span class="label">Código-fonte</span>
  </a>
</aside>

<style>
  /* ── Scrim: mobile overlay only ── */
  .scrim {
    position: fixed;
    inset: 0;
    background: var(--m3c-scrim);
    opacity: 0.32;
    z-index: 900;
    border: 0;
    padding: 0;
  }
  @media (min-width: 1024px) {
    .scrim {
      display: none;
    }
  }

  /* ── Sidebar ── */
  .sidebar {
    position: fixed;
    top: var(--ambiente-faixa-altura, 0px);
    left: 0;
    bottom: 0;
    width: 88px;
    background: var(--m3c-surface-container-low);
    color: var(--m3c-on-surface);
    display: flex;
    flex-direction: column;
    overflow-y: auto;
    z-index: 200;
    border-right: 1px solid var(--m3c-outline-variant);
  }

  /* Mobile: hidden by default, slide in when open (full width drawer) */
  @media (max-width: 1023px) {
    .sidebar {
      width: min(280px, 80vw);
      z-index: 901;
      transform: translateX(-100%);
      transition: transform 220ms cubic-bezier(0.4, 0, 0.2, 1);
      box-shadow: var(--m3-elevation-1);
      border-right: none;
    }
    .sidebar.open {
      transform: translateX(0);
    }
  }

  /* ── Sidebar header ── */
  .sidebar-header {
    display: flex;
    align-items: center;
    justify-content: center;
    height: 64px;
    padding: 0;
    flex-shrink: 0;
    border-bottom: 1px solid var(--m3c-outline-variant);
  }
  .sidebar-logo {
    border-radius: 50%;
    flex-shrink: 0;
  }
  .sidebar-brand {
    display: none;
  }

  /* Mobile: header horizontal (icon + title side by side) */
  @media (max-width: 1023px) {
    .sidebar-header {
      justify-content: flex-start;
      padding: 0 1rem;
      gap: 0.625rem;
    }
    .sidebar-brand {
      display: block;
      font-size: 16px;
      font-weight: 600;
      letter-spacing: 0;
      color: var(--m3c-on-surface);
    }
  }

  /* ── Nav items ── */
  nav {
    padding: 0.5rem 0;
    flex: 1;
  }
  nav ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .section-header {
    display: none; /* hidden in compact mode */
  }
  .nav-item {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 0.25rem;
    width: 100%;
    padding: 0.625rem 0.5rem;
    border: 0;
    border-radius: 8px;
    background: transparent;
    color: var(--m3c-on-surface-variant);
    text-align: center;
    cursor: pointer;
  }
  .nav-item:hover,
  .nav-item:focus-visible {
    background: var(--m3c-surface-container-high);
    color: var(--m3c-on-surface);
  }
  .material-symbols-outlined {
    font-size: 22px;
    line-height: 1;
    flex-shrink: 0;
  }
  .label {
    font-size: 11px;
    font-weight: 500;
    line-height: 1.2;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    max-width: 76px;
  }

  /* Mobile: items horizontal (icon + label side by side) */
  @media (max-width: 1023px) {
    .section-header {
      display: block;
      margin: 0.75rem 1rem 0.25rem;
      font: var(--m3-title-small);
      color: var(--m3c-on-surface-variant);
    }
    .nav-item {
      flex-direction: row;
      justify-content: flex-start;
      padding: 0.75rem 1rem;
      border-radius: var(--m3-shape-full);
      gap: 0.75rem;
      text-align: left;
    }
    .material-symbols-outlined {
      font-size: 24px;
    }
    .label {
      font-size: inherit;
      font-weight: inherit;
      max-width: none;
    }
    .nav-item.child {
      padding-left: 2.5rem;
    }
  }

  .children {
    margin-left: 1rem;
  }

  /* Rodapé do menu: fica no fim da coluna, separado da navegação. */
  .codigo-fonte {
    flex-shrink: 0;
    margin-bottom: 0.5rem;
    border-top: 1px solid var(--m3c-outline-variant);
    border-radius: 0;
    text-decoration: none;
  }
</style>
