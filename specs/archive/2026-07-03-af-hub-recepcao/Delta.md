# Delta: Atendimento Fraterno — Hub de subtelas + tela de Recepção do dia

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.

## ADICIONADO

- Hub de subtelas em `/atendimento` no padrão do hub do Almoço: cards Recepção e Agendamentos ativos; Passes e Serviços mensais desabilitados ("em breve").
- Tela `/atendimento/recepcao`: lista exclusivamente os agendamentos de hoje (walk-ins e cancelados inclusos), com nome, slot, status e origem do item, ações rápidas de chegada (`confirmado`/reverter/`no-show`), registro de encaixe, e atalhos "remarcar" e "marcar consulta seguinte" que navegam à gerência com o formulário de novo agendamento pré-preenchido.
- Indicação de origem por item na lista do dia (agendamento regular vs encaixe), preparando a lista unificada com passes (mordida #9).

## MODIFICADO

- **Abrir `/atendimento` exibe a lista de todos os agendamentos com formulários de criação/edição** → **abrir `/atendimento` exibe o hub de subtelas; a lista de gerência passa a viver em `/atendimento/agendamentos`**.
- **Operação de porta (chegada/ausência) feita na mesma tela de gerência** → **operação de porta feita na tela de Recepção, focada no dia de hoje; a gerência mantém as mesmas ações, sem mudança de comportamento**.

## REMOVIDO

- Nada — nenhuma capacidade existente é retirada; a tela de gerência muda apenas de rota.
