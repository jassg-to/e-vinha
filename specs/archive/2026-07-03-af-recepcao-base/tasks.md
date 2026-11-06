# Tasks: Atendimento Fraterno — Recepção base (agendamentos)

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Backend (types/service/handler)
- [x] Passo 1: `backend/internal/atendimento/types.go` — `Agendamento`, `CreateAgendamentoPayload`, `UpdateAgendamentoPayload`, `HTTPError`, constantes `slots = {18:10,18:35,19:00,19:30}` e set de status válidos. **Tipos do PATCH (AD-003):** `phone`/`notes`/`slot` em `json.RawMessage` (únicos com semântica de `null` explícito — ausente=no-op, null=limpa, valor=seta); `name`/`date`/`status` em `*string` (ausente=no-op, sem caso de null). NÃO usar `*string` em phone/notes/slot. **Modelo do parse:** `admin/service.go:parseRoleValue` (NÃO `almoco` — `almoco` não usa RawMessage).
- [x] Passo 2: `backend/internal/atendimento/service.go` — `Service`/`NewService`/`CallerRoles`/`requireAtendimento`; helpers `todayToronto`, `isWednesday`, janela walk-in (15d), `snapToAgendamento`, `agendamentoData`, contagem de slot em memória; métodos `ListAgendamentos`, `CreateAgendamento`, `UpdateAgendamento` — permissão antes de I/O; create/update em `RunTransaction` com audit no mesmo tx. **Revalidação de capacidade (BR-AF-AGD-003/019) por estado-resultante:** revalida sempre que o registro resultante tem `slot != ""` **e** `status != cancelado`, recontando `(date,slot,status≠cancelado)` excluindo o próprio doc — cobre mudança de date, de slot **e** o caminho `status: cancelado→ativo` no mesmo slot cheio (não condicionar a "que campo mudou"). Comentário documentando que AGD-009 e trava 24h ficam fora (divergência ROADMAP #8).
- [x] Passo 3: `backend/internal/atendimento/handler.go` — substitui o stub: `Handler`/`NewHandler`/`Router()` (método), `InjectCallerRoles`+`rolesFromCtx`, `writeJSON/writeError/writeServiceError`, handlers GET/POST/PATCH (parse → service → encode, `actorUID` do middleware).
- [x] Passo 4: `backend/cmd/server/main.go` — instanciar `atendimento.NewService`/`NewHandler` e montar `r.Mount("/atendimento", atendimentoHandler.Router())` no lugar do stub.

### Camada: Backend tests
- [x] Passo 5: `backend/internal/atendimento/service_test.go` — sem emulator (`nil` client): 403 sem `roles.atendimento`; nome vazio; data não-quarta (regular); slot inválido; walk-in fora da janela de 15d; status fora do enum no PATCH.
- [x] Passo 6: `backend/internal/atendimento/handler_test.go` — `httptest`: corpo JSON inválido → 400; rota inexistente; `writeServiceError` mapeia `*HTTPError`.
- [x] Passo 7: `backend/internal/atendimento/agendamento_integration_test.go` — emulator (`t.Skip` se offline): 3º agendamento no mesmo `(date,slot)` → 409; cancelar libera vaga; create grava agendamento **e** audit no mesmo tx; PATCH movendo para slot cheio → 409; PATCH revalida `(date,slot)` excluindo o próprio doc.

### Camada: Frontend (types/api/utils/componentes/rota)
- [x] Passo 8: `frontend/src/lib/types.ts` — interface `Agendamento` espelhando `types.go`.
- [x] Passo 9: `frontend/src/lib/api.ts` — `CreateAgendamentoPayload`, `UpdateAgendamentoPayload`, `listAgendamentos(date?)`, `createAgendamento(payload)`, `updateAgendamento(id, payload)`.
- [x] Passo 10: **estender** `frontend/src/lib/phone.ts` (existente, compartilhado — NÃO criar `src/lib/utils/phone.ts`; `utils/` não existe). Acrescentar o caminho que falta de BR-AF-AGD-020: `@…` ⇒ link Instagram (`instagram.com/<handle>`), começa-com-letra ⇒ texto livre sem link. Preservar `guessE164`/`waMeUrl`/`CA_EXCEPTIONS` (5 telas do Almoço importam). Gera `href` (wa.me / instagram.com / texto) + label; **não** referencia ícones de marca (WhatsApp/Instagram não são glifos do Material Symbols — o ícone do link é genérico, `chat`/`forum`).
- [x] Passo 11: `frontend/src/lib/components/atendimento/AgendamentoCard.svelte` — card do item (nome clicável placeholder, slot, `StatusBadge`, link de contato via `phone.ts`, ações status/editar/cancelar/remarcar); Svelte 5 runes; defesa em profundidade na UI. **Mapeia os 7 status AF → variante+label+icon de `StatusBadge`** (tabela em Architect §UI — `StatusBadge` é genérico, não renderiza a string crua).
- [x] Passo 12: `frontend/src/routes/(app)/atendimento/+page.svelte` — lista do dia (default hoje) via `apiFetch`, refetch após mutação; botões "Walk-in AF" e "Novo agendamento" com mini-formulários; ação de status (confirmar/no-show/reverter) e editar; cancelar com confirmação; **atalho de remarcação (BR-AF-AGD-010): ao marcar `remarcado`, oferecer abrir novo agendamento pré-preenchido com nome+telefone** (`StatusBadge`/`EmptyState`/`LoadingFeedback` reusados).
- [x] Passo 12b: `frontend/src/app.html` — acrescentar ao `&text=` do Material Symbols os glifos novos usados na tela AF (`add`, `person_off`/`event_busy`, `undo` e os da tabela de status que ainda não estejam no subset). Validação: cada ligature usada em AgendamentoCard/+page consta no `&text=` de `app.html`.

### Camada: Frontend tests
- [x] Passo 13a: **estender** `frontend/src/lib/phone.test.ts` (existente) com os casos novos (`@handle`→instagram, letra→texto livre). NÃO reescrever os casos atuais de `guessE164` para a versão literal de BR-AF-AGD-020 — a heurística de prod (CA_EXCEPTIONS + 3º-dígito) é autoritativa; a tabela da BR é aproximada (W2).

### Camada: Smoke e2e (Playwright)
- [x] Passo 13b: `frontend/e2e/users.ts` — role `"atendimento"` no type `Role` + entrada em `USERS` (`firestoreRoles:{atendimento:"membro"}`).
- [x] Passo 14: `frontend/e2e/atendimento.test.ts` — matriz de acesso (`sem-role`→/espera, `almoco`/`gestao`→fora, `atendimento`→acessa) + happy-path: como `atendimento`, criar walk-in e ver a pessoa na lista.

### Camada: Docs / fechamento
- [x] Passo 15: atualizar `specs/ROADMAP.md` (carvar #8: recepção base feita; restante vira mordida seguinte) e registrar AD no `specs/STATE.md` (divergência de slice + decisão apiFetch-não-onSnapshot).
