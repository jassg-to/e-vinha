# Delta: Lançamento do Almoço: correções do pico e do caixa

> Delta de especificação: o que muda em relação ao sistema atual.
> Recorte e decisões da dona em 2026-12-03 (Analyst.md, Q1 a Q4, P1 a P4, A a E e rótulos da divisão). O modelo de capacidade não muda: 2 grupos nas reservas (carne, vegana), 3 tipos no dia do evento (pools tradicional, simples, vegana).

## ADICIONADO

- Walk-in do Caixa pode ser criado sem pessoa vinculada (reserva anônima), com ou sem prato. Exibido no Caixa pela idade relativa ("há 5 minutos"); identificado como anônimo na lista de Reservas, na Folha de takeout e no Relatório financeiro, distinto de "pessoa não encontrada".
- Confirmação sob demanda na edição de reserva no Caixa quando a vaga de walk-in de um tipo (tradicional, simples, vegana) ou o estoque de produto estoura (substitui a checkbox fixa).
- Confirmação sob demanda na criação de walk-in no Caixa quando a vaga de walk-in de um tipo (tradicional, simples, vegana) ou o estoque de produto estoura: aparece só no estouro, a pessoa confirma e o walk-in é criado. Hoje não existe override para isso no walk-in.
- Ação de remover reserva na tela do Caixa, para qualquer reserva, com confirmação.
- Avisos na confirmação de remoção: quando a reserva tem check-in, e quando tem pagamentos (os valores saem do Relatório financeiro e de Σ dinheiro).
- Audit da remoção registra se havia check-in e o total pago removido.
- Pagamento no mesmo gesto de criar walk-in ou salvar edição no Caixa, atômico com a escrita do pedido.
- Subtotal "falta servir" por tipo na Cozinha em modo dia: não chegaram + vagas de walk-in.
- Compras de emergência por evento (valor > 0 e descrição), registradas, editadas e removidas no Caixa, com audit que inclui descrição e valor, listadas com total no Caixa e na seção Dinheiro do Relatório financeiro.

## MODIFICADO

- **BR-ALM-RSV-027 / AD-046:** reserva DEVE ter `pessoa_id` em todos os caminhos → reserva criada como walk-in no Caixa PODE não ter pessoa; os demais caminhos de criação continuam exigindo. Reserva anônima pode ser editada sem pessoa; reserva com pessoa continua sem poder perdê-la.
- **BR-ALM-RSV-002:** walk-in exige uma `Pessoa`, mesmo sem telefone → walk-in não exige `Pessoa`.
- **BR-ALM-RSV-007/008:** criação acima da capacidade ou do estoque só com `force`; no walk-in do Caixa, na prática, sem caminho nenhum (o 409 vira snackbar de erro) → a **criação de walk-in no Caixa** nunca termina em bloqueio duro: estouro pede confirmação sob demanda, nomeando o tipo do dia ("tradicional", "simples", "vegana") ou o produto, e, confirmado, cria com o mesmo efeito do override atual (prato negativo, produto com piso em 0). Tela de Reservas inalterada (já usa confirmação sob demanda).
- **BR-ALM-EVT-012/013 e RSV-007 no Caixa:** o limite de 2 grupos (carne, vegana) vale em toda criação/edição, inclusive no Caixa → **não vale no Caixa** (nem confirmação nem bloqueio); os contadores dos 2 grupos continuam sendo atualizados e podem ficar negativos. Nas Reservas, inalterado.
- **BR-ALM-EVT-012/013 e RSV-007/024 por fase (revisão pós-Fase 2, dona, 2026-12-03; registrada pela Critic R1-W7):** o gate vale igual em toda data → **período de reservas** (`date > hoje` em Toronto): 2 grupos nas telas de Reservas, e só quando a operação aumenta o grupo (Q6 (b)); o Caixa não gateia prato (E). **Dia do evento em diante** (`date <= hoje`, inclusive datas passadas dentro da janela de 90 dias, Q8 (a)): em qualquer tela, inclusive Nova reserva e edição nas Reservas, gateiam as 3 vagas de walk-in (só com vagas abertas; sem vagas, nenhum gate de prato, Q7 (a)), com resposta 409 estruturada (`estouros`). A UI das telas de Reservas não muda (Q5 (a)). Tabela completa em Architect.md §Esquema de contadores.
- **BR-ALM-EVT-019:** vaga de walk-in nunca bloqueia, é só chip de aviso → no Caixa (criar walk-in e editar reserva), vaga de walk-in de um tipo abaixo de 0 é **o** gatilho da confirmação sob demanda, nomeando tradicional/simples/vegana; confirmada, grava e a vaga fica negativa (sem bloqueio duro). Véspera (vagas ainda não definidas): sem gatilho por tipo, grava direto; só o estoque de produto pede confirmação.
- **BR-ALM-RSV-024 (edição no Caixa):** "DEVE oferecer opção de forçar" a capacidade de 2 grupos, implementada como checkbox fixa "Forçar (capacidade/disponibilidade esgotada)" sempre visível no rodapé da edição; sem marcar, o 409 vira snackbar → confirmação sob demanda que aparece só quando a vaga de walk-in de um tipo ou o estoque de produto estoura; confirmada, grava. Telas de Reservas inalteradas.
- **BR-ALM-RSV-017/018:** cancelamento só pela página de Reservas → também pelo Caixa; restauração de capacidade, pools e estoque inalterada (vale também para reserva com check-in); confirmação ganha avisos de check-in e de pagamento.
- **Página de Reservas:** "Cancelar reserva" como texto pequeno ao lado de "Registrar pagamento", oculto com check-in → ação de remoção sempre presente, visível e reconhecível.
- **BR-ALM-CXA-003 (modo dia):** Cozinha mostra "não chegaram" e vagas de walk-in → mostra também o subtotal dos dois por tipo.
- **BR-ALM-CXA-005:** resumo de itens da linha lista só pratos → lista pratos, bebidas, sobremesas e acréscimo avulso. Coluna A pagar de reserva quitada → mostra também o total pago.
- **BR-ALM-CXA-005/027:** célula Nome sempre mostra a identidade da Pessoa → reserva anônima mostra a idade relativa do registro.
- **BR-ALM-CXA-006:** busca casa nome/telefone de toda linha → reserva anônima não casa termo nenhum.
- **BR-ALM-RSV-020 / RSV-022 (tela de divisão aberta pelo Caixa):** colunas "Original" (esquerda) e "Nova" (direita, a que recebe check-in) → "Depois" (a original) e "Agora" (a nova, com check-in); "Agora" passa para a esquerda e "Depois" para a direita. Textos derivados ("Anotação (nova)", "para a nova reserva", "à direita") acompanham. Divisão aberta pelas Reservas: "Original"/"Nova" mantidos. As BRs não citam os rótulos; só a redação da RSV-020 ("interface de duas colunas") ganha a nota dos nomes.
- **BR-ALM-CXA-015/018:** Diferença = final (− inicial) − Σ dinheiro → Diferença = final (− inicial) − Σ dinheiro + Σ compras. Sem compras, valor idêntico ao atual.
- **BR-ALM-CXA-020/021/022/023:** linha do relatório sempre tem identidade resolvida ou placeholder de ausente → reserva anônima tem identificação própria e ordenação definida; seção Dinheiro inclui as compras e a Diferença usa a nova conta.

## REMOVIDO

- **BR-ALM-RSV-015:** reserva com check-in não pode ser cancelada, e o botão some → revogada. Remover é sempre permitido, com ou sem check-in, no Caixa e em Reservas (dona, 2026-12-03). A API deixa de responder 409 por check-in.
- Bloqueio duro por capacidade/estoque na **criação** de walk-in no Caixa (hoje o walk-in falha com snackbar e não há como seguir).
- Checkbox fixa "Forçar (capacidade/disponibilidade esgotada)" da edição no Caixa.
- Obrigatoriedade de dois passos (salvar, depois pagar) no Caixa. O passo separado de pagamento continua existindo como opção.
