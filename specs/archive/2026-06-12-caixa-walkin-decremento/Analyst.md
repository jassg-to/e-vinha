# Analyst: Caixa — ajuste automático das vagas de walk-in

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> Mordida brownfield deferida da #4 (`cozinha-walkin`): o **decremento/ajuste** das pools de walk-in
> (BR-ALM-EVT-018/019), que aquela mordida explicitamente deixou de fora ("as pools só são editadas
> diretamente pela cozinha; não há caminho que as decremente automaticamente").

## Objetivo

**Escopo:** Complex

A cozinha abre o dia setando as três pools de walk-in (`tradicionalWalkinRemaining`,
`simplesWalkinRemaining`, `veganWalkinRemaining`) = número de pratos dine-in que sobram além das
reservas, ou seja, **vagas para quem chega na hora**. Hoje esse número só muda quando a própria
cozinha o edita. Mas no dia do evento o **caixa** mexe nos pratos o tempo todo — registra walk-ins,
adiciona/remove itens de reservas existentes, cancela reservas — e nada disso reflete nas vagas. A
cozinha perde a noção de quanta folga ainda tem.

Esta mordida fecha o laço: faz a pool de cada tipo se comportar como um contador **vivo** de "pratos
dine-in ainda disponíveis", que cai quando o caixa cria um prato dine-in novo e sobe quando um prato
dine-in some — em paralelo ao `meatRemaining`/`veganRemaining`, mas medindo a folga do dia, não a
capacidade total.

Atende as personas **Caixa** (desktop, quem dispara as mudanças) e **Cozinha** (celular, quem lê as
vagas em tempo real — o fio realtime já existe desde `cozinha-walkin`).

## Escopo

**Incluído:**

- **Ajuste automático da pool por tipo, em modo dia.** Quando as pools estão alocadas
  (`tradicionalWalkinRemaining != null` — gate canônico de modo, BR-ALM-CXA-003) e uma operação de
  reserva muda a quantidade de pratos **dine-in**, a pool do tipo correspondente é ajustada na **mesma
  transação** que já atualiza `meatRemaining`/`veganRemaining` e grava o audit (AD-002). Operações
  cobertas:
  - **Criação de reserva** (`CreateReserva`): pool do tipo `-=` peso dine-in criado. Cobre o walk-in
    de balcão e qualquer pedido novo — o efeito independe da flag `walkIn` (que só decide
    `checkedInAt`); o que conta é o prato dine-in novo.
  - **Edição de reserva** (`UpdateReserva`): pool ajustada pelo **delta** `novo − antigo` de peso
    dine-in, por tipo. Adicionar item dine-in decrementa; remover incrementa; trocar o tipo de um item
    move as duas pools (uma sobe, a outra desce).
  - **Cancelamento de reserva** (`DeleteReserva`): pool do tipo `+=` peso dine-in cancelado (devolve os
    pratos à folga — decisão da dona do domínio).
- **Granularidade = peso de capacidade.** O ajuste usa `Σ quantidade × peso(categoria)` sobre os itens
  **dine-in** (`adulto`, `infantil`), com `infantil → 0.5` (mesmo peso de BR-ALM-EVT-009 que rege o
  `meatRemaining`). Consequência: **as pools passam a aceitar valores fracionários** — o campo deixa de
  ser inteiro e passa a `number | null` (Firestore `double`), espelhando `meatRemaining`. A cozinha
  pode ver "4.5 vagas".
- **Pool nunca bloqueia (BR-ALM-EVT-019).** O ajuste da pool sempre acontece e **pode ir a negativo**
  (sinal de overbooking) — não há gate de "vaga insuficiente". A pool não tem nada a ver com o gate de
  capacidade existente (`meatRemaining < 0` ainda bloqueia salvo `force`); são contadores
  independentes. A UI do caixa **deve avisar** quando uma mudança empurra a pool a negativo, mas o
  aviso é informativo e não impede a operação.
- **Revisão de business rules.** BR-ALM-EVT-018 e BR-ALM-EVT-019 são reescritas para refletir o escopo
  ampliado (de "só o registro de walk-in, −1" para "qualquer mudança de prato dine-in no caixa em modo
  dia, por `Σ quantidade × peso`"). Ver Delta.md.
- **Frontend — tolerância a fracionário.** Onde as pools são exibidas (cozinha e o display read-only do
  caixa, ambos vindos de `cozinha-walkin`) o número fracionário deve renderizar corretamente. O fio
  realtime (`onSnapshot` no doc do evento) já propaga a mudança sem reload — sem listener novo.
- **Stepper da cozinha: snap pro próximo inteiro + piso em zero.** Como o caixa agora pode deixar uma
  pool fracionária (4.5) ou negativa (overbooking), os botões +/− da cozinha deixam de fazer
  `atual ± 1` e passam a **saltar para o próximo inteiro na direção do clique** (`+` → próximo inteiro
  acima; `−` → próximo inteiro abaixo), com **piso em zero** (a cozinha nunca seta abaixo de 0; o backend
  já rejeita negativo nessa rota). Assim a cozinha sempre volta a um inteiro limpo com um clique, mesmo
  partindo de 4.5 ou de um valor negativo herdado do caixa. Decisão da dona do domínio (Elise,
  2026-06-12): "mais fácil de trabalhar assim".

**Excluído (não-objetivos):**

- **Reconciliação retroativa do baseline.** O número que a cozinha seta ao "abrir o dia" já embute as
  reservas pré-existentes. O ajuste automático só atua sobre mudanças **a partir** da alocação das
  pools — não recalcula nem reconcilia as reservas feitas na véspera contra a pool.
- **Comportamento na véspera.** Com pools em `null`, toda criação/edição/cancelamento mexe só em
  `meatRemaining`/`veganRemaining` como hoje; a pool é no-op (não há o que ajustar).
- **Itens takeout.** `pote` e `takeout-completo` **não** mexem na pool de walk-in — a separação
  dine-in/takeout pertence à folha de takeout (BR-ALM-CXA-003/004), não às vagas de panela.
- **Check-in, desfazer check-in, registro de pagamento.** Não mudam quantidade de pratos → não mexem
  na pool.
- **Divisão de reserva (`SplitReserva`).** É conservativa por definição (BR-ALM-RSV-020): só reatribui
  itens entre os dois lados, sem novo decremento de `meatRemaining`. A pool é **igualmente conservada**
  — divisão não a move.
- **Endpoint de edição manual da cozinha.** A superfície de API permanece como em `cozinha-walkin`
  (`PATCH /eventos/{id}/pools`, cozinha seta inteiros ≥ 0; o backend segue rejeitando negativo nessa
  rota). O que muda é só o **stepper do cliente** (ver Incluído abaixo) — o contrato HTTP não.
- **Endpoint novo.** Nada novo — o ajuste pega carona nas transações de reserva já existentes.
- **Folha de preparo de takeout** (#6 do ROADMAP).

## Comportamento

Declarativo.

**Gate de modo**

- Quando as pools do evento estão em `null` (véspera), qualquer criação/edição/cancelamento de reserva
  **não** deve mexer nas pools — só nos contadores de capacidade, como hoje.
- Quando as pools estão alocadas (modo dia, `tradicionalWalkinRemaining != null`), as operações abaixo
  devem ajustar a pool do tipo afetado, na mesma transação atômica que atualiza capacidade + audit.

**Ajuste por operação** (somente em modo dia)

- Quando o caixa **cria** uma reserva com pratos dine-in, o sistema deve decrementar a pool de cada
  tipo por `Σ quantidade × peso(categoria)` dos itens dine-in daquele tipo.
- Quando o caixa **edita** uma reserva, o sistema deve ajustar a pool de cada tipo pelo **delta**
  (`peso dine-in novo − peso dine-in antigo`) daquele tipo — negativo decrementa, positivo (remoção)
  incrementa.
- Quando o caixa **cancela** uma reserva, o sistema deve incrementar a pool de cada tipo por
  `Σ quantidade × peso(categoria)` dos itens dine-in cancelados daquele tipo.

**Mapeamento tipo → pool**

- `tradicional` → `tradicionalWalkinRemaining`; `simples` → `simplesWalkinRemaining`;
  `vegana` → `veganWalkinRemaining`. (Diferente de `meatRemaining`, que agrega tradicional+simples — a
  pool é por **tipo de prato**, como na visão da cozinha.)

**Granularidade e overbooking**

- Quando o item é `infantil`, o sistema deve mover a pool em `0.5 × quantidade` (mesmo peso da
  capacidade); `adulto` move `1.0 × quantidade`.
- Quando o ajuste levaria a pool abaixo de zero, o sistema deve **mesmo assim** persistir o valor
  negativo (sinal de overbooking, BR-ALM-EVT-019) — a pool nunca bloqueia a operação.
- Quando uma mudança no caixa empurra uma pool a negativo, a UI deve exibir aviso informativo, sem
  impedir a confirmação.

**Realtime**

- Quando a pool muda por uma ação do caixa, a alteração deve aparecer na visão da cozinha (e no display
  read-only do caixa) em tempo real, sem reload — via o `onSnapshot` no doc do evento já existente.

## Regras e restrições

- Validar `actorUID` via `middleware.UIDFromContext` e permissão (`requireAlmoco`) antes de qualquer
  I/O — invariante do projeto; as transações de reserva já fazem isso.
- O ajuste da pool acontece **na mesma transação** que atualiza `meatRemaining`/`veganRemaining` e grava
  o audit (AD-002). Não introduzir escrita separada.
- A pool e o gate de capacidade são **independentes**: o ajuste da pool não cria, remove nem altera o
  bloqueio de `meatRemaining`/`veganRemaining < 0` (que segue bloqueando salvo `force`). A pool nunca é
  motivo de rejeição (BR-ALM-EVT-019).
- Gate de modo derivado do estado, não da tela: `tradicionalWalkinRemaining != null` (BR-ALM-CXA-003).
  O backend não confia em flag de "sou o caixa" do cliente.
- Em modo dia, por construção ("abrir o dia" seta os três juntos — `cozinha-walkin`), as três pools são
  não-`null`. O ajuste é por tipo independentemente.
- Itens takeout (`pote`, `takeout-completo`) nunca entram no cálculo da pool.
- Tipo do campo das três pools migra de inteiro para fracionário (`*float64` no backend, `double` no
  Firestore, `number | null` no SPA) para comportar `infantil = 0.5`. A edição manual da cozinha
  continua aceitando inteiros ≥ 0.
- Localização: CAD, ISO-8601, 24h, pt-BR (BR-ALM-CXA-017) — invariante do projeto.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Véspera (pools `null`) + criar/editar/cancelar | Pool no-op; `meatRemaining`/`veganRemaining` mudam como hoje |
| Modo dia + novo pedido dine-in (walk-in ou planejado) | Pool do tipo `-=` peso dine-in; independe da flag `walkIn` |
| Modo dia + adicionar item dine-in a reserva existente | Pool do tipo `-=` peso do item adicionado (delta) |
| Modo dia + remover item dine-in de reserva existente | Pool do tipo `+=` peso do item removido (delta) |
| Modo dia + cancelar reserva inteira | Pool de cada tipo `+=` peso dine-in cancelado |
| Item `infantil` dine-in | Move a pool em `0.5 × quantidade` (pool fracionária) |
| Edição troca o tipo (ex.: tradicional → vegana) | `tradicionalWalkinRemaining += peso antigo`, `veganWalkinRemaining -= peso novo` |
| Item takeout (`pote`/`takeout-completo`) criado/removido | Pool inalterada (takeout não usa vaga de walk-in) |
| Reserva mista dine-in + takeout | Só a parcela dine-in move a pool |
| Ajuste levaria pool a negativo | Persiste negativo (overbooking, EVT-019); UI avisa; não bloqueia |
| `force` no gate de capacidade (`meatRemaining = 0`) | Operação prossegue; pool também se move (mais negativa); pool nunca é o bloqueador |
| Divisão de reserva (`SplitReserva`) | Pool **conservada** — divisão não a move (espelha conservação de capacidade, RSV-020) |
| Check-in / desfazer check-in / pagamento | Pool inalterada |
| Editar reserva criada na véspera, agora em modo dia | Pool move só pelo **delta**, não reconcilia o total pré-existente |
| Capacidade bloqueia (sem `force`, `meatRemaining < 0`) | Transação falha inteira → pool também não se move |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Granularidade do ajuste: por cabeça ou por porção? | **Por porção** — `Σ quantidade × peso(categoria)`, `infantil = 0.5`, espelhando `meatRemaining`. A pool passa a ser fracionária (Elise, 2026-06-12) |
| Cancelar reserva inteira devolve pratos à pool? | **Sim** — cancelamento = remoção de todos os itens; pratos dine-in voltam à pool (Elise, 2026-06-12) |
| O gatilho é a tela ou o estado? | **Estado** — modo dia (`tradicionalWalkinRemaining != null`), derivado no backend; não confia em flag de tela do cliente (Elise, 2026-06-12) |
| O efeito depende da flag `walkIn` da criação? | **Não** — a flag `walkIn` só decide `checkedInAt`; o que move a pool é o prato dine-in novo. Walk-in de balcão é só um `CreateReserva` em modo dia, coberto pela regra geral |
| Takeout mexe na pool? | **Não** — separação dine-in/takeout é da folha de takeout (CXA-003/004); a pool é folga de panela dine-in |
| A pool pode bloquear uma operação? | **Não** — sempre persiste, vai a negativo como overbooking (EVT-019); independente do gate de capacidade |
| Divisão de reserva move a pool? | **Não** — divisão é conservativa (RSV-020); pool conservada |
| Precisa de endpoint/listener novo? | **Não** — pega carona nas transações de reserva existentes; realtime via o `onSnapshot` do doc do evento de `cozinha-walkin` |
| EVT-018/019 precisam mudar? | **Sim** — reescritas para o escopo ampliado e granularidade por peso. Ver Delta.md |
| O stepper da cozinha muda com pools fracionárias/negativas? | **Sim** — +/− saltam pro próximo inteiro na direção do clique, com piso em zero. A cozinha trabalha em inteiros limpos; o endpoint não muda (Elise, 2026-06-12) |
| Há migração de dados na conversão `int`→`double`? | **Não** — todos os dados de eventos existentes (dev/test; almoço não foi a prod) são **descartados**, não migrados. Não há leitura de tipo misto a tratar (Elise, 2026-06-12) |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (Caixa dispara, Cozinha lê — folga viva de pratos dine-in)
- [x] Fronteiras de escopo explícitas — véspera, takeout, check-in, split, baseline retroativo e edição manual da cozinha ficam fora
- [x] Todas as ambiguidades resolvidas — granularidade, cancelamento e gatilho confirmados com a dona do domínio
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados (cross-type, fracionário, negativo, force, split, baseline)
- [x] Não-objetivos previnem scope creep (sem endpoint novo, sem reconciliação retroativa)
- [x] Decisão mobile vs desktop registrada (Caixa = desktop dispara; Cozinha = celular lê em realtime)
