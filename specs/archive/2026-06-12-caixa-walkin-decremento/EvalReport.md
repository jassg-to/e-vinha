# Eval Report: Caixa — ajuste automático das vagas de walk-in

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco (sonnet).
> Rodado 2026-06-12.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (go vet) | ✅ 0 erros |
| Backend tests **sob emulador** (live `localhost:8080`, reusado — L-005) | ✅ todos passou |
| Integration tests (`TestIntegration_WalkinPool_*` efetivamente `--- PASS`, não SKIP) | ✅ 10/10 `--- PASS` (a–j) |
| Backend coverage (com emulador, pacote `almoco`) | ✅ 83.7% ≥ 70% |
| Frontend lint (prettier + eslint) | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros / 0 warnings / 511 arquivos |
| Frontend build (adapter-static) | ✅ limpo (built in 11.32s) |
| Frontend tests (vitest) | ✅ 196 passou / 15 arquivos |
| E2E Playwright | N/A — Architect decidiu explicitamente não aplicar (sem rota/guard/navegação nova; só sinal visual passivo) |
| Firestore rules | N/A — nenhuma rule alterada (sem coleção nova; só mudança de tipo de campo em `eventos/{id}`) |

> Nota operacional: a suíte de backend foi rodada contra o emulador de dev vivo na porta 8080 (a
> dona estava com `just emulators`/`just all` de pé — L-004). A suíte é destrutiva (`clearCollection`
> em `users`/`eventos`/`audit`); o admin manual `adm@in` + os 4 users de e2e foram **re-semeados** ao
> final via `globalSetup` (idempotente) — L-005.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos de Architect.md "criar/modificar" existem e implementam o descrito |
| COMPORTAMENTO | ✅ | Gate de modo por nil; ajuste create/update/delete; mapeamento tipo→pool; infantil 0.5; overbooking negativo persiste |
| EDGE CASES | ⚠️ | 2 linhas da tabela do Analyst sem teste de integração dedicado (`force`+pool; capacidade-barra→pool inalterada) — código correto, cobertura incompleta |
| TESTS | ⚠️ | Unit roda sem emulador; integração separada e verde; mesma lacuna dos 2 ramos acima |
| PADRÕES | ✅ | `requireAlmoco` antes de I/O; pool no mesmo `tx.Update` + audit (AD-002); `actorUID` do middleware; sem `$effect`/`goto` sem guard |
| SEGURANÇA | ✅ | Pool nunca bloqueia (sem erro novo); body validado; sem token em log; sem coleção nova; rules intactas |
| CONFIG | ✅ | Sem env var nova; `toFloat64Ptr` só trata `float64` (seguro pelo descarte do Passo 14) |
| NO EXTRAS | ✅ | `SplitReserva` não tocado (não chama os helpers de pool); sem rota nova; sem arquivo fora do escopo |
| E2E | ✅ | Justificativa "não aplica" coerente com a implementação (chips passivos + `onSnapshot` já existente) |

## Findings

### ⚠️ EDGE CASES / TESTS — 2 ramos da tabela do Analyst sem teste de integração dedicado

A tabela "Edge cases" do `Analyst.md` lista duas linhas que não têm cenário próprio em
`reserva_walkin_integration_test.go`:

1. **`force` no gate de capacidade (`meatRemaining = 0`)** (Analyst.md:162) — "Operação prossegue;
   pool também se move (mais negativa); pool nunca é o bloqueador." Não há teste que crie reserva com
   `Force: true` sobre capacidade esgotada e asserte que a pool ainda se moveu.
2. **Capacidade bloqueia (sem `force`, `meatRemaining < 0`) → pool também não se move**
   (Analyst.md:166) — "Transação falha inteira → pool também não se move." Não há teste que dispare a
   rejeição de capacidade e asserte que a pool ficou inalterada.

**Natureza do gap:** o comportamento do **código** está correto em ambos os casos por construção:
`walkinPoolUpdates` entra no mesmo `[]firestore.Update` do `tx.Update(eventoRef, …)` que roda **após**
o gate de capacidade (`reserva_service.go:679-684, 741-746`); logo `force` não desvia o fio da pool, e
uma rejeição de capacidade aborta a transação inteira antes de qualquer escrita. É lacuna de
**cobertura de teste**, não de implementação.

**Contexto atenuante:** o `tasks.md` Passo 10 enumera exatamente os cenários (a)–(j), e **todos os 10
estão implementados e `--- PASS`**. Os dois ramos acima estão na tabela de edge cases do Analyst mas
**não** foram enumerados como deliverables no Passo 10 — ou seja, não são um `[x]` reivindicado e não
cumprido. São um delta entre "edge cases identificados na Fase 1" e "cenários de teste escritos na
Fase 4". Sem blocker.

## Veredito

- [x] **PASS** — todos os critérios ✅, pronto para arquivar _(promovido de PARTIAL PASS após o Coder fechar o gap, 2026-06-12)_
- [ ] ~~**PARTIAL PASS** — apenas ⚠️ (2 ramos de edge case sem teste dedicado); sem ❌; sem blocker~~
- [ ] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder

Sensores computacionais 100% verdes. Avaliação semântica: 7/9 ✅, 2/9 ⚠️ (mesma raiz, sem blocker).

## Resolução do gap (2026-06-12)

O Coder adicionou os dois cenários de integração que faltavam a `reserva_walkin_integration_test.go`,
fechando o ⚠️ de EDGE CASES/TESTS:

- **(k) `TestIntegration_WalkinPool_ForceCapacidadeEsgotadaMovePool`** — `meatRemaining=0`, pool trad=1,
  `CreateReserva` com `Force: true` de 2 adultos tradicional → 200; pool vai a −1 (moveu sob override,
  pool não é o bloqueador).
- **(l) `TestIntegration_WalkinPool_CapacidadeBarraPoolInalterada`** — `meatRemaining=0`, pool trad=5,
  `CreateReserva` sem force → 409; pool permanece 5 (transação abortou antes de qualquer escrita).

Helper `seedEventoModoDiaCap` (capacidade explícita) extraído; `seedEventoModoDia` delega a ele.
Resultado: **12/12 `TestIntegration_WalkinPool_*` `--- PASS`** sob emulador; `go vet` limpo; cobertura
`almoco` mantida em 83.7%. Veredito promovido a **PASS** — pronto para arquivar.
