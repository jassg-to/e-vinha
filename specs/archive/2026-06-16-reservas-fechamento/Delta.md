# Delta: reservas-fechamento

> Delta de especificação — o que muda em relação ao sistema atual.
> Brownfield: modifica o modelo de evento, o gate de criação de reserva e a jornada Eventos.

## ADICIONADO

- Exibição de `meatRemaining`/`veganRemaining` (vagas restantes) para o Reservador:
  - no header da lista de reservas do evento ([eventos/[id]/reservas/+page.svelte](../../frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte));
  - no topo do formulário de nova reserva ([eventos/[id]/reservas/novo/+page.svelte](../../frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte)).
  - Modalidade com `remaining ≤ 0` sinalizada como esgotada.

## MODIFICADO

Formato: **comportamento original** → **novo comportamento**

- **Gate de criação de reserva** ([reserva_service.go:797](../../backend/internal/almoco/reserva_service.go#L797)):
  rejeita com 409 se `!force && (!reservationsOpen || capacidade insuficiente)` → rejeita com 409
  **apenas** se `!force && capacidade insuficiente`. O ramo `!ev.ReservationsOpen` desaparece.

- **Modelo de evento** ([types.go:56](../../backend/internal/almoco/types.go#L56), [types.ts:66](../../frontend/src/lib/types.ts#L66)):
  possui campo `reservationsOpen: bool` (sempre `true`) → **não possui** mais o campo.

- **Jornada `eventos.md`**: EVT-011 (flag `reservations_open` independente, default `true`,
  coordenador pode fechar) e EVT-014 (formulário rejeita quando fechado; caixa ignora) →
  **descartados** (2026-06-15), com nota apontando que o fechamento é derivado de `remaining == 0`
  (EVT-008) e o override de capacidade vive em EVT-012/013.

## REMOVIDO

- Campo `reservationsOpen` do evento:
  - struct Go `Evento.ReservationsOpen` ([types.go:56](../../backend/internal/almoco/types.go#L56));
  - leitura `snapToEvento` ([service.go:91-92](../../backend/internal/almoco/service.go#L91));
  - escrita na criação ([service.go:191](../../backend/internal/almoco/service.go#L191)) e em `eventoData` ([service.go:590](../../backend/internal/almoco/service.go#L590));
  - type/mapper TypeScript ([types.ts:66](../../frontend/src/lib/types.ts#L66), [realtime/evento.ts:63](../../frontend/src/lib/realtime/evento.ts#L63)).
- Gate `if !p.Force && !ev.ReservationsOpen { 409 }` em `CreateReserva`.
- Mensagem de erro pt-BR "reservas encerradas para este evento".
- Helper de teste `seedEventoClosed` ([reserva_integration_test.go:44](../../backend/internal/almoco/reserva_integration_test.go#L44)) e quaisquer testes que dependam exclusivamente do gate de flag.
- Campo `reservationsOpen` dos seeds e2e ([frontend/e2e/](../../frontend/e2e/) — múltiplos arquivos) e das fixtures de teste unitário (`apagar.test.ts`, `split.test.ts`).

> Nota: documentos de evento já persistidos no Firestore que carregam `reservationsOpen` **não** são
> migrados — a leitura passa a ignorar o campo. Inócuo.
