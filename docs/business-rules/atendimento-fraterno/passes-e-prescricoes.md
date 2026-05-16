# Passes e Prescrições — Atendimento Fraterno

Prefixo: `BR-AF-PSS`

---

## Lista de Check-in da Sessão

**BR-AF-PSS-001** — A lista de check-in de uma sessão combina em uma única visualização, para uma data D, três tipos de entrada:
1. Agendamentos com `status ∈ {agendado, confirmado, walk-in}` para a data D
2. `PrescricaoPasse` com `status = ativo` e `ultimoPasseEm ≥ D − 28 dias` (ou `createdAt ≥ D − 28 dias` se nunca recebeu passe)
3. `PasseSessao` avulsos com `sessionDate = D` e `prescricaoId = null`, excluindo os que têm `appointmentId` referenciando um agendamento do dia

**BR-AF-PSS-002** — A lista de check-in DEVE oferecer as ações globais:
- **"Nova pessoa para passe"** — cria `PasseSessao` avulso para pessoa não listada (nome obrigatório, telefone opcional)
- **"Walk-in AF"** — cria `Agendamento` com `status = walk-in`

**BR-AF-PSS-003** — Prescrições com mais de 28 dias sem comparecimento ficam ocultas da lista de check-in, mas permanecem com `status = ativo` para fins de histórico. O status NÃO é alterado automaticamente.

---

## PrescricaoPasse — Criação

**BR-AF-PSS-004** — Uma prescrição SOMENTE pode ser criada a partir de um agendamento com `status = realizado` e `actualVolunteerUid` definido, e SOMENTE pelo próprio `actualVolunteer`.

**BR-AF-PSS-005** — Ao criar uma prescrição, `attendeeName` e `phone` são copiados do agendamento. Os valores iniciais são: `passesRecebidos = 0`, `ultimoPasseEm = null`, `status = ativo`.

**BR-AF-PSS-006** — Total de passes prescrito (`totalPrescrito`) DEVE ser ≥ 1. Valores zero ou negativos são rejeitados.

**BR-AF-PSS-007** — Ao criar uma nova prescrição para uma pessoa que já possui uma `PrescricaoPasse` com `status = ativo`, a prescrição anterior é marcada como `concluida` imediatamente dentro da mesma transação, registrando a quantidade de passes recebidos até aquele momento. Nunca existem duas prescrições ativas para a mesma pessoa.

---

## PrescricaoPasse — Progressão

**BR-AF-PSS-008** — `passesRecebidos` é incrementado exclusivamente pela criação de um `PasseSessao` vinculado — nunca diretamente.

**BR-AF-PSS-009** — Quando `passesRecebidos` atinge `totalPrescrito`, a prescrição é marcada automaticamente como `concluida` dentro da mesma transação Firestore que criou o último `PasseSessao`.

---

## PasseSessao — Criação

**BR-AF-PSS-010** — Uma `PasseSessao` com `prescricaoId = null` é um passe avulso. Qualquer membro com acesso ao módulo AF PODE criar um passe avulso.

**BR-AF-PSS-011** — `sessionDate` aceita datas até 15 dias no passado, em qualquer dia da semana. Datas além dessa janela são rejeitadas pela API.

**BR-AF-PSS-012** — Ao criar uma `PasseSessao` com `prescricaoId` definido, a API DEVE executar em uma única transação Firestore:
- Incrementar `PrescricaoPasse.passesRecebidos` em 1
- Atualizar `PrescricaoPasse.ultimoPasseEm` com o timestamp atual
- Se `passesRecebidos = totalPrescrito`, marcar a prescrição como `concluida`

**BR-AF-PSS-019** — Ao clicar em "Recebeu passe" em um item do tipo **Agendamento** na lista de check-in (distinto de clicar em um item de PrescricaoPasse), o sistema cria uma `PasseSessao` com `appointmentId` definido. Se existir uma `PrescricaoPasse` com `status = ativo` para a mesma pessoa, o `prescricaoId` da nova `PasseSessao` também é preenchido e `passesRecebidos` é incrementado na mesma transação.

---

## PasseSessao — Exclusão

**BR-AF-PSS-013** — Qualquer membro com acesso ao módulo AF PODE excluir uma `PasseSessao` após confirmação simples, para corrigir erros de input.

**BR-AF-PSS-014** — Ao excluir uma `PasseSessao` vinculada a uma `PrescricaoPasse`, a API DEVE executar em uma única transação Firestore:
- Decrementar `passesRecebidos` em 1
- Recalcular `ultimoPasseEm` como o timestamp do `PasseSessao` vinculado imediatamente anterior (ou `null` se não houver nenhum anterior)
- Se a prescrição estava `concluida` e o passe excluído era o que havia completado a série, reverter `status` para `ativo`

---

## Conversão de Passe Avulso para Prescrição

**BR-AF-PSS-015** — Quando o `actualVolunteer` cria uma nova prescrição e existe uma `PasseSessao` avulsa do mesmo dia para a mesma pessoa, o sistema DEVE oferecer a opção de vincular o passe avulso à nova prescrição.

**BR-AF-PSS-016** — A vinculação requer confirmação explícita do atendente (um toque ou uma tecla). NÃO é automática.

**BR-AF-PSS-017** — Se a vinculação for confirmada: `PasseSessao.prescricaoId` recebe o id da nova prescrição e `passesRecebidos` inicia em 1. Se recusada: `passesRecebidos` inicia em 0 normalmente.

---

## Cancelamento de Prescrição

**BR-AF-PSS-018** — Qualquer membro com acesso ao módulo AF PODE cancelar uma `PrescricaoPasse` com `status = ativo`, com confirmação prévia. Ao cancelar, `status` é atualizado para `cancelado` e a prescrição é removida da lista de check-in.
