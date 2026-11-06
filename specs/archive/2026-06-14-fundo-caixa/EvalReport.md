# Eval Report: Fundo de Caixa

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Data: 2026-06-14. Sensores rodados sob o emulador vivo de dev (localhost:8080/9099, L-004/L-005).

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (live emulator, `FIRESTORE_EMULATOR_HOST` setado) | ✅ todos passaram (pacote `almoco`) |
| Integration tests (`TestIntegration_UpdateFundoCaixa_*` efetivamente `--- PASS`, não SKIP) | ✅ 7/7 `--- PASS` (GravaInicialEFinal, CampoNaoEnviadoPermaneceNil, UpdateEventoNaoApagaContagem, UpdateFundoNaoApagaPool, EventoInexistente_404, AuditNaMesmaTx, ContagemZeradaValida) |
| Backend coverage (pacote `almoco`, com emulador) | ✅ 83.5% (≥70%) |
| Frontend lint (prettier + eslint) | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros / 0 warnings (553 arquivos) |
| Frontend build (`adapter-static`) | ✅ limpo |
| Frontend tests (vitest) | ✅ 266/266 (incl. `fundoCaixa.test.ts` 28/28) |
| E2E Playwright (smoke de submit da feature, servers vivos) | ✅ passou — `fundo-caixa.test.ts` 1/1 (9.0s), preenche form → salva → reload → assere persistência + Diferença |
| Firestore rules | ✅ N/A — campos novos em doc `eventos/{id}` já legível (AD-030); sem coleção/index/rule nova |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos do Architect existem e implementam o contrato (endpoint `/fundo-caixa`, `FundoCaixaPayload`, `ContaDenominacoes`, helpers, frontend). |
| COMPORTAMENTO | ✅ | Todos os comportamentos do Analyst presentes. (Avaliador marcou PARTIAL por ambiguidades de UI não-especificadas; nenhuma é falha funcional — ver Findings.) |
| EDGE CASES | ✅ | Ausente≠zero (R1) nos dois boundaries; todos-zero válido; sobra/falta/confere; negativa→400; parcial quando falta inicial/final. |
| TESTS | ✅ | Service unit sem emulator, handler + integration separados, ramos de erro cobertos, 83.5%. T3 (gap de round-trip em zeros) resolvido — ver Findings. |
| PADRÕES | ✅ | handler/service/types; `requireAlmoco` pré-I/O; `RunTransaction` + audit na mesma tx; `actorUID` do middleware nunca do body; Svelte 5 runes; JS SDK só `onSnapshot`. |
| SEGURANÇA | ✅ | Rota dentro do grupo `authMW` + `InjectCallerRoles`; body validado; sem rule nova necessária (campo em doc existente); sem credencial em log. |
| CONFIG | ✅ | Sem env var/secret novo (esperado). Emulator hosts cobertos por `just api`. |
| NO EXTRAS | ✅ | Sem scope creep; implementação aderente ao Architect. |
| E2E | ✅ | Smoke de **mutação** real (não só-navegação): role `almoco`, preenche denominações, salva inicial+final, reload, confirma persistência + Diferença = sobra $5.00 com pagamento dinheiro semeado. Idempotente via `clearAllEventos`. |

## Findings

### ✅ T3 (TESTS) — `fundo_caixa_integration_test.go` — RESOLVIDO (2026-06-15)
~~`TestIntegration_UpdateFundoCaixa_ContagemZeradaValida` afere o struct `updated` retornado em memória pelo service, **não** re-lê via `ListEventos`. Logo o round-trip Firestore do caso **todos-zero** (o mais crítico para R1/BR-CXA-013 — risco de coalescer `{c100:0,…}` → nil) não é exercitado por um GET real.~~
**Corrigido:** o teste agora faz round-trip Firestore real via `ListEventos` após o PATCH de todos-zero, asserindo `FundoCaixaInicial != nil` e `Total() == 0` a partir do banco. `--- PASS`, cover do pacote `almoco` mantido em 83.5%.
*(Análise original, mantida para contexto: risco era baixo — `toDenomPtr` retorna `*ContaDenominacoes` não-nil para qualquer mapa presente, e `denomData` sempre emite as 10 chaves inclusive zeros; `GravaInicialEFinal` já fazia round-trip com valores não-zero. O gap era só a ausência de asserção GET específica para zeros, não um bug latente.)*

### ℹ️ COMPORTAMENTO — não-findings (verificados, sem ação)
O avaliador de contexto fresco marcou COMPORTAMENTO como PARTIAL por três ambiguidades de UI; revisei cada uma e **nenhuma é divergência de spec**:
- Bloco Diferença recebe classe `atencao` quando parcial ([FundoCaixaPanel.svelte:272](../../frontend/src/lib/components/FundoCaixaPanel.svelte#L272)). A mensagem textual correta ("⚠ Diferença indisponível") está presente; o Analyst não especifica o estado visual da parcial. Extrapolação razoável.
- Diferença deriva de `evento` (snapshot do servidor), não do draft em edição — **correto e intencional por R5** ([FundoCaixaPanel.svelte:76-82](../../frontend/src/lib/components/FundoCaixaPanel.svelte#L76)). `somaDinheiroCents` é reativo via `$derived` (R4), então a Diferença recalcula em tempo real conforme pagamentos mudam — exatamente o comportamento do Analyst.
- Mensagem de parcial mostra "fundo inicial não contado" quando ambos faltam — escolha de UI não coberta pelo Analyst; aceitável.

### ✅ T1 — descartado (não é finding)
O avaliador de contexto fresco apontou que `TestHandler_UpdateFundoCaixa_MalformedBody_Returns400` usa `newTestClient(t)` (requer emulador), sem ter lido `pools_handler_test.go`. **Verifiquei: é cópia byte-a-byte do padrão de `pools_handler_test.go`** (mesmo uso de `newTestClient` no caso malformado), que P3b explicitamente mandou espelhar. O requisito "sem emulador" do rubric vale para os **service unit tests** (que de fato usam client `nil`); os handler tests neste codebase usam o client do emulador por convenção estabelecida. Não é divergência desta feature.

## Veredito

- [x] **PASS** — todos os critérios ✅, pronto para arquivar
- [ ] **PARTIAL PASS** — apenas ⚠️ (T3, gap de teste de baixo risco), arquivar com gap anotado
- [ ] **FAIL** — um ou mais ❌

Todos os sensores computacionais verdes (vet, 83.5% cover, integration `--- PASS`, lint/check/build, vitest 266/266, e2e de submit 1/1). T3 (único ⚠️) foi resolvido: o caso todos-zero agora faz round-trip Firestore real via `ListEventos`. Sem findings abertos — pronto para arquivar.
