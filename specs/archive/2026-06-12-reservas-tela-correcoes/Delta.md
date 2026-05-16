# Delta: Correções da tela de reservas

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.

## ADICIONADO

- **Cancelar reserva na lista**: botão por item na lista de reservas, com confirmação na própria lista. Oculto para reservas com `checkedInAt` (RSV-015).
- **Fluxo de override sob demanda**: nos editores (novo e existente), ao receber 409 do backend, exibir confirmação com o motivo e scroll até ela; ao confirmar, re-enviar com `force = true`.
- **Botão Voltar** no rodapé do editor de reserva existente (ao lado de Salvar).

## MODIFICADO

- **Lista de reservas — ações por item**: hoje cada item tem `Check-in / Desfazer check-in`, `Registrar pagamento` e `Dividir` → passa a ter `Registrar pagamento` e `Cancelar reserva` (Check-in e Dividir removidos).
- **Editor de reserva existente — controle de override**: hoje checkbox `force` ligada/desligada pelo usuário antes de salvar → removida; `force` passa a ser definido pelo fluxo de confirmação pós-409.
- **Nova reserva — controle de override**: hoje sempre `force: false` sem caminho de override → ganha o mesmo fluxo de confirmação pós-409.
- **Editor de reserva existente — rodapé**: hoje `Salvar` + `Cancelar reserva` (delete com card de confirmação) → passa a `Salvar` + `Voltar`.
- **Nova reserva — rodapé**: hoje `Criar reserva` + `Cancelar` (navegação) → `Criar reserva` + `Voltar` (mesma navegação, rótulo consistente).

## REMOVIDO

- Botão **Check-in / Desfazer check-in** da lista de reservas (passa a ser exclusivo do caixa).
- Botão **Dividir** da lista de reservas (passa a ser exclusivo do caixa; divisão pela tela do caixa ainda não implementada — fora de escopo).
- **Checkbox de override (`force`)** do editor de reserva existente.
- Botão **Cancelar reserva** do editor de reserva existente (migra para a lista) e seu card de confirmação inline no editor.
