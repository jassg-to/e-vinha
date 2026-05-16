# Analyst: Folha de Preparo de Takeout

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Medium

A cozinha/caixa precisa, **no início do dia do evento**, de uma página impressa que separe
todas as quantidades de takeout antes do serviço — o que sobra nas panelas serve o dine-in
(BR-ALM-CXA-003, modo dia). Hoje essa folha não existe; a separação takeout/dine-in é feita
de cabeça ou na tabela do Caixa, que não é otimizada para impressão nem some a navegação.

Atende a persona **Caixa** (desktop) e a cozinha, que imprimem a folha em papel para
anotar à mão os pedidos aceitos no dia.

A folha abre como **nova aba / pop-up standalone**, com layout **puramente focado em
impressão** — não é uma tela do app com navegação. As únicas affordances de tela (desktop)
são três botões: **Atualizar**, **Imprimir** e **Fechar** (fecha a aba/pop-up); tudo o mais
é a folha como sairá no papel.

## Escopo

**Incluído:**
- Nova página de impressão da folha de takeout para o **próximo evento** (data ≥ hoje mais
  próxima, mesma seleção do Caixa).
- Cabeçalho com total de porções de marmita por tipo (CXA-008).
- Tabela ordenada alfabeticamente por nome, colunas Nome / Tradicional / Simples / Vegana,
  uma linha por reserva que contenha ≥1 item takeout (CXA-009).
- Vocabulário de célula por interseção reserva × tipo de prato (CXA-010).
- 5 linhas em branco no fim para pedidos aceitos no dia (CXA-011).
- Página **standalone print-focused** aberta em nova aba / pop-up — sem AppBar/navegação do app.
- Três únicos controles de tela: **Atualizar**, **Imprimir** e **Fechar** (todos ocultos na impressão).
- Pontos de entrada que abrem a nova aba: botão na página do Caixa **e** card no hub do Almoço.

**Excluído (não-objetivos):**
- Qualquer escrita no Firestore, endpoint backend novo, ou entidade nova — é leitura pura
  sobre o modelo de reserva existente (`eventos/{id}/reservas`).
- Edição/criação de reservas a partir da folha — as 5 linhas em branco são preenchidas à mão
  no papel, não na UI.
- Tempo real / `onSnapshot` — a folha é um instantâneo de início de dia (carga única).
- Seleção arbitrária de evento por id ou seletor — escopo é só o próximo evento.
- Folha de dine-in / presencial — esta folha é só takeout.
- Marcar reserva como "preparada/separada" — sem estado persistido.
- Navegação/AppBar do app dentro da folha — é página standalone; só Atualizar + Imprimir.

## Comportamento

- Quando o operador abre a folha de takeout, o sistema deve selecionar o **próximo evento**
  (data ≥ hoje, a mais próxima) — a mesma regra do Caixa.
- Quando a folha carrega, o sistema deve ler as reservas do evento **uma vez** (carga única);
  um botão "Recarregar" relê antes de uma nova impressão.
- Quando uma reserva **não tem nenhum item takeout** (só `adulto`/`infantil`), o sistema deve
  **omiti-la** da folha (CXA-007).
- Quando uma reserva é mista (dine-in + takeout), o sistema deve exibi-la, mas **apenas seus
  itens takeout** aparecem nas células — os itens dine-in não são renderizados (CXA-007/009).
- Quando a folha é montada, o sistema deve exibir no cabeçalho, por tipo de prato, o **total
  de porções de marmita**: `Σ quantidade` dos itens takeout (categorias `takeout-completo` e
  `pote`, ambas consomem marmita) daquele tipo (CXA-008).
- Quando há reservas com takeout, o sistema deve listá-las em uma tabela **ordenada
  alfabeticamente por nome**, uma linha por reserva, colunas Nome / Tradicional / Simples /
  Vegana (CXA-009).
- Quando uma célula (reserva × tipo) tem itens takeout, o sistema deve resumi-los segundo o
  vocabulário de CXA-010 (ver tabela em *Regras e restrições*).
- Quando uma célula não tem item takeout daquele tipo, o sistema deve exibi-la **vazia**.
- Quando a folha termina, o sistema deve renderizar **5 linhas em branco** (Nome + 3 colunas
  vazias) para pedidos aceitos no dia (CXA-011).
- Quando os pontos de entrada (Caixa / hub) são acionados, o sistema deve abrir a folha em
  **nova aba / pop-up** standalone, sem AppBar/navegação do app.
- Quando o operador aciona **Fechar**, o sistema deve fechar a aba/pop-up da folha.
- Quando a página é impressa, o sistema deve omitir da saída impressa os **únicos** três
  controles de tela (Atualizar, Imprimir, Fechar) — não há outra navegação para remover (CXA-011).
- Quando não há nenhuma reserva takeout, o sistema deve ainda imprimir o cabeçalho (totais
  zerados) e as 5 linhas em branco — a folha sempre é utilizável no papel.

## Regras e restrições

- Item é **takeout** sse `categoria ∈ {pote, takeout-completo}`; dine-in sse
  `categoria ∈ {adulto, infantil}` (estrutural — BR-ALM-RSV-005). Não há infantil em takeout.
- `(type, categoria)` é único dentro de uma reserva (BR-ALM-RSV-004) → numa célula
  (reserva × tipo) há **no máximo** um item `takeout-completo` e um item `pote`.
- Total de marmita por tipo (CXA-008): `Σ quantidade` sobre itens com aquele `type` e
  `categoria ∈ {takeout-completo, pote}`. `pote` **conta** para marmita.
- Vocabulário de célula (CXA-010), entradas unidas por ` + ` (completa antes de pote):

  | Conteúdo do item | Exibição na célula |
  |---|---|
  | N itens `takeout-completo` sem nota | `N completa` |
  | N itens `takeout-completo` com nota | `N [nota]` — **colchetes literais** (decisão do user) |
  | N itens `pote` | `N só pote` |
  | `takeout-completo` + `pote` na mesma célula | unidos: `1 [sem arroz] + 2 só pote` |

- Leitura apenas. Nenhuma mutação, logo **sem audit, sem batch/transaction**.
- Reuso do listener existente `subscribeReservas` em modo carga-única (uma leitura), ou
  fetch equivalente — decisão de Fase 2; não introduzir tempo real.
- Strings de UI em **pt-BR**; datas formato pt-BR; valores n/a (sem CAD nesta folha).
- A folha é **desktop / print-oriented** (persona Caixa é desktop); sem otimização mobile.
  Layout de tela ≈ layout de papel; CSS puramente focado em impressão.
- Página **standalone** (nova aba): sem AppBar. A autenticação continua client-side e a aba
  nova compartilha a sessão (mesma origem) — como garantir o guard de auth fora do grupo
  `(app)` é decisão de Fase 2 (Architect), mas o requisito é: **não expor a folha sem login**.
- `if (browser)` em qualquer `goto` reativo continua obrigatório (AD-005) — vale para os
  botões de navegação/entrada (que aqui usam abertura de nova aba).

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| Nenhum evento próximo | Mensagem "Nenhum evento próximo encontrado" (igual ao Caixa); sem tabela. |
| Evento sem nenhuma reserva takeout | Cabeçalho com totais zerados + 5 linhas em branco; corpo de reservas vazio. |
| Reserva só presencial (adulto/infantil) | Não aparece na folha (CXA-007). |
| Reserva mista (dine-in + takeout) | Aparece; só as células dos itens takeout são preenchidas. |
| Reserva com takeout-completo **e** pote do mesmo tipo | Célula combina: `N [nota?] + M só pote`. |
| `takeout-completo` com `notes` vazia | `N completa` (sem colchetes). |
| `takeout-completo` com `notes` preenchida | `N [texto]` (colchetes literais). |
| Nomes iguais / empate na ordenação | Ordem alfabética estável; empate mantém ordem de chegada (não especificado, sem impacto). |
| Reserva cancelada | Fora de escopo: a folha lista o que `subscribeReservas` retorna (subcoleção viva); cancelamento já remove/zera a reserva pela regra existente — não reintroduzir lógica aqui. |
| Listener/leitura falha | Snackbar de erro + botão "Recarregar" (padrão frontend-svelte.md §6), igual ao Caixa. |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| Como escolher o evento? | Próximo evento (data ≥ hoje mais próxima), mesma regra do Caixa. |
| Dados ao vivo ou carga única? | **Carga única** — artefato de impressão de início de dia; botão Recarregar. |
| Pontos de entrada? | Botão na página do Caixa **e** card no hub do Almoço — ambos abrem nova aba. |
| Folha é tela do app ou standalone? | **Standalone / pop-up**, layout puramente de impressão; sem AppBar. |
| Quais controles de tela existem? | Três: **Atualizar**, **Imprimir** e **Fechar** (ocultos na impressão). |
| Colchetes na nota são literais ou notação? | **Literais** — célula renderiza `1 [sem arroz]` (decisão do user). |
| `pote` conta para o total de marmita do cabeçalho? | Sim (CXA-008: takeout-completo e pote consomem marmita). |
| Reserva mista mostra itens dine-in? | Não — só os itens takeout aparecem nas células. |
| Folha vazia ainda imprime? | Sim — cabeçalho zerado + 5 linhas em branco. |
| Precisa de backend/endpoint/audit? | Não — leitura pura, frontend-only. |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (Caixa/cozinha, início do dia)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (desktop / print-oriented)
