# Tasks: reservas-base (Almoço Fraterno)

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.
> Camada Firestore (rules/indexes): **sem passo** — subcoleção `reservas` não exige
> mudança em `firestore.rules` (deny-all) nem `firestore.indexes.json` (GetAll + sort em Go).

### Camada: Backend (types)
- [x] **Passo 1:** `reserva_types.go` — structs `ReservaItem`, `ProductItem`, `Payment`, `Reserva` (com `APagar` derivado, `Payments`/`CheckedInAt` para forma do documento), e payloads `ReservaItemPayload`, `ProductItemPayload`, `ReservaPayload`, `DeleteReservaResult`. Comentários de divergência: enum ASCII de `mode` (`takeout-so-pote`), PATCH full-array sem ponteiro, snapshot `name`/`price` preenchido pelo servidor.

### Camada: Backend (service)
- [x] **Passo 2:** `reserva_service.go` — helpers puros primeiro: `capacityDelta(items)`, `aPagar(r, ev)` (EVT-021/022/023, criança floor), `normalizeIdentity(s)` (trim+lower+NFD strip via `golang.org/x/text`), `normalizeContact(s)` (E.164 canônico ou 400; vazio OK — decisão 11), `validateReservaPayload(p)` (inclui `produtoId` **único** em `productItems[]` → 400, R1-W1), `snapToReserva`, `reservaData`. Rodar `go mod tidy` para promover `x/text` a dependência direta.
- [x] **Passo 3:** `reserva_service.go` — `CreateReserva` (`RunTransaction`: leituras evento+reservas+produtos → gates dispensáveis por `force` → escreve reserva + ajusta evento + ajusta produtos + 1 audit). Validação estrutural pré-I/O; `reservationsOpen` gateia só aqui. Setar `createdAt = updatedAt = now` na criação (R2-W2); o `tx.Update` do evento toca só `meat/veganRemaining`, não bumpa `evento.updatedAt` (R2-N1, intencional). **Sob `force`: capacidade de prato vai negativa; `remaining` de produto fica com piso em 0 — `max(0, remaining - quantity)`, nunca negativo (Opção C, decisão do user 2026-06-05).**
- [x] **Passo 4:** `reserva_service.go` — `UpdateReserva` (PATCH full-array: delta de prato e produto; snapshot por `produtoId`; preserva `payments`/`checkedInAt`/`createdAt`/`createdBy`; `reservationsOpen` **não** gateia; `updatedAt = now`; 1 audit). Sob `force`: prato vai negativo, `remaining` de produto com piso em 0 (`max(0, remaining - Δ)`, Opção C); Δ<0 restaura aditivo. **Existência de produtoId (R3-W1, decisão do user 2026-06-05): produtoId no conjunto NOVO e inexistente → 404 (`"produto não está mais disponível"`, nunca dispensado por `force`); produtoId só-antigo sendo removido (Δ<0) e deletado-depois → pula restauração, edição prossegue (200, edge case Q4).**
- [x] **Passo 5:** `reserva_service.go` — `DeleteReserva` (hard delete + restaura capacidade do evento sempre e `remaining` de produto existente e **não-ilimitado** `!= -1` — aditivo; sob Opção C produto nunca é negativo, então `!= -1` ≡ `≥ 0`; devolução a produto em `remaining == 0` = reembolso de venda a descoberto; comentário de divergência temporária RSV-015) e `ListReservas` (GetAll + sort por `createdAt` + `aPagar` derivado do evento lido uma vez).

### Camada: Backend (handler + rotas)
- [x] **Passo 6:** `reserva_handler.go` — 4 handlers finos (`listReservas`, `createReserva`, `updateReserva`, `deleteReserva`): parse → service → encode; `actorUID` de `mw.UIDFromContext`, roles de `rolesFromCtx`, ids de `chi.URLParam`.
- [x] **Passo 7:** `handler.go` — registrar as 4 rotas no `Router()` dentro do grupo `InjectCallerRoles`: `GET`/`POST /eventos/{id}/reservas`, `PATCH`/`DELETE /eventos/{id}/reservas/{reservaId}`.

### Camada: Backend tests
- [x] **Passo 8:** `reserva_service_test.go` — unit sem emulator (`nil` client): 403 dos 4 métodos; 400 estrutural (vazia, `(type,mode)` dup, takeout+children, adults/children, extraCharge<0, quantity<1, `produtoId` duplicado em `productItems[]` R1-W1) em Create e Update; tabelas de `aPagar` (incl. 1501→750), `capacityDelta`, `normalizeIdentity`.
- [x] **Passo 9:** `reserva_handler_test.go` — httptest dos 4 handlers (rotas, body inválido → 400, status `201`/`200`, URLParams). Espelha `produto_handler_test.go`.
- [x] **Passo 10:** `reserva_integration_test.go` — gate `newTestClient`: happy-path criar (decremento + snapshot + audit + aPagar); editar full-array (delta ±, snapshot permanece/novo, preserva payments/checkedInAt); cancelar (restaura, hard delete, produto deletado-depois); **R3-W1: PATCH com produtoId NOVO inexistente → 404 (edição rejeitada inteira); PATCH que REMOVE um produtoId cujo produto foi deletado-depois → 200 (pula restauração, não quebra)**; gates 409 via normal-path; `force` → prato negativo + **produto com piso em 0** (Opção C: venda a descoberto de produto via `force` deixa `remaining=0`, nunca negativo) + duplicidade aceita; `remaining=-1` intocado; **cancelar uma venda a descoberto de produto restaura aditivo** (reembolso de venda a descoberto — produto em 0 sobe por +quantity no cancelamento; `!= -1`).

### Camada: Frontend (types + api)
- [x] **Passo 11:** `frontend/src/lib/types.ts` — interfaces `ReservaItem`, `ProductItem`, `Payment`, `Reserva` (espelham os structs Go; `aPagar`, `payments`, `checkedInAt`).
- [x] **Passo 12:** `frontend/src/lib/api.ts` — tipos `ReservaItemPayload`, `ProductItemPayload`, `ReservaPayload`; métodos `listReservas`/`createReserva`/`updateReserva`/`deleteReserva`; re-export dos tipos novos.

### Camada: Frontend (heurística de telefone)
- [x] **Passo 13:** `frontend/src/lib/phone.ts` — `guessE164(raw)` puro + constante `CA_EXCEPTIONS` (decisão 11: 11díg→+55; 10díg 3º=8/9→+55 exceto exceções CA→+1; 3º≠8/9→+1; já-com-`+`→respeita; vazio→""). `frontend/src/lib/phone.test.ts` — Vitest da tabela completa.

### Camada: Frontend (componente + rotas)
- [x] **Passo 14:** `frontend/src/lib/components/ReservaItemsEditor.svelte` — editor compartilhado de `items[]` (type/mode/adults/children/notes) + `productItems[]` (produto + quantity) + `extraCharge`; **inputs numéricos `type="text" inputmode="numeric"`** (L-001); props via `$props()`, valores via `$state`/`$derived`. **Impedir/consolidar `produtoId` repetido** em `productItems[]` (R1-W1 — desabilitar no seletor o produto já adicionado, ou somar quantidade) para evitar 400 opaco do backend.
- [x] **Passo 15:** `…/reservas/+page.svelte` — lista de reservas do evento (`onMount` → `listReservas`), botão "Nova reserva", linha → detalhe, mostra `aPagar` formatado (`formatCAD`); estado vazio "Nenhuma reserva ainda."
- [x] **Passo 16:** `…/reservas/novo/+page.svelte` — formulário mobile-first (Reservador): `name`, `contact` (ao sair do campo aplica `guessE164` e mostra o palpite editável), `ReservaItemsEditor`; submit → `createReserva` → redireciona à lista; **sem `force`**; trata 400/404/409 mostrando a mensagem pt-BR da API no snackbar (incl. 404 `"produto não está mais disponível"` — R3-W1).
- [x] **Passo 17:** `…/reservas/[reservaId]/+page.svelte` — visão de reserva: carrega via `listReservas().find`, edita com `ReservaItemsEditor` → `updateReserva` (**full-array: sempre reenviar o conjunto mutável completo** reconstruído da reserva carregada — campos não-ponteiro omitidos zeram no backend, R1-N2); `contact` reusa `guessE164`; cancelar com `Card` de confirmação → `deleteReserva`; expõe checkbox `force` com aviso explícito (nome/contato duplicado, esgotado) — defesa em profundidade do Caixa. **Trata 400/404/409 no snackbar; em 404 de produto (`"produto não está mais disponível"`, R3-W1) alerta que um item da reserva foi removido do evento e que a edição só prossegue após retirar esse item — consequência do full-array replace: enquanto o produto morto continuar no conjunto reenviado, todo PATCH será rejeitado (decisão do user 2026-06-05).**
- [x] **Passo 18:** `…/almoco/eventos/[id]/+page.svelte` — adicionar botão/link "Reservas" → `/almoco/eventos/{id}/reservas`.

### Camada: Frontend tests
- [x] **Passo 19:** Vitest — cobrir os métodos novos de `api.ts` (mock `apiFetch`) e qualquer helper de cálculo extraído para `$lib`; manter threshold 70% em `src/lib/**`. (`phone.test.ts` já no Passo 13.)

### Camada: Docs
- [x] **Passo 20:** Atualizar `docs/business-rules/almoco-fraterno/reservas.md` (R2-B2):
  - `BR-ALM-RSV-002`: contato opcional, mas se preenchido deve ser E.164 completo (decisão do user 2026-06-05); nota de que a heurística de país é UI-only.
  - `BR-ALM-RSV-008`: precisar que **só a capacidade de prato (`meat/vegan_remaining`) vai negativa** sob override; o `remaining` de **produto** fica com **piso em 0** (Opção C, decisão do user 2026-06-05 — `-1` reservado a ilimitado). Devolução a produto em `remaining == 0` = reembolso de venda a descoberto.
  - `BR-ALM-RSV-017` e `BR-ALM-RSV-026`: o gate `remaining ≥ 0` **permanece correto** (com piso em 0, produto nunca é negativo, então `≥ 0` ≡ `!= -1`); acrescentar nota de que a restauração é aditiva e a um produto em 0 é reembolso de venda a descoberto. **Não** mudar o gate para algo que toque `-1`.
  - As BRs `Delta.md`/`Analyst.md` já refletem a decisão (E.164 + Opção C) — sem ação extra.

### Camada: Smoke e2e (Playwright)
- [x] **Passo 21:** `frontend/e2e/reservas.test.ts` — smoke de submit: `beforeAll`/`afterAll` limpam `eventos` e semeiam um evento futuro (REST `Bearer owner`); logado como `almoco`, criar reserva `(tradicional, aqui, adults=2)` pelo form → assertar que aparece na lista. Cobre a matriz de acesso do Architect (happy-path do role `almoco`). **R2-B1:** após o clear, o evento semeado é o **primeiro** do sistema → `CreateEvento` exige **todos** os preços + capacidades (parcial → 400); semear com todos os campos explícitos (`precoPresencial`, `precoTakeoutCompleta`, `precoTakeoutSoPote`, `meatCapacity>0`, `veganCapacity>0`), reusando o helper de seed full-field de `almoco-eventos.test.ts`. O `clearEventos` raso (REST `DELETE` de doc) **não** apaga subcoleções — produtos/reservas órfãs acumulam no emulador (inócuo: id de evento fresco a cada run, Risco 7); se quiser higiene total, usar o reset do emulador `DELETE /emulator/v1/projects/{project}/databases/(default)/documents` em vez do clear raso.
