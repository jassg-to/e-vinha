# Delta: caixa-tabela

> Delta de especificação — o que muda em relação ao sistema atual.
> Brownfield: modifica a rota `/almoco/caixa` (hoje só redireciona), a postura de leitura (refetch → realtime) e `firestore.rules`.

## ADICIONADO

- **View própria do Caixa**: tabela compacta desktop, uma linha por reserva (CXA-005), renderizada em `/almoco/caixa`.
- **Três modos de interação** mutuamente exclusivos (CXA-006): busca por nome, filtros de status `[Todos][Não pagos][Não chegaram]`, ordenação por coluna.
- **Leitura realtime via `onSnapshot`** na subcoleção `eventos/{id}/reservas` — primeira leitura via JS SDK além de `users/{uid}`.
- **Regra de leitura em `firestore.rules`** para `eventos/{id}/reservas/{*}`: read para autenticado com `roles.almoco`; write permanece negada.
- **Helper de derivação client-side de `aPagar`** (RSV-009) — espelha a fórmula do backend para a tabela funcionar lendo docs crus sob realtime.
- **Tratamento `onError` do listener** (espelha `userDoc.ts`).

## MODIFICADO

- **`/almoco/caixa`**: redireciona para `/almoco/eventos/[id]/reservas` (lista do Reservador) → **renderiza a tabela própria do Caixa** para o evento ativo/próximo.
- **Fonte de dados do Caixa**: backend (Admin SDK) + refetch após mutação → **`onSnapshot`** ao vivo. As mutações (check-in, pagamento) continuam pelo backend, mas a atualização da tela passa a vir do snapshot, não de patch manual em memória.
- **`firestore.rules`**: deny-all (exceto `users/{uid}` e `audit`) → ganha read escopado em `eventos/{id}/reservas/{*}` para `roles.almoco`.

## REMOVIDO

- Nada estruturalmente. O comportamento de **redirect** de `frontend/src/routes/(app)/almoco/caixa/+page.svelte` é substituído pela tabela. A lista compartilhada do Reservador (`/almoco/eventos/[id]/reservas`) **não é removida nem alterada**.
