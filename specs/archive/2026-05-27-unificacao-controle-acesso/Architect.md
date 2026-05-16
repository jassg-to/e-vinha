# Architect: Unificação do Controle de Acesso

> Phase 2 — Design decisions. Approved before coding begins.
> Implementation checklist is in [tasks.md](tasks.md).

## Approach

A unificação remove o campo `role` e absorve-o como mais um módulo dentro do mapa `roles`, batizado de `roles.gestao` com os valores `"delegador"` e `"admin"`. Tudo passa a ser uma única fonte de verdade.

**Stack:** Go + Chi + Firestore (backend), SvelteKit SPA + Firebase JS SDK (frontend) — sem mudanças de stack ou dependência. A feature reaproveita inteiramente os patterns existentes:

- `handler.go` thin + `service.go` com toda lógica + `types.go` só com structs ([.claude/conventions/backend-go.md](.claude/conventions/backend-go.md) §3)
- Permissão antes de qualquer I/O Firestore ([.claude/conventions/backend-go.md](.claude/conventions/backend-go.md) §5)
- Mutação + audit no mesmo batch/transaction ([.claude/conventions/backend-go.md](.claude/conventions/backend-go.md) §6, AD-002)
- `RolesPayload` continua usando `json.RawMessage` para distinguir absent / null / set ([.claude/conventions/backend-go.md](.claude/conventions/backend-go.md) §7, AD-003)
- `RunTransaction` quando há leitura-decisão-escrita (proteção do último admin) — agora dentro do mesmo handler unificado ([.claude/conventions/firebase.md](.claude/conventions/firebase.md) §1)
- Frontend: guards reativos com `if (browser)` bidirecionais ([.claude/conventions/frontend-svelte.md](.claude/conventions/frontend-svelte.md) §3, AD-006)
- Tests: unit sem emulator + integration em arquivo separado ([.claude/conventions/testing.md](.claude/conventions/testing.md) §1, AD-008)

**Decisão central:** colapsar `PATCH /users/{uid}/role` em `PATCH /users/{uid}/roles`. Ambas as operações passam a viver no mesmo endpoint. O service **sempre usa `RunTransaction`**, independente de quais chaves vêm no payload — `PatchRoles` é raro (uso administrativo, baixa frequência) e o custo extra da transaction é irrisório frente ao ganho de simplicidade: um único caminho de escrita, um único bloco de leitura-decisão-escrita, lógica do último admin direta. Sem branching `batch vs transaction`.

**Bootstrap (BR-AUTH-008 reescrita):** A transação Firestore continua a mesma — o que muda é o documento inicial: `roles = { gestao: "admin" }` sem campo `role`; demais usuários `roles = {}` sem campo `role`.

**Sem migração de dados:** o projeto não tem usuários reais (2026-05-27, ver [project_no_real_users](C:/Users/Liz/.claude/projects/c--src-evinha/memory/project_no_real_users.md)). A coleção `users/` parte vazia em dev/emulator e em qualquer ambiente cloud onde já existam documentos do modelo antigo, é apagada manualmente (passo operacional no fim).

## API Contract

| Method | Route | Request body | Response | Auth required |
|--------|-------|-------------|----------|---------------|
| POST | `/api/v1/auth/sync` | `{displayName, email, photoURL}` | `UserDoc` (sem `role`; com `roles`) | Token Firebase válido |
| GET | `/api/v1/users` | — | `UserDoc[]` (sem `role`) | Token + `roles.gestao` ∈ {"delegador", "admin"} |
| PATCH | `/api/v1/users/{uid}/roles` | `RolesPayload {almoco?, atendimento?, gestao?}` (json.RawMessage: absent/null/value) | `UserDoc` | Token + `roles.gestao` ∈ {"delegador", "admin"}; chave `gestao` requer `roles.gestao == "admin"` |
| GET | `/api/v1/audit` | — (query `actorUid`, `targetUid`) | `AuditEntry[]` | Token + `roles.gestao == "admin"` |

**Removida:** `PATCH /api/v1/users/{uid}/role`. Quaisquer chamadas após o deploy retornam 404 do roteador Chi. Aceitável porque não há clientes em produção.

**Action strings em audit:** unificadas no formato `roles.<chave>: <antigo> → <novo>` (mesma forma já usada para almoco/atendimento). O antigo log `role: ...` deixa de ser gerado.

## Data Model Changes

Modelo Firestore (`users/{uid}`):

**Antes:**
```
{
  uid, displayName, email, photoURL,
  role: "trabalhador" | "delegador" | "admin",
  roles: { almoco?, atendimento? },
  createdAt, lastLoginAt
}
```

**Depois:**
```
{
  uid, displayName, email, photoURL,
  roles: {
    gestao?: "delegador" | "admin",
    almoco?: "membro",
    atendimento?: "membro" | "atendente"
  },
  createdAt, lastLoginAt
}
```

**Sem migração:** coleção parte vazia em todos os ambientes. Bootstrap BR-AUTH-008 cria o primeiro doc no formato novo. Não é necessário backfill nem tolerância a documentos do modelo antigo no código.

**Firestore security rules** não mudam — continuam permitindo apenas leitura do próprio doc; toda escrita passa pelo backend Admin SDK ([firestore.rules](firestore.rules)).

## Files to Create

| File | Purpose |
|------|---------|
| (nenhum) | A feature é uma reescrita; toda a área já existe. Não há arquivos novos. |

## Files to Modify

### Backend (Go)
| File | Change |
|------|--------|
| [backend/internal/admin/types.go](backend/internal/admin/types.go) | Remover `Role` de `UserDoc`. Remover `RolePayload`. Adicionar `Gestao json.RawMessage \`json:"gestao"\`` em `RolesPayload` (tag JSON explícita — o frontend envia `{gestao: ...}` no body, typo na tag causaria silently-ignored field). |
| [backend/internal/admin/service.go](backend/internal/admin/service.go) | Remover `PatchRole` e `validRoles`. Reescrever `SyncUser` para criar com `roles.gestao` ou `roles = {}`. Reescrever `ListUsers` e `GetAudit` para checar via `callerRoles["gestao"]`. Reescrever `PatchRoles` para aceitar `gestao`, validar valor, exigir `roles.gestao == "admin"` para mutar `gestao` (com exceção self-demote: `actorUID == targetUID && gestaoValue == nil`), e rodar **sempre** em `RunTransaction` (inclui check do último admin quando `gestao` está no payload). Sem `WriteBatch`. Atualizar `snapToUserDoc` para não ler mais `role`. |
| [backend/internal/admin/handler.go](backend/internal/admin/handler.go) | Remover handler `patchRole` e rota `PATCH /users/{uid}/role`. Simplificar `InjectCallerInfo` para injetar apenas `callerRoles` (drop `callerRoleKey`). Atualizar `patchRoles` e `listUsers`/`getAudit` para usar `callerRoles`. |
| [backend/internal/admin/service_test.go](backend/internal/admin/service_test.go) | Reescrever todos os tests para o novo contrato. Remover tests de `PatchRole`. Adicionar tests de `PatchRoles` com `gestao` (delegador 403, admin OK, validação de valor). |
| [backend/internal/admin/service_integration_test.go](backend/internal/admin/service_integration_test.go) | Atualizar `TestSyncUser_FirstUserBecomesAdmin` para asserir `roles["gestao"] == "admin"` e ausência de `role`. Renomear `TestSyncUser_SubsequentUserIsTrabalhador` → `..._HasEmptyRoles`. Renomear `TestPatchRole_LastAdminConflict` → `TestPatchRoles_LastAdminConflict_OnGestaoDemote` cobrindo os três triggers (rebaixar para delegador, remover gestao, remover-se inteiro — este último fora se não houver delete). Reescrever `TestWriteAudit_PersistsEntry` usando `PatchRoles` com `gestao`. |
| [backend/internal/admin/handler_test.go](backend/internal/admin/handler_test.go) | Atualizar tests para o novo contrato. Remover testes da rota antiga `/role`. Substituir promoção via `PatchRole` por `PatchRoles{Gestao: "delegador"}` no setup de `TestHandler_GetAudit_DelegadorRole_Returns403`. |

### Frontend (SvelteKit)
| File | Change |
|------|--------|
| [frontend/src/lib/types.ts](frontend/src/lib/types.ts) | Remover campo `role` de `UserDoc`. Remover `RolePayload`. Adicionar `gestao?: string \| null` em `RolesPayload`. |
| [frontend/src/lib/api.ts](frontend/src/lib/api.ts) | Remover `api.patchRole` e o type re-export `RolePayload`. |
| [frontend/src/lib/admin.ts](frontend/src/lib/admin.ts) | Reescrever `canEditModule` para aceitar apenas `(viewerRoles, module)`. Lógica: admin (`viewerRoles.gestao === "admin"`) → true para qualquer módulo; delegador (`viewerRoles.gestao === "delegador"`) → true se `module in viewerRoles` e `module !== "gestao"` (delegador não propaga gestao); senão false. Remover type `ViewerRole`. |
| [frontend/src/lib/nav.ts](frontend/src/lib/nav.ts) | Reescrever `buildNavSections`: nav é dirigida pelas chaves de `roles`. Hub sempre; ALMOCO se `roles.almoco`; ATENDIMENTO se `roles.atendimento`; ADMIN se `roles.gestao`. Se `roles = {}`, retorna `[]` (tela de espera cobre). |
| [frontend/src/lib/admin.test.ts](frontend/src/lib/admin.test.ts) | Reescrever para o novo signature: tests para admin em qualquer módulo (incluindo gestao=false, ou seja, delegador não promove gestao), delegador em módulo possuído (≠ gestao), delegador tentando gestao (false), sem gestao = false. |
| [frontend/src/lib/nav.test.ts](frontend/src/lib/nav.test.ts) | Reescrever para o novo modelo: admin com `roles = {gestao:"admin"}` vê apenas Hub + Admin; delegador com `roles = {gestao:"delegador", almoco:"membro"}` vê Hub + Almoço + Admin; usuário com só `roles.almoco` vê Hub + Almoço; usuário com `roles = {}` retorna `[]`. |
| [frontend/src/lib/api.test.ts](frontend/src/lib/api.test.ts) | Remover teste de `api.patchRole`. Remover `role` dos fixtures de `UserDoc`. Adicionar teste de `patchRoles` com `gestao`. |
| [frontend/src/lib/stores/userDoc.test.ts](frontend/src/lib/stores/userDoc.test.ts) | Remover `role` dos fixtures. Trocar `role:"admin"` → `roles:{gestao:"admin"}`. |
| [frontend/src/routes/(app)/+layout.svelte](frontend/src/routes/(app)/+layout.svelte) | Guard de tela de espera: `waiting = Object.keys(userDoc.roles).length === 0`. Sem leitura de `role`. Cobertura bidirecional preservada. |
| [frontend/src/routes/(app)/admin/+layout.svelte](frontend/src/routes/(app)/admin/+layout.svelte) | Guard: se `!userDoc.roles?.gestao`, redirect para `/`. |
| [frontend/src/routes/(app)/admin/+page.svelte](frontend/src/routes/(app)/admin/+page.svelte) | Substituir `viewerRole` por derivado de `viewerRoles.gestao`. `filterPending` = `Object.keys(u.roles).length === 0`. Botão de auditoria visível se `viewerRoles.gestao === "admin"`. Substituir handler `onRoleChange` por `onGestaoChange` (PATCH `/users/{uid}/roles` com `{gestao}`). Renomear coluna "Nível" para "Gestão" / remover a coluna duplicada. |
| [frontend/src/routes/(app)/+page.svelte](frontend/src/routes/(app)/+page.svelte) | Hub: card Admin visível se `u.roles?.gestao`. |
| [frontend/src/lib/components/AdminUserRow.svelte](frontend/src/lib/components/AdminUserRow.svelte) | Trocar prop `viewerRole`+`viewerRoles` por só `viewerRoles`. Remover `<td>{user.role}</td>`. Substituir coluna "Permissão" por Select para `gestao` (opções: —, delegador, admin), disabled se viewer não é admin (`viewerRoles.gestao !== "admin"`). Handler `onGestaoChange(uid, value)`. |
| [frontend/src/lib/components/AdminUserCard.svelte](frontend/src/lib/components/AdminUserCard.svelte) | Mesma mudança da row: drop `viewerRole`, drop `<dd>{user.role}</dd>`, adicionar field Select de gestão. |
| [frontend/src/routes/(app)/espera/+page.svelte](frontend/src/routes/(app)/espera/+page.svelte) | Sem mudanças funcionais — a página continua exibindo nome + tempo + mensagem. Apenas remover referências a `role` se houver (não há atualmente). |

### Documentação
| File | Change |
|------|--------|
| [docs/business-rules/controle-de-acesso.md](docs/business-rules/controle-de-acesso.md) | Reescrita completa. Sem `role`. Estrutura nova: BR-ACL-001 a 014 reformuladas em torno de `roles` exclusivamente; BR-ACL-002 (ortogonalidade) deletada e numeração compactada. Janela de edição BR-ACL-014 preservada. |
| [docs/business-rules/auth.md](docs/business-rules/auth.md) | Atualizar BR-AUTH-008 (primeiro doc com `roles.gestao = "admin"`), BR-AUTH-009 (demais com `roles = {}`), BR-AUTH-010 (tela de espera = `roles = {}`), BR-AUTH-015 (rotas `/admin/*` exigem `roles.gestao` presente). |

### Operacional
| File | Change |
|------|--------|
| Coleção `users/` em ambientes cloud (`evinha-dev`, futuros) | Apagada manualmente via console Firebase antes do deploy. Não há automação. |

## Dependencies Between Steps

- Step 2 (`service.go`) depende de Step 1 (`types.go`) — assinaturas mudam.
- Step 3 (`handler.go`) depende de Step 2.
- Step 4 (backend unit tests) depende de Step 2.
- Step 5 (backend integration tests) depende de Step 2.
- Step 6 (handler tests) depende de Step 3.
- Step 7 (`types.ts`) e Step 8 (`api.ts`) são paralelos entre si, mas Step 8 depende de Step 7.
- Step 9 (`admin.ts`) depende de Step 7.
- Step 10 (`nav.ts`) depende de Step 7.
- Steps 11-13 (tests de admin/nav/api) dependem dos respectivos módulos.
- Step 14 (`userDoc.test.ts`) depende de Step 7.
- Steps 15-17 (route guards + hub) dependem de Step 7 e Step 10.
- Steps 18-19 (componentes Row/Card) dependem de Step 7 e Step 9.
- Step 20 (admin page) depende de Steps 7, 9, 18, 19.
- Step 21 (espera) — opcional, depende de Step 7.
- Step 22 (validação `npm run check/lint/test`) depende de tudo do frontend (Steps 7-21).
- Steps 23 (controle-de-acesso.md) e 24 (auth.md) são paralelos a tudo (docs).
- Step 25 (reset operacional `users/` em cloud) deve rodar **antes** do primeiro deploy do novo modelo; em dev/emulator não é necessário (coleção é volátil).

## Parallelisation Opportunities

- **Backend e frontend podem rodar em paralelo até o final.** O contrato é estável a partir de Step 3 (handler) — frontend pode codar contra o contrato documentado neste arquivo sem esperar o backend rodar.
- **Steps 4, 5, 6 (backend tests) são paralelos entre si** após Step 3 — arquivos diferentes.
- **Steps 11, 12, 13, 14 (frontend tests) são paralelos entre si** — arquivos diferentes.
- **Steps 15, 16, 17 (route guards) são paralelos** — arquivos diferentes; nenhum compartilha lock.
- **Steps 18 e 19 (Row e Card)** são paralelos — arquivos diferentes.
- **Steps 23 e 24 (docs)** são paralelos a todo o resto.

**File locks declarados:**
- Steps 1, 2, 3 escrevem em `backend/internal/admin/*.go` — devem ser sequenciais (pacote único).
- Steps 4 e 6 escrevem em arquivos `_test.go` distintos no mesmo pacote — em tese paralelos, mas execução de `go test` exige o pacote inteiro compilando, então ambos terminados antes do `just check`.
- Step 20 (`(app)/admin/+page.svelte`) consome o componente Row/Card — deve vir após 18 e 19.

## Risks & Open Questions

Pontos que Phase 3 (Critic) deve atacar:

1. **`SyncUser` returning user path:** o código atual preserva `role` e `roles` do doc existente. No novo modelo, `role` deixa de existir — `snapToUserDoc` precisa ignorar `role` se aparecer em docs antigos (defensivo). **Decisão pendente:** ignorar silenciosamente ou apagar via `firestore.Delete`? Recomendação: ignorar silenciosamente (não há docs antigos esperados — coleção é apagada antes do deploy).

   **Query do último admin (CRÍTICO):** a `RunTransaction` antiga usa `Where("role", "==", "admin")`. No novo modelo, **obrigatório migrar para `Where("roles.gestao", "==", "admin")`**. Esquecer essa troca faz o filtro retornar zero documentos sempre (campo `role` não existe mais), `otherAdmins` fica sempre 0, e a proteção do último admin rejeita todas as tentativas de demote silenciosamente. Já está explicitado em tasks.md Step 2.

2. **Sempre transaction em `PatchRoles`:** decisão final é usar `RunTransaction` em 100% dos casos, mesmo quando o payload só toca módulos operacionais. Operação é rara (uso administrativo) — custo extra de latência é irrisório vs. o ganho de ter um único caminho de escrita. Critic deve confirmar que isso não introduz contention sob carga concorrente (provavelmente irrelevante na escala JASSG: ~5-50 usuários totais).

3. **`InjectCallerInfo` simplificação:** colapsar `callerRoleKey` em `callerRolesKey` muda a assinatura de várias funções. Risco baixo (pacote `admin` apenas).

4. **Self-PATCH em `gestao`:** Analyst diz que delegador pode remover o próprio `roles.gestao` livremente, mas o check "só admin altera gestao de outros" usa actor != target como discriminante. **Decisão:** se `actorUID == targetUID && gestaoValue == nil`, permitir mesmo para delegador. Codar isso explicitamente no `service.go` antes do check de admin.

5. **Auto-demote do único admin:** rebaixar de `admin` para `delegador` ou remover o próprio `gestao` quando único admin → HTTP 409. O check no `RunTransaction` precisa contar admins **e** considerar a tentativa de demote como caindo abaixo de 1. Já é o que o `PatchRole` atual faz; só replicar a lógica.

6. **Frontend: ainda há referência a `viewerRole === "admin"` em algum lugar não-óbvio?** Os greps no Step 1 listaram tudo. Após o refactor, rodar `grep -r "\.role" frontend/src` (excluindo `roles`) deve retornar zero matches. **Cobertura final do Critic.**

7. **Audit log antigos:** entries que mencionam `role: trabalhador → delegador` ficam órfãs (ainda lidas pelo `GET /audit`, mas não geradas mais). Como a coleção `audit/` também parte vazia (sem usuários reais), não há entries para listar — o problema não existe. **Skip.**

8. **Documentação:** rewrite vs patch. Decisão: rewrite com **numeração fixa preservada** — BR-ACL-001 a BR-ACL-014 mantêm seus números atuais. BR-ACL-002 (ortogonalidade) é marcada como **regra revogada** sem título nem descrição (apenas a linha `**BR-ACL-002** — _Regra revogada._`), para não confundir agentes/leitores que cheguem via referência cruzada. Mesma estratégia se outras regras precisarem ser revogadas no futuro.

## Architect Checklist

- [x] Approach fits the existing Go+Chi handler/service/types pattern ([.claude/conventions/backend-go.md](.claude/conventions/backend-go.md) §3)
- [x] API contract defined before any code (tabela acima)
- [x] Schema changes identified — campo `role` removido; chave `gestao` adicionada em `roles` (sem migração: coleção parte vazia)
- [x] Auth e checks de permissão incluídos no plano (`callerRoles["gestao"]` em todo endpoint; admin-only para mutar `gestao`)
- [x] Escritas atômicas com audit no mesmo batch/transaction ([.claude/conventions/backend-go.md](.claude/conventions/backend-go.md) §6, AD-002)
- [x] `actorUID` vem de `UIDFromContext` — nunca do body (AD-001)
- [x] Guards reativos com `if (browser)` bidirecionais preservados (AD-006)
- [x] Logout order preservada — feature não toca em logout
- [x] Parallelisation e file locks declarados (seção dedicada)
- [x] Test steps planejados para cada arquivo de lógica (service, handler, admin, nav, api, userDoc, components)
- [x] WebSocket NOTIFY — não aplicável (Firestore `onSnapshot` no `users/{uid}` já cobre live updates; nenhum push extra necessário)
