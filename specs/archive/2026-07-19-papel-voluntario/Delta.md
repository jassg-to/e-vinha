# Delta: papel-voluntario

> Specification delta — what changes relative to the current system.

## ADDED

- Nada — nenhum comportamento novo. Rename puro de valor de papel.

## MODIFIED

- **BR-ACL-001** — estrutura de `users/{uid}.roles`:
  `almoco?: "membro"` → `almoco?: "voluntario"`;
  `atendimento?: "membro" | "atendente"` → `atendimento?: "voluntario" | "atendente"`.
- **BR-ACL-005/006** — texto passa a dizer `roles.almoco = "voluntario"`; semântica de
  acesso idêntica.
- **BR-ACL-007** — `roles.atendimento = "membro"` → `roles.atendimento = "voluntario"`;
  mesmas capacidades.
- **BR-ACL-008** — `"atendente"` concede adicionalmente ao papel `"voluntario"` (antes:
  `"membro"`); mesma lista de capacidades.
- **Validação do backend (pacote `admin`)** — conjunto de valores válidos:
  `almoco: {"membro"}` → `{"voluntario"}`;
  `atendimento: {"membro","atendente"}` → `{"voluntario","atendente"}`.
- **UI de gestão (seleção de papéis)** — opção exibida "membro" → "voluntário"
  (value `"voluntario"`).
- **Docs vivos** (`user-personas.md`, journeys YAML, BRs de módulo, CLAUDE.md seção
  Papéis) — toda menção ao **valor de papel** `"membro"` vira `"voluntario"`/"voluntário".
- **Dados existentes** — banco do projeto Firebase real é **zerado** (sem migração;
  decisão de 2026-07-19, dados eram de teste). Contas se recadastram no primeiro login e
  papéis são reatribuídos via painel. Emulator re-seeda com o valor novo.

## REMOVED

- O valor de papel `"membro"` deixa de ser válido em qualquer módulo. O termo "membro"
  fica reservado ao associado oficial da nonprofit (módulo Membros, futura M1).
