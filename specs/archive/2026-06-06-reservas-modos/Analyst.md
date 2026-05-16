# Analyst: Unificação dos modos de prato da reserva

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Complex

Hoje um item de prato carrega DUAS dimensões acopladas: `mode` (`aqui | takeout-completa | takeout-so-pote`) e, dentro do mesmo item, contadores separados `adults` e `children`. O usuário (delegador/caixa montando a reserva) percebe isso como quatro combinações soltas — "Aqui-adulto", "Aqui-criança", "Só pote-adulto", "Takeout completo-adulto" — onde a presença de criança só faz sentido no modo presencial.

Esta feature **funde as duas dimensões em uma só** — uma categoria com quatro valores explícitos — para que a montagem da reserva seja direta e o modelo de dados deixe de carregar a regra implícita "criança só no presencial". Atende a quem cria/edita reservas (delegador, caixa) e simplifica o controle de capacidade de pratos.

Junto, corrige a contagem de capacidade do infantil: passa a valer **0.5 vaga** (decisão do usuário — ver Questões resolvidas Q1), refletindo o consumo real do buffet livre infantil.

## Escopo

**Incluído:**

- Substituir, no item de prato, o par `(mode, adults, children)` por `(categoria, quantidade)`, onde `categoria ∈ {adulto, infantil, pote, takeout-completo}` e `quantidade ≥ 1`.
- Manter o `type` (`tradicional | simples | vegana`) como dimensão **ortogonal** e inalterada — cada item continua sendo `(type, categoria, quantidade, notes)`. A unicidade dentro da reserva passa a ser por `(type, categoria)`.
- Capacidade ponderada por categoria via **peso definido em código** (conceito existe só no código — sem campo no Firestore, sem controle na UI). Pesos vigentes: `adulto = 1`, `infantil = 0.5`, `pote = 1`, `takeout-completo = 1`.
- `infantil` passa a consumir **0.5 vaga** do contador de capacidade correspondente (`meat_remaining`/`vegan_remaining`), além de já pagar metade do preço presencial.
- Mapear preço e classificação dine-in/takeout para as quatro categorias (sem mudar a tabela de preços do evento).
- Atualizar editor de reserva (SPA), tipos compartilhados e exibição de itens na tabela de reservas.
- Atualizar regras de negócio (`docs/business-rules/almoco-fraterno/reservas.md` e `eventos.md`) e `docs/design.md` para o novo modelo.
- Como não há dados de produção (Q3), **não** há script de migração: o formato antigo deixa de existir e o ambiente de teste é resetado.

**Excluído (não-objetivos):**

- Quantizar/aplicar peso de capacidade diferente para `pote` ou `takeout-completo`. O conceito de peso por categoria existe no código e fica pronto para receber esse ajuste, mas **hoje** ambos valem `1`. Mudar isso é feature futura.
- Expor peso de categoria em UI ou persistir peso no Firestore — explicitamente fora (decisão Q4: "conceito existe em código apenas").
- Mudar a tabela de preços do evento (`preco_presencial`, `preco_takeout_completa`, `preco_takeout_so_pote`) ou suas regras de cópia.
- Migração de dados legados (não existem — Q3).
- Visão da cozinha / pools de walk-in / pagamentos / check-in / divisão de reserva (mordidas futuras do roadmap). Esta feature apenas **define** como as quatro categorias se classificam para essas telas; não as constrói.
- Compatibilidade retroativa com o formato `(mode, adults, children)`.

## Comportamento

Declarativo. "Quando X acontece, o sistema deve Y."

- Quando o usuário adiciona um item de prato a uma reserva, o sistema deve oferecer uma única escolha de **categoria** entre `adulto`, `infantil`, `pote` e `takeout-completo`, mais o `type` do prato e uma `quantidade`.
- Quando uma reserva é criada ou editada, o sistema deve decrementar `meat_remaining`/`vegan_remaining` pela soma de `quantidade × peso(categoria)` dos itens, agrupada por bucket de capacidade (`meat` = `tradicional|simples`; `vegan` = `vegana`).
- Quando um item tem categoria `infantil`, o sistema deve contá-lo como **0.5 vaga por unidade** de capacidade e cobrá-lo a **metade** do `preco_presencial` (arredondamento atual: divisão inteira, piso).
- Quando um item tem categoria `adulto`, o sistema deve contá-lo como **1 vaga por unidade** e cobrá-lo a `preco_presencial`.
- Quando um item tem categoria `pote`, o sistema deve contá-lo como **1 vaga por unidade** e cobrá-lo a `preco_takeout_so_pote`.
- Quando um item tem categoria `takeout-completo`, o sistema deve contá-lo como **1 vaga por unidade** e cobrá-lo a `preco_takeout_completa`.
- Quando a mesma combinação `(type, categoria)` aparece duas vezes na mesma reserva, o sistema deve rejeitar (item duplicado).
- Quando uma reserva é cancelada ou tem itens removidos/editados, o sistema deve restaurar/ajustar a capacidade pela mesma fórmula ponderada, em transação.
- Quando uma tela consumidora (cozinha, futura) precisar separar presencial de takeout, o sistema deve classificar `{adulto, infantil}` como **dine-in** e `{pote, takeout-completo}` como **takeout** (takeout contribui 0 para "não chegaram").

## Regras e restrições

- Item de prato = `(type, categoria, quantidade, notes)`. `type ∈ {tradicional, simples, vegana}`; `categoria ∈ {adulto, infantil, pote, takeout-completo}`; `quantidade ≥ 1`; `notes` string opcional.
- `(type, categoria)` é único dentro da lista de itens de uma reserva.
- Peso de capacidade por categoria é um **conceito de código** (constante/função `peso(categoria)`), não persistido e não editável por UI. Valores atuais: `adulto=1, infantil=0.5, pote=1, takeout-completo=1`.
- Capacidade de pratos passa a ser **fracionária** por causa do peso `0.5` do infantil. `meat_remaining`/`vegan_remaining` são armazenados como `float64` (Firestore `double`); `meat_capacity`/`vegan_capacity` permanecem `int` (admin sempre informa inteiro). O gate "remaining < 0 rejeita, exceto force do caixa" permanece. Exibição usa ponto como separador decimal (canadense: `89.5`).
- A regra antiga "criança/meia-entrada só no presencial" deixa de ser uma validação cruzada — passa a ser **estrutural**: não existe categoria de infantil em takeout. `infantil` é, por definição, dine-in.
- Preço continua dependendo só da categoria; `type` não influencia preço (mantém BR-ALM-EVT-022). `infantil` = `preco_presencial / 2` (piso), como hoje.
- Toda mutação de reserva mantém capacidade + estoque + audit na **mesma transação** (invariante AD-002; RSV-006/017/024/025/026 reescritas para a fórmula ponderada).
- Permissão inalterada: escrita de reserva exige `roles.almoco` via `requireAlmoco` / `actorUID` do middleware.
- Strings de UI e mensagens de erro da API em pt-BR.
- Sem dados legados a preservar — não há requisito de leitura retrocompatível do formato antigo (Q3).

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Reserva com 1 `infantil` e nada mais | Consome 0.5 vaga do bucket do `type`. `meat_remaining` pode terminar em `.5` (ex.: `89.5`). |
| Capacidade fracionária e exibição | `meat_remaining`/`vegan_remaining` são `float64` — exibidos com ponto decimal canadense (`89.5`, não `89,5`). Sem arredondamento intermediário que faça o gate de esgotamento divergir. |
| 3 `infantil` (1.5 vaga) contra `meat_remaining = 1` | Sem `force`: rejeita (capacidade insuficiente — ficaria −0.5). Com `force` do caixa: aceita e vai negativo, sinalizando excesso (mantém RSV-008). |
| Item `(tradicional, infantil)` e item `(vegana, infantil)` na mesma reserva | Permitidos — `(type, categoria)` distintos. `type` é ortogonal; infantil pode ser vegana. |
| Dois itens `(tradicional, adulto)` na mesma reserva | Rejeitado — `(type, categoria)` duplicado. |
| `quantidade = 0` ou negativa | Rejeitado — cada item exige `quantidade ≥ 1`. |
| Categoria fora do enum | Rejeitado (400) — mensagem em pt-BR listando as quatro categorias válidas. |
| `notes` em categoria não-takeout | Permitido (campo livre por item); apenas deixa de ter o significado especial de instrução de retirada. |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Q1 — "Meia vaga" do infantil é capacidade ou só preço? | **Capacidade**: infantil consome 0.5 vaga (além de já pagar metade). Muda BR-ALM-EVT-009 e a fórmula de `capacityDelta`. |
| Q2 — Forma do item após unificar modo × adulto/criança? | **Uma categoria + uma quantidade**: `(type, categoria, quantidade, notes)`. Some `adults`/`children`. Unicidade por `(type, categoria)`. |
| Q3 — Existem reservas legadas a migrar? | **Não** — só ambiente de teste, pode resetar. Sem script de migração; formato antigo eliminado. |
| Q4 — Peso por categoria deve ser configurável (DB/UI)? | **Não** — o conceito de peso existe **apenas em código**. Sem campo no Firestore, sem controle na UI. Hoje só `infantil=0.5` difere. |
| Q5 — `type` (tradicional/simples/vegana) muda? | **Não** — permanece dimensão ortogonal. Cada categoria mantém um `type` para o bucket de capacidade meat/vegan. |

## Decisões resolvidas na Fase 2 (Architect)

- **Representação da capacidade fracionária** → `float64` em Go; `double` no Firestore para `meat_remaining`/`vegan_remaining`. `meat_capacity`/`vegan_capacity` permanecem `int` (admin informa inteiro). Exibição com ponto como decimal (canadense: `89.5`).
- **Nomes ASCII no wire** → `adulto | infantil | pote | takeout-completo` (sem acentos, consistente com `takeout-so-pote`).
- **Localização de `categoriaWeight` e `isDineIn`** → mesmo pacote `almoco`, em `reserva_service.go`.

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (delegador/caixa montando reserva; controle de capacidade)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta (pendências da Fase 2 são "como", não "o quê")
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados (capacidade fracionária é o central)
- [x] Não-objetivos previnem scope creep (peso de takeout, persistência/UI do peso, migração)
- [x] Decisão mobile vs desktop registrada — ver Delta.md (editor de reserva é desktop: caixa/recepção)
