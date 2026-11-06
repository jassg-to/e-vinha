# Analyst: Atendimento Fraterno — Recepção base (agendamentos)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> Primeira fatia da mordida #8 `af-agendamentos-base` do [ROADMAP](../ROADMAP.md). Ativa o módulo (substitui o stub 501) com o mínimo que a recepção opera na porta. As partes de #8 ligadas a papel atendente (emergenciais, voluntários, travamento 24h) ficam para uma mordida seguinte.

## Objetivo

**Escopo:** Large

A recepção do Atendimento Fraterno é o voluntário que recebe as pessoas na porta da sessão de quarta-feira e precisa de uma tela onde registrar quem chegou. Hoje o módulo é só um stub que responde HTTP 501 e páginas vazias. Esta mordida dá à persona **Recepção do AF** (`roles.atendimento = "membro"` ou `"atendente"`) a capacidade fundamental de **criar, listar e operar agendamentos da sessão do dia** — a fundação sobre a qual passes (#9) e serviços mensais (#10) serão construídos.

## Escopo

**Incluído:**

- Entidade `Agendamento` e a coleção que a persiste.
- Criação de agendamento regular para a sessão de quarta-feira: data DEVE ser quarta; slot DEVE ser um dos quatro fixos `18:10`, `18:35`, `19:00`, `19:30`; no máximo 2 agendamentos não-cancelados por `(data, slot)`.
- Criação de **walk-in**: sem slot, qualquer dia da semana, data até 15 dias no passado.
- Campos por agendamento: nome do atendido (obrigatório), telefone (string livre, opcional), data, slot (quando aplicável), status, observação opcional.
- Status: `agendado`, `confirmado`, `walk-in`, `realizado`, `cancelado`, `remarcado`, `no-show`. Transições livres entre qualquer status.
- Operação de chegada pela recepção: marcar `confirmado` (chegou) e poder reverter para `agendado`; marcar `no-show`.
- Atalho de remarcação: ao marcar `remarcado`, oferecer abertura de um novo agendamento pré-preenchido com nome e telefone.
- Edição de qualquer campo e cancelamento de agendamentos. Cancelamento exige confirmação. Edição de `data`/`slot` revalida a capacidade do slot.
- Lista da sessão do dia: ao abrir o módulo, exibe os agendamentos da data de hoje (incluindo walk-ins), com nome, slot e status, ordenada de forma legível para a porta.
- Heurística de telefone (inferência de país e link WhatsApp/Instagram) aplicada **na UI**; a API aceita a string como veio.
- Audit de toda mutação de estado, no mesmo batch/transaction da escrita.

**Excluído (não-objetivos):**

- **Agendamentos emergenciais** (`isEmergency`) — AGD-005/006. Mordida seguinte.
- **`plannedVolunteerUid` e `actualVolunteerUid`**, validação de papel `atendente` para esses campos, e o **travamento de 24h** pós-`date` — AGD-011..016. Mordida seguinte.
- **Passes e prescrições** (`PrescricaoPasse`, `PasseSessao`, ação "Recebeu passe") e a **lista de check-in unificada de 3 fontes** — PSS-*, mordida #9. Nesta entrega a lista é só de agendamentos.
- **Serviços mensais** (Irradiação/AED, inscrições) — SVC-*, mordida #10.
- **Bloqueio AGD-009** (`realizado`→outro quando há inscrição vinculada) — só faz sentido após #10. Nesta entrega marcar `realizado` apenas muda o status, sem efeito a jusante.
- **Autocomplete `/contatos/lookup`** — AGD-021, mordida #11.
- **Tela de histórico por pessoa** — depende de passes; mordida #9.
- Edição de eventos passados além de regras já citadas; relatórios; exportação.

## Comportamento

Declarativo — o quê, não como.

- Quando um usuário com `roles.atendimento` definido (`membro` ou `atendente`) abre o módulo AF, o sistema deve exibir os agendamentos da data de hoje.
- Quando um usuário cria um agendamento regular, o sistema deve aceitar somente se a data for uma quarta-feira e o slot for um dos quatro fixos.
- Quando um usuário tenta criar ou editar um agendamento que faria uma combinação `(data, slot)` ultrapassar 2 agendamentos não-cancelados, o sistema deve rejeitar a operação e explicar o motivo em pt-BR.
- Quando um usuário registra um walk-in, o sistema deve criar um agendamento com status `walk-in`, sem exigir slot, aceitando qualquer dia desde que a data não seja anterior a 15 dias atrás.
- Quando um usuário marca a chegada de uma pessoa, o sistema deve atualizar o status para `confirmado`; quando marca novamente/reverte, deve voltar para `agendado`.
- Quando um usuário marca uma pessoa como ausente, o sistema deve atualizar o status para `no-show` e manter o registro visível na lista do dia.
- Quando um usuário marca um agendamento como `remarcado`, o sistema deve oferecer abrir um novo agendamento já preenchido com nome e telefone do atendido.
- Quando um usuário edita a `data` ou o `slot` de um agendamento, o sistema deve reaplicar a validação de capacidade do slot.
- Quando um usuário cancela um agendamento, o sistema deve exigir confirmação antes de prosseguir e marcar o status como `cancelado`.
- Quando qualquer mutação de agendamento é persistida, o sistema deve registrar a entrada de audit correspondente na mesma operação atômica.
- Quando um usuário sem `roles.atendimento` tenta acessar o módulo ou suas operações, o sistema deve negar o acesso.

## Regras e restrições

- Acesso ao módulo e a todas as operações desta mordida exige `roles.atendimento ∈ {"membro", "atendente"}` (BR-ACL-007). Não há distinção de capacidade entre `membro` e `atendente` dentro deste escopo.
- `actorUID` sempre vem de `middleware.UIDFromContext` — nunca do body.
- Verificação de permissão acontece antes de qualquer I/O no Firestore.
- Agendamento regular: data é quarta-feira (BR-AF-AGD-001); slot ∈ {`18:10`,`18:35`,`19:00`,`19:30`} (BR-AF-AGD-002); máx. 2 por `(data, slot)` contando status ≠ `cancelado` (BR-AF-AGD-003), revalidado na edição (BR-AF-AGD-019).
- Walk-in: sem slot; data de hoje até 15 dias no passado; qualquer dia da semana (BR-AF-AGD-004).
- Status válidos = os sete de BR-AF-AGD-007; transições livres (BR-AF-AGD-008). Sem rigidez de máquina de estados nesta fase.
- `phone` é string livre — a API não valida formato (BR-AF-AGD-020). A heurística de país/link é responsabilidade exclusiva da UI.
- Toda mutação que altera estado registra audit no mesmo batch/transaction (AD-002), seguindo o padrão do módulo Almoço (`audit.Data(actorUID, "agendamento", id, "...")`).
- Mensagens de erro da API e strings de UI em pt-BR. Datas ISO-8601 no wire, `dd/MM/yyyy` na UI, 24h.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Criar agendamento regular em dia que não é quarta | Rejeitado com erro pt-BR explicando que sessões são às quartas |
| Criar agendamento regular sem slot ou com slot inválido | Rejeitado com erro pt-BR |
| Terceiro agendamento no mesmo `(data, slot)` | Rejeitado; capacidade do slot esgotada |
| Editar agendamento movendo-o para um slot já cheio | Rejeitado pela revalidação de capacidade |
| Cancelar um agendamento libera vaga no slot | Sim — o cancelado não conta para o limite de 2 |
| Walk-in com data > 15 dias no passado | Rejeitado com erro pt-BR |
| Walk-in em dia que não é quarta | Aceito (restrição de quarta não se aplica a walk-in) |
| Marcar chegada por engano | Reversível: toggle `confirmado` ↔ `agendado` |
| Lista do dia sem nenhum agendamento | Estado vazio claro, com ação para criar agendamento/walk-in |
| Telefone começando com `@`, `+`, letra ou dígitos | API armazena como veio; UI decide o link/heurística |
| Usuário com `roles = {}` ou sem `roles.atendimento` | Negado (tela de espera / 403 na API) |
| Marcar `realizado` nesta fase | Apenas muda o status; sem voluntário, sem travamento, sem efeito a jusante (gancho de #9/#10) |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| "Recepção básica" = todo o #8 ou fatia fina? | **Fatia fina** — Agendamento + sessão/slots/capacidade + walk-ins + status de chegada + lista do dia + editar/cancelar. Emergenciais, voluntários + trava 24h e validação de papel atendente ficam para a mordida seguinte. |
| A lista do dia já inclui passes (3 fontes)? | **Não** — só agendamentos do dia. A lista unificada de 3 fontes é a mordida #9. Renderização deve ser preparada para evoluir, sem implementar passes agora. |
| Dispositivo desktop ou mobile? | **Desktop-first** — a recepção opera em computador fixo na entrada (persona Recepção é desktop). A tela deve continuar utilizável no celular (onboarding em mobile, J14), mas o alvo diário é desktop. |
| Agendamento precisa de audit? | **Sim** — convenção do módulo Almoço audita toda mutação no mesmo batch/transaction; agendamentos seguem o mesmo padrão. |
| Greenfield ou brownfield? | **Greenfield** — substitui o stub 501 `backend/internal/atendimento/handler.go`; não há comportamento prévio real para delta. Sem `Delta.md`. |
| Divergência de roadmap? | Esta fatia carva a #8 em duas. O restante de #8 (emergenciais, voluntários, trava 24h, gancho AGD-009) vira mordida seguinte. ROADMAP a ser atualizado na Fase 2/4. |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (Recepção AF, `roles.atendimento`)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada
