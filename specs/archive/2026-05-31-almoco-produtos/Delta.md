# Delta: Almoço Fraterno — Bebidas e Sobremesas (entidade Produto)

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.
> Base: mordida `almoco-evento` já entregue (Evento CRUD) + business rules BR-ALM-PRD-* / BR-ALM-EVT-006.

## ADICIONADO

Requisitos inteiramente novos — não tinham equivalente no sistema.

- **Entidade `Produto` por evento** — `name`, `category` (`bebida`|`sobremesa`), `price` (centavos CAD, > 0), `remaining` (`-1` ilimitado ou `N ≥ 0`). Vive sob o evento (subcoleção; modelagem exata é decisão da Fase 2).
- **CRUD de produto**: criar, listar, editar (nome/preço/estoque), excluir — bebidas e sobremesas — a partir da superfície de edição do evento.
- **Controle de estoque simples** na UI: ilimitado (`remaining = -1`) ou quantidade (`remaining = N ≥ 0`); `0` = esgotado/fechado (BR-ALM-PRD-004/009).
- **Audit de produto**: criar/editar/excluir gravam entrada de audit na mesma transação da mutação (novo `entityType` de produto — shape exato é Fase 2).
- **Métodos de API frontend** para listar/criar/editar/excluir produtos de um evento.
- **UI de gestão de produtos** na superfície de edição de eventos (bebidas e sobremesas, agrupadas por categoria).

## MODIFICADO

Requisitos que mudam comportamento existente.
Formato: **comportamento original** → **novo comportamento**

- **Criação de evento (BR-ALM-EVT-006):** `CreateEvento` hoje cria o evento **sem produto algum** → passa a **copiar todas as bebidas do evento mais recente** (nome + preço), cada uma com `remaining = -1`; sobremesas continuam não copiadas; primeiro evento do sistema sem cópia (manual).
- **Exclusão de evento (cascade):** `DeleteEvento` hoje remove o evento + reservas (no-op de reservas nesta fase) na mesma transação → passa a remover também **a subcoleção de produtos** do evento na mesma transação atômica.
- **Relatório de confirmação de exclusão (BR-ALM-EVT-028):** hoje mostra evento + contagem de reservas → pode passar a mencionar também a contagem de produtos removidos (bebidas/sobremesas). _(Opcional, baixo custo; decisão de UI na Fase 2.)_
- **Coleção `audit`:** discriminador `entityType` hoje assume `"user"`|`"evento"` → passa a admitir também um valor para produto (`"produto"` ou equivalente; shape definido na Fase 2). Aditivo — campos e índices existentes inalterados.
- **Superfície de edição de eventos (frontend):** página de edição do evento hoje só edita data/preços/capacidades → ganha a seção de gestão de produtos (ou sub-rota; decisão da Fase 2).

## REMOVIDO

Requisitos / artefatos que não se aplicam mais.

- **Não-objetivo "Cópia de bebidas / entidade `Produto` na criação"** do `Analyst.md` da mordida `almoco-evento` — agora implementado (BR-ALM-EVT-006 fechado). Nada funcional é removido do sistema.

## Não muda (confirmado)

- **Integração com Reservas** — decremento/restauração de `remaining` (BR-ALM-PRD-005/007), rejeição em `remaining = 0` ao vender (BR-ALM-PRD-006) e snapshots em `ProductItem` (BR-ALM-PRD-008): seguem fora de escopo (sem Reservas ainda).
- **Permissão** — `roles.almoco` presente, idêntica ao CRUD de eventos; sem nova role.
- **`firestore.rules`** — cliente não lê produtos direto (sem `onSnapshot`); deny-all permanece; backend usa Admin SDK.
- **Janela de edição de 90 dias (BR-ACL-014)** — herdada pelo CRUD de produtos, sem regra nova.
- **Região, CORS, padrão handler/service/types** — inalterados.
