# Tasks: Almoço Fraterno — Bebidas e Sobremesas (entidade Produto)

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Firestore (rules / indexes)
- [x] **Nenhuma mudança.** Subcoleção `eventos/{id}/produtos` é só-backend (Admin SDK); `firestore.rules` deny-all permanece; sem index secundário (List ordena em Go; cópia de bebidas usa filtro de igualdade em campo único). Registrar explicitamente — nada a fazer.

### Camada: Backend (types/service/handler)
- [x] **Passo 1:** Em `produto_types.go`, definir `Produto` (ID, Name, Category, Price, Remaining, CreatedAt, CreatedBy, UpdatedAt — camelCase no json), `CreateProdutoPayload` (Name string; Category string; Price *int; Remaining *int), `UpdateProdutoPayload` (Name *string; Price *int; Remaining *int) e `DeleteProdutoResult` (`ProdutoID string \`json:"produtoId"\``). Em `types.go`, acrescentar `ProdutosRemovidos int` em `DeleteEventoResult`.
- [x] **Passo 2:** Em `produto_service.go`, implementar no `*Service`: `ListProdutos`, `CreateProduto`, `UpdateProduto`, `DeleteProduto`. Helpers: `snapToProduto`, `produtoData`, `validateProduto*` (category ∈ {bebida,sobremesa}; name não-vazio após trim; price>0; remaining==-1 ou ≥0). Constante `produtosSub = "produtos"`. **Ordem de checagem (espelha `CreateEvento`):** (1) `requireAlmoco` → 403; (2) validação de payload → 400; **ambas antes de qualquer I/O Firestore** (pré-condição do unit test com client `nil`, Passo 6). Só então abre a transação: lê o evento na tx, checa `editWindowFloor` (409) / inexistente (404), e grava mutação + audit `entityType="produto"` na **mesma transação**. No update, validar apenas os campos presentes (ponteiros não-nil). Atualizar também o comentário de `entityType` em **três** lugares (a enumeração vive triplicada): `backend/internal/audit/audit.go` (linhas 2-3), `backend/internal/admin/types.go:31` (`AuditEntry.EntityType`) e — no Passo 9 — `frontend/src/lib/types.ts`. Sem o terceiro, o comentário `"user" | "evento"` em `admin/types.go` fica stale.
- [x] **Passo 3:** Em `service.go`, modificar `CreateEvento` para, dentro da transação (após `hasNearbyEvento`, antes das writes), se `latest != nil`, ler `eventos/{latest.ID}/produtos where category=="bebida"` e criar cada cópia sob o evento novo (`eventos/{novo.ID}/produtos`, auto-id) com `name`+`price` herdados, `remaining = -1` **sempre**, e metadados frescos: `createdBy = actorUID`, `createdAt = updatedAt = now` (o mesmo `now` da tx). Sem audit individual das cópias. (Edita `service.go`.)
- [x] **Passo 4:** Em `service.go`, modificar `DeleteEvento` para ler+deletar a subcoleção `produtos` na transação existente (espelha `reservas`, reads antes de deletes) e popular `DeleteEventoResult.ProdutosRemovidos`. (Edita `service.go` — **não paralelizar com Passo 3**.)
- [x] **Passo 5:** Em `produto_handler.go`, implementar os 4 handlers (parse → service → encode, `mw.UIDFromContext` para actorUID, `rolesFromCtx`, `writeServiceError`). Em `handler.go`, registrar no `Router()` (dentro do grupo `InjectCallerRoles`): `GET/POST /eventos/{id}/produtos`, `PATCH/DELETE /eventos/{id}/produtos/{produtoId}`. **Reusar `{id}`** (não `{eventoId}`) para evitar panic de wildcard Chi.

### Camada: Backend tests
- [x] **Passo 6:** `produto_service_test.go` — unit sem emulator: 403 sem `roles.almoco` (4 métodos); 400 de validação (category inválida, name vazio, price≤0, remaining<-1, campos ausentes no create). Client `nil`.
- [x] **Passo 7:** `produto_integration_test.go` — emulator (Skip via `newTestClient`): CRUD happy-path; cópia de bebidas no `CreateEvento` (evento com bebidas → novo evento herda bebidas `remaining=-1`, sem sobremesas); cascade no `DeleteEvento` (produtos removidos + contagem); mutação em evento fora da janela 90d → 409; produto/evento inexistente → 404.
- [x] **Passo 8:** `produto_handler_test.go` — httptest: 401 sem token; 403 sem role; 400 body malformado; lifecycle POST→GET→PATCH→DELETE (201/200). Espelha `handler_test.go` (stub/fail verifier, `ensureUser`).
- [x] **Passo 8b:** Rodar `just be` (vet+test) e ajustar `service_integration_test.go` se algum assert de evento existente quebrar com as modificações (esperado: não quebra; validar).

### Camada: Frontend (stores/rotas/componentes)
- [x] **Passo 9:** `types.ts` — adicionar interface `Produto` (espelha o struct Go; `price`/`remaining` number); atualizar comentário de `entityType` para incluir `"produto"`.
- [x] **Passo 10:** `api.ts` — `CreateProdutoPayload`/`UpdateProdutoPayload` (TS); métodos `listProdutos(eventoId)`, `createProduto(eventoId, payload)`, `updateProduto(eventoId, produtoId, payload)`, `deleteProduto(eventoId, produtoId)`; estender o return type de `deleteEvento` com `produtosRemovidos: number`.
- [x] **Passo 11:** `$lib/components/ProdutosManager.svelte` — props `{ eventoId: string; editable: boolean }`. `onMount` → `api.listProdutos`; lista agrupada por categoria; form de adicionar (select bebida/sobremesa, nome, preço `type="text" inputmode="decimal"`, toggle "Ilimitado" + quantidade `type="text" inputmode="numeric"` → `remaining` -1/N); editar inline (nome/preço/estoque); excluir. Refetch após cada mutação. Mutações desabilitadas quando `!editable` (defesa em profundidade). pt-BR. **Nunca** `type="number" bind:value` (L-001). **Envolver o componente num container com hook estável** (`data-testid="produtos-manager"` no elemento raiz) — o componente é embutido na página de edição do evento, que já tem 3 inputs `inputmode="decimal"` (preços do evento) que colidem com o input de preço do produto; sem o escopo, os seletores do smoke (Passo 14) casam com os inputs do evento. (Divergência consciente de testing.md §7 — ver Architect §Smoke.)
- [x] **Passo 12:** `[id]/+page.svelte` — importar e renderizar `<ProdutosManager eventoId={id} editable={isEventoEditavel(evento.date)} />` abaixo do form; (opcional) mencionar contagem de produtos na confirmação de exclusão.

### Camada: Frontend tests
- [x] **Passo 13:** `api.test.ts` — casos dos 4 métodos de produto (URL/método/body corretos; parse da resposta), no padrão dos testes de evento existentes.

### Camada: Smoke e2e (Playwright)
- [x] **Passo 14:** `frontend/e2e/almoco-produtos.test.ts` — role `gestao`. `beforeAll`/`afterAll`: limpar subcoleção `eventos/{id}/produtos` + doc do evento semeado (REST `Bearer owner`); semear um `eventos/{id}` futuro. Teste: abrir `/almoco/eventos/{id}` → adicionar bebida (nome/preço/ilimitado) → submeter → asserir que aparece na lista. **Escopar todos os seletores dentro do container `[data-testid="produtos-manager"]`** (`const mgr = page.getByTestId("produtos-manager")` e localizar inputs a partir dele) — a página de edição do evento tem 3 inputs `inputmode="decimal"` próprios (preços do evento); sem o escopo, `input[inputmode="decimal"]` casa com os inputs do evento. Rodar com `just e2e`.

### Camada: Config / deploy
- [x] **Nenhuma mudança.** Sem env var nova, sem secret novo, sem mudança de workflow/CORS.
