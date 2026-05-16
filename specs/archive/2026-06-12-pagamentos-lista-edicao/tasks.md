# Tasks: Lista de pagamentos com revogação e edição

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Firestore (rules / indexes)
- Sem mudança — `payments[]` já existe sob `reservas/{id}`, já legível via `onSnapshot`; sem coleção/index/rule nova.

### Camada: Backend (types/service/handler)
- [x] Passo 1: `reserva_types.go` — add `RevokePaymentPayload { Expected Payment; ExpectedCount int }` e `EditPaymentPayload { Expected Payment; ExpectedCount int; Method string; Amount int }`.
- [x] Passo 2: `reserva_service.go` — extrair `validateSinglePayment(p Payment) error` (método válido + amount>0) e fazer `validatePaymentPayload` usá-la; add `RevokePayment` (requireAlmoco → RunTransaction: getEvento/checkEditWindow/get reserva; guard de concorrência `len(payments)==ExpectedCount` **e** `index < 0 || index >= len(payments)` → 409 (R1-W2) **e** `payments[index]==Expected` senão 409; remover entrada; `tx.Set(reservaData)` + audit descritivo; recomputar aPagar).
- [x] Passo 3: `reserva_service.go` — add `EditPayment` (requireAlmoco; `validateSinglePayment` do novo valor pré-I/O; RunTransaction: mesmo guard de count+range+expected → 409; substituir `payments[index]`; `tx.Set` + audit antes→depois; recomputar aPagar). (Serial após Passo 2 — mesmo arquivo.)
- [x] Passo 4: `reserva_handler.go` — add `revokePayment` e `editPayment`; parsear `{index}` via `strconv.Atoi` → 400 `"índice de pagamento inválido"`; decodificar body → 400; chamar service; `writeJSON(200, reserva)`.
- [x] Passo 5: `handler.go` — registrar `r.Delete(".../pagamentos/{index}", h.revokePayment)` e `r.Patch(".../pagamentos/{index}", h.editPayment)`.

### Camada: Backend tests
- [x] Passo 6: `reserva_service_test.go` — `RevokePayment`/`EditPayment` retornam 403 sem `roles.almoco` (client `nil`); `EditPayment` retorna 400 p/ método inválido e amount≤0 (client `nil`, **com papel `roles.almoco` válido** para que a validação aflore antes do 403 — R1-N1).
- [x] Passo 7: `handler_test.go` — `{index}` não-numérico → 400; body inválido → 400; mapeamento HTTPError→status nas duas rotas. **Estes testes montam o router completo (`buildHandlerRouter`), que aplica `InjectCallerRoles` → exige client Firestore real → são httptest emulator-gated** (seguir o padrão de `TestHandler_CreateEvento_MalformedBody_Returns400`: `newTestClient(t)` + `seedUserDoc` com `{"almoco":"membro"}`; pulam sem emulador, como os pares). **NÃO** afirmar "sem emulador" — só o caso 401 (auth antes de I/O) roda emulator-free, e não se aplica aqui (R2-B1).
- [x] Passo 8: `reserva_integration_test.go` — Revoke: happy (2 pagamentos → revoga index 0 → len 1, aPagar recomputado, **audit criado com action contendo método+valor revogado** — R1-N2); 409 `expected` divergente; 409 `expectedCount` divergente (compõe c/ remoção de duplicado); 409 index fora de range (incl. `index = -1` — R1-W2). Edit: happy (troca método/valor → aPagar recomputado, **audit criado com action no formato antes→depois** — R1-N2); 409 mismatch.

### Camada: Frontend (api/componentes/rotas)
- [x] Passo 9: `api.ts` — add interfaces `RevokePaymentPayload`/`EditPaymentPayload` (com `expectedCount`); `revokePayment(eventoId, reservaId, index, payload)` (DELETE+body) e `editPayment(...)` (PATCH+body), ambos `Promise<Reserva>`.
- [x] Passo 10: `PaymentList.svelte` (novo) — props reativas via `$props()` `{ payments, disabled, onrevoke, onedit }` (R2-W2: `payments` reativa para re-render no ramo de sucesso); uma linha por pagamento: label pt-BR (Dinheiro/Square/E-transfer) + `formatCAD(amount)`; botão editar (revela select método + input `type="text" inputmode="decimal"` + `parseCADToCents`) emitindo `onedit(index, expected, novo)`; botão revogar com confirmação inline emitindo `onrevoke(index, expected)`; estado vazio discreto quando `payments.length===0`. As páginas anexam `expectedCount = payments.length` ao montar o payload.
- [x] Passo 11: `caixa/+page.svelte` — renderizar `PaymentList` na área expandida de pagamento (acima do `PaymentForm`); `onRevokePayment`/`onEditPayment` chamando a API (sem patch manual — `onSnapshot` reflete), `emAndamento` por reserva, snackbar; em erro exibir `err.message` (mostra a mensagem do backend — distingue concorrência de janela-de-edição, ambos 409 — R1-W1), **não** hardcodar "recarregue".
- [x] Passo 12: `reservas/+page.svelte` — renderizar `PaymentList` **dentro de `.item-pagamento`, acima do `PaymentForm`** (área expandível atrás do toggle "Registrar pagamento" — R2-W1); handlers chamando a API + `replaceReserva(updated)`; em erro exibir `err.message` (R1-W1); no 409 disparar `listReservas` p/ ressincronizar. Ramo de sucesso conta com reatividade de prop (`payments` via `$props()`); remontar via `{#if}` é salvaguarda do ramo 409 (R2-W2).

### Camada: Frontend tests
- [x] Passo 13: `PaymentList.test.ts` (novo) — render com labels pt-BR + valores; clicar revogar mostra confirmação e então emite `onrevoke(index, expected)`; clicar editar revela campos e emite `onedit`; `payments` vazio → estado vazio.
- [x] Passo 14: `api.test.ts` — `revokePayment`/`editPayment` batem URL `.../pagamentos/{index}` com método+body corretos; erro 409 expõe `status`.

### Camada: Smoke e2e (Playwright)
- [x] Passo 15: `frontend/e2e/caixa.test.ts` — happy-path: como usuário `roles.almoco` em `/almoco/caixa`, registrar pagamento → aparece na lista → revogar → confirmar → entrada some e `A pagar` volta. Reusa seed existente.

### Camada: Config / deploy
- Sem env var nova, sem secret, sem mudança de deploy.
