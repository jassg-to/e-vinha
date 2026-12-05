# Eval Report: Lançamento do Almoço: correções do pico e do caixa

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Código da Fase 4 avaliado sem commit (`git diff HEAD`, 2026-12-04).
> **Re-avaliação após a rodada de correção 1 (2026-12-04)**: sensores re-rodados; E1, E2 e E4 verificados nos arquivos reais. Resultados da rodada 1 de avaliação preservados no histórico (Triagem / Escolhidos).

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (go vet) | ✅ 0 erros |
| Backend tests **sob emulador** (stack viva reusada, `EVINHA_REQUIRE_EMULATOR=1`, `-count=1 -p 1 -v`) | ✅ 1509 `--- PASS`, 0 SKIP, 0 FAIL |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ 435 PASS, 0 SKIP |
| Backend coverage (pacotes tocados) | ✅ almoco 84.0%, importacao 84.4%, pessoasmerge 86.6% |
| Frontend lint (prettier + eslint) | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros / 0 warnings |
| Frontend build | ✅ limpo |
| Frontend tests (vitest) | ✅ 1037 passaram (82 arquivos; +4 de `textoSemPessoaEscolhida`) |
| E2E Playwright (`just e2e`, sob `just all`) | ✅ 225/225, inclui `lancamento-almoco.test.ts` (submit de mutação) |
| Firestore rules (carregam no emulator) | ✅ emulador subiu com `firestore.rules` (regra `compras`) sem erro de compilação |

Re-seed do `adm@in`: o `just e2e` rodou por último e o `globalSetup` re-semeou os users (incluindo `adm@in`).

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Arquivos do Architect existem e implementam D1..D10. Único desvio (teste de `writeServiceError` em `handler_estouros_internal_test.go`) já registrado em AD-080. |
| COMPORTAMENTO | ✅ | Os 8 itens do Analyst estão no código. |
| EDGE CASES | ✅ | Tabela a..n coberta em `lancamento_integration_test.go` e libs puras (E1 fechado na re-avaliação). |
| TESTS | ✅ | Backend completo. Guardas "digitou sem escolher pessoa" agora via predicado puro `textoSemPessoaEscolhida` com 4 casos Vitest (E1 fechado). |
| PADRÕES | ✅ | Permissão antes de I/O, ator via `pr`, mutação + audit na mesma tx, pt-BR, sem JS SDK novo além de `onSnapshot`. |
| SEGURANÇA | ✅ | Rotas de compras sob `RequirePrincipal`, body validado pré-I/O, rule `compras` com `write: false`. |
| CONFIG | ✅ | Nenhuma env var nova (D10). |
| NO EXTRAS | ✅ | Nada fora do spec. |
| E2E | ✅ | Smoke de mutação existe, idempotente, role semeado; testes 3 e 9 agora asserem o resultado (E2 fechado); testes 5 e 8 aceitos. |

## Findings

- **E1 (TESTS/EDGE):** guardas "digitou sem escolher pessoa" sem nenhum teste: `frontend/src/routes/(app)/almoco/caixa/+page.svelte` (~1011-1021, snackbar "Escolha a pessoa na lista ou apague o que foi digitado...") e `.../dividir/+page.svelte` (~276-290). `grep "Escolha a pessoa"` só acha o código. O Architect §Smoke previa o caso em `vinculo-obrigatorio-almoco.test.ts` (Passo 58), arquivo não alterado. Proteção contra anônimo por engano (Critic R2-W1): regressão seria silenciosa.
- **E2 (E2E):** `frontend/e2e/lancamento-almoco.test.ts`: teste 3 (~272-292) só espera o snackbar "Reserva atualizada.", sem conferir o item acrescentado na linha; teste 9 (~395-425), primeiro caso, só `toHaveURL(/reservas/)`, sem conferir a reserva na lista nem a ausência de confirmação; teste 5 sem reload para provar persistência (card some por filtro local após o `await`); teste 8 é leitura pura (conforme o Architect).
- **E3 (NOTE):** `caixa-tabela.test.ts` não ajustado (Passo 58); cobertura migrou para o teste 1 do arquivo novo; sem e2e com 6+ itens quebrando linha (só Vitest em `caixaTable.test.ts`).
- **E4 (NOTE):** `lancamento-almoco.test.ts:~354` parâmetro `browser` descartado com `void browser;` (resto morto no teste 7); seletor `.dia-grid` `.nth(1)` frágil a reordenação de seções da Cozinha.
- **E5 (NOTE):** index parcial (`MM`) em `backend/internal/almoco/service.go`, `frontend/src/lib/split.ts`, `reservaCard.test.ts`, `remocaoReserva.test.ts`, `tasks.md`, `status.json`: commitar só o index deixa mudanças de fora.

## Re-avaliação (rodada de correção 1)

Sensores re-rodados em 2026-12-04 sob a stack viva (`just all` reusada, nada derrubado): vet limpo; backend sob emulador `EVINHA_REQUIRE_EMULATOR=1 -count=1 -p 1 -v` 1509 PASS / 0 SKIP / 0 FAIL, 435 `TestIntegration_*` PASS, 0 SKIP; coverage almoco 84.0%, importacao 84.4%, pessoasmerge 86.6%; lint, svelte-check (0/0) e build limpos; vitest 1037 passaram; e2e 225/225; `just e2e` rodou por último e o `globalSetup` re-semeou `adm@in`. Diffs da correção triviais, verificados diretamente (sem revisor fork).

| ID | Verificação nos arquivos reais | Estado |
|----|--------------------------------|--------|
| E1 | `frontend/src/lib/vinculo.ts:50-62` exporta `textoSemPessoaEscolhida(pessoaId, nome, contato)` = `pessoaId === "" && (nome.trim() !== "" || contato.trim() !== "")`. Usada em `almoco/caixa/+page.svelte:1018` (walk-in) e em `dividir/+page.svelte:279-280` (lados esquerdo e direito, só se `anonima`). `vinculo.test.ts:26-43` cobre nome, contato (telefone, @usuário), vazio/só espaços, pessoa escolhida. | fechado |
| E2 | `lancamento-almoco.test.ts` teste 3 asserta `1× simples (adulto)` na linha "Edita E2E" após o snackbar; teste 9 (1º caso) asserta `Forçar mesmo assim` com `toHaveCount(0)`, faz `reload` e asserta a reserva "Dia Livre E2E" em `li.item`. Passam no e2e. | fechado |
| E4 | Nenhum `void browser`/parâmetro `browser` restante (grep); o teste 7 usa `h2.secao-titulo` "Falta servir" + `+ .dia-grid`, e o markup real da Cozinha (`cozinha/+page.svelte` ~456-458) tem exatamente essa sequência. | fechado |
| E3 | aceito (motivo na Triagem) | aceito |
| E5 | aceito (motivo na Triagem); index parcial segue: ver handoff | aceito |

Nota: guardas do E1 seguem sem teste de componente/e2e (só o predicado puro tem Vitest); aceito, o predicado é a lógica inteira e a chamada é uma linha em cada página.

## Triagem

| ID | Critério | Finding | Decisão |
|----|----------|---------|---------|
| E1 | TESTS/EDGE | Guardas anti-anônimo por engano sem teste | corrigir (extrair predicado puro + Vitest, ou caso no e2e) |
| E2 | E2E | Testes 3 e 9 sem asserção de persistência/resultado | corrigir (testes 3 e 9). Teste 5 aceito: o filtro roda depois do `await api.deleteReserva`, e o backend já prova a remoção em integration. Teste 8 aceito: leitura pura por spec |
| E3 | TESTS | `caixa-tabela.test.ts` não ajustado; sem e2e com 6+ itens | aceitar — coberto em Vitest (`caixaTable.test.ts`) e teste 1 do arquivo novo; baixo risco |
| E4 | PADRÕES | `void browser;` morto, seletor frágil | corrigir (junto com E2, trivial) |
| E5 | processo | Index parcial | aceitar — informativo; avaliado sobre `git diff HEAD`; Liz deve usar `git add -A` antes de commitar |

## Escolhidos para a rodada de correção (rodada 1)

1. **E1:** cobrir as guardas "texto no picker sem pessoa" do Caixa e da divisão (predicado puro em `lib/` + Vitest, ou caso e2e em `vinculo-obrigatorio-almoco.test.ts`).
2. **E2:** em `lancamento-almoco.test.ts`, teste 3 asserir o item "simples" na linha após editar; teste 9 (1º caso) asserir a reserva na lista e nenhuma confirmação antes do redirect.
3. **E4:** remover `void browser;`/parâmetro morto no teste 7 e tornar o seletor `.dia-grid` robusto.

## Veredito

Re-avaliação após a rodada de correção 1 (total de rodadas de correção: 1).

- [x] **PASS** — todos os critérios ✅; E1, E2 e E4 corrigidos e verificados; E3 e E5 aceitos com motivo registrado. Pronto para arquivar (git deferido, ver handoff).
- [ ] **PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados
- [ ] **FAIL**

Histórico: avaliação inicial foi PARTIAL PASS com itens a corrigir (E1, E2, E4).
