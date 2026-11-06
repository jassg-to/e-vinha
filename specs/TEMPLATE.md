# specs/TEMPLATE.md — Esqueleto de spec

> Referência única para o que uma spec do evinha contém.
> `sdd-analista` Passo 3 segue esta estrutura. Atualizar aqui quando o skill mudar.

Cada feature mora em `specs/<YYYY-MM-DD>-<nome-curto>/`. Arquivada em `specs/archive/` após `sdd-avaliador` aprovar.

---

## Artefatos por fase

| Fase | Arquivo | Quem produz | Quando |
|---|---|---|---|
| 1 | `Analyst.md` | `sdd-analista` | Sempre |
| 1 | `Delta.md` | `sdd-analista` | Apenas brownfield (modifica comportamento existente) |
| 2 | `Architect.md` | `sdd-arquiteto` | Medium/Large/Complex |
| 2 | `tasks.md` | `sdd-arquiteto` | Medium/Large/Complex |
| 3 | `CriticReview.md` | `sdd-critico` (uma seção por rodada) | Medium/Large/Complex (mín. 1 rodada Medium, 2 Large/Complex) |
| 4 | `status.json` | `sdd-codificador` | Atualizado a cada passo |
| 5 | `EvalReport.md` | `sdd-avaliador` | Medium/Large/Complex |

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

## Baseline git

Registrado no início da Fase 1 (`sdd-analista` Passo 0b). Não atualizar depois. O `sdd-avaliador` lê para decidir o push final.

- **Branch:** <nome>
- **HEAD:** <sha completo>
- **Upstream:** <remote/branch, ou nenhum>
- **Estado de sync:** em sync | à frente | atrás | divergente | sem upstream
- **Working tree:** limpa | suja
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

`status` ∈ `not-started | in-progress | blocked | complete`. Mantido vivo pelo `sdd-codificador`.

---

## Referências cruzadas e regras de evolução

- **Abrir nova spec:** invocar `sdd-analista` (Passo 0 classifica escopo, Passo 3 produz `Analyst.md` no formato acima).
- **Pipeline por escopo:** Small → quick fix + nota em `STATE.md`; Medium/Large/Complex → analyst → architect → critic → coder → eval, com mínimo de rodadas do critic por escopo (Medium 1, Large/Complex 2); Complex foca as rodadas do critic nas ambiguidades. Cada fase termina com bloco `SDD HANDOFF`.
- **Arquivamento:** apenas após `sdd-avaliador` aprovar. `STATE.md` precisa ser atualizado antes do `mv` para `specs/archive/` — hooks Node bloqueiam o contrário (AD-018).
- **Referenciar decisões:** AD-NNN, B-NNN, L-NNN em [specs/STATE.md](STATE.md). Numeração estável: revisão substitui via `(supersedes AD-XXX)`, nunca renomeia.
