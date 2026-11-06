# Eval Report: caixa-checkin-takeout

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Data da avaliação: 2026-10-09. Implementação: commit `c496f55` (2026-09-04). HEAD avaliado: `5a83307` (develop).

## Sensores computacionais

Stack `just all` já estava de pé (emulator 8080/9099, api 5172, vite 5173): reusada, nada derrubado.

| Check | Resultado |
|-------|-----------|
| Backend vet (go vet) | ✅ 0 erros (`just vet`) |
| Backend tests **sob emulador** (stack viva reusada) | ✅ `just cover` verde em todos os pacotes; `internal/almoco` com 298 `--- PASS`, 0 FAIL |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ 0 SKIP em `internal/almoco` (`-v`); inclui `SetCheckin_TakeoutCompleto`, `Checkin_Undo_AuditGravado`, `SplitReserva_CheckInNova_*` |
| Backend coverage (pacote tocado) | ✅ n/a — a feature não toca Go (`git show --stat c496f55 -- backend` vazio); `almoco` 84.0% |
| Frontend lint | ✅ prettier + eslint limpos |
| Frontend svelte-check | ✅ 650 arquivos, 0 erros, 0 warnings |
| Frontend build | ✅ limpo (adapter-static) |
| Frontend tests (vitest) | ✅ 718/718 (61 arquivos); `caixaTable.test.ts` 32, `cozinhaPreparo.test.ts` 14, ambos verdes; coverage `src/lib` 86.62% (≥70); `caixaTable.ts` 100% |
| E2E Playwright (smoke de submit da feature, sob just all) | ✅ `caixa-checkin-takeout.test.ts` HP1/HP2/HP3 verdes; suíte completa 166/166 na 2ª execução (ver nota) |
| Firestore rules (carregam no emulator) | ✅ n/a — `firestore.rules` não alterado pela feature nem desde então; emulador sobe com as regras atuais |

Nota E2E: a 1ª execução completa teve 2 falhas em `atendimento.test.ts` (recepção, "Ninguém marcado para hoje"), módulo sem relação com o caixa. O arquivo isolado passou 18/18 e a suíte completa repetida passou 166/166. Tratado como instabilidade de estado compartilhado do emulador vivo, não como regressão da feature. O `globalSetup` do Playwright rodou em todas as execuções, então `adm@in` ficou re-semeado ao final (L-005).

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Os dois sítios de código e os seis de documentação do Architect existem como descritos. `filterByStatus` = `r.checkedInAt === null`; ramo `{#if dineIn}`, `{@const dineIn}` e import de `hasDineIn` removidos de `caixa/+page.svelte`; `hasDineIn` permanece exportado com JSDoc de "predicado da cozinha / não re-ligar". Arquivo e2e novo criado. |
| COMPORTAMENTO | ✅ | Botão de check-in incondicional em toda linha (`+page.svelte:964-980`), mesmo `onCheckIn`/`emAndamento`/`aria-label`; filtro lista take-out pendente; estado vindo da divisão pelo caixa passa a renderizar `Desfazer check-in` (HP3). Tempo real inalterado (`onSnapshot`). |
| EDGE CASES | ✅ | Reserva só-take-out, mista, vazia (`items: []` coberta em Vitest), take-out já com `checkedInAt` (HP3 + Vitest), ordenação (`sortRows` regressão D6). Walk-in: linha de rascunho intocada por D4; walk-in criado vira linha comum acionável. |
| TESTS | ✅ | Os dois casos que mudam por desenho foram atualizados (`3 → 4`); fixtures novas locais ao `it` (R2-B1 respeitado, `const linhas` compartilhados intactos); `cozinhaPreparo.test.ts` e `cozinhaPreparo.ts` sem diff (sensor R1/Q3). E2E: 3 happy-paths com reserva própria cada, escopo por linha, `seedReserva` parametrizado com `checkedInAt`, `clearAllEventos` copiado localmente. Sem Go novo, corretamente. |
| PADRÕES | ✅ | `frontend-svelte.md` não tocado (sem rota/guard/store). Backend intocado: `SetCheckin`/`UnsetCheckin`/`SetCheckinEm` seguem com `requireAlmoco` antes de `RunTransaction`, audit no mesmo escopo, sem gate de categoria (verificado no código atual). |
| SEGURANÇA | ✅ | Sem rota, rule, índice ou permissão novos. Escrita só pelo backend. |
| CONFIG | ✅ | Nenhuma env var nova; nada em `.env.example`/workflows. |
| NO EXTRAS | ✅ | Único item além da lista literal: edição da linha de modelo `checked_in_at` em `reservas.md` (~16), declarada no `status.json`, dentro do "Done" de que nenhuma linha contradiz o comportamento novo. Aceito. `FILTROS_STATUS`, `<th> Chegou?`, `.td-chegou width`, `.takeout-dash`, BR-ALM-RSV-014/015 e a linha `tr-walkin` ficaram byte a byte iguais, como mandado. |
| E2E | ✅ | Smoke exercita a mutação real (clicar → persistir → snapshot → desfazer), não só navegação; HP2 discrimina (falharia com o filtro antigo). Roles/seed existentes reusados. |

Sensores documentais de fechamento, reexecutados: `grep -rni "chegada física" docs/ specs/STATE.md` vazio; `hasDineIn` fora de testes só em `caixaTable.ts` e `cozinhaPreparo.ts`; `git diff c496f55 HEAD` em `cozinhaPreparo.ts`, `caixaTable.ts`, `firestore.rules`, `reservas.md`, `caixa.md` vazio (nada mexeu depois); AD-050 existe em `specs/STATE.md:649`; `specs/archive/` não reescrito pelo commit da feature.

## Drift desde 2026-09-04 (anotado à parte, não afeta o veredito)

- O repo avançou ~100 commits. O spec continua verdadeiro contra o código atual.
- `caixa/+page.svelte` mudou depois (commit `01a371a`, `contato-whatsapp-pessoa`): `waMeUrl` virou `contactLink`, `PessoaPicker` ganhou `contact`/`contactLabel`. São linhas da célula de nome e do rascunho de walk-in, ortogonais à célula `td-chegou`.
- `backend/internal/almoco/reserva_service.go` ganhou `SetCheckinEm` (importador de dados reais). Também sem gate de categoria, `requireAlmoco` antes da transação, audit atômico. Confirma a premissa do Architect.
- `specs/STATE.md` já está em `Próxima entrada disponível: AD-076`; o "AD-050 → AD-051" do Passo 8 foi cumprido na época e está superado pelo contador atual.
- A suíte E2E hoje tem 166 testes (eram 137 no fechamento do Coder).

## Findings

Nenhum ❌ ou ⚠️.

## Triagem

| ID | Critério | Finding | Decisão |
|----|----------|---------|---------|
| — | — | Sem findings | — |

## Escolhidos para a rodada de correção

Nenhum.

## Veredito

- [x] **PASS** — todos os critérios ✅, pronto para arquivar
- [ ] **PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados
- [ ] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder

Observação operacional (não é gap da feature): o ponto em aberto de cancelamento de take-out retirado (BR-ALM-RSV-015, Analyst §Pontos em aberto) segue deliberadamente aberto por decisão da dona; revisitar depois do primeiro evento real.
