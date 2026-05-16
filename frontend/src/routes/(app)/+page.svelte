<script lang="ts">
  import { goto } from "$app/navigation";
  import { Card } from "m3-svelte";
  import { userDocStore } from "$lib/stores/userDoc";

  type HubCard = { href: string; label: string; icon: string };

  let cards: HubCard[] = $derived.by(() => {
    const u = $userDocStore;
    if (!u) return [];
    const out: HubCard[] = [];
    if (u.roles?.almoco)
      out.push({
        href: "/almoco",
        label: "Almoço Fraterno",
        icon: "restaurant",
      });
    if (u.roles?.atendimento)
      out.push({
        href: "/atendimento",
        label: "Atendimento Fraterno",
        icon: "partner_heart",
      });
    if (u.roles?.gestao)
      out.push({
        href: "/admin",
        label: "Painel Admin",
        icon: "admin_panel_settings",
      });
    return out;
  });
</script>

{#if $userDocStore}
  <h1 class="greeting">Olá, {$userDocStore.displayName}</h1>

  <div class="card-grid">
    {#each cards as card (card.href)}
      <Card variant="filled" onclick={() => goto(card.href)}>
        <div class="card-inner">
          <span class="material-symbols-outlined" aria-hidden="true">
            {card.icon}
          </span>
          <span class="label">{card.label}</span>
        </div>
      </Card>
    {/each}
  </div>
{/if}

<style>
  .greeting {
    margin: 0 0 1.5rem;
    font: var(--m3-headline-small);
    color: var(--m3c-on-surface);
  }
  .card-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
    gap: 1rem;
  }
  .card-inner {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
    padding: 2rem 1rem;
    text-align: center;
  }
  .material-symbols-outlined {
    font-size: 40px;
    line-height: 1;
    color: var(--m3c-primary);
  }
  .label {
    font: var(--m3-title-medium);
    color: var(--m3c-on-surface);
  }
</style>
