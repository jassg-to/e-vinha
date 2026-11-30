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

---

## Esclarecimentos (2026-11-29, noite)

Respostas a perguntas feitas sobre as notas acima. **Continuam não sendo decisões:** só dizem o que cada nota queria dizer e quais eram os casos reais.

- **Limites do walk-in no caixa (crítico):** a frase cortada queria dizer "sem limite, só aviso". Walk-in nunca é bloqueado; no máximo aparece um aviso de estoque baixo.
- **Walk-in anônimo:** o caso típico é quem já almoçou (já pagou) e volta para um doce ou bebida. Walk-in de almoço continua pedindo nome por hábito, mas isso **não deve virar regra de negócio**: o sistema só precisa *permitir* anonimato. Não há caso identificado em que o anônimo precise ser vinculado depois.
- **Remover reserva (crítico):** os casos reais são erro/duplicada, desistência e no-show. Não existe caminho nenhum na UI (nem no caixa nem na página de reservas). "Já paga" não foi citado como caso.
- **Pagar junto:** o pagamento oficial é na entrada, mas 5 a 15 voluntários conhecidos pagam na saída, de modo totalmente informal (fazem reserva, ou viram walk-in; só não se exige pagamento na entrada). Pré-pagos que acrescentam itens no dia e pagam a diferença são frequentes. Logo, "pagar junto" não pode ser obrigatório. Dos itens não críticos, só "pagar em dois passos" incomodou durante o pico.
- **Sub-total da cozinha:** deve descontar os walk-ins já atendidos no caixa (a feijoada que ainda falta servir).
- **Cozinha:** painel no computador da saída *e* celular coexistem; o computador não substitui o celular.
- **Compras de emergência:** registrar o valor e o que foi comprado. Não é preciso quem comprou nem comprovante.
- **Lista do caixa:** um pedido costuma ter de 3 a 5 itens.
- **Divisão de reserva:** o contexto é dividir uma parte pré-paga entre quem chegou e quem não chegou, somada a acrescentar itens e pagar a diferença.
- **Sobremesas:** os tipos reais são "quantidade fixa" e "acaba quando acabar" (sem número cadastrado). "Ilimitado" não foi apontado como caso real.
- **Anotação:** o problema de visibilidade é na folha de take-out.
- **Frequência dos almoços:** quase mensal (9 vezes por ano); o "evento mais próximo" quase nunca terá empate.
- **Pago com valor:** o que se quer ver é o total pago. Valor de doação, forma de pagamento e hora não foram pedidos.
- **Square:** é o Square Terminal, que tem API de checkout (integração tecnicamente viável; a decisão fica para depois).
- **Planilha no pico:** o que mais levou à planilha foi registrar walk-in (nome obrigatório e limites da reserva).

### Ainda em aberto (a decidir em outro dia)

- Quais emojis usar e se funcionam em preto e branco na folha de take-out.
- Como integrar o Square Terminal ao "pagar com cartão".
- Desenho da navegação (menu do almoço como raiz + seletor de evento).
- UX especial para cadastro de sobremesa.
- Fundo de caixa aberto/fechado.
- Cor da doação igual à do pago.
- Forma do fluxo de pagamento no caixa, convivendo com "ainda não pagou".

### Padrões que apareceram

1. Pagar depois é um estado normal, não exceção.
2. Registrar walk-in é o gargalo do pico.
3. A cozinha precisa de um número que desce sozinho conforme o caixa registra walk-ins.
4. Remover reserva e dividir parte pré-paga são fluxos de reserva ainda sem caminho na UI.
