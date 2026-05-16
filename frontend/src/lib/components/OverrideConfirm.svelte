<script lang="ts">
  import { onMount } from "svelte";
  import { Button, Card } from "m3-svelte";

  type Props = {
    motivo: string;
    disabled?: boolean;
    onconfirm?: () => void;
    oncancel?: () => void;
  };

  let { motivo, disabled = false, onconfirm, oncancel }: Props = $props();

  // bind:this interno para o auto-scroll no onMount
  let el: HTMLElement | undefined;

  onMount(() => {
    // requestAnimationFrame garante que o elemento está em layout antes de scrollar
    requestAnimationFrame(() => {
      el?.scrollIntoView({ behavior: "smooth", block: "center" });
    });
  });
</script>

<div bind:this={el}>
  <Card variant="outlined">
    <div class="confirm">
      <h2 class="confirm-title">Confirmar forçar?</h2>
      <p class="confirm-motivo">{motivo}</p>
      <p class="confirm-pergunta">Deseja forçar a operação mesmo assim?</p>
      <div class="actions">
        <!-- type="button" explícito para não disparar submit de form pai, se houver -->
        <Button variant="filled" type="button" {disabled} onclick={onconfirm}>
          Forçar mesmo assim
        </Button>
        <Button variant="text" type="button" {disabled} onclick={oncancel}>
          Voltar
        </Button>
      </div>
    </div>
  </Card>
</div>

<style>
  .confirm {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    padding: 1rem;
    max-width: 28rem;
  }
  .confirm-title {
    margin: 0;
    font: var(--m3-title-medium);
    color: var(--m3c-on-surface);
  }
  .confirm-motivo {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-error);
    font-weight: 500;
  }
  .confirm-pergunta {
    margin: 0;
    font: var(--m3-body-medium);
    color: var(--m3c-on-surface);
  }
  .actions {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
    padding-top: 0.25rem;
  }
</style>
