# Produtos — Almoço Fraterno

Prefixo: `BR-ALM-PRD`

Bebidas e sobremesas são modelados como entidade `Produto` unificada, com estoque opcional.

---

## Categorias e Ciclo de Vida

**BR-ALM-PRD-001** — Categorias possíveis: `bebida` e `sobremesa`.

**BR-ALM-PRD-002** — Bebidas padrão (`Água`, `Refri/Suco`, `Guaraná`) são pré-configuradas por evento com `remaining = -1` (ilimitado), copiadas automaticamente do evento anterior. Sobremesas iniciam em branco — criadas pela cozinha no dia do evento.

**BR-ALM-PRD-003** — O preço de um produto é definido na criação. Não existe preço padrão assumido.

---

## Campo `remaining`

**BR-ALM-PRD-004** — O campo `remaining: int` controla o estoque:

| Valor | Significado |
|---|---|
| `-1` | Ilimitado — não é decrementado ao vender; maioria das bebidas |
| `0` | Esgotado ou fechado manualmente — adições são rejeitadas |
| `N` (N > 0) | N unidades restantes |

**BR-ALM-PRD-005** — Ao adicionar um `ProductItem` a uma reserva, o `remaining` do produto é decrementado em `quantity` dentro de uma transação Firestore. Exceção: `remaining = -1` não é alterado.

**BR-ALM-PRD-006** — A API rejeita a adição de um `ProductItem` quando `remaining = 0`.

**BR-ALM-PRD-007** — Ao remover um `ProductItem` de uma reserva, o `remaining` do produto é restaurado em `quantity` dentro de uma transação Firestore. Exceção: `remaining = -1` não é alterado.

---

## Snapshots de Auditoria

**BR-ALM-PRD-008** — Ao adicionar um `ProductItem` a uma reserva, o nome e o preço do produto são copiados como snapshot no item (`product_item.name` e `product_item.price`). Esses snapshots preservam o registro histórico para auditoria da tesoureira, mesmo que o produto seja editado ou removido depois.

---

## Gestão pela Cozinha

**BR-ALM-PRD-009** — A cozinha PODE fechar um produto manualmente definindo `remaining = 0`, independentemente do estoque real. Produtos fechados manualmente bloqueiam novas adições.

**BR-ALM-PRD-010** — A cozinha PODE reabrir um produto definindo `remaining` para um valor positivo.

---

## Total Vendido

**BR-ALM-PRD-011** — O total vendido por produto em um evento é derivável somando `product_item.quantity` em todas as reservas do evento. Não existe contador separado de "vendido" no documento do produto.
