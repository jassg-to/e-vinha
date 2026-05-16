# Analyst: Lista de pagamentos com revogação e edição

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Complex

Hoje, registrar um pagamento (na lista de reservas ou no caixa) apenas decrementa o "A pagar" — não há
nenhum feedback visual de **quais** pagamentos já foram lançados, nem como corrigir um lançamento errado.
O `payments[]` é append-only: um valor digitado errado ou no método errado fica preso para sempre,
distorcendo o "A pagar" e a conciliação do fundo de caixa (BR-ALM-CXA-015, que soma pagamentos `dinheiro`).

Esta mudança atende o **caixa/reservador** (persona operando o balcão e o planejamento) dando-lhe:
visibilidade dos pagamentos efetuados e a capacidade de **revogar** ou **editar** um lançamento — espelhando
a lista de pratos já escolhidos, que o usuário já consegue ver e remover item a item.

## Escopo

**Incluído:**
- Lista visível dos pagamentos já registrados de uma reserva, uma entrada por pagamento, exibindo
  **método + valor** (espelhando a lista de pratos escolhidos).
- A lista aparece nas **duas telas que hoje registram pagamento**: a lista de reservas
  (`almoco/eventos/[id]/reservas`) e o caixa (`almoco/caixa`), junto ao formulário de pagamento.
- **Revogar** um pagamento específico da lista (remove o lançamento e recalcula "A pagar"), com confirmação.
- **Editar** um pagamento específico no lugar (alterar método e/ou valor), com recálculo de "A pagar".
- Audit atômico para cada revogação e cada edição (mesma transação da mutação).

**Excluído (não-objetivos):**
- Adicionar timestamp, autor ou ID ao modelo `Payment` — decisão explícita do usuário: a lista mostra
  **só método + valor**. O modelo `Payment = {method, amount}` permanece inalterado.
- Lista de pagamentos na tela de **detalhe** da reserva (`reservas/[reservaId]`) — essa tela não registra
  pagamento hoje e fica fora de escopo. Manter os pagamentos editáveis em dois locais (lista + caixa) já é a
  superfície de concorrência que o conflito 409 blinda; um terceiro local multiplicaria isso sem ganho.
- Mudar a regra de cálculo de "A pagar" (BR-ALM-RSV-009) ou a semântica de doação (BR-ALM-RSV-010).
- Mudar o comportamento de conservação de pagamentos na divisão (BR-ALM-RSV-021).
- Histórico/trilha de pagamentos revogados visível na UI (o audit no Firestore já é a trilha).

## Comportamento

Declarativo — o "como" é Fase 2.

- Quando uma reserva possui um ou mais pagamentos registrados, o sistema deve exibir uma lista desses
  pagamentos, uma entrada por pagamento, cada uma mostrando o método e o valor.
- Quando uma reserva não possui nenhum pagamento, o sistema não deve exibir lista (ou exibe um estado vazio
  discreto), espelhando o comportamento da reserva sem itens.
- Quando o usuário solicita revogar um pagamento da lista, o sistema deve pedir confirmação antes de efetivar.
- Quando o usuário confirma a revogação de um pagamento, o sistema deve remover **exatamente aquele**
  lançamento da reserva e recalcular o "A pagar".
- Quando o usuário edita um pagamento (método e/ou valor) e confirma, o sistema deve atualizar **exatamente
  aquele** lançamento no lugar e recalcular o "A pagar".
- Quando uma revogação ou edição é efetivada, o sistema deve registrar audit na mesma operação atômica da
  mutação.
- Quando os `payments[]` da reserva mudaram entre a carga do cliente e a tentativa de revogar/editar (race
  condition entre dois pontos editando a mesma reserva), o sistema deve **detectar a divergência e falhar com
  conflito** — sem aplicar a operação à entrada errada — e a UI deve orientar o usuário a recarregar.
- Quando o "A pagar" muda em decorrência de revogação/edição, o sistema deve refletir o novo valor
  (incluindo voltar a "devendo" se um pagamento foi removido, ou a "doação" se passou a haver excesso).
- Na tela de caixa (realtime), as mudanças feitas por revogação/edição devem aparecer ao vivo via
  `onSnapshot`, sem recarregar a página, consistente com o registro de pagamento atual.
- Na tela de lista de reservas (não-realtime), a reserva atualizada deve substituir a anterior na lista
  após a resposta do backend, consistente com o registro de pagamento atual.

## Regras e restrições

- Sempre validar `actorUID` via `middleware.UIDFromContext`; permissão (`requireAlmoco`) antes de qualquer
  I/O Firestore.
- Revogação e edição são mutações que alteram estado → **mutação + audit no mesmo batch/transaction** (AD-002).
- O audit é a trilha canônica de quem/quando de cada pagamento (o doc de audit já grava `actorUid` +
  `timestamp`; por isso `Payment` não carrega esses campos). Logo, a `action` do audit de revogação e de
  edição deve ser **descritiva e distinta** — diferenciar revogação de edição e, na edição, registrar o
  antes→depois (método/valor) — para que a trilha seja suficiente sem metadados no `Payment`.
- Revogação e edição respeitam a **mesma janela de edição** do evento que o registro de pagamento hoje
  (`checkEditWindow`).
- O modelo `Payment` permanece `{method, amount}` — sem novos campos (decisão do usuário).
- Como `Payment` não tem identidade própria, a identidade de um pagamento para revogar/editar é **posicional**
  (sua posição no array `payments[]`). A operação deve atingir a entrada exata escolhida pelo usuário, mesmo
  que haja entradas idênticas (ex.: dois pagamentos `dinheiro` de $20,00).
- Validação de edição idêntica à do registro: método ∈ {dinheiro, square, etransfer} e valor > 0
  (BR-ALM-RSV-011/012; `validatePaymentPayload`).
- A conservação de pagamentos na **divisão** (BR-ALM-RSV-021) não muda. Revogar/editar é uma operação
  deliberada que **altera** o total pago da reserva — diferente da divisão, que conserva.
- Strings de UI e mensagens de erro da API em pt-BR.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Pagamentos idênticos (dois `dinheiro` $20) | Revogar/editar atinge exatamente a entrada escolhida pela posição, não a primeira coincidente |
| Revogar o único pagamento / todos | `payments` volta a vazio; "A pagar" volta ao total; lista some |
| Editar valor para 0 ou negativo | Rejeitado (mesma validação do registro: valor > 0) |
| Editar para método inválido | Rejeitado (método ∈ {dinheiro, square, etransfer}) |
| Revogação/edição com "A pagar" virando negativo | Permitido — vira doação (BR-ALM-RSV-010), sem regra especial |
| Revogação/edição fora da janela de edição do evento | Rejeitado, igual ao registro (`checkEditWindow`) |
| Pagamento em reserva resultante de divisão | Revogar/editar opera só na entrada local da reserva; não afeta o outro lado |
| Concorrência (realtime): dois pontos editando `payments[]` da mesma reserva | Concorrência otimista: a operação leva o estado esperado do alvo; se o array divergiu entre carga e ação, **rejeita com conflito (409)** sem mutar — não aplica à entrada errada. Mecanismo exato (`updatedAt` vs entrada esperada) é Fase 2 |
| Reserva não encontrada / pagamento inexistente na posição | Erro tratado (404/400), sem mutação parcial |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Como funciona "corrigir" um pagamento? | **Editar valor/método no lugar** (além de revogar). Duas operações: revogar e editar. |
| O que cada entrada da lista exibe? | **Só método + valor.** Sem timestamp, autor ou ID — modelo `Payment` inalterado. |
| Revogar exige confirmação? | **Sim** — confirmação antes de efetivar, espelhando o cancelamento de reserva (BR-ALM-RSV-018). |
| Em quais telas a lista aparece? | Lista de reservas + caixa (as duas que já registram pagamento). Detalhe da reserva fora de escopo. |
| Como identificar o pagamento alvo sem ID/timestamp? | Identidade **posicional** (índice no array). |
| O que fazer em race condition entre dois pontos editando `payments[]`? | **Detectar e falhar com conflito (409)** via concorrência otimista — não aplicar à entrada errada. Mecanismo exato é Fase 2. |
| A divisão muda? | Não — conservação de pagamentos (BR-ALM-RSV-021) permanece. Revogar/editar é operação deliberada que altera o total. |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (caixa/reservador; visibilidade + correção de pagamentos)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta (concorrência posicional delegada explicitamente à Fase 2 como edge case de design, não como ambiguidade de requisito)
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (ver nota abaixo)

> **Mobile vs desktop:** o caixa é desktop (tabela compacta, BR-ALM-CXA-005); a lista de reservas é
> mobile-first (planejamento/reservador). A lista de pagamentos deve funcionar nos dois contextos —
> sem tablets ([memory: project_device_decisions]).
