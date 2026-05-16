# Conventions

**Propósito:** Biblioteca de convenções por domínio, extraídas do `CLAUDE.md`. Organiza em arquivos navegáveis por tópico o que o `CLAUDE.md` cobre de forma linear.

**Quando adicionar um arquivo aqui:**
- Existe um domínio técnico com 4+ regras coesas que hoje vivem no `CLAUDE.md`
- Um novo stack entra no projeto (ex.: Python, Rust) com suas próprias convenções

**Formato esperado:**
- Filename: `kebab-case.md`
- Estrutura: `# Título`, seções `##` por tópico, seção `## Cross-references` no rodapé
- Tamanho: ≤200 linhas por arquivo
- Encoding: UTF-8 sem BOM, line endings LF
- Conteúdo: derivado de fontes existentes (`CLAUDE.md`, specs arquivadas) — nenhuma regra nova inventada aqui
- `conventions/X.md` é canônica para o domínio X. `CLAUDE.md` é canônico apenas para stack, índice de descoberta, invariantes que sangraram em incidente e convenções gerais cross-domain. Trim e inversão registrados em AD-020 (2026-05-25).

**Cross-references:**
- [CLAUDE.md](../../CLAUDE.md) — stack, índice, invariantes sangraram, convenções gerais (canônica nesses escopos apenas)
- [specs/STATE.md](../../specs/STATE.md) — decisões arquiteturais referenciadas nos cross-refs de cada arquivo
