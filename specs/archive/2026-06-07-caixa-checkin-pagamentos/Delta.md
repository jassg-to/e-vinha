# Delta: caixa-checkin-pagamentos

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas porque esta feature modifica comportamento existente.

## ADICIONADO

- Endpoint de registro de pagamento para uma reserva (sub-rota de `/reservas/{reservaId}`) — RSV-011/012
- Endpoint de fazer check-in (`checkedInAt = agora`) — RSV-013
- Endpoint de desfazer check-in (`checkedInAt = null`) — RSV-014
- Ações inline de check-in e registro de pagamento na lista de reservas (UI desktop)

## MODIFICADO

- **`DeleteReserva`** — atualmente aceita cancelar qualquer reserva, independentemente de `checkedInAt` (RSV-015 deferida, comentário de divergência temporária presente). → Agora rejeita com 409 se `checkedInAt != null`; comentário de divergência removido.
- **Lista de reservas** (`/almoco/eventos/[id]/reservas/+page.svelte`) — atualmente exibe nome e A pagar estático (payments sempre vazio). → Agora exibe A pagar dinâmico descontando pagamentos reais + ações de check-in e pagamento em cada linha.
- **`aPagar` no read** — a fórmula já existe; agora `payments[]` tem valores reais, então o A pagar diminui conforme pagamentos são registrados.

## REMOVIDO

- Comentário de divergência temporária em `DeleteReserva` referente ao RSV-015 deferido da mordida #1 (a trava é ativada nesta mordida).
