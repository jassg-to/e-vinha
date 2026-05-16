# Tasks: Cozinha — visão de preparo, pools de walk-in e realtime

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Firestore (rules)
- [x] Passo 1: `firestore.rules` — adicionar `match /eventos/{eventoId}` (doc do evento, **não** a
  subcoleção) com `allow read` para `request.auth != null && roles.almoco != null` (mesmo predicado de
  `get(.../users/$(uid)).data.roles.almoco != null` da regra de reservas) e `allow write: if false`.
  **Inserir como bloco irmão entre a regra `match /audit/{docId}` e a regra
  `match /eventos/{eventoId}/reservas/{reservaId}`** — nunca aninhar dentro do bloco de reservas (regras
  não cascateiam; indentação errada quebra ambas). Done: regra presente no nível certo; subcoleções
  `reservas`/`produtos` intocadas.

### Camada: Backend (types/service/handler)
- [x] Passo 2: `backend/internal/almoco/types.go` — adicionar ao struct `Evento` os campos
  `TradicionalWalkinRemaining *int`, `SimplesWalkinRemaining *int`, `VeganWalkinRemaining *int` (tags
  `json` camelCase) com comentário do gate de modo (nil = véspera). Done: struct compila.
- [x] Passo 3: `backend/internal/almoco/service.go` — (a) helper `toIntPtr(v interface{}) *int`;
  (b) `snapToEvento` **lê** os 3 pools via `toIntPtr`; (c) `eventoData` **grava** os 3 (nil→Firestore
  Null). **Não** alterar `CreateEvento`/`UpdateEvento`. ⚠️ Os sub-itens (b) e (c) são done-criteria
  **independentes**: o `eventoData` atual (service.go ~§eventoData) **não** tem os pools, e o
  `tx.Set(eventoData(ev))` do `UpdateEvento` (editar preço) gravaria `null` nas chaves ausentes — zerando
  pools e reabrindo a véspera (Risco 3). Conferir os DOIS na mesma revisão. Done: `go vet` limpo; pools
  persistem e leem round-trip; editar preço (Passo 8) preserva pools.
- [x] Passo 4: `backend/internal/almoco/pools_service.go` — `UpdatePoolsPayload` (3 `*int`) +
  `UpdatePools(ctx, actorUID, callerRoles, id, p)`: `requireAlmoco` → valida (`≥0`, ao menos um campo)
  → `RunTransaction` (`tx.Get` 404 → aplica campos informados → `tx.Set(eventoData(ev))` → `tx.Create`
  audit `"pools de walk-in atualizadas"`) → devolve `*Evento`. Mensagens pt-BR. Done: compila.
- [x] Passo 5: `backend/internal/almoco/handler.go` — rota `r.Patch("/eventos/{id}/pools",
  h.updatePools)` no grupo `InjectCallerRoles` + handler fino `updatePools` (decode →
  `svc.UpdatePools` → `writeJSON(200)` / `writeServiceError`). Done: rota registrada.

### Camada: Backend tests
- [x] Passo 6: `backend/internal/almoco/pools_service_test.go` — service sem emulator (client `nil`):
  403 sem `roles.almoco`; 400 corpo vazio (nenhum campo); 400 valor negativo. Done: `go test` passa.
- [x] Passo 7: `backend/internal/almoco/pools_handler_test.go` — httptest: 200 happy-path (mock/role
  injetado), 400 corpo inválido, mapeamento de status. Done: passa.
- [x] Passo 8: `backend/internal/almoco/pools_integration_test.go` — emulator: abrir o dia (3 pools
  `null`→valor + transição de modo), editar 1 pool isolada (outras 2 intactas), pool=0, 404 evento
  inexistente, audit na mesma tx, **editar preço via `UpdateEvento` preserva pools**. Arquivo de
  integração **separado** com o guard de emulator do projeto (`net.DialTimeout` → `t.Skip`, AD-008) —
  não misturar com os unit tests do Passo 6. Done: passa com emulator.

### Camada: Frontend (tipos/api/stores)
- [x] Passo 9: `frontend/src/lib/types.ts` — adicionar à interface `Evento` os 3 campos
  `tradicionalWalkinRemaining: number | null`, `simplesWalkinRemaining: number | null`,
  `veganWalkinRemaining: number | null`. Done: `npm run check` limpo.
- [x] Passo 10: `frontend/src/lib/api.ts` — `UpdatePoolsPayload` (3 `number` opcionais) +
  `api.updatePools(eventoId, payload)` (PATCH `/api/v1/almoco/eventos/{id}/pools`). Done: tipa.
- [x] Passo 11: `frontend/src/lib/realtime/evento.ts` — `subscribeEvento(eventoId, onData, onError)`:
  `onSnapshot` em `doc(db, "eventos", eventoId)`, **normalização do `Evento` completo** campo a campo
  (espelha `normalizeReserva`): `id` do `doc.id`, todos os `preco*`, `meatCapacity`/`veganCapacity`,
  `meatRemaining`/`veganRemaining` (`number`, podem ser fracionários), `reservationsOpen`,
  `createdAt`/`updatedAt` via `toIso`, **e os 3 pools** (`number|null`). **Não** devolver objeto parcial
  só com pools — o caixa deriva `aPagar` dos preços do `evento` e quebraria. `onError` **sem** `signOut`.
  Done: `npm run check` limpo; objeto devolvido satisfaz a interface `Evento` inteira.
- [x] Passo 12: `frontend/src/lib/cozinhaPreparo.ts` — `totaisVespera(reservas)` (matriz tipo ×
  categoria com `Σ qtd × peso` + total por tipo) e `naoChegaramPorTipo(reservas)` (Σ pratos dine-in
  de reservas `checkedInAt===null` com `hasDineIn`, por tipo). **Importar `hasDineIn` de
  `$lib/caixaTable`** — não re-implementar inline (evita divergência da definição dine-in =
  adulto|infantil). Constante de peso local (`infantil → 0.5`, demais → 1.0; espelha `categoriaWeight`
  do Go). Done: exporta funções puras tipadas.

### Camada: Frontend (rotas/componentes)
- [x] Passo 13: `frontend/src/routes/(app)/almoco/cozinha/+page.svelte` — painel mobile-first:
  `onMount` escolhe evento `date >= hoje` mais próximo (via `api.listEventos`), abre `subscribeEvento`
  + `subscribeReservas`; modo derivado de `tradicionalWalkinRemaining === null`; **véspera** = matriz
  da `cozinhaPreparo`; **dia** = "não chegaram" + pools editáveis (`api.updatePools` por tipo) com
  "FECHADO" em 0 e sinal de overbooking em <0; "abrir o dia" seta os 3; banner de erro + "Recarregar";
  `onDestroy` cancela **os dois** listeners. Done: `npm run lint && npm run check` limpos.
- [x] Passo 14: `frontend/src/routes/(app)/almoco/caixa/+page.svelte` — adicionar `subscribeEvento`
  (mantém `listEventos` no `onMount` só para escolher o evento; listener mantém `evento` fresco) +
  display **read-only** das vagas walk-in no modo dia (chips no cabeçalho); **segundo `unsubscribe`
  dedicado** (ex.: `unsubscribeEvento`) — o `onDestroy` cancela **os dois** listeners, e `recarregar()`
  reinicia **os dois**. Mecânica: hoje `iniciarListener(id)` só inicia `subscribeReservas`; refatorar
  para `iniciarListeners(id)` (plural) que abre `subscribeReservas` **e** `subscribeEvento`, e fazer
  `recarregar()` chamar essa função (senão o listener do evento fica órfão no reload). Sem
  edição/decremento. Done: lint/check limpos; pools chegam em realtime; nenhum listener órfão.
- [x] Passo 15: `frontend/src/routes/(app)/almoco/+page.svelte` — habilitar card "Cozinha":
  `href: "/almoco/cozinha"`, remover `disabled` e "em breve". Done: card navega.

### Camada: Frontend tests
- [x] Passo 16: `frontend/src/lib/cozinhaPreparo.test.ts` — Vitest: peso de infantil (0.5); takeout
  conta na véspera; reserva só-takeout não conta em "não chegaram"; not-arrived dine-in conta; vazio =
  0 por tipo; **reserva mista (item dine-in + item takeout no mesmo doc)** — ambos contam na véspera,
  mas só o item dine-in conta em "não chegaram". Done: `just test-web` passa.

### Camada: Smoke e2e (Playwright)
- [x] Passo 17: `frontend/e2e/cozinha.test.ts` — matriz de acesso de `/almoco/cozinha`: `sem-role`
  redireciona fora de `/almoco`; `almoco` e `gestao` acessam (asserção tolerante ao estado "sem
  evento", verificando montagem sob o role). **Copiar o padrão exato de `e2e/smoke.test.ts`**: importar
  `test` de `./fixtures/index.ts`, `test.use({ role })`, `authedPage`, e `await expect(page).toHaveURL`
  / `not.toHaveURL(/\/almoco/)` após o `goto` (o guard é assíncrono — Firebase resolve depois). Reusa
  seeds de `e2e/users.ts` (`almoco` = `{ almoco: "trabalhador" }`, `gestao` tem `almoco`). Done: smoke
  passa com `just all`.

### Camada: Config / deploy
- [x] Passo 18: Deploy de `firestore.rules` (firebase.md §5) — `firebase deploy --only
  firestore:rules` no ambiente alvo. Done: regra do doc `eventos/{eventoId}` ativa; `onSnapshot` do doc
  funciona no SPA. (Sem env var nova; sem secret de workflow.)

### Camada: Documentação (decisões)
- [x] Passo 19 — Registrar AD em `specs/STATE.md`.
  - `specs/STATE.md` — adicionar **AD-031** (próxima livre, ver §topo): endpoint dedicado
    `PATCH /almoco/eventos/{id}/pools` separado do `PATCH /eventos/{id}` de evento — separa metadados de
    evento (janela 90d, proximidade ±14d) da escrita de pool de alta frequência da cozinha; mutação +
    audit na mesma transação (reforça AD-002) e regra de read do doc do evento (reforça AD-030).
    Atualizar o ponteiro "Próxima entrada disponível" para AD-032.
  - As business rules (BR-ALM-EVT-015–020, BR-ALM-CXA-003/004) **já estão revisadas** em
    `docs/business-rules/almoco-fraterno/{eventos,caixa}.md` (2026-06-10) — **não** reescrever; só
    verificar que continuam coerentes com o implementado.
  - Validação: `grep -n "AD-031" specs/STATE.md` retorna a nova entrada.
