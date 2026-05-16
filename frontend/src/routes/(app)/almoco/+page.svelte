<script lang="ts">
  import { goto } from "$app/navigation";
  import { Button, Card } from "m3-svelte";

  type HubCard = {
    href?: string;
    label: string;
    icon: string;
    disabled?: boolean;
    // newTab: abre em nova aba (âncora target=_blank), não navega com goto.
    // Usado pela folha de takeout, que é página standalone print-focused.
    newTab?: boolean;
  };

  // Eventos é a primeira mordida do módulo; as demais jornadas chegam depois.
  const cards: HubCard[] = [
    { href: "/almoco/eventos", label: "Eventos", icon: "event" },
    { href: "/almoco/reservas", label: "Reservas", icon: "forum" },
    { href: "/almoco/caixa", label: "Caixa", icon: "point_of_sale" },
    { href: "/almoco/cozinha", label: "Cozinha", icon: "skillet" },
    {
      href: "/almoco/folha-takeout",
      label: "Folha de takeout",
      icon: "print",
      newTab: true,
    },
  ];
</script>

{#snippet cardInner(card: HubCard)}
  <div class="card-inner" class:disabled={card.disabled}>
    <span class="material-symbols-outlined" aria-hidden="true">
      {card.icon}
    </span>
    <span class="label">{card.label}</span>
    {#if card.disabled}
      <span class="soon">em breve</span>
    {/if}
  </div>
{/snippet}

<section class="page">
  <h1 class="headline">Almoço Fraterno</h1>

  <Button variant="text" onclick={() => goto("/")}>← Voltar ao hub</Button>

  <div class="card-grid">
    {#each cards as card (card.label)}
      {#if card.newTab && card.href}
        <a class="card-link" href={card.href} target="_blank" rel="noopener">
          <Card variant="filled">
            {@render cardInner(card)}
          </Card>
        </a>
      {:else}
        <Card
          variant={card.disabled ? "outlined" : "filled"}
          onclick={card.href ? () => goto(card.href!) : undefined}
        >
          {@render cardInner(card)}
        </Card>
      {/if}
    {/each}
  </div>
</section>

<style>
  .page {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }
  .headline {
    margin: 0;
    font: var(--m3-headline-small);
    color: var(--m3c-on-surface);
  }
  .card-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
    gap: 1rem;
  }
  .card-link {
    display: block;
    text-decoration: none;
    color: inherit;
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
  .card-inner.disabled {
    opacity: 0.5;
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
  .soon {
    font: var(--m3-label-small);
    color: var(--m3c-on-surface-variant);
  }
</style>
