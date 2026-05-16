# Tasks: caixa-tabela — Visão do Caixa (modo desktop)

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.
> **Sem backend Go** — feature frontend-only + 1 regra de `firestore.rules`.

### Camada: Firestore (rules)
- [x] Passo 1: `firestore.rules` — adicionar `match /eventos/{eventoId}/reservas/{reservaId}` com `allow read` para autenticado com `roles.almoco` (via `get(users/{uid}).data.roles.almoco != null`) e `allow write: if false`. Reiniciar/recarregar emulador para o smoke pegar a regra. (independente — pode rodar em paralelo com 2/4/7)

### Camada: Helpers puros (sem emulator)
- [x] Passo 2: `frontend/src/lib/apagar.ts` — `computeAPagarReserva(reserva, evento)` espelhando `reserva_service.go: aPagar`; cabeçalho apontando o canônico Go. **Nome `computeAPagarReserva` (não `computeAPagar`)** para não colidir com `split.ts: computeAPagar` (shapes incompatíveis → import silencioso errado). (paralelo)
- [x] Passo 3: `frontend/src/lib/apagar.test.ts` — Vitest de `computeAPagarReserva`: adulto, infantil (preço independente AD-028), pote, takeout-completo, productItems (price×qty), extraCharge somado, payments subtraídos, doação (resultado negativo). (depende de 2)
- [x] Passo 4: `frontend/src/lib/caixaTable.ts` — helpers sobre `Linha` (= `RawReserva & { aPagar: number }`, tipar explícito): `filterBySearch` (acento/caixa-insensível em name+contact), `filterByStatus` (todos/nao-pagos `aPagar>0`/nao-chegaram `checkedInAt==null && hasDineIn`), `sortRows` (nome/aPagar/chegou, asc/desc, estável), `hasDineIn`, `paymentMethods`. (paralelo)
- [x] Passo 5: `frontend/src/lib/caixaTable.test.ts` — Vitest: busca com acento, nao-pagos exclui quitado/doação, nao-chegaram exclui só-takeout, ordenação por cada coluna nos dois sentidos, exclusividade não testada aqui (é estado de UI). (depende de 4)

### Camada: Realtime (listener)
- [x] Passo 7: `frontend/src/lib/realtime/reservas.ts` — `subscribeReservas(eventoId, onData, onError)` com `onSnapshot(collection(db,"eventos",eventoId,"reservas"))`, **injeta `id` do `doc.id`** (espelha `userDoc.ts: uid: snapId` — doc data não tem `id`; as ações de linha dependem de `reservaId`), normalização `Timestamp→ISO` (checkedInAt/createdAt/updatedAt; preserva `checkedInAt=null`) — esta é a **terceira** coleção a usar o padrão, então extrair um `toIso(value: unknown): string` compartilhado (ex.: `frontend/src/lib/firestoreTime.ts`) e refatorar `userDoc.ts` para consumi-lo, conforme sugere firebase.md §7 (alternativa aceitável: duplicar `toIso` local se a extração inflar o escopo), emite `RawReserva[]` (`Omit<Reserva,"aPagar">`), `onError` espelhando o **padrão** de `userDoc.ts` mas **sem signOut** (snackbar + sinaliza erro à página; R1 resolvido no Architect). Devolve `unsubscribe`. (paralelo com 1/2/4)

### Camada: Frontend (rota/página)
- [x] Passo 6: `frontend/src/routes/(app)/almoco/caixa/+page.svelte` — substituir o redirect pela tabela: `onMount` resolve evento ativo/próximo via `api.listEventos()` + inicia `subscribeReservas`; `onDestroy` cancela; `$state` reservasRaw + evento; `$derived` linhas com `aPagar` (`computeAPagarReserva`) e visíveis (`filterBy*`+`sortRows`); UI dos 3 modos (busca↔filtro exclusivos, ordenação preserva); colunas CXA-005; check-in inline (`api.checkIn`/`undoCheckIn`, sem patch manual) + `PaymentForm` inline (`api.registerPayment`); estados vazio/erro-listener com escape "Recarregar". pt-BR. (depende de 2,4,7)

### Camada: Smoke e2e (Playwright)
- [x] Passo 8: `frontend/e2e/caixa.test.ts` — atualizar o teste "redireciona para lista de reservas" para o novo comportamento (`/almoco/caixa` **renderiza a tabela**, não redireciona) ou removê-lo; manter o 2º teste (lista do Reservador, intocada). (depende de 6)
- [x] Passo 9: `frontend/e2e/caixa-tabela.test.ts` — novo smoke (role `almoco`, `clearAllEventos` no beforeAll p/ determinismo L-003): (a) `/almoco/caixa` renderiza a tabela com a reserva semeada + `A pagar` correto; (b) check-in inline marca via snapshot; (c) pagamento inline derruba `A pagar` ao vivo; (d) **realtime externo**: **sequenciar p/ evitar race** — abrir `/almoco/caixa`, `await expect(linha semeada).toBeVisible()` (confirma `onSnapshot` vivo) **antes** de mutar a reserva por REST `Bearer owner`; então `await expect(...).toBeVisible({timeout})` aguardando o snapshot propagar a mudança sem reload; (e) busca filtra linhas por nome. (depende de 1,6)

### Camada: Documentação (convenção fica desatualizada — AD-020)
- [x] **Passo 10 — Atualizar convenção `firebase.md`.**
  - `.claude/conventions/firebase.md` §3 — hoje diz: *"O JS SDK é usado **apenas** para `onSnapshot` em `users/{uid}`"* (linha 28). Esta feature adiciona a **segunda** leitura realtime (`onSnapshot` em `eventos/{id}/reservas`, escrita ainda só via backend). Reescrever a frase para refletir as duas leituras permitidas, mantendo a invariante "toda **escrita** passa pelo backend". Atualizar também §4 (security rules) notando o novo `match /eventos/{eventoId}/reservas/{reservaId}` (read p/ `roles.almoco`, write negada). NÃO inflar — uma frase em §3 + nota em §4.
  - `specs/STATE.md` — registrar AD-NNN documentando "primeira leitura realtime via JS SDK além de `users/{uid}`" (decisão arquitetural: rules ganham read escopado a `reservas`, write segue negada).
  - Validação: `grep -n "apenas" .claude/conventions/firebase.md` não retorna mais a frase antiga sobre `users/{uid}` como única leitura.

### Camada: Config / deploy
- [ ] (nenhum) — sem env var nova, sem secret, sem index. `deploy.yaml` já deploya `firestore:rules` por env (firebase.md §5).
