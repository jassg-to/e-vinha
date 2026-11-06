# Eval Report: caixa-divisao — correção 2026-06-08 (split estrutural na tela de reserva)

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador (correção C1–C5).
> Avaliador com contexto fresco (sessão pós-/clear, sem viés do Coder).
> Escopo avaliado: **a correção 2026-06-08** (nova reserva herda `checkedInAt` da original).
> A feature original (15/15) já fora avaliada e permanece completa — não re-avaliada aqui.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (`FIRESTORE_EMULATOR_HOST=localhost:8080`) | ✅ pacote `almoco` `ok`, 0 falhas |
| Integration tests (`TestIntegration_SplitReserva_*` efetivamente `--- PASS`) | ✅ 11/11 `--- PASS` (nenhum SKIP) |
| ↳ `..._CheckedInAtNullOriginalPreserved` (nova herda `null`) | ✅ `--- PASS` |
| ↳ `..._CheckedInAtOriginalPreserved` (nova herda timestamp da original) | ✅ `--- PASS` |
| Backend coverage (pacote `almoco`, com emulador) | ✅ 82.7% ≥ 70% |
| Frontend lint / check / build / vitest | ⏭️ N/A — correção não tocou nenhum arquivo de frontend (diff = 0 arquivos `frontend/`) |
| E2E Playwright (`divisao.test.ts`) | ⏭️ não re-rodado — arquivo intocado; seed `checkedInAt: { nullValue: null }`, sem assert de badge de check-in ⇒ correção não pode quebrá-lo. status.json reporta "smoke divisao 1 passed" |
| Firestore rules | ⏭️ N/A — sem mudança de schema/rules/index (deny-all preservado) |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Os 3 pontos do blast radius do `Architect.md` (Correção 2026-06-08) existem e implementam o descrito: `split_service.go:386`, os 2 testes em `split_integration_test.go`, BR-ALM-RSV-026 em `reservas.md` |
| COMPORTAMENTO | ✅ | `rightReserva.CheckedInAt = orig.CheckedInAt` (split_service.go:386) — nova herda da original, inclusive `null`. `leftReserva.CheckedInAt` permanece `orig.CheckedInAt` (intocada). `now` segue em `CreatedAt`/`UpdatedAt` da nova (criação ≠ check-in) |
| EDGE CASES | ✅ | Original `null` → nova `null` (test PASS); original com timestamp → nova herda o mesmo (test PASS, comparação truncada a µs). Tabela do Analyst (linhas 76–77) atendida |
| TESTS | ✅ | Os 2 testes de `checkedInAt` invertidos corretamente (asserções batem com "herda", não "now") e dão `--- PASS` sob emulador. Suíte completa do `almoco` verde, 82.7% |
| PADRÕES | ✅ | Mutação + 2 audits no mesmo `RunTransaction` (AD-002) inalterado; só o valor de um campo mudou. Comentários pt-BR. Sem violação de backend-go.md |
| SEGURANÇA | ✅ | Nenhuma rota/rule/role nova; superfície de auth inalterada |
| CONFIG | ✅ | Sem env var, secret ou workflow novo |
| NO EXTRAS | ✅ | `git diff` de código/docs = exatamente os 3 artefatos previstos (1 linha + comentário no service, 2 testes, 1 BR). J14 (`journeys-caixa-feijoada.yaml`) e BR-ALM-RSV-019..022 **não** foram editados (só adições após BR-022) — constraint "não tocar" respeitada |
| E2E | ✅ | Smoke `divisao.test.ts` intocado e independente de `checkedInAt` (seed null, sem assert de badge) — correção não regride o fluxo de submit |

## Findings

Nenhum ❌. Nenhum ⚠️.

Observações (não-blockers):
- Coverage de 40.9% aparece quando se roda **só** `-run TestIntegration_SplitReserva` (subconjunto filtrado) — não é gap real; a suíte completa do pacote dá 82.7%.
- Frontend/e2e não foram re-executados por design: a correção é cirúrgica no backend e o `Architect.md` (Correção 2026-06-08 → Blast radius) declara explicitamente "sem mudança" nesses arquivos, o que o `git diff` confirma.

## Veredito

- [x] **PASS** — todos os critérios aplicáveis ✅, sensores computacionais verdes. Pronto para arquivar.
- [ ] PARTIAL PASS
- [ ] FAIL
