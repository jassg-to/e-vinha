# Tasks: Fundo de Caixa

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Firestore (rules / indexes)
- Sem passos — nenhuma coleção/index/rule nova (campos novos no doc `eventos/{id}` já legível, AD-030).

### Camada: Backend (types/service/handler)
- [x] Passo 1: Em `backend/internal/almoco/types.go`, criar o tipo `ContaDenominacoes` (10 campos int com tags JSON `c100`..`c005`) + método `Total() int` (centavos, tabela canônica W1, BR-CXA-014); adicionar `FundoCaixaInicial`/`FundoCaixaFinal *ContaDenominacoes` em `Evento`. **NÃO tocar `UpdateEventoPayload`** (contagem vai por endpoint dedicado — AD-031).
- [x] Passo 2: Em `backend/internal/almoco/service.go`, adicionar helpers `denomData(*ContaDenominacoes) interface{}` (nil→nil) e `toDenomPtr(any) *ContaDenominacoes` (usa `toInt` por chave; ausente/`null`→nil — R1); incluir os dois campos em `eventoData` e `snapToEvento`. `UpdateEvento` não muda (herda o round-trip dos helpers).
- [x] Passo 2b: Criar `backend/internal/almoco/fundo_caixa_service.go` espelhando `pools_service.go`: `FundoCaixaPayload` (2 `*ContaDenominacoes`) + `Service.UpdateFundoCaixa` (`requireAlmoco`; validação pré-I/O: ≥1 campo senão `HTTPError{400,"nenhuma contagem de fundo de caixa informada"}`, qualquer denominação < 0 → `HTTPError{400,"quantidade de denominação não pode ser negativa"}`; `RunTransaction`: `snapToEvento` → aplica ponteiros presentes → `tx.Set(ref, eventoData(ev))` → audit `"fundo de caixa contado"`). Em `backend/internal/almoco/handler.go`, registrar `r.Patch("/eventos/{id}/fundo-caixa", h.updateFundoCaixa)` (junto da rota de pools) + handler `updateFundoCaixa` espelhando `updatePools`.

### Camada: Backend tests
- [x] Passo 3: Criar `backend/internal/almoco/fundo_caixa_service_test.go` (sem emulator, cliente `nil`, espelha `pools_service_test.go`): sem `roles.almoco` → 403; nenhuma contagem informada → 400; denominação negativa → 400 (todas antes de I/O). **E** teste puro de `ContaDenominacoes.Total()` aferindo os 10 valores da tabela canônica (W1: c100=10000…c005=5 centavos) + todos-zero → 0.
- [x] Passo 3b: Criar `backend/internal/almoco/fundo_caixa_handler_test.go` (espelha `pools_handler_test.go`): sem token → 401; corpo malformado → 400; happy-path → 200.
- [x] Passo 4: Criar `backend/internal/almoco/fundo_caixa_integration_test.go` (sob emulador, espelha `pools_integration_test.go`): PATCH grava `fundoCaixaInicial` + `fundoCaixaFinal` → GET idênticos; campo não enviado permanece `nil` (R1); `UpdateEvento` só de preço **não apaga** contagem existente (R2, espelha `TestIntegration_UpdatePools_UpdateEventoPreservesPool`); evento inexistente → 404; doc de audit criado na mesma tx.

### Camada: Frontend (tipos/api/realtime/lógica)
- [x] Passo 5: Em `frontend/src/lib/types.ts`, interface `ContaDenominacoes` (10 `number`) + `fundoCaixaInicial`/`fundoCaixaFinal: ContaDenominacoes | null` em `Evento`.
- [x] Passo 6: Em `frontend/src/lib/api.ts`, adicionar interface `FundoCaixaPayload` (`fundoCaixaInicial?`/`fundoCaixaFinal?: ContaDenominacoes`) + método `updateFundoCaixa(eventoId, payload): Promise<Evento>` espelhando `updatePools` (PATCH `/almoco/eventos/{id}/fundo-caixa`). **NÃO tocar `UpdateEventoPayload`.** (paralelo ao 7)
- [x] Passo 7: Em `frontend/src/lib/realtime/evento.ts`, `normalizeEvento` parseia os dois mapas → `ContaDenominacoes` ou `null` (ausente nunca vira zeros — R1). (paralelo ao 6)
- [x] Passo 8: Criar `frontend/src/lib/fundoCaixa.ts`: `DENOMINACOES` (centavos por chave conforme tabela canônica do Architect, ordem desc), `totalConta(c)`, `somaDinheiro(reservas: Pick<Reserva, "payments">[])` (Σ `method==="dinheiro"` — tipar pelo formato de `RawReserva`, que é o estado da page, não exigir `aPagar`), `calcularDiferenca({inicial, final, somaDinheiroCents})` → `{ valor, esperado, somaDinheiroCents, completo, direcao: "sobra"|"falta"|"confere" }`.

### Camada: Frontend tests
- [x] Passo 9: Criar `frontend/src/lib/fundoCaixa.test.ts` (Vitest): `DENOMINACOES` tem os 10 valores da tabela canônica (W1, espelha o teste Go de `Total()`); total com todos-zero ≠ não-contado; `somaDinheiro` ignora square/etransfer; Diferença sobra/falta/confere; estado `completo=false` quando falta inicial e/ou final.

### Camada: Frontend (componente + integração)
- [x] Passo 10: Criar `frontend/src/lib/components/FundoCaixaPanel.svelte` (props `eventoId`, `evento`, `somaDinheiroCents`): editores de contagem inicial/final por denominação (`type="number"` tratado como número — R3/L-001), totais derivados, bloco Diferença (zero × não-zero + direção + componentes), salvar via `api.updateFundoCaixa` + snackbar pt-BR. **Draft vs snapshot (R5):** semear o rascunho de `evento` na montagem / quando não-sujo; um snapshot novo de `subscribeEvento` **não** sobrescreve campos em edição (nada de `$effect` copiando `evento → draft` incondicionalmente) — espelhar o dirty-guard `edSeed` da page. A Diferença e os totais persistidos exibidos continuam reativos.
- [x] Passo 11: Em `frontend/src/routes/(app)/almoco/caixa/+page.svelte`, derivar `somaDinheiroCents` (via `$derived` sobre `reservasRaw` — R4) e renderizar `<FundoCaixaPanel>` com `evento`/`eventoId`/`somaDinheiroCents`.

### Camada: Smoke e2e (Playwright)
- [x] Passo 12: Criar `frontend/e2e/fundo-caixa.test.ts` cobrindo o happy-path de mutação do Architect.md (login `roles.almoco` → contar inicial+final → salvar → reload assere persistência + Diferença bate com pagamento em dinheiro semeado), idempotente via `clearAllEventos` (L-003). Rodar `just e2e`.

### Camada: Config / deploy
- Sem passos — nenhuma env var ou secret novo.
