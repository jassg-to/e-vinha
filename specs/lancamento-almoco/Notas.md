Contexto: Módulo de almoço fraterno lançado 2026-11-29.

Este documento é para notas e ideias de comportamento. **Não são decisões.**

Os itens marcados como **crítico** causaram inconsistência nos dados ou enorme dificuldade de uso do sistema, e foram causa de eu ter dado prioridade à planilha durante o horário de pico (12:20-12:50).

- Para a folha de take-out talvez seja interessante usar emojis ao invés de texto para distinguir completa de só pote.
- Anotação é um pouco difícil de ver de relance.
- Na tela de cozinha o editor só mostra vagas de walk-in separadas das pessoas não chegaram. É interessante ter o sub-total (não chegaram + vagas de walk-in) que é o número que eles inferem olhando pra quantidade de feijoada na panela.
- Na tela de caixa, não queremos exigir nome para walk-in. Muitas vezes é só um doce e todo o auê de perguntar quem é e buscar na lista não ajuda em nada. Vamos deixar sem pessoa vinculada no banco de dados e na UI vamos apenas exibir algo do tipo "há 5 minutos".
- Eu não sei se o papel único na cozinha é uma boa ideia porque eu tô percebendo que mandar o pessoal olhar o celular na cozinha não é exatamente higiênico. Tem um computador logo na saída da cozinha que fica ligado tocando música e talvez seja bom deixar o painel da cozinha nele.
- No caixa não tem um fluxo natural de completar o pedido e já pagar. Tem que salvar primeiro, que fecha o acordeon, e clicar em pagar de novo pra registrar pagamento. Acho que tudo deveria estar junto.
- Compras de emergência: ás vezes tem que comprar mais coisas de última hora (farinha, laranjas) e esse dinheiro sai diretamente do caixa. Isso é importante porque afeta o fundo de caixa.
- **Crítico:** Adicionar walk-ins na tela de caixa não deve ser restringido pelos limites da reserva (limite de carne por exemplo). O checkbox "Forçar" não faz sentido de qualquer forma. Os limites que se aplicam ao caixa no dia
- Na lista de caixa, doação deve ser a mesma cor de pago. E pago deve estar com valor.
- Incluir todos os itens (bebidas e sobremesas) na lista do caixa.
- Para cadastrar sobremesas, o "ilimitado" como checkbox fica um pouco difícil de perceber e quase coloquei quantidade no campo de preço. Quero discutir uma UX mais especializada nesse caso especial.
- O processo de divisão de reserva deve incluir acrescentar itens novos. E preferencialmente poder pagar junto também, no mesmo princípio de pagar junto na listagem do caixa.
- **Crítico:** Não tem como deletar uma "reserva" no caixa e na página de reservas também não.
- Como integrar com Square terminal? Teria como clicar em "pagar com cartäo" e o carrinho aparecer pronto na máquina de cobrança?
- Fundo de caixa deve aparecer aberto somente até o fundo inicial ser preenchido, depois ele deve aparecer fechado.
- Quero usar emojis na UI. Emoji pros tipos de feijoada, pros tamanhos de porção, pras formas de pagamento. Vamos decidir algumas.
- Eu estou odiando o modelo de navegação porque o botão de voltar faz passar por umas três telas até voltar ao menu de telas do almoço. Eu entendo o sentido de subordinar aos eventos mas eu acho que seria mais fácil de navegar se o botão de voltar sempre fosse direto para o menu do almoço fraterno e qualquer seleção tivesse sua drop-down pra escolher outro evento e sempre escolher o evento mais próximo (passado ou futuro).
