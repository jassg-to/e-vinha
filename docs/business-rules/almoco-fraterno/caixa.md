# Caixa e Operação do Dia — Almoço Fraterno

Prefixo: `BR-ALM-CXA`

---

## Sinal Cozinha ↔ Caixa em Tempo Real

**BR-ALM-CXA-001** — As visões da cozinha e do caixa DEVEM se comunicar em tempo real via listeners `onSnapshot` do Firestore. Mudanças feitas pela cozinha no celular aparecem instantaneamente na tela do caixa no desktop sem necessidade de atualizar a página.

**BR-ALM-CXA-002** — Os campos sincronizados em tempo real incluem: pools de walk-in (`tradicional_walkin_remaining`, `simples_walkin_remaining`, `vegan_walkin_remaining`), contagens de pratos restantes e `remaining` de produtos.

---

## Visão da Cozinha

**BR-ALM-CXA-003** — _(revisado 2026-06-10)_ O display de pratos da cozinha muda de semântica conforme o estado das pools:

**Véspera do evento** (`tradicional_walkin_remaining IS NULL`) — conta **todas** as reservas, sem separar dine-in de takeout:
- Exibe a contagem `Σ quantidade × peso(categoria)` para cada combinação tipo × categoria (ex.: `3 vegana·adulto`, `4 vegana·takeout-completo`, `20 tradicional·adulto`)
- Exibe o total geral por tipo, somando todas as categorias (ex.: `vegana: 7`, `tradicional: 20`)
- `peso(categoria)` é o mesmo da capacidade (BR-ALM-EVT-009): `infantil → 0.5`, demais `→ 1.0` — contagens com infantil podem ser fracionárias

**Dia do evento** (pools alocadas) — é aqui que acontece a separação entre takeouts e dine-ins: a folha de takeout (BR-ALM-CXA-007 a 011) é usada no início do dia para separar todas as quantidades de takeout; o que sobra nas panelas serve o dine-in, incluindo walk-ins:
- Exibe por tipo: "não chegaram" = reservas dine-in com `checked_in_at = null`
- Exibe por tipo: vagas walk-in = pools editáveis diretamente pela cozinha

_(Antes desta revisão: a véspera exibia só as categorias dine-in — clarificado pela dona do domínio em 2026-06-10: a separação dine-in/takeout pertence ao modo dia.)_

**BR-ALM-CXA-004** — _(revisado 2026-06-10)_ Reservas somente takeout não afetam as contagens do **modo dia** ("não chegaram"). Nos totais da véspera elas contam normalmente (BR-ALM-CXA-003).

---

## Tabela de Reservas do Caixa

**BR-ALM-CXA-005** — A visão do caixa exibe uma tabela compacta, uma linha por reserva, otimizada para monitor desktop. Colunas: nome · Chegou? (checkbox refletindo `checked_in_at != null`) · resumo de itens · A pagar · indicadores de método de pagamento.

**BR-ALM-CXA-006** — A tabela suporta três modos de interação mutuamente exclusivos — ativar um desativa os outros:

| Modo | Comportamento |
|---|---|
| **Busca por nome** | Filtra linhas em tempo real conforme o texto digitado; limpa filtros de status ativos |
| **Filtros de status** | [Todos] [Não pagos] [Não chegaram] — um clique para trocar de visão; limpa o campo de busca |
| **Ordenação por coluna** | Ordena as linhas visíveis sem limpar filtro ou busca ativos |

---

## Folha de Preparo de Takeout

**BR-ALM-CXA-007** — A folha de preparo de takeout é uma página de impressão listando todos os pedidos takeout do evento. Reservas somente presenciais NÃO aparecem na folha.

**BR-ALM-CXA-008** — O cabeçalho exibe o total de porções de marmita necessárias por tipo em todas as categorias takeout (`takeout-completo` e `pote` consomem marmita):
```
Tradicional: X    Simples: Y    Vegana: Z
```

**BR-ALM-CXA-009** — O corpo é uma tabela com uma linha por reserva que contém pelo menos um item takeout, ordenada alfabeticamente por nome. As colunas são: Nome, Tradicional, Simples, Vegana.

**BR-ALM-CXA-010** — Cada célula na interseção de reserva × tipo de prato resume os itens takeout com o seguinte vocabulário:

| Conteúdo do item | Exibição na célula |
|---|---|
| N itens `takeout-completo` sem nota | `N completa` |
| N itens `takeout-completo` com nota | `N [texto da nota]` |
| N itens `pote` | `N só pote` |
| Múltiplas entradas na mesma célula | Unidas com ` + ` (ex.: `1 sem arroz + 2 só pote`) |

**BR-ALM-CXA-011** — A folha DEVE incluir 5 linhas em branco no final para pedidos takeout aceitos no dia. O estilo de impressão remove a navegação da aplicação da página impressa.

---

## Fundo de Caixa

**BR-ALM-CXA-012** — O evento armazena dois momentos de contagem física de dinheiro:
- `fundo_caixa_inicial` — contagem antes do início do evento (fundo de troco)
- `fundo_caixa_final` — contagem ao encerramento do evento

Ambos são do tipo `ContaDenominacoes`.

**BR-ALM-CXA-013** — `ContaDenominacoes` representa a contagem de cédulas e moedas canadenses por denominação:

| Campo | Denominação |
|---|---|
| `c100` | Nota de $100 |
| `c50` | Nota de $50 |
| `c20` | Nota de $20 |
| `c10` | Nota de $10 |
| `c5` | Nota de $5 |
| `c2` | Moeda de $2 |
| `c1` | Moeda de $1 |
| `c025` | Moeda de $0,25 |
| `c010` | Moeda de $0,10 |
| `c005` | Moeda de $0,05 |

**BR-ALM-CXA-014** — O total de uma `ContaDenominacoes` é calculado como:
```
total = c100×100 + c50×50 + c20×20 + c10×10 + c5×5
      + c2×2 + c1×1 + c025×0.25 + c010×0.10 + c005×0.05
```

**BR-ALM-CXA-015** — _(revisado 2026-06-15, AD-035)_ A fórmula da Diferença depende da opção `fundoFinalIncluiInicial` do evento:

| Opção | Fórmula da Diferença | Contagens exigidas para disponibilidade |
|-------|----------------------|-----------------------------------------|
| **Não inclui** (`false`, **default**) | `total fundo_caixa_final − Σ dinheiro` | Apenas `fundo_caixa_final` |
| **Inclui** (`true`) | `(total fundo_caixa_final − total fundo_caixa_inicial) − Σ dinheiro` | `fundo_caixa_inicial` **e** `fundo_caixa_final` |

Onde `Σ dinheiro` = soma dos valores de pagamentos com `method = "dinheiro"` de todas as reservas do evento.

Quando a opção é "não inclui", o `fundo_caixa_inicial` continua registrável como controle de troco, mas não entra na fórmula e não é exigido para exibir a Diferença.

**BR-ALM-CXA-016** — Uma Diferença de $0,00 indica que o dinheiro físico corresponde exatamente aos pagamentos em dinheiro registrados, exibida com indicador visual positivo. Diferenças não-zero são sinalizadas visualmente para atenção do tesoureiro.

**BR-ALM-CXA-018** — _(adicionado 2026-06-15, AD-035)_ O evento armazena uma opção booleana `fundoFinalIncluiInicial` que declara se o fundo final inclui ou não o fundo inicial na gaveta:

- **Default (`false` / ausente):** O fundo final **não inclui** o fundo inicial — o troco foi devolvido antes da contagem final. A Diferença é calculada como `total final − Σ dinheiro` e está disponível assim que o fundo final for contado.
- **Explícito `true`:** O fundo final **inclui** o fundo inicial na gaveta. A Diferença é calculada como `(total final − total inicial) − Σ dinheiro` e exige ambas as contagens.

A opção é persistida no evento com audit (via `PATCH /fundo-caixa`) e sincronizada em tempo real. Eventos existentes sem o campo são tratados como "não inclui" — sem migração de dados.

---

## Localização

**BR-ALM-CXA-017** — O sistema usa as seguintes convenções para uso no Canadá:

| Elemento | Convenção |
|---|---|
| Moeda | Dólar canadense (CAD); ponto como separador decimal: `$25.00`, `$3.50` |
| Datas | ISO-8601: `YYYY-MM-DD` |
| Horas | Formato 24h: `HH:MM` |
| Dias e meses | Em português: `segunda-feira`, `janeiro`, etc. |
