# Anti-patterns

**Propósito:** Registro de padrões que causaram bugs reais — forjados em batalha, não teóricos.

**Filosofia:** Esta pasta inicia e pode permanecer vazia por meses. Isso é correto e esperado. Um anti-pattern só entra aqui depois de ter causado um incidente real. Erros teóricos ("isso poderia dar errado") pertencem ao `CLAUDE.md` como convenção positiva — não aqui como anti-pattern.

**Quando adicionar um arquivo aqui:**
- Um bug foi resolvido E a causa-raiz era um mal-entendido de convenção
- O mesmo erro foi cometido mais de uma vez

**Formato esperado:**
- Filename: `kebab-case.md` nomeando o domínio (ex.: `firebase-auth.md`, `go-testing.md`)
- Cada entrada segue a estrutura:
  - ❌ **Errado:** código ou comando que falhou
  - ✅ **Certo:** o que deveria ter sido feito
  - **Por quê:** razão técnica — constraint, invariante, ou bug específico que ocorre
- Referência ao incidente quando disponível (data, commit, ou B-NNN em `specs/STATE.md`)

**Enforcement:** arquivar uma spec sem atualizar `specs/STATE.md` é bloqueado por hook (AD-014): `spec-archive-gate.mjs` (PreToolUse do Claude Code), `lefthook-prepush-archive-gate.mjs` (pre-push) e o job `Archive gate` do CI. Registrar o anti-pattern continua sendo ritual manual.

**Cross-references:**
- [CLAUDE.md](../../CLAUDE.md) — convenções gerais + invariantes que sangraram. Convenções por domínio em [.claude/conventions/](../conventions/)
- [specs/STATE.md](../../specs/STATE.md) — blockers (B-NNN) e lições (L-NNN) relacionados
