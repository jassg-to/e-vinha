# Delta: af-servicos-mensais

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.
> Companheiro do [Analyst.md](Analyst.md) (mordida **#10**, `Complex`).

O grosso desta mordida é **greenfield** (duas entidades novas, uma superfície nova). Este delta cobre só a parte que toca comportamento que **já existe e já está em produção**: o PATCH de agendamento, a ferramenta de mesclagem de duplicatas, o hub do módulo AF, e quatro regras de negócio escritas antes de existir implementação.

---

## ADICIONADO

Requisitos inteiramente novos — sem equivalente no sistema atual.

*Entidades e operações*

- **`ServicoMensal`**: mês de serviço de um dos dois tipos (Irradiação, AED), com capacidade e contador de vagas restantes mantido em transação (SVC-001).
- **`InscricaoServicoMensal`**: inscrição de uma pessoa num mês de serviço, referenciando o agendamento que a originou e o `pessoaId` herdado dele (SVC-009/010).
- **Criação manual de mês** por atendente, com unicidade de (tipo, período) (SVC-015/016).
- **Auto-criação de mês** na primeira inscrição de um período inexistente, na mesma transação, com capacidade herdada do mês real de maior período do mesmo tipo ou do padrão do tipo (SVC-005/006).
- **Janela de períodos** de pelo menos 3 meses, com um mês extra quando o último já recebeu inscrição, e meses virtuais indistinguíveis dos reais no picker (SVC-007/008/011).
- **Inscrição** por quem é o voluntário efetivo do agendamento de origem, com limite flexível na Irradiação e rígido no AED (SVC-002/003/009).
- **Cancelamento de inscrição** por atendente, removendo o registro e devolvendo a vaga na mesma transação (SVC-013).
- **Ajuste de capacidade** por atendente, com recusa abaixo do número de inscritos (SVC-004/014).
- **Lista de inscritos por mês**, somente leitura, identidade por join com o catálogo _(Q2 — acréscimo desta spec sobre os BRs, que só falam de contadores)_.

*Regras que esta spec acrescenta aos BRs existentes*

- **Recusa de inscrição duplicada** da mesma Pessoa no mesmo (tipo, período) — nenhum BR trata do caso _(Q6)_.
- **Recusa de criação manual para período passado** — nenhum BR trata do caso _(Q8)_.
- **Capacidade precisa ser positiva** na criação e no ajuste — nenhum BR trata do caso.

---

## MODIFICADO

Formato: **comportamento original** → **novo comportamento**.

*PATCH de agendamento — o gancho que sai da inércia*

- **Sair de `status = realizado` para qualquer outro status é sempre permitido** (BR-AF-AGD-008, com AGD-009 declarado mas não implementado; *spec divergence* registrada no doc-comment do `Service` em `backend/internal/atendimento/service.go` desde a #8b) → **recusado enquanto houver inscrição vinculada ao agendamento**, com mensagem em pt-BR instruindo a cancelar as inscrições primeiro. Nada é gravado na recusa — nem o agendamento, nem auditoria. (BR-AF-AGD-009, SVC-012.)

- **Trocar ou remover `actualVolunteerPessoaId` é livre, sujeito apenas à trava temporal e às regras de estado resultante** (auto-clear ao sair de `realizado`; 400 ao setá-lo explicitamente fora de `realizado`) → **recusado enquanto houver inscrição vinculada**, com a mesma mensagem. As regras de estado resultante que já existem continuam valendo quando não há inscrição. _(Q4 — refinamento sobre a letra de AGD-009, que menciona só `status`; BR reescrito, não deixado como divergência.)_

- **O doc-comment de *spec divergence* declara o gancho inerte** → **removido**. Enquanto ele permanecer, quem ler o arquivo depois vai acreditar que o bloqueio continua não implementado. A remoção é entrega desta mordida, não limpeza opcional.

- **Sair de `realizado` sempre dispara o auto-clear silencioso de `actualVolunteerPessoaId` (AGD-012)** → **inalterado quando não há inscrição vinculada**; com inscrição vinculada o PATCH é recusado antes, e o auto-clear não chega a acontecer.

*Ferramenta de mesclagem de duplicatas*

- **A contagem de referências exibida antes de mesclar cobre reservas, agendamentos, membros, logins, voluntários previstos, voluntários efetivos e mesclagens anteriores** → **ganha as inscrições em serviço mensal** como classe nova. Vale para os três usos do mesmo shape (o que existe antes de mesclar, o que foi movido, o que sobrou na varredura de resíduo). Consequência de Q1; a estrutura já foi desenhada para receber classes sem mexer na aridade das funções (R3-B1 da `catalogo-pessoas-consistencia`).

- **A transação de mesclagem re-aponta as classes uniformes conhecidas** → **passa a re-apontar também o `pessoaId` das inscrições**, sem tocar em vaga nem em contador: a inscrição continua sendo uma, no mesmo mês.

*Hub do módulo AF*

- **O card “Serviços mensais” aparece desabilitado com o selo “em breve”** (`frontend/src/routes/(app)/atendimento/+page.svelte`, colocado lá pela #8a antecipando esta mordida) → **habilitado, apontando para a área de serviços mensais**. O card “Passes” continua desabilitado — quem o habilita é a #9.

*Regras de negócio reescritas*

- **BR-AF-SVC-009: “nome e telefone são pré-preenchidos do agendamento”** → **“a inscrição herda do agendamento o vínculo com o catálogo de pessoas; nome e telefone são leitura viva da `Pessoa` vinculada, nunca persistidos na inscrição”**. A redação original ficou obsoleta quando a P7/AD-044 tirou `name`/`phone` do documento do agendamento — hoje não há de onde “pré-preencher” senão pelo vínculo. Mesma reescrita que a P11 (AD-046) fez em BR-ALM-RSV-027 e que a #9 está fazendo em PSS-002/005. _(Q1.)_

- **BR-AF-SVC-013: “o cancelamento restaura `vagasRestantes` do serviço em transação Firestore”** → acrescenta que **o cancelamento remove o registro da inscrição**, e que a auditoria gravada na mesma transação é a única memória do que foi removido. _(Q3.)_

- **BR-AF-SVC-006: “a capacidade é copiada do mês real mais recente do mesmo tipo”** → desambiguado para **“do mês real de maior período do mesmo tipo”**, não o criado por último. _(Q7.)_

- **BR-AF-SVC-016: unicidade de (tipo, período) descrita só para a criação manual** → **vale igualmente para o mês auto-criado**; duas inscrições simultâneas no mesmo período inexistente produzem um único mês.

- **BR-AF-AGD-009: “alterar o status de `realizado` para qualquer outro é bloqueado…”** → passa a nomear os **dois** campos protegidos (status e voluntário efetivo) e deixa de ser regra à espera de implementação. _(Q4.)_

- **BR-AF-AGD-021, nota final: “a fonte `PasseSessao` continua futura”** → **inalterada por esta mordida**. Quem a fecha é a #9; registrado aqui só para as duas specs não disputarem a mesma linha.

---

## REMOVIDO

Requisitos que não se aplicam mais.

- **A inércia declarada do gancho BR-AF-AGD-009.** A divergência temporária “o bloqueio NÃO está implementado — não existe inscrição a vincular antes da #10”, aceita conscientemente desde a #8b para resolver a dependência circular aparente AGD↔SVC, **deixa de existir**: some do código (o comentário) e some do documento (o BR reescrito). Nenhuma outra divergência declarada do módulo é tocada — as da #8b sobre helpers exportados e sobre `isEmergency` no payload seguem válidas.

- **Nada mais.** Nenhum endpoint, campo, tela ou permissão existente é retirado por esta mordida.
