# Eval Report: Reservas do Almoço — ordenação da lista e Salvar/Descartar no topo da edição

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador (commit `66831ea`).
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet / tests / integration / coverage | n/a — feature só frontend, nenhum passo de backend em `tasks.md` |
| Frontend lint (prettier + eslint) | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros, 0 warnings (669 arquivos) |
| Frontend build | ✅ limpo (adapter-static) |
| Frontend tests (vitest) | ✅ 831 passou / 69 arquivos |
| Coverage `src/lib/**` | ✅ 88,47% linhas (≥70); `reservasOrdenacao.ts` 100% linhas, `format.ts` 100%, `reservaDraft.ts` 100% |
| E2E Playwright (suíte inteira, sob `just all`) | ✅ 201 passou (8,0 min) |
| E2E smoke novo, 2ª execução seguida (idempotência) | ✅ 6/6 |
| Firestore rules | n/a — sem mudança |

Stack: nada estava de pé; o avaliador subiu `just all` (posse dele) e o deixou rodando para a rodada de correção.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ⚠️ | Todos os arquivos do Architect existem e implementam D1–D9. Divergência de nome do teste do carimbo (`ReservaCardCarimbo.test.ts`) está no `status.json` mas não em comentário no próprio teste (E4). |
| COMPORTAMENTO | ⚠️ | §1 e §2 do Analyst presentes no código. Gap: alvo de toque ≥44px dos botões do topo (E1). |
| EDGE CASES | ✅ | Todos tratados. Ressalva do zero do Go no carimbo (E2). |
| TESTS | ⚠️ | Testes para todos os módulos planejados; lacuna do zero do Go no carimbo (E3). |
| PADRÕES | ⚠️ | `if (browser)`, stores subscribe-only, tokens `--m3c-*`, `import type` de `sessao.ts` corretos. Resta o alvo de toque (E1). |
| SEGURANÇA | ✅ | Nenhuma escrita nova; nenhum guard afrouxado; `/login`, `/espera` e perda de `roles.almoco` nunca bloqueados. |
| CONFIG | ✅ | Nada de env, secret, rules ou workflow. |
| NO EXTRAS | ✅ | Nada além do spec; BR-029/030 e docs previstos em D9. |
| E2E | ✅ | Os 6 cenários do Architect, idempotente, locators escopados, sem asserção sobre o snackbar. |

## Findings

- **E1 (⚠️, COMPORTAMENTO/PADRÕES):** "Descartar" e "Salvar" do `PageHeader` em `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/+page.svelte` (~linhas 203–214; os do pé, ~241–251, usam o mesmo `Button`) usam o `Button` padrão do m3-svelte, tamanho `s`, `height: calc(2.5rem + var(--m3-util-density-term))` = 40px (`node_modules/m3-svelte/package/buttons/Button.svelte:71-73`). O Analyst §Regras exige alvo ≥44px nas ações do topo e `frontend-svelte.md` §8 (linha 200) fixa 44px como mínimo. Verificado no código, não medido no navegador. Os botões-pílula de ordenação estão corretos (`.ordem-btn { min-height: 44px }`).
- **E2 (⚠️, EDGE CASES):** `ReservaCard.svelte` (`atualizadaEm`, ~linha 13) só barra `NaN`. O `updatedAt` zero do Go (`0001-01-01T00:00:00Z`) parseia, então a reserva que a ordenação manda para o fim mostraria um carimbo absurdo ("Atualizada 31/12 …"). A BR-029 diz que o zero "vai para o fim", sem dizer que o carimbo some.
- **E3 (⚠️, TESTS):** `ReservaCardCarimbo.test.ts` não cobre o zero do Go (par do E2).
- **E4 (⚠️, CONTRATO):** a divergência de nome do arquivo de teste não está comentada no `ReservaCardCarimbo.test.ts` (o Architect/CLAUDE.md pedem a divergência no código).
- **E5 (⚠️, TESTS):** `ConfirmarDescarteDialog.test.ts` não exercita o pai repondo `open = false` nem a segunda chamada de `oncontinuar`, e não prova o reabrir após Esc.

## Triagem

| ID | Critério | Finding | Decisão |
|----|----------|---------|---------|
| E1 | COMPORTAMENTO/PADRÕES | Botões do topo (e do pé, para manter "idênticos") com 40px | corrigir |
| E2 | EDGE CASES | Carimbo mostra data do zero do Go | corrigir: o carimbo não aparece para o zero do Go (mesmo critério que a ordenação já usa) |
| E3 | TESTS | Sem teste do zero do Go no carimbo | corrigir (junto do E2) |
| E4 | CONTRATO | Divergência de nome sem comentário no teste | corrigir (comentário de uma linha) |
| E5 | TESTS | Lacunas de teste do diálogo | aceitar — o jsdom não tem Esc real; o caminho `onclose` → `oncontinuar` já tem teste (Passo 8) e a idempotência é garantida pelo handler da página, que só zera dois estados; o e2e 3 prova "Continuar editando" e a reabertura do diálogo na stack real |

Nenhum 🔷 decisão: todos são código/teste faltando ou gap aceito com motivo.

## Escolhidos para a rodada de correção

1. **E1** — alvo de toque ≥44px nos "Salvar"/"Descartar" do topo e do pé da edição de reserva (`min-height: 44px` por CSS local ou `TouchTarget`; sem mexer no `PageHeader.svelte` nem em outras telas).
2. **E2 + E3** — `ReservaCard`: não renderizar o carimbo quando `updatedAt` é o zero do Go (reaproveitar o critério já usado em `reservasOrdenacao.ts`, sem duplicar a constante); teste novo em `ReservaCardCarimbo.test.ts`.
3. **E4** — comentário no topo de `ReservaCardCarimbo.test.ts` explicando por que o arquivo não se chama `ReservaCard.test.ts` (colisão de caixa com `reservaCard.test.ts`, TS1261).

Fora da rodada: E5 (aceito, motivo na tabela). R10 do Architect (`Date.parse` de `updatedAt` com 6–9 casas de fração no Safari/iOS; o Playwright só roda Chromium): **aceito sem conferir pela Liz em 2026-11-28.** O pior efeito é degradação visual (ordem empata no fim, carimbo some), sem perda de dado.

## Veredito

- [ ] **PASS**
- [x] **PARTIAL PASS** — só ⚠️, mas com itens a corrigir (E1–E4); sem arquivamento até a rodada de correção terminar
- [ ] **FAIL**

Push: não elegível — o upstream andou desde o baseline (`fd50fa2` → `ed40d27`) e o veredito não é PASS completo.

## Reavaliação — rodada de correção 1 (2026-11-28, commit `53fd59f`)

Avaliador de contexto fresco (sonnet) sobre o diff da correção, com os sensores reexecutados pelo avaliador principal: lint, svelte-check 0/0 e build limpos; Vitest 832/832; e2e 201/201 e smoke novo 6/6 (agora com a asserção de 44px medida no navegador).

| ID | Resultado |
|----|-----------|
| E1 | ✅ `style` do `Button` chega ao `<button>` e vence a classe `.s`; os 4 botões (topo e pé) com `height: 44px`; e2e mede os dois do topo (≥44). |
| E2 | ✅ Carimbo some para o zero do Go e para data inválida, reaproveitando `instante()` (exportado de `reservasOrdenacao.ts`). |
| E3 | ✅ Teste novo do zero do Go em `ReservaCardCarimbo.test.ts`. |
| E4 | ✅ Comentário de divergência nas linhas 1–3 do teste. |
| Regressão | ✅ Único consumidor de `ReservaCard` é a lista de reservas; sem ciclo de import; sem scope creep. |

Observação sem peso: o e2e mede só os botões do topo; os do pé usam a mesma constante `alvoToque`.

**Veredito final: PASS** (E5 aceito com motivo; R10 aceito pela Liz). Spec arquivada.
