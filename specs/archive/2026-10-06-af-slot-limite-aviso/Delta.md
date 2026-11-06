# Delta: Limite de 2 por slot do AF vira aviso

> Delta de especificação. Só o que muda em relação ao sistema atual. Q1–Q5 resolvidas em 2026-10-06.

## ADICIONADO

- A UI de agendamentos do AF avisa quando o `(date, slot)` escolhido já tem 2 ou mais agendamentos não-cancelados. Aviso só no form, ao salvar, com confirmação em dois passos (o primeiro "Salvar" avisa e o segundo grava).
- Novo AD (AD-072) em `specs/STATE.md` registra a reversão.

## MODIFICADO

- **BR-AF-AGD-003:** "no máximo 2 por `(date, slot)`; a API rejeita criação ou edição que violaria" → "recomendado no máximo 2; acima disso a UI avisa e a API aceita".
- **Criar agendamento regular num slot com ≥2 ativos:** 409 `esse horário já tem 2 agendamentos — escolha outro slot` → grava (201) e a UI avisa.
- **Editar data/slot ou reativar cancelado para um slot com ≥2 ativos:** 409 → grava e a UI avisa.
- **Importador, 3º agendamento no mesmo `(date, slot)`:** Recusa `MotivoSlotLotado` (BR-AF-AGD-003) → gravado e contado, sem Recusa e sem Aviso.
- **Importador, linha sem horário (AD-055):** Aviso "...slot 18:10 atribuído, ignorando o limite de 2 por slot" → mantém o aviso de horário ausente, sem o trecho "ignorando o limite de 2 por slot".
- `docs/journeys-reservador-af.yaml`: as regras que dizem "API rejeita excedente" passam a dizer "UI avisa, API aceita".

## REMOVIDO

- O motivo de recusa `MotivoSlotLotado` sai do conjunto fechado de motivos do importador (fica sem gerador).
- O bypass `Force` de BR-AF-AGD-003 (AD-055) perde a razão de existir. A remoção é decisão da Fase 2.
- A premissa do AD-055 "não existe caso de uso de produção para estourar a capacidade de um slot" deixa de valer.
