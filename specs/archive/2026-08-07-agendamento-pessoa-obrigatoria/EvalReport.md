# Eval Report: agendamento-pessoa-obrigatoria (P7)

> Phase 5 — Post-implementation evaluation. Run after sdd-codificador completes.
> Evaluator had no access to the coder's reasoning — fresh context only.

## Computational Sensors

| Check | Result |
|-------|--------|
| Backend `go vet ./...` | ✅ 0 errors |
| Backend `go test -p 1 ./...` (com emulator Firestore+Auth) | ✅ todos os pacotes passam, incl. `internal/atendimento` (36 testes, unit+integration) |
| Backend coverage — `internal/atendimento` | ⚠️ 76.8% < 80% (outros pacotes: 80–100%) |
| Frontend lint (`npm run lint`) | ✅ 0 erros |
| Frontend check (`npm run check` / svelte-check) | ✅ 0 erros, 0 warnings |
| Frontend build (`npm run build`) | ✅ limpo |
| Frontend Vitest (`npm run test:coverage`) | ✅ 475/475 passam, 45 arquivos, incl. `PessoaPicker.test.ts` (14 testes, 3 cenários `requireVinculo`) |
| E2E Playwright (`npx playwright test e2e/atendimento.test.ts`, stack completa ao vivo) | ✅ 17/17 passam, incl. o teste novo de guard `requireVinculo` |

## Semantic Evaluation

| Criterion | Verdict | Detail |
|-----------|---------|--------|
| CONTRACT | ✅ | Todo arquivo listado no Architect.md existe e implementa o que foi descrito — `pessoaIdentity`, `orfaoPlaceholder`, payloads sem Name/Phone, join em lote com remap por índice, `requireVinculo` no `PessoaPicker`, ambas as rotas atualizadas, e2e reescrito. `pessoasmerge/merge_integration_test.go` (arquivo não listado, achado pelo Coder durante o Step 5) foi corrigido corretamente para o novo shape — `go build ./...` limpo confirma. |
| BEHAVIOUR | ✅ | Todo comportamento do Analyst.md presente: 400 pré-I/O sem `pessoaId`; validação de existência+`mergedInto` incondicional dentro da tx; `name`/`phone` sempre por join vivo (provado por teste que muta a Pessoa entre criação e leitura); UI bloqueia submit sem round-trip; Remarcar/Consulta seguinte carregam `pessoaId`; form de edição sem campos de nome/telefone. |
| EDGE CASES | ✅ | As 7 linhas da tabela de edge cases do Analyst têm teste correspondente, incluindo a variante "refs totalmente vazio" (dataset legado) e o guard e2e de submit bloqueado. |
| TESTS | ⚠️ | Testes de serviço são completos. Mas os 3 testes "NoUID→403" em `handler_test.go` nunca chegam de fato ao handler — o middleware `RequirePrincipal()` intercepta antes. `go tool cover -func` confirma: `listAgendamentos` e `writeServiceError` em 0.0%; `createAgendamento`/`updateAgendamento` em 40%/36.4%. Nenhum teste Go exercita uma resposta 200 ou o mapeamento `*HTTPError`→status HTTP destes três endpoints — só o e2e Playwright cobre isso. Padrão pré-existente no arquivo, não introduzido pela P7, mas é o principal motivo da coverage sub-80% do pacote. |
| PATTERNS | ✅ | Join replica `ListMembros`/`membros.pessoaInfoFromSnap` fielmente. `json.RawMessage`/AD-003 preservado em slot/notes. Audit no mesmo `tx.Create`/`tx.Set` (AD-002). pt-BR em todas as strings novas. Duplicação-entre-módulos respeitada (`pessoaIdentity` local, não importado de `membros`). |
| COVERAGE | ⚠️ | Backend: 76.8% no pacote `atendimento`, abaixo do threshold de 80% — gap concentrado na camada de handler (ver TESTS) mais alguns branches triviais/quase inalcançáveis (erros de `time.LoadLocation` com tzdata embutido, um case do switch de `slotOrder`). Frontend: `vite.config.ts` exclui `src/lib/components/**` da coverage — convenção pré-existente e documentada no projeto, não algo que a P7 contornou; `PessoaPicker.svelte` fica fora do gate numérico independente de estar bem testado via Vitest+e2e. |
| NO EXTRAS | ✅ | Diff da feature bate exatamente com os arquivos listados no Architect.md — sem refactors não relacionados, sem endpoints novos, sem UI fora do escopo. Outros consumidores do `PessoaPicker` (admin/pessoas, membros, almoco/caixa, VinculoLoginDialog) seguem intocados, sem `requireVinculo`, confirmando que o default `false` preserva compat. |

## Findings

1. **[TESTS] `backend/internal/atendimento/handler_test.go:73-117`** — Os três testes de 403-sem-UID nunca exercitam de fato o código do handler: `pessoas.RequirePrincipal()` intercepta e responde antes de `h.listAgendamentos`/`h.createAgendamento`/`h.updateAgendamento` rodarem. Confirmado via `go tool cover -func`: `listAgendamentos` e `writeServiceError` em 0.0% de cobertura; nenhum teste Go prova uma resposta 200 de sucesso ou o mapeamento `*HTTPError`→status HTTP para os três endpoints tocados pela P7. Cobertura desse caminho existe só via Playwright ao vivo. Padrão pré-existente no arquivo (não introduzido pela P7), mas é o principal driver da coverage sub-80%.

2. **[COVERAGE] `backend/internal/atendimento/service.go:94` (`parseNullableField`)** — O branch de erro do `json.Unmarshal` (valor malformado em RawMessage, ex. `{"slot": 123}`) está sem teste, função em 75% de cobertura. Gap pequeno mas real num caminho de erro do PATCH.

3. **[COVERAGE, informativo] `frontend/vite.config.ts:24`** — `coverage.exclude` remove todo `src/lib/components/**`, então `PessoaPicker.svelte` (e todo `.svelte`) fica invisível ao gate de 70% do frontend independente de quão bem testado esteja. Convenção pré-existente e documentada no projeto, não uma lacuna introduzida pela P7 — sinalizado só para que o "475/475 passam, coverage confortável" não seja lido como "coverage de componente está sendo medida".

## Verdict

- [ ] PASS
- [x] **PARTIAL PASS** — só ⚠️, sem bloqueadores
- [ ] FAIL

Contrato, comportamento, edge cases, padrões e disciplina de escopo todos ✅. Os dois ⚠️ são de coverage e ambos explicáveis: o gap de backend vem quase inteiro da camada de handler (validada por e2e, não por unit test — padrão pré-existente, não introduzido por esta mordida) e o "gap" de frontend é uma exclusão de config que já existia antes da P7. Nenhum defeito de código, comportamento faltando ou scope creep encontrado.

## Follow-up (2026-08-07)

Findings 1 e 2 corrigidos via `sdd-codificador` (sem novo `tasks.md` — fix inline de 3 passos, backend só):

- **Finding 1** — `handler_test.go` ganhou 3 testes com `Principal` válido injetado (`reqWithPrincipal`), exercitando de fato `h.createAgendamento`/`h.updateAgendamento`/`h.listAgendamentos` + `writeServiceError` nos ramos pré-I/O (sem tocar Firestore, client continua nil). `agendamento_integration_test.go` ganhou `TestIntegration_Handler_CreateAgendamento_Returns201` — único teste que sobe o router real contra o emulador e prova o caminho 201/`writeJSON` de sucesso fim-a-fim (decode → service → join → resposta).
- **Finding 2** — `service_test.go` ganhou `TestUpdateAgendamento_InvalidNotesJSON_Returns400`, cobrindo o branch de erro do `json.Unmarshal` em `parseNullableField`.
- **Resultado:** `internal/atendimento` sobe de 76.8% → **85.0%** de coverage sob emulador — acima do threshold de 80%. `go vet ./...` limpo, `go test -p 1 ./...` verde em todos os pacotes.
- Finding 3 (exclusão de `.svelte` da coverage do frontend) não foi tocado — é convenção pré-existente e documentada do projeto, fora do escopo deste fix.
