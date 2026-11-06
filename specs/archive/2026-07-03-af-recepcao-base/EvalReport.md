# Eval Report: Atendimento Fraterno — Recepção base (af-recepcao-base)

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco (sessão iniciada com /clear).

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (`firebase emulators:exec`) | ✅ todos passaram, 0 falhas |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ 8/8 `--- PASS` no pacote `atendimento`, 0 SKIP no run inteiro |
| Backend coverage (`atendimento`, com emulador) | ✅ 75.4% ≥70% |
| Frontend lint (prettier + eslint) | ✅ 0 erros |
| Frontend svelte-check | ✅ 581 arquivos, 0 erros, 0 warnings |
| Frontend build (`adapter-static`) | ✅ limpo |
| Frontend tests (vitest) | ⚠️ 8 falhas em 3 arquivos **não tocados pela feature** (theme/AuditFilter/UserRoleControl — pré-existentes/ambiente); o `phone.test.ts` da AF passa 18/18 |
| E2E Playwright (`atendimento.test.ts`, sob stack `just all`) | ✅ 6/6 passaram, incl. 2 smokes de submit (walk-in + regular via DatePicker) |
| Firestore rules | ✅ sem mudança — justificado (SPA não lê `agendamentos` direto; deny-all cobre) |

**Detalhe integration (`-v`):** `TestIntegration_CreateAgendamento_ThirdInSameSlot_Returns409`, `_CancelAgendamento_FreesSlot`, `_CreateAgendamento_AuditInSameTx`, `_UpdateAgendamento_MovingToFullSlot_Returns409`, `_UpdateAgendamento_RevalidatesExcludingSelf`, `_UpdateAgendamento_UncancelIntoFullSlot_Returns409`, `_ListAgendamentos_FromOnwardIncludesFuture`, `_UpdateAgendamento_NonExistent_Returns404` — todos `--- PASS`. Run inteiro: 0 SKIP, 0 FAIL.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos do Architect existem e implementam o descrito (types/service/handler + 3 test files + AgendamentoCard + atendimento.test.ts; modificados main.go/types.ts/api.ts/phone.ts/phone.test.ts/+page.svelte/app.html/users.ts). |
| COMPORTAMENTO | ✅ | Os 11 comportamentos do Analyst estão presentes (ver Findings sobre o default do GET). |
| EDGE CASES | ✅ | Todos os 12 cenários da tabela do Analyst tratados; os de I/O (3º no slot, mover p/ slot cheio, cancelar libera, un-cancelar em slot cheio) cobertos por integration. |
| TESTS | ✅ | service_test (nil client, sem emulator), handler_test (httptest), integration (`t.Skip` se offline) separados; ramos de erro testados; coverage 75.4%. |
| PADRÕES | ✅ | handler/service/types; permissão antes de I/O (`requireAtendimento` 1ª linha); audit no mesmo `RunTransaction`; `actorUID` do middleware; Svelte 5 runes; guard `if (!browser)`; store subscribe-only; sem `onSnapshot`. |
| SEGURANÇA | ✅ | `/atendimento` montado dentro de `r.Route("/api/v1")` sob `authmw.Authenticator` (main.go:50-55); body validado; sem rules novas (justificado); sem credencial em log. |
| CONFIG | ✅ | Nenhuma env var nova; emulator hosts cobertos por `just api`/`just test`. |
| NO EXTRAS | ⚠️ | Duas adições além do plano escrito, ambas documentadas (ver Findings): `fromOnward` no GET e o componente `DatePicker.svelte`. O gap de inventário/teste do `DatePicker` foi **resolvido** pós-eval (registrado + 7/7 vitest); resta só a decisão sobre `fromOnward`. |
| E2E | ✅ | Smoke de submit real (preenche → submete → confirma persistência), idempotente (`clearAgendamentos` via Bearer owner), role `atendimento` semeado em `users.ts`. 6/6 verde. |

## Findings

### ⚠️ NO EXTRAS — `fromOnward` amplia o GET default de "hoje" para "hoje + futuros"
- **Arquivo:** `backend/internal/atendimento/service.go:283-316`, `handler.go:38-56`; consumido por `+page.svelte:57` (`api.listAgendamentos()` sem date).
- **O quê:** Analyst ("exibir os agendamentos da data de hoje") e Architect ("ausente ⇒ hoje … Retorna agendamentos da data") especificam a listagem default como **só a data de hoje**. A implementação, quando `date` é ausente, usa `Where("date", ">=", hoje)` (`fromOnward=true`) e retorna **hoje + todos os futuros**; com `date` explícito, mantém igualdade exata.
- **Avaliação:** Divergência da spec escrita, mas **deliberada, documentada** (comentários no service/handler) e **load-bearing**: um agendamento regular é criado para uma quarta futura — sem `fromOnward`, ele sumiria da tela logo após a criação (e o smoke e2e do agendamento regular falharia). É melhoria, não defeito. Anotada para o humano decidir se vira regra na spec/STATE.

### ⚠️ NO EXTRAS / primitiva órfã — `DatePicker.svelte` é primitiva nova não registrada e sem teste
- **Arquivo:** `frontend/src/lib/components/DatePicker.svelte` (novo, untracked).
- **O quê:** O Architect não lista um date picker entre os arquivos a criar. O Coder criou um próprio (calendário pt-BR, semana começando no domingo, fecha no clique do dia) e o colocou em `components/` **raiz** — a pasta das primitivas compartilhadas (`StatusBadge`, `EmptyState`, `NavBack`…), não em `components/atendimento/` como o `AgendamentoCard`. Pela localização, **é declarado primitiva reusável**.
- **Gaps concretos (não só "extra"):**
  1. **Não está no `docs/ux/component-inventory.md`**, cujo cabeçalho manda *"Atualizar ao adicionar ou remover usos"*. Toda primitiva da pasta raiz é rastreada lá; esta escapou.
  2. **Sem teste vitest** — as 10 primitivas do inventário têm `Vitest: Verde`; o DatePicker tem zero, e é o componente mais lógico do lote (42 células, offset de domingo via `getDay()`, navegação de mês, `pick()` fecha-no-clique). Lógica de calendário sem teste é exatamente o tipo de coisa que regride silenciosa.
- **Atenuantes:** documentado no cabeçalho (o `DatePickerDocked` do m3-svelte traz OK/Cancelar + início de semana fixo); seguro p/ `adapter-static` (sem `document` em top-level; `$effect` não roda em SSR); exercitado pelo e2e do agendamento regular. Mas e2e cobre o caminho feliz de seleção, não os ramos de borda de mês/ano (`prevMonth`/`nextMonth` cruzando dezembro→janeiro, offset de meses com 1º dia no sábado).
- **Decisão p/ o humano:** registrar no `component-inventory.md` + adicionar vitest (alinhar com os pares) **antes de arquivar**, ou aceitar a dívida explicitamente. Não é blocker funcional, mas é a convenção do repo sendo violada.
- **✅ Resolvido (2026-06-21, correção pós-eval via sdd-codificador):** (1) `DatePicker` registrado em `docs/ux/component-inventory.md` (`| DatePicker | ✅ Feito | Verde | atendimento |`); (2) criado `frontend/src/lib/components/DatePicker.test.ts` — 7/7 vitest verde, cobrindo offset de domingo na grade de 42 células, navegação de mês cruzando o ano (dez→jan e jan→dez), `pick()` (seta valor + fecha popup) e render do valor inicial via `formatDateBR`. `lint`/`check` limpos. Gap fechado.

### ⚠️ Sensor vitest — 8 falhas pré-existentes, fora da feature
- **Arquivos:** `src/lib/stores/theme.test.ts` (5), `src/lib/components/AuditFilter.test.ts` (2), `src/lib/components/UserRoleControl.test.ts` (1).
- **O quê:** Nenhum desses arquivos foi tocado por esta feature (`git status` limpo neles). `theme.test.ts` falha mesmo isolado com `TypeError: Cannot read properties of undefined (reading 'clear')` em `localStorage.clear()` — problema de ambiente/jsdom, não do produto. O único teste de frontend da AF (`phone.test.ts`) passa 18/18.
- **Avaliação:** Ruído de ambiente/pré-existente; **não** atribuível a af-recepcao-base. Vale registrar como dívida de infraestrutura de teste à parte.

## Veredito

- [ ] **PASS** — todos os critérios ✅, pronto para arquivar
- [x] **PARTIAL PASS** — apenas ⚠️, sem blockers; arquivar com gaps anotados
- [ ] **FAIL** — um ou mais ❌

**Racional:** Todo o escopo prometido está presente, testado e verde (backend sob emulador com integration `--- PASS` e 75.4% de cobertura; e2e de submit 6/6). Os ⚠️ originais eram (1) uma ampliação documentada e benéfica do GET default, (2) o `DatePicker` — primitiva nova não registrada e sem vitest, e (3) falhas de vitest pré-existentes fora da feature.

**Atualização (2026-06-21):** o item (2) foi **resolvido** numa correção pós-eval — `DatePicker` registrado no `component-inventory.md` + `DatePicker.test.ts` 7/7 verde (`lint`/`check` limpos). Restam apenas: (1) a decisão sobre `fromOnward` (opcionalmente promover a uma linha em `STATE.md`/spec) e (3) a dívida de infra de teste pré-existente, alheia à AF. Nenhum blocker. **Pronto para arquivar.**
