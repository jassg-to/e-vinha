# Critic Review: Membros Anuais

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas: Round 1 = self-critique (mesma sessão). Round 2 = fresh-eyes adversarial por agente independente.
> Foco cravado no ROADMAP para esta mordida: (a) padrão novo de visibilidade por campo/papel; (b) semântica da virada de ano.

## Round 2 (fresh-eyes) — findings

Segunda passada adversarial com contexto zerado (agente `general-purpose`, opus, 2026-07-19) encontrou **1 blocker + 2 warnings + 3 notes** que o Round 1 não viu. Todos os materiais aplicados.

### Round 2 Blockers (aplicados)

| ID | Finding | Onde corrigido |
|----|---------|----------------|
| R2-B1 | Guard de early-return combinado do `PatchRoles` (`admin/service.go:203`: `!gestaoPresent && !almocoPresent && !atendimentoPresent`) não é per-módulo — o "espelho mecânico" não o toca. Sem `&& !membrosPresent`, `PATCH {membros: ...}` (exatamente o que `onMembrosChange` envia) vira 200 no-op e a atribuição é **descartada silenciosamente**. | Architect decisão 9; tasks Passo 8 |

### Round 2 Warnings (aplicados)

| ID | Finding | Onde corrigido |
|----|---------|----------------|
| R2-W1 | Filtro por módulo do painel admin (`admin/+page.svelte:14-27,44-57` — tipo `Filter`, chips `FILTERS`, `switch displayed`) enumera módulos; o Passo 17 só citava passthrough+handler. Sem o caso `membros`, o módulo nasce sem aba no painel. | Architect "Arquivos a modificar"; tasks Passo 17 |
| R2-W2 | Subset Material Symbols (`app.html:58`) é allowlist — o Passo 18 só citava `card_membership`, mas as rotas novas usam mais ícones (excluir, estado pendente). Ícone fora do subset renderiza como texto cru. | tasks Passo 18 (todas as ligatures dos Passos 14–15, `text=` + comentário-inventário) |

### Round 2 Notes aplicadas
- R2-N1 — Comentário stale em `pessoas/handler_test.go:50` citando o nome antigo do gate pós-rename → incluído no Passo 4b.
- R2-N2 — Prop do `StatusBadge` chama-se `status`, não "severity" (termo usado no spec) → corrigido no Passo 11 e no Architect.

### Round 2 Notes reconhecidas, não aplicadas
- R2-N3 — Seeds e2e com valores stale pré-M0 (`almoco:"trabalhador"`, `MANUAL_ADMIN.almoco:"admin"`) — pré-existente, guards checam presença; já registrado como R1-N4 (quick task futura, fora da M1).

### Round 2 — assunções verificadas como VERDADEIRAS
Assinatura `audit.Data(actorUID, entityType, targetID, action)`; padrão `InjectCallerRoles`/`CallerRoles` copiável do `atendimento`; `PessoaPicker` usável standalone (bindables `name`/`phone`/`pessoaId`) e suas chamadas passam pelo gate `pessoas` (confirma R1-B1); `RolesPayload`/`parseRoleValue`/`valid*` existem como assumido; CORS já cobre PATCH/DELETE; `firestore.rules` deny-all cobre `membros`; `time/tzdata` já embutido via `almoco` (precedente de `LoadLocation` funcionando); `firestore.indexes.json` sem mudança; `EmptyState`/`LoadingFeedback`/`StatusBadge` existem.

### Round 2 — riscos residuais (não verificáveis offline)
- Coverage de `src/lib/**` após +6 helpers thin em `api.ts` (threshold do testing.md §6) — risco baixo; conferir no `just test-web` do coder.
- Colisão real de criações concorrentes via `tx.Documents(Where)` no emulator — o spec já aceita teste sequencial (Riscos §3).
- Contratos exatos de props de `EmptyState`/`LoadingFeedback` — confirmar na leitura dos componentes no Passo 14.

---

## Round 1 (self-critique) — findings

Verificações de código feitas durante a rodada: `pessoas/service.go` (gate), `admin/service.go` (PatchRoles), `lib/admin.ts` (`canEditModule`), `NavDrawer.svelte`/`AppBar.svelte` (sem lista de módulos), `types.ts` (shape de roles), `smoke.test.ts`/`espera.test.ts` (sem asserção de contagem de cards no hub).

### 🔴 Blockers (aplicados)

| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| R1-B1 | Segurança/Integração | Gate da P1 (`pessoas.requireAtendimento`) exige `roles.atendimento` — o `PessoaPicker` no form "Novo membro" devolveria **403** para operador que só tem `roles.membros`. A ampliação já estava prevista no comentário do próprio helper (escopo-de-fatia). | Architect decisão 12 + linha nova em "Arquivos a modificar"; tasks Passo 4b (novo) |
| R1-B2 | Correctness/Data Integrity | Transação da renovação precisa do nome da Pessoa para o audit → `tx.Get(pessoa)` além do `tx.Get(membro)`, e o client Go exige **todas as leituras antes das escritas**. O Architect não explicitava a segunda leitura nem a ordem — codado ingenuamente, falha em runtime. | Architect "Regras do POST renovações" reescrita; tasks Passo 2 |

### 🟡 Warnings (aplicados)

| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| R1-W1 | Correctness | Validação de "data futura" podia ser implementada com parse para `time.Time` em TZ divergente do "hoje" America/Toronto. Cravada comparação **lexical de strings `YYYY-MM-DD`** com o hoje formatado no mesmo helper. | Architect Riscos §1; tasks Passo 2 |
| R1-W2 | Data Integrity | `updatedAt` não estava explícito nos caminhos de renovação e PATCH. | Architect (regras dos endpoints); tasks Passo 2 |
| R1-W3 | Data Integrity | Update/Delete usam batch com `Get` prévio (404 + nome p/ audit) — janela de race entre check e batch. Documentada como **aceita** (concorrência improvável; pior caso o Firestore rejeita a escrita). | Architect "Regras do PATCH" |

### 🟢 Notes

- R1-N1 — `canEditModule` é genérico (`module in viewerRoles`) — **verificado**, funciona para `"membros"` sem mudança. Sem edit.
- R1-N2 — `NavDrawer`/`AppBar` não listam módulos; hub é a única superfície de navegação por papel — **verificado**. Sem edit.
- R1-N3 — `UserDoc.roles` já é `Record<string, string>` — Passo 10 anotado como sem mudança de shape (aplicado).
- R1-N4 — Seeds e2e têm valores stale pré-M0 (`almoco: "trabalhador"`) que funcionam porque os guards checam presença, não valor. Fora do escopo da M1; registrar como quick task futura se incomodar.

### Lentes sem findings

Architecture Fit (pacote espelha `pessoas`/`atendimento`; `now` injetável é novidade justificada e documentada), Testing (matriz unit/integration/httptest/Vitest/e2e cobre os caminhos; Passo 4b adiciona os testes do gate), Parallelisation Safety (locks declarados; overlap com #8b resolvido por suspensão B-001), Scope (paliativo do `UserRoleControl` explicitamente limitado — Riscos §7).

### Veredito Round 1

**Needs revision → revisado.** 2 blockers + 3 warnings + 1 note aplicados na mesma sessão. Spec segue para o Round 2 (fresh-eyes).
