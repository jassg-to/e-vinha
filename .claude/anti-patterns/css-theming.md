# Anti-patterns — CSS / theming

## Tokens `--md-sys-color-*` com fallback hex claro ignoram o tema (modo escuro quebra)

❌ **Errado:**

```css
.painel {
  background: var(--md-sys-color-surface-container-low, #f4f4f4);
  color: var(--md-sys-color-on-surface, #000);
  border: 1px solid var(--md-sys-color-outline, #888);
}
```

✅ **Certo:**

```css
.painel {
  background: var(--m3c-surface-container-low);
  color: var(--m3c-on-surface);
  border: 1px solid var(--m3c-outline);
}
```

**Por quê:** este projeto define os tokens de cor com o prefixo **`--m3c-*`** (convenção do
m3-svelte@6, mantida após o downgrade pro v5 — ver `frontend/src/lib/styles/tokens.css`). O
namespace padrão do M3, `--md-sys-color-*`, **não existe** no projeto. Quando um componente usa
`var(--md-sys-color-…, #hexclaro)`, a variável nunca resolve e o **fallback hex claro** é sempre
aplicado — em qualquer tema. No modo escuro, fundo claro + texto claro fica ilegível; no modo claro
funciona por coincidência, mascarando o bug. Os tokens `--m3c-*` trocam de valor entre claro/escuro,
então usá-los faz o componente seguir o tema automaticamente.

**Invariante:** a UI **sempre respeita o tema claro/escuro escolhido pelo usuário**. Nunca cor de
fundo/texto fixa (hex literal) que ignore o tema; sempre tokens `--m3c-*`. Ao adicionar/portar CSS,
conferir que não há `--md-sys-color-*` nem hex hardcoded para superfícies/textos.

**Incidente:** G2 (bugs do almoço), 2026-06-16 — `FundoCaixaPanel.svelte` usava `--md-sys-color-*`
com fallbacks claros (`#f4f4f4`, `#fff`, `#000`, …) e ficava ilegível no modo escuro. Corrigido
trocando todos pelos `--m3c-*` equivalentes e removendo os fallbacks hex.
