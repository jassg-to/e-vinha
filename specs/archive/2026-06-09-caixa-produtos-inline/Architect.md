# Architect: caixa-produtos-inline

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

**Feature 100% frontend.** Zero backend, zero Firestore (schema/rules/indexes), zero CORS, zero config. Reusa os endpoints existentes `updateReserva` (PATCH, substitui payload + recomputa capacidade/remaining num `RunTransaction` com audit — AD-002) e `createReserva` (POST, walk-in). Confirmado no Analyst (não-objetivo "Nenhuma mudança de backend").

Dois fluxos de trabalho, ambos em SvelteKit + Svelte 5 runes:

**A. Refatorar `ReservaItemsEditor.svelte` (componente compartilhado).** Trocar o `<select>` de produto + botão "+ Adicionar produto" (2 cliques) por um **menu sempre visível de botões** — um botão por `produto` do evento; 1 clique adiciona/incrementa qtd, badge `×N`, controle `−` reduz (remove em 0). Pratos ficam inalterados (seletores `tipo/categoria/quantidade/notes`). Como o contrato `bind:productItems` não muda, os **três** consumidores (`caixa` walk-in, `reservas/novo`, `reservas/[reservaId]`) herdam o novo menu sem mudança de código próprio — consistência Caixa ↔ Reservador de graça (decisão do Analyst).

**B. Edição inline na tabela do Caixa.** Qualquer linha de reserva ganha ação "Editar" que expande abaixo dela um editor completo (nome + contato + `ReservaItemsEditor` + preview "A pagar" + checkbox override + "Salvar"). "Salvar" → um único `updateReserva` PATCH com o payload completo do rascunho. A exclusividade global de expansão (edição **ou** pagamento **ou** walk-in, uma por vez) vira uma **máquina de estados** com guard sensível a rascunho sujo.

**Encaixe na arquitetura existente:**
- Lógica testável vai para helpers puros em `$lib/*.ts` (Vitest), porque `vite.config.ts` só inclui `src/lib/**` em coverage e **não há infra de render de componente** (testing follow-up declarado no config). Smoke render fica a cargo do e2e Playwright (AD-023). Daí extrair: ops de quantidade de produto e detecção de dirty para `$lib/`.
- O preview "A pagar" reusa `computeAPagarReserva` (`$lib/apagar.ts`) enriquecendo `productItems` com `price` — exatamente o padrão `wiAPagar` que o walk-in já usa.
- Guards reativos / `onSnapshot` / store subscribe-only intocados — reusa `subscribeReservas` (AD-030), sem listener novo.


## Contrato de API

**Nenhum endpoint novo.** A feature consome contratos já existentes, sem alteração de assinatura:

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| PATCH | `/api/v1/almoco/eventos/{eventoId}/reservas/{reservaId}` | `ReservaPayload` (name, contact, items, productItems, extraCharge, force) | `Reserva` | Bearer | `roles.almoco` = membro |
| POST | `/api/v1/almoco/eventos/{eventoId}/reservas` | `ReservaPayload` (+ `walkIn: true`) | `Reserva` | Bearer | `roles.almoco` = membro |
| GET | `/api/v1/almoco/eventos/{eventoId}/produtos` | — | `Produto[]` | Bearer | `roles.almoco` = membro |

- `updateReserva` (PATCH) já substitui o documento inteiro e recomputa deltas de capacidade de prato + `remaining` de produto atomicamente com audit. O cliente **deve** mandar o estado completo do rascunho (name + contact + items + productItems + extraCharge) — não há mutação parcial (AD-002, restrição do Analyst).
- `force: true` no payload é o caminho de override (RSV-008/EVT-019) — mesma prerrogativa do Caixa já exposta na tela de reserva (`reservas/[reservaId]`).
- Códigos de erro reusados: 409 (nome/contato duplicado, capacidade/`remaining` esgotado superável via `force`), 400 (nome vazio), 404 (produto deletado). A UI só exibe a mensagem pt-BR do backend e oferece o checkbox de override — sem nova lógica de validação cliente-side.


## Modelo de dados Firestore

**Sem mudança no schema.** Nenhuma coleção nova, nenhum campo novo, nenhum index secundário.

**`firestore.rules` inalterado.** A leitura de `eventos/{id}/reservas/{id}` por usuário com `roles.almoco != null` já foi liberada na `caixa-tabela` (AD-030); escrita permanece deny-all (toda mutação passa pelo Admin SDK no backend). A edição inline escreve via backend (PATCH), não direto no Firestore — nada a mudar.


## Máquina de estados de expansão (Caixa)

Hoje o Caixa tem dois estados de expansão independentes: `pagandoId: string | null` (linha de pagamento) e `walkInAberto: boolean` (editor do walk-in). O Analyst exige **uma única expansão aberta em toda a tabela** (edição, pagamento ou walk-in). Unificar num estado discriminado:

```ts
type Expansao =
  | null                                // nada aberto
  | { tipo: "pagamento"; id: string }   // PaymentForm da reserva {id}
  | { tipo: "edicao"; id: string }      // editor inline da reserva {id}
  | { tipo: "walkin" };                 // editor do walk-in
let expansao = $state<Expansao>(null);
```

**Guard central `tentarAbrir(alvo: Expansao)`** — único ponto que muta `expansao`. Regra (do Analyst):

1. **Nada aberto** (`expansao === null`) → abre `alvo`.
2. **Mesma expansão** (mesmo `tipo`+`id`) → fecha (toggle); descarta o rascunho de edição/walk-in se houver.
3. **Expansão diferente aberta:**
   - Calcula `expansaoAbertaSuja()` (ver seção "Detecção de sujo").
   - **Pristina** → fecha a atual (reset do rascunho) e abre `alvo` (misclick não custa nada).
   - **Suja** → **recusa**: `snackbarStore` pt-BR ("Salve ou descarte a edição aberta antes de abrir outra."), rola até a expansão aberta (`scrollIntoView`) e aplica destaque transitório (classe CSS `--destacar` por ~1.5s). Nada é descartado.

**Localizar a expansão aberta para scroll/destaque (R1-W2):** a `<tr>` da expansão aberta recebe `bind:this={expansaoEl}` (uma única ref, porque só uma expansão abre por vez). Na recusa: `expansaoEl?.scrollIntoView({ behavior: "smooth", block: "center" })` + setar `destacarExpansao = true` e limpar via `setTimeout(() => destacarExpansao = false, 1500)`. Tanto o `scrollIntoView` quanto o `setTimeout` rodam **dentro do handler de clique** (client-side), nunca em `$:`/build — sem necessidade de `if (browser)` (AD-005, R5). A classe `class:expansao--destacar={destacarExpansao}` fica no `<tr>` da expansão.

**Rascunho de edição (estado único, não por-linha):** como só uma edição abre por vez, basta um conjunto de vars de rascunho semeadas no `open`:

```ts
let edNome, edContato = $state("");
let edItems = $state<ReservaItemPayload[]>([]);
let edProductItems = $state<ProductItemPayload[]>([]);
let edExtra = $state(0);
let edForce = $state(false);
let edSeed = $state<ReservaDraft | null>(null);   // snapshot semeado (tipo ReservaDraft de $lib/reservaDraft.ts), para diff de dirty (R2-W2)
let salvandoEdicao = $state(false);
```

Ao abrir edição na linha `r`: semeia `ed*` a partir de `r` (mesma reconstrução full-array de `reservas/[reservaId]:51-60`: `items` → `{type, categoria, quantidade, notes}`; `productItems` → **`{produtoId, quantity}` apenas**, descartando `name`/`price` que o snapshot carrega — `RawReserva.productItems` tem 4 campos, `ProductItemPayload` tem 2) e guarda `edSeed` (cópia dos mesmos campos, **shape de payload**) para o diff. Tanto `edProductItems` quanto `edSeed.productItems` são `ProductItemPayload[]` (2 campos), garantindo que o diff índice-a-índice de `reservaDraftDirty` compare maçã-com-maçã (R1-N1). Ao fechar/salvar: reset.

**Render:** ao iterar `visiveis`, renderizar a linha-editor quando `expansao?.tipo === "edicao" && expansao.id === r.id` (análogo ao bloco `{#if pagandoId === r.id}` atual). O walk-in editor passa a depender de `expansao?.tipo === "walkin"`.

**Montar/desmontar via `{#if}`, não esconder via CSS (R2-B2):** a linha-editor (e o `ReservaItemsEditor` dentro dela) **deve** ser renderizada com `{#if}` — montando uma instância nova ao abrir e desmontando ao fechar/trocar de linha — exatamente como o `{#if pagandoId === r.id}` já faz. **Não** usar uma instância única escondida com `style:display` / `hidden`. Motivo: `ReservaItemsEditor` tem estado interno semeado uma única vez na montagem (`extraChargeStr = $state((extraCharge/100).toFixed(2))`, linha 52). Se a instância for reusada entre reservas via visibilidade CSS, `extraChargeStr` não re-semeia e a edição da reserva B começa com a cobrança extra da reserva A. Com `{#if}`, cada abertura monta uma instância fresca e o seed corre de novo.

**Salvar (`salvarEdicao`)** → `api.updateReserva(eventoId, expansao.id, { name, contact, items, productItems, extraCharge, force })`. Sucesso: `expansao = null` + reset; snackbar pt-BR; a tabela reflete via snapshot (não aplicar patch manual — padrão dos handlers existentes). Erro: snackbar com mensagem do backend; rascunho **permanece aberto** para o operador marcar override e re-salvar.


## Detecção de "sujo" (dirty)

O Analyst delega o **mecanismo** ao Architect. Decisão: **diff de valor** (rascunho vs estado semeado), não flag de "tocou". Diff de valor trata corretamente o caso "editou e desfez manualmente" como pristino — alinhado com "misclick não custa nada".

**Helper puro `$lib/reservaDraft.ts`** (testável via Vitest):

```ts
type ReservaDraft = {
  name: string;
  contact: string;
  items: ReservaItemPayload[];
  productItems: ProductItemPayload[];
  extraCharge: number;
};
export function reservaDraftDirty(draft: ReservaDraft, seed: ReservaDraft): boolean;
```

Compara os 5 campos por igualdade estrutural (ordem dos arrays preservada — a UI não reordena; comparar índice a índice campo a campo). Retorna `true` se algum difere.

**Aplicação por tipo de expansão** (em `expansaoAbertaSuja()` na página do Caixa):
- **`edicao`** → `reservaDraftDirty(rascunhoAtual, edSeed)`.
- **`walkin`** → `reservaDraftDirty(rascunhoWalkIn, SEED_WALKIN_VAZIO)`, onde `SEED_WALKIN_VAZIO = { name:"", contact:"", items:[ITEM_PADRAO], productItems:[], extraCharge:0 }` (defaults do `resetWalkIn`). Reusa o mesmo helper.
- **`pagamento`** → não é um `ReservaDraft`; dirtiness vem do `PaymentForm`. Adicionar prop `dirty = $bindable(false)` ao `PaymentForm`, setada por `$effect` a partir do `hasAnyValue` interno já existente. A página liga `bind:dirty={pagamentoSujo}` e usa esse booleano.

`trim` **não** entra no diff (um espaço a mais no nome conta como sujo — conservador; só "salvar" aplica `.trim()`). Comparar strings cruas.


## Menu de produtos 1-clique (ReservaItemsEditor)

Substituir, dentro do bloco `{#if produtos.length > 0}`, o `<select>` + lista de linhas + "+ Adicionar produto" por uma grade de botões — um por `produto`:

- **Botão de produto** mostra `nome` + `formatCAD(price)`; se a qtd no rascunho > 0, exibe badge `×N`. **Clique** → incrementa qtd em 1 (adiciona o item se ausente). `aria-label` pt-BR estável: `"Adicionar {nome}"` — é o alvo de `getByRole("button", { name: "Adicionar {nome}" })` no smoke (R1-W3).
- **Controle `−`** (visível só quando qtd > 0, embutido no/junto ao botão) → reduz qtd em 1; ao chegar a 0, remove o item de `productItems`. É **caractere literal `−`**, não ícone Material (nada a adicionar no subset de `app.html`). `aria-label` pt-BR: `"Remover um {nome}"` (R1-W3).
- `productItems` continua sendo o **bindable** (mesmo contrato) — a mudança é só de UI/interação. O dropdown `<select>` e o botão "+ Adicionar produto" são **removidos** (Delta §REMOVIDO), **junto com os helpers que só os serviam**: `addProductItem`, `removeProductItem`, `updateProductItem`, `addedProdutoIds`, `canAddProduct`. Os helpers de **prato** (`addItem`/`removeItem`/`updateItem`) permanecem (R1-W1).

**Lógica pura extraída para `$lib/reservaProdutos.ts`** (testável; o componente importa e chama):

```ts
export function incrementProduto(items: ProductItemPayload[], produtoId: string): ProductItemPayload[];
export function decrementProduto(items: ProductItemPayload[], produtoId: string): ProductItemPayload[]; // remove em 0
export function quantidadeDe(items: ProductItemPayload[], produtoId: string): number;
```

Funções retornam **novo array** (imutável, igual ao padrão `map`/`filter` atual do componente) para a reatividade do runes disparar. O componente faz `productItems = incrementProduto(productItems, p.id)` etc.

**Edge case (Analyst):** evento sem produtos → `produtos.length === 0` → bloco inteiro não renderiza (comportamento atual preservado).

**Desktop + mobile:** a grade de botões usa `flex-wrap` + `gap` (toque-amigável), já que o componente serve Caixa (desktop) e `reservas/novo`/`reservas/[reservaId]` (mobile-first). Sem media query nova — botões fluídos.

Os seletores de **prato** (tipo/categoria/quantidade/notes) e o campo de **cobrança extra** ficam exatamente como estão.


## Preview de "A pagar" do rascunho

Reusar o padrão `wiAPagar` (já no Caixa) para a edição inline. Um `$derived.by` `edAPagar`:

```ts
let edAPagar = $derived.by(() => {
  if (!evento || expansao?.tipo !== "edicao") return 0;
  const enriched = edProductItems.map((pi) => {
    const prod = produtos.find((p) => p.id === pi.produtoId);
    return { produtoId: pi.produtoId, name: prod?.name ?? "", price: prod?.price ?? 0, quantity: pi.quantity };
  });
  const reservaAberta = reservasRaw.find((r) => r.id === expansao.id);
  return computeAPagarReserva(
    { items: edItems, productItems: enriched, extraCharge: edExtra, payments: reservaAberta?.payments ?? [] },
    evento,
  );
});
```

Diferença vs walk-in: a edição **subtrai os pagamentos já registrados** da reserva (Analyst: "itens + produtos + extra − pagamentos"). Pega `payments` da `reservasRaw` por id. RSV-009: "A pagar" é derivado client-side, nunca persistido. `productItems` do payload não têm `price` → enriquecer com o `price` do produto carregado (mesma armadilha que `wiAPagar` já resolve).

**Concorrência de snapshot (edge case do Analyst):** se o snapshot atualizar a reserva enquanto o editor está aberto, o **rascunho local prevalece** (os `ed*` não são re-semeados por reatividade — só no `open`). O preview de pagamentos pode oscilar se outro dispositivo registrar pagamento (lê `reservasRaw` ao vivo), mas itens/produtos/extra do rascunho não mudam. Ao salvar, o PATCH é **last-write-wins** sobre o payload completo do id. Trade-off aceito (R6 resolvida): edição é operação de balcão com **um operador por pessoa na mesa** — dois caixas na mesma reserva não ocorre no modelo operacional, então a leitura ao vivo de `payments` é correta e não precisa ser congelada.


## Smoke end-to-end (Playwright)

**Aplica?** **Sim** — adiciona superfície de mutação via browser (editor inline + menu 1-clique + "Salvar" → PATCH) e altera o `ReservaItemsEditor` usado na criação de reserva. AD-023/L-001 exigem smoke de caminho-feliz de mutação (não só guard).

O guard de role de `/almoco/caixa` e `/almoco/eventos/.../reservas/novo` já está coberto por `smoke.test.ts` + `caixa-tabela.test.ts`; **não repetir** a matriz de acesso. O novo smoke foca nas **mutações novas**.

- **Matriz de acesso por role:** sem rota nova → reusa cobertura existente. Não duplicar.

- **Happy-paths críticos** (novo arquivo `frontend/e2e/caixa-produtos-inline.test.ts`, role `almoco`, padrão de seed REST `Bearer owner` + `clearAllEventos` de `caixa-tabela.test.ts`):
  1. **Edição inline + menu 1-clique + Salvar (Caixa):** carregar `/almoco/caixa` → expandir "Editar" na reserva semeada → clicar no botão do produto semeado (badge `×1`; segundo clique → `×2`) → preview "A pagar" sobe com o preço do produto → "Salvar" → snapshot reflete a reserva com o produto sem reload (asserta novo "A pagar"). É o caminho-feliz de mutação exigido por AD-023. A reserva semeada deve ter `payments: []` (default de `seedReserva`) para que o "A pagar" pós-clique seja determinístico = itens + `price`×qtd (R2-W3).
  2. **Exclusividade dirty:** com a edição aberta e suja (produto adicionado), clicar "Editar"/"Pagamento" em outra linha → abertura recusada (a expansão original continua visível; snackbar pt-BR). Asserção leve: a expansão aberta permanece.
  3. **Menu 1-clique na criação de reserva (Reservador):** em `/almoco/eventos/{id}/reservas/novo` → clicar no botão do produto (`×1`) → "Criar reserva" → reserva persiste com o produto (cobre o refactor compartilhado; Analyst edge case "Mesma mudança na tela de reserva do Reservador").

- **Seed novo?** Sim — um **produto** na subcoleção `eventos/{id}/produtos` (helper `seedProduto` via REST `Bearer owner` no `beforeAll` do arquivo, espelhando `seedEvento`/`seedReserva` de `caixa-tabela.test.ts`). `remaining: -1` (ilimitado) para não esbarrar em capacidade. **`price` determinístico** (ex.: `500` = CAD 5,00) para que o happy-path #1 possa asserir o valor exato de "A pagar" após o clique (R1-N2). Role `almoco` já semeado em `users.ts` — sem seed de role novo.

- **Limpeza idempotente — `produtos` NÃO faz cascade (R2-B4):** `clearAllEventos` de `caixa-tabela.test.ts` deleta `reservas` + o doc do evento, mas **não** a subcoleção `produtos`. Como o Caixa escolhe o "próximo evento" globalmente, o `beforeAll` **precisa** de `clearAllEventos` (determinismo do próximo evento — L-003) **e**, adicionalmente, limpar a subcoleção `produtos` do `eventoId` semeado **antes** de re-semear (espelhar `clearEventoSemeado` de `almoco-produtos.test.ts:58-78`: listar `produtos`, deletar cada doc, só então re-criar). Sem isso, produtos órfãos de uma run anterior sob o mesmo path persistem. O `afterAll` repete a limpeza de `produtos` + deleta o evento.


## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/lib/reservaProdutos.ts` | Ops puras de quantidade de produto (`incrementProduto`, `decrementProduto`, `quantidadeDe`) |
| `frontend/src/lib/reservaProdutos.test.ts` | Vitest das ops de produto (add/incrementa/reduz/remove em 0) |
| `frontend/src/lib/reservaDraft.ts` | `reservaDraftDirty(draft, seed)` — diff puro de rascunho |
| `frontend/src/lib/reservaDraft.test.ts` | Vitest do dirty (pristino, cada campo, array reordenado) |
| `frontend/e2e/caixa-produtos-inline.test.ts` | Smoke: edição inline + menu 1-clique + Salvar + exclusividade dirty + criação Reservador |


## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `frontend/src/lib/components/ReservaItemsEditor.svelte` | Remover `<select>` de produto + "+ Adicionar produto"; adicionar grade de botões 1-clique (`×N` + `−`), importando `$lib/reservaProdutos.ts`. Pratos/extra intocados. |
| `frontend/src/lib/components/PaymentForm.svelte` | Adicionar prop `dirty = $bindable(false)`, setada por `$effect` a partir de `hasAnyValue`, para a exclusividade do Caixa. |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | Trocar `pagandoId`/`walkInAberto` pela máquina `expansao` + `tentarAbrir`; adicionar ação "Editar" por linha + linha-editor inline (nome/contato/`ReservaItemsEditor`/preview `edAPagar`/override/Salvar); scroll+destaque na recusa por sujo. Ações da coluna viram **botões-ícone** (ver Q1). |
| `frontend/src/app.html` | Adicionar o ligature `edit` ao subset Material Symbols — **tanto no comentário quanto na query `text=`** da URL do Google Fonts. (`point_of_sale`/`close` já estão no subset.) |


## Dependências entre passos

- Passo 5 (refactor `ReservaItemsEditor`) depende do Passo 1 (`reservaProdutos.ts` precisa existir para importar).
- Passo 3 (teste de produtos) depende do Passo 1; Passo 4 (teste de dirty) depende do Passo 2.
- Passo 7 (página do Caixa) depende dos Passos 2 (`reservaDraft.ts`), 5 (editor refatorado — a linha-editor o reusa) e 6 (`PaymentForm.dirty` para a exclusividade).
- Passo 8 (`app.html`, ligature `edit`) é independente — pode rodar a qualquer momento; arquivo distinto, sem lock com 7. Mas o ícone `edit` só renderiza com ele aplicado, então deve estar pronto antes do smoke.
- Passo 9 (smoke e2e) depende dos Passos 7 e 8 (e do 5, já transitivo) — exercita a UI integrada com o ícone visível.
- `reservas/novo` e `reservas/[reservaId]` **não** precisam de passo próprio: herdam o menu via Passo 5 sem mudar código (o Passo 8.3 valida a herança no Reservador).


## Paralelização

- **Passos 1 e 2** (`reservaProdutos.ts`, `reservaDraft.ts`) — independentes, arquivos distintos. Concorrentes.
- **Passos 3 e 4** (testes) — independentes entre si, após 1 e 2 respectivamente.
- **Passos 5 e 6** (`ReservaItemsEditor.svelte`, `PaymentForm.svelte`) — arquivos distintos, sem dependência mútua. Concorrentes (5 após 1).
- **File locks:** cada passo toca um arquivo distinto. O único ponto de serialização real é o Passo 7 (página do Caixa) — arquivo único, depende de 2/5/6; não paraleliza com eles.


## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar:

- **R1 — `ReservaItemsEditor` é compartilhado por 3 consumidores.** O refactor do menu não pode quebrar `reservas/novo` nem `reservas/[reservaId]`. Mitigação: contrato `bind:productItems` inalterado; só muda interação. O Passo 8.3 (smoke do Reservador) é a rede de segurança (L-001: checks estáticos não provam UI). **Conferir que nenhum consumidor dependia do `<select>`/"+ Adicionar produto" por texto/seletor** (ex.: testes e2e existentes em `reservas.test.ts` que cliquem nesses elementos — se houver, atualizar).
- **R2 — Detecção de dirty por diff estrutural de array.** Se `incrementProduto` reordenar ou o seed vier com ordem diferente do rascunho, um diff ingênuo daria falso-positivo de sujo. Mitigação: ops preservam ordem; seed é cópia direta. Critic: validar que `reservaDraftDirty` compara índice-a-índice e que a semeadura do `edSeed` usa o mesmo mapeamento que `edItems`/`edProductItems`.
- **R3 — `PaymentForm.dirty` via `$effect`.** Adicionar `$bindable` + `$effect` a um componente que limpa campos no submit: o `dirty` deve voltar a `false` após submit bem-sucedido (campos zerados → `hasAnyValue` false → `$effect` propaga). Critic: confirmar que não cria loop reativo nem deixa `dirty` preso em `true`.
- **R4 — Exclusividade abrangendo walk-in.** A linha de walk-in é permanente e sempre presente; abrir edição numa reserva enquanto o walk-in tem rascunho sujo deve recusar. Critic: o `tentarAbrir` cobre os 3×3 cruzamentos (edição/pagamento/walkin × pristino/sujo)? O walk-in nunca foi sujeito a guard antes.
- **R5 — Scroll+destaque na recusa.** `scrollIntoView` + classe transitória precisa de `if (browser)` se rodar em contexto de build estático? É disparado por evento de clique (client-side), não em `$:`/SSR — provavelmente seguro, mas confirmar que não roda no shell de build (AD-005).
- **R6 — RESOLVIDA (user).** O preview "A pagar" lê `payments` ao vivo de `reservasRaw` (não congela no seed). A oscilação só ocorreria com dois operadores mexendo na **mesma** reserva ao mesmo tempo — o que não acontece no fluxo de balcão (um Caixa por pessoa na mesa). Ler ao vivo é o comportamento correto e mais simples. Concorrência real é fora do modelo operacional; não mitigar.
- **Q1 — RESOLVIDA (user).** Coluna de ações usa **botões-ícone Material**, não texto, em todas as linhas (incl. só-takeout — Analyst permite produtos em qualquer reserva):
  - **Editar** → ícone `edit` (estado fechado) / `close` (estado aberto). `edit` é **novo no subset** → adicionar a `app.html` (comentário + `text=`).
  - **Pagamento** → ícone `point_of_sale` (fechado) / `close` (aberto). Ambos **já no subset**.
  - Cada botão-ícone leva `aria-label` pt-BR ("Editar reserva" / "Fechar edição" / "Registrar pagamento" / "Fechar pagamento") — acessibilidade + alvo de `getByRole("button", { name })` no smoke.
  - O `−` do menu de produtos é **caractere literal** (`−`), não ícone Material — nada a adicionar no subset por ele.
  - **Gotcha do subset (app.html):** o Material Symbols é carregado por subset via `text=` na URL do Google Fonts; ligature ausente não renderiza. Todo ícone novo entra **na query E no comentário**. Há um `TODO` no arquivo sobre automatizar isso — fora de escopo aqui.


## Checklist do Architect

- [x] Abordagem encaixa no padrão existente (componente compartilhado + helpers puros em `$lib` + `wiAPagar`)
- [x] Contrato de API definido — **nenhum endpoint novo**; reusa `updateReserva`/`createReserva`/`listProdutos`
- [x] Mudança de Firestore identificada — **nenhuma** (schema/rules/indexes inalterados; AD-030 já cobre leitura)
- [x] Auth + role: reusa guard `roles.almoco` de `/almoco`; sem nova checagem
- [x] Mutação com audit: delegada ao backend (PATCH/POST já atômicos com audit — AD-002); cliente não escreve
- [x] CORS: sem mudança de origin
- [x] Plano de teste cobre lógica pura (Vitest: `reservaProdutos`, `reservaDraft`) + smoke e2e (sem infra de render de componente — vite.config)
- [x] Smoke e2e decidido: **aplica**, escopo = 3 happy-paths de mutação + seed de produto; guard reusa cobertura existente
- [x] Nenhum passo modifica vários arquivos não relacionados (cada passo = 1 arquivo)
- [x] Paralelização e file locks declarados (Passo 7 é o único ponto serial)
- [x] Frontend: guards reativos com `if (browser)` considerados (R5); store subscribe-only intocada; reusa `subscribeReservas`
- [x] pt-BR em mensagens (recusa por sujo, sucesso/erro de salvar)

