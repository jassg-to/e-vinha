# Tasks: Material Design Overhaul

> Phase 2 output — implementation checklist.
> Each step is atomic: one file (or one logical, indivisible bundle).
> Dependencies, parallelisation, and file locks are documented in Architect.md.
> All `.svelte` files use Svelte 5 runes syntax (existing files migrated as part of their step).

### Layer: Toolchain

- [x] **Step 1: Svelte 5 + ecosystem version bump (isolado).** Em `frontend/`, atualizar `package.json`: subir `svelte` para `^5.x`, bumpar `@sveltejs/vite-plugin-svelte`, `svelte-check`, `eslint-plugin-svelte`, `prettier-plugin-svelte` para versões compatíveis com Svelte 5. Não introduzir `m3-svelte` nem fonts neste step. Não migrar nenhum `.svelte` ainda — Svelte 5 aceita sintaxe legacy enquanto o código existente roda. Done quando `npm install` resolve, `npm run check` passa, `npm run lint` passa, `npm test` passa, `npm run build` passa. Isolar este commit para que regressões no upgrade da toolchain sejam detectadas antes de qualquer outra mudança.

- [x] **Step 2: Install `m3-svelte` + `@fontsource/roboto`.** Adicionar `m3-svelte@latest` (dep) e `@fontsource/roboto` (dep) ao `package.json`. Rodar `npm install`. Done quando `npm install` resolve sem warnings de peer dependency e `npm run check` + `npm test` continuam passando. Sem nenhum import dessas libs em código de aplicação ainda.

- [x] **Step 3: Verificar `vite build` pós-instalação.** Rodar `npm run build`. Se quebrar por SSR de `m3-svelte` durante o shell pre-render, adicionar `ssr: { noExternal: ['m3-svelte'] }` ao `vite.config.ts`. Done quando `build/index.html` é gerado e `npm run preview` serve o app sem erro de console.

- [x] **Step 4: Excluir `src/lib/components/**` da coverage.** Adicionar `"src/lib/components/**"` ao array `coverage.exclude` em [frontend/vite.config.ts](frontend/vite.config.ts), com comentário curto explicando a decisão (componentes M3 são casca fina sobre `m3-svelte`; smoke render testing fica como follow-up). Threshold `lines: 70` continua valendo sobre stores + nav + api. Done quando `npm test -- --coverage` produz relatório sem incluir o diretório `components` no denominador.

### Layer: Plataforma — Estilos e fontes

- [x] **Step 5: Criar `frontend/src/lib/styles/tokens.css`.** Tokens M3 sys-color (primary, on-primary, surface, on-surface, error, etc.) declarados em `:root[data-theme="light"]` e `:root[data-theme="dark"]`. Valores default da paleta M3 (source color roxo padrão). 
  
  **Sub-tarefa de verificação (obrigatória):** antes de fechar o arquivo, conferir na doc da `m3-svelte` os nomes de CSS vars que a lib consome (provavelmente `--md-sys-color-primary` etc., padrão M3, mas a lib pode usar prefixo próprio como `--m3-primary`). Se houver divergência, adicionar um bloco de mapeamento no mesmo arquivo (`--m3-primary: var(--md-sys-color-primary);`) — sem isso, os componentes da lib silenciosamente renderizam com cores default e nada parece quebrar, mas o tema não aplica.
  
  Done quando o arquivo existe, o CSS é sintaticamente válido, **e** as CSS vars que a `m3-svelte` consome estão garantidamente alimentadas (verificação documentada via comentário curto no topo).

- [x] **Step 6: Criar `frontend/src/lib/styles/global.css`.** Reset minimal, `body { font-family: 'Roboto', system-ui, sans-serif; background: var(--md-sys-color-surface); color: var(--md-sys-color-on-surface); }`, `color-scheme: light dark`, e `@media (prefers-reduced-motion: reduce) { *, *::before, *::after { animation: none !important; transition: none !important; } }`. 
  
  **Import dos pesos de Roboto via `.ts` (não via CSS `@import`):** adicionar `import '@fontsource/roboto/400.css'; import '@fontsource/roboto/500.css'; import '@fontsource/roboto/700.css';` no `<script>` de [frontend/src/routes/+layout.svelte](frontend/src/routes/+layout.svelte) (Step 23). Razão: Vite processa imports de JS/TS resolvendo `node_modules` automaticamente; o caminho via CSS `@import "@fontsource/..."` exige resolução PostCSS extra que pode falhar silenciosamente em build estático. O JS import é o padrão recomendado pela própria doc do `@fontsource`.

- [x] **Step 7: Modificar `frontend/src/app.html`.** (a) `<script>` inline síncrono no `<head>` que aplica `data-theme` ao `<html>` lendo `localStorage["evinha:theme"]` ou `matchMedia('(prefers-color-scheme: dark)')`; (b) `<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Material+Symbols+Outlined&text=...">` com subset dos ícones que vamos usar (lista inicial: home, restaurant, support_agent, admin_panel_settings, logout, light_mode, dark_mode, menu, refresh, search); (c) `<meta name="theme-color" media="(prefers-color-scheme: light)" content="#fffbfe">` + variant dark.
  
  **Revisitar após Steps 28-34:** as migrações de página costumam introduzir ícones novos (ex.: `arrow_back` para "Voltar ao hub" em almoço/atendimento; `error`/`info`/`warning` para severities do snackbar; `expand_more`/`expand_less` para selects M3; `account_circle` para chip de usuário no app bar). Quando todas as páginas migraram, **voltar neste step**, listar os ícones realmente referenciados via `grep` no código (`grep -rn "material-symbols\|symbol=\|<Icon" frontend/src`) e atualizar o `text=` subset. Sem isso, a primeira referência a um ícone fora da lista renderiza como caixa ou placeholder.

### Layer: Plataforma — Stores

- [x] **Step 8: Criar `frontend/src/lib/stores/theme.ts`.** `themeStore` `writable<'light'|'dark'>`. Inicializa lendo `documentElement.dataset.theme` (já setado pelo script inline em `app.html`). Expor `toggle()` e `setTheme(t)`. Cada `set` escreve `localStorage["evinha:theme"]` e aplica `documentElement.dataset.theme`. Exportar apenas `{ subscribe, toggle, setTheme }`.

- [x] **Step 9: Criar `frontend/src/lib/stores/theme.test.ts`.** Tests: (a) inicializa lendo do DOM; (b) `toggle()` alterna entre light e dark e persiste em `localStorage`; (c) `setTheme()` aceita ambos os valores; (d) leitura/escrita de `localStorage` funciona em jsdom. Sem cobertura de FOUC (responsabilidade do script inline em `app.html`, não do store).

- [x] **Step 10: Criar `frontend/src/lib/stores/snackbar.ts`.** Queue store com `current` + `queue` (max total 5: 1 visível + 4 aguardando). API: `show({ text, severity })`, `dismiss(id)`, `clear()`. Algoritmo de `show()`:
  1. Se `current` tem `text+severity` igual → bump `current.count`, reseta `expiresAt`, **reinicia o timer**. Sair.
  2. Senão se algum item em `queue` tem `text+severity` igual → bump `item.count`, reseta `item.expiresAt`. Sair.
  3. Senão se `current === null` → promove o novo item para `current` e arma o timer.
  4. Senão se `queue.length < 4` → empilha no fim de `queue`.
  5. Senão (`queue.length === 4`) → **descarta `queue[0]`** (oldest queued, FIFO eviction; nunca toca em `current`) e empilha o novo no fim de `queue`.
  
  Auto-close 5 s via `setTimeout`. Quando `current` auto-fecha ou é dismissado, promove `queue.shift()` para `current` e arma novo timer. Exportar `{ subscribe, show, dismiss, clear }`.

- [x] **Step 11: Criar `frontend/src/lib/stores/snackbar.test.ts`.** Tests separados por branch do algoritmo:
  - (a) `show` em fila vazia → vira `current` imediatamente.
  - (b) `show` com dup que match em `current` → `current.count === 2`, timer resetado (verificar via `vi.useFakeTimers()` que o auto-close não dispara no tempo original).
  - (c) `show` com dup que match em `queue` (não em `current`) → item da fila com `count === 2`, sem afetar timer do `current`.
  - (d) `show` 5 distintos → 1 `current` + 4 em `queue`.
  - (e) `show` 6 distintos → `current` ainda é o 1º, `queue` é `[3rd, 4th, 5th, 6th]` (o 2º foi descartado por FIFO eviction).
  - (f) `dismiss(current.id)` → promove `queue[0]` para `current`; novo timer arma.
  - (g) `clear()` → `current === null`, `queue === []`, timer cancelado.
  - (h) auto-close via `vi.useFakeTimers()` avança 5 s → promove próximo da fila.

- [x] **Step 12: Criar `frontend/src/lib/nav.ts`.** Definir tipos `NavItem = { href: string; label: string; icon: string; children?: NavItem[] }` e `NavSection = { header?: string; items: NavItem[] }`. Implementar `buildNavSections(userDoc: UserDoc | null): NavSection[]`. MVP: uma única section sem header com [Hub, Almoço, Atendimento, Admin] filtrados por papel.

- [x] **Step 13: Criar `frontend/src/lib/nav.test.ts`.** Tests: (a) admin vê todos os destinos; (b) delegador vê módulos em `roles`; (c) trabalhador com `roles.almoco` vê Almoço; (d) trabalhador sem roles → array vazio; (e) userDoc null → array vazio.

- [x] **Step 14: Criar `frontend/src/lib/admin.ts`.** Funções puras de permissão extraídas dos componentes do admin. Assinatura: `canEditModule(viewerRole: 'trabalhador'|'delegador'|'admin', viewerRoles: Record<string, string>, module: string): boolean`. Regra: admin sempre `true`; delegador `true` apenas se `module in viewerRoles`; trabalhador sempre `false`. Espelha a defense-in-depth UI do CLAUDE.md.

- [x] **Step 15: Criar `frontend/src/lib/admin.test.ts`.** Tests da `canEditModule`: (a) admin retorna `true` para qualquer módulo (incluindo módulo não-listado); (b) delegador com `roles.almoco` setado retorna `true` para `almoco`, `false` para `atendimento`; (c) trabalhador retorna `false` sempre; (d) bordas: `viewerRoles` vazio + delegador → `false`; módulo vazio string → `false`.

### Layer: Plataforma — Componentes compartilhados

- [x] **Step 16: Criar `frontend/src/lib/components/ThemeToggle.svelte`.** Runes. Icon button M3 com Material Symbol (`light_mode` ↔ `dark_mode`). `onclick` chama `themeStore.toggle()`. Aria-label pt-BR: "Alternar tema claro/escuro".

- [x] **Step 17: Criar `frontend/src/lib/components/SnackbarHost.svelte`.** Runes. Inscreve no `snackbarStore`, renderiza componente snackbar de `m3-svelte` quando `current !== null`, com `text` + sufixo `×N` quando `count > 1`, botão dismiss (X). Posição fixed conforme M3. Renderizar apenas em `if (browser)` por segurança SSR-shell.

- [x] **Step 18: Criar `frontend/src/lib/components/NavDrawer.svelte`.** Runes. Recebe `{ open: boolean, sections: NavSection[] }` via `$props()` com `open` bindable. Modal drawer M3 que itera sections (renderiza `header` se presente), itera `items` (cada um vira um item M3 com ícone + label + href). Suporta `children` (expandable submenu) — para MVP os itens não têm filhos, mas o template já lida com o caso para crescer sem refactor. Clicar num item navega e fecha o drawer.

- [x] **Step 19: Criar `frontend/src/lib/components/AppBar.svelte`.** Runes. Top app bar M3 persistente. Props: `{ sections: NavSection[] }`. Composição: esquerda — `<MenuButton>` que abre o `NavDrawer` (esconde o botão de menu se `sections` produz lista vazia, i.e., trabalhador em espera); centro — título "e-vinha"; direita — `<ThemeToggle/>`, chip/avatar com `displayName` do `userDocStore`, ícone de logout que executa **a sequência canônica do CLAUDE.md** (`unsubscribeUserDoc()` → `signOut()` → `goto('/login')`). **Não** chamar `snackbar.clear()` explicitamente aqui — é responsabilidade do `unsubscribeUserDoc()` (Step 35) para evitar duplicação. Estado local: `let drawerOpen = $state(false)`. Renderizar apenas em `if (browser)`.

- [x] **Step 20: Criar `frontend/src/lib/components/AdminUserRow.svelte`.** Runes. **Componente casca fina**: recebe `{ user: UserDoc, viewerRole, viewerRoles, onRoleChange, onAlmocoChange, onAtendimentoChange }` e renderiza uma `<tr>` com selects M3. **Importa `canEditModule` de `$lib/admin`** — não declara essa lógica inline. Usar `<Select>` ou `<DropdownMenu>` da `m3-svelte` (nome exato vem da doc da lib).

- [x] **Step 21: Criar `frontend/src/lib/components/AdminUserCard.svelte`.** Runes. **Componente casca fina** com a mesma interface de props do `AdminUserRow`. Renderiza um card M3 com pares `<label>/<valor>` empilhados + os mesmos selects. Importa `canEditModule` de `$lib/admin`. Usado em viewports mobile.

- [x] **Step 22: Criar `frontend/src/lib/components/AuditEntryCard.svelte`.** Runes. Props `{ entry: AuditEntry }`. Card M3 mobile com label/valor de data, actor, alvo, ação.

### Layer: Migrações de telas

- [x] **Step 23: Modificar `frontend/src/routes/+layout.svelte`.** Migrar para runes. Importar `$lib/styles/tokens.css`, `$lib/styles/global.css`, `$lib/firebase`. Renderizar `<SnackbarHost/>` + `{@render children?.()}` lado a lado.

- [x] **Step 24: Modificar `frontend/src/routes/(app)/+layout.svelte`.** Migrar para runes (`$derived` substituindo `derived(...)` no escopo do componente; `$effect` substituindo `$:` com `goto`). Preservar `if (browser)` guard. Calcular `sections = $derived(buildNavSections(userDoc))`.

  **Cuidado crítico — três branches de `goto` no `$effect` (todas obrigatórias):** o `$:` atual em [(app)/+layout.svelte:14-32](frontend/src/routes/(app)/+layout.svelte#L14-L32) tem **três** ramos de redirect, não dois. Coder deve preservar literalmente todos os três no novo `$effect`:
  
  1. **Auth gate** — quando `!auth.loading && !auth.user`: `goto(\`/login?redirect=${encodeURIComponent($page.url.pathname)}\`)`. **O `redirect` query-param e o `encodeURIComponent` não podem ser dropados** — é como o sistema preserva o deep-link após login. Sem isso, qualquer hit não autenticado a uma rota protegida volta para `/` em vez do destino original.
  2. **Waiting gate** — quando trabalhador sem roles e pathname ≠ `/espera`: `goto('/espera')`.
  3. **Release gate** — quando trabalhador com roles e pathname === `/espera`: `goto('/')`. Sem este, um trabalhador que recebe papel via `onSnapshot` fica preso em `/espera`.
  
  Manter a estrutura aninhada do original: o branch 1 está dentro de `if (!auth.loading)`; os branches 2 e 3 estão dentro de `else if (userDoc !== null)` aninhado em `if (auth.user)`. Não achatar essa árvore — ela é o que evita disparos espúrios durante o carregamento.

  **Cuidado crítico — três templates de loading (todas obrigatórias):** o template atual em [(app)/+layout.svelte:35-41](frontend/src/routes/(app)/+layout.svelte#L35-L41) é uma escada `{#if}…{:else if}…{:else}`:
  
  - `$guard.auth.loading || !$guard.auth.user` → `<p>Carregando…</p>`
  - `$guard.userDoc === null` → `<p>Carregando perfil…</p>`
  - ready → renderiza children
  
  **Não substituir por `<AppBar/> + <main>{@render children?.()}</main>` direto.** Sem o gate, durante o gap entre auth restore e snapshot do userDoc, o usuário vê app bar com chip vazio (displayName ainda `undefined`) e `<main>` vazia. Migrar **preservando** a escada — `<AppBar/>` só renderiza no `{:else}` final (estado ready). As mensagens "Carregando…" e "Carregando perfil…" continuam no mesmo formato (typography M3 body é refinamento cosmético — pode ficar como `<p>` ou virar `<p class="md-typescale-body-large">`, opcional). Estrutura final esperada:

  ```svelte
  {#if guard.auth.loading || !guard.auth.user}
      <p>Carregando…</p>
  {:else if guard.userDoc === null}
      <p>Carregando perfil…</p>
  {:else}
      <AppBar {sections} />
      <main>{@render children?.()}</main>
  {/if}
  ```
  
  Após a migração, **verificar manualmente** (e cobrir no Step 40):
  - (i) Trabalhador sem roles entra logado → cai em `/espera`.
  - (ii) Admin libera um papel via outra sessão → trabalhador (com `onSnapshot` ativo) retorna automaticamente para `/`.
  - (iii) Hit direto a `/almoco` deslogado → redireciona para `/login?redirect=%2Falmoco`; após autenticar, volta para `/almoco` (verifica preservação do query-param).
  - (iv) F5 em qualquer rota autenticada → vê brevemente "Carregando…" e/ou "Carregando perfil…" antes do app bar aparecer; **nunca** vê app bar com chip vazio.

- [x] **Step 25: Modificar `frontend/src/routes/(app)/admin/+layout.svelte`.** Migrar para runes. `$effect` com `if (browser)` em torno do `goto('/')`. Comportamento idêntico ao atual.

- [x] **Step 26: Modificar `frontend/src/routes/(app)/almoco/+layout.svelte`.** Idem `admin/+layout.svelte`.

- [x] **Step 27: Modificar `frontend/src/routes/(app)/atendimento/+layout.svelte`.** Idem.

- [x] **Step 28: Modificar `frontend/src/routes/login/+page.svelte`.** Runes. Layout centralizado: typography M3 headline "e-vinha", subtítulo body "Sistema de gestão do JASSG", `<FilledButton>` "Entrar com Google" (com ícone se a lib expõe), `<CircularProgress/>` inline quando `loading`. Trocar `<p class="error">` + `let error = $state('')` por `snackbar.show({ text: 'Falha ao autenticar. Tente novamente.', severity: 'error' })` no catch. `<ThemeToggle/>` em `position: absolute; top: 1rem; right: 1rem`.

- [x] **Step 29: Modificar `frontend/src/routes/(app)/+page.svelte`.** Runes. Saudação em typography M3 (`headline-small` ou `title-large`). Substituir `<nav class="cards">` + `<a class="card">` por grid de `<Card>` M3 clicáveis, cada um com ícone Material Symbols (restaurant, support_agent, admin_panel_settings) + título. Remover botão "Sair" (já está na app bar).

- [x] **Step 30: Modificar `frontend/src/routes/(app)/espera/+page.svelte`.** Runes. Layout centralizado. Preservar `formatDate`, `elapsed`, `handleRefresh`. Trocar `<button>` por `<FilledTonalButton>` M3; durante `handleRefresh` (`let refreshing = $state(false)`), mostrar `<CircularProgress size="small">` inline e desabilitar o botão.

- [x] **Step 31: Modificar `frontend/src/routes/(app)/admin/+page.svelte`.** Runes. `<select>` → componente M3 (importado via `AdminUserRow`/`AdminUserCard`); `<input type=checkbox>` → `<Checkbox>` M3; `<a href="/admin/auditoria">` → `<TextButton onclick={() => goto('/admin/auditoria')}>`. Estrutura: um `<DataTable>` envolto em `<div class="desktop-only">` e uma lista de `<AdminUserCard>` em `<div class="mobile-only">`, controlados por `@media (max-width: 599px)` em `<style>`. Erro → `snackbar.show({...})` em vez de `<p class="error">`. **Remover** a declaração inline de `canEditModule()` — quem usa essa função agora é `AdminUserRow`/`AdminUserCard`, importando de `$lib/admin`.

- [x] **Step 32: Modificar `frontend/src/routes/(app)/admin/auditoria/+page.svelte`.** Runes. `<input>` → `<TextField>` M3; `<button>` → `<FilledButton>`. Tabela em desktop / `<AuditEntryCard>` empilhados em mobile via media query. Erro → snackbar.

- [x] **Step 33: Modificar `frontend/src/routes/(app)/almoco/+page.svelte`.** Runes. Typography M3 (`headline-small`), body, `<TextButton href="/">← Voltar ao hub</TextButton>`.

- [x] **Step 34: Modificar `frontend/src/routes/(app)/atendimento/+page.svelte`.** Idem almoço.

### Layer: Integrações pontuais

- [x] **Step 35: Modificar `frontend/src/lib/stores/userDoc.ts`.** Adicionar `import { snackbarStore } from './snackbar';` e chamar `snackbarStore.clear();` no início de `unsubscribeUserDoc()` (limpa mensagens residuais ao deslogar — esta é a única posição onde o `clear()` ocorre; o `AppBar` não duplica). Atualizar `userDoc.test.ts`: **adicionar mock definitivo de `snackbar`** com o shape canônico abaixo (não opcional) e assertar que `snackbarStore.clear` foi chamado no test de `unsubscribeUserDoc`:
  
  ```ts
  vi.mock("./snackbar", () => ({
      snackbarStore: {
          subscribe: vi.fn(() => () => {}),  // retorna no-op unsubscribe (contrato Svelte store)
          show: vi.fn(),
          dismiss: vi.fn(),
          clear: vi.fn()
      }
  }));
  ```
  
  **Por que `subscribe: vi.fn(() => () => {})` e não `vi.fn()`:** o contrato de Svelte store diz que `subscribe(fn)` retorna um `() => void` (a função de unsubscribe). Se algum caller no futuro fizer `const unsub = store.subscribe(...); ...; unsub();`, o default `vi.fn()` retornaria `undefined` e a chamada de cleanup quebraria. Hoje `userDoc.ts` só usa `clear()`, mas o shape correto é barato agora e evita uma regressão chata depois.

- [x] **Step 36: Modificar `frontend/src/lib/api.ts`.** No bloco `if (response.status === 401)`, antes de `goto('/login')`, chamar `snackbarStore.show({ text: 'Sessão expirada. Faça login novamente.', severity: 'error' })`. Atualizar `api.test.ts`: adicionar `vi.mock("$lib/stores/snackbar", ...)` com **o mesmo shape canônico do Step 35** (`subscribe: vi.fn(() => () => {})`, `show: vi.fn()`, `dismiss: vi.fn()`, `clear: vi.fn()`), e assertar que `show` foi chamado com a mensagem correta no path do 401. **Nota:** este step **não** corrige a limpeza de auth no 401 (gap pre-existing documentado em Architect.md Risk #12); o `unsubscribe + signOut` no caminho 401 fica como follow-up.

### Layer: Documentação técnica de agente

> Estes três steps só rodam **depois** que as migrações de página (Steps 23-34) e as integrações pontuais (Steps 35-36) estiverem estáveis e revisadas. Os arquivos documentam padrões a partir do código real — escrever antes documenta uma forma que ainda pode mudar. Os três são independentes entre si (arquivos distintos) — paralelizáveis dentro desta layer.

- [x] **Step 37: Atualizar `.claude/conventions/frontend-svelte.md`.** Modernizar **apenas os snippets de código** Svelte 4 → 5:
  - `$: if (browser) { goto(...) }` → `$effect(() => { if (browser) goto(...) })`
  - `$: derived = expr` → `let derived = $derived(expr)`
  - `export let foo` → `let { foo } = $props()` (se houver no documento; verificar)
  - `on:click={handler}` → `onclick={handler}` (idem)
  
  **Preservar literalmente** as três regras arquiteturais e o texto que as justifica:
  1. **§3 Guards reativos** — guard bidirecional (`waiting → goto('/espera')` E `!waiting && pathname === '/espera' → goto('/')`).
  2. **§2-§3 `if (browser)` permanente** — porque `vite build` executa componentes em Node para gerar o shell estático, mesmo sem SSR runtime. Atualizar a explicação para mencionar que Svelte 5 não roda `$effect` em SSR, mas o shell ainda passa pelo módulo.
  3. **§4 Ordem do logout** — `unsubscribeUserDoc()` → `signOut()` → `goto('/login')`. Nenhum reordering.
  
  Done quando o arquivo só tem sintaxe Svelte 5 nos exemplos e as três regras passaram intactas por revisão visual.

- [x] **Step 38: Reescrever `.claude/skills/frontend-component/SKILL.md`.** Remover o aviso de STUB (todo o bloco "Skill em stub..." + "Enquanto isso"). Conteúdo final cobre:
  - **Esqueleto de página** `+page.svelte` com runes: `<script lang="ts">let { data } = $props(); let count = $state(0); let doubled = $derived(count * 2);</script>`. Exemplo curto e completo.
  - **Slots**: `let { children } = $props()` + `{@render children?.()}` em layouts. Mencionar que `<slot/>` é proibido em código novo.
  - **Event handlers**: `onclick={handler}` (Svelte 5), **não** `on:click` (Svelte 4 — quebrado em código novo).
  - **Guard reativo**: template canônico — `$effect(() => { if (browser) { ... goto(...) } })`. Linkar para `frontend-svelte.md §3` (regra bidirecional + por que `if (browser)` continua).
  - **Consumo de stores**: continua via auto-subscribe `$themeStore` no template. **Regra do projeto**: stores `writable` em `.ts` **não** migram para `.svelte.ts` — runes são sintaxe `.svelte`/`.svelte.ts`-only, e manter `.ts` preserva os testes existentes (auth/userDoc/api).
  - **Helpers da plataforma M3**: `import { snackbarStore } from '$lib/stores/snackbar'` + `snackbarStore.show({ text: 'pt-BR', severity: 'error' })` em vez de `<p class="error">`; `themeStore.toggle()` via `<ThemeToggle/>`; sequência de logout via `<AppBar/>` (não duplicar em outros lugares).
  - **m3-svelte**: padrão de import (`import { FilledButton, CircularProgress } from 'm3-svelte'`), e a nota de SSR-shell safety — componentes que tocam `document`/`localStorage`/`matchMedia` ficam dentro de `{#if browser}` ou são importados via `onMount`.
  - **Padrão "casca fina"**: componentes só renderizam + chamam stores; **toda lógica testável vai para `$lib/<modulo>.ts`** (espelho `admin.ts`, `nav.ts`, `format.ts` futuro). Justifica a exclusão de `src/lib/components/**` no coverage e o threshold 70% sobre stores + funções puras + api.
  - **Referências**: `frontend-svelte.md` (canônica para invariantes), `testing-specialist/SKILL.md` (templates de teste das funções `.ts`), doc oficial de runes (`https://svelte.dev/docs/svelte/what-are-runes`).
  
  Done quando o arquivo não menciona "STUB" e cobre os pontos acima com pelo menos um snippet por padrão.

- [x] **Step 39: Atualizar `.claude/skills/testing-specialist/SKILL.md` — seção frontend.** Substituir o bloco **`Frontend — Vitest (STUB)`** (linhas ~180-198 do arquivo atual: avisos de stub + "A fazer quando o upgrade landar") por conteúdo concreto:
  - **Comandos**: `npm run test`, `npm run test:coverage`, `npm run check`, `npm run lint`.
  - **Config canônica**: linkar `.claude/conventions/testing.md §4-6` (jsdom, globals, threshold 70%). Mencionar que `src/lib/components/**` está **excluído** do coverage por escolha de design (componentes casca fina; lógica testável vive em `.ts`).
  - **Template — teste de função pura** (`admin.ts`, `nav.ts`): preferido. Importar a função, asserções diretas, sem mocks. Exemplo curto de `canEditModule` ou `buildNavSections`.
  - **Template — teste de store com timers** (snackbar): mostrar `vi.useFakeTimers()` + `vi.advanceTimersByTime(5000)` para validar auto-close, e o reset de timer quando uma dup chega (assertar que após dup + `advanceTimersByTime(2999)` o snackbar **ainda** está visível).
  - **Mocks obrigatórios** com `vi.hoisted`: `$lib/firebase`, `firebase/auth`, `firebase/firestore`, `$app/navigation`, **e `$lib/stores/snackbar`** (novo após esta feature — `userDoc.ts` e `api.ts` passam a importar dele). Shape canônico de mock de store Svelte: `{ subscribe: vi.fn(() => () => {}), show: vi.fn(), dismiss: vi.fn(), clear: vi.fn() }`. **Documentar explicitamente a convenção `subscribe: vi.fn(() => () => {})`** — o contrato de Svelte store exige que `subscribe()` retorne a função de unsubscribe; o default `vi.fn()` retorna `undefined` e `const unsub = store.subscribe(...); unsub()` quebra. Aplicar este shape para **todos** os mocks de store no projeto (não só snackbar — auth, userDoc, theme idem quando forem mockados).
  - **Anti-padrão registrado**: testar componentes `.svelte` em jsdom com `m3-svelte` é frágil (DOM APIs como `matchMedia` ausentes; ripple effects criam timers órfãos). Política do projeto: componentes ficam fora do coverage; se for inevitável renderizar um, isolar com `vi.mock('m3-svelte', () => ({ ... }))` retornando stubs.
  - Atualizar a tabela "Armadilhas conhecidas" se o stub Vitest era referenciado lá.
  - **Remover** completamente o bloco "stub. A branch que migra Svelte 4 → 5..." e "A fazer quando o upgrade Svelte 5 landar" — esta feature **é** essa migração.
  
  Done quando o arquivo não menciona "STUB" na seção frontend e cobre os pontos acima com pelo menos um snippet por padrão.

### Layer: Verificação final

- [x] **Step 40: Rodar suite completa + smoke manual.**
  
  **Automatizado:** `npm run check && npm run lint && npm test && npm run build`.
  
  **Smoke manual via `npm run preview`** (Edge ou Chrome com DevTools):
  - Login → Hub → Almoço → Atendimento → Admin → Auditoria → Logout.
  - Toggle de tema (sem FOUC ao recarregar a página).
  - Erro forçado (e.g., chamar `/api/v1/users` com token vencido) → snackbar aparece e auto-fecha após 5 s.
  - Erro repetido (clicar 3× num botão que falha) → snackbar mostra `×3`, não três snackbars empilhados.
  - **Layout responsivo (DevTools mobile portrait 360×640 e desktop 1440×900):**
    - Admin: tabela em desktop ↔ cards empilhados em mobile (verificar a transição em torno de 599 px).
    - Auditoria: idem.
    - App bar e nav drawer responsivos.
  - **Logout a partir de `/espera`** (entrar como trabalhador sem roles): app bar reduzida tem só tema + logout, sem ícone de menu; logout funciona e retorna para `/login`.
  - **Auth gate (Step 24 branch 1) — hit direto deslogado:** abrir uma janela anônima e digitar `http://localhost:4173/almoco` na barra de endereço → deve redirecionar para `/login?redirect=%2Falmoco`. Logar com Google → deve aterrissar em `/almoco` (não `/`). Confirma que o `encodeURIComponent` + query-param sobreviveram à conversão para `$effect`.
  - **Loading templates (Step 24) — ladder visível em F5:** Network panel com throttling "Slow 4G" + F5 em qualquer rota autenticada → deve aparecer brevemente "Carregando…" e/ou "Carregando perfil…" **antes** do app bar surgir. **Nunca** ver app bar com chip de usuário vazio ou `<main>` em branco. Se o app bar aparece imediatamente sem nenhuma das mensagens de loading, a escada `{#if}…{:else if}…{:else}` foi achatada — voltar e consertar.
  - **Material Symbols KB-not-MB:** DevTools Network panel filtrado por `fonts.gstatic.com` ou `fonts.googleapis.com` → verificar que o request da Material Symbols Outlined tem **tamanho da ordem de dezenas/centenas de KB**, não MB. Se o subset `text=` falhar silenciosamente (causa: ligature name não reconhecido pelo subsetter, ou parâmetro mal-formado), o request volta a ser o arquivo full (~10 MB) sem erro de console. KB-sized confirma que o subset funcionou.
  - **PII em erros do backend** (Architect.md Risk #13): inspecionar manualmente as mensagens que o backend pt-BR retorna para confirmar que nenhuma carrega informação sensível (UID exposto, e-mail, etc.) — se houver, abrir issue de saneamento (fora do escopo desta feature, mas digno de registro).
  
  Done quando todos os checks automatizados passam e o smoke manual confirma os pontos acima.
