# Eval Report: Unificação dos modos de prato da reserva (reservas-modos)

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Data: 2026-06-06.
>
> **Atualização (2026-06-06, pós-eval):** todos os findings (1 ❌ + 4 ⚠️ + 1 cosmético)
> foram corrigidos a pedido do usuário. Re-rodados todos os sensores: verdes.
> Veredito final: **PASS**. Ver seção "Resolução" no fim.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (`firebase emulators:exec`) | ✅ todos passaram |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ todos `--- PASS` (Reserva_CreateAndList, DeleteRestoresCapacity, Force_*, Gate_*, etc.) |
| Backend coverage (com emulador, pacote `almoco`) | ✅ 82.5% ≥ 70% |
| Frontend lint (`prettier --check . && eslint .`) | ❌ prettier reprova `e2e/reservas.test.ts` (formatação); eslint isolado passa limpo |
| Frontend svelte-check (`npm run check`) | ✅ 0 erros / 0 warnings (488 arquivos) |
| Frontend build (`npm run build`) | ✅ limpo (adapter-static, `✔ done`) |
| Frontend tests (vitest) | ✅ 83 passaram (9 arquivos) |
| E2E Playwright (smoke de submit, sob `just all`) | ✅ 11 passaram, incl. `reservas.test.ts › almoco cria reserva e vê na lista` (submit real, 2.4s) |
| Firestore rules | ➖ N/A — Architect declarou "sem mudança em `firestore.rules`"; confirmado, arquivo não tocado |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos existem e implementam o descrito |
| COMPORTAMENTO | ✅ | Todos os comportamentos do Analyst rastreados no código |
| EDGE CASES | ⚠️ | `vegana+infantil` válido no código mas sem teste de regressão explícito |
| TESTS | ⚠️ | `formatCapacity` sem teste de unidade; `seedEventoOpen` semeia remaining como `int` |
| PADRÕES | ✅ | requireAlmoco antes de I/O; actorUID do middleware; audit na transação |
| SEGURANÇA | ✅ | Body validado; rules inalteradas (correto); sem token em log |
| CONFIG | ✅ | Nenhuma env var/rota/coleção nova |
| NO EXTRAS | ✅ | Sem scope creep; `isDineIn` está no spec |
| E2E | ⚠️ | Segundo item (infantil q=1) é submetido mas a lista não é assertada para ele |

## Findings

### ❌ Sensor — Frontend lint reprova (prettier)
- **Arquivo:** `frontend/e2e/reservas.test.ts`
- `npm run lint` = `prettier --check . && eslint .`. O `prettier --check` reporta `[warn] e2e/reservas.test.ts` (code style issues) e sai com código de erro → o `&&` impede o eslint de rodar. Rodado isolado, o `eslint .` passa limpo.
- **Impacto:** o gate `just web` (lint+check+build) **não passa** no estado atual, contrariando o `[x]` marcado em `tasks.md:220` e a nota em `status.json` ("just web passa"). É exatamente o tipo de falso-verde que esta fase existe para pegar.
- Correção (a critério do humano/Coder): `npx prettier --write e2e/reservas.test.ts`.

### ⚠️ EDGE CASES — `vegana+infantil` sem teste
- `validateReservaPayload` checa `validTypes` e `validCategorias` independentemente (`reserva_service.go:131-147`), então `{Type:"vegana", Categoria:"infantil"}` é aceito corretamente. O Analyst (Edge cases, linha 71) promete esse caso explicitamente, mas não há teste de regressão cobrindo a combinação. Código correto; cobertura ausente.

### ⚠️ TESTS — `formatCapacity` sem teste de unidade
- `formatCapacity` existe em `frontend/src/lib/format.ts:78-81` com comportamento específico prometido (inteiro→`"90"`, fracionário→`"89.5"`), mas `frontend/src/lib/format.test.ts` não a importa nem testa (confirmado por grep — 0 ocorrências). Lacuna de cobertura para uma função de spec.

### ⚠️ TESTS — `seedEventoOpen` semeia remaining como `int`
- `backend/internal/almoco/reserva_integration_test.go` (~linhas 29-30): o seed escreve `meatRemaining`/`veganRemaining` como `int`. O emulador armazena como `int64`; `toFloat64` converte via `case int64`, então não quebra. Os testes de capacidade fracionária usam `CreateEvento` (não o seed), preservando a cobertura float real. Inconsistência semântica de tipo, sem falha funcional.

### ⚠️ E2E — segundo item não assertado na lista
- `frontend/e2e/reservas.test.ts:103-105` adiciona e preenche o segundo item (`infantil`, q=1), e `:108` submete, mas o assert de lista (`:115`) só verifica `/2× tradicional \(adulto\)/`. Não há asserção para `1× tradicional (infantil)`. O submit é exercitado (smoke válido), mas a persistência da categoria `infantil` não é verificada via UI.

### ℹ️ Cosmético — comentários órfãos com "adults"
- `backend/internal/almoco/reserva_integration_test.go:135` (`// PATCH: adults 2→4 (delta +2)`) e `:354` (`// force=true: adults=3 > meatRemaining=1...`) são comentários descritivos que ainda usam o vocabulário antigo. Nenhum campo `Adults`/`Children`/`Mode` existe no código. O gate em `tasks.md:223` afirma "nenhuma referência ... nem de teste" — estes resquícios contradizem essa afirmação, mas são apenas texto de comentário. (Os `children` no frontend são `$props().children` do SvelteKit, não relacionados.)

### Verificações especiais
- **UpdateEvento cast float64 em AMBOS os blocos:** ✅ confirmado — meat (`service.go:349-351`) e vegan (`service.go:354-356`).
- **Docs:** `grep -iE "adults|children|\bmode\b|takeout-completa|takeout-so-pote"` em `docs/business-rules/almoco-fraterno/` → 0 ocorrências. Limpo.

## Veredito (original do eval)

- [ ] **PASS** — todos os critérios ✅, pronto para arquivar
- [ ] **PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados
- [x] **FAIL** — um ❌ (sensor de lint). Item único e trivial; ver abaixo.

**Nota:** O único ❌ era o sensor de lint (formatação prettier em `e2e/reservas.test.ts`) — fix de uma linha. Todos os 9 critérios semânticos eram ✅ ou ⚠️ (nenhum ❌ semântico; nada quebrado funcionalmente). Backend, build, vitest e e2e estavam verdes. Os 4 ⚠️ eram lacunas de cobertura/cosmética, não defeitos de comportamento.

---

## Resolução (2026-06-06, pós-eval — todos os findings corrigidos)

| Finding | Correção aplicada |
|---------|-------------------|
| ❌ Lint (prettier) | `prettier --write e2e/reservas.test.ts`. `npm run lint` agora limpo (prettier + eslint). |
| ⚠️ `vegana+infantil` sem teste | Adicionado `TestCapacityDelta_VeganaInfantil` em `reserva_service_test.go` (vegan=0.5, meat=0). |
| ⚠️ `formatCapacity` sem teste | Adicionado `describe("formatCapacity")` em `format.test.ts` (inteiro, fracionário, negativo). |
| ⚠️ `seedEventoOpen` com int | Assinatura `meatRemaining, veganRemaining float64`; `seedEventoClosed` semeia `90.0`/`10.0`. |
| ⚠️ E2E segundo item | Asserção `/1× tradicional \(infantil\)/` adicionada em `reservas.test.ts`. |
| ℹ️ Comentários órfãos "adults" | `reserva_integration_test.go:135,354` reescritos para "adulto quantidade". |

**Sensores re-rodados (todos verdes):**

| Check | Resultado |
|-------|-----------|
| Backend vet + tests (emulador) | ✅ todos `--- PASS`, coverage 82.5% |
| Frontend lint (prettier + eslint) | ✅ limpo |
| Frontend svelte-check | ✅ 0 erros |
| Frontend vitest | ✅ 86 passaram (era 83; +3 de `formatCapacity`) |
| E2E Playwright | ✅ 11 passaram, incl. reservas com asserção dos dois itens |

### Veredito final

- [x] **PASS** — todos os critérios ✅, sensores verdes, pronto para arquivar.

> Observação: o lint `i function "isDineIn" is unused` é esperado e intencional — `isDineIn` é parte do spec (classificação dine-in/takeout para telas consumidoras futuras: cozinha/check-in). Não é scope creep nem dead code a remover; é API deliberadamente posta agora. Não bloqueia (é hint, não erro; `go vet`/build passam).
