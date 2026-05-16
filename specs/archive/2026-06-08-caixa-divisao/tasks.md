# Tasks: caixa-divisao

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Firestore (rules / indexes)
- [ ] (nenhum) — sem mudança de schema, index ou rules (subcoleção `reservas` reusada; deny-all preservado). Registrado para explicitar a ausência.

### Camada: Backend (types/service/handler)
- [x] Passo 1: em `reserva_types.go`, adicionar `SplitSide` (Name, Contact, Items `[]ReservaItemPayload`, ProductItems `[]ProductItemPayload`, ExtraCharge, Payments `[]Payment`), `SplitReservaPayload` (Left, Right `SplitSide`) e `SplitReservaResult` (Original, Nova `*Reserva`), com tags JSON e comentários pt-BR
- [x] Passo 2: em `split_service.go`, helpers puros — `aggregatePaymentsByMethod([]Payment) map[string]int` + `validateSplitStructural(p SplitReservaPayload) error` (sem I/O). Por lado: nome após `TrimSpace` ≠ "" e `normalizeContact`; cada item `quantidade ≥ 0` (note: ≥ 0, **não** ≥ 1 como `validateReservaPayload` — um lado pode zerar um item); cada productItem `quantity ≥ 0`; `extraCharge ≥ 0`; **rejeitar `(type|categoria)` duplicado e `produtoId` duplicado dentro do mesmo lado** (R1-W2 — senão a indexação de conservação é ambígua); `type`/`categoria` em `validTypes`/`validCategorias`; cada payment com `method ∈ validPaymentMethods` e `amount ≥ 0` (R1-W2 — senão um método inválido escapa da agregação e é persistido)
- [x] Passo 3: em `split_service.go`, `SplitReserva(ctx, actorUID, callerRoles, eventoID, reservaID, p)` — `requireAlmoco` → validação estrutural → `RunTransaction`: lê evento (`getEventoInTx`+`checkEditWindow`) + reserva original; valida conservação (item/product/extraCharge/pagamento por método) + efetividade RSV-020 contra a original; monta cada lado como `*Reserva` (productItems com `name`/`price` copiados do snapshot da original por `produtoId`) **filtrando entradas com valor zero antes de persistir (R2-B-A): `Items` só com `quantidade > 0`, `ProductItems` só com `quantity > 0`, `Payments` só com `amount > 0`** — senão `snapToReserva`/a lista do caixa renderizam itens-fantasma "0×" e pagamentos-fantasma (a validação de conservação roda **antes** do filtro, sobre o conjunto completo indexado pelas chaves da original); `tx.Set` da original (preserva checkedInAt/createdAt/createdBy, updatedAt=now) + `tx.Create` da nova (checkedInAt=now) + 2 audits; recomputa `aPagar` de ambas na resposta
- [x] Passo 4: em `reserva_handler.go`, handler `splitReserva` (decode `SplitReservaPayload`; em erro de decode → `writeError` 400 "corpo inválido"; `actorUID := mw.UIDFromContext(r.Context())` + `rolesFromCtx(r.Context())` para os roles (R1-W1 — o service exige `callerRoles`; espelha `registerPayment`/`checkIn`); `chi.URLParam` para `id`/`reservaId` → `svc.SplitReserva` → em erro `writeServiceError` → sucesso `writeJSON` 200 `SplitReservaResult`)
- [x] Passo 5: em `handler.go`, registrar `r.Post("/eventos/{id}/reservas/{reservaId}/divisao", h.splitReserva)` no grupo autenticado

### Camada: Backend tests
- [x] Passo 6: `split_service_test.go` — unit sem emulator: `nil` client → 403 (sem almoco); nome vazio → 400; contato inválido → 400; `aggregatePaymentsByMethod` (tabela); `validateSplitStructural` casos de qty negativa
- [x] Passo 7: `split_integration_test.go` — emulator (`requireEmulator`): divisão feliz (conservação ok → original reduzida + nova criada); conservação quebrada por item/extraCharge/pagamento-por-método → 400; efetividade (lado vazio) → 400; `checkedInAt` nova=now / original intocada (null e não-null); evento `meatRemaining` e produto `remaining` intocados; produto deletado-depois não quebra; 2 audits criados

### Camada: Frontend (lib/rotas/componentes)
- [x] Passo 8: `src/lib/split.ts` — `computeAPagar(side, evento)`, `aggregatePaymentsByMethod(payments)`, `suggestPaymentSplit(payments, target)`, `isDivisible(reserva)` (regra units/extraCharge do Architect R4); comentário de topo apontando `aPagar()` do Go como fonte canônica. `computeAPagar` usa preço **independente** por categoria do evento (`adulto→precoAdulto`, `infantil→precoInfantil`, `pote→precoPote`, `takeout-completo→precoTakeoutCompleto`) — o peso 0.5 do infantil é só capacidade, **nunca** `adulto×0.5` no dinheiro (R1-N1). Centavos inteiros, sem float
- [x] Passo 9: `src/lib/types.ts` — `SplitReservaResult { original: Reserva; nova: Reserva }`
- [x] Passo 10: `src/lib/api.ts` — `SplitSidePayload`, `SplitReservaPayload` + método `splitReserva(eventoId, reservaId, payload): Promise<SplitReservaResult>`
- [x] Passo 11: `dividir/+page.svelte` — **carrega a reserva original via `api.listReservas(eventoId)` + `.find(r => r.id === reservaId)`** (padrão da detail page `[reservaId]/+page.svelte` — **não** existe `api.getReserva`; R2-W-A); duas colunas (esquerda=original, direita=nova começa zerada), alocação por quantidade de cada item/product + extraCharge, `computeAPagar` por lado em tempo real, sugestão de pagamentos editável (por método), nome/contato por lado pré-preenchidos; se `!isDivisible(reserva)` exibe estado **"Indivisível"** (banner/mensagem) e bloqueia a tela; "Confirmar divisão" desabilitado até ambos efetivos + durante submit; em sucesso navega para a lista. **Coerção numérica (R2-N-B / gotcha 2026-05-30):** os inputs de quantidade/extraCharge/pagamento são `<input type="number">` — usar `valueAsNumber`/`Number(...)` para alimentar os helpers de `split.ts` com `number`, nunca `string` (o `svelte-check` não pega a coerção e a conservação no frontend quebraria silenciosamente)
- [x] Passo 12: `reservas/+page.svelte` (lista) — botão "Dividir" na linha (irmão de check-in/pagamento) navegando para `…/reservas/{id}/dividir`. Botão simples, sempre habilitado — **sem** lógica de divisibilidade na lista (a tela de divisão trata o caso indivisível)

### Camada: Documentação
- [x] **Passo 12b — Fechar a premissa P03.** `docs/journeys-caixa-feijoada.yaml` §`premissas_assumidas` P03 (linha ~661) atualmente diz "A divisão de reserva é acessível a qualquer momento (não apenas no momento do check-in), desde que haja **ao menos dois itens** na reserva". Isso é mais estreito que a regra real `isDivisible` (R4): também divisível com `units==1 && extraCharge>0` ou `units==0 && extraCharge>=2`. Mudança: reescrever a descrição de P03 para refletir a regra `isDivisible` (substância suficiente para dois lados efetivos: `units≥2`, ou 1 item + `extraCharge>0`, ou só `extraCharge≥2`), e marcar a premissa como resolvida por esta feature (RSV-019/020). Validação: `grep -n "ao menos dois itens" docs/journeys-caixa-feijoada.yaml` não retorna mais nada.

### Camada: Frontend tests
- [x] Passo 13: `src/lib/split.test.ts` — Vitest: `computeAPagar` (adulto/infantil 0.5/product/extraCharge/payments), `aggregatePaymentsByMethod`, `suggestPaymentSplit` (target≤0; amount≤target; amount>target dividido; multi-método), `isDivisible` (units≥2 → true; 1 item qty=1 sem extra → false; 1 item + extra>0 → true; só extra≥2 → true; só extra=1 → false)

### Camada: Smoke e2e (Playwright)
- [x] Passo 14: `frontend/e2e/divisao.test.ts` — role `almoco`; isola coleção `eventos` (`clearAllEventos`, L-003); seed evento+reserva (2 itens + 1 pagamento) via REST `Bearer owner`; lista → "Dividir" → aloca 1 item à direita → aPagar atualiza → confirmar → **duas reservas na lista** (assert pós-mutação); cleanup idempotente. **O smoke aceita a sugestão de pagamento default sem editar (R2-W-C)** — o assert "Σ aPagar pós = aPagar original pré-divisão" só é estável se o caixa não mexer nos pagamentos; deixar isso explícito no teste

### Camada: Config / deploy
- [ ] (nenhum) — sem env var nova, sem secret, sem mudança de workflow

---

## Correção 2026-06-08 — split estrutural na tela de reserva

> Passos 1–14 acima estão completos (feature original). Esta seção é a **correção** pós-implementação
> aprovada: a divisão na tela de reserva é estrutural e **não gera check-in** — a nova reserva
> **herda o `checkedInAt` da original**. Ver `Architect.md` → *Correção 2026-06-08*.
> **Não tocar** BR-RSV-019..022 nem J14 (descrevem o fluxo do caixa, #5).

### Camada: Backend (service)
- [x] Passo C1: em `split_service.go`, na montagem do **lado direito (nova)**, trocar `CheckedInAt: &now` por `CheckedInAt: orig.CheckedInAt` (~linha 386) — a nova herda o check-in da original (inclusive `null`); atualizar o comentário "Lado direito (nova): checkedInAt = now" (~linha 341) para "herda checkedInAt da original". `now` permanece em uso para `CreatedAt`/`UpdatedAt` da nova. Done: `go vet ./...` ok.

### Camada: Backend tests
- [x] Passo C2: em `split_integration_test.go`, `TestIntegration_SplitReserva_CheckedInAtNullOriginalPreserved` — a nova deixa de receber `now`: trocar as asserções (~252-258) para `result.Nova.CheckedInAt == nil` (herda o `null` da original); remover a variável `before` / uso de `time` se ficar órfã. Renomear o teste para refletir "nova herda null" se ajudar a leitura.
- [x] Passo C3: em `split_integration_test.go`, `TestIntegration_SplitReserva_CheckedInAtOriginalPreserved` — original já com check-in: trocar a asserção da nova (~301-304) de "não-nil" para **mesmo valor da original** (`result.Nova.CheckedInAt.Truncate(µs).Equal(origCheckedInAt.Truncate(µs))`). Done: `just test` (com emulator) verde para os dois testes.

### Camada: Documentação
- [x] Passo C4: em `docs/business-rules/almoco-fraterno/reservas.md`, adicionar **BR-RSV-026** na seção *Divisão de Reserva* (após BR-RSV-022): a divisão acionada **fora do fluxo de caixa** (tela de reserva) é estrutural — a nova reserva **herda o `checked_in_at` da original** e a divisão **não gera nem altera check-in**. Referenciar que BR-RSV-022 permanece o fluxo do caixa (#5). **Não editar** BR-RSV-019..022. Done: `grep -n "BR-ALM-RSV-026" docs/business-rules/almoco-fraterno/reservas.md` retorna a regra.

### Verificação (sem mudança esperada)
- [x] Passo C5: confirmar que **não** há outras dependências do antigo "nova = now": `frontend/e2e/divisao.test.ts` (reserva semeada `checkedInAt: null`, sem assert de badge) e o frontend (`dividir/+page.svelte`, `split.ts`) não tocam `checkedInAt`. Rodar `just be` + `just web` (+ smoke se emulador). Se algum assert/badge depender de check-in, anotar e tratar — caso contrário, nenhum arquivo extra muda.
