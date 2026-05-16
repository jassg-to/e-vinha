# Delta: Cozinha — visão de preparo, pools de walk-in e realtime

> Delta de especificação — o que muda em relação ao sistema atual.
> Brownfield: estende o struct `Evento`, `firestore.rules` e a tela do caixa; adiciona rota nova.

## ADICIONADO

- **Campos de pool no `Evento`** (`backend/internal/almoco/types.go`): `tradicionalWalkinRemaining`,
  `simplesWalkinRemaining`, `veganWalkinRemaining`, todos `int | null`. Nascem `null` na criação
  (modo véspera). Hoje o struct não os tem (BR-ALM-EVT-015).
- **Caminho de escrita das pools** pela cozinha (`requireAlmoco`), com audit no mesmo
  batch/transaction (BR-ALM-EVT-017, AD-002). Os três campos são editáveis de forma independente;
  `veganRemaining` fica fora do caminho de escrita desta mordida por escopo — a BR-ALM-EVT-020
  (revisada 2026-06-10) **permite** a edição direta pela cozinha; superfície fica para mordida futura.
- **Rota `/almoco/cozinha`** (mobile-first): painel de dois modos (véspera = totais por tipo ×
  categoria + total geral por tipo, todas as reservas; dia = "não chegaram" + vagas walk-in
  editáveis — a separação dine-in/takeout acontece aqui). Hoje a cozinha não tem tela.
- **Listener `onSnapshot` no doc `eventos/{id}`** (pools + contadores `remaining`), primeira leitura
  realtime do **doc do evento** pelo SPA. Reusa o listener de `eventos/{id}/reservas` já existente
  para "não chegaram".
- **Regra de read em `firestore.rules` para `eventos/{eventoId}`**: `request.auth != null &&
  roles.almoco != null`; write permanece `false`. Hoje o doc do evento cai no deny-all
  (só a subcoleção `reservas` é legível — AD-030).

## MODIFICADO

- **Tela do caixa (`/almoco/caixa`)** → passa a ler as pools de walk-in do doc do evento **em tempo
  real**. Hoje a página carrega `evento` uma vez via `api.listEventos()` no `onMount` e não escuta o
  doc; com este delta o doc do evento entra no `onSnapshot`, de modo que mudanças de pool feitas pela
  cozinha aparecem sem reload (BR-ALM-CXA-001/002). **A exibição das pools na tabela do caixa
  propriamente dita** (como/onde mostrar as vagas) é detalhe de UI — confirmar no Architect se entra
  aqui ou fica mínima; o requisito firme é o *dado* das pools chegar ao caixa em realtime.
- **Criação de evento** → o documento passa a nascer com os três campos de pool em `null`
  (antes: campos inexistentes). Sem mudança de comportamento observável na criação além da presença
  dos campos.

## REMOVIDO

- Nada. (Nenhum comportamento existente é retirado; `veganRemaining` segue atualizado pela API nas
  transações de reserva, como hoje — esta mordida não adiciona caminho de edição direta para ele.)
