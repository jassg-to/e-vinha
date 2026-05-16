# Analyst: reservas-base (Almoço Fraterno)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> Mordida #1 do `specs/ROADMAP.md`. Depende de almoco-evento ✅ e almoco-produtos ✅.

## Objetivo

**Escopo:** Large

Criar a entidade `Reserva` e o **motor de capacidade** do Almoço Fraterno — o núcleo do módulo. Atende a persona **Reservador da Feijoada** (`roles.almoco: "membro"`, mobile-first), que reserva pratos antecipadamente, e estabelece as transações de capacidade que o **Caixa** (mesma role, desktop) e a **Cozinha** vão operar sobre nas mordidas seguintes.

Hoje `Evento` tem `meatRemaining`/`veganRemaining` e `Produto` tem `remaining`, mas **nada os consome** — não existe quem reserve um prato. Esta mordida fecha esse laço: reservar decrementa, cancelar/remover restaura, tudo em transação Firestore com audit atômico (AD-002).

## Escopo

**Incluído:**
- Modelagem da entidade `Reserva` como subcoleção `eventos/{id}/reservas/{reservaId}` (decisão já pré-comprometida pelo código existente — ver Questões resolvidas Q1).
- **Criar reserva** com `name`, `contact` (string sempre, nunca null — RSV-002), `items[]`, `productItems[]`, `extraCharge`; `checkedInAt` nasce `null`; `payments[]` nasce vazio (RSV-001).
- **Validações de item de prato** `(type, mode, adults, children, notes)`: unicidade `(type, mode)` (RSV-004), meia-entrada só presencial (RSV-005/EVT-023), `adults ≥ 1` exceto se `children > 0`, `children = 0` em modos takeout (RSV-003).
- **Transação de capacidade na criação** (RSV-006/007): decrementa `meatRemaining` (tipos `tradicional|simples`) ou `veganRemaining` (`vegana`) por `Σ(adults+children)`; rejeita negativo (EVT-012/013) **exceto** override (RSV-008).
- **Decremento de estoque de produto** ao incluir `productItem` (PRD-005): `remaining -= quantity`, exceto `remaining = -1`; rejeita quando `remaining = 0` (PRD-006); snapshot de `name`/`price` no item (PRD-008).
- **Cálculo de "A pagar"** (RSV-009): Σ preço dos itens (tabela do evento EVT-021/022/023) + Σ `productItem.price × quantity` + `extraCharge` − Σ pagamentos (pagamentos sempre vazios nesta mordida).
- **Editar reserva existente** via PATCH que **substitui o conjunto mutável inteiro** (`name`, `contact`, `items[]`, `productItems[]`, `extraCharge`) numa única transação (decisão Q10 — full-array replace): o servidor calcula o **delta** entre o estado antigo e o novo e aplica a `remaining` do evento e dos produtos de uma vez (RSV-023/024/025/026, PRD-005/007). Um audit por edição.
- **Editar `name`/`contact`** de reserva existente é permitido (decisão Q8) e entra pelo mesmo PATCH.
- **Unicidade de identidade por evento** (decisão Q8): rejeitar criar/editar reserva cujo `name` (normalizado) **ou** `contact` não-vazio colida com outra reserva do mesmo evento. Contato vazio é isento (múltiplos permitidos — RSV-002). É um gate dispensável por override (ver Q8 abaixo).
- **Cancelamento** de reserva (RSV-017/018): restaura `meatRemaining`/`veganRemaining` + `remaining` de cada produto (ignora `remaining = -1`), em transação; **hard delete** do documento (decisão Q4) — histórico fica na coleção de auditoria; confirmação obrigatória na UI.
- **Gate de criação/edição:** respeitar `reservationsOpen` (EVT-014), capacidade de prato (EVT-012/013) e estoque de produto (PRD-006) — bloqueio na visão do Reservador, **override explícito único** na visão do Caixa que dispensa todos esses gates de uma vez (decisão Q5).
- **Janela de edição de 90 dias** (BR-ACL-014) aplicada a criar/editar/cancelar reserva.
- **UI mínima:** formulário de criação de reserva (Reservador, mobile-first) + visão de reserva onde se adiciona/remove item/productItem e se cancela (com confirmação). Smoke e2e de submit obrigatório (AD-023, L-001).

**Excluído (não-objetivos):**
- **Pagamentos** (`payments[]`, métodos, doação implícita) — RSV-010/011/012 → mordida #2.
- **Check-in** (`checkedInAt` setado/desfeito, trava de cancelamento de reserva com check-in, sinal "não chegaram") — RSV-013/014/015/016 → mordida #2. Nesta mordida `checkedInAt` é sempre `null`.
- **Tabela rica do caixa** (compacta, filtros, busca, ordenação) — CXA-005/006 → mordidas #2 (lista mínima) e #5 (tabela).
- **Divisão de reserva** — RSV-019/020/021/022 → mordida #3.
- **Realtime `onSnapshot`** sobre reservas — a infra de listener nasce na #4; esta mordida usa refetch após mutação (AD-024).
- **Walk-in dine-in com pools** (`*_walkin_remaining`) — EVT-015..020 → mordida #4. (Reservas criadas no dia pelo Caixa entram pelo fluxo normal de criação + override, sem pools.)

## Comportamento

Declarativo. "Quando X acontece, o sistema deve Y."

**Criação**
- Quando um membro de `roles.almoco` cria uma reserva com itens de prato, o sistema deve decrementar `meatRemaining`/`veganRemaining` do evento conforme o tipo, na mesma transação que grava a reserva e o audit.
- Quando a reserva inclui productItems, o sistema deve decrementar o `remaining` de cada produto correspondente (exceto ilimitado), e copiar `name`/`price` do produto como snapshot no item, na mesma transação.
- Quando os itens fariam `meatRemaining`/`veganRemaining` ir abaixo de zero (ou já estão em 0), o sistema deve rejeitar — exceto se a requisição traz override explícito, caso em que cria a reserva e deixa o contador ir negativo.
- Quando um produto tem `remaining = 0`, o sistema deve rejeitar a inclusão daquele productItem pela via normal — exceto override explícito, que cria e aplica **piso em 0 ao `remaining`** (Opção C, decisão do user 2026-06-05; não vai negativo — preserva o sentinel `-1`=ilimitado). A capacidade de prato sob override **vai negativa** (sem sentinel); só o `remaining` de produto tem piso em 0.
- Quando `reservationsOpen = false`, o sistema deve rejeitar a criação pela via normal — exceto override explícito.
- Quando a reserva tem dois itens com o mesmo `(type, mode)`, o sistema deve rejeitar (RSV-004).
- Quando um item em modo takeout traz `children > 0`, o sistema deve rejeitar (RSV-005/EVT-023).
- Quando um item tem `adults = 0` e `children = 0`, o sistema deve rejeitar (RSV-003).
- Quando o `name` (normalizado: trim + casefold + sem acentos) ou o `contact` não-vazio coincide com outra reserva do mesmo evento, o sistema deve rejeitar pela via normal — exceto override explícito; nesse caso a UI deve avisar que é duplicata de nome/contato antes de forçar (decisão Q8).

**Edição de reserva existente (PATCH full-array)**
- Quando um membro edita uma reserva, o sistema deve receber o conjunto desejado completo (`name`, `contact`, `items[]`, `productItems[]`, `extraCharge`), calcular o **delta** de prato por tipo (`Σ novo − Σ antigo`) e o delta de cada produto, e aplicar a `meatRemaining`/`veganRemaining` e `remaining` numa única transação com um audit.
- Quando o novo conjunto excede a capacidade de prato ou inclui productItem de produto esgotado, o sistema deve rejeitar pela via normal — exceto override explícito (mesmos gates da criação).
- Quando o delta de um produto é positivo (item retirado), o sistema deve restaurar `remaining` (exceto ilimitado); quando negativo (item somado), decrementar.
- ProductItems que permanecem mantêm seu snapshot `name`/`price` original; productItems novos recebem snapshot no momento da edição (PRD-008).
- Todas as validações de item de prato (RSV-003/004/005) revalidam sobre o conjunto novo.

**Cancelamento**
- Quando um membro cancela uma reserva, o sistema deve restaurar `meatRemaining`/`veganRemaining` conforme os itens e o `remaining` de cada produto (ignorando ilimitado), e remover a reserva, tudo na mesma transação com audit.
- Quando o membro pede cancelamento, a UI deve exibir diálogo de confirmação antes de chamar a API (RSV-018).

**Cálculo e leitura**
- Quando a reserva é lida, o sistema deve calcular "A pagar" = Σ preço dos itens (por modo, tabela do evento) + Σ productItems + `extraCharge` − Σ pagamentos.
- Quando o item é presencial e tem `children > 0`, o preço de cada criança é `precoPresencial / 2` (EVT-021).

**Acesso**
- Quando o ator não tem `roles.almoco`, o sistema deve rejeitar (403) antes de qualquer I/O Firestore.
- Quando o evento alvo tem `date` anterior a hoje−90 dias, o sistema deve rejeitar mutações (somente leitura — BR-ACL-014).

## Regras e restrições

- `actorUID` sempre de `middleware.UIDFromContext` — nunca do body (AD-001).
- Permissão (`roles.almoco`) e janela de 90 dias checadas **antes** de qualquer I/O Firestore.
- Toda mutação que altera estado grava mutação + audit na **mesma** transação (AD-002). `entityType = "reserva"`.
- Capacidade e estoque manipulados exclusivamente dentro de `RunTransaction` (leitura-decisão-escrita): ler `remaining` atual, decidir, escrever — nunca decremento cego (corrida de duas reservas simultâneas no último prato).
- `contact` é sempre string; string vazia = sem contato; `null` nunca usado (RSV-002).
- Produtos `remaining = -1` nunca são tocados em nenhuma operação (PRD-005/007).
- Strings de UI e mensagens de erro da API em pt-BR. Valores monetários em centavos de CAD (int). Datas ISO-8601 no wire.
- Mobile-first no formulário de criação (Reservador). Operações de caixa (add/remove, override) são desktop por persona, mas a tabela rica fica para #2/#5 — esta mordida entrega só a visão mínima de reserva necessária para exercitar add/remove/cancel.
- Override é um **parâmetro explícito da requisição** (não um papel): qualquer `roles.almoco` pode enviá-lo; a UI do Reservador não expõe a opção, a do Caixa expõe (consistente com "UI avisa, API aceita"). Ver Q2.
- **Um único `force`** dispensa todos os gates de criação/edição de uma vez (decisão Q5/Q8): capacidade de prato (vai negativo), `reservationsOpen = false`, estoque de produto `remaining = 0` (piso em 0 — Opção C, **não** vai negativo) e checagem de duplicidade `name`/`contact`. Padrão consistente com EVT-019. Validações estruturais (RSV-003/004/005: `(type,mode)` único, meia-entrada presencial, item não-vazio) **nunca** são dispensadas por `force` — são integridade do dado, não capacidade.
- **Unicidade de identidade por evento:** `name` normalizado (trim + casefold + **remoção de acentos**, ex.: "José Antônio" ≡ "jose antonio") e `contact` não-vazio são únicos dentro do evento na criação e na edição. `contact` vazio é isento. Gate dispensável por `force` — mas a UI **deve avisar explicitamente que é nome (ou contato) duplicado** antes de permitir forçar (decisão Q8.4).

## Edge cases

| Cenário                                                         | Comportamento esperado                                                                                                          |
| --------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------- |
| Reserva sem nenhum item de prato nem productItem                | Rejeitar — reserva deve ter ao menos um item (decisão Q7); reserva só-com-bebida é válida                                       |
| Item `(tradicional, aqui)` duplicado na mesma reserva           | Rejeitar (RSV-004)                                                                                                              |
| Item `(vegana, takeout-completa)` com `children = 2`            | Rejeitar (RSV-005/EVT-023)                                                                                                      |
| Criar com `meatRemaining = 0` sem override                      | Rejeitar (EVT-012)                                                                                                              |
| Criar com `meatRemaining = 0` com override                      | Criar; `meatRemaining` vai negativo; UI sinaliza excesso (RSV-008)                                                              |
| productItem de produto com `remaining = 0`                      | Rejeitar pela via normal; com override cria e `remaining` fica com **piso em 0** (Opção C, decisão do user 2026-06-05 — não vai negativo; preserva o sentinel `-1`=ilimitado). Devolução posterior a esse produto em 0 = reembolso de venda a descoberto |
| productItem de produto `remaining = -1` (ilimitado)             | Aceitar; `remaining` não é tocado (PRD-005)                                                                                     |
| Preço de criança com `precoPresencial` ímpar (ex.: 1501)        | Divisão inteira / floor → `750` (decisão Q6)                                                                                    |
| Criar/editar com `name` ou `contact` igual a outra reserva do evento | Rejeitar pela via normal; com override permite (ex.: dois convidados homônimos legítimos) — decisão Q8                     |
| Dois walk-ins com `contact` vazio no mesmo evento               | Aceitar — contato vazio é isento da unicidade (RSV-002)                                                                         |
| Cancelar reserva cujos produtos foram editados/excluídos depois | Restaurar capacidade do evento sempre; restaurar `remaining` (aditivo) só de produto que ainda existe e não é ilimitado (`remaining != -1` ≡ `≥ 0` sob Opção C — produto nunca é negativo). Devolução a produto em 0 = reembolso de venda a descoberto (Q4) |
| Duas reservas concorrentes no último prato                      | `RunTransaction` serializa; a segunda recebe rejeição (ou override) — sem contador negativo acidental                           |
| Mutação em evento com `date < hoje−90d`                         | Rejeitar 403/409 (BR-ACL-014)                                                                                                   |
| `extraCharge` negativo                                          | Rejeitar — `extraCharge ≥ 0`, sem desconto nesta mordida (decisão Q3)                                                          |
| Excluir evento futuro com reservas reais                        | Cascade já existente deleta reservas + restaura nada (evento some inteiro) — `ReservasRemovidas > 0` agora possível (ver Delta) |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| **Q1.** Subcoleção vs coleção raiz para `Reserva`? | **Subcoleção** `eventos/{id}/reservas/{reservaId}`. Já pré-comprometido: `service.go` tem `reservasSub = "reservas"` e o `DeleteEvento` cascade já itera `ref.Collection(reservasSub)`. Segue AD-024 (mesmo padrão de `Produto`), cascade trivial. **Resolvido pelo código.** |
| **Q2.** Como a API distingue "Caixa força" de "Reservador normal" se ambos são `roles.almoco: "membro"`? | A API **não** distingue por papel (BR-ACL-005/006: papel único). Override é **parâmetro explícito da requisição** (ex.: `force: true`); a UI do Caixa expõe, a do Reservador não. Confirmado pela persona Caixa ("permissão explícita para ignorar limites") vs Reservador ("não pode forçar"). **Resolvido pelas personas.** Nome exato do campo → Architect. |
| Não há formulário público anônimo. "Formulário público" (EVT-014) = a visão de criação do Reservador dentro do app autenticado. | Toda escrita passa pelo backend com `actorUID` (CLAUDE.md). Sem login de convidado. **Resolvido.** |

## Questões — decisões do user (Q3–Q10 confirmadas 2026-06-04)

- **Q3 — `extraCharge`:** ✅ `extraCharge ≥ 0`; sem desconto nesta mordida. *(De acordo.)*
- **Q4 — Cancelamento:** ✅ **Hard delete** + restauração de contadores na mesma transação; sem campo `status`. Fricção mínima; histórico fica na coleção de auditoria. *(Confirmado.)*
- **Q5 — Override de produto esgotado:** ✅ Resolvido em favor da **simplicidade/reuso**: um único `force` dispensa todos os gates (capacidade de prato, `reservationsOpen`, `remaining = 0` de produto, duplicidade). Mesmo conceito, mesmo código. *(User: "o que for mais simples; se reaproveitar o mesmo código, melhor.")* **Refinamento 2026-06-05 (Opção C, durante harden):** capacidade de prato vai negativa sob `force` (como EVT-019, sem sentinel), mas o `remaining` de **produto** fica com **piso em 0** (não vai negativo) — porque `remaining = -1` é o sentinel de "ilimitado" e deixar produto ir a `-1` por venda a descoberto o aliasaria. Devolução a produto em `remaining == 0` = reembolso de venda a descoberto. Ver Architect decisão 5.
- **Q6 — Meia-entrada:** ✅ Divisão inteira (floor): `1501 → 750`. *(Ok.)*
- **Q7 — Reserva vazia:** ✅ Rejeitar; ao menos um item (prato ou productItem). Só-bebida é válido. *(Confirmado.)*
- **Q8 — Editar `name`/`contact`:** ✅ **Permitido agora** (mudou de "fora de escopo"), pelo mesmo PATCH. **Nova regra:** rejeitar se duplicar `name` **ou** `contact` no mesmo evento. *(User decidiu incluir.)* → ver Pendências abaixo.
- **Q9 — Range de BR / cancelamento:** ✅ Cancelamento (RSV-017/018) **incluído**; RSV-015 (trava de check-in) **deferida** para #2 com divergência documentada em comentário (padrão AGD-009). *(Confirmado.)*
- **Q10 — Granularidade de edição:** ✅ **Full-array replace** — um PATCH substitui `name`/`contact`/`items[]`/`productItems[]`/`extraCharge`; servidor calcula o delta e aplica numa transação, um audit. *(User prefere; isola a transação e simplifica o audit. Tabela de tradeoffs entregue na conversa.)*

### Detalhes da regra de unicidade da Q8 (confirmados 2026-06-04)

1. ✅ **Vale na criação e na edição.**
2. ✅ **Contato vazio é isento** (vários walk-ins sem contato coexistem — RSV-002).
3. ✅ **Nome comparado normalizado:** trim + casefold + **remoção de acentos** ("José" ≡ "jose").
4. ✅ **`force` dispensa a duplicidade** — porém a **UI deve avisar que é nome/contato duplicado** antes de permitir forçar (não é override silencioso).

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (Reservador da Feijoada; motor de capacidade)
- [x] Fronteiras de escopo explícitas — pagamentos/check-in/tabela/divisão/realtime/walk-in fora
- [x] Todas as ambiguidades resolvidas — Q1–Q10 + os 4 detalhes da unicidade (Q8) confirmados
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (form mobile-first; caixa desktop, tabela deferida)
