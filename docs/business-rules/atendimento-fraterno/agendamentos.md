# Agendamentos — Atendimento Fraterno

Prefixo: `BR-AF-AGD`

Sessões ocorrem toda quarta-feira das 18:00 às 20:00. Cada sessão comporta até 6 consultas distribuídas em 4 slots de horário (máx. 2 por slot), mais walk-ins ilimitados.

---

## Criação

**BR-AF-AGD-001** — A data do agendamento DEVE ser uma quarta-feira, exceto quando `isEmergency = true`.

**BR-AF-AGD-002** — O slot DEVE ser um dos quatro fixos: `18:10`, `18:35`, `19:00`, `19:30`. Exceto quando `isEmergency = true`, que não exige slot.

**BR-AF-AGD-003** — Para uma dada combinação `(date, slot)`, o número de agendamentos com `status ≠ cancelado` DEVE ser no máximo 2. A API rejeita criação ou edição que violaria esse limite.

---

## Walk-ins

**BR-AF-AGD-004** — Walk-ins (`status = walk-in`) NÃO exigem slot. A data pode ser a sessão atual ou até 15 dias no passado. Qualquer dia da semana é aceito — a restrição a quartas-feiras não se aplica a walk-ins.

---

## Agendamentos Emergenciais

**BR-AF-AGD-005** — Agendamentos emergenciais (`isEmergency = true`) aceitam qualquer data, não exigem slot e são criados diretamente com `status = realizado`.

**BR-AF-AGD-006** — Em agendamentos emergenciais, `actualVolunteerUid` é opcional. Se informado, DEVE referenciar um usuário com `roles.atendimento = "atendente"` e aplica travamento imediatamente (ver `BR-AF-AGD-013`).

---

## Status e Transições

**BR-AF-AGD-007** — Os status possíveis são: `agendado`, `confirmado`, `walk-in`, `realizado`, `cancelado`, `remarcado`, `no-show`.

**BR-AF-AGD-008** — O sistema NÃO exige rigidez de transição de estados. Qualquer status PODE ser alterado para qualquer outro, com a exceção de `BR-AF-AGD-009`.

**BR-AF-AGD-009** — Alterar o status de `realizado` para qualquer outro é bloqueado pela API se o agendamento possuir `InscricaoServicoMensal` vinculada. O usuário deve cancelar as inscrições vinculadas primeiro.

**BR-AF-AGD-010** — Ao marcar o status como `remarcado`, o sistema DEVE oferecer um atalho para abrir o formulário de novo agendamento pré-preenchido com nome e telefone do atendido.

---

## Voluntário Planejado

**BR-AF-AGD-011** — O campo `plannedVolunteerUid` é opcional e representa o voluntário preferido para continuidade de caso. Quando informado, DEVE referenciar um usuário com `roles.atendimento = "atendente"`. Não aplica travamento — é apenas uma indicação de preferência, sem efeito no controle de acesso.

---

## Atendente e Travamento Pós-Atendimento

**BR-AF-AGD-012** — `actualVolunteerUid` é opcional ao marcar `realizado`. Quando informado, DEVE referenciar um usuário com `roles.atendimento = "atendente"`.

**BR-AF-AGD-013** — O travamento do registro entra em vigor 24 horas após a data do agendamento (`date`). Durante essa janela, qualquer membro com acesso ao módulo AF PODE editar o agendamento, mesmo que `actualVolunteerUid` esteja definido. Após a janela de 24 horas, somente o usuário identificado como `actualVolunteer` PODE editar ou cancelar esse agendamento.

**BR-AF-AGD-014** — Sem `actualVolunteerUid`, qualquer membro com acesso ao módulo AF PODE continuar editando o registro mesmo após `status = realizado`.

**BR-AF-AGD-015** — Prescrições de passe e encaminhamentos para serviços mensais SOMENTE ficam disponíveis em agendamentos com `status = realizado` e `actualVolunteerUid` definido.

**BR-AF-AGD-016** — Se o `actualVolunteer` identificado tiver seu acesso revogado posteriormente, o registro permanece travado sem mecanismo de override admin. Aceito conscientemente — correções com mais de uma semana de atraso são extremamente raras na prática do JASSG.

---

## Edição e Cancelamento

**BR-AF-AGD-017** — Qualquer usuário com acesso ao módulo AF PODE editar ou cancelar agendamentos com `status ≠ realizado`.

**BR-AF-AGD-018** — Cancelamento DEVE exibir diálogo de confirmação antes de prosseguir.

**BR-AF-AGD-019** — Ao editar `date` ou `slot` de um agendamento existente, a validação de capacidade de slot (máx. 2 por `(date, slot)`) DEVE ser reaplicada.

---

## Contato e WhatsApp

**BR-AF-AGD-020** — O campo `phone` é string livre. A API NÃO valida o formato — aceita qualquer string. A UI aplica heurística de inferência de país e tipo de link:

| Formato do valor | Comportamento da UI |
|---|---|
| Começa com dígitos (10 dígitos) | Infere Canadá `+1`; exibe link WhatsApp |
| Começa com dígitos (11 dígitos com DDD) | Infere Brasil `+55`; exibe link WhatsApp |
| Começa com `+` | Aceita qualquer número; aviso se não for `+1` ou `+55` |
| Começa com `@` | Exibe link do Instagram (`instagram.com/{handle}`) |
| Começa com letra | Texto livre; sem link automático |

---

## Autocomplete de Nome e Telefone

**BR-AF-AGD-021** — O sistema DEVE sugerir pares `(nome, telefone)` ao digitar em campos de nome ou telefone, via endpoint `GET /contatos/lookup?q=`. Os dados são agregados de `Agendamento` e `PasseSessao`. Não existe entidade `Pessoa` dedicada nesta fase.
