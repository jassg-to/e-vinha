# Serviços Mensais — Atendimento Fraterno

Prefixo: `BR-AF-SVC`

Dois serviços de encaminhamento mensal: **Irradiação** e **Atendimento Espiritual à Distância (AED)**. Ambos têm inscrições com vagas limitadas e são gerenciados transacionalmente para evitar race conditions.

---

## Capacidade e Vagas

**BR-AF-SVC-001** — Cada `ServicoMensal` tem um campo `vagasRestantes: int` que é um contador denormalizado. A API o atualiza dentro de transações Firestore a cada inscrição ou cancelamento.

**BR-AF-SVC-002** — **Irradiação (soft cap):** inscrições são aceitas mesmo com `vagasRestantes = 0`. O contador vai negativo indefinidamente. A UI sinaliza overbooking visualmente com indicador `[+]` ativo ao lado do período.

**BR-AF-SVC-003** — **AED (hard cap):** a API rejeita inscrições quando `vagasRestantes = 0`. A UI exibe "LOTADO" sem botão de inscrição disponível.

**BR-AF-SVC-004** — Reduzir a capacidade de um `ServicoMensal` para um valor menor que o número atual de inscritos é rejeitado pela API (409, "capacidade mínima é N (número de inscritos atual)").

**BR-AF-SVC-017** — A capacidade DEVE ser maior que zero, tanto na criação manual quanto no ajuste. A API rejeita `capacidade <= 0` com 400 ("capacidade deve ser maior que zero").

---

## Criação Manual

**BR-AF-SVC-015** — Somente usuários com `roles.atendimento = "atendente"` PODEM criar um `ServicoMensal` manualmente. Na criação manual, `vagasRestantes` é inicializado como igual a `capacidade`.

**BR-AF-SVC-016** — A combinação `(tipo, periodo)` DEVE ser única. A API rejeita a criação de um `ServicoMensal` com `(tipo, periodo)` já existente.

> **Vale igual para o mês auto-criado** *(harden, A3)*. A unicidade de `(tipo, periodo)` não é uma regra checada à parte da criação automática (`BR-AF-SVC-005`) — é o próprio caminho (path) do documento, derivado de `tipo` e `periodo`. Duas inscrições simultâneas no mesmo período inexistente nunca produzem dois meses: uma delas encontra o mês que a outra acabou de criar e segue por ele, contabilizando as duas inscrições no mesmo documento.

> **Criação manual não aceita período passado** *(Analyst Q8)*. A API rejeita `periodo` anterior ao mês atual (fuso America/Toronto) tanto na criação manual quanto na auto-criação por inscrição — a janela do picker de inscrição nunca oferece um período passado, então o caso só existe na criação manual.

---

## Criação Automática de Meses

**BR-AF-SVC-005** — Meses de `ServicoMensal` são criados automaticamente pelo backend na primeira inscrição para um período inexistente. A criação do serviço e a inscrição ocorrem em uma única transação Firestore.

**BR-AF-SVC-006** — A capacidade do mês criado automaticamente é copiada do mês real mais recente do mesmo tipo. Se nenhum mês real existir, os padrões são: Irradiação = 3, AED = 2.

> **"Mais recente" é o de MAIOR período, não o criado por último** *(Analyst Q7)*. Se um atendente criou manualmente novembro/2026 com capacidade 5, uma inscrição para setembro/2026 herda 5 — é a decisão de capacidade mais atual que a casa tomou, não a ordem cronológica de criação na tela. Meses **virtuais** (sem documento) nunca são fonte de herança — só os reais.

**BR-AF-SVC-007** — A API retorna uma janela de pelo menos 3 meses (mês atual + 2 futuros). Se o último mês da janela já tiver ao menos uma inscrição (`vagasRestantes < capacidade`), um mês virtual extra é adicionado à janela.

**BR-AF-SVC-008** — Meses virtuais (que ainda não existem no Firestore) e meses reais são exibidos de forma idêntica no picker de inscrição.

---

## Inscrições

**BR-AF-SVC-009** — Inscrições SOMENTE podem ser criadas a partir de um agendamento com `status = realizado` e `actualVolunteerPessoaId` definido, e SOMENTE pelo próprio `actualVolunteer`. A inscrição **vincula-se ao catálogo** (decisão da dona, Analyst Q1): guarda o `pessoaId` canônico herdado do agendamento de origem, resolvido pela cadeia de mesclagem (`pessoas.ResolveChainSoft`), e nunca persiste nome nem telefone próprios — identidade é join vivo com `pessoas/{id}` no momento da resposta, mesmo precedente de Reserva (AD-046), Agendamento (AD-044) e Membro (AD-040).

**BR-AF-SVC-010** — O campo `appointmentId` é armazenado na inscrição como referência ao agendamento de origem.

> **A opcionalidade do campo é tolerância de modelo, não caminho de UI** *(Analyst Q5)*. Existe hoje um único caminho de criação (BR-AF-SVC-009), e por ele a referência ao agendamento está **sempre presente** — o gancho BR-AF-AGD-009 depende dela existir. `appointmentId` fica opcional no tipo só para não fechar a porta a uma inscrição avulsa futura, que nenhuma regra descreve hoje.

**BR-AF-SVC-011** — O picker de inscrição exibe os dois tipos agrupados por período em uma lista única, permitindo ao atendente comparar disponibilidade de Irradiação e AED lado a lado.

**BR-AF-SVC-012** — Alterar o `status` de um agendamento de `realizado` para qualquer outro, OU trocar/remover o `actualVolunteerPessoaId` de um agendamento `realizado`, é bloqueado pela API (409) se existir `InscricaoServicoMensal` vinculada ao agendamento. O usuário deve cancelar as inscrições primeiro (ver `BR-AF-AGD-009`).

**BR-AF-SVC-018** — A mesma Pessoa (por identidade canônica) não pode ter duas inscrições no mesmo `(tipo, periodo)`. A segunda tentativa é rejeitada com 409 ("esta pessoa já está inscrita neste mês").

> **Diferente do 409 *soft* do Almoço** *(Analyst Q6, AD-045)*. Lá a duplicata podia ser duas pessoas homônimas de verdade, então é dispensável por `force`; aqui a comparação é por vínculo de catálogo (canônico contra canônico), então duplicata é sempre erro — não existe "duas participações" no mesmo mês para a mesma pessoa. A regra vale só na **criação**: uma mesclagem que una duas pessoas já inscritas no mesmo mês não é desfeita automaticamente — as duas inscrições sobrevivem, re-apontadas, e cancelar uma é decisão humana (ver `docs/business-rules/controle-de-acesso.md` §Catálogo de Pessoas, varredura de classes uniformes na mesclagem).

---

## Cancelamento e Ajuste de Capacidade

**BR-AF-SVC-013** — Somente usuários com `roles.atendimento = "atendente"` PODEM cancelar inscrições em serviços mensais. Cancelar **remove o documento** da inscrição (decisão da dona, Analyst Q3) — não marca um estado `cancelada`. A devolução da vaga, a remoção do documento e o registro de auditoria (quem cancelou, quando, e de quem era a inscrição) ocorrem na **mesma** transação Firestore.

> **Sem estado morto** *(Analyst Q3)*. "Existe inscrição vinculada" (a pergunta que o gancho `BR-AF-AGD-009` faz) vira consulta simples de existência, sem filtro de status que um caminho novo possa esquecer — um filtro esquecido devolveria vaga fantasma sem erro visível. Mesmo idioma que `PasseSessao` (exclusão, não status) na spec irmã de prescrições.

**BR-AF-SVC-014** — Somente atendentes PODEM ajustar a capacidade de um `ServicoMensal` existente. Aumentar a capacidade incrementa `vagasRestantes` na diferença. Reduzir abaixo do número de inscritos é rejeitado pela API.
