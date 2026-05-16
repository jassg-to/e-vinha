---
name: frontend-component
description: Padrões para criar páginas e componentes SvelteKit (Svelte 5 runes + m3-svelte). Usar ao adicionar uma rota, layout ou componente compartilhado em frontend/.
---

# Frontend — Componente Svelte

> Convenções vivas para Svelte 5 + m3-svelte. Para invariantes arquiteturais (guards bidirecionais, `if (browser)` permanente, ordem do logout) consultar [.claude/conventions/frontend-svelte.md](../../conventions/frontend-svelte.md). Para padrões de teste correspondentes consultar [testing-specialist/SKILL.md](../testing-specialist/SKILL.md).

## 1. Esqueleto de página `+page.svelte`

```svelte
<script lang="ts">
  let { data } = $props();
  let count = $state(0);
  let doubled = $derived(count * 2);
</script>

<h1 class="headline">Título</h1>
<button onclick={() => count++}>Clicar {count}</button>
<p>Dobrado: {doubled}</p>

<style>
  .headline {
    font: var(--m3-headline-small);
    color: var(--m3c-on-surface);
  }
</style>
```

## 2. Slots — `{@render children?.()}`

Layouts e componentes containers usam Snippet, não `<slot/>`:

```svelte
<!-- ✅ Svelte 5 -->
<script lang="ts">
  let { children } = $props();
</script>

<main>{@render children?.()}</main>

<!-- ❌ Svelte 4 — proibido em código novo -->
<main><slot /></main>
```

## 3. Event handlers — `onclick`, não `on:click`

```svelte
<!-- ✅ Svelte 5 -->
<button onclick={handler}>Clicar</button>
<form onsubmit={handler}>...</form>

<!-- ❌ Svelte 4 — quebrado em código novo -->
<button on:click={handler}>Clicar</button>
```

## 4. Guard reativo — `$effect` + `if (browser)`

Template canônico para qualquer redireccionamento dependente de estado reativo:

```svelte
<script lang="ts">
  import { browser } from "$app/environment";
  import { goto } from "$app/navigation";
  import { userDocStore } from "$lib/stores/userDoc";

  $effect(() => {
    if (!browser) return;
    const userDoc = $userDocStore;
    if (userDoc !== null && !userDoc.roles?.almoco) {
      goto("/");
    }
  });
</script>
```

A regra **bidirecional** (`waiting → /espera` e `!waiting && /espera → /`) e a explicação do "por que `if (browser)` continua necessário mesmo sem SSR" ficam em [frontend-svelte.md §3](../../conventions/frontend-svelte.md).

## 5. Consumo de stores

Stores `writable` em `.ts` (auth, userDoc, theme, snackbar) **não migram para `.svelte.ts`** — runes são sintaxe `.svelte`-only e manter `.ts` preserva os testes existentes.

```svelte
<script lang="ts">
  import { themeStore } from "$lib/stores/theme";

  // Auto-subscribe via $store.
  let isDark = $derived($themeStore === "dark");
</script>
```

## 6. Helpers da plataforma M3

```svelte
<script lang="ts">
  import { snackbarStore } from "$lib/stores/snackbar";
  import { themeStore } from "$lib/stores/theme";

  async function action() {
    try {
      await doSomething();
    } catch (e) {
      snackbarStore.show({
        text: "Falha ao operar.",  // sempre pt-BR
        severity: "error",
      });
    }
  }
</script>
```

- Para mensagens de erro: `snackbarStore.show({ text, severity })`. **Nunca** mais `<p class="error">…</p>`.
- Para tema: `<ThemeToggle/>` do `$lib/components`. Não chamar `themeStore.toggle()` diretamente em UI nova.
- Para logout: usar `<AppBar/>` (já tem o botão no canto direito com a sequência canônica). **Não duplicar** a sequência `unsubscribeUserDoc → signOut → goto` em outros lugares — `unsubscribeUserDoc()` já chama `snackbarStore.clear()` internamente.

## 7. m3-svelte — import e SSR-shell safety

```svelte
<script lang="ts">
  import { Button, Card, CircularProgress } from "m3-svelte";
</script>

<Card variant="filled" onclick={onClick}>
  <div class="card-body">Conteúdo</div>
</Card>

<Button variant="filled" disabled={loading} onclick={onClick}>
  Enviar
</Button>
```

Componentes que tocam `document` / `localStorage` / `matchMedia` ficam dentro de `{#if browser}` ou são importados dinamicamente via `onMount` — `vite build` executa o módulo dos componentes em Node para gerar o shell estático.

Ícones via Material Symbols CDN (não via m3-svelte's Iconify pipeline): `<span class="material-symbols-outlined">menu</span>`. Adicionar o nome do glyph ao parâmetro `text=` em [src/app.html](../../../frontend/src/app.html) — caso contrário o subsetter silenciosamente serve a caixa de placeholder.

## 8. Padrão "casca fina"

Componentes em `src/lib/components/**` **só** renderizam + chamam stores + invocam funções puras. **Toda lógica testável vai para `$lib/<modulo>.ts`** (ver `admin.ts`, `nav.ts`, e quando aparecer `format.ts` etc.).

- Justifica a exclusão de `src/lib/components/**` no coverage (smoke render testing com `m3-svelte` em jsdom é frágil).
- Mantém o threshold de 70% honesto sobre o que importa: stores + funções puras + api + nav + admin logic.

Exemplo: `canEditModule(viewerRole, viewerRoles, module)` mora em [src/lib/admin.ts](../../../frontend/src/lib/admin.ts) e tem teste pleno em `admin.test.ts`. `AdminUserRow.svelte` e `AdminUserCard.svelte` importam essa função; eles não a re-declaram inline e não têm teste próprio.

## Referências

- [.claude/conventions/frontend-svelte.md](../../conventions/frontend-svelte.md) — invariantes arquiteturais
- [testing-specialist/SKILL.md](../testing-specialist/SKILL.md) — templates de teste para as funções `.ts`
- [Svelte 5 runes — doc oficial](https://svelte.dev/docs/svelte/what-are-runes)
- [m3-svelte exports](../../../frontend/node_modules/m3-svelte/package/index.d.ts) (consulta direta da lib instalada)
