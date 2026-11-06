# Auditoria UX/UI — Achados por Tela

> Base metodológica: `docs/ux/audit-knowledge-base.md`
> Prioridade = Severidade × Frequência × Alcance (1–3 cada). Score 16–27 = alta, 7–15 = média, 1–6 = baixa.
> Status: [ ] pendente → [x] resolvido

---

## Achados transversais (afetam todas as telas)

| # | Problema | Score | Prioridade |
|---|---|---|---|
| T1 | **AppBar — nome do usuário como chip** — ocupa espaço desproporcional no header, nomes longos vão transbordar ou truncar sem aviso | 2×3×3 = **18** | Alta |
| T2 | **Identidade visual ausente** — paleta padrão M3 sem personalidade, sem logo em nenhuma tela autenticada | 2×3×3 = **18** | Alta |
| T3 | **Dark mode existe mas não foi auditado** — toggle presente em todas as telas; comportamento em dark mode não foi verificado | 2×3×3 = **18** | Alta |
| T4 | **Linguagem mista pt-BR / inglês** — "Takeout", "Hub", "actor", "walk-in" convivem com português; sem critério consistente 🐦️(Isso é mais importante no quesito cosistência de terminologia do que consistência de idioma, dado o contexto de comunidade bilíngue.) | 1×3×3 = **9** | Média |
| T5 | **Navegação de volta inconsistente** — algumas telas usam "← Voltar ao Almoço", outras "← Almoço", outras "← Painel Admin"; sem padrão | 1×3×3 = **9** | Média |
| T6 | **Alvo de toque dos links de navegação** — links "← Voltar ao X" e "Ver log de auditoria" são texto puro, provavelmente abaixo de 44px | 2×3×3 = **18** | Alta |

---

## Tela 1 — Login (mobile)

**Persona:** Qualquer usuário — primeiro contato com o sistema.
**Screenshot:** `specs/ux-ui-mobile-first/screenshots/baseline/login--mobile.png`

| # | Heurística | Problema | Score | Prioridade |
|---|---|---|---|---|
| L1 | H1 — Status do sistema | Nenhum feedback de loading ao clicar "Entrar com Google" — o usuário não sabe se o clique funcionou enquanto o popup OAuth abre | 2×3×3 = **18** | Alta |
| L2 | H7 — Reconhecimento | Sem identidade visual (logo, cor própria) — o usuário não tem certeza se chegou no lugar certo | 2×3×3 = **18** | Alta |
| L3 | H9 — Minimalismo | 60% da tela vazia acima do card sem intenção — parece página quebrada em mobile | 2×3×3 = **18** | Alta |
| L4 | H9 — Hierarquia visual | Botão "Entrar com Google" é outline sobre fundo claro — a única ação da tela tem o menor peso visual da tela | 2×3×3 = **18** | Alta |
| L5 | H9 — Hierarquia | Dark mode toggle mais proeminente visualmente que o nome do sistema | 1×3×3 = **9** | Média |
| L6 | H2 — Linguagem | "Sistema de gestão do JASSG" é linguagem técnica/interna, não do usuário | 1×3×3 = **9** | Média |

**Notas:**
- L2 será resolvido com a logo (SVG em andamento pelo UX lead)
- Zona do polegar: ✅ botão no terço inferior
- Alvo de toque do botão: ✅ largura suficiente

---

## Tela 2 — Espera (mobile)

**Persona:** Novo voluntário que acabou de criar conta e aguarda aprovação.
**Contexto:** Momento de maior ansiedade — não sabe quanto tempo vai levar, quem foi notificado, o que fazer.
**Screenshot:** `specs/ux-ui-mobile-first/screenshots/baseline/espera--mobile.png`

| # | Heurística | Problema | Score | Prioridade |
|---|---|---|---|---|
| E1 | H1 — Status do sistema | Nenhuma indicação de progresso nem de que alguém foi notificado — o usuário não sabe se seu pedido existe para alguém | 3×3×3 = **27** | Crítica |
| E2 | H10 — Ajuda | "Peça ao líder da equipe" — quem é esse líder? Como entrar em contato? A instrução é vaga e não acionável 🐦️(O líder varia dependendo da equipe a que essa pessoa está se voluntariando; e ela deve saber isso antes de entrar no sistema pela primeira vez. A ação ocorre fora do sistema: pedir ao líder da equipe, frequentemente ao vivo, cada um no seu celular, um na frente do outro. No sistema, os líderes possuem papel de delegador no módulo de gestão.) | 2×3×3 = **18** | Alta |
| E3 | H3 — Controle | Botão "Atualizar" como única ação — forçar o usuário a checar manualmente é anti-pattern; o app já usa Firestore listener que poderia notificar automaticamente 🐦️(Concordo! O Firestore listener está implementado nessa tela. O botão é só fallback.) | 2×3×3 = **18** | Alta |
| E4 | H9 — Minimalismo | 70% da tela vazia abaixo do conteúdo — comunica abandono em vez de espera intencional | 2×3×3 = **18** | Alta |
| E5 | Mobile — Alvo de toque | Botão "Atualizar" aparece como chip pequeno centralizado — visualmente subvalorizado para a única ação interativa | 2×3×3 = **18** | Alta |
| E6 | H2 — Linguagem | "Aguardando liberação" é linguagem interna; "Aguardando aprovação" é mais natural para o usuário | 1×3×3 = **9** | Média |

---

## Tela 3 — Almoço Hub (mobile)

**Persona:** Reservador da Feijoada, Cozinha, Caixa — ponto de entrada do módulo.
**Screenshot:** `specs/ux-ui-mobile-first/screenshots/baseline/almoco-home--mobile.png`

| # | Heurística | Problema | Score | Prioridade |
|---|---|---|---|---|
| AH1 | H4 — Consistência | "Folha de takeout" usa registro diferente dos outros cards (Eventos, Reservas, Caixa, Cozinha são substantivos simples; esse é descritivo + inglês) | 1×3×3 = **9** | Média |
| AH2 | H9 — Minimalismo | Grid 2×2 + 1 card órfão na última linha — layout assimétrico visualmente desequilibrado | 1×3×2 = **6** | Baixa |
| AH3 | H2 — Linguagem | "← Voltar ao hub" — "hub" é linguagem interna/técnica, o usuário não sabe o que é "hub" | 1×3×3 = **9** | Média |
| AH4 | H7 — Reconhecimento | Menu hamburguer presente mas sem indicação do que contém — o usuário não sabe se vale abrir | 1×3×3 = **9** | Média |
| AH5 | H5 — Consistência interna | Cada persona deveria ver apenas os cards relevantes ao seu papel — Cozinha não precisa ver Caixa, Reservador não precisa ver Cozinha 🐦️(Esse módulo possui um único papel, pra fins de agilidade; apesar das diversas personas.) | 2×3×2 = **12** | Média |

**Notas:**
- Alvos de toque dos cards: ✅ tamanho adequado
- Ícones: razoavelmente reconhecíveis, mas "Caixa" com ícone de registradora pode confundir usuários não-familiarizados

---

## Tela 4 — Almoço Eventos (mobile)

**Persona:** Admin do almoço criando eventos do mês.
**Screenshot:** `specs/ux-ui-mobile-first/screenshots/baseline/almoco-eventos--mobile.png`

| # | Heurística | Problema | Score | Prioridade |
|---|---|---|---|---|
| AE1 | H9 — Minimalismo | Empty state sem ilustração ou contexto adicional — após o texto "Nenhum evento ainda. Crie o primeiro." a tela fica completamente vazia | 1×2×2 = **4** | Baixa |
| AE2 | Mobile — Alvo de toque | "← Almoço" link de retorno é texto pequeno no canto — provavelmente abaixo de 44px | 2×3×2 = **12** | Média |
| AE3 | H1 — Status | Botão "Novo evento" em full-width no topo — ação principal bem posicionada e visível ✅ | — | — |

**Notas:**
- Empty state message: ✅ clara e acionável
- Botão primário: ✅ cor, peso e posição corretos

---

## Tela 5 — Almoço Reservas (mobile)

**Persona:** Reservador da Feijoada.
**Screenshot:** `specs/ux-ui-mobile-first/screenshots/baseline/almoco-reservas--mobile.png`

| # | Heurística | Problema | Score | Prioridade |
|---|---|---|---|---|
| AR1 | **BUG — Rota errada** | A tela `/almoco/reservas` está renderizando o conteúdo de Eventos (título "Eventos", botão "Novo evento", texto de empty state de eventos) — o Reservador chega numa tela que não corresponde ao que espera 🐦️(Aham, isso ocorre quando nenhum evento foi registrado. A ideia é que quando o reservador está registrando a primeira reserva e esqueceu de criar o evento, isso agiliza a ação de criar o evento.) | 3×3×3 = **27** | Crítica |

**Nota:** Reservas são filhas de um evento (`/almoco/eventos/[id]/reservas`), portanto `/almoco/reservas` sem ID pode estar redirecionando para Eventos por falta de rota própria. Verificar comportamento esperado com a dona do projeto.

---

## Tela 6 — Almoço Cozinha (mobile)

**Persona:** Cozinha da Feijoada — celular, ambiente de cozinha, uso em véspera e dia do evento.
**Screenshot:** `specs/ux-ui-mobile-first/screenshots/baseline/almoco-cozinha--mobile.png`

| # | Heurística | Problema | Score | Prioridade |
|---|---|---|---|---|
| AC1 | H1 — Status | "Nenhum evento próximo encontrado." — sem informação de quando será o próximo evento nem o que fazer enquanto não há | 2×3×2 = **12** | Média |
| AC2 | H10 — Ajuda | Sem CTA ou orientação — a Cozinha abre o app e não tem nenhuma ação disponível, sem contexto do porquê | 2×3×2 = **12** | Média |
| AC3 | Layout | "← Voltar ao Almoço" aparece ACIMA do título "Cozinha" — hierarquia de layout invertida | 1×3×2 = **6** | Baixa |
| AC4 | Contexto de persona | App de cozinha precisa de alvos grandes, informação de relance, sem scroll — quando houver dados, o layout precisará de atenção especial para esse contexto | 3×2×1 = **6** | Média* |

*Nota: AC4 não é auditável sem dados, mas é um risco alto para quando os dados existirem.

---

## Tela 7 — Almoço Caixa (mobile + desktop)

**Persona:** Caixa da Feijoada — desktop é o dispositivo principal.
**Screenshots:** `almoco-caixa--mobile.png` e `almoco-caixa--desktop.png`

| # | Viewport | Heurística | Problema | Score | Prioridade |
|---|---|---|---|---|---|
| ACX1 | Mobile | H9 — Minimalismo | Botão "Folha de takeout" aparece no header em mobile — função de impressão não faz sentido em celular 🐦️(Faz sim! Celulares imprimem, e já tirei proveito disso na correria lá no JASSG.) | 1×2×1 = **2** | Baixa |
| ACX2 | Ambos | H1 — Status | "Nenhum evento próximo encontrado." — sem contexto de quando haverá um evento | 1×2×1 = **2** | Baixa |
| ACX3 | Desktop | Layout | Conteúdo não aproveita a largura do desktop no estado atual — auditoria de densidade precisará de dados reais | — | Pendente |

**Nota:** Caixa é desktop-first. A auditoria completa desta tela requer dados (reservas, pagamentos) — registrar para segunda rodada com dados semeados.

---

## Tela 8 — Admin Painel (mobile + desktop)

**Persona:** Admin / Delegador — gerencia acesso de usuários.
**Screenshots:** `admin-home--mobile.png` e `admin-home--desktop.png`

| # | Viewport | Heurística | Problema | Score | Prioridade |
|---|---|---|---|---|---|
| ADM1 | Mobile | H8 — Eficiência | 3 dropdowns por usuário empilhados verticalmente — lista de 5 usuários já ocupa a tela inteira; com 20+ usuários o scroll será exaustivo | 3×3×2 = **18** | Alta |
| ADM2 | Mobile | H7 — Reconhecimento | Sem distinção visual entre usuários aprovados e aguardando aprovação — o admin precisa ler cada card para identificar quem está pendente | 2×3×2 = **12** | Média |
| ADM3 | Mobile | WCAG — Alvo de toque | Dropdowns de papel têm altura aparentemente próxima de 36px — potencialmente abaixo do mínimo WCAG de 44px | 2×3×2 = **12** | Média |
| ADM4 | Ambos | H2 — Linguagem | E-mails expostos em texto aberto — em dispositivo compartilhado expõe dados dos usuários desnecessariamente 🐦️(Tudo bem, mas considere que vai ser MUITO comum ter usuários duplicados com seus diversos e-mails.) | 1×2×2 = **4** | Baixa |
| ADM5 | Ambos | H4 — Consistência | "Ver log de auditoria" é link de texto no mobile e também link de texto no desktop mas em posições diferentes (abaixo do checkbox no mobile, à direita no desktop) | 1×3×2 = **6** | Baixa |
| ADM6 | Desktop | Layout | Tabela desktop é limpa e bem organizada — ✅ funciona bem para o contexto | — | — |

---

## Tela 9 — Admin Auditoria (mobile)

**Persona:** Admin verificando histórico de alterações de acesso.
**Screenshot:** `specs/ux-ui-mobile-first/screenshots/baseline/admin-auditoria--mobile.png`

🐦️(Vou ser sincera, devo ter gasto um total de 20 segundos nessa tela. 🫣)

| # | Heurística | Problema | Score | Prioridade |
|---|---|---|---|---|
| AU1 | H7 — Reconhecimento | Filtros por "UID do actor" e "UID do alvo" — o admin precisa saber o UID técnico do usuário para filtrar; nenhum usuário sabe seu próprio UID de memória | 3×3×2 = **18** | Alta |
| AU2 | H2 — Linguagem | "UID do actor" — "actor" é grafia em inglês; em pt-BR seria "ator". Além disso, UID é linguagem técnica interna | 2×3×2 = **12** | Média |
| AU3 | H4 — Consistência | Botão "Filtrar" estilizado como pill filled roxo — único elemento assim na tela, inconsistente com o restante dos botões do app | 1×3×2 = **6** | Baixa |
| AU4 | H9 — Minimalismo | Sem resultado padrão carregado — a tela abre completamente vazia sem mostrar os eventos mais recentes por padrão | 2×3×2 = **12** | Média |
| AU5 | Mobile — Layout | Campos de filtro e botão lado a lado quebram em mobile quando os campos são longos | 1×2×2 = **4** | Baixa |

---

## Resumo por prioridade

### Crítica (score 16–27) — resolver antes de qualquer outra coisa

| # | Tela | Problema |
|---|---|---|
| E1 | Espera | Nenhuma indicação de progresso ou notificação ao admin |
| AR1 | Reservas | Rota `/almoco/reservas` renderiza conteúdo de Eventos (bug) |
| L1 | Login | Sem feedback de loading ao clicar "Entrar com Google" |
| L2 | Login | Sem identidade visual (resolvido pela logo em andamento) |
| L3 | Login | Espaço vazio sem intenção — parece quebrado |
| L4 | Login | Botão principal com menor peso visual da tela |
| T1 | Global | AppBar com nome do usuário como chip |
| T2 | Global | Identidade visual ausente em todas as telas |
| T3 | Global | Dark mode não auditado |
| T6 | Global | Alvos de toque dos links de navegação |
| ADM1 | Admin mobile | 3 dropdowns por usuário — densidade inviável em mobile |
| AU1 | Auditoria | Filtro por UID técnico — nenhum usuário sabe isso |

### Alta (score 7–15)

| # | Tela | Problema |
|---|---|---|
| E2 | Espera | Instrução vaga "peça ao líder da equipe" |
| E3 | Espera | Polling manual via botão "Atualizar" |
| E4 | Espera | Tela comunica abandono |
| E5 | Espera | Alvo de toque do botão "Atualizar" |
| AE2 | Eventos | Link "← Almoço" abaixo de 44px |
| AC1 | Cozinha | Empty state sem contexto de próximo evento |
| AC2 | Cozinha | Sem CTA ou orientação no estado vazio |
| ADM2 | Admin | Sem distinção visual entre aprovados e pendentes |
| ADM3 | Admin | Dropdowns provavelmente abaixo de 44px WCAG |
| AU2 | Auditoria | "actor" — grafia incorreta em pt-BR |
| AU4 | Auditoria | Tela abre vazia sem eventos recentes por padrão |

### Média e Baixa — segunda onda

- AH1–AH5: Almoço Hub (consistência de linguagem, cards por persona, hamburguer)
- T4–T5: Linguagem mista, navegação de volta inconsistente
- ACX1–ACX2: Caixa (Folha de takeout em mobile, empty state)
- ADM4–ADM6: Admin (e-mails expostos, posição do link de auditoria)
- AU3–AU5: Auditoria (consistência do botão, layout mobile)

---

---

## Segunda rodada — Telas com dados reais

---

## Tela 4b — Almoço Eventos com dados (mobile)

**Screenshot:** `specs/ux-ui-mobile-first/screenshots/baseline/almoco-eventos-com-dados--mobile.png`

| # | Heurística | Problema | Score | Prioridade |
|---|---|---|---|---|
| AED1 | H2 — Linguagem | Capacidade exibida como "73.5 / 90" — o 0.5 vem de crianças que valem meia porção, mas o usuário não entende o número fracionário sem contexto 🐦️(É convenção da equipe há quase dez anos. Queremos um total numérico pra comparar com a quantidade de comida nas panelas e travessas.) | 2×3×2 = **12** | Média |
| AED2 | Mobile — Alvo de toque | Botões "Editar" e "Excluir" são chips pequenos lado a lado — altura provavelmente abaixo de 44px, alvos adjacentes muito próximos | 2×3×2 = **12** | Média |
| AED3 | H4 — Consistência | Tag "editável" aparece como chip roxo claro — único elemento visual desse tipo no app, sem padrão de status definido | 1×2×2 = **4** | Baixa |

---

## Tela 4c — Almoço Evento Detalhe / Edição (desktop)

**Screenshot:** `specs/ux-ui-mobile-first/screenshots/baseline/almoco-evento-detalhe--desktop.png`

| # | Heurística | Problema | Score | Prioridade |
|---|---|---|---|---|
| EDD1 | H2 — Linguagem | Data exibida em formato americano "06/21/2026" em vez de pt-BR "21/06/2026" | 2×3×3 = **18** | Alta |
| EDD2 | Layout desktop | Formulário usa apenas ~35% da largura disponível no desktop — espaço desperdiçado sem intenção de layout de duas colunas | 1×3×2 = **6** | Baixa |
| EDD3 | H3 — Controle | Botão "Reservas" e botão "Salvar" têm pesos visuais diferentes mas ambos são ações importantes — hierarquia confusa | 1×3×2 = **6** | Baixa |
| EDD4 | H9 — Minimalismo | "Bebidas e Sobremesas" e "Adicionar produto" ficam na mesma tela de edição do evento — mistura edição de dados do evento com gestão de produtos 🐦️(Foi feito assim porque eventos diferentes têm lista de produtos diferentes.) | 1×2×2 = **4** | Baixa |

---

## Tela 5b — Almoço Reservas com dados (mobile)

**Screenshot:** `specs/ux-ui-mobile-first/screenshots/baseline/almoco-reservas-com-dados--mobile.png`

| # | Heurística | Problema | Score | Prioridade |
|---|---|---|---|---|
| RD1 | H1 — Status | "A pagar" em vermelho aparece mesmo para reservas com check-in feito — não fica claro se é o valor total ou o saldo devedor 🐦️(Check-in não é pagamento, ele normalmente acontece ao mesmo tempo, mas não necessariamente. O check-in é pra cozinha controlar as quantidades de comida.) | 2×3×3 = **18** | Alta |
| RD2 | Mobile — Densidade | Cards com 3–4 linhas de texto + 1 ou 2 botões — em mobile com lista longa o scroll é exaustivo sem affordance de onde termina a lista | 2×3×2 = **12** | Média |
| RD3 | H4 — Consistência | Cards no estado "não pago" mostram "Registrar pagamento" + "Cancelar reserva"; cards com check-in mostram só "Pagamentos" — lógica correta mas sem explicação visual do porquê da diferença | 1×3×2 = **6** | Baixa |
| RD4 | H2 — Linguagem | "Carne 73.5" e "Vegana 7" nos chips do header — "73.5" é número fracionário sem contexto (mesmo problema de AED1) 🐦️(Convenção da equipe; se aplica aqui também.) | 2×3×2 = **12** | Média |

---

## Tela 6b — Almoço Cozinha com dados (mobile)

**Screenshot:** `specs/ux-ui-mobile-first/screenshots/baseline/almoco-cozinha-com-dados--mobile.png`

| # | Heurística | Problema | Score | Prioridade |
|---|---|---|---|---|
| CZD1 | **BUG — Nomes ausentes** | Lista de produtos mostra "$0.00 · 12 restantes" sem o nome do produto — o nome (Pudim, Brigadeiro etc.) não está renderizando | 3×3×2 = **18** | Alta |
| CZD2 | Contexto persona | Tela muito longa para ambiente de cozinha — requer scroll extenso para chegar nos produtos abaixo dos controles de walk-in; a Cozinha precisa de relance rápido 🐦️(A ideia era os dados de relance no topo, e atualizações de estoque pontuais à parte/embaixo.) | 3×3×1 = **9** | Média |
| CZD3 | Mobile — Alvo de toque | Botões +/− dos walk-ins são círculos pequenos — necessário medir se atingem 44px; em ambiente de cozinha alvos grandes são críticos | 3×2×1 = **6** | Média* |
| CZD4 | H9 — Minimalismo | Formulário "Adicionar produto" aparece ao final da tela da Cozinha — função de gestão misturada com função operacional do dia | 1×2×1 = **2** | Baixa |
| CZD5 | H2 — Linguagem | "Sem bebidas" mesmo com bebidas semeadas no banco — provavelmente mesmo bug de CZD1, mas a mensagem de empty state aparece indevidamente | 2×3×1 = **6** | Média |

*CZD3: Severidade alta pelo contexto de persona (cozinha, possivelmente com luvas), mas alcance restrito a 1 persona.

---

## Tela 7b — Almoço Caixa com dados (desktop)

**Screenshot:** `specs/ux-ui-mobile-first/screenshots/baseline/almoco-caixa-com-dados--desktop.png`

| # | Heurística | Problema | Score | Prioridade |
|---|---|---|---|---|
| CXD1 | H1 — Status | "A pagar" em vermelho para todas as reservas — não distingue visualmente quem está pago, quem está parcialmente pago e quem não pagou nada | 2×3×2 = **12** | Média |
| CXD2 | H9 — Minimalismo | "Fundo de Caixa" com tabela de denominações ocupa grande parte da tela desktop — é uma função de fim de dia misturada na view principal do dia | 1×2×1 = **2** | Baixa |
| CXD3 | H8 — Eficiência | Ícones de ação (editar, excluir) sem rótulo — usuário precisa explorar para descobrir o que fazem | 1×3×2 = **6** | Baixa |
| CXD4 | Layout desktop | Tabela bem organizada com tabs (Todos / Não paga / Não chegaram) — ✅ funciona bem para o contexto da Caixa | — | — |

---

## Tela 9b — Admin Auditoria com dados (mobile + desktop)

**Screenshots:** `admin-auditoria-com-dados--mobile.png` e `admin-auditoria-com-dados--desktop.png`

| # | Heurística | Problema | Score | Prioridade |
|---|---|---|---|---|
| AUD1 | **Confirmado AU4** | As entradas de audit semeadas não aparecem mesmo com dados no Firestore — a tela continua vazia sem aplicar filtro, confirmando que não há carregamento padrão dos registros recentes | 2×3×2 = **12** | Média |
| AUD2 | **Confirmado AU1** | Sem filtro aplicado não há como ver os logs — e o filtro exige UIDs que ninguém memoriza | 3×3×2 = **18** | Alta |

---

## Resumo atualizado por prioridade

### Crítica e Alta (score ≥ 12) — ordenadas por score

| # | Tela | Problema |
|---|---|---|
| E1 | Espera | Nenhuma indicação de progresso ou notificação ao admin (27) |
| E2–E5 | Espera | Instrução vaga, polling manual, tela vazia, alvo pequeno (18 cada) |
| L1–L4 | Login | Feedback de loading, identidade, espaço vazio, botão fraco (18 cada) |
| T1–T2–T3–T6 | Global | AppBar, identidade visual, dark mode, alvos de nav (18 cada) |
| ADM1 | Admin mobile | 3 dropdowns por usuário — densidade inviável (18) |
| AU1/AUD2 | Auditoria | Filtro por UID técnico inutilizável (18) |
| RD1 | Reservas | "A pagar" ambíguo — total ou saldo? (18) |
| EDD1 | Evento edição | Data em formato americano (18) |
| AED1–AED2 | Eventos lista | Capacidade fracionária confusa, botões pequenos (12 cada) |
| RD2–RD4 | Reservas | Densidade de cards, chips fracionários (12 cada) |
| CZD2–CZD3 | Cozinha | Scroll excessivo, alvos de walk-in (9–6) |
| AC1–AC2 | Cozinha vazia | Empty state sem contexto (12 cada) |
| ADM2–ADM3 | Admin | Sem distinção aprovados/pendentes, dropdowns pequenos (12 cada) |
| AE2 | Eventos | Link de retorno abaixo de 44px (12) |

### Bugs funcionais observados (fora do escopo UX — reportar ao desenvolvedor)
| # | Tela | Bug |
|---|---|---|
| AR1 | Reservas | `/almoco/reservas` mostra conteúdo de Eventos |
| CZD1 | Cozinha | Nomes de produtos não renderizam na lista |
| CZD5 | Cozinha | "Sem bebidas" aparece com bebidas no banco |

> AUD1 reclassificado: a tela abrir vazia sem filtro pode ser decisão de design intencional. O problema de UX real é AU1 — o filtro exige UIDs que ninguém sabe de cor.
