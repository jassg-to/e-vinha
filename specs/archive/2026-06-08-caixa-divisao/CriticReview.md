# Critic Review: caixa-divisao

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica.
> Round 2 = fresh-eyes adversarial por agente independente.

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial por agente independente (janela fresca, zero contexto
do autor). Verificou os símbolos contra o código real e achou **1 blocker + 3
warnings + 3 notes** que a Round 1 perdeu. Todas aplicadas. Nenhuma exige
redesenho — são verification errors / gaps de escopo. As alegações do Analyst de
que BR-RSV-019..022 e a jornada J14 já refletem o comportamento corrigido foram
**verificadas verdadeiras** (`docs/business-rules/reservas.md`,
`docs/journeys-caixa-feijoada.yaml`).

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| B-A | A divisão permite valor 0 num lado (item/produto/pagamento) por design, mas nenhum passo mandava **filtrar zeros antes de `reservaData`**. `snapToReserva`/a lista do caixa renderizam tudo → itens-fantasma "0×" e pagamentos-fantasma persistidos. Correção: validar conservação sobre o conjunto completo **primeiro**, depois descartar `quantidade==0`/`quantity==0`/`amount==0` ao montar cada `*Reserva`. | Architect.md §Operação atômica (novo parágrafo "Filtragem de zeros") + tasks.md Passo 3 |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W-A | A tela `dividir/+page.svelte` precisa carregar a reserva original mas não existe `api.getReserva`. O padrão é `api.listReservas(eventoId).find(...)` (detail page). O Passo 11 não dizia como carregar. | tasks.md Passo 11 |
| W-B | Mesmo problema de zeros estendido a product items e itens de prato (não só pagamentos); explicitar o filtro nos três níveis e que `name`/`price` do produto vêm do snapshot da original. | coberto junto com B-A (Architect §Filtragem + Passo 3) |
| W-C | O assert do smoke ("Σ aPagar pós = aPagar original pré") só é estável se o caixa não editar a sugestão de pagamento default. Deixar explícito no teste. | tasks.md Passo 14 |

### Round 2 Notes (aplicadas)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| N-B | Coerção `<input type="number" bind:value>` → `number` (gotcha 2026-05-30): a tela tem muitos inputs numéricos; sem `valueAsNumber`/`Number(...)` a conservação no frontend quebra silenciosamente (svelte-check não pega). | tasks.md Passo 11 |
| P03 | `docs/journeys-caixa-feijoada.yaml` premissa P03 (linha ~661) diz "ao menos dois itens", mais estreito que `isDivisible` (R4). Doc-update vira passo do Coder (não editado por harden). | tasks.md Passo 12b (novo) |
| N-A/N-C | Contagem de passos consistente; edge de `infantil` 0.5 não toca a divisão (capacidade não recomputada). Sem ação. | — |

### Round 2 Riscos residuais (não verificáveis offline)
- Layout guard `(app)/almoco` com `if(browser)` em `goto()` reativo — não lido diretamente; herança plausível (mesmo layout de `reservas/` e `[reservaId]/`). Confirmar no primeiro passo do Coder.
- `e2e/users.ts` role `almoco` — uso prévio em `caixa.test.ts` confirma existência; não aberto.

---

## Round 1 (autocrítica) — findings

Autocrítica ancorada no código real do pacote `backend/internal/almoco/`
(`reserva_service.go`, `reserva_types.go`, `handler.go`). Verificou que os
símbolos que o spec assume existem: `getEventoInTx`, `checkEditWindow`,
`reservaData`, `requireAlmoco`, `aPagar`, `snapToReserva`, `rolesFromCtx`,
`mw.UIDFromContext`, `validPaymentMethods`, `validTypes`, `validCategorias`.

**Veredito: Precisa revisão (3 warnings + 1 note aplicadas).**

### Round 1 Blockers
Nenhum. O design central (cliente envia os dois lados, backend valida conservação,
`RunTransaction` espelhando `UpdateReserva`/`RegisterPayment`, 2 audits na mesma tx)
encaixa no padrão existente e nas invariantes (AD-002, RSV-009).

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W1 | tasks Passo 4 descrevia o handler só com `mw.UIDFromContext`, mas o `Service.SplitReserva` exige `callerRoles`. O padrão real dos handlers (`registerPayment`, `checkIn`) extrai roles via `rolesFromCtx(r.Context())`. Sem isso, o handler não compila / não autoriza. | tasks.md Passo 4 (handler usa `mw.UIDFromContext` + `rolesFromCtx` + `chi.URLParam`) |
| W2 | `validateSplitStructural` (Passo 2) só mencionava nome/contato/qty≥0. Faltava: rejeitar `(type\|categoria)` e `produtoId` duplicados **dentro de um mesmo lado** (senão a indexação de conservação por chave é ambígua), validar `type`/`categoria` contra os enums, e validar `method ∈ validPaymentMethods` + `amount ≥ 0` por payment (senão um pagamento de método inválido escapa da agregação por método e é persistido). | tasks.md Passo 2 (lista de validações estruturais expandida) |
| W3 | O algoritmo de conservação de pagamentos dizia "para cada método ∈ {dinheiro, square, etransfer}". Iterar só os 3 hard-coded deixa um método desconhecido num lado escapar da checagem. Correção: comparar a **união de todas as chaves** dos três mapas agregados. | Architect.md §Algoritmos passo 4 |

### Round 1 Notes (aplicadas)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| N1 | Risco de o coder aplicar o peso 0.5 do `infantil` ao **dinheiro**. O `aPagar()` do Go lê `ev.PrecoInfantil` (preço independente, AD-028); o 0.5 (`categoriaWeight`) é **só capacidade** (BR-ALM-EVT-009) e capacidade é conservada na divisão. `computeAPagar` no frontend deve espelhar a leitura por-categoria, nunca `adulto×0.5`. | Architect.md §Cálculo de aPagar + tasks.md Passo 8 |

### Round 1 — verificações que passaram (não geraram finding)
- **Conservação de pagamentos é lossless por método.** `Payment` é `{Method, Amount int}` — sem metadado por-entrada (sem `registeredBy`/`registeredAt`/ID). Agregar por método não perde nada. A preocupação inicial de "perda de identidade de entrada" é nula. (R1 do Architect também endossa via Q-PAG.)
- **`extraCharge`, `amount`, preços, `aPagar`** já são `int` (centavos) no código — sem float no dinheiro. O único `float64` (`categoriaWeight`/capacidade) não entra na divisão.
- **`checkEditWindow` → 409** e **reserva ausente → 404** já são o comportamento de `RegisterPayment`/`SetCheckin`; o contrato do spec (R6) bate.
- **`reservaData(r)`** persiste `checkedInAt/createdAt/createdBy/updatedAt` — a preservação do lado esquerdo (original) é viável lendo `orig` na tx e remontando o `Reserva`, exatamente como `UpdateReserva` faz.
- **Product item snapshot** (`name`/`price`) vem de `orig` por `produtoId`; o payload (`ProductItemPayload`) carrega só `produtoId`+`quantity`, consistente com `ReservaPayload`. Produto deletado-depois é irrelevante (a tx não lê docs de produto).
