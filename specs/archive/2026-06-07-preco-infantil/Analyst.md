# Analyst: Preço infantil configurável

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Large _(subiu de Medium: a decisão de unificar o vocabulário de preços — renomear os campos no código/wire/Firestore para casar 1:1 com as categorias de reserva — tornou a mudança cross-cutting em backend + frontend + Firestore + e2e + docs)_

Dar ao preço infantil a mesma dignidade dos outros três preços do evento. Hoje `infantil` é o único preço **derivado** — `floor(precoPresencial / 2)` (AD-027, EVT-021/RSV-009) — enquanto `adulto`, `takeout-completo` e `pote` são perguntados explicitamente no upsert do evento. Isso impede o coordenador (papel que cria/edita eventos) de cobrar pela meia-entrada um valor que não seja exatamente metade do adulto: hoje, se a direção decide que a criança paga, digamos, $10 num almoço de $25, o sistema não permite expressar isso.

Esta mordida torna `precoInfantil` um campo configurável do evento, copiado e validado como os demais, e faz o cálculo de "A pagar" lê-lo diretamente.

## Escopo

**Incluído:**
- Novo campo configurável `precoInfantil` (centavos CAD, inteiro) no documento `Evento`.
- 4ª pergunta de preço no formulário de **criação** e **edição** de evento, com o mesmo tratamento de UI e validação das três existentes.
- Regra de cópia uniforme (EVT-003): copiado do evento mais recente; informado manualmente no primeiro evento do sistema.
- Rejeição de zero ou negativo (EVT-004), na criação e na edição.
- Cálculo de "A pagar" passa a ler `evento.precoInfantil` diretamente para a categoria `infantil`, substituindo `floor(precoPresencial / 2)`.
- Atualização dos BRs afetados (EVT-021, EVT-022, RSV-009) e registro de novo AD que supersede a decisão de floor do AD-027.
- Limpeza dos dados de teste (emulador) — sem backfill, já que o ambiente é resetável e não há produção (ver Questões resolvidas).
- **Unificação de vocabulário de preços** (decisão 2026-06-07): renomear os campos de preço do evento para casar 1:1 com as categorias de reserva, em código, wire e Firestore — `precoPresencial`→`precoAdulto`, `precoTakeoutSoPote`→`precoPote`, `precoTakeoutCompleta`→`precoTakeoutCompleto` (corrige também o gênero "completa"→"completo"). Reordenar os campos do formulário de evento para a ordem do form de reservas: adulto → infantil → só o pote → takeout completo. Viável sem migração porque o ambiente é resetável.
- Tests: `aPagar` com preço infantil explícito **≠ metade do adulto** (prova de que não é mais derivado); e2e de criar evento com 4 preços; e2e de reserva infantil refletindo o novo valor no "A pagar".

**Excluído (não-objetivos):**
- **Peso de capacidade do infantil (0.5) não muda.** É independente do preço; esta mordida toca só pricing. `meatRemaining`/`veganRemaining` continuam `float64` com `infantil` pesando 0.5.
- A classificação dine-in/takeout (estrutural, AD-027) não muda — `infantil` continua dine-in por estrutura.
- Nenhum vínculo numérico entre `precoInfantil` e `precoPresencial` é mantido ou reintroduzido (não há "metade", "no máximo o adulto", etc.).
- Backfill / migração de eventos legados (o ambiente é resetado).
- Outras categorias de item, modos de reserva, divisão de caixa — fora desta mordida.

## Comportamento

- Quando um coordenador cria um evento e existe evento anterior, o sistema deve copiar `precoInfantil` do evento mais recente, junto com os demais preços e capacidades.
- Quando um coordenador cria o **primeiro** evento do sistema, o sistema deve exigir `precoInfantil` informado manualmente, como exige os outros preços.
- Quando o valor informado para `precoInfantil` (criação ou edição) é zero ou negativo, o sistema deve rejeitar a operação com erro em pt-BR.
- Quando o coordenador edita um evento e informa um novo `precoInfantil`, o sistema deve persistir o novo valor; ausência do campo no PATCH mantém o valor existente (no-op), como os demais preços.
- Quando o "A pagar" de uma reserva é calculado, cada item de categoria `infantil` deve valer `quantidade × evento.precoInfantil` — independente de `precoPresencial` e independente do `type` (tradicional/simples/vegana custam igual).
- Quando o coordenador abre o formulário de criação/edição, o sistema deve exibir o campo de preço infantil ao lado dos outros três, com a mesma máscara/validação de valor monetário.

## Regras e restrições

- Toda escrita passa pelo backend; validação de `precoInfantil > 0` é autoritativa na API (cliente valida só para UX).
- A mutação de evento (create/update) que já existe permanece atômica com seu audit no mesmo batch/transaction (AD-002) — esta mordida só adiciona um campo ao payload, não muda a forma de escrita.
- Permissão de criar/editar evento é a mesma já vigente (coordenador/admin); esta mordida não altera ACL.
- `precoInfantil` é independente de `precoPresencial`: nenhuma regra força relação entre eles. Pode ser maior, menor ou igual ao adulto.
- `aPagar` continua **derivado, não persistido** (RSV-009) — só muda a fórmula da parcela infantil.
- Localização: rótulo e mensagens de erro em pt-BR; valor em centavos CAD no wire, `dd/MM` e moeda CAD na UI conforme já praticado.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Primeiro evento sem `precoInfantil` no body | Rejeita com 400 (mesma regra dos outros preços ausentes no primeiro evento — EVT-003) |
| `precoInfantil` = 0 ou negativo (create ou update) | Rejeita com 400 em pt-BR (EVT-004) |
| PATCH sem `precoInfantil` | No-op: mantém o valor existente |
| `precoInfantil` > `precoPresencial` | Aceito — não há vínculo entre os dois |
| `precoInfantil` ímpar em centavos (ex.: 1255) | Aceito como está; sem floor/arredondamento (não é mais derivado) |
| Reserva infantil em evento criado antes do campo existir (doc legado no emulador) | Não suportado — ambiente resetado antes do cutover; não há backfill |
| Reserva só com itens infantis | `aPagar` = `Σ quantidade × precoInfantil` (+ produtos + extraCharge − pagamentos) |
| Capacidade: 1 prato infantil | Continua consumindo 0.5 de `remaining` — inalterado por esta mordida |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Precisa de backfill de eventos já criados antes do cutover? | **Não.** Projeto embrionário, sem produção; limpar dados de teste do emulador antes/no cutover. Eventos novos nascem com o campo. |
| O floor (`precoPresencial / 2`) continua existindo como fallback em algum lugar? | **Não.** Quebra limpa: a derivação é removida do backend, dos BRs e do teste de regressão `TestAPagar_InfantilFloor`. |
| `precoInfantil` mantém algum vínculo com `precoPresencial`? | **Não.** Vira independente como as outras categorias (EVT-022 ganha essa nuance). |
| O peso 0.5 de capacidade muda? | **Não.** Independente do preço; permanece. |
| Muda ACL ou quem pode criar/editar evento? | **Não.** Mesma permissão atual. |
| Device da tela de evento muda? | **Não.** Herda o contexto da tela de evento atual (coordenador/admin); sem nova decisão de device. |
| Alinhar termos só na UI ou também no código/wire? | **Código/wire também** (decisão 2026-06-07). Renomear campos para casar com as categorias; zero divergência rótulo↔campo. A palavra de domínio "presencial" (= dine-in, em EVT-022/023, RSV-005) **não** é renomeada — só o token de campo `preco_presencial`. |
| Como provar o preço infantil sem floor? | **Teste Go (`aPagar` com `precoInfantil` ≠ metade) + e2e de reserva infantil** no browser conferindo o "A pagar". |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (coordenador define meia-entrada não-derivada)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — backfill, vínculo com presencial, peso de capacidade, floor
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep (peso 0.5, dine-in estrutural, sem migração)
- [x] Decisão mobile vs desktop registrada (herda a tela de evento atual; sem mudança)
