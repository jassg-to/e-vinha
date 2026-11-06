# Eval Report: Lista de pagamentos com revogação e edição

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Backend rodado contra o emulador vivo da dona (8080/9099, `just all` ativo) com aprovação dela;
> Playwright globalSetup re-semeou os 4 users (incl. `adm@in`) idempotente — re-seed L-005 satisfeito.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (go vet) | ✅ 0 erros |
| Backend tests **sob emulador** (FIRESTORE_EMULATOR_HOST=localhost:8080) | ✅ todos passaram |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ todos os `TestIntegration_RevokePayment_*` / `_EditPayment_*` `--- PASS` |
| Backend coverage (pacote `almoco`, com emulador) | ✅ 83.0% ≥ 70% |
| Frontend lint (prettier + eslint) | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros / 0 warnings (539 arquivos) |
| Frontend build (adapter-static) | ✅ limpo |
| Frontend tests (vitest) | ✅ 205 passou (16 arquivos; PaymentList 6, api 26) |
| E2E Playwright (smoke de revogação no caixa, sob `just all`) | ✅ 12/12 caixa passaram, incl. `caixa.test.ts:266` (registrar → lista → revogar → confirmar → A pagar volta) |
| Firestore rules | ✅ sem mudança (nenhuma coleção/index novo) |

Detalhe dos novos testes de pagamento (todos `--- PASS`, nenhum SKIP):
- Service (sem emulador, client `nil`): `TestRevokePayment_NoAlmocoForbidden`, `TestEditPayment_NoAlmocoForbidden`, `TestEditPayment_InvalidMethod_Returns400`, `TestEditPayment_ZeroAmount_Returns400`, `TestEditPayment_NegativeAmount_Returns400`
- Handler (emulator-gated): `TestHandler_{Revoke,Edit}Payment_NonNumericIndex_Returns400`, `TestHandler_{Revoke,Edit}Payment_MalformedBody_Returns400`
- Integration: `TestIntegration_RevokePayment_Happy_RemoveEntradaRecomputa`, `_409_ExpectedDivergente`, `_409_ExpectedCountDivergente`, `_409_IndexForaDeRange`, `_409_IndexNegativo`; `TestIntegration_EditPayment_Happy_TrocaMetodoValorRecomputa`, `_409_Mismatch`

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Tipos `reserva_types.go:39-51`; rotas DELETE/PATCH `handler.go:45-46`; assinaturas `reserva_service.go:387/448`; `api.ts` interfaces + métodos |
| COMPORTAMENTO | ✅ | Estado vazio `PaymentList.svelte:81-82`; confirmação inline `:61-78`; posicional; recompute `aPagar` `reserva_service.go:434/500`; audit atômico `:429/495`; 409 exibe `err.message`; caixa onSnapshot; reservas `replaceReserva`/409→`listReservas` |
| EDGE CASES | ⚠️ | Idênticos, range, negativo, mismatch, fora-da-janela, doação cobertos. Faltam testes de "revogar o último → array vazio" e "revogar até `aPagar` negativo" (F3) |
| TESTS | ⚠️ | 403/400 service sem emulador; integration 409 (4 revoke, 1 edit). Falta 409 range/negativo para `EditPayment` (F1) e 409 de `editPayment` no `api.test.ts` (F2) |
| PADRÕES | ✅ | `requireAlmoco` 1º `:389/450`; `validateSinglePayment` pré-I/O `:454`; `actorUID` do middleware nunca do body `reserva_handler.go:134/156`; `RunTransaction` mutação+audit juntos; `type="text" inputmode="decimal"` `PaymentList.svelte:101-103`; componente burro |
| SEGURANÇA | ✅ | Rotas em `r.Group(InjectCallerRoles)` `handler.go:29-50`; guard duplo de concorrência `:414-418/479-483`; body validado; sem credencial em log |
| CONFIG | ✅ | Nenhuma env var nova, sem mudança de deploy |
| NO EXTRAS | ✅ | `Payment` permanece `{method, amount}` `reserva_types.go:25-28`; sem lista na tela de detalhe; sem mudança schema/rules |
| E2E | ⚠️ | Smoke de revogação completo `caixa.test.ts:266`. Edição inline (`editPayment`) não tem cobertura e2e (F4) |

## Findings

Todos os achados são **gaps de cobertura de teste**, não bugs funcionais. O núcleo crítico (contrato, comportamento, padrões, segurança, atomicidade) está ✅.

- **⚠️ F1 — Integration ausente: 409 index fora de range / negativo para `EditPayment`.** `reserva_integration_test.go` tem `TestIntegration_EditPayment_Happy` (`:1049`) e `_409_Mismatch` (`:1120`), mas nenhum equivalente aos `TestIntegration_RevokePayment_409_IndexForaDeRange` (`:996`) / `_409_IndexNegativo` (`:1021`). O guard de range é idêntico ao do revoke (compartilha o mesmo padrão de código), então o ramo é exercitado indiretamente — gap de simetria, não caminho não-testado.
- **⚠️ F2 — `api.test.ts` não testa 409 de `editPayment`.** `api.test.ts:505` testa `revokePayment` expondo `status: 409`; `editPayment` tem só o teste de happy-path (`:479`). Mesmo `apiFetch`/repasse de `status` que o revoke — cobertura assimétrica.
- **⚠️ F3 — "revogar o único pagamento → `payments` vazio → `aPagar` volta ao total" não verificado em integration.** `TestIntegration_RevokePayment_Happy` parte de 2 pagamentos e confirma que 1 restou; não há caso que zere o array. O ramo UI `{#if payments.length === 0}` existe mas sem teste de integração que esvazie o array.
- **⚠️ F4 — E2E não exercita `editPayment`.** `caixa.test.ts` cobre o ciclo de revogação completo; o fluxo de edição inline (abrir edição → alterar método/valor → confirmar → `aPagar` atualizado) não tem smoke e2e. O Architect previu o smoke de revogação explicitamente (não exigiu edit), mas a operação de edição fica sem cobertura de browser.

## Veredito

- [ ] **PASS** — todos os critérios ✅, pronto para arquivar
- [x] **PARTIAL PASS** — apenas ⚠️ (4 gaps de cobertura de teste), sem blockers. Pode arquivar com gaps anotados ou consertar primeiro.
- [ ] **FAIL** — nenhum ❌.
