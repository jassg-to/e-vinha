# Tasks: Relatório financeiro do Almoço

> Saída da Fase 2: checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Firestore (rules / indexes)
_(nenhum passo: sem mudança de schema, índice ou rules)_

### Camada: Backend
_(nenhum passo: consome `GET /almoco/eventos` e `GET /almoco/eventos/{id}/reservas` existentes)_

### Camada: Frontend (lib pura)
- [x] Passo 1: `frontend/src/lib/format.ts`: adicionar `formatDateTimeBR(d: Date): string`, que devolve `dd/MM/yyyy HH:mm` em `America/Toronto`, 24h (reusa a constante `TORONTO_TZ`). Montar a partir de `formatToParts` com `hourCycle: "h23"`, não de `format()` com `hour12: false` (R1-W2: evita `24:MM` à meia-noite e o `", "` do pt-BR). Pronto quando `npm run check` passa.
- [x] Passo 2: `frontend/src/lib/format.test.ts`: casos de `formatDateTimeBR` com instante UTC fixo → hora de Toronto, incluindo um instante UTC já no dia seguinte que em Toronto ainda é o dia anterior, um horário depois das 12h que confirma 24h e um instante logo depois da meia-noite de Toronto que sai `00:MM` (nunca `24:MM`). Pronto quando `just test-web` passa.
- [x] Passo 3: `frontend/src/lib/relatorioFinanceiro.ts`: criar `eventoPadrao`, `FORMAS`, `ROTULO_FORMA`, `secoesPagamento`, `totalRecebido`, `pendencias`, `resumoFundo` e `rotuloDiferenca`, com os tipos conforme Architect §Abordagem 4. Reusa `filterByStatus(…, "nao-pagos")` (`$lib/caixaTable`) e `somaDinheiro`/`calcularDiferenca`/`totalConta` (`$lib/fundoCaixa`). Sem fórmula própria. Pronto quando `npm run check` passa.
- [x] Passo 4: `frontend/src/lib/relatorioFinanceiro.test.ts`: cobrir
  - `eventoPadrao`: maior data ≤ hoje; ignora futuro; `null` sem passado; data == hoje entra
  - seções: sempre 3, ordem fixa; seção vazia com subtotal 0 e quantidade 0; 2 pagamentos dinheiro da mesma reserva → 2 linhas; reserva com dinheiro + square → uma linha em cada; ordem alfabética pt-BR com acento; desempate determinístico com nomes iguais; `rotuloForma` em cada linha
  - `totalRecebido` = Σ subtotais; **invariante**: subtotal Dinheiro === `resumoFundo(...).somaDinheiroCents`
  - `pendencias`: só `aPagar > 0`; exclui 0 e negativo; inclui com e sem check-in (`chegou`); `telefone` vazio preservado; ordem alfabética; `total` = Σ aPagar e independente do recebido
  - placeholder `"(pessoa não encontrada)"`: valor entra no subtotal e no total pendente, e a linha ordena **antes** dos nomes com letra (R1-N1, comportamento aceito e travado)
  - `resumoFundo`/`rotuloDiferenca`: final null → "não contado" (nunca "$0.00"); `incluiInicial = true` com inicial null → "não contado"; `incluiInicial = false` com inicial null e final presente → Diferença calculada; confere / sobra / falta com símbolo no texto; valor idêntico ao `calcularDiferenca` direto

  Pronto quando `just test-web` passa e `cd frontend && npm run test:coverage` fica ≥ 70 em `src/lib/**` (R1-W4: `just test-web` é `npx vitest run` sem `--coverage`, então não aplica o threshold).

### Camada: Frontend (rota e pontos de entrada)
- [x] Passo 5: `frontend/src/routes/(print)/almoco/relatorio-financeiro/+page.svelte`: a folha conforme Architect §Abordagem 5:
  - carga única com `listEventos` e `listReservas`, mais o botão Atualizar
  - seleção inicial por `?evento` ou por `eventoPadrao(…, todayTorontoISO())`
  - `<select>` com `onchange` → `replaceState` (`?evento=${encodeURIComponent(id)}`) + carga, e contador `seq` contra resposta obsoleta (troca e Atualizar)
  - primeira opção `<option value="" disabled>Escolha um evento</option>` e `<select>` refletindo o estado (`value={eventoId ?? ""}`) — R1-B1
  - `?evento` lido **uma vez** no `onMount`; depois a fonte é o estado `eventoId`. Atualizar re-busca o evento em estado, nunca re-deriva de `page.url` (R1-W1); `eventoId` sumido da lista → "Evento não encontrado. Escolha um evento no seletor."
  - mensagens pt-BR para: sem evento padrão, `?evento` desconhecido, zero eventos, erro
  - cabeçalho com "Gerado em" (`formatDateTimeBR`)
  - 3 seções com fundo de caixa acima de Dinheiro, total geral recebido, pendências no fim com total pendente; cada seção (Fundo de caixa, Dinheiro, Square, E-transfer, Pendências) com `aria-labelledby` no próprio heading (R1-W3); Fundo de caixa é `<section>` aninhada no topo da `<section>` Dinheiro (R2-W1)
  - subtotal com plural pt-BR: "0 pagamentos", "1 pagamento", "N pagamentos" (R2-N1)
  - coluna ✓ vazia
  - `.tela-only` oculta em `@media print`, bordas `#000`, `break-inside: avoid`, e `color: #000; background: #fff` no contêiner do relatório em `@media print` (R1-W5)
  - `tituloAba("Relatório financeiro")`

  Pronto quando `just lint && just check && just build` passam, sem rota ambígua.
- [x] Passo 6: `frontend/src/routes/(app)/almoco/+page.svelte`: card `{ href: "/almoco/relatorio-financeiro", label: "Relatório financeiro", icon: "receipt_long", description: "Confira os pagamentos de um evento", newTab: true }` depois do card "Folha de takeout". Pronto quando `just check` passa.
- [x] Passo 7: `frontend/src/routes/(app)/almoco/caixa/+page.svelte`: âncora `<a class="folha-link" href="/almoco/relatorio-financeiro" target="_blank" rel="noopener">` com ícone `receipt_long` e texto "Relatório financeiro", logo depois do link "Folha de takeout" no `PageHeader`. Sem `?evento`. Pronto quando `just check` passa.

### Camada: Smoke e2e (Playwright)
- [x] Passo 8: `frontend/e2e/relatorio-financeiro.test.ts`: matriz de acesso (sem auth, sem-role, atendente, gestao, almoco), happy-path com seed de 2 eventos (passado hoje−3 e futuro hoje+7), 3 pessoas (ids `e2e-pessoa-relfin-*`, R2-N2) e 3 reservas (Ana quitada, Bruno sem pagamento e sem check-in, Carla parcial com check-in — R2-W2), asserções 1–6 (incluindo 5b: Atualizar mantém o evento escolhido) com locators escopados por `getByRole("region", { name })` e valores conferidos por linha, nunca `getByText("$X")` solto (R2-W1), e pontos de entrada no hub e no Caixa, exatamente como Architect §Smoke. Pronto quando passa com `just all` rodando.

### Camada: Docs
- [x] Passo 9: `docs/business-rules/almoco-fraterno/caixa.md`: seção "Relatório Financeiro" com BR-ALM-CXA-019..023 (Architect §Abordagem 7), refletindo o comportamento implementado. Inserir antes de "## Localização".
- [x] **Passo 9b — Docs de índice, persona e convenção (R1-N3, R1-N4).**
  - `docs/business-rules/README.md` — a linha de `caixa.md` diz hoje "Fundo de caixa, folha de takeout, tabela do caixa"; acrescentar "relatório financeiro".
  - `docs/user-personas.md` — persona 5 (Caixa da Feijoada), *Principais tarefas*: acrescentar "Conferir os pagamentos do evento no relatório financeiro impresso (dinheiro no dia; Square e e-transfer na semana) e ver quem ainda deve".
  - `.claude/conventions/frontend-svelte.md` §1, nota do grupo `(print)` — hoje cita só a folha-takeout como primeiro uso; acrescentar o relatório financeiro como segundo uso e o primeiro uso de shallow routing (`replaceState` de `$app/navigation`) no repo, com a armadilha: `replaceState` não atualiza `page.url`, então parâmetro de URL é lido uma vez no mount e o estado local vira a fonte; só chamar a partir de handler (em DEV lança antes do router iniciar).
  - Validação: `grep -n "relatório financeiro" docs/business-rules/README.md docs/user-personas.md` e `grep -n "replaceState" .claude/conventions/frontend-svelte.md` retornam as linhas novas.

### Camada: Verificação final
- [x] Passo 10: rodar `just web` (lint+check+build) e `just test-web` limpos. Rodar o self-reflection do `CLAUDE.md`: pt-BR, `if (browser)` não aplicável (sem `goto` reativo novo), sem mutação, portanto sem audit. Anotar o resultado no `status.json`.
