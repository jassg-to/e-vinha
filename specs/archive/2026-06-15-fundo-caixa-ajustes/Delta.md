# Delta: Fundo de Caixa — Acordeon + Inclusão do fundo inicial no final

> Delta de especificação — o que muda em relação ao sistema atual (feature `fundo-caixa`, concluída).

## ADICIONADO

- **Opção booleana por evento** "o fundo final inclui o fundo inicial" (proposta **BR-ALM-CXA-018**),
  persistida no documento `Evento` e auditada. Default/ausente ⇒ `false` ("não inclui").
- **Caminho de cálculo alternativo da Diferença** quando "não inclui": `total final − Σ dinheiro`,
  disponível com apenas a contagem final (inicial não exigido).
- **Acordeon** no painel de Fundo de Caixa: corpo recolhível/expansível, default expandido, estado
  só local (não persistido no Firestore, sem audit).
- Controle de UI da opção (checkbox/toggle) na tela de caixa, junto ao painel de Fundo de Caixa.

## MODIFICADO

- **BR-ALM-CXA-015** (fórmula da Diferença): deixa de ser fórmula única. Passa a depender da opção:
  - "inclui" → `(total final − total inicial) − Σ dinheiro` (comportamento atual; exige inicial E final).
  - "não inclui" (default) → `total final − Σ dinheiro` (exige apenas final).
- **Documento `Evento`** (`backend/internal/almoco/types.go`): ganha um campo booleano para a opção.
  A normalização do `Evento` no boundary do snapshot
  ([realtime/evento.ts](../../frontend/src/lib/realtime/evento.ts)) e o tipo `Evento`
  ([frontend/src/lib/types.ts](../../frontend/src/lib/types.ts)) passam a incluir esse campo
  (ausente ⇒ `false`).
- **PATCH `/almoco/eventos/{id}/fundo-caixa`** (`FundoCaixaPayload`, `Service.UpdateFundoCaixa` em
  `fundo_caixa_service.go`): passa a aceitar também a opção como campo opcional (ponteiro → ausente =
  no-op), gravada na mesma `RunTransaction` com audit. *(Mantém a decisão de Fase 2 da feature
  original: endpoint dedicado, não estender `UpdateEventoPayload`.)*
- **Lógica pura de Diferença** ([frontend/src/lib/fundoCaixa.ts](../../frontend/src/lib/fundoCaixa.ts)):
  `calcularDiferenca` passa a receber a opção e ajustar fórmula + critério de `completo`.
- **Painel** ([FundoCaixaPanel.svelte](../../frontend/src/lib/components/FundoCaixaPanel.svelte)):
  ganha o acordeon, o controle da opção e rótulos de componentes condicionais à fórmula.

## REMOVIDO

- Nada removido funcionalmente. A fórmula antiga vira o ramo "inclui" da nova regra; passa a **não**
  ser o default (o default agora é "não inclui").
