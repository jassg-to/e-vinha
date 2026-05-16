# Reservas — Almoço Fraterno

Prefixo: `BR-ALM-RSV`

---

## Estrutura

**BR-ALM-RSV-001** — Uma reserva é composta por:
- `name` — nome do convidado
- `contact` — telefone ou string vazia (nunca `null`)
- `items[]` — lista de itens de prato
- `product_items[]` — lista de bebidas e sobremesas adicionadas
- `extra_charge` — acréscimo avulso opcional (ex.: marmita de sobra vendida mais barata)
- `payments[]` — lista de pagamentos registrados
- `checked_in_at` — timestamp de chegada física, ou `null`

**BR-ALM-RSV-002** — O campo `contact` é sempre string. String vazia representa ausência de contato — `null` nunca é usado. Reservas walk-in criadas na porta NÃO exigem número de contato. Se preenchido, o valor DEVE estar em formato E.164 completo (ex.: `+14165551234`). O backend valida e canoniza o número; a UI oferece uma heurística de país para facilitar a digitação (UI-only, resultado editável pelo usuário antes do envio).

---

## Itens de Prato

**BR-ALM-RSV-003** — Cada item de prato é definido por `(type, categoria, quantidade, notes)`:

| Campo | Valores possíveis |
|---|---|
| `type` | `tradicional \| simples \| vegana` |
| `categoria` | `adulto \| infantil \| pote \| takeout-completo` |
| `quantidade` | ≥ 1 |
| `notes` | String opcional |

**BR-ALM-RSV-004** — A combinação `(type, categoria)` é única dentro da lista de itens de uma reserva. A API rejeita reservas com itens duplicados de mesmo `(type, categoria)`.

**BR-ALM-RSV-005** — _(removida — regra absorvida pela estrutura)_ A separação presencial/takeout é estrutural: as categorias `{adulto, infantil}` são dine-in por definição; `{pote, takeout-completo}` são takeout. Não existe categoria de infantil em takeout — não é uma validação, é o modelo.

---

## Capacidade

**BR-ALM-RSV-006** — Ao criar ou editar uma reserva, `meat_remaining` e `vegan_remaining` do evento são atualizados dentro de uma transação Firestore:
- `meat_remaining` é decrementado por `Σ quantidade × peso(categoria)` dos itens com `type ∈ {tradicional, simples}`
- `vegan_remaining` é decrementado por `Σ quantidade × peso(categoria)` dos itens com `type = vegana`
- `peso(categoria)`: `infantil → 0.5`, demais categorias `→ 1.0`
- Os valores são `float64` — uma reserva com só `infantil` produz delta 0.5 por prato

**BR-ALM-RSV-007** — A API rejeita reservas que fariam `meat_remaining` ou `vegan_remaining` ir abaixo de zero, com exceção do override pelo caixa.

**BR-ALM-RSV-008** — O caixa PODE forçar a criação ou edição de uma reserva mesmo com `remaining = 0` (override via campo `force`). Sob override:
- A capacidade de prato (`meat_remaining` / `vegan_remaining`) vai negativa — o valor sinaliza o excesso visualmente na tabela.
- O `remaining` de **produto** fica com **piso em 0**: nunca vai negativo. O valor `-1` é reservado exclusivamente para produtos ilimitados (Opção C, decisão 2026-06-05).
- Vender produto com `remaining = 0` via `force` constitui uma **venda a descoberto**: ao cancelar essa reserva, o `remaining` do produto sobe de 0 para `+quantity` (reembolso de venda a descoberto — ver BR-ALM-RSV-017).
- A UI exibe aviso antes da confirmação.

---

## Cálculo do A Pagar

**BR-ALM-RSV-009** — _(revisado 2026-06-07)_ O A pagar de uma reserva é calculado como:

```
A pagar = Σ (preço dos itens de prato por categoria)
        + Σ (product_item.price × product_item.quantity)
        + extra_charge
        − Σ (valores dos pagamentos registrados)
```

Preço por item de prato, conforme categoria (cada categoria usa seu campo homônimo no evento — AD-028):

| Categoria | Preço unitário |
|---|---|
| `adulto` | `quantidade × evento.precoAdulto` |
| `infantil` | `quantidade × evento.precoInfantil` (independente, sem floor) |
| `pote` | `quantidade × evento.precoPote` |
| `takeout-completo` | `quantidade × evento.precoTakeoutCompleto` |

`precoInfantil` é configurado explicitamente pelo coordenador no evento — não é derivado de `precoAdulto` (AD-028). Não existe floor, divisão inteira ou qualquer vínculo numérico entre infantil e adulto.

**BR-ALM-RSV-010** — O A pagar pode ser quitado em múltiplos eventos de pagamento ao longo do dia. Convidados que pagam mais que o A pagar fazem doação implícita — o excesso flui para o caixa naturalmente, sem campo especial.

---

## Pagamentos

**BR-ALM-RSV-011** — Métodos de pagamento aceitos: `dinheiro`, `square`, `etransfer`.

**BR-ALM-RSV-012** — Múltiplos pagamentos por reserva são suportados. Um mesmo evento de pagamento PODE registrar valores em mais de um método (ex.: parte em dinheiro, parte em Square).

---

## Check-in

**BR-ALM-RSV-013** — `checked_in_at: timestamp | null` representa a chegada física do convidado. `null` indica que o convidado ainda não chegou.

**BR-ALM-RSV-014** — O check-in PODE ser desfeito — limpa `checked_in_at` para `null`.

**BR-ALM-RSV-015** — Reservas com check-in feito NÃO PODEM ser canceladas. O botão de cancelamento NÃO é exibido para essas reservas.

**BR-ALM-RSV-016** — `checked_in_at` é o sinal que a visão da cozinha usa para calcular pratos "não chegaram". Reservas cujos itens são todos de categorias takeout (`pote`, `takeout-completo`) contribuem 0 para esse contador.

---

## Cancelamento

**BR-ALM-RSV-017** — Ao cancelar uma reserva, a API restaura em transação:
- `meat_remaining` e `vegan_remaining` do evento pelo delta float64 (`Σ quantidade × peso(categoria)`) dos itens cancelados
- Em modo dia (`tradicionalWalkinRemaining != null`): as pools de walk-in do tipo correspondente são restauradas pelo mesmo delta dine-in (`+= Σ quantidade × peso(categoria)`) na **mesma transação** — ver BR-ALM-EVT-018/019.
- `remaining` de cada produto com `remaining ≥ 0` que estava em `product_items` (incrementado em `quantity`)
- Produtos com `remaining = -1` (ilimitado) não são alterados

O gate `remaining ≥ 0` permanece correto: sob Opção C, produto nunca é negativo, portanto `≥ 0` é equivalente a `!= -1`. A restauração é **aditiva** — um produto em `remaining = 0` que foi vendido a descoberto via `force` sobe para `+quantity` ao cancelar (reembolso de venda a descoberto). Produtos cujo doc foi deletado após a reserva ter sido criada: a restauração é pulada sem erro — a edição prossegue normalmente.

**BR-ALM-RSV-018** — Cancelamento DEVE exibir diálogo de confirmação antes de prosseguir.

---

## Divisão de Reserva

**BR-ALM-RSV-019** — Uma reserva PODE ser dividida em duas pelo caixa durante o check-in, para acomodar um grupo que chega em ondas separadas.

**BR-ALM-RSV-020** — A divisão usa uma interface de duas colunas. O usuário escolhe explicitamente o que vai para cada lado: `items`, `product_items` e `extra_charge`. A divisão é **por quantidade**: cada item de prato `(type, categoria)` e cada `product_item` tem sua quantidade repartida entre os dois lados (soma das duas metades = quantidade original; cada metade ≥ 0), e `extra_charge` é repartido em centavos (soma = original; cada lado ≥ 0). A capacidade do evento (`meat_remaining`/`vegan_remaining`) e o estoque de produto (`remaining`) são **conservados** — a divisão só reatribui itens entre as duas reservas, sem novo decremento nem incremento. Cada lado DEVE ter ao menos um valor efetivo não-zero — um item de prato com quantidade > 0, OU um `product_item` com quantidade > 0, OU `extra_charge > 0` — divisão que deixe um lado sem nenhum valor efetivo é rejeitada (pagamentos sozinhos não tornam um lado efetivo).

**BR-ALM-RSV-021** — Os pagamentos existentes são distribuídos automaticamente para a nova reserva pela regra "encaixa tudo se couber", apresentada como sugestão editável:

```
target = valor_total_da_nova_reserva

Para cada pagamento da reserva original, em ordem:
  se target ≤ 0:
    → pagamento permanece na reserva original
  senão se payment.amount ≤ target:
    → pagamento vai inteiro para a nova reserva; target -= payment.amount
  senão:
    → pagamento é dividido: target vai para a nova reserva,
      o restante fica na original; target = 0
```

A sugestão é editável pelo caixa, mas os pagamentos são **conservados**: a soma dos `amount` dos dois lados — total e por método (`dinheiro`/`square`/`etransfer`) — DEVE permanecer igual à da reserva original. A divisão não cria, destrói nem troca a forma de pagamento real.

**BR-ALM-RSV-022** — `checked_in_at` da nova reserva é definido como o timestamp do momento da divisão; a reserva original mantém o seu `checked_in_at` **inalterado** (inclusive `null`). Nome e contato de cada lado são pré-preenchidos com os valores originais e PODEM ser editados pelo caixa durante a divisão. A checagem de unicidade de nome/contato não se aplica à divisão (as duas reservas podem coexistir com o mesmo nome/contato).

> **Contexto:** BR-ALM-RSV-019..022 descrevem a divisão **pelo caixa durante o check-in** (a divisão É o check-in da onda que chega), fluxo da tela de caixa, acionado pelo botão "Dividir" de cada linha (`?de=caixa`, `checkInNova:true`). Para a divisão acionada fora desse fluxo, ver BR-ALM-RSV-026.

**BR-ALM-RSV-026** — A divisão acionada **fora do fluxo de caixa** (na tela de reserva, contexto de planejamento) é uma operação **estrutural**: ela reparte itens/produtos/`extra_charge`/pagamentos entre as duas reservas, mas **não gera nem altera check-in**. A nova reserva **herda o `checked_in_at` da original** (inclusive `null`) e a original mantém o seu inalterado — se a original não tinha check-in, nenhum dos dois lados passa a ter; se já estava com check-in, ambos ficam com o mesmo timestamp. Esta regra é o contraponto de BR-ALM-RSV-022 (que permanece válida para o fluxo do caixa); a conservação (BR-ALM-RSV-020/021) e a edição de nome/contato sem checagem de unicidade aplicam-se igualmente.

---

## Adição e Remoção de Itens

**BR-ALM-RSV-023** — Itens de prato, product items e acréscimos avulsos PODEM ser adicionados a qualquer reserva existente a qualquer momento — antes e depois do check-in.

**BR-ALM-RSV-024** — Ao adicionar um item de prato a uma reserva existente, `meat_remaining` ou `vegan_remaining` é decrementado em transação. Em modo dia, a pool de walk-in do tipo correspondente é decrementada pelo delta dine-in na mesma transação (BR-ALM-EVT-018). Se a capacidade estiver esgotada, a UI exibe aviso; na visão de caixa, DEVE oferecer opção de forçar a adição.

**BR-ALM-RSV-025** — Ao remover um item de prato, `meat_remaining` ou `vegan_remaining` é restaurado em transação conforme o tipo. Em modo dia, a pool de walk-in do tipo correspondente é restaurada pelo delta dine-in na mesma transação (BR-ALM-EVT-018).

**BR-ALM-RSV-026** — Ao remover um product item de um produto com `remaining ≥ 0`, o `remaining` do produto é incrementado em `quantity` em transação. Produtos com `remaining = -1` (ilimitado) não são alterados. A restauração é **aditiva**: um produto em `remaining = 0` que foi vendido a descoberto via `force` sobe para `+quantity` ao ser removido da reserva (reembolso de venda a descoberto). Se o doc do produto foi deletado após a reserva, a restauração é pulada sem erro — a edição prossegue normalmente (200).
