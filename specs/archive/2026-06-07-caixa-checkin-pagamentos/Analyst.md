# Analyst: caixa-checkin-pagamentos (Almoço Fraterno)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Medium

O caixa precisa operar durante o evento: confirmar a chegada de convidados e registrar pagamentos. A mordida `reservas-base` construiu o motor de reservas mas deixou `payments[]` sempre vazio, `checkedInAt` sempre `null`, e diferiu a trava de cancelamento por check-in (RSV-015). Esta mordida ativa essas duas trilhas, transformando a lista de reservas no ponto de operação do caixa no dia do evento.

## Escopo

**Incluído:**
- Registrar um pagamento para uma reserva — um ou mais métodos num único evento de pagamento; excesso é doação implícita sem rejeição (RSV-010/011/012)
- Fazer check-in (setar `checkedInAt = agora`) e desfazer check-in (`checkedInAt = null`) (RSV-013/014)
- Ativar a trava de cancelamento: reserva com check-in não pode ser cancelada; botão escondido na UI (RSV-015) — remove o comentário de divergência temporária da #1
- Lista de reservas do evento como interface principal do caixa: cada linha exibe nome, A pagar atualizado e ações de check-in + pagamento
- Desktop-first (Caixa = desktop — decisão de dispositivo do projeto)

**Excluído (não-objetivos):**
- Tabela rica com busca/filtro/ordenação → mordida #5 (CXA-005/006)
- `onSnapshot` / realtime → mordida #4
- Deletar ou editar pagamento individual nesta mordida
- Divisão de reserva → mordida #3
- Visão da cozinha → mordida #4
- Campos de fundo de caixa no `Evento` → mordida #7

## Comportamento

- Quando o caixa acessa a lista de reservas de um evento, o sistema deve exibir uma lista simples com nome do convidado, A pagar atual (descontando `Σ payments` já registrados) e ações de check-in e registro de pagamento.
- Quando o caixa registra um pagamento, o sistema deve aceitar um ou mais pares `(method, amount)` num único evento, adicionar esses pares a `payments[]` da reserva e persistir. O A pagar é recalculado no próximo read.
- Quando o total pago supera o A pagar, o A pagar fica negativo (doação implícita) — sem rejeição, sem campo especial (RSV-010).
- Quando o caixa marca check-in, o sistema deve registrar o timestamp de chegada física; quando desfaz, deve limpar `checkedInAt` para `null` (RSV-013/014).
- Quando o caixa tenta cancelar uma reserva com `checkedInAt != null`, o sistema deve rejeitar. A UI não exibe o botão de cancelamento para reservas confirmadas (RSV-015).
- `checkedInAt` e o indicador de modo takeout existem na estrutura da reserva; o consumo desses campos como sinal da cozinha ("não chegaram", RSV-016) é da mordida #4.

## Regras e restrições

- `roles.almoco` exigido para todas as operações.
- Pagamento: ao menos um par `(method, amount)` com `amount > 0`; métodos válidos: `dinheiro`, `square`, `etransfer`.
- Pagamentos são append-only nesta mordida — não é possível remover ou editar entradas individuais.
- Check-in pode ser desfeito a qualquer momento, inclusive após pagamento registrado (RSV-014 não impõe restrição de estado).
- Cancelar reserva com `checkedInAt != null` é rejeitado pelo backend; a UI esconde o botão (RSV-015).
- Mutação + audit no mesmo batch/transaction (AD-002).
- `aPagar` continua derivado, não persistido (RSV-009) — calculado em cada read descontando `Σ payments`.

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| Pagamento excede A pagar | Aceito; A pagar fica negativo (doação implícita, RSV-010) |
| A pagar já é 0 e caixa registra pagamento | Aceito (pode ser doação adicional) |
| Desfazer check-in depois de pagamento registrado | Permitido; check-in e pagamentos são independentes |
| Tentar cancelar reserva com check-in | Backend rejeita (409); botão escondido na UI (RSV-015) |
| Pagamento com `amount = 0` em todos os métodos | Rejeitado — ao menos um `amount > 0` exigido |
| Reserva com todos itens takeout faz check-in | Permitido; `checkedInAt` é setado normalmente (RSV-016 informativo — consumido na #4) |
| `payments[]` acumula múltiplos eventos | A pagar = soma total descontada; cada evento preservado na lista |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| Onde ficam as ações de check-in e pagamento? | Na lista de reservas — "lista como casa do check-in e do registro de pagamento" (ROADMAP #2) |
| Desktop vs mobile? | Desktop-first — Caixa é desktop (decisão de dispositivo do projeto) |
| Deletar pagamento individual? | Fora de escopo nesta mordida |
| RSV-016 (sinal da cozinha) implementado aqui? | Não — `checkedInAt` persiste, mas o consumo como sinal da cozinha é da mordida #4 |
| HTTP status ao tentar cancelar reserva com check-in? | 409 — padrão do projeto para gate de negócio (mesma convenção dos gates de capacidade e abertura da #1) |
| `aPagar` negativo: como exibir? | Com indicador visual diferenciado (ex.: cor ou prefixo "doação") para distinguir de quitado (0) e de devendo (positivo); detalhe de UX a confirmar no Architect |
| Botão "Caixa" no hub: ativado nesta mordida? | Sim — remove `disabled: true` e adiciona `href`. Guard: `roles.almoco` herdado do `+layout.svelte` do módulo (mesmo que o botão "Reservas"). Rota exata (`/almoco/caixa` dedicada vs reusar `/almoco/reservas`) é decisão para o Architect — dado que o Caixa terá view própria no #5, uma rota separada é preferível para não confundir com o fluxo do Reservador. |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (Caixa, operação do dia do evento)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep (tabela rica, realtime, divisão → mordidas futuras)
- [x] Decisão mobile vs desktop registrada (desktop-first, Caixa)
