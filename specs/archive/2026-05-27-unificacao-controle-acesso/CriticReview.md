# Critic Review: Unificação do Controle de Acesso

> Phase 3 — Plan stress-test. Approved before coding begins.

## Summary

O plano está sólido na sua arquitetura central: colapsar `role` em `roles.gestao`, sempre rodar `RunTransaction` em `PatchRoles`, e preservar a invariante "mutação + audit no mesmo átomo". Os arquivos certos foram identificados, a numeração BR-ACL faz sentido, e a decisão de não migrar dados está bem justificada por [project_no_real_users](C:/Users/Liz/.claude/projects/c--src-evinha/memory/project_no_real_users.md).

Não foram encontrados blockers de correção ou segurança. Há, porém, **seis warnings** (omissões pontuais no plano que o Coder pode interpretar mal sem direção explícita) e **algumas notas** sobre coerência de UI. O maior risco é que duas omissões estão no caminho do "último admin" — a mudança implícita da query Firestore e a falta de teste para o caso happy path do self-demote do delegador. Recomendo Architect.md fazer uma pequena passagem para tornar essas decisões explícitas antes do código.

## Findings

### Correctness

- 🟡 **Warning — mudança implícita do field path na query do "último admin".** A `PatchRole` atual usa `Where("role", "==", "admin")` em [service.go:269-271](../../backend/internal/admin/service.go#L269-L271). Após o refactor, a query deve passar para `Where("roles.gestao", "==", "admin")`. O Architect descreve "check do último admin sempre que `gestao` no payload" mas **não chama explicitamente a mudança do field path**. Um coder distraído pode manter `Where("role", "==", "admin")` — a query retornaria zero documentos sempre (campo não existe mais), e a proteção falharia de forma silenciosa (`otherAdmins == 0` sempre, então o último admin seria sempre rejeitado, mesmo havendo outros). Fix: tornar explícito em Architect.md ou em tasks.md Step 2.

- 🟡 **Warning — falta cobertura de teste para self-demote do delegador (caminho feliz).** A Architect §"Risks #4" e o Analyst documentam que delegador pode remover o próprio `roles.gestao` livremente (auto-demote). Tasks Step 4/5 cobrem o caso de ERRO (delegador tentando setar `gestao` em outro → 403) e os casos de ERRO do último admin (409), mas **não há teste para o caminho feliz "delegador remove próprio `gestao` → 200 + audit"**. Este é precisamente o caso onde a exceção `actorUID == targetUID && gestaoValue == nil` é exercitada — pular cobertura aqui significa que a exceção pode ser implementada errada e ninguém notar.

- 🟢 **Note — assert da ausência do campo `role` no doc Firestore.** Tasks Step 5 pede asserir "ausência de `role` no map data" para `TestSyncUser_FirstUserBecomesAdmin`. O caminho técnico não é óbvio (precisa ler `snap.Data()` cru e verificar `_, ok := data["role"]; !ok`). Vale uma linha extra em tasks ou na seção de "Risks" do Architect, sob risco de o coder pular essa assertion.

### Architecture Fit

- ✓ Approach respeita o pattern handler/service/types do [.claude/conventions/backend-go.md](../../.claude/conventions/backend-go.md) §3.
- ✓ Permissão antes de I/O Firestore preservada (BR §5).
- ✓ Mutação + audit no mesmo `RunTransaction` (AD-002).
- ✓ `RolesPayload` mantém `json.RawMessage` para distinguir absent/null/value (AD-003), padrão estendido para `Gestao`.
- ✓ Guards reativos `if (browser)` bidirecionais preservados (AD-006).
- ✓ Testes unit sem emulator + integration em arquivo separado (AD-008).

### Data Integrity

- 🟢 **Note — query `Where("roles.gestao", "==", "admin")` precisa de índice.** Firestore auto-cria single-field indexes para subfields de map (verificado em [firestore.indexes.json](../../firestore.indexes.json) — nenhum `fieldOverride` exclui `roles`). Ok no papel; vale validar no emulator antes do deploy. Se houver `fieldOverride` futuro que exclua `roles.*`, a query quebra silenciosamente.

- ✓ Coleção `users/` parte vazia em todos os ambientes — sem risco de doc órfão do modelo antigo.
- ✓ Atomicidade do bootstrap BR-AUTH-008 preservada (`RunTransaction` inalterado).
- ✓ Nenhuma janela onde write parcial deixa o doc inconsistente — sempre uma única `tx.Set`/`tx.Update`.

### Security

- ✓ `actorUID` sempre vem de `UIDFromContext` (handler), nunca do body — AD-001 preservado.
- ✓ JWT verificado via middleware `Authenticator` antes do `InjectCallerInfo` — fluxo de auth inalterado.
- ✓ Firestore rules continuam `allow write: if false` para `users/{uid}` — toda escrita passa pelo Admin SDK no backend.
- ✓ Defesa em profundidade no frontend: layout guard em `/admin/+layout.svelte` redireciona usuários sem `roles.gestao`. Service-side check (403) é a barreira real.
- ✓ Self-PATCH em `gestao` corretamente restringido a auto-demote (`gestaoValue == nil`); auto-promote de delegador→admin não é permitido (cai no 403 do bloco geral).

### Testing

- 🟡 **Warning — `TestSyncUser_ReturningUserUpdatesOnlyLastLoginAt` não está no plano de atualização.** Esse teste em [service_integration_test.go:93-118](../../backend/internal/admin/service_integration_test.go#L93-L118) compara `second.Role != first.Role`. Após remoção do campo `Role` do struct, ambos os lados viram string vazia — a assertion passa trivialmente e perde valor. O plano (Step 5) não menciona atualizar esse teste. Sugestão: substituir por assertion sobre `Roles` (ex: `len(second.Roles) != len(first.Roles)` ou `second.Roles["gestao"] != first.Roles["gestao"]`).

- 🟡 **Warning — sem teste de componente para AdminUserRow/AdminUserCard.** A mudança é não-trivial (remover coluna "Nível"/`<dd>`, substituir Select de "Permissão" por Select de "Gestão", lógica de `disabled` baseada em `viewerRoles.gestao`). Existem testes para `nav.ts` e `admin.ts`, mas componentes Svelte não têm cobertura. Não é um regression — é a situação atual — mas a oportunidade de adicionar é grande dado o escopo. Mínimo: validação manual no browser explícita em Step 22.

- 🟡 **Warning — Step 22 grep `\.role` tem falso-positivos.** A regex `\.role` casa com `.roles`, `.roleX`, `roles.gestao` etc. A nota "excluindo `roles`" é loose. Sugestão de comando preciso: `grep -rn "\.role\b" frontend/src --include="*.ts" --include="*.svelte" | grep -v "\.roles"` ou usar uma regex que exclua a forma plural (`\.role([^s]|$)`). Sem isso, o passo é difícil de "passar" mecanicamente.

- ✓ Coverage de service.go: testes unit (sem emulator) cobrem todas as permission/validation branches.
- ✓ Coverage de integration cobre transactional paths (último admin, sync, audit write).
- ✓ Coverage frontend planejada para `admin.ts`, `nav.ts`, `api.ts`, `userDoc.ts`.

### Parallelisation Safety

- ✓ File locks declarados (seção dedicada do Architect).
- ✓ Steps 1-3 sequencializados corretamente (mesmo pacote Go).
- ✓ Steps 4-6 em arquivos distintos do mesmo pacote — paralelo em escrita, mas `go test` exige o pacote inteiro compilando; o Architect já flagga isso.
- ✓ Steps 18-19 (Row/Card) → Step 20 (admin page) sequenciados via dependência declarada.
- ✓ Steps 23-24 (docs) paralelos a tudo.

### Completeness

- 🟡 **Warning — AdminUserCard.svelte: `<dt>Nível</dt>` orfão.** Architect linha 104 e tasks Step 19 pedem "drop `<dd>{user.role}</dd>`", mas não mencionam o `<dt>Nível</dt>` na linha imediatamente acima ([AdminUserCard.svelte:40](../../frontend/src/lib/components/AdminUserCard.svelte#L40)). Se o coder remove só o `<dd>`, fica um `<dt>` sem par — quebra a grid `auto 1fr` do `<dl>`. Fix: explicitar "remover o par `<dt>Nível</dt> + <dd>{user.role}</dd>`".

- 🟢 **Note — JSON tag de `Gestao` não está explícita.** Architect linha 81 fala "Adicionar `Gestao json.RawMessage` em `RolesPayload`". A tag `json:"gestao"` é implícita pela convenção pt-BR, mas vale tornar explícita — o frontend manda `{gestao: "admin"}` no body, então um typo na tag fica difícil de diagnosticar.

- 🟢 **Note — Step 20 wording ambíguo.** "`filterPending = Object.keys(u.roles).length === 0`" — `filterPending` é o `$state(false)` do checkbox (boolean). O texto conflaciona estado-do-checkbox com predicado-de-filtro. Intent claro: quando checkbox marcado, filtra por `Object.keys(u.roles).length === 0`. Clarificação no coder phase basta.

- 🟢 **Note — Step 21 confirmadamente no-op.** Grep em [espera/+page.svelte](../../frontend/src/routes/(app)/espera/+page.svelte) retorna zero matches de `role` ou `trabalhador`. Step pode ser fechado sem mudança.

- ✓ `status.json` total_steps = 25 confere com a lista em tasks.md.
- ✓ Delta.md está alinhada com Architect.md — todas as REMOVED/MODIFIED estão cobertas em tasks.

### Scope

- ✓ Plano implementa exatamente o que Analyst.md pede; nada além.
- ✓ Sem refactors "while we're here" — `WriteBatch` removido por motivo declarado (simplificação para single-path), não por estética.
- ✓ Numeração BR-ACL preservada — decisão consciente para evitar quebra de cross-refs (AD).

## Verdict

- [x] **Approved** — sem blockers, prosseguir para Phase 4 (Coder)
- [ ] **Needs revision** — blockers found, Architect.md deve ser atualizado antes do código

## Required changes (if revision needed)

Nenhum blocker → nenhuma mudança obrigatória. Os 6 warnings são recomendações fortes para o Coder/Architect endereçar (preferencialmente fazendo Architect.md um patch curto antes de mergulhar no código):

1. **(Backend)** Tornar explícita em tasks.md Step 2 a mudança da query do último admin: `Where("role", "==", "admin")` → `Where("roles.gestao", "==", "admin")`.
2. **(Backend tests)** Adicionar caso de teste para self-demote do delegador no caminho feliz em tasks.md Step 5 (integration) — `actorUID == targetUID`, `gestaoValue == nil`, delegador com `roles.gestao = "delegador"` → 200 + audit gerado.
3. **(Backend tests)** Adicionar `TestSyncUser_ReturningUserUpdatesOnlyLastLoginAt` à lista de testes a atualizar em tasks.md Step 5 (assertion antiga `second.Role != first.Role` perde semântica após remoção do campo).
4. **(Frontend)** Em tasks.md Step 19, especificar "remover o par `<dt>Nível</dt> + <dd>{user.role}</dd>`" — não apenas o `<dd>`.
5. **(Frontend)** Em tasks.md Step 22, substituir o grep `\.role` por uma forma precisa que exclua `\.roles` mecanicamente (ex.: `grep -rn "\.role\b" frontend/src --include="*.ts" --include="*.svelte" | grep -v "\.roles"`).
6. **(Frontend)** Adicionar a Step 22 (ou novo step 22b) validação manual da UI do painel admin no browser — drop-down de Gestão funcional, coluna corretamente disabled para delegador, card mobile sem dt órfão.

Esses itens não bloqueiam o início do código, mas reduzem materialmente o risco de retrabalho na Phase 4.
