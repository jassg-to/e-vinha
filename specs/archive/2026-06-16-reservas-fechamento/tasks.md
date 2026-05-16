# Tasks: reservas-fechamento

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo (ou bloco coerente de compilação), uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Backend — remoção do `reservationsOpen` (bloco coerente de compilação)
- [x] Passo 1: `backend/internal/almoco/types.go` — remover `ReservationsOpen bool` da struct `Evento` (linha 56).
- [x] Passo 2: `backend/internal/almoco/service.go` — remover leitura em `snapToEvento` (91-93), init `ReservationsOpen: true` em `CreateEvento` (191) e serialização em `eventoData` (590).
- [x] Passo 3: `backend/internal/almoco/reserva_service.go` — remover o gate `if !p.Force && !ev.ReservationsOpen { 409 "reservas encerradas..." }` (797-799) e ajustar/remover os comentários "reservationsOpen não gateia edição" (911, 1005).

### Camada: Backend tests
- [x] Passo 4: `backend/internal/almoco/reserva_integration_test.go` — remover helper `seedEventoClosed` (44-68) e o teste `TestIntegration_Reserva_Gate_ReservationsClosed` (335-350); remover `"reservationsOpen": true` de `seedEventoOpen` (34).
- [x] Passo 5: `backend/internal/almoco/reserva_walkin_integration_test.go` — remover `"reservationsOpen": true` de `seedEventoModoDia` (41).
- [x] Passo 6: `backend/internal/almoco/service_integration_test.go` — remover seed `"reservationsOpen": true` (81) e a asserção `if !created.ReservationsOpen { ... }` (121-123).
- [x] Passo 7: rodar `just be` (`go vet ./... && go test ./...`) — deve passar; integração de capacidade (`TestIntegration_Reserva_Gate_CapacidadeEsgotada`) continua verde.

### Camada: Frontend — remoção do campo (bloco coerente de tipos)
- [x] Passo 8: `frontend/src/lib/types.ts` — remover `reservationsOpen: boolean` (66) do type `Evento`.
- [x] Passo 9: `frontend/src/lib/realtime/evento.ts` — remover `reservationsOpen: Boolean(...)` (63) de `normalizeEvento`.
- [x] Passo 10: `frontend/src/lib/apagar.test.ts` (19) e `frontend/src/lib/split.test.ts` (25) — remover `reservationsOpen: true` dos fixtures.

### Camada: Frontend — frente B (surfacar vagas)
- [x] Passo 11: criar `frontend/src/lib/components/VagasRestantes.svelte` — props `meatRemaining`/`veganRemaining` (number); renderiza chips "Carne"/"Vegana". Valor formatado **canadense (ponto decimal)**: `Number.isInteger(v) ? String(v) : v.toFixed(1)`. Estado "esgotada" quando `≤ 0`, **exibindo o valor real inclusive negativo** (`-3` aparece). Mobile-first, pt-BR.
- [x] Passo 12: criar `frontend/src/lib/components/VagasRestantes.test.ts` — Vitest (jsdom, padrão de `PaymentList.test.ts`): assere número inteiro, formatação de `87.5` (ponto), estado "esgotada" para `0` e para negativo, e que o negativo aparece como `-3` (não escondido).
- [x] Passo 13: `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` — guardar `eventoAtual` em `$state` e renderizar `<VagasRestantes>` no header.
- [x] Passo 14: `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte` — carregar o evento via `api.listEventos().find()` no `onMount` e renderizar `<VagasRestantes>` no topo do form.
- [x] Passo 15: rodar `just web` (`npm run lint && npm run check && npm run build`) + `just test-web` — devem passar.

### Camada: Smoke e2e (Playwright)
- [x] Passo 16: remover `reservationsOpen` (do `updateMask.fieldPaths` e do bloco de valores) dos seeds e2e: `reservas.test.ts`, `almoco-produtos.test.ts`, `divisao.test.ts`, `cozinha-produtos.test.ts`, `caixa.test.ts`, `caixa-tabela.test.ts`, `fundo-caixa.test.ts`, `caixa-split.test.ts`, `caixa-produtos-inline.test.ts`, `folha-takeout.test.ts`.
- [x] Passo 17: `frontend/e2e/reservas.test.ts` — após o caminho feliz de criação já testado, assertar que as vagas restantes aparecem (header da lista; opcional: topo do `/novo`). Rodar `just e2e` (smoke verde).

### Camada: Docs / jornada / ledger
- [x] Passo 18: `docs/business-rules/almoco-fraterno/eventos.md` — marcar **EVT-011 e EVT-014 como descartados (2026-06-15)**, nota apontando fechamento derivado (EVT-008) + override de capacidade (EVT-012/013); ajustar o cabeçalho "Fechamento de Reservas".
- [x] Passo 19: `specs/STATE.md` — adicionar **AD-036** (remoção do flag + modelo derivado + surfacer de vagas) e bumpar "Próxima entrada disponível".

### Camada: Verificação final (gate da remoção)
- [x] Passo 20: grep `[Rr]eservationsOpen|reservations_open` deve voltar **vazio** em `backend/` e `frontend/src/` e `frontend/e2e/` (só restando docs históricos/`specs/archive/`). É o sensor da remoção completa.

> ROADMAP G1 → mapa de mordidas concluídas do STATE: passo do **ritual de arquivamento**, executado no fechamento da mordida (não aqui).
