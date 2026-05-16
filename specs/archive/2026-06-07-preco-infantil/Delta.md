# Delta: Preço infantil configurável

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.

## ADICIONADO

- Campo `precoInfantil` (int, centavos CAD) no documento `Evento` e no struct `Evento` ([backend/internal/almoco/types.go](../../backend/internal/almoco/types.go), [frontend/src/lib/types.ts](../../frontend/src/lib/types.ts)).
- Campo `precoInfantil *int` em `CreateEventoPayload` e `UpdateEventoPayload`, sujeito à regra de cópia uniforme (EVT-003) e à rejeição de zero/negativo (EVT-004).
- 4º campo de preço no formulário de criação ([eventos/novo/+page.svelte](../../frontend/src/routes/(app)/almoco/eventos/novo/+page.svelte)) e de edição ([eventos/[id]/+page.svelte](../../frontend/src/routes/(app)/almoco/eventos/[id]/+page.svelte)), com label "Preço infantil" e mesma validação dos outros preços.
- Novo AD em [specs/STATE.md](../STATE.md) registrando a supersessão da decisão de floor.
- Tests: `aPagar` com `precoInfantil` explícito ≠ `floor(precoPresencial/2)`; e2e de evento com 4 preços + reserva infantil.

## RENOMEADO (unificação de vocabulário — decisão 2026-06-07)

Campos de preço do evento passam a casar 1:1 com as categorias de reserva (`preco` + CamelCase da categoria). Em código, wire (JSON) e chaves Firestore. Sem migração — ambiente resetável.

| Antigo (struct / wire / Firestore) | Novo | Categoria que precifica |
|---|---|---|
| `PrecoPresencial` / `precoPresencial` | `PrecoAdulto` / `precoAdulto` | `adulto` |
| `PrecoTakeoutSoPote` / `precoTakeoutSoPote` | `PrecoPote` / `precoPote` | `pote` |
| `PrecoTakeoutCompleta` / `precoTakeoutCompleta` | `PrecoTakeoutCompleto` / `precoTakeoutCompleto` | `takeout-completo` |

- **Não renomear** a palavra de domínio "presencial" (= dine-in) onde ela descreve a separação estrutural dine-in/takeout (EVT-022/023, RSV-005) — só o identificador de campo.
- Rótulos da UI alinhados ao dropdown de categoria de [ReservaItemsEditor.svelte](../../frontend/src/lib/components/ReservaItemsEditor.svelte): "Adulto", "Infantil", "Só o pote", "Takeout completo".
- Ordem dos campos no formulário de evento passa a seguir a ordem das categorias de reserva: adulto → infantil → só o pote → takeout completo.

## MODIFICADO

- **Cálculo de "A pagar" da categoria `infantil`:** `quantidade × floor(precoPresencial / 2)` → `quantidade × evento.precoInfantil`. Afeta `aPagar()` em [backend/internal/almoco/reserva_service.go](../../backend/internal/almoco/reserva_service.go) (linha ~72) e qualquer espelho no frontend.
- **BR-ALM-EVT-021** (tabela de preços por categoria): linha `infantil` deixa de ser `floor(evento.preco_presencial / 2)` e passa a ser `evento.preco_infantil`.
- **BR-ALM-EVT-022** ganha nuance: infantil deixa de ser amarrado ao presencial; continua independente do `type`.
- **BR-ALM-EVT-003**: a lista de campos copiados do evento mais recente passa a incluir `preco_infantil`.
- **BR-ALM-RSV-009** (tabela do A pagar): linha `infantil` muda de `quantidade × floor(precoPresencial / 2)` para `quantidade × precoInfantil`; remove a nota sobre divisão inteira/floor.
- **Cópia no `CreateEvento`**: `precoInfantil` entra na regra de cópia uniforme do `pickInt(...)` em [service.go](../../backend/internal/almoco/service.go), junto com os outros preços.

## REMOVIDO

- Derivação `floor(precoPresencial / 2)` para o preço infantil — em todos os lugares (backend, BRs, frontend, se houver espelho).
- Teste de regressão `TestAPagar_InfantilFloor` ([reserva_service_test.go](../../backend/internal/almoco/reserva_service_test.go) ~linha 347) — obsoleto, pois o floor deixa de existir. Será substituído por teste que prova o preço explícito e independente.
- A premissa do AD-027 de que "infantil pricing = `precoPresencial / 2` (floor)" — superseded por novo AD.
