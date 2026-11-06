# Delta: af-agendamentos-atendente

> Delta de especificação — o que muda em relação ao sistema atual (#8a `af-recepcao-base` + refinamento `af-hub-recepcao`).
> Existe apenas quando esta feature modifica comportamento existente.

## ADICIONADO

- Flag **`isEmergency`** na criação de agendamento: qualquer data (inclusive futura), sem slot, nasce `status = realizado`. Disponível no form da gerência e como atalho na tela da Recepção.
- Campo **`plannedVolunteerUid`** (opcional, qualquer status): preferência de continuidade; UID referenciado deve ter `roles.atendimento = "atendente"`; sem efeito de trava.
- Campo **`actualVolunteerUid`** (opcional): quem realizou o atendimento; UID referenciado deve ser atendente; aceito só com status resultante `realizado`.
- **Travamento pós-atendimento**: com `actualVolunteerUid` definido, a partir de 00:00 Toronto de `date + 2` só o próprio `actualVolunteer` edita/cancela. Emergencial com `actualVolunteerUid`: trava **imediata**.
- **Listagem de atendentes** (usuários com `roles.atendimento = "atendente"`, por nome) para os pickers de voluntário; exibição do nome dos voluntários nos itens de agendamento.
- **Aviso na UI antes de salvar** emergencial cujo `actualVolunteerUid` aponta para outra pessoa: informa que o registro travará imediatamente para o voluntário indicado.
- Comentário de spec divergence marcando o gancho **BR-AF-AGD-009 inerte** (ativa na #10).

## MODIFICADO

- **Edição/cancelamento incondicional (qualquer membro AF edita qualquer registro — #8a, Architect.md item 4b)** → **edição condicionada à trava**: registros com `actualVolunteerUid` e fora da janela de correção só são editáveis pelo próprio `actualVolunteer`. Registros sem o campo seguem livres (BR-AF-AGD-014).
- **Criação só regular/walk-in** → **criação também emergencial** (`isEmergency = true`), isenta das regras de quarta-feira/slot/capacidade e da janela de 15 dias de walk-in.
- **`status = realizado` era só um status sem efeito (#8a, Architect.md item 4)** → `realizado` passa a ser pré-condição para `actualVolunteerUid`; sair de `realizado` limpa o campo automaticamente na mesma mutação auditada.
- **Payloads de criação/edição** ganham os campos novos; a atualização parcial existente (campos ausentes = no-op) preserva o comportamento atual para clientes que não enviam os campos novos.
- **UI da gerência e da Recepção**: form ganha emergencial + voluntários (gerência) e atalho de emergencial (Recepção); itens exibem voluntários; ações de edição ocultas/desabilitadas em registro travado para quem não é o `actualVolunteer` (defesa em profundidade).

## REMOVIDO

- Nada. Nenhum comportamento da #8a deixa de existir; a trava só **restringe** um subconjunto (registros com voluntário efetivo, fora da janela).
