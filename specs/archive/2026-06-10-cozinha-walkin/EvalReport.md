# Eval Report: Cozinha — visão de preparo, pools de walk-in e realtime

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Data: 2026-06-10.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (go vet) | ✅ 0 erros |
| Backend tests **sob emulador** (live emulator :8080, `FIRESTORE_EMULATOR_HOST`) | ✅ todos passaram (almoco + middleware) |
| Integration tests (`TestIntegration_UpdatePools_*` efetivamente `--- PASS`, não SKIP) | ✅ 6/6 `--- PASS` (OpenDay, EditOneIsolated, ZeroIsValid, 404, AuditInSameTx, UpdateEventoPreservesPool) |
| Backend coverage (com emulador, pacote `almoco`) | ✅ 83.2% ≥ 70% |
| Frontend lint (prettier + eslint) | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros / 0 warnings (510 arquivos) |
| Frontend build (adapter-static) | ✅ limpo |
| Frontend tests (vitest) | ✅ 196 passaram (incl. `cozinhaPreparo.test.ts` 14 tests) |
| E2E Playwright (smoke de submit) | ⚠️ smoke é matriz de guard/navegação **por design** — happy-path cross-page fora de escopo, justificado no Architect §Smoke (seed de evento desproporcional). Não re-rodado nesta sessão; `status.json` registra 27/27 PASS |
| Firestore rules (carregam / placement) | ✅ `match /eventos/{eventoId}` presente, irmão (não aninhado) entre `audit` e a subcoleção `reservas`, antes do deny-all; read gated em `roles.almoco`, write `false` |

> Nota de execução: a primeira tentativa via `firebase emulators:exec` deu **falso verde** — porta 8080 estava ocupada por um emulador órfão (processo java), o `exec` não subiu e os testes não rodaram (`exit 0` mascarando). Re-rodado apontando `FIRESTORE_EMULATOR_HOST=localhost:8080` para o emulador vivo; os `TestIntegration_UpdatePools_*` confirmados `--- PASS` com `-v -run Pool`.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | PATCH `/almoco/eventos/{id}/pools`, `UpdatePoolsPayload` (3× `*int` camelCase), status 200/400/403/404/500 com mensagens pt-BR exatas, `requireAlmoco` antes de I/O, rota sob `InjectCallerRoles` |
| COMPORTAMENTO | ✅ | Dois modos derivados de `tradicionalWalkinRemaining === null`; véspera = matriz tipo×categoria com pesos; dia = "não chegaram" + pools editáveis; FECHADO em 0; overbooking sinalizado em <0; abrir o dia envia os três; realtime caixa↔cozinha |
| EDGE CASES | ⚠️ | Cobertos: nenhum evento, sem reservas, só-takeout, infantil 0.5, pool=0, pool negativa (display), listener falha sem signOut. Gaps menores: F-1, F-2 abaixo |
| TESTS | ✅ | Service tests sem emulador (`NewService(nil)`): 403, 400 vazio, 400 negativo (3 tipos). Handler httptest: 401/400/200. Integration em arquivo `_integration_test.go` separado, cobre os ramos de I/O incl. preço-preserva-pools e audit-mesma-tx |
| PADRÕES | ✅ | handler/service/types; `actorUID` do middleware nunca do body; mutação+audit no mesmo `RunTransaction` (AD-002); `tx.Set` doc completo via `eventoData` (3 pools incluídos); frontend onError sem signOut; `onDestroy` cancela os dois listeners; stores subscribe-only |
| SEGURANÇA | ✅ | Rota no grupo autenticado + `InjectCallerRoles`; body validado; firestore.rules nova regra com write negada; sem credencial em log |
| CONFIG | ✅ | Sem env var nova; sem secret novo |
| NO EXTRAS | ✅ | Caixa só read-only (chips), sem edição/decremento; sem CRUD sobremesas; sem surface de edição de `veganRemaining` |
| E2E | ✅ | `cozinha.test.ts` cobre matriz de acesso (sem-role redireciona; almoco/gestao acessam). Submit-path fora de escopo por decisão justificada do Architect |

## Findings

Ambos confirmados contra o código real. Nenhum é falha de corretude funcional — robustez/UX.
**Resolvidos em 2026-06-10** (mesma sessão, pós-eval): F-1 ganhou snackbar espelhando o listener de reservas; F-2 ganhou guard em `atualizarPool` (não envia negativo) + `disabled` no botão "−" quando pool ≤ 0. Lint + svelte-check limpos após os fixes.

### ⚠️ F-1 — Caixa: `subscribeEvento` onError não emite snackbar
`frontend/src/routes/(app)/almoco/caixa/+page.svelte:237-240` — o callback de erro do `subscribeEvento` só seta `erroListener = true`, sem `snackbarStore.show`. O listener de reservas na **mesma página** (linha 221-226) exibe snackbar. O banner de erro + "Recarregar" ainda aparece (sem signOut — correto), mas há inconsistência de UX entre os dois listeners. Na cozinha o equivalente exibe snackbar.

### ⚠️ F-2 — Cozinha: botão "−" pode submeter valor negativo
`frontend/src/routes/(app)/almoco/cozinha/+page.svelte:143-155` — `atualizarPool` calcula `atual + delta` sem guard client-side contra negativo. Com `pool === 0`, o "−" envia `-1`, que o backend rejeita corretamente com 400 "vaga de walk-in não pode ser negativa" (mostrado como snackbar). O display já marca FECHADO em 0 mas o botão não é desabilitado. A regra "display tolera/sinaliza pool negativa" do Analyst cobre dado legado/futuro, não autoriza envio de negativos pela UI — então a escrita continua correta (≥0 garantido pelo backend), o gap é só a falta de prevenção client-side.

## Veredito

- [x] **PASS** — F-1 e F-2 corrigidos na mesma sessão (ver Findings); pronto para arquivar
- [ ] **PARTIAL PASS**
- [ ] **FAIL** — um ou mais ❌

Veredito original: PARTIAL PASS (7 ✅, 2 ⚠️, zero ❌). Após correção de F-1/F-2 com lint + svelte-check limpos, promovido a PASS. O ⚠️ remanescente de E2E (smoke guard-only) é by design, justificado no Architect §Smoke — não bloqueia.
