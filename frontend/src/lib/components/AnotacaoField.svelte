<script lang="ts">
  // AnotacaoField — campo único de anotação da reserva (D7), usado em Nova
  // reserva, Edição, Divisão (um por lado), expansão de edição do Caixa e walk-in.
  // Texto livre, até 500 caracteres. O limite do servidor conta runas depois do
  // trim; o maxlength nativo conta unidades UTF-16 antes do trim, então a tela
  // é igual ou mais restrita que o servidor e nunca deixa passar o que ele recusa.

  type Props = {
    value: string;
    label?: string;
    id?: string;
  };

  let { value = $bindable(""), label = "Anotação", id }: Props = $props();

  // $props.id() só vale como inicializador de declaração no topo do componente;
  // como default da desestruturação de $props() não compila (props_id_invalid_placement).
  const uid = $props.id();
  const campoId = $derived(id ?? uid);

  const MAX = 500;
  // Região aria-live sempre presente no DOM (atributo acrescentado depois é
  // ignorado por vários leitores de tela); só o texto muda, e só acima de 450,
  // para não anunciar cada tecla.
  const anuncio = $derived(
    value.length > 450 ? `${value.length} de ${MAX} caracteres` : "",
  );
</script>

<div class="anotacao-field">
  <label for={campoId}>{label}</label>
  <textarea
    id={campoId}
    bind:value
    maxlength={MAX}
    rows={2}
    placeholder="Ex.: chega às 13h"
  ></textarea>
  <span class="contador" aria-hidden="true">{value.length}/{MAX}</span>
  <span class="sr-only" aria-live="polite">{anuncio}</span>
</div>

<style>
  .anotacao-field {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }
  label {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  textarea {
    min-height: 44px;
    width: 100%;
    box-sizing: border-box;
    resize: vertical;
    padding: 0.5rem 0.625rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 0.5rem;
    background: var(--m3c-surface);
    color: var(--m3c-on-surface);
    font: var(--m3-body-medium);
  }
  textarea:focus-visible {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 1px;
  }
  .contador {
    align-self: flex-end;
    font: var(--m3-label-small);
    color: var(--m3c-on-surface-variant);
    font-variant-numeric: tabular-nums;
  }
  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    margin: -1px;
    padding: 0;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
    border: 0;
  }
</style>
