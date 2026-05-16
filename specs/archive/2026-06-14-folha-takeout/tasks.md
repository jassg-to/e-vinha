# Tasks: Folha de Preparo de Takeout

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Firestore (rules / indexes)
- _(nenhum — sem mudança de schema/rules/index; leitura autorizada por AD-030)_

### Camada: Frontend (lógica de derivação)
- [x] Passo 1: Criar `frontend/src/lib/folhaTakeout.ts` com `isTakeoutItem`, `hasTakeout`, `totaisMarmita` (CXA-008, pote conta), `celulaTakeout` (CXA-010, colchetes literais, takeout-completo antes de pote), `linhasFolha` (filtro CXA-007 + ordenação `localeCompare("pt-BR")` CXA-009). Sem import de Firestore/Svelte.
- [x] Passo 2: Em `frontend/src/lib/realtime/reservas.ts`, adicionar `fetchReservasOnce(eventoId): Promise<RawReserva[]>` via `getDocs`, reusando as funções de normalização privadas (`normalizeReserva`). **Adicionar `getDocs` ao import existente** `{ collection, onSnapshot }` de `firebase/firestore` (R2/W-A: `getDocs` ainda não está importado). Não alterar `subscribeReservas`.

### Camada: Frontend tests
- [x] Passo 3: Criar `frontend/src/lib/folhaTakeout.test.ts` (Vitest, sem emulator): célula `N completa` / `N [nota]` / `N só pote` / combinada `1 [sem arroz] + 2 só pote`; reserva presencial-only omitida; reserva mista mostra só takeout; totais de marmita somam pote+takeout-completo por tipo; ordenação alfabética pt-BR; **entrada vazia** (`totaisMarmita([])` → `{tradicional:0, simples:0, vegana:0}`, `linhasFolha([])` → `[]`); célula sem item do tipo → `""`.

### Camada: Frontend (route group `(print)` + página)
- [x] Passo 4: Criar `frontend/src/routes/(print)/+layout.svelte` — guard de auth standalone (sem AppBar): `if (browser)` reativo, loading → "Carregando…", sem user → `goto("/login?redirect=…")`, render gateado até `userDoc !== null`.
- [x] Passo 5: Criar `frontend/src/routes/(print)/almoco/+layout.svelte` — guard de papel `roles.almoco` (espelha `(app)/almoco/+layout.svelte`: `if (browser)`, sem `roles.almoco` → `goto("/")`).
- [x] Passo 6: Criar `frontend/src/routes/(print)/almoco/folha-takeout/+page.svelte` — `onMount` seleciona próximo evento **com a mesma lógica do Caixa**: `api.listEventos()`, filtrar `e.date >= todayTorontoISO()` (import de `$lib/format`, **não** `new Date()` — timezone Toronto, CXA-003), ordenar por `date.localeCompare` e pegar `[0]`; `fetchReservasOnce`; cabeçalho de totais por tipo (CXA-008); tabela Nome/Tradicional/Simples/Vegana ordenada (CXA-009) via `linhasFolha`; 5 linhas em branco (CXA-011); botões Atualizar/Imprimir/Fechar (`window.print()`/`window.close()`); estados distintos: **carregando**, **sem evento próximo** ("Nenhum evento próximo encontrado", sem folha), **erro+Atualizar**, e **evento sem reserva takeout** → ainda renderiza a folha (cabeçalho zerado + 5 linhas em branco, CXA-011); `@media print` oculta os 3 botões; strings pt-BR.

### Camada: Frontend (pontos de entrada)
- [x] Passo 7: Em `frontend/src/routes/(app)/almoco/+page.svelte`, adicionar card "Folha de takeout" que abre `/almoco/folha-takeout` em nova aba (âncora `target="_blank" rel="noopener"`). **Nota (R2/W-B):** o hub hoje usa `<Card onclick={goto}>`, não há padrão de âncora existente para copiar — embrulhar o conteúdo do `Card` numa âncora (ou usar `<a>` puro estilizado) e confirmar que m3-svelte `Card` aceita o wrap sem quebrar estilo/acessibilidade.
- [x] Passo 8: Em `frontend/src/routes/(app)/almoco/caixa/+page.svelte`, adicionar botão/link "Folha de takeout" no cabeçalho, abrindo `/almoco/folha-takeout` em nova aba (`target="_blank" rel="noopener"`).

### Camada: Smoke e2e (Playwright)
- [x] Passo 9: Criar `frontend/e2e/folha-takeout.test.ts` cobrindo a matriz de acesso por role do Architect.md (sem auth → `/login`; `sem-role` → fora; `almoco` e `gestao` → acessa) + happy-path (logado `almoco`, folha renderiza cabeçalho + botão Imprimir, sem AppBar). **Seed (R2/B1):** o happy-path exige um evento `date ≥ hoje` semeado — sem ele a folha cai em "Nenhum evento próximo encontrado" e a asserção de cabeçalho falha. Seguir o padrão de `frontend/e2e/caixa.test.ts`: `beforeAll` limpa todos os eventos do emulador + semeia um evento via REST (`Bearer owner`, PATCH `updateMask`); `afterAll` limpa o semeado. **Não** semear reservas (folha vazia já é válida). Roles reusam `users.ts`/`global-setup.ts`.

### Camada: Config / deploy
- _(nenhum — sem env var, secret ou mudança de workflow)_

### Verificação final (parte do Passo 9 / done)
- [x] `npm run lint && npm run check && npm run build` limpos (build confirma que os route groups `(app)`/`(print)` não colidem) e `npm run test-web` verde (15 testes). Smoke e2e da folha 4/4 verde. (Único falho na suíte completa: `divisao.test.ts` — comprovadamente pré-existente, falha idêntica com as mudanças desta feature stashed.)
