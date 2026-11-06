# Eval Report: reservas-base (Almoço Fraterno)

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Data: 2026-06-06.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros (rodou antes de `go test` via `&&` sob `emulators:exec`) |
| Backend tests **sob emulador** (`firebase emulators:exec`) | ✅ pacote `almoco` passou (todos os métodos de reserva) |
| Integration tests (`TestIntegration_Reserva_*` efetivamente `--- PASS`) | ✅ 13 integration de reserva `--- PASS` (CreateAndList, UpdateFullArray, DeleteRestoresCapacity, Delete_ProdutoDeletedAfter, R3W1_PatchNewProdutoNotFound, R3W1_PatchRemoveDeletedProduto, Gate_ReservationsClosed, Gate_CapacidadeEsgotada, Gate_NomeDuplicado, Force_PratoNegativoEProdutoPiso, Force_DuplicidadeAceita, ProdutoIlimitado_NaoToca, VendaADescoberto_CancelarRestora) |
| Backend coverage (com emulador, pacote `almoco`) | ✅ 82.6% ≥70% |
| Frontend lint | ✅ 0 erros (prettier + eslint) |
| Frontend svelte-check | ✅ 0 erros / 0 warnings (486 arquivos) |
| Frontend build | ✅ limpo (`adapter-static`, built in ~9s) |
| Frontend tests (vitest) | ✅ 82 passou / 9 arquivos (incl. `phone.test.ts` 7, `api.test.ts` 23) |
| E2E Playwright (smoke de submit, sob `just all`) | ✅ passou (5.3s) — após corrigir project ID do emulador (ver F-04) |
| Firestore rules (carregam no emulator) | ✅ inalterado (deny-all + `users/{uid}` self-read); `just emulators` subiu sem erro |

**Nota sobre as falhas do pacote `admin`:** o primeiro run completo mostrou 3 falhas em `internal/admin` (`TestSyncUser_FirstUserBecomesAdmin`, `TestSyncUser_ReturningUserUpdatesOnlyLastLoginAt`, `TestPatchRoles_LastAdminConflict_OnGestaoDemote/remove_gestao_when_sole_admin`). Investigado: **contaminação de estado de um emulador órfão** (processo java segurando a porta 8080 de um run anterior, com `users` já populado — os testes de admin assumem coleção `users` vazia). Após matar o órfão e rodar `go test -count=1 ./internal/admin/...` num emulador limpo isolado → **`ok` (PASS)**. Não é regressão de reservas-base (que só toca `internal/almoco`); fora do escopo desta feature.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | 4 rotas registradas em `handler.go:39-42` dentro de `r.Group(InjectCallerRoles)`; payloads conformes; todos os arquivos listados existem |
| COMPORTAMENTO | ✅ | Criação/edição/cancelamento/`aPagar`/acesso implementados; F-01 corrigido |
| EDGE CASES | ✅ | reserva vazia, 1501→750 floor, extraCharge<0, contato vazio isento, force piso-em-0, R3-W1 todos tratados e testados |
| TESTS | ✅ | service test com `nil` client (sem emulator); integration separado com gate `newTestClient`; handler httptest; ramos de erro cobertos |
| PADRÕES | ✅ | Backend e frontend conformes; F-03 corrigido (dialog de exclusão exibe count real de reservas) |
| SEGURANÇA | ✅ | `requireAlmoco` pré-I/O; snapshot name/price do servidor; actorUID nunca do body; `firestore.rules` deny-all inalterado; sem credencial em log |
| CONFIG | ✅ | nenhuma env var nova; `golang.org/x/text v0.37.0` promovido a dependência direta em `go.mod` (sem `// indirect`) |
| NO EXTRAS | ✅ | sem payments mutáveis, check-in, divisão, realtime, walk-in pools ou tabela de caixa |
| E2E | ✅ | smoke de submit passou (5.3s) após corrigir project ID — 11/11 e2e verdes |

## Findings

**F-01 — ✅ CORRIGIDO** — `adults < 0` agora rejeitado em `reserva_service.go:132`.

**F-03 — ✅ CORRIGIDO** — diálogo de exclusão de evento agora chama `listReservas` ao abrir e exibe o count real: "Nenhuma reserva será afetada." / "1 reserva também será removida." / "N reservas também serão removidas."

**F-04 — ✅ RESOLVIDO — root cause: três project IDs diferentes em conflito**
`justfile` (fix aplicado) + `backend/.env` (fix local pelo dev).

Root cause: o emulador emitia tokens com `aud: dev` (projeto ativo do firebase CLI na máquina), o backend Admin SDK usava `evinha-dev` (divergência do `backend/.env` em relação ao `.env.example`), e a infraestrutura e2e usava `test-evinha`. Três project IDs diferentes → token verification falha (`aud: dev` ≠ `evinha-dev`) → 401 → "Sessão expirada" em todos os e2e.

Fix: `justfile` recipe `emulators` recebeu `--project test-evinha` (pina o emulador ao projeto correto independente do `firebase use` local). O `backend/.env` local deve ter `FIREBASE_PROJECT_ID=test-evinha` (valor já presente no `.env.example`). Após os dois ajustes: `aud: test-evinha` == `test-evinha` → 401 some → smoke passa em 5.3s. Suite completa: **11/11 e2e verdes**.

**F-02 — ℹ️ informacional (não-blocker) — `goto()` em `onMount` sem `if (browser)`**
Três páginas de reserva chamam `goto()` dentro de `onMount`. A convenção `frontend-svelte.md` exige o guard `if (browser)` para `goto()` em blocos reativos (`$:`/`$effect`) porque `vite build` executa componentes em Node. `onMount` **não roda** em SSR/build estático, então não quebra o build — e de fato o `npm run build` passou limpo. Sem impacto real; registrado por completude.

## Veredito

- [ ] **PASS** — todos os critérios ✅, pronto para arquivar
- [x] **PASS** — todos os critérios ✅, pronto para arquivar
- [ ] **PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados
- [ ] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder

**Racional:** sensores backend verdes (almoco 82.6%, integration `--- PASS`); frontend lint/check/build/vitest verdes; e2e 11/11 verdes. Todos os 9 critérios semânticos ✅. F-01 (`adults<0`) e F-03 (dialog de exclusão) corrigidos após o report. F-04 resolvido com fix em `justfile` (`--project test-evinha`) + `backend/.env` local.
