# Delta: Cozinha — gestão de produtos + realtime de produtos

> Delta de especificação — o que muda em relação ao sistema atual.
> Brownfield: estende a tela da cozinha (`/almoco/cozinha`) já existente e o `firestore.rules`.

## ADICIONADO

Requisitos inteiramente novos.

- **Área de produtos na tela da cozinha** (`/almoco/cozinha`): listar, criar, editar, excluir,
  fechar (`remaining = 0`) e reabrir produtos de categoria `sobremesa` e `bebida`, mobile-first.
  Reusa 100% os endpoints existentes (`GET/POST/PATCH/DELETE /api/v1/almoco/eventos/{id}/produtos`)
  e os métodos de `api.ts` (`listProdutos/createProduto/updateProduto/deleteProduto`). (J06, J07,
  J09, J10; BR-ALM-PRD-002/003/004/009/010)
- **Listener `onSnapshot` na subcoleção `eventos/{id}/produtos`** no SPA — terceira coleção realtime
  além de `users/{uid}`, `eventos/{id}` e `eventos/{id}/reservas`. Padrão espelha
  `realtime/reservas.ts`/`realtime/evento.ts`: sem `signOut` no `onError`, escape "Recarregar".
- **Regra de read em `firestore.rules`** para `eventos/{eventoId}/produtos/{produtoId}`:
  `allow read: if request.auth != null && roles.almoco != null`; `allow write: if false`. Regra-irmã
  (não cascateia — AD-031), mesmo predicado de eventos/reservas (AD-030/AD-031).
- **Realtime de produtos cozinha ↔ caixa** (J11, BR-ALM-CXA-002): a parte de produtos do sync que a
  #4 prometeu e o arquivo de 2026-06-10 deferiu. (O sync de pools já existe desde 2026-06-10.)
- **Smoke e2e** de mutação: cozinha cria produto → asserta persistência (AD-023, L-001).

## MODIFICADO

Requisitos que mudam comportamento existente.
Formato: **comportamento original** → **novo comportamento**

- **Gestão de produtos do evento era exclusiva da tela de edição de evento** (`almoco/eventos/[id]`,
  contexto coordenador/admin) → **também disponível na tela da cozinha** (`/almoco/cozinha`, contexto
  `membro`/celular), sobre o mesmo modelo `Produto` e os mesmos endpoints. As duas superfícies
  coexistem; nenhuma é removida.
- **A subcoleção `produtos` era deny-all em `firestore.rules`** (sem leitura pelo SPA; toda carga via
  refetch REST após mutação) → **read liberado para `roles.almoco`** (write segue negada), habilitando
  o `onSnapshot` de produtos.
- **A tela da cozinha não tinha área de produtos** (só véspera/dia + pools) → **ganha a área de
  produtos** abaixo (ou ao lado, decisão do Architect) das seções atuais, reusando a seleção de evento
  já existente. Véspera/dia/pools permanecem intocados.

## REMOVIDO

Requisitos que não se aplicam mais.

- Nenhum. Nada é removido; a gestão de produtos na tela de edição de evento permanece para o
  coordenador/admin.
