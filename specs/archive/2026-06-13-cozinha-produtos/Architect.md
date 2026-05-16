# Architect: Cozinha — gestão de produtos + realtime de produtos

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

**Frontend-only + 1 regra de `firestore.rules`.** Não há rota, service ou type novo no backend: os
endpoints de produto (`GET/POST/PATCH/DELETE /api/v1/almoco/eventos/{id}/produtos`) e o client `api.ts`
(`listProdutos/createProduto/updateProduto/deleteProduto`) já cobrem 100% do CRUD (mordida
`almoco-produtos` ✅; AD-024). O backend já faz mutação + audit na mesma transação (AD-002) e valida
permissão (`requireAlmoco`) antes do I/O — nada a tocar lá.

Três decisões de design:

**1. Reusar `ProdutosManager.svelte` como componente "controlado-opcional" — realtime só onde precisa.**
(Decisão revisada após R1: a dona definiu que **só** reservas/caixa/cozinha têm realtime; a tela de
edição de evento, contexto coordenador, **fica intocada**.)
O componente `$lib/components/ProdutosManager.svelte` já implementa listar/criar/editar/excluir com a
prop `editable` e validação de preço/quantidade. Hoje carrega via **fetch único** (`onMount` →
`carregar()` + refetch após mutação). Ele ganha uma prop **opcional** `produtos?: Produto[]`:
- **Não controlado** (prop ausente) — a tela de edição de evento segue **byte-idêntica**: self-load no
  `onMount` + refetch após cada mutação. Zero mudança de comportamento no coordenador.
- **Controlado** (prop presente) — a **página dona** (cozinha) assina `subscribeProdutos` e injeta o
  array; o componente renderiza da prop, **não** faz self-load nem refetch (o `onSnapshot` do pai
  empurra o estado novo após cada mutação). **Inicializar `loading = false` no modo controlado** — o
  `loading` só vira `false` dentro de `carregar()`, que não roda quando controlado; sem isso o componente
  fica preso em "Carregando…" (🔴 B1/R1). As derivações `bebidas`/`sobremesas` e o estado-vazio passam a
  filtrar de `lista = produtos ?? selfProdutos` (W1/R1).
Assim o componente nunca lida com `onSnapshot` — o listener e o tratamento de erro vivem na página
(cozinha reusa seu banner de erro + "Recarregar" já existente). É a inversão da decisão anterior
(componente self-realtime), feita porque ela arrastava realtime para a tela de evento, o que R1 proíbe.

**2. Listener `realtime/produtos.ts` espelhando `realtime/reservas.ts` (AD-030/AD-031).**
Novo `subscribeProdutos(eventoId, onData, onError)` sobre a subcoleção `eventos/{id}/produtos`,
normalizando cada doc em `Produto` no boundary do snapshot (injeta `doc.id`; `price`/`remaining` via
`Number`; timestamps via `toIso`). `onError` **não** força `signOut` (permission-denied na subcoleção ≠
sessão inválida — a autoridade de sessão é `users/{uid}`). É a 4ª coleção realtime do SPA (após
`users/{uid}`, `eventos/{id}`, `eventos/{id}/reservas`).

**3. Realtime cozinha ↔ caixa fecha nos dois lados.** A tela da cozinha (`/almoco/cozinha`) **assina
`subscribeProdutos`** e injeta o array no `ProdutosManager` controlado + ação rápida fechar/reabrir. A
tela do caixa (`/almoco/caixa`), que hoje carrega produtos por **fetch único** (`api.listProdutos`,
~L193), troca para `subscribeProdutos` próprio — assim o produto que a cozinha cria/fecha aparece no
menu do caixa, e o decremento de `remaining` por venda do caixa aparece na lista da cozinha, tudo sem
reload (J11, BR-ALM-CXA-002). Ambas as páginas já gerenciam listeners (`subscribeEvento`/
`subscribeReservas`) e renderizam `$state` reativo — a adição é localizada (mais um listener +
unsubscribe no `onDestroy`). A tela de edição de evento **não** assina — usa o componente não
controlado (sem realtime, R1).

**Ação rápida fechar/reabrir (decisão da dona).** `ProdutosManager` ganha, por produto (quando
`editable`), botões dedicados, ambos one-touch via o endpoint de update; realtime reflete o resultado:
- **Fechar** = `updateProduto(..., { remaining: 0 })` em um toque (J09). Visível quando `remaining !== 0`.
- **Reabrir** = `updateProduto(..., { remaining: 1 })` em um toque (R3 — a dona definiu reabrir com 1).
  Visível quando `remaining === 0`. A cozinha ajusta para mais via o editor se quiser. Satisfaz
  BR-ALM-PRD-010 ("valor positivo": 1 > 0).

**Aviso de edição concorrente (R2, decisão da dona).** No modo controlado (realtime), ao abrir o editor
inline de um produto o componente captura o `updatedAt` daquele produto. A cada novo array recebido, se
o `updatedAt` do produto em edição avançou (alterado em outro dispositivo), o componente exibe um aviso
**não bloqueante** no form de edição ("Este produto foi alterado em outro dispositivo. Salvar vai
sobrescrever."), deixando a cozinha decidir entre cancelar/recarregar ou sobrescrever. No modo não
controlado não há atualização viva durante a edição — aviso inócuo, não dispara.

**Mobile-first.** A persona Cozinha é celular. O `ProdutosManager` usa componentes m3 (`Button`,
`TextField`) com alvos adequados; a tela da cozinha já é mobile-first. Ajustes de toque/espaçamento
quando embutido na cozinha ficam no CSS da seção (sem novo design system).

## Contrato de API

**Nenhuma rota nova.** Todos os endpoints já existem e são reusados sem alteração (`almoco-produtos` ✅,
AD-024). Documentados aqui para referência do contrato que o frontend consome:

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| GET | `/api/v1/almoco/eventos/{id}/produtos` | — | `Produto[]` (ord. category, name) | Bearer | `roles.almoco` |
| POST | `/api/v1/almoco/eventos/{id}/produtos` | `{name, category: "bebida"\|"sobremesa", price>0, remaining: -1\|≥0}` | `Produto` (201) | Bearer | `roles.almoco` |
| PATCH | `/api/v1/almoco/eventos/{id}/produtos/{produtoId}` | `{name?, price?>0, remaining?: -1\|≥0}` (ausente = no-op) | `Produto` | Bearer | `roles.almoco` |
| DELETE | `/api/v1/almoco/eventos/{id}/produtos/{produtoId}` | — | `{produtoId}` | Bearer | `roles.almoco` |

Restrições já enforçadas pelo backend (frontend deve respeitar/pré-validar):
- `price > 0` estrito (centavos CAD) — preço 0 retorna 400 "preço deve ser maior que zero".
- `remaining ≥ -1` — `-1` ilimitado, `0` fechado, `N` unidades. Fora disso, 400.
- `category` só `bebida`/`sobremesa`; imutável após criação (PATCH não aceita `category`).
- `checkEditWindow`: 409 se `evento.date` > 90 dias no passado. **Inócuo para a cozinha** (opera no
  evento `date >= hoje`).
- Mutação + audit (`entityType="produto"`) na mesma `RunTransaction` (AD-002). DELETE **não** cascateia
  para `productItem` já vendidos — snapshots de nome/preço preservam histórico (BR-ALM-PRD-008).

## Modelo de dados Firestore

**Sem mudança no schema.** `Produto` (`eventos/{id}/produtos/{produtoId}`) permanece
`{name, category, price, remaining, createdAt, createdBy, updatedAt}` (subcoleção, AD-024). Sem index
secundário (`ListProdutos` ordena em Go; o `onSnapshot` lê a subcoleção inteira e ordena no cliente —
coleção pequena, dezenas de itens).

**Mudança em `firestore.rules` — nova regra de read na subcoleção `produtos`:**

```
match /eventos/{eventoId}/produtos/{produtoId} {
  allow read: if request.auth != null
    && get(/databases/$(database)/documents/users/$(request.auth.uid)).data.roles.almoco != null;
  allow write: if false;
}
```

- Mesmo predicado das regras de `eventos/{eventoId}` e `eventos/{eventoId}/reservas` (AD-030/AD-031).
- Regra-**irmã**: as regras do Firestore **não cascateiam** (AD-031) — a regra de `eventos/{eventoId}`
  não cobre a subcoleção `produtos`; precisa do match próprio. Hoje `produtos` cai no `deny-all` final,
  por isso o `onSnapshot` não funcionaria sem esta regra.
- `write: false` mantido — toda mutação passa pelo backend (Admin SDK ignora rules).
- **Deploy:** `firestore.rules` é publicado pelo job de deploy (`deploy.yaml`, passo firestore
  rules/indexes) ao mergear para `test`/`main`. Para validação local/preview, a regra precisa estar no
  emulador (reset do emulador recarrega `firestore.rules`). Conferir em `firebase.md` §5.

## Smoke end-to-end (Playwright)

**Aplica? Sim** — a feature adiciona superfície de mutação percorrida no browser (gestão de produtos na
tela da cozinha) + realtime; AD-023/L-001 exigem smoke que submete e asserta persistência.

O **guard de acesso** a `/almoco/cozinha` já está coberto por `frontend/e2e/cozinha.test.ts` (matriz
sem-role / almoco / gestao). **Não re-testar o guard.** O novo smoke (`frontend/e2e/cozinha-produtos.test.ts`)
foca em duas provas que faltam:

- **Matriz de acesso por role** (referência; já garantida por `cozinha.test.ts`, não duplicar):

  | Rota | almoco (`membro`) | gestao | sem-role |
  |------|-------------------|--------|----------|
  | `/almoco/cozinha` | acessa | acessa | redireciona p/ fora de `/almoco` |

- **Happy-path crítico (mutação):** logado como `almoco`, em `/almoco/cozinha` → criar sobremesa
  (nome + preço + quantidade) via o form do `ProdutosManager` → produto aparece na lista (asserção
  escopada em `[data-testid="produtos-manager"]`, espelhando `almoco-produtos.test.ts` para evitar
  colisão com outros inputs numéricos da página). Cobre J06/J13.
- **Realtime (prova do listener + regra):** com a tela da cozinha aberta, mutar um produto **por fora**
  via REST do emulador (`Bearer owner`) — ex.: PATCH `remaining` de um produto semeado → a lista da
  cozinha reflete sem reload. Espelha `caixa-tabela.test.ts` (mutação externa refletindo via
  `onSnapshot`), provando a nova regra de `firestore.rules` + `subscribeProdutos`.

**Seed:** reusa os roles existentes (`almoco`/`gestao`/`sem-role` em `users.ts`). Semeia **um** evento
`date >= hoje` (America/Toronto). Como a tela da cozinha seleciona o evento `date >= hoje` **mais
próximo**, o smoke deve **isolar a coleção `eventos` inteira** no `beforeAll` (limpar todos os docs +
subcoleção `produtos`, padrão `clearAllEventos` de `caixa.test.ts`) para o seed ser determinísticamente
o "próximo" — senão um evento pré-existente no emulador rouba a seleção (L-003). Idempotência: limpar
`produtos` da subcoleção antes de deletar o evento (emulador não cascateia — `almoco-produtos.test.ts`).

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/lib/realtime/produtos.ts` | `subscribeProdutos(eventoId, onData, onError)` — `onSnapshot` na subcoleção `eventos/{id}/produtos`, normalizando cada doc em `Produto`. Espelha `realtime/reservas.ts` (sem `signOut` no `onError`) |
| `frontend/src/lib/realtime/produtos.test.ts` | Vitest da normalização (doc.id injetado; `price`/`remaining` via `Number`; `category`; timestamps). Mocka `onSnapshot` como em `reservas`/`userDoc` se houver teste-base; senão testa a função `normalizeProduto` pura |
| `frontend/e2e/cozinha-produtos.test.ts` | Smoke: criar produto pela cozinha → persiste; mutação externa via REST reflete sem reload (realtime) |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `firestore.rules` | Adicionar match `eventos/{eventoId}/produtos/{produtoId}` com `read` p/ `roles.almoco`, `write: false` (regra-irmã, AD-031) |
| `frontend/src/lib/components/ProdutosManager.svelte` | (a) adicionar prop **opcional** `produtos?: Produto[]`; `lista = produtos ?? selfProdutos`; (b) self-load no `onMount` e refetch após mutação **só quando não controlado** (`produtos === undefined`) — tela de evento intocada; (c) ação rápida **Fechar** (`remaining:0`) e **Reabrir** (`remaining:1`, visível quando `remaining===0`), one-touch, gateadas por `editable`; (d) aviso não bloqueante de edição concorrente (R2): captura `updatedAt` ao abrir o editor; se a prop trouxer `updatedAt` mais novo do produto em edição, exibe "alterado em outro dispositivo". **Sem `onSnapshot` no componente** — listener é do pai |
| `frontend/src/routes/(app)/almoco/cozinha/+page.svelte` | Assinar `subscribeProdutos(evento.id)` (mais um listener, ao lado de evento/reservas; unsubscribe no `onDestroy`; reusa `erroListener`/`recarregar`); renderizar `<ProdutosManager eventoId={evento.id} editable={true} produtos={produtos} />` abaixo das seções existentes (véspera/dia/pools intocados) |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | Trocar o fetch único `produtos = await api.listProdutos(proximo.id)` (~L193) por `subscribeProdutos(proximo.id, …)` com unsubscribe no `onDestroy`; `produtos` segue `$state` reativo (menu de produtos + badges de `remaining` passam a atualizar ao vivo) |
| `frontend/src/lib/components/ProdutosManager.test.ts` | Se existir, atualizar mocks (não chama mais `listProdutos`/refetch); adicionar casos de Fechar/Reabrir. Se não existir, criar cobrindo Fechar (chama `updateProduto remaining:0`) e Reabrir |

## Dependências entre passos

- **Passo 1 (`firestore.rules`)** antes de qualquer teste de realtime — sem a regra o `onSnapshot`
  recebe `permission-denied`. É o primeiro passo (toca Firestore — convenção: Firestore antes de quem lê).
- **Passo 2 (`realtime/produtos.ts`)** antes de Passo 4 (`ProdutosManager` realtime) e Passo 6 (caixa
  realtime) — ambos importam `subscribeProdutos`.
- **Passo 4 (`ProdutosManager` prop controlada + fechar/reabrir + aviso R2)** antes de Passo 6 (cozinha
  injeta `produtos` e renderiza o componente) — a prop opcional precisa existir.
- **Passo 8 (smoke e2e)** por último — exige rules + componente + páginas prontos e `just all` de pé.

## Paralelização

- **Passo 2** (`realtime/produtos.ts` + seu teste) é independente do Passo 1 (rules) e pode rodar em
  paralelo — só a execução do teste de realtime depende da regra publicada no emulador.
- **Passo 4** (`ProdutosManager`) e **Passo 7** (caixa) tocam **arquivos diferentes** e ambos só
  dependem do Passo 2 → podem rodar em paralelo entre si. **Atenção a file locks:** Passo 4 e o Passo 5
  (teste do `ProdutosManager`) mexem no mesmo par de arquivos — manter sequenciais.
- **Passo 6** (cozinha page) depende do Passo 4; **não** paralelizar com ele.
- Smoke (Passo 8) é terminal — não paraleliza com nada.

## Riscos e questões em aberto

Riscos para o Critic (Fase 3) escrutinar:

- **R1 — RESOLVIDO (dona, 2026-06-13): tela de edição de evento NÃO tem realtime.** Realtime é só para
  reservas/caixa/cozinha. Design ajustado: `ProdutosManager` é controlado-opcional — a tela de evento
  usa o modo **não controlado** (self-load, byte-idêntico ao atual); só cozinha/caixa assinam listener.
  Para o Critic: confirmar que o modo não controlado preserva exatamente o comportamento atual (1 fetch
  no mount + refetch após mutação) e que a tela de evento não passa a prop `produtos`.
- **R2 — RESOLVIDO (dona, 2026-06-13): avisar o usuário da edição concorrente.** Em vez de last-write-
  wins silencioso, o componente exibe aviso não bloqueante quando o produto em edição muda em outro
  dispositivo (compara `updatedAt` capturado ao abrir o editor vs. o da prop). Para o Critic: confirmar
  que (a) `editingId` e os campos locais sobrevivem ao snapshot (não resetar edição), (b) `updatedAt`
  está normalizado no `subscribeProdutos` para a comparação funcionar, (c) o aviso não dispara no modo
  não controlado.
- **R3 — RESOLVIDO (dona, 2026-06-13): Reabrir com `remaining = 1`** (one-touch). Satisfaz
  BR-ALM-PRD-010 (1 > 0). Cozinha ajusta para mais via editor se precisar.
- **R4 — Caixa realtime: `produtos` passa a chegar assíncrono via listener** em vez de `await` no
  `onMount`. Conferir que nada na página do caixa assume `produtos` já populado sincronamente após o
  `onMount` (ex.: derivações que rodam antes do 1º snapshot). O `$state` inicia `[]` — derivações devem
  tolerar lista vazia no 1º tick (já é o caso hoje durante o `await`).
- **R5 — `onError` do listener de produtos** não deve forçar `signOut` (espelhar `reservas.ts`). Em
  três telas agora (cozinha via componente, caixa, evento via componente) o padrão precisa ser
  consistente: snackbar + "Recarregar", nunca deslogar.
- **R6 — Garantia de unsubscribe.** `ProdutosManager` deve cancelar o listener no `onDestroy`; o caixa
  idem. Listener órfão vaza e dispara callbacks após a navegação.

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente (reuso de endpoints AD-024; listener espelha AD-030/AD-031)
- [x] Contrato de API definido — nenhuma rota nova; endpoints reusados documentados
- [x] Mudança de Firestore identificada — nova regra de read em `produtos` (sem schema/index novo)
- [x] Auth + checagem de role antes de I/O — já garantido no backend (`requireAlmoco`); rule por `roles.almoco`
- [x] Mutação com audit usa transação — já é assim no backend (AD-002); frontend não escreve direto
- [x] CORS — sem mudança de origin
- [x] Plano de teste cobre: vitest da normalização do listener + casos Fechar/Reabrir do componente; smoke e2e de mutação + realtime
- [x] Smoke e2e decidido — aplica; escopo = happy-path de criação + prova de realtime; guard reusa `cozinha.test.ts`
- [x] Nenhum passo modifica vários arquivos não relacionados — passos atômicos por arquivo
- [x] Paralelização e file locks declarados (Passo 4 vs teste do componente = sequenciais)
- [x] Frontend: listener com `onError` sem `signOut`, unsubscribe no `onDestroy`, store/estado reativo; guards reativos da rota já existentes intocados
- [x] pt-BR em mensagens de erro (reusa as do backend + snackbars do componente)
