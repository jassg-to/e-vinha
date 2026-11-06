# Eval Report: Painel admin em tempo real

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco (modo operator: revisão semântica feita pelo próprio avaliador, sem subagente).
> Data: 2026-10-09. Branch: `develop`.

## Observações de entrada

- `status.json` está `concluido-pendente-verificacao-manual` (Passos 1–30 + 28.5 feitos; o Passo 31 é manual pós-deploy em `test`, pendente por definição). Tratado como equivalente a `complete` para esta avaliação.
- `Architect.md` **está rastreado** no git (último commit `2e630c1`); `git status` só mostra `screenlog.0` (alheio, não tocado). Nada a commitar de spec além do EvalReport.
- O `Analyst.md` **não tem seção "Baseline git"** → push inelegível (Passo 5 do skill), independente do veredito.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`just vet`) | ✅ 0 erros |
| Backend tests **sob emulador** (`just test-emu`) | ⛔ NÃO RODADO — o comando foi bloqueado pelo classifier de permissão ("Interfere With Workloads"); as portas 8080/9099 estavam livres. Não contornado. Pendência P1 |
| Testes unitários seguros (filtro ancorado `^TestHub\|^TestStream\|^TestHandler_Stream\|^TestImpressao`, sem Firestore) | ✅ 26 `--- PASS`, 0 FAIL |
| Middleware (`go test ./internal/middleware/`) | ✅ ok |
| `go test -race ./internal/admin/` | ⛔ NÃO RODADO sem filtro (pendência P2). Mesmo o `-race` filtrado não rodou aqui: `go: -race requires cgo` (`go env CGO_ENABLED` = 0 no shell do avaliador, mesmo com `env CGO_ENABLED=1`). O coder registrou `-race` filtrado verde |
| Integration tests (`TestIntegration_UsuariosStream_*` efetivamente `--- PASS`) | ⛔ não verificado (dependem de P1). Não contam como verde |
| Backend coverage (com emulador, pacote `admin`) | ⛔ não medido (depende de P1) |
| Frontend lint (`npm run lint`) | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros, 0 warnings (650 arquivos) |
| Frontend build | ✅ limpo |
| Frontend tests (vitest) | ✅ 718 passou / 61 arquivos |
| E2E Playwright (`just e2e-ci`) | ⛔ NÃO RODADO (pendência P3). O smoke `frontend/e2e/realtime-painel-admin.test.ts` existe e exercita o caminho de criação de conta real (ver E2E abaixo) |
| Firestore rules | ✅ N/A — `firestore.rules`/`firebase.json` sem diff na feature (restrição (B)) |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | `usuarios_hub.go`, `usuarios_stream.go`, rota `GET /users/stream` + `sseSink` em `handler.go`, `ComStream`, wiring em `main.go`, `TokenExpiresFromContext`, `Versao` em `PessoaUsuario`, `listarPessoasUsuario` sem gate, `usuariosStream.ts`, `painelRealtime.ts`, prop `realcado`, `+page.svelte`, `API_BASE_URL` exportado: todos presentes e coerentes com o Architect (interfaces `EventoSink`/`UsuariosStreamer`/`PrincipalResolver` exportadas, `NewStreamService` sem I/O) |
| COMPORTAMENTO | ✅ | Conta nova via listener de `users` + hub com debounce; `lastLoginAt` filtrado pela impressão; revalidação por evento + rede de segurança 60s; rotação 240s e `min(tokenExp)` com zero ignorado; pausa em `visibilitychange` e ressincronização; aviso pt-BR persistente em `indisponivel`; cleanup síncrono no `onMount`; zero assinantes = fonte e worker parados |
| EDGE CASES | ✅ | Contas em sequência (caixa "último vence" + lista completa, nada se perde); filtro ativo preservado (`displayed` derivado); PATCH × stream via `versao` (`mesclarLista`/`aplicarLinha`); GET × stream via `listasDoStream`; rotação antes de lista = falha com backoff (freio de laço); watchdog 45s; múltiplas abas. Revogação para viewer: `encerrado` e cliente reconecta com backoff recebendo 403 até o guard redirecionar (aceito pelo D7) |
| TESTS | ⚠️ | Arquivos existem para hub, stream, handler, middleware, `painelRealtime`, `usuariosStream`, componentes; fakes sem emulador; ramos de erro cobertos. A parte de integração e a cobertura sob emulador não foram verificadas por este avaliador (P1/P2) |
| PADRÕES | ✅ | Permissão antes de I/O (`Abrir`), ator via `pessoas.PrincipalFromContext`, cliente Firestore injetado (AD-011), `Stop` só no goroutine do `Next`, frontend com `$lib/api`, tokens `--m3c-*`, `onMount` síncrono, `SvelteSet`, sem `goto` no módulo de stream |
| SEGURANÇA | ✅ | Rota sob `/api/v1` com `RequirePrincipal`; gate `gestao` idêntico ao `GET /users`; token só em `Authorization` (nunca query); `firestore.rules` inalterado; logs sem token/PII (só contagem de assinantes); payload é o mesmo recorte de `ListUsers` |
| CONFIG | ✅ | Sem env var nova; sem `--timeout` novo no deploy (conferência do timeout do Cloud Run fica no Passo 31); `main.go` documenta ausência de `WriteTimeout` |
| NO EXTRAS | ✅ | Sem scope creep nas áreas da feature. O diff acumulado de `develop` traz outras specs (login, marcador de ambiente, porta 5172), alheias a esta avaliação |
| E2E | ⚠️ | Smoke cobre o caminho real (accounts:signUp + `/auth/sync` fora do browser, conta aparece sem reload, realce, aviso ausente, cleanup por ID exato). Não executado aqui (P3). Perda de acesso em browser não tem e2e (coberta por integração, caso (c)) |

## Findings

Nenhum finding de código (nenhum ❌). Os ⚠️ são lacunas de **verificação**, não de implementação:

- **P1** — `just test-emu` não rodado (bloqueado pelo classifier; portas livres no momento da checagem). Sem ele, os `TestIntegration_UsuariosStream_*` e os testes de `ListUsers` com `versao` não têm prova independente, e a cobertura do pacote `admin` não foi medida.
- **P2** — `go test -race ./internal/admin/` sem filtro não rodado; `-race` filtrado também indisponível no shell do avaliador (cgo desligado).
- **P3** — `just e2e-ci` não rodado.
- **P4** — Passo 31 (manual, pós-deploy em `test`: timeout do Cloud Run ≥ 300s, `curl -N` sem buffering, dois browsers). Bloqueia o merge em `main`, não esta fase.

## Triagem

| ID | Critério | Finding | Decisão |
|----|----------|---------|---------|
| E1 | TESTS / sensores | P1 `just test-emu` não rodado | corrigir — rodar quando a Liz autorizar ou a stack compartilhada estiver livre; não é trabalho do Coder |
| E2 | TESTS / sensores | P2 `go test -race ./internal/admin/` sem filtro + cgo | corrigir — idem; rodar em ambiente com `CGO_ENABLED=1` (ou no CI) |
| E3 | E2E | P3 `just e2e-ci` não rodado | corrigir — idem |
| E4 | — | P4 Passo 31 manual pós-deploy | aceitar — manual por definição do `tasks.md`, não bloqueia a Fase 5 |

## Escolhidos para a rodada de correção

Nenhum item de código para o Coder. A "rodada" é re-executar os sensores E1–E3 (reavaliação com `sdd-avaliador`) assim que houver autorização/ambiente. Rodadas de correção: 0.

## Reavaliação (2026-10-10) — gates de emulador fechados pela dona

Evidência fornecida pela Liz (executada na máquina dela; este avaliador não pôde rodar `test-emu`/`e2e-ci`, bloqueados pelo classifier, e não contornou):

| Gate | Resultado (fonte: relato da dona) |
|------|-----------------------------------|
| `just test-emu` (E1) | ✅ exit 0 |
| `CGO_ENABLED=1 go test -race ./internal/admin/` sem filtro, em `backend/` (E2) | ✅ `ok .../internal/admin 2.605s` |
| `just e2e-ci` (E3) | ✅ 166 passed (2.3m) + 12 passed (7.4s) |

Re-verificado por este avaliador em `b1c83e1`: `git diff 3e8dfd8 HEAD -- backend frontend specs/realtime-painel-admin` vazio (a feature não mudou; os commits posteriores são só `mise-cicd`), então a evidência vale para o código avaliado. `just vet` limpo; `go test -count=1 -run '^TestHub|^TestStream|^TestHandler_Stream|^TestImpressao' ./internal/admin/` ok; `npm run lint` limpo; `npm run check` 0 erros/0 warnings (650 arquivos); `npx vitest run` 718/718 (61 arquivos).

Veredito dos critérios reavaliados: **TESTS ✅** (suíte do pacote `admin` completa passa com `-race` e sob emulador; integração efetivamente executada), **E2E ✅** (smoke `realtime-painel-admin.test.ts` dentro dos 166 passed). Ressalva honesta: a cobertura percentual do pacote e o `--- PASS` individual de cada `TestIntegration_UsuariosStream_*` não foram vistos por este avaliador, só o resultado agregado verde reportado.

Triagem atualizada: E1, E2, E3 = **verificados** (acima). E4 (Passo 31, manual pós-deploy em `test`: timeout do Cloud Run >= 300s e `curl -N` sem buffering) segue **pendente da Liz**, fora do veredito desta fase por instrução dela; bloqueia promoção para `main`, não o arquivamento.

## Veredito final (reavaliação)

- [x] **PASS** — sem findings de código, sensores verificados. Arquivado. **Sem push**: `Analyst.md` não tem Baseline git (inelegível).

## Veredito (avaliação original, 2026-10-09)

- [ ] **PASS** — todos os critérios ✅, pronto para arquivar
- [x] **PARTIAL PASS** — sensores pendentes (E1–E3) impedem PASS completo; implementação sem findings. **Não arquivado** (gates de backend/E2E não confirmados) e **sem push**
- [ ] **FAIL**
