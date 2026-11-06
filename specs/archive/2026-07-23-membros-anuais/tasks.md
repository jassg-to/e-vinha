# Tasks: Membros Anuais

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico. Dependências e paralelização documentadas no Architect.md.

### Camada: Backend — pacote membros

- [x] Passo 1: Criar `backend/internal/membros/types.go` — `Collection`, `HTTPError` (cópia padrão), `Membro`, `Renovacao`, `MembroView` (`phone`/`endereco` como `*string` + `omitempty`), `CreateMembroPayload`, `RenovacaoPayload`, `UpdateMembroPayload` (`Endereco json.RawMessage`, `AutorizaImagem *bool`)
- [x] Passo 2: Criar `backend/internal/membros/service.go` — `Service` com `now func() time.Time` injetável + loc `America/Toronto` (`time/tzdata` embutido); gates `requireMembros`/`requireSecretario` antes de qualquer I/O; `CreateMembro` (tx: unicidade `pessoaId` 409 + `tx.Get(pessoas)` 400 + create + audit); `ListMembros`/`GetMembro` (join `GetAll`/`Get` de `Pessoa` + `toView` por papel); `RegistrarRenovacao` (tx: **leituras primeiro** — `tx.Get(membro)` + `tx.Get(pessoa)` p/ nome do audit — depois bounds `anoRegistro..anoCorrente+1`, duplicata 409 incl. ano de registro relendo do snapshot, append + `updatedAt` + audit); `UpdateMembro` (batch, `RawMessage` p/ endereco, `updatedAt`; `Get` prévio da Pessoa p/ audit e do membro p/ 404); `DeleteMembro` (batch + audit, mesmos `Get` prévios); comparações de data futura lexicais entre strings `YYYY-MM-DD` no mesmo "hoje" America/Toronto; `CallerRoles`; helpers `anoCorrente`/`parseDataISO`/`snapToMembro`/`membroData`/`toView`
- [x] Passo 3: Criar `backend/internal/membros/handler.go` — `Handler`, `Router`, `InjectCallerRoles` (cópia), rotas GET `/` e `/{id}`, POST `/` e `/{id}/renovacoes`, PATCH `/{id}`, DELETE `/{id}`
- [x] Passo 4: Modificar `backend/cmd/server/main.go` — service + handler + `r.Mount("/membros", ...)` no grupo autenticado
- [x] Passo 4b: Modificar `backend/internal/pessoas/service.go` + `backend/internal/pessoas/service_test.go` — gate `requireAtendimento` → `requireCatalogo` (`roles.atendimento` OU `roles.membros`, qualquer valor), comentário de escopo atualizado (próxima ampliação: P2/almoco), unit tests cobrindo acesso com cada papel e negação sem ambos; atualizar comentário stale em `pessoas/handler_test.go:50` que cita o nome antigo do gate (Architect decisão 12 — Round 1 B1, Round 2 N1)

### Camada: Backend Tests — pacote membros

- [x] Passo 5: Criar `backend/internal/membros/service_test.go` — unit sem emulator: gates 403 com `nil` client (todos os métodos); validações de payload (pessoaId vazio, datas malformadas/futuras); bounds de ano com `now` injetado (retroativa ok, antecipada corrente+1 ok, corrente+2 rejeitado, ano < registro rejeitado, virada de ano 31/12→01/01 em America/Toronto); `toView` omite `phone`/`endereco` para voluntario e inclui para secretario
- [x] Passo 6: Criar `backend/internal/membros/membros_integration_test.go` — emulator: create + audit na mesma tx; unicidade `pessoaId` (2ª criação → 409); pessoa inexistente → 400; renovação (append + audit, duplicata → 409, ano de registro conta como coberto, retroativa, antecipada); `emDia` derivado na listagem; PATCH (endereco null limpa; autorizaImagem) + audit; DELETE + audit + `Pessoa` intacta; join traz nome/apelidos do catálogo
- [x] Passo 7: Criar `backend/internal/membros/handler_test.go` — httptest: todas as rotas, códigos de status, PATCH/DELETE negados a voluntario (403)

### Camada: Backend — admin (roles.membros)

- [x] Passo 8: Modificar `backend/internal/admin/types.go` + `backend/internal/admin/service.go` — `Membros json.RawMessage` no `RolesPayload`; `validMembros = {"voluntario","secretario"}`; parse + validação de valor + checagem de delegador (precisa possuir `roles.membros`) + branch na tx do `PatchRoles` com audit `roles.membros: old → new`; **⚠️ incluir `!membrosPresent` no guard de early-return combinado** (`service.go:203` — sem isso, `PATCH {membros}` sozinho vira 200 no-op e a atribuição é descartada em silêncio; Round 2 B1)
- [x] Passo 9: Modificar testes do admin (`service_test.go`, `service_integration_test.go`, `handler_test.go`) — valor válido/inválido para `roles.membros`, delegador sem o módulo → 403, delegador com o módulo atribui, audit gravado

### Camada: Frontend — lib

- [x] Passo 10: Modificar `frontend/src/lib/types.ts` + `frontend/src/lib/api.ts` — interfaces `Membro`/`Renovacao` (campos restritos opcionais; `UserDoc.roles` já é `Record<string,string>` genérico — sem mudança de shape), payloads `CreateMembroPayload`/`RenovacaoPayload`/`UpdateMembroPayload`, helpers `listMembros`/`getMembro`/`createMembro`/`registrarRenovacao`/`updateMembro`/`deleteMembro`
- [x] Passo 11: Criar `frontend/src/lib/membros.ts` — helpers puros: fold client-side (NFD + drop `\p{Mn}`, casando o `foldName` Go), filtro de lista por nome, label + valor da prop `status` do `StatusBadge` (em dia / pendente — a prop chama-se `status`, não "severity")
- [x] Passo 12: Criar `frontend/src/lib/membros.test.ts` — Vitest dos helpers (diacríticos pt-BR: ç/ã/é/ü, filtro, labels)

### Camada: Frontend — rotas e componentes

- [x] Passo 13: Criar `frontend/src/routes/(app)/membros/+layout.svelte` — guard `roles.membros` com `if (browser)` (espelha `atendimento/+layout.svelte`)
- [x] Passo 14: Criar `frontend/src/routes/(app)/membros/+page.svelte` — listagem (cards com nome, StatusBadge, telefone/endereço quando presentes na resposta, filtro por nome, `EmptyState`/`LoadingFeedback`) + form "Novo membro" (`PessoaPicker` + endereço + data de registro default hoje + checkbox uso de imagem; form limpa os campos após sucesso — não re-exibir endereço digitado quando o criador é voluntario)
- [x] Passo 15: Criar `frontend/src/routes/(app)/membros/[id]/+page.svelte` — detalhe por papel, histórico de renovações (ordenado por ano), form registrar renovação (ano default corrente, data default hoje), editar endereço/preferência e excluir com confirmação (controles só renderizados quando a resposta contém os campos restritos — defesa em profundidade)
- [x] Passo 16: Modificar `frontend/src/lib/components/UserRoleControl.svelte` + `UserRoleControl.test.ts` — linha "Membros" (`MEMBROS_OPTS` voluntário/secretário), prop `onMembrosChange`, grid ajustado p/ 4 módulos no mobile (2×2)
- [x] Passo 17: Modificar `frontend/src/lib/components/AdminUserCard.svelte` + `AdminUserRow.svelte` + `frontend/src/routes/(app)/admin/+page.svelte` — passthrough `onMembrosChange` + handler PATCH `roles.membros` + **filtro por módulo do painel** (tipo `Filter`, array `FILTERS` de chips e `switch displayed` ganham o caso `membros` — Round 2 W1)
- [x] Passo 18: Modificar `frontend/src/routes/(app)/+page.svelte` + `frontend/src/app.html` — card "Membros" no hub (`u.roles?.membros`, ícone `card_membership`) + subset Material Symbols: **todas** as ligatures que os Passos 14–15 realmente usarem (`card_membership`, ícone de excluir, ícone do estado pendente etc.), adicionadas ao `text=` **e** ao comentário-inventário do `app.html` (o subset é allowlist — ícone fora dela renderiza como texto cru; Round 2 W2)

### Camada: Frontend Tests — e2e

- [x] Passo 19: Modificar `frontend/e2e/users.ts` — `Role` type + seeds `membros-voluntario@e2e.test` / `membros-secretario@e2e.test` + `membros:"secretario"` no `MANUAL_ADMIN`
- [x] Passo 20: Criar `frontend/e2e/membros.test.ts` — matriz de acesso (`sem-role` → `/espera`; `almoco` → `/`; papéis do módulo acessam); happy-path secretario (criar via picker com registro no ano passado → pendente → renovar ano corrente → em dia; duplicata de pessoa → erro pt-BR); visibilidade voluntario (sem telefone/endereço, sem editar/excluir, renovação funciona); cleanup idempotente via `Bearer owner`

### Camada: Docs

- [x] Passo 21: Criar `docs/business-rules/membros.md` (BR-MBR-001..010 do Analyst + índice no `README.md`) + modificar `docs/business-rules/controle-de-acesso.md` (BR-ACL-001 + seção Módulo Membros + nota de delegação) + `docs/user-personas.md` (personas do módulo) + `CLAUDE.md` (linha Papéis)
- [x] Passo 22: Modificar `specs/ROADMAP.md` (M1 sai) + `specs/STATE.md` (AD nova: array de renovações, join com pessoas, visibilidade por campo, timezone America/Toronto; mapa de mordidas) — no fechamento, antes do arquivamento
