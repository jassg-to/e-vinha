# Tasks: caixa-checkin-pagamentos

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Firestore (rules / indexes)
- [ ] _(nenhum)_ — sem mudança de schema, index ou rules (campos `payments[]`/`checkedInAt` já existem)

### Camada: Backend (types/service/handler)
- [x] Passo 1: `reserva_types.go` — adicionar `RegisterPaymentPayload{ Payments []Payment }`; atualizar comentários de `Payment` e `Reserva` que afirmam "sempre vazio/null nesta mordida"
- [x] Passo 2: `reserva_service.go` — `validatePaymentPayload` (não-vazio; method válido; amount>0) + `RegisterPayment` (RunTransaction: lê reserva via `snapToReserva`+evento, `r.Payments = append(...)`, `r.UpdatedAt = now`, **`tx.Set(reservaRef, reservaData(r))`** + audit; recomputa `aPagar`). **NÃO** usar `tx.Update{Path:"payments", Value: []Payment{}}` — `Payment` não tem tag `firestore:`, serializaria `Method`/`Amount` maiúsculos e `snapToReserva` leria vazio (R1-B1). `tx.Set(reservaData(r))` reusa o serializador minúsculo correto, espelha `UpdateReserva`
- [x] Passo 3: `reserva_service.go` — `SetCheckin` (RunTransaction: lê reserva via `snapToReserva`+evento, `r.CheckedInAt = &now`, `r.UpdatedAt = now`, `tx.Set(reservaRef, reservaData(r))` + audit) e `UnsetCheckin` (`r.CheckedInAt = nil`, idem); ambos recomputam `aPagar`. Mesma forma de escrita do Passo 2 (`tx.Set(reservaData(r))`, não `tx.Update` por path)
- [x] Passo 4: `reserva_service.go` — `DeleteReserva`: trava RSV-015. Após `reserva := snapToReserva(rSnap)` (na seção de LEITURAS) e antes das escritas, checar `reserva.CheckedInAt != nil` → `409 "não é possível cancelar uma reserva com check-in"` (R2-B2: o campo do struct, não `data["checkedInAt"]`). Remover o comentário de divergência temporária da linha ~271
- [x] Passo 5: `reserva_handler.go` — handlers `registerPayment`, `checkIn`, `undoCheckIn` (parse → service → encode; pagamento decodifica body, check-in não). `actorUID := mw.UIDFromContext(r.Context())` em cada um — passar ao service para o audit (R2-W1: nunca do body; o compilador não pega `actorUID` esquecido → audit órfão com UID vazio). `eventoID`/`reservaID` via `chi.URLParam`; roles via `rolesFromCtx(r.Context())`, como em `createReserva`/`deleteReserva`
- [x] Passo 6: `handler.go` — registrar 3 rotas em `Router()` dentro do grupo `InjectCallerRoles`

### Camada: Backend tests
- [x] Passo 7: `reserva_service_test.go` — sem emulator: `validatePaymentPayload` (vazio/amount≤0/method inválido), 403 sem `roles.almoco` nas 3 operações. Arquivo já é `package almoco` (interno) — testar `validatePaymentPayload` (unexported) exige isso; não mover p/ `almoco_test` (R2-W4). Permissão usa `nil` client + role stub (sem emulator)
- [x] Passo 8: `reserva_handler_test.go` — httptest: 200/400 (body inválido no pagamento), roteamento das 3 rotas, propagação de status do service
- [x] Passo 9: `reserva_integration_test.go` — emulator: pagamento muda `payments[]`+`aPagar` (incl. excesso→negativo); check-in/undo mudam `checkedInAt`; cancelar com check-in→409; audit gravado na mesma tx

### Camada: Frontend (stores/rotas/componentes)
- [x] Passo 10: `api.ts` — tipo `RegisterPaymentPayload` + métodos `registerPayment`, `checkIn`, `undoCheckIn`
- [x] Passo 11: `format.ts` — helper de classificação de `aPagar` (devendo/quitado/doação) se não houver equivalente (verificar antes)
- [x] Passo 12: `PaymentForm.svelte` (novo) — form inline 3 métodos×valor, filtra zeros, emite ao submeter. Campos de valor são moeda: `TextField` `inputmode="decimal"` + `bind:value` a **string** + `parseCADToCents` no submit (espelha `eventos/novo`); **nunca** `type="number" bind:value` (R1-W1, gotcha de coerção invisível ao svelte-check)
- [x] Passo 13: `almoco/caixa/+page.svelte` (novo) — redireciona p/ lista de reservas do próximo evento (espelha `almoco/reservas/+page.svelte`)
- [x] Passo 14: `almoco/+page.svelte` — ativar card "Caixa" (remove `disabled`, add `href: "/almoco/caixa"`)
- [x] Passo 15: `eventos/[id]/reservas/+page.svelte` — por linha: `aPagar` com indicador de estado + botão check-in (toggle) + área de pagamento (`PaymentForm`); substitui reserva local pela resposta da API. Reestruturar a linha para que check-in/pagamento NÃO fiquem aninhados dentro do `<button class="item-btn">` de navegação (interativo aninhado, R1-W2) — botão de navegação e ações como irmãos
- [x] Passo 16: `eventos/[id]/reservas/[reservaId]/+page.svelte` — esconder "Cancelar reserva" quando `checkedInAt != null`

### Camada: Frontend tests
- [x] Passo 17: Vitest — se houver lógica testável extraída (helper de `aPagar` em `format.ts`, filtro de zeros do `PaymentForm`), cobrir com unit test

### Camada: Smoke e2e (Playwright)
- [x] Passo 18: `frontend/e2e/caixa.test.ts` — seed evento+1 reserva; acesso `/almoco/caixa` como almoco; happy-path: registrar pagamento (aPagar diminui) → check-in (cancelar some, RSV-015) → desfazer check-in; cleanup idempotente (padrão de `reservas.test.ts`). **Seed da reserva (R2-W2):** `reservas.test.ts` semeia só o **evento** via REST do emulador; a reserva lá é criada pela UI. Para `caixa.test.ts`, criar a reserva-alvo no `beforeAll` via REST do emulador num doc de `eventos/{id}/reservas/{docId}` (Firestore REST typed fields: `name` stringValue, `items` arrayValue de mapValue, `payments` arrayValue vazio, `checkedInAt` nullValue, `extraCharge`/`createdAt`/`createdBy`/`updatedAt`, etc.) **ou** criar a reserva pela UI como passo 0 do teste. Não há padrão de seed de subcoleção pré-existente — escolher uma das duas e documentar no topo do arquivo. Cleanup já cobre a subcoleção `reservas` (mesmo padrão de `clearEventoSemeado`)

### Camada: Config / deploy
- [ ] _(nenhum)_ — sem env var nova, sem secret, sem mudança de CORS
