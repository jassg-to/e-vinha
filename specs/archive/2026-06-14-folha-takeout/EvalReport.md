# Eval Report: Folha de Preparo de Takeout

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Data: 2026-06-14.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (go vet) | N/A — feature frontend-only, leitura pura (sem passo de backend) |
| Backend tests sob emulador | N/A — sem backend |
| Integration tests | N/A — sem backend |
| Backend coverage | N/A — sem backend |
| Frontend lint (prettier + eslint) | ✅ 0 erros ("All matched files use Prettier code style") |
| Frontend svelte-check | ✅ 0 erros / 0 warnings (550 arquivos) |
| Frontend build | ✅ limpo — `(app)` e `(print)` coexistem; rota `(print)/almoco/folha-takeout` gerada sem colisão |
| Frontend tests (vitest — folhaTakeout.test.ts) | ✅ 15/15 passou |
| E2E Playwright (folha-takeout) | ✅ 4/4 passou (matriz de acesso + happy-path sem AppBar) |
| Firestore rules | N/A — feature não altera rules/indexes (confirmado por git status) |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os 5 arquivos a criar e 3 a modificar existem e implementam o descrito. `folhaTakeout.ts` expõe `isTakeoutItem`/`hasTakeout`/`totaisMarmita`/`celulaTakeout`/`linhasFolha` com as assinaturas do contrato. `fetchReservasOnce` adicionado a `reservas.ts` reusando `normalizeReserva`. |
| COMPORTAMENTO | ✅ | Próximo evento via `listEventos` + `todayTorontoISO` + `localeCompare` (byte-idêntico ao Caixa). Carga única + botão Atualizar. CXA-007/008/009/010/011 todos implementados. |
| EDGE CASES | ✅ | Sem evento → "Nenhum evento próximo encontrado"; evento sem takeout → cabeçalho zerado + 5 linhas; presencial-only omitida; mista mostra só takeout; erro → mensagem + Atualizar. Todos cobertos no código e em testes. |
| TESTS | ✅ | `folhaTakeout.test.ts` cobre vocabulário de célula, totais (pote+completo), filtro CXA-007, ordenação pt-BR, entradas vazias, célula sem item do tipo, imutabilidade. Smoke e2e cobre matriz de acesso + happy-path. Lógica pura testável sem emulator. |
| PADRÕES | ✅ | Guards reativos com `if (browser)` (AD-005). `(print)/almoco/+layout.svelte` espelha exatamente `(app)/almoco/+layout.svelte`. JS SDK só leitura (`getDocs`). Stores subscribe-only. Âncoras `target="_blank" rel="noopener"` SSR-safe (sem `goto` reativo nas entradas). |
| SEGURANÇA | ✅ | Defesa em profundidade: `(print)/+layout.svelte` gateia render até `userDoc !== null` (auth) + `(print)/almoco/+layout.svelte` gateia papel `roles.almoco`. e2e confirma que sem-auth → /login e sem-role → redirecionado para fora. Leitura autorizada por AD-030. Sem credencial em log. |
| CONFIG | ✅ | Nenhuma env var/secret/workflow nova (correto — feature client-side pura). Ícone `print` adicionado ao subset Material Symbols em `app.html` (comentário + URL `text=`). |
| NO EXTRAS | ✅ | git status mostra exatamente os arquivos do Architect. Sem backend, sem rules, sem index, sem endpoint, sem write. Zero scope creep. |
| E2E | ✅ | Smoke exercita o caminho relevante (render de folha + ausência de AppBar) e a matriz completa de acesso por role. Feature é leitura pura — não há "submit de mutação" a exercitar, então render+guard é a cobertura correta para esta feature. Seed efêmero via REST (Bearer owner), `afterAll` limpa. |

## Findings

Nenhum ❌. Nenhum ⚠️ material.

Observações não-bloqueantes (informativas, não exigem ação):

1. **Suíte e2e da folha é destrutiva em `eventos`.** `clearAllEventos` (beforeAll/afterAll) apaga todos os eventos do emulador para garantir determinismo do "próximo evento". Não toca `users`, então o admin semeado `adm@in` permanece. Mas qualquer evento criado manualmente no emulador de dev se perde ao rodar este smoke — consistente com `caixa.test.ts`, mencionado no SKILL (L-005). Sem impacto na feature.

2. **`celulaTakeout` chama `.trim()` em `completo.notes`** (folhaTakeout.ts:82). `normalizeReserva` já garante `notes: String(... ?? "")`, então `notes` nunca é undefined no caminho real; o `.trim()` é defensivo e correto. Sem problema.

3. **Colchetes literais `N [nota]` (CXA-010)** implementados conforme decisão explícita do user (folhaTakeout.ts:86, testado em folhaTakeout.test.ts:118). Confirmado que NÃO é bug — é o comportamento especificado.

4. **`@media print`** oculta a `.toolbar` (os 3 botões Atualizar/Imprimir/Fechar) — único chrome de tela; cabeçalho e 5 linhas em branco saem no papel (CXA-011). Page-break de listas longas é nice-to-have fora de escopo (Architect risco #6), não bloqueia.

## Veredito

- [x] **PASS** — todos os critérios ✅, pronto para arquivar
- [ ] **PARTIAL PASS**
- [ ] **FAIL**

Os 9 critérios passaram. Sensores computacionais verdes (lint, check, build, 15 vitest, 4 e2e). A feature é fielmente leitura pura: nenhuma escrita Firestore, nenhum endpoint, nenhuma mudança de rules/indexes/backend — confirmado por inspeção de código e git status. Guards de auth/papel do grupo `(print)` impedem vazamento da folha sem `roles.almoco`, validado por e2e. Seleção de evento byte-idêntica ao Caixa (timezone Toronto). Vocabulário CXA-010 com colchetes literais conforme decisão do user.
