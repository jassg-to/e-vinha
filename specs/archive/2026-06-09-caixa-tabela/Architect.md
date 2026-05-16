# Architect: caixa-tabela — Visão do Caixa (modo desktop)

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

**Feature frontend-only + uma linha de `firestore.rules`.** Nenhum código Go novo: os endpoints de check-in (`POST/DELETE …/checkin`), pagamento (`POST …/pagamentos`) e listagem de eventos (`GET …/eventos`) já existem e são reaproveitados intactos (#2, `caixa-checkin-pagamentos`). O que nasce aqui é (a) a **primeira leitura realtime via JS SDK além de `users/{uid}`** sobre a subcoleção `eventos/{id}/reservas`, (b) a **view própria do Caixa** que renderiza uma tabela densa em `/almoco/caixa` (hoje a rota só redireciona), e (c) os **três modos de interação** (busca/filtro/ordenação) de CXA-006.

A rota `/almoco/caixa` deixa de redirecionar para a lista do Reservador e passa a:
1. No `onMount`, resolver o **evento ativo/próximo** via `api.listEventos()` (backend, Admin SDK) — exatamente o mesmo critério "menor `date >= hoje`" que o redirect usava. O `Evento` resolvido é mantido em memória pelos **preços** (necessários para derivar `aPagar`); ele **não** é realtime (a regra de leitura abre só a subcoleção `reservas`, não o doc `eventos/{id}`).
2. Iniciar um `onSnapshot` na subcoleção `eventos/{id}/reservas` desse evento. As reservas cruas (sem `aPagar`) alimentam um `$state`; `aPagar` é **derivado client-side** reativamente via helper puro espelhando `reserva_service.go: aPagar`.
3. Renderizar a tabela (uma linha por reserva) com check-in inline e `PaymentForm` reaproveitado da #2.

**Por que encaixa na arquitetura existente:**
- **Listener** espelha o padrão de `frontend/src/lib/stores/userDoc.ts` (AD-006/AD-007 + firebase.md §3/§7): `onSnapshot` com `onError`, normalização de `Timestamp → ISO` no boundary do snapshot. Difere de `userDoc` por ser **parametrizado por `eventoId`** e atado ao **ciclo de vida da rota** (start no `onMount`, stop no `onDestroy`) em vez do auth state — então fica como **função `subscribeReservas(eventoId, handlers)` que devolve `unsubscribe`**, não um store singleton.
- **Mutação continua no backend** (firebase.md §3, invariante do projeto): os handlers inline chamam a API e **não fazem patch manual** da lista em memória — o próprio snapshot reflete a mudança (diverge da lista do Reservador, que faz `replaceReserva`; ver Riscos). O `firestore.rules` ganha **read** escopado; **write permanece negada**.
- **Derivação de `aPagar`** segue o precedente de `split.ts` (`computeAPagar` espelhando o Go), justificado por "A pagar em tempo real" (RSV-009). Helper puro novo, testável sem emulator.
- **Lógica dos 3 modos** extraída em **helpers puros** (`filterBySearch`/`filterByStatus`/`sortRows`) para teste unitário Vitest; o componente fica fino, só orquestra estado de UI.
- **Sem index, sem coleção nova, sem env var.** O `onSnapshot` lê a subcoleção inteira sem `where`/`orderBy` (ordenação é client-side), então não exige index composto (consistente com AD-024 `ListProdutos`).

## Contrato de API

**Nenhum endpoint novo.** Todos reaproveitados sem alteração (assinaturas já em `frontend/src/lib/api.ts`):

| Método | Rota | Uso na feature | Auth | Papel mínimo |
|--------|------|----------------|------|--------------|
| GET | `/api/v1/almoco/eventos` | resolver evento ativo/próximo + obter preços p/ `aPagar` | Bearer | `roles.almoco` |
| POST | `/api/v1/almoco/eventos/{id}/reservas/{rid}/checkin` | check-in inline (linha) | Bearer | `roles.almoco` |
| DELETE | `/api/v1/almoco/eventos/{id}/reservas/{rid}/checkin` | desfazer check-in inline | Bearer | `roles.almoco` |
| POST | `/api/v1/almoco/eventos/{id}/reservas/{rid}/pagamentos` | registrar pagamento inline | Bearer | `roles.almoco` |

**Leitura realtime (JS SDK, não passa pelo backend):** `onSnapshot(collection(db, "eventos", eventoId, "reservas"))` — autorizada pela nova regra de `firestore.rules` (ver próxima seção). É a única leitura de dados que **não** é `apiFetch`.

**Resposta das mutações é descartada** (o handler `await`a por erro, mas não usa o `Reserva` retornado): a atualização da linha vem do snapshot, não do retorno. Diverge intencionalmente da lista do Reservador (`replaceReserva`) — ver Riscos.

## Modelo de dados Firestore

**Sem mudança de schema, sem coleção nova, sem index.** A subcoleção `eventos/{id}/reservas/{*}` já existe (reservas-base, AD-024) com todos os campos lidos pela tabela (`name`, `contact`, `items[]`, `productItems[]`, `extraCharge`, `payments[]`, `checkedInAt`, `createdAt`, `updatedAt`). `aPagar` **não** está no doc (derivado, RSV-009).

**Única mudança: regra de leitura em `firestore.rules`.** Hoje deny-all exceto `users/{uid}` e `audit`. Adicionar **read** escopado à subcoleção de reservas para usuário autenticado com `roles.almoco`; **write permanece negada** (toda escrita é Admin SDK via backend, que ignora rules):

```
match /eventos/{eventoId}/reservas/{reservaId} {
  // Read para SPA com roles.almoco (onSnapshot da tabela do Caixa — CXA-005).
  // Write segue negada: toda mutação passa pelo backend (Admin SDK ignora rules).
  allow read: if request.auth != null
    && get(/databases/$(database)/documents/users/$(request.auth.uid)).data.roles.almoco != null;
  allow write: if false;
}
```

Notas:
- **Não abre o doc `eventos/{id}`** nem é collection-group: o match é path-escopado a `…/reservas/{reservaId}`, então **não** vaza leitura de outras coleções nem de `reservas` via `collectionGroup`. Os preços do evento continuam vindo do backend (`api.listEventos`), não do JS SDK.
- `get(...).data.roles.almoco` checa **presença** (`!= null`), não o valor — funciona com o seed e2e `almoco: "trabalhador"` e com `almoco: "membro"` (BR-ACL-005) indistintamente. O `get()` custa 1 read por documento avaliado; aceitável para a audiência interna (~5–50 reservas).
- **Deploy:** `deploy.yaml` já roda `firebase deploy --only firestore:rules,firestore:indexes` por env (firebase.md §5). O **emulador** carrega `firestore.rules` automaticamente, então o smoke e2e exercita a regra de verdade (o `onSnapshot` do app roda como o usuário `almoco` autenticado — diferente do seed REST que usa `Bearer owner` e bypassa rules).
- **`firestore.indexes.json` não muda:** o `onSnapshot` lê a subcoleção sem `where`/`orderBy`; ordenação é client-side. Sem index composto.

## Realtime — listener `onSnapshot` e derivação client-side

### Listener — `subscribeReservas(eventoId, handlers)`

Novo módulo `frontend/src/lib/realtime/reservas.ts`. **Não é um store singleton** (≠ `userDoc.ts`): é uma função atada ao ciclo de vida da rota, parametrizada por `eventoId`.

```ts
export type RawReserva = Omit<Reserva, "aPagar">; // aPagar derivado na página
export function subscribeReservas(
  eventoId: string,
  onData: (reservas: RawReserva[]) => void,
  onError: (e: Error) => void,
): () => void  // devolve unsubscribe
```

- Implementa `onSnapshot(collection(db, "eventos", eventoId, "reservas"), onNext, onError)`.
- **Injeta `id` do `doc.id`** (espelha `userDoc.ts: uid: snapId`): o doc data **não** contém `id` (é a chave). `RawReserva` exige `id` (obrigatório em `types.ts`) e as ações de linha (`api.checkIn(eventoId, reservaId)`) dependem dele — sem injetar, `reservaId` fica undefined e toda mutação inline quebra.
- **Normaliza no boundary do snapshot** (firebase.md §7): `checkedInAt`, `createdAt`, `updatedAt` voltam como `Timestamp` do JS SDK → converter via `toIso()` (mesmo helper conceitual de `userDoc.ts`; `checkedInAt` pode ser `null` → preservar `null`). `items`/`productItems`/`payments` já voltam como arrays/objetos JS com números (Admin SDK gravou int) — sem conversão.
- **Não calcula `aPagar`** (não tem o `Evento`): emite `RawReserva[]`. A página deriva `aPagar` reativamente.
- `onError`: o Firestore já removeu o listener. Espelha `userDoc.ts` **sem forçar signOut** — losing read na subcoleção ≠ sessão inválida (o `userDoc` listener é a autoridade sobre validade de sessão e dispara o próprio signOut se o token foi revogado). Aqui: logar, `snackbarStore.show({severity:"error"})`, e sinalizar erro à página (estado `erroListener`) que revela um escape manual (botão "Recarregar" → `refreshToken()` + reiniciar listener; frontend-svelte §6). Decisão deliberada — ver Riscos R1.

### Derivação de `aPagar` — `frontend/src/lib/apagar.ts` (`computeAPagarReserva`)

Helper puro novo, espelhando `reserva_service.go: aPagar` (canônico no Go):

```ts
export function computeAPagarReserva(r: Pick<Reserva,"items"|"productItems"|"extraCharge"|"payments">, ev: Evento): number
// Σ quantidade×preço(categoria) + Σ price×quantity + extraCharge − Σ payments.amount
// adulto→precoAdulto · infantil→precoInfantil (independente, AD-028) · pote→precoPote · takeout-completo→precoTakeoutCompleto
```

- **Nome distinto de `split.ts: computeAPagar` (deliberado — evita colisão de import):** `split.ts` já exporta `computeAPagar(side: SplitSideState, evento)`; um segundo `computeAPagar` com assinatura superficialmente igual mas shape incompatível (`Reserva` persistida vs `SplitSideState` em alocação) seria armadilha de import silencioso. Por isso o helper novo é `computeAPagarReserva`. Mesma fórmula, shapes distintos; ambos duplicam o Go deliberadamente (comentário de cabeçalho apontando o canônico, como `split.ts`).
- Centavos inteiros, sem float. Resultado negativo = doação (RSV-010); a UI classifica via `classificarAPagar` existente.

### Fluxo reativo na página

```
reservasRaw: RawReserva[]   ← onSnapshot (state)
evento: Evento | null       ← api.listEventos() once (state)
// Linha = RawReserva & { aPagar: number } — os helpers de modo/ordenação operam sobre Linha (têm aPagar), não RawReserva.
linhas: Linha[] = $derived(reservasRaw.map(r => ({ ...r, aPagar: computeAPagarReserva(r, evento) })))  // recomputa quando snapshot muda
visiveis = $derived(sortRows(applyModo(linhas, modo), ordenacao))  // ver próxima seção
```

Pós-mutação (check-in/pagamento): **não** patchar `reservasRaw` à mão — o snapshot reescreve. `onDestroy` chama `unsubscribe()`.

## Modos de interação (busca / filtro / ordenação)

CXA-006: três modos **mutuamente exclusivos** quanto a busca×filtro; ordenação é ortogonal (preserva ambos). Lógica extraída em helpers puros (`frontend/src/lib/caixaTable.ts`), testáveis por Vitest. O componente guarda só o estado de UI.

### Estado de UI (mutuamente exclusivo busca↔filtro)

```ts
let busca = $state("");                    // texto de busca
let statusFiltro = $state<"todos"|"nao-pagos"|"nao-chegaram">("todos");
// Exclusividade: digitar na busca → statusFiltro = "todos"; escolher filtro ≠ todos → busca = "".
let ordenacao = $state<{ coluna: Coluna; dir: "asc"|"desc" } | null>(null);
```

Regra (BR-ALM-CXA-006): ao setar `busca` não-vazia, resetar `statusFiltro="todos"`; ao setar `statusFiltro≠"todos"`, resetar `busca=""`. Ordenar **não** mexe em nenhum dos dois.

### Helpers puros (`caixaTable.ts`)

Todos operam sobre `Linha` (= `RawReserva & { aPagar: number }`), **não** `RawReserva` — `filterByStatus` (`nao-pagos`) e `sortRows` (coluna `aPagar`) dependem do `aPagar` já derivado. Tipar `rows: Linha[]` nas assinaturas para o `svelte-check` pegar uso errado.

- `filterBySearch(rows, termo)`: substring case/acento-insensível sobre `name` **e** `contact` (normalização lowercase + strip de diacríticos — reusar abordagem de `normalizeIdentity` do Go é overkill; um `.normalize("NFD").replace(/\p{Diacritic}/gu,"").toLowerCase()` basta). Termo vazio → todas as linhas.
- `filterByStatus(rows, status)`:
  - `todos` → todas.
  - `nao-pagos` → `aPagar > 0` (devendo; exclui quitado e doação, via `classificarAPagar`).
  - `nao-chegaram` → `checkedInAt == null` **E** a reserva tem ao menos um item dine-in (`isDineIn(categoria)` — adulto|infantil). Reservas **só-takeout** são excluídas de "não chegaram" (RSV-016/BR-ALM-CXA-004: takeout-only contribui 0 para presença; não há "chegar" a exigir). Ver Riscos R2.
- `sortRows(rows, ordenacao | null)`: estável; `null` → ordem padrão (por `name` asc, locale pt-BR). Colunas ordenáveis: `nome` (localeCompare), `aPagar` (numérico), `chegou` (checkedInAt null/não-null). Toggle asc/desc no clique do header.
- `hasDineIn(reserva): boolean` e `paymentMethods(reserva): string[]` (métodos distintos para os indicadores da coluna) — pequenos helpers puros.

### Colunas da tabela (CXA-005)

`nome` · `Chegou?` (checkbox refletindo `checkedInAt != null`; para só-takeout, exibir traço/"—" em vez de checkbox, RSV-016) · `resumo de itens` (`Σ "{qtd}× {type} ({categoria})"`) · `A pagar` (devendo `$X` / Quitado / Doação `$X`, via `classificarAPagar`) · `indicadores de método` (chips dos métodos em `payments`). Ações inline por linha: toggle Chegou? + abrir `PaymentForm`. Cancelar/dividir **não** entram nesta view (fora de escopo; cancelamento bloqueado por RSV-015 fica na tela de detalhe/Reservador).

## Smoke end-to-end (Playwright)

**Aplica? Sim.** A feature adiciona superfície de browser nova (tabela em `/almoco/caixa`), mutação inline (check-in + pagamento) e a primeira leitura realtime — exatamente o perfil que AD-023 / L-001 exigem cobrir com e2e de mutação + asserção de persistência. Em particular, a regra de `firestore.rules` e o `onSnapshot` só são exercitados ao vivo.

### Matriz de acesso por role (rota `/almoco/caixa`)

| Rota | sem-role | almoco | gestao (almoco:admin) |
|------|----------|--------|------------------------|
| `/almoco/caixa` | redireciona fora de `/almoco` (guard `(app)/almoco/+layout`) | acessa, renderiza a tabela | acessa, renderiza a tabela |

(A matriz de guard de `/almoco` já é coberta por `smoke.test.ts`; aqui basta afirmar que `/almoco/caixa` **renderiza a tabela** para `almoco` e **não redireciona** — o comportamento mudou: antes redirecionava para a lista do Reservador.)

### Happy-path crítico (mutação + realtime)

Arquivo novo `frontend/e2e/caixa-tabela.test.ts`, role `almoco`, reusando o padrão de seed/isolação de `caixa.test.ts` (`clearAllEventos` no `beforeAll` para o evento semeado ser o "próximo" determinístico — L-003):

1. `almoco` abre `/almoco/caixa` → **permanece** em `/almoco/caixa` (não redireciona) e a reserva semeada aparece na tabela; `A pagar` inicial correto (`computeAPagar` ao vivo).
2. **Check-in inline** na linha → ✓/checkbox marca (via snapshot, sem reload).
3. **Pagamento inline** via `PaymentForm` → `A pagar` da linha cai ao vivo.
4. **Realtime externo (o teste-chave):** com a página aberta, mutar a reserva **por fora** (REST `Bearer owner` na subcoleção — ex.: PATCH adicionando um pagamento, ou criar uma 2ª reserva) e **asserir que a tabela reflete sem reload** (linha atualiza / nova linha aparece). Prova o `onSnapshot` + a regra de leitura.
5. **Um modo** (suficiente p/ smoke): digitar na busca filtra as linhas por nome; (opcional, se barato) confirmar que ativar filtro de status limpa a busca.

### Seed

Reusa o seed existente: role `almoco` (já em `users.ts`), evento + reserva via REST (mesmo helper de `caixa.test.ts`). **Sem role nova, sem doc novo.** O seed REST usa `Bearer owner` e bypassa rules (intencional — semeia o estado); o `onSnapshot` do app roda como `almoco` e exercita a regra.

### Teste existente a ajustar

`frontend/e2e/caixa.test.ts` tem um teste **"/almoco/caixa redireciona para lista de reservas do próximo evento"** que **passa a falhar** (a rota não redireciona mais). **Atualizar** esse teste para afirmar o novo comportamento (renderiza a tabela em `/almoco/caixa`), ou removê-lo em favor do novo `caixa-tabela.test.ts`. O 2º teste de `caixa.test.ts` (happy-path na lista do Reservador `/almoco/eventos/[id]/reservas`) **permanece** — a lista do Reservador não muda.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/lib/apagar.ts` | helper puro `computeAPagarReserva(reserva, evento)` — espelha `reserva_service.go: aPagar` (RSV-009); nome distinto de `split.ts: computeAPagar` p/ evitar colisão de import |
| `frontend/src/lib/apagar.test.ts` | Vitest do helper: cada categoria, productItems, extraCharge, payments, doação (negativo) |
| `frontend/src/lib/caixaTable.ts` | helpers puros: `filterBySearch`, `filterByStatus`, `sortRows`, `hasDineIn`, `paymentMethods` |
| `frontend/src/lib/caixaTable.test.ts` | Vitest dos helpers: busca acento-insensível, filtros (nao-pagos/nao-chegaram + só-takeout excluído), ordenação por coluna |
| `frontend/src/lib/realtime/reservas.ts` | `subscribeReservas(eventoId, onData, onError)` — `onSnapshot` da subcoleção + normalização Timestamp→ISO + `onError` |
| `frontend/src/lib/components/CaixaTabela.svelte` | _(opcional)_ componente da tabela, se a página ficar grande; senão inline na página |
| `frontend/e2e/caixa-tabela.test.ts` | smoke: matriz de acesso + happy-path mutação + realtime externo + 1 modo |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `firestore.rules` | + bloco `match /eventos/{eventoId}/reservas/{reservaId}` com read p/ `roles.almoco`, write negada |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | de redirect → renderiza a tabela: resolve evento (`api.listEventos`), `subscribeReservas` no `onMount`/`onDestroy`, deriva `aPagar`, modos, check-in + `PaymentForm` inline |
| `frontend/e2e/caixa.test.ts` | atualizar o teste de "redireciona" para o novo comportamento (renderiza tabela) ou removê-lo; 2º teste (lista do Reservador) intocado |
| `.claude/conventions/firebase.md` | §3 deixa de dizer que o JS SDK lê **apenas** `users/{uid}` (agora 2 leituras realtime; escrita segue só backend); nota em §4 sobre a nova rule de `reservas` (Passo 10 — AD-020) |
| `specs/STATE.md` | registrar AD-NNN: primeira leitura realtime além de `users/{uid}` (rule com read escopado a `reservas`, write negada) — Passo 10 |

**Sem mudança:** `frontend/src/lib/types.ts` (`Reserva`/`Evento` já têm os campos; `RawReserva = Omit<Reserva,"aPagar">` fica em `realtime/reservas.ts`), `frontend/src/lib/api.ts` (métodos já existem), `frontend/src/lib/split.ts`, `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` (lista do Reservador), backend Go, `firestore.indexes.json`, `backend/.env.example`, workflows.

## Dependências entre passos

- **`firestore.rules` (Passo 1)** é independente, mas deve estar no emulador antes do smoke e2e (Passo 9) — o emulador recarrega rules ao salvar o arquivo / reiniciar.
- **`apagar.ts` (Passo 2)** antes da página (Passo 6) e antes do seu teste (Passo 3).
- **`caixaTable.ts` (Passo 4)** antes da página (Passo 6) e antes do seu teste (Passo 5).
- **`realtime/reservas.ts` (Passo 7)** antes da página (Passo 6 consome `subscribeReservas`) — na prática o Passo 7 vem **antes** do 6 (ver numeração em tasks.md; reordenado para respeitar a dependência).
- **Página (Passo 6)** antes do smoke (Passo 9).
- **Smoke (Passo 9)** depois de tudo, incl. a atualização de `caixa.test.ts` (Passo 8), pois ambos tocam o comportamento de `/almoco/caixa`.

## Paralelização

- **Independentes (sem lock de arquivo comum):** `apagar.ts` (+test), `caixaTable.ts` (+test), `realtime/reservas.ts`, e a regra de `firestore.rules` podem ser escritos concorrentemente — quatro arquivos distintos.
- **Serial obrigatório:** a página `caixa/+page.svelte` depende de `apagar.ts` + `caixaTable.ts` + `realtime/reservas.ts` existirem (imports). Os dois passos de e2e (`caixa-tabela.test.ts` novo e ajuste de `caixa.test.ts`) tocam arquivos distintos entre si, mas ambos dependem da página pronta.
- **File locks:** nenhum passo escreve em dois arquivos não relacionados. `caixa/+page.svelte` é o único ponto de convergência.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar:

- **R1 — `onError` do listener: signOut ou escape manual? RESOLVIDO (Critic Round 1): escape manual, sem `signOut`.** Decisão: **não** forçar `signOut` (≠ `userDoc.ts`), só snackbar + estado de erro + botão "Recarregar". Raciocínio confirmado contra `userDoc.ts`: aquele listener é a autoridade sobre validade de sessão e já dispara signOut se o token foi revogado (token revogado ⇒ ambos os listeners recebem `permission-denied`, mas só o `userDoc` desloga); um `permission-denied` *só* na subcoleção (ex.: perda de `roles.almoco` sem revogar token) não deve deslogar o usuário do app inteiro. O "espelhar `userDoc.ts`" do Analyst refere-se ao **padrão de tratar `onError` (não engolir)**, não ao `signOut` literal.
- **R2 — Filtro "não chegaram" exclui só-takeout? RESOLVIDO (Critic Round 1): sim.** Decisão: `checkedInAt==null && hasDineIn`. Baseado em RSV-016/CXA-004 (takeout-only contribui 0 para presença). Cancelamento é **hard-delete** no backend (`reserva_service.go: DeleteReserva` → `tx.Delete`), então a reserva cancelada some do snapshot sem soft-delete filter — o edge case "linha some ao vivo" é coberto naturalmente.
- **R3 — `aPagar` derivado client-side pode divergir do backend** se a fórmula Go mudar e o TS não acompanhar (mesmo risco que `split.ts` já carrega). Mitigação: comentário de cabeçalho apontando o canônico + teste unitário com os mesmos casos do Go. Aceito como débito conhecido (precedente AD-028/`split.ts`).
- **R4 — Preços do evento não são realtime.** `aPagar` usa o `Evento` buscado uma vez no `onMount`. Se um preço do evento mudar durante a operação do dia (raro), a tabela mostra `aPagar` com preço velho até reload. Aceitável: a regra de leitura abre só `reservas`, não `eventos/{id}`; abrir o doc do evento seria escopo extra. Registrar como limitação.
- **R5 — Janela de pagamentos tardios (EVT-024) vs. `checkEditWindow`.** As mutações de pagamento/check-in passam por `checkEditWindow(ev)` no backend (90 dias). Fora dessa janela, as ações inline falham com erro — comportamento herdado da #2, não regride aqui. Sem ação; nota para o Critic confirmar que não há expectativa nova.
- **R6 — Latência snapshot pós-mutação no e2e.** Como não há patch manual, o teste precisa `expect(...).toBeVisible({timeout})` aguardando o snapshot propagar (emulador é rápido, mas assíncrono). Padrão já usado em `caixa.test.ts`. Sem risco estrutural.
- **Q1 — Componente separado `CaixaTabela.svelte` ou inline?** Em aberto; decisão do Coder conforme o tamanho da página. Não afeta o design.

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente (listener espelha `userDoc.ts`; `aPagar` espelha `split.ts`/Go; helpers puros testáveis)
- [x] Contrato de API definido — **nenhum endpoint novo**, todos reaproveitados; única leitura fora do backend é o `onSnapshot`
- [x] Mudança de Firestore identificada — **só `firestore.rules`** (read escopado a `eventos/{id}/reservas`, write negada); sem schema/coleção/index novos
- [x] Auth + checagem de papel no plano — guard `(app)/almoco/+layout` (UI) + regra `roles.almoco` no rules (leitura) + `requireAlmoco` no backend (mutação, já existe)
- [x] Mutação com audit usa transação — inalterado (endpoints da #2 já fazem `RunTransaction` + audit, AD-002); a feature não adiciona mutação
- [x] CORS não afetado — sem origin novo
- [x] Plano de teste cobre helpers puros (Vitest, sem emulator) + smoke e2e ao vivo (rules + onSnapshot + mutação)
- [x] Smoke e2e decidido — **aplica**; escopo fixado (matriz de acesso + happy-path mutação + realtime externo + 1 modo); teste de redirect existente a ajustar
- [x] Nenhum passo modifica vários arquivos não relacionados — `caixa/+page.svelte` é o único ponto de convergência
- [x] Paralelização e file locks declarados (4 arquivos puros independentes; página serial)
- [x] Frontend: guards reativos com `if (browser)` (guard de `/almoco` já existe), listener com `onError` + escape manual, `onDestroy` cancela o `unsubscribe`, `subscribeReservas` subscribe-only
- [x] pt-BR em mensagens de erro/UI (snackbar do listener, labels da tabela, estados de `aPagar`)
