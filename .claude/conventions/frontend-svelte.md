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
│       ├── userDoc.ts            writable + onSnapshot em users/{uid}; expõe refreshUserDoc()/unsubscribeUserDoc()
│       ├── pessoaDoc.ts          writable + onSnapshot encadeado em pessoas/{pessoaId} (P5/D9); expõe refreshPessoaDoc()
│       └── sessao.ts             derivada de userDoc+pessoaDoc: {uid, pessoaId, nome, roles, estado}; superfície única que guards/nav/AppBar consomem (P5)
└── routes/
    ├── +layout.svelte            root: inicializa Firebase; sem lógica de guarda
    ├── login/                    fora do (app); única rota não-autenticada
    ├── (app)/
    │   ├── +layout.svelte        guarda central reativa + AppBar
    │   └── <domain>/
    │       ├── +layout.svelte    guarda secundária por papel
    │       └── +page.svelte
    └── (print)/                  grupo irmão de (app): páginas standalone print-focused
        ├── +layout.svelte        guard de auth próprio, SEM AppBar (render gateado até sessaoStore estado === "pronto")
        └── <domain>/
            ├── +layout.svelte    guard de papel espelhando o de (app)/<domain>
            └── +page.svelte      a folha; @media print oculta os controles de tela
```

**Papéis vêm de `sessaoStore`, não de `userDoc` (P5, `catalogo-pessoas-autorizacao`).** Desde a troca do sujeito de autorização (login → pessoa), `userDoc.ts` deixou de expor `roles` — só perfil do login e `pessoaId`. A fonte de papéis é a cadeia `userDoc` → `pessoaDoc` (listener encadeado, D9) → `sessaoStore` (derivada). `sessaoStore.estado` é explícito (`"carregando" | "pronto" | "sem-pessoa"`) porque, com dois documentos em cadeia, `null` deixou de distinguir "ainda carregando" de "resolvido e vazio" — checar `userDoc !== null` sozinho (padrão pré-P5) reproduz a trava eterna documentada como Quick Task em 2026-05-31. Todo guard reativo, `nav.ts`, `AppBar.svelte` e o gate de `(print)` leem `sessaoStore`, nunca `userDoc.roles` diretamente (o campo não existe mais).

**Listener de `pessoaDoc` não desloga em erro** (diferente de `userDoc.ts`, que desloga por BR-AUTH-006/007): re-resolve a partir do `userDoc` em vez disso. Um desvínculo de login reaponta `pessoaId` e pode gerar um `permission-denied` transitório na `Pessoa` antiga antes do `userDoc` propagar o novo ponteiro — corrida esperada, não sessão inválida.

**Grupo `(print)` — páginas standalone sem chrome (AD-034).** O `(app)/+layout.svelte` renderiza a AppBar para todos os filhos, então uma página de impressão sem navegação não pode viver dentro de `(app)`. O grupo irmão `(print)` tem o seu próprio gate de auth (versão enxuta: render gateado até `sessaoStore` estado `"pronto"`, `if (browser)` no `goto` reativo, sem escape-hatch e sem redirect de `/espera`) e espelha o guard de papel em `(print)/<domain>/+layout.svelte`. Três fatos que tornam o padrão viável:

- **`authStore`/`userDocStore`/`pessoaDocStore`/`sessaoStore` são singletons module-level** (iniciam o listener no import, não em `(app)/+layout`). O grupo `(print)` herda a subscription só por importar as stores — sem reconfiguração, sem janela em que a página aparece antes do perfil resolver.
- **Route groups coexistem por leaf path distinto.** `(print)/almoco/folha-takeout` resolve para `/almoco/folha-takeout` (grupos não aparecem na URL) e não colide com `(app)/almoco/*`. Confirmar no `npm run build` (sem rota ambígua). `adapter-static` permanente (§2): o fallback SPA torna a rota alcançável sem `+layout.ts` extra.
- **Entradas abrem nova aba via âncora**, não `goto`: `<a target="_blank" rel="noopener">` a partir de clique direto não é bloqueada por popup blocker e é SSR-safe (sem `goto` reativo). Primeiro uso: folha-takeout (`specs/archive/2026-06-14-folha-takeout/`).
- **Segundo uso do grupo: relatório financeiro (`(print)/almoco/relatorio-financeiro`, `almoco-relatorio-financeiro`) e primeiro uso de shallow routing no repo.** O seletor de evento chama `replaceState(`?evento=${encodeURIComponent(id)}`, {})` de `$app/navigation` a partir do handler `onchange`. Armadilha: `replaceState` **não atualiza `page.url`** (só `page.state` e o `history`), então o parâmetro de URL é lido **uma vez** no mount e daí em diante o estado local é a fonte da verdade; o Atualizar re-busca o evento em estado, nunca re-deriva de `page.url` (reverteria a escolha). Só chamar de handler: em DEV lança "before router is initialized" se chamado cedo (ex.: `onMount` síncrono) e não roda em SSR/build. Um contador `seq` descarta respostas obsoletas de trocas rápidas.

- **Mesma rota com outro parâmetro reaproveita o componente (`almoco-seletor-evento`).** `goto` de `/eventos/A/reservas` para `/eventos/B/reservas` não remonta a página: o `onMount` não roda de novo e um `const eventoId = $page.params.id` fica em A (tela com a URL de B e os dados de A). O padrão é um `+layout.svelte` na pasta da rota com `{#key $page.params.X}{@render children?.()}{/key}` (`page` de `$app/stores`): qualquer troca do parâmetro remonta a página (estado, `onMount`, requisições em voo; a resposta atrasada cai num componente desmontado). Entre subrotas do mesmo parâmetro a chave não muda. Primeiro uso: `(app)/almoco/eventos/[id]/reservas/+layout.svelte`.
- **Seleção de evento do Almoço = regra única (`almoco-seletor-evento`, BR-ALM-CXA-024..026).** Quais eventos oferecer, qual é o padrão (o mais próximo de hoje, com recuo) e o texto do aviso vivem em `$lib/eventoSelecao.ts` (puro, `hojeISO` injetado); o markup do seletor, do placeholder, do aviso e do revert vive em `SeletorEvento.svelte`. Nenhuma tela filtra ou ordena eventos por conta própria. Caixa, Cozinha e Folha usam o molde do relatório financeiro acima (leitura única do `?evento`, `replaceState` só no handler, `seq` na Folha; é o segundo uso de shallow routing). A troca de listeners do Caixa e da Cozinha passa por `$lib/realtime/assinaturaEvento.ts`: `trocar()` encerra os `unsubscribe` anteriores **antes** de assinar e devolve `vivo()`, que todo callback checa (`if (!vivo()) return;`). No Recarregar, ler o id do evento **depois** de qualquer `await` (o seletor segue habilitado e um id capturado antes religaria o evento anterior). Armadilha: `replaceState("?evento=…")` substitui a query inteira; um parâmetro futuro além de `evento` seria perdido.

**Grupo aninhado `(filiacao)` — subrota cuja guarda ALARGA a do layout hospedeiro (AD-043).** `(app)` e `(print)` são grupos de topo; `membros/(filiacao)/` é o primeiro grupo **aninhado** do repo, e existe para resolver um problema estrutural, não estético.

O problema: um guard de módulo vive em `<domain>/+layout.svelte` e **roda para toda subrota**, redirecionando antes que qualquer guard de página possa autorizar. Logo uma subrota **não consegue alargar o próprio alcance por conta própria** — o layout hospedeiro precisa sair do caminho. Concretamente: `/membros/pessoas` é o catálogo de **Pessoas**, entidade de plataforma apenas hospedada sob a URL de Membros, e precisa ser alcançável por quem passa no gate do catálogo (`BR-ACL-018`) mesmo **sem** `roles.membros`.

A solução é reorganizar, não duplicar:

```
(app)/membros/
├── (filiacao)/            ← as telas que REALMENTE são de Membros
│   ├── +layout.svelte     ← guarda roles.membros (desceu do membros/+layout.svelte)
│   ├── +page.svelte       ← resolve /membros
│   └── [id]/+page.svelte  ← resolve /membros/[id]
└── pessoas/
    ├── +layout.svelte     ← guarda própria: podeAcessarCatalogo (mais ampla)
    └── +page.svelte       ← resolve /membros/pessoas
```

Quatro pontos que o padrão exige:

- **Grupos aninhados não aparecem na URL, e estático vence dinâmico.** Verificado no manifesto compilado: os patterns saem `/^\/membros\/?$/`, `/^\/membros\/pessoas\/?$/` e `/^\/membros\/([^/]+?)\/?$/`, nessa ordem — zero mudança de URL, e `/membros/pessoas` **não** é sombreado por `/membros/[id]`. Confirmar no `npm run build`.
- **A guarda que alarga é cópia literal da forma das outras**, incluindo o teste `sessao.estado === "pronto"`. Omiti-lo dispara um `goto("/")` concorrente com o `goto("/espera")` do `(app)/+layout` em `estado === "sem-pessoa"`. E o `if (browser)` do §3 continua obrigatório.
- **A disjunção do gate mora num helper compartilhado** (`$lib/pessoasAcesso.ts`), nunca inline: guarda, `nav.ts` e o card do hub leem **a mesma função**. Três cópias divergiriam na terceira superfície — e a divergência é silenciosa nos dois sentidos (tela alcançável que responde 403, ou permissão sem caminho de navegação).
- **Alargar alcance de rota exige entrada de navegação no mesmo passo.** Liberar a rota sem link não é acesso: quem tinha só `gestao` ficaria com a tela habilitada e nenhuma forma de chegar nela.

Alternativa rejeitada: duplicar a guarda de `roles.membros` inline nas duas páginas de filiação e deletar o layout. Guarda duplicada é o tipo de coisa que diverge na terceira página. Primeiro uso: `specs/archive/*-catalogo-pessoas-crud/`.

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

### Marcador de ambiente (AD-074)

- `MarcadorAmbiente` é montado **uma única vez**, em `routes/+layout.svelte`, fora de qualquer `{#if}` de guard. Não montar em outro lugar. Fora de prod mostra uma faixa sticky de 1.5rem; em prod não renderiza nada.
- Contrato CSS: `--ambiente-faixa-altura` (`0px` em prod). **Toda tela nova com `100dvh`, `position: sticky` ou `fixed` colado no topo desconta `var(--ambiente-faixa-altura, 0px)`.** O próprio `MarcadorAmbiente` **não** lê a variável e usa altura literal de propósito: sem `:has()` a variável é 0 e a faixa colapsaria. A sentinela `ambienteSentinela.test.ts` (d) trava a igualdade das duas expressões.
- `<title>` em `src/routes/` sempre via `tituloAba(...)` (sentinela (b)). `VITE_AMBIENTE` só é lido em `$lib/ambiente.ts`.

## 8. Biblioteca de primitivas UX (mobile-first)

Adicionada na feature `ux-ui-mobile-first` (2026-06-17). Componentes em `src/lib/components/`.

### Alvo tocável

- Mínimo geral: **44px** (`min-height: 44px; min-width: 44px`). Usar `TouchTarget.svelte` quando o filho não controla seu próprio tamanho.
- Controles de incremento/decremento (Cozinha): **48px**.
- **`Button` do m3-svelte no tamanho padrão (`s`) tem 40px** (`2.5rem`), abaixo do mínimo. Onde o 44px vale (ações de topo/rodapé no celular), passar `style="height: 44px;"`: o `Button` repassa `style` ao `<button>` e ele vence a classe. **Não** passar `class` — substitui a classe inteira do componente (ver `MergePessoasPanel`). Referência: página de edição de reserva (`reservas-ordenacao-salvar`).

### Material Symbols — self-hosted (AD-075)

A fonte vem de `@fontsource/material-symbols-outlined` (import de `400.css` em `routes/+layout.svelte`); a classe `.material-symbols-outlined` mora em `global.css`. **Toda ligature disponível renderiza — não há lista a manter** (a regra antiga do subset `&text=` em `app.html` foi superada). Nada de CDN do Google (o e2e `ambiente.test.ts` e a sentinela proíbem `fonts.googleapis.com`/`fonts.gstatic.com`).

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
| `ReservaCard` | `reserva, mostrarAtualizacao?` | Card completo de reserva (usa PaymentBadge + StatusBadge) |
| `UserRoleControl` | `user, viewerRoles, canEdit, onAlmocoChange, onAtendimentoChange, onGestaoChange` | Seleção de papéis em admin card e row |
| `AuditFilter` | `onFilter` | Filtro de auditoria por nome/ação (sem UID) |
| `WalkinControl` | `label, value, disabled?, onDecrement, onIncrement` | Stepper +/− da Cozinha |
| `ConfirmarDescarteDialog` | `open, onconfirmar, oncontinuar` | Confirmação de saída de formulário com rascunho (`Dialog` do m3-svelte; `oncontinuar` idempotente) |
| `SeletorEvento` | `opcoes, selecionadoId, aviso, disabled?, onescolher` | Seletor de evento do Almoço (`<select>` nativo + aviso de evento não padrão; `onescolher` devolvendo `false` reverte) |

**Saída de formulário com rascunho (`beforeNavigate`).** Padrão de referência: `almoco/eventos/[id]/reservas/[reservaId]/+page.svelte`. Flag local `liberado` (true imediatamente antes de qualquer saída intencional via `sair(url)`, senão o `goto` da própria tela seria interceptado); `beforeNavigate` retorna sem cancelar se `saidaSemPerguntar(url, $sessaoStore)` (`$lib/reservaDraft.ts`: `/login`, `/espera`, sessão não pronta ou sem o papel do módulo — navegações de guard/sessão nunca podem ser canceladas); senão `cancel()` e, se `nav.willUnload`, para (aviso nativo do navegador), caso contrário abre o `ConfirmarDescarteDialog`.

## Cross-references

- Decisões aplicáveis: AD-005, AD-006, AD-007, AD-034 em [specs/STATE.md](../../specs/STATE.md)
- Inventário completo e status: [docs/ux/component-inventory.md](../../docs/ux/component-inventory.md)
- Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável a este domínio) + convenções gerais. Histórico: AD-017 (criação com débito de duplicação) → AD-020 (trim e inversão de canônico).
