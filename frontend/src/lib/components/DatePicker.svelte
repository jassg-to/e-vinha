<script lang="ts">
  // Seletor de data próprio do projeto: calendário com a semana começando no
  // DOMINGO (convenção pt-BR) e seleção que fecha o popup no clique do dia —
  // sem botões OK/Cancelar. m3-svelte expõe só o DatePickerDocked com Actions
  // (OK/Cancelar) e início de semana fixo do CalendarPicker; este componente
  // substitui ambos. value é string ISO YYYY-MM-DD (mesmo contrato do <input type="date">).
  import { formatDateBR } from "$lib/format";

  type Props = {
    label: string;
    value: string; // ISO YYYY-MM-DD (bindable)
    required?: boolean;
    disabled?: boolean;
  };
  let {
    label,
    value = $bindable(""),
    required = false,
    disabled = false,
  }: Props = $props();

  const MESES = [
    "janeiro",
    "fevereiro",
    "março",
    "abril",
    "maio",
    "junho",
    "julho",
    "agosto",
    "setembro",
    "outubro",
    "novembro",
    "dezembro",
  ];
  // Iniciais pt-BR começando no domingo: Dom Seg Ter Qua Qui Sex Sáb.
  const DIAS = ["D", "S", "T", "Q", "Q", "S", "S"];

  let open = $state(false);
  let container = $state<HTMLElement>();

  function focusFromValue(): { y: number; m: number } {
    if (/^\d{4}-\d{2}-\d{2}$/.test(value)) {
      return { y: Number(value.slice(0, 4)), m: Number(value.slice(5, 7)) - 1 };
    }
    const now = new Date();
    return { y: now.getFullYear(), m: now.getMonth() };
  }
  let focus = $state(focusFromValue());

  function toggle(): void {
    if (disabled) return;
    if (!open) focus = focusFromValue();
    open = !open;
  }

  function iso(y: number, m: number, d: number): string {
    return `${String(y).padStart(4, "0")}-${String(m + 1).padStart(2, "0")}-${String(d).padStart(2, "0")}`;
  }

  // 42 células (6 semanas), domingo na primeira coluna. getDay()=0 é domingo.
  let cells = $derived.by(() => {
    const offset = new Date(focus.y, focus.m, 1).getDay();
    return Array.from({ length: 42 }, (_, i) => {
      const dt = new Date(focus.y, focus.m, i - offset + 1);
      return {
        iso: iso(dt.getFullYear(), dt.getMonth(), dt.getDate()),
        day: dt.getDate(),
        inMonth: dt.getMonth() === focus.m,
      };
    });
  });

  function prevMonth(): void {
    focus =
      focus.m === 0
        ? { y: focus.y - 1, m: 11 }
        : { y: focus.y, m: focus.m - 1 };
  }
  function nextMonth(): void {
    focus =
      focus.m === 11
        ? { y: focus.y + 1, m: 0 }
        : { y: focus.y, m: focus.m + 1 };
  }
  function pick(d: string): void {
    value = d;
    open = false;
  }

  // Fecha ao clicar fora. $effect não roda em SSR/`vite build` (Node) — sem
  // acesso a document no top-level, então é seguro com adapter-static.
  $effect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => {
      if (container && !container.contains(e.target as Node)) open = false;
    };
    document.addEventListener("pointerdown", onDown, true);
    return () => document.removeEventListener("pointerdown", onDown, true);
  });
</script>

<div class="datefield" bind:this={container}>
  <button
    type="button"
    class="trigger"
    {disabled}
    onclick={toggle}
    aria-haspopup="dialog"
    aria-expanded={open}
  >
    <span class="lbl">{label}{required ? " *" : ""}</span>
    <span class="val">{value ? formatDateBR(value) : "—"}</span>
    <span class="material-symbols-outlined ico" aria-hidden="true">event</span>
  </button>

  {#if open}
    <div class="popup" role="dialog" aria-label={label}>
      <div class="head">
        <button
          type="button"
          class="nav"
          onclick={prevMonth}
          aria-label="Mês anterior"
        >
          <span class="material-symbols-outlined" aria-hidden="true"
            >chevron_left</span
          >
        </button>
        <span class="title">{MESES[focus.m]} {focus.y}</span>
        <button
          type="button"
          class="nav"
          onclick={nextMonth}
          aria-label="Próximo mês"
        >
          <span class="material-symbols-outlined" aria-hidden="true"
            >chevron_right</span
          >
        </button>
      </div>
      <div class="grid">
        {#each DIAS as d, i (i)}
          <span class="dow">{d}</span>
        {/each}
        {#each cells as c (c.iso)}
          <button
            type="button"
            class="cell"
            class:muted={!c.inMonth}
            class:selected={c.iso === value}
            data-iso={c.iso}
            onclick={() => pick(c.iso)}
          >
            {c.day}
          </button>
        {/each}
      </div>
    </div>
  {/if}
</div>

<style>
  .datefield {
    position: relative;
    width: 100%;
  }
  .trigger {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 0.125rem;
    width: 100%;
    min-height: 56px;
    padding: 0.5rem 2.75rem 0.5rem 0.875rem;
    background: var(--m3c-surface-container-highest);
    border: none;
    border-bottom: 1px solid var(--m3c-on-surface-variant);
    border-radius: 4px 4px 0 0;
    text-align: left;
    cursor: pointer;
    font: inherit;
  }
  .trigger:disabled {
    opacity: 0.38;
    cursor: default;
  }
  .lbl {
    font: var(--m3-body-small);
    color: var(--m3c-on-surface-variant);
  }
  .val {
    font: var(--m3-body-large);
    color: var(--m3c-on-surface);
    min-height: 1.5rem;
  }
  .ico {
    position: absolute;
    right: 0.75rem;
    top: 50%;
    transform: translateY(-50%);
    color: var(--m3c-on-surface-variant);
    font-size: 22px;
  }
  .popup {
    position: absolute;
    z-index: 20;
    margin-top: 0.25rem;
    width: 18rem;
    max-width: 100%;
    padding: 0.75rem;
    background: var(--m3c-surface-container-high);
    border-radius: 16px;
    box-shadow: 0 4px 12px
      color-mix(in srgb, var(--m3c-shadow) 30%, transparent);
  }
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 0.5rem;
  }
  .title {
    font: var(--m3-title-small);
    color: var(--m3c-on-surface);
    text-transform: capitalize;
  }
  .nav {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 40px;
    height: 40px;
    border: none;
    border-radius: var(--m3-shape-full);
    background: transparent;
    color: var(--m3c-on-surface-variant);
    cursor: pointer;
  }
  .nav:hover {
    background: color-mix(in srgb, var(--m3c-primary) 8%, transparent);
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(7, 1fr);
    gap: 0.125rem;
  }
  .dow {
    display: flex;
    align-items: center;
    justify-content: center;
    height: 2rem;
    font: var(--m3-label-small);
    color: var(--m3c-on-surface-variant);
  }
  .cell {
    display: flex;
    align-items: center;
    justify-content: center;
    height: 2.25rem;
    border: none;
    border-radius: var(--m3-shape-full);
    background: transparent;
    color: var(--m3c-on-surface);
    font: var(--m3-body-medium);
    cursor: pointer;
  }
  .cell:hover:not(.selected) {
    background: color-mix(in srgb, var(--m3c-primary) 8%, transparent);
  }
  .cell.muted {
    color: var(--m3c-on-surface-variant);
    opacity: 0.5;
  }
  .cell.selected {
    background: var(--m3c-primary);
    color: var(--m3c-on-primary);
  }
</style>
