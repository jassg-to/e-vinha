# Eval Report: caixa-checkin-pagamentos

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco (subagente sonnet).
> Data: 2026-06-07.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (emulador já no ar em :8080; `FIRESTORE_EMULATOR_HOST` setado) | ✅ pacote `almoco` `ok` |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ `RegisterPayment_AppendsMudaAPagar`, `RegisterPayment_ExcessoNegativo`, `SetCheckin_SetaCheckedInAt`, `UnsetCheckin_LimpaCheckedInAt`, `DeleteReserva_RSV015_CheckInBloqueiaCancel` todos `--- PASS` |
| Backend coverage (pacote `almoco`, sob emulador) | ✅ 82.0% ≥ 70% |
| Frontend lint (`npm run lint`) | ✅ prettier + eslint limpos |
| Frontend svelte-check (`npm run check`) | ✅ 0 erros / 0 warnings (491 arquivos) |
| Frontend build (`npm run build`) | ✅ limpo (adapter-static) |
| Frontend tests (`npx vitest run`) | ✅ 89 passou / 9 arquivos |
| E2E Playwright (smoke de submit) | ✅ **executado** (api :8081 + dev :5173 + emulador completo) — `caixa.test.ts` 2/2 e suíte inteira 13/13. Happy-path exercita 2 pagamentos ($25→$15→$10) + check-in + RSV-015 + undo preservando aPagar. Redirect inicialmente falhou por **fragilidade de isolação** (evento pré-existente em 'hoje' vencia o seed de hoje+7) — corrigido com `clearAllEventos()` no beforeAll; lógica do redirect estava correta |
| Firestore rules (carregam no emulator) | ✅ N/A — nenhuma coleção nova; sem mudança de rules (campos já existem no doc da reserva) |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos a criar/modificar presentes; 3 rotas registradas dentro de `InjectCallerRoles` (handler.go:43-45) |
| COMPORTAMENTO | ✅ | Pagamento append, aPagar recalc, excesso→negativo, check-in set/unset, trava RSV-015 + UI esconde cancelar — todos presentes |
| EDGE CASES | ⚠️ | 4/7 com teste explícito; 3 corretos no código mas sem teste de cenário (aPagar=0 aceita pagamento; undo após pagamento; check-in de reserva takeout) |
| TESTS | ⚠️ | Service sem emulator (nil client/role stub) ✅; integration ✅; gaps: 403 de `checkIn`/`undoCheckIn` não coberto via httptest; audit assertado só para `RegisterPayment` |
| PADRÕES | ✅ | `tx.Set(reservaData(r))` (R1-B1); mutação+audit na mesma tx (AD-002); actorUID do middleware; requireAlmoco antes de I/O; input string+parseCADToCents (R1-W1); interativo não-aninhado (R1-W2) |
| SEGURANÇA | ✅ | Rotas sob `InjectCallerRoles`; `requireAlmoco` em cada operação; body validado antes de I/O; sem credencial em log; sem coleção nova |
| CONFIG | ✅ | Nenhuma env var nova, sem secret, sem mudança de CORS |
| NO EXTRAS | ✅ | Sem delete/edit de pagamento, sem onSnapshot, sem busca/filtro, sem divisão — nada fora do escopo |
| E2E | ⚠️ | Arquivo existe e exercita submit (preenche valor → submete → asserta aPagar diminuiu) + check-in + RSV-015 + cleanup idempotente; gaps: múltiplos eventos de pagamento e aPagar=0 não exercitados; seletor `.last()` para o submit é frágil. Não executado neste gate. |

## Findings

Nenhum ❌. Cinco ⚠️ — todos lacunas de cobertura de teste, nenhum bug de corretude. **Todos resolvidos em 2026-06-07 (Coder follow-up).**

- **F1 — EDGE CASES (`reserva_integration_test.go`):** sem integration test para (a) aPagar=0 aceita pagamento adicional; (b) check-in → pagamento → desfazer check-in encadeados (independência inferida, não demonstrada); (c) reserva 100% takeout faz check-in. Código correto, cenários sem cobertura explícita.
  - ✅ **Resolvido:** `TestIntegration_RegisterPayment_APagarZeroAceitaPagamento` (a), `TestIntegration_Checkin_Pagamento_UndoCheckin_Encadeados` (b, asserta payments preservados após undo), `TestIntegration_SetCheckin_TakeoutCompleto` (c). Todos `--- PASS` sob emulador.
- **F2 — TESTS (`reserva_handler_test.go`):** handler tests cobrem 401 para `checkIn`/`undoCheckIn` mas não cobrem **403 sem role** via httptest. `registerPayment` tem ambos — inconsistência de cobertura.
  - ✅ **Resolvido:** `TestHandler_CheckIn_NoAlmocoRole_Returns403` + `TestHandler_UndoCheckIn_NoAlmocoRole_Returns403`. As 3 operações agora têm 401 e 403.
- **F3 — TESTS (`reserva_integration_test.go`):** audit verificado só para `RegisterPayment`. Sem assertion de audit para `SetCheckin`/`UnsetCheckin`, embora o spec exija audit nas 3 operações.
  - ✅ **Resolvido:** `TestIntegration_Checkin_Undo_AuditGravado` asserta exatamente +2 entradas de audit após check-in + undo (baseline pós-criação).
- **F4 — E2E (`caixa.test.ts`):** edge case "múltiplos eventos de pagamento → cada evento preservado" não exercitado (só 1 pagamento no smoke).
  - ✅ **Resolvido:** smoke agora registra 2 pagamentos ($10 dinheiro + $5 square) e asserta aPagar decrementando $25→$15→$10. Cobertura backend adicional em `RegisterPayment_AppendsMudaAPagar` (2 pagamentos, len==2).
- **F5 — EDGE CASES / E2E (`caixa.test.ts`):** "desfazer check-in após pagamento registrado" correto no código mas não encadeado em nenhum test.
  - ✅ **Resolvido:** smoke desfaz check-in com pagamentos já registrados e asserta aPagar preservado ($10.00) pós-undo; integration `Checkin_Pagamento_UndoCheckin_Encadeados` cobre o mesmo no backend. Seletor `.last()` frágil também eliminado (toggle vira "Fechar pagamento" ao abrir → submit fica inequívoco).

## Veredito

- [x] **PASS** — todos os critérios ✅; gaps de teste fechados no follow-up, pronto para arquivar
- [ ] **PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados
- [ ] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder

Veredito original era PARTIAL PASS (6 ✅, 3 ⚠️ — todas lacunas de teste). Follow-up do Coder (2026-06-07) fechou as 5 findings: +6 testes backend (`go vet` limpo, coverage `almoco` 82.0%→83.3%, todos `--- PASS` sob emulador) e e2e reforçado (2 pagamentos + undo após pagamento + seletor robusto). Vitest 89 passa; lint/check/build limpos. **PASS.**
