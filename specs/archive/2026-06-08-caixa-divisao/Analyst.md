# Analyst: caixa-divisao (Almoço Fraterno)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Complex

> **Correção 2026-06-08 (pós-implementação):** o **mesmo** endpoint de divisão serve a **dois contextos** com semântica de check-in diferente, e hoje só um deles está ligado:
> - **Tela de reserva** (planejamento — onde o gatilho "dividir" está hoje): a divisão é **estrutural** (repartir itens/produtos/extraCharge/pagamentos) e **não gera nem altera check-in**. A nova reserva **herda o `checkedInAt` da original**.
> - **Tela de caixa** (dia do evento, **ainda não existe** — mordida #5): a divisão acontece *durante o check-in da onda que chega*, então a nova reserva recebe `checkedInAt = agora`. Esse comportamento permanece descrito por **BR-RSV-022** e **J14 (caixa-feijoada)** e **não é alterado por esta correção**.
>
> A implementação atual aplicou indevidamente a regra do **caixa** (`checkedInAt = agora`) na tela de reserva. A correção escopa o split atual como estrutural. Ver Questões resolvidas Q-CHK.

Uma reserva única precisa poder ser dividida em duas para acomodar um grupo que chega/paga em ondas separadas (RSV-019). A `caixa-checkin-pagamentos` (#2) estabeleceu a operação do dia sobre a lista de reservas (check-in + pagamentos); esta mordida adiciona a divisão como uma ação adicional sobre uma reserva existente. Atende a quem opera a lista de reservas do evento (papel `roles.almoco`; a tela de caixa dedicada nascerá na mordida #5).

**Complex** por dupla ambiguidade combinada com UI de duas colunas: (a) split **por quantidade** de cada item — repartir `quantidade`/`quantity`/`extraCharge` entre dois lados com conservação de capacidade e peso fracionário do `infantil` (0.5); (b) algoritmo de distribuição automática de pagamentos ("encaixa tudo se couber", RSV-021) apresentado como sugestão editável.

## Escopo

**Incluído:**
- Dividir uma reserva existente em duas pelo caixa, a partir da lista de reservas do evento (RSV-019).
- Alocação por **quantidade**: para cada item de prato `(type, categoria)` e cada product item, o caixa reparte a quantidade entre os dois lados (ex.: `4 adulto tradicional` → 2 | 2). `extraCharge` repartido em centavos.
- Validação de divisão: soma das duas metades = original (por item de prato, por product item, e para `extraCharge`); cada lado ≥ 0; pelo menos um **valor efetivo não-zero** em cada lado (RSV-020).
- Cálculo de "A pagar" de cada lado em tempo real durante a alocação.
- Distribuição automática de pagamentos pela regra "encaixa tudo se couber" (RSV-021), apresentada como **sugestão editável**.
- Nome **e contato** de cada lado **pré-preenchidos com os valores originais e editáveis** pelo caixa (default = originais; RSV-022 revisado 2026-06-08).
- Confirmação atômica: cria a nova reserva e atualiza a original numa única operação, com audit no mesmo batch/transaction (AD-002).
- Desktop-first (Caixa = desktop — decisão de dispositivo do projeto).

**Excluído (não-objetivos):**
- Fundir/desfazer divisão (merge) — sem reversão dedicada nesta mordida; correções via edição/cancelamento existentes.
- Dividir em 3+ reservas de uma vez — a divisão é sempre em **duas**; dividir de novo é repetir a operação.
- Tabela rica / busca / filtros do caixa → mordida #5 (CXA-005/006).
- `onSnapshot` / realtime → infra nasce na #4; esta mordida usa refetch após mutação (AD-024).
- Walk-in / pools de cozinha → mordida #4.

## Comportamento

- Quando o caixa aciona "dividir" numa reserva, o sistema deve abrir uma interface de duas colunas — **esquerda = reserva original** (mantém o ID), **direita = nova reserva** — começando com toda a quantidade do lado original e a direita zerada.
- Quando o caixa reparte a quantidade de um item de prato ou product item entre os lados, o sistema deve garantir que a soma das duas metades é igual à quantidade original do item e que cada metade é ≥ 0.
- Quando o caixa reparte o `extraCharge`, o sistema deve garantir que a soma dos dois valores (em centavos) é igual ao `extraCharge` original e que cada lado é ≥ 0.
- Quando a alocação muda, o sistema deve recalcular o "A pagar" de cada lado em tempo real, refletindo o peso fracionário do `infantil` (0.5) nas exibições de totais.
- Quando ambos os lados estão definidos, o sistema deve sugerir uma distribuição dos pagamentos existentes pela regra "encaixa tudo se couber" (RSV-021), com a sugestão **editável** pelo caixa antes de confirmar.
- Quando o caixa confirma a divisão, o sistema deve, numa única operação atômica: criar a nova reserva com os itens/produtos/`extraCharge`/pagamentos alocados a ela e atualizar a reserva original com o complemento; ambas auditadas na mesma transação.
- Quando a divisão é confirmada **a partir da tela de reserva** (único contexto ligado hoje), a **nova** reserva **herda o `checkedInAt` da original** (inclusive `null`) e a reserva **original mantém o seu inalterado** — a divisão **não gera nem altera check-in**. Se a original não tinha check-in, nenhum dos dois lados passa a ter; se a original já estava com check-in, ambos os lados ficam com o mesmo timestamp. (O fluxo do caixa — `checkedInAt = agora` na nova — continua valendo para a tela de caixa da mordida #5, BR-RSV-022.)
- Quando a divisão é confirmada, ambas as reservas recebem o nome **e o contato** informados em cada coluna (default = valores originais, editáveis); o sistema **não** aplica a checagem de unicidade de nome/contato para esta operação.
- Quando a alocação deixa um lado sem nenhum valor efetivo (nenhum item de prato com quantidade > 0, nenhum product item com quantidade > 0 e `extraCharge = 0`), o sistema deve rejeitar a divisão (RSV-020).

## Regras e restrições

- `roles.almoco` exigido para a operação.
- A operação só vale dentro da janela de edição do evento (mesmo `checkEditWindow` das demais mutações de reserva). `reservationsOpen` **não** gateia — é operação do dia, não criação de reserva nova pelo fluxo de booking.
- **Conservação de capacidade:** `meatRemaining`/`veganRemaining` do evento são **conservados** na divisão — a soma dos itens dos dois lados é igual à da original, então não há decremento nem incremento de capacidade do evento. Idem para `remaining` dos produtos. (Só reatribui entre reservas.)
- **Conservação de quantidade por item:** para cada item de prato `(type, categoria)` e cada product item presente na original, a soma das quantidades dos dois lados = quantidade original. Itens podem ter quantidade 0 em um dos lados (então não aparecem naquele lado).
- **Conservação de `extraCharge`:** soma dos dois lados = `extraCharge` original; cada lado ≥ 0.
- **Conservação de pagamentos:** nenhum dinheiro é criado ou destruído — a soma dos `amount` dos pagamentos dos dois lados = soma dos pagamentos da reserva original. A conservação **por método** (Σ por `method` preservada) é o comportamento da sugestão automática e deve ser respeitada também após edição manual (impede fabricar/mudar a forma de pagamento real). Ver Questões resolvidas Q-PAG.
- **Pelo menos um valor efetivo por lado** (RSV-020): cada lado precisa de ao menos um item de prato com quantidade > 0, OU um product item com quantidade > 0, OU `extraCharge > 0`. Pagamentos sozinhos **não** tornam um lado efetivo (são distribuição, não substância da reserva).
- **Unicidade de nome/contato NÃO é checada** nesta operação — as duas reservas resultantes podem ter o mesmo nome e o mesmo contato propositalmente.
- Nome e contato de cada lado: default = valores originais, **editáveis**. Nome após `TrimSpace` não pode ser vazio (mesma regra das demais mutações); contato segue a mesma normalização/validação E.164 das demais mutações (vazio permitido).
- Mutação + audit no mesmo batch/transaction (AD-002): a criação da nova reserva, a atualização da original e os registros de audit commitam juntos.
- `aPagar` continua derivado, não persistido (RSV-009) — recalculado em cada read e exibido em tempo real durante a divisão.

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| Caixa aloca tudo de um lado (direita vazia, ou esquerda vazia) | Rejeitado — pelo menos um valor efetivo em cada lado (RSV-020) |
| Reserva com um único item de prato de `quantidade = 1` e nada mais | Não é divisível em dois lados efetivos → divisão rejeitada (não há como dar valor efetivo aos dois lados) |
| `infantil` (peso 0.5) na alocação | Quantidade é inteira (reparte unidades); o peso 0.5 afeta só exibição/validação de capacidade — conservada, sem risco de negativo |
| Pagamento maior que o "A pagar" da nova reserva | Algoritmo encaixa o que cabe; restante fica na original (sugestão); editável |
| "A pagar" da nova reserva ≤ 0 (ex.: só doação/excesso) | `target ≤ 0` → algoritmo deixa todos os pagamentos na original; editável |
| Lado com apenas `extraCharge > 0` (sem prato nem produto) | Lado considerado efetivo — divisão aceita (decisão Q-EFE) |
| Σ pagamentos dos dois lados ≠ Σ original (edição manual quebrou conservação) | Rejeitado pelo backend |
| Σ quantidade de um item nos dois lados ≠ original | Rejeitado pelo backend |
| Reserva original sem check-in (`checkedInAt = null`) ao dividir **na tela de reserva** | Original permanece `null`; nova **herda `null`** — divisão não gera check-in (Q-CHK contexto 1) |
| Reserva original já com check-in ao dividir **na tela de reserva** | Original preserva seu timestamp; nova **herda o mesmo timestamp** da original |
| Divisão **na tela de caixa** (#5, ainda não existe) | Fora de escopo desta correção; nova = `agora` (BR-RSV-022, Q-CHK contexto 2) |
| Divisão fora da janela de edição do evento | Rejeitado (`checkEditWindow`) |
| Produto cujo doc foi deletado após a reserva | Conservação não toca `remaining` do produto (split não decrementa estoque); a alocação do product item entre lados prossegue normalmente |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| Split é por item inteiro ou por quantidade? | Por **quantidade** (decisão 2026-06-07, modelo AD-027): reparte `quantidade`/`quantity`/`extraCharge`, não move o item inteiro |
| Q-EFE — o que torna um lado "efetivo" (RSV-020)? | **Qualquer valor não-zero**: item de prato (qtd>0) OU product item (qtd>0) OU `extraCharge > 0`. `extraCharge` sozinho basta. Pagamentos não contam |
| Como `extraCharge` é alocado? | **Valor repartível em centavos**: caixa informa quanto vai para cada lado; soma = original; cada lado ≥ 0 |
| Q-CHK — `checkedInAt` das duas reservas? | **Revisado 2026-06-08, dois contextos:** (1) **tela de reserva** (único ligado hoje) → divisão é estrutural, **não gera nem altera check-in**: a nova **herda o `checkedInAt` da original** (inclusive `null`), original intocada. (2) **tela de caixa** (#5, ainda não existe) → divisão acontece durante o check-in, nova = `agora` (BR-RSV-022, J14-caixa, **inalterados**). A implementação atual aplicou (2) na tela de reserva — é isso que a correção conserta. **Não** mexer em BR-RSV-022 nem J14(caixa) |
| Nome/contato das duas reservas (unicidade)? | Unicidade de nome/contato **não checada** na divisão. **Nome e contato são editáveis** dos dois lados (default = valores originais — RSV-022 revisado 2026-06-08, sobrepõe o literal "ambas mantêm o nome original") |
| Q-PAG — pagamentos podem ser editados livremente? | Sugestão automática (RSV-021) é editável, mas a **conservação é obrigatória**: Σ total dos dois lados = Σ original, e Σ por método preservada (não inventa nem troca a forma de pagamento real) |
| Qual lado é a "nova" reserva? | Coluna **direita** = nova reserva (novo doc/ID; `checkedInAt` **herdado da original** no contexto tela de reserva, `agora` no contexto caixa #5); **esquerda** = reserva original (mantém ID). O `target` do algoritmo de pagamento (RSV-021) = "A pagar" da reserva nova (direita) |
| Capacidade do evento muda na divisão? | Não — **conservada**. Σ itens dos dois lados = original; sem decremento/incremento de `meat/veganRemaining` nem de `remaining` de produto |
| `contact` é editável na divisão? | Sim — editável dos dois lados, default = contato original (RSV-022 revisado 2026-06-08) |
| Divisão em mais de duas reservas? | Não — sempre duas; dividir de novo é repetir a operação |
| Desktop vs mobile? | Desktop-first — Caixa é desktop (decisão de dispositivo do projeto) |
| O split da tela de reserva precisa de BR própria? | **Sim** (decisão 2026-06-08): BR-RSV-019..022 são todas "pelo caixa"; o split estrutural fora do caixa não tinha regra canônica. A Fase 2 adiciona uma BR curta (ex.: **BR-RSV-026**) declarando que a divisão fora do fluxo de caixa é estrutural e a nova reserva **herda o `checkedInAt` da original** (não gera check-in). BR-RSV-022 e J14(caixa) permanecem como o fluxo do caixa (#5) |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (Caixa, divisão no check-in do dia do evento)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta (4 confirmadas + nome/contato editáveis + J14 corrigida)
- [x] Comportamento declarativo, não prescritivo (sem endpoint/types/coleções)
- [x] Edge cases identificados (item indivisível, conservação, target≤0)
- [x] Não-objetivos previnem scope creep (merge, 3+ lados, tabela rica, realtime)
- [x] Decisão mobile vs desktop registrada (desktop-first, Caixa)
