# Delta: Excluir evento direto da lista (almoço)

> Delta de especificação — o que muda em relação ao sistema atual.

## ADICIONADO

- Na lista de eventos (`/almoco/eventos`), a capacidade de confirmar e excluir um
  evento direto da lista: a confirmação (com contagem de reservas em cascata) e a
  chamada `api.deleteEvento(id)` passam a existir nesta página.
- Atualização da lista em tela após exclusão bem-sucedida (sem navegação).

## MODIFICADO

- **Botão "Excluir" da lista** navegava para `/almoco/eventos/{id}` (tela de
  edição) → **agora** abre a confirmação de exclusão para aquele evento na própria
  lista e exclui ao confirmar.

## REMOVIDO

- **Botão "Excluir" na tela de edição** (`/almoco/eventos/{id}`) e seu fluxo de
  confirmação inline associado (`startDelete`, `confirmDelete`, o Card de
  confirmação, e o estado `confirmingDelete`/`reservasCount` quando usados só para
  isso). A exclusão deixa de ser oferecida na tela de edição.
