# Analyst: Atendimento Fraterno — Hub de subtelas + tela de Recepção do dia

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> Refina a entrega de `af-recepcao-base`: a tela única atual serve bem como gerência de agendamentos, mas mistura essa função com a operação da porta. Esta mordida separa as duas em subtelas, seguindo o padrão de navegação já estabelecido no módulo Almoço.

## Objetivo

**Escopo:** Medium

A tela única em `/atendimento` lista todos os agendamentos (qualquer data) com formulários de criação e edição — funciona como gerência, não como recepção. O voluntário da **Recepção do AF** (persona desktop, durante a sessão de quarta) precisa de uma visão focada exclusivamente no dia de hoje para operar a porta: ver quem está marcado, registrar chegadas e ausências, sem o ruído de datas futuras. Esta mordida reorganiza o módulo em um hub de subtelas (padrão do Almoço) e cria a tela de Recepção do dia. A tela de Recepção é a fundação da futura lista de check-in unificada (agendamentos + passes na mordida #9), por isso cada item já indica sua origem.

## Escopo

**Incluído:**

- **Hub em `/atendimento`**: grid de cards no mesmo padrão visual e de interação do hub do Almoço, com cards **Recepção** e **Agendamentos** ativos, e cards **Passes** (mordida #9) e **Serviços mensais** (mordida #10) desabilitados com indicação "em breve".
- **Mover a tela atual** de gerência para `/atendimento/agendamentos`, sem mudança de comportamento (criar agendamento, encaixe, editar, remarcar, cancelar, mudar status).
- **Nova tela `/atendimento/recepcao`**: lista somente os agendamentos com data de hoje (incluindo walk-ins), com nome, slot, telefone/observação quando existirem, status e **origem** do item (nesta entrega: agendamento regular ou encaixe; passes entram na #9).
- Na tela de Recepção, **ações rápidas de porta**: marcar chegada (`confirmado`), reverter chegada (`agendado`), marcar ausência (`no-show`).
- Na tela de Recepção, **remarcar** e **marcar consulta seguinte**: em vez de duplicar formulários, essas ações levam o usuário à tela de gerência com o formulário de novo agendamento pré-preenchido com nome e telefone do atendido. Remarcar também atualiza o status do item para `remarcado` antes de navegar (comportamento já existente na gerência); marcar consulta seguinte não altera o status do item atual.
- Na tela de Recepção, **registrar encaixe** — a porta é onde o walk-in aparece; o formulário é o mesmo comportamento já existente na gerência.
- **Cancelados de hoje permanecem visíveis** na lista da Recepção, distinguíveis visualmente dos demais.
- Ordenação da lista do dia: a já provida pelo backend (slots fixos em ordem cronológica, walk-ins ao fim, empate por criação).

**Excluído (não-objetivos):**

- Qualquer mudança de backend — endpoint `GET /atendimento/agendamentos?date=` e regras de negócio já existem e não mudam.
- Edição de campos e cancelamento na tela de Recepção — essas operações continuam exclusivas da tela de gerência (`/atendimento/agendamentos`). Remarcar e marcar consulta seguinte existem na Recepção apenas como atalhos de navegação para a gerência pré-preenchida, sem formulário próprio.
- Passes e lista de check-in unificada de 3 fontes — mordida #9. Aqui apenas se deixa o campo de origem visível para acomodá-la.
- Serviços mensais — mordida #10.
- Filtros, busca ou seleção de outra data na tela de Recepção — ela é exclusivamente "hoje".
- Redesign da tela de gerência — ela muda de rota, não de comportamento.

## Comportamento

Declarativo — o quê, não como.

- Quando um usuário com `roles.atendimento` definido abre `/atendimento`, o sistema deve exibir o hub com os cards Recepção, Agendamentos (ativos), Passes e Serviços mensais (desabilitados, "em breve").
- Quando o usuário toca no card Recepção, o sistema deve exibir a lista dos agendamentos cuja data é hoje, incluindo walk-ins e cancelados.
- Quando o usuário toca no card Agendamentos, o sistema deve exibir a tela de gerência com o comportamento atual (lista completa, criação, encaixe, edição, remarcação, cancelamento).
- Quando a Recepção exibe um item, o sistema deve mostrar nome, slot (quando houver), status e a origem do item (agendamento regular ou encaixe).
- Quando o usuário marca a chegada de uma pessoa na Recepção, o sistema deve atualizar o status para `confirmado`; quando reverte, deve voltar para `agendado`.
- Quando o usuário marca uma pessoa como ausente na Recepção, o sistema deve atualizar o status para `no-show` e manter o item visível na lista.
- Quando o usuário aciona "remarcar" em um item da Recepção, o sistema deve atualizar o status para `remarcado` e levar o usuário à tela de gerência com o formulário de novo agendamento pré-preenchido com nome e telefone do atendido.
- Quando o usuário aciona "marcar consulta seguinte" em um item da Recepção, o sistema deve levar o usuário à tela de gerência com o formulário de novo agendamento pré-preenchido com nome e telefone, sem alterar o status do item atual.
- Quando um agendamento de hoje está `cancelado`, o sistema deve mantê-lo visível na lista da Recepção, visualmente distinto e sem ações de chegada.
- Quando o usuário registra um encaixe pela Recepção, o sistema deve criá-lo com o mesmo comportamento e validações do encaixe da gerência, e a lista do dia deve refletir o novo item.
- Quando não há agendamentos para hoje, a Recepção deve exibir um estado vazio orientando o registro de encaixe.
- Quando um usuário sem `roles.atendimento` tenta acessar qualquer rota do módulo, o sistema deve negar o acesso (comportamento existente do guard, que deve cobrir as rotas novas).

## Regras e restrições

- Acesso a todas as rotas do módulo exige `roles.atendimento ∈ {"membro", "atendente"}` (BR-ACL-007) — sem distinção de capacidade entre os dois valores neste escopo.
- "Hoje" é a data local do dispositivo da recepção, como já praticado na tela atual (o backend revalida contra America/Toronto).
- Nenhuma escrita nova no Firestore: as mutações da Recepção reutilizam as operações existentes (mudança de status, criação de walk-in), que já carregam audit atômico no backend.
- Strings de UI em pt-BR.
- Persona Recepção AF é desktop; a tela deve, ainda assim, seguir o padrão responsivo do app (o hub e a gerência atendem também usuários mobile).

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| Nenhum agendamento hoje | Estado vazio na Recepção com orientação para registrar encaixe |
| Todos os itens de hoje cancelados | Lista exibe todos, distintos visualmente, sem ações de chegada; sem estado vazio |
| Item `realizado` ou `remarcado` na lista de hoje | Visível com seu status; ações de chegada não se aplicam (mudanças além de chegada/ausência ficam na gerência) |
| Item `no-show` | Visível; é estado próprio, setado explicitamente pela recepção — sem ação de "reverter para agendado". Pessoa que chega atrasada: "Confirmar chegada" (→ `confirmado`) segue disponível |
| Encaixe registrado com data ≠ hoje pela Recepção | Criação aceita (regra dos 15 dias vale), mas o item não aparece na lista do dia — a lista continua fiel a "hoje" |
| Virada de dia com a tela aberta | Sem tratamento automático nesta entrega; recarregar a tela reflete o novo dia |
| Link/bookmark antigo para `/atendimento` | Passa a mostrar o hub, não a lista — mudança aceita |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| A Recepção mostra apenas nomes? | Não — nome, slot, status e origem, com ações de chegada. "Apenas nomes" era sobre focar no dia de hoje, não sobre reduzir a informação por item |
| Cancelados aparecem na lista do dia? | Sim, visíveis e distinguíveis (confirmado pelo user em 2026-07-03) |
| Item indica origem? | Sim — agendamento ou, futuramente, passe (mordida #9). Nesta entrega distingue agendamento regular de encaixe |
| Ordenação da lista do dia | A do backend, já pensada para a porta: slots cronológicos, walk-ins ao fim |
| Encaixe pode ser registrado pela Recepção? | Sim — o walk-in aparece na porta (confirmado pelo user em 2026-07-03) |
| Ações rápidas disponíveis na Recepção | Chegada/reverter/no-show inline; remarcar e marcar consulta seguinte como atalhos que navegam à gerência pré-preenchida; editar e cancelar só na gerência (confirmado pelo user em 2026-07-03) |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (Recepção do AF, operação da porta na quarta)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (Recepção AF é desktop; app segue responsivo)
