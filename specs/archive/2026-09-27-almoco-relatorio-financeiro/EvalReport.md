# Eval Report: Relatório financeiro do Almoço

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador (commit `d0d7c90`), em 2026-10-12.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco. Revisão semântica feita por um revisor sonnet fresco (fork via main, modo operator); a triagem é do avaliador.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (go vet) | N/A: feature frontend-only, `git show --stat d0d7c90` não toca `backend/` |
| Backend tests sob emulador | N/A (idem) |
| Integration tests (`TestIntegration_*`) | N/A (idem) |
| Backend coverage | N/A (idem) |
| Frontend lint (`npm run lint` = prettier + eslint em `frontend/`) | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros, 0 warnings (654 arquivos) |
| Frontend build | ✅ limpo |
| Frontend tests (vitest, com coverage) | ✅ 750 passaram (62 arquivos; 25 em `relatorioFinanceiro.test.ts`). Coverage `src/lib` 87.46% stmts; `format.ts` 100% |
| E2E Playwright (`just e2e`, stack `just all` viva reusada) | ✅ 172 passaram, incluindo `relatorio-financeiro.test.ts` (matriz, happy-path 1–6 + 5b, pontos de entrada). Feature só-leitura: o "submit" é seletor + Atualizar + asserção dos valores por região |
| Firestore rules | N/A: não alteradas |
| Prettier nos `.md` alterados (fora do gate do lint) | ⚠️ avisa em `caixa.md`, `frontend-svelte.md`, `README.md`, `user-personas.md`, **mas as versões pré-commit (`d0d7c90~1`) dos quatro também avisam**: pré-existente, não introduzido por esta feature |

Stack `just all` encontrada de pé (emu + api + dev) e reusada, sem derrubar. O `globalSetup` do `just e2e` re-semeou os users, `adm@in` incluído. Os eventos `e2e-relfin-*` são limpos pelo próprio teste.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos do Architect existem. R1-B1 (placeholder `disabled` + `value={evento?.id ?? ""}`), R1-W1 (`?evento` lido uma vez; Atualizar usa o estado), `seq` contra corrida, `aria-labelledby` por seção, Fundo de caixa aninhado em Dinheiro, plural pt-BR, CSS print `#000/#fff`, `tituloAba`, `formatToParts` + `h23` |
| COMPORTAMENTO | ✅ | Todos os itens de "Comportamento" do Analyst estão no código |
| EDGE CASES | ⚠️ | Edge cases de dados cobertos (Vitest/e2e). Os estados de seleção da página não têm teste (E1), e `?evento=` vazio não cai no evento padrão (E2) |
| TESTS | ✅ | Passos 2 e 4 do tasks.md cobertos. O teste com `items: []` e `aPagar` alto prova que o A pagar vem do backend (decisão da Liz) |
| PADRÕES | ✅ | Grupo `(print)`, sem `goto` novo, `replaceState` só em handler, sem store/onSnapshot, hex só em `@media print` (precedente da folha de takeout) |
| SEGURANÇA | ✅ | Guard `roles.almoco` herdado. Só `listEventos`/`listReservas` (`requireAlmoco`). Sem log de token |
| CONFIG | ✅ | Nenhuma env/config nova |
| NO EXTRAS | ✅ | O revisor apontou `.folha-link + .folha-link { margin-left: 0 }` no Caixa como inócuo, mas não é: `.folha-link` tem `margin-left: auto` (caixa/+page.svelte ~L1327). A regra mantém o 2º link colado ao 1º, suporte de layout do link previsto no spec |
| E2E | ✅ | Matriz, happy-path 1–6 + 5b e entradas conforme o Architect, com locators escopados. As asserções de matriz (`not.toHaveURL`, `/login`) seguem o molde `folha-takeout.test.ts` e o texto do Architect ("sai da rota") |

## Findings

- **E1 (EDGE CASES, ⚠️):** `frontend/src/routes/(print)/almoco/relatorio-financeiro/+page.svelte`. Os ramos "Escolha um evento no seletor." (nenhum evento ≤ hoje) e "Evento não encontrado. Escolha um evento no seletor." (`?evento` desconhecido) não têm teste. Esses são os estados em que a correção do R1-B1, um **Blocker** do Critic, importa: placeholder exibido e escolher o primeiro evento da lista dispara `change`. Hoje essa correção só existe no código. A regressão depende do navegador, então só um e2e a trava.
- **E2 (EDGE CASES, ⚠️):** mesmo arquivo, `onMount` (L106). `new URLSearchParams(...).get("evento")` devolve `""` para `?evento=` vazio, e a página cai em "Evento não encontrado" em vez de aplicar `eventoPadrao`. O Analyst manda abrir no evento padrão quando nenhum foi escolhido. `?evento=` vazio é "nenhum escolhido".
- **E3 (EDGE CASES, ⚠️):** "Nenhum evento cadastrado." e o erro de carga não têm teste.
- **E4 (E2E, ⚠️, revisor):** as asserções de matriz não conferem o destino exato (`/`, `redirect=`), e a 6 não confere cor de impressão.

## Triagem

| ID | Critério | Finding | Decisão |
|----|----------|---------|---------|
| E1 | EDGE CASES | Estados de seleção (sem evento padrão / `?evento` desconhecido) e R1-B1 sem teste | **corrigir** |
| E2 | EDGE CASES | `?evento=` vazio não aplica o evento padrão | **corrigir** |
| E3 | EDGE CASES | "Nenhum evento cadastrado" e erro de carga sem teste | aceitar: são ramos de template triviais. Testar "zero eventos" exigiria limpar todos os eventos no meio da suíte, e o erro exigiria injetar falha de API. O custo não compensa |
| E4 | E2E | Matriz não confere destino exato; print não confere cor | aceitar: segue o molde `folha-takeout.test.ts` e o texto do Architect. Cor de impressão não é observável de forma confiável via `emulateMedia` |
| — | NO EXTRAS | CSS `.folha-link + .folha-link` | não é finding: necessário (ver tabela acima) |
| — | Sensores | Prettier nos 4 `.md` | não é finding: pré-existente (falha igual em `d0d7c90~1`) e fora do gate de lint do frontend |

## Escolhidos para a rodada de correção

Rodada 1 (2026-10-12). O `sdd-codificador` corrige **somente** estes itens:

1. **E1:** em `frontend/e2e/relatorio-financeiro.test.ts`, um teste novo (logado como `almoco`, mesmo molde de seed/cleanup do arquivo) que:
   - semeia **só** um evento futuro;
   - abre `/almoco/relatorio-financeiro` sem `?evento` e vê "Escolha um evento no seletor." com o seletor no placeholder "Escolha um evento";
   - escolhe esse evento, que é a primeira opção real e por isso é o caso do R1-B1, e vê o relatório carregar (heading "Relatório financeiro", URL com `?evento=`);
   - abre `/almoco/relatorio-financeiro?evento=inexistente` e vê "Evento não encontrado. Escolha um evento no seletor.".
2. **E2:** em `+page.svelte`, no `onMount`, tratar `?evento=` vazio como ausente (`get("evento") || null`), para cair no evento padrão. Se der, cobrir no mesmo teste do E1 ou no happy-path.

## Rodada de verificação 1 (2026-10-12, após a correção `048f8fd`)

> Contexto fresco. Verificação restrita aos itens escolhidos (E1, E2) mais os sensores completos. A revisão semântica dos 9 critérios da rodada anterior não foi refeita: o diff da correção toca só `frontend/e2e/relatorio-financeiro.test.ts` (+57 linhas, só teste) e uma linha de `+page.svelte`, lidos por inteiro aqui.

### Sensores

| Check | Resultado |
|-------|-----------|
| Backend (vet, tests, integration, coverage) | N/A: `048f8fd` não toca `backend/` (feature segue frontend-only) |
| Frontend lint (prettier + eslint) | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros, 0 warnings (654 arquivos) |
| Frontend build | ✅ limpo |
| Frontend tests (vitest) | ✅ 750 passaram (62 arquivos) |
| E2E Playwright (`just e2e`, stack `just all` viva reusada, sem derrubar) | ✅ **175 passaram** (172 da rodada anterior + 3 novos: `?evento= vazio`, `sem evento padrão… (R1-B1)`, `?evento desconhecido`) |
| Firestore rules | N/A: não alteradas |

O `globalSetup` do `just e2e` re-semeou os users, `adm@in` incluído. Os eventos `e2e-relfin-*` são limpos pelos `afterAll` dos testes. (O e2e foi rodado duas vezes nesta rodada por engano do avaliador; o segundo run teve a saída descartada e não conta como evidência, mas também re-semeou e limpou.)

### Verificação dos itens

| ID | Verificação | Resultado |
|----|-------------|-----------|
| E1 | Novo `describe("relatorio-financeiro — estados de seleção")` com `role: "almoco"`, `clearAllEventos` + seed de **só** um evento futuro (`dataOffset(7)`), cleanup no `afterAll`. Teste 1: sem `?evento` vê "Escolha um evento no seletor." (`exact`), seletor com valor `""` e `option:checked` = "Escolha um evento"; `selectOption` no único evento (primeira opção real, o caso do R1-B1) faz aparecer o `<h1>` "Relatório financeiro" (só renderizado no ramo com evento, `+page.svelte` L146, então a asserção é discriminante) e a URL ganha `?evento=<id>`. Teste 2: `?evento=inexistente` mostra "Evento não encontrado. Escolha um evento no seletor." com seletor no placeholder | ✅ corrigido, passa |
| E2 | `+page.svelte` L106–107: `get("evento") \|\| null`, então `""` vira ausente e cai em `eventoPadrao`. Coberto pelo teste novo "?evento= vazio é tratado como ausente" no describe do fluxo almoco: o seletor assume `EVENTO_PASSADO` (o padrão) e a região Dinheiro aparece | ✅ corrigido, passa |
| E3 | Aceito na rodada anterior (motivo na Triagem) | ⚠️ aceito, inalterado |
| E4 | Aceito na rodada anterior (motivo na Triagem) | ⚠️ aceito, inalterado |

Decisão da Liz reconfirmada: o A pagar das pendências vem do backend (`r.aPagar`, BR-ALM-CXA-022 / BR-ALM-RSV-009), sem recálculo no front. O código e o teste Vitest de `items: []` com `aPagar` alto seguem coerentes com isso.

### Critérios após a correção

| Critério | Veredito |
|----------|----------|
| CONTRATO | ✅ |
| COMPORTAMENTO | ✅ |
| EDGE CASES | ⚠️ só E3, aceito (E1 e E2 fechados) |
| TESTS | ✅ |
| PADRÕES | ✅ |
| SEGURANÇA | ✅ |
| CONFIG | ✅ |
| NO EXTRAS | ✅ (o diff da correção não adiciona nada além do pedido) |
| E2E | ✅ (E4 aceito como nota do revisor) |

Nada novo a corrigir. Nenhuma decisão aberta.

## Veredito

Rodada de verificação 1 (final):

- [ ] **PASS** — todos os critérios ✅, pronto para arquivar
- [x] **PARTIAL PASS** — E1 e E2 corrigidos e verificados; restam só ⚠️ aceitos com motivo (E3, E4). Arquivado. Sem push: veredito não é PASS completo e o `Analyst.md` não tem seção *Baseline git*
- [ ] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder

Rodada anterior (`9fb508d`): PARTIAL PASS com E1 e E2 a corrigir (rodada de correção 1).
