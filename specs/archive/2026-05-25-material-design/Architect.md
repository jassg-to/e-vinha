# Architect: Material Design Overhaul

> Phase 2 — Design decisions. Approved before coding begins.
> Implementation checklist is in tasks.md.

## Approach

**Estratégia geral.** A feature é puramente frontend e composta de três blocos relativamente ortogonais que podem ser desenvolvidos em ondas: (a) **toolchain** — subir Svelte 5 e instalar `m3-svelte`; (b) **plataforma visual** — tokens M3, fonts, anti-FOUC, store de tema, store de snackbar, componentes compartilhados (app bar, nav drawer, snackbar host); (c) **migração das 7 telas** — cada `+page.svelte` consome a plataforma. Esta ordem é obrigatória: nenhuma tela pode migrar antes da plataforma existir, e a plataforma não compila antes do Svelte 5.

**Svelte 5 com runes em todo o código.** O projeto é pequeno o suficiente (7 `+page.svelte` + 4 `+layout.svelte`) para migrar tudo de uma vez, e a feature já está abrindo o repo para refatoração visual ampla — agrupar a virada de sintaxe aqui evita um segundo "PR de migração" depois. Decisão: **todos** os componentes — existentes e novos — usam sintaxe runes. Conversões obrigatórias:
- `export let foo` → `let { foo } = $props()`
- `let x = ...` (mutável reativo) → `let x = $state(...)`
- `$: derived = expr` → `let derived = $derived(expr)`
- `$: if (cond) { goto(...) }` → `$effect(() => { if (cond) goto(...) })`
- `on:click={handler}` → `onclick={handler}` (novo formato Svelte 5)
- `<slot/>` → `{@render children?.()}` com `let { children } = $props()`

**Cuidado nos guards reativos** (`(app)/+layout.svelte`, sublayouts `admin`/`almoco`/`atendimento`): o `$:` block atual está guardado por `if (browser)`. A versão `$effect` precisa manter esse guard explicitamente. Svelte 5 não roda `$effect` em SSR, mas o `vite build` shell pre-render ainda passa pelo módulo e pode tropeçar em outras chamadas — mantemos a regra do CLAUDE.md ("`if (browser)` em torno de todo `goto()` em bloco reativo") sem revogá-la nesta feature.

Stores TypeScript (`auth.ts`, `userDoc.ts`, `theme.ts`, `snackbar.ts`) continuam usando `writable`/`derived` do `svelte/store` — runes são sintaxe `.svelte`/`.svelte.ts`-only e não trocar `.ts` para `.svelte.ts` preserva os testes existentes intactos. Sem mudança de paradigma ali.

**m3-svelte como fonte canônica de componentes.** Buttons (filled, tonal, outlined, text, icon), text fields, select / dropdown menu, checkbox, card, data table, dialog, snackbar (componente visual), progress indicator (linear + circular), navigation drawer, navigation rail, top app bar. Quando um componente faltar (ex.: tabela responsiva combinada com cards no mobile), compomos usando primitivos da lib + tokens M3 — sem reinventar componentes que a lib já oferece.

**SSR-shell safety.** `vite build` renderiza componentes em Node para gerar o shell estático (`adapter-static` com `fallback: 'index.html'`). Risco: `m3-svelte` pode importar APIs do DOM em top-level. Mitigação preventiva: o app bar, o nav drawer e o snackbar host — que dependem de `localStorage`, `matchMedia`, `document` — só renderizam dentro de `{#if browser}` no `(app)/+layout.svelte` e no `+layout.svelte` raiz, ou são importados via `onMount`. Se o build quebrar mesmo assim, isolamos os imports de M3 atrás de `if (browser)` ou dynamic `import()` dentro de `onMount`. O Critic deve forçar uma execução de `vite build` antes de aprovar.

**Tema (claro/escuro) sem FOUC.** Três peças:
1. Script inline no `<head>` de `app.html` lê `localStorage["evinha:theme"]` (chave fixa) e, na ausência dele, `window.matchMedia('(prefers-color-scheme: dark)').matches`. Aplica `data-theme="dark"` ou `data-theme="light"` no `<html>` **antes** do primeiro paint. O script é curto e roda síncrono.
2. `lib/stores/theme.ts` — store `themeStore` com `subscribe`, `toggle()`, `setTheme(t)`. Em cada `set`, escreve no `localStorage` e aplica `data-theme` ao `documentElement`. O store inicializa lendo do DOM (o script inline já decidiu) — não duplica lógica de detecção.
3. CSS tokens M3 em `lib/styles/tokens.css` exportam vars (`--md-sys-color-primary`, etc.) condicionadas por `:root[data-theme="light"]` e `:root[data-theme="dark"]`. `m3-svelte` consome os tokens M3 padrão automaticamente; caso a lib use nomes diferentes, mapeamos no mesmo arquivo.

**Snackbar queue (M3-strict, 1 visível).** Store `lib/stores/snackbar.ts` mantém duas estruturas: `current` (snackbar visível ou null) e `queue` (até 4 aguardando — 5 totais com o visível). Cada item tem `{ id, text, severity, count, expiresAt }`. API pública:
- `show({ text, severity })` — passos:
  1. **Deduplicação visível.** Se `current` tem `text+severity` igual → incrementa `current.count`, reseta `expiresAt` **e** reinicia o timer do auto-close. Sair.
  2. **Deduplicação na fila.** Se algum item em `queue` tem `text+severity` igual → incrementa `item.count`, reseta `item.expiresAt` (não há timer ativo para itens na fila — só atualiza estado). Sair.
  3. **Overflow check.** Se não há `current` (fila vazia + nada visível) → promove o novo item para `current` e arma timer. Se há `current` e `queue.length < 4` → empilha no fim. Se há `current` e `queue.length === 4` → **descarta `queue[0]`** (item mais antigo aguardando, o próximo que seria mostrado) e empilha o novo no fim. `current` **nunca** é descartado por overflow.
- Política de eviction: **drop-oldest-in-queue** (FIFO eviction). Justificativa: mensagens mais novas refletem o estado atual do sistema; mensagens antigas que ninguém viu provavelmente já estão obsoletas. Alinhado com o padrão das libs modernas de toast (notistack, sonner, react-hot-toast).
- Timer auto-fecha o `current` no timeout M3 padrão. Vamos com **5 s flat** (M3 recomenda 4 s para body curto / 6 s com ação; revisar se UX justificar diferente).
- `dismiss(id)` — fecha manualmente; promove próximo da fila se houver.
- `clear()` — usado em logout. Limpa `current` (cancela timer) e zera `queue`.

O componente `SnackbarHost.svelte` se inscreve em `current` e renderiza o snackbar M3 da lib quando `current !== null`. Host fica no `+layout.svelte` raiz (acima de `(app)/`) para também cobrir `/login`.

**Top app bar e navegação.** App bar fica em `(app)/+layout.svelte` (não no raiz) — `/login` não tem app bar, conforme Behaviour. Composição da app bar:
- Esquerda: ícone de menu (abre nav drawer modal) — só renderizado quando o usuário **tem** destinos disponíveis (i.e., não-`waiting`).
- Centro/headline: "e-vinha".
- Direita: `<ThemeToggle/>` + chip/avatar do usuário + ícone de logout.

Decisão de padrão de navegação: **modal navigation drawer único** em todos os breakpoints, acionado pelo ícone de menu no app bar. Justificativa atualizada (o sistema vai crescer para 8-12 destinos no longo prazo, conforme as atividades do JASSG forem adicionadas):

- **Drawer modal escala bem até 12+ itens** — é o padrão M3 explicitamente desenhado para listas longas de destinos, com suporte canônico a **section headers** (M3 "navigation drawer dividers") e a **expandable items / submenus** (nested destinations). Quando chegarmos em 8 itens, agrupamos por área (ex.: "Atividades" → almoço, atendimento, evangelização, etc.; "Administração" → admin, auditoria, relatórios).
- **Navigation bar inferior** é mobile-only e limitada a 3-5 destinos top-level — quebra em qualquer cenário onde o sistema cresce além disso. Descartada.
- **Navigation rail** funciona em desktop, mas é também limitada a 3-7 destinos e exige um padrão diferente em mobile (drawer modal de qualquer jeito). Manter os dois caminhos dobra a superfície de teste sem ganho real.

Implicação para o componente: `NavDrawer.svelte` recebe destinos como **lista ou estrutura agrupada** desde o primeiro dia — modelo de dado é `Array<NavSection>` onde `NavSection = { header?: string; items: NavItem[] }` e `NavItem = { href, label, icon, children? }`. Hoje (MVP) preenchemos uma única section sem header com os 4 itens; quando crescer para 8-12, basta adicionar sections e/ou `children`. O componente já lida com essa forma desde a primeira versão.

Trabalhador em `/espera` não vê o ícone de menu — só título + tema + logout, conforme Behaviour. (Verificação na app bar: se a lista de destinos filtrada por papel é vazia, esconde o ícone de menu.)

Login tem seu próprio `<ThemeToggle/>` posicionado no topo direito da tela (fora do app bar, que não existe ali).

**Tabela admin / auditoria responsiva.** Usar `@media (max-width: 599px)` para alternar entre `<DataTable>` (M3, desktop) e `<div class="card-list">` empilhado (mobile). Não há lógica JavaScript de breakpoint — é puro CSS no componente da página, com duas árvores renderizadas e apenas uma visível por vez (`display: none` controlado por media query). Como o número de usuários é pequeno (~5-50 dataset), o overhead de árvore dupla é irrelevante. **Adiamos virtualização** (mencionada em Open Questions) — não é necessária neste dataset; vira follow-up se a lista crescer.

**Fonts e ícones (alvo Moto G4-class).**
- **Roboto Flex via Google Fonts** (variable font) é a escolha default da M3. Em dispositivos antigos consome ~3 MB de RAM a mais que Roboto estático, e o parse é mais caro. **Decisão:** começar com **Roboto estático** (`@fontsource/roboto`, pesos 400/500/700) bundled em vez de Roboto Flex via CDN. Razão: o constraint real do projeto é runtime em hardware velho; ganhamos memória e eliminamos round-trip CDN. Trade-off aceito: visual M3 é ligeiramente diferente sem axes variáveis, mas indistinguível para o usuário final.
- **Material Symbols Outlined** via Google Fonts CDN (não há solução boa bundled hoje; a fonte variável de symbols tem ~10 MB). Subset via parâmetro de query `text=` na URL do CDN incluindo só os ícones que usamos (~10-15 nomes). Cai a fonte para algumas dezenas de KB.
- Toggle de `prefers-reduced-motion` no nível CSS para neutralizar ripple effects do M3 em dispositivos lentos — adicionamos a media query em `global.css`.

**Skills e convenções de agente — saem do estado stub.** Como esta feature **é** a migração Svelte 4 → 5 que `.claude/skills/frontend-component/SKILL.md` e a seção frontend de `.claude/skills/testing-specialist/SKILL.md` estavam explicitamente aguardando (os dois arquivos hoje carregam aviso de STUB redirecionando para `frontend-svelte.md`), elas precisam sair do stub ao final desta feature. Conteúdo:

- **`frontend-component/SKILL.md`** — passa a conter templates concretos para esta base: esqueleto de página com `$props`/`$state`/`$derived`, guard reativo com `$effect` + `if (browser)`, slots via `{@render children?.()}`, `onclick` (não `on:click`), import de `m3-svelte` (com nota de SSR-shell safety), helpers `snackbar.show()` / `themeStore.toggle()`, sequência canônica do logout via `AppBar`, e o **padrão "casca fina"** introduzido aqui (lógica testável vive em `.ts` — `admin.ts`, `nav.ts`; componentes só renderizam + chamam stores).
- **`testing-specialist/SKILL.md` (seção frontend)** — substitui o "Vitest (STUB)" por conteúdo concreto: padrão de teste de função pura (preferido, sem mocks), padrão de teste de store com `vi.useFakeTimers()` (necessário para o snackbar — auto-close, reset de timer em dedup), `vi.hoisted` para mocks que precedem o import (incluindo `$lib/stores/snackbar` que vira mock obrigatório novo a partir desta feature, porque `userDoc.ts` e `api.ts` passam a importar dele), e o anti-padrão registrado de testar `.svelte` com `m3-svelte` em jsdom (justifica a exclusão de `src/lib/components/**` no coverage).

A convenção [.claude/conventions/frontend-svelte.md](.claude/conventions/frontend-svelte.md) carrega exemplos `$:` Svelte 4 que ficam dissonantes após a migração. Os snippets de código viram `$effect`/`$derived`, mas as **três regras arquiteturais** (guard bidirecional para trabalhador, `if (browser)` permanente porque o shell de `vite build` continua executando componentes em Node, ordem do logout `unsubscribeUserDoc` → `signOut` → `goto`) **não mudam** — isso é renumeração de sintaxe, não revisão de invariantes. Critic deve confirmar que os três pontos sobreviveram à edição.

Constraint de ordenação: estes três arquivos só ganham conteúdo final **depois** que todas as migrações de página passarem por Critic e estiverem estáveis. Antes disso, qualquer template documentaria uma forma que ainda pode mudar.

**Onde mora cada peça.**

```
frontend/src/
├── app.html                              MOD: script inline anti-FOUC + <link> Material Symbols + meta theme-color
├── lib/
│   ├── styles/
│   │   ├── tokens.css                    NEW: M3 sys-color vars por [data-theme]
│   │   └── global.css                    NEW: body, font-family Roboto, reduced-motion
│   ├── stores/
│   │   ├── theme.ts                      NEW: themeStore com toggle + persist
│   │   ├── theme.test.ts                 NEW: tests
│   │   ├── snackbar.ts                   NEW: queue + dedup + overflow + 1-visible
│   │   └── snackbar.test.ts              NEW: tests
│   ├── components/
│   │   ├── AppBar.svelte                 NEW: top app bar persistente
│   │   ├── NavDrawer.svelte              NEW: modal drawer agrupável (sections + submenus)
│   │   ├── ThemeToggle.svelte            NEW: icon button toggle de tema
│   │   ├── SnackbarHost.svelte           NEW: renderiza current do snackbarStore
│   │   ├── AdminUserRow.svelte           NEW: linha de tabela do admin (desktop)
│   │   ├── AdminUserCard.svelte          NEW: card empilhado do admin (mobile)
│   │   └── AuditEntryCard.svelte         NEW: card empilhado de auditoria (mobile)
│   ├── nav.ts                            NEW: tipos NavSection/NavItem + buildNavSections()
│   ├── nav.test.ts                       NEW: tests da filtragem por papel
│   ├── admin.ts                          NEW: funções puras de permissão (canEditModule, etc.)
│   └── admin.test.ts                     NEW: tests da lógica de permissão
└── routes/
    ├── +layout.svelte                    MOD: importa tokens + global.css, monta SnackbarHost
    ├── login/+page.svelte                MOD: layout centralizado M3 + snackbar
    └── (app)/
        ├── +layout.svelte                MOD: AppBar + NavDrawer + main
        ├── +page.svelte                  MOD: cards M3
        ├── espera/+page.svelte           MOD: filled tonal button + progress
        ├── admin/+page.svelte            MOD: select/checkbox M3, tabela ↔ cards
        ├── admin/auditoria/+page.svelte  MOD: text fields + button M3, tabela ↔ cards
        ├── almoco/+page.svelte           MOD: typography + button M3
        └── atendimento/+page.svelte      MOD: typography + button M3

.claude/
├── conventions/
│   └── frontend-svelte.md               MOD: exemplos $:/export let → runes; invariantes intactos
└── skills/
    ├── frontend-component/SKILL.md      MOD: STUB → templates Svelte 5 runes + m3-svelte + casca fina
    └── testing-specialist/SKILL.md      MOD: seção frontend STUB → templates Vitest com runes/mocks
```

## API Contract

| Method | Route | Request body | Response | Auth required |
|--------|-------|--------------|----------|---------------|
| — | — | — | — | — |

**Nenhuma mudança de API.** Feature puramente frontend; backend, contratos e payloads inalterados.

## Data Model Changes

**No schema changes.**

A preferência de tema é armazenada exclusivamente em `localStorage["evinha:theme"]` no cliente. Não tocamos no documento `users/{uid}` no Firestore.

## Files to Create

| File | Purpose |
|------|---------|
| `frontend/src/lib/styles/tokens.css` | M3 sys-color tokens por `[data-theme="light"]` / `[data-theme="dark"]`. Mapeamento adicional se `m3-svelte` exigir nomes diferentes dos padrão M3. |
| `frontend/src/lib/styles/global.css` | Reset minimal, `font-family: 'Roboto', sans-serif`, `color-scheme`, `prefers-reduced-motion` neutralizando animações. |
| `frontend/src/lib/stores/theme.ts` | `themeStore` (`'light' \| 'dark'`), `toggle()`, `setTheme()`, persistência em `localStorage`, sincronização com `documentElement.dataset.theme`. |
| `frontend/src/lib/stores/theme.test.ts` | Inicializa do DOM, persiste após `toggle`, fallback `prefers-color-scheme` quando localStorage vazio. |
| `frontend/src/lib/stores/snackbar.ts` | Queue store: `show()`, `dismiss()`, `clear()`, deduplicação bump+counter, overflow drop-oldest-in-queue (descarta `queue[0]`), 1 visível, auto-fecho 5 s. |
| `frontend/src/lib/stores/snackbar.test.ts` | Enqueue → visível; dedup incrementa counter e reseta timer; 6ª distinta descarta `queue[0]` (oldest queued); dismiss promove próximo; clear esvazia. |
| `frontend/src/lib/components/AppBar.svelte` | Top app bar M3 persistente nas rotas autenticadas. Slots: menu (condicional), title, theme toggle, user chip, logout. |
| `frontend/src/lib/components/NavDrawer.svelte` | Modal drawer M3. Recebe `open` (bindable) + `sections: NavSection[]`. Estrutura `NavSection = { header?: string; items: NavItem[] }` e `NavItem = { href, label, icon, children? }` — suporta agrupamento e submenus desde o primeiro dia (preparado para crescer de 4 → 12 destinos). MVP usa uma única section sem header. |
| `frontend/src/lib/nav.ts` | Define os tipos `NavSection` e `NavItem`, e a função `buildNavSections(userDoc): NavSection[]` que filtra destinos por papel. Mantém a lógica de filtragem fora do componente para facilitar teste e expansão futura. |
| `frontend/src/lib/nav.test.ts` | Tests da `buildNavSections`: admin vê todos os destinos; delegador vê apenas onde tem `roles[modulo]`; trabalhador-com-roles vê módulos liberados; trabalhador-sem-roles retorna lista vazia (driving o esconde-menu na app bar). |
| `frontend/src/lib/admin.ts` | Funções puras de permissão extraídas dos componentes. MVP: `canEditModule(viewerRole, viewerRoles, module): boolean` (admin pode tudo; delegador só onde tem `roles[modulo]`; trabalhador nunca). Lógica espelha a UI defense-in-depth do CLAUDE.md — fica testável isoladamente em vez de escondida dentro de `AdminUserRow.svelte`. Quando outra função pura de admin aparecer (ex.: `canChangeRole`, `canViewAudit`), agrega aqui. |
| `frontend/src/lib/admin.test.ts` | Tests da `canEditModule`: admin retorna true para qualquer módulo; delegador retorna true só onde `roles[modulo]` está setado; trabalhador retorna false; bordas (roles undefined, módulo inexistente). |
| `frontend/src/lib/components/ThemeToggle.svelte` | Icon button M3 (sun/moon symbol) que chama `themeStore.toggle()`. |
| `frontend/src/lib/components/SnackbarHost.svelte` | Inscreve em `snackbarStore.current`, renderiza snackbar M3 com `×N` quando `count > 1`, botão de dismiss. |
| `frontend/src/lib/components/AdminUserRow.svelte` | Linha de tabela do admin: nome, e-mail, nível, selects de papel/almoço/atendimento. Recebe `user` e callbacks de change. |
| `frontend/src/lib/components/AdminUserCard.svelte` | Versão mobile da linha do admin (card empilhado com pares label/valor + inputs). |
| `frontend/src/lib/components/AuditEntryCard.svelte` | Versão mobile da linha de auditoria. |

## Files to Modify

| File | Change |
|------|--------|
| `frontend/package.json` | Adiciona `svelte@^5` (devDep), `m3-svelte@latest` (dep), `@fontsource/roboto` (dep). Atualiza `@sveltejs/vite-plugin-svelte`, `svelte-check`, `eslint-plugin-svelte`, `prettier-plugin-svelte` para versões compatíveis com Svelte 5. |
| `frontend/svelte.config.js` | Nenhuma flag de compatibility necessária (modo misto). Adiciona `preprocess` para CSS já é o default; sem mudanças funcionais. |
| `frontend/tsconfig.json` | Sem mudança esperada — Svelte 5 + svelte-check usam o mesmo tsconfig. Se `svelte-check` exigir, atualizar `"moduleResolution": "bundler"`. |
| `frontend/eslint.config.js` | Atualizar para versão de `eslint-plugin-svelte` compatível com Svelte 5 (sintaxe igual; só version bump). |
| `frontend/.prettierignore` | Nenhuma mudança esperada. Se `m3-svelte` gerar artefatos novos no `node_modules`, já cobertos. |
| `frontend/vite.config.ts` | (a) Adicionar `src/lib/components/**` à lista `coverage.exclude`. Política: componentes ficam **casca fina** (apenas layout + binding de props + chamadas a stores). **Toda lógica testável é extraída para módulos `.ts` em `$lib/`** (`admin.ts`, `nav.ts`, `format.ts` quando necessário) e tem seu próprio test. Isso evita flakiness de render em jsdom com `m3-svelte` e mantém o threshold 70% honesto sobre o que importa (stores + funções puras + api + nav + admin logic). Follow-up: estabelecer padrão de smoke render se algum componente precisar de teste de integração no futuro. (b) Se SSR shell quebrar com `m3-svelte`, adicionar `ssr: { noExternal: ['m3-svelte'] }`. |
| `frontend/src/app.html` | (a) `<link>` para Material Symbols Outlined no Google Fonts com `text=` subset; (b) `<script>` inline síncrono no `<head>` que decide `data-theme` antes do primeiro paint; (c) `<meta name="theme-color">` para color-scheme do browser chrome. |
| `frontend/src/routes/+layout.svelte` | Migra para runes; importa `$lib/styles/tokens.css` e `$lib/styles/global.css`; renderiza `<SnackbarHost/>` + `{@render children?.()}`. |
| `frontend/src/routes/(app)/+layout.svelte` | Migra para runes (`$state`, `$derived`, `$effect` substituindo `$:`); embrulha `{@render children?.()}` em `<AppBar/> + <NavDrawer/> + <main>`. Preserva `if (browser)` guard em torno do `goto()`. |
| `frontend/src/routes/(app)/admin/+layout.svelte` | Migra para runes; `$effect` com `if (browser)` para o guard de papel. |
| `frontend/src/routes/(app)/almoco/+layout.svelte` | Idem `admin/+layout.svelte`. |
| `frontend/src/routes/(app)/atendimento/+layout.svelte` | Idem. |
| `frontend/src/routes/login/+page.svelte` | Runes + layout centralizado M3, headline M3 "e-vinha", filled button "Entrar com Google" com ícone, `<CircularProgress/>` inline durante loading. Substituir `<p class="error">` por `snackbar.show({...})`. `<ThemeToggle/>` absolute top-right. |
| `frontend/src/routes/(app)/+page.svelte` | Runes + saudação "Olá, {nome}" em typography M3; grid de `<Card>` clicáveis com ícone Material Symbols + título por módulo. Remove botão "Sair" (já está no app bar). |
| `frontend/src/routes/(app)/espera/+page.svelte` | Runes + layout centralizado, body M3, `<FilledTonalButton>` "Atualizar" com progress indicator inline durante `handleRefresh`. |
| `frontend/src/routes/(app)/admin/+page.svelte` | Runes + `<select>` → `<Select>`/`<DropdownMenu>` M3; `<input type=checkbox>` → `<Checkbox>` M3; `<a>` para auditoria → `<TextButton>`. Estrutura dual table/cards via media query. Erro vai pro snackbar. |
| `frontend/src/routes/(app)/admin/auditoria/+page.svelte` | Runes + `<input>` → `<TextField>` M3; botão `<FilledButton>`; tabela ↔ cards via media query; erro vai pro snackbar. |
| `frontend/src/routes/(app)/almoco/+page.svelte` | Runes + body/typography M3, `<TextButton>` "Voltar ao hub". |
| `frontend/src/routes/(app)/atendimento/+page.svelte` | Idem almoço. |
| `frontend/src/lib/stores/userDoc.ts` | Adicionar chamada a `snackbar.clear()` em `unsubscribeUserDoc()` para limpar mensagens residuais em logout. |
| `frontend/src/lib/api.ts` | Substituir `goto("/login")` no 401 por: continua redirecionando + `snackbar.show({ text: "Sessão expirada. Faça login novamente.", severity: "error" })`. Mantém contrato de throw. |
| `.claude/conventions/frontend-svelte.md` | Modernizar snippets de código: `$: if (browser) { goto(...) }` → `$effect(() => { if (browser) goto(...) })`; `$: derived = expr` → `$derived(expr)`; `export let foo` → `let { foo } = $props()`. **Não alterar** as três regras arquiteturais (guard bidirecional, `if (browser)` permanente, ordem do logout). Atualizar a explicação do "por que `if (browser)` continua necessário" para mencionar que Svelte 5 não roda `$effect` em SSR mas o shell de `vite build` ainda passa pelo módulo. |
| `.claude/skills/frontend-component/SKILL.md` | Reescrever do STUB para conteúdo final. Cobre: esqueleto `+page.svelte` com runes; slots `{@render children?.()}`; `onclick` (Svelte 5) vs `on:click` (proibido); guard reativo `$effect` + `if (browser)`; consumo de stores `writable` (continuam iguais — não migrar `.ts` para `.svelte.ts`); helpers da plataforma M3 (`snackbar.show`, `themeStore.toggle`); padrão de import `m3-svelte` com nota de SSR-shell safety; padrão "casca fina" + porquê de `src/lib/components/**` fora do coverage. Linkar para `testing-specialist/SKILL.md` e `frontend-svelte.md`. |
| `.claude/skills/testing-specialist/SKILL.md` | Substituir a seção "Frontend — Vitest (STUB)" + bloco "A fazer quando o upgrade Svelte 5 landar" por conteúdo concreto: comandos, link para config canônica em `conventions/testing.md`, template de teste de função pura (preferido — `admin.ts`/`nav.ts`), template de teste de store com `vi.useFakeTimers()` para snackbar (auto-close + dedup reset), `vi.hoisted` para mocks pré-import com **mock de `$lib/stores/snackbar` agora obrigatório** (porque `userDoc.ts` e `api.ts` passam a importar dele), justificativa registrada da exclusão de `src/lib/components/**` no coverage e anti-padrão de render `.svelte` em jsdom com `m3-svelte`. Remover os avisos "stub". |

## Dependencies Between Steps

> Conceitualmente nomeado por fase para evitar drift quando o numeramento de `tasks.md` mudar. A numeração real e a contagem total ficam em `tasks.md`.

A ordem rígida vem do fato de que **Svelte 5** é peer dependency de `m3-svelte`, e tudo depende de tokens / stores / componentes de plataforma antes das telas.

- **Toolchain — Svelte 5 bump → m3-svelte/fonts install → vite build verify.** Três steps sequenciais. Bump de Svelte 5 vem isolado primeiro para que qualquer regressão na toolchain seja detectada antes de introduzir dependências novas. M3-svelte só compila depois.
- **Plataforma — estilos / fontes / app.html** (`tokens.css`, `global.css`, `app.html`) podem rodar em paralelo após toolchain. Tocam arquivos distintos.
- **Plataforma — stores** (`theme.ts`, `snackbar.ts`, `nav.ts`) precedem seus testes correspondentes e os componentes que os consomem (`ThemeToggle`, `SnackbarHost`, `NavDrawer`, `AppBar`).
- **Plataforma — componentes compartilhados** (`ThemeToggle`, `SnackbarHost`, `NavDrawer`, `AppBar`, `AdminUserRow/Card`, `AuditEntryCard`) precedem qualquer migração de layout/página que os use.
- **Migrações — `+layout.svelte` raiz** precede **`(app)/+layout.svelte`**.
- **Migração `(app)/+layout.svelte`** precede TODAS as migrações de página em `(app)/`.
- **Migrações de página** (`login`, hub, `espera`, `admin`, `admin/auditoria`, `almoco`, `atendimento`) são independentes entre si — paralelizáveis.
- **Integrações pontuais** (`userDoc.ts`, `api.ts`) são independentes das migrações; podem rodar em paralelo a elas.
- **Documentação técnica de agente** (`frontend-svelte.md`, `frontend-component/SKILL.md`, `testing-specialist/SKILL.md`) vem **após** todas as migrações de página + integrações pontuais estarem estáveis. Razão: estes arquivos documentam padrões a partir do código real; antes da estabilização, qualquer template arrisca documentar uma forma que ainda vai mudar. Os três arquivos são independentes entre si — paralelizáveis dentro dessa etapa.
- **Verificação final** (build + suite + smoke manual) é o gate de fechamento — só faz sentido depois de tudo migrado **e** depois das skills/convenção atualizadas (para o smoke acidentalmente referenciar padrões da nova doc).

## Parallelisation Opportunities

- **Estilos / fontes / app.html em paralelo** após toolchain: tocam arquivos distintos (`app.html`, `tokens.css`, `global.css`).
- **Migrações de página em paralelo** (uma por arquivo `+page.svelte`).
- **`snackbar.test.ts` e `theme.test.ts` e `nav.test.ts`** em paralelo após seus stores existirem.
- **Integrações pontuais** (`userDoc.ts`, `api.ts`) em paralelo com migrações de página.
- **Documentação técnica de agente** — `frontend-svelte.md`, `frontend-component/SKILL.md` e `testing-specialist/SKILL.md` em paralelo entre si (arquivos distintos), mas todas **após** estabilização do código de aplicação.

**File locks declarados:**
- `package.json` é tocado nos dois steps de toolchain (Svelte 5 bump + m3-svelte/fonts install). **Sequenciar** explicitamente.
- `vite.config.ts` é tocado nos steps de toolchain (se `ssr.noExternal` precisar) e na configuração de coverage. **Sequenciar**.
- `+layout.svelte` raiz é único.
- `(app)/+layout.svelte` é único.
- `app.html` é único.

## Risks & Open Questions

1. **SSR-shell pode quebrar.** Se `m3-svelte` importar `window` / `document` em top-level de algum subpath, `vite build` falha. **Plano de contenção:** adicionar `ssr.noExternal: ['m3-svelte']` no `vite.config.ts` para forçar Vite a processar o bundle, e/ou embrulhar imports em `if (browser)` / `onMount` nos componentes da `lib/components/`. **Critic deve rodar `vite build`** antes de aprovar o plano.

2. **Svelte 5 + libs do ecossistema.** `@sveltejs/vite-plugin-svelte`, `svelte-check`, `eslint-plugin-svelte`, `prettier-plugin-svelte` precisam todas estar em versões compatíveis com Svelte 5. Risco de version pin doloroso. **Mitigação:** Step 1 inclui validar `npm install` + `npm run check` + `npm run lint` antes de seguir.

3. **Testes existentes podem quebrar com Svelte 5.** `auth.test.ts`, `api.test.ts`, `userDoc.test.ts` não importam componentes — só stores e funções TS — então devem passar sem mudança. **Mitigação:** rodar `npm test` no fim do Step 2 para confirmar antes de progredir.

4. **m3-svelte nome de componente / API divergente do esperado.** Os nomes (`<FilledButton>`, `<DropdownMenu>`, etc.) usados nesta spec são suposições baseadas em convenções M3. A API real da lib pode ter nomes diferentes (ex.: `<Button variant="filled">`). **Decisão:** Coder consulta a doc da `m3-svelte` no **início da camada "Plataforma — Componentes compartilhados" (primeiros usos reais da lib em Steps 16-22)** e mapeia para os nomes corretos antes de continuar; se uma divergência exigir mudança estrutural (ex.: lib não tem snackbar componente, só store) o Coder pausa e escalona ao Architect.

5. **Snackbar — auto-close timeout exato.** Definido como **5 s** flat. Pode ser ajustado se UX justificar (M3 recomenda 4 s curto / 7 s com ação). Não bloqueante.

6. **Snackbar — overflow strategy.** Decidido como **drop-oldest-in-queue (FIFO eviction)**: quando há `current` e `queue.length === 4` e uma 6ª mensagem distinta chega, descarta `queue[0]` (item mais antigo aguardando — o que seria mostrado a seguir) e empilha o novo no fim. `current` nunca é descartado por overflow. Alinhado com o padrão das libs modernas de toast (notistack, sonner, react-hot-toast). Justificativa: mensagens novas refletem o estado atual do sistema; mensagens antigas que ninguém viu provavelmente já estão obsoletas. **Vocabulário canônico:** sempre dizer "drop `queue[0]`" ou "drop oldest queued" — evitar "drop-tail" / "drop-head" porque essas palavras invertem dependendo de quem define head/tail da fila.

7. **Material Symbols subset.** O parâmetro `text=` no Google Fonts CDN só funciona se passarmos a lista de glyphs. Como Material Symbols usa **ligatures** (nome do ícone vira o glyph), o subset por nome de ícone funciona. Verificar empiricamente que o subset não regrida ícones que não previmos.

8. **Tabela admin com 200 usuários no DOM (sem virtualização).** Em Moto G4 pode ficar levemente lento mas não crashar. Aceitável conforme Constraints. Critic pode pedir virtualização — neste caso, escalonar para follow-up.

9. **Modal nav drawer em desktop.** M3 também aceita modal drawer em desktop quando o sistema tem listas longas / agrupadas (gmail, drive, etc. usam esse padrão em desktop). A escolha aqui é deliberada e escala para 8-12 destinos com section headers e submenus. Não é não-canônico — é o caminho M3 quando "destino" inclui agrupamento. Risco residual: visualmente menos "rico" em desktop que um permanent drawer; trocável em follow-up se a UX justificar.

10. **Login com ThemeToggle fora do app bar.** Posição absoluta top-right pode conflitar com viewport mobile pequeno. Verificar manualmente.

11. **Migração Svelte 4 → 5 sintaxe.** Conversão `export let`/`$:` → runes e `on:event` → `onevent` em 11 arquivos `.svelte`. Risco de regressão em reatividade sutil (especialmente nos guards `(app)/+layout.svelte` que dependem da timing do `derived` + `goto`). **Mitigação:** cada migração de página é um step atômico; rodar `npm run check` + `npm test` + smoke manual depois de cada layout convertido. Se um caso reativo quebrar, isolar antes de seguir para a próxima página.

12. **401 path não limpa estado de auth.** [frontend/src/lib/api.ts:29-31](frontend/src/lib/api.ts#L29-L31) hoje faz `goto('/login')` no 401 sem chamar `unsubscribeUserDoc()` ou `signOut()`. O listener Firestore continua tickando contra token stale até o próximo refresh de aba. Esta feature **adiciona snackbar** ao 401 mas **não corrige a limpeza**: pre-existing gap, não-regressão. Follow-up registrado para limpar `unsubscribe + signOut` no caminho 401 quando virar visível em prod.

13. **Erros do backend propagam strings cruas no snackbar.** `snackbar.show({ text: (err as Error).message })` em admin/auditoria reusa o `error` retornado pela API. Pre-existing — não-regressão. Mas com a deduplicação ativa, erros idênticos colapsam em `×N`, o que torna mais visível qualquer string sensível que o backend coloque na resposta. Validar no Step 33 que nenhum erro pt-BR retornado pelo backend contém PII.

## Architect Checklist

- [x] Approach fits existing SvelteKit + adapter-static SPA pattern (sem SSR runtime; só shell pre-render)
- [x] API contract defined before any code — N/A (no backend changes), state explícito
- [x] Schema changes identified — none (tema em `localStorage`, não em Firestore)
- [x] Auth e ownership inalterados (zero mudança em `firebase.ts`, `api.ts` exceto cosmética 401-toast, stores de auth)
- [x] `if (browser)` guards preservados em todos os `goto()` dentro de `$:` (regras de CLAUDE.md)
- [x] No step requires modifying multiple unrelated files — cada step é atômico
- [x] Parallelisation opportunities and file locks declared
- [x] SSR-shell risk identificado e plano de mitigação documentado
- [x] Theme persistence + FOUC mitigation desenhada (script inline + store + tokens condicionados)
- [x] Snackbar queue semantics especificada (dedup, overflow, 1-visível)
- [x] Mobile-first preserved; data table tem caminho mobile (cards)
- [x] Constraint de hardware ~10 anos endereçado (Roboto estático, Material Symbols subsetted, reduced-motion CSS)
- [x] Existing tests (api/auth/userDoc) inalterados em comportamento; Svelte 5 não impacta stores TS
- [x] Skills `frontend-component` e `testing-specialist` saem do estado STUB nesta feature, refletindo padrões reais estabelecidos durante a migração
- [x] Convenção `frontend-svelte.md` tem seus snippets `$:`/`export let` atualizados sem revisão dos invariantes arquiteturais (guard bidirecional, `if (browser)` permanente, ordem do logout)
