# Eval Report: Catálogo central de pessoas

> Fase 5 — Avaliação pós-implementação. Rodada após o sdd-codificador completar (status.json `complete`, 21/21 passos).
> Avaliador sem acesso ao raciocínio do coder — contexto fresco (subagent sonnet, 2026-07-19).
> Sensores rodados contra o emulador vivo (`just all` de pé; `go test -p 1 -count=1` forçando re-execução sem cache).

## Computational Sensors

| Check | Result |
|-------|--------|
| Backend vet (`go vet ./...`) | ✅ 0 errors |
| Backend tests (`go test -p 1 -count=1`, emulador vivo) | ✅ todos passam (51 PASS em pessoas+atendimento; suite completa ok, 0 SKIP) |
| Backend coverage — pacote novo `pessoas` | ✅ 82.4% ≥ 80% |
| Backend coverage — `atendimento` (pré-existente, tocado) | ⚠️ 75.9% < 80% (já era assim antes da fatia; declarado no status.json) |
| Frontend lint + check + build (`just web`) | ✅ clean |
| Frontend tests (vitest) | ✅ 389 passed (37 files; PessoaPicker.test.ts 5/5) |
| Frontend coverage | ✅ 81.39% ≥ 70% |
| E2E Playwright (stack real) | ✅ 67/67 (inclui `catalogo-pessoas.test.ts` novo + `atendimento.test.ts` reconciliado) |

Nota de execução: uma rodada intermediária acusou `TestIntegration_CreatePessoa_AuditInSameBatch` ("esperava 1 audit, veio 2") — causada por **execução paralela de pacotes pelo próprio avaliador** (sem `-p 1`), poluindo o emulador compartilhado. Com `-p 1` (forma canônica do justfile) passa deterministicamente. Não é bug do código; é reforço de que `-p 1` é obrigatório com emulador compartilhado.

## Semantic Evaluation

| Criterion | Verdict | Detail |
|-----------|---------|--------|
| CONTRACT | ✅ | Todos os arquivos do Architect.md existem com os símbolos prometidos; contrato de API literal (400 um-de-dois params, prefix range `nameFold` com sentinel ``, igualdade `phoneKey`, audit no mesmo `WriteBatch`, `tx.Get` antes de `tx.Create`); `firestore.rules`/`indexes.json` intactos; docs atualizadas com o único hit histórico de `contatos/lookup` (design.md D34) preservado conforme divergência aprovada |
| BEHAVIOUR | ⚠️ | Todos os comportamentos do Analyst presentes, exceto leitura literal do snapshot-com-vínculo (ver Finding 1) |
| EDGE CASES | ⚠️ | Todos os edge cases da tabela tratados em código; o mesmo Finding 1 é a exceção (selecionar existente e digitar nome diferente) |
| TESTS | ✅ | Gate 403 nil-client para os 3 métodos; 400s; curto-circuitos; integration create+audit/fold/phoneKey; lado atendimento com no-op/403/400/201 |
| PATTERNS | ✅ | Camadas handler/service/types; permissão antes de I/O (primeira linha de cada método exportado); mutação+audit atômica; pt-BR; runes Svelte 5; `apiFetch` sem `onSnapshot` |
| COVERAGE | ✅ | pessoas 82.4% ≥ 80%; frontend 81.39% ≥ 70% |
| NO EXTRAS | ✅ | Só GET+POST (sem PATCH/DELETE); sem endpoint de link de UID; nicknames armazenados e não pesquisados; form de edição sem picker; rules/indexes intocados |

## Findings

1. **⚠️ BEHAVIOUR + EDGE CASES — [PessoaPicker.svelte:80](frontend/src/lib/components/pessoas/PessoaPicker.svelte#L80) (e simétrico em ~L88)**
   `onNomeInput`/`onTelefoneInput` zeram `pessoaId = ""` a cada tecla, inclusive logo após uma sugestão ter sido selecionada. Corrigir um typo após selecionar derruba silenciosamente o vínculo com o catálogo, em vez de manter `pessoaId` com nome-snapshot divergente — que é a leitura mais literal do edge case do Analyst ("Operador seleciona existente mas digita nome diferente → o agendamento guarda o que foi digitado; o catálogo não muda"). O comentário inline do componente declara a escolha como intencional ("editar o nome desfaz um vínculo anterior — o snapshot passou a divergir"), então é uma interpretação defensável, mas diverge da leitura literal da spec e **nenhum teste em PessoaPicker.test.ts cobre selecionar-então-editar**, então o caminho está não-verificado nas duas interpretações.

2. **⚠️ COVERAGE (informativo) — pacote `atendimento` a 75.9%**
   Abaixo do gate de 80% do backend, mas é pacote pré-existente tocado apenas aditivamente por esta fatia; o pacote novo `pessoas` (objeto da feature) está a 82.4%. Já declarado no status.json da Fase 4. Não bloqueia.

## Verdict

- [ ] **PASS** — all criteria ✅, ready to archive
- [x] **PARTIAL PASS** — only ⚠️ warnings, archive with known gaps noted
- [ ] **FAIL** — one or more ❌, specific items must go back to coder

Sem ❌. Os dois ⚠️ são: (1) semântica do reset de `pessoaId` no picker — decisão de UX defensável mas divergente da leitura literal do Analyst e sem teste cobrindo; (2) coverage herdado do `atendimento`. Pode arquivar agora registrando os gaps, ou resolver o Finding 1 antes (decidir a semântica + teste de selecionar-então-editar).

## Resolução pós-eval (2026-07-19)

**Finding 1 resolvido por decisão da dona: editar após selecionar desfaz o vínculo** — a semântica implementada foi confirmada como a desejada (a leitura literal do edge case do Analyst fica superada). Divergência documentada em comentário no próprio componente (`onNomeInput`). `PessoaPicker.test.ts` expandido de 5 para 11 casos, cobrindo selecionar-então-editar (nome e telefone → vínculo cai) e os branches antes não verificados (blur canoniza E.164 na input; erro de busca → snackbar + estado vazio; erro de criação → snackbar sem vincular; criar sem telefone → payload só com `name`). Sensores re-rodados: lint + check limpos, vitest 395/395. Finding 2 permanece informativo (coverage herdado do `atendimento`). Spec pronta pra arquivar.
