<script lang="ts">
  import { goto } from "$app/navigation";
  import { Card } from "m3-svelte";
  import { sessaoStore } from "$lib/stores/sessao";
  import { podeAcessarCatalogo } from "$lib/pessoasAcesso";
  import PageHeader from "$lib/components/PageHeader.svelte";

  type HubCard = {
    href: string;
    label: string;
    icon: string;
    description: string;
  };

  let cards: HubCard[] = $derived.by(() => {
    const roles = $sessaoStore.roles;
    const out: HubCard[] = [];
    if (roles.almoco)
      out.push({
        href: "/almoco",
        label: "Almoço Fraterno",
        icon: "restaurant",
        description: "Reservas, pagamentos e gestão do almoço",
      });
    if (roles.atendimento)
      out.push({
        href: "/atendimento",
        label: "Atendimento Fraterno",
        icon: "partner_heart",
        description: "Cadastro e acompanhamento de atendimentos",
      });
    if (roles.gestao)
      out.push({
        href: "/admin",
        label: "Painel Admin",
        icon: "admin_panel_settings",
        description: "Gerenciar usuários e permissões",
      });
    if (roles.membros)
      out.push({
        href: "/membros",
        label: "Membros",
        icon: "card_membership",
        description: "Cadastro e renovação de membros anuais",
      });
    // Por último, depois de "Membros" — a ordem desta tela não é a do drawer
    // (aqui gestão vem antes de membros), e cada uma mantém a sua.
    // Mesmo helper e mesmo ícone da entrada do drawer: liberar a rota sem
    // entrada de navegação não é acesso (D7).
    if (podeAcessarCatalogo(roles))
      out.push({
        href: "/membros/pessoas",
        label: "Pessoas",
        icon: "person_search",
        description: "Buscar, corrigir e mesclar pessoas do catálogo",
      });
    return out;
  });
</script>

{#if $sessaoStore.estado === "pronto"}
  <section class="page">
    <PageHeader title="Olá, {$sessaoStore.nome}" />

    <div class="card-grid">
      {#each cards as card (card.href)}
        <Card variant="filled" onclick={() => goto(card.href)}>
          <div class="card-inner">
            <span class="material-symbols-outlined" aria-hidden="true">
              {card.icon}
            </span>
            <span class="label">{card.label}</span>
            <span class="desc">{card.description}</span>
          </div>
        </Card>
      {/each}
    </div>
  </section>
{/if}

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
</style>
