# Procedures

**Propósito:** Runbooks manuais one-time para setup que `firebase deploy` e CI não cobrem. Documentam sequências que, se puladas, causam falha silenciosa ou estado inconsistente.

**Quando criar um runbook aqui:**
- A sequência tem >3 comandos OU >2 passos em UI de console
- É one-time (ou rara o suficiente para esquecer entre execuções)
- Ausência do runbook já causou ou poderia causar escrita silenciosa em prod / falha de auth

**Formato esperado:**
- Filename: `SCREAMING_SNAKE_CASE.md`
- Estrutura obrigatória:
  1. Título + linha de status `> Status: PENDING | COMPLETED em YYYY-MM-DD`
  2. `## Pré-requisitos`
  3. `## Passos` (numerados; variante PowerShell/bash quando diferem)
  4. `## Verificação` (como confirmar que funcionou)
  5. `## Sintomas se faltar` (erros ou comportamentos que indicam que esse setup está faltando)
  6. `## Cross-references`
- Encoding: UTF-8 sem BOM, line endings LF
- Quando um runbook é executado: adicionar `## Status: COMPLETED em YYYY-MM-DD` no topo — **não deletar**, manter para referência histórica

**Cross-references:**
- [.claude/conventions/git-workflow.md](../conventions/git-workflow.md) — deploy/preview workflows
- [.claude/conventions/firebase.md](../conventions/firebase.md) §4 (Auth), §5 (security rules), §6 (região) — bootstrap manual por env
- [specs/STATE.md](../../specs/STATE.md) — decisões arquiteturais relacionadas
