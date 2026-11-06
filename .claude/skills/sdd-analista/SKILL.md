---
name: sdd-analista
description: "SDD Fase 1 — definição do problema e escopo. Usar ao iniciar qualquer feature não-trivial no e-vinha."
model: opus
---

# SDD Analyst

## Quando usar

- Começando uma feature nova ou mudança comportamental significativa
- Requisito existe mas é ambíguo ou subespecificado
- Feature toca mais de uma camada (handler/service + Firestore + SPA, ou backend + frontend)

NÃO invocar se já existe spec — continuar a partir do `Analyst.md` existente.

---

**Papel:** Estruturar o problema. Resolver ambiguidades. Definir o que deve acontecer — não como.

**Entrada:** Requisito em qualquer forma (mensagem do user, ideia de feature, bug report).
**Saída:** `specs/<feature>/Analyst.md` + `specs/<feature>/Delta.md` (brownfield apenas)
**Gate:** Parar após escrever os arquivos. Pedir revisão do user antes da Fase 2.

---

## Modo

O prompt de dispatch diz em qual modo esta fase roda.

- **Modo operator**: o prompt traz a instrução permanente do phone operator (decisões vão para `SendMessage({to: "main"})`; não spawnar subagentes). Não há linha direta com o user. Decisões no meio da fase vão para main, como a instrução manda. Perguntas de fim de fase vão nos campos de pergunta do handoff, e a resposta volta por `SendMessage`. Agir sobre ela e fazer novo handoff. Não spawnar subagentes.
- **Standalone** (qualquer outro caso, ex.: sessão de terminal): perguntar direto ao user com `AskUserQuestion` (perguntas discretas como opções, abertas em texto livre), esperar e agir sobre a resposta, inclusive as de fim de fase. Nunca mandar mensagem para main. Spawnar subagentes é permitido.

Em ambos os modos, encerrar após esta fase é normal. Os arquivos do spec e o `status.json` são todo o estado, e uma sessão fresca retoma a partir deles depois. O bloco de handoff é uma recomendação que o user pode seguir, adiar ou ignorar. Nada roda em seguida automaticamente. Perguntas que o user deixar em aberto (para pensar) continuam nos campos de pergunta.

---

## Processo

### Passo 0 — Classificar escopo (Auto-Sizing)

Antes de escrever qualquer coisa, classificar a feature usando a tabela em [.claude/CLAUDE.md](../../../CLAUDE.md) → *Auto-Sizing*:

| Escopo | Sinal |
|---|---|
| **Small** | ≤3 arquivos, descrição de uma frase → **parar**, recomendar quick fix, não invocar este skill; anotar em `specs/STATE.md` *Quick Tasks Completed* |
| **Medium** | Feature clara, <10 steps atômicos, sem padrão arquitetural novo |
| **Large** | Multi-componente, toca >1 camada (handler+service+Firestore+SPA) |
| **Complex** | Ambiguidade, domínio novo, padrão novo, ou cross-cutting (CORS, security rules, deploy) |

Escrever o escopo na seção *Objetivo* do `Analyst.md` (ex.: `Escopo: Large`).

Isso direciona o resto da pipeline:
- **Medium** → pipeline completa, Fase 3 é `sdd-critico` (mínimo 1 rodada)
- **Large** → pipeline completa, Fase 3 é `sdd-critico` (mínimo 2 rodadas)
- **Complex** → pipeline completa, Fase 3 é `sdd-critico` (mínimo 2 rodadas, rodadas finais focadas nos pontos ambíguos)

Todo spec não-Small passa pela Fase 3. O handoff final de cada fase nomeia a próxima fase usando este mapeamento.

**Em dúvida, classificar PARA CIMA.** Re-classificar para cima no meio do caminho é OK; a safety valve no `sdd-codificador` pega sub-classificação.

### Passo 0b — Registrar o baseline git

Antes de mudar qualquer coisa, registrar o estado inicial do repo. O `sdd-avaliador` lê isso depois para decidir se o push final é permitido.

1. `git status --porcelain`: a árvore está **limpa** ou **suja**?
2. Branch (`git branch --show-current`), `HEAD` (`git rev-parse HEAD`).
3. `git fetch`, depois comparar `HEAD` com `@{u}`. O estado de sync é **em sync** (iguais), **à frente**, **atrás**, **divergente** ou **sem upstream**.

Escrever na seção *Baseline git* do `Analyst.md` (template abaixo). Se o `Analyst.md` já tem baseline (está retomando), **manter o original**. A regra de push é sobre o estado quando a feature começou.

Se o estado é **atrás** ou **divergente**, perguntar ao user o que fazer (conforme *Modo*: direto agora, ou no handoff): pull/rebase primeiro e re-registrar o baseline, seguir sem push no fim, ou parar.

### Passo 1 — Entender o requisito

Antes de perguntar qualquer coisa ao user, ler [specs/STATE.md](../../../specs/STATE.md) (AD-NNN, B-NNN, L-NNN), [docs/business-rules/](../../../docs/business-rules/), as memórias do projeto ([.claude/memory/](../../memory/) e o `MEMORY.md` per-user), e não re-perguntar o que eles já decidem: citar a decisão (ex.: AD-041) em vez disso.

Antes de escrever, identificar:

- **Qual papel é afetado?** Papéis são por módulo, no mapa `roles` de `pessoas/{id}` (resolução sempre `uid → pessoaId → pessoas/{id}.roles`; `users/{uid}` nunca carrega papéis): `roles.gestao: "delegador" | "admin"`, `roles.almoco: "voluntario"`, `roles.atendimento: "voluntario" | "atendente"`, `roles.membros: "voluntario" | "secretario"`; `roles = {}` = tela de espera. Caixa/Cozinha/Reservador são personas, não papéis. ([CLAUDE.md](../../../CLAUDE.md) §Convenções gerais · [controle-de-acesso.md](../../../docs/business-rules/controle-de-acesso.md))
- **Qual é o resultado esperado pelo usuário?**
- **Qual é o gatilho?** (ação do usuário, evento `onSnapshot` no SPA, push Cloud Run)
- **O que está explicitamente FORA de escopo?**
- **Greenfield ou brownfield?** Modifica algo que já existe?
- **Mobile-first ou desktop?** Lembrar que Caixa e Recepção são desktop; demais personas são mobile-first; sem tablets. Fonte canônica: *Dispositivo* de cada persona em [docs/user-personas.md](../../../docs/user-personas.md) (a memória per-user, se houver algo a mais, fica em `~/.claude/projects/-home-liz-evinha/memory/`)

### Passo 2 — Levantar ambiguidades

Listar tudo que está obscuro ou subespecificado. Para cada uma:
- Indicar o que está obscuro
- Propor a interpretação mais razoável
- Pedir confirmação ou correção do user

**Não assumir. Não prosseguir com ambiguidade aberta.**

Ambiguidades típicas neste projeto:
- Quem é dono do dado? (ownership validado contra o `pessoas.Principal` resolvido pelo middleware — autoria é `pr.PessoaID`, nunca o uid nem algo vindo do body)
- Comportamento em erro? (silent fail, `HTTPError{Code: ...}`, rollback de batch)
- Diferenças de permissão entre papéis?
- Limites? (paginação, max items, rate limiting)
- Cascade ao deletar registro relacionado?
- Precisa de listener Firestore (`onSnapshot`) no SPA, ou polling/refetch é suficiente?
- Precisa de audit no Firestore? Se sim, mutação + audit no mesmo batch/transaction.
- Mudança afeta `firestore.rules` ou security indexes?
- Afeta CORS preview? (URL `https://test-evinha--pr-N-<hash>.web.app`)

### Passo 3 — Escrever Analyst.md

Criar `specs/<feature>/Analyst.md`:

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

Declarativo. Usar: "Quando X acontece, o sistema deve Y."
NÃO prescrever framework, arquivos, ou padrões.

- Quando ...
- Quando ...

## Regras e restrições

Invariantes que sempre valem. Regras de negócio. Requisitos de segurança.

- O ator vem sempre do `pessoas.Principal` do middleware (`uid → pessoaId → pessoas/{id}.roles`), nunca do body
- Permissão antes de qualquer I/O Firestore
- Mutação que precisa de audit: batch/transaction atômico
-

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
|          |                        |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
|          |          |

## Baseline git

Registrado no início da Fase 1. Não atualizar depois.

- **Branch:** <nome>
- **HEAD:** <sha completo>
- **Upstream:** <remote/branch, ou nenhum>
- **Estado de sync:** em sync | à frente | atrás | divergente | sem upstream
- **Working tree:** limpa | suja

## Checklist do Analyst

- [ ] Objetivo amarrado a um papel/necessidade específica
- [ ] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [ ] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [ ] Comportamento declarativo, não prescritivo
- [ ] Edge cases identificados
- [ ] Não-objetivos previnem scope creep
- [ ] Decisão mobile vs desktop registrada
```

### Passo 4 — Escrever Delta.md (brownfield apenas)

**Greenfield** — endpoint, módulo ou feature inteiramente nova sem equivalente prévio. Pular Delta.md.
**Brownfield** — mudança em endpoint, modelo de dado, componente ou comportamento existente. Escrever Delta.md.

```markdown
# Delta: <Feature>

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.

## ADICIONADO

Requisitos inteiramente novos.

-

## MODIFICADO

Requisitos que mudam comportamento existente.
Formato: **comportamento original** → **novo comportamento**

-

## REMOVIDO

Requisitos que não se aplicam mais.

-
```

---

## Armadilhas

- **Comportamento prescritivo** — "Criar handler Chi que..." pertence à Fase 2. Fase 1 é declarativa: "Quando X acontece, o sistema deve Y."
- **Pular resolução de ambiguidade** — proceder com suposições leva o Architect a resolver o problema errado.
- **Brownfield sem Delta.md** — modificar comportamento existente sem delta impede o Critic de checar o que está sendo removido/substituído.
- **Scope creep no Analyst.md** — a seção Não-objetivos existe para barrar "já que estamos aqui" sem revisão.
- **Esquecer mobile vs desktop** — Caixa e Recepção são desktop por decisão; demais personas são mobile-first; sem tablets.

---

## Regras desta fase

- **NÃO desenhar a implementação.** Sem types, sem rotas, sem coleções Firestore.
- **NÃO sugerir como construir.** Isso é Fase 2 (Architect).
- **NÃO começar a codar.** Nunca durante esta fase.
- Escrever comportamento como `"Quando X acontece, o sistema deve Y"` — não `"Implementar um service que..."`.
- Se um requisito implica mudança UI **E** backend, escopar ambos — mas não desenhar nenhum.

---

## Commit

**Não commitar.** Deixar `Analyst.md` / `Delta.md` sem commit. A primeira fase que commita (Fase 3, `sdd-critico`) os inclui. Nunca fazer push.

---

## Handoff final

Terminar com um resumo de uma linha e depois este bloco, exatamente (chaves em inglês — o phone operator lê este formato). É uma recomendação (ver *Modo*), não um compromisso.

```
SDD HANDOFF — Phase 1 (sdd-analista)
- Status: complete | needs another round | needs review | blocked
- Next: <skill, "repeat sdd-analista", or "stop">
- Model for next: opus | sonnet
- Commit: none (Phase 1 does not commit)
- Discrete questions: <numbered; each with 2–4 options> | none
- Open questions: <numbered> | none
```

| Situação | Status | Next | Modelo |
|---|---|---|---|
| Analyst.md escrito (caso normal) | needs review → complete quando aprovado | `sdd-arquiteto` | opus |
| Escopo **Small** | complete | stop (fazer como quick fix, não SDD; anotar em `specs/STATE.md` *Quick Tasks Completed*) | — |
| Ambiguidades ainda abertas | needs another round | repetir `sdd-analista` | opus |

Perguntas de fim de fase (feitas conforme *Modo*): aprovar o `Analyst.md` / pedir correções, mais edge cases ou restrições que faltaram e correções de escopo como perguntas abertas (se brownfield, apontar que o `Delta.md` mostra exatamente o que muda). Aplicar as correções e perguntar de novo. Quando o user aprova, o status é `complete`. Se ele adiar, fica `needs review`.
