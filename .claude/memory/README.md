# .claude/memory/ — Memória persistente do projeto (versionada)

> Contexto não-óbvio do projeto que **não cabe** em nenhum bucket canônico (convenção, AD/B/L, regra de negócio, runbook, skill). Tipicamente: estado transiente, meta-guidance, ou observações cross-cutting que orientam o agente.

## Quando entra um arquivo aqui

- O conhecimento é **do projeto** (não específico de uma pessoa) → vai no git
- **Não cabe** em `.claude/conventions/X.md`, `specs/STATE.md` (AD/B/L), `docs/business-rules/`, `.claude/procedures/`, nem nas skills SDD → não há lugar canônico
- É **transiente ou contextual** — vai mudar ou ser substituído quando o projeto evoluir (ex.: maturidade pré-produção)

## Quando NÃO entra

- Convenções estáveis de código → `.claude/conventions/<domínio>.md`
- Decisões arquiteturais com data + razão + onde → `specs/STATE.md` como AD-NNN
- Blockers e lições retrospectivas → `STATE.md` como B-NNN/L-NNN
- Regras de negócio formais (consumidas por dev/produto) → `docs/business-rules/`
- Descrição de personas-usuário → `docs/user-personas.md`
- Runbooks passo-a-passo → `.claude/procedures/`
- Regras de processo das skills SDD → `.claude/skills/<skill>/SKILL.md`
- **Memória pessoal** (perfil, preferências individuais) → `~/.claude/projects/<endereço>/memory/` (per-user, fora do repo)

## Como referenciar

A partir de outros arquivos do repo: `[[baseline]]`, `[[maturity]]` (estilo wiki) ou link relativo direto. Se uma memória for promovida a convention/AD/regra-de-negócio, **delete** o arquivo aqui no mesmo PR — duplicação é débito.
