# Eval Report: harness-ci (Fase C do LLM Harness)

> Phase 4b — Post-implementation evaluation. Run after sdd-codificador completed (status.json = "completed", 9/9 implementation steps; Step 10 is manual Liz verification).
> Evaluator had no access to the coder's reasoning — fresh context only.
> Date: 2026-05-25

## Computational Sensors

Esta feature é pura infraestrutura (lefthook + CI workflow + procedures + ledger). Não há código de backend/frontend novo, então sensores tradicionais (ruff/pytest/vitest/coverage) não se aplicam. Substituídos por sensores apropriados ao escopo:

| Check | Result |
|-------|--------|
| `node --check` em [.claude/hooks/spec-archive-gate-range.mjs](../../.claude/hooks/spec-archive-gate-range.mjs) | PASS |
| `node --check` em [.claude/hooks/lefthook-prepush-archive-gate.mjs](../../.claude/hooks/lefthook-prepush-archive-gate.mjs) | PASS |
| `node --check` em [.claude/hooks/lefthook-gofmt-check.mjs](../../.claude/hooks/lefthook-gofmt-check.mjs) | PASS |
| Gate (argv vazio) → exit 0 | PASS |
| Gate (`specs/archive/foo.md` + `src/bar.go`) → exit 1, mensagem pt-BR | PASS |
| Gate (`specs/archive/foo.md` + `specs/STATE.md`) → exit 0 | PASS |
| YAML válido em [lefthook.yaml](../../lefthook.yaml) | PASS |
| `lefthook validate` (CLI oficial) → "All good" | PASS |
| YAML válido em [.github/workflows/preview.yaml](../../.github/workflows/preview.yaml) | PASS |
| `lefthook` instalado via mise (v2.1.8 disponível no PATH) | PASS |
| PowerShell aceita o bloco `<<< @'...'@` da BRANCH_PROTECTION.md seção 3 (PowerShell) | FAIL — `<<<` é sintaxe bash, PowerShell rejeita ("'<' operator is reserved for future use") |
| Backend lint/tests/coverage | N/A — não há mudança de código backend |
| Frontend lint/build/coverage | N/A — não há mudança de código frontend |

## Semantic Evaluation

| Criterion | Verdict | Detail |
|-----------|---------|--------|
| CONTRACT | PASS | Todos os 5 arquivos de [Architect.md → Files to Create](Architect.md#files-to-create) existem com o conteúdo descrito; todos os 4 de [Files to Modify](Architect.md#files-to-modify) modificados como prometido |
| BEHAVIOUR | PASS | 6 declarações Behaviour do Analyst implementadas (5 hooks lefthook em paralelo; 3 jobs CI gate antes de build/preview; cleanup independente; archive-gate em CI usa `merge-base`; mensagens pt-BR com instrução de fix; range vazio → exit 0) |
| EDGE CASES | PASS | argv vazio passa; `git diff` falhando → exit 0 com warning; archive + STATE.md ambos presentes passa; `gofmt` ausente do PATH com mensagem clara; `cleanup` mantém `if: github.event.action == 'closed'` sem `needs:` (independente dos gates) |
| TESTS | PASS (intencional) | Architect.md explicitamente decidiu "Sem testes unitários para `spec-archive-gate-range.mjs`" — consistência com Fase B; documentado em AD-019 item (f). Validação manual via Step 10 (Liz) |
| PATTERNS | PASS | Hooks Node `.mjs` em [.claude/hooks/](../../.claude/hooks/) seguindo padrão Fase B; YAML 2 spaces; nomes de job em inglês; mensagens pt-BR; pinning via `mise.toml` (AD-010) |
| COVERAGE | N/A | Sem suíte de testes neste escopo (decisão consciente em AD-019 item (f)) |
| NO EXTRAS | PASS | Implementação não introduz nada fora do spec (sem coverage gate, sem claude-code-review, sem scheduled jobs, sem container scan — todos listados como Excluded e respeitados) |

## Findings

### Warnings (não-bloqueantes)

1. **[BRANCH_PROTECTION.md:101](../../.claude/procedures/BRANCH_PROTECTION.md#L101) — bloco PowerShell usa sintaxe bash (`<<<`).** O bloco no formato:
   ```powershell
   gh api -X PUT /repos/jassg-to/evinha/branches/main/protection --input - <<< @'
   { ... }
   '@
   ```
   é inválido. PowerShell não tem operador `<<<`; o erro literal é `The '<' operator is reserved for future use`. Pattern correto seria pipe:
   ```powershell
   $body = @'
   { ... }
   '@
   $body | gh api -X PUT /repos/jassg-to/evinha/branches/main/protection --input -
   ```
   **Impacto real hoje:** baixo. A própria procedure está DEFERRED (tier free do GitHub não enforça branch protection — ver AD-019 item (c)). E a alternativa cross-shell `--input main-protection.json` está documentada logo abaixo (linha 121), então um usuário consegue concluir a tarefa sem tocar no bloco quebrado. Mas a promessa do Analyst DoD "variantes Windows/macOS quando o comando difere" tecnicamente não foi cumprida para o caminho stdin.

2. **`lefthook install` ainda não foi rodado neste clone.** Verificado: `.git/hooks/pre-push` não existe. Esperado — Step 10 delega a Liz, e LOCAL_DEV.md documenta esse passo. Sem isso, hooks do `lefthook.yaml` não disparam em `git push`. Sensores não conseguem verificar end-to-end localmente; depende do Step 10a-10c manual.

### Pontos positivos não-óbvios

- `spec-archive-gate-range.mjs` honra ambos os modos (argv puro para lefthook; `--base/--head` para CI) num único entry point — atende a invariante "lógica de gate compartilhada sem deriva" da AD-019.
- `preview.yaml` usa `merge-base` em step prévio (não `pull_request.base.sha` cru) — corrige a falsificação de red-check que a Architect.md flagou.
- `cleanup` mantém `if: github.event.action == 'closed'` sem `needs:` (independente dos gates), preservando o contrato da Fase B.
- AD-019 cobre todos os 6 itens (a-f) requeridos por tasks.md Step 9 — concurrency, fork PRs, branch protection assimétrica (com nota de DEFERRED 2026-05-25), débito de Cloud Run, débito de Artifact Registry, justificativa de "sem testes unitários".
- `cleanup` job não foi modificado (tasks.md Step 6 invariante preservada).

## Verdict

- [ ] **PASS** — all criteria PASS, ready to archive
- [x] **PARTIAL PASS** — only warnings, archive with known gaps noted
- [ ] **FAIL** — one or more failures, specific items must go back to coder

**Justificativa do PARTIAL:** o único achado real é o bloco PowerShell quebrado na procedure DEFERRED. Como (i) a procedure inteira não vai ser executada no tier atual, (ii) existe alternativa cross-shell documentada na mesma seção e (iii) Liz pode rodar via bash/git-bash no Windows, a feature está utilizável e os 7 critérios semânticos passam. Recomenda-se arquivar e abrir uma quick task no STATE.md (ou anotar no próprio BRANCH_PROTECTION.md) corrigindo o bloco PowerShell para quando a procedure for promovida de DEFERRED para COMPLETED.
