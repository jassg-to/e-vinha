# Architect: papel-voluntario

> Phase 2 — Design decisions. Approved before coding begins.
> Implementation checklist is in tasks.md.

## Approach

Rename mecânico do valor de papel `"membro"` → `"voluntario"`, sem mudança de semântica.
A autorização do sistema é por **presença da chave** `roles.<modulo>` (confirmado: nenhum
literal `"membro"` em código de produção fora do pacote `admin` e dos dois componentes de
seleção de papel), então o rename se concentra em três frentes:

1. **Backend** — os conjuntos de valores válidos em `admin/service.go`
   (`validAlmoco`/`validAtendimento`) e comentários de tipo em `admin/types.go`.
2. **Frontend** — as listas de opções em `UserRoleControl.svelte` e `AdminUserRow.svelte`.
   Value no wire: `"voluntario"` (ASCII); label de exibição: `"voluntário"` (acentuado) —
   diverge do padrão atual label=value, decisão da Fase 1 (grafia pt-BR na UI).
3. **Docs vivos** — BR-ACL-001/005..008, personas, journeys, CLAUDE.md (seção Papéis).
   Docs arquivais e histórico de audit ficam intactos (Analyst.md, non-goals).

Sem período de transição: o valor antigo vira inválido no deploy e o banco do projeto real
é **zerado** (decisão 2026-07-19) — passo operacional manual, gate da Liz, último da lista.

**Cuidado transversal:** nem toda ocorrência da palavra "membro" é o valor de papel
(ex.: prosa "membros comuns", nomes em fixtures). Cada substituição em teste/doc deve ser
verificada como *valor de papel* antes de trocar; prosa que descreve voluntários muda para
"voluntário(s)", prosa sobre associados oficiais não existe ainda (chega na M1).

## API Contract

Nenhuma rota, método ou shape muda. Única alteração observável: o conjunto de valores
aceitos por `PATCH /api/admin/users/{uid}/roles` (nomes exatos conforme código atual):

| Campo | Valores válidos (antes) | Valores válidos (depois) |
|---|---|---|
| `almoco` | `"membro"` \| null | `"voluntario"` \| null |
| `atendimento` | `"membro"` \| `"atendente"` \| null | `"voluntario"` \| `"atendente"` \| null |
| `gestao` | `"delegador"` \| `"admin"` \| null | (inalterado) |

Valor inválido (inclusive o antigo `"membro"`) → 400 com mensagem pt-BR existente.

## Data Model Changes

Sem mudança de schema. `roles` continua `map[string]string` em `users/{uid}`.
Sem migração: banco do projeto real é zerado (passo operacional, não código).

## Files to Create

Nenhum.

## Files to Modify

| File | Change |
|------|--------|
| `backend/internal/admin/service.go` | `validAlmoco = {"voluntario"}`, `validAtendimento = {"voluntario","atendente"}` + comentários (l.28-30, 125) |
| `backend/internal/admin/types.go` | Comentários de exemplo (l.14, 23, 24, 33) |
| `backend/internal/admin/service_test.go` | Fixtures/asserts com valor de papel (5 ocorrências) |
| `backend/internal/almoco/*_test.go` (7 arquivos) | Fixtures de roles (24 ocorrências mecânicas) |
| `backend/internal/atendimento/service_test.go` | 1 ocorrência |
| `backend/internal/pessoas/service_test.go` | 1 ocorrência (verificar que é valor de papel, não nome) |
| `frontend/src/lib/components/UserRoleControl.svelte` | Opções: value `"voluntario"`, label `"voluntário"` |
| `frontend/src/lib/components/AdminUserRow.svelte` | Idem |
| `frontend/src/lib/**/*.test.ts` (5 arquivos) | Fixtures/asserts (12 ocorrências; atenção a asserts de label exibido) |
| `docs/business-rules/controle-de-acesso.md` | BR-ACL-001, 005, 006, 007, 008 — grafia do valor |
| `docs/user-personas.md` | Papéis técnicos + prosa "membros" → "voluntários" (l.11, 37, 69, 97, 124, 155, 200, 230-233) |
| `docs/journeys-*.yaml` (7 arquivos) | Menções ao valor/termo de papel |
| `docs/business-rules/atendimento-fraterno/*.md` (2 arquivos) | Menções a "membro" como papel do AF |
| `CLAUDE.md` | Seção Convenções gerais, bullet Papéis (l.140) |

## Dependencies Between Steps

- Steps de teste (3, 4, 5, 8) dependem dos steps de código do mesmo layer (1, 2, 6, 7) —
  rename em par, senão os testes quebram no meio.
- Step 13 (guard grep + suites completas) depende de todos os anteriores de código/teste.
- Step 14 (zerar banco, operacional) depende do deploy do código novo e é **manual, com
  gate explícito da Liz** — nunca executado por agente sem confirmação.
- Docs (9-12) não dependem de código; podem ir a qualquer momento antes do step 13.

## Parallelisation Opportunities

- Backend (1-5), frontend (6-8) e docs (9-12) são trilhas independentes entre si.
- File locks: cada step toca arquivos distintos; sem conflito declarado. Dentro do step 4
  os 7 arquivos são do mesmo pacote — manter num step só (uma rodada de `go test` valida).

## Risks & Open Questions

- **Falso positivo de replace:** "membro" em prosa/fixture que não é valor de papel.
  Mitigação: revisar cada match; o guard do step 13 usa grep dirigido (`"membro"` com
  aspas em código; leitura humana nos docs).
- **Asserts de label:** testes de frontend que asseguram o texto exibido precisam esperar
  `"voluntário"` acentuado (label) vs `"voluntario"` (value) — não misturar.
- **Janela deploy→reset:** entre o deploy e o zerar do banco, docs `users/{uid}` antigos
  com `"membro"` seguem funcionando (autorização por presença de chave) — comportamento
  aceito no Analyst.md, sem código de acomodação.

## Architect Checklist

- [x] Approach fits existing project patterns
- [x] API contract defined before any code (if applicable)
- [x] Schema changes identified (or explicitly none)
- [x] Auth and ownership checks included in plan (inalterados — presença de chave)
- [x] No step requires modifying multiple unrelated files
- [x] Parallelisation opportunities and file locks declared
- [x] Notification/event needs considered for mutations affecting live state (n/a — audit existente já cobre; strings novas usam valor novo)
