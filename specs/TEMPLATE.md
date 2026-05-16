# specs/TEMPLATE.md — Esqueleto de spec

> Referência única para o que uma spec do evinha contém.
> `sdd-analyst` Passo 3 segue esta estrutura. Atualizar aqui quando o skill mudar.

Cada feature mora em `specs/<YYYY-MM-DD>-<nome-curto>/`. Arquivada em `specs/archive/` após `sdd-eval` aprovar.

---

## Artefatos por fase

| Fase | Arquivo | Quem produz | Quando |
|---|---|---|---|
| 1 | `Analyst.md` | `sdd-analyst` | Sempre |
| 1 | `Delta.md` | `sdd-analyst` | Apenas brownfield (modifica comportamento existente) |
| 2 | `Architect.md` | `sdd-architect` | Medium/Large/Complex |
| 2 | `tasks.md` | `sdd-architect` | Medium/Large/Complex |
| 3 | `CriticReview.md` | `sdd-critic` ou `sdd-harden` | Large/Complex (Medium pula) |
| 4 | `status.json` | `sdd-coder` | Atualizado a cada passo |
| 5 | `EvalReport.md` | `sdd-eval` | Large/Complex (Medium pula) |

Auto-Sizing (Small/Medium/Large/Complex) classifica no header do `Analyst.md` e direciona quais artefatos existem — ver [CLAUDE.md](../CLAUDE.md) → *Auto-Sizing*.

---

## Esqueleto: `Analyst.md`

```markdown
# Analyst: <Nome da feature>

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Small | Medium | Large | Complex

Por que esta mudança existe. Qual necessidade de qual papel ela atende.

## Escopo

**Incluído:**
-

**Excluído (não-objetivos):**
-

## Comportamento

Declarativo. "Quando X acontece, o sistema deve Y." NÃO prescrever framework ou arquivos.

-

## Regras e restrições

Invariantes que sempre valem. Regras de negócio. Requisitos de segurança.

-

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
|   |   |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
|   |   |
```

---

## Esqueleto: `Delta.md` (brownfield apenas)

```markdown
# Delta: <Feature>

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.

## ADICIONADO

Requisitos inteiramente novos.

-

## MODIFICADO

Formato: **comportamento original** → **novo comportamento**

-

## REMOVIDO

Requisitos que não se aplicam mais.

-
```

---

## Esqueleto: `status.json`

```json
{
  "current_step": 0,
  "total_steps": 0,
  "completed_steps": [],
  "status": "not-started",
  "errors": []
}
```

`status` ∈ `not-started | in-progress | blocked | complete`. Mantido vivo pelo `sdd-coder`.

---

## Referências cruzadas e regras de evolução

- **Abrir nova spec:** invocar `sdd-analyst` (Passo 0 classifica escopo, Passo 3 produz `Analyst.md` no formato acima).
- **Pipeline por escopo:** Small → quick fix + nota em `STATE.md`; Medium → analyst → architect → coder; Large → + harden + eval; Complex → igual Large com Critic focado em ambiguidades.
- **Arquivamento:** apenas após `sdd-eval` aprovar. `STATE.md` precisa ser atualizado antes do `mv` para `specs/archive/` — hooks Node bloqueiam o contrário (AD-018).
- **Referenciar decisões:** AD-NNN, B-NNN, L-NNN em [specs/STATE.md](STATE.md). Numeração estável: revisão substitui via `(supersedes AD-XXX)`, nunca renomeia.
