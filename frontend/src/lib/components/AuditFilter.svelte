<script lang="ts">
  type Props = {
    onFilter: (params: { nome?: string; acao?: string }) => void;
  };

  let { onFilter }: Props = $props();

  let nome = $state("");
  let acao = $state("");

  function submit(e: SubmitEvent): void {
    e.preventDefault();
    onFilter({
      nome: nome.trim() || undefined,
      acao: acao.trim() || undefined,
    });
  }

  function clear(): void {
    nome = "";
    acao = "";
    onFilter({});
  }
</script>

<form class="audit-filter" onsubmit={submit}>
  <div class="field-group">
    <label class="field-label" for="audit-nome">Nome</label>
    <input
      id="audit-nome"
      type="text"
      class="field-input"
      placeholder="Nome"
      bind:value={nome}
    />
  </div>
  <div class="field-group">
    <label class="field-label" for="audit-acao">Ação</label>
    <input
      id="audit-acao"
      type="text"
      class="field-input"
      placeholder="ex: papéis alterados"
      bind:value={acao}
    />
  </div>
  <div class="filter-actions">
    <button type="submit" class="btn-primary">Filtrar</button>
    <button type="button" class="btn-text" onclick={clear}>Limpar</button>
  </div>
</form>

<style>
  .audit-filter {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 0.75rem;
  }
  .field-group {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    flex: 1;
    min-width: 160px;
  }
  .field-label {
    font: var(--m3-label-medium);
    color: var(--m3c-on-surface-variant);
  }
  .field-input {
    min-height: 44px;
    padding: 0.5rem 0.75rem;
    border: 1px solid var(--m3c-outline);
    border-radius: 8px;
    background: var(--m3c-surface-container-low);
    color: var(--m3c-on-surface);
    font: var(--m3-body-medium);
  }
  .field-input:focus {
    outline: 2px solid var(--m3c-primary);
    outline-offset: 2px;
  }
  .filter-actions {
    display: flex;
    gap: 0.5rem;
    flex-shrink: 0;
  }
  .btn-primary {
    min-height: 44px;
    padding: 0 1.25rem;
    border: 0;
    border-radius: var(--m3-shape-full);
    background: var(--m3c-primary);
    color: var(--m3c-on-primary);
    font: var(--m3-label-large);
    cursor: pointer;
  }
  .btn-text {
    min-height: 44px;
    padding: 0 1rem;
    border: 0;
    border-radius: var(--m3-shape-full);
    background: transparent;
    color: var(--m3c-primary);
    font: var(--m3-label-large);
    cursor: pointer;
  }
  .btn-text:hover {
    background: color-mix(in srgb, var(--m3c-primary) 8%, transparent);
  }
</style>
