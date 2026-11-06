# Analyst: Seletor de evento nas telas do Almoço

> Fase 1: definição do problema. Precisa de aprovação antes da Fase 2.

## Objetivo

**Escopo:** Large

Hoje o Caixa, a Cozinha, a Folha de takeout e as Reservas do Almoço ficam presos ao "próximo evento" (data >= hoje, fuso de Toronto). Não dá para abrir outro evento por essas telas. Alguns casos em que isso atrapalha:
- O Caixa (persona Caixa, `roles.almoco`) precisa voltar a um evento que acabou de passar para corrigir um pagamento ou um check-in.
- A Cozinha precisa ver o evento do dia mesmo depois da virada da data.
- A Folha de takeout precisa ser reimpressa de um evento específico.
- Quem cuida das reservas (persona Reservador) precisa consultar outro evento.

O relatório financeiro (BR-ALM-CXA-019, spec arquivada `2026-09-27-almoco-relatorio-financeiro`) já tem seletor de evento com a escolha em `?evento=` na URL. Esta feature leva um seletor às outras quatro telas, com uma regra de evento padrão única: o evento de data mais próxima de hoje.

Escopo Large: só frontend, mas são quatro telas, duas delas com listeners `onSnapshot` que precisam ser trocados com o evento. Elas ganham uma regra compartilhada de padrão e de lista, e os links entre as telas passam a levar o evento escolhido. Não há endpoint novo, dado novo nem mudança de permissão.

## Escopo

**Incluído:**
- Seletor de evento no Caixa (`/almoco/caixa`), na Cozinha (`/almoco/cozinha`) e na Folha de takeout (`/almoco/folha-takeout`). Nessas três telas a escolha fica em `?evento=<id>`.
- Seletor de evento na tela de reservas de um evento (`/almoco/eventos/{id}/reservas`). Trocar de evento navega para as reservas do evento escolhido.
- Nova regra de evento padrão, a mesma nas quatro telas e no atalho `/almoco/reservas`: o evento de data mais próxima de hoje, passado ou futuro.
- Aviso visível quando a tela mostra um evento que não é o padrão.
- Links do Caixa ("Relatório financeiro" e "Folha de takeout") e a volta do "Dividir reserva" passam a carregar o evento escolhido.

**Excluído (não-objetivos):**
- Backend, endpoints, Firestore, `firestore.rules` e permissões não mudam.
- Nenhuma regra nova de "somente leitura" para eventos passados. As regras do backend continuam valendo como estão.
- O relatório financeiro não muda (seletor, lista com todos os eventos e padrão "mais recente com data <= hoje", BR-ALM-CXA-019).
- O seletor não ganha busca, filtro nem agrupamento. É uma lista simples de datas.
- Os cards do hub `/almoco` continuam abrindo as telas sem evento na URL (cada tela cai no padrão).
- A lista de eventos (`/almoco/eventos`) não muda.

## Definições

- **Hoje:** data corrente no fuso de Toronto, o mesmo critério que as telas já usam.
- **Eventos oferecidos:** os eventos com data >= hoje − 90 dias, ou seja, a janela de 90 dias para trás e todos os futuros. É a mesma janela de edição de evento que já existe (BR de janela de 90 dias, `editWindowDays`).
- **Evento padrão:** entre os eventos oferecidos, o de menor distância em dias até hoje, para trás ou para frente. Um evento hoje tem distância 0. **Desempate:** se um evento passado e um futuro estão à mesma distância, vence o futuro, porque é o próximo serviço. O empate é possível: a regra de 15 dias entre eventos (BR-ALM-EVT-001) só impede empates a distâncias menores que 8 dias. **Recuo:** se não há evento oferecido, mas existem eventos cadastrados (todos com mais de 90 dias), o padrão é o evento mais próximo de hoje entre todos, mesmo fora da janela. Ele entra no seletor como qualquer evento indicado fora da janela (S3). Só não há padrão quando não existe nenhum evento cadastrado. A regra é a mesma nas quatro telas e em `/almoco/reservas` (S1, S2).

## Comportamento

### Comum às quatro telas

- O seletor deve listar os eventos oferecidos, identificados pela data em dd/MM/yyyy, em ordem cronológica.
- Quando a tela abre sem evento indicado, o sistema deve selecionar o evento padrão.
- Quando o evento indicado existe, o sistema deve abrir nele, mesmo que esteja fora da janela de 90 dias (link antigo, ou reservas abertas a partir da lista de eventos). Nesse caso o evento aparece no seletor, além dos eventos oferecidos, para a seleção ficar visível.
- Quando o evento selecionado não é o evento padrão, o sistema deve mostrar um aviso visível e persistente, por exemplo "Você está no evento de dd/MM/yyyy, não no evento mais próximo de hoje (dd/MM/yyyy)." Sem evento padrão, o aviso cita só a data selecionada.
- Quando o evento indicado não existe, o sistema deve abrir sem seleção e pedir para escolher um evento no seletor, sem erro.
- Quando não existe nenhum evento cadastrado, o sistema deve mostrar o estado vazio da tela, dizendo que não há evento.

### Caixa

- Quando abre com `?evento=` vazio, deve agir como se o parâmetro não existisse e cair no padrão.
- Quando abre com `?evento=<id>` de um evento que não existe, deve abrir sem seleção e pedir para escolher um no seletor, sem erro.
- Quando o operador escolhe outro evento, o sistema deve passar a mostrar ao vivo as reservas, as pools de walk-in, os produtos e o fundo de caixa desse evento, e atualizar `?evento=` sem recarregar a página. Dados do evento anterior não podem continuar chegando nem aparecer misturados.
- Na troca, busca, filtro de status, ordenação e qualquer linha expandida limpa voltam ao estado inicial.
- Quando há edição, pagamento ou walk-in com alterações não salvas e o operador tenta trocar de evento, o sistema deve recusar a troca, manter o evento atual no seletor e avisar para salvar ou descartar antes, como já faz com a expansão suja.
- Com qualquer evento selecionado, todas as funções do Caixa funcionam como hoje: check-in, pagamentos, edição inline, walk-in, dividir e fundo de caixa. Se o backend recusar algo, a mensagem dele aparece como hoje.
- "Relatório financeiro" e "Folha de takeout" devem abrir em nova aba já no evento selecionado.
- Ao voltar de "Dividir reserva" aberto pelo Caixa, salvando ou cancelando, o Caixa deve reabrir no mesmo evento.
- F5 ou link copiado reabrem no evento de `?evento=`.
- "Recarregar", no banner de erro do listener, deve reconectar o evento selecionado e não voltar ao padrão.

### Cozinha

- Mesmas regras de `?evento=` (vazio, inexistente, F5) do Caixa.
- Quando a cozinha escolhe outro evento, o sistema deve passar a mostrar ao vivo os totais (véspera) ou o "não chegaram" e as pools (dia), além dos produtos desse evento, e atualizar `?evento=`. Dados do evento anterior não podem continuar chegando.
- Com qualquer evento selecionado, as funções da Cozinha funcionam como hoje (abrir o dia, ajustar pools, produtos), sujeitas às regras atuais do backend.
- Quando há um salvamento em andamento, a troca de evento deve esperar o fim ou ser bloqueada.
- "Recarregar" reconecta o evento selecionado.
- O seletor tem que caber e ser usável no celular (persona Cozinha é mobile).

### Folha de takeout

- Mesmas regras de `?evento=` (vazio, inexistente, F5) do Caixa.
- Quando o voluntário escolhe outro evento, o sistema deve carregar e mostrar a folha desse evento e atualizar `?evento=`.
- "Atualizar" recarrega o evento selecionado e não volta ao padrão.
- Na impressão, o seletor e o aviso de evento não padrão não aparecem, assim como os botões hoje (BR-ALM-CXA-011). A folha impressa identifica o evento pela data no cabeçalho, como hoje.
- Respostas atrasadas de um evento anterior (troca rápida) devem ser descartadas.

### Reservas

- Quando o voluntário abre `/almoco/reservas`, o sistema deve levá-lo às reservas do evento padrão, inclusive pelo recuo fora da janela. Só vai para a lista de eventos quando não existe nenhum evento cadastrado.
- A tela de reservas de um evento deve mostrar o seletor com o evento atual selecionado.
- Quando o voluntário escolhe outro evento, o sistema deve navegar para as reservas desse evento e mostrar reservas, vagas restantes e avisos dele. O "voltar" do navegador retorna ao evento anterior.
- Quando há pagamento ou cancelamento em andamento, a troca deve esperar o fim ou ser bloqueada. Nenhuma resposta de um evento pode ser aplicada à lista de outro.
- O banner "Há reservas abertas para dd/MM" e o aviso "Este evento está muito longe" continuam com a regra de hoje, calculados para o evento exibido. O aviso de evento não padrão não pode duplicar a mensagem deles. Como os três avisos convivem é decisão da Fase 2, desde que nenhuma informação se perca.

## Regras e restrições

- Acesso igual ao de hoje: qualquer valor de `roles.almoco` (BR-ACL-005). O seletor não muda quem vê o quê.
- O seletor usa só os eventos que a listagem de eventos já devolve. Nenhuma consulta nova ao backend.
- O evento selecionado é a fonte de toda escrita da tela. A tela nunca pode mostrar um evento e gravar em outro.
- Ao trocar de evento no Caixa e na Cozinha, os listeners do evento anterior são encerrados antes dos do novo. Não fica assinatura viva de um evento que não aparece mais.
- Respostas atrasadas de um evento anterior (carga, resolução de identidades) são descartadas depois da troca.
- A regra do evento padrão e da janela de eventos oferecidos é uma só para as quatro telas e para `/almoco/reservas`. Não pode haver duas versões que divirjam.
- Strings de UI em pt-BR. Datas em dd/MM/yyyy na UI.
- Dispositivo: Caixa é desktop. Cozinha é celular. Reservas é celular ou computador. A Folha de takeout é desktop e serve para imprimir. O seletor tem que funcionar no celular onde a persona é mobile.

## Suposições confirmadas (Liz, 2026-10-12)

- **S1.** Cozinha e Folha de takeout seguem a mesma janela (90 dias para trás + futuros) e o mesmo padrão (mais próximo, empate → futuro) do Caixa. _Confirmada._
- **S2.** Com eventos cadastrados, mas todos com mais de 90 dias, o padrão é o evento mais próximo de todos, mesmo fora da janela (recuo em *Definições*). `/almoco/reservas` vai a ele. A lista de eventos fica só para quando não existe nenhum evento. O mesmo recuo vale nas quatro telas, para a regra continuar única. _Confirmada (Liz escolheu o mais próximo fora da janela)._
- **S3.** Um evento indicado explicitamente (pela URL ou pelo caminho) e fora da janela abre normalmente e aparece no seletor. A janela limita o que é oferecido, não o que pode ser aberto. _Confirmada._
- **S4.** Na Cozinha, valores digitados e não salvos em "Abrir o dia" são descartados ao trocar de evento. Só o salvamento em andamento bloqueia a troca. _Confirmada._
- **S5.** O aviso de evento não padrão aparece nas quatro telas. Na Folha, aparece só na tela, nunca na impressão. _Confirmada._

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| Evento hoje | É o padrão (distância 0) |
| Passado a 8 dias e futuro a 8 dias | Padrão = o futuro |
| Passado a 3 dias e futuro a 12 dias | Padrão = o passado. As telas abrem nele, com tudo funcionando |
| `?evento=` com id inexistente | Abre sem seleção e pede para escolher, sem erro |
| `?evento=` vazio | Cai no padrão |
| `?evento=` de evento com mais de 90 dias | Abre nele, ele aparece no seletor, com o aviso de evento não padrão |
| Eventos cadastrados, mas todos com mais de 90 dias, sem indicação | Abre no mais próximo de todos (recuo), que entra no seletor. `/almoco/reservas` vai às reservas dele |
| Evento futuro a 200 dias e passado a 100 dias, nenhum outro | O padrão é o futuro (é o único oferecido). O recuo só age quando não há nenhum oferecido |
| Nenhum evento cadastrado | Estado vazio da tela. `/almoco/reservas` vai para a lista de eventos |
| Troca no Caixa com rascunho sujo | Recusada, seletor volta ao evento atual, aviso para salvar ou descartar |
| Troca rápida entre vários eventos (qualquer tela) | Só o último escolhido aparece |
| Listener do evento anterior em erro no momento da troca | O banner de erro some. Só um erro do novo evento o traz de volta |
| Dividir reserva aberto pelo Caixa, depois salvar ou cancelar | Volta ao Caixa no mesmo evento |
| Relatório ou Folha abertos pelo Caixa | Abrem no evento escolhido no Caixa |
| Hub `/almoco` → Caixa, Cozinha ou Folha | Abrem no padrão |
| Reservas: troca com pagamento ou cancelamento em andamento | Sem resposta cruzada entre eventos |
| Reservas aberta da lista de eventos para um evento antigo | Abre normalmente, com o evento no seletor e o aviso |
| Folha impressa | Sem seletor, sem aviso, sem botões. Data do evento no cabeçalho |
| Usuário sem `roles.almoco` | Não acessa, como hoje |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| Q1 Padrão do Caixa sem `?evento=` | Evento de data mais próxima de hoje, passado ou futuro. Desempate → o futuro _(Liz, 2026-10-12; desempate proposto pela análise)_ |
| Q2 Eventos do seletor do Caixa | Janela de 90 dias para trás + todos os futuros _(Liz, 2026-10-12)_ |
| Q3 Evento não padrão no Caixa | Tudo funciona, com aviso visível de que não é o evento padrão _(Liz, 2026-10-12)_ |
| Q4 Reservas | Seletor em `/almoco/eventos/{id}/reservas`, trocar navega para o caminho do outro evento. `/almoco/reservas` vai para o evento padrão (mesma regra do Caixa), e para a lista de eventos só quando não existe nenhum evento _(Liz, 2026-10-12; S2 confirmada)_ |
| Q5 Links do Caixa | Relatório financeiro e Folha de takeout levam o evento escolhido. A volta do Dividir mantém o evento _(Liz, 2026-10-12)_ |
| Q6 Cozinha e Folha de takeout | Entram no escopo, com seletor próprio _(Liz, 2026-10-12; regras em S1)_ |
| Q7 Troca com rascunho sujo no Caixa | Recusada com aviso, como a regra de expansão suja _(Liz, 2026-10-12)_ |

## Baseline git

Registrado no início da Fase 1. Não atualizar depois.

- **Branch:** develop
- **HEAD:** 3c474c7723c1327ad90642e91218590711ab1b2f
- **Upstream:** origin/develop (8c34f3e4792f3c16494f070fba513489cb8533da, após `git fetch`)
- **Estado de sync:** à frente (8 commits à frente, 0 atrás)
- **Working tree:** limpa

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica
- [x] Fronteiras de escopo explícitas: o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas (S1–S5 confirmadas, Analyst aprovado pela Liz em 2026-10-12)
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada
