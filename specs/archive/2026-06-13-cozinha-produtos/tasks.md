# Tasks: cozinha-produtos

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Firestore (rules)
- [x] Passo 1: Em `firestore.rules`, adicionar match `eventos/{eventoId}/produtos/{produtoId}` com
  `allow read` para `request.auth != null && roles.almoco != null` e `allow write: if false`
  (regra-irmã, mesmo predicado de eventos/reservas — AD-030/AD-031). Recarregar o emulador para a regra
  valer localmente.

### Camada: Frontend — listener realtime
- [x] Passo 2: Criar `frontend/src/lib/realtime/produtos.ts` com
  `subscribeProdutos(eventoId, onData, onError)` — `onSnapshot` na subcoleção `eventos/{id}/produtos`,
  normalizando cada doc em `Produto` (injeta `doc.id`; `price`/`remaining` via `Number`; `category`;
  `createdAt`/`updatedAt` via `toIso`). `onError` chama o callback sem forçar `signOut`. Espelha
  `realtime/reservas.ts`.
- [x] Passo 3: Criar `frontend/src/lib/realtime/produtos.test.ts` (Vitest) cobrindo a normalização.
  **Espelhar `frontend/src/lib/stores/userDoc.test.ts`** (mock de `onSnapshot` via `vi.mock("firebase/firestore")`)
  — NÃO existe normalizador exportado em `reservas.ts`/`evento.ts` e nenhum teste de listener hoje; o
  único teste-base com mock de `onSnapshot` é `userDoc.test.ts`. **Não exportar `normalizeProduto`** só
  para o teste; capturar o callback de dados passado ao `onSnapshot` mockado e disparar um snapshot fake.
  **Adicionar `collection: vi.fn()` ao `vi.mock("firebase/firestore")`** (W-C/R2) — `userDoc.test.ts`
  mocka só `doc`/`onSnapshot`/`getFirestore`/`Timestamp`, mas `subscribeProdutos` usa `collection(db, …)`
  (como `reservas.ts:49`); sem o mock, `collection` resolve `undefined` e o setup quebra.
  Asserções: id injetado do `doc.id`, `price`/`remaining` numéricos (via `Number`), `category` preservada,
  `createdAt`/`updatedAt` Timestamp → ISO (via `toIso`), campos ausentes com defaults seguros.

### Camada: Frontend — componente
- [x] Passo 4: Em `frontend/src/lib/components/ProdutosManager.svelte`:
  (a) adicionar prop **opcional** `produtos?: Produto[]`; renomear o `$state` local `produtos` para
  `selfProdutos`; derivar `lista = $derived(produtos ?? selfProdutos)` e **atualizar `bebidas`/`sobremesas`
  e o estado-vazio para filtrar de `lista`** (não do `selfProdutos` cru — W1/R1);
  (b) self-load no `onMount` e refetch após create/edit/delete **só quando não controlado**
  (`produtos === undefined`) — tela de evento permanece byte-idêntica. **No modo controlado inicializar
  `loading = false`** (os dados vêm da prop; `carregar()` não roda, então sem isso o componente fica preso
  em "Carregando…" para sempre — 🔴 B1/R1); (c) ação rápida **Fechar**
  (`updateProduto(..., { remaining: 0 })`, visível quando `remaining !== 0`) e **Reabrir**
  (`updateProduto(..., { remaining: 1 })`, visível quando `remaining === 0`), one-touch, gateadas por
  `editable`; (d) aviso não bloqueante de edição concorrente (R2): ao abrir o editor capturar o
  `updatedAt` do produto; se a prop trouxer `updatedAt` mais novo do produto em edição, exibir
  "Este produto foi alterado em outro dispositivo. Salvar vai sobrescrever." sem resetar a edição.
  **Sem `onSnapshot` no componente.**
- [x] Passo 5: Atualizar/criar `frontend/src/lib/components/ProdutosManager.test.ts` (Vitest):
  cobrir Fechar (chama `updateProduto` com `remaining:0`) e Reabrir (chama `updateProduto` com
  `remaining:1`); modo controlado renderiza da prop sem chamar `listProdutos`; modo não controlado
  mantém self-load. (Sequencial com Passo 4 — mesmo par de arquivos.)

### Camada: Frontend — páginas
- [x] Passo 6: Em `frontend/src/routes/(app)/almoco/cozinha/+page.svelte`, assinar `subscribeProdutos`
  **dentro de `iniciarListeners(eventoId)` usando o param `eventoId`** — NÃO `evento.id`: a página só
  popula `evento` via o callback do `subscribeEvento`, nunca em `onMount` (≠ caixa), então `evento` é
  `null` no momento da assinatura (W4/R1). Declarar `let unsubscribeProdutos: (() => void) | null = null`;
  cancelá-lo no topo de `iniciarListeners` (junto com os outros) e no `onDestroy`. `onError` reusa
  `erroListener`/`recarregar` existentes — sem `signOut`. `produtos` em `$state<Produto[]>([])`, populado
  pelo callback de dados. Renderizar `<ProdutosManager eventoId={evento.id} editable={true} produtos={produtos} />`.
  **Atenção à estrutura de render (W-A/R2):** o template hoje é uma cadeia
  `{#if carregando}{:else if !evento}{:else if modoVespera}{:else}` — não há `{#if evento}` standalone.
  Para o componente aparecer em **ambos** os modos (véspera E dia — criar sobremesas do dia acontece na
  véspera), **reestruturar**: envolver a sub-cadeia de modos num `{#if evento}` externo e renderizar o
  `<ProdutosManager>` **uma vez** após a sub-cadeia `{#if modoVespera}{:else}{/if}` interna. NÃO deixar o
  componente só numa branch (some na outra). Véspera/dia/pools internos permanecem intocados.
- [x] Passo 7: Em `frontend/src/routes/(app)/almoco/caixa/+page.svelte`, trocar o fetch único
  `produtos = await api.listProdutos(proximo.id)` (~L193, hoje dentro de `try/catch` que **silencia** erro
  — produtos são opcionais para o walk-in) por `subscribeProdutos(proximo.id, …)`, assinado dentro de
  `iniciarListeners` ao lado de reservas/evento; `unsubscribeProdutos` cancelado no topo de
  `iniciarListeners` e no `onDestroy`; `produtos` segue `$state` reativo. **`onError` do listener de
  produtos deve preservar a tolerância atual: logar + manter `produtos = []`, sem forçar o banner global
  `erroListener` nem `signOut`** (W2/R1 — o caixa funciona para walk-in mesmo sem produtos; só reservas/
  evento elevam o banner). Conferir que derivações toleram lista vazia no 1º tick (R4).

### Camada: Smoke e2e (Playwright)
- [x] Passo 8: Criar `frontend/e2e/cozinha-produtos.test.ts` cobrindo: (a) logado como `almoco`, em
  `/almoco/cozinha`, criar sobremesa → aparece na lista (asserção escopada em
  `[data-testid="produtos-manager"]`); (b) realtime — mutar um produto semeado por fora via REST
  (`Bearer owner`) → reflete na lista sem reload. Isolar a coleção `eventos` inteira no `beforeAll`
  (`clearAllEventos`, L-003); limpar subcoleção `produtos` antes de deletar o evento (idempotência).
  **O `clearAllEventos` de `caixa.test.ts` só varre `reservas`, NÃO `produtos` (W-B/R2)** — ao copiá-lo,
  adaptar para também iterar/deletar `eventos/{id}/produtos` antes de deletar o evento (emulador não
  cascateia; senão produtos órfãos deixam o teste flaky entre runs).
  Reusa roles `almoco`/`gestao`/`sem-role`. Guard já coberto por `cozinha.test.ts` — não duplicar.
  **Labels reais do componente** (N2/R1): `remaining === 0` → "Esgotado" (não "FECHADO"); `-1` →
  "Ilimitado"; `N` → "N restantes". Asserções de realtime devem usar esses textos. Inputs do form são
  `type="text"` (preço via `parseCADToCents`, quantidade via `Number(str.trim())`) — preencher como string,
  **não** há `type="number" bind:value` neste componente (N1/R1).

### Camada: Verificação final
- [x] Passo 9: Rodar `npm run lint && npm run check && npm run build` (frontend) e `npm run test-web`
  (Vitest) limpos; smoke `cozinha-produtos.test.ts` verde ao vivo com `just all`. Backend intocado —
  conferir `go vet ./... && go test ./...` segue verde (nenhuma mudança Go esperada).
