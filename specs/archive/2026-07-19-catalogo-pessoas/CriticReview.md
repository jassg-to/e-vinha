# Critic Review: Catálogo central de pessoas

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Esta revisão passou por duas rodadas. Round 1 = self-critique (mesma sessão).
> Round 2 = fresh-eyes adversarial por agente independente (contexto zero).
> Todas as correções foram aplicadas em `Architect.md` / `tasks.md` em 2026-07-18.

## Round 2 (fresh-eyes) — findings

A segunda passada adversarial com contexto fresco encontrou **2 blockers + 3 warnings**
adicionais que o Round 1 não viu — todos sobre o estado real do código consumidor
(docs e forms), não sobre o design. Todos aplicados.

### Round 2 Blockers (aplicados)

| ID | Finding | Onde corrigido |
|----|---------|----------------|
| R2-B1 | `docs/design.md` (D34 L688 + L766) mantém "Sem entidade `Pessoa` dedicada" e furava o próprio critério de aceite do Passo 18b (`grep contatos/lookup docs/` → zero era impossível) | tasks.md Passo 18b (bullet `docs/design.md`, nota de supersede); Architect.md tabela "Arquivos a modificar" |
| R2-B2 | Smoke da #8a `frontend/e2e/atendimento.test.ts` quebra deterministicamente: fills via `input[type="text"].first()` (~L147/191/223) e assert de prefill `toHaveValue` (~L238) apontam para os `TextField` que o picker substitui; nenhum passo o reconciliava (cenário-mãe de L-001/AD-023) | tasks.md Passo 16b (novo); Architect.md §Smoke ("⚠️ Smoke da #8a precisa de reconciliação") + tabela |

### Round 2 Warnings (aplicados)

| ID | Finding | Onde corrigido |
|----|---------|----------------|
| R2-W1 | O "atalho de novo agendamento" da Recepção é `gotoNovoPrefill` → `goto(...)` (navegação por query-param), não form; o form real da Recepção é o walk-in inline (`walkinName`/`walkinPhone`) | tasks.md Passo 16 reescrito; Architect.md decisão 7 (superfícies exatas) |
| R2-W2 | Contrato de prefill `?novo=1&nome=&telefone=&remarcarDe=` (agendamentos ~L56-64) e prefill de remarcação (~L286-287) exigem props de valor inicial no `PessoaPicker`; brownfield sem `pessoaId` entra como texto solto | Architect.md decisão 7 (props `initialName`/`initialPhone`); tasks.md Passo 15 |
| R2-W3 | "Form de novo agendamento" no singular era ambíguo — `agendamentos/+page.svelte` tem dois forms de criação (walk-in ~L322 + regular ~L348) e um de edição; fixado: os 3 forms de criação recebem picker, edição não | tasks.md Passos 15/16; Architect.md decisão 7 |

### Round 2 Notes reconhecidas, não aplicadas

- `almoco.normalizeIdentity` (`reserva_service.go:146`) já implementa NFD + drop Mn + lower em produção — prova que `ç→c` folda; o receio do Riscos §3 é infundado, mas o unit test planejado (Passo 5) permanece por ser barato.
- Contagem das 7 referências em `journeys-reservador-af.yaml` confirmada — nenhuma ação além do Passo 18b.

### Round 2 — Riscos residuais (não verificáveis offline)

- Emulador servir o prefix range em `nameFold` sem pedir composite (Riscos §2). Plausível — espelha o range single-field de `ListAgendamentos` (AD-038) — mas só o run confirma. Primeiro passo de integration test (Passo 6) surfa rápido se falhar.

---

## Round 1 (self-critique) — findings

## Resumo

Plano sólido, bem encaixado nos padrões do projeto (AD-001/002/008/038), com riscos declarados honestamente pelo Architect. As verificações de codebase confirmaram quase todas as assunções. O achado principal foi de completude documental: o Delta reverte a BR-AF-AGD-021 mas nenhum passo atualizava os docs canônicos que a citam.

## Findings

### Correção
- 🟡 **R1-W3:** Analyst fala em "criada ou alterada" e traz edge cases de edição, mas o contrato só tem GET+POST — sem write path de edição nesta fatia. **Aplicado:** Architect.md agora declara explicitamente "Sem PATCH/DELETE de `Pessoa` nesta fatia" (edge cases de edição valem como regra futura).
- 🟢 Sentinel `` do prefix range está presente nos bytes do Architect.md (EF A3 BF) — falso alarme de leitura, nenhuma ação.

### Encaixe arquitetural
- 🟡 **R1-W1:** `CreateAgendamentoPayload` vive em `frontend/src/lib/api.ts:162`, não em `types.ts` — payloads ficam em `api.ts` por convenção do projeto. **Aplicado:** Passo 11 + tabela do Architect corrigidos (`Pessoa` → types.ts; payloads → api.ts).
- ✓ Pacote `pessoas` espelha `atendimento` (handler/service/types, `InjectCallerRoles` cópia, `requireAtendimento` gate antes de I/O) — padrão verificado em `atendimento/service.go:42` e `handler.go:99`.

### Integridade de dados
- 🟡 **R1-W2:** o `tx.Get(pessoas/{id})` precisa vir **antes** de qualquer `tx.Create` (Firestore Go: reads antes de writes na tx); no caminho walk-in a tx atual é write-only. **Aplicado:** nota de ordem na seção de regras do POST + Passo 8.
- ✓ `CreatePessoa` = `WriteBatch` mutação+audit (AD-002); vínculo entra na `RunTransaction` já existente do `CreateAgendamento` (verificada em `service.go:254`). `audit.Data(actor, "pessoa", id, action)` bate com o shape genérico do pacote `audit`.
- ✓ Sem composite index (prefix range single-field + igualdade) e sem mudança de rules (`pessoas` é Admin-SDK-only; deny-all em `firestore.rules:45` cobre) — postura AD-038.

### Segurança
- ✓ Mount dentro do grupo `authMW` (padrão `main.go:50-55`); permissão antes de I/O; `actorUID` do middleware. Catálogo visível a qualquer `roles.atendimento` — by design (Analyst).
- 🟢 Busca por 1 caractere retorna prefixo amplo — irrelevante na escala interna; debounce mitiga. Sem ação.

### Testes
- 🟢 **R1-N1 (aplicado):** curto-circuito de `SearchByTelefone` não-canonizável é testável sem emulator (`nil` client) — adicionado ao Passo 5.
- 🟡 **R1-W4:** "verificação de não-duplicata via `GET /pessoas` com Bearer" era ambígua — o backend exige ID token Firebase; `Bearer owner` só vale no REST do emulador. **Aplicado:** assert de contagem via REST do emulador (padrão dos smokes).
- ✓ Component tests com `@testing-library/svelte` são padrão vivo (10+ exemplos em `lib/components/`); seed `atendimento@e2e.test` existe (`users.ts:41`); `clearAgendamentos` existe como referência de cleanup.

### Tooling e env
- ✓ Nenhuma env var nova; `x/text v0.37.0` já é dependência direta do go.mod; `debounce.ts` não existe hoje (verificado — claim do Architect verdadeiro).

### Paralelização
- ✓ File locks e overlap cross-feature com #8b declarados com precisão (confirmado pelo Round 2 contra a spec `af-agendamentos-atendente`). Implementação em série, rebase consciente.

### Completude
- 🔴 **R1-B1:** Delta REMOVIDO reverte BR-AF-AGD-021, mas `tasks.md` não tinha passo atualizando `docs/business-rules/atendimento-fraterno/agendamentos.md:91` nem `docs/journeys-reservador-af.yaml` (7 referências a `/contatos/lookup`). **Aplicado:** Passo 18b novo (+ tabela do Architect). O Round 2 ampliou o mesmo passo com `docs/design.md` (R2-B1).
- 🟡 **R1-W5:** `AgendamentoCard` (chip opcional) listado em "Arquivos a modificar" sem passo em tasks.md. **Aplicado:** removido da tabela; anotado como fora da fatia.
- ✓ `status.json` recontado após as rodadas: 21 passos (19 originais + 16b + 18b).

### Deploy / CI
- ✓ Sem secret novo, sem mudança de rules/indexes (sem deploy manual prévio), sem CORS novo. Nada a fazer.

### Escopo
- ✓ `debounce.ts` e `PessoaPicker` em `components/pessoas/` justificados pelo Analyst (busca incremental; peça de plataforma). Sem creep.

### Contradição com AD/MEMORY
- ✓ AD-038 (apiFetch, sem onSnapshot, sem rules) seguido; AD-002 (batch/tx) seguido; BR-ACL (roles.atendimento presença) seguido; ROADMAP já registra a absorção da #11 pela P1. A reversão da BR-AF-AGD-021 é deliberada e registrada no Delta — não é contradição, é a feature.

## Veredito

- [x] **Aprovado** — blockers das duas rodadas aplicados; prosseguir para Fase 4 (Coder)
- [ ] **Precisa revisão**
