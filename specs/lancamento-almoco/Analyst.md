# Analyst: Lançamento do Almoço: correções do pico e do caixa

> Fase 1: definição do problema. Aprovado antes da Fase 2.
> Entrada: [Notas.md](Notas.md) (notas do dia do lançamento, 2026-11-29, mais os esclarecimentos da mesma noite). O Notas.md fica como está.
> Recorte e decisões da dona em 2026-12-03 (Q1 a Q4, P1 a P4, A a E e rótulos da divisão, em *Questões resolvidas*).

## Objetivo

**Escopo:** Complex. Toca backend (regras de reserva, vínculo com Pessoa, pagamento, fundo de caixa), Firestore (reserva sem pessoa, registro novo de compras de emergência), SPA (Caixa, Cozinha, Reservas) e leitores derivados (Folha de takeout, Relatório financeiro). Reverte em parte uma decisão registrada (AD-046, vínculo obrigatório), cria um dado financeiro novo que entra na Diferença do fundo de caixa e troca o gatilho de estouro no Caixa (das 2 capacidades das reservas para as vagas de walk-in por tipo, BR-ALM-EVT-019). Produção tem dado real. Não há mudança no modelo de capacidade nem migração.

No lançamento do módulo (2026-11-29), a equipe voltou para a planilha no pico (12:20 a 12:50). Segundo os esclarecimentos, o que mais levou a isso foi **registrar walk-in**: nome obrigatório e limites da reserva aplicados no balcão. O outro item crítico foi **não achar caminho para remover uma reserva**. Dos não críticos, só **pagar em dois passos** incomodou no pico. Junto vêm três ajustes claros do dia: o número que a cozinha infere olhando a panela, as compras de emergência que saem do caixa e uma lista do caixa que mostre o pedido inteiro e quanto foi pago.

Papel afetado: `roles.almoco: "voluntario"` (sem subdivisão, BR-ACL-005), nas personas **Caixa** (desktop) e **Cozinha** (mobile-first; o computador da saída da cozinha fica fora desta spec). Necessidade: registrar quem chega e quanto paga no ritmo da fila, sem o sistema travar operação legítima; corrigir registros errados; fechar o caixa com o dinheiro que realmente saiu; e a cozinha saber quanto ainda falta servir.

## Escopo

**Incluído:**

1. **Walk-in sem bloqueio duro (crítico).** Criar walk-in no Caixa nunca é barrado por vaga de prato nem por estoque de produto. No Caixa a vaga de prato é a vaga de walk-in por tipo (tradicional, simples, vegana); o limite de 2 grupos das reservas não vale ali. Quando estoura, aparece uma confirmação sob demanda e a pessoa confirma e segue. Sem estouro, nenhum controle extra na tela. Hoje o walk-in do Caixa não tem override nenhum para capacidade/estoque: o erro vira um snackbar e o walk-in não é criado.
1b. **Edição no Caixa com a mesma confirmação.** A checkbox fixa "Forçar (capacidade/disponibilidade esgotada)" do rodapé da edição no Caixa sai. Quando a edição estoura a vaga de walk-in de um tipo ou o estoque, aparece a mesma confirmação sob demanda (amplia a Q4; dona, 2026-12-03).
2. **Walk-in anônimo.** Qualquer walk-in criado no Caixa, com ou sem prato, pode ficar sem pessoa. A linha mostra a idade do registro ("há 5 minutos").
3. **Remover reserva (crítico).** Caminho no Caixa e ação mais visível na página de Reservas. Remover é sempre permitido, com ou sem check-in (BR-ALM-RSV-015 deixa de bloquear). Reserva com pagamento pode ser removida, com aviso.
4. **Pagar em um passo no Caixa.** Ao criar walk-in ou salvar edição no Caixa, o pagamento pode ir junto. Pagar continua opcional.
5. **Subtotal da cozinha.** No modo dia, a Cozinha mostra por tipo o total que ainda falta servir: não chegaram + vagas de walk-in, descontados os walk-ins já atendidos no caixa.
6. **Compras de emergência.** O Caixa registra compras pagas com dinheiro da gaveta (valor e o que foi comprado), e elas entram na conta do fundo de caixa.
7. **Lista do caixa completa.** O resumo da linha mostra todos os itens do pedido (pratos, bebidas, sobremesas) e, para quem pagou, o total pago.
8. **Rótulos da divisão: "Agora" e "Depois".** Na tela de divisão aberta pelo Caixa, as colunas "Original" e "Nova" passam a se chamar "Depois" e "Agora". "Agora" é a coluna que recebe o check-in, quem já está presente (pedido da dona, 2026-12-03, fora do Notas.md). Só rótulos e texto.

**Excluído (não-objetivos):**

- Itens "ainda em aberto" no Notas.md: emojis (UI e folha), Square Terminal, redesenho da navegação/menu do almoço, UX de cadastro de sobremesa, fundo de caixa aberto/fechado, cor da doação igual à do pago. A forma visual do pagamento em um passo é decidida aqui só no mínimo necessário para o item 4.
- Painel da cozinha no computador da saída; anotação mais visível na folha de take-out; divisão de reserva com itens novos e pagamento junto (da divisão, só os rótulos do item 8 entram). Viram specs próprias.
- Mudar qualquer coisa nas telas de Reservas (Nova reserva e edição): já usam a confirmação sob demanda e ficam como estão.
  - **Revisão pós-Fase 2 (dona, 2026-12-03; registrada aqui pela Critic R1-W7):** a UI dessas telas não muda, mas a **regra** que elas aplicam passa a depender da fase do evento, não da tela. Do dia do evento em diante (data do evento hoje em Toronto, ou passada dentro da janela de 90 dias), também nas Reservas quem gateia são as 3 vagas de walk-in (só com vagas abertas) e não os 2 grupos; no período de reservas, o gate de 2 grupos só pede confirmação quando a operação aumenta o grupo (Q6 (b)). O Caixa nunca checa carne/vegana (E). Detalhe e a tabela fase × tela em [Architect.md](Architect.md) §Esquema de contadores. Onde este Analyst diz "nas Reservas continuam valendo como gate" ou "nada muda na API de reservas", vale o Architect.
- Mudar o modelo de capacidade. Fica como está (dona, 2026-12-03): **nas reservas são 2 capacidades** (carne = tradicional + simples, `meatCapacity`/`meatRemaining`; vegana, `veganCapacity`/`veganRemaining`; BR-ALM-EVT-009) e **no dia do evento, no Caixa e na Cozinha, são 3** (as pools de walk-in tradicional, simples e vegana, BR-ALM-EVT-015). Nada muda no cadastro de evento, nos chips de vagas, no importador nem na API de reservas.
- Vincular depois um walk-in anônimo a uma pessoa como fluxo dedicado (não há caso real).
- Quem comprou e comprovante nas compras de emergência (não pedidos).
- Mostrar no caixa valor de doação, forma ou hora do pagamento além do que já existe (não pedidos).

## Comportamento

### 1. Walk-in sem bloqueio duro

- No Caixa, a vaga de prato se fala em **três tipos: tradicional, simples e vegana** (as pools de walk-in, BR-ALM-EVT-015). Nas Reservas continuam os dois grupos de sempre (carne e vegana).
- Quando o Caixa cria um walk-in cujos pratos não cabem no que resta do tipo, o sistema deve permitir criá-lo após confirmação (abaixo), com o mesmo efeito nos contadores do override atual (BR-ALM-RSV-008; pools podem ir a negativo, BR-ALM-EVT-019). No Caixa só contam as vagas de walk-in por tipo (dona, 2026-12-03, D: "No caixa, apenas as vagas por 3 tipo contam").
- Quando uma operação do Caixa (criar walk-in ou editar reserva) deixaria a vaga de walk-in de algum tipo abaixo de 0, o Caixa deve pedir confirmação nomeando o(s) tipo(s): "tradicional", "simples", "vegana".
- O limite de 2 grupos das reservas (carne e vegana, `meatRemaining`/`veganRemaining`) **não vale no Caixa**: não dispara confirmação nem bloqueio. Os contadores dos 2 grupos continuam sendo atualizados pelas operações do Caixa como hoje (BR-ALM-RSV-006/024/025) e podem ficar negativos em silêncio; nas Reservas continuam valendo como gate.
- Quando as vagas de walk-in ainda não foram definidas (véspera, pools nulas), não há gatilho por tipo: o walk-in ou a edição no Caixa é gravado direto, sem confirmação de prato; só o estoque de produto ainda pede confirmação (dona, 2026-12-03, E).
- Quando o walk-in leva produto com estoque insuficiente, o sistema deve permitir criá-lo após confirmação; o estoque segue a regra atual de piso em 0 e venda a descoberto (BR-ALM-RSV-008, Opção C).
- Quando o walk-in estoura a vaga de walk-in de um tipo ou o estoque, o Caixa deve mostrar uma confirmação dizendo o que estourou, nomeando o tipo com o nome exato ("tradicional", "simples", "vegana") ou o produto, e a pessoa pode confirmar e seguir. Ao confirmar, o walk-in é criado como acima. Ao desistir, nada é gravado e o rascunho fica na tela. É o mesmo padrão de confirmação sob demanda que a tela de Reservas já usa.
- Quando nada estoura, o walk-in é criado direto, sem confirmação e sem nenhum controle fixo de "forçar" na tela.
- O walk-in nunca termina num erro sem saída por vaga, capacidade ou estoque.
- Quando uma **edição de reserva no Caixa** (ex.: acrescentar prato ou doce) estoura a vaga de walk-in de um tipo ou o estoque, o Caixa deve mostrar a mesma confirmação sob demanda; confirmada, a edição é gravada com o efeito do override atual (BR-ALM-RSV-008/024). Desistindo, nada é gravado e a edição continua aberta com o rascunho.
- A edição no Caixa não tem mais controle fixo de "forçar": sem estouro, salva direto.
- Se a edição no Caixa leva pagamento junto (item 4) e pede confirmação de estouro, confirmar grava edição e pagamento juntos; desistir não grava nenhum dos dois.
- A tela de Reservas continua como está (já usa confirmação sob demanda, BR-ALM-RSV-007/008).
- A vaga de walk-in pode ir a negativo após confirmação (BR-ALM-EVT-019 revisada: deixa de ser só chip de aviso e passa a ser o gatilho da confirmação no Caixa). Os chips de vaga do Caixa continuam mostrando o valor, inclusive negativo.
- O aviso de pessoa duplicada no mesmo evento (409 soft, BR-ALM-RSV-027) continua para walk-in **com** pessoa e continua dispensável; walk-in anônimo não dispara esse aviso.

### 2. Walk-in anônimo

- Quando o Caixa cria um walk-in sem escolher pessoa, com ou sem prato, o sistema deve aceitar e gravar a reserva sem vínculo. Escolher pessoa continua possível e opcional.
- Quando se cria reserva por qualquer outro caminho (Nova reserva, importador), a pessoa continua obrigatória.
- Quando uma reserva anônima aparece no Caixa, a célula Nome deve mostrar a idade do registro de forma relativa ("há 5 minutos"), atualizada enquanto a tela está aberta, em vez do placeholder de identidade ausente.
- Quando a busca do Caixa (nome/telefone) tem termo, reservas anônimas não casam; com busca vazia aparecem normalmente.
- Quando a lista de Reservas, a Folha de takeout ou o Relatório financeiro mostram uma reserva anônima, devem identificá-la como walk-in anônimo, distinguível do placeholder de "pessoa não encontrada" (BR-ALM-RSV-027); os valores entram nos totais normalmente.
- Quando alguém edita uma reserva anônima (Caixa ou tela de edição), o sistema deve permitir salvar sem pessoa; escolher uma pessoa na edição é permitido.
- Quando uma reserva com pessoa é editada, tirar a pessoa continua recusado (BR-ALM-RSV-027): o anonimato só nasce na criação de walk-in.
- A divisão de uma reserva anônima mantém os lados sem pessoa, salvo pessoa escolhida explicitamente num lado.

### 3. Remover reserva

- Quando o Caixa mostra uma reserva, qualquer que seja o estado (com ou sem check-in, com ou sem pessoa, walk-in ou não), deve oferecer a ação de removê-la. Ao confirmar (BR-ALM-RSV-018), o sistema remove a reserva e devolve capacidade, pools (modo dia) e estoque de produto como no cancelamento atual (BR-ALM-RSV-017), na mesma operação que o audit.
- Quando a página de Reservas lista uma reserva, a ação de remover deve aparecer sempre e ser reconhecível como remoção (hoje é "Cancelar reserva", texto pequeno ao lado de "Registrar pagamento", oculto com check-in, e não foi achado no dia).
- Quando a reserva tem check-in, a remoção é permitida como qualquer outra (decisão da dona, 2026-12-03: "mais simples sempre permitir deletar"); a API deixa de recusar por check-in. A confirmação deve dizer que a reserva já tem check-in, para o operador não remover por engano quem já está no salão.
- Quando a reserva tem pagamentos registrados, a confirmação deve avisar que os valores pagos deixam de aparecer no Relatório financeiro e na conta do fundo de caixa (Σ dinheiro); confirmada, a remoção prossegue.
- O audit da remoção registra que a reserva tinha check-in e/ou pagamentos (com o total), para a conferência do caixa conseguir explicar uma Diferença depois.
- Reserva removida some do Caixa, da Cozinha, da Folha e do Relatório (hard delete, BR-ALM-CXA-023).

### 4. Pagar em um passo no Caixa

- Quando o Caixa adiciona um walk-in, deve ser possível informar o pagamento junto, e um único "salvar" grava o pedido e o pagamento.
- Quando o Caixa edita uma reserva existente (ex.: pré-pago acrescenta itens), deve ser possível registrar o pagamento da diferença no mesmo gesto que salva a edição.
- Quando o Caixa salva sem informar pagamento, o pedido é gravado normalmente e a reserva fica com A pagar > 0 (pagar depois é estado normal).
- Pedido e pagamento salvos juntos ficam gravados os dois ou nenhum.
- O registro de pagamento separado que existe hoje continua disponível.

### 5. Subtotal da cozinha

- Quando o evento está em modo dia (pools alocadas), a Cozinha deve mostrar, por tipo (tradicional, simples, vegana), o subtotal "falta servir" = pratos dine-in que não chegaram + vagas de walk-in, ao lado dos dois números que já mostra.
- Quando o Caixa registra um walk-in com prato dine-in, ou faz check-in de uma reserva dine-in, o subtotal do tipo deve descer sozinho, em tempo real (BR-ALM-CXA-001). Walk-in já atendido não conta: ele consome vaga da pool (BR-ALM-EVT-018) e não entra em "não chegaram".
- Quando a cozinha edita a pool, o subtotal acompanha.
- Pool negativa entra na soma pelo valor real (o subtotal pode ficar menor que "não chegaram"). Valores fracionários (infantil = 0,5) aparecem como os demais contadores da Cozinha.
- Take-out não entra no subtotal (BR-ALM-RSV-016).
- Em modo véspera o subtotal não aparece (não há pools).

### 6. Compras de emergência

- Quando alguém do Caixa compra algo de última hora com dinheiro da gaveta, o Caixa deve permitir registrar a compra com valor (CAD, > 0) e descrição do que foi comprado.
- Quando há compras registradas no evento, o Caixa deve listá-las com o total.
- Quando a Diferença do fundo de caixa é calculada, as compras devem ser descontadas do dinheiro esperado na gaveta: o dinheiro que saiu para compra não pode aparecer como "Falta". Variante padrão (não inclui): Diferença = total final − Σ dinheiro + Σ compras. Variante "inclui": Diferença = (total final − total inicial) − Σ dinheiro + Σ compras (BR-ALM-CXA-015/018; dona, 2026-12-03).
- Quando o Relatório financeiro é gerado, as compras aparecem na seção Dinheiro (descrição e valor) e entram na Diferença do mesmo jeito que no Caixa (BR-ALM-CXA-021 exige valor idêntico ao do Caixa).
- Quando uma compra foi registrada com erro, o Caixa deve permitir editar valor e descrição, ou removê-la (dona, 2026-12-03); a Diferença acompanha.
- Registrar, editar ou remover compra grava audit na mesma operação, com a descrição e o valor (a descrição não é dado pessoal; dona, 2026-12-03).

### 7. Lista do caixa completa

- Quando o Caixa mostra uma linha, o resumo deve listar todos os itens do pedido: pratos, bebidas e sobremesas (e o acréscimo avulso, se houver), cabendo os 3 a 5 itens de um pedido típico sem esconder nenhum.
- Quando a reserva tem pagamento, a coluna A pagar deve mostrar o total pago (soma dos pagamentos). Doação e forma de pagamento continuam como hoje.

### 8. Rótulos da divisão

Fato do código (`frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/dividir/+page.svelte`): na divisão aberta pelo Caixa, a reserva **nova** (coluna da direita, "Nova", l. 491-492) recebe o check-in no momento da divisão; a **original** (coluna da esquerda, "Original", l. 353) mantém o check-in que tinha (BR-ALM-RSV-022). Fora do Caixa, nenhum lado ganha check-in (BR-ALM-RSV-026).

- Quando a divisão é aberta pelo Caixa, a coluna da reserva que recebe o check-in (a nova) deve se chamar **"Agora"** e a outra (a original) **"Depois"**. Os textos derivados acompanham: anotação de cada coluna, rótulos acessíveis das quantidades e o texto sobre pagamentos que hoje dizem "nova reserva" / "à direita".
- **Decidido (dona, 2026-12-03):** "Agora" fica à esquerda e "Depois" à direita (ordem do tempo), invertendo a posição atual das duas reservas na tela.
- **Decidido (dona, 2026-12-03):** na divisão aberta pelas Reservas (fora do Caixa), onde ninguém ganha check-in, os rótulos continuam "Original" e "Nova".
- Nada muda no que cada lado recebe nem nas regras da divisão (BR-ALM-RSV-019 a 022, 026 a 028): só nome e posição das colunas.

## Regras e restrições

- O ator vem sempre do `pessoas.Principal` do middleware (`uid → pessoaId → pessoas/{id}.roles`), nunca do body. Toda ação desta spec exige `roles.almoco` (qualquer valor).
- Permissão antes de qualquer I/O Firestore.
- Toda mutação (criar walk-in, editar, remover, pagar, registrar/corrigir/remover compra) commita mutação + audit na mesma operação atômica (AD-002). Pedido + pagamento juntos são uma operação só.
- O audit de walk-in anônimo não depende de nome; registra que é anônimo. A descrição da compra vai ao audit.
- Escritas continuam sujeitas à janela de 90 dias (BR-ACL-014).
- **Produção tem dado real desde ~2026-09-28.** Toda reserva gravada hoje tem pessoa; reserva anônima e compra de emergência são estados novos e aditivos. Evento sem compras vale como "nenhuma compra" sem migração. Nenhum documento existente pode ficar inválido; se a Fase 2 mudar formato de campo existente, precisa de migração.
- A Diferença do fundo de caixa muda de fórmula só quando há compras; sem compras, o valor é idêntico ao de hoje.
- A mudança reverte em parte o AD-046/BR-ALM-RSV-027 e revoga a BR-ALM-RSV-015 (check-in impede cancelamento): precisa de AD novo e revisão das BRs (RSV-002, RSV-015, RSV-027, CXA-015, CXA-020/021), sem apagar o histórico. Revisar também BR-ALM-EVT-019 (vagas viram gatilho no Caixa), BR-ALM-EVT-012/013 e RSV-007/008/024 (o limite de 2 grupos deixa de valer no Caixa; segue nas Reservas).
- Strings de UI e erros da API em pt-BR. Moeda CAD (`$25.00`). Datas/horas: Toronto, 24h.
- Caixa é desktop. Cozinha e página de Reservas são mobile-first.

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| Walk-in com prato simples quando a vaga de walk-in de simples é 0 | Confirmação nomeando "simples"; confirmado, cria e a vaga fica negativa. Idem para tradicional e vegana |
| Walk-in que cabe nas vagas do dia, mas estoura a capacidade de carne das reservas | Cria direto, sem confirmação; a carne fica negativa (o limite de 2 grupos não vale no Caixa) |
| Walk-in com prato e doce, vaga de vegana e estoque do doce estourados | Uma confirmação lista os dois |
| Walk-in só take-out (pote, takeout-completo) | Não mexe nas vagas de walk-in (BR-ALM-EVT-018); sem confirmação de tipo, só de estoque se houver produto |
| Infantil com vaga do tipo = 0,5 | Cabe (peso 0,5), sem confirmação |
| Walk-in ou edição no Caixa na véspera (vagas não definidas) | Grava direto, sem confirmação de prato, mesmo estourando carne/vegana; produto com estoque estourado ainda pede confirmação |
| Walk-in só com doce de produto com `remaining = 0` | Confirmação de estoque esgotado; confirmado, cria e o estoque fica em 0 (piso) |
| Walk-in estoura capacidade e é de pessoa que já tem reserva no evento | Confirmações cobrem os dois motivos; a pessoa nunca fica sem saída |
| Walk-in confirmado, mas outro operador consumiu mais vagas entre o aviso e a confirmação | Cria do mesmo jeito (a confirmação vale para o estouro, qualquer que seja o tamanho) |
| Editar no Caixa acrescentando prato dine-in com vaga do tipo em 0 | Confirmação nomeando o tipo; confirmado, grava e a vaga fica negativa. O limite de 2 grupos não é consultado |
| Editar no Caixa acrescentando doce com estoque 0 | Confirmação sob demanda; confirmado, grava com estoque em 0 (piso) |
| Editar no Caixa só tirando itens ou mudando a anotação | Nada estoura; salva direto, sem confirmação |
| Editar no Caixa estoura capacidade e troca para pessoa já com reserva no evento | Confirmações cobrem os dois motivos; nunca sem saída |
| Edição no Caixa com pagamento junto e estouro, pessoa desiste | Nada gravado (nem edição nem pagamento); rascunho fica na tela |
| Walk-in anônimo sem nenhum item | Recusado, como hoje (BR-ALM-RSV-032) |
| Dois walk-ins anônimos no mesmo minuto | Ambos aceitos; sem aviso de duplicidade |
| Walk-in duplicado/errado (nasce com check-in) | Removível direto, em um passo, com confirmação que menciona o check-in |
| Remover reserva com check-in em modo dia, itens dine-in | Pools voltam pelo peso dine-in (BR-ALM-RSV-017), como em qualquer remoção: remover = o registro não deveria existir. O subtotal da cozinha sobe. Se o prato já tinha sido servido, cabe à cozinha ajustar a pool (BR-ALM-EVT-017) |
| Remover reserva com check-in e só take-out | Permitida; não mexe em pool nem no subtotal (take-out não entra) |
| Remover reserva com pagamento em dinheiro | Permitido após aviso; Σ dinheiro cai e a Diferença muda; o audit guarda o total pago removido |
| Remover reserva com check-in e pagamento | Confirmação traz os dois avisos |
| Remover reserva anônima | Permitida; audit identifica como walk-in anônimo |
| Remover uma das duas metades de uma divisão | Permitida; a outra metade fica intacta |
| Remover reserva em modo dia com itens dine-in, sem check-in | Pools voltam pelo peso dine-in (BR-ALM-RSV-017); "não chegaram" e o subtotal mudam de acordo |
| Duas pessoas removem/editam a mesma reserva ao mesmo tempo | A segunda recebe erro claro (reserva não encontrada) e a tela ressincroniza |
| Pagamento junto com edição, edição recusada (capacidade, 90 dias) | Nada é gravado; erro visível; rascunho fica na tela |
| Pool de walk-in negativa | Subtotal soma o valor negativo |
| Desfazer check-in de reserva dine-in | "Não chegaram" e subtotal sobem |
| Compra com valor 0, negativo ou sem descrição | Recusada com mensagem em pt-BR |
| Compras maiores que Σ dinheiro | Aceitas; a Diferença fica coerente com a gaveta |
| Evento antigo sem compras | Diferença idêntica à de hoje |
| Pedido com 6 ou mais itens no Caixa | Todos visíveis no resumo (pode quebrar linha) |
| Mesclagem de pessoas | Reserva anônima não é tocada |
| Divisão pelo Caixa de reserva que já tinha check-in | Os dois lados ficam com check-in (a original mantém, a nova recebe agora); os rótulos continuam "Agora" (nova) e "Depois" (original) |
| Divisão pelas Reservas (sem check-in novo) | Rótulos "Original" e "Nova", como hoje |
| Reserva antiga (pré-mudança) | Lida e exibida exatamente como hoje |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| Q1, recorte | (b): os 4 itens do pico + subtotal da cozinha, compras de emergência, lista do caixa completa com total pago (dona, 2026-12-03) |
| Q2, remover reserva | Botão existente não foi achado: caminho no Caixa + mais visibilidade. Com pagamento: remove com aviso de que o dinheiro some do relatório (dona, 2026-12-03) |
| P1, remover com check-in | Revisando a Q2: "retira a regra do check-in, mais simples sempre permitir deletar". BR-ALM-RSV-015 deixa de bloquear; remover é sempre permitido, no Caixa e em Reservas (dona, 2026-12-03) |
| P2, compras na Diferença | Subtraem do esperado: final − Σ dinheiro + Σ compras (dona, 2026-12-03) |
| P3, corrigir compra | Editar e remover (dona, 2026-12-03) |
| P4, descrição no audit | Sim (dona, 2026-12-03) |
| Q3, anonimato | Qualquer walk-in do Caixa, inclusive com prato; nome opcional. Nova reserva continua exigindo pessoa (dona, 2026-12-03) |
| Q4, "sem limite" | Criação de walk-in no Caixa, para capacidade de prato e estoque de produto; ampliada pela B para a edição no Caixa. Reservas seguem como hoje (dona, 2026-12-03) |
| Walk-in no caixa tem limite? | "Sem limite, só aviso" (esclarecimentos), precisado pela A: o aviso é uma confirmação sob demanda |
| A, forma do "forçar" no walk-in | Não é checkbox: confirmação sob demanda (mesmo padrão das telas de Reservas), só quando capacidade ou estoque de produto estoura; confirmado, cria. Nenhum controle fixo (dona, 2026-12-03). Hoje o walk-in do Caixa não tem override para capacidade/estoque: o 409 vira snackbar de erro |
| D, gatilho no Caixa | "No caixa, apenas as vagas por 3 tipo contam": só as vagas de walk-in por tipo (tradicional, simples, vegana) abaixo de 0 disparam a confirmação, na criação de walk-in e na edição. O limite de 2 grupos não vale no Caixa. Estoque de produto continua disparando (Q4) (dona, 2026-12-03) |
| E, Caixa na véspera (sem vagas de walk-in) | Sem gatilho por tipo: walk-in/edição salva direto; só o estoque de produto pede confirmação (dona, 2026-12-03) |
| Rótulos da divisão | "Agora" = coluna com check-in, "Depois" = a outra (dona, 2026-12-03). No código, a coluna com check-in é a "Nova". "Agora" à esquerda, "Depois" à direita; só na divisão aberta pelo Caixa; pelas Reservas mantém "Original"/"Nova" (dona, 2026-12-03) |
| C, modelo de capacidade | Sem mudança de modelo e sem migração: "nas reservas é 2 capacidades e no caixa é 3 capacidades". Reservas: carne (tradicional + simples) e vegana. Dia do evento, Caixa e Cozinha: tradicional, simples e vegana (pools). Só a redação do spec muda (dona, 2026-12-03; substitui a escolha anterior de 3 contadores e torna M1/M2 sem objeto) |
| Cozinha edita o quê, por tipo? | No dia do evento a cozinha já edita as 3 pools (BR-ALM-EVT-017); nas reservas, os 2 grupos. Nada muda (dona, 2026-12-03: "são 2 tipos na reserva e 3 tipos no dia do evento/caixa") |
| B, edição no Caixa | Trocar a checkbox fixa "Forçar" pela mesma confirmação sob demanda; amplia a Q4. Telas de Reservas ficam como estão (dona, 2026-12-03) |
| Anônimo precisa ser vinculado depois? | Sem caso identificado |
| Casos reais de remoção | Erro/duplicada, desistência, no-show |
| Pagar junto é obrigatório? | Não; 5 a 15 voluntários pagam na saída; pré-pagos pagam diferença |
| Subtotal da cozinha desconta o quê? | Walk-ins já atendidos no caixa (esclarecimentos) |
| Compras: o que registrar? | Valor e o que foi comprado; sem comprador nem comprovante |
| Pago com valor: o quê? | Total pago; não doação, forma nem hora |
| Tamanho típico do pedido | 3 a 5 itens |

## Baseline git

Registrado no início da Fase 1. Não atualizar depois.

- **Branch:** develop
- **HEAD:** 722d72ac0a596fd6f58de9b010d87b9e36a21a46
- **Upstream:** origin/develop
- **Estado de sync:** em sync
- **Working tree:** limpa

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica
- [x] Fronteiras de escopo explícitas: o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas: nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada
