# Delta: Reservas do Almoço — ordenação da lista e Salvar/Descartar no topo da edição

> Delta de especificação — o que muda em relação ao sistema atual.
> Decisões Q1–Q6 da Liz (2026-11-26) aplicadas — ver `Analyst.md` §Decisões da dona.

## ADICIONADO

- Controle de ordenação na lista de reservas de um evento: "Nome (A–Z)" (alfabética pt-BR pelo nome resolvido da `Pessoa`) e "Última atualização" (mais recente primeiro, pelo `updatedAt` que já existe).
- Desempates determinísticos: mesmo nome → última atualização mais recente, depois id; mesmo `updatedAt` → nome A–Z.
- Escolha de ordem mantida ao sair e voltar para a lista e ao trocar de evento — lembrada neste aparelho, sem sincronizar (Q1).
- Carimbo "Atualizada dd/MM HH:mm" (Toronto, 24h) em cada cartão quando a ordem é "Última atualização"; ações de pagamento na própria lista atualizam o carimbo sem mudar a reserva de lugar — a posição só muda ao recarregar a lista ou trocar a ordem (Q4).
- Ações "Salvar" e "Descartar", com rótulo em texto, no topo da edição de reserva.
- Confirmação antes de descartar uma edição de reserva com alterações não salvas — no "Descartar" e em qualquer outra saída da tela: voltar do navegador/celular, menu, links, recarregar/fechar aba (Q5).

## MODIFICADO

- **Lista de reservas sempre na ordem de criação (`createdAt` crescente, vinda do backend), sem controle** → **ordem escolhida pelo usuário; padrão "Última atualização", mais recente primeiro (Q1).**
- **Topo da edição de reserva: só a seta "voltar" (link para a lista, sai sem salvar e sem perguntar)** → **topo com "Salvar" (salva e fecha, com as mesmas validações e o mesmo override 409 de hoje) e "Descartar" (fecha sem salvar, pedindo confirmação se houver alteração não salva).**
- **Botões do pé da edição: "Salvar" e "Voltar" (este sai sem salvar e sem perguntar)** → **"Salvar" e "Descartar", idênticos aos do topo (Q3).**
- **"Salvar" sem mudança nenhuma grava a reserva de novo (e mexe no `updatedAt`)** → **só fecha, sem gravar nem tocar `updatedAt`/audit (Q6).**

## REMOVIDO

- A seta "voltar" no topo da edição de reserva.
- A saída silenciosa da edição de reserva com alterações não salvas (pela seta do topo e pelo "Voltar" do pé, e por qualquer outra saída — voltar do navegador/celular, menu, links (Q5)).
