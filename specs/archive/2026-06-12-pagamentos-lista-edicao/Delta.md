# Delta: Lista de pagamentos com revogação e edição

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe porque esta feature modifica comportamento existente (registro de pagamento append-only).

## ADICIONADO

- Lista visível dos pagamentos registrados de uma reserva (uma entrada por pagamento: método + valor),
  exibida na lista de reservas e no caixa, junto ao formulário de pagamento.
- Operação de **revogar** um pagamento específico de uma reserva (remove o lançamento, recalcula "A pagar",
  audit atômico), com confirmação na UI antes de efetivar.
- Operação de **editar** um pagamento específico no lugar (altera método e/ou valor, recalcula "A pagar",
  audit atômico).
- Identidade **posicional** de pagamento (índice no array `payments[]`) como base para revogar/editar —
  já que `Payment` não tem ID nem timestamp.

## MODIFICADO

- **Pagamentos eram append-only e invisíveis** (só decrementavam "A pagar", com chips de método distinto na
  tabela do caixa como único sinal) → **agora são visíveis entrada a entrada e mutáveis** (revogáveis e
  editáveis individualmente). O "A pagar" pode subir de volta quando um pagamento é revogado ou editado para
  menos.
- **A tabela do caixa exibia apenas os métodos distintos** (chips, sem valor, sem ação) → continua exibindo
  o resumo de métodos na linha compacta, **e** passa a oferecer a lista detalhada com valor + ações na área
  expandida de pagamento.

## REMOVIDO

- Nada removido. O registro de pagamento (POST de um ou mais `{method, amount}`), a conservação na divisão
  (BR-ALM-RSV-021) e o cálculo de "A pagar" (BR-ALM-RSV-009/010) permanecem como estão.
