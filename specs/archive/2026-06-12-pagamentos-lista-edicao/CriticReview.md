# Critic Review: Lista de pagamentos com revogação e edição

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica.
> Round 2 = fresh-eyes adversarial por agente independente (opus, contexto zero).

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco achou **1 blocker** e **3 warnings** adicionais que Round 1
perdeu (+ 5 notes de confirmação). Todos os acionáveis aplicados. O agente verificou contra o código real
(`handler_test.go`, `reservas/+page.svelte`, `PaymentForm.svelte`, `format.ts`, BRs, AD-002/030).

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| B1 | Teste de handler `{index}` não-numérico → 400 **não** é "pure httptest sem emulador": `buildHandlerRouter` aplica `InjectCallerRoles` → `CallerRoles` → exige client Firestore real; sem emulador o teste **pula silenciosamente** (padrão `newTestClient`). Só o caso 401 (auth antes de I/O) roda emulator-free. Afirmação "handler httptest: index 400 sem emulador" era enganosa. | `tasks.md` Passo 7 (reclassificado como httptest emulator-gated, seguir `TestHandler_CreateEvento_MalformedBody_Returns400` com `seedUserDoc {"almoco":"membro"}`); `Architect.md` checklist de teste |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W1 | Na tela de **reservas**, `.item-pagamento` só renderiza atrás do toggle "Registrar pagamento" (`pagandoReservaId === r.id`). Montar `PaymentList` ali esconde a lista até o usuário abrir o form — placement subespecificado vs. objetivo do Analyst ("lista visível... junto ao formulário"). | `Architect.md` (nova seção "Onde `PaymentList` monta em cada tela": dentro da área expandível acima do `PaymentForm`, simétrico ao caixa; relabel do toggle = melhoria opcional); `tasks.md` Passo 12 |
| W2 | `replaceReserva` no ramo de **sucesso**: `{#each ... (r.id)}` mantém o key, então `PaymentList` não remonta — depende de `payments` ser prop reativa. Spec só mencionava remontagem no ramo 409, deixando o ramo de sucesso sem instrução. | `Architect.md` (Riscos: prop reativa `$props()` cobre o sucesso; `{#if}` é salvaguarda do 409); `tasks.md` Passos 10 e 12 |
| W3 | "Reusar o parsing de `PaymentForm`" é enganoso — o parse está acoplado ao submit interno do componente; a única peça reaproveitável é `parseCADToCents` (já exportada de `$lib/format`). | `Architect.md` (Riscos: edição inline usa `parseCADToCents` direto + guard `> 0` local) |

### Round 2 Notes reconhecidas (confirmações — sem ação)
- **N1** — Guard de dois tokens (`expectedCount` + `payments[index]==expected`): agente buscou contra-exemplo e **não achou** interleaving onde ambos passam e a entrada errada é mutada. Fecha o item 20 do checklist de harden. Guard sólido para o modelo posicional.
- **N2** — Smoke e2e estende `caixa.test.ts` corretamente (seed idempotente já zera `payments`; `Bearer owner`). Alinhado com AD-023.
- **N3** — DELETE com body é seguro neste stack (SPA→Cloud Run direto, sem proxy que descarte body). Plano B (query params) desnecessário mas inócuo.
- **N4** — Refactor `validateSinglePayment` não quebra os testes existentes de `validatePaymentPayload` (`reserva_service_test.go:464-496`): comportamento observável preservado.
- **N5** — Citações de BR (BR-ALM-RSV-009/010/011/012/018/021, BR-ALM-CXA-005/015) batem com `docs/business-rules/almoco-fraterno/{reservas,caixa}.md`; `firestore.rules` cobre leitura de `payments` (subcampo de `reservas/{id}`, AD-030) — "sem mudança de rules" confirmado; chips por método no caixa não colidem com `PaymentList`.

### Round 2 Riscos residuais (não verificáveis offline)
- Nenhum material. O agente não rodou os testes; as verificações são estáticas. O atrito runtime esperado (fixture/emulador) é coberto pelos padrões já citados e tipicamente aflora no primeiro passo do `sdd-codificador`.

---

## Round 1 (autocrítica) — findings

Primeiro passe (mesma janela do autor) focou lógica do guard de concorrência, ordem de gates e consistência entre arquivos. **0 blockers, 3 warnings, 2 notes.** Todos aplicados.

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W1 | Concorrência e janela-de-edição compartilham 409; `tasks.md` hardcodava snackbar "recarregue" para todo 409. Um 409 de janela diria ao usuário para recarregar (não ajuda). Frontend deve exibir `err.message` do backend (`apiFetch` já anexa `body.error`). | `Architect.md` (Contrato — nota dois-409); `tasks.md` Passos 11 e 12 |
| W2 | Guard de range precisa incluir `index < 0` — `strconv.Atoi("-1")` parseia sem erro. | `Architect.md` (Contrato); `tasks.md` Passos 2 e 8 |
| W3 | Tabela de edge do Analyst diz "pagamento inexistente na posição → 404/400"; Architect mapeia índice fora de range para **409** (concorrência/estale). Divergência documentada: só `{index}` não-numérico → 400; fora de range → 409 + "recarregue". | `Architect.md` (Contrato — nota de divergência) |

### Round 1 Notes (aplicadas)
- **N1** — `EditPayment`: ordem `requireAlmoco` → `validateSinglePayment` (403 antes de 400, espelha `RegisterPayment`); o teste de 400 com client `nil` deve fornecer papel `almoco` válido. → `Architect.md` (Validação); `tasks.md` Passo 6.
- **N2** — Integration test deve asserir o **conteúdo** do audit `action` (método+valor revogado; antes→depois na edição), não só "audit criado". → `tasks.md` Passo 8.

### Veredito Round 1
Plano fiel ao molde `RegisterPayment` (RunTransaction + full-doc `tx.Set(reservaData)` + audit atômico). Sem redesign necessário; só endurecimento de bordas (mensagens de erro, range guard, ordem de gates, asserções de teste).

---

## Veredito final

Spec **pronto para `sdd-codificador`**. Guard de concorrência de dois tokens verificado sólido (R2-N1). Um blocker real (R2-B1, classificação de teste enganosa) e três warnings de frontend (placement, re-render, parsing) resolvidos. Citações de BR/AD confirmadas batendo. Nenhuma finding exigiu redesign — todas dobradas nos passos existentes (15 passos, inalterado).
