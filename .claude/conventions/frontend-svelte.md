# Frontend SvelteKit — Convenções

> Convenções estáveis de frontend SvelteKit + TypeScript. Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável) + convenções gerais. Histórico: AD-017 → AD-020.

## 1. Estrutura de rotas

```
src/
├── lib/
│   ├── firebase.ts               init do JS SDK; conecta emulators se VITE_USE_FIREBASE_EMULATOR=true
│   ├── api.ts                    apiFetch wrapper: injeta Bearer token, trata 401, helpers tipados
│   ├── types.ts                  interfaces TypeScript espelhando types.go do backend
│   └── stores/
│       ├── auth.ts               writable + onAuthStateChanged; expõe refreshToken()
│       └── userDoc.ts            writable + onSnapshot em users/{uid}; expõe unsubscribeUserDoc()
└── routes/
    ├── +layout.svelte            root: inicializa Firebase; sem lógica de guarda
    ├── login/                    fora do (app); única rota não-autenticada
    ├── (app)/
    │   ├── +layout.svelte        guarda central reativa + AppBar
    │   └── <domain>/
    │       ├── +layout.svelte    guarda secundária por papel
    │       └── +page.svelte
    └── (print)/                  grupo irmão de (app): páginas standalone print-focused
        ├── +layout.svelte        guard de auth próprio, SEM AppBar (render gateado até userDoc !== null)
        └── <domain>/
            ├── +layout.svelte    guard de papel espelhando o de (app)/<domain>
            └── +page.svelte      a folha; @media print oculta os controles de tela
```

**Grupo `(print)` — páginas standalone sem chrome (AD-034).** O `(app)/+layout.svelte` renderiza a AppBar para todos os filhos, então uma página de impressão sem navegação não pode viver dentro de `(app)`. O grupo irmão `(print)` tem o seu próprio gate de auth (versão enxuta: render gateado até `userDoc !== null`, `if (browser)` no `goto` reativo, sem escape-hatch e sem redirect de `/espera`) e espelha o guard de papel em `(print)/<domain>/+layout.svelte`. Três fatos que tornam o padrão viável:

- **`authStore`/`userDocStore` são singletons module-level** (iniciam o listener no import, não em `(app)/+layout`). O grupo `(print)` herda a subscription só por importar as stores — sem reconfiguração, sem janela em que a página aparece antes do perfil resolver.
- **Route groups coexistem por leaf path distinto.** `(print)/almoco/folha-takeout` resolve para `/almoco/folha-takeout` (grupos não aparecem na URL) e não colide com `(app)/almoco/*`. Confirmar no `npm run build` (sem rota ambígua). `adapter-static` permanente (§2): o fallback SPA torna a rota alcançável sem `+layout.ts` extra.
- **Entradas abrem nova aba via âncora**, não `goto`: `<a target="_blank" rel="noopener">` a partir de clique direto não é bloqueada por popup blocker e é SSR-safe (sem `goto` reativo). Primeiro uso: folha-takeout (`specs/archive/2026-06-14-folha-takeout/`).

## 2. SSR desabilitado (`adapter-static`) — permanente

`svelte.config.js` usa `adapter-static` com `fallback: 'index.html'`. **Não migrar para `adapter-node`** ou similar.

Para desabilitar SSR explicitamente em rotas individuais:
```ts
// +layout.ts ou +page.ts
export const ssr = false;
```

O guard `if (browser)` em `$effect` ainda é necessário mesmo com SSR desabilitado. Svelte 5 não roda `$effect` em SSR, mas `vite build` executa o módulo dos componentes em Node para gerar o shell estático — sem o guard, qualquer chamada a `goto()` quebra o build com "Cannot call goto on the server".

## 3. Guards reativos — `if (browser)` E cobertura bidirecional

Todo `goto()` dentro de `$effect` deve:

```ts
// ✅ correto — guard de ambiente + bidirecional
$effect(() => {
    if (!browser) return;
    if (role === 'trabalhador' && !hasRoles) goto('/espera');
    if (role === 'trabalhador' && hasRoles && $page.url.pathname === '/espera') goto('/');
});

// ❌ errado — sem if (browser) → lança erro em vite build
$effect(() => {
    if (role === 'trabalhador') goto('/espera');
});

// ❌ errado — unidirecional → usuário preso em /espera após receber acesso
$effect(() => {
    if (!browser) return;
    if (role === 'trabalhador' && !hasRoles) goto('/espera');
});
```

Valores reativos usam `$derived` em vez de `$:`:

```ts
// ✅ Svelte 5
let waiting = $derived(role === 'trabalhador' && !hasRoles);

// ❌ Svelte 4 — proibido em código novo
$: waiting = role === 'trabalhador' && !hasRoles;
```

Props chegam via `$props()`:

```ts
// ✅ Svelte 5
let { foo, bar = 'default' } = $props();

// ❌ Svelte 4 — proibido em código novo
export let foo;
export let bar = 'default';
```

Eventos usam atributos planos:

```svelte
<!-- ✅ Svelte 5 -->
<button onclick={handler}>Clique</button>

<!-- ❌ Svelte 4 — proibido em código novo -->
<button on:click={handler}>Clique</button>
```

## 4. Ordem do logout — crítica

```ts
// ✅ ordem correta
unsubscribeUserDoc();   // 1. cancelar listener (evita disparar com doc null);
                        //    também limpa snackbarStore para descartar mensagens residuais
await signOut();        // 2. invalidar sessão Firebase
goto('/login');         // 3. navegar

// ❌ errado — signOut antes de unsubscribe → onSnapshot dispara com documento deletado
await signOut();
unsubscribeUserDoc();
goto('/login');
```

## 5. Defesa em profundidade — UI espelha backend

O backend retorna 403 para ações não autorizadas, mas a UI **também** deve restringir visualmente: desabilitar ou esconder controles que o usuário não pode usar. Confiar só no 403 deixa a UI sugerindo que ações inválidas são possíveis.

## 6. Fallback manual de listener

Botões "Atualizar" em telas de espera devem refrescar **token e dados**:

```ts
// ✅ correto — refreshToken + re-buscar doc
await refreshToken();
await refreshUserDoc();  // ou getDoc() manual

// ❌ insuficiente — só renova auth, não traz dados novos se onSnapshot caiu
await refreshToken();
```

## 7. Padrão de stores

```ts
// ✅ padrão
const { subscribe, set } = writable<T>(initial);
export { subscribe };  // set é privado ao módulo

// Listeners externos no top-level do módulo
let unsubscribeListener: () => void;
onAuthStateChanged(auth, (user) => { set(user); });
```

Exportar apenas `{ subscribe }` (ou objeto wrapper) — `set` privado. `unsubscribeUserDoc()` fica em variável de módulo para ser chamado no logout.

**Stores `.ts` não migram para `.svelte.ts`.** Runes são sintaxe `.svelte` / `.svelte.ts`-only; manter os stores em `.ts` com `writable` preserva os testes existentes (auth, userDoc, api) e o contrato de subscribe que componentes consumem.

## 8. Biblioteca de primitivas UX (mobile-first)

Adicionada na feature `ux-ui-mobile-first` (2026-06-17). Componentes em `src/lib/components/`.

### Alvo tocável

- Mínimo geral: **44px** (`min-height: 44px; min-width: 44px`). Usar `TouchTarget.svelte` quando o filho não controla seu próprio tamanho.
- Controles de incremento/decremento (Cozinha): **48px**.

### Material Symbols — subset obrigatório

A fonte carrega com `&text=<ligatures>` em `frontend/src/app.html`. Ícone novo só renderiza se a ligature estiver nessa lista. `npm run check` passa mesmo faltando — a falha é puramente visual. Regra: **ao adicionar `<span class="material-symbols-outlined">nome</span>`, atualizar o subset no mesmo passo**.

### Tokens — zero hex literal

Cores sempre em `var(--m3c-*)`. Cores derivadas: `color-mix(in srgb, var(--m3c-X) 8%, transparent)`. Para regenerar o `scheme.css` após editar `tokens.css`: `node scripts/gen-scheme.mjs` a partir de `frontend/`. Confirmar "coverage OK" antes de fechar o passo.

### Primitivas disponíveis (use antes de inventar)

| Componente | Props-chave | Quando usar |
|---|---|---|
| `EmptyState` | `icon, title, description?, children?` | Lista vazia ou estado sem dados |
| `LoadingFeedback` | `variant?, label?, size?` | Enquanto aguarda fetch/snapshot |
| `StatusBadge` | `status, label, icon?` | Badge semântico (sucesso/alerta/erro/neutro/info) |
| `NavBack` | `href, label` | Breadcrumb de volta em qualquer rota com pai canônico |
| `TouchTarget` | `children, minSize?` | Wrapper para garantir área mínima tocável |
| `PaymentBadge` | `pago, parcial?, saldo?, total?` | Estado de pagamento de reserva |
| `ReservaCard` | `reserva` | Card completo de reserva (usa PaymentBadge + StatusBadge) |
| `UserRoleControl` | `user, viewerRoles, canEdit, onAlmocoChange, onAtendimentoChange, onGestaoChange` | Seleção de papéis em admin card e row |
| `AuditFilter` | `onFilter` | Filtro de auditoria por nome/ação (sem UID) |
| `WalkinControl` | `label, value, disabled?, onDecrement, onIncrement` | Stepper +/− da Cozinha |

## Cross-references

- Decisões aplicáveis: AD-005, AD-006, AD-007, AD-034 em [specs/STATE.md](../../specs/STATE.md)
- Inventário completo e status: [docs/ux/component-inventory.md](../../docs/ux/component-inventory.md)
- Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável a este domínio) + convenções gerais. Histórico: AD-017 (criação com débito de duplicação) → AD-020 (trim e inversão de canônico).
