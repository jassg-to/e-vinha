# Architect: reservas-base (Almoço Fraterno)

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Estender o pacote `backend/internal/almoco` (não criar pacote novo): `Reserva` é uma
subentidade de `Evento` e compartilha o `Service`, os helpers (`requireAlmoco`,
`getEventoInTx`, `checkEditWindow`, `snapToEvento`, `toInt`, `editWindowFloor`,
`eventoData`, `produtoData`, `snapToProduto`) e o padrão de subcoleção já estabelecidos
por `Produto` (AD-024). Reusa-se o mesmo `Handler.Router()`, o middleware
`InjectCallerRoles`, e os encoders `writeJSON`/`writeServiceError`.

Os arquivos seguem o sufixo de domínio já adotado para produto: `reserva_types.go`,
`reserva_service.go`, `reserva_handler.go`, `reserva_service_test.go`,
`reserva_integration_test.go`, `reserva_handler_test.go`. Isso mantém o pacote `almoco`
coeso com a granularidade de arquivo do AD-024 (camada handler/service/types do AD-001
preservada — `reserva_types.go` só structs, service dona da regra, handler fino).

**O coração da mordida é o motor de capacidade transacional.** Toda criação/edição/
cancelamento é uma única `RunTransaction` que: lê o evento + a reserva (na edição/cancel)
+ os produtos referenciados + as reservas-irmãs (para unicidade) **antes** de qualquer
escrita; decide (gates de capacidade/estoque/abertura/duplicidade, dispensáveis por
`force`); então escreve a reserva, ajusta `meatRemaining`/`veganRemaining` do evento,
ajusta `remaining` de cada produto tocado, e grava **um** audit `entityType="reserva"` —
tudo atômico (AD-002). A serialização de transação do Firestore resolve a corrida de duas
reservas no último prato (RSV-007/EVT-012/013) sem decremento cego.

Frontend: rotas SvelteKit aninhadas sob o evento — `(app)/almoco/eventos/[id]/reservas/`
(lista), `…/reservas/novo` (formulário de criação, mobile-first do Reservador) e
`…/reservas/[reservaId]` (visão de reserva: editar via PATCH full-array + cancelar com
confirmação). Refetch após mutação (sem `onSnapshot` — AD-024); a infra de listener nasce
na mordida #4. Defesa em profundidade (frontend-svelte §5): a UI do Reservador não expõe
`force`; a visão de reserva (operação de caixa) expõe o forçar com aviso explícito.

## Decisões de design

1. **Subcoleção, sem index secundário, sem mudança em `firestore.rules`** (segue AD-024).
   `eventos/{id}/reservas/{reservaId}`. `ListReservas` faz `GetAll()` + ordena em Go
   (coleção pequena, dezenas por evento). A checagem de unicidade `name`/`contact` também
   é `GetAll()` da subcoleção dentro da transação — nenhuma collection-group query, nenhum
   index composto. `firestore.rules` permanece **deny-all**: o SPA não lê reservas via JS
   SDK (sem `onSnapshot` nesta mordida), só refetch via backend (Admin SDK).

2. **`force bool` é o override unificado** (Q2/Q5/Q8). Parâmetro explícito do corpo da
   requisição — não papel. Um único `force: true` dispensa **todos** os gates dispensáveis:
   capacidade de prato (deixa `meat/veganRemaining` ir negativo), `reservationsOpen=false`
   (só na criação — ver decisão 7), estoque de produto (cria mas aplica **piso em 0 ao
   `remaining`** — não negativo, Opção C; ver decisão 5), e unicidade `name`/`contact`. Validações
   **estruturais** (item vazio, `(type,mode)`
   duplicado, meia-entrada em takeout, `adults/children`, `extraCharge<0`, `quantity<1`,
   `produtoId` duplicado em `productItems[]`) **nunca** são dispensadas — são integridade do
   dado, checadas pré-I/O.

3. **Payloads sem ponteiros — full-array replace** (Q10). `POST` e `PATCH` compartilham a
   mesma forma `ReservaPayload` (o conjunto mutável completo: `name`, `contact`, `items[]`,
   `productItems[]`, `extraCharge`, `force`). Diferente do `UpdateEventoPayload`/`*int`
   (ausente=no-op) e do `RolesPayload`/`json.RawMessage` (AD-003, null-removal): aqui o
   PATCH **substitui** o conjunto inteiro e o servidor calcula o delta. Não há semântica de
   "campo ausente" a distinguir, então campos planos (não-ponteiro) expressam exatamente a
   intenção. É PATCH (não PUT) porque preserva os campos **fora** do conjunto mutável
   (`payments`, `checkedInAt`, `createdAt`, `createdBy`). Divergência documentada em
   comentário no tipo (convenção de spec divergence do CLAUDE.md).
   **Consequência (R1-N2):** como os campos do conjunto mutável são não-ponteiro, omitir
   qualquer um no corpo do PATCH o **zera** (`extraCharge → 0`, `items → []`, etc.). O
   frontend **deve sempre enviar o conjunto mutável completo** reconstruído do estado atual
   da reserva — a visão de detalhe (Passo 17) inicializa o `ReservaItemsEditor` a partir da
   reserva carregada e reenvia tudo. Reforçado nos Passos 16/17.

4. **`productItem` do cliente carrega só `{produtoId, quantity}`** — `name`/`price` são
   **snapshot do servidor** (PRD-008), nunca do corpo (anti-spoofing de preço, espelha
   AD-001 actorUID). Na criação, snapshot do produto atual. Na edição (full-array):
   productItem cujo `produtoId` **já existia** na reserva mantém o snapshot antigo;
   `produtoId` **novo** recebe snapshot no momento da edição. O casamento "permanece vs
   novo" é por `produtoId`.

5. **Gate de estoque de produto rejeita ir-abaixo-de-zero, não só `remaining=0`.** PRD-006
   (`remaining=0`) é o caso particular; a regra geral via normal-path: rejeita se
   `remaining != -1 && remaining - Δquantidade < 0` (consistente com EVT-012/013 de prato).
   `remaining = -1` (ilimitado) nunca é tocado em nenhuma operação (PRD-005/007).
   **`force` dispensa o gate mas aplica PISO EM 0 ao `remaining` de produto — nunca negativo
   (Opção C, decisão do user 2026-06-05).** Ou seja: ao consumir sob `force`,
   `remaining = max(0, remaining - Δquantidade)` para produto `!= -1` (o `max(0, …)` é o piso).
   Diferente da capacidade de prato (`meat/veganRemaining`), que **vai negativa** sob `force`
   (sinaliza excesso; não tem sentinel). O motivo: `remaining = -1` é "ilimitado" — deixar
   produto ir negativo colidiria com o sentinel no caso mais comum (estoque 0, força +1 → `-1`
   aliasaria ilimitado para sempre). O piso em 0 elimina a ambiguidade. **Consequência
   operacional (regra do user):** uma *devolução* (restauração ao cancelar/editar-remover) a um
   produto em `remaining == 0` é entendida como **reembolso de venda a descoberto** —
   reconciliação suave que o Caixa gerencia fisicamente, não estoque físico garantido. A
   restauração é aditiva (`remaining += quantity` para `!= -1`); pode transitoriamente
   superestimar `remaining` de um produto que fora vendido a descoberto, e isso é aceito como o
   "reembolso de venda a descoberto". Contabilidade precisa de venda a descoberto por produto
   (contador dedicado) fica para mordida futura.

6. **Meia-entrada com divisão inteira / floor** (Q6). Preço de criança presencial =
   `precoPresencial / 2` em aritmética inteira Go (`1501 → 750`). `A pagar` é **derivado, não
   persistido** (RSV-009) — calculado no read a partir da tabela de preços do evento. Em
   `Create`/`Update` é calculado com o evento já lido na transação; em `ListReservas`,
   lê-se o evento uma vez e calcula-se por reserva.

7. **`reservationsOpen` gateia só a criação, não a edição.** Decisão de desempate da
   ambiguidade do Analyst ("gates de criação/edição: reservationsOpen" vs EVT-014 literal
   "novas reservas"): **RSV-023** diz que itens podem ser adicionados a uma reserva
   existente "a qualquer momento — antes e depois do check-in", o que exclui edições do
   bloqueio de fechamento. Logo `reservationsOpen=false` rejeita **POST** pela via normal
   (dispensável por `force`); **PATCH** e **DELETE** ignoram `reservationsOpen`. Capacidade
   de prato, estoque e unicidade gateiam tanto POST quanto PATCH. *(Flag para o Critic —
   ver Riscos.)*

8. **Normalização de identidade para unicidade** (Q8.3): `trim + lower + remoção de
   acentos`. Usar `golang.org/x/text/unicode/norm` (NFD) + `runes.Remove(runes.In(unicode.Mn))`
   + `transform` — **já presente no módulo** como dependência indireta (`go.mod` linha 58);
   `go mod tidy` a promove a direta, sem download novo. Cobre qualquer diacrítico Unicode
   ("José Antônio" ≡ "jose antonio") sem tabela manual de pt-BR. `contact` é normalizado
   para E.164 canônico (decisão 11) e comparado literal; `contact` vazio (`""`) é **isento**
   da unicidade (RSV-002 — múltiplos walk-ins sem contato coexistem).

9. **Hard delete no cancelamento** (Q4) — sem campo `status`. `tx.Delete(reservaRef)` +
   restauração de contadores na mesma transação. Histórico fica na coleção `audit`. Na
   restauração de produto: restaura `remaining += quantity` de produto que **ainda existe** e
   **não é ilimitado** (`remaining != -1`); produto deletado depois ou ilimitado (`-1`) é
   ignorado (edge case Q4); a capacidade do evento é **sempre** restaurada.
   *(Como a decisão 5 aplica **piso em 0** ao `remaining` de produto sob `force` (Opção C), o
   produto nunca fica negativo — logo `remaining != -1` e o canônico `remaining ≥ 0` das BRs
   **coincidem**, e o "alias do `-1`" não existe. A R1-B1/R1-N1 anteriores ficam resolvidas
   pela Opção C, não por mudança de gate. Restaurar a um produto em `remaining == 0` é o
   **reembolso de venda a descoberto** da regra do user — ver decisão 5.)*

10. **RSV-015 (trava de cancelamento por check-in) deferida** para a mordida #2.
    `checkedInAt` é sempre `null` nesta mordida, então o gancho não é ativável. Cancelamento
    sai sem a trava; **comentário de divergência temporária** no `DeleteReserva` (padrão
    AGD-009, registrado no Delta.md). `payments[]` nasce vazio e `checkedInAt` nasce `null`
    — ambos persistidos para fixar a forma do documento e evitar migração na #2.

11. **`contact`: opcional, mas E.164 quando preenchido** *(decisão do user 2026-06-05,
    revisa RSV-002)*. Vazio (`""`) continua **aceito** — preserva walk-in sem telefone e o
    edge case de walk-ins anônimos. Se **não-vazio**, deve ser um número internacional
    completo no formato E.164 (`+` + código de país + dígitos). Separação de camadas:
    - **Backend valida e canoniza, não adivinha.** `normalizeContact(s)`: `trim`; se vazio →
      `""`; senão preserva um `+` inicial e remove **todo caractere não-dígito** via
      `strings.Map`/`unicode.IsDigit` (R2-W4 — cobre NBSP ` `, zero-width e separadores
      colados de links de WhatsApp, não só ` -().`), valida `^\+[1-9]\d{7,14}$` → 400 pt-BR
      ("contato inválido: informe o número completo com código do país, ex.: +14165551234");
      devolve a forma canônica (só `+` e dígitos), que é o que se persiste e se compara na
      unicidade. Determinístico e à prova de spoofing — quem chamar a API direto sem `+` leva
      400. Roda no pré-I/O.
    - **UI adivinha o `+DDI` (palpite editável), nunca o backend** (padrão AGD-020). Helper
      puro `guessE164(raw)` em `$lib/phone.ts` preenche/sugere o campo; o usuário vê e corrige
      antes de enviar. Algoritmo:
      1. `trim`; vazio → `""`.
      2. Já começa com `+` → respeita (só remove separadores). 
      3. Só dígitos, **11 dígitos** → `+55` (celular BR; não-ambíguo).
      4. Só dígitos, **10 dígitos**: seja `area` = 3 primeiros dígitos, `d3` = 3º dígito.
         - `area ∈ CA_EXCEPTIONS` → `+1`.
         - senão `d3 ∈ {8,9}` → `+55`.
         - senão → `+1`.
      5. Outro tamanho → devolve como veio (o backend rejeita; o usuário corrige).
      - `CA_EXCEPTIONS` = `{368, 568, 778, 428, 879, 249, 289, 519, 548, 418, 438, 468, 579,
        819, 639, 709}` — os códigos de área canadenses cujo 3º dígito é 8/9 (seriam mal-lidos
        como BR sem a carve-out). `709` (Terra Nova) acrescentado na revisão de 2026-06-05.
        Constante na UI; helper puro, coberto por Vitest.

## Contrato de API

Prefixo montado: `/api/v1/almoco` (já em `main.go: r.Mount("/almoco", …)`). As rotas novas
entram no grupo existente do `Handler.Router()`, sob `InjectCallerRoles`. Nenhuma mudança
em `main.go`.

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| GET | `/almoco/eventos/{id}/reservas` | — | `200` `[]Reserva` (com `aPagar` derivado, ordenadas por `createdAt`) | Bearer | `roles.almoco` presente |
| POST | `/almoco/eventos/{id}/reservas` | `ReservaPayload` | `201` `Reserva` | Bearer | `roles.almoco` presente |
| PATCH | `/almoco/eventos/{id}/reservas/{reservaId}` | `ReservaPayload` (full-array replace) | `200` `Reserva` | Bearer | `roles.almoco` presente |
| DELETE | `/almoco/eventos/{id}/reservas/{reservaId}` | — | `200` `DeleteReservaResult` | Bearer | `roles.almoco` presente |

**`ReservaPayload`** (POST e PATCH — mesma forma):

```jsonc
{
  "name": "Maria Silva",
  "contact": "+5511900000000",      // "" = sem contato; se preenchido, E.164 (decisão 11)
  "items": [
    { "type": "tradicional", "mode": "aqui", "adults": 2, "children": 1, "notes": "" }
  ],
  "productItems": [
    { "produtoId": "abc123", "quantity": 2 }   // name/price snapshot do servidor (PRD-008)
  ],
  "extraCharge": 0,                  // centavos CAD, >= 0
  "force": false                     // override unificado (Caixa)
}
```

**Status codes:**
- `400` validação estrutural (item vazio, `(type,mode)` duplicado RSV-004, meia-entrada em
  takeout RSV-005, `adults=0 && children=0` RSV-003, `children>0` em takeout, `extraCharge<0`,
  `quantity<1`, `produtoId` duplicado em `productItems[]` (R1-W1), `type`/`mode` inválidos,
  `contact` não-vazio fora de E.164 (decisão 11), corpo malformado).
- `403` sem `roles.almoco` (antes de qualquer I/O).
- `404` evento, reserva ou `produtoId` referenciado inexistente.
- `409` gate de capacidade/estoque/abertura/duplicidade pela via normal (sem `force`); ou
  evento fora da janela de 90 dias (BR-ACL-014).

**Enums (valores de wire, ASCII):**
- `type`: `tradicional` | `simples` | `vegana`
- `mode`: `aqui` | `takeout-completa` | `takeout-so-pote`
  *(BR usa `takeout-só-pote`; o wire usa ASCII sem acento — divergência registrada no tipo,
  consistente com `bebida`/`sobremesa` de Produto.)*

**`DeleteReservaResult`:** `{ "reservaId": "...", "eventoId": "..." }`.

## Modelo de dados Firestore

**Nova subcoleção:** `eventos/{eventoId}/reservas/{reservaId}` (auto-id). Sem index
secundário (GetAll + sort em Go). `firestore.rules` **inalterado** (deny-all; Admin SDK
only). `firestore.indexes.json` **inalterado**.

Documento persistido (camelCase no wire e no Firestore):

| Campo | Tipo Firestore | Notas |
|-------|----------------|-------|
| `name` | string | trim no servidor; não-vazio |
| `contact` | string | sempre string; `""` = sem contato (RSV-002); se não-vazio, E.164 canônico (`+`+dígitos, decisão 11); nunca `null` |
| `items` | array<map> | `{type, mode, adults, children, notes}` |
| `productItems` | array<map> | `{produtoId, name, price, quantity}` — `name`/`price` snapshot (PRD-008) |
| `extraCharge` | int | centavos CAD, ≥ 0 |
| `payments` | array | **sempre vazio** nesta mordida (RSV-001; lógica → #2) |
| `checkedInAt` | timestamp \| null | **sempre `null`** nesta mordida (RSV-013; lógica → #2) |
| `createdAt` | timestamp | UTC |
| `createdBy` | string | `actorUID` do middleware (AD-001) |
| `updatedAt` | timestamp | UTC |

`aPagar` **não é persistido** — derivado no read (RSV-009).

**Structs Go (`reserva_types.go`):**

```go
type ReservaItem struct {
    Type     string `json:"type"`     // tradicional|simples|vegana
    Mode     string `json:"mode"`     // aqui|takeout-completa|takeout-so-pote
    Adults   int    `json:"adults"`
    Children int    `json:"children"`
    Notes    string `json:"notes"`
}

type ProductItem struct {
    ProdutoID string `json:"produtoId"`
    Name      string `json:"name"`   // snapshot (PRD-008) — preenchido pelo servidor
    Price     int    `json:"price"`  // snapshot, centavos — preenchido pelo servidor
    Quantity  int    `json:"quantity"`
}

// Payment: forma fixada por RSV-011/012 para estabilidade do documento.
// SEM caminho de mutação nesta mordida (payments[] sempre vazio → lógica na #2).
type Payment struct {
    Method string `json:"method"` // dinheiro|square|etransfer
    Amount int    `json:"amount"` // centavos CAD
}

type Reserva struct {
    ID           string        `json:"id"`
    Name         string        `json:"name"`
    Contact      string        `json:"contact"`
    Items        []ReservaItem `json:"items"`
    ProductItems []ProductItem `json:"productItems"`
    ExtraCharge  int           `json:"extraCharge"`
    Payments     []Payment     `json:"payments"`    // vazio nesta mordida
    CheckedInAt  *time.Time    `json:"checkedInAt"` // null nesta mordida
    APagar       int           `json:"aPagar"`      // derivado, não persistido
    CreatedAt    time.Time     `json:"createdAt"`
    CreatedBy    string        `json:"createdBy"`
    UpdatedAt    time.Time     `json:"updatedAt"`
}

// ReservaItemPayload / ProductItemPayload / ReservaPayload / DeleteReservaResult — ver Contrato.
// ProductItemPayload carrega só {produtoId, quantity}.
```

**Contadores tocados (documentos existentes, em transação):**
- `eventos/{id}.meatRemaining` / `.veganRemaining` — `meatRemaining` agrega `type ∈
  {tradicional, simples}`, `veganRemaining` agrega `type = vegana`, ambos por `Σ(adults +
  children)` (RSV-006/EVT-009). **Podem ir negativos sob `force`** (sem sentinel; negativo
  sinaliza excesso de prato).
- `eventos/{id}/produtos/{produtoId}.remaining` — `-= Δquantidade`, exceto `-1` (ilimitado,
  intocado). Sob `force`, **piso em 0** (`max(0, remaining - Δ)`) — nunca negativo
  (Opção C; preserva o sentinel `-1` = ilimitado). Restauração aditiva; devolução a um produto
  em 0 = reembolso de venda a descoberto.

## Transações (leitura→decisão→escrita)

**Invariante do Firestore Go:** numa `RunTransaction`, **todas as leituras (`tx.Get`,
`tx.Documents`) vêm antes de qualquer escrita** (`tx.Create`/`Set`/`Update`/`Delete`). Os
três fluxos abaixo respeitam essa ordem explicitamente.

### Validação pré-I/O (todos os fluxos de mutação, antes de tocar Firestore)
1. `requireAlmoco(callerRoles)` → 403.
2. Validação estrutural do conjunto desejado (`validateReservaPayload`), **nunca dispensada
   por `force`**:
   - ao menos um item (prato **ou** productItem) — reserva vazia rejeitada (Q7).
   - `extraCharge ≥ 0` (Q3).
   - cada item: `type`/`mode` válidos; `(type,mode)` único na lista (RSV-004); takeout ⇒
     `children = 0` (RSV-005/EVT-023); `adults ≥ 1` exceto se `children > 0` (RSV-003);
     `children ≥ 0`.
   - cada productItem: `quantity ≥ 1`, `produtoId` não-vazio; `produtoId` **único** na lista
     de productItems (R1-W1 — dois itens com o mesmo `produtoId` colidiriam no mapa de delta
     de estoque e perderiam quantidade; integridade do dado, **nunca** dispensável por `force`,
     análogo a RSV-004 `(type,mode)`).
   - `contact`: `normalizeContact` — vazio OK; não-vazio deve canonizar para E.164 ou 400
     (decisão 11). A reserva persiste/compara a forma canônica devolvida.

### CreateReserva (POST)
Pré-I/O acima, então `RunTransaction`:
- **Leituras:** `getEventoInTx` (404) → `checkEditWindow` (409, 90d) → `GetAll` reservas do
  evento (unicidade) → `tx.Get` de cada `produtoId` distinto do payload (404 se algum não
  existe).
- **Decisão:**
  - se `!force`: `reservationsOpen=false` → 409.
  - se `!force`: colisão de `name` normalizado **ou** `contact` não-vazio com alguma reserva
    do evento → 409 (mensagem distingue nome vs contato — a UI precisa avisar, Q8.4).
  - capacidade: `meatΔ`/`veganΔ` = `Σ(adults+children)` por grupo. se `!force` e
    `meatRemaining - meatΔ < 0` (ou vegan) → 409.
  - estoque: para cada produto, se `remaining != -1` e `!force` e `remaining - quantity < 0`
    → 409. Sob `force`, **piso em 0**: o valor escrito é `max(0, remaining - quantity)` (Opção C —
    produto nunca fica negativo). snapshot `name`/`price` do produto lido.
- **Escritas:** `tx.Create(reservaRef, …)` com `payments:[]`, `checkedInAt:nil`,
  `createdAt = updatedAt = now` (R2-W2 — ambos setados na criação, espelha `produtoData`);
  `tx.Update(eventoRef, {meatRemaining, veganRemaining})`; `tx.Update` de cada produto
  com `remaining != -1`; `tx.Create(auditRef, audit.Data(actor, "reserva", reservaID, …))`.
  *(O evento sofre `tx.Update` só de `meat/veganRemaining`; `evento.updatedAt` **não** é
  bumped — R2-N1, intencional: o reservador não "editou" o evento, só consumiu capacidade.)*
- Resposta: `Reserva` com `aPagar` calculado do evento lido.

### UpdateReserva (PATCH full-array replace)
Pré-I/O acima (sobre o conjunto **novo**), então `RunTransaction`:
- **Leituras:** `getEventoInTx` (404) → `checkEditWindow` (409) → `tx.Get(reservaRef)` (404)
  → `GetAll` reservas (unicidade, exclui o próprio id) → `tx.Get` de cada `produtoId`
  distinto da **união** (antigos ∪ novos). A existência de cada produtoId é **classificada**,
  não silenciada (R3-W1, ver bullet de produto).
- **Decisão / delta:**
  - prato: `meatΔ = ΣnovoMeat − ΣantigoMeat` (idem vegan). aplica `meatRemaining -= meatΔ`.
    se `!force` e resultado `< 0` → 409.
  - `reservationsOpen` **não** é checado (decisão 7).
  - unicidade (se `!force`): colisão contra as **outras** reservas → 409.
  - produto: `mapaAntigo[produtoId]→qty`, `mapaNovo[produtoId]→qty`. para cada produtoId na
    união, `Δ = novo − antigo`. **Classificação de existência (R3-W1 — decisão do user
    2026-06-05, "produto deletado no meio do dia deu ruim, não é pra vender"):**
    - `produtoId` **presente no conjunto novo** (`mapaNovo[produtoId] > 0`) e **inexistente**
      → **404** (`"produto não está mais disponível"`). Igual ao `CreateReserva` — não se
      **inclui** produto que sumiu. **Nunca** dispensado por `force` (é existência do dado, não
      capacidade). A UI deve alertar (Passos 16/17).
    - `produtoId` **só no conjunto antigo** (`Δ < 0`, item sendo **removido**) e
      **inexistente/deletado-depois** → **não é erro**: pula-se a restauração dele (edge case
      Q4 — não dá pra restaurar estoque a um doc deletado; senão a reserva ficaria travada). A
      edição prossegue (200).
    - `produtoId` existente com `remaining = -1` (ilimitado) → **não toca** (PRD-005/007).
    - demais (existe e `!= -1`): `remaining -= Δ` (Δ>0 consome, Δ<0 restaura); se `!force` e
      `remaining - Δ < 0` → 409. Sob `force`, **piso em 0** (`remaining = max(0, remaining -
      Δ)`, Opção C — nunca negativo). Δ<0 (item removido) restaura aditivo; a um produto em
      `remaining == 0` que fora vendido a descoberto isso é o **reembolso de venda a
      descoberto** (decisão 5).
  - **snapshot:** productItem com `produtoId` que já existia na reserva mantém `name`/`price`
    antigos; `produtoId` novo recebe snapshot do produto lido agora (decisão 4).
- **Escritas:** `tx.Set(reservaRef, …)` com o conjunto mutável novo, **preservando**
  `payments`/`checkedInAt`/`createdAt`/`createdBy`; `updatedAt = now`. `tx.Update` evento;
  `tx.Update` produtos tocados; **um** `tx.Create` de audit.

### DeleteReserva (DELETE — hard delete + restauração)
`requireAlmoco` pré-I/O, então `RunTransaction`:
- **Leituras:** `getEventoInTx` (404) → `checkEditWindow` (409) → `tx.Get(reservaRef)` (404)
  → `tx.Get` de cada `produtoId` da reserva.
- **Decisão:** restaura capacidade do evento (`meatRemaining += meatΣ`, vegan idem) sempre;
  restaura `remaining += quantity` só de produto que **existe** e **não é ilimitado**
  (`remaining != -1`) (Q4). Como a Opção C aplica piso em 0 aos produtos (decisão 5), `remaining`
  nunca é negativo aqui — restaurar a um produto em `remaining == 0` é o **reembolso de venda a
  descoberto** da regra do user (aditivo, reconciliação suave).
  *(RSV-015 trava de check-in **deferida** — `checkedInAt` sempre null; comentário de
  divergência temporária no método.)*
- **Escritas:** `tx.Delete(reservaRef)`; `tx.Update` evento; `tx.Update` produtos
  restauráveis; `tx.Create` de audit.
- Resposta: `DeleteReservaResult{reservaId, eventoId}`.

### Helpers internos novos (`reserva_service.go`)
- `snapToReserva(snap) *Reserva`, `reservaData(r) map[string]interface{}` (espelham
  `snapToProduto`/`produtoData`; arrays de item/productItem como `[]map[string]interface{}`).
- `capacityDelta(items) (meat, vegan int)`.
- `aPagar(r *Reserva, ev *Evento) int` (tabela EVT-021/022/023; criança presencial
  `precoPresencial/2` floor; subtrai `Σ payments` = 0).
- `normalizeIdentity(s string) string` (trim + lower + NFD strip de `Mn`, via `x/text`).
- `normalizeContact(s string) (string, error)` (E.164 canônico ou 400; vazio OK — decisão 11).
- `validateReservaPayload(p ReservaPayload) error` (inclui unicidade de `produtoId` em
  `productItems[]` — R1-W1).
- Reusa `getEventoInTx`, `checkEditWindow` de `produto_service.go`.

## Smoke end-to-end (Playwright)

**Aplica?** **Sim** — a mordida adiciona rotas SvelteKit novas com formulário e mutação via
UI (criar reserva), exatamente o caso que L-001/AD-023 exigem cobrir. Checks estáticos não
renderizam o form nem disparam o submit.

**Escopo:** smoke de **caminho feliz de mutação** em `frontend/e2e/reservas.test.ts`:
preenche o formulário de nova reserva → submete → asserta que a reserva persistiu (aparece
na lista de reservas do evento). Atenção à coerção `type="number" bind:value` → `number`
(L-001): usar `type="text" inputmode="numeric"` nos campos de `adults`/`children`/`quantity`/
`extraCharge`, mantendo string como nos campos monetários do evento.

- **Matriz de acesso por role** das rotas tocadas (`(app)/almoco/eventos/[id]/reservas/*`):

  | Rota | `almoco` (trabalhador) | `gestao` (almoco:admin) | `sem-role` |
  |------|------------------------|--------------------------|------------|
  | `…/reservas` (lista) | acessa | acessa | redireciona p/ `/` |
  | `…/reservas/novo` | acessa | acessa | redireciona p/ `/` |
  | `…/reservas/[reservaId]` | acessa | acessa | redireciona p/ `/` |

  O guard de role é o do `(app)/almoco/+layout.svelte` já existente (redireciona quem não
  tem `roles.almoco`). O smoke-base de guards por role vive em `smoke.test.ts`; o smoke de
  reservas foca no **happy-path de mutação**, não re-testa o guard genérico.

- **Happy-path crítico:** logado como `almoco`, com um evento semeado (data futura,
  capacidade > 0) → `/almoco/eventos/{id}/reservas/novo` → preenche `name` + um item de
  prato `(tradicional, aqui, adults=2)` → "Criar reserva" → redireciona para a lista →
  a reserva aparece com o nome. Idempotência: limpar `eventos` (e semear o evento de teste
  via REST `Bearer owner`) no `beforeAll`/`afterAll`, padrão de `almoco-eventos.test.ts`.
  Como cada run cria um evento com auto-id fresco, a subcoleção `reservas` nasce vazia — a
  unicidade não colide entre runs.

- **Seed novo?** **Reusa seed existente.** Os roles `almoco`/`gestao`/`sem-role` de
  `frontend/e2e/users.ts` bastam (BR-ACL-005/006: nível único em `roles.almoco`). O evento
  de teste é semeado pelo próprio arquivo de smoke via REST, não em `global-setup.ts`.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `backend/internal/almoco/reserva_types.go` | Structs `Reserva`, `ReservaItem`, `ProductItem`, `Payment`, `ReservaPayload`, `ReservaItemPayload`, `ProductItemPayload`, `DeleteReservaResult` (só tipos, AD-001) |
| `backend/internal/almoco/reserva_service.go` | `ListReservas`, `CreateReserva`, `UpdateReserva`, `DeleteReserva` + helpers (`snapToReserva`, `reservaData`, `capacityDelta`, `aPagar`, `normalizeIdentity`, `validateReservaPayload`) |
| `backend/internal/almoco/reserva_handler.go` | 4 handlers finos (parse → service → encode), métodos de `*Handler` |
| `backend/internal/almoco/reserva_service_test.go` | Unit sem emulator: 403 (sem `roles.almoco`) + validação estrutural (400) dos 4 métodos + `aPagar`/`capacityDelta`/`normalizeIdentity` puros |
| `backend/internal/almoco/reserva_integration_test.go` | Integração (emulator gate via `newTestClient`): criar/editar/cancelar, capacidade decrementa/restaura, override negativo, unicidade, snapshot de produto, estoque |
| `backend/internal/almoco/reserva_handler_test.go` | httptest dos 4 handlers (espelha `produto_handler_test.go`): rotas, status codes, parse de body |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | Lista de reservas do evento + botão "Nova reserva"; cada linha → detalhe; mostra `aPagar` |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte` | Formulário de criação (mobile-first, Reservador); sem `force` exposto |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/+page.svelte` | Visão de reserva: editar (PATCH full-array) + cancelar com confirmação; expõe `force` com aviso (Caixa) |
| `frontend/src/lib/components/ReservaItemsEditor.svelte` | Editor compartilhado de `items[]`/`productItems[]`/`extraCharge` (reusado por novo e detalhe), evita duplicação |
| `frontend/src/lib/phone.ts` | Helper puro `guessE164(raw)` + constante `CA_EXCEPTIONS` (heurística de `+DDI` da decisão 11; palpite editável na UI) |
| `frontend/src/lib/phone.test.ts` | Vitest da heurística: 11 díg→+55; 10 díg 3º=8/9→+55; exceções CA→+1; 3º≠8/9→+1; já-com-`+`→respeita; vazio→"" |
| `frontend/e2e/reservas.test.ts` | Smoke de submit (happy-path de criação + assert de persistência) |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/handler.go` | Adicionar 4 rotas no `Router()` (dentro do grupo `InjectCallerRoles`): `GET/POST /eventos/{id}/reservas`, `PATCH/DELETE /eventos/{id}/reservas/{reservaId}` |
| `backend/go.mod` / `go.sum` | `go mod tidy` promove `golang.org/x/text` de indireta a direta (já no grafo — sem download novo) |
| `frontend/src/lib/types.ts` | Adicionar interfaces `Reserva`, `ReservaItem`, `ProductItem`, `Payment` (espelham os structs Go) |
| `frontend/src/lib/api.ts` | Adicionar `listReservas`/`createReserva`/`updateReserva`/`deleteReserva` + tipos `ReservaPayload`, `ReservaItemPayload`, `ProductItemPayload`; re-exportar tipos novos |
| `frontend/src/routes/(app)/almoco/eventos/[id]/+page.svelte` | Botão/link "Reservas" → `/almoco/eventos/{id}/reservas` (defesa em profundidade: ponto de entrada do fluxo de booking) |
| `backend/internal/almoco/service_integration_test.go` | (Se necessário) reusar/expor helpers de teste (`newTestClient`, `clearCollection`, `roles`, `fullCreate`, `dateOffset`) já presentes — sem duplicar |

**Sem mudança:** `firestore.rules` (deny-all permanece — sem `onSnapshot`), `firestore.indexes.json`
(GetAll + sort em Go), `cmd/server/main.go` (router já montado), `backend/.env.example`
(nenhuma env var nova), workflows de CI/deploy, CORS, região.

## Plano de testes

Segue AD-008 + testing.md §1/§3: **service/handler nunca pulam por emulator offline**;
integração com I/O real fica em `*_integration_test.go` com gate `newTestClient` (já existe
no pacote). Não misturar (testing.md §3 — coverage some silenciosamente).

**Unit sem emulator (`reserva_service_test.go`, `nil` client):**
- 403: cada um dos 4 métodos sem `roles.almoco` retorna antes de qualquer I/O.
- 400 estrutural (retorna antes de I/O): reserva vazia; `(type,mode)` duplicado; takeout com
  `children>0`; `adults=0 && children=0`; `type`/`mode` inválido; `extraCharge<0`;
  `quantity<1`; `contact` não-vazio inválido (sem `+`, dígitos demais). Tanto em
  `CreateReserva` quanto em `UpdateReserva`.
- Funções puras: `capacityDelta` (agrupamento meat/vegan); `aPagar` (presencial adulto+criança
  floor com `precoPresencial` ímpar 1501→750; takeout; productItems × quantity; extraCharge);
  `normalizeIdentity` ("José Antônio" ≡ "jose antonio", trim, casefold); `normalizeContact`
  (vazio→""; `+1 416 555 1234`→`+14165551234`; número com NBSP/zero-width→canônico R2-W4; sem `+`→erro).

**Handler httptest (`reserva_handler_test.go`):** rotas resolvem, parse de body inválido →
400, encode de status (`201`/`200`), `chi.URLParam` de `id`/`reservaId` (espelha
`produto_handler_test.go`).

**Integração com emulator (`reserva_integration_test.go`):**
- Happy path: criar evento → criar reserva com prato + productItem → `meatRemaining`/
  `veganRemaining` decrementam por `Σ(adults+children)`, `produto.remaining` decrementa por
  quantity, audit gravado, `aPagar` correto.
- Editar full-array: delta positivo e negativo de prato e de produto; snapshot preservado
  para produtoId que permanece, novo snapshot para produtoId novo; `payments`/`checkedInAt`
  preservados.
- Cancelar: restaura capacidade sempre + `remaining` de produto existente `≥0`; ignora `-1`;
  hard delete confirmado; produto deletado-depois não quebra a restauração (Q4).
- Gates via normal-path → 409: capacidade negativa, `remaining=0`, `remaining<quantity`,
  `reservationsOpen=false` (só criação), `name`/`contact` duplicado, evento fora de 90d.
- `force=true`: cada gate acima é dispensado; capacidade de prato vai negativa, `remaining` de
  produto fica com **piso em 0** (Opção C — testar que não fica negativo); duplicidade aceita.
- Produto `remaining=-1` nunca é tocado em criar/editar/cancelar.
- Concorrência (se viável no emulator): duas criações no último prato — uma vence.

**Frontend Vitest:** `api.ts` métodos novos (mock de `apiFetch`); `phone.ts` `guessE164`
(tabela completa da decisão 11 — ver `phone.test.ts`); helpers de cálculo/formatação se
extraídos para `$lib`. Threshold 70% em `src/lib/**` (testing.md §6).

**Smoke e2e:** ver seção Smoke — `reservas.test.ts`, `just e2e` sob `just all`.

## Dependências entre passos

Referencia os passos numerados de `tasks.md`.

- Passo 1 (types) bloqueia toda a trilha backend — structs e payloads são a base.
- Passos 2→5 (service: helpers → Create → Update → Delete/List) são sequenciais no mesmo
  arquivo `reserva_service.go` e dependem do Passo 1. `go mod tidy` ocorre no Passo 2 (entra
  o import de `x/text`) antes de compilar.
- Passo 6 (`reserva_handler.go`) depende dos métodos do service (2→5).
- Passo 7 (rotas no `handler.go`) depende do Passo 6.
- Passo 8 (unit tests) depende dos Passos 2→5; Passo 9 (handler tests) do 6/7; Passo 10
  (integração) do service + rotas completos (2→7).
- Passos 11 (`types.ts`) e 12 (`api.ts`) dependem do contrato (fixado no Passo 1/Contrato);
  `api.ts` espelha as rotas do Passo 7. 11 antes de 12 (`api.ts` importa de `types.ts`).
- Passo 13 (`phone.ts` + test) é independente — só depende de nada além de si; pode rodar a
  qualquer momento da trilha frontend.
- Passos 14 (componente) e 15–17 (3 páginas Svelte) dependem do Passo 12 (`api.ts`); 16/17
  também consomem o Passo 13 (`guessE164`) e o Passo 14 (`ReservaItemsEditor`).
- Passo 18 (link em `eventos/[id]`) depende das rotas Svelte existirem (Passos 15–17).
- Passo 19 (Vitest api), Passo 20 (doc BR) independentes da UI.
- Passo 21 (smoke e2e) depende de **tudo** (backend rodando + páginas) — é o último.

## Paralelização

- **Backend e frontend** são trilhas largamente independentes uma vez fixado o contrato
  (Passo 1/Contrato): a trilha Go (2→10) e a trilha SvelteKit (11→19) podem avançar em
  paralelo. O smoke (Passo 21) sincroniza as duas no fim.
- **Locks de arquivo a respeitar (não paralelizar entre si):**
  - `reserva_service.go` é tocado pelos Passos 2→5 — **sequenciais** (mesmo arquivo), não
    concorrentes entre si.
  - `handler.go` (Passo 7, modificação) e `reserva_handler.go` (Passo 6, criação) são
    arquivos distintos → mas Passo 7 depende logicamente do 6.
  - `types.ts` (Passo 11) e `api.ts` (Passo 12) são arquivos distintos; `api.ts` importa de
    `types.ts` → 11 antes de 12.
  - `phone.ts` (Passo 13), `ReservaItemsEditor.svelte` (Passo 14) e as 3 páginas (Passos
    15–17) são arquivos distintos → paralelizáveis entre si após `api.ts` + `phone.ts`.
- **Não paralelizar** os testes de integração (Passo 10) com a escrita do service (2→5) —
  mesmo alvo lógico.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar:

1. **`reservationsOpen` gateia edição? (decisão 7)** — Resolvi por "só criação", apoiado em
   RSV-023 ("a qualquer momento") e na letra de EVT-014 ("novas reservas"), contra a frase
   do Analyst "gates de criação/edição: reservationsOpen". **Ponto mais ambíguo da mordida.**
   Se a dona do domínio quiser que fechar reservas trave também a edição (exceto `force`),
   é uma linha no PATCH. Critic deve confirmar a leitura.

2. **Gate de estoque rejeita ir-abaixo-de-zero, não só `remaining=0` (decisão 5)** —
   extrapola PRD-006 (que fala literal de `remaining=0`) por simetria com EVT-012/013.
   Cenário `remaining=3, quantity=5` sem `force`: rejeito. *(Resolvido no harden: a via normal
   rejeita ir-abaixo-de-zero; sob `force` aplica piso em 0 — Opção C, decisão do user 2026-06-05.
   Ver decisão 5 e Riscos #10.)*

3. **Reads-before-writes na transação de edição** — a união (antigos ∪ novos) de produtos
   mais o `GetAll` de reservas para unicidade é um volume de leitura não-trivial dentro da
   tx. Em escala JASSG (dezenas) é trivial, mas o Coder precisa coletar **todas** as leituras
   antes da primeira escrita ou o Firestore Go falha em runtime. Risco de implementação, não
   de design.

4. **Snapshot por `produtoId` na edição (decisão 4)** — se o mesmo produto aparecer com
   quantidade alterada, mantém preço antigo (não re-snapshota). Correto para auditoria
   histórica (PRD-008), mas significa que mudar a quantidade de um item não atualiza seu
   preço-snapshot mesmo se o produto encareceu. É o comportamento pretendido pelo Analyst;
   confirmar.

5. **`Payment` definido sem caminho de mutação** — modelei o struct (RSV-011/012) só para
   estabilizar a forma do documento e evitar migração na #2. Risco de over-design leve;
   alternativa é `payments []any` vazio. Mantenho o struct tipado por clareza no frontend.

6. **`aPagar` derivado em `ListReservas`** — exige ler o evento uma vez por chamada de lista.
   OK (1 read + GetAll). Sem index. Confirmar que derivar no servidor (vs no cliente) é a
   escolha certa — escolhi servidor para reaproveitar a tabela de preços já lida e manter o
   cálculo único (futuras mordidas de caixa/folha consomem o mesmo `aPagar`).

7. **Idempotência do smoke com subcoleções órfãs** — limpar só `eventos` deixa subcoleções
   `reservas` órfãs sob ids antigos no emulator. Inócuo (unicidade é por-evento, id fresco a
   cada run), mas acumula. Aceitável para smoke; Critic decide se vale limpar reservas também.

8. **Divergência RSV-015 deferida** — cancelamento sem trava de check-in. Documentado em
   comentário (Delta.md) e na decisão 10. Garantir que o comentário entre no código (padrão
   AGD-009).

10. **Sentinel `-1` sob `force` — RESOLVIDO (Opção C, decisão do user 2026-06-05).** `remaining
    = -1` significa "ilimitado" (PRD-005/007). Se o override deixasse `remaining` ir negativo,
    vender a descoberto até **exatamente** `-1` (ex.: `remaining=0`, `quantity=1`, `force=true`)
    produziria um valor indistinguível de ilimitado — bug silencioso no caso mais comum. **A
    dona do domínio resolveu aplicando piso em 0 ao `remaining` de produto sob `force`** (nunca
    negativo; decisão 5). Assim o sentinel `-1` fica reservado só para "ilimitado", `remaining !=
    -1` e `remaining ≥ 0` coincidem, e o alias desaparece. Capacidade de prato (`meat/veganRemaining`)
    **continua** indo negativa sob `force` (sinaliza excesso; sem sentinel, sem risco). Regra do
    user para a devolução em `remaining == 0`: entendida como **reembolso de venda a descoberto**
    (reconciliação suave — ver decisão 5/9).

11. **`produtoId` duplicado em `productItems[]` agora rejeitado (R1-W1)** — adicionada validação
    estrutural de unicidade de `produtoId` na lista (o delta de estoque é mapeado por `produtoId`;
    duplicatas perderiam quantidade). Confirmar que a UI (`ReservaItemsEditor`) impede ou
    consolida linhas com o mesmo produto antes do submit, para o usuário não receber 400 opaco.

12. **`contact` E.164 revisa RSV-002 (decisão do user 2026-06-05)** — a regra canônica
   `BR-ALM-RSV-002` em [docs/business-rules/almoco-fraterno/reservas.md](docs/business-rules/almoco-fraterno/reservas.md)
   hoje só diz "string, vazio = sem contato". A nova exigência (não-vazio ⇒ E.164) é um
   **acréscimo de regra de negócio**, não só design. Vazio segue isento (compatível). O
   Critic deve confirmar e a atualização de `reservas.md` (+ nota no Analyst/Delta) deve
   entrar como passo de doc na implementação. A heurística de país é UI-only (AGD-020), não
   vira regra de API.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (estende `almoco`, reusa helpers; AD-001/AD-024)
- [x] Contrato de API definido antes de qualquer código (4 rotas, payload, status codes, enums)
- [x] Mudança de Firestore identificada (subcoleção nova `reservas`; sem index; rules deny-all inalterado)
- [x] Auth + checagem de role antes de I/O incluídas no plano (`requireAlmoco` pré-I/O → 403)
- [x] Mutação com audit usa transação, não duas escritas (uma `RunTransaction` por mutação, um audit; AD-002)
- [x] CORS considerado — sem mudança de origin
- [x] Plano de teste cobre service (sem emulator: 403 + validação + puros), handler (httptest), integração (emulator gate)
- [x] Smoke e2e decidido explicitamente (aplica + escopo: happy-path de criação + matriz de role + reusa seed)
- [x] Nenhum passo modifica vários arquivos não relacionados (granularidade por arquivo de domínio)
- [x] Oportunidades de paralelização e file locks declarados (trilha BE × FE; locks em `handler.go`/`api.ts`)
- [x] Frontend: guards reativos com `if (browser)` (herdado do `(app)/almoco/+layout`); store subscribe-only; sem `bind:value` `type="number"` (L-001)
- [x] pt-BR em mensagens de erro retornadas (todas as `HTTPError.Message`)
- [x] Atomicidade leitura→decisão→escrita: todas as leituras antes das escritas em cada tx (invariante Firestore Go documentada)
- [x] Override `force` unificado; validações estruturais nunca dispensadas
- [x] Divergências documentadas para o código (enum ASCII de `mode`; PATCH full-array sem ponteiro; RSV-015 deferida)
