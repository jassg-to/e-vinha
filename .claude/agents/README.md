# Agents

**Propósito:** Pasta reservada para agents customizados do Claude Code.

**Filosofia:** Esta pasta pode permanecer vazia por meses. Isso é correto e esperado. Um agent concreto só entra aqui quando houver necessidade identificada e validada — não por antecipação. Mesma filosofia do `anti-patterns/`.

**Quando adicionar um arquivo aqui:**
- Há uma tarefa recorrente e bem-definida que se beneficia de contexto e ferramentas específicas
- O agent foi validado em uso real antes de ser formalizado aqui

**Formato esperado:**
- Filename: `kebab-case.md` nomeando o papel (ex.: `code-reviewer.md`)
- YAML frontmatter: `name`, `description`, `model`, `tools` (lista de ferramentas permitidas)
- Corpo: prompt de sistema em Markdown

**Exemplo de frontmatter:**
```yaml
---
name: code-reviewer
description: Revisa PRs focando em segurança e convenções do projeto
model: claude-opus-4-5
tools: [Read, Glob, Grep]
---
```

**Cross-references:**
- [CLAUDE.md](../../CLAUDE.md) — stack + convenções gerais. Convenções por domínio em [.claude/conventions/](../conventions/)
- [specs/STATE.md](../../specs/STATE.md) — decisões arquiteturais (AD-014, AD-018)
