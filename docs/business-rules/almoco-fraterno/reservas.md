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
- `checked_in_at` — timestamp da entrega do pedido (chegada presencial ou retirada de take-out — BR-ALM-RSV-013), ou `null`
- `pessoa_id` — vínculo **obrigatório** com o catálogo de Pessoas desde a P11 (`vinculo-editavel-almoco-obrigatorio`) — ver BR-ALM-RSV-027
- `anotacao` — texto livre opcional da reserva inteira (até 500 caracteres); ausente = `""` — ver BR-ALM-RSV-031

**BR-ALM-RSV-002** — O campo `contact` é sempre string. String vazia representa ausência de contato — `null` nunca é usado. Reservas walk-in criadas na porta NÃO exigem número de **telefone** — isso não se confunde com exigir uma `Pessoa` (BR-ALM-RSV-027): o vínculo é obrigatório mesmo quando o telefone dessa `Pessoa` fica em branco. Se preenchido, o valor DEVE estar em formato E.164 completo (ex.: `+14165551234`). O backend valida e canoniza o número; a UI oferece uma heurística de país para facilitar a digitação (UI-only, resultado editável pelo usuário antes do envio).

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** O walk-in registrado pelo Caixa pode nascer **sem pessoa**: a reserva anônima grava `anonimo: true` e `pessoaId: ""` (invariante `anonimo ⇒ pessoaId == ""`; ausente = `false`). A Nova reserva e o importador continuam exigindo pessoa. Anônima e órfã legada (`pessoaId ""` com `anonimo` falso) são coisas diferentes e não se confundem.

---

## Itens de Prato

**BR-ALM-RSV-003** — Cada item de prato é definido por `(type, categoria, quantidade)`. _(2026-11-28, `reservas-anotacao-vagas`: o campo `notes` por item saiu, substituído pela anotação da reserva — BR-ALM-RSV-031. Documento antigo com `items[].notes` é lido sem erro, o campo é ignorado e a próxima gravação não o reescreve.)_

| Campo | Valores possíveis |
|---|---|
| `type` | `tradicional \| simples \| vegana` |
| `categoria` | `adulto \| infantil \| pote \| takeout-completo` |
| `quantidade` | ≥ 1 |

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

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** O gate de capacidade depende da **fase**: só no período de reservas (`date > hoje`, fuso de Toronto), fora do Caixa, vale o gate de 2 grupos (carne, vegana), e só pede confirmação quando a operação **aumenta** o grupo (`Δ > 0`). Do dia do evento em diante o gate é o de 3 tipos de vaga (BR-ALM-EVT-019). Ver BR-ALM-EVT-012/013 e o §Esquema de contadores (AD-080).

**BR-ALM-RSV-008** — O caixa PODE forçar a criação ou edição de uma reserva mesmo com `remaining = 0` (override via campo `force`). Sob override:

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** O `force` continua dispensando todo gate. O 409 do gate de 3 tipos traz `estouros` estruturados (`vaga`, `estoque`, `pessoa-duplicada`) e uma só confirmação lista tudo; qualquer outro 409 (ex.: janela de 90 dias) não é confirmável. O produto continua com piso em 0 sob `force`.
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

**BR-ALM-RSV-013** _(revisado 2026-09-04)_ — `checked_in_at: timestamp | null` representa a entrega do pedido ao convidado — chegada presencial para comer no salão, ou retirada da encomenda de take-out no balcão. `null` indica que o pedido ainda não foi entregue.

_(Antes desta revisão, a redação restringia o significado à presença do convidado no salão — erro de planejamento corrigido a pedido da dona do domínio, `caixa-checkin-takeout`/AD-050. O caixa passou a registrar check-in também para retiradas de take-out; o campo é o mesmo, o formato é o mesmo, só o significado ampliou.)_

**BR-ALM-RSV-014** — O check-in PODE ser desfeito — limpa `checked_in_at` para `null`.

**BR-ALM-RSV-015** — Reservas com check-in feito NÃO PODEM ser canceladas. O botão de cancelamento NÃO é exibido para essas reservas.

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** **REVOGADA em 2026-12-04 (lancamento-almoco, AD-080).** Motivo: a operadora precisa poder remover uma reserva já com check-in (ex.: pessoa que saiu, lançamento errado). Hoje a remoção é sempre permitida; a UI avisa do check-in e dos pagamentos na confirmação, e o audit registra `"; tinha check-in"` e os pagamentos removidos. Texto antigo preservado acima: "Reservas com check-in feito NÃO PODEM ser canceladas. O botão de cancelamento NÃO é exibido para essas reservas."

**BR-ALM-RSV-016** _(revisado 2026-09-04)_ — `checked_in_at` é o sinal que a visão da cozinha usa para calcular pratos "não chegaram". Reservas cujos itens são todos de categorias takeout (`pote`, `takeout-completo`) contribuem 0 para esse contador — a cozinha mede demanda de panela, e take-out não ocupa panela. Isso é sobre o contador da cozinha, não sobre o check-in em si: toda reserva, dine-in ou take-out, tem check-in acionável no caixa (BR-ALM-CXA-005). A invisibilidade do take-out para a cozinha é **por desenho** (a cozinha não precisa desse dado), não por ausência de check-in.

_(Antes desta revisão, este item também enunciava que, por contribuir 0 para o contador da cozinha, reservas só-takeout não tinham check-in na tela de caixa — inferência que caiu. O que contribui 0 para a cozinha permanece verdadeiro; o que não tinha check-in nunca deveria ter sido a conclusão. Erro de planejamento corrigido a pedido da dona do domínio, `caixa-checkin-takeout`/AD-050.)_

---

## Cancelamento

**BR-ALM-RSV-017** — Ao cancelar uma reserva, a API restaura em transação:

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** Vocabulário: "remover" (não "cancelar"). Com check-in, a remoção em modo dia devolve o peso dine-in à vaga de walk-in. O audit é `"reserva removida em evento X: <nome | walk-in anônimo>"` mais, quando houver, `"; tinha check-in"` e `"; pagamentos removidos: total N centavos (dinheiro A, …)"`, na mesma transação.
- `meat_remaining` e `vegan_remaining` do evento pelo delta float64 (`Σ quantidade × peso(categoria)`) dos itens cancelados
- Em modo dia (`tradicionalWalkinRemaining != null`): as pools de walk-in do tipo correspondente são restauradas pelo mesmo delta dine-in (`+= Σ quantidade × peso(categoria)`) na **mesma transação** — ver BR-ALM-EVT-018/019.
- `remaining` de cada produto com `remaining ≥ 0` que estava em `product_items` (incrementado em `quantity`)
- Produtos com `remaining = -1` (ilimitado) não são alterados

O gate `remaining ≥ 0` permanece correto: sob Opção C, produto nunca é negativo, portanto `≥ 0` é equivalente a `!= -1`. A restauração é **aditiva** — um produto em `remaining = 0` que foi vendido a descoberto via `force` sobe para `+quantity` ao cancelar (reembolso de venda a descoberto). Produtos cujo doc foi deletado após a reserva ter sido criada: a restauração é pulada sem erro — a edição prossegue normalmente.

**BR-ALM-RSV-018** — Cancelamento DEVE exibir diálogo de confirmação antes de prosseguir.

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** A confirmação de remoção lista **avisos**: check-in feito ("a pessoa pode já estar no salão") e pagamentos que deixam de aparecer no Relatório financeiro e na conta do fundo (Σ dinheiro). Mesmo componente no Caixa e em Reservas.

---

## Divisão de Reserva

**BR-ALM-RSV-019** — Uma reserva PODE ser dividida em duas pelo caixa durante o check-in, para acomodar um grupo que chega em ondas separadas.

**BR-ALM-RSV-020** — A divisão usa uma interface de duas colunas. O usuário escolhe explicitamente o que vai para cada lado: `items`, `product_items` e `extra_charge`. A divisão é **por quantidade**: cada item de prato `(type, categoria)` e cada `product_item` tem sua quantidade repartida entre os dois lados (soma das duas metades = quantidade original; cada metade ≥ 0), e `extra_charge` é repartido em centavos (soma = original; cada lado ≥ 0). A capacidade do evento (`meat_remaining`/`vegan_remaining`) e o estoque de produto (`remaining`) são **conservados** — a divisão só reatribui itens entre as duas reservas, sem novo decremento nem incremento. Cada lado DEVE ter ao menos um valor efetivo não-zero — um item de prato com quantidade > 0, OU um `product_item` com quantidade > 0, OU `extra_charge > 0` — divisão que deixe um lado sem nenhum valor efetivo é rejeitada (pagamentos sozinhos não tornam um lado efetivo).

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** A divisão de reserva **anônima** aceita lado sem pessoa (nasce anônimo); lado com pessoa vincula. Pelo Caixa a ordem das colunas é "Agora" (a nova) à esquerda e "Depois" (a original) à direita; fora do Caixa continua "Original" / "Nova". O payload da API não muda.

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

**BR-ALM-RSV-022** — `checked_in_at` da nova reserva é definido como o timestamp do momento da divisão; a reserva original mantém o seu `checked_in_at` **inalterado** (inclusive `null`). `pessoa_id` de cada lado é herdado do original quando ausente/vazio no payload, e PODE ser trocado independentemente pelo caixa durante a divisão via `PessoaPicker` (BR-ALM-RSV-027).
>
> **Nota (vinculo-editavel-almoco-obrigatorio, P11):** nome/contato saíram da reserva — a identidade de cada lado é derivada por join com a `Pessoa` vinculada, não mais um snapshot editável por lado.

> **Contexto:** BR-ALM-RSV-019..022 descrevem a divisão **pelo caixa durante o check-in** (a divisão É o check-in da onda que chega), fluxo da tela de caixa, acionado pelo botão "Dividir" de cada linha (`?de=caixa`, `checkInNova:true`). Para a divisão acionada fora desse fluxo, ver BR-ALM-RSV-026.

**BR-ALM-RSV-026** — A divisão acionada **fora do fluxo de caixa** (na tela de reserva, contexto de planejamento) é uma operação **estrutural**: ela reparte itens/produtos/`extra_charge`/pagamentos entre as duas reservas, mas **não gera nem altera check-in**. A nova reserva **herda o `checked_in_at` da original** (inclusive `null`) e a original mantém o seu inalterado — se a original não tinha check-in, nenhum dos dois lados passa a ter; se já estava com check-in, ambos ficam com o mesmo timestamp. Esta regra é o contraponto de BR-ALM-RSV-022 (que permanece válida para o fluxo do caixa); a conservação (BR-ALM-RSV-020/021) e a herança/troca independente de `pessoa_id` por lado (BR-ALM-RSV-027) aplicam-se igualmente.
>
> **Nota (catalogo-pessoas-almoco, 2026-07-25):** este ID colide com a regra de restauração de `remaining` de product item abaixo (também numerada BR-ALM-RSV-026, pré-existente). Não renumerado retroativamente para não invalidar referências externas já feitas a um dos dois IDs — ver R2-W8/CriticReview desta feature. `pessoa_id` desta fatia usa o próximo número livre, BR-ALM-RSV-027.

---

## Adição e Remoção de Itens

**BR-ALM-RSV-023** — Itens de prato, product items e acréscimos avulsos PODEM ser adicionados a qualquer reserva existente a qualquer momento — antes e depois do check-in.

**BR-ALM-RSV-024** — Ao adicionar um item de prato a uma reserva existente, `meat_remaining` ou `vegan_remaining` é decrementado em transação. Em modo dia, a pool de walk-in do tipo correspondente é decrementada pelo delta dine-in na mesma transação (BR-ALM-EVT-018). Se a capacidade estiver esgotada, a UI exibe aviso; na visão de caixa, DEVE oferecer opção de forçar a adição.

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** Na visão de caixa o gate de capacidade segue a fase (BR-ALM-EVT-012/013/019): o Caixa nunca usa os 2 grupos (carne/vegana); no período de reservas não checa prato, e do dia do evento em diante checa as 3 vagas, com confirmação.

**BR-ALM-RSV-025** — Ao remover um item de prato, `meat_remaining` ou `vegan_remaining` é restaurado em transação conforme o tipo. Em modo dia, a pool de walk-in do tipo correspondente é restaurada pelo delta dine-in na mesma transação (BR-ALM-EVT-018).

**BR-ALM-RSV-026** — Ao remover um product item de um produto com `remaining ≥ 0`, o `remaining` do produto é incrementado em `quantity` em transação. Produtos com `remaining = -1` (ilimitado) não são alterados. A restauração é **aditiva**: um produto em `remaining = 0` que foi vendido a descoberto via `force` sobe para `+quantity` ao ser removido da reserva (reembolso de venda a descoberto). Se o doc do produto foi deletado após a reserva, a restauração é pulada sem erro — a edição prossegue normalmente (200).

---

## Vínculo com o catálogo de Pessoas

**BR-ALM-RSV-027** — Desde a P11 (`vinculo-editavel-almoco-obrigatorio`), uma reserva DEVE ter um vínculo (`pessoa_id`) com o catálogo de Pessoas (`catalogo-pessoas`) — string vazia/ausente não é mais um estado alcançável; walk-in na porta sem **telefone** continua válido (BR-ALM-RSV-002), mas exige uma `Pessoa` (ainda que só com nome).

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** Não se aplica à reserva anônima: ela não lê `pessoas`, não dispara a checagem de pessoa duplicada, e o PATCH com `pessoaId` null/"" mantém a anônima anônima (vincular com um id grava `anonimo: false`). A mesclagem de pessoas nunca toca a anônima.

- **Setável em três momentos:** criação (POST, corpo `pessoaId`), divisão (POST `.../divisao`, cada lado independentemente) e edição (PATCH, desde a P10 — `vinculo-editavel`). Na criação, ausente/`""` → 400 (vínculo obrigatório); na divisão, ausente/`""` em um lado = **herda o `pessoaId` da reserva original** nesse lado; na edição, ausente = *no-op* (preserva o vínculo atual), `""`/`null` → 400 (fim do desvínculo por PATCH, ver próximo bullet).
- **Mutável via PATCH desde a P10, com semântica de três estados (AD-003) — sem mais o estado de desvínculo (P11):** chave `pessoaId` ausente no corpo = *no-op*, o vínculo atual é preservado (editar itens/valores de uma reserva vinculada nunca zera o vínculo por omissão); `null` ou `""` presente → **400 "pessoa é obrigatória", sem escrita** (o desvínculo que a P10 tinha aberto foi fechado — vínculo obrigatório não convive com uma ação que o remove); um id válido = vincula/troca — resolve a cadeia de mesclagem antes de gravar (próximo bullet), nunca grava um tombstone. A troca entra no mesmo `audit` da edição (AD-002); omissão não menciona pessoa no audit.
- **Validação de existência:** quando `pessoaId` vem preenchido (criação, cada lado da divisão, ou edição via PATCH), a `Pessoa` referenciada DEVE existir no momento da escrita — validado na mesma transação (leitura antes de escrita). `Pessoa` não encontrada (ou elo de cadeia quebrado) → 400 "pessoa não encontrada", nenhuma escrita commitada.
  - **Tombstone: assimetria entre criação e os demais caminhos, revogada parcialmente na P11 para a divisão (AD-045, AD-046).** Em `CreateReserva`, um `pessoaId` que aponte para uma `Pessoa` absorvida numa mesclagem continua **rejeitado** com 400 (D16 intacto) — o id vem de um picker que acabou de buscar, e tombstone ali é sinal de corrida. Em `UpdateReserva` (PATCH, desde a P10) **e agora também em `SplitReserva` (cada lado, desde a P11)**, o mesmo `pessoaId` tombstoned é **resolvido para a canônica e gravado** — nunca o tombstone — porque o id pode vir de uma reserva antiga cuja `Pessoa` foi mesclada depois, e rejeitar transformaria "consertar/preservar o vínculo" em beco sem saída. Só `CreateReserva` continua na metade que rejeita.
- **Duplicidade:** `pessoaId` já vinculado a outra reserva do **mesmo evento** gera um aviso 409 "já existe uma reserva vinculada a esta pessoa neste evento" **dispensável via `force: true`**, na criação (`CreateReserva`, regular e walk-in) **e, desde a P10, na edição (`UpdateReserva`)** — nesse caso, só quando o `pessoaId` **de fato muda** (editar itens de uma reserva já vinculada não dispara o aviso). Evita duplicata/walk-in indevido sem bloquear registros legítimos separados (ex.: a pessoa já chegou de novo). **Não se aplica à divisão** — os dois lados podem herdar o mesmo `pessoaId` do original por desenho (BR-ALM-RSV-022/BR-ALM-RSV-028), o que seria falso-positivo.
- **Divisão — herança, não mais payload puramente autoritativo (P11):** cada lado da divisão inicia com o `pessoaId` da reserva original (mesmo espírito do pré-preenchimento que existia para nome/contato antes da P11). Diferente do comportamento pré-P11: se um lado for enviado sem `pessoaId` (ausente/`""`), o backend agora **herda o `pessoaId` da reserva original** para esse lado, em vez de gravar sem vínculo — não há mais desvínculo possível pela divisão. Um `pessoaId` explícito e válido no payload ainda troca o vínculo desse lado independentemente do outro; é o caminho estrutural de corrigir um vínculo errado sem depender da herança.
- **Identidade derivada, não snapshot (P11):** `name`/`contact` saíram do documento da reserva — deixaram de ser string livre confirmada no momento do envio. Toda resposta que carrega uma reserva resolve `name`/`contact` por join com `pessoas/{id}.name`/`.phone` no backend (`pessoaIdentity`). Corrigir "Maira" → "Maria" no catálogo agora conserta a reserva **também** — a mesma correção que já valia para Atendimento e Membros desde a P9. Nas duas telas que consomem `onSnapshot` (Caixa, folha de takeout), `pessoaId` continua ao vivo pelo snapshot, mas a identidade resolvida é buscada por HTTP à parte (`$lib/identidadeReservas.ts`) — um refresh de defasagem entre a correção do nome e o próximo fetch é aceito nessas duas telas (decisão da dona, 2026-08-18, AD-046).
  - _(catalogo-pessoas-consistencia, P12, F1/F5)_ **A promessa "corrigir o catálogo conserta a reserva" passa a valer também para vínculo mesclado, não só para edição de nome.** Os sete caminhos que hidratam a identidade a partir de `pessoaId` (listagem e os seis caminhos quentes de pagamento/check-in) atravessam a cadeia de mesclagem (`pessoas.ResolveChainSoft`/`ResolveChainBatch`) em vez de ler `pessoas/{id}` cru: se o `pessoaId` persistido aponta para um registro absorvido, o nome exibido é o da `Pessoa` **canônica**, não o nome congelado do tombstone. Antes desta mordida um vínculo órfão (registro apagado) derrubava esses caminhos com `500`; agora devolve o placeholder de identidade ausente, nunca erro (F3).
- **Acesso:** o gate `requireCatalogo` do catálogo de Pessoas aceita `roles.almoco` (qualquer valor, sem subdivisão — BR-ACL-005) para os endpoints de busca/criação (`GET /pessoas`, `POST /pessoas`), além de `roles.atendimento`/`roles.membros` já aceitos. _(catalogo-pessoas-crud, P9)_ O mesmo gate passou a cobrir também **`GET /pessoas/{id}`** (leitura por id) e **`PATCH /pessoas/{id}`** (correção de nome/telefone da `Pessoa`) — cinco endpoints ao todo (`BR-ACL-018`). O que a P9 tornou editável foi a identidade da `Pessoa`; o que a P10 tornou editável foi o **vínculo** da reserva com ela — as duas mordidas juntas fecham o par: corrigir quem a `Pessoa` é, e corrigir a quem a reserva está vinculada. _(catalogo-pessoas-autorizacao, P5/D12)_ `roles.gestao` também passou a ser aceito — o `PessoaPicker` do vínculo de login no painel admin usa a mesma busca, e um admin de `gestao` puro precisa encontrar a pessoa de destino (`BR-ACL-018`).
- **Divisão aceita `pessoaId` idêntico nos dois lados** — regra própria, `BR-ALM-RSV-028` abaixo.
- _(catalogo-pessoas-consistencia, P12, F1/A4)_ **Cura de carona: os cinco caminhos de pagamento/check-in (`RegisterPayment`, `RevokePayment`, `EditPayment`, `SetCheckin`, `UnsetCheckin`) e o ramo do PATCH que não toca `pessoaId` regravam o vínculo para o id canônico sempre que resolvem uma cadeia de mesclagem — sem operação adicional, porque o documento inteiro já ia ser regravado por outro motivo.** Só cura quando o id resolvido é **não-vazio** e difere do persistido — uma cadeia que não resolve (registro apagado de verdade, cadeia corrompida) nunca apaga o vínculo obrigatório, mesmo sendo o caso degenerado. A ação de audit já gravada ganha o sufixo `" · vínculo de pessoa atualizado para o registro canônico após mesclagem"` quando a cura aconteceu; sem cura, o audit fica byte a byte igual ao de hoje. É o que fecha, com o uso e sem varredura, a janela que o bullet seguinte declara aceita.
- _(catalogo-pessoas-consistencia, P12, A8/F6)_ **Janela aceita no aviso de duplicidade:** a checagem de `pessoaId` duplicado no mesmo evento (bullet "Duplicidade" acima) compara o `pessoaId` **cru** persistido nas outras reservas, não a identidade canônica resolvida — uma reserva já existente cujo vínculo ainda não foi curado (bullet acima) escapa do aviso mesmo que resolva, pela cadeia, para a mesma `Pessoa` que está sendo vinculada agora. Decisão da dona (2026-08-19): o aviso é *soft* e dispensável por `force`, e não vale pagar uma resolução de cadeia por reserva existente no caminho mais quente de criação do balcão para fechar uma janela que a cura já fecha com o uso. Não é bug — é o limite deliberado do F6, fixado por teste (`TestIntegration_ReservaVinculo_JanelaAceita_TombstoneNaoCuradoEscapaDoAviso409`) para que um leitor futuro não o "conserte" pagando as leituras extras.
- _(catalogo-pessoas-merge)_ **Re-apontável pela mesclagem:** `pessoaId` É reescrito quando a `Pessoa` vinculada é absorvida numa mesclagem de duplicatas — a reserva passa a apontar para a `Pessoa` sobrevivente (mesma resolução de cadeia do bullet de tombstone acima, disparada pela mesclagem em vez de por um PATCH de vínculo). **Duas reservas com o mesmo `pessoaId` no mesmo evento é saída legítima do merge, não bug**: se as duas pessoas duplicadas tinham reserva no mesmo evento, o merge produz esse estado por um caminho que nunca passa pela checagem de duplicidade acima (a checagem é *soft*, dispensável por `force`, desenhada para pegar dupla-digitação na criação/edição — não para bloquear um re-apontamento retroativo de duas reservas que já eram reais). Esse estado agora convive com o 409 *soft* que a edição também emite — os dois não se contradizem: o 409 dispara numa **troca ativa** que criaria a duplicata; o merge produz a duplicata por um caminho que não passa por ele.

**BR-ALM-RSV-028** — _(P8, 2026-08-07)_ **A divisão ACEITA `pessoaId` idêntico nos dois lados, e isso é o caminho padrão — não uma lacuna da checagem de duplicidade da `BR-ALM-RSV-027`.** `SplitReserva` não faz, e não deve fazer, a checagem que `CreateReserva` faz: a tela de divisão pré-preenche **os dois lados com o `pessoaId` da original**, por herança (`BR-ALM-RSV-027`), então enviar os dois iguais é o comportamento default do formulário, não erro de digitação.

A assimetria entre os dois caminhos é deliberada e decorre de **quando** cada um roda:

- **Criação é reserva antecipada.** Duas reservas para a mesma pessoa no mesmo evento quase sempre é dupla-digitação, e o custo de avisar é baixo — daí o 409 *soft*, dispensável por `force`.
- **Divisão é operação do dia**, no balcão, com o grupo na frente do caixa. O grupo que chega em ondas é exatamente o cenário que a divisão existe para atender (`BR-ALM-RSV-019`); as duas metades pertencem legitimamente à mesma pessoa responsável. Um 409 aqui bloquearia o caso normal.

**Esta BR existe para impedir uma "correção" bem-intencionada.** Quem ler só o `CreateReserva` vai ver a checagem, notar que o `SplitReserva` não a tem e concluir que é bug. O gate dessa regressão é `TestIntegration_SplitReserva_PessoaId_AmbosLadosHerdamOriginal_SemConflito409` (`backend/internal/almoco/split_integration_test.go`) — se ele quebrar, a mudança é que está errada.

## Lista e edição de reservas (telas)

Decisão da dona em 2026-11-26 (Q1–Q6), spec `reservas-ordenacao-salvar`. Regras de **tela** — só frontend, sem mudança de API nem de dados.

**BR-ALM-RSV-029** — Ordenação da lista de reservas de um evento (`/almoco/eventos/{id}/reservas`):

- Duas ordens, escolhidas por um controle "Ordenar:" acima da lista: **"Última atualização"** (padrão) e **"Nome (A–Z)"**. Com lista vazia o controle não aparece.
- **Última atualização:** `updatedAt` decrescente, comparado como instante (nunca como texto). Empate → nome A–Z → `id`. `updatedAt` ausente, inválido ou zero vai para o fim.
- **Nome (A–Z):** sem distinguir caixa nem acento ("Álvaro" e "alvaro" ficam juntos). Reserva cuja pessoa não foi encontrada vem primeiro. Empate → `updatedAt` decrescente → `id`.
- A escolha é **lembrada por aparelho** (`localStorage`); sem escolha salva vale o padrão.
- **A lista não se reordena sozinha** após uma ação feita nela (registrar/editar/revogar pagamento, cancelar): a reserva muda de dados, não de posição. Só reordenam: carregar a tela (inclusive voltar da edição, onde a reserva salva sobe), ressincronização após conflito (409) e a troca de ordem pelo controle.
- O carimbo "Atualizada dd/MM HH:mm" (America/Toronto, 24h) aparece em cada reserva **somente** na ordem "Última atualização".
- "Atualização" é qualquer escrita na reserva (criação, edição, pagamento, check-in, divisão, mesclagem): todas gravam `updatedAt`.

**BR-ALM-RSV-030** — Edição de reserva (`/almoco/eventos/{id}/reservas/{reservaId}`):

- **Salvar** e **Descartar** aparecem no topo e no pé da tela, com o mesmo comportamento e a mesma disponibilidade. A seta de voltar do cabeçalho deixa de existir; a saída é "Descartar". "Descartar" no topo aparece mesmo se a carga falhar.
- **Salvar sem nenhuma mudança não grava**: volta à lista sem chamar a API, sem alterar `updatedAt`, sem audit e sem aviso.
- **Qualquer saída com alterações não salvas pede confirmação** ("Descartar alterações?"): "Descartar" no topo ou no pé, voltar do navegador/celular, clicar em outro item do menu. "Continuar editando" (ou Esc) mantém a edição intacta. Recarregar a página ou fechar a aba mostra o aviso nativo do navegador.
- **Nunca são bloqueadas** as saídas causadas pela sessão: ir para `/login` ou `/espera`, sessão não pronta, ou perda do acesso ao módulo Almoço. Nesses casos o rascunho é perdido sem perguntar, para ninguém ficar preso numa tela sem acesso.
- Correção ou criação de `Pessoa` feita dentro da edição **já foi gravada no catálogo** e não é desfeita pelo "Descartar" (o texto do diálogo avisa).

## Anotação, Nova reserva vazia, vagas e busca

Spec `reservas-anotacao-vagas` (decisões da dona em 2026-11-28).

**BR-ALM-RSV-031** — Anotação da reserva:

- Texto livre, opcional, de várias linhas, **até 500 caracteres**. Substitui a observação por linha de prato (`notes`), que foi removida (BR-ALM-RSV-003).
- Espaços e quebras de linha nas pontas são descartados ao gravar; anotação só de espaços vira vazia. O limite conta **runas depois do corte**: acima de 500 o servidor recusa com 400 **"A anotação pode ter no máximo 500 caracteres."** (POST, PATCH e cada lado da divisão), sem gravar nada. A tela limita por `maxlength` e mostra o contador `N/500`; por contar antes do corte, a tela é igual ou mais restrita que o servidor.
- Criar (Nova reserva e walk-in do Caixa) e editar (tela de edição e expansão de edição do Caixa) aceitam a anotação. O PATCH é **full replace**: chave ausente = `""` = apaga, então quem edita reenvia sempre o valor atual. Reserva antiga sem o campo vale como anotação vazia.
- **Divisão:** os dois lados nascem na tela com a anotação da original, editáveis antes de confirmar. No servidor cada lado é **autoritativo**, sem herança (`""` = lado sem anotação); a herança mora na tela, senão apagar a anotação de um lado a faria voltar.
- **Onde aparece:** card da lista de Reservas (inteira, com as quebras de linha), linha do Caixa (BR-ALM-CXA-027), Folha de takeout sob o nome (BR-ALM-CXA-009). Não aparece na Cozinha nem no Relatório financeiro.
- **Texto puro:** é exibida sempre como texto (nunca HTML nem link).
- **Não entra em conta nenhuma:** vagas, pools de walk-in, valor a pagar, totais da folha, cozinha.
- Mudar a anotação conta como alteração não salva (BR-ALM-RSV-030 e as guardas do Caixa, BR-ALM-CXA-025); voltar ao texto original, ou só mexer nos espaços das pontas, deixa de estar sujo. Salvar só a anotação atualiza `updatedAt` como qualquer edição.
- **Audit:** a edição ganha o sufixo `"; anotação alterada"` na mensagem existente, na mesma transação (AD-002). O **texto** nunca vai para o audit (pode conter dado pessoal).

**BR-ALM-RSV-032** — Nova reserva abre **vazia**: nenhum prato nem produto marcado, e o resumo mostra "Nenhum item ainda…". "Criar reserva" continua exigindo pelo menos um prato ou produto (e a pessoa vinculada); a anotação sozinha não habilita, e o servidor devolve 400 `MsgReservaSemItem` para reserva só com anotação.

**BR-ALM-RSV-033** — Chips de vagas (lista de Reservas e Nova reserva) mostram `Carne N / M vagas` e `Vegana N / M vagas` (N = restantes, M = capacidade do grupo no evento; `1 / 1 vaga` no singular). N fracionário mostra uma casa com ponto (`12.5 / 90 vagas`). A conta do restante não mudou (take-out pesa 1, infantil 0,5). Três estados, sempre com etiqueta de texto além da cor:

- **normal:** restante acima de 10% da capacidade;
- **acabando:** restante > 0 e **≤ 10% da capacidade, inclusive** (9 de 90 é acabando; 10 de 90 é normal);
- **esgotada:** restante ≤ 0. Restante negativo (reserva forçada) mostra o valor real com U+2212: `Carne −3 / 90 vagas`. Capacidade 0 com restante 0 é esgotada.

**BR-ALM-RSV-034** — Busca na lista de Reservas (`/almoco/eventos/{id}/reservas`):

- Campo acima da lista, junto do "Ordenar:", filtrando **no cliente** (sem nova chamada). A lista não é realtime; o filtro é reavaliado a cada mudança que a lista recebe (pagamento, cancelamento, recarga após 409).
- Casa por **nome** e **contato**, ignorando caixa e acentos, por trecho em qualquer posição ("mar" acha "Maria" e "Omar"). Termo só com dígitos casa também pelos dígitos do contato ("555-0142" e "416 555" acham "(416) 555-0142"); termo com letra não casa por dígito. Vários termos separados por espaço: todos precisam casar, em qualquer ordem. Só espaços = busca vazia (lista completa). Contato vazio: só o nome conta.
- Não reordena: a ordem escolhida (BR-ALM-RSV-029) vale sobre o resultado filtrado.
- Sem resultado: estado vazio **"Nenhuma reserva encontrada para “texto”."** com a ação "Limpar busca", distinto do "Nenhuma reserva" de evento sem reservas (que não mostra a barra).
- Campo com rótulo acessível, botão de limpar e alvo ≥ 44px. **Zera ao sair da tela** (inclusive ao voltar de uma reserva aberta pela lista) e ao trocar de evento; não persiste.
