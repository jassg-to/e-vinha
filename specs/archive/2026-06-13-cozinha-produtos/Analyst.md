# Analyst: Cozinha — gestão de produtos (sobremesas e bebidas) + realtime de produtos

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> **Fatia restante da mordida #4 do ROADMAP (`cozinha-walkin`).** O núcleo da #4 — tela da cozinha
> (véspera/dia), pools de walk-in e realtime do doc do evento — foi entregue e arquivado em
> `specs/archive/2026-06-10-cozinha-walkin/`; o decremento automático das pools veio depois em
> `caixa-walkin-decremento` (AD-032). Esta mordida fecha o item que o ROADMAP #4 deixou explícito
> como "mordida seguinte": a cozinha gerenciar **produtos** direto da sua tela, reusando os endpoints
> de produto já prontos, mais o **realtime de produtos** que o arquivo de 2026-06-10 deferiu para "a
> mordida de sobremesas, que é quem precisa dele".

## Objetivo

**Escopo:** Large

A cozinha (`roles.almoco = "membro"`, persona = celular durante o evento) já tem painel próprio em
`/almoco/cozinha` com véspera/dia + pools de walk-in. Falta a ela **gerenciar os produtos do
evento** — criar as sobremesas do dia (feitas na hora, estoque finito), criar bebidas especiais de
estoque limitado, e fechar/reabrir produtos conforme acabam fisicamente. Hoje esse CRUD só existe na
tela de **edição de evento** (`almoco/eventos/[id]`), contexto de coordenador/admin — a cozinha não
tem onde mexer durante o serviço, depende de pedir ao coordenador.

Esta mordida dá à cozinha uma área de produtos na própria tela, **reusando os endpoints de produto já
prontos** (`almoco-produtos` ✅; backend genérico `…/eventos/{id}/produtos`, sem rota nova), e fecha o
laço realtime de produtos cozinha ↔ caixa: o `remaining` que muda de um lado aparece do outro sem
reload.

Atende a persona **Cozinha** (`docs/journeys-cozinha-feijoada.yaml`, J06, J07, J09, J10, J11) e a
parte de produtos do J13 (onboarding).

## Escopo

**Incluído:**

- **Frontend — área de produtos na tela da cozinha** (`/almoco/cozinha`, mobile-first, alvos de toque
  grandes), acessível a qualquer `roles.almoco`. Gerencia produtos de **ambas** as categorias
  (`sobremesa` e `bebida`), reusando os endpoints existentes.
  - **Criar produto** (J06/J07): nome, categoria (`sobremesa | bebida`), preço (CAD) e `remaining`
    (estoque inicial). Sobremesas do dia e bebidas especiais nascem com `remaining` finito
    (BR-ALM-PRD-002/003/004).
  - **Editar produto**: nome, preço, `remaining`.
  - **Excluir produto**.
  - **Fechar produto** (J09): definir `remaining = 0` — adições passam a ser rejeitadas pela API já
    existente (BR-ALM-PRD-006/009).
  - **Reabrir produto** (J10): definir `remaining` para valor positivo (BR-ALM-PRD-010).
- **Frontend/Firestore — realtime do `remaining` de produtos** (BR-ALM-CXA-002): listener `onSnapshot`
  na subcoleção `eventos/{id}/produtos`. A lista de produtos da cozinha reflete em tempo real as
  mudanças (criação/edição/fechamento + decremento por venda do caixa). Nova regra de **read** em
  `firestore.rules` para `eventos/{eventoId}/produtos/{produtoId}` — write permanece negada (toda
  mutação passa pelo backend). É a única mudança fora do frontend.
- **Realtime cozinha ↔ caixa nos produtos** (J11, BR-ALM-CXA-001/002): produto criado/fechado/decrementado
  por um lado aparece no outro sem reload, fechando a parte de produtos do sync que a #4 prometeu (o
  lado de pools já fechou em 2026-06-10).

**Excluído (não-objetivos):**

- **Adicionar produto a uma reserva pela visão da cozinha** (J08). Operação distinta (muta uma
  *reserva*, não o catálogo de produtos) e depende de uma superfície de busca/seleção de reserva
  mobile. Fica para fatia brownfield seguinte, conforme já antecipado no arquivo de 2026-06-10.
  _Confirmar este recorte com a dona (ver Questões abaixo)._
- **Folha de preparo de takeout** (J12) — é a mordida #6 do ROADMAP (`folha-takeout`).
- **Backend novo** — nenhum. Os endpoints de produto (`GET/POST/PATCH/DELETE …/produtos`) e o client
  `api.ts` (`listProdutos/createProduto/updateProduto/deleteProduto`) já existem e cobrem 100% do CRUD.
- **Mudança no modelo de `Produto`** — `{name, category, price, remaining}` permanece como está. Sem
  campo de "vendido" (BR-ALM-PRD-011 — derivável).
- **Edição de bebidas ilimitadas (`remaining = -1`) para finito ou vice-versa** não é proibida (a UI
  permite editar `remaining`), mas as bebidas padrão copiadas na criação do evento (EVT-006) continuam
  nascendo `-1`; a cozinha não precisa mexer nelas. Sem tratamento especial.
- **Pools de walk-in, véspera/dia, não-chegaram** — já entregues; intocados aqui.

## Comportamento

Declarativo.

**Carga e seleção de evento**

- Quando a cozinha abre a área de produtos, o sistema deve operar sobre o **mesmo evento** que o resto
  da tela da cozinha já seleciona — o `date >= hoje` (America/Toronto) mais próximo. Não há segunda
  seleção de evento.
- Quando não há evento `date >= hoje`, o sistema deve seguir exibindo "Nenhum evento próximo
  encontrado" (comportamento atual da tela), sem área de produtos.

**Listar produtos**

- Quando a área de produtos está aberta, o sistema deve listar os produtos do evento, exibindo por
  produto: nome, categoria, preço e `remaining` (com a semântica de `-1` = ilimitado, `0` = fechado,
  `N` = N unidades — BR-ALM-PRD-004).
- Quando o `remaining` de um produto muda em qualquer dispositivo (cozinha edita, ou caixa vende e
  decrementa), o sistema deve refletir a mudança na lista da cozinha em tempo real, sem reload
  (BR-ALM-CXA-002).
- Quando o evento não tem produtos, o sistema deve exibir estado vazio com a ação de criar.

**Criar produto** (J06/J07)

- Quando a cozinha cria um produto, o sistema deve aceitar nome, categoria (`sobremesa | bebida`),
  preço (CAD, ≥ 0) e `remaining` inicial, e persistir via o endpoint existente, com audit (AD-002, já
  garantido pelo backend).
- Quando a cozinha cria uma sobremesa, o caso de uso típico é `remaining` finito (estoque do dia) —
  mas o sistema não deve impedir outros valores válidos.

**Editar / fechar / reabrir** (J09/J10)

- Quando a cozinha edita um produto, o sistema deve permitir alterar nome, preço e `remaining`,
  persistindo via o endpoint de update existente (campos ausentes = no-op — `UpdateProdutoPayload`).
- Quando a cozinha "fecha" um produto, o sistema deve definir `remaining = 0`; a partir daí a API já
  existente rejeita novas adições (BR-ALM-PRD-006).
- Quando a cozinha "reabre" um produto, o sistema deve definir `remaining` para um valor positivo
  (BR-ALM-PRD-010).
- A UI deve oferecer fechar/reabrir como ação rápida (um toque), não só via formulário de edição
  completo (J09/J10 pedem acesso direto).

**Excluir**

- Quando a cozinha exclui um produto, o sistema deve confirmar antes (operação destrutiva) e persistir
  via o endpoint de delete existente.

**Realtime cozinha ↔ caixa**

- Quando a cozinha cria/edita/fecha um produto no celular, a mudança deve aparecer na tela do caixa no
  desktop sem reload, e vice-versa (J11, BR-ALM-CXA-001/002), via `onSnapshot` na subcoleção de
  produtos.
- Quando o listener de produtos falha (ex.: `permission-denied`), o sistema deve exibir erro com opção
  de recarregar e **não** deve forçar `signOut` — espelha o padrão de `realtime/reservas.ts` e
  `realtime/evento.ts` (AD-030; o doc de sessão `users/{uid}` é a autoridade de validade à parte).

## Regras e restrições

- Toda escrita de produto passa pelo backend (Admin SDK); o cliente nunca escreve no Firestore
  diretamente (invariante do projeto). Os endpoints já fazem mutação + audit no mesmo batch/transaction
  (AD-002).
- Permissão: `requireAlmoco` (qualquer `roles.almoco` presente) — já é o predicado dos endpoints de
  produto e da tela da cozinha; a cozinha é `membro` e está autorizada (BR-ACL-005). `actorUID` via
  middleware (já garantido no backend).
- `firestore.rules`: read em `eventos/{eventoId}/produtos/{produtoId}` liberado para
  `request.auth != null && roles.almoco != null` (mesmo predicado das regras de evento e reservas,
  AD-030/AD-031); write permanece `false`. As regras **não cascateiam** (AD-031) — é uma regra-irmã
  nova, não herda da regra de `eventos/{eventoId}`.
- Realtime: a subcoleção de produtos passa a ter um terceiro listener `onSnapshot` no SPA. Deve seguir
  o padrão já estabelecido (`realtime/reservas.ts`, `realtime/evento.ts`): sem `signOut` no `onError`,
  com escape de "Recarregar"; reuso do helper `toIso/toIsoOrNull` de `firestoreTime.ts` se houver
  timestamp a converter (produto não tem timestamp exposto hoje — confirmar no Architect).
- `remaining = -1` (ilimitado) nunca é decrementado por venda (BR-ALM-PRD-005); a cozinha pode editá-lo
  para finito se quiser, mas não há fluxo que o exija.
- Localização: CAD (centavos no wire, `dd/MM/yyyy`/24h na UI), pt-BR em UI e erros (BR-ALM-CXA-017 —
  invariante do projeto).
- Mobile-first, alvos de toque grandes (persona Cozinha = celular; sem tablets).
- E2E de mutação obrigatório (AD-023, L-001): smoke que cria produto pela cozinha → asserta persistência;
  atenção a inputs numéricos `type="number" bind:value` → `number` (preço/remaining), que quebram
  helpers string-based silenciosamente.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Nenhum evento `date >= hoje` | "Nenhum evento próximo encontrado"; sem área de produtos (comportamento atual) |
| Evento sem produtos | Estado vazio com ação "Nova sobremesa"/"Novo produto" |
| Criar produto com preço 0 | **Rejeitado** — o backend exige preço > 0 (`validateProdutoCreate`, 400); sem preço padrão assumido (BR-ALM-PRD-003). UI valida antes de enviar |
| Evento a mais de 90 dias no passado | `checkEditWindow` rejeita create/update/delete de produto com 409. **Não afeta a cozinha** — ela opera sempre no evento `date >= hoje`, dentro da janela |
| Fechar produto (`remaining = 0`) | Indicador "FECHADO"/esgotado; API já rejeita adições (BR-ALM-PRD-006) |
| Reabrir produto | `remaining` volta a positivo; adições aceitas de novo (BR-ALM-PRD-010) |
| Bebida ilimitada (`remaining = -1`) | Exibida como "ilimitado"/∞; não exibe "FECHADO"; não precisa de ação |
| Caixa vende produto enquanto cozinha olha | `remaining` decrementa na lista da cozinha em tempo real (BR-ALM-CXA-002) |
| Excluir produto com vendas já registradas | Confirmação destrutiva; snapshots de nome/preço nos `ProductItem` já vendidos preservam histórico (BR-ALM-PRD-008) — exclusão não reverte vendas |
| Listener de produtos falha | Snackbar de erro + "Recarregar"; sem `signOut` |
| Categoria do produto | Apenas `sobremesa` e `bebida` (BR-ALM-PRD-001); UI não oferece outras |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Qual fatia da #4 esta mordida cobre? | A "UI de produtos pela cozinha" + realtime de produtos; núcleo (tela/pools/realtime de evento) e decremento já entregues (arquivo 2026-06-10 + AD-032) |
| Cozinha gerencia só sobremesas ou também bebidas? | **Ambas** as categorias (`sobremesa` e `bebida`) — decisão da dona, 2026-06-12 |
| Realtime de produtos entra agora? | **Sim** — é o gap que o arquivo de 2026-06-10 deferiu para esta mordida (decisão da dona, 2026-06-12) |
| Precisa de backend novo? | **Não** — endpoints e client de produto já existem (`almoco-produtos` ✅); só `firestore.rules` ganha a regra de read da subcoleção |
| Onde vive a área de produtos? | Dentro da tela da cozinha existente (`/almoco/cozinha`), reusando a seleção de evento já feita |
| Quem pode gerenciar produtos pela cozinha? | Qualquer `roles.almoco` (`requireAlmoco`); cozinha é `membro` e já autorizada |
| **J08 (adicionar produto a uma reserva pela cozinha) entra nesta mordida?** | **Não** (confirmado pela dona, 2026-06-12). Operação distinta (muta reserva, não catálogo) e exige superfície de busca/seleção de reserva mobile — fica como não-objetivo, mordida própria se a dona quiser |
| **Fechar/reabrir como ação de um toque OU só via formulário de edição?** | **Ação rápida dedicada** (botão "Fechar"/"Reabrir") além do campo `remaining` no formulário — J09/J10 pedem acesso direto (confirmado pela dona, 2026-06-12). Detalhe de UI fica no Architect |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (persona Cozinha, `roles.almoco`)
- [x] Fronteiras de escopo explícitas — J08 e folha de takeout fora; backend reusado
- [x] Todas as ambiguidades resolvidas — J08 e ação fechar/reabrir confirmadas pela dona (2026-06-12)
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (cozinha = celular, mobile-first)
