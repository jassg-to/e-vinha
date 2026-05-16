# Serviços Mensais — Atendimento Fraterno

Prefixo: `BR-AF-SVC`

Dois serviços de encaminhamento mensal: **Irradiação** e **Atendimento Espiritual à Distância (AED)**. Ambos têm inscrições com vagas limitadas e são gerenciados transacionalmente para evitar race conditions.

---

## Capacidade e Vagas

**BR-AF-SVC-001** — Cada `ServicoMensal` tem um campo `vagasRestantes: int` que é um contador denormalizado. A API o atualiza dentro de transações Firestore a cada inscrição ou cancelamento.

**BR-AF-SVC-002** — **Irradiação (soft cap):** inscrições são aceitas mesmo com `vagasRestantes = 0`. O contador vai negativo indefinidamente. A UI sinaliza overbooking visualmente com indicador `[+]` ativo ao lado do período.

**BR-AF-SVC-003** — **AED (hard cap):** a API rejeita inscrições quando `vagasRestantes = 0`. A UI exibe "LOTADO" sem botão de inscrição disponível.

**BR-AF-SVC-004** — Reduzir a capacidade de um `ServicoMensal` para um valor menor que o número atual de inscritos é rejeitado pela API.

---

## Criação Manual

**BR-AF-SVC-015** — Somente usuários com `roles.atendimento = "atendente"` PODEM criar um `ServicoMensal` manualmente. Na criação manual, `vagasRestantes` é inicializado como igual a `capacidade`.

**BR-AF-SVC-016** — A combinação `(tipo, periodo)` DEVE ser única. A API rejeita a criação de um `ServicoMensal` com `(tipo, periodo)` já existente.

---

## Criação Automática de Meses

**BR-AF-SVC-005** — Meses de `ServicoMensal` são criados automaticamente pelo backend na primeira inscrição para um período inexistente. A criação do serviço e a inscrição ocorrem em uma única transação Firestore.

**BR-AF-SVC-006** — A capacidade do mês criado automaticamente é copiada do mês real mais recente do mesmo tipo. Se nenhum mês real existir, os padrões são: Irradiação = 3, AED = 2.

**BR-AF-SVC-007** — A API retorna uma janela de pelo menos 3 meses (mês atual + 2 futuros). Se o último mês da janela já tiver ao menos uma inscrição (`vagasRestantes < capacidade`), um mês virtual extra é adicionado à janela.

**BR-AF-SVC-008** — Meses virtuais (que ainda não existem no Firestore) e meses reais são exibidos de forma idêntica no picker de inscrição.

---

## Inscrições

**BR-AF-SVC-009** — Inscrições SOMENTE podem ser criadas a partir de um agendamento com `status = realizado` e `actualVolunteerUid` definido, e SOMENTE pelo próprio `actualVolunteer`. Nome e telefone são pré-preenchidos do agendamento.

**BR-AF-SVC-010** — O campo `appointmentId` é armazenado na inscrição como referência ao agendamento de origem (opcional).

**BR-AF-SVC-011** — O picker de inscrição exibe os dois tipos agrupados por período em uma lista única, permitindo ao atendente comparar disponibilidade de Irradiação e AED lado a lado.

**BR-AF-SVC-012** — Alterar o `status` de um agendamento de `realizado` para qualquer outro é bloqueado pela API se existir `InscricaoServicoMensal` vinculada ao agendamento. O usuário deve cancelar as inscrições primeiro (ver `BR-AF-AGD-009`).

---

## Cancelamento e Ajuste de Capacidade

**BR-AF-SVC-013** — Somente usuários com `roles.atendimento = "atendente"` PODEM cancelar inscrições em serviços mensais. O cancelamento restaura `vagasRestantes` do serviço em transação Firestore.

**BR-AF-SVC-014** — Somente atendentes PODEM ajustar a capacidade de um `ServicoMensal` existente. Aumentar a capacidade incrementa `vagasRestantes` na diferença. Reduzir abaixo do número de inscritos é rejeitado pela API.
