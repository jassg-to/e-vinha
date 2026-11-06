# Delta: Seletor de evento nas telas do Almoço

> Delta de especificação: o que muda em relação ao sistema atual.

## ADICIONADO

- Seletor de evento no Caixa, na Cozinha e na Folha de takeout, com a escolha em `?evento=<id>`. A escolha sobrevive a F5 e a link copiado.
- Seletor de evento na tela de reservas de um evento. Trocar de evento navega para `/almoco/eventos/{outro}/reservas`.
- Regra única de **eventos oferecidos** (data >= hoje − 90 dias, Toronto) e de **evento padrão** (o mais próximo de hoje entre os oferecidos, passado ou futuro; no empate, o futuro; sem nenhum oferecido, recua para o mais próximo de todos os eventos cadastrados).
- Aviso visível quando o evento exibido não é o evento padrão. Na Folha impressa ele não aparece.
- Caixa: troca de evento recusada quando há rascunho sujo aberto (mesma regra da expansão suja).
- `?evento=` com id inexistente abre sem seleção e pede para escolher um evento, sem erro.

## MODIFICADO

- **Caixa, Cozinha e Folha abrem sempre no próximo evento (data >= hoje), sem como trocar** → **abrem no evento padrão (o mais próximo de hoje, inclusive passado), e qualquer evento oferecido pode ser escolhido.** Exemplo: no dia seguinte ao almoço, as três telas passam a abrir no almoço de ontem, e não no do mês seguinte, enquanto o de ontem for o mais próximo.
- **`/almoco/reservas` redireciona para o próximo evento (data >= hoje), ou para a lista de eventos se não houver** → **redireciona para o evento padrão (inclusive pelo recuo fora da janela), e para a lista de eventos só quando não existe nenhum evento.**
- **Caixa e Cozinha sem evento próximo mostram "Sem evento próximo"; a Folha mostra "Nenhum evento próximo encontrado"** → **esse estado vazio só aparece quando não existe nenhum evento cadastrado.**
- **Link "Relatório financeiro" do Caixa sem `?evento=` (o relatório caía no padrão próprio)** → **leva o evento selecionado no Caixa.**
- **Link "Folha de takeout" do Caixa abre a folha do próximo evento** → **abre a folha do evento selecionado no Caixa.**
- **A volta do "Dividir reserva" (aberto pelo Caixa) cai em `/almoco/caixa` e reabre no próximo evento** → **volta ao Caixa no mesmo evento.**
- **"Recarregar" (Caixa e Cozinha) e "Atualizar" (Folha) reconectam ou recarregam o evento do início** → **reconectam ou recarregam o evento selecionado.**
- **Tela de reservas de um evento só troca de evento pelo banner "Há reservas abertas para…" ou pela lista de eventos** → **troca também pelo seletor.**

## REMOVIDO

- O critério "próximo evento = menor data >= hoje" deixa de existir como padrão nas quatro telas e em `/almoco/reservas`. Ele é substituído pelo evento padrão (o mais próximo). O banner "Há reservas abertas" das Reservas continua com o critério próprio dele (`isEventoAtivo`), que não muda.
