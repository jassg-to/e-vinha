# Tasks: caixa-produtos-inline

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Firestore (rules / indexes)
- [x] Nenhuma. Schema, `firestore.rules` e indexes inalterados (AD-030 já cobre leitura de reservas).

### Camada: Backend (types/service/handler)
- [x] Nenhuma. Reusa `updateReserva` (PATCH), `createReserva` (POST), `listProdutos` (GET) sem alteração.

### Camada: Frontend (lib puro)
- [x] Passo 1: `frontend/src/lib/reservaProdutos.ts` — `incrementProduto(items, id)`, `decrementProduto(items, id)` (remove em 0), `quantidadeDe(items, id)`. Imutável (retorna novo array). _Done: exporta as 3 funções, tipadas com `ProductItemPayload`._
- [x] Passo 2: `frontend/src/lib/reservaDraft.ts` — `reservaDraftDirty(draft, seed)` comparando name/contact/items/productItems/extraCharge por igualdade estrutural índice-a-índice. _Done: retorna boolean; sem trim no diff._

### Camada: Frontend tests (lib puro — Vitest)
- [x] Passo 3: `frontend/src/lib/reservaProdutos.test.ts` — adiciona qtd 1 a produto ausente; incrementa existente; reduz; remove ao chegar a 0; `quantidadeDe` retorna 0 p/ ausente. _Done: `npm run test-web` verde._
- [x] Passo 4: `frontend/src/lib/reservaDraft.test.ts` — pristino (igual ao seed) → false; cada campo alterado → true; array de produto com qtd diferente → true; ordem preservada não falsa-positiva; **produto novo anexado (length diff) → true** (R1-W4); **seed de walk-in vazio `{name:"", contact:"", items:[ITEM_PADRAO], productItems:[], extraCharge:0}` comparado consigo → false** (cobre o uso walk-in de `expansaoAbertaSuja`, R1-W4). _Done: `npm run test-web` verde._

### Camada: Frontend (componentes)
- [x] Passo 5: `frontend/src/lib/components/ReservaItemsEditor.svelte` — remover `<select>` de produto + botão "+ Adicionar produto" **e os helpers órfãos** (`addProductItem`, `removeProductItem`, `updateProductItem`, `addedProdutoIds`, `canAddProduct` — helpers de prato ficam, R1-W1); renderizar grade de botões (1 por `produto`) com badge `×N`, `aria-label="Adicionar {nome}"`, e controle `−` com `aria-label="Remover um {nome}"` (R1-W3), usando `$lib/reservaProdutos.ts`. Pratos e cobrança extra intocados. (depende do Passo 1)
- [x] Passo 6: `frontend/src/lib/components/PaymentForm.svelte` — adicionar prop `dirty = $bindable(false)` setada por `$effect` a partir de `hasAnyValue`. (independente do 5)

### Camada: Frontend (rota Caixa)
- [x] Passo 7: `frontend/src/routes/(app)/almoco/caixa/+page.svelte` — substituir `pagandoId`/`walkInAberto` pela máquina `expansao` + guard `tentarAbrir` (pristino fecha/abre, sujo recusa com scroll+destaque pt-BR via `bind:this={expansaoEl}` na `<tr>` da expansão aberta + classe transitória `expansao--destacar` por ~1.5s, tudo dentro do handler de clique — R1-W2); estado de rascunho de edição (`ed*` + `edSeed`, ambos `productItems` no shape `ProductItemPayload` de 2 campos — R1-N1); ação "Editar" (botão-ícone `edit`/`close`) + "Pagamento" (`point_of_sale`/`close`) com `aria-label` pt-BR; linha-editor inline renderizada via `{#if expansao?.tipo==="edicao" && expansao.id===r.id}` — montar/desmontar, **nunca** esconder via CSS, para o estado interno do `ReservaItemsEditor` re-semear entre reservas (R2-B2) — (nome/contato/`ReservaItemsEditor`/preview `edAPagar`/checkbox override/`Salvar` → `updateReserva`); `bind:dirty` no `PaymentForm`. (depende dos Passos 2, 5, 6)
- [x] Passo 8: `frontend/src/app.html` — adicionar o ligature `edit` ao subset Material Symbols: na query `text=` da URL do Google Fonts **e** no comentário acima dela. (`point_of_sale`/`close` já presentes.) _Done: `edit` aparece nos dois lugares; `npm run build` ok._

### Camada: Smoke e2e (Playwright)
- [x] Passo 9: `frontend/e2e/caixa-produtos-inline.test.ts` — role `almoco`, seed REST. `beforeAll`: `clearAllEventos` (determinismo do próximo evento — L-003) **+ limpar a subcoleção `produtos` do eventoId semeado** (R2-B4 — `clearAllEventos` não faz cascade em produtos; espelhar `clearEventoSemeado` de `almoco-produtos.test.ts`) **antes** de `seedEvento` + `seedReserva` (com `payments:[]`) + novo `seedProduto` (`remaining:-1`, `price` determinístico). `afterAll`: re-limpar produtos + deletar evento. Cobre: (1) edição inline (botão-ícone "Editar reserva") → botão de produto (`getByRole("button",{name:"Adicionar {nome}"})`) `×1`/`×2` → preview "A pagar" sobe (valor exato) → Salvar → snapshot reflete; (2) exclusividade: edição suja recusa abrir outra; (3) `/almoco/eventos/{id}/reservas/novo` → botão de produto → Criar reserva persiste com produto. (depende dos Passos 7 e 8)

### Camada: Config / deploy
- [x] Nenhuma. Sem env var nova, sem secret, sem mudança de workflow.
