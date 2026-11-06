# Architect: Relatório financeiro do Almoço (conferência pós-evento)

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

**Verificação de entrada (Fase 1).** `Analyst.md` está completo e coerente com `Delta.md` e `Rascunho.md`. Os cinco pontos do rascunho (lista de pagamentos por forma; dinheiro no dia; Square/e-transfer na semana; formato imprimível estilo folha de takeout) estão cobertos. Os acréscimos (pendências, coluna Forma, fundo de caixa) vêm das respostas Q1–Q9/N1–N3 da Liz. O Delta só lista ADICIONADO e nenhum MODIFICADO, o que bate com o Analyst. Não há questão em aberto.

**Design: frontend-only, folha nova no grupo `(print)`, lógica pura em `src/lib/`.** Não há endpoint novo, nem mudança de backend, rules, índices, CORS ou env.

1. **Rota.** `frontend/src/routes/(print)/almoco/relatorio-financeiro/+page.svelte` resolve para `/almoco/relatorio-financeiro`. Herda sem mudança o gate de auth de `(print)/+layout.svelte` e o guard de papel `roles.almoco` de `(print)/almoco/+layout.svelte` (AD-034, frontend-svelte.md §"Grupo (print)"). Isso atende "mesmo guard de papel da folha de takeout" sem código novo de guard.

2. **Fonte de dados: dois GET que já existem, carga única.** O padrão é o da folha de takeout depois do P11: sem `onSnapshot`, com botão **Atualizar** que busca de novo.
   - `api.listEventos()` → `GET /api/v1/almoco/eventos`. Devolve **todos** os eventos (ordem `date desc`, sem janela) com `fundoCaixaInicial`, `fundoCaixaFinal` e `fundoFinalIncluiInicial`. Alimenta o seletor (Q1, inclusive eventos antigos) e o bloco de fundo de caixa.
   - `api.listReservas(eventoId)` → `GET /api/v1/almoco/eventos/{id}/reservas`. Devolve as reservas com `aPagar` calculado pelo `aPagar()` do Go (fonte canônica de BR-ALM-RSV-009) e `name`/`contact` resolvidos atravessando a cadeia de mesclagem (`pessoas.ResolveChainBatch`). Quando a `Pessoa` não resolve, vem o placeholder `"(pessoa não encontrada)"` com contato vazio (`pessoaIdentity`, BR-ALM-RSV-027 F3). Reserva cancelada é *hard delete* (`DeleteReserva`), então não volta na lista (Q7, aceito).
   - Os dois endpoints já fazem `requireAlmoco` antes de qualquer I/O. A leitura não esbarra na janela de edição (BR-ACL-014): `ListReservas` não aplica janela.

3. **Uma fonte da verdade por número.** O relatório **não** cria fórmula própria:
   - **A pagar** (pendências): usa `r.aPagar` como vem do backend, sem recalcular com `computeAPagarReserva`. O Caixa usa o espelho TS dessa mesma função, que o próprio `apagar.ts` declara subordinado ao Go. Assim o relatório fica com a fonte canônica.
   - **Critério de pendência**: reusa `filterByStatus(rows, "nao-pagos")` de `$lib/caixaTable` (A pagar > 0). É literalmente o mesmo predicado do filtro "Não pagos" do Caixa (BR-ALM-CXA-006), e por isso também exclui quitadas e doações (A pagar < 0).
   - **Σ dinheiro / Diferença**: reusa `somaDinheiro` e `calcularDiferenca` de `$lib/fundoCaixa`, as mesmas funções que `FundoCaixaPanel` usa no Caixa. Os totais das contagens vêm de `totalConta`. A Σ dinheiro sai do mesmo conjunto de reservas que gera a seção Dinheiro. O teste trava o invariante **subtotal da seção Dinheiro === `somaDinheiroCents` do bloco de fundo**.
   - **Vocabulário da Diferença**: o mesmo do `FundoCaixaPanel` ("✓ Confere", "▲ Sobra $X", "▼ Falta $X", "⚠ Diferença indisponível — fundo … não contado"). Os símbolos e o texto carregam o significado, então a leitura em preto e branco não depende de cor.

4. **Módulo puro `frontend/src/lib/relatorioFinanceiro.ts`.** Fica sem Svelte e sem API, testável em Vitest sem emulator e dentro do coverage de `src/lib/**` (testing.md §6). Funções:
   - `eventoPadrao(eventos, hojeISO): Evento | null`: o evento de **maior** `date` com `date <= hojeISO`. Devolve `null` se não houver nenhum. `hojeISO` é injetado (a página passa `todayTorontoISO()`), o que deixa o teste determinístico.
   - `FORMAS = ["dinheiro", "square", "etransfer"] as const` (ordem fixa, BR-ALM-RSV-011) e `ROTULO_FORMA: Record<Payment["method"], string>` = `{dinheiro: "Dinheiro", square: "Square", etransfer: "E-transfer"}`. `PaymentList.svelte` tem um mapa local equivalente que **não** é refatorado: o Delta diz que nada existente muda.
   - `secoesPagamento(reservas): SecaoPagamento[]`: sempre 3 seções, na ordem de `FORMAS`. Cada uma é `{ forma, rotulo, linhas: LinhaPagamento[], subtotal: number /*centavos*/, quantidade: number }`. Cada `payment` gera **uma** linha `{ chave: \`${reservaId}:${indice}\`, nome, valor, forma, rotuloForma }`. As linhas seguem ordem alfabética por `nome` (`localeCompare(…, "pt-BR")`, igual a `folhaTakeout`/`caixaTable`). O desempate é por `reservaId` e depois por índice do pagamento, para a saída ser determinística (nomes iguais são legítimos, BR-ALM-RSV-028). `subtotal` é a soma inteira das linhas da seção, então o que se imprime bate com a soma das linhas por construção.
   - `totalRecebido(secoes): number`: soma dos `subtotal`.
   - `pendencias(reservas): { linhas: LinhaPendencia[]; total: number }`: `filterByStatus(…, "nao-pagos")`, ordenado por nome (mesmo desempate por id). Linha `{ chave: reservaId, nome, telefone: r.contact, aPagar: r.aPagar, chegou: r.checkedInAt !== null }`. `total` é a soma de `aPagar` das linhas e **não** entra em `totalRecebido` (N3).
   - `resumoFundo(evento, reservas): ResumoFundo`: `{ inicial: number | null, final: number | null, incluiInicial, somaDinheiroCents, diferenca: ResultadoDiferenca }`. Aqui `null` quer dizer "não contado" (BR-ALM-CXA-013) e nunca vira 0. `diferenca` sai de `calcularDiferenca` sem alteração.
   - `rotuloDiferenca(resumo): { texto: string; estado: "confere" | "atencao" }`: o texto já completo para exibir, no vocabulário do item 3. Com `completo = false` sai "não contado" (fundo inicial ou final, conforme a flag e a contagem que falta, como em `FundoCaixaPanel` L343–351) e nunca "$0.00".
   - `nome` vem de `r.name` como o backend entrega, já com o placeholder quando a Pessoa não resolve. Placeholder começa com "(" e por isso cai no topo da ordem alfabética. É aceitável e até ajuda a conferência.

5. **Página (orquestração e apresentação apenas).**
   - **Seleção de evento.** No `onMount`, a página busca `listEventos`. O evento inicial é: o `?evento=<id>` da URL se existir e casar com um evento; senão `eventoPadrao(eventos, todayTorontoISO())`. Se o `?evento` não casa, a página mostra "Evento não encontrado. Escolha um evento no seletor." sem erro. Se não há evento padrão, mostra "Escolha um evento no seletor." (Analyst: abrir sem evento e sem erro). Com zero eventos, mostra "Nenhum evento cadastrado."
   - **Seletor**: `<select>` nativo, um `<option>` por evento em ordem `date desc`, com rótulo `formatDateBR(date)`. O `onchange` (handler de evento, não `$:`/`$effect`) atualiza o estado, chama `replaceState(\`?evento=${encodeURIComponent(id)}\`, {})` de `$app/navigation` (shallow routing do SvelteKit 2, sem navegação e sem recarregar) e carrega as reservas. A URL guarda a escolha num reload. Como `replaceState` roda em handler de evento, não precisa de `if (browser)`. Nenhum `goto` reativo é introduzido.
     - **Opção-placeholder obrigatória (R1-B1).** O primeiro `<option>` é `<option value="" disabled>Escolha um evento</option>`, e o `<select>` reflete o estado (`value={eventoId ?? ""}`, ou `selected` por opção). Sem isso, quando não há evento selecionado (nenhum evento ≤ hoje, ou `?evento` desconhecido) o navegador exibe o **primeiro** evento como se estivesse escolhido, e escolher justamente esse evento não dispara `change`: o voluntário não consegue abrir o evento mais recente. Com evento selecionado, o placeholder continua na lista, desabilitado.
     - **`replaceState` não atualiza `page.url` (R1-W1, verificado em `@sveltejs/kit` 2.61.1, `client.js` `replaceState`: só `page.state` e `history` mudam).** Logo o `?evento` é lido **uma vez**, no `onMount` (de `page.url` ou `location.search`), e daí em diante a fonte da verdade é o estado local `eventoId`. O **Atualizar** re-busca `listEventos` + `listReservas(eventoId)` do evento **em estado**; nunca re-deriva o evento de `page.url`/`$page.url` (que ainda teria o `?evento` original da carga, e reverteria a escolha). Se, ao Atualizar, o `eventoId` não estiver mais na lista, a página cai na mensagem "Evento não encontrado. Escolha um evento no seletor."
   - **Corrida de respostas.** Trocas rápidas no seletor (ou Atualizar no meio de uma troca) não podem deixar a resposta de um evento antigo sobrescrever a do atual. Um contador de requisição (`let seq = 0`) descarta respostas obsoletas; vale para a troca de seletor **e** para o Atualizar.
   - **Cabeçalho**: título "Relatório financeiro", data do evento `formatDateBR`, "Gerado em dd/MM/yyyy HH:mm". O horário é capturado quando as reservas chegam (Toronto, 24h) com o helper novo `formatDateTimeBR(date: Date)` em `$lib/format.ts`.
   - **Corpo**: três `<section>` (Dinheiro, Square, E-transfer) mais as seções Fundo de caixa e Pendências, cada uma com `aria-labelledby` apontando para o próprio heading (`<h2>`), para que o e2e localize por `getByRole("region", { name })` e as asserções fiquem escopadas por seção (R1-W3: "Ana" aparece em Dinheiro e Square mas **não** em Pendências; uma asserção sem escopo não distingue). Cada seção de forma tem uma `<table>` Nome · Valor · Forma · ✓. Seção vazia mostra uma linha "nenhum pagamento" e subtotal `$0.00`. O bloco de fundo de caixa fica **acima** da tabela de Dinheiro (fundo inicial, fundo final, Σ dinheiro, Diferença). **Estrutura fixada (R2-W1):** o bloco é um `<section>` próprio (`aria-labelledby` no seu `<h3>` "Fundo de caixa") **aninhado** no topo da `<section>` Dinheiro, como o Analyst pede ("no topo da seção Dinheiro"). Consequência para o e2e: a region Dinheiro contém também os valores do fundo (Σ dinheiro = subtotal Dinheiro por invariante), então asserção de valor dentro dela nunca é `getByText("$35.00")` solto (strict mode: 2 matches); usa a linha (`getByRole("row", …)`) ou o elemento do subtotal. Cada seção termina com a linha "Subtotal Dinheiro: $X (N pagamentos)", com plural correto em pt-BR: "0 pagamentos", "1 pagamento", "2 pagamentos" (R2-N1). Depois das três seções vem "Total geral recebido". No fim, a seção **Pendências** com `<table>` Nome · Telefone · A pagar · Chegou? (Sim/Não) · ✓, ou "nenhuma pendência", e "Total pendente" à parte.
   - **✓**: célula vazia de largura fixa numa tabela com borda, que no papel vira a caixa em branco (Q4). Não é input nem estado.
   - **Valores**: `formatCAD` (`$25.00`, BR-ALM-CXA-017), alinhados à direita com `font-variant-numeric: tabular-nums`.
   - **Toolbar** (Atualizar · Imprimir · Fechar) e seletor dentro de um contêiner `.tela-only`, que recebe `display: none` em `@media print`. Também em `@media print`: bordas `#000`, `break-inside: avoid` nas linhas e no bloco de fundo, `thead` repetindo por página (default de `table-header-group`). O estado da Diferença usa só peso/borda além do texto com símbolo, sem depender de cor. **Texto preto em papel (R1-W5):** em `@media print`, o contêiner do relatório força `color: #000; background: #fff`. Sem isso, com o tema escuro ativo (`color-scheme: light dark` em `global.css`), o texto sai com o token claro do tema escuro e o navegador não imprime o fundo: números quase invisíveis no papel. Hex literal **só** dentro de `@media print` é o mesmo precedente das bordas `#000` da folha de takeout, e não conflita com `.claude/anti-patterns/css-theming.md` (que trata de superfícies em tela).
   - **Erro** de carga: "Não foi possível carregar o relatório. Tente Atualizar." (pt-BR, igual à folha).
   - `<title>` via `tituloAba("Relatório financeiro")` (AD-074).
   - Mobile: a página não é otimizada, mas não pode quebrar. As tabelas ficam num wrapper com `overflow-x: auto` só em tela.

6. **Pontos de entrada (Q8).** Ambos são âncoras `<a target="_blank" rel="noopener">` (convenção do grupo `(print)`, sem `goto`):
   - Card no hub `(app)/almoco/+page.svelte`: `{ href: "/almoco/relatorio-financeiro", label: "Relatório financeiro", icon: "receipt_long", description: "Confira os pagamentos de um evento", newTab: true }`, logo depois do card da folha de takeout. Material Symbols é self-hosted completo (AD-075), então `receipt_long` está disponível.
   - Link no `PageHeader` do Caixa, ao lado do "Folha de takeout", reusando a classe `.folha-link`, com ícone `receipt_long` e texto "Relatório financeiro". O link vai **sem** `?evento`: no dia do evento, o padrão (mais recente ≤ hoje) é o próprio evento do Caixa. Dias depois, o Caixa já mostra o próximo evento e a conferência quer o anterior, que é justamente o padrão.

7. **Regras de negócio.** O Delta pede o registro em `docs/business-rules/almoco-fraterno/caixa.md`, seção nova "Relatório Financeiro". O próximo número livre é **BR-ALM-CXA-019** (grep em `docs/` e `specs/`: 019+ não usados). Regras propostas:
   - 019: folha imprimível por evento, com seletor e padrão de evento (Q1)
   - 020: seções por forma, uma linha por pagamento, colunas, ordem, subtotais e total geral (Q2/Q4/Q9)
   - 021: bloco de fundo de caixa que só exibe 015/018 (Q3)
   - 022: pendências (Q6/N1–N3)
   - 023: cabeçalho com horário de geração, impressão sem navegação, identidade ausente sem perda de valor

**Encaixe na arquitetura.** Segue o padrão já estabelecido pela folha de takeout: grupo `(print)` (AD-034), lógica pura em `src/lib/` com teste Vitest, consumo de `api.listReservas` com identidade resolvida no backend (P11) e âncora em nova aba. Não há mutação, então AD-002 (audit) não se aplica. Também não há SSR (AD-005).

## Contrato de API

**Nenhum endpoint novo nem alterado.** O relatório consome dois endpoints existentes, sem mudar o contrato:

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| GET | `/api/v1/almoco/eventos` | — | `200 Evento[]` (date desc; inclui `fundoCaixaInicial`/`fundoCaixaFinal`/`fundoFinalIncluiInicial`) · `403` sem papel | Bearer (middleware `RequirePrincipal`) | qualquer `roles.almoco` |
| GET | `/api/v1/almoco/eventos/{id}/reservas` | — | `200 Reserva[]` (com `aPagar`, `name`, `contact` resolvidos; `payments[]`; `checkedInAt`) · `404 "evento não encontrado"` · `403` | Bearer | qualquer `roles.almoco` |

Os dois validam o papel (`requireAlmoco`) antes de qualquer I/O, o que já atende a regra do Analyst. O backend fica intocado e por isso não há plano de teste de handler ou service.

**Alternativa descartada: endpoint agregado `GET …/relatorio-financeiro`.** Ele concentraria o cálculo no Go, mas criaria uma terceira cópia de Σ dinheiro e Diferença: hoje `calcularDiferenca` existe só em TS e o Go tem apenas `ContaDenominacoes.Total()`. Isso contraria "uma fonte da verdade por número", porque a Diferença do Caixa é calculada no SPA. Reusar as funções TS que o Caixa usa é o que garante o valor idêntico.

## Modelo de dados Firestore

Sem mudança no schema. Sem índice novo: `ListEventos` usa `OrderBy("date")` de campo único e `ListReservas` lê a subcoleção inteira. Sem mudança em `firestore.rules`, porque o SPA não lê o Firestore direto nesta página, só via API.

## Smoke end-to-end (Playwright)

**Aplica?** Sim. A feature cria rota nova no SPA (grupo `(print)`), herda um guard de papel e adiciona dois pontos de entrada de navegação (hub e Caixa).

Arquivo: `frontend/e2e/relatorio-financeiro.test.ts`, copiando a estrutura de `folha-takeout.test.ts`: `base` para sem-auth, `test` com fixture `role`, seed por REST no Firestore emulator com `Bearer owner`, `clearAllEventos` em `beforeAll`/`afterAll`, `seedPessoa` de `global-setup.ts`. O Playwright roda com `workers: 1`, `fullyParallel: false`, então limpar todos os eventos é seguro.

- **Matriz de acesso por role** (users de `frontend/e2e/users.ts`):

  | Rota | sem auth | `roles = {}` (sem-role) | `gestao: admin` + `almoco` (gestao) | `almoco: voluntario` (almoco) | `atendimento: atendente` (atendente) |
  |------|----------|--------------------------|--------------------------------------|-------------------------------|--------------------------------------|
  | `/almoco/relatorio-financeiro` | redireciona `/login?redirect=…` | sai da rota (guard → `/`) | acessa | acessa (happy-path) | sai da rota |

- **Happy-path crítico** (logado como `almoco`). Seed:
  - Evento **passado** `e2e-relfin-passado`, com data = hoje − 3 dias (margem de fuso), `precoAdulto` 2500, `fundoFinalIncluiInicial: false`, `fundoCaixaInicial: null`, `fundoCaixaFinal` = 2 × $20 (4000).
  - Evento **futuro** `e2e-relfin-futuro`, com data = hoje + 7, sem reservas.
  - Pessoa A `"Ana Relfin E2E"` com reserva `adulto×2` (5000), pagamentos `dinheiro 2500`, `dinheiro 1000`, `square 1500` (A pagar 0) e `checkedInAt` preenchido.
  - Pessoa B `"Bruno Relfin E2E"` (telefone `+15145550177`) com reserva `adulto×1` (2500), sem pagamentos e sem check-in.
  - Pessoa C `"Carla Relfin E2E"` (telefone `+15145550178`) com reserva `adulto×1` (2500), pagamento `square 1000` (A pagar 1500) e `checkedInAt` preenchido (R2-W2: cobre de ponta a ponta o edge case "paga parcialmente → aparece na seção da forma **e** nas pendências" e o "Chegou?" = "Sim", que sem ela só existiria no Vitest).
  - Ids das Pessoas seguem a regra de `global-setup.ts` (nunca o prefixo `pessoa-`): `e2e-pessoa-relfin-ana`, `e2e-pessoa-relfin-bruno`, `e2e-pessoa-relfin-carla` (R2-N2).

  Asserções (todas as de conteúdo escopadas pela `region` da seção — `page.getByRole("region", { name: "Dinheiro" })` etc. —, R1-W3; valores por linha, nunca `getByText("$X")` solto na region, R2-W1):
  1. Abre `/almoco/relatorio-financeiro` sem `?evento`, e o seletor vem no evento **passado** (padrão Q1, não o futuro). Heading "Relatório financeiro" visível. Há texto "Gerado em". Sem AppBar (`button "Sair"` com count 0).
  2. Seção Dinheiro: 2 linhas "Ana Relfin E2E" ($25.00 e $10.00, Forma "Dinheiro") e subtotal `$35.00` com "2 pagamentos". Square: linhas de Ana (`$15.00`) e Carla (`$10.00`), subtotal `$25.00` com "2 pagamentos". E-transfer: "nenhum pagamento", `$0.00` e "0 pagamentos". Total geral recebido `$60.00`.
  3. Fundo de caixa (region aninhada): inicial "não contado", final `$40.00`, Σ dinheiro `$35.00`, Diferença contendo "Sobra" e `$5.00`.
  4. Pendências: exatamente 2 linhas, Bruno antes de Carla (ordem alfabética): Bruno com `+15145550177`, `$25.00` e "Não"; Carla com `+15145550178`, `$15.00` e "Sim". Ana **não** aparece. Total pendente `$40.00` (e o total geral recebido continua `$60.00`, sem somar o pendente).
  5. Ao trocar o seletor para o evento futuro, as três seções ficam com "nenhum pagamento", a seção de pendências mostra "nenhuma pendência" e a URL contém `?evento=e2e-relfin-futuro`.
  5b. (R1-W1) Em seguida, clicar **Atualizar**: o seletor continua no evento **futuro** (não volta para o passado) e a seção de pendências continua com "nenhuma pendência". Trava a regressão de re-derivar o evento de `page.url`, que o `replaceState` não atualiza.
  6. `page.emulateMedia({ media: "print" })`: o botão "Imprimir" e o seletor ficam ocultos (`toBeHidden`).
- **Pontos de entrada** (logado como `almoco`): no hub `/almoco`, o link "Relatório financeiro" tem `href="/almoco/relatorio-financeiro"` e `target="_blank"`. Em `/almoco/caixa`, o link "Relatório financeiro" tem o mesmo `href`/`target`. O link do Caixa fica no `PageHeader`, renderizado mesmo sem evento.
- **Seed novo?** Nenhum role novo, porque reusa `sem-role`, `almoco`, `gestao` e `atendente`. Os docs (2 eventos, 3 pessoas, 3 reservas) são semeados localmente no próprio arquivo de teste, sem tocar em `global-setup.ts`/`users.ts`.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/lib/relatorioFinanceiro.ts` | Lógica pura: `eventoPadrao`, `FORMAS`, `ROTULO_FORMA`, `secoesPagamento`, `totalRecebido`, `pendencias`, `resumoFundo`, `rotuloDiferenca` e tipos (`SecaoPagamento`, `LinhaPagamento`, `LinhaPendencia`, `ResumoFundo`) |
| `frontend/src/lib/relatorioFinanceiro.test.ts` | Vitest de todas as funções acima, incluindo os edge cases do Analyst e o invariante subtotal Dinheiro === Σ dinheiro |
| `frontend/src/routes/(print)/almoco/relatorio-financeiro/+page.svelte` | A folha: seletor, toolbar, cabeçalho, seções, fundo de caixa, pendências e CSS de impressão |
| `frontend/e2e/relatorio-financeiro.test.ts` | Smoke Playwright: matriz de acesso, happy-path e pontos de entrada |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `frontend/src/lib/format.ts` | Novo `formatDateTimeBR(d: Date): string`, que devolve `dd/MM/yyyy HH:mm` em `America/Toronto`, 24h. Monta a string a partir de `formatToParts` com `hourCycle: "h23"` (R1-W2): `hour12: false` sozinho pode render meia-noite como `24:05` em alguns motores ICU, e o `format()` de `pt-BR` insere `", "` entre data e hora |
| `frontend/src/lib/format.test.ts` | Testes de `formatDateTimeBR` (instante fixo UTC → hora de Toronto, incluindo um caso perto da virada do dia e um logo depois da meia-noite de Toronto, que tem que sair `00:MM`) |
| `frontend/src/routes/(app)/almoco/+page.svelte` | Card "Relatório financeiro" (`newTab: true`) depois do card da folha de takeout |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | Âncora "Relatório financeiro" ao lado de "Folha de takeout" no `PageHeader` (reusa `.folha-link`) |
| `docs/business-rules/almoco-fraterno/caixa.md` | Seção nova "Relatório Financeiro" com BR-ALM-CXA-019..023 (ver Abordagem §7) |
| `docs/business-rules/README.md` | Linha da tabela de `caixa.md` (hoje "Fundo de caixa, folha de takeout, tabela do caixa") ganha "relatório financeiro" (R1-N3) |
| `docs/user-personas.md` | Persona 5 (Caixa da Feijoada), *Principais tarefas*: acrescentar "Conferir os pagamentos do evento no relatório financeiro impresso (dinheiro no dia; Square e e-transfer na semana) e ver quem ainda deve" (R1-N3) |
| `.claude/conventions/frontend-svelte.md` | §1, nota do grupo `(print)`: segundo uso (relatório financeiro) e primeiro uso de shallow routing no repo, com a armadilha de `replaceState` não atualizar `page.url` (R1-N4) |

## Dependências entre passos

- `relatorioFinanceiro.ts` depende de `format.ts` só se usar `formatDateTimeBR`. A decisão é que **não** usa: a página formata o horário. Então os dois são independentes.
- O teste de `relatorioFinanceiro` depende do módulo.
- A página depende de `relatorioFinanceiro.ts` e de `formatDateTimeBR` em `format.ts`.
- Card do hub e link do Caixa dependem da página existir, para o link não ficar quebrado num commit intermediário.
- O smoke e2e depende da página e dos dois pontos de entrada.
- O doc de regras de negócio não depende de nada, mas deve refletir o comportamento final. Fica por último para absorver qualquer ajuste feito no código.

## Paralelização

- `format.ts` + `format.test.ts` e `relatorioFinanceiro.ts` + `relatorioFinanceiro.test.ts` são independentes e podem rodar em paralelo, porque não compartilham arquivo.
- Card do hub e link do Caixa são arquivos distintos e podem ser paralelos entre si depois da página.
- `caixa.md` pode rodar em paralelo com qualquer passo de frontend.
- File locks: `format.ts` é tocado por um único passo. A página é tocada por um único passo. Nenhum par de passos paralelos compartilha arquivo. Com um só coder, a execução sequencial na ordem de `tasks.md` é o caminho padrão.

## Riscos e questões em aberto

Para o Critic escrutinar:

- **R1: A pagar do backend vs espelho TS do Caixa.** O Caixa mostra `computeAPagarReserva` (TS) e o relatório mostra `aPagar` (Go). Hoje as duas implementações são idênticas, mas uma divergência futura faria o relatório e o Caixa mostrarem números diferentes. A escolha pelo Go segue o próprio `apagar.ts` ("backend prevalece"). Alternativa: recalcular com `computeAPagarReserva` para ficar idêntico à tela do Caixa mesmo se divergir. **Decidido pela Liz (2026-10-12): vem do backend, como no plano.** Critic R1 (R1-N2): conferido que `aPagar()` (`reserva_service.go:206`) e `computeAPagarReserva` (`apagar.ts`) têm a mesma fórmula hoje; um teste Vitest "cruzando" as duas não é planejado, porque no Vitest o `aPagar` do Go só existiria como valor de fixture escrito à mão, e o teste não detectaria divergência real.
- **R2: Σ dinheiro do Caixa vem do snapshot, a do relatório vem da API.** O conjunto de documentos é o mesmo (subcoleção inteira, sem filtro). A diferença só aparece em janela de concorrência, o que o horário "Gerado em" já explicita (edge case "pagamento editado depois de impresso").
- **R3: `replaceState` (shallow routing).** Requer SvelteKit ≥ 2.0 (o projeto usa `^2.5.7`) e só pode ser chamado depois do router montar (handler de `onchange`, nunca no `onMount` síncrono nem em SSR/build). Se der problema, o fallback é manter o evento só em estado local, perdendo a persistência no reload, que não é requisito do Analyst. **Critic R1:** versão instalada `@sveltejs/kit` 2.61.1; `replaceState` em DEV lança "before router is initialized" se chamado cedo, e em qualquer modo **não** atualiza `page.url` (R1-W1, tratado no §5). Lint: `svelte/no-navigation-without-resolve` está desligado em `eslint.config.js`, então `replaceState` com string relativa não quebra `just lint`.
- **R4: placeholder no topo da ordem alfabética.** `"(pessoa não encontrada)"` ordena antes de "A". É aceitável, mas vale confirmar que não confunde quem confere. **Critic R1 (R1-N1):** confirmado com `localeCompare(…, "pt-BR")` (ICU do Node): `["(pessoa não encontrada)", "Álvaro", "Ana", "bruno", "Zé"]`. O Analyst manda a linha aparecer "assim mesmo, com o placeholder" e não fixa posição; o topo deixa o caso anômalo visível para quem confere. Fica como está, travado por teste em `relatorioFinanceiro.test.ts`.
- **R5: impressão longa.** Um evento com muitas reservas gera várias páginas. `thead` repete e `break-inside: avoid` evita linha cortada, mas a quebra entre seções não é forçada. Ficou fora de propósito para economizar papel.
- **R6: `eventoPadrao` usa `todayTorontoISO()` do navegador.** É o mesmo critério do Caixa e da folha de takeout (que usam `>=` hoje). O relatório usa `<=` hoje, e no dia do evento os dois coincidem.
- **R7: e2e e fuso.** A data do evento passado é hoje − 3 dias, calculada no runner, para não depender da virada de dia entre o fuso local e o de Toronto.
- **Sem questão em aberto para a Liz.** Todas as decisões de produto já estão no Analyst. As escolhas acima são técnicas.

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente: frontend-only, mesmo molde da folha de takeout (AD-034, P11). Sem backend novo, por isso o padrão handler/service/types não se aplica
- [x] Contrato de API definido: nenhum endpoint novo, dois GET existentes documentados
- [x] Mudança de Firestore identificada: nenhuma (schema, índices e rules)
- [x] Auth + checagem de role antes de I/O: `requireAlmoco` já nos dois GET, e guard `(print)` na rota
- [x] Mutação com audit: não se aplica (só leitura)
- [x] CORS: sem mudança de origin
- [x] Plano de teste: Vitest do módulo puro e de `format.ts`. Sem service/handler novo. Smoke e2e
- [x] Smoke e2e decidido: aplica, com escopo fixado
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Paralelização e file locks declarados
- [x] Frontend: sem `goto` reativo novo (entradas via âncora, seletor via handler + `replaceState`). Guards herdados do `(print)`, que já têm `if (browser)`. Sem store nova
- [x] pt-BR em todas as strings de UI (sem erro de API novo)
