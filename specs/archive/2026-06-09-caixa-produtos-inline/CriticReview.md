# Critic Review: caixa-produtos-inline

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica (mesma janela do autor do spec).
> Round 2 = fresh-eyes adversarial por agente independente (zero contexto).

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco achou **1 blocker + 1 warning materiais** que Round 1 perdeu, além de confirmar várias suposições do spec e descartar dois falsos riscos via leitura de config. Todas as findings materiais aplicadas.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B4 | `clearAllEventos` (de `caixa-tabela.test.ts:125`) deleta `reservas` + doc do evento mas **não** a subcoleção `produtos` (emulador não faz cascade). O `beforeAll` do smoke, ao reusar só `clearAllEventos`, herda produtos órfãos de runs anteriores sob o mesmo `eventoId`. | `Architect.md` §Smoke (nova bullet "Limpeza idempotente — `produtos` NÃO faz cascade"): `beforeAll` deve `clearAllEventos` **+** limpar `produtos` do eventoId semeado (espelhar `clearEventoSemeado` de `almoco-produtos.test.ts:58-78`) antes de re-semear. `tasks.md` Passo 9 atualizado. |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B2 | Spec não fixava **como** renderizar a linha-editor. Se o coder usar instância única escondida via CSS (`display:none`) em vez de `{#if}`, o estado interno do `ReservaItemsEditor` (`extraChargeStr = $state(...)`, semeado uma vez na montagem, linha 52) não re-semeia → editar reserva B começaria com a cobrança extra de A. | `Architect.md` §Máquina de estados (nova nota "Montar/desmontar via `{#if}`, não esconder via CSS"). `tasks.md` Passo 7. |
| R2-W2 | Tipo de `edSeed` estava como placeholder `{...}` no Architect — coder poderia esquecer de tipá-lo. | `Architect.md` §Rascunho de edição: `edSeed = $state<ReservaDraft \| null>(null)` (tipo de `$lib/reservaDraft.ts`). |
| R2-W3 | Happy-path #1 do smoke asserta "A pagar" exato, que depende de `payments` da reserva semeada estar vazio. | `Architect.md` §Smoke happy-path #1 + §Seed: reserva semeada com `payments:[]`. |

### Round 2 Notes reconhecidas mas não aplicadas
- **R2-N2** — `tasks.md` Passo 9 referencia "8.3" (nomenclatura herdada do Architect §Smoke happy-path #3); cosmético, não afeta implementação. Mantido.
- **R2-W1 (residual, fora de escopo)** — `PaymentForm.handleSubmit` (linha 43-45) limpa os campos **incondicionalmente** ao chamar `onsubmit`, antes de o backend confirmar. Com a nova prop `dirty`, num erro de rede os campos zeram → `dirty` volta a `false` e o rascunho de pagamento se perde. **É comportamento pré-existente do `PaymentForm`**, não introduzido por esta feature; o Analyst declara "Pagamentos — a expansão de pagamento já existe e continua" como não-objetivo (só a exclusividade muda). Corrigir aqui seria scope creep. Registrado como risco residual; tratar em mordida própria se virar dor real. Para o guard de exclusividade o efeito é benigno: form vazio ⇒ pristino ⇒ pode trocar de expansão livremente.

### Round 2 — riscos descartados por verificação
- **R2-B1** (e Risco R1 do Architect) — o agente confirmou que `reservas.test.ts` (linhas 102-142) usa **apenas** seletores de **prato** (`select[name="categoria"]`, "+ Adicionar prato"), nunca o `<select>`/"+ Adicionar produto". O refactor do Passo 5 **não quebra** nenhum e2e existente. Risco R1 do Architect = falso alarme, confirmado.
- **R2-W5** (concorrência de `clearAllEventos` entre suites) — descartado: `playwright.config.ts:6-7` tem `fullyParallel: false` + `workers: 1`. Sem execução paralela; `clearAllEventos` é seguro.

### Round 2 — suposições do spec verificadas verdadeiras
- `ProductItemPayload` = 2 campos (`api.ts:100`); `RawReserva.productItems` = 4 campos (`reservas.ts`). Mapeamento de seed do Architect correto.
- `computeAPagarReserva` aceita `Pick<Reserva,"items"|"productItems"|"extraCharge"|"payments">` e usa `pi.price*pi.quantity` — o enriquecimento com `price` no `edAPagar` é necessário e correto (mesmo padrão de `wiAPagar`).
- `app.html`: `edit` ausente do subset; `point_of_sale`/`close` presentes. Passo 8 necessário e correto.
- `extraChargeStr` usa `type="text" inputmode="decimal"` (não `type="number" bind:value`) — sem armadilha de coerção.
- `scrollIntoView`/`setTimeout` no handler de clique (client-side) — AD-005 não exige `if (browser)`.
- `status.json.total_steps` (9) bate com `tasks.md`.

---

## Round 1 (autocrítica) — findings

Passe adversarial na mesma janela do autor, aterrado em leitura de `ReservaItemsEditor.svelte`, `PaymentForm.svelte`, `caixa/+page.svelte`, `realtime/reservas.ts`, `api.ts`, e dos consumidores `reservas/novo` e `reservas/[reservaId]`. Achou 4 warnings + 2 notes; todas aplicadas.

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-W1 | Passo 5 removia o `<select>` mas não os helpers órfãos (`addProductItem`, `removeProductItem`, `updateProductItem`, `addedProdutoIds`, `canAddProduct`) → dead code/lint. | `Architect.md` §Menu de produtos; `tasks.md` Passo 5 (remover helpers; helpers de prato ficam). |
| R1-W2 | "Scroll+destaque na recusa" sem mecanismo de localizar a `<tr>` aberta. | `Architect.md` §Máquina de estados: `bind:this={expansaoEl}` + classe transitória `expansao--destacar` (~1.5s) no handler. `tasks.md` Passo 7. |
| R1-W3 | Botões de produto + `−` sem `aria-label` pt-BR (a11y + seletor estável do smoke). | `Architect.md` §Menu: `aria-label="Adicionar {nome}"` / `"Remover um {nome}"`. `tasks.md` Passo 5. |
| R1-W4 | `reservaDraft.test.ts` faltava caso de produto novo anexado (length diff) e do seed walk-in vazio (usado por `expansaoAbertaSuja`). | `tasks.md` Passo 4 (dois casos adicionados). |

### Round 1 Notes (aplicadas)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-N1 | Tornar explícito que `edProductItems` e `edSeed.productItems` são `ProductItemPayload` (2 campos), descartando `name`/`price` do snapshot, p/ o diff índice-a-índice comparar maçã-com-maçã. | `Architect.md` §Rascunho de edição. |
| R1-N2 | Seed de produto do smoke precisa de `price` determinístico p/ asserir "A pagar". | `Architect.md` §Seed. |

### Round 1 — cobertura das lentes
- **Correctness/lógica:** mapeamento de seed (4→2 campos), diff de dirty índice-a-índice, round-trip de `extraCharge` — verificados.
- **Completude/tasks faltando:** helpers órfãos, mecanismo de scroll, casos de teste — endereçados (W1/W2/W4).
- **Consistência entre arquivos:** `total_steps`=9 ok; Analyst↔Architect↔tasks alinhados.
- **Frontend invariants (AD-005, store subscribe-only, adapter-static):** intocados; reusa `subscribeReservas` (AD-030).
- **Localização pt-BR:** snackbar de recusa, aria-labels, sucesso/erro de salvar — pt-BR.
- **Backend/Firestore/CORS:** feature 100% frontend; nada a verificar (confirmado por ambas as rodadas).

### Veredito
**Aprovado.** Plano sólido, 100% frontend, reusa contratos e padrões existentes (`ReservaItemsEditor` compartilhado, helpers puros em `$lib`, `wiAPagar`/`computeAPagarReserva`, `subscribeReservas`). Sem redesign necessário em nenhuma rodada — todas as findings foram verification errors / gaps de escopo, aplicados direto. Pronto para `sdd-codificador`.
