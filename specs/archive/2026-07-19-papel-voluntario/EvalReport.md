# Eval Report: papel-voluntario

> Phase 5 — Post-implementation evaluation. Run after sdd-codificador completes.
> Evaluator had no access to the coder's reasoning — fresh context only.
> Escopo Medium (rename mecânico de valor de papel). Avaliação semântica feita inline
> — sensores computacionais verdes carregam o peso; sem novo pattern a revisar.

## Computational Sensors

| Check | Result |
|-------|--------|
| Guard grep `"membro"` em `backend/internal` + `frontend/src` | ✅ vazio (exit 1) |
| Guard grep amplo `membro` (case-insensitive) em backend/frontend/e2e | ✅ vazio (exit 1) |
| Backend `just be` (go vet + go test ./...) | ✅ vet limpo, todos os pacotes `ok` |
| Frontend `just web` (lint + check + build) | ✅ build limpo, adapter-static `done` |
| Frontend `just test-web` (vitest) | ✅ 37 arquivos / 395 testes passando |

## Semantic Evaluation

| Criterion | Verdict | Detail |
|-----------|---------|--------|
| CONTRACT | ✅ | Todos os arquivos da lista do Architect modificados e coerentes. |
| BEHAVIOUR | ✅ | Validadores aceitam só o valor novo; UI exibe "voluntário"; audit usa valor novo. |
| EDGE CASES | ✅ | Nenhum código de acomodação escrito (correto); docs arquivais e audit intocados. |
| TESTS | ✅ | Fixtures/asserts atualizados; asserts de label esperam grafia acentuada; suites verdes. |
| PATTERNS | ✅ | Labels/erros pt-BR; nenhuma invariante que sangrou tocada (rename puro). |
| COVERAGE | ✅ | Sem novos caminhos de código (rename), cobertura existente preservada; suites 100% verdes. |
| NO EXTRAS | ✅ | Único item fora da lista do Architect (`frontend/e2e/users.ts:45`) é literal de valor de papel — dentro do escopo do rename, documentado no Step 13. Sem scope creep. |

## Findings

Nenhum ❌ nem ⚠️ bloqueante.

**Verificações-chave (spot-checked):**
- `backend/internal/admin/service.go:29-30` — `validAlmoco = {"voluntario": true}`,
  `validAtendimento = {"voluntario": true, "atendente": true}`. Comentário de `parseRoleValue`
  (l.125) usa exemplo `"voluntario"`.
- `UserRoleControl.svelte` / `AdminUserRow.svelte` — split correto `label: "voluntário"`
  (acentuado, exibição) / `value: "voluntario"` (ASCII, wire). `atendente` inalterado.
- `docs/business-rules/controle-de-acesso.md` — BR-ACL-001/005/006/007/008 usam `"voluntario"`;
  numeração BR-ACL preservada.
- `docs/user-personas.md`, `docs/journeys-*.yaml`, BRs de AF, `CLAUDE.md:140` — valor de papel
  renomeado; prosa "voluntário(s)" coerente.
- Docs arquivais (`proposal.md`, `design.md`, `ux/results.md`) — ainda contêm "membro", como
  esperado (non-goal: retratam decisões da época).

## Observação (resolvida pós-eval)

`docs/journeys-reservador-feijoada.yaml` tinha duas ocorrências de "membro" em prosa, ambas
**não valor de papel** (falso-positivo previsto no Architect §Cuidado transversal):

- l.17 — "**Membro do centro** que faz reservas antecipadas…" (resumo da persona reservador,
  cujo papel técnico é `roles.almoco = "voluntario"`). Com "membro" agora reservado ao associado
  oficial (M1), a frase virou inconsistente com o próprio papel da persona.
  **Corrigido 2026-07-19** → "**Voluntário do centro** que faz reservas antecipadas…".
- l.148 — "reservar pratos diferentes para **membros de uma família** ou grupo" → membros de
  família, prosa padrão inequívoca. Mantido intencionalmente.

## Verdict

- [x] **PASS** — todos os 7 critérios ✅, sensores computacionais verdes. Pronto para arquivar.
- [ ] **PARTIAL PASS**
- [ ] **FAIL**
