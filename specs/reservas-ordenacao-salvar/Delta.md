# Delta: Reservas do Almoço — ordenação da lista e Salvar/Descartar no topo da edição

> Delta de especificação — o que muda em relação ao sistema atual.
> Os pontos que dependem de Q1–Q6 do `Analyst.md` estão marcados.

## ADICIONADO

- Controle de ordenação na lista de reservas de um evento: "Nome (A–Z)" (alfabética pt-BR pelo nome resolvido da `Pessoa`) e "Última atualização" (mais recente primeiro, pelo `updatedAt` que já existe).
- Desempates determinísticos: mesmo nome → última atualização mais recente, depois id; mesmo `updatedAt` → nome A–Z.
- Escolha de ordem mantida ao sair e voltar para a lista e ao trocar de evento (forma de persistência: Q1).
- Carimbo "Atualizada dd/MM HH:mm" (Toronto, 24h) em cada cartão quando a ordem é "Última atualização" (Q4).
- Ações "Salvar" e "Descartar", com rótulo em texto, no topo da edição de reserva.
- Confirmação antes de descartar uma edição de reserva com alterações não salvas (abrangência: Q5).

## MODIFICADO

- **Lista de reservas sempre na ordem de criação (`createdAt` crescente, vinda do backend), sem controle** → **ordem escolhida pelo usuário; padrão definido pela Q1.**
- **Topo da edição de reserva: só a seta "voltar" (link para a lista, sai sem salvar e sem perguntar)** → **topo com "Salvar" (salva e fecha, com as mesmas validações e o mesmo override 409 de hoje) e "Descartar" (fecha sem salvar, pedindo confirmação se houver alteração não salva).**
- **Botões do pé da edição: "Salvar" e "Voltar" (este sai sem salvar e sem perguntar)** → **depende da Q3** (recomendação: "Salvar" e "Descartar", idênticos aos do topo).
- **"Salvar" sem mudança nenhuma grava a reserva de novo (e mexe no `updatedAt`)** → **depende da Q6** (recomendação: só fecha, sem gravar).

## REMOVIDO

- A seta "voltar" no topo da edição de reserva.
- A saída silenciosa da edição de reserva com alterações não salvas (pela seta do topo e pelo "Voltar" do pé; pelo voltar do navegador depende da Q5).
