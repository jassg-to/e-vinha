# Delta: reservas-base

> Delta de especificação — o que muda em relação ao sistema atual.
> A entidade `Reserva` é nova (greenfield), mas a mordida **consome** estruturas existentes
> (`Evento`, `Produto`) e **ativa** comportamento hoje inerte (cascade de reservas). Por isso há delta.

## ADICIONADO

- **Entidade `Reserva`** como subcoleção `eventos/{id}/reservas/{reservaId}`: `name`, `contact` (string), `items[]`, `productItems[]`, `extraCharge`, `payments[]` (vazio nesta mordida), `checkedInAt` (`null` nesta mordida), audit fields.
- **Item de prato** `(type, mode, adults, children, notes)` com validações RSV-003/004/005.
- **ProductItem** dentro da reserva, com snapshot `name`/`price` do produto (PRD-008).
- **Operações novas (via backend, Admin SDK, transacionais):** criar reserva (POST), **editar reserva por full-array replace** (PATCH de `name`/`contact`/`items[]`/`productItems[]`/`extraCharge` — servidor calcula delta e aplica numa transação), cancelar reserva (DELETE, hard delete + restauração) — cada uma com um audit `entityType="reserva"` na mesma transação (AD-002).
- **Unicidade de identidade por evento:** `name` (normalizado) e `contact` não-vazio únicos no evento, na criação e na edição; dispensável por `force`.
- **Override unificado (`force`):** um único parâmetro dispensa todos os gates de capacidade/estoque/abertura/duplicidade; capacidade de prato (`meat/veganRemaining`) vai negativa (consistente com EVT-019), mas `remaining` de produto fica com **piso em 0** (Opção C — sentinel `-1`=ilimitado preservado; devolução em 0 = reembolso de venda a descoberto).
- **Cálculo "A pagar"** derivado (RSV-009) — sem campo persistido.
- **UI:** formulário de criação de reserva (mobile-first) + visão mínima de reserva para add/remove/cancel. Smoke e2e de submit (AD-023).

## MODIFICADO

- **`Evento.meatRemaining` / `Evento.veganRemaining`:** *hoje só escritos na criação/edição do evento (EVT-007) e nunca consumidos* → *agora decrementados ao criar reserva / adicionar item e restaurados ao remover item / cancelar reserva, em transação Firestore (RSV-006/007/017/024/025)*. Os contadores passam a poder ir **negativos** quando o override do Caixa é usado (RSV-008/EVT-012/013).
- **`Produto.remaining`:** *hoje só escrito via CRUD de produto e derivável como "vendido" sempre 0 (PRD-011)* → *agora decrementado ao incluir productItem e restaurado (aditivo) ao remover/cancelar, exceto `remaining = -1` (PRD-005/006/007)*. `remaining = 0` passa a bloquear inclusão de productItem pela via normal. **Sob `force` o `remaining` de produto fica com piso em 0 — nunca negativo (Opção C, decisão do user 2026-06-05)**, para preservar o sentinel `-1` = ilimitado; devolução a um produto em `remaining == 0` é entendida como reembolso de venda a descoberto. Diferente de `meat/veganRemaining`, que **vão negativos** sob `force` (sem sentinel).
- **`DeleteEvento` cascade (`service.go`):** *hoje itera `eventos/{id}/reservas` que está sempre vazia — `ReservasRemovidas` é sempre 0* → *agora pode encontrar reservas reais; `ReservasRemovidas` pode ser > 0 e a confirmação da UI (EVT-028) passa a reportar contagem real*. O comportamento de código já existe; muda só o dado em runtime. **Verificar** que o cascade existente deleta documentos de reserva corretamente dentro da transação (e não precisa restaurar contadores — o evento inteiro some).

## REMOVIDO

- Nada. Nenhum requisito existente deixa de valer.

## Divergência temporária (documentar em comentário no código)

- **RSV-015** (reserva com check-in não pode ser cancelada): o gancho **não é ativável** nesta mordida porque `checkedInAt` é sempre `null` (check-in é #2). Deixar o cancelamento sem a trava aqui e documentar — a trava entra com o check-in na mordida #2. Padrão consistente com o gancho AGD-009 do ROADMAP.
