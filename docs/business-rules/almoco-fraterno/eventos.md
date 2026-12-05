# Eventos — Almoço Fraterno

Prefixo: `BR-ALM-EVT`

---

## Criação

**BR-ALM-EVT-001** — _(revisado 2026-05-29)_ Um evento DEVE estar a **pelo menos 15 dias de distância** (medida em `date`) de qualquer outro evento. A API rejeita a criação se existir outro evento cuja data diste **menos de 15 dias** (ou seja, ≤ 14 dias) da data informada; exatamente 15 dias de distância é permitido. O objetivo é prevenir **duplicação acidental** (dois eventos criados por engano com poucos dias de diferença, sem ninguém perceber). Não há mais restrição de "um por mês de calendário" — eventos legítimos podem cair em meses adjacentes (ex.: dia 1 do mês seguinte por motivo operacional). _(Antes desta revisão: a combinação `(ano, mês)` era única por evento.)_

**BR-ALM-EVT-002** — A data do evento DEVE ser hoje ou futura. Datas no passado são rejeitadas pela API. _(Nota 2026-09-04: existe um caminho de carga histórica — o importador de dados reais 2026 — em que esta guarda é suspendível por configuração nomeada, com default `aplicar` idêntico ao de produção. Ver AD-051 em `specs/STATE.md`.)_

**BR-ALM-EVT-003** — _(revisado 2026-06-07)_ Na criação, **todos** os campos configuráveis do evento — os quatro preços (`preco_adulto`, `preco_infantil`, `preco_pote`, `preco_takeout_completo`) e as duas capacidades (`meat_capacity`, `vegan_capacity`) — são copiados automaticamente do evento mais recente. Se não existir evento anterior (primeiro evento do sistema), o usuário informa todos manualmente. Não há valores default hardcoded — a regra de cópia é uniforme para todos os campos.

**BR-ALM-EVT-004** — Qualquer preço zero ou negativo é rejeitado pela API.

**BR-ALM-EVT-005** — _(revisado 2026-05-28)_ Não há capacidade padrão hardcoded. `meat_capacity` e `vegan_capacity` seguem a regra de cópia uniforme da `BR-ALM-EVT-003` — copiados do evento mais recente ou informados manualmente no primeiro evento. _(Antes desta revisão: default fixo `meat_capacity = 90`, `vegan_capacity = 10`.)_

**BR-ALM-EVT-006** — Bebidas (produtos com `category = bebida`) são copiadas do evento mais recente com `remaining = -1` (ilimitado). Sobremesas iniciam em branco — criadas pela cozinha no dia do evento.

---

## Edição

**BR-ALM-EVT-025** — As mesmas regras de validação da criação se aplicam na edição de um evento:
- Preço zero ou negativo é rejeitado pela API
- Data alterada para o passado é rejeitada pela API
- Data alterada para uma posição que fique a menos de 15 dias de outro evento (excluindo o próprio) é rejeitada pela API _(revisado 2026-05-29; ver `BR-ALM-EVT-001`)_

**BR-ALM-EVT-026** — Editar capacidade para um valor que tornaria `remaining` negativo: a UI exibe aviso de que o evento ficará no estado esgotado, mas a API aceita a operação (mesmo comportamento da criação). Ver `BR-ALM-EVT-010`.

---

## Capacidade e Contadores

**BR-ALM-EVT-007** — `meat_remaining` e `vegan_remaining` são contadores denormalizados no documento do evento. Na criação: `meat_remaining = meat_capacity` e `vegan_remaining = vegan_capacity`.

**BR-ALM-EVT-008** — A API atualiza `meat_remaining` e `vegan_remaining` dentro da mesma transação Firestore que cria, edita ou cancela uma reserva. Não existe estado "fechado" separado — o fechamento é derivado do teste `remaining == 0`.

**BR-ALM-EVT-009** — `meat_remaining` contabiliza pratos com `type ∈ {tradicional, simples}`; `vegan_remaining` contabiliza pratos com `type = vegana`. São contadores independentes — carne e vegana podem fechar em momentos diferentes. Os valores são **`float64`** no Firestore (`double`): a categoria `infantil` pesa 0.5 por unidade, de modo que `meat_remaining` pode ser fracionário (ex.: 87.5).

**BR-ALM-EVT-010** — Editar `meat_capacity` ou `vegan_capacity` para um valor que tornaria o `remaining` correspondente negativo: a UI exibe aviso de que o evento ficará no estado esgotado para aquela modalidade, mas a API aceita a operação.

---

## Fechamento de Reservas

> ~~**BR-ALM-EVT-011**~~ **DESCARTADO (2026-06-15)** — A flag `reservations_open` foi removida. O fechamento de reservas é sempre *derivado* de `remaining = 0` (EVT-008); não existe mais um campo persistido que o coordenador possa ligar/desligar. Override de capacidade para o caixa vive em EVT-012/013.

**BR-ALM-EVT-012** — Quando `meat_remaining = 0`, a API rejeita novas reservas com pratos de carne, exceto quando forçado pelo caixa.

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** **Revisada (lancamento-almoco, AD-080).** O gate de carne só existe no **período de reservas** (`date > hoje` em Toronto), **fora do Caixa**, e só pede confirmação (`force`) quando a operação aumenta o grupo (`Δ > 0`, Q6 (b)). Do dia do evento em diante (inclusive datas passadas na janela de 90 dias, Q8 (a)), carne/vegana são atualizadas mas nunca gateiam.

**BR-ALM-EVT-013** — Quando `vegan_remaining = 0`, a API rejeita novas reservas com pratos da vegana, exceto quando forçado pelo caixa. O fechamento da vegana é independente do estado da carne.

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** **Revisada (lancamento-almoco, AD-080).** Idem EVT-012 para vegana: gate de 2 grupos só no período de reservas, fora do Caixa, com `Δ > 0`.

> ~~**BR-ALM-EVT-014**~~ **DESCARTADO (2026-06-15)** — Dependia da flag `reservations_open`, que foi removida. O gate "reservas encerradas" não existe mais como conflito possível. O override do caixa permanece para capacidade esgotada (EVT-012/013).

---

## Pools de Walk-in

**BR-ALM-EVT-015** — O evento possui três campos de pool de walk-in, todos do tipo `int | null`:
- `tradicional_walkin_remaining`
- `simples_walkin_remaining`
- `vegan_walkin_remaining`

**BR-ALM-EVT-016** — Semântica dos valores de pool:

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** A fase de gate é pela **data**; o modo de **exibição** (véspera × dia) continua pelas vagas `null` × abertas. Com vagas `null` no dia do evento a Cozinha segue em totais de véspera, e não há gate de prato (Q7 (a)): só estoque e pessoa duplicada.

| Valor | Significado |
|---|---|
| `null` | Modo véspera — pools não alocadas; a cozinha ainda não abriu o dia |
| `0` | Walk-ins fechados para esse tipo |
| `N` (N > 0) | N vagas abertas para walk-ins desse tipo |

**BR-ALM-EVT-017** — A cozinha é a autoridade sobre as pools. Os três campos são editáveis diretamente pela visão da cozinha. Os tipos são controlados de forma independente — fechar um tipo não afeta os outros.

**BR-ALM-EVT-018** — _(revisado 2026-06-12, caixa-walkin-decremento)_ Quando as pools estão alocadas (modo dia — `tradicionalWalkinRemaining != null`), qualquer operação do caixa que muda a quantidade de pratos **dine-in** ajusta automaticamente a pool do tipo afetado na mesma transação que atualiza `meatRemaining`/`veganRemaining` e grava o audit (AD-002):
- **Criação de reserva:** pool do tipo `-= Σ quantidade × peso(categoria)` sobre itens dine-in criados.
- **Edição de reserva:** pool ajustada pelo **delta** (`peso dine-in novo − peso dine-in antigo`) por tipo.
- **Cancelamento de reserva:** pool do tipo `+= Σ quantidade × peso(categoria)` sobre itens dine-in cancelados.

O ajuste usa `infantil → 0.5` e `adulto → 1.0` (mesmo peso de BR-ALM-EVT-009). Itens takeout (`pote`, `takeout-completo`) não movem as pools. Em modo véspera (pools `null`) a operação é no-op — só `meatRemaining`/`veganRemaining` mudam. Ver cross-refs em RSV-024/025 (add/remove item dine-in) e RSV-017 (cancelamento). _(Antes desta revisão: a regra cobria apenas o registro de walk-in de balcão, com decremento fixo de −1.)_

**BR-ALM-EVT-019** — _(revisado 2026-06-12, caixa-walkin-decremento)_ A pool de walk-in nunca bloqueia uma operação do caixa — ela é um contador informativo de folga dine-in, independente do gate de capacidade (`meatRemaining`/`veganRemaining`). Quando um ajuste levaria a pool abaixo de zero (overbooking), o valor negativo é persistido. A UI do caixa exibe aviso informativo nos chips de pool (`< 0`), mas não impede a confirmação. _(Antes desta revisão: a regra mencionava apenas walk-in de balcão com pool = 0; não descrevia o comportamento com pools fracionárias resultantes do peso 0.5 do infantil.)_

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** **Revisada (lancamento-almoco, AD-080).** Do dia do evento em diante, com vagas abertas, a vaga do tipo abaixo de 0 quando a operação aumenta aquele tipo (`Δt > 0`) **pede confirmação em qualquer tela** (409 com `estouros`; uma confirmação lista vaga, estoque e pessoa duplicada); nunca é bloqueio duro e a vaga pode ficar negativa sob `force`. O Caixa é exceção apenas no período de reservas (E): ali não checa prato.

**BR-ALM-EVT-020** — _(revisado 2026-06-10)_ A cozinha PODE editar `vegan_remaining` diretamente, do mesmo jeito que edita as disponibilidades das outras modalidades. A edição direta coexiste com as atualizações transacionais da API (BR-ALM-EVT-008); o controle de walk-ins da vegana permanece via `vegan_walkin_remaining` (BR-ALM-EVT-015 a 018). _(Antes desta revisão: a regra proibia a edição direta de `vegan_remaining` pela cozinha — retratado pela dona do domínio em 2026-06-10 como erro de spec.)_

---

## Preços

**BR-ALM-EVT-021** — _(revisado 2026-06-07)_ Preços vivem no documento do evento e dependem exclusivamente da categoria do item. Cada categoria possui seu próprio campo de preço — nenhum é derivado de outro:

| Categoria | Campo de preço | Chave Firestore |
|---|---|---|
| `adulto` | `PrecoAdulto` | `precoAdulto` |
| `infantil` | `PrecoInfantil` | `precoInfantil` |
| `pote` | `PrecoPote` | `precoPote` |
| `takeout-completo` | `PrecoTakeoutCompleto` | `precoTakeoutCompleto` |

**BR-ALM-EVT-022** — _(revisado 2026-06-07)_ Tradicional, simples e vegana custam o mesmo valor para a mesma categoria. O tipo de prato não influencia o preço. O preço infantil (`preco_infantil`) é **independente** do preço adulto — não existe relação de meia-entrada, floor ou qualquer vínculo numérico entre os dois. O coordenador define `preco_infantil` livremente, podendo ser maior, menor ou igual ao adulto.

**BR-ALM-EVT-023** — A separação dine-in/takeout é **estrutural**: as categorias `{adulto, infantil}` são dine-in por definição; `{pote, takeout-completo}` são takeout. Não existe validação "infantil não pode ser takeout" — não existe esse item no modelo. `infantil` é meia-entrada presencial por estrutura, não por regra adicional.

---

## Estado Terminal

**BR-ALM-EVT-024** — Eventos NÃO possuem estado terminal bloqueado. O caixa permanece aberto após o dia do evento para acomodar retiradas de takeout e pagamentos que ocorrem 1–2 dias depois. A conciliação é declarada informalmente pela equipe.

---

## Exclusão

**BR-ALM-EVT-027** — _(adicionado 2026-05-28)_ Um evento com `date` estritamente futura (`date > hoje`) PODE ser excluído. A exclusão é em **cascata**: remove o evento e **todas as suas reservas** na mesma operação atômica (transação Firestore). Eventos com `date` no passado ou **hoje** NÃO PODEM ser excluídos — a API rejeita, preservando o histórico de eventos realizados ou em andamento.

**BR-ALM-EVT-028** — _(adicionado 2026-05-28)_ Antes de prosseguir, a UI DEVE exibir um relatório do que será removido na tela de confirmação: o evento (mês, data) e a contagem de reservas afetadas. A confirmação é obrigatória.

## Esquema de contadores: 2 vs 3 (lancamento-almoco, AD-080, 2026-12-04)

"No dia do evento, os 3 contadores sobrepujam os 2 contadores; os 2 contadores só são relevantes durante o período de reservas."

- **Fase por data** (`todayToronto()`): `date > hoje` = período de reservas (gate de 2 grupos, fora do Caixa); `date <= hoje` = dia do evento ou depois (Q8 (a): datas passadas na janela seguem a regra do dia).
- **Gate de 3 tipos** (dia do evento, ou Caixa em qualquer data): só gera "vaga" com as vagas abertas (Q7 (a)); sem vagas, só estoque e pessoa duplicada. O Caixa nunca checa carne/vegana (Q3 (a)).
- **Q6 (b):** o gate de 2 grupos só pede confirmação quando a operação aumenta o grupo.
- Toda operação continua **atualizando** carne/vegana e, com vagas abertas, as 3 vagas; do dia em diante elas podem ficar negativas em silêncio.
- Vagas abertas antes da data (a Cozinha pode abrir na véspera): Reservas fica no gate de 2 grupos e o Caixa passa a gatear pelas 3 vagas.
