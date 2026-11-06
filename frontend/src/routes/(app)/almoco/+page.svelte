<script lang="ts">
  import { goto } from "$app/navigation";
  import { Card } from "m3-svelte";
  import PageHeader from "$lib/components/PageHeader.svelte";

  type HubCard = {
    href?: string;
    label: string;
    icon: string;
    description: string;
    disabled?: boolean;
    newTab?: boolean;
  };

  const cards: HubCard[] = [
    {
      href: "/almoco/eventos",
      label: "Eventos",
      icon: "event",
      description: "Crie e configure os eventos de almoço",
    },
    {
      href: "/almoco/reservas",
      label: "Reservas",
      icon: "forum",
      description: "Consulte as reservas de todos os eventos",
    },
    {
      href: "/almoco/caixa",
      label: "Caixa",
      icon: "point_of_sale",
      description: "Registre pagamentos e faça check-ins",
    },
    {
      href: "/almoco/cozinha",
      label: "Cozinha",
      icon: "skillet",
      description: "Acompanhe os pedidos em tempo real",
    },
    {
      href: "/almoco/folha-takeout",
      label: "Folha de takeout",
      icon: "print",
      description: "Imprima a lista de reservas para retirada",
      newTab: true,
    },
    {
      href: "/almoco/relatorio-financeiro",
      label: "Relatório financeiro",
      icon: "receipt_long",
      description: "Confira os pagamentos de um evento",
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
    <span class="desc">{card.description}</span>
    {#if card.disabled}
      <span class="soon">em breve</span>
    {/if}
  </div>
{/snippet}

<section class="page">
  <PageHeader title="Almoço Fraterno" backHref="/" backLabel="Início" />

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
  .card-grid {
    display: grid;
    grid-template-columns: 1fr;
    gap: 1rem;
  }
  @media (min-width: 480px) {
    .card-grid {
      grid-template-columns: repeat(2, 1fr);
    }
  }
  @media (min-width: 640px) {
    .card-grid {
      grid-template-columns: repeat(3, 1fr);
    }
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
    gap: 0.375rem;
    padding: 1.5rem 0.75rem;
    text-align: center;
    min-height: 140px;
  }
  .card-inner.disabled {
    opacity: 0.5;
  }
  .material-symbols-outlined {
    font-size: 36px;
    line-height: 1;
    color: var(--m3c-primary);
  }
  .label {
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
  }
  .desc {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .soon {
    font: var(--m3-label-small);
    color: var(--m3c-on-surface-variant);
  }
</style>
