# Eval Report: catalogo-pessoas-almoco (P2)

> Phase 5 — Post-implementation evaluation. Run after sdd-codificador completes.
> Evaluator had no access to the coder's reasoning — fresh context only.
> Data: 2026-07-31. Sensores rodados contra emulator + stack local completa.

## Computational Sensors

| Check | Result |
|-------|--------|
| Backend vet (`go vet ./...`) | ✅ 0 errors |
| Backend tests (`go test -p 1 ./...`, emulator up) | ✅ todos passam, **0 skips** (10 testes novos de `pessoaId` verificados em modo verbose) |
| Backend coverage | ✅ `almoco` 83.6% / `pessoas` 82.8% ≥ 80% |
| Frontend lint (prettier + eslint) | ✅ 0 errors |
| Frontend check (svelte-check) | ✅ 601 files, 0 errors, 0 warnings |
| Frontend build (vite + adapter-static) | ✅ clean |
| Frontend tests (vitest) | ✅ 416/416 passed (39 files) |
| Frontend coverage | ✅ 84.53% ≥ 70% |
| E2E (Playwright, stack local completa) | ✅ 76/76 passed — inclui o smoke novo "cria Pessoa nova via PessoaPicker e vincula à reserva" |
| Docs (validação Step 14b via grep) | ✅ `pessoaId` em `reservas.md`; subseção do catálogo em `controle-de-acesso.md`; journeys retargetadas nos dois YAMLs |

## Semantic Evaluation

Avaliador: subagent Sonnet, contexto fresco, leitura direta dos arquivos em disco.

| Criterion | Verdict | Detail |
|-----------|---------|--------|
| CONTRACT | ✅ | Todos os arquivos do Architect.md existem e implementam o descrito: `PessoaID` em `Reserva`/`ReservaPayload`/`SplitSide` (`reserva_types.go:70,103,124`); round-trip `snapToReserva`/`reservaData` (`reserva_service.go:289-291,1219`); `CreateReserva` trim+validação+D6 (`reserva_service.go:761,800-808,893`); D7 em `UpdateReserva` (`reserva_service.go:1143`); split valida os dois lados na seção LEITURAS (`split_service.go:140-151`) e propaga (`:347,413`); gate ampliado (`pessoas/service.go:41-43`); frontend (types/api/realtime + 3 páginas) conforme D1-D7 |
| BEHAVIOUR | ✅ | Todos os bullets do Analyst presentes: picker nas 2 superfícies de criação + 2 lados da divisão; vínculo/desvínculo nativo do `PessoaPicker`; texto livre → `pessoaId=""`; validação em tx; `roles.almoco` autorizado |
| EDGE CASES | ✅ | Os 12 edge cases rastreados até código/teste — incluindo pessoa excluída entre seleção e submit (400 nos dois fluxos), herança nos dois lados da divisão sem 409, PATCH preservando vínculo, retrocompat de doc pré-feature (`snapToReserva` + `normalizeReserva`) |
| TESTS | ✅ | Step 6 (a-e) e Step 7 (a-e) completos, incluindo fixture D6 com nome E contato distintos (R2-B1), PATCH-preserva (R1-B1/D7), desvínculo payload-autoritativo na divisão (R2-W5), `clearCollection("pessoas")` no setup (R2-N1); unit do gate sem emulator; api/realtime/vitest + fixtures dos 3 literais de `Reserva`; e2e reconciliado (D3) + smoke novo |
| PATTERNS | ✅ | Leituras antes de escritas na tx (R3 ok); mutação+audit no mesmo tx (AD-002, sem escrita nova); erros pt-BR; sem escrita client-side no Firestore; sem `goto()` reativo novo |
| COVERAGE | ✅ | Backend 83.6%/82.8% ≥ 80%; frontend 84.53% ≥ 70% |
| NO EXTRAS | ✅ | Diff de `783973c` revisado linha a linha — cada linha rastreia a um item da spec (D1-D7, edge case ou step). `guessE164` removido onde superado pelo picker e mantido no caixa onde o fluxo de edição simples (fora do escopo) ainda usa |

## Findings

Nenhum. Zero ❌ e zero ⚠️.

Nota (não é finding): o achado do coder registrado em `status.json` — terceiro literal completo de `Reserva` em `caixaTable.test.ts` (`makeLinha`) não previsto pelo Round 2 — foi verificado: `pessoaId: ""` presente no fixture, `npm run check` limpo.

## Verdict

- [x] **PASS** — all criteria ✅, ready to archive
- [ ] **PARTIAL PASS** — only ⚠️ warnings, archive with known gaps noted
- [ ] **FAIL** — one or more ❌, specific items must go back to coder
