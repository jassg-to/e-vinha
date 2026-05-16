# Delta: Unificação dos modos de prato da reserva

> Delta de especificação — o que muda em relação ao sistema atual (`reservas-base`, arquivado em `specs/archive/2026-06-06-reservas-base/`).
> Existe porque esta feature modifica o modelo de item de prato já implantado.

## ADICIONADO

- **Categoria de item** com quatro valores explícitos: `adulto`, `infantil`, `pote`, `takeout-completo`. Substitui o eixo `mode` + os contadores `adults`/`children`.
- **Quantidade única por item** (`quantidade ≥ 1`) no lugar do par `adults`/`children`.
- **Peso de capacidade por categoria**, conceito existente **apenas em código** (sem campo no Firestore, sem UI): `peso(adulto)=1`, `peso(infantil)=0.5`, `peso(pote)=1`, `peso(takeout-completo)=1`.
- **Classificação dine-in/takeout** explícita das categorias para telas consumidoras futuras: `{adulto, infantil}` = dine-in; `{pote, takeout-completo}` = takeout.

## MODIFICADO

- **Item de prato** `(type, mode, adults, children, notes)` → `(type, categoria, quantidade, notes)`. _(BR-ALM-RSV-003)_
- **Unicidade do item** por `(type, mode)` → por `(type, categoria)`. _(BR-ALM-RSV-004)_
- **Contagem do infantil na capacidade**: criança contava como **1 vaga cheia** (`meat += adults + children`, 1:1) → infantil conta como **0.5 vaga** (`Σ quantidade × peso(categoria)`). _(BR-ALM-EVT-009, BR-ALM-RSV-006, fórmula `capacityDelta`)_
- **Capacidade de pratos** deixa de ser estritamente inteira: o peso `0.5` torna `meat_remaining`/`vegan_remaining` potencialmente fracionários. Implementação: `float64` em Go, `double` no Firestore; exibição com ponto decimal canadense (`89.5`). `meat_capacity`/`vegan_capacity` permanecem `int`. _(BR-ALM-EVT-007/009)_
- **Regra "criança só presencial"**: era validação cruzada (`children` deve ser 0 em takeout) → vira invariante **estrutural** (não existe infantil em takeout; `infantil` é dine-in por definição). _(BR-ALM-RSV-005, BR-ALM-EVT-023)_
- **Cálculo do preço** (`aPagar`) passa a ser por categoria × quantidade, com o mesmo mapa de preços: `adulto→preco_presencial`, `infantil→preco_presencial/2`, `pote→preco_takeout_so_pote`, `takeout-completo→preco_takeout_completa`. _(BR-ALM-RSV-009, BR-ALM-EVT-021)_
- **Restauração/ajuste de capacidade** em cancelamento, edição e remoção de item usa a fórmula ponderada. _(BR-ALM-RSV-017/024/025)_
- **Editor de reserva (SPA)**: o `<select>` de `Modo` + os inputs `Adultos`/`Crianças` condicionais → um `<select>` de **Categoria** + um input de **Quantidade**. _(`frontend/src/lib/components/ReservaItemsEditor.svelte`)_
- **Tipos compartilhados** `ReservaItemPayload` (frontend) e `ReservaItem`/`ReservaItemPayload` (backend) refletem `categoria`/`quantidade`.
- **Decisão mobile/desktop**: o editor de reserva é desktop (personas Caixa e Recepção operam em desktop; demais personas mobile-first; sem tablets). Mantida do sistema atual.

## REMOVIDO

- Campo `mode` do item de prato (`aqui | takeout-completa | takeout-so-pote`).
- Campos `adults` e `children` do item de prato.
- Validação "crianças não são permitidas em modo takeout" como checagem de runtime (absorvida pela estrutura do enum).
- Quaisquer leitores/compatibilidade do formato `(mode, adults, children)` — sem dados legados a preservar (Q3); ambiente de teste é resetado.
