# Eval Report: caixa-tabela — Visão do Caixa (modo desktop)

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco (código escrito em sessão anterior, commits "caixa 1/2/3").

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (go vet) | — (feature frontend-only, sem backend Go) |
| Backend tests sob emulador | — (sem passo de backend em tasks.md) |
| Frontend lint (prettier + eslint) | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros / 0 warnings (501 arquivos) |
| Frontend build (adapter-static) | ✅ limpo (built in 9.41s, site escrito) |
| Frontend tests (vitest) | ✅ 162 passou (apagar.test.ts 10 + caixaTable.test.ts 29 novos) |
| E2E Playwright (smoke de submit + realtime, sob just all) | ✅ 7 passou (caixa-tabela 5 + caixa 2) |
| Firestore rules (carregam no emulator) | ✅ verde por implicação — o `onSnapshot` rodou como usuário `almoco` e a tabela renderizou + refletiu mutação externa; só funciona se a regra de leitura carregou e concedeu acesso |

E2E detalhado (todos `ok`):
1. `/almoco/caixa` permanece em `/almoco/caixa` e renderiza tabela (não redireciona)
2. check-in inline reflete via snapshot sem reload
3. pagamento inline derruba A pagar ao vivo
4. **realtime externo**: mutação via REST `Bearer owner` reflete na tabela sem reload (prova `onSnapshot` + regra de leitura)
5. busca filtra linhas por nome
6. (caixa.test.ts) `/almoco/caixa` renderiza a tabela (sem redirecionar) — teste de redirect atualizado (Passo 8)
7. (caixa.test.ts) happy-path lista do Reservador intocado

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos de Architect.md existem e implementam o descrito. `CaixaTabela.svelte` inlinado na página (Q1 — decisão do Coder permitida). `firestoreTime.ts` extraído (Passo 7, alternativa aceitável). |
| COMPORTAMENTO | ✅ | Resolução de evento próximo, realtime, busca↔filtro exclusivos, ordenação ortogonal, check-in/pagamento inline, estado vazio — todos presentes. |
| EDGE CASES | ✅ | Doação (`Doação: {formatCAD(-aPagar)}`), só-takeout (traço, sem checkbox), listener `onError` com escape "Recarregar", filtro nao-chegaram exclui só-takeout, cancel fora de escopo — todos tratados. |
| TESTS | ✅ | `apagar.test.ts` (10) e `caixaTable.test.ts` (29) cobrem helpers puros sem emulator; e2e separado exercita submit + realtime. Sem service Go (feature frontend-only). |
| PADRÕES | ✅ | Listener espelha `userDoc.ts` com `onError` sem signOut (R1); mutação no backend sem patch manual; `onDestroy` cancela `unsubscribe`; subscribe-only; JS SDK só `onSnapshot`. |
| SEGURANÇA | ✅ | Rota dentro do guard `(app)/almoco`; `firestore.rules` read escopado a `roles.almoco != null`, write negada; sem token/credencial logado (só o objeto de erro, como `userDoc.ts`). |
| CONFIG | ✅ | Sem env var nova, sem secret, sem index — nada a adicionar. Vars de emulator cobertas por `just api`/`just all`. |
| NO EXTRAS | ✅ | Sem scope creep. `firestoreTime.ts` e `refreshToken` no escape de erro estão dentro do design aprovado (Passo 7 / R1). |
| E2E | ✅ | Smoke exercita submit real (check-in + pagamento) + realtime externo + busca; não é só-navegação. Idempotente (`clearAllEventos` no `beforeAll`, L-003); role `almoco` semeada. |

## Findings

Nenhum `❌` nem `⚠️`. Observações de verificação (não-blockers):

- **`computeAPagarReserva` (apagar.ts) é fiel ao Go.** Comparado branch-a-branch com `reserva_service.go: aPagar` (linhas 66-88): mesma soma por categoria (adulto/infantil/pote/takeout-completo), `price×quantity` em productItems, `+extraCharge`, `−Σ payments.amount`. Cabeçalho aponta o canônico Go (R3 mitigado).
- **Passo 10 (docs) completo.** `firebase.md` §3 não diz mais "apenas `users/{uid}`" — agora "duas subcoleções autorizadas"; §4/§5 notam o novo `match /eventos/{eventoId}/reservas/{reservaId}` e a extração de `toIso`. `specs/STATE.md` registra **AD-030**. `userDoc.ts` refatorado para consumir o `toIso` compartilhado.
- **Exclusividade busca↔filtro** implementada no estado de UI (`onBuscaInput` → `statusFiltro="todos"`; `onFiltroStatus` → `busca=""`); ordenação não mexe em nenhum (`toggleOrdenacao`). Consistente com CXA-006.

## Veredito

- [x] **PASS** — todos os critérios ✅, pronto para arquivar
- [ ] **PARTIAL PASS**
- [ ] **FAIL**
