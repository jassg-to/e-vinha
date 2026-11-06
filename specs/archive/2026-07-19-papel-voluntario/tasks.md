# Tasks: papel-voluntario

> Phase 2 output — implementation checklist.
> Each step is atomic: one file created, one migration, one component.
> Dependencies and parallelisation opportunities are documented in Architect.md.

### Layer: Backend
- [x] Step 1: `backend/internal/admin/service.go` — `validAlmoco = {"voluntario": true}`, `validAtendimento = {"voluntario": true, "atendente": true}`; atualizar comentários (l.28-30, 125)
- [x] Step 2: `backend/internal/admin/types.go` — atualizar comentários de exemplo (l.14, 23, 24, 33)

### Layer: Backend Tests
- [x] Step 3: `backend/internal/admin/service_test.go` — substituir valor de papel `"membro"` → `"voluntario"` (5 ocorrências); rodar `go test ./internal/admin/`
- [x] Step 4: `backend/internal/almoco/*_test.go` (8 arquivos, 24 ocorrências) — substituição mecânica em fixtures de roles; rodar `go test ./internal/almoco/`
- [x] Step 5: `backend/internal/atendimento/service_test.go` + `backend/internal/pessoas/service_test.go` (1 ocorrência cada; na de pessoas, confirmar que é valor de papel) — rodar `go test ./internal/atendimento/ ./internal/pessoas/`

### Layer: Frontend
- [x] Step 6: `frontend/src/lib/components/UserRoleControl.svelte` — opções: `{ label: "voluntário", value: "voluntario" }` em ALMOCO_OPTS e ATENDIMENTO_OPTS (atendente inalterado)
- [x] Step 7: `frontend/src/lib/components/AdminUserRow.svelte` — idem Step 6

### Layer: Frontend Tests
- [x] Step 8: 5 arquivos `*.test.ts` (userDoc, nav, admin, api, UserRoleControl) — fixtures usam `"voluntario"`; asserts de texto exibido esperam `"voluntário"`; rodar `just test-web`

### Layer: Docs
- [x] Step 9: `docs/business-rules/controle-de-acesso.md` — BR-ACL-001, 005, 006, 007, 008: valor `"membro"` → `"voluntario"`; prosa ajustada
- [x] Step 10: `docs/user-personas.md` — papéis técnicos e prosa (l.11, 37, 69, 97, 124, 155, 200, 230-233)
- [x] Step 11: `docs/journeys-*.yaml` (7 arquivos) + `docs/business-rules/atendimento-fraterno/*.md` (2 arquivos) — menções ao papel; revisar cada match (nem todo "membro" é valor de papel)
- [x] Step 12: `CLAUDE.md` — bullet Papéis (l.140): valores novos + nota "membro = associado oficial (M1)"

### Layer: Verification
- [x] Step 13: Guard final — `grep -rn '"membro"' backend/internal frontend/src` deve retornar vazio; `just be` e `just web` limpos; leitura diagonal dos docs alterados. Achado extra fora da lista do Architect: `frontend/e2e/users.ts:45` (`atendimento: "membro"`) — corrigido para `"voluntario"`.

### Layer: Ops (deploy-time, manual)
- [x] Step 14: **[GATE LIZ — destrutivo]** Zerar Firestore do projeto real após deploy (contas de teste descartadas); reatribuir papéis via painel de gestão no primeiro login. Nunca executar sem confirmação explícita no momento. Executado 2026-07-19 com `firebase firestore:delete users --recursive --project evinha-6fc89 -f` sob a conta `gestao@example.com` (autorizada pela Liz); confirmado vazio via runQuery de verificação. `audit` não foi tocado.
