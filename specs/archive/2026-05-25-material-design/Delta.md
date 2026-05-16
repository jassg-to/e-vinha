# Delta: Material Design Overhaul

> Specification delta — what changes relative to the current system.
> Brownfield feature: toda tela existente muda visualmente; nenhuma muda funcionalmente.

## ADDED

Requisitos inteiramente novos.

- **Design system Material 3** aplicado a toda a UI autenticada e pública.
- **Top app bar persistente** em todas as rotas dentro de `(app)/`, com identidade do produto, identificação do usuário, toggle de tema e ação de logout.
- **Tema escuro** com toggle manual no app bar; preferência persistida em `localStorage`; fallback inicial em `prefers-color-scheme`.
- **Snackbar Material 3** como canal padrão de mensagens de erro (substitui `<p class="error">`).
- **Progress indicators Material 3** (linear / circular) como canal padrão de estado de loading.
- **Material Symbols** como sistema de ícones.
- **Tipografia Material 3** (Roboto Flex ou Roboto) substituindo defaults do navegador.
- **Adaptação responsiva da tabela do admin / auditoria**: tabela em desktop, cards empilhados em mobile.
- **Script inline em `app.html`** para aplicar tema antes do JS hidratar (anti-FOUC) — novo requisito derivado do dark mode.
- **Dependência `m3-svelte`** no `package.json` do frontend.
- **Upgrade Svelte 4 → 5** no `package.json` e configs derivadas (`svelte.config.js`, `tsconfig.json` se necessário, ajustes em `vite.config.ts`).

## MODIFIED

Requisitos que mudam comportamento existente. Formato: **estado atual** → **novo estado**.

- **Estilização dos componentes em `/login`**: HTML cru com botão nativo → tela centralizada Material 3 com filled button "Entrar com Google", typography display/headline, e snackbar para erros.
- **Hub `/(app)/+page.svelte`**: `<nav class="cards"><a class="card">` → grid de **M3 cards** clicáveis com ícone Material Symbols + título.
- **Tela `/(app)/espera`**: HTML cru → layout centralizado Material 3 com filled tonal button "Atualizar" + progress indicator inline durante refresh.
- **Painel admin `/(app)/admin/+page.svelte`**: `<table>` + `<select>` nativos + `<input type=checkbox>` → **data table M3** (desktop) / cards empilhados (mobile), **dropdown menus M3**, **checkbox M3**.
- **Auditoria `/(app)/admin/auditoria/+page.svelte`**: `<table>` nativa → data table M3 em desktop / cards empilhados em mobile.
- **Telas almoço e atendimento**: HTML cru → primitivos M3 (buttons, text fields, cards conforme conteúdo). Comportamento idêntico.
- **Estado de loading nos botões**: hoje é só `disabled={loading}` + label texto → adiciona progress indicator M3 inline ou no botão.
- **Mensagens de erro**: hoje são `<p class="error">{mensagem}</p>` inline → snackbar M3 dismissível.
- **Layout root `frontend/src/routes/+layout.svelte`**: hoje só importa firebase e renderiza `<slot/>` → continua minimal, mas agora também aplica tema (importa tokens / estilos globais M3, possivelmente registra app bar se for global; ou app bar fica em `(app)/+layout.svelte` — Architect decide).
- **Toolchain Svelte 4 → Svelte 5**: `package.json`, `svelte.config.js`, possivelmente `tsconfig.json`. Componentes existentes migram para runes ou rodam em modo legacy compat.

## REMOVED

Requisitos que não se aplicam mais.

- **CSS classes inline / `<style>` blocks por componente** com estilização ad-hoc (ex.: `.cards`, `.card`, `.error`). Removidos em favor de tokens M3.
- **Elementos HTML nativos sem estilização** como interface primária do usuário (botões `<button>`, selects `<select>`, tabelas `<table>` sem estilo). Substituídos por componentes M3 ou estilizados com tokens M3.
- **Texto inline vermelho como canal de erro** (`<p class="error">`). Substituído por snackbar M3.

---

**Nota:** Esta feature **não remove** nenhuma rota, store, função, hook, listener, regra de permissão ou contrato de API. Tudo isso é preservado integralmente.
