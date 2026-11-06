# Eval Report: Seletor de evento nas telas do Almoço

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador (commit 8a5d714).
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco. Revisor semântico: fork sonnet fresco (modo operator).
> Rodada de verificação 2 (2026-10-13), após a correção 1 (commit c59e0d2). Ver §Rodada de verificação 2 no fim. As seções abaixo até §Veredito (rodada 1) registram a rodada 1, sem mudança.

## Sensores computacionais (rodada 1)

| Check | Resultado |
|-------|-----------|
| Backend vet (go vet) | n/a: feature só frontend, o commit não toca `backend/` |
| Backend tests sob emulador | n/a (idem) |
| Integration tests | n/a (idem) |
| Backend coverage | n/a (idem) |
| Frontend lint | ✅ prettier + eslint limpos |
| Frontend svelte-check | ✅ 0 erros, 0 warnings (662 arquivos) |
| Frontend build | ✅ limpo |
| Frontend tests (vitest) | ✅ 66 arquivos, 799 passaram. Coverage: `eventoSelecao.ts` 100%, `assinaturaEvento.ts` 100%, `src/lib` 89,6% stmts |
| E2E Playwright (sob `just all`, stack viva reusada) | ✅ `just e2e`: 195 passed, inclusive todo `almoco-seletor-evento.test.ts` (troca, recusa, Descartar do fundo, isolamento ao vivo, F5, Dividir, Cozinha mobile, Folha/print, Reservas/voltar, recuo, lista vazia, falha de carga). O `globalSetup` re-semeou os users, inclusive `adm@in` |
| Firestore rules | n/a: não alteradas |

Notas de sensor:
- O passo 20 pedia `just e2e-ci`. O coder rodou `just e2e` contra a stack de pé (o `e2e-ci` falha com as portas ocupadas, por design). O avaliador repetiu o mesmo: 195 passed. Equivalente para o gate, aceito.
- `prettier --check` acusa `docs/business-rules/almoco-fraterno/caixa.md` e `.claude/conventions/frontend-svelte.md`, mas as versões de `8a5d714~1` já acusavam. É pré-existente e fica fora do `npm run lint` do frontend.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ⚠️ | Todos os arquivos do Architect existem e fazem o descrito, exceto o markup do `FundoCaixaPanel` (E1) |
| COMPORTAMENTO | ✅ | Todos os bullets de "Comportamento" do Analyst estão no código |
| EDGE CASES | ✅ | Todas as linhas da tabela de edge cases têm tratamento |
| TESTS | ⚠️ | Faltam testes das saídas `$bindable` `sujo`/`salvando` do `FundoCaixaPanel` e do `disabled` do Descartar durante o salvamento (E2) |
| PADRÕES | ✅ | `replaceState` só em handler, nenhum `goto` reativo novo, tokens `--m3c-*`, nenhuma store nova |
| SEGURANÇA | ✅ | Guards intactos. Ids da URL validados contra a lista antes de assinar ou buscar. `encodeURIComponent` nos `href` e no `replaceState` |
| CONFIG | ✅ | Nenhuma env var nova |
| NO EXTRAS | ⚠️ | Três acréscimos pequenos (E3, E4, E5), todos aceitos |
| E2E | ✅ | Passos 1–10 + 5b e os três describes extras do Architect §Smoke, idempotente |

## Findings

**E1 (⚠️ CONTRATO) — `frontend/src/lib/components/FundoCaixaPanel.svelte:238–388`: a seção "Fundo Final" ficou aninhada dentro da `.contagem-section` do "Fundo Inicial".** O `</div>` que fechava a seção do Inicial depois do `.secao-footer` sumiu. No lugar, há um `<div class="secao-acoes">` duplicado (linhas 292–293, fechado em 310–311). A contagem de `div` fecha, então svelte-check e build não acusam. Mas `.contagens` (`display:flex; flex-wrap:wrap`) passa a ter um filho só, e o Final aparece empilhado dentro da coluna do Inicial, não mais ao lado. É regressão visual. O Architect §4 diz "Nada mais muda no painel". Os testes localizam por role e label e não pegam o problema. Confirmado pelo avaliador lendo o arquivo.

**E2 (⚠️ TESTS) — `frontend/src/lib/components/FundoCaixaPanel.test.ts`:** não testa as saídas `$bindable` `sujo` e `salvando`, que são o contrato da guarda de troca do Caixa (Q-A1/Q-A2), nem o `disabled` do "Descartar" durante `salvandoInicial || salvandoFinal`. O e2e 5b cobre `sujo` de ponta a ponta. `salvando` não tem cobertura direta em lugar nenhum.

**E3 (⚠️ NO EXTRAS) — ramo `{:else if !evento}` com `MSG_EVENTO_NAO_ENCONTRADO`** em `caixa/+page.svelte` (~1001) e `cozinha/+page.svelte` (~343), fora dos cinco estados do Architect. Na prática é inalcançável, porque `evento` é semeado da lista.

**E4 (⚠️ NO EXTRAS) — `eventos/[id]/reservas/+page.svelte:252`: "Nova reserva" fica oculto no estado `nao-encontrado`.** O Architect §8 não menciona isso.

**E5 (⚠️ NO EXTRAS) — `e2e/almoco-seletor-evento.test.ts:199–216`:** a matriz de acesso também testa `atendente` na Folha e nas Reservas, que o Architect marcou "—".

Observação (sem ID): o e2e passo 6 usa `.snackbar-host` `toHaveCount(0)`, que só funciona porque o host não renderiza sem mensagem. As Pessoas semeadas não são limpas no `afterAll`, mas `seedPessoa` é upsert, então a idempotência se mantém.

## Triagem

| ID | Critério | Finding | Decisão |
|----|----------|---------|---------|
| E1 | CONTRATO | Fundo Final aninhado no Inicial + `.secao-acoes` duplicado | **corrigir**: regressão visual, o markup deve voltar à estrutura original (duas `.contagem-section` irmãs dentro de `.contagens`), com o "Descartar" ao lado do "Salvar" nas duas seções e um wrapper só (ou nenhum) |
| E2 | TESTS | Faltam testes de `sujo`/`salvando` bindable e do `disabled` do Descartar | **corrigir**: teste faltando nunca é decisão. São contratos que a guarda do Caixa usa |
| E3 | NO EXTRAS | Ramo `{:else if !evento}` defensivo | aceitar: inalcançável, mostra a mesma mensagem do estado `nao-encontrado` e não muda o comportamento observável |
| E4 | NO EXTRAS | "Nova reserva" oculto em `nao-encontrado` | aceitar: decorre do próprio estado que o Architect define (não há evento onde criar reserva, e o botão levaria a uma subrota de evento inexistente). Não muda o comportamento prometido |
| E5 | NO EXTRAS | Matriz e2e com cobertura a mais | aceitar: é só teste, cobertura extra e inofensiva |

## Escolhidos para a rodada de correção

Rodada de correção 1 (sdd-codificador, corrigir SOMENTE estes):
1. **E1:** `FundoCaixaPanel.svelte`: restaurar o fechamento da `.contagem-section` do Fundo Inicial logo depois do `.secao-footer` dele, para "Fundo Final" voltar a ser irmão dentro de `.contagens`. Remover o `<div class="secao-acoes">` duplicado. Manter as duas seções simétricas ("Descartar" + "Salvar …" com a mesma estrutura). Conferir com `git show 8a5d714~1:frontend/src/lib/components/FundoCaixaPanel.svelte` que nada mais muda no markup além do botão.
2. **E2:** `FundoCaixaPanel.test.ts`: (a) `sujo` bindable vira `true` ao digitar e volta a `false` depois do "Descartar" (renderizar com um harness ou `bind:` via wrapper de teste); (b) `salvando` bindable fica `true` durante `updateFundoCaixa` pendente (promise controlada) e `false` depois; (c) "Descartar" fica `disabled` enquanto o salvamento está pendente.

Gate da rodada: `just web`, `just test-web` e `just e2e` (sob a stack viva) verdes.

## Veredito (rodada 1)

- [ ] **PASS**
- [x] **PARTIAL PASS com itens a corrigir**: nenhum ❌. E3–E5 foram aceitos, mas E1 e E2 (⚠️) foram triados como "corrigir" e voltam ao Coder. Não arquivar nem fazer push até a reavaliação
- [ ] **FAIL**

---

## Rodada de verificação 2 (2026-10-13, após c59e0d2)

Escopo: conferir E1 e E2 e repetir os sensores. O commit c59e0d2 toca só `FundoCaixaPanel.svelte`, `FundoCaixaPanel.test.ts` e o novo `FundoCaixaPanelHarness.svelte` (só de teste). Verificação semântica feita direto pelo avaliador (contexto fresco), sem fork: o escopo é de três arquivos.

### Sensores computacionais (rodada 2)

| Check | Resultado |
|-------|-----------|
| Backend (vet, tests, integration, coverage) | n/a: feature só frontend |
| Frontend lint | ✅ limpo (`just web`: lint → check → build em cadeia) |
| Frontend svelte-check | ✅ 0 erros |
| Frontend build | ✅ limpo |
| Frontend tests (vitest) | ✅ `just test-web`: 66 arquivos, 802 passaram (799 da rodada 1 + 3 novos) |
| E2E Playwright (sob `just all`, stack viva reusada) | ✅ `just e2e`: 195 passed, inclusive todo `almoco-seletor-evento.test.ts`. O `globalSetup` re-semeou os users, inclusive `adm@in` |
| Firestore rules | n/a: não alteradas |

### E1: resolvido ✅

`git diff 8a5d714~1 HEAD -- FundoCaixaPanel.svelte`: no markup, a única mudança em relação à versão anterior à feature é, em cada seção, o `<Button>` "Salvar …" envolvido por um `<div class="secao-acoes">` com o "Descartar" condicional (`{#if iniHasEdits}` / `{#if finalHasEdits}`, `disabled={salvandoInicial || salvandoFinal}`). As duas seções ficaram simétricas, o `<div class="secao-acoes">` duplicado sumiu e o "Fundo Final" voltou a ser irmão do "Fundo Inicial" dentro de `.contagens`. O resto do diff é o script (`sujo`/`salvando` `$bindable`, dois `$effect`, `descartarInicial`/`descartarFinal`) e a regra CSS `.secao-acoes`, como no Architect §4. Um teste novo (`FundoCaixaPanel — estrutura`) trava a estrutura: dois `.contagens > .contagem-section`, sem aninhamento.

### E2: resolvido ✅

`FundoCaixaPanel.test.ts` ganhou o describe `saídas sujo e salvando`, via `FundoCaixaPanelHarness.svelte`, que faz `bind:sujo`/`bind:salvando` e expõe os valores em `<output data-testid>`:
- (a) `sujo` começa `false`, vira `true` ao digitar e volta a `false` depois do "Descartar";
- (b) com `updateFundoCaixa` pendente numa promise controlada, `salvando` fica `true` e volta a `false` depois de resolver (e `sujo` volta a `false`);
- (c) durante o salvamento pendente, "Descartar" fica `disabled`.

Observação (sem ID, aceita): o harness fica em `src/lib/components/` junto do componente, e não em uma pasta só de testes. Nenhum código da aplicação o importa, então ele não entra no bundle. Não é finding.

### Triagem (rodada 2)

| ID | Finding | Decisão |
|----|---------|---------|
| E1 | Markup do `FundoCaixaPanel` | corrigido em c59e0d2, verificado |
| E2 | Testes de `sujo`/`salvando`/Descartar `disabled` | corrigido em c59e0d2, verificado |
| E3–E5 | NO EXTRAS | aceitos na rodada 1 (motivos acima) |

Nenhum item novo para a rodada de correção.

### Avaliação semântica (consolidada)

| Critério | Veredito |
|----------|----------|
| CONTRATO | ✅ (E1 corrigido) |
| COMPORTAMENTO | ✅ |
| EDGE CASES | ✅ |
| TESTS | ✅ (E2 corrigido) |
| PADRÕES | ✅ |
| SEGURANÇA | ✅ |
| CONFIG | ✅ |
| NO EXTRAS | ⚠️ aceito (E3–E5, motivos na Triagem da rodada 1) |
| E2E | ✅ |

## Veredito (final, rodada 2)

- [ ] **PASS**
- [x] **PARTIAL PASS, todo ⚠️ aceito**: nenhum ❌ e nenhum item a corrigir. E1 e E2 foram corrigidos e verificados. Os únicos ⚠️ que restam (E3–E5, NO EXTRAS) são acréscimos defensivos ou cobertura de teste extra, aceitos com motivo na rodada 1, sem rebaixar nenhum padrão prometido. Arquivar.
- [ ] **FAIL**

Push: sem push, por dois motivos: (1) o veredito não é PASS completo; (2) o *Baseline git* do Analyst registra a `develop` **à frente** de `origin/develop` (8 commits), não em sync. Fica para a Liz.
