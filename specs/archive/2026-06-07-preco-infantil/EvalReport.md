# Eval Report: Preço infantil configurável

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco (sonnet).
> Data: 2026-06-07.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros (exit 0) |
| Backend tests **sob emulador** (live `test-evinha` em :8080/:9099) | ✅ todos passaram |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ todos `--- PASS` (incl. `TestIntegration_PatchPrecoInfantil`, `TestIntegration_CopyFieldsFromLatest`, `TestIntegration_FirstEventWithoutPrices`) |
| Backend coverage `internal/almoco` (com emulador) | ✅ 83.4% (≥70%) |
| Backend coverage `internal/admin` | ✅ 78.5% (≥70%) |
| Frontend lint (`prettier --check` + `eslint`) | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros / 0 warnings (491 arquivos) |
| Frontend build (`adapter-static`) | ✅ limpo (built in 10.90s) |
| Frontend tests (vitest) | ✅ 89/89 (9 arquivos) |
| E2E Playwright (sob `just all` ao vivo) | ✅ 14/14, incl. submit de mutação da feature |
| Firestore rules | ✅ inalterado (Architect: `eventos` não é lido por `onSnapshot`; sem coleção/índice/rule nova) |

**Nota de execução:** o backend rodou contra um emulador `test-evinha` já no ar (porta 8080 = java/firestore, 9099 = node/auth, hub em 4400) — o caminho alternativo documentado de dois terminais (`just emulators` + `just be`), com `FIRESTORE_EMULATOR_HOST`/`FIREBASE_AUTH_EMULATOR_HOST` exportados pelo justfile (AD-011). Confirmado com `-v` que cada `TestIntegration_*` aparece `--- PASS`, não `SKIP`. O e2e rodou contra o stack completo (`just all`) já ativo (api `server` em :8081, dev em :5173).

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos do Architect.md existem e implementam o descrito. |
| COMPORTAMENTO | ✅ | Cópia no create, nil-check de 1º evento, `aPagar` sem `/2`, PATCH no-op, validação ≤0 — todos presentes. |
| EDGE CASES | ✅ | Todos os edge cases cobertos; gap de teste remediado pós-eval (ver Findings). |
| TESTS | ✅ | Tests de service sem emulador; integration separados; ramos de erro testados; `TestAPagar_InfantilFloor` removido, `TestAPagar_InfantilIndependente` prova ≠ floor. |
| PADRÕES | ✅ | `type="text" inputmode="decimal"` nos campos de preço; "presencial" como conceito de domínio preservado; handler/service/types respeitado. |
| SEGURANÇA | ✅ | Rotas em `r.Group` com `InjectCallerRoles`; `requireAlmoco` antes de I/O; sem credencial em log. |
| CONFIG | ✅ | Nenhuma env var nova; invariante de emulator intacta. |
| NO EXTRAS | ✅ | Peso 0.5 de capacidade inalterado; nenhum vínculo numérico `precoInfantil`↔`precoAdulto` introduzido. |
| E2E | ✅ | Smoke de submit: criar evento com 4 preços (infantil ≠ metade) + reserva infantil → assert `A pagar: $10.00` (não `$12.50`/floor). |

## Verificações extras críticas

**1. Sincronia de chave Firestore (risco nº1 do Architect) — ✅ SEM DIVERGÊNCIA.**
As 4 chaves (`precoAdulto`/`precoInfantil`/`precoPote`/`precoTakeoutCompleto`) batem lado a lado entre `eventoData()` (escreve, `service.go:516-531`), `snapToEvento()` (lê, `service.go:83-86`), os seeds Go (`service_integration_test.go`, `reserva_integration_test.go`) e os 3 seeds REST do e2e (`reservas`/`caixa`/`almoco-produtos`) — presentes tanto no `updateMask.fieldPaths` da URL quanto no corpo `fields:`.

**2. Ausência de nomes antigos — ✅ LIMPO.**
Grep por `precoPresencial`/`precoTakeoutSoPote`/`precoTakeoutCompleta` em `.go/.ts/.svelte/.json/.yaml/.md`: **zero** ocorrências em `backend/`, `frontend/src/`, `frontend/e2e/`. Únicas ocorrências são documentais — `specs/preco-infantil/`, `STATE.md` (bullet do AD-027 marcado superseded por AD-028), `ROADMAP.md`, `specs/archive/`.

## Findings

- **~~⚠️~~ EDGE CASES — remediado.** O cenário "primeiro evento com todos os campos presentes *exceto* `precoInfantil` → 400" não tinha teste isolado. O nil-check (`service.go:176-179`) sempre cobrira o comportamento; faltava só o caso de isolamento individual. Adicionado `TestIntegration_FirstEventWithoutPrecoInfantil` em `service_integration_test.go` — `--- PASS` sob emulador; cobertura mantida em 83.4%.

## Veredito

- [x] **PASS** — todos os 9 critérios ✅ após remediação do gap de teste; pronto para arquivar
- [ ] **PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados
- [ ] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder
