# Architect: caixa-divisao (divisão de reserva)

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

---

## Correção 2026-06-08 — split estrutural na tela de reserva (pós-implementação)

> Design original implementado e completo (`status.json` = complete, 15/15). Esta seção
> registra a **correção** aprovada na Fase 1 corrigida; é o que a Fase 4 executa agora.
> O design abaixo (Abordagem em diante) permanece válido — só o tratamento de `checkedInAt`
> da nova reserva muda, e nasce uma BR para o contexto estrutural.

**Problema.** O endpoint de divisão serve a dois contextos com semântica de check-in
diferente, mas a implementação cravou o comportamento do **caixa** (`checkedInAt = now`
na nova reserva, BR-RSV-022) no único contexto ligado hoje — a **tela de reserva**
(planejamento). Lá, dividir é uma operação **estrutural** e não deve gerar check-in.

**Decisão.** No contexto atual (tela de reserva), a nova reserva **herda o `checkedInAt`
da original** em vez de receber `now`. Divisão não gera nem altera check-in:

| original `checkedInAt` | nova `checkedInAt` (depois) | original (depois) |
|---|---|---|
| `null` | `null` (herda) | `null` (intocada) |
| `T` (já checada) | `T` (herda o mesmo valor) | `T` (intocada) |

Implementação: `leftReserva.CheckedInAt` já é `orig.CheckedInAt` (preservado); muda-se
**apenas** `rightReserva.CheckedInAt` de `&now` para `orig.CheckedInAt`
(`split_service.go:386`). `now` continua em uso para `CreatedAt`/`UpdatedAt` da nova
(é um doc criado agora) — só o check-in é que é herdado, não a criação.

**O que NÃO muda (decisão da Fase 1).** `BR-RSV-019..022` e a `J14` de
`journeys-caixa-feijoada.yaml` descrevem a divisão **pelo caixa durante o check-in**
(nova = `now`) — o fluxo da **tela de caixa** da mordida #5, ainda não construída.
**Não tocar nessas fontes.** Elas continuam corretas para o seu contexto.

**Nova BR (decisão da Fase 1, "Add BR curta").** Adicionar **BR-RSV-026** na seção
*Divisão de Reserva* de `docs/business-rules/almoco-fraterno/reservas.md`, logo após
BR-RSV-022, declarando: a divisão acionada **fora do fluxo de caixa** (tela de reserva)
é estrutural — a nova reserva **herda o `checkedInAt` da original** e a divisão não gera
check-in. BR-RSV-026 escopa-se explicitamente como o contraponto de BR-RSV-022
(que permanece o fluxo do caixa, #5).

**Contexto futuro (#5, fora de escopo).** Quando a tela de caixa nascer, o endpoint
precisará servir os dois contextos — flag no payload (`checkInNova bool`) vs. check-in
como passo separado pós-split. Decisão **adiada** para a #5; nada a fazer agora.

**Blast radius (cirúrgico).**
- `backend/internal/almoco/split_service.go:386` — `&now` → `orig.CheckedInAt` (+ comentário da linha ~341).
- `backend/internal/almoco/split_integration_test.go` — 2 testes de `checkedInAt` (asserções invertem: nova herda, não recebe `now`).
- `docs/business-rules/almoco-fraterno/reservas.md` — **adicionar** BR-RSV-026.
- **Sem mudança:** frontend (não toca `checkedInAt`), `frontend/e2e/divisao.test.ts`
  (reserva semeada tem `checkedInAt: null` e o teste não asserta badge de check-in),
  `split_service_test.go` (puro, não alcança `checkedInAt`), BR-RSV-019..022, J14.

---

## Abordagem

A divisão é **aditiva** sobre o módulo `almoco` existente — estende o pacote `backend/internal/almoco/`, não cria pacote novo. Segue o padrão handler/service/types (AD-001) e mutação atômica com audit (AD-002), espelhando `RegisterPayment`/`UpdateReserva` que já vivem em `reserva_service.go`.

**Decisão central — o cliente envia os dois lados completos; o backend valida conservação.** O payload carrega a alocação **integral** de cada lado (`left` = reserva original; `right` = reserva nova): items, productItems, extraCharge, payments, name, contact. O backend lê a reserva original, **valida que a soma dos dois lados = original** (por item de prato, por product item, por extraCharge em centavos, e por pagamentos agregados por método) e rejeita com 400 qualquer quebra de conservação. Essa é a forma que o Analyst antecipa explicitamente ("Σ ... dos dois lados ≠ original → rejeitado pelo backend"). O backend **não** re-deriva o complemento implicitamente — conservação é checada, não assumida.

**Capacidade e estoque são conservados → nenhuma escrita em evento ou produto.** Como Σ itens dos dois lados = original (BR-RSV-020), `meatRemaining`/`veganRemaining` do evento e `remaining` dos produtos **não mudam**. Consequência de design importante: a transação **não lê nem escreve docs de produto** — o snapshot `name`/`price` de cada product item vem da **reserva original** (não de um refetch do produto). Isso cumpre o edge case do Analyst "produto cujo doc foi deletado após a reserva → split prossegue normalmente": como não tocamos o produto, sua deleção é irrelevante. A transação lê apenas o **evento** (para `checkEditWindow` + cálculo de `aPagar` na resposta) e a **reserva original**.

**Operação atômica (`RunTransaction`):** lê evento + reserva original → valida conservação + efetividade + nome/contato → atualiza o doc da original (lado esquerdo, via `tx.Set(reservaData(...))` preservando `checkedInAt`/`createdAt`/`createdBy`) + cria o doc da nova (lado direito, `checkedInAt = now`) + **dois** registros de audit (um por reserva) — tudo no mesmo commit. Lê-decide-escreve ⇒ transação, não batch (mesma escolha de `UpdateReserva`).

**Filtragem de zeros antes de persistir (R2-B-A).** A divisão permite, **por design**, que um lado tenha `quantidade==0` num item de prato, `quantity==0` num product item, ou `amount==0` num método de pagamento (é assim que a conservação fecha quando tudo de um item vai para o outro lado). Mas `reservaData()` persiste o que receber e `snapToReserva()`/a lista do caixa renderizam todas as entradas — entradas-zero virariam itens-fantasma ("0× tradicional adulto") e pagamentos-fantasma. Portanto: a **validação de conservação roda primeiro sobre o conjunto completo** (indexado pelas chaves da original, lados ausentes contam como 0); **depois**, ao montar cada `*Reserva` para `tx.Set`/`tx.Create`, **descartar** `Items` com `quantidade==0`, `ProductItems` com `quantity==0` e `Payments` com `amount==0`. A forma persistida de pagamentos é a agregada-por-método-e-repartida (≤1 entrada por método por lado, e nenhuma com amount 0).

**Pagamentos: conservação por método, não por entrada.** `payments[]` é append-only sem ID (RSV-011/012). A divisão conserva a Σ **por método** (`dinheiro`/`square`/`etransfer`), não as entradas individuais. O backend agrega os dois lados por método e compara à original agregada por método. Os arrays resultantes podem ser a forma agregada-e-repartida (uma entrada por método por lado) — o que simplifica a UI sem violar nenhuma invariante.

**Frontend:** nova rota `/almoco/eventos/[id]/reservas/[reservaId]/dividir` (interface de duas colunas), acionada por um botão **"Dividir"** adicionado à linha de reserva na lista do caixa (Delta: "cada linha ganha uma ação adicional dividir"). O cálculo de `aPagar` por lado em tempo real e a sugestão de pagamentos "encaixa tudo se couber" vivem em helpers puros em `src/lib/split.ts` (unit-testáveis via Vitest), espelhando a lógica do backend. Sem `onSnapshot` — refetch após mutação (AD-024); a confirmação navega de volta à lista.

## Contrato de API

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| POST | `/api/v1/almoco/eventos/{id}/reservas/{reservaId}/divisao` | `SplitReservaPayload` (`left` + `right`, cada um com name/contact/items/productItems/extraCharge/payments) | `200` `SplitReservaResult` (`{ original: Reserva, nova: Reserva }`, ambas com `aPagar` derivado) | Bearer (Firebase ID token) | `roles.almoco` |

**Status codes:**
- `200 OK` — divisão confirmada (cria a nova + atualiza a original).
- `400 Bad Request` — conservação quebrada (Σ item / Σ product / Σ extraCharge / Σ pagamento por método ≠ original), lado sem valor efetivo (RSV-020), nome vazio após trim, contato inválido (não-E.164), quantidade < 0, item `(type,categoria)` ou product `produtoId` ausente na original / fora do conjunto original.
- `403 Forbidden` — sem `roles.almoco`.
- `404 Not Found` — evento ou reserva original inexistente.
- `409 Conflict` — evento fora da janela de edição de 90 dias (`checkEditWindow`).

**Notas de contrato:**
- `reservationsOpen` **não** gateia (operação do dia, não criação por booking) — só `checkEditWindow`.
- Unicidade de nome/contato **não** é checada (RSV-022) — as duas reservas podem coexistir com mesmo nome/contato.
- `productItems` no payload carrega só `produtoId` + `quantity` (igual a `ReservaPayload`); `name`/`price` são copiados do snapshot da **reserva original**, nunca refetchados do doc de produto.
- Sem campo `force` — divisão não dispensa nada por override (conservação é integridade do dado, não gate de capacidade); o único gate é `checkEditWindow`.

## Modelo de dados Firestore

**Sem mudança no schema.** A divisão reusa a subcoleção `eventos/{id}/reservas/{reservaId}` exatamente como está. Os campos já existem (`name`, `contact`, `items`, `productItems`, `extraCharge`, `payments`, `checkedInAt`, `createdAt`, `createdBy`, `updatedAt` — ver `reservaData()`).

- **Coleção nova:** nenhuma.
- **Index secundário:** nenhum (não há nova query ordenada/filtrada; a divisão opera sobre 1 doc por ID + cria 1 doc).
- **`firestore.rules`:** sem mudança — permanece deny-all; a subcoleção é Admin SDK only, o SPA refetcha após mutação (AD-024). Nenhum `onSnapshot` novo.
- **Efeito da divisão nos docs:**
  - Doc original (esquerda): `tx.Set(reservaData(...))` com a alocação esquerda; **preserva** `checkedInAt`, `createdAt`, `createdBy`; `updatedAt = now`.
  - Doc novo (direita): `tx.Create(reservaData(...))` com a alocação direita; `checkedInAt = now`, `createdAt = now`, `createdBy = actorUID`, `updatedAt = now`.
  - Doc do evento (`meatRemaining`/`veganRemaining`) e docs de produto (`remaining`): **intocados** (capacidade/estoque conservados).
- **Audit:** dois docs em `audit` (um por reserva), criados na mesma transação (AD-002): `entityType="reserva"`, ações ex.: `"reserva dividida (original) em evento {id}: {nome}"` e `"reserva criada por divisão em evento {id}: {nome}"`.

## Algoritmos (conservação + sugestão de pagamentos)

### Validação de conservação (backend — autoridade)

Dada a reserva `orig` e o payload `{left, right}`, antes de qualquer escrita:

1. **Itens de prato.** Indexar por chave `(type|categoria)`. Para cada chave presente em `orig`: `left.qty + right.qty == orig.qty`; cada lado `≥ 0`. Nenhuma chave em `left` ou `right` pode estar **fora** do conjunto de `orig` (não se inventa item novo na divisão). Itens com `qty == 0` num lado simplesmente não aparecem nele.
2. **Product items.** Mesma lógica indexada por `produtoId`. `left.q + right.q == orig.q`; `≥ 0`; nenhum `produtoId` fora do conjunto de `orig`. `name`/`price` de cada lado copiados do snapshot de `orig` (não do payload, não do doc de produto).
3. **extraCharge.** `left.extra + right.extra == orig.extra`; cada lado `≥ 0` (centavos).
4. **Pagamentos (por método).** Agregar `orig.payments`, `left.payments`, `right.payments` por método em `map[string]int`. Comparar a **união de todas as chaves** dos três mapas (não só {dinheiro, square, etransfer} hard-coded — R1-W3): para cada método presente em qualquer dos mapas, `Σleft + Σright == Σorig`; cada lado `≥ 0`. (Conserva total e por método; impede fabricar/trocar forma de pagamento. A validação estrutural já rejeitou método fora de `validPaymentMethods`, mas a comparação por união é a rede que garante que nenhum método não-conservado escape mesmo se a lista de métodos válidos crescer.)
5. **Efetividade (RSV-020).** Cada lado precisa de ≥1 item de prato com `qty>0` **OU** ≥1 product item com `q>0` **OU** `extraCharge>0`. Pagamentos **não** contam. Se algum lado falhar → 400.
6. **Nome/contato por lado.** `name` após `TrimSpace` ≠ "" (cada lado). `contact` via `normalizeContact` (E.164 ou vazio). Unicidade **não** checada.

Validações estruturais puras (1-6 sem I/O além de ler `orig`) — as que não dependem de `orig` (ex.: nome vazio, contato inválido, qty negativa) rodam **antes** da transação para teste sem emulator; as de conservação rodam dentro da tx (precisam de `orig`).

### Sugestão de pagamentos "encaixa tudo se couber" (BR-RSV-021)

Computada no **frontend** como sugestão inicial editável (helper puro em `src/lib/split.ts`). O `target` = `aPagar` da reserva **nova** (direita), calculado dos itens já alocados à direita (sem subtrair pagamentos):

```
target = total bruto da nova reserva (itens+produtos+extraCharge da direita, SEM pagamentos)
restanteParaNova = {} por método
Para cada pagamento agregado por método da original (ordem estável dinheiro→square→etransfer):
  se target <= 0:          → fica tudo na original (direita recebe 0 deste método)
  senão se amount <= target: → vai inteiro para a nova; target -= amount
  senão:                    → divide: 'target' vai para a nova, resto fica na original; target = 0
```

A sugestão é só o ponto de partida; o caixa edita o quanto de cada método vai para a direita (`0 ≤ x ≤ Σorig método`), e a esquerda recebe o complemento — conservação por método é mantida **por construção** na UI. O backend revalida (defesa em profundidade).

### Cálculo de `aPagar` em tempo real (frontend)

Helper `computeAPagar(side, evento)` em `src/lib/split.ts` espelha `aPagar()` do backend: `Σ quantidade×preço(categoria)` (preços do evento) + `Σ price×quantity` dos product items (price do snapshot) + `extraCharge` − `Σ payments.amount`. Exibido para cada coluna conforme a alocação muda. É a única duplicação de lógica backend↔frontend, justificada pela exigência de "A pagar em tempo real" (RSV/J14) — documentar no topo de `split.ts` que `aPagar()` do Go é a fonte canônica.

**Precificação por categoria (R1-N1, contra erro do coder):** cada categoria lê seu campo de preço **independente** no evento (AD-028), espelhando `aPagar()` do Go: `adulto→precoAdulto`, `infantil→precoInfantil`, `pote→precoPote`, `takeout-completo→precoTakeoutCompleto`. O peso `0.5` do `infantil` é **só de capacidade** (`categoriaWeight`, BR-ALM-EVT-009) e **não** entra no cálculo de dinheiro — `infantil` **não** é `adulto×0.5` no `aPagar`. Como a capacidade é **conservada** na divisão (Σ itens dos dois lados = original), o peso 0.5 é irrelevante para a matemática monetária da tela de divisão; o frontend não precisa computar capacidade. Tudo em centavos inteiros (sem float no dinheiro).

## Smoke end-to-end (Playwright)

**Aplica?** Sim — adiciona rota nova (`/dividir`), gatilho na lista do caixa e fluxo de mutação multi-passo via browser (AD-023 / testing.md §7: feature de UI com mutação exige smoke que submete e asserta persistência).

**Matriz de acesso por role** (rota nova; o guard é o mesmo do layout `(app)/almoco`):

| Rota | trabalhador (sem `almoco`) | almoco | admin/gestao | sem-role |
|------|----------------------------|--------|--------------|----------|
| `/almoco/eventos/{id}/reservas/{rid}/dividir` | redireciona (sem acesso ao hub almoço) | acessa | acessa (gestão tem visão) | redireciona p/ `/espera` |

O smoke foca o **happy-path do role `almoco`** (consistente com `caixa.test.ts`, que não re-testa a matriz de guard genérica — essa já é coberta por `smoke.test.ts`). Registrar a matriz aqui para o Coder; o teste exercita o caminho de mutação.

**Happy-path crítico de mutação:**
1. Seed (REST `Bearer owner`, isolando a coleção `eventos` inteira — L-003, pois a rota e a lista dependem de seleção): 1 evento dentro da janela ativa + 1 reserva com **2 itens de prato** (ex.: `2× tradicional adulto`) e 1 pagamento parcial (ex.: `dinheiro 1000`).
2. `almoco` navega à lista → clica "Dividir" na linha da reserva → cai em `/dividir`.
3. Aloca `1× adulto` para a direita (esquerda fica com `1×`); confirma que `aPagar` de cada lado atualiza em tempo real; a sugestão de pagamento aparece.
4. Confirma a divisão.
5. **Assert pós-mutação:** volta à lista e **duas** reservas aparecem (a original + a nova); a soma dos `aPagar` confere com a original pré-divisão. (Opcional reforço: a nova reserva exibe badge de check-in ✓, pois `checkedInAt = now`.)

**Seed novo?** Reusa o padrão de seed REST de subcoleção de `caixa.test.ts` (evento + reserva via PATCH com updateMask) e o role `almoco` já semeado em `e2e/users.ts`. Sem role/conta nova. Helper de isolação `clearAllEventos` copiado de `caixa.test.ts`.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `backend/internal/almoco/split_service.go` | `SplitReserva()` (RunTransaction) + helpers de validação de conservação/efetividade; agregação de pagamentos por método |
| `backend/internal/almoco/split_service_test.go` | Unit sem emulator: permissão (`nil` client → 403), nome vazio/contato inválido, conservação quebrada (item/product/extraCharge/pagamento por método), efetividade RSV-020, helpers puros de agregação |
| `backend/internal/almoco/split_integration_test.go` | Integration (emulator, `t.Skip` via `requireEmulator`): divisão feliz, `checkedInAt` (nova=now, original intocada inclusive null), dois audits, evento/produto intocados, produto deletado-depois não quebra |
| `frontend/src/lib/split.ts` | Helpers puros: `computeAPagar(side, evento)`, `aggregatePaymentsByMethod(payments)`, `suggestPaymentSplit(payments, target)`, `isDivisible(reserva)` (usado pela tela de divisão, não pela lista) |
| `frontend/src/lib/split.test.ts` | Vitest dos helpers: aPagar (incl. infantil 0.5 e payments), agregação por método, sugestão "encaixa tudo se couber" (target≤0, amount≤target, amount>target), `isDivisible` (units≥2, units==1+extra, units==0+extra≥2, indivisível) |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/dividir/+page.svelte` | Interface de duas colunas: alocação por quantidade, aPagar em tempo real, sugestão de pagamentos editável, nome/contato por lado, confirmar |
| `frontend/e2e/divisao.test.ts` | Smoke Playwright do happy-path (ver seção Smoke) |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/reserva_types.go` | Adicionar `SplitReservaPayload` (`Left`, `Right SplitSide`), `SplitSide` (Name/Contact/Items/ProductItems/ExtraCharge/Payments), `SplitReservaResult` (`Original`, `Nova *Reserva`) |
| `backend/internal/almoco/reserva_handler.go` | Handler `splitReserva` (decode → `svc.SplitReserva` → 200 JSON) |
| `backend/internal/almoco/handler.go` | Registrar rota `POST /eventos/{id}/reservas/{reservaId}/divisao` no `Router()` |
| `frontend/src/lib/types.ts` | `SplitReservaResult` (`{ original: Reserva; nova: Reserva }`) |
| `frontend/src/lib/api.ts` | `SplitSidePayload`, `SplitReservaPayload` interfaces + método `splitReserva(eventoId, reservaId, payload)` |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | Botão **"Dividir"** na linha de reserva (irmão de check-in/pagamento), navega para `/dividir` |

## Dependências entre passos

- Tipos do backend (`reserva_types.go`) antes do service (usa os structs).
- Service (`split_service.go`) antes do handler (`reserva_handler.go` chama `svc.SplitReserva`).
- Handler antes da rota (`handler.go` referencia `h.splitReserva`).
- Service antes dos testes de service/integration backend.
- Backend completo (rota servindo) antes do smoke e2e (exercita a API real).
- `src/lib/split.ts` antes de `split.test.ts` e antes do `dividir/+page.svelte` (a página importa os helpers).
- `api.ts` + `types.ts` antes do `dividir/+page.svelte` (a página chama `api.splitReserva`).
- Página `dividir` antes do botão "Dividir" na lista (o botão navega para a rota) — embora a navegação só falhe em runtime se a rota não existir, manter a ordem.
- Página + botão antes do smoke e2e.

## Paralelização

- **Trilha backend** (types → service → handler → rota → testes) e **trilha frontend-helpers** (`split.ts` → `split.test.ts`) são independentes e podem rodar concorrentes.
- `split_service_test.go` e `split_integration_test.go` são arquivos distintos → paralelos entre si após o service existir.
- **File locks a respeitar (não paralelizar):**
  - `handler.go` — tocado só pelo passo de rota (1 passo).
  - `reserva_handler.go` — tocado só pelo passo de handler (1 passo).
  - `reserva_types.go` — tocado só pelo passo de tipos (1 passo).
  - `reservas/+page.svelte` (lista) — tocado só pelo passo do botão "Dividir".
  - `api.ts` / `types.ts` — um passo cada.
- O `dividir/+page.svelte` depende de `split.ts` + `api.ts` + `types.ts` → serializar após esses três.
- Smoke e2e é o último (depende de tudo servindo sob `just all`).

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar:

- **R1 — Conservação de pagamentos por método vs por entrada.** O design conserva Σ por método e descarta a granularidade de entradas individuais (append-only sem ID). Confirmar que nenhuma regra futura (estorno, relatório por entrada) depende da identidade da entrada original. O Analyst (Q-PAG) endossa conservação por método; risco baixo, mas registrar.
- **R2 — Reentrância / dupla submissão.** Sem lock otimista (sem `If-Match`/version). Se o caixa clicar "Confirmar" duas vezes, a 2ª divisão operaria sobre a original **já reduzida** → conservação falharia (Σ ≠ original já mutada) e seria rejeitada com 400. Aceitável (a 2ª falha limpa), mas a UI deve desabilitar o botão durante o submit (`submitting`).
- **R3 — `aPagar` em tempo real diverge do backend.** A duplicação de `aPagar` em `split.ts` pode divergir se os preços do evento mudarem entre o load e o submit, ou se a fórmula Go evoluir. Mitigação: o backend recomputa `aPagar` na resposta (autoridade); o frontend é só sugestão visual. Documentar a fonte canônica no topo de `split.ts`.
- **R4 — Reserva indivisível.** Reserva sem substância suficiente para dois lados efetivos não tem divisão válida. **Decisão (revisada 2026-06-08):** a divisibilidade fica **fora da lista** — o botão "Dividir" na linha é simples e sempre navega para a tela de divisão (a lista não computa divisibilidade por reserva). A **tela de divisão** detecta a reserva indivisível e exibe o estado "Indivisível" (banner/mensagem explicando que não há substância para dois lados efetivos), com "Confirmar divisão" desabilitado. A divisibilidade é um helper puro `isDivisible(reserva)` em `src/lib/split.ts`, usado pela tela de divisão:

  ```
  units = Σ items.quantidade + Σ productItems.quantity
  divisible = units >= 2
           || (units == 1 && extraCharge > 0)
           || (units == 0 && extraCharge >= 2)   // extraCharge repartível em dois lados positivos (centavos)
  ```

  Dentro da tela, além do gate de `isDivisible`, "Confirmar divisão" também fica desabilitado até ambos os lados terem valor efetivo (espelho de RSV-020) e durante o submit (R2). O backend rejeita com 400 (RSV-020) como rede de segurança final. `isDivisible` é unit-testado (Vitest).
- **R5 — Float em `aPagar`/centavos.** Tudo em centavos inteiros (sem float); `infantil` afeta só capacidade (peso 0.5, já `float64` no evento) e capacidade **não muda** na divisão. Logo a divisão não introduz aritmética fracionária nova. Confirmar que `computeAPagar` no frontend usa inteiros (centavos), não dólares.
- **R6 — Status code para conservação. RESOLVIDO (2026-06-08).** Conservação/efetividade/nome/contato → **400** (payload inconsistente); `checkEditWindow` → **409** (conflito de estado), consistente com as demais mutações. Impacto da escolha é só interno: o `api.ts` só ramifica em 401; todo outro código mostra a mesma mensagem pt-BR no snackbar. 400 vs 409 importa apenas para correção semântica, asserções de teste e eventual ramificação futura no cliente — nenhuma ramificação nova é necessária agora.
- **R7 — Audit: dois docs numa operação.** Diverge levemente do "1 mutação = 1 audit" usual, mas a operação muda dois docs (original + nova). Dois audits (um por reserva) na mesma tx é o registro fiel. Confirmar contra AD-002/AD-024 (que já admite exceções de granularidade).

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (estende `almoco`, espelha `RegisterPayment`/`UpdateReserva`)
- [x] Contrato de API definido antes de qualquer código (POST `/divisao`, payload `left`+`right`, 200/400/403/404/409)
- [x] Mudança de Firestore identificada — **nenhuma** (reusa subcoleção `reservas`; sem index; rules deny-all)
- [x] Auth + checagem de role antes de I/O incluídas no plano (`requireAlmoco` + validações puras antes da tx)
- [x] Mutação com audit usa transação (lê-decide-escreve) — 2 audits na mesma tx (AD-002)
- [x] CORS não afetado (sem nova origem; método POST já no allowlist)
- [x] Plano de teste cobre service sem emulator (permissão/validação pura), conservação dentro da tx (integration), helpers puros (Go + Vitest)
- [x] Smoke e2e decidido — **aplica**; escopo = matriz de acesso + happy-path de mutação (dividir → confirmar → duas reservas)
- [x] Nenhum passo modifica vários arquivos não relacionados (cada passo = 1 arquivo/1 mudança)
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: guards reativos herdados do layout `(app)/almoco` (`if (browser)` já garantido lá); store subscribe-only; sem `onSnapshot` novo (refetch após mutação)
- [x] pt-BR em todas as mensagens de erro retornadas
